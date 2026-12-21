package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func savePalettePNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("THEN_NOTATION_SCREENSHOTS")
	if dir == "" {
		dir = os.Getenv("THEN_PALETTE_SETTINGS_SCREENSHOTS")
	}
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
	if err := png.Encode(f, view.Image()); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// Then's palette lists sectioned commands (screens, panels, display/settings,
// formatting, workspace), hides out-of-context table alignment by default,
// and shows disabled reasons when applicable or searched.
func TestPaletteWorkspaceCommands(t *testing.T) {
	a := &application{settings: defaultWritingSettings()}
	a.state.RecentWorkspaces = []workspaceRecord{
		{Path: `C:\works\海辺`, Name: "海辺"},
		{Path: `C:\library`, Name: "書庫", Library: &recordLibrary{Name: "書庫", Role: "root"}},
	}
	a.addTab("本文の行です。", document.File{})
	view := ui.NewTester(a.view, 960, 680)
	view.Key(ui.Cmd, ui.KeyP)
	view.Frame()
	for _, s := range []string{"画面を切り替え", "パネル", "表示・設定", "書式・挿入", "今の状態を保存点にする", "チェックポイントを開く", "プロジェクトを開いてください", "単一行の範囲を選択してください"} {
		if !view.HasText(s) {
			t.Fatalf("palette lacks %q", s)
		}
	}
	// Out-of-context table alignment commands stay hidden until searched.
	if view.HasText("表のセルにカーソルを置いてください") {
		t.Fatal("out-of-context table alignment should be hidden when query is empty")
	}
	savePalettePNG(t, view, "go-palette-commands.png")

	if err := view.Click("今の状態を保存点にする"); err == nil && a.toast != "" {
		t.Fatalf("a disabled command ran: %q", a.toast)
	}
	view.Type("列を中央")
	view.Frame()
	if !view.HasText("表のセルにカーソルを置いてください") {
		t.Fatal("searching for table alignment did not reveal disabled reason")
	}
	view.Key(0, ui.KeyEscape)
	view.Frame()

	view.Key(ui.Cmd, ui.KeyP)
	view.Type("開く")
	view.Frame()
	for _, s := range []string{"別のプロジェクトを開く…", "プロジェクトを開く: 海辺", `C:\works\海辺`, "ライブラリを開く: 書庫"} {
		if !view.HasText(s) {
			t.Fatalf("palette lacks %q", s)
		}
	}
	view.Type("zzz")
	view.Frame()
	if !view.HasText("一致するコマンドがありません") {
		t.Fatal("no empty message")
	}
	view.Key(0, ui.KeyEscape)
	view.Frame()

	// The arrows move through the list and Enter runs the command.
	view.Key(ui.Cmd, ui.KeyP)
	view.Type("見出し")
	for range 6 {
		view.Key(0, ui.KeyDown)
	}
	view.Key(0, ui.KeyUp)
	view.Key(0, ui.KeyDown)
	view.Key(0, ui.KeyEnter)
	view.Frame()
	if a.tablePalette.open || a.toast != "見出しを解除しました" {
		t.Fatalf("Enter ran %q", a.toast)
	}
}

// Regression test: pressing Down repeatedly while the mouse pointer rests over
// an upper row in the palette must advance monotonically to the bottom without
// ScrollIntoView + OnHover snapping the highlight back up.
func TestPaletteArrowKeysIgnoreStationaryHover(t *testing.T) {
	a := &application{settings: defaultWritingSettings()}
	a.addTab("本文の行です。", document.File{})
	view := ui.NewTester(a.view, 960, 680)
	view.Key(ui.Cmd, ui.KeyP)
	view.Frame()

	// Place pointer over the second command row inside the palette list.
	target, ok := view.Find("連続編集を開く")
	if !ok {
		t.Fatal("missing command row")
	}
	hoverPt := ui.Point{X: target.X + target.W/2, Y: target.Y + target.H/2}
	view.MoveTo(hoverPt)
	view.Frame()

	total := len(a.filterPaletteCommands(a.buildPaletteCommands(&a.tablePalette), "", true))
	if total < 25 {
		t.Fatalf("expected many palette commands to exercise scrolling, got %d", total)
	}
	steps := min(24, total-1)
	for step := 1; step <= steps; step++ {
		view.Key(0, ui.KeyDown)
		view.Frame()
		if a.tablePalette.selected != step {
			t.Fatalf("after %d Down presses: selected = %d, want %d (scrollY=%.1f)", step, a.tablePalette.selected, step, a.tablePalette.listScroll.Y())
		}
	}
	if a.tablePalette.listScroll == nil || a.tablePalette.listScroll.Y() <= 0 {
		t.Fatalf("expected palette list to scroll while advancing down, scrollY=%v", a.tablePalette.listScroll)
	}
	// Up steps cleanly back by one without jumping.
	view.Key(0, ui.KeyUp)
	view.Frame()
	if a.tablePalette.selected != steps-1 {
		t.Fatalf("after Up: selected = %d, want %d", a.tablePalette.selected, steps-1)
	}
	// Moving the pointer intentionally unlocks hover selection again.
	view.MoveTo(ui.Point{X: hoverPt.X + 20, Y: hoverPt.Y + 4})
	view.Frame()
	if a.tablePalette.selected == steps-1 {
		t.Fatal("expected deliberate pointer move to unlock hover selection")
	}
}

