package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func fillField(t *testing.T, view *ui.Tester, label, value string) {
	t.Helper()
	item, ok := view.AccessByRole(ui.RoleTextField, label)
	if !ok {
		t.Fatalf("text field %q not found", label)
	}
	view.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
	view.Key(ui.Cmd, ui.KeyA)
	if value == "" {
		view.Key(0, ui.KeyBackspace)
	} else {
		view.Type(value)
	}
	view.Frame()
}

func saveFileMenuPNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("THEN_NATIVE_FILE_MENU_SHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, view.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestFileMenuTidyTemplateAndHelp(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	mode := portalModes[0]
	fx := newSessionFixture(t)
	initialRaw := "---\ntitle: 第一章\n---\n朝の港に着いた！灯台が見える。\n"
	if err := os.WriteFile(fx.second, []byte(initialRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, mode, fx)
	h.open(fx.second)

	// 1. Open file menu and verify Tauri TopbarFileMenu items exist.
	h.click("ファイルメニュー")
	for _, label := range []string{"新規ファイル", "ファイルを開く", "フォルダーを開く", "保存", "別名で保存", "テンプレートに登録", "原稿を整える", "ヘルプ"} {
		if _, ok := h.view.Find(label); !ok {
			t.Fatalf("file menu item %q missing", label)
		}
	}
	saveFileMenuPNG(t, h.view, "go-file-menu.png")

	// 2. Launch 原稿を整える from file menu, apply, and undo.
	h.click("原稿を整える")
	if !h.app.tidy.open {
		t.Fatal("原稿を整える from file menu did not open tidy dialog")
	}
	h.find("段落の頭を字下げする（1行）")
	h.find("「！」「？」のあとを一字空ける（1か所）")
	h.click("整える")
	if h.app.tidy.open {
		t.Fatal("tidy dialog stayed open after applying")
	}
	wantTidied := "\u3000朝の港に着いた！\u3000灯台が見える。\n"
	if got := h.app.active.editor.Text().String(); got != wantTidied {
		t.Fatalf("tidied body = %q, want %q", got, wantTidied)
	}
	h.view.Key(ui.Cmd, ui.KeyZ)
	if got := h.app.active.editor.Text().String(); got != "朝の港に着いた！灯台が見える。\n" {
		t.Fatalf("undo after menu tidy = %q", got)
	}

	// 3. Register current file as a workspace template (with empty-name validation first).
	h.click("ファイルメニュー")
	h.click("テンプレートに登録")
	if !h.app.templateDialog.open {
		t.Fatal("template registration dialog did not open")
	}
	h.find("このファイルをテンプレートとして登録")
	if h.app.templateDialog.name != "02-岬" || h.app.templateDialog.scope != "workspace" || h.app.templateDialog.extension != "md" {
		t.Fatalf("unexpected template dialog defaults: %+v", h.app.templateDialog)
	}
	saveFileMenuPNG(t, h.view, "go-template-register.png")

	// Blank template name shows validation error and keeps dialog open.
	fillField(t, h.view, "テンプレート名", "")
	h.click("登録")
	if !h.app.templateDialog.open || !h.view.HasText("テンプレート名を入力してください") {
		t.Fatalf("empty template name did not show error: %+v", h.app.templateDialog)
	}

	// Register valid workspace template.
	fillField(t, h.view, "テンプレート名", "章のひな型")
	h.click("登録")
	if h.app.templateDialog.open {
		t.Fatal("template dialog did not close after registration")
	}
	if h.app.toast != "テンプレート「章のひな型」を登録しました" {
		t.Fatalf("toast = %q", h.app.toast)
	}
	wsTplPath := filepath.Join(fx.work, ".then", "templates", "章のひな型.md")
	gotTpl, err := os.ReadFile(wsTplPath)
	if err != nil {
		t.Fatalf("workspace template not written: %v", err)
	}
	if string(gotTpl) != initialRaw {
		t.Fatalf("workspace template contents = %q, want %q", string(gotTpl), initialRaw)
	}

	// Edit body and re-register same name -> triggers overwrite confirm dialog.
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Type("更新後のひな型本文。\n")
	h.click("ファイルメニュー")
	h.click("テンプレートに登録")
	fillField(t, h.view, "テンプレート名", "章のひな型")
	h.click("登録")
	if !h.app.templateDialog.open || !h.app.templateDialog.confirm {
		t.Fatal("overwrite confirmation did not appear")
	}
	h.find("テンプレートを上書き")
	h.find("「章のひな型」はすでに登録されています。")
	saveFileMenuPNG(t, h.view, "go-template-overwrite.png")
	h.click("上書き")
	if h.app.templateDialog.open {
		t.Fatal("overwrite confirm stayed open")
	}
	gotUpdated, err := os.ReadFile(wsTplPath)
	if err != nil || !strings.Contains(string(gotUpdated), "更新後のひな型本文。") || !strings.Contains(string(gotUpdated), "title: 第一章") {
		t.Fatalf("overwritten template = %q, err=%v", string(gotUpdated), err)
	}

	// Also register a profile-scoped template.
	h.click("ファイルメニュー")
	h.click("テンプレートに登録")
	fillField(t, h.view, "テンプレート名", "共通テンプレ")
	h.click("このワークスペース")
	h.click("すべてのワークスペースで共通")
	h.click("登録")
	profileTplPath := filepath.Join(filepath.Dir(fx.statePath), "templates", "共通テンプレ.md")
	if _, err := os.Stat(profileTplPath); err != nil {
		t.Fatalf("profile template not written: %v", err)
	}

	// 4. Create a new file from the registered workspace template.
	h.click("ファイルメニュー")
	h.click("新規ファイル")
	if !h.app.fileDialog.open || h.app.fileDialog.kind != "file" {
		t.Fatal("create file dialog did not open")
	}
	h.find("テンプレート")
	h.find("選択したテキストを、そのまま新規ファイルの本文へコピーします")
	saveFileMenuPNG(t, h.view, "go-create-file-template.png")

	fillField(t, h.view, "テキストファイル名", "第二章")
	h.click(".md Markdown")
	h.click("なし")
	h.click("章のひな型（ワークスペース）")
	h.click("作成")
	if h.app.fileDialog.open {
		t.Fatal("create file dialog did not close")
	}
	if h.app.active == nil || filepath.Base(h.app.active.file.Path) != "第二章.md" {
		t.Fatalf("new file from template not opened: %+v", h.app.active)
	}
	if got := h.app.active.editor.Text().String(); got != "更新後のひな型本文。\n" {
		t.Fatalf("new file body = %q", got)
	}
	if meta, ok := h.app.active.file.Metadata(); !ok || !strings.Contains(meta, "title: 第一章") {
		t.Fatalf("new file frontmatter missing: ok=%v meta=%q", ok, meta)
	}

	// 5. Open Help modal from file menu, inspect headings, and close.
	h.click("ファイルメニュー")
	h.click("ヘルプ")
	if !h.app.helpOpen {
		t.Fatal("help modal did not open from file menu")
	}
	for _, heading := range []string{
		"基本の操作",
		"作品と原稿を作る",
		"保存する",
		"縦書き・文字の大きさを変える",
		"ルビを振る",
		"本文を検索する・操作を探す",
		"PDF・Wordにエクスポートする",
	} {
		h.find(heading)
	}
	saveFileMenuPNG(t, h.view, "go-help-modal.png")
	h.view.Key(0, ui.KeyEscape)
	if h.app.helpOpen {
		t.Fatal("Esc did not close help modal")
	}

	// 6. When no manuscript tab is open (scope home), template & tidy are disabled, help stays enabled.
	for len(h.app.tabs) > 0 {
		tab := h.app.tabs[0]
		tab.editor.MarkSaved()
		h.app.closeTab(tab)
	}
	h.view.Frame()
	h.click("ファイルメニュー")
	for _, disabledLabel := range []string{"テンプレートに登録", "原稿を整える"} {
		item, ok := h.view.AccessNamed(disabledLabel)
		if !ok || !item.Disabled {
			t.Fatalf("%q should be disabled without an active tab: found=%v disabled=%v", disabledLabel, ok, item.Disabled)
		}
	}
	if item, ok := h.view.AccessNamed("ヘルプ"); !ok || item.Disabled {
		t.Fatalf("ヘルプ should remain enabled without an active tab: found=%v disabled=%v", ok, item.Disabled)
	}
	h.click("ヘルプ")
	if !h.app.helpOpen {
		t.Fatal("ヘルプ did not open from scope home")
	}
	h.click("閉じる")
	if h.app.helpOpen {
		t.Fatal("閉じる did not close help modal")
	}
}

func TestTemplateRegistrationWithoutProject(t *testing.T) {
	stateDir := t.TempDir()
	a := &application{
		settings:  defaultWritingSettings(),
		theme:     "ライト",
		fonts:     []string{defaultFontLabel},
		statePath: filepath.Join(stateDir, "app-state.json"),
	}
	a.addTab("単独の原稿。\n", document.File{})
	view := ui.NewTester(a.view, 960, 680)
	if err := view.Click("ファイルメニュー"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("テンプレートに登録"); err != nil {
		t.Fatal(err)
	}
	if !a.templateDialog.open || a.templateDialog.scope != "profile" || a.templateDialog.extension != "txt" {
		t.Fatalf("standalone template dialog defaults: %+v", a.templateDialog)
	}
	if err := view.Click("登録"); err != nil {
		t.Fatal(err)
	}
	tplPath := filepath.Join(stateDir, "templates", "名称未設定.txt")
	got, err := os.ReadFile(tplPath)
	if err != nil || string(got) != "単独の原稿。\n" {
		t.Fatalf("standalone profile template = %q, err=%v", string(got), err)
	}
}
