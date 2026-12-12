package export

import (
	"strings"
	"testing"

	"thennative/internal/notation"
)

func TestPageBreakExport(t *testing.T) {
	const manuscript = "[(pb)]\r\n前の本文\r\n[(pb)]\r\n［＃改ページ］\r\n# 次の章\r\n漢字《かんじ》と[12(tcy)]と《《強調》》。\r\n[(pb)]\r\n![挿絵](art.png)\r\n［＃改ページ］\r\n"
	for _, mode := range []WritingMode{WritingVertical, WritingHorizontal} {
		t.Run(string(mode), func(t *testing.T) {
			src := CreateLoadedSource("/gallery/test.md", "test.md", manuscript, 0)
			layout := DefaultLayout()
			layout.Body.WritingMode = mode
			layout.FrontMatter.Toc.Enabled = true
			layout.FrontMatter.Toc.Depth = "1"
			doc, err := CreateLinkedDocument(Job{Layout: layout, Sources: []SourceFile{src.SourceFile}, ImageURLBase: "/image?path="}, []LoadedSource{src})
			if err != nil {
				t.Fatal(err)
			}
			blocks := doc.Sections[0].Blocks
			if len(blocks) != 4 || blocks[0].PageBreakBefore || !blocks[1].PageBreakBefore ||
				blocks[1].Kind != "heading" || blocks[2].PageBreakBefore || !blocks[3].PageBreakBefore || blocks[3].Kind != "figure" {
				t.Fatalf("linked blocks = %+v", blocks)
			}
			pages := PaginateLinkedDocument(doc)
			if len(pages) != 3 || pages[1].Blocks[0].AnchorID != blocks[1].AnchorID ||
				pages[2].Blocks[0].Kind != "figure" || pages[2].PageNumber != pages[0].PageNumber+2 {
				t.Fatalf("estimated pages = %+v", pages)
			}
			if entries := doc.FrontMatter.Toc.Entries; len(entries) != 2 || entries[1].ID != blocks[1].AnchorID {
				t.Fatalf("TOC = %+v", entries)
			}
			html := BuildVivliostyleHTML(doc, "/")
			for _, token := range []string{`<h1 id="` + blocks[1].AnchorID + `" style="break-before: page;"`, `<figure style="break-before: page;"`, `<img class="then-figure-image"`, "<ruby>", "then-tcy", "then-em"} {
				if !strings.Contains(html, token) {
					t.Errorf("HTML missing %q", token)
				}
			}
			columns := doc
			columns.Layout.Body.Columns = 2
			columns.Layout.Page.FacingPages = false
			columnHTML := BuildVivliostyleHTML(columns, "/")
			if strings.Count(columnHTML, `<div style="break-before: page; column-count: 2;`) != 3 ||
				!strings.Contains(columnHTML, `<h1 id="`+blocks[1].AnchorID+`" class=`) {
				t.Error("multicolumn layout must break outside the column container and keep the heading anchor")
			}
			docx, err := GenerateDocx(doc)
			if err != nil {
				t.Fatal(err)
			}
			xml := readDocxEntry(t, docx, "word/document.xml")
			if strings.Count(xml, "<w:pageBreakBefore/>") != 2 || !strings.Contains(xml, "<w:ruby>") ||
				!strings.Contains(xml, "ThenTocH1L2") || !strings.Contains(xml, "挿絵") {
				t.Fatalf("DOCX does not preserve breaks, TOC style, ruby and image reference: %s", xml)
			}
			sub, err := ExportSubmission([]LoadedSource{src}, DefaultSubmissionOptions())
			if err != nil {
				t.Fatal(err)
			}
			for _, output := range []string{html, xml, sub.Text} {
				if strings.Contains(output, "[(pb)]") || strings.Contains(output, "［＃改ページ］") {
					t.Error("directive leaked into the output")
				}
			}
		})
	}
}

