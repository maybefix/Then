//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/klippa-app/go-pdfium/requests"
	"thennative/internal/document"
	"thennative/internal/export"
)

func TestMain(m *testing.M) {
	if pluginChild() {
		return
	}
	if os.Getenv("THEN_VERIFY_LIVE_PDF") == "" && os.Getenv("THEN_VERIFY_VIVLIOSTYLE_FOOTNOTES") == "" {
		os.Exit(m.Run())
	}
	var code int
	done := make(chan struct{})
	mygo.App.WhenReady(func() {
		registerExportProtocol()
		go func() {
			defer close(done)
			code = m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		os.Exit(1)
	}
	<-done
	os.Exit(code)
}

func writeExportShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := filepath.Join(".tmp", "export-20261201")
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

func makeSampleCoverPNG(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8(32 + y/3),
				G: uint8(58 + x/2),
				B: uint8(110 + y/4),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "cover-sample.png")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExportStudioPrintDocxPdfAndSubmission(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.RemoveAll(fx.work); err != nil {
		t.Fatal(err)
	}
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{
  "schemaVersion": 1,
  "materialsFolder": "素材",
  "order": {
    ".": ["01-港の朝.md", "02-出航.txt", "03-壊れたメタ.md"]
  }
}`,
		"01-港の朝.md":   "\uFEFF---\ntitle: 第一章\n---\n# 第一章　夜明けの港\n漢字《かんじ》と《《傍点》》と[20(tcy)]年の**太字**。\n// コメント行は出ない\n![欠損画像](images/missing.png)\n",
		"02-出航.txt":   "---\ntitle: 未閉じフロントマター\n## 第二章　出航\n｜長すぎる親文字一二三四五六七八九十十一《ルビ》と｜記号《テスト》。\n",
		"03-壊れたメタ.md": "---\nbroken: [1, 2\n---\n本文だけ残る。\n",
		"素材/メモ.md":    "# 素材ノート\nこれは出力対象外。\n",
	})

	fx.first = filepath.Join(fx.work, "01-港の朝.md")
	mode := portalModes[0]
	mode.width, mode.height = 1280, 760
	h := startSessionWork(t, mode, fx)
	h.view.Frame()

	// Edit the open tab in memory (unsaved) to verify export picks up live tab content.
	h.app.active.editor.Focus()
	h.view.Frame()
	h.view.Type("追記テスト。")
	h.view.Frame()

	// Open Export Studio via the topbar mode switcher ("エクスポート").
	h.click("画面モード：本文")
	item, ok := h.view.AccessByRole(ui.RoleMenuItemRadio, "エクスポート")
	if !ok {
		t.Fatal("エクスポート mode menu item missing")
	}
	h.view.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
	h.view.Frame()
	h.view.Frame()

	if h.app.exportStudio == nil {
		t.Fatal("exportStudio did not open")
	}
	s := h.app.exportStudio
	if len(s.sources) != 3 {
		t.Fatalf("expected 3 manuscript sources (materials excluded), got %d", len(s.sources))
	}
	if !strings.Contains(s.sources[0].Content, "追記テスト。") {
		t.Fatalf("expected live unsaved tab edits in source[0], got %q", s.sources[0].Content)
	}
	if s.sources[1].FrontMatterIssue != "unclosed" {
		t.Fatalf("expected unclosed frontmatter issue on source[1], got %q", s.sources[1].FrontMatterIssue)
	}
	if s.sources[2].FrontMatterIssue != "invalid" {
		t.Fatalf("expected invalid frontmatter issue on source[2], got %q", s.sources[2].FrontMatterIssue)
	}

	// Shot 1: Print mode initial state (light, 1280x760).
	writeExportShot(t, "go-export-print-initial-light", h.view.Image())

	// Show preview and verify missing local image warning.
	h.click("プレビューを表示")
	h.view.Frame()
	if s.viewState != "preview-ready" {
		t.Fatalf("expected preview-ready, got %q (detail=%q)", s.viewState, s.failureDetail)
	}
	if len(s.unavailableImages) != 1 {
		t.Fatalf("expected 1 unavailable local image, got %v", s.unavailableImages)
	}
	if !strings.Contains(s.previewHTML, "第一章　夜明けの港") || !strings.Contains(s.previewHTML, "<ruby>漢字") {
		t.Fatalf("preview HTML missing expected rendered content")
	}

	// Expand Front Matter card, enable cover + image + TOC, save cover image.
	coverSrc := makeSampleCoverPNG(t)
	h.app.showOpenDialog = func(opts mygo.OpenDialogOptions) ([]string, error) {
		return []string{coverSrc}, nil
	}
	var mu sync.Mutex
	var pendingUpdates []func()
	h.app.postFileResult = func(fn func()) {
		mu.Lock()
		pendingUpdates = append(pendingUpdates, fn)
		mu.Unlock()
	}
	drain := func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			if len(pendingUpdates) > 0 {
				fns := append([]func(){}, pendingUpdates...)
				pendingUpdates = nil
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

	s.openSections["page"] = false
	s.openSections["frontmatter"] = true
	s.layout.FrontMatter.Cover.Enabled = true
	s.layout.FrontMatter.Cover.Kind = "image"
	s.layout.FrontMatter.Cover.OverlayText = true
	s.layout.FrontMatter.Toc.Enabled = true
	s.layout.FrontMatter.Toc.Depth = "2"
	s.frontSubtitle = "波止場の記録"
	s.frontAuthor = "執筆太郎"
	s.markPreviewStale()
	h.app.scheduleFrontMatterSave(true, true)
	h.app.chooseExportCoverImage()
	drain()
	h.app.flushExportFrontMatter(s)
	h.view.Frame()

	if s.coverImage == nil || s.coverBitmap == nil {
		t.Fatal("cover image was not loaded")
	}
	if !s.previewStale {
		t.Fatal("expected previewStale after front matter edit")
	}

	// Refresh preview and expand unavailable image list for Shot 2.
	h.click("プレビューを更新")
	h.view.Frame()
	s.imageListOpen = true
	h.app.bumpScreen()
	h.view.Frame()
	writeExportShot(t, "go-export-print-preview-frontmatter", h.view.Image())

	// Verify DOCX export writes a valid OOXML archive with cover image & ruby.
	docxOut := filepath.Join(t.TempDir(), "out.docx")
	h.app.showSaveDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		return docxOut, nil
	}
	h.app.runPrintExport(export.FormatDOCX)
	drain() // progress update
	drain() // completion
	for s.busy {
		drain()
	}
	if s.viewState != "pdf-complete" || s.completed == nil || s.completed.format != export.FormatDOCX {
		t.Fatalf("DOCX export did not complete: state=%q err=%q", s.viewState, s.failureDetail)
	}
	docxBytes, err := os.ReadFile(docxOut)
	if err != nil {
		t.Fatalf("read generated docx: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		t.Fatalf("invalid docx zip: %v", err)
	}
	hasDocXML, hasCover := false, false
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			xmlStr := string(b)
			if !strings.Contains(xmlStr, `w:textDirection w:val="tbRl"`) || !strings.Contains(xmlStr, "<w:ruby>") || !strings.Contains(xmlStr, "追記テスト。") {
				t.Fatalf("word/document.xml missing expected vertical/ruby/live text")
			}
			hasDocXML = true
		}
		if f.Name == "word/media/cover.png" {
			hasCover = true
		}
	}
	if !hasDocXML || !hasCover {
		t.Fatalf("docx missing expected parts: hasDocXML=%v hasCover=%v", hasDocXML, hasCover)
	}

	// Verify PDF export flow via injected runner and capture Dark theme + complete dialog (Shot 4).
	pdfOut := filepath.Join(t.TempDir(), "out.pdf")
	h.app.showSaveDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		return pdfOut, nil
	}
	var gotPDFHTML string
	var gotPDFW, gotPDFH float64
	h.app.exportPDFRunner = func(_ context.Context, html string, wMm, hMm float64) ([]byte, error) {
		gotPDFHTML, gotPDFW, gotPDFH = html, wMm, hMm
		return []byte("%PDF-1.4\n%%EOF\n"), nil
	}
	s.completed = nil
	s.viewState = "preview-ready"
	h.app.runPrintExport(export.FormatPDF)
	for s.busy {
		drain()
	}
	if s.viewState != "pdf-complete" || s.completed == nil || s.completed.format != export.FormatPDF {
		t.Fatalf("PDF export did not complete: state=%q err=%q", s.viewState, s.failureDetail)
	}
	if gotPDFW != 128 || gotPDFH != 182 || !strings.Contains(gotPDFHTML, "then-cover-image") {
		t.Fatalf("unexpected PDF runner inputs: w=%v h=%v htmlLen=%d", gotPDFW, gotPDFH, len(gotPDFHTML))
	}
	pdfSaved, err := os.ReadFile(pdfOut)
	if err != nil || !bytes.HasPrefix(pdfSaved, []byte("%PDF-")) {
		t.Fatalf("saved PDF invalid: err=%v len=%d", err, len(pdfSaved))
	}

	// Shot 4: Dark theme with PDF complete overlay.
	h.app.theme = "dark"
	h.view.Frame()
	writeExportShot(t, "go-export-complete-dark", h.view.Image())

	// Dismiss overlay, switch back to light theme, test preset save & submission text mode.
	h.app.theme = "default"
	h.click("エクスポート画面に戻る")
	h.view.Frame()

	s.presetFormOpen = true
	s.presetName = "テスト文庫"
	h.app.saveExportPreset()
	if len(h.app.state.ExportPresets) != 1 || h.app.state.ExportPresets[0].Name != "テスト文庫" {
		t.Fatalf("preset not saved: %+v", h.app.state.ExportPresets)
	}

	// Switch to Submission Text mode.
	h.click("投稿用テキスト")
	h.view.Frame()
	if s.purpose != "submission" || s.subResult == nil {
		t.Fatalf("submission mode failed: purpose=%q err=%q", s.purpose, s.subError)
	}
	if !strings.Contains(s.subResult.Text, "｜漢字《かんじ》") || !strings.Contains(s.subResult.Text, "《《傍点》》") {
		t.Fatalf("unexpected kakuyomu text: %q", s.subResult.Text)
	}
	if len(s.subResult.Warnings) == 0 {
		t.Fatal("expected submission warnings for long ruby / literal symbols")
	}

	// Copy to clipboard and save submission text file.
	var copied string
	h.app.writeClipboard = func(text string) error {
		copied = text
		return nil
	}
	h.click("クリップボードへコピー")
	h.view.Frame()
	if copied != s.subResult.Text {
		t.Fatal("clipboard text did not match submission result")
	}

	subOut := filepath.Join(t.TempDir(), "sub.txt")
	h.app.showSaveDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		return subOut, nil
	}
	h.click("テキストファイルに保存")
	drain()
	savedSub, err := os.ReadFile(subOut)
	if err != nil || string(savedSub) != s.subResult.Text {
		t.Fatalf("saved submission text mismatch: err=%v", err)
	}

	// Expand submission warnings and capture Shot 3.
	s.subWarningsOpen = true
	h.view.Frame()
	writeExportShot(t, "go-export-submission-light", h.view.Image())

	// Drag-and-drop reorder: drag 03-壊れたメタ.md onto the upper half of 01-港の朝.md.
	s.purpose = "print"
	s.previewStale = false
	h.view.Frame()
	row1, ok1 := h.view.AccessByRole(ui.RoleGroup, "01-港の朝.md")
	row3, ok3 := h.view.AccessByRole(ui.RoleGroup, "03-壊れたメタ.md")
	if !ok1 || !ok3 {
		t.Fatalf("source rows not accessible for drag: ok1=%v ok3=%v", ok1, ok3)
	}
	x0, y0 := row3.Bounds.X+16, row3.Bounds.Y+18
	x1, y1 := row1.Bounds.X+16, row1.Bounds.Y+12
	h.view.Press(ui.Point{X: x0, Y: y0}, 0)
	for i := 1; i <= 8; i++ {
		h.view.MoveTo(ui.Point{X: x0 + (x1-x0)*float32(i)/8, Y: y0 + (y1-y0)*float32(i)/8})
		h.view.Frame()
	}
	writeExportShot(t, "go-export-drag-reorder", h.view.Image())
	h.view.Release(ui.Point{X: x1, Y: y1})
	h.view.Frame()
	h.view.Frame()
	if s.sources[0].DisplayName != "03-壊れたメタ.md" || s.sources[1].DisplayName != "01-港の朝.md" || s.sources[2].DisplayName != "02-出航.txt" {
		t.Fatalf("drag reorder (up) failed: got [%s, %s, %s]", s.sources[0].DisplayName, s.sources[1].DisplayName, s.sources[2].DisplayName)
	}
	if s.sources[0].Order != 0 || s.sources[1].Order != 1 || s.sources[2].Order != 2 {
		t.Fatalf("order indices not updated after drag: [%d, %d, %d]", s.sources[0].Order, s.sources[1].Order, s.sources[2].Order)
	}
	if !s.previewStale {
		t.Fatal("expected previewStale after drag reorder")
	}
	if s.subResult == nil || !strings.HasPrefix(s.subResult.Text, "本文だけ残る。") {
		t.Fatalf("submission preview not updated after drag reorder: %q", s.subResult.Text)
	}

	// Drag-and-drop reorder downward: drag 03-壊れたメタ.md back below 02-出航.txt.
	rowTop, _ := h.view.AccessByRole(ui.RoleGroup, "03-壊れたメタ.md")
	rowBot, _ := h.view.AccessByRole(ui.RoleGroup, "02-出航.txt")
	dx0, dy0 := rowTop.Bounds.X+16, rowTop.Bounds.Y+18
	dx1, dy1 := rowBot.Bounds.X+16, rowBot.Bounds.Y+rowBot.Bounds.H-10
	h.view.Press(ui.Point{X: dx0, Y: dy0}, 0)
	for i := 1; i <= 8; i++ {
		h.view.MoveTo(ui.Point{X: dx0 + (dx1-dx0)*float32(i)/8, Y: dy0 + (dy1-dy0)*float32(i)/8})
		h.view.Frame()
	}
	h.view.Release(ui.Point{X: dx1, Y: dy1})
	h.view.Frame()
	h.view.Frame()
	if s.sources[0].DisplayName != "01-港の朝.md" || s.sources[1].DisplayName != "02-出航.txt" || s.sources[2].DisplayName != "03-壊れたメタ.md" {
		t.Fatalf("drag reorder (down) failed: got [%s, %s, %s]", s.sources[0].DisplayName, s.sources[1].DisplayName, s.sources[2].DisplayName)
	}

	// Verify front matter persisted to .then/project.json.
	storedFM, err := document.LoadExportFrontMatter(fx.work)
	if err != nil {
		t.Fatal(err)
	}
	if storedFM.Subtitle != "波止場の記録" || storedFM.Author != "執筆太郎" || storedFM.CoverImage == nil {
		t.Fatalf("front matter not persisted: %+v", storedFM)
	}

	// Verify app-state.json reload restores presets, last layout, and submission options.
	reloadedState, err := loadAppState(h.app.statePath)
	if err != nil {
		t.Fatal(err)
	}
	if reloadedState.ExportLastLayout == nil || len(reloadedState.ExportPresets) != 1 {
		t.Fatalf("app-state export persistence missing: layout=%v presets=%d", reloadedState.ExportLastLayout != nil, len(reloadedState.ExportPresets))
	}

	// Return to write mode via 本文へ戻る.
	h.click("本文へ戻る")
	h.view.Frame()
	if h.app.exportStudio != nil {
		t.Fatal("exportStudio should close on 本文へ戻る")
	}

	// Verify narrow layout and state restoration in a restarted narrow harness (Shot 5).
	narrow := newSessionHarness(t, portalModes[2], fx)
	narrow.view.Frame()
	narrow.app.openExportStudio()
	narrow.view.Frame()
	if len(narrow.app.state.ExportPresets) != 1 || narrow.app.exportStudio == nil || narrow.app.exportStudio.frontAuthor != "執筆太郎" {
		t.Fatalf("restarted narrow harness did not restore export state")
	}
	narrow.app.exportStudio.mobileTab = "files"
	narrow.view.Frame()
	writeExportShot(t, "go-export-narrow-files", narrow.view.Image())
	narrow.app.closeExportStudio()
}

// TestLiveVivliostylePrintToPDF exercises the real MyGo WebView2 + embedded
// Vivliostyle Viewer + Page.PrintToPDF pipeline on Windows when
// THEN_VERIFY_LIVE_PDF=1 is set, then rasterizes the resulting PDF via pdfium.
func TestLiveVivliostylePrintToPDF(t *testing.T) {
	if os.Getenv("THEN_VERIFY_LIVE_PDF") == "" {
		t.Skip("set THEN_VERIFY_LIVE_PDF=1 to run live WebView2 PrintToPDF verification")
	}

	src1 := export.CreateLoadedSource(`C:\work\01.md`, "01.md",
		"# 第一章　夜明けの港\n漢字《かんじ》と《《傍点》》と[20(tcy)]年の**太字**。\n\n石畳が朝露に濡れている。遠くで汽笛が響いた。\n", 0)
	src2 := export.CreateLoadedSource(`C:\work\02.md`, "02.md",
		"# 第二章　出航\n港を離れた船は、静かな水平線へと進んでいった。\n", 1)
	layout := export.DefaultLayout()
	layout.FrontMatter.Cover.Enabled = true
	layout.FrontMatter.Cover.Kind = "text"
	layout.FrontMatter.Toc.Enabled = true
	layout.FrontMatter.Toc.Depth = "file"

	job := export.Job{
		Format:  export.FormatPDF,
		Title:   "海辺の物語",
		Sources: []export.SourceFile{src1.SourceFile, src2.SourceFile},
		Layout:  layout,
		FrontMatter: &export.FrontMatterContent{
			Subtitle: "組版テスト副題",
			Author:   "著者太郎",
		},
	}
	doc, err := export.CreateLinkedDocument(job, []export.LoadedSource{src1, src2})
	if err != nil {
		t.Fatalf("CreateLinkedDocument: %v", err)
	}

	html := export.BuildVivliostyleHTML(doc, "/", export.VivliostyleOptions{
		UseSystemFonts: !exportProtocol.hasBundledFonts(),
	})
	wMm, hMm := export.ResolvePageDimensions(doc.Layout)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pdfBytes, pdfErr := exportPDFWithVivliostyle(ctx, html, wMm, hMm)
	if pdfErr != nil {
		t.Fatalf("exportPDFWithVivliostyle failed: %v", pdfErr)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("invalid PDF header: %q", pdfBytes[:min(16, len(pdfBytes))])
	}

	dir := filepath.Join(".tmp", "export-20261201")
	_ = os.MkdirAll(dir, 0o755)
	pdfPath := filepath.Join(dir, "live-vivliostyle.pdf")
	if err := os.WriteFile(pdfPath, pdfBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// Render PDF pages with pdfium to verify page count and inspect visually.
	pool, err := referencePDFPool()
	if err != nil {
		t.Fatalf("pdfium pool: %v", err)
	}
	eng, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		t.Fatalf("pdfium instance: %v", err)
	}
	defer eng.Close()
	pdoc, err := eng.OpenDocument(&requests.OpenDocument{File: &pdfBytes})
	if err != nil {
		t.Fatalf("open generated PDF in pdfium: %v", err)
	}
	defer eng.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: pdoc.Document})
	pc, err := eng.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: pdoc.Document})
	if err != nil {
		t.Fatalf("page count: %v", err)
	}
	t.Logf("Live Vivliostyle PDF generated: %d bytes, %d pages", len(pdfBytes), pc.PageCount)
	if pc.PageCount < 3 {
		t.Fatalf("expected at least 3 pages (cover + toc + body), got %d", pc.PageCount)
	}
	for p := 0; p < min(pc.PageCount, 6); p++ {
		rendered, err := eng.RenderPageInDPI(&requests.RenderPageInDPI{
			DPI:  144,
			Page: requests.Page{ByIndex: &requests.PageByIndex{Document: pdoc.Document, Index: p}},
		})
		if err != nil {
			t.Fatalf("render page %d: %v", p, err)
		}
		writeExportShot(t, "live-pdf-page-"+string(rune('1'+p)), rendered.Result.Image)
		rendered.Cleanup()
	}
}

func TestLiveVivliostyleForcedPageBreaks(t *testing.T) {
	// Run each direction in its own WebView2 test process.
	mode := export.WritingVertical
	switch os.Getenv("THEN_VERIFY_LIVE_PDF") {
	case "":
		t.Skip("set THEN_VERIFY_LIVE_PDF=1 (vertical) or horizontal (two columns)")
	case "horizontal":
		mode = export.WritingHorizontal
	}
	t.Run(string(mode), func(t *testing.T) {
		first := export.CreateLoadedSource("first.md", "first.md", "[(pb)]\n# 序章\n海岸の朝\n[(pb)]\n［＃改ページ］\n## 出航\n漢字《かんじ》と[12(tcy)]時の《《静けさ》》。\n［＃改ページ］\n", 0)
		last := export.CreateLoadedSource("last.md", "last.md", "[(pb)]\n# 終章\n港の灯\n[(pb)]\n", 1)
		last.StartMode = export.StartContinue
		layout := export.DefaultLayout()
		layout.Body.WritingMode = mode
		layout.Page.FacingPages = false
		layout.FrontMatter.Toc.Enabled = true
		layout.FrontMatter.Toc.Depth = "2"
		if mode == export.WritingHorizontal {
			layout.Body.Columns = 2
		}
		doc, err := export.CreateLinkedDocument(export.Job{Layout: layout, Sources: []export.SourceFile{first.SourceFile, last.SourceFile}}, []export.LoadedSource{first, last})
		if err != nil {
			t.Fatal(err)
		}
		html := export.BuildVivliostyleHTML(doc, "/", export.VivliostyleOptions{UseSystemFonts: !exportProtocol.hasBundledFonts()})
		w, h := export.ResolvePageDimensions(doc.Layout)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		pdf, err := exportPDFWithVivliostyle(ctx, html, w, h)
		if err != nil {
			t.Fatal(err)
		}
		if dir := os.Getenv("THEN_PAGE_BREAK_SCREENSHOTS"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, "forced-page-break-"+string(mode)+".pdf"), pdf, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		pool, err := referencePDFPool()
		if err != nil {
			t.Fatal(err)
		}
		eng, err := pool.GetInstance(30 * time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer eng.Close()
		pdoc, err := eng.OpenDocument(&requests.OpenDocument{File: &pdf})
		if err != nil {
			t.Fatal(err)
		}
		defer eng.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: pdoc.Document})
		pages, err := eng.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: pdoc.Document})
		want := []string{"目次", "海岸の朝", "静けさ", "港の灯"}
		if err != nil || pages.PageCount != len(want) || pages.PageCount != export.EstimateTotalPages(doc) {
			t.Fatalf("PDF pages = %+v, estimate = %d, err = %v", pages, export.EstimateTotalPages(doc), err)
		}
		for i, body := range want {
			p, err := eng.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: requests.Page{
				ByIndex: &requests.PageByIndex{Document: pdoc.Document, Index: i},
			}})
			if err != nil {
				t.Fatal(err)
			}
			n, err := eng.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: p.TextPage})
			if err != nil {
				t.Fatal(err)
			}
			result, err := eng.FPDFText_GetText(&requests.FPDFText_GetText{TextPage: p.TextPage, Count: n.Count})
			_, _ = eng.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: p.TextPage})
			if err != nil || !strings.Contains(strings.Join(strings.Fields(result.Text), ""), body) {
				t.Fatalf("page %d missing %q: %+v, %v", i+1, body, result, err)
			}
		}
	})
}

func TestLiveVivliostyleFootnotes(t *testing.T) {
	variant := os.Getenv("THEN_VERIFY_VIVLIOSTYLE_FOOTNOTES")
	if variant == "" {
		t.Skip("set THEN_VERIFY_VIVLIOSTYLE_FOOTNOTES=vertical-page|horizontal-page|vertical-section|horizontal-document")
	}
	src1 := export.CreateLoadedSource("ch1.txt", "第一章.txt",
		"# 第一章　駅前の記憶\n"+
			"彼は駅前の[喫茶店(rb,きっさてん)][^1]に入った。扉の鈴が小さく鳴り、深煎りの豆の香りが迎える。\n"+
			"窓の外には[40(tcy)]年変わらぬ駅[^2]の時計塔が見える。彼は再び喫茶店[^1]の奥の席へ視線を戻し、静かに珈琲を待った。\n\n"+
			"[^1]: 昭和[40(tcy)]年に創業した[純喫茶(rb,じゅんきっさ)]。ネルドリップが名物で、地元では長く親しまれている。\n"+
			"[^2]: 明治末期に建てられた赤煉瓦の駅舎。戦災を免れた数少ない建物の一つ。", 0)
	src2 := export.CreateLoadedSource("ch2.txt", "第二章.txt",
		"# 第二章　港の灯\n"+
			"夕暮れどき、彼は海沿いの坂道を下って古い灯台[^1]の前まで歩いた。\n\n"+
			"[^1]: 明治三十年代に建造された白亜の灯台。現在は資料館として公開されている。", 1)
	src2.StartMode = export.StartNewPage

	layout := export.DefaultLayout()
	layout.Page.FacingPages = false
	sources := []export.LoadedSource{src1}
	sourceFiles := []export.SourceFile{src1.SourceFile}

	switch variant {
	case "vertical-page":
		layout.Body.WritingMode = export.WritingVertical
		layout.Body.FootnotePlacement = export.FootnotePage
	case "horizontal-page":
		layout.Body.WritingMode = export.WritingHorizontal
		layout.Body.FootnotePlacement = export.FootnotePage
	case "vertical-section":
		layout.Body.WritingMode = export.WritingVertical
		layout.Body.FootnotePlacement = export.FootnoteSection
	case "horizontal-document":
		layout.Body.WritingMode = export.WritingHorizontal
		layout.Body.FootnotePlacement = export.FootnoteDocument
		sources = []export.LoadedSource{src1, src2}
		sourceFiles = []export.SourceFile{src1.SourceFile, src2.SourceFile}
	default:
		t.Fatalf("unknown variant %q", variant)
	}

	doc, err := export.CreateLinkedDocument(export.Job{
		Format:  export.FormatPDF,
		Title:   "脚注組版テスト",
		Sources: sourceFiles,
		Layout:  layout,
	}, sources)
	if err != nil {
		t.Fatalf("CreateLinkedDocument: %v", err)
	}
	html := export.BuildVivliostyleHTML(doc, "/", export.VivliostyleOptions{
		UseSystemFonts: !exportProtocol.hasBundledFonts(),
	})
	wMm, hMm := export.ResolvePageDimensions(doc.Layout)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pdfBytes, err := exportPDFWithVivliostyle(ctx, html, wMm, hMm)
	if err != nil {
		t.Fatalf("exportPDFWithVivliostyle: %v", err)
	}
	dir := filepath.Join(".tmp", "vivliostyle-footnotes-20261212")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, variant+".html"), []byte(html), 0o644)
	_ = os.WriteFile(filepath.Join(dir, variant+".pdf"), pdfBytes, 0o644)

	pool, err := referencePDFPool()
	if err != nil {
		t.Fatalf("pdfium pool: %v", err)
	}
	eng, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		t.Fatalf("pdfium instance: %v", err)
	}
	defer eng.Close()
	pdoc, err := eng.OpenDocument(&requests.OpenDocument{File: &pdfBytes})
	if err != nil {
		t.Fatalf("open pdf: %v", err)
	}
	defer eng.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: pdoc.Document})
	pc, err := eng.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: pdoc.Document})
	if err != nil {
		t.Fatalf("page count: %v", err)
	}
	t.Logf("variant=%s pages=%d", variant, pc.PageCount)
	for i := 0; i < min(pc.PageCount, 4); i++ {
		rendered, err := eng.RenderPageInDPI(&requests.RenderPageInDPI{
			DPI:  150,
			Page: requests.Page{ByIndex: &requests.PageByIndex{Document: pdoc.Document, Index: i}},
		})
		if err != nil {
			t.Fatalf("render page %d: %v", i, err)
		}
		out := filepath.Join(dir, variant+"-p"+string(rune('1'+i))+".png")
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, rendered.Result.Image); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
		rendered.Cleanup()
	}
}
