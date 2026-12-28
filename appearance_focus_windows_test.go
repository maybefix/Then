package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func saveAppearancePNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("THEN_NATIVE_APPEARANCE_SHOTS")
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

func TestBodySettingsMeasurePx(t *testing.T) {
	app := &application{settings: defaultWritingSettings(), fonts: []string{defaultFontLabel}}
	app.settings.verticalWidth, app.settings.horizontalWidth = 75, 83
	app.addTab("灯台。\n波音。", document.File{})
	view := ui.NewTester(app.view, 960, 680)
	view.Frame()

	// Both vertical and horizontal measure limits are shown simultaneously.
	vLimit, ok := app.editorMeasureLimit(false)
	if !ok || vLimit <= 0 {
		t.Fatalf("editorMeasureLimit vertical = (%d, %v)", vLimit, ok)
	}
	cardInset := 0
	if app.palette.floatingCard {
		cardInset = int(2 * (dockCardGap + app.palette.cardBorderWidth))
	}
	wantHLimit := 960 - cardInset - 10 - 64
	hLimit, ok := app.editorMeasureLimit(true)
	if !ok || hLimit != wantHLimit {
		t.Fatalf("editorMeasureLimit horizontal = (%d, %v), want (%d, true)", hLimit, ok, wantHLimit)
	}
	wantVPx := int(math.Round(float64(vLimit) * 75 / 100))
	wantHPx := int(math.Round(float64(hLimit) * 83 / 100))
	if err := view.Click("設定"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("本文表示"); err != nil {
		t.Fatal(err)
	}
	wantVLabel := fmt.Sprintf("文字表示幅（縦書き） 75%%（%dpx）", wantVPx)
	if _, ok := view.Find(wantVLabel); !ok {
		t.Fatalf("missing vertical measure px label %q", wantVLabel)
	}
	wantHLabel := fmt.Sprintf("文字表示幅（横書き） 83%%（%dpx）", wantHPx)
	if _, ok := view.Find(wantHLabel); !ok {
		t.Fatalf("missing horizontal measure px label %q", wantHLabel)
	}
	saveAppearancePNG(t, view, "go-body-settings-px-vertical.png")

	// While still in vertical writing mode, adjust the horizontal measure slider independently.
	hSlider, ok := view.Find("文字表示幅（横書き）")
	if !ok {
		t.Fatal("horizontal measure slider missing")
	}
	view.ClickAt(ui.Point{X: hSlider.X + hSlider.W*0.25, Y: hSlider.Y + hSlider.H/2})
	if app.settings.verticalWidth != 75 {
		t.Fatalf("changing horizontal slider affected verticalWidth = %v", app.settings.verticalWidth)
	}
	if app.settings.horizontalWidth == 83 {
		t.Fatalf("horizontal slider did not change horizontalWidth = %v", app.settings.horizontalWidth)
	}
	updatedH := app.settings.horizontalWidth

	// Adjust the vertical measure slider independently.
	vSlider, ok := view.Find("文字表示幅（縦書き）")
	if !ok {
		t.Fatal("vertical measure slider missing")
	}
	view.ClickAt(ui.Point{X: vSlider.X + vSlider.W*0.85, Y: vSlider.Y + vSlider.H/2})
	if app.settings.horizontalWidth != updatedH {
		t.Fatalf("changing vertical slider affected horizontalWidth = %v (want %v)", app.settings.horizontalWidth, updatedH)
	}
	if app.settings.verticalWidth == 75 {
		t.Fatalf("vertical slider did not change verticalWidth = %v", app.settings.verticalWidth)
	}
	updatedV := app.settings.verticalWidth

	// Switch to horizontal: editor applies horizontalWidth while keeping verticalWidth intact.
	if err := view.Click("縦書き"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("横書き"); err != nil {
		t.Fatal(err)
	}
	wantVAfter := fmt.Sprintf("文字表示幅（縦書き） %.0f%%（%dpx）", updatedV, int(math.Round(float64(vLimit)*updatedV/100)))
	if _, ok := view.Find(wantVAfter); !ok {
		t.Fatalf("missing updated vertical measure px label %q", wantVAfter)
	}
	wantHAfter := fmt.Sprintf("文字表示幅（横書き） %.0f%%（%dpx）", updatedH, int(math.Round(float64(hLimit)*updatedH/100)))
	if _, ok := view.Find(wantHAfter); !ok {
		t.Fatalf("missing updated horizontal measure px label %q", wantHAfter)
	}
	saveAppearancePNG(t, view, "go-body-settings-px.png")
}

func TestAppearanceSettingsAndThemePicker(t *testing.T) {
	// Verify both theme picker group counts.
	lightCount, darkCount := 0, 0
	for _, def := range themeCatalog {
		if def.dark {
			darkCount++
		} else {
			lightCount++
		}
	}
	if len(themeCatalog) != 79 || lightCount != 42 || darkCount != 37 {
		t.Fatalf("themeCatalog counts = %d (%d light, %d dark), want 79 (42 light, 37 dark)", len(themeCatalog), lightCount, darkCount)
	}

	app := &application{
		settings: defaultWritingSettings(),
		theme:    "default",
		fonts:    []string{defaultFontLabel, "BIZ UDGothic", "BIZ UDMincho"},
	}
	app.addTab("海辺の町に朝が来た。\n「今日はいい天気だね」", document.File{Path: "chapter1.md"})
	view := ui.NewTester(app.view, 960, 680)
	view.Frame()

	// 1. Open Settings -> Appearance (default tab 0) and verify wording.
	if err := view.Click("設定"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"テーマ", "Default", "白とネイビー", "テーマを選ぶ",
		"UIフォントとサイズ", "UIフォント", "作品一覧・スタート画面のフォント", "UI表示サイズ",
	} {
		if _, ok := view.Find(want); !ok {
			t.Fatalf("appearance settings missing %q", want)
		}
	}
	if err := view.Click("画面構成"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"パネルバーと集中表示", "集中表示で完全フルスクリーンを使用", "タイトルバーとWindowsのタスクバーも隠します",
	} {
		if _, ok := view.Find(want); !ok {
			t.Fatalf("workspace settings missing %q", want)
		}
	}
	if err := view.Click("外観"); err != nil {
		t.Fatal(err)
	}
	saveAppearancePNG(t, view, "go-appearance-settings.png")

	// 2. Open ThemePickerModal from Settings -> Appearance.
	if err := view.Click("テーマを選ぶ"); err != nil {
		t.Fatal(err)
	}
	if app.settingsOpen || !app.themePickerOpen {
		t.Fatalf("expected theme picker open and settings closed, got settings=%v picker=%v", app.settingsOpen, app.themePickerOpen)
	}
	for _, want := range []string{
		"テーマを選択",
		"原稿で比較", "閉じる",
		"ライト", "お気に入り", "Monochrome",
		"ダーク", "最近使用", "Plum",
	} {
		if _, ok := view.Find(want); !ok {
			t.Fatalf("theme picker missing %q", want)
		}
	}
	saveAppearancePNG(t, view, "go-theme-picker.png")

	// 3. Select Coral theme -> live preview updates and closing returns to Settings.
	if err := view.Click("Coral"); err != nil {
		t.Fatal(err)
	}
	if app.theme != "coral-light" {
		t.Fatalf("theme = %q, want coral-light", app.theme)
	}
	if err := view.Click("閉じる"); err != nil {
		t.Fatal(err)
	}
	if app.themePickerOpen || !app.settingsOpen || app.settingsTab != 0 {
		t.Fatalf("closing theme picker from settings did not return: picker=%v settings=%v tab=%d", app.themePickerOpen, app.settingsOpen, app.settingsTab)
	}
	if _, ok := view.Find("クリームとコーラル"); !ok {
		t.Fatal("appearance settings did not show updated Coral description")
	}
	saveAppearancePNG(t, view, "go-appearance-coral.png")

	// 4. Change UI font, start page font source, and UI font scale (115%).
	clickSelect := func(label, option string) {
		t.Helper()
		for _, node := range view.AccessAll() {
			if node.Name == label && node.Value != "" {
				view.ClickAt(ui.Point{X: node.Bounds.X + node.Bounds.W/2, Y: node.Bounds.Y + node.Bounds.H/2})
				if err := view.Click(option); err != nil {
					t.Fatalf("select %q option %q: %v", label, option, err)
				}
				return
			}
		}
		t.Fatalf("select %q not found", label)
	}
	clickSelect("UIフォント", "BIZ UDGothic")
	if app.uiFont != "BIZ UDGothic" || app.uiFontFamily() != "BIZ UDGothic" {
		t.Fatalf("uiFont = %q", app.uiFont)
	}
	clickSelect("作品一覧・スタート画面のフォント", "本文フォント")
	if !app.startPageEditorFont {
		t.Fatal("startPageEditorFont did not turn on")
	}
	clickSelect("UI表示サイズ", "115%")
	view.Frame()
	if math.Abs(app.uiScale()-1.15) > 1e-6 {
		t.Fatalf("uiScale = %v, want 1.15", app.uiScale())
	}
	saveAppearancePNG(t, view, "go-ui-scale-115.png")

	// Reset scale to 100% and close settings.
	clickSelect("UI表示サイズ", "100%")
	if err := view.Click("閉じる"); err != nil {
		t.Fatal(err)
	}
	if app.settingsOpen {
		t.Fatal("settings stayed open")
	}

	// 5. Open ThemePickerModal from Topbar -> select Night Library (split surface) -> close returns to manuscript (not settings).
	if err := view.Click("テーマを選択"); err != nil {
		t.Fatal(err)
	}
	if !app.themePickerOpen {
		t.Fatal("topbar theme button did not open ThemePickerModal")
	}
	if err := view.Click("ダーク"); err != nil {
		t.Fatal(err)
	}
	// Scroll to the requested family in the dark filter.
	for range 20 {
		if b, ok := view.Find("Night Library（ダーク）"); ok && b.Y >= 120 && b.Y+b.H <= 580 {
			break
		}
		view.Scroll(ui.Point{X: 480, Y: 340}, 0, 140)
	}
	if err := view.Click("Night Library（ダーク）"); err != nil {
		t.Fatal(err)
	}
	if app.theme != "night-library-dark" || app.editorTheme == nil || app.editorTheme.Dark {
		t.Fatalf("night-library-dark split theme failed: theme=%q editorTheme=%+v", app.theme, app.editorTheme)
	}
	// Clicking a dark theme card keeps the dialog open without sticking a tooltip or resetting scroll.
	for range 20 {
		if b, ok := view.Find("Fluent（ダーク）"); ok && b.Y >= 120 && b.Y+b.H <= 580 {
			break
		}
		view.Scroll(ui.Point{X: 480, Y: 340}, 0, 140)
	}
	beforeFluent, ok := view.Find("Fluent（ダーク）")
	if !ok {
		t.Fatal("Fluent（ダーク） card missing")
	}
	if err := view.Click("Fluent（ダーク）"); err != nil {
		t.Fatal(err)
	}
	view.Advance(500 * time.Millisecond)
	view.Frame()
	if app.theme != "fluent-dark" {
		t.Fatalf("theme = %q, want fluent-dark", app.theme)
	}
	if afterFluent, ok := view.Find("Fluent（ダーク）"); !ok || math.Abs(float64(afterFluent.Y-beforeFluent.Y)) > 4 {
		t.Fatalf("clicking theme card jumped scroll: beforeY=%v after=%+v (ok=%v)", beforeFluent.Y, afterFluent, ok)
	}
	for _, node := range view.AccessAll() {
		if node.Role == ui.RoleTooltip {
			t.Fatalf("unexpected tooltip stuck open on theme picker: %+v", node)
		}
	}
	saveAppearancePNG(t, view, "go-theme-picker-fluent-dark.png")
	// Switch back to Night Library so the post-close screenshot keeps its split-surface coverage.
	for range 20 {
		if b, ok := view.Find("Night Library（ダーク）"); ok && b.Y >= 120 && b.Y+b.H <= 580 {
			break
		}
		view.Scroll(ui.Point{X: 480, Y: 340}, 0, -140)
	}
	if err := view.Click("Night Library（ダーク）"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("閉じる"); err != nil {
		t.Fatal(err)
	}
	if app.themePickerOpen || app.settingsOpen {
		t.Fatalf("topbar theme picker close opened settings: picker=%v settings=%v", app.themePickerOpen, app.settingsOpen)
	}
	saveAppearancePNG(t, view, "go-theme-night-library.png")

	// 6. Narrow viewport ThemePickerModal renders cleanly without clipping footer.
	narrowView := ui.NewTester(app.view, 540, 520)
	if err := narrowView.Click("テーマを選択"); err != nil {
		t.Fatal(err)
	}
	if _, ok := narrowView.Find("閉じる"); !ok {
		t.Fatal("narrow theme picker missing close button")
	}
	saveAppearancePNG(t, narrowView, "go-theme-picker-narrow.png")
}

func TestFocusModeAndNativeFullscreen(t *testing.T) {
	var fsCalls []bool
	app := &application{
		settings: defaultWritingSettings(),
		theme:    "default",
		fonts:    []string{defaultFontLabel},
		setNativeFullscreen: func(enter bool) {
			fsCalls = append(fsCalls, enter)
		},
	}
	first := app.addTab("第一章の本文。\n海風が強い。", document.File{Path: "chapter1.md"})
	second := app.addTab("第二章の本文。", document.File{Path: "chapter2.md"})
	app.selectTab(first)
	app.split = &documentSplit{scope: first.scope, other: second}
	app.openPanel(&app.panels.outline)

	view := ui.NewTester(app.view, 960, 680)
	view.Frame()

	// Normal mode shows split header, topbar fullscreen button, and statusbar.
	if _, ok := view.Find("分割表示を解除"); !ok {
		t.Fatal("split pane header missing before focus mode")
	}
	if err := view.Click("エディタをフルスクリーン表示"); err != nil {
		t.Fatal(err)
	}
	if !app.focusMode {
		t.Fatal("focusMode did not turn on")
	}
	if len(fsCalls) != 0 {
		t.Fatalf("native fullscreen triggered while disabled: %v", fsCalls)
	}
	// Focus mode hides split, tabbar, taskbar, topbar, statusbar, and shows floating exit button.
	if _, ok := view.Find("分割表示を解除"); ok {
		t.Fatal("split pane still visible in focus mode")
	}
	if _, ok := view.Find("ファイルメニュー"); ok {
		t.Fatal("topbar still visible in focus mode")
	}
	if _, ok := view.Find("パネル一覧"); ok {
		t.Fatal("taskbar still visible in focus mode")
	}
	if _, ok := view.Find("通常表示に戻す"); !ok {
		t.Fatal("floating focus exit button missing")
	}
	saveAppearancePNG(t, view, "go-focus-mode.png")

	// Hover bottom strip reveals status bar.
	view.MoveTo(ui.Point{X: 480, Y: 678})
	view.Frame()
	if _, ok := view.Find("保存済み"); !ok {
		t.Fatal("bottom hover strip did not reveal statusbar")
	}
	saveAppearancePNG(t, view, "go-focus-mode-hover-bottom.png")
	// Move away hides status bar again.
	view.MoveTo(ui.Point{X: 480, Y: 340})
	view.Frame()
	if _, ok := view.Find("保存済み"); ok {
		t.Fatal("statusbar stayed visible after leaving bottom edge")
	}

	// Escape exits focus mode and restores normal chrome + split.
	view.Key(0, ui.KeyEscape)
	if app.focusMode {
		t.Fatal("Escape did not exit focus mode")
	}
	if _, ok := view.Find("分割表示を解除"); !ok {
		t.Fatal("split pane did not return after leaving focus mode")
	}

	// Enable native fullscreen setting and verify label + hook calls.
	app.focusNativeFullscreen = true
	app.refreshUI()
	view.Frame()
	if err := view.Click("エディタを完全フルスクリーン表示"); err != nil {
		t.Fatal(err)
	}
	if !app.focusMode || len(fsCalls) != 1 || !fsCalls[0] {
		t.Fatalf("native fullscreen enter failed: focus=%v calls=%v", app.focusMode, fsCalls)
	}
	if err := view.Click("通常表示に戻す"); err != nil {
		t.Fatal(err)
	}
	if app.focusMode || len(fsCalls) != 2 || fsCalls[1] {
		t.Fatalf("native fullscreen exit failed: focus=%v calls=%v", app.focusMode, fsCalls)
	}
}

func TestLineRulesSettingAndDraw(t *testing.T) {
	app := &application{
		settings: defaultWritingSettings(),
		theme:    "default",
		fonts:    []string{defaultFontLabel},
	}
	app.addTab("海辺の朝、波音が聞こえる。\n灯台の白い壁が光る。\n\n次の段落。", document.File{Path: "rules.md"})
	view := ui.NewTester(app.view, 960, 680)
	view.Frame()

	// Enable 行罫線を表示 in 執筆サポート settings.
	if err := view.Click("設定"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("執筆サポート"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("行罫線を表示"); err != nil {
		t.Fatal(err)
	}
	if !app.settings.lineRules {
		t.Fatal("行罫線を表示 did not turn on")
	}
	if err := view.Click("閉じる"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	saveAppearancePNG(t, view, "go-line-rules-vertical.png")

	// Horizontal writing mode with line rules.
	app.settings.horizontal = true
	view.Frame()
	saveAppearancePNG(t, view, "go-line-rules-horizontal.png")
}

func TestThemeGradientsShadowsAndCaptionButtons(t *testing.T) {
	type chromeCall struct{ darkApp, captionDark bool }
	var calls []chromeCall
	app := &application{
		settings: defaultWritingSettings(),
		theme:    "dark",
		fonts:    []string{defaultFontLabel},
		setWindowChrome: func(darkApp, captionDark bool) {
			calls = append(calls, chromeCall{darkApp, captionDark})
		},
	}
	app.addTab("グラデーションと影の確認。\n「テーマの質感も移植する」", document.File{Path: "theme.md"})
	app.openPanel(&app.panels.outline)
	view := ui.NewTester(app.view, 960, 680)
	view.Frame()

	// 1. Dark theme -> darkApp=true, captionDark=true (light caption glyphs).
	if len(calls) != 1 || !calls[0].darkApp || !calls[0].captionDark {
		t.Fatalf("dark chrome calls = %+v, want [{true true}]", calls)
	}

	// Open ThemePickerModal in dark theme and scroll to Mono Press / Air / Dark Default to inspect clipped rounded swatches.
	if err := view.Click("テーマを選択"); err != nil {
		t.Fatal(err)
	}
	for range 8 {
		if b, ok := view.Find("Default（ダーク）"); ok && b.Y >= 120 && b.Y+b.H <= 600 {
			break
		}
		view.Scroll(ui.Point{X: 480, Y: 340}, 0, 140)
	}
	saveAppearancePNG(t, view, "go-theme-picker-swatches-rounded.png")
	view.Key(0, ui.KeyEscape)

	// 2. Promise Light: linear+radial editor gradient, topbar gradient, sidebar gradient, pill radius, light right-end caption.
	app.theme = "promise-light"
	app.refreshUI()
	view.Frame()
	if app.palette.topbarGrad == nil || app.palette.editorGrad == nil || app.palette.editorRadial == nil || app.palette.sidebarGrad == nil {
		t.Fatalf("promise-light missing gradients: topbar=%v editor=%v radial=%v sidebar=%v",
			app.palette.topbarGrad != nil, app.palette.editorGrad != nil, app.palette.editorRadial != nil, app.palette.sidebarGrad != nil)
	}
	if app.palette.def.radiusCard != 20 || app.palette.def.radiusBtn != 999 {
		t.Fatalf("promise-light radii = card:%v btn:%v", app.palette.def.radiusCard, app.palette.def.radiusBtn)
	}
	last := calls[len(calls)-1]
	if last.darkApp || last.captionDark {
		t.Fatalf("promise-light chrome = %+v, want {false false}", last)
	}
	saveAppearancePNG(t, view, "go-theme-promise-light.png")

	// 3. Air Light: gradient topbar with dark blue right end -> captionDark=true!
	app.theme = "air-light"
	app.refreshUI()
	view.Frame()
	last = calls[len(calls)-1]
	if last.darkApp || !last.captionDark {
		t.Fatalf("air-light chrome = %+v, want {false true}", last)
	}
	saveAppearancePNG(t, view, "go-theme-air-light.png")

	// 4. Night Library Dark in focus mode (not native fullscreen): caption sits over cream paper -> captionDark flips to false!
	app.theme = "night-library-dark"
	app.refreshUI()
	view.Frame()
	last = calls[len(calls)-1]
	if !last.darkApp || !last.captionDark {
		t.Fatalf("night-library-dark normal chrome = %+v, want {true true}", last)
	}
	app.toggleFocusMode()
	view.Frame()
	last = calls[len(calls)-1]
	if !last.darkApp || last.captionDark {
		t.Fatalf("night-library-dark focus chrome = %+v, want {true false}", last)
	}
	app.leaveFocusMode()
	view.Frame()
	last = calls[len(calls)-1]
	if !last.darkApp || !last.captionDark {
		t.Fatalf("night-library-dark restored chrome = %+v, want {true true}", last)
	}
}

func TestTopbarModeSwitcher(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.open(fx.first)

	// Starts in 本文 mode; mode switcher button is in the topbar to the right of 設定.
	modeBtn, ok := h.view.Find("画面モード：本文")
	if !ok {
		t.Fatal("topbar mode switcher missing in write mode")
	}
	settingsBtn, ok := h.view.Find("設定")
	if !ok {
		t.Fatal("settings button missing")
	}
	if modeBtn.Y < 0 || modeBtn.Y+modeBtn.H > h.app.documentTabsHeight() || modeBtn.H != 32 || modeBtn.X <= settingsBtn.X {
		t.Fatalf("mode switcher bounds = %+v, settings = %+v; want inside topbar (h=32) right of settings",
			modeBtn, settingsBtn)
	}
	saveAppearancePNG(t, h.view, "go-topbar-mode-write.png")

	clickMenu := func(label string) {
		t.Helper()
		item, ok := h.view.AccessByRole(ui.RoleMenuItemRadio, label)
		if !ok {
			t.Fatalf("menu item %q not found", label)
		}
		h.view.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
		h.view.Frame()
	}

	// Switch to キャンバス via topbar mode switcher.
	h.click("画面モード：本文")
	clickMenu("キャンバス")
	if !h.app.home.canvas {
		t.Fatal("mode switcher did not open canvas")
	}
	if _, ok := h.view.Find("画面モード：キャンバス"); !ok {
		t.Fatal("topbar mode label did not update to キャンバス")
	}

	// Switch to チェックポイント via topbar mode switcher.
	h.click("画面モード：キャンバス")
	clickMenu("チェックポイント")
	if h.app.checkpoints.studio == nil {
		t.Fatal("mode switcher did not open checkpoint studio")
	}
	if _, ok := h.view.Find("画面モード：チェックポイント"); !ok {
		t.Fatal("topbar mode label did not update to チェックポイント")
	}
	saveAppearancePNG(t, h.view, "go-topbar-mode-checkpoint.png")

	// Switch back to 本文 via topbar mode switcher.
	h.click("画面モード：チェックポイント")
	clickMenu("本文")
	if h.app.checkpoints.studio != nil || h.app.home.canvas {
		t.Fatal("mode switcher did not return to write mode")
	}
	if _, ok := h.view.Find("画面モード：本文"); !ok {
		t.Fatal("topbar mode label did not return to 本文")
	}

	// Colored topbar theme (air-light) keeps translucent light pill + dark text.
	h.app.theme = "air-light"
	h.view.Frame()
	saveAppearancePNG(t, h.view, "go-topbar-mode-air-light.png")
}

func TestIMECompositionDoesNotDimChrome(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.open(fx.first)
	h.app.theme = "dark"
	h.app.focusManuscript()
	// Move caret to a body line (not the H1 heading) so composing does not alter the heading breadcrumb text.
	h.app.active.editor.JumpToLine(2)
	h.view.Frame()

	// Snapshot topbar and file-tree panel header pixels before composition.
	before := h.view.Image()
	chrome := []ui.Rect{
		h.box("ファイルメニュー"), h.box("画面モード：本文"), h.box("パンくず"),
		h.box("ファイル・見出しパネルを移動"),
	}

	// Enter IME composition.
	h.view.Compose("てきとうなへんかん", 9)
	h.view.Frame()
	if !h.app.active.editor.Composing() {
		t.Fatal("editor did not enter IME composition")
	}
	if h.app.navigationDisabled() {
		t.Fatal("navigationDisabled should stay false during IME composition")
	}

	for _, label := range []string{"プロジェクトを切り替え", "ファイル・見出しパネルを閉じる", "パネル一覧"} {
		node, ok := h.view.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("button %q not found during composition", label)
		}
		if node.Disabled {
			t.Fatalf("button %q became disabled (dimmed) during IME composition", label)
		}
	}

	after := h.view.Image()
	// The manuscript tab may show a dirty indicator during composition.
	diffCount := 0
	for _, r := range chrome {
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				if before.At(x, y) != after.At(x, y) {
					diffCount++
				}
			}
		}
	}
	if diffCount != 0 {
		t.Fatalf("topbar/panel header pixels changed during IME composition: %d pixels differ", diffCount)
	}
	saveAppearancePNG(t, h.view, "go-ime-composing-no-dim.png")

	// Quick find shortcut guard still respects activeComposing.
	h.app.openQuickFind()
	if h.app.quickFindOpen {
		t.Fatal("openQuickFind should not open while composing")
	}
}

func TestTreeOutlineStaysStableOnAutosaveAndRefresh(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	clock := enableAutosave(h, "")
	h.open(fx.first)
	h.view.Frame()

	if h.app.treeData == nil || !h.app.treeData.indexed {
		t.Fatalf("treeData not indexed initially: %+v", h.app.treeData)
	}
	otherKey := projectSearchPath(fx.second)
	if len(h.app.treeData.files[otherKey].headings) == 0 {
		t.Fatalf("expected headings for closed file %s", fx.second)
	}
	genBefore := h.app.treeData.gen

	// Commit Japanese text in the active tab and let autosave finish (700ms).
	tab := h.app.active
	h.app.focusManuscript()
	tab.editor.JumpToLine(2)
	h.view.Frame()
	h.view.Compose("追記", 2)
	h.view.Type("追記")
	h.view.Frame()
	clock.advance(time.Second)
	h.view.Frame()
	h.waitAutosave(tab)
	if tab.editor.Dirty() {
		t.Fatal("autosave did not complete after commit")
	}
	if h.app.treeData == nil || !h.app.treeData.indexed {
		t.Fatalf("treeData reset after autosave: %+v", h.app.treeData)
	}
	if h.app.treeData.gen != genBefore {
		t.Fatalf("autosave triggered full tree re-index: gen %d -> %d", genBefore, h.app.treeData.gen)
	}
	if len(h.app.treeData.files[otherKey].headings) == 0 {
		t.Fatal("closed file headings disappeared after autosave")
	}

	// Even when invalidated for a full refresh, existing indexed files stay visible
	// (stale-while-revalidate) instead of clearing treeData.
	h.app.invalidateTreeData()
	if h.app.treeData == nil || !h.app.treeData.indexed || len(h.app.treeData.files[otherKey].headings) == 0 {
		t.Fatal("invalidateTreeData cleared existing indexed tree data")
	}
	h.view.Frame()
	if !h.app.treeData.indexed || h.app.treeData.gen != genBefore+1 || len(h.app.treeData.files[otherKey].headings) == 0 {
		t.Fatalf("refresh did not preserve headings and advance generation: indexed=%v gen=%d",
			h.app.treeData.indexed, h.app.treeData.gen)
	}
}

func hexContrastRatio(a, b string) float64 {
	lum := func(hex string) float64 {
		var r, g, bl int
		fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &bl)
		lin := func(v int) float64 {
			s := float64(v) / 255.0
			if s <= 0.03928 {
				return s / 12.92
			}
			return math.Pow((s+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(bl)
	}
	l1, l2 := lum(a), lum(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func TestTUIThemesEditorFrame(t *testing.T) {
	for _, tc := range []struct {
		id, pickerLabel string
		horizontal      bool
		manuscriptBg    string
	}{
		{id: "tui-plum-dark", pickerLabel: "Plum（ダーク）", manuscriptBg: "#3a303f"},
		{id: "mono-press-light", pickerLabel: "Monochrome", horizontal: true, manuscriptBg: "#ffffff"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			def := getThemeDefinition(tc.id)
			for _, check := range []struct {
				fg, bg string
				min    float64
			}{
				{def.text, tc.manuscriptBg, 9}, {def.textMuted, def.bg, 4.5},
				{def.textMuted, def.surfaceHover, 4.5}, {def.accent, def.surface, 4.25},
				{def.scrollbar, def.surface, 3}, {def.onAccent, def.accent, 4.5},
			} {
				if got := hexContrastRatio(check.fg, check.bg); got < check.min {
					t.Fatalf("%s on %s contrast %.2f < %.2f", check.fg, check.bg, got, check.min)
				}
			}

			fx := newSessionFixture(t)
			const draft = "---\ntitle: 海辺の記録\n---\n# 灯台の朝\n\n岬の先で、灯台の明かりが消えた。夜と朝の境目には、海だけがまだ眠っているように見える。\n\n「今日は船が出るよ」と、父は港の方を指さした。風はゆるく、波は石段のいちばん下の段を静かに洗っていた。\n\n私は手帳を開いて、昨日の続きを書いた。遠くで汽笛が一度だけ鳴った。\n"
			if err := os.WriteFile(fx.first, []byte(draft), 0o644); err != nil {
				t.Fatal(err)
			}
			h := startSessionWork(t, portalModes[0], fx)
			h.view.Resize(1200, 720)
			h.open(fx.third)
			h.open(fx.first)
			h.app.openPanel(&h.app.panels.outline)
			h.app.snapPanel(&h.app.panels.outline, snapLeft)
			h.app.settings.adjacentLinks = false
			h.app.settings.horizontal = tc.horizontal
			h.app.refreshUI()
			h.settle()
			h.click("設定")
			h.click("テーマを選ぶ")
			for y := float32(0); y <= 4200 && h.app.theme != tc.id; y += 160 {
				h.app.themePickerScroll.ScrollTo(0, y)
				h.view.Frame()
				if err := h.view.Click(tc.pickerLabel); err == nil {
					break
				}
			}
			if h.app.theme != tc.id {
				t.Fatalf("theme picker selected %q, want %q", h.app.theme, tc.id)
			}
			h.click("閉じる")
			h.click("閉じる")
			fieldName := "縦書き本文"
			if tc.horizontal {
				fieldName = "横書き本文"
			}
			field, ok := h.view.AccessByRole(ui.RoleTextField, fieldName)
			if !ok {
				t.Fatalf("editor %q not found", fieldName)
			}
			checkFrame := func(want string) {
				t.Helper()
				h.view.Frame()
				px := h.view.Image().RGBAAt(int(field.Bounds.X)-1, int(field.Bounds.Y+field.Bounds.H/2))
				if got := fmt.Sprintf("#%02x%02x%02x", px.R, px.G, px.B); got != want {
					t.Fatalf("editor frame = %s, want %s at %+v", got, want, field.Bounds)
				}
			}
			if err := h.view.Focus("設定"); err != nil {
				t.Fatal(err)
			}
			checkFrame(def.border)
			if err := h.view.Focus(fieldName); err != nil {
				t.Fatal(err)
			}
			checkFrame(def.accent)
			if tc.id == "mono-press-light" {
				pal := h.app.palette
				if pal.theme.AccentPressed != style.Hex("#171717") {
					t.Fatalf("%s pressed accent = %v", tc.pickerLabel, pal.theme.AccentPressed)
				}
				px := h.view.Image().RGBAAt(int(field.Bounds.X+field.Bounds.W)-24, int(field.Bounds.Y+field.Bounds.H)-24)
				if got := fmt.Sprintf("#%02x%02x%02x", px.R, px.G, px.B); got != tc.manuscriptBg {
					t.Fatalf("%s manuscript background = %s, want %s", tc.pickerLabel, got, tc.manuscriptBg)
				}
			}
			saveAppearancePNG(t, h.view, tc.id+".png")
		})
	}
}

func TestThemeRevisionsContrastGradientsAndRetirements(t *testing.T) {
	// 1. Retired themes are absent from themeCatalog, while kept counterparts remain.
	catalogIDs := map[string]bool{}
	for _, def := range themeCatalog {
		catalogIDs[def.id] = true
	}
	for _, retired := range []string{"sen-light", "newsroom-dark", "education-light"} {
		if catalogIDs[retired] {
			t.Fatalf("retired theme %q still present in themeCatalog", retired)
		}
	}
	for _, kept := range []string{"newsroom-light", "sen-dark", "education-dark"} {
		if !catalogIDs[kept] {
			t.Fatalf("kept theme %q missing from themeCatalog", kept)
		}
	}
	if got := normalizeAppTheme("sen-light"); got != "newsroom-light" {
		t.Fatalf("normalizeAppTheme(sen-light) = %q, want newsroom-light", got)
	}
	if got := normalizeAppTheme("newsroom-dark"); got != "sen-dark" {
		t.Fatalf("normalizeAppTheme(newsroom-dark) = %q, want sen-dark", got)
	}
	if got := normalizeAppTheme("education-light"); got != "default" {
		t.Fatalf("normalizeAppTheme(education-light) = %q, want default", got)
	}

	// 2. Default (light) WCAG contrast checks across primary/secondary text, scrollbar, and semantic colors.
	defLight := getThemeDefinition("default")
	for _, bg := range []string{defLight.bg, defLight.sidebarBg, defaultFolioCanvasBg, defLight.surfaceHover} {
		if r := hexContrastRatio(defLight.textMuted, bg); r < 4.5 {
			t.Fatalf("default textMuted %s on %s contrast = %.2f, want >= 4.50", defLight.textMuted, bg, r)
		}
	}
	if r := hexContrastRatio(defLight.scrollbar, defLight.bg); r < 3.0 {
		t.Fatalf("default scrollbar %s on %s contrast = %.2f, want >= 3.00", defLight.scrollbar, defLight.bg, r)
	}
	if defLight.surfaceHover == defLight.tabs || defLight.surfaceHover == defLight.sidebarBg {
		t.Fatalf("default surfaceHover %s collides with tabs/sidebarBg", defLight.surfaceHover)
	}

	// 3. Orchestrating (light & dark) use the prism-hairline design: flat surfaces with
	// NEC-inspired blue gradient accents on topbar bottom line, active tab/taskbar underlines, and action buttons.
	for _, tc := range []struct {
		id          string
		captionDark bool
	}{
		{"orchestrating-light", false},
		{"orchestrating-dark", true},
	} {
		def := getThemeDefinition(tc.id)
		if def.topbarAccentGrad == nil || def.actionGrad == nil || def.swatch.bar2Grad == nil {
			t.Fatalf("%s missing prism-hairline accent gradients", tc.id)
		}
		if def.topbarGrad != nil || def.sidebarGrad != nil || def.editorGrad != nil || def.editorRadial != nil {
			t.Fatalf("%s should keep flat surfaces without full-surface gradients", tc.id)
		}
		if def.topbarCaptionDark != tc.captionDark {
			t.Fatalf("%s topbarCaptionDark = %v, want %v", tc.id, def.topbarCaptionDark, tc.captionDark)
		}
		if r := hexContrastRatio(def.topbarText, def.topbarBg); r < 7.0 {
			t.Fatalf("%s topbarText %s on %s contrast = %.2f, want >= 7.00", tc.id, def.topbarText, def.topbarBg, r)
		}
		if r := hexContrastRatio(def.topbarTextMuted, def.topbarBg); r < 4.5 {
			t.Fatalf("%s topbarTextMuted %s on %s contrast = %.2f, want >= 4.50", tc.id, def.topbarTextMuted, def.topbarBg, r)
		}
	}

	// 4. Promise (light) editor background is calmer (low radial alpha and near-neutral paper gradient).
	promLight := getThemeDefinition("promise-light")
	if promLight.editorRadial == nil || promLight.editorRadial.alpha > 0.08 {
		t.Fatalf("promise-light editorRadial = %+v, want calm alpha <= 0.08", promLight.editorRadial)
	}

	// 5. Promise (dark) topbar gradient is calmer and dark enough for crisp light text & caption buttons.
	promDark := getThemeDefinition("promise-dark")
	if promDark.topbarGrad == nil || !promDark.topbarCaptionDark {
		t.Fatalf("promise-dark topbarGrad=%v captionDark=%v, want non-nil and true", promDark.topbarGrad != nil, promDark.topbarCaptionDark)
	}
	for _, stop := range promDark.topbarGrad.stops {
		if r := hexContrastRatio(promDark.topbarText, stop.color); r < 7.0 {
			t.Fatalf("promise-dark topbarText %s on stop %s contrast = %.2f, want >= 7.00", promDark.topbarText, stop.color, r)
		}
		if r := hexContrastRatio(promDark.topbarTextMuted, stop.color); r < 4.5 {
			t.Fatalf("promise-dark topbarTextMuted %s on stop %s contrast = %.2f, want >= 4.50", promDark.topbarTextMuted, stop.color, r)
		}
	}

	// 6. Render screenshots of all updated themes with realistic docked panels for visual verification.
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.open(fx.first)
	h.app.openPanel(&h.app.panels.outline)
	h.app.snapPanel(&h.app.panels.outline, snapLeftTop)
	h.app.openPanel(&h.app.panels.properties)
	h.app.snapPanel(&h.app.panels.properties, snapLeftBottom)
	h.app.openPanel(&h.app.panels.search)
	h.app.snapPanel(&h.app.panels.search, snapRight)
	h.view.Resize(1200, 720)
	h.view.Frame()

	for _, tc := range []struct {
		theme string
		shot  string
	}{
		{"default", "01-default-light.png"},
		{"orchestrating-light", "02-orchestrating-light.png"},
		{"orchestrating-dark", "03-orchestrating-dark.png"},
		{"promise-light", "04-promise-light.png"},
		{"promise-dark", "05-promise-dark.png"},
	} {
		h.app.theme = tc.theme
		h.view.Frame()
		h.view.Frame()
		saveAppearancePNG(t, h.view, tc.shot)
	}

	// Capture theme picker modal showing updated swatches and counts (34 light / 29 dark).
	h.app.theme = "orchestrating-light"
	h.app.openThemePicker(false)
	h.view.Frame()
	saveAppearancePNG(t, h.view, "06-theme-picker-light.png")
	for range 12 {
		if b, ok := h.view.Find("Orchestrating（ダーク）"); ok && b.Y >= 120 && b.Y+b.H <= 640 {
			break
		}
		h.view.Scroll(ui.Point{X: 600, Y: 360}, 0, 140)
	}
	h.view.Frame()
	saveAppearancePNG(t, h.view, "07-theme-picker-dark.png")
}
