package export

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestLeftRightMarginsAndOuterPageNumbers(t *testing.T) {
	for _, mode := range []WritingMode{WritingVertical, WritingHorizontal} {
		t.Run(string(mode), func(t *testing.T) {
			layout := DefaultLayout()
			layout.Body.WritingMode = mode
			layout.Page.FacingPages = true
			layout.Page.MarginInnerMm = 25
			layout.Page.MarginOuterMm = 10
			layout.Footer.Enabled = true
			layout.Footer.Content = "page-number"
			layout.Footer.PageNumber = true
			layout.Footer.PageNumberPosition = "outer"

			src := CreateLoadedSource("ch1.md", "ch1.md", "# 第一章\n本文テスト。", 0)
			doc, err := CreateLinkedDocument(Job{
				Format:  FormatPDF,
				Title:   "左右余白テスト",
				Sources: []SourceFile{src.SourceFile},
				Layout:  layout,
			}, []LoadedSource{src})
			if err != nil {
				t.Fatal(err)
			}
			html := BuildVivliostyleHTML(doc, "/")

			// Both vertical RTL and horizontal LTR books must put 25mm gutter on the right edge of left pages
			// and on the left edge of right pages.
			if !strings.Contains(html, "@page :left { margin-left: 10mm; margin-right: 25mm; }") {
				t.Fatalf("missing expected :left margin rule in %s:\n%s", mode, html)
			}
			if !strings.Contains(html, "@page :right { margin-left: 25mm; margin-right: 10mm; }") {
				t.Fatalf("missing expected :right margin rule in %s:\n%s", mode, html)
			}
			// Outer page numbers must sit at bottom-left on :left pages and bottom-right on :right pages.
			if !strings.Contains(html, "@page :left { @bottom-left { content: counter(page);") {
				t.Fatalf("missing :left @bottom-left outer page number in %s", mode)
			}
			if !strings.Contains(html, "@page :right { @bottom-right { content: counter(page);") {
				t.Fatalf("missing :right @bottom-right outer page number in %s", mode)
			}
			// StartPageNumber 3 vs 4 must NOT flip :left/:right margin rules or break-before.
			layout3 := layout
			layout3.Footer.StartPageNumber = 3
			layout4 := layout
			layout4.Footer.StartPageNumber = 4
			doc3, _ := CreateLinkedDocument(Job{Format: FormatPDF, Title: "t", Sources: []SourceFile{src.SourceFile}, Layout: layout3}, []LoadedSource{src})
			doc4, _ := CreateLinkedDocument(Job{Format: FormatPDF, Title: "t", Sources: []SourceFile{src.SourceFile}, Layout: layout4}, []LoadedSource{src})
			html3 := BuildVivliostyleHTML(doc3, "/")
			html4 := BuildVivliostyleHTML(doc4, "/")
			if strings.Replace(html3, "counter-reset: page 2;", "counter-reset: page 3;", 1) != html4 {
				t.Fatalf("changing StartPageNumber 3->4 altered more than page counter")
			}
		})
	}
}