// Ctrl+P works from every screen (writing, canvas, corkboard, export,
// checkpoint), switches screens, toggles panels/settings, jumps to settings
// categories, and surfaces recent commands.
func TestPaletteScreenSwitchingPanelsAndSettingsIntegration(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()

	runQuery := func(q string) {
		t.Helper()
		h.view.Key(ui.Cmd, ui.KeyP)
		h.view.Frame()
		if !h.app.tablePalette.open {
			t.Fatalf("Ctrl+P did not open palette from screen %q", h.app.screenModeLabel())
		}
		if q != "" {
			h.view.Type(q)
			h.view.Frame()
		}
		h.view.Key(0, ui.KeyEnter)
		h.view.Frame()
	}

	// Writing -> Canvas via legacy alias "canvas"
	runQuery("canvas")
	if !h.app.home.canvas {
		t.Fatal("did not switch to canvas from palette")
	}
	// Canvas -> Corkboard (opening Ctrl+P while in Canvas!)
	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Frame()
	if !h.app.tablePalette.open || !h.view.HasText("画面を切り替え") {
		t.Fatal("Ctrl+P did not open on canvas screen")
	}
	savePalettePNG(t, h.view, "palette-from-canvas.png")
	h.view.Type("コルクボード")
	h.view.Frame()
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if !h.app.corkboard.open {
		t.Fatal("did not switch to corkboard from canvas via palette")
	}

	// Corkboard -> Export
	runQuery("export")
	if h.app.exportStudio == nil {
		t.Fatal("did not switch to export studio from corkboard via palette")
	}

	// Export -> Checkpoint
	runQuery("チェックポイント")
	if h.app.checkpoints.studio == nil {
		t.Fatal("did not switch to checkpoint studio from export via palette")
	}

	// Checkpoint -> Back to Writing
	runQuery("本文を開く")
	if h.app.checkpoints.studio != nil || h.app.exportStudio != nil || h.app.home.canvas || h.app.corkboard.open {
		t.Fatalf("did not return to writing screen: %q", h.app.screenModeLabel())
	}

	// Toggle panel via palette (open then close)
	runQuery("校正パネル")
	if h.app.panels.proofread.status != panelOpen {
		t.Fatal("proofread panel did not open from palette")
	}
	runQuery("校正パネル")
	if h.app.panels.proofread.status == panelOpen {
		t.Fatal("proofread panel did not close from palette")
	}

	// Toggle editor setting directly from palette (line numbers + direction)
	beforeNums := h.app.settings.numbers
	runQuery("行番号")
	if h.app.settings.numbers == beforeNums {
		t.Fatal("line numbers setting did not toggle from palette")
	}
	beforeHoriz := h.app.settings.horizontal
	runQuery("横書き")
	if h.app.settings.horizontal == beforeHoriz {
		t.Fatal("writing direction did not toggle from palette")
	}

	// Recent commands appear at the top when reopening with empty query.
	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Frame()
	if !h.view.HasText("最近使ったコマンド") {
		t.Fatal("recent commands section did not appear")
	}
	seen := map[string]bool{}
	for _, cmd := range h.app.filterPaletteCommands(h.app.buildPaletteCommands(&h.app.tablePalette), "", true) {
		if cmd.id != "" && seen[cmd.id] {
			t.Errorf("command %q is listed twice", cmd.id)
		}
		if cmd.id == "screen.write" {
			t.Error("the screen already shown is offered")
		}
		seen[cmd.id] = true
	}
	savePalettePNG(t, h.view, "palette-writing-recent.png")

	// Direct jump to a specific Settings category from palette.
	h.view.Type("設定 画面構成")
	h.view.Frame()
	savePalettePNG(t, h.view, "palette-search-settings.png")
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if !h.app.settingsOpen || h.app.settingsTab != settingsTabWorkspace {
		t.Fatalf("expected settings open on 画面構成 tab, got open=%v tab=%d", h.app.settingsOpen, h.app.settingsTab)
	}
}

// In a work the save point and checkpoint commands run.
func TestPaletteCheckpointCommands(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	clock := &testClock{now: portalNow, app: h.app}
	h.app.clock = clock.get
	h.view.Frame()
	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Type("保存点")
	if err := h.view.Click("今の状態を保存点にする"); err != nil {
		t.Fatal(err)
	}
	h.view.Frame()
	if h.app.toast != "保存点「2026/11/28 18:00」を作りました" || !h.view.Focused(portalModes[0].body) {
		t.Fatalf("toast %q, body focused %v", h.app.toast, h.view.Focused(portalModes[0].body))
	}
	if len(storedCheckpointNames(t, fx.work)) != 1 {
		t.Fatal("no checkpoint stored")
	}
	// The work open now is not offered again.
	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Type("開く")
	h.view.Frame()
	if h.view.HasText("プロジェクトを開く: " + fx.record().Name) {
		t.Fatal("the open work is listed")
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Type("チェックポイント")
	if err := h.view.Click("チェックポイントを開く"); err != nil {
		t.Fatal(err)
	}
	h.view.Frame()
	if h.app.checkpoints.studio == nil {
		t.Fatal("the checkpoint studio did not open")
	}
}
