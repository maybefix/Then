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
	for _, label := range []string{"設定", "本文", "縦書き", "横書き"} {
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
	if _, ok := view.Find("文字表示幅（横書き） 83%（735px）"); !ok {
		t.Fatal("the horizontal measure was not displayed")
	}
	for _, label := range []string{"文字表示幅（縦書き）", "文字表示幅（横書き）"} {
		slider, ok := view.Find(label)
		if !ok {
			t.Fatalf("measure slider %q missing", label)
		}
		view.ClickAt(ui.Point{X: slider.X + slider.W/4, Y: slider.Y + slider.H/2})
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
	if item, ok := view.AccessByRole(ui.RoleTab, "原稿用紙"); !ok || !item.Selected {
		t.Fatal("keyboard did not select the manuscript settings")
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

func saveSettingsPNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("THEN_BODY_SETTINGS_SCREENSHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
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
