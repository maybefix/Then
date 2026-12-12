package export

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestExportFootnotesConsistency(t *testing.T) {
	src := LoadedSource{
		SourceFile: SourceFile{
			ID:          "s1",
			DisplayName: "第一章.txt",
			Enabled:     true,
			Order:       0,
			StartMode:   StartNewPage,
		},
		Content: "彼は駅前の[喫茶店(rb,きっさてん)][^cafe]に入った。\n" +
			"[^station]: 明治創業の駅。\n" +
			"駅[^station]から歩き、再び喫茶店[^cafe]を思い出した。\n" +
			"[^cafe]: [昭和40年(rb,しょうわよんじゅうねん)]に創業した喫茶店。",
	}

	// 1. Submission text (Kakuyomu)
	sub, err := ExportSubmission([]LoadedSource{src}, DefaultSubmissionOptions())
	if err != nil {
		t.Fatalf("ExportSubmission: %v", err)
	}
	if !strings.Contains(sub.Text, "｜喫茶店《きっさてん》※1に入った。") {
		t.Fatalf("submission ref missing or wrong number: %q", sub.Text)
	}
	if !strings.Contains(sub.Text, "駅※2から歩き、再び喫茶店※1を思い出した。") {
		t.Fatalf("submission repeated ref wrong: %q", sub.Text)
	}
	if !strings.Contains(sub.Text, "※1 ｜昭和40年《しょうわよんじゅうねん》に創業した喫茶店。") {
		t.Fatalf("submission def ruby/number missing: %q", sub.Text)
	}

	// 2. LinkedDocument + Vivliostyle HTML (default = FootnotePage, vertical)
	job := Job{
		Format:  FormatPDF,
		Title:   "脚注テスト",
		Sources: []SourceFile{src.SourceFile},
		Layout:  DefaultLayout(),
	}
	linked, err := CreateLinkedDocument(job, []LoadedSource{src})
	if err != nil {
		t.Fatalf("CreateLinkedDocument: %v", err)
	}
	html := BuildVivliostyleHTML(linked, "")
	if !strings.Contains(html, "float: footnote;") || !strings.Contains(html, "@footnote") {
		t.Fatalf("vivliostyle page footnote CSS missing")
	}
	if !strings.Contains(html, `<span class="then-footnote" data-fn-num="1"><ruby>昭和40年<rp>（</rp><rt>しょうわよんじゅうねん</rt><rp>）</rp></ruby>に創業した喫茶店。</span>`) {
		t.Fatalf("vivliostyle page footnote #1 missing or malformed:\n%s", html)
	}
	if !strings.Contains(html, `<span class="then-footnote" data-fn-num="2">明治創業の駅。</span>`) {
		t.Fatalf("vivliostyle page footnote #2 missing or malformed")
	}
	// Repeated reference to [^cafe] must emit a sup ref without duplicating the floating footnote.
	if strings.Count(html, `data-fn-num="1"`) != 1 || !strings.Contains(html, `<sup class="then-footnote-ref">1</sup>を思い出した。`) {
		t.Fatalf("repeated ref in page footnote mode should not duplicate float:\n%s", html)
	}
	// Inline definition paragraphs must be extracted from the body flow.
	if strings.Contains(html, `then-footnoteDef`) {
		t.Fatalf("footnote definitions should be extracted from body flow")
	}
	// Vertical writing must apply upright tate-chu-yoko on footnote call/marker.
	if !strings.Contains(html, "text-combine-upright: all;") {
		t.Fatalf("vertical writing footnote CSS missing text-combine-upright")
	}

	// 2b. Section endnotes (章末注)
	secJob := job
	secJob.Layout.Body.FootnotePlacement = FootnoteSection
	secLinked, err := CreateLinkedDocument(secJob, []LoadedSource{src})
	if err != nil {
		t.Fatalf("CreateLinkedDocument section: %v", err)
	}
	secHTML := BuildVivliostyleHTML(secLinked, "")
	if strings.Contains(secHTML, `<span class="then-footnote"`) {
		t.Fatalf("section endnotes must not emit float:footnote spans")
	}
	if !strings.Contains(secHTML, `<aside class="then-endnotes"`) ||
		!strings.Contains(secHTML, `<a class="then-footnote-link" href="#then-fn-s1-1">1</a>`) ||
		!strings.Contains(secHTML, `<li class="then-endnote-item" id="then-fn-s1-1"><span class="then-endnote-num">1</span>`) ||
		!strings.Contains(secHTML, `<li class="then-endnote-item" id="then-fn-s1-2"><span class="then-endnote-num">2</span>`) {
		t.Fatalf("section endnotes HTML malformed:\n%s", secHTML)
	}

	// 2c. Document endnotes (巻末注) across multiple sections
	src2 := LoadedSource{
		SourceFile: SourceFile{
			ID:          "s2",
			DisplayName: "第二章.txt",
			Enabled:     true,
			Order:       1,
			StartMode:   StartNewPage,
		},
		Content: "# 第二章\n港の灯台[^1]が見えた。\n\n[^1]: 明治時代に建てられた白亜の灯台。",
	}
	docJob := job
	docJob.Sources = []SourceFile{src.SourceFile, src2.SourceFile}
	docJob.Layout.Body.WritingMode = WritingHorizontal
	docJob.Layout.Body.FootnotePlacement = FootnoteDocument
	docLinked, err := CreateLinkedDocument(docJob, []LoadedSource{src, src2})
	if err != nil {
		t.Fatalf("CreateLinkedDocument document: %v", err)
	}
	docHTML := BuildVivliostyleHTML(docLinked, "")
	if !strings.Contains(docHTML, `<section class="then-viv-section then-doc-endnotes"`) ||
		!strings.Contains(docHTML, `<h2 class="then-endnotes-title">注</h2>`) ||
		!strings.Contains(docHTML, `<h3 class="then-endnotes-group-title">第二章</h3>`) ||
		!strings.Contains(docHTML, `<a class="then-footnote-link" href="#then-fn-s2-1">3</a>`) ||
		!strings.Contains(docHTML, `<li class="then-endnote-item" id="then-fn-s2-1"><span class="then-endnote-num">3</span>`) {
		t.Fatalf("document endnotes HTML malformed:\n%s", docHTML)
	}
	// Trailing blank line before [^1]: in src2 must not leave a trailing <p class="then-blank">.
	if strings.Contains(docHTML, `が見えた。</p>`+"\n"+`<p class="then-blank"`) {
		t.Fatalf("trailing blank line before footnote definitions was not stripped")
	}

	// 3. DOCX
	docxBytes, err := GenerateDocx(linked)
	if err != nil {
		t.Fatalf("BuildDOCX: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		t.Fatalf("open docx zip: %v", err)
	}
	var docXML string
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			docXML = string(b)
		}
	}
	if !strings.Contains(docXML, `<w:vertAlign w:val="superscript"/>`) {
		t.Fatalf("docx missing superscript footnote ref")
	}
	if !strings.Contains(docXML, `1. </w:t>`) && !strings.Contains(docXML, `>1. <`) {
		t.Fatalf("docx missing numbered footnote def prefix: %s", docXML)
	}
}