func TestBodyMetricsLegacyAndGridMode(t *testing.T) {
	// 1. Legacy preset output & metrics.
	legacy := BuiltinPreset("a5-2col")
	mLegacy := ComputeBodyMetrics(legacy)
	if !mLegacy.Valid || mLegacy.IsGridMode {
		t.Fatalf("expected valid legacy metrics: %+v", mLegacy)
	}
	// A5 vertical 2-col: trim 148x210, margins top 18, bot 16, inner 18, outer 15, gap 8.
	// contentH = 176, lineMeasure = (176 - 8) / 2 = 84mm.
	if math.Abs(mLegacy.LineMeasureMm-84.0) > 0.01 {
		t.Fatalf("A5 2-col vertical lineMeasure = %.2f, want 84.0", mLegacy.LineMeasureMm)
	}
	if mLegacy.MaxCharsPerPage != mLegacy.CharsPerLine*mLegacy.LinesPerPage*2 {
		t.Fatalf("MaxCharsPerPage mismatch: %+v", mLegacy)
	}

	// 2. Grid mode: 40 chars x 16 lines x 1 col on A6 (105x148, margins top10 bot10 inner16 outer10, 10Q=2.5mm).
	grid := DefaultLayout()
	grid.Page.Size = PageA6
	grid.Page.MarginTopMm = 10
	grid.Page.MarginBottomMm = 10
	grid.Page.MarginInnerMm = 16
	grid.Page.MarginOuterMm = 10
	grid.Body.Columns = 1
	grid.Body.FontSize = 10 // 2.5mm
	grid.Body.FontSizeUnit = "Q"
	grid.Body.LayoutMode = LayoutModeGrid
	grid.Body.CharsPerLine = 40
	grid.Body.LinesPerPage = 16
	mg := ComputeBodyMetrics(grid)
	if !mg.Valid || !mg.IsGridMode {
		t.Fatalf("expected valid 40x16 grid metrics, got %+v", mg)
	}
	if mg.CharsPerLine != 40 || mg.LinesPerPage != 16 || mg.MaxCharsPerPage != 640 {
		t.Fatalf("40x16x1 metrics mismatch: %+v", mg)
	}
	// lineMeasure = 128mm, 40 * 2.5 = 100mm -> letter-spacing = (128-100)/40 = 0.7mm.
	if math.Abs(mg.LetterSpacingMm-0.7) > 0.002 {
		t.Fatalf("LetterSpacingMm = %v, want 0.7", mg.LetterSpacingMm)
	}
	// blockMeasure = 105 - 26 = 79mm -> lineFeed = floor(79/16*1000)/1000 = 4.937mm.
	if math.Abs(mg.LineFeedMm-4.937) > 0.002 {
		t.Fatalf("LineFeedMm = %v, want 4.937", mg.LineFeedMm)
	}

	// 3. Impossible grid specification reports clear reasons.
	impossible := grid
	impossible.Body.CharsPerLine = 80 // 80 * 2.5 = 200mm > 128mm
	impossible.Body.LinesPerPage = 50 // 50 * 2.5 = 125mm > 79mm
	mi := ComputeBodyMetrics(impossible)
	if mi.Valid || len(mi.Issues) < 2 {
		t.Fatalf("expected 2 physical feasibility issues, got %+v", mi)
	}

	// 4. Grid mode emits line-grid heading margins (行取り) before explicit heading overrides.
	src := CreateLoadedSource("ch1.md", "ch1.md", "# 見出し1\n段落。\n## 見出し2\n段落。\n### 見出し3\n段落。", 0)
	gridDoc, err := CreateLinkedDocument(Job{Format: FormatPDF, Title: "行取り", Sources: []SourceFile{src.SourceFile}, Layout: grid}, []LoadedSource{src})
	if err != nil {
		t.Fatal(err)
	}
	gridHTML := BuildVivliostyleHTML(gridDoc, "/")
	// LineFeedMm = 4.937 -> h1,h2: 6.171mm / 3.703mm (sum 9.874 = 2*4.937), h3-h6: 3.456mm / 1.481mm (sum 4.937).
	wantH12 := "h1, h2 { margin-block: 6.171mm 3.703mm; }"
	wantH36 := "h3, h4, h5, h6 { margin-block: 3.456mm 1.481mm; }"
	if !strings.Contains(gridHTML, wantH12) || !strings.Contains(gridHTML, wantH36) {
		t.Fatalf("grid HTML missing gyodori heading rules:\n%s", gridHTML)
	}
	customBefore := 2.0
	gridCustom := grid
	gridCustom.Headings = &HeadingStylesLayout{
		Chapter: HeadingStyle{SpaceBeforeEm: &customBefore},
	}
	gridCustomDoc, err := CreateLinkedDocument(Job{Format: FormatPDF, Title: "行取り上書き", Sources: []SourceFile{src.SourceFile}, Layout: gridCustom}, []LoadedSource{src})
	if err != nil {
		t.Fatal(err)
	}
	gridCustomHTML := BuildVivliostyleHTML(gridCustomDoc, "/")
	idxGrid := strings.Index(gridCustomHTML, wantH12)
	idxCustom := strings.Index(gridCustomHTML, "h1 { margin-block-start: 2em; }")
	if idxGrid < 0 || idxCustom < 0 || idxCustom <= idxGrid {
		t.Fatalf("explicit heading rule must appear after grid default (grid=%d, custom=%d)", idxGrid, idxCustom)
	}
}

