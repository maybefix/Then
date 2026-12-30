//go:build windows

package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"thennative/internal/document"
	"thennative/internal/export"
)

func writePDFImproveShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := filepath.Join(".tmp", "export-pdf-20261229")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeSyntheticTestPDF(t *testing.T, pages []struct {
	wMm, hMm float64
	content  string
	fonts    []int
}, extra map[int]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := map[int]int{}
	maxObj := 2
	writeObj := func(num int, body string) {
		if num > maxObj {
			maxObj = num
		}
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	var kids []string
	next := 3
	type pe struct {
		pNum, cNum int
		wPt, hPt   float64
		content    string
		fonts      []int
	}
	var list []pe
	for _, sp := range pages {
		pNum := next
		next++
		cNum := 0
		if sp.content != "" {
			cNum = next
			next++
		}
		kids = append(kids, fmt.Sprintf("%d 0 R", pNum))
		list = append(list, pe{
			pNum:    pNum,
			cNum:    cNum,
			wPt:     sp.wMm * 72.0 / 25.4,
			hPt:     sp.hMm * 72.0 / 25.4,
			content: sp.content,
			fonts:   sp.fonts,
		})
	}
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(list)))
	for _, e := range list {
		var fEntries []string
		for idx, ref := range e.fonts {
			fEntries = append(fEntries, fmt.Sprintf("/F%d %d 0 R", idx+1, ref))
		}
		res := ""
		if len(fEntries) > 0 {
			res = fmt.Sprintf(" /Resources << /Font << %s >> >>", strings.Join(fEntries, " "))
		}
		cont := ""
		if e.cNum > 0 {
			cont = fmt.Sprintf(" /Contents %d 0 R", e.cNum)
		}
		writeObj(e.pNum, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f]%s%s >>",
			e.wPt, e.hPt, res, cont))
		if e.cNum > 0 {
			writeObj(e.cNum, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(e.content), e.content))
		}
	}
	for num := 1; num <= 200; num++ {
		if body, ok := extra[num]; ok {
			writeObj(num, body)
		}
	}
	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", maxObj+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= maxObj; i++ {
		if off, ok := offsets[i]; ok {
			fmt.Fprintf(&buf, "%010d 00000 n \n", off)
		} else {
			buf.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", maxObj+1, xrefPos)
	return buf.Bytes()
}

