package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestTextTemplateFolderOrder(t *testing.T) {
	fx := newSessionFixture(t)
	if _, err := document.UpdateTextTemplates(fx.library, func(data *document.TextTemplates) error {
		data.Folders = []string{"シリーズA", "シリーズB"}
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
		h.click("フォルダーの操作")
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
	h.click("テンプレートフォルダー")
	writeTaskShot(t, "text-template-folder-dropdown", h.view.Image())
	var y float32
	for _, name := range []string{"シリーズB", "シリーズA", "未分類"} {
		option, ok := h.view.AccessByRole(ui.RoleListItem, name)
		if !ok || option.Bounds.Y <= y {
			t.Fatalf("folder option %q not in order: %+v; visible %q", name, option, h.view.Texts())
		}
		y = option.Bounds.Y
	}
	h.clickRole(ui.RoleListItem, "シリーズB")
	h.click("フォルダーの操作")
	h.click("フォルダー名を変更…")
	h.typeInto(ui.RoleTextField, "フォルダー名", "完結シリーズ")
	h.clickRole(ui.RoleButton, "保存")
	readOrder([]string{"完結シリーズ", "シリーズA", ""})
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
	h.click("フォルダーの操作")
	h.click("フォルダーを作成…")
	view.Type("海辺シリーズ")
	h.clickRole(ui.RoleButton, "保存")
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

	end := len([]rune(original))
	ed.SetTextSelection(ui.TextInputRange{Start: end, End: end})
	view.Frame()
	if !view.HasText("章末の案内") || !view.HasText(strings.TrimSpace(selected)) {
		t.Fatalf("missing preview: %q", view.Texts())
	}
	if preview, ok := view.AccessByRole(ui.RoleGroup, "文章テンプレートのプレビュー"); !ok || preview.Bounds.H < 36 || preview.Bounds.H > 96 {
		t.Fatalf("preview should fit within 96 DIP: %+v", preview.Bounds)
	}
	writeTaskShot(t, "text-template-panel", view.Image())
	assertListOnly := func() {
		t.Helper()
		if _, exists := view.AccessNamed("文章テンプレートのプレビュー"); exists ||
			!view.HasText("章末の案内") || view.HasText(strings.TrimSpace(selected)) || a.textTemplates.selected != "" {
			t.Fatalf("expected only the template list: %q", view.Texts())
		}
	}
	h.clickRole(ui.RoleButton, "選択解除")
	assertListOnly()
	writeTaskShot(t, "text-template-list-only", view.Image())
	h.clickRole(ui.RoleButton, "章末の案内")
	h.clickRole(ui.RoleButton, "章末の案内")
	assertListOnly()
	h.clickRole(ui.RoleButton, "章末の案内")
	h.clickRole(ui.RoleButton, "挿入")
	if got := ed.Text().String(); got != original+selected {
		t.Fatalf("panel insertion: %q", got)
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if got := ed.Text().String(); got != original {
		t.Fatalf("one undo after panel insertion: %q", got)
	}

	paletteCommand(insertTextTemplateLabel+"…", insertTextTemplateLabel)
	view.Type("海辺シリーズ")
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

	h.clickRole(ui.RoleButton, "編集")
	h.typeInto(ui.RoleTextField, "タイトル", "連載の案内")
	h.clickRole(ui.RoleButton, "保存")
	h.click("フォルダーの操作")
	h.click("フォルダーを削除…")
	h.clickRole(ui.RoleButton, "削除")
	data = read()
	if len(data.Folders) != 0 || len(data.Entries) != 1 || data.Entries[0].Title != "連載の案内" || data.Entries[0].Folder != "" {
		t.Fatalf("after editing and deleting folder: %+v", data)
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