func TestBleedMaintainsContentAreaAndExpandsPDFSheet(t *testing.T) {
	base := DefaultLayout()
	base.Page.Size = PageA6 // 105x148
	base.Page.BleedMm = 0

	bleed := base
	bleed.Page.BleedMm = 3

	w0, h0 := ResolvePDFPageDimensions(base)
	w3, h3 := ResolvePDFPageDimensions(bleed)
	if w0 != 105 || h0 != 148 {
		t.Fatalf("0mm bleed dims = %.1fx%.1f, want 105x148", w0, h0)
	}
	if w3 != 111 || h3 != 154 {
		t.Fatalf("3mm bleed dims = %.1fx%.1f, want 111x154", w3, h3)
	}
	m0 := ComputeBodyMetrics(base)
	m3 := ComputeBodyMetrics(bleed)
	if m0.ContentWidthMm != m3.ContentWidthMm || m0.ContentHeightMm != m3.ContentHeightMm ||
		m0.CharsPerLine != m3.CharsPerLine || m0.LinesPerPage != m3.LinesPerPage {
		t.Fatalf("bleed changed content area: 0mm=%+v 3mm=%+v", m0, m3)
	}

	src := CreateLoadedSource("ch1.md", "ch1.md", "# 第一章\n本文テスト。", 0)
	doc3, err := CreateLinkedDocument(Job{Format: FormatPDF, Title: "塗り足し", Sources: []SourceFile{src.SourceFile}, Layout: bleed}, []LoadedSource{src})
	if err != nil {
		t.Fatal(err)
	}
	html3 := BuildVivliostyleHTML(doc3, "/")
	if !strings.Contains(html3, "size: 111mm 154mm;") {
		t.Fatalf("expected 111mm 154mm page size in CSS:\n%s", html3)
	}
	// Default margins (top 18, bottom 16, inner 20, outer 14) + 3mm bleed -> top 21, bottom 19, inner 23, outer 17.
	if !strings.Contains(html3, "margin-top: 21mm;") || !strings.Contains(html3, "margin-bottom: 19mm;") ||
		!strings.Contains(html3, "@page :left { margin-left: 17mm; margin-right: 23mm; }") ||
		!strings.Contains(html3, "@page :right { margin-left: 23mm; margin-right: 17mm; }") {
		t.Fatalf("bleed did not offset page margins to preserve content area:\n%s", html3)
	}
}

