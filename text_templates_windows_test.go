package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestTextTemplateDragDropAndInlineEdit(t *testing.T) {
	fx := newSessionFixture(t)
	if _, err := document.UpdateTextTemplates(fx.library, func(data *document.TextTemplates) error {
		data.Folders = []string{"シリーズA", "シリーズB"}
		data.Entries = []document.TextTemplate{
			{ID: "a1", Title: "章末の案内", Body: "　次回もお楽しみに。\n更新予定のお知らせ", Folder: "シリーズA"},
			{ID: "a2", Title: "冒頭のあいさつ", Body: "お読みいただきありがとうございます。", Folder: "シリーズA"},
			{ID: "b1", Title: "視点切替", Body: "＊　＊　＊\n", Folder: "シリーズB"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	h.openAuxPanel(textTemplatesTitle)
	dragBounds := func(from, to ui.Rect, part float32) {
		x0, y0 := from.X+from.W/3, from.Y+from.H/2
		x1, y1 := to.X+to.W/3, to.Y+to.H*part
		h.view.Press(ui.Point{X: x0, Y: y0}, 0)
		for i := 1; i <= 8; i++ {
			h.view.MoveTo(ui.Point{X: x0 + (x1-x0)*float32(i)/8, Y: y0 + (y1-y0)*float32(i)/8})
			h.view.Frame()
		}
		h.view.Release(ui.Point{X: x1, Y: y1})
		h.view.Frame()
		h.view.Frame()
	}
	read := func() document.TextTemplates {
		t.Helper()
		data, err := document.ReadTextTemplates(fx.library)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	// 1. Drag folder header "シリーズB" above "未分類" to reorder folders directly.
	srcFolder, ok := h.view.AccessByRole(ui.RoleTreeItem, "シリーズB")
	if !ok {
		t.Fatalf("missing folder header シリーズB")
	}
	dstFolder, ok := h.view.AccessByRole(ui.RoleTreeItem, "未分類")
	if !ok {
		t.Fatalf("missing folder header 未分類")
	}
	dragBounds(srcFolder.Bounds, dstFolder.Bounds, 0.2)
	if got := read().OrderedFolders(); !slices.Equal(got, []string{"シリーズB", "", "シリーズA"}) {
		t.Fatalf("folder D&D order = %q, want [シリーズB \"\" シリーズA]", got)
	}

	// 2. Drag template "冒頭のあいさつ" above "章末の案内" within the same folder.
	srcEntry, ok := h.view.AccessByRole(ui.RoleButton, "冒頭のあいさつ")
	if !ok {
		t.Fatalf("missing entry 冒頭のあいさつ")
	}
	dstEntry, ok := h.view.AccessByRole(ui.RoleButton, "章末の案内")
	if !ok {
		t.Fatalf("missing entry 章末の案内")
	}
	dragBounds(srcEntry.Bounds, dstEntry.Bounds, 0.2)
	data := read()
	var seriesA []string
	for _, e := range data.Entries {
		if e.Folder == "シリーズA" {
			seriesA = append(seriesA, e.Title)
		}
	}
	if !slices.Equal(seriesA, []string{"冒頭のあいさつ", "章末の案内"}) {
		t.Fatalf("entry D&D order in シリーズA = %q", seriesA)
	}

	// 3. Drag template "視点切替" onto folder header "未分類" to move across folders.
	moveSrc, ok := h.view.AccessByRole(ui.RoleButton, "視点切替")
	if !ok {
		t.Fatalf("missing entry 視点切替")
	}
	moveDst, ok := h.view.AccessByRole(ui.RoleTreeItem, "未分類")
	if !ok {
		t.Fatalf("missing folder 未分類")
	}
	dragBounds(moveSrc.Bounds, moveDst.Bounds, 0.5)
	data = read()
	idx := data.Index("b1")
	if idx < 0 || data.Entries[idx].Folder != "" {
		t.Fatalf("entry was not moved to uncategorized: %+v", data.Entries)
	}
	writeTaskShot(t, "text-template-dnd", h.view.Image())

	// 4. Inline edit an existing template inside the panel (no modal dialog).
	h.view.Advance(600 * time.Millisecond)
	h.clickRole(ui.RoleButton, "章末の案内")
	h.clickRole(ui.RoleButton, "編集")
	if h.app.textTemplates.dialog.open {
		t.Fatal("editing from panel should be inline, not a modal dialog")
	}
	writeTaskShot(t, "text-template-inline-edit", h.view.Image())
	h.typeInto(ui.RoleTextField, "タイトル", "章末の定型案内")
	h.clickRole(ui.RoleButton, "保存")
	data = read()
	if idx := data.Index("a1"); idx < 0 || data.Entries[idx].Title != "章末の定型案内" {
		t.Fatalf("inline edit did not save: %+v", data.Entries)
	}

	// 5. Inline create a new template inside the panel (no modal dialog).
	h.clickRole(ui.RoleButton, "新規テンプレート")
	if h.app.textTemplates.dialog.open {
		t.Fatal("creating from panel should be inline, not a modal dialog")
	}
	h.typeInto(ui.RoleTextField, "タイトル", "即席スニペット")
	h.typeInto(ui.RoleTextField, "文章", "パネル内でそのまま登録した本文")
	writeTaskShot(t, "text-template-inline-create", h.view.Image())
	h.clickRole(ui.RoleButton, "保存")
	data = read()
	if !slices.ContainsFunc(data.Entries, func(e document.TextTemplate) bool {
		return e.Title == "即席スニペット" && e.Body == "パネル内でそのまま登録した本文"
	}) {
		t.Fatalf("inline create did not save: %+v", data.Entries)
	}
}

func TestTextTemplateFolderOrder(t *testing.T) {
	fx := newSessionFixture(t)
	if _, err := document.UpdateTextTemplates(fx.library, func(data *document.TextTemplates) error {
		data.Folders = []string{"シリーズA", "シリーズB"}
		data.Entries = []document.TextTemplate{
			{ID: "a1", Title: "章末の案内", Body: "　次回もお楽しみに。\n更新予定のお知らせ", Folder: "シリーズA"},
			{ID: "b1", Title: "視点切替", Body: "＊　＊　＊\n", Folder: "シリーズB"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	h.openAuxPanel(textTemplatesTitle)
	readOrder := func(want []string) {
		t.Helper()
		data, err := document.ReadTextTemplates(fx.library)
		if err != nil || !slices.Equal(data.OrderedFolders(), want) {
			t.Fatalf("stored folder order = %q, %v; want %q", data.OrderedFolders(), err, want)
		}
	}
	openOrder := func() {
		t.Helper()
		h.click("テンプレートの操作")
		h.click("フォルダーを並べ替え…")
	}
	openOrder()
	h.clickRole(ui.RoleButton, "「未分類」を下へ移動")
	h.clickRole(ui.RoleButton, "キャンセル")
	readOrder([]string{"", "シリーズA", "シリーズB"})

	openOrder()
	h.clickRole(ui.RoleButton, "「シリーズB」を上へ移動")
	h.clickRole(ui.RoleButton, "「シリーズB」を上へ移動")
	h.clickRole(ui.RoleButton, "「未分類」を下へ移動")
	writeTaskShot(t, "text-template-folder-order", h.view.Image())
	h.clickRole(ui.RoleButton, "保存")
	readOrder([]string{"シリーズB", "シリーズA", ""})

	h.app.loadTextTemplates()
	h.app.bumpPanels()
	h.view.Frame()
	writeTaskShot(t, "text-template-tree-ordered", h.view.Image())
	var y float32
	for _, name := range []string{"シリーズB", "シリーズA", "未分類"} {
		header, ok := h.view.AccessByRole(ui.RoleTreeItem, name)
		if !ok || header.Bounds.Y <= y {
			t.Fatalf("folder header %q not in order: %+v; visible %q", name, header, h.view.Texts())
		}
		y = header.Bounds.Y
	}
	// Inline rename folder directly on the folder header.
	h.click("「シリーズB」の操作")
	h.click("フォルダー名を変更…")
	if h.app.textTemplates.dialog.open {
		t.Fatal("folder rename from panel should be inline")
	}
	h.typeInto(ui.RoleTextField, "フォルダー名", "完結シリーズ")
	h.clickRole(ui.RoleButton, "保存")
	readOrder([]string{"完結シリーズ", "シリーズA", ""})

	// Move folder down directly from the folder header action menu.
	h.click("「完結シリーズ」の操作")
	h.click("下へ移動")
	readOrder([]string{"シリーズA", "完結シリーズ", ""})
}

func TestTextTemplatePanelAndPalette(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.WriteFile(fx.first, []byte(sessionDraft+"　次回もお楽しみに。\r\n更新予定のお知らせ\r\n次回の見出し\r\n前回への案内\r\n関連作品への案内\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	view, a := h.view, h.app
	if a.textTemplateLibrary() != fx.library {
		t.Fatalf("library = %q", a.textTemplateLibrary())
	}
	paletteCommand := func(label, query string) {
		t.Helper()
		view.Key(ui.Cmd, ui.KeyP)
		view.Type(query)
		view.Frame()
		h.clickRole(ui.RoleButton, label)
		view.Frame()
	}
	read := func() document.TextTemplates {
		t.Helper()
		data, err := document.ReadTextTemplates(fx.library)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	h.openAuxPanel(textTemplatesTitle)
	h.click("テンプレートの操作")
	h.click("フォルダーを作成…")
	if a.textTemplates.dialog.open {
		t.Fatal("folder creation from panel should be inline")
	}
	view.Type("海辺シリーズ")
	h.clickRole(ui.RoleButton, "作成")
	if got := read().Folders; len(got) != 1 || got[0] != "海辺シリーズ" {
		t.Fatalf("folders = %v", got)
	}

	ed := a.active.editor
	original := ed.Text().String()
	start := len([]rune("# 海辺の記録\n"))
	selected := strings.TrimPrefix(original, "# 海辺の記録\n")
	ed.SetTextSelection(ui.TextInputRange{Start: start, End: start + len([]rune(selected))})
	ed.Focus()
	view.Frame()
	paletteCommand(saveTextTemplateLabel+"…", "選択範囲を文章テンプレート")
	view.Type("章末の案内")
	view.Frame()
	writeTaskShot(t, "text-template-register", view.Image())
	h.clickRole(ui.RoleButton, "保存")
	data := read()
	if len(data.Entries) != 1 || data.Entries[0].Title != "章末の案内" || data.Entries[0].Body != selected || data.Entries[0].Folder != "海辺シリーズ" {
		t.Fatalf("stored templates = %#v", data.Entries)
	}
	if ed.Text().String() != original {
		t.Fatal("registering changed the manuscript")
	}

	// Add a second template to make tree & search & snippets clear in screenshots.
	if _, err := document.UpdateTextTemplates(fx.library, func(col *document.TextTemplates) error {
		col.Entries = append(col.Entries, document.TextTemplate{
			ID:     "scene-break",
			Title:  "場面転換の区切り",
			Body:   "\n　　　＊　＊　＊\n",
			Folder: "",
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a.loadTextTemplates()
	a.bumpPanels()
	view.Frame()

	end := len([]rune(original))
	ed.SetTextSelection(ui.TextInputRange{Start: end, End: end})
	view.Frame()
	if !view.HasText("章末の案内") || !view.HasText(strings.TrimSpace(selected)) {
		t.Fatalf("missing preview: %q", view.Texts())
	}
	if preview, ok := view.AccessByRole(ui.RoleGroup, "文章テンプレートのプレビュー"); !ok || preview.Bounds.H < 36 || preview.Bounds.H > 104 {
		t.Fatalf("preview should fit within 104 DIP: %+v", preview.Bounds)
	}
	writeTaskShot(t, "text-template-panel", view.Image())
	assertCollapsed := func() {
		t.Helper()
		if _, exists := view.AccessNamed("文章テンプレートのプレビュー"); exists ||
			!view.HasText("章末の案内") || a.textTemplates.selected != "" {
			t.Fatalf("expected collapsed tree list: %q", view.Texts())
		}
	}
	// Close preview with header X button.
	h.clickRole(ui.RoleButton, "プレビューを閉じる")
	assertCollapsed()
	writeTaskShot(t, "text-template-list-only", view.Image())

	// Single click expands, and clicking again after double-click interval collapses.
	view.Advance(600 * time.Millisecond)
	h.clickRole(ui.RoleButton, "章末の案内")
	if _, exists := view.AccessNamed("文章テンプレートのプレビュー"); !exists {
		t.Fatalf("expected expanded preview after single click")
	}
	view.Advance(600 * time.Millisecond)
	h.clickRole(ui.RoleButton, "章末の案内")
	assertCollapsed()

	// Quick hover insert button inserts directly without expanding.
	h.clickRole(ui.RoleButton, "「章末の案内」を挿入")
	if got := ed.Text().String(); got != original+selected {
		t.Fatalf("quick button insertion: %q", got)
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if got := ed.Text().String(); got != original {
		t.Fatalf("one undo after quick button insertion: %q", got)
	}

	// Double-click inserts directly.
	view.Advance(600 * time.Millisecond)
	h.clickRole(ui.RoleButton, "章末の案内")
	h.clickRole(ui.RoleButton, "章末の案内")
	if got := ed.Text().String(); got != original+selected {
		t.Fatalf("double-click insertion: %q", got)
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if got := ed.Text().String(); got != original {
		t.Fatalf("one undo after double-click insertion: %q", got)
	}

	// Expanded card primary insert button also works.
	if a.textTemplates.selected == "" {
		view.Advance(600 * time.Millisecond)
		h.clickRole(ui.RoleButton, "章末の案内")
	}
	h.clickRole(ui.RoleButton, "挿入")
	if got := ed.Text().String(); got != original+selected {
		t.Fatalf("panel insertion: %q", got)
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if got := ed.Text().String(); got != original {
		t.Fatalf("one undo after panel insertion: %q", got)
	}

	// Panel search filters by body text as well.
	h.typeInto(ui.RoleTextField, "テンプレートを検索", "更新予定")
	view.Frame()
	if !view.HasText("章末の案内") || view.HasText("場面転換の区切り") {
		t.Fatalf("search filter failed: %q", view.Texts())
	}
	h.typeInto(ui.RoleTextField, "テンプレートを検索", "")
	view.Frame()

	// Palette supports searching by folder and body text, showing snippet.
	paletteCommand(insertTextTemplateLabel+"…", insertTextTemplateLabel)
	view.Type("更新予定")
	view.Frame()
	if !view.HasText("章末の案内") || !view.Focused("文章テンプレートを検索") {
		t.Fatalf("template picker lacks result or input focus: %q", view.Texts())
	}
	writeTaskShot(t, "text-template-palette", view.Image())
	view.Key(0, ui.KeyEnter)
	view.Frame()
	if got := ed.Text().String(); got != original+selected {
		t.Fatalf("palette insertion: %q", got)
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if got := ed.Text().String(); got != original {
		t.Fatalf("one undo after palette insertion: %q", got)
	}

	// Edit template inline and delete folder.
	if a.textTemplates.selected == "" {
		view.Advance(600 * time.Millisecond)
		h.clickRole(ui.RoleButton, "章末の案内")
	}
	h.clickRole(ui.RoleButton, "編集")
	h.typeInto(ui.RoleTextField, "タイトル", "連載の案内")
	h.clickRole(ui.RoleButton, "保存")
	h.click("「海辺シリーズ」の操作")
	h.click("フォルダーを削除…")
	view.Frame()
	writeTaskShot(t, "text-template-delete-confirm", view.Image())
	h.clickRole(ui.RoleButton, "キャンセル")
	if a.prompt.open || len(read().Folders) != 1 {
		t.Fatalf("cancel did not close the delete prompt: open=%v", a.prompt.open)
	}
	h.click("「海辺シリーズ」の操作")
	h.click("フォルダーを削除…")
	h.clickRole(ui.RoleButton, "削除")
	data = read()
	if len(data.Folders) != 0 || len(data.Entries) != 2 {
		t.Fatalf("after editing and deleting folder: %+v", data)
	}
	idx := slices.IndexFunc(data.Entries, func(e document.TextTemplate) bool { return e.Title == "連載の案内" })
	if idx < 0 || data.Entries[idx].Folder != "" {
		t.Fatalf("edited entry missing or folder not reset: %+v", data.Entries)
	}

	// Inline folder creation inside the selection-registration dialog still works.
	ed.SetTextSelection(ui.TextInputRange{Start: start, End: start + len([]rune(selected))})
	ed.Focus()
	view.Frame()
	paletteCommand(saveTextTemplateLabel+"…", "選択範囲を文章テンプレート")
	h.clickRole(ui.RoleButton, "新しいフォルダーを追加")
	h.typeInto(ui.RoleTextField, "新しいフォルダー名", "即席フォルダー")
	h.clickRole(ui.RoleButton, "追加")
	h.typeInto(ui.RoleTextField, "タイトル", "テスト定型")
	h.clickRole(ui.RoleButton, "保存")
	data = read()
	if !slices.Contains(data.Folders, "即席フォルダー") {
		t.Fatalf("inline folder in register dialog was not saved: %+v", data.Folders)
	}

	other := filepath.Join(fx.library, "もう一つの作品")
	writePortalTree(t, other, map[string]string{".then/project.json": `{"schemaVersion":1}`})
	project, err := document.ReadProject(other)
	if err != nil {
		t.Fatal(err)
	}
	a.setProject(project)
	view.Frame()
	if !view.HasText("連載の案内") {
		t.Fatal("template was not shared with the other work")
	}

	standalone := filepath.Join(fx.base, "単独作品")
	writePortalTree(t, standalone, map[string]string{".then/project.json": `{"schemaVersion":1}`})
	project, err = document.ReadProject(standalone)
	if err != nil {
		t.Fatal(err)
	}
	a.setProject(project)
	view.Frame()
	if view.HasText("連載の案内") || !view.HasText(textTemplateNeedsLibrary) {
		t.Fatal("standalone work did not show the library requirement")
	}
}

func TestTextTemplateTargetsActiveManuscript(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[1], fx)
	a, view := h.app, h.view
	entry := document.TextTemplate{ID: "entry", Title: "場面のひな型", Body: "場面\n視点人物：😀\n"}
	if _, err := document.UpdateTextTemplates(fx.library, func(data *document.TextTemplates) error {
		data.Entries = []document.TextTemplate{entry}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	insertUsingPalette := func() {
		t.Helper()
		view.Key(ui.Cmd, ui.KeyP)
		view.Type(insertTextTemplateLabel)
		view.Key(0, ui.KeyEnter)
		view.Type(entry.Title)
		view.Key(0, ui.KeyEnter)
		view.Frame()
	}
	base := a.active.editor.Text().String()
	a.openSameFileSplit(a.active)
	view.Frame()
	a.swapSameFileFocus()
	view.Frame()
	a.active.editor.SetTextSelection(ui.TextInputRange{Start: 0, End: 1})
	view.Frame()
	insertUsingPalette()
	if !a.split.activeRight || a.active.editor.Text().String() != entry.Body+base[1:] || a.split.mirror.Text().String() != entry.Body+base[1:] {
		t.Fatal("insertion did not replace the right pane's selection")
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if a.active.editor.Text().String() != base {
		t.Fatal("one undo did not restore the split manuscript")
	}
	a.closeDocumentSplit()
	a.openContinuousMode(fx.work)
	view.Frame()
	view.Key(ui.Cmd, ui.KeyEnd)
	view.Key(0, ui.KeyRight)
	view.Frame()
	section := a.continuousActiveSection()
	if section == nil || section.path != fx.second {
		t.Fatalf("second manuscript is not active: %+v", section)
	}
	before := section.tab.editor.Text().String()
	insertUsingPalette()
	if section.tab.editor.Text().String() != entry.Body+before || a.active.editor.Text().String() != base {
		t.Fatal("template was not inserted into only the active continuous manuscript")
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if section.tab.editor.Text().String() != before {
		t.Fatal("one undo did not restore the continuous manuscript")
	}
}

func TestTextTemplateMenuAim(t *testing.T) {
	fx := newSessionFixture(t)
	if _, err := document.UpdateTextTemplates(fx.library, func(data *document.TextTemplates) error {
		data.Folders = []string{"序章", "第一章", "第二章", "終章"}
		data.Entries = []document.TextTemplate{{ID: "opening", Title: "冒頭の情景", Body: "港の朝。"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	h.openAuxPanel(textTemplatesTitle)
	v := h.view
	for _, state := range []string{"collapsed", "expanded"} {
		if state == "expanded" {
			h.clickRole(ui.RoleButton, "冒頭の情景")
		}
		card, ok := v.AccessByRole(ui.RoleButton, "冒頭の情景")
		if !ok {
			t.Fatal("template missing")
		}
		v.RightClickAt(ui.Point{X: card.Bounds.X + 10, Y: card.Bounds.Y + card.Bounds.H/2})
		row, ok := v.Find("フォルダーへ移動")
		if !ok {
			t.Fatal("missing folder menu", state)
		}
		v.MoveTo(ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2})
		dest, ok := v.AccessByRole(ui.RoleMenuItemRadio, "終章")
		if !ok {
			t.Fatal("missing destination", state, v.Texts())
		}
		del, ok := v.Find("削除…")
		if !ok {
			t.Fatal("missing delete")
		}
		x := row.X + row.W - 6
		if dest.Bounds.X < row.X {
			x = row.X + 6
		}
		v.MoveTo(ui.Point{X: x, Y: del.Y + del.H/2})
		if _, ok := v.AccessByRole(ui.RoleMenuItemRadio, "終章"); !ok {
			t.Fatal("crossing delete closed menu", state)
		}
		v.MoveTo(ui.Point{X: dest.Bounds.X + dest.Bounds.W/2, Y: dest.Bounds.Y + dest.Bounds.H/2})
		v.Advance(400 * time.Millisecond)
		if _, ok := v.AccessByRole(ui.RoleMenuItemRadio, "終章"); !ok {
			t.Fatal("submenu closed after arrival", state)
		}
		savePanelDockPNG(t, v, os.Getenv("THEN_MENU_AIM_PNG"), state+".png")
		v.Key(0, ui.KeyEscape)
		v.Key(0, ui.KeyEscape)
		v.Frame()
	}
}

func TestTextTemplateEditorContextMenu(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	a, view := h.app, h.view
	ed := a.active.editor
	ed.SetTextSelection(ui.TextInputRange{Start: 0, End: 5})
	ed.Focus()
	view.Frame()

	if err := view.RightClick("縦書き本文"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !view.HasText(textTemplatesTitle) {
		t.Fatalf("missing text template context submenu: %q", view.Texts())
	}
	if err := view.Hover(textTemplatesTitle); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !view.HasText(saveTextTemplateLabel+"…") || !view.HasText(insertTextTemplateLabel+"…") {
		t.Fatalf("missing submenu items: %q", view.Texts())
	}
	h.click(saveTextTemplateLabel + "…")
	view.Frame()
	if !a.textTemplates.dialog.open || !a.textTemplates.dialog.fromSelection {
		t.Fatalf("context menu did not open register dialog: %+v", a.textTemplates.dialog)
	}
}

func TestTextTemplateStandardThemeRadii(t *testing.T) {
	fx := newSessionFixture(t)
	if _, err := document.UpdateTextTemplates(fx.library, func(data *document.TextTemplates) error {
		data.Folders = []string{"テスト"}
		data.Entries = []document.TextTemplate{
			{ID: "u1", Title: "文章テンプレートをテストする", Body: "やっぱりモーダルもほしいよね", Folder: ""},
			{ID: "t1", Title: "よく使う文章を登録するテスト", Body: "新規文章テンプレート画面です。よく使う文章を登録して…", Folder: "テスト"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	a, view := h.app, h.view
	h.openAuxPanel(textTemplatesTitle)
	h.view.Advance(600 * time.Millisecond)
	h.clickRole(ui.RoleButton, "文章テンプレートをテストする")
	view.Frame()

	themes := []string{
		"default",
		"standard",
		"coral-light",
		"drive-light",
		"blue-sky-dark",
		"promise-light",
		"rose-dark",
		"fluent-dark",
	}
	for _, id := range themes {
		a.theme = id
		a.palette = writingColorsForTheme(id, "")
		a.bumpAll()
		view.Frame()
		writeTaskShot(t, "theme-template-"+id, view.Image())
	}

	// Also verify Idea reply card thread line under Standard and Rose Dark themes.
	h.openAuxPanel(ideaPanelTitle)
	a.ideas.posts = []document.Post{
		{ID: "p1", Body: "親のアイデア投稿", At: "2026-12-11T12:15:00Z"},
		{ID: "p2", ReplyTo: "p1", Body: "元となる定型文を配置する場所を作りたいんだよね", At: "2026-12-11T12:18:00Z"},
	}
	for _, id := range []string{"standard", "rose-dark", "drive-light"} {
		a.theme = id
		a.palette = writingColorsForTheme(id, "")
		a.bumpAll()
		view.Frame()
		writeTaskShot(t, "theme-idea-"+id, view.Image())
	}
}
