package main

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
			portal.find("合計 71字")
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
			portal.click("海辺の記録を折りたたむ")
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
			portal.find("合計 72字")
			h.view.Key(ui.Cmd, ui.KeyZ)
			h.view.Frame()
			portal.find("合計 71字")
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