func TestCustomFontHeadingsColophonAndNonInterference(t *testing.T) {
	before := 1.2
	after := 1.8
	layout := DefaultLayout()
	layout.Body.FontFamily = "BIZ UDMincho"
	layout.Page.BleedMm = 3
	layout.Body.LetterSpacingMm = 0.2
	layout.Body.LineFeedMm = 5.5
	layout.Headings = &HeadingStylesLayout{
		Chapter: HeadingStyle{
			FontFamily:    "Yu Gothic",
			SizeEm:        1.8,
			Align:         "center",
			SpaceBeforeEm: &before,
			SpaceAfterEm:  &after,
			ChapterPage:   true,
		},
		Subheading: HeadingStyle{
			SizeEm: 1.3,
			Align:  "start",
		},
	}
	layout.FrontMatter.Toc.Enabled = true
	layout.FrontMatter.Toc.Depth = "2"
	layout.Colophon.Enabled = true

	// Round-trip through JSON preset storage and WithFrontMatterDefaults.
	raw, err := json.Marshal(SavedPreset{Name: "装丁プリセット", Layout: layout})
	if err != nil {
		t.Fatal(err)
	}
	var reloaded SavedPreset
	if err := json.Unmarshal(raw, &reloaded); err != nil {
		t.Fatal(err)
	}
	norm := WithFrontMatterDefaults(reloaded.Layout)
	if norm.Body.FontFamily != "BIZ UDMincho" {
		t.Fatalf("custom font lost after normalization: got %q", norm.Body.FontFamily)
	}
	if norm.Page.BleedMm != 3 || norm.Body.LetterSpacingMm != 0.2 || norm.Body.LineFeedMm != 5.5 {
		t.Fatalf("spacing/bleed lost after round-trip: %+v", norm)
	}
	if norm.Headings == nil || norm.Headings.Chapter.FontFamily != "Yu Gothic" || norm.Headings.Chapter.SizeEm != 1.8 ||
		norm.Headings.Chapter.Align != "center" || !norm.Headings.Chapter.ChapterPage ||
		norm.Headings.Chapter.SpaceBeforeEm == nil || *norm.Headings.Chapter.SpaceBeforeEm != 1.2 ||
		norm.Headings.Chapter.SpaceAfterEm == nil || *norm.Headings.Chapter.SpaceAfterEm != 1.8 {
		t.Fatalf("headings lost after round-trip: %+v", norm.Headings)
	}
	if !norm.Colophon.Enabled {
		t.Fatal("colophon enabled lost after round-trip")
	}

	src := CreateLoadedSource("ch1.md", "ch1.md", "# 第一章\n## 第一節\n本文です。", 0)
	doc, err := CreateLinkedDocument(Job{
		Format:  FormatPDF,
		Title:   "試験小説",
		Sources: []SourceFile{src.SourceFile},
		Layout:  norm,
		Colophon: &ColophonContent{
			Title:     "試験小説 改訂版",
			Author:    "山田太郎",
			IssueDate: "2026年12月29日 初版発行",
			Publisher: "テスト文庫",
			Printer:   "サンプル印刷株式会社",
			Note:      "無断転載を禁じます。\n感想をお待ちしています。",
		},
	}, []LoadedSource{src})
	if err != nil {
		t.Fatal(err)
	}
	// Colophon must NOT appear in TOC entries.
	for _, entry := range doc.FrontMatter.Toc.Entries {
		if strings.Contains(entry.Label, "奥付") || strings.Contains(entry.Label, "改訂版") {
			t.Fatalf("colophon leaked into TOC: %+v", doc.FrontMatter.Toc.Entries)
		}
	}
	html := BuildVivliostyleHTML(doc, "/", VivliostyleOptions{UseSystemFonts: true, FallbackFontFamily: "Yu Mincho"})
	for _, want := range []string{
		`font-family: "BIZ UDMincho", "Yu Mincho"`,
		`letter-spacing: 0.2mm;`,
		`line-height: 5.5mm;`,
		`h1 { font-family: "Yu Gothic"`,
		`font-size: 1.8em; text-align: center; margin-block-start: 1.2em; margin-block-end: 1.8em; break-before: page; break-after: page; }`,
		`class="then-colophon"`,
		`試験小説 改訂版`,
		`2026年12月29日 初版発行`,
		`サンプル印刷株式会社`,
		`無断転載を禁じます。<br>感想をお待ちしています。`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Vivliostyle HTML missing %q", want)
		}
	}

	// Verify PDF-specific settings (bleed, colophon, headings, spacing) do NOT alter DOCX or Submission output.
	baseLayout := DefaultLayout()
	baseLayout.FrontMatter.Toc.Enabled = true
	baseLayout.FrontMatter.Toc.Depth = "2"
	docBase, err := CreateLinkedDocument(Job{Format: FormatDOCX, Title: "試験小説", Sources: []SourceFile{src.SourceFile}, Layout: baseLayout}, []LoadedSource{src})
	if err != nil {
		t.Fatal(err)
	}
	docWithPDFOpts, err := CreateLinkedDocument(Job{Format: FormatDOCX, Title: "試験小説", Sources: []SourceFile{src.SourceFile}, Layout: norm, Colophon: &ColophonContent{Title: "奥付"}}, []LoadedSource{src})
	if err != nil {
		t.Fatal(err)
	}
	docxA, err := GenerateDocx(docBase)
	if err != nil {
		t.Fatal(err)
	}
	docxB, err := GenerateDocx(docWithPDFOpts)
	if err != nil {
		t.Fatal(err)
	}
	// Compare word/document.xml and word/styles.xml (ignoring timestamp in core.xml).
	for _, entry := range []string{"word/document.xml", "word/styles.xml", "word/settings.xml"} {
		a := readDocxEntry(t, docxA, entry)
		b := readDocxEntry(t, docxB, entry)
		if !bytes.Equal([]byte(a), []byte(b)) {
			t.Errorf("PDF-specific settings altered DOCX %s:\n%s", entry, firstDiff(b, a))
		}
	}
}