func TestPageBreakAtEstimatedNaturalBoundary(t *testing.T) {
	layout := DefaultLayout()
	capacity, _ := pageCapacity(layout)
	for _, length := range []int{capacity - 1, capacity, capacity + 1} {
		src := CreateLoadedSource("test.md", "test.md", strings.Repeat("前", length)+"\n[(pb)]\n次", 0)
		doc, err := CreateLinkedDocument(Job{Layout: layout, Sources: []SourceFile{src.SourceFile}}, []LoadedSource{src})
		if err != nil {
			t.Fatal(err)
		}
		want := 2
		if length > capacity {
			want = 3
		}
		pages := PaginateLinkedDocument(doc)
		if len(pages) != want || blockPlainText(pages[len(pages)-1].Blocks[0]) != "次" {
			t.Errorf("%d characters at capacity %d: got %d pages, want %d and fresh final page", length, capacity, len(pages), want)
		}
	}
}

func TestPageBreakLiteralContexts(t *testing.T) {
	text := "A\n  [(pb)]　\nB\n```\n[(pb)]\n［＃改ページ］\n```\n<!--\n[(pb)]\n-->\n//［＃改ページ］\n\\[(pb)]\n\\［＃改ページ］\n文[(pb)]中\n文［＃改ページ］中"
	lines := parseDocumentLines(text)
	for i, line := range lines {
		if (line.kind == notation.PageBreakKind) != (i == 1) {
			t.Errorf("line %d (%q) has kind %s", i, line.source, line.kind)
		}
	}
	without := strings.Replace(text, "  [(pb)]　\n", "", 1)
	for _, whitespace := range []bool{false, true} {
		for _, code := range []bool{false, true} {
			if a, b := notation.CountCharacters(text, whitespace, code), notation.CountCharacters(without, whitespace, code); a != b {
				t.Errorf("character count with directive = %d, without = %d", a, b)
			}
		}
	}
	if a, b := CreateLoadedSource("", "", text, 0).Chars, CreateLoadedSource("", "", without, 0).Chars; a != b {
		t.Errorf("export character count with directive = %d, without = %d", a, b)
	}
}

func TestPageBreakAtFileBoundary(t *testing.T) {
	for _, mode := range []StartMode{StartContinue, StartNewPage, StartOddPage, StartEvenPage} {
		t.Run(string(mode), func(t *testing.T) {
			layout := DefaultLayout()
			layout.Footer.StartPageNumber = 1
			capacity, _ := pageCapacity(layout)
			a := CreateLoadedSource("a.md", "a.md", strings.Repeat("前", capacity)+"\n[(pb)]\n", 0)
			marks := CreateLoadedSource("marks.md", "marks.md", "[(pb)]\n［＃改ページ］\n", 1)
			b := CreateLoadedSource("b.md", "b.md", "［＃改ページ］\n[(pb)]\n次の本文", 2)
			b.StartMode = mode
			doc, err := CreateLinkedDocument(Job{Layout: layout, Sources: []SourceFile{a.SourceFile, marks.SourceFile, b.SourceFile}}, []LoadedSource{a, marks, b})
			if err != nil {
				t.Fatal(err)
			}
			want := 2
			if mode == StartOddPage {
				want = 3
			}
			pages := PaginateLinkedDocument(doc)
			if len(doc.Sections) != 2 || len(pages) != want || pages[want-1].SourceID != b.ID || pages[want-1].PageNumber != want ||
				(want == 3 && !pages[1].IsBlank) || doc.Sections[1].Blocks[0].PageBreakBefore {
				t.Fatalf("sections=%+v; pages=%+v", doc.Sections, pages)
			}
			docx, err := GenerateDocx(doc)
			if err != nil {
				t.Fatal(err)
			}
			xml := readDocxEntry(t, docx, "word/document.xml")
			if strings.Contains(xml, "<w:pageBreakBefore/>") || strings.Contains(xml, "</w:p>\n<w:p><w:pPr><w:sectPr>") {
				t.Error("file break emitted an extra DOCX paragraph or explicit break")
			}
		})
	}
}
