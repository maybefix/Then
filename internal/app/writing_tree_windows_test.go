package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestWritingTreeNavigation(t *testing.T) {
	const config = `{"schemaVersion":1,"order":{".":["海辺の記録.md","10-本文"],"10-本文":["02-岬.md","01-前半"]},"materialsFolder":"資料","qaUnknown":{"keep":true},"fileProgress":{"海辺の記録.md":{"status":"writing","updatedAt":1764000000000},"10-本文/02-岬.md":{"status":"revising","updatedAt":1764000000000},"10-本文/03-港.md":{"status":"done","updatedAt":1764000000000},"99-旧稿.md":{"status":"archived","updatedAt":1764000000000},"資料/メモ.md":{"status":"done","updatedAt":1764000000000}}}`
	const imageData = "iVBORw0KGgoAAAANSUhEUgAAAEAAAAAsCAIAAABaPSmoAAAAgklEQVR4nO3PoQ2AQBBE0WuFRqiDUAQNQTHXAgqLx6ERCBybEMwwXO4nX+/OS3ndii7ZFwBwLwDgXgDAvQCAewEA94LfAea+fQgAgJeAY19uFQO4igDRIwAAAAAAUDmgm7KiCBA9AgCgekAzjIoiQPQIAAAAmrufBcAdAHcA3AFwdwKHX1FHmCxFHgAAAABJRU5ErkJggg=="
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			base := t.TempDir()
			library := filepath.Join(base, "試料ライブラリ")
			root := writeFileOpsFixture(t, library)
			configPath := filepath.Join(root, ".then", "project.json")
			draft := filepath.Join(root, "海辺の記録.md")
			cape := filepath.Join(root, "10-本文", "02-岬.md")
			material := filepath.Join(root, "資料")
			note := filepath.Join(material, "メモ.md")
			imagePath := filepath.Join(material, "画像", "灯台.png")
			pdf := filepath.Join(material, "画像", "海図.pdf")
			archived := filepath.Join(root, "99-旧稿.md")
			rootNote := filepath.Join(library, "ライブラリのメモ.md")
			rootImage := filepath.Join(library, "資料", "地図.png")
			image, err := base64.StdEncoding.DecodeString(imageData)
			if err != nil {
				t.Fatal(err)
			}
			draftText := fileOpsDraft + "\r\n## 灯台\r\n\r\n灯りが見えた。\r\n"
			writePortalTree(t, library, map[string]string{
				"海辺の試料作品/.then/project.json": config,
				"海辺の試料作品/海辺の記録.md":           draftText,
				"海辺の試料作品/99-旧稿.md":           "# 旧稿\n旧い原稿。\n",
				"海辺の試料作品/資料/メモ.md":           "# メモ\n\n灯台の調査。\n",
				"海辺の試料作品/資料/画像/灯台.png":       string(image),
				"海辺の試料作品/資料/画像/海図.pdf":       writingTreePDF(),
				"資料/地図.png":                  string(image), "ライブラリのメモ.md": "# ライブラリのメモ\n\n直下の調査。\n",
			})
			project, err := document.ReadProject(root)
			if err != nil {
				t.Fatal(err)
			}
			portal := newPortalHarness(t, mode, portalFixture{base: base, library: library, inLibrary: root}, appState{
				LastWorkspacePath: root, LastFilePath: draft, RecentWorkspaces: []workspaceRecord{recordFor(project, portalNow)},
			})
			portal.click("前回の執筆を続ける 海辺の試料作品")
			original := portal.app.active
			if original == nil || original.file.Path != draft {
				t.Fatal("the remembered manuscript did not open")
			}
			launchPanel(t, portal.view, outlinePanelTitle)
			h := &fileOpsHarness{t: t, app: portal.app, view: portal.view, root: root, mode: mode.name, updates: portal.updates}
			rowClick := func(path string) {
				h.reveal(path)
				r := h.row(path).Bounds
				h.view.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
				portal.settle()
			}
			shot := func(label string) { writingTreeShot(t, portal, label) }
			portal.find("71字")
			portal.find("35字")
			portal.find("進捗: 執筆中")
			portal.find("推敲中を含む")
			portal.find("13字")
			if h.hasRow(archived) || h.row(draft).Bounds.Y >= h.row(note).Bounds.Y {
				t.Fatal("unexpected default archive visibility or section order")
			}
			shot("initial")
			h.reveal(cape)
			portal.clickRole(ui.RoleMenuButton, "進捗: 推敲中")
			shot("progress-menu")
			portal.click("未着手")
			portal.settle()
			portal.find("進捗: 未着手")
			portal.find("未着手を含む")
			portal.missing("進捗: 推敲中")
			_, progress, err := document.ReadWork(root)
			if err != nil || progress["10-本文/02-岬.md"] != "" || progress["海辺の記録.md"] != "writing" {
				t.Fatalf("unexpected saved progress: %v, %v", progress, err)
			}
			if portal.app.active != original || len(portal.app.visibleTabs()) != 1 {
				t.Fatal("changing a closed manuscript's progress opened or switched tabs")
			}
			savedConfig, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatal(err)
			}
			h.reveal(draft)
			portal.click("海辺の記録.mdの見出しを折りたたむ")
			portal.missing("H2 灯台、4行目")
			shot("file-disclosure")
			portal.click("海辺の記録.mdの見出しを展開")
			checkCenter := func(label string) {
				row, button := portal.find("H1 海辺の記録、1行目"), portal.find(label)
				if dy := button.Y + button.H/2 - (row.Y + row.H/2); dy < -0.5 || dy > 0.5 {
					t.Fatalf("%s: row=%v button=%v", label, row, button)
				}
			}
			checkCenter("海辺の記録を折りたたむ")
			portal.click("海辺の記録を折りたたむ")
			checkCenter("海辺の記録を展開")
			portal.missing("H2 灯台、4行目")
			portal.click("海辺の記録を展開")
			portal.clickRole(ui.RoleTreeItem, "H2 灯台、4行目")
			if portal.app.active != original || original.editor.CaretLine() != 3 || !h.view.Focused(mode.body) {
				t.Fatal("inline heading did not reach the source line in the same editor")
			}
			shot("heading-jump")
			portal.click("進捗で絞り込む：すべての進捗")
			portal.click("アーカイブ")
			h.view.Frame()
			if !h.hasRow(archived) || h.hasRow(note) || h.hasRow(draft) {
				t.Fatal("archive filtering did not keep just the archived manuscript")
			}
			shot("archived")
			portal.click("進捗で絞り込む：アーカイブ")
			portal.click("すべての進捗")
			h.view.Frame()
			portal.click("原稿")
			if h.hasRow(draft) || !h.hasRow(note) {
				t.Fatal("manuscript collapse affected the materials section")
			}
			shot("manuscript-closed")
			portal.click("素材")
			if h.hasRow(note) || h.hasRow(imagePath) || h.hasRow(pdf) {
				t.Fatal("collapsed materials left rows visible")
			}
			shot("both-closed")
			portal.click("素材")
			portal.click("原稿")
			portal.app.settings.sidenoteMode = true
			portal.app.settings.showComments = true
			portal.app.settings.lineHeight = 1.5
			portal.app.applyAllEditorSettings()
			h.reveal(draft)
			draftRow := h.row(draft).Bounds
			h.view.RightClickAt(ui.Point{X: draftRow.X + draftRow.W/2, Y: draftRow.Y + draftRow.H/2})
			if err := h.view.ChooseMenuItem("パネルで開く"); err != nil {
				t.Fatal(err)
			}
			portal.settle()
			manuscript := portal.app.references[0]
			portal.find("原稿本文 海辺の記録.md")
			if manuscript.tab != original || manuscript.settings.horizontal != portal.app.settings.horizontal || manuscript.settings.typewriter {
				t.Fatal("manuscript panel settings or shared document")
			}
			shot("manuscript-panel")
			portal.app.hidePanel(&manuscript.panel, panelClosed)
			h.view.Frame()
			h.reveal(cape)
			other := h.row(cape).Bounds
			h.view.RightClickAt(ui.Point{X: other.X + other.W/2, Y: other.Y + other.H/2})
			if err := h.view.ChooseMenuItem("パネルで開く"); err != nil {
				t.Fatal(err)
			}
			portal.settle()
			panel := portal.app.references[0]
			if !panel.tab.panelOnly || !samePath(panel.path, cape) || portal.app.active != original || !panel.settings.sidenoteMode {
				t.Fatal("unopened manuscript did not open independently with sidenotes")
			}
			shot("other-manuscript")
			portal.app.hidePanel(&panel.panel, panelClosed)
			h.view.Frame()
			h.reveal(draft)
			portal.click("原稿")
			h.reveal(note)
			rect := h.row(note).Bounds
			h.view.RightClickAt(ui.Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2})
			if err := h.view.ChooseMenuItem("パネルで開く"); err != nil {
				t.Fatal(err)
			}
			portal.settle()
			a := portal.app
			if a.active != original || len(a.visibleTabs()) != 1 || len(a.references) != 1 {
				t.Fatal("panel replaced the active manuscript")
			}
			ref := a.references[0]
			if !ref.settings.horizontal || ref.settings.typewriter || ref.settings.guide || ref.settings.smoothTypewriter {
				t.Fatal("unexpected panel settings")
			}
			shot("formatted")
			ref.view.SetTextSelection(ui.TextInputRange{Start: 2, End: 4})
			ref.view.RequestRuby()
			h.view.Frame()
			if a.notation.view != ref.view || a.notation.request.Text != "メモ" {
				t.Fatal("ruby dialog targeted wrong editor")
			}
			h.view.Type("めも")
			portal.click("反映")
			if !strings.Contains(ref.tab.editor.Text().String(), "[メモ(rb,めも)]") || a.active != original {
				t.Fatal("ruby was not applied in panel")
			}
			shot("ruby")
			portal.click("ノート本文 メモ.md")
			h.view.Type("追記")
			h.view.Frame()
			if !strings.Contains(ref.tab.editor.Text().String(), "追記") || !ref.tab.editor.Dirty() {
				t.Fatal("panel input did not update the document")
			}
			a.autosaveDelay = autosaveDelay
			ref.tab.save.editedAt = a.now().Add(-2 * autosaveDelay)
			a.runAutosaves()
			deadline := time.After(5 * time.Second)
			for ref.tab.save.autosaving {
				select {
				case apply := <-portal.updates:
					apply()
				case <-deadline:
					t.Fatal("note autosave timed out")
				}
			}
			a.autosaveDelay = 0
			if saved, _, err := document.Read(note); err != nil || saved != ref.view.Text().String() || ref.tab.editor.Dirty() {
				t.Fatalf("note save: %q %v", saved, err)
			}
			a.openTreeReference(imagePath)
			h.view.Frame()
			a.openTreeReference(pdf)
			h.view.Frame()
			a.openTextPanel(note)
			h.view.Frame()
			if len(a.references) != 3 {
				t.Fatal("expected one panel per file")
			}
			for _, path := range []string{note, imagePath, pdf} {
				portal.find(filepath.Base(path) + "（表示中）")
			}
			shot("multi")
			secondPDF := filepath.Join(base, "別紙.pdf")
			if err := os.WriteFile(secondPDF, []byte(writingTreePDF()), 0600); err != nil {
				t.Fatal(err)
			}
			a.openTreeReference(rootImage)
			a.openTreeReference(secondPDF)
			if len(a.references) != 5 || a.references[3].image == nil || a.references[4].pages != 1 {
				t.Fatal("second image or PDF replaced existing panel")
			}
			a.references[4].zoom = 2
			a.hidePanel(&a.references[3].panel, panelClosed)
			if a.references[2].zoom != 1 || a.references[3].zoom != 2 {
				t.Fatal("PDF state was not independent")
			}
			a.hidePanel(&a.references[3].panel, panelClosed)
			a.hidePanel(&a.references[2].panel, panelClosed)
			a.hidePanel(&a.references[1].panel, panelClosed)
			a.hidePanel(&ref.panel, panelMinimized)
			h.view.Frame()
			rowClick(note)
			if a.active != ref.tab {
				t.Fatal("tab did not reuse the panel document")
			}
			a.active.editor.ReplaceSearchBody("タブからの変更")
			a.openTextPanel(note)
			h.view.Frame()
			if ref.view.Text().String() != "タブからの変更" {
				t.Fatal("panel missed tab edit")
			}
			a.closeTab(ref.tab)
			h.view.Frame()
			if a.active != original || ref.panel.status != panelOpen || !ref.tab.panelOnly {
				t.Fatal("closing tab lost panel")
			}
			a.selectTab(ref.tab)
			a.active.editor.ReplaceSearchBody("# メモ\n\n灯台の調査。\n")
			a.hidePanel(&ref.panel, panelClosed)
			h.view.Frame()
			openedNote := portal.app.active
			if openedNote == original || openedNote.file.Path != note || strings.Contains(strings.Join(h.view.Texts(), "\n"), "進捗: 完了") {
				t.Fatal("material note did not open as an ordinary tab without a progress marker")
			}
			shot("note")
			rowClick(imagePath)
			portal.find("資料 灯台.pngパネル")
			if portal.app.active != openedNote || portal.app.references[0].image == nil {
				t.Fatal("material image did not open over the current note")
			}
			shot("reference")
			portal.click("資料パネルを閉じる")
			rowClick(pdf)
			portal.find("資料 海図.pdfパネル")
			portal.find("1 / 1")
			portal.find("PDF の 1 ページ目")
			if portal.app.active != openedNote || len(portal.app.visibleTabs()) != 2 || portal.app.references[0].image == nil {
				t.Fatal("PDF navigation replaced the manuscript editor")
			}
			shot("pdf")
			portal.click("拡大")
			if portal.app.references[0].zoom <= 1 {
				t.Fatal("PDF zoom did not change")
			}
			portal.click("資料パネルを閉じる")
			portal.click("ライブラリ「試料ライブラリ」へ戻る")
			if portal.app.project.Path != library || h.row(rootNote).Level != 1 || !h.hasRow(rootImage) || h.hasRow(draft) {
				t.Fatal("library did not show its own files and references at the top level")
			}
			portal.missing("原稿")
			portal.missing("素材")
			portal.find("合計 19字")
			shot("library")
			rowClick(rootNote)
			if portal.app.active.file.Path != rootNote {
				t.Fatal("library note did not open in a tab")
			}
			shot("library-note")
			portal.click("海辺の試料作品")
			if portal.app.active != openedNote || original.editor.CaretLine() != 3 {
				t.Fatal("returning to the work lost the open tab or caret")
			}
			// Like Tauri's collapsedFolderPathsByWorkspace, the work keeps its
			// closed 原稿 section across the visit to the library.
			if h.hasRow(draft) {
				t.Fatal("returning to the work reopened the collapsed manuscript section")
			}
			portal.click("原稿")
			h.reveal(cape)
			portal.clickRole(ui.RoleTreeItem, "H1 岬、1行目")
			if portal.app.active.file.Path != cape || portal.app.active.editor.CaretLine() != 0 {
				t.Fatal("heading in an unopened manuscript did not open its file")
			}
			rowClick(draft)
			if portal.app.active != original || original.editor.CaretLine() != 3 {
				t.Fatal("reopening the original row lost the existing editor or its caret")
			}
			h.view.Key(ui.Cmd, ui.KeyEnd)
			h.view.Type("追")
			h.view.Frame()
			portal.find("72字")
			h.view.Key(ui.Cmd, ui.KeyZ)
			h.view.Frame()
			portal.find("71字")
			for path, want := range map[string]string{draft: draftText, configPath: string(savedConfig)} {
				data, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(data, []byte(want)) {
					t.Fatalf("navigation modified %s: %v", path, err)
				}
			}
		})
	}
}

