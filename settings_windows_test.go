package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestBodySettingsDirectionAndManuscriptWidth(t *testing.T) {
	app := &application{settings: defaultWritingSettings(), fonts: []string{defaultFontLabel}}
	app.settings.verticalWidth, app.settings.horizontalWidth = 71, 83
	app.settings.manuscript = true
	tab := app.addTab("灯台。\n波音。", document.File{})
	view := ui.NewTester(app.view, 960, 680)
	for _, label := range []string{"設定", "本文表示", "縦書き", "横書き"} {
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := view.AccessByRole(ui.RoleDialog, "設定"); !ok {
		t.Fatal("settings dialog missing")
	}
	if _, ok := view.Find("横書き本文"); !ok || !app.settings.horizontal || !tab.settings.horizontal {
		t.Fatal("本文方向 did not change the editor")
	}
	if _, ok := view.Find("1行の字数"); !ok {
		t.Fatal("missing manuscript settings")
	}
	if _, ok := view.Find("文字表示幅（横書き）"); ok {
		t.Fatal("inapplicable width slider visible")
	}
	if app.settings.verticalWidth != 71 || app.settings.horizontalWidth != 83 {
		t.Fatal("the manuscript measure control changed a normal measure")
	}
	saveSettingsPNG(t, view, "go-body-settings-horizontal-manuscript.png")
	view.Key(0, ui.KeyEscape)
	if app.settingsOpen {
		t.Fatal("Escape did not close settings")
	}
}

func TestSettingsNarrowKeyboardNavigation(t *testing.T) {
	app := &application{settings: defaultWritingSettings(), theme: "ダーク"}
	app.settings.manuscript = true
	app.addTab("灯台。", document.File{})
	view := ui.NewTester(app.view, 480, 420)
	if err := view.Click("設定"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		view.Key(0, ui.KeyDown)
	}
	if item, ok := view.AccessByRole(ui.RoleTab, "本文表示"); !ok || !item.Selected {
		t.Fatal("keyboard did not select the body display settings")
	}
	if _, ok := view.Find("閉じる"); !ok {
		t.Fatal("the close button moved out of the narrow modal")
	}
	saveSettingsPNG(t, view, "go-manuscript-settings-narrow-dark.png")
	view.Key(0, ui.KeyEnd)
	if item, ok := view.AccessByRole(ui.RoleTab, "Then について"); !ok || !item.Selected {
		t.Fatal("keyboard did not select the About settings")
	}
	for _, label := range []string{appDisplayVersion(), "更新を確認", "リリース情報を開く"} {
		if _, ok := view.Find(label); !ok {
			t.Fatalf("the About settings did not show %q", label)
		}
	}
	saveSettingsPNG(t, view, "then-about-narrow.png")
}

func TestSettingsCategoriesSearchAndLinks(t *testing.T) {
	app := &application{settings: defaultWritingSettings(), fonts: []string{defaultFontLabel}}
	app.addTab("春の海。", document.File{})
	view := ui.NewTester(app.view, 1040, 760)
	if err := view.Click("設定"); err != nil {
		t.Fatal(err)
	}
	view.Frame()

	// Verify all 7 categories exist and render cleanly.
	for _, cat := range []struct {
		label, expect, png string
	}{
		{"外観", "UI表示サイズ", "settings-01-appearance.png"},
		{"画面構成", "文書タブ", "settings-02-workspace.png"},
		{"フォント・書式", "本文フォント", "settings-03-typography.png"},
		{"本文表示", "表示形式", "settings-04-body-display.png"},
		{"執筆サポート", "タイプライタースクロール", "settings-05-writing-support.png"},
		{"起動とツール", "カードの既定方向", "settings-06-startup-tools.png"},
		{"Then について", "更新を確認", "settings-07-about.png"},
	} {
		if err := view.Click(cat.label); err != nil {
			t.Fatalf("click category %q: %v", cat.label, err)
		}
		view.Frame()
		if !view.HasText(cat.expect) {
			t.Fatalf("category %q lacks %q", cat.label, cat.expect)
		}
		saveSettingsPNG(t, view, cat.png)
	}

	// Jump from フォント・書式 to 本文表示 via inline button.
	if err := view.Click("フォント・書式"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("本文表示を開く"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if app.settingsTab != settingsTabBodyDisplay {
		t.Fatalf("jump button tab = %d, want %d", app.settingsTab, settingsTabBodyDisplay)
	}

	// Cross-category search with Ctrl+F, direct toggle from results, and category badge jump.
	view.Key(ui.Cmd, ui.KeyF)
	view.Type("行番号")
	view.Frame()
	if !view.HasText("検索結果") || !view.HasText("行番号を表示") {
		t.Fatalf("settings search for 行番号 did not match: %v", view.Texts())
	}
	if view.HasText("改行記号を表示") || !view.HasText("検索結果（1件）") {
		t.Fatalf("settings search kept unrelated rows: %v", view.Texts())
	}
	saveSettingsPNG(t, view, "settings-search-line-numbers.png")
	if err := view.Click("行番号を表示"); err != nil {
		t.Fatal(err)
	}
	if !app.settings.numbers {
		t.Fatal("toggling 行番号を表示 inside search results did not apply")
	}
	if err := view.Click("執筆サポートへ移動"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if app.settingsQuery != "" || app.settingsTab != settingsTabWritingSupport {
		t.Fatalf("badge jump failed: query=%q tab=%d", app.settingsQuery, app.settingsTab)
	}

	// Empty search result state.
	view.Key(ui.Cmd, ui.KeyF)
	view.Type("存在しない項目xyz")
	view.Frame()
	if !view.HasText("一致する設定がありません") {
		t.Fatal("missing empty search message")
	}
	if err := view.Click("検索をクリア"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if app.settingsQuery != "" {
		t.Fatalf("clear button did not clear query: %q", app.settingsQuery)
	}
}

func saveSettingsPNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("THEN_BODY_SETTINGS_SCREENSHOTS")
	if dir == "" {
		dir = os.Getenv("THEN_PALETTE_SETTINGS_SCREENSHOTS")
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		file, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		writeErr := png.Encode(file, view.Image())
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			t.Fatalf("PNG write: %v, close: %v", writeErr, closeErr)
		}
	}
}
