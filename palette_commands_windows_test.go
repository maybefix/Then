package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// Then's palette lists the save point, checkpoint and workspace commands,
// and a disabled command shows why under its label.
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
	for _, s := range []string{"今の状態を保存点にする", "チェックポイントを開く", "プロジェクトを開いてください",
		"単一行の範囲を選択してください", "表のセルにカーソルを置いてください"} {
		if !view.HasText(s) {
			t.Fatalf("palette lacks %q", s)
		}
	}
	if dir := os.Getenv("THEN_NOTATION_SCREENSHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "go-palette-commands.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, view.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if err := view.Click("今の状態を保存点にする"); err == nil && a.toast != "" {
		t.Fatalf("a disabled command ran: %q", a.toast)
	}
	view.Type("開く")
	view.Frame()
	for _, s := range []string{"別のプロジェクトを開く...", "プロジェクトを開く: 海辺", `C:\works\海辺`, "ライブラリを開く: 書庫"} {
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