func writingTreeShot(t *testing.T, h *portalHarness, label string) {
	t.Helper()
	dir := os.Getenv("THEN_WRITING_TREE_SCREENSHOTS")
	if dir == "" {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	f, err := os.Create(filepath.Join(dir, "go-writing-tree-"+h.mode.name+"-"+label+".png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, h.view.Image())
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatalf("capture: %v, close: %v", err, closeErr)
	}
}

func writingTreePDF() string {
	const drawing = "0 0.3 0.7 rg 30 40 240 120 re f\n"
	var pdf, offsets strings.Builder
	pdf.WriteString("%PDF-1.4\n")
	for i, object := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(drawing), drawing),
	} {
		fmt.Fprintf(&offsets, "%010d 00000 n \n", pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	fmt.Fprintf(&pdf, "xref\n0 5\n0000000000 65535 f \n%strailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", offsets.String(), pdf.Len())
	return pdf.String()
}

func TestPanelIMEDuringSave(t *testing.T) {
	for _, name := range []string{"note", "manuscript", "active", "docked"} {
		t.Run(name, func(t *testing.T) {
			fx := newSessionFixture(t)
			if err := os.WriteFile(filepath.Join(fx.work, ".then", "project.json"), []byte("{\"schemaVersion\":1,\"materialsFolder\":\"資料\"}"), 0600); err != nil {
				t.Fatal(err)
			}
			h := startSessionWithTabs(t, portalModes[0], fx, tabsDisplayToggle)
			a := h.app
			a.settings.sidenoteMode = true
			a.settings.horizontal = false
			a.applyAllEditorSettings()
			a.openPanel(&a.panels.outline)
			h.view.Frame()
			path, kind := fx.second, "原稿"
			if name == "note" {
				path, kind = filepath.Join(fx.work, "資料", "メモ.txt"), "ノート"
			} else if name == "active" {
				path = fx.first
			}
			a.openTextPanel(path)
			h.view.Frame()
			r := a.references[0]
			if name == "docked" {
				a.snapPanel(&r.panel, snapRight)
				h.view.Frame()
			}
			label := kind + "本文 " + filepath.Base(path)
			h.click(label)
			client := h.view.TextInputState().Client
			check := func(step string) {
				t.Helper()
				if client == nil || client != h.view.TextInputState().Client {
					t.Fatalf("%s: input client replaced", step)
				}
				active, off := h.view.TextInputActive()
				if !active || off || !h.view.Focused(label) || !r.view.HasFocus() {
					t.Fatalf("%s active=%v disabled=%v focused=%v editor=%v", step, active, off, h.view.Focused(label), r.view.HasFocus())
				}
			}
			check("click")
			h.view.Compose("はる", 2)
			check("compose")
			h.view.Type("春")
			check("commit")
			a.autosave(r.tab)
			h.view.Compose("あ", 1)
			check("next compose")
			deadline := time.After(5 * time.Second)
			for r.tab.save.autosaving {
				select {
				case apply := <-h.updates:
					apply()
					// Mirror main.go: the native postFileResult invalidates the entire app.
					a.bumpAll()
					h.view.Frame()
					check("async completion")
				case <-deadline:
					t.Fatal("save timed out")
				}
			}
			if !r.view.Composing() {
				t.Fatal("lost active preedit")
			}
			h.view.Compose("あさ", 2)
			check("after save")
			h.view.Type("朝")
			check("second commit")
			if !strings.Contains(r.view.Text().String(), "春朝") {
				t.Fatal("composition interrupted")
			}
			saved, _, err := document.Read(path)
			if err != nil || !strings.Contains(saved, "春") || strings.Contains(saved, "春あ") {
				t.Fatalf("save during composition: %v", err)
			}
			writingTreeShot(t, h, "ime-"+name)
		})
	}
}

func TestReferencePanelsPersistAcrossLibrariesAndRestart(t *testing.T) {
	const imageData = "iVBORw0KGgoAAAANSUhEUgAAAEAAAAAsCAIAAABaPSmoAAAAgklEQVR4nO3PoQ2AQBBE0WuFRqiDUAQNQTHXAgqLx6ERCBybEMwwXO4nX+/OS3ndii7ZFwBwLwDgXgDAvQCAewEA94LfAea+fQgAgJeAY19uFQO4igDRIwAAAAAAUDmgm7KiCBA9AgCgekAzjIoiQPQIAAAAmrufBcAdAHcA3AFwdwKHX1FHmCxFHgAAAABJRU5ErkJggg=="
	imageBytes, err := base64.StdEncoding.DecodeString(imageData)
	if err != nil {
		t.Fatal(err)
	}
	pdfBytes := writingTreePDF()
	shotDir := os.Getenv("THEN_REF_PERSIST_SHOTS")
	shot := func(h *portalHarness, label string) {
		t.Helper()
		if shotDir == "" {
			return
		}
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatal(err)
		}
		h.view.MoveTo(ui.Point{X: 0, Y: 0})
		h.view.Frame()
		f, err := os.Create(filepath.Join(shotDir, label+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, h.view.Image())
		if closeErr := f.Close(); err != nil || closeErr != nil {
			t.Fatalf("capture %s: %v, close: %v", label, err, closeErr)
		}
	}

	fx := newSessionFixture(t)
	libA := fx.library
	workA := fx.work
	libB := filepath.Join(fx.base, "別のライブラリ")
	workB := filepath.Join(libB, "別作品")

	imgA := filepath.Join(workA, "資料", "灯台.png")
	pdfA := filepath.Join(workA, "資料", "海図.pdf")
	noteA := filepath.Join(workA, "資料", "メモ.md")
	rootImgA := filepath.Join(libA, "資料", "共通地図.png")
	rootImgB := filepath.Join(libB, "資料", "別地図.png")

	writePortalTree(t, libA, map[string]string{
		"海辺の試料作品/.then/project.json": `{"schemaVersion":1,"materialsFolder":"資料"}`,
		"海辺の試料作品/資料/メモ.md":           "# 資料メモ\n\n潮の満ち引きを記録。\n",
		"海辺の試料作品/資料/灯台.png":          string(imageBytes),
		"海辺の試料作品/資料/海図.pdf":          pdfBytes,
		"資料/共通地図.png":                string(imageBytes),
	})
	writePortalTree(t, libB, map[string]string{
		".then/library.json":     `{"schemaVersion":1,"name":"別のライブラリ"}`,
		"別作品/.then/project.json": `{"schemaVersion":1}`,
		"別作品/01-別本文.md":          "# 別本文\n\n別のライブラリの物語。\n",
		"資料/別地図.png":             string(imageBytes),
	})

	h := startSessionWork(t, portalModes[0], fx)
	a := h.app
	original := a.active
	if original == nil || !samePath(original.file.Path, fx.first) {
		t.Fatalf("expected %s active, got %v", fx.first, original)
	}

	findRef := func(app *application, path string) *treeReference {
		for _, r := range app.references {
			if samePath(r.path, path) {
				return r
			}
		}
		return nil
	}

	// Open 4 reference panels in workA: floating image, right-docked zoomed PDF,
	// minimized panelOnly note, and manuscript panel sharing the active tab.
	a.openTreeReference(imgA)
	imgRef := findRef(a, imgA)
	if imgRef == nil {
		t.Fatal("image panel did not open")
	}
	imgFrame := ui.Rect{X: 88, Y: 72, W: 340, H: 250}
	imgRef.panel.frame = imgFrame

	a.openTreeReference(pdfA)
	pdfRef := findRef(a, pdfA)
	if pdfRef == nil {
		t.Fatal("PDF panel did not open")
	}
	a.snapPanel(&pdfRef.panel, snapRight)
	pdfRef.zoom = 1.5

	a.openTextPanel(noteA)
	noteRef := findRef(a, noteA)
	if noteRef == nil || !noteRef.tab.panelOnly {
		t.Fatal("note panel did not open as panelOnly")
	}
	a.hidePanel(&noteRef.panel, panelMinimized)
	noteRef.panel.restore = true

	a.openTextPanel(fx.first)
	msRef := findRef(a, fx.first)
	if msRef == nil || msRef.tab != original {
		t.Fatal("manuscript panel did not share active tab")
	}
	h.view.Frame()
	shot(h, "01-workA-before-switch")

	// Move to library A root: workA panels close cleanly; open a library-level reference.
	a.openWorkspace(libA)
	h.settle()
	if !samePath(a.project.Path, libA) || len(a.references) != 0 {
		t.Fatalf("moving to libA root left references open: project=%s refs=%d", a.project.Path, len(a.references))
	}
	a.openTreeReference(rootImgA)
	h.view.Frame()
	if r := findRef(a, rootImgA); r == nil || r.panel.status != panelOpen {
		t.Fatalf("libA root reference did not open: ref=%+v", r)
	}

	// Cross into a completely different library B: libA panels close cleanly.
	a.openWorkspace(libB)
	h.settle()
	if !samePath(a.project.Path, libB) || len(a.references) != 0 {
		t.Fatalf("moving to libB left references open: project=%s refs=%d", a.project.Path, len(a.references))
	}
	a.openTreeReference(rootImgB)
	h.view.Frame()
	if findRef(a, rootImgB) == nil {
		t.Fatal("libB reference did not open")
	}
	shot(h, "02-libB-with-own-ref")

	// Also visit workB inside libB, which has no reference panels.
	a.openWorkspace(workB)
	h.settle()
	if !samePath(a.project.Path, workB) || len(a.references) != 0 {
		t.Fatalf("moving to workB left references open: refs=%d", len(a.references))
	}

	// Return to libA root: its reference panel reappears.
	a.openWorkspace(libA)
	h.settle()
	if !samePath(a.project.Path, libA) || len(a.references) != 1 || findRef(a, rootImgA) == nil || findRef(a, rootImgA).image == nil {
		t.Fatalf("returning to libA root did not restore its reference panel: project=%s key=%q refs=%d saved=%+v", a.project.Path, workspaceTabsKey(libA), len(a.references), a.state.ReferencePanels)
	}
	shot(h, "03-libA-root-restored")

	// Return to workA: all 4 reference panels reappear with their states intact.
	a.openWorkspace(workA)
	h.settle()
	if !samePath(a.project.Path, workA) || len(a.references) != 4 {
		t.Fatalf("returning to workA restored %d panels, want 4", len(a.references))
	}
	if r := findRef(a, imgA); r == nil || r.panel.status != panelOpen || r.panel.frame != imgFrame || r.image == nil {
		t.Fatalf("restored image panel mismatch: %+v", r)
	}
	if r := findRef(a, pdfA); r == nil || r.panel.status != panelOpen || r.panel.snap != snapRight || r.zoom != 1.5 || r.image == nil || r.pages != 1 {
		t.Fatalf("restored PDF panel mismatch: %+v", r)
	}
	if r := findRef(a, noteA); r == nil || r.panel.status != panelMinimized || !r.panel.restore || r.tab == nil || !r.tab.panelOnly {
		t.Fatalf("restored note panel mismatch: %+v", r)
	}
	if len(a.visibleTabs()) != 1 {
		t.Fatalf("restored panelOnly note leaked into visibleTabs: %d", len(a.visibleTabs()))
	}
	restoredMs := findRef(a, fx.first)
	if restoredMs == nil || restoredMs.panel.status != panelOpen || restoredMs.tab != original {
		t.Fatalf("restored manuscript panel did not share active tab: %+v", restoredMs)
	}
	original.editor.ReplaceSearchBody("同期確認の本文")
	if restoredMs.view.Text().String() != "同期確認の本文" {
		t.Fatal("restored manuscript panel mirror did not stay synced with tab")
	}
	shot(h, "04-workA-restored")

	// Closing a panel forgets it; deleting a file while away skips it quietly.
	a.hidePanel(&findRef(a, imgA).panel, panelClosed)
	h.view.Frame()
	a.openWorkspace(libB)
	h.settle()
	if len(a.references) != 1 || findRef(a, rootImgB) == nil {
		t.Fatalf("returning to libB did not restore its reference panel: refs=%d", len(a.references))
	}
	if err := os.Remove(noteA); err != nil {
		t.Fatal(err)
	}
	a.openWorkspace(workA)
	h.settle()
	if len(a.references) != 2 || findRef(a, imgA) != nil || findRef(a, noteA) != nil || findRef(a, pdfA) == nil || findRef(a, fx.first) == nil {
		t.Fatalf("workA after close+delete had unexpected references: %d", len(a.references))
	}

	// Persist across full application restart.
	h.closeWindow()
	raw := rawState(t, fx.statePath)
	savedByWS, ok := raw["referencePanelsByWorkspace"].(map[string]any)
	if !ok || savedByWS[workspaceTabsKey(workA)] == nil || savedByWS[workspaceTabsKey(libA)] == nil || savedByWS[workspaceTabsKey(libB)] == nil {
		t.Fatalf("app-state.json missing referencePanelsByWorkspace entries: %v", raw["referencePanelsByWorkspace"])
	}

	restarted := newSessionHarness(t, portalModes[0], fx)
	ra := restarted.app
	if ra.portalOpen() || !samePath(ra.project.Path, workA) {
		t.Fatalf("restart did not reopen workA: portal=%v project=%v", ra.portalOpen(), ra.project)
	}
	if len(ra.references) != 2 {
		t.Fatalf("restart restored %d reference panels, want 2", len(ra.references))
	}
	if r := findRef(ra, pdfA); r == nil || r.panel.status != panelOpen || r.panel.snap != snapRight || r.zoom != 1.5 || r.image == nil {
		t.Fatalf("restart PDF panel mismatch: %+v", r)
	}
	if r := findRef(ra, fx.first); r == nil || r.panel.status != panelOpen || r.tab != ra.active {
		t.Fatalf("restart manuscript panel did not reuse restored active tab: %+v", r)
	}
	if len(ra.visibleTabs()) != 1 {
		t.Fatalf("restart duplicated manuscript tab: %d", len(ra.visibleTabs()))
	}
	shot(restarted, "05-workA-after-restart")
}

func writingTreeMultiPagePDF(pages int) string {
	const drawing = "0 0.3 0.7 rg 30 40 240 120 re f\n"
	var pdf, offsets strings.Builder
	pdf.WriteString("%PDF-1.4\n")
	var kids []string
	for i := 0; i < pages; i++ {
		kids = append(kids, fmt.Sprintf("%d 0 R", 3+i))
	}
	contentObj := 3 + pages
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", pages, strings.Join(kids, " ")),
	}
	for i := 0; i < pages; i++ {
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents %d 0 R >>", contentObj))
	}
	objects = append(objects, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(drawing), drawing))
	for i, object := range objects {
		fmt.Fprintf(&offsets, "%010d 00000 n \n", pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n%strailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, offsets.String(), len(objects)+1, pdf.Len())
	return pdf.String()
}

func TestReferencePanelPersistenceEdgeCases(t *testing.T) {
	const imageData = "iVBORw0KGgoAAAANSUhEUgAAAEAAAAAsCAIAAABaPSmoAAAAgklEQVR4nO3PoQ2AQBBE0WuFRqiDUAQNQTHXAgqLx6ERCBybEMwwXO4nX+/OS3ndii7ZFwBwLwDgXgDAvQCAewEA94LfAea+fQgAgJeAY19uFQO4igDRIwAAAAAAUDmgm7KiCBA9AgCgekAzjIoiQPQIAAAAmrufBcAdAHcA3AFwdwKHX1FHmCxFHgAAAABJRU5ErkJggg=="
	imageBytes, err := base64.StdEncoding.DecodeString(imageData)
	if err != nil {
		t.Fatal(err)
	}
	shotDir := os.Getenv("THEN_REF_PERSIST_SHOTS")
	shot := func(h *portalHarness, label string) {
		t.Helper()
		if shotDir == "" {
			return
		}
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatal(err)
		}
		h.view.MoveTo(ui.Point{X: 0, Y: 0})
		h.view.Frame()
		f, err := os.Create(filepath.Join(shotDir, label+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, h.view.Image())
		if closeErr := f.Close(); err != nil || closeErr != nil {
			t.Fatalf("capture %s: %v, close: %v", label, err, closeErr)
		}
	}

	fx := newSessionFixture(t)
	libA := fx.library
	workA := fx.work
	libB := filepath.Join(fx.base, "Booksライブラリ")

	imgA := filepath.Join(workA, "資料", "灯台.png")
	pdfA := filepath.Join(workA, "資料", "海図.pdf")
	noteA := filepath.Join(workA, "資料", "メモ.md")
	outsideImg := filepath.Join(libB, "資料", "外部.png")

	writePortalTree(t, libA, map[string]string{
		"海辺の試料作品/.then/project.json": `{"schemaVersion":1,"materialsFolder":"資料"}`,
		"海辺の試料作品/資料/メモ.md":           "# メモ\n\n元のメモ内容。\n",
		"海辺の試料作品/資料/灯台.png":          string(imageBytes),
		"海辺の試料作品/資料/海図.pdf":          writingTreeMultiPagePDF(2),
	})
	writePortalTree(t, libB, map[string]string{
		".then/library.json": `{"schemaVersion":1,"name":"Booksライブラリ"}`,
		"資料/外部.png":          string(imageBytes),
	})

	h := startSessionWork(t, portalModes[0], fx)
	a := h.app
	findRef := func(path string) *treeReference {
		for _, r := range a.references {
			if samePath(r.path, path) {
				return r
			}
		}
		return nil
	}

	// 1. Dock two reference panels on the right (top & bottom) without prior
	// floating frames, open PDF on page 2, and open a panelOnly note.
	a.openTreeReference(imgA)
	imgRef := findRef(imgA)
	imgRef.panel.frame = ui.Rect{}
	a.snapPanel(&imgRef.panel, snapRightTop)

	a.openTreeReference(pdfA)
	pdfRef := findRef(pdfA)
	pdfRef.panel.frame = ui.Rect{}
	a.snapPanel(&pdfRef.panel, snapRightBottom)
	a.loadTreeReference(pdfRef, 1)
	if pdfRef.page != 1 || pdfRef.pages != 2 {
		t.Fatalf("expected 2-page PDF on page 2, got page=%d pages=%d", pdfRef.page, pdfRef.pages)
	}

	a.openTextPanel(noteA)
	h.view.Frame()

	// 2. Move to Books library and dock the Search panel full-height on the right.
	a.openWorkspace(libB)
	h.settle()
	a.openPanel(&a.panels.search)
	a.snapPanel(&a.panels.search, snapRight)
	h.view.Frame()
	if a.panels.search.status != panelOpen || a.panels.search.snap != snapRight {
		t.Fatalf("search panel did not dock full-right in Books: status=%v snap=%v", a.panels.search.status, a.panels.search.snap)
	}

	// 3. External changes while away:
	//    - Shrink PDF from 2 pages to 1 page.
	//    - Edit note content externally.
	//    - Inject out-of-scope and mismatched-type entries into saved state.
	if err := os.WriteFile(pdfA, []byte(writingTreeMultiPagePDF(1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(noteA, []byte("# メモ\n\n外部エディタで更新されたメモ。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	workAKey := workspaceTabsKey(workA)
	a.state.ReferencePanels[workAKey] = append(a.state.ReferencePanels[workAKey],
		persistedReferencePanel{Path: outsideImg, Text: false, Status: "open"},
		persistedReferencePanel{Path: imgA, Text: true, Status: "open"},
		persistedReferencePanel{Path: noteA, Text: false, Status: "open"},
	)

	// 4. Return to workA:
	//    - Books's full-right Search panel must NOT be shrunk or evicted.
	//    - Both previously right-docked references fall back to floating without
	//      overlapping identically at the default position.
	//    - Shrunk PDF falls back safely from page 2 to page 1 (index 0).
	//    - Note loads the externally updated content.
	//    - Out-of-scope / mismatched entries are skipped.
	a.openWorkspace(workA)
	h.settle()
	if a.panels.search.status != panelOpen || a.panels.search.snap != snapRight {
		t.Fatalf("existing right-docked Search panel was altered on return: status=%v snap=%v", a.panels.search.status, a.panels.search.snap)
	}
	if len(a.references) != 3 {
		t.Fatalf("expected 3 valid restored references, got %d", len(a.references))
	}
	if findRef(outsideImg) != nil {
		t.Fatal("out-of-scope reference panel was restored")
	}
	rImg := findRef(imgA)
	rPDF := findRef(pdfA)
	rNote := findRef(noteA)
	if rImg == nil || rPDF == nil || rNote == nil {
		t.Fatalf("missing expected references: img=%v pdf=%v note=%v", rImg != nil, rPDF != nil, rNote != nil)
	}
	if rImg.panel.snap != snapNone || rPDF.panel.snap != snapNone {
		t.Fatalf("conflicting references should fall back to floating: img=%v pdf=%v", rImg.panel.snap, rPDF.panel.snap)
	}
	if rImg.panel.frame == rPDF.panel.frame && rImg.panel.frame.W > 0 {
		t.Fatalf("floating fallback panels overlapped identically: %+v", rImg.panel.frame)
	}
	if rPDF.failed || rPDF.image == nil || rPDF.pages != 1 || rPDF.page != 0 {
		t.Fatalf("shrunk PDF did not fall back to last valid page: failed=%v img=%v page=%d pages=%d", rPDF.failed, rPDF.image != nil, rPDF.page, rPDF.pages)
	}
	if !strings.Contains(rNote.view.Text().String(), "外部エディタで更新されたメモ。") {
		t.Fatalf("restored note did not pick up external edit: %q", rNote.view.Text().String())
	}
	shot(h, "06-edge-dock-conflict-and-external")

	// 5. External modification conflict on an open panelOnly note triggers the
	// conflict prompt even while the main manuscript tab is active.
	if err := os.WriteFile(noteA, []byte("# メモ\n\nさらに別の外部変更。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rNote.tab.editor.ReplaceSearchBody("# メモ\n\nThen側での追記。\n")
	a.autosave(rNote.tab)
	deadline := time.After(5 * time.Second)
	for rNote.tab.save.autosaving {
		select {
		case apply := <-h.updates:
			apply()
		case <-deadline:
			t.Fatal("panelOnly conflict autosave timed out")
		}
	}
	h.view.Frame()
	if !a.prompt.open || a.prompt.kind != "conflict" || a.prompt.tab != rNote.tab {
		t.Fatalf("external conflict on panelOnly note did not open prompt: open=%v kind=%q tabMatch=%v", a.prompt.open, a.prompt.kind, a.prompt.tab == rNote.tab)
	}
	a.answerPrompt("primary")
	h.view.Frame()
	if !strings.Contains(rNote.view.Text().String(), "さらに別の外部変更。") {
		t.Fatalf("reloading conflicted panelOnly note did not update mirror: %q", rNote.view.Text().String())
	}

	// 6. Complementary dock slot (Search snapRightTop + PDF snapRightBottom)
	// still docks cleanly together without clobbering Search.
	a.snapPanel(&a.panels.search, snapRightTop)
	a.snapPanel(&rPDF.panel, snapRightBottom)
	h.view.Frame()
	a.openWorkspace(libB)
	h.settle()
	a.openWorkspace(workA)
	h.settle()
	if a.panels.search.snap != snapRightTop {
		t.Fatalf("search snap changed: %v", a.panels.search.snap)
	}
	if r := findRef(pdfA); r == nil || r.panel.snap != snapRightBottom {
		t.Fatalf("complementary right-bottom PDF did not re-dock: %+v", r)
	}
	shot(h, "07-edge-complementary-dock")
}