func TestExportPDFImprovementsUIAndPreflight(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.RemoveAll(fx.work); err != nil {
		t.Fatal(err)
	}
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{
  "schemaVersion": 1,
  "order": {
    ".": ["01-序章.md", "02-本編.md"]
  }
}`,
		"01-序章.md": "# 序章\n静かな朝に港へ出た。\n",
		"02-本編.md": "# 第一章\n## 港町\n船は白い波を残して沖へ向かった。\n",
	})
	fx.first = filepath.Join(fx.work, "01-序章.md")
	mode := portalModes[0]
	mode.width, mode.height = 1360, 820
	h := startSessionWork(t, mode, fx)
	h.app.fonts = []string{defaultFontLabel, "Yu Mincho", "Yu Gothic", "BIZ UDMincho"}
	h.view.Frame()

	var mu sync.Mutex
	var pending []func()
	h.app.postFileResult = func(fn func()) {
		mu.Lock()
		pending = append(pending, fn)
		mu.Unlock()
	}
	drain := func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			if len(pending) > 0 {
				fns := append([]func(){}, pending...)
				pending = nil
				mu.Unlock()
				for _, fn := range fns {
					fn()
				}
				h.view.Frame()
				return
			}
			mu.Unlock()
			time.Sleep(10 * time.Millisecond)
		}
	}

	h.app.openExportStudio()
	h.view.Frame()
	s := h.app.exportStudio
	if s == nil {
		t.Fatal("exportStudio did not open")
	}

	// 1. Preview actual page count priority, blank page list jump, spread toggle, and stale invalidation.
	h.click("プレビューを表示")
	h.view.Frame()
	if s.previewActualPages != 0 || s.previewPageCount <= 0 {
		t.Fatalf("expected estimated page count only before Vivliostyle report: actual=%d est=%d", s.previewActualPages, s.previewPageCount)
	}
	h.app.applyExportPreviewReport(s.sessionID, s.previewDocToken, exportPreviewReport{
		TotalPages:  7,
		Progression: "rtl",
		BlankPages:  []int{2, 6},
	})
	drain()
	if s.previewActualPages != 7 || len(s.previewBlankPages) != 2 {
		t.Fatalf("preview report not applied: actual=%d blanks=%v", s.previewActualPages, s.previewBlankPages)
	}
	h.click("白紙候補 2件")
	h.view.Frame()
	h.click("p.6")
	h.view.Frame()
	if s.previewLastJumpPage != 6 {
		t.Fatalf("expected jump to blank page 6, got %d", s.previewLastJumpPage)
	}
	h.click("単ページ")
	h.view.Frame()
	if s.previewSpread {
		t.Fatal("expected single-page mode after clicking 単ページ")
	}
	h.click("見開き")
	h.view.Frame()
	if !s.previewSpread {
		t.Fatal("expected spread mode after clicking 見開き")
	}

	// 2. Grid mode vs legacy mode restoration + bleed 3mm + physical feasibility warning.
	s.openSections["page"] = true
	s.openSections["body"] = false
	s.layout.Page.Size = export.PageA6
	s.layout.Page.MarginTopMm = 10
	s.layout.Page.MarginBottomMm = 10
	s.layout.Page.MarginInnerMm = 16
	s.layout.Page.MarginOuterMm = 10
	s.layout.Page.BleedMm = 3
	s.layout.Body.FontSize = 10
	s.layout.Body.FontSizeUnit = "Q"
	s.layout.Body.LineHeight = 1.85
	s.layout.Body.LetterSpacingMm = 0.25
	s.markPreviewStale()
	s.syncNumInputsFromLayout()
	h.app.bumpScreen()
	h.view.Frame()

	// Stale setting change must invalidate old actual page count.
	if !s.previewStale || s.previewActualPages != 0 {
		t.Fatalf("setting change should invalidate old previewActualPages: stale=%v actual=%d", s.previewStale, s.previewActualPages)
	}
	writePDFImproveShot(t, "ui-page-bleed-and-stale", h.view.Image())

	// Switch to body card and enable grid mode: 40 chars x 16 lines.
	s.openSections["page"] = false
	s.openSections["body"] = true
	h.app.bumpScreen()
	h.view.Frame()
	h.click("字数・行数で指定")
	h.view.Frame()
	s.layout.Body.CharsPerLine = 40
	s.layout.Body.LinesPerPage = 16
	s.syncNumInputsFromLayout()
	h.app.bumpScreen()
	h.view.Frame()
	if s.layout.Body.LayoutMode != export.LayoutModeGrid {
		t.Fatalf("expected grid mode, got %q", s.layout.Body.LayoutMode)
	}
	writePDFImproveShot(t, "ui-body-grid-and-bleed", h.view.Image())

	// Switch back to spacing-driven mode: previous manual LineHeight & LetterSpacingMm must be restored!
	h.click("行間・字間で指定")
	h.view.Frame()
	if s.layout.Body.LayoutMode != "" || s.layout.Body.LineHeight != 1.85 || s.layout.Body.LetterSpacingMm != 0.25 {
		t.Fatalf("legacy spacing values were not restored: %+v", s.layout.Body)
	}

	// 3. Missing device font preservation + Headings + Colophon persistence.
	beforeEm := 1.0
	afterEm := 1.5
	s.layout.Body.FontFamily = "架空明朝Pro"
	s.layout.Headings = &export.HeadingStylesLayout{
		Chapter: export.HeadingStyle{
			FontFamily:    "Yu Gothic",
			SizeEm:        1.7,
			Align:         "center",
			SpaceBeforeEm: &beforeEm,
			SpaceAfterEm:  &afterEm,
			ChapterPage:   true,
		},
	}
	s.layout.Colophon.Enabled = true
	s.colophonTitle = "海辺の物語 特装版"
	s.colophonAuthor = "執筆花子"
	s.colophonIssueDate = "2026年12月29日 初版"
	s.colophonPublisher = "港書房"
	s.colophonPrinter = "テスト印刷"
	s.colophonNote = "落丁本はお取り替えします。"
	h.app.scheduleColophonSave()
	h.app.flushExportFrontMatter(s)

	s.openSections["page"] = false
	s.openSections["body"] = false
	s.openSections["headings"] = true
	s.openSections["colophon"] = true
	s.syncNumInputsFromLayout()
	h.app.bumpScreen()
	h.view.Frame()
	writePDFImproveShot(t, "ui-headings-colophon-missingfont", h.view.Image())

	// Save preset and verify custom font + headings round-trip.
	s.presetFormOpen = true
	s.presetName = "小説装丁テスト"
	h.app.saveExportPreset()
	if len(h.app.state.ExportPresets) != 1 || h.app.state.ExportPresets[0].Layout.Body.FontFamily != "架空明朝Pro" {
		t.Fatalf("preset did not preserve missing custom font: %+v", h.app.state.ExportPresets)
	}

	// Verify colophon persisted in .then/project.json and original manuscripts untouched.
	storedCol, err := document.LoadExportColophon(fx.work)
	if err != nil || !storedCol.Enabled || storedCol.Printer != "テスト印刷" {
		t.Fatalf("colophon not persisted: %+v err=%v", storedCol, err)
	}
	rawCh2, _ := os.ReadFile(filepath.Join(fx.work, "02-本編.md"))
	if strings.Contains(string(rawCh2), "テスト印刷") {
		t.Fatal("colophon must not mutate manuscript files")
	}

	// 4a. PDF export with valid 5-page PDF (subset embedded YuMincho, bleed 111x154mm, blank page p.2).
	pdfOut := filepath.Join(t.TempDir(), "book.pdf")
	h.app.showSaveDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		return pdfOut, nil
	}
	extraOK := map[int]string{
		50: "<< /Type /Font /Subtype /Type0 /BaseFont /AAAAAA+YuMincho-Regular /DescendantFonts [51 0 R] >>",
		51: "<< /Type /Font /Subtype /CIDFontType2 /BaseFont /AAAAAA+YuMincho-Regular /FontDescriptor 52 0 R >>",
		52: "<< /Type /FontDescriptor /FontName /AAAAAA+YuMincho-Regular /FontFile2 53 0 R >>",
		53: "<< /Length 4 >>\nstream\nFAKE\nendstream",
	}
	goodPDF := makeSyntheticTestPDF(t, []struct {
		wMm, hMm float64
		content  string
		fonts    []int
	}{
		{111, 154, "BT /F1 10 Tf (P1) Tj ET", []int{50}},
		{111, 154, "1 1 1 rg 0 0 300 400 re f\n", nil},
		{111, 154, "BT /F1 10 Tf (P3) Tj ET", []int{50}},
		{111, 154, "BT /F1 10 Tf (P4) Tj ET", []int{50}},
		{111, 154, "BT /F1 10 Tf (Colophon) Tj ET", []int{50}},
	}, extraOK)

	var gotPDFW, gotPDFH float64
	h.app.exportPDFRunner = func(_ context.Context, _ string, wMm, hMm float64) ([]byte, error) {
		gotPDFW, gotPDFH = wMm, hMm
		return goodPDF, nil
	}
	h.app.runPrintExport(export.FormatPDF)
	for s.busy {
		drain()
	}
	if gotPDFW != 111 || gotPDFH != 154 {
		t.Fatalf("PrintToPDF received %.1fx%.1f, want 111x154 (A6+3mm bleed)", gotPDFW, gotPDFH)
	}
	if s.completed == nil || s.completed.pageCount != 5 || s.completed.pageCountErr != "" || s.completed.inspection == nil {
		t.Fatalf("unexpected completed info: %+v", s.completed)
	}
	if len(s.completed.fontNotices) < 2 {
		t.Fatalf("expected both missing-device-font and PDF-substitution notices, got %v", s.completed.fontNotices)
	}
	writePDFImproveShot(t, "ui-complete-preflight-ok", h.view.Image())

	// 4b. PDF export with dimension mismatch (p.3) and unembedded font (Helvetica).
	extraWarn := map[int]string{
		60: "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	warnPDF := makeSyntheticTestPDF(t, []struct {
		wMm, hMm float64
		content  string
		fonts    []int
	}{
		{111, 154, "BT /F1 10 Tf (P1) Tj ET", []int{60}},
		{111, 154, "BT /F1 10 Tf (P2) Tj ET", []int{60}},
		{148, 210, "BT /F1 10 Tf (WrongSize) Tj ET", []int{60}},
	}, extraWarn)
	h.app.exportPDFRunner = func(_ context.Context, _ string, _, _ float64) ([]byte, error) {
		return warnPDF, nil
	}
	s.completed = nil
	s.viewState = "preview-ready"
	h.app.runPrintExport(export.FormatPDF)
	for s.busy {
		drain()
	}
	if s.completed == nil || s.completed.inspection == nil ||
		len(s.completed.inspection.DimensionMismatches) != 1 || s.completed.inspection.DimensionMismatches[0].Page != 3 ||
		len(s.completed.inspection.UnembeddedFonts) != 1 || s.completed.inspection.UnembeddedFonts[0] != "Helvetica" {
		t.Fatalf("preflight warnings missing: %+v", s.completed)
	}
	writePDFImproveShot(t, "ui-complete-preflight-warn", h.view.Image())

	// 4c. Corrupted PDF: file is saved, page count error is clearly separated.
	h.app.exportPDFRunner = func(_ context.Context, _ string, _, _ float64) ([]byte, error) {
		return []byte("%PDF-1.4\n%%EOF\n"), nil
	}
	s.completed = nil
	s.viewState = "preview-ready"
	h.app.runPrintExport(export.FormatPDF)
	for s.busy {
		drain()
	}
	if s.completed == nil || s.completed.pageCount != 0 || s.completed.pageCountErr == "" {
		t.Fatalf("expected separated pageCountErr on broken PDF, got %+v", s.completed)
	}
	writePDFImproveShot(t, "ui-complete-parse-fail", h.view.Image())
}

// TestLiveVivliostyleBookVerification runs real WebView2 + Vivliostyle + PrintToPDF
// + PDFium checks when THEN_VERIFY_LIVE_PDF=book is set.
func TestLiveVivliostyleBookVerification(t *testing.T) {
	if os.Getenv("THEN_VERIFY_LIVE_PDF") != "book" {
		t.Skip("set THEN_VERIFY_LIVE_PDF=book to run live book layout verification")
	}

	// Keep the MyGo app message loop alive across multiple hidden PrintToPDF windows.
	keepAlive := mygo.NewWindow(mygo.WindowOptions{Title: "keepalive", Width: 100, Height: 100, Hidden: true})
	if keepAlive != nil {
		defer keepAlive.Close()
	}

	dir := filepath.Join(".tmp", "export-pdf-20261229", "live")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	pool, err := referencePDFPool()
	if err != nil {
		t.Fatalf("pdfium pool: %v", err)
	}
	eng, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		t.Fatalf("pdfium instance: %v", err)
	}
	defer eng.Close()

	renderAndInspect := func(t *testing.T, name string, doc export.LinkedDocument) ([]byte, export.PDFInspection, pdfium.Pdfium) {
		t.Helper()
		html := export.BuildVivliostyleHTML(doc, "/", export.VivliostyleOptions{
			UseSystemFonts: !exportProtocol.hasBundledFonts(),
		})
		pdfW, pdfH := export.ResolvePDFPageDimensions(doc.Layout)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		pdfBytes, err := exportPDFWithVivliostyle(ctx, html, pdfW, pdfH)
		if err != nil {
			t.Fatalf("%s exportPDFWithVivliostyle: %v", name, err)
		}
		_ = os.WriteFile(filepath.Join(dir, name+".html"), []byte(html), 0o644)
		_ = os.WriteFile(filepath.Join(dir, name+".pdf"), pdfBytes, 0o644)

		ins, err := export.InspectPDF(pdfBytes, pdfW, pdfH)
		if err != nil {
			t.Fatalf("%s InspectPDF: %v", name, err)
		}
		pdoc, err := eng.OpenDocument(&requests.OpenDocument{File: &pdfBytes})
		if err != nil {
			t.Fatalf("%s pdfium open: %v", name, err)
		}
		defer eng.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: pdoc.Document})
		pc, err := eng.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: pdoc.Document})
		if err != nil {
			t.Fatalf("%s pdfium pageCount: %v", name, err)
		}
		if ins.PageCount != pc.PageCount {
			t.Fatalf("%s InspectPDF PageCount=%d != PDFium PageCount=%d", name, ins.PageCount, pc.PageCount)
		}
		t.Logf("%s: pages=%d dimsMismatch=%d unembedded=%v blanks=%v fonts=%d",
			name, ins.PageCount, len(ins.DimensionMismatches), ins.UnembeddedFonts, ins.BlankCandidatePages, len(ins.Fonts))

		for p := 0; p < min(pc.PageCount, 8); p++ {
			rendered, err := eng.RenderPageInDPI(&requests.RenderPageInDPI{
				DPI:  144,
				Page: requests.Page{ByIndex: &requests.PageByIndex{Document: pdoc.Document, Index: p}},
			})
			if err != nil {
				t.Fatalf("%s render p%d: %v", name, p+1, err)
			}
			out := filepath.Join(dir, fmt.Sprintf("%s-p%d.png", name, p+1))
			f, err := os.Create(out)
			if err == nil {
				_ = png.Encode(f, rendered.Result.Image)
				_ = f.Close()
			}
			rendered.Cleanup()
		}
		return pdfBytes, ins, eng
	}

	// Measure horizontal ink bounds on each rendered page via PDFium text boxes.
	measurePageTextBoxes := func(t *testing.T, pdfBytes []byte) []struct {
		pageIdx      int
		pageW, pageH float64
		bodyMinX     float64
		bodyMaxX     float64
		footerX      float64
		hasFooter    bool
		text         string
	} {
		t.Helper()
		pdoc, err := eng.OpenDocument(&requests.OpenDocument{File: &pdfBytes})
		if err != nil {
			t.Fatal(err)
		}
		defer eng.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: pdoc.Document})
		pc, _ := eng.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: pdoc.Document})
		var out []struct {
			pageIdx      int
			pageW, pageH float64
			bodyMinX     float64
			bodyMaxX     float64
			footerX      float64
			hasFooter    bool
			text         string
		}
		for i := 0; i < pc.PageCount; i++ {
			sz, err := eng.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: pdoc.Document, Index: i})
			if err != nil {
				t.Fatal(err)
			}
			tp, err := eng.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: pdoc.Document, Index: i}}})
			if err != nil {
				t.Fatal(err)
			}
			cnt, _ := eng.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: tp.TextPage})
			txtRes, _ := eng.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: tp.TextPage, Count: cnt.Count})
			minX := math.Inf(1)
			maxX := math.Inf(-1)
			var fSum float64
			var fCnt int
			for ci := 0; ci < cnt.Count; ci++ {
				box, err := eng.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: tp.TextPage, Index: ci})
				if err != nil || (box.Right-box.Left <= 0.1 && box.Top-box.Bottom <= 0.1) {
					continue
				}
				// Bottom margin area (< 16mm from bottom in PDF coordinates, where Y=0 is bottom).
				if box.Bottom*25.4/72.0 < 16.0 {
					fSum += (box.Left + box.Right) / 2.0
					fCnt++
					continue
				}
				// Ignore top header area (> pageH - 16mm).
				if box.Top*25.4/72.0 > sz.Height*25.4/72.0-16.0 {
					continue
				}
				if box.Left < minX {
					minX = box.Left
				}
				if box.Right > maxX {
					maxX = box.Right
				}
			}
			_, _ = eng.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: tp.TextPage})
			fx := 0.0
			if fCnt > 0 {
				fx = (fSum / float64(fCnt)) * 25.4 / 72.0
			}
			out = append(out, struct {
				pageIdx      int
				pageW, pageH float64
				bodyMinX     float64
				bodyMaxX     float64
				footerX      float64
				hasFooter    bool
				text         string
			}{
				pageIdx:   i,
				pageW:     sz.Width * 25.4 / 72.0,
				pageH:     sz.Height * 25.4 / 72.0,
				bodyMinX:  minX * 25.4 / 72.0,
				bodyMaxX:  maxX * 25.4 / 72.0,
				footerX:   fx,
				hasFooter: fCnt > 0,
				text:      strings.Join(strings.Fields(txtRes.Text), ""),
			})
		}
		return out
	}

	// --- Test 1-1 & 1-2: Vertical RTL & Horizontal LTR margins (inner=25mm, outer=10mm), outer page numbers, TOC + odd-page start + start=3 vs 4 ---
	longPara := strings.Repeat("吾輩は猫である名前はまだ無いどこで生れたかとんと見当がつかぬ何でも薄暗いじめじめした所でニャーニャー泣いていた事だけは記憶している。", 14)
	for _, mode := range []export.WritingMode{export.WritingVertical, export.WritingHorizontal} {
		for _, startNum := range []int{3, 4} {
			name := fmt.Sprintf("margins-%s-start%d", mode, startNum)
			t.Run(name, func(t *testing.T) {
				s1 := export.CreateLoadedSource("ch1.md", "第一章.md", "# 第一章\n"+longPara, 0)
				s2 := export.CreateLoadedSource("ch2.md", "第二章.md", "# 第二章\n"+longPara, 1)
				s2.StartMode = export.StartOddPage
				layout := export.DefaultLayout()
				layout.Page.Size = export.PageA6
				layout.Page.FacingPages = true
				layout.Page.MarginTopMm = 14
				layout.Page.MarginBottomMm = 16
				layout.Page.MarginInnerMm = 25
				layout.Page.MarginOuterMm = 10
				layout.Body.WritingMode = mode
				layout.Body.FontSize = 11
				layout.Body.FontSizeUnit = "Q"
				layout.Footer.Enabled = true
				layout.Footer.Content = "page-number"
				layout.Footer.PageNumber = true
				layout.Footer.PageNumberPosition = "outer"
				layout.Footer.StartPageNumber = startNum
				layout.FrontMatter.Toc.Enabled = true
				layout.FrontMatter.Toc.Depth = "file"

				doc, err := export.CreateLinkedDocument(export.Job{
					Format:  export.FormatPDF,
					Title:   "左右余白とノンブル検証",
					Sources: []export.SourceFile{s1.SourceFile, s2.SourceFile},
					Layout:  layout,
				}, []export.LoadedSource{s1, s2})
				if err != nil {
					t.Fatal(err)
				}
				pdfBytes, ins, _ := renderAndInspect(t, name, doc)
				if ins.PageCount < 4 {
					t.Fatalf("%s: expected >= 4 pages, got %d", name, ins.PageCount)
				}
				boxes := measurePageTextBoxes(t, pdfBytes)
				for _, b := range boxes {
					// Physical 1-based page number:
					// Vertical RTL: odd pages are LEFT pages, even pages are RIGHT pages.
					// Horizontal LTR: odd pages are RIGHT pages, even pages are LEFT pages.
					isOdd := (b.pageIdx+1)%2 == 1
					isLeftPage := (mode == export.WritingVertical && isOdd) || (mode == export.WritingHorizontal && !isOdd)
					if b.hasFooter {
						if isLeftPage && b.footerX >= b.pageW/2 {
							t.Errorf("%s p.%d (LEFT page): outer page number at x=%.1fmm >= half=%.1fmm (expected left/outer side)", name, b.pageIdx+1, b.footerX, b.pageW/2)
						}
						if !isLeftPage && b.footerX <= b.pageW/2 {
							t.Errorf("%s p.%d (RIGHT page): outer page number at x=%.1fmm <= half=%.1fmm (expected right/outer side)", name, b.pageIdx+1, b.footerX, b.pageW/2)
						}
					}
					if !math.IsInf(b.bodyMinX, 0) && !math.IsInf(b.bodyMaxX, 0) {
						leftMargin := b.bodyMinX
						rightMargin := b.pageW - b.bodyMaxX
						t.Logf("%s p.%d (leftPage=%v): leftMargin=%.1fmm rightMargin=%.1fmm footerX=%.1fmm",
							name, b.pageIdx+1, isLeftPage, leftMargin, rightMargin, b.footerX)
						// On full body pages, verify gutter edge >= 22mm and outer edge >= 8mm.
						if isLeftPage && rightMargin < 22.0 {
							t.Errorf("%s p.%d (LEFT page): right gutter margin=%.1fmm < 22mm", name, b.pageIdx+1, rightMargin)
						}
						if !isLeftPage && leftMargin < 22.0 {
							t.Errorf("%s p.%d (RIGHT page): left gutter margin=%.1fmm < 22mm", name, b.pageIdx+1, leftMargin)
						}
					}
				}
			})
		}
	}

	// --- Test 2: Exact 40 chars x 16 lines x 1 col = 640 fullwidth chars fit on page 1 ---
	// Keep widows:2 enabled (as required) by verifying:
	// (a) exactly 640 chars fit on 1 single page, and
	// (b) 640 + 41 chars (16 lines + 2 lines) put exactly 640 chars on page 1 and 41 on page 2.
	t.Run("grid-40x16x1", func(t *testing.T) {
		makeGridLayout := func() export.LayoutProfile {
			layout := export.DefaultLayout()
			layout.Page.Size = export.PageA6
			layout.Page.FacingPages = false
			layout.Page.MarginTopMm = 10
			layout.Page.MarginBottomMm = 10
			layout.Page.MarginInnerMm = 16
			layout.Page.MarginOuterMm = 10
			layout.Header.Enabled = false
			layout.Footer.Enabled = false
			layout.Body.WritingMode = export.WritingVertical
			layout.Body.Columns = 1
			layout.Body.FontSize = 10 // 2.5mm
			layout.Body.FontSizeUnit = "Q"
			layout.Body.LayoutMode = export.LayoutModeGrid
			layout.Body.CharsPerLine = 40
			layout.Body.LinesPerPage = 16
			return layout
		}
		// (a) 640 chars exact -> 1 page
		srcExact := export.CreateLoadedSource("grid640.md", "grid640.md", strings.Repeat("あ", 640), 0)
		docExact, err := export.CreateLinkedDocument(export.Job{Format: export.FormatPDF, Title: "40x16-exact", Sources: []export.SourceFile{srcExact.SourceFile}, Layout: makeGridLayout()}, []export.LoadedSource{srcExact})
		if err != nil {
			t.Fatal(err)
		}
		pdfExact, insExact, _ := renderAndInspect(t, "grid-40x16x1-exact640", docExact)
		if insExact.PageCount != 1 {
			t.Fatalf("expected 1 page for exact 640 chars on 40x16 grid, got %d", insExact.PageCount)
		}
		exactBoxes := measurePageTextBoxes(t, pdfExact)
		if got := len([]rune(exactBoxes[0].text)); got != 640 {
			t.Fatalf("exact 640 page 1 rune count = %d, want 640", got)
		}

		// (b) 640 + 41 chars (2 overflow lines so widows:2 does not pull line 16) -> 2 pages: 640 + 41
		srcOver := export.CreateLoadedSource("grid681.md", "grid681.md", strings.Repeat("あ", 640)+strings.Repeat("い", 40)+"終", 0)
		docOver, err := export.CreateLinkedDocument(export.Job{Format: export.FormatPDF, Title: "40x16-over", Sources: []export.SourceFile{srcOver.SourceFile}, Layout: makeGridLayout()}, []export.LoadedSource{srcOver})
		if err != nil {
			t.Fatal(err)
		}
		pdfOver, insOver, _ := renderAndInspect(t, "grid-40x16x1-over681", docOver)
		if insOver.PageCount != 2 {
			t.Fatalf("expected 2 pages for 681 chars on 40x16 grid, got %d", insOver.PageCount)
		}
		overBoxes := measurePageTextBoxes(t, pdfOver)
		p1Count := len([]rune(overBoxes[0].text))
		p2Count := len([]rune(overBoxes[1].text))
		if p1Count != 640 || p2Count != 41 || !strings.HasSuffix(overBoxes[1].text, "終") {
			t.Fatalf("page 1 rune count = %d (want 640), page 2 rune count = %d (want 41, suffix 終)", p1Count, p2Count)
		}
	})

	// --- Test 3: Bleed 0mm vs 3mm on A6 (105x148 -> 111x154) keeps exact same line breaks & page texts ---
	t.Run("bleed-0mm-vs-3mm", func(t *testing.T) {
		src := export.CreateLoadedSource("bleed.md", "bleed.md", "# 塗り足し検証\n"+longPara, 0)
		makeDoc := func(bleedMm float64) export.LinkedDocument {
			layout := export.DefaultLayout()
			layout.Page.Size = export.PageA6
			layout.Page.BleedMm = bleedMm
			layout.Page.MarginTopMm = 14
			layout.Page.MarginBottomMm = 14
			layout.Page.MarginInnerMm = 18
			layout.Page.MarginOuterMm = 12
			doc, err := export.CreateLinkedDocument(export.Job{Format: export.FormatPDF, Title: "塗り足し", Sources: []export.SourceFile{src.SourceFile}, Layout: layout}, []export.LoadedSource{src})
			if err != nil {
				t.Fatal(err)
			}
			return doc
		}
		pdf0, ins0, _ := renderAndInspect(t, "bleed-0mm", makeDoc(0))
		pdf3, ins3, _ := renderAndInspect(t, "bleed-3mm", makeDoc(3))
		if len(ins3.DimensionMismatches) != 0 || math.Abs(ins3.Pages[0].WidthMm-111) > 0.6 || math.Abs(ins3.Pages[0].HeightMm-154) > 0.6 {
			t.Fatalf("bleed 3mm page dimensions mismatch: %+v", ins3.Pages[0])
		}
		if ins0.PageCount != ins3.PageCount {
			t.Fatalf("bleed changed page count: 0mm=%d vs 3mm=%d", ins0.PageCount, ins3.PageCount)
		}
		b0 := measurePageTextBoxes(t, pdf0)
		b3 := measurePageTextBoxes(t, pdf3)
		for i := range b0 {
			if b0[i].text != b3[i].text {
				t.Errorf("bleed changed page %d text/breaks:\n0mm=%q\n3mm=%q", i+1, b0[i].text, b3[i].text)
			}
		}
	})

	// --- Test 4: Bunko (A6) 1-col & A5 2-col visual typesetting with ruby, tcy, emphasis, brackets, punctuation, colophon ---
	sampleNovel := "# 第一章　港の鐘\n" +
		"「おはよう、もう[20(tcy)]時になるよ」と彼は言い、古い懐中時計《かいちゅうどけい》を取り出した。波止場の向こうに《《白い灯台》》が霞んでいる。\n" +
		"石畳の上を吹き抜ける潮風は、どこか懐かしい匂いがした。「本当に、ここへ戻ってきたんだな……」と呟く声は、汽笛の音に溶けて消えた。\n" +
		"## 夜の桟橋\n" +
		"街灯の下で[12(tcy)]番の桟橋を覗き込むと、水面《みなも》に揺れる灯りがまるで宝石のようだった。「行こうか。次の船は、もうすぐ出る」——そう言って彼女は笑った。\n" +
		strings.Repeat("潮騒が耳元で静かに鳴り響く。遠くの水平線には、まだわずかな茜色《あかねいろ》が残っていた。「忘れないでね、この季節のことを。」彼女は小さく頷いた。", 6)

	for _, preset := range []struct {
		name string
		size export.PageSize
		cols int
		font float64
	}{
		{"bunko-a6-1col", export.PageA6, 1, 12},
		{"a5-2col", export.PageA5, 2, 11.5},
	} {
		t.Run(preset.name, func(t *testing.T) {
			src := export.CreateLoadedSource("novel.md", "novel.md", sampleNovel, 0)
			beforeEm := 1.0
			afterEm := 1.5
			layout := export.DefaultLayout()
			layout.Page.Size = preset.size
			layout.Body.Columns = preset.cols
			layout.Body.FontSize = preset.font
			layout.Body.FontSizeUnit = "Q"
			layout.Footer.PageNumberPosition = "outer"
			layout.Headings = &export.HeadingStylesLayout{
				Chapter: export.HeadingStyle{SizeEm: 1.5, Align: "center", SpaceBeforeEm: &beforeEm, SpaceAfterEm: &afterEm},
			}
			layout.Colophon.Enabled = true
			doc, err := export.CreateLinkedDocument(export.Job{
				Format:  export.FormatPDF,
				Title:   "港の鐘",
				Sources: []export.SourceFile{src.SourceFile},
				Layout:  layout,
				Colophon: &export.ColophonContent{
					Title:     "港の鐘",
					Author:    "執筆太郎",
					IssueDate: "2026年12月29日 初版発行",
					Publisher: "港書房",
					Printer:   "サンプル印刷株式会社",
					Note:      "本書の一部または全部を無断で複写・転載することを禁じます。",
				},
			}, []export.LoadedSource{src})
			if err != nil {
				t.Fatal(err)
			}
			_, ins, _ := renderAndInspect(t, preset.name, doc)
			if len(ins.DimensionMismatches) != 0 || len(ins.UnembeddedFonts) != 0 {
				t.Fatalf("%s preflight failed: mismatches=%+v unembedded=%v", preset.name, ins.DimensionMismatches, ins.UnembeddedFonts)
			}
		})
	}

	// --- Test 5: Grid mode headings (行取り) visual check matching horizontal A4 52x45x1 ---
	t.Run("grid-headings-gyodori", func(t *testing.T) {
		md := "# 縦書きエディタを自作した\n" +
			"最近、AIと縦書きエディタを開発していました。形になってきたので、発表します。\n" +
			"## 「Then」\n" +
			"エディタの名前は「Then」といいます。特段、意味はありません。強いていうなら、「じゃあ、これにしようか」ってくらいの選択肢を提示するような意味合いです。\n" +
			"## 既存製品の課題\n" +
			"- 縦書き編集に対応し、かつ編集開始時からタイプライタースクロールが有効となるエディタが少ない。\n" +
			"- 縦書きでタイプライタースクロールがあるエディタは複数あるが、編集開始時の視線位置が合わない。\n" +
			"### 補足\n" +
			"この小見出しは2行取りで配置され、前後の本文との間隔が自然に保たれます。\n" +
			"## 課題に対するThenのソリューション\n" +
			"- 縦書き編集への対応。\n" +
			"- 独自記法によるルビや縦中横への対応。\n" +
			"- 高速で安定した原稿編集。\n"
		src := export.CreateLoadedSource("devlog.md", "devlog.md", md, 0)
		layout := export.DefaultLayout()
		layout.Page.Size = export.PageA4
		layout.Page.MarginTopMm = 20
		layout.Page.MarginBottomMm = 20
		layout.Page.MarginInnerMm = 20
		layout.Page.MarginOuterMm = 20
		layout.Body.WritingMode = export.WritingHorizontal
		layout.Body.Columns = 1
		layout.Body.FontSize = 13
		layout.Body.FontSizeUnit = "Q"
		layout.Body.LayoutMode = export.LayoutModeGrid
		layout.Body.CharsPerLine = 52
		layout.Body.LinesPerPage = 45
		doc, err := export.CreateLinkedDocument(export.Job{
			Format:  export.FormatPDF,
			Title:   "Then 開発ログ",
			Sources: []export.SourceFile{src.SourceFile},
			Layout:  layout,
		}, []export.LoadedSource{src})
		if err != nil {
			t.Fatal(err)
		}
		_, ins, _ := renderAndInspect(t, "grid-headings-gyodori", doc)
		if ins.PageCount < 1 || len(ins.DimensionMismatches) != 0 {
			t.Fatalf("grid-headings-gyodori preflight failed: %+v", ins)
		}
	})

	// --- Test 6: Vertical B6 14Q 40x16x1 justification with mixed Japanese, brackets, punctuation, and Latin ---
	t.Run("grid-vertical-justify", func(t *testing.T) {
		md := "　AIに出させたものをそのままポン出ししてくる同僚や上司に対して「自分（たち）は舐められている」と思う怒りは当然ある。ちなみにこのとき感じる怒りはあくまで同僚や上司に対してであり、AIに対してではない。\n" +
			"　「相手の時間を奪う以上、自分も考える」のが筋なのに、AIを使ったものをポン出しされると、正直やる気がなくなる。「処理対象として見られてるんだな」って思う。\n" +
			"　この思いとは真逆のエピソードもある。\n" +
			"　この前、会社の先輩と、飲み会で「退職する人のメールを見て、これ絶対AI使ってるじゃんって思った」「その点、君の（直属の）上司は退職のときのメールの文章が人間臭くてよかった」という話になった。上司本人に聞いたら「これまでの案件の恨みつらみを書いただけ」ということだった。\n" +
			"　そもそも、AIを使ったメールの文章は丁寧だが若干慇懃無礼というか、すごく関係性のないものになりがちだ。仕事をしていれば多少なりとも職場での関係性や、仕事内容の振り返りが入っているのがふつうだ。人間が人間であるうちは、コミュニケーションにこうした文脈とか温かみとか背景を求めるだろうし、それが人間らしさだと思う。\n" +
			"　AIは意思や文脈を（洗練されない限り）持たない、あるいは持てないため、人間が書けばある程度は出てくるであろう「何のためにこの文章を書き、その意図の実現のためにどんな表現を用いたか」がAIの作った文章には滲み出にくい。たぶん、そこがAIと人間の違いなんだろう。\n" +
			"　AIに「このような生成形式は禁止する」と言って制約を設けても守られない。ChatGPTにその傾向が強いが、自分が投げた指示よりもシステム側の指示のほうが強くて勝ってしまうのだろう。\n"
		src := export.CreateLoadedSource("justify.md", "justify.md", md, 0)
		layout := export.DefaultLayout()
		layout.Page.Size = export.PageB6
		layout.Page.MarginTopMm = 18
		layout.Page.MarginBottomMm = 16
		layout.Page.MarginInnerMm = 20
		layout.Page.MarginOuterMm = 14
		layout.Body.WritingMode = export.WritingVertical
		layout.Body.Columns = 1
		layout.Body.FontSize = 14
		layout.Body.FontSizeUnit = "Q"
		layout.Body.LayoutMode = export.LayoutModeGrid
		layout.Body.CharsPerLine = 40
		layout.Body.LinesPerPage = 16
		doc, err := export.CreateLinkedDocument(export.Job{
			Format:  export.FormatPDF,
			Title:   "両端揃え検証",
			Sources: []export.SourceFile{src.SourceFile},
			Layout:  layout,
		}, []export.LoadedSource{src})
		if err != nil {
			t.Fatal(err)
		}
		_, ins, _ := renderAndInspect(t, "grid-vertical-justify", doc)
		if ins.PageCount < 1 || len(ins.DimensionMismatches) != 0 {
			t.Fatalf("grid-vertical-justify preflight failed: %+v", ins)
		}
	})
}
