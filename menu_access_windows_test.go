package main

import (
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
)

func TestContextMenuAccess(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	v := h.view
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
	path := filepath.Dir(fx.second)
	label := h.treeRow(path).Name
	if err := v.Focus(label); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if !v.Focused(label) {
		t.Fatalf("focus lost before menu %q", label)
	}
	v.Key(ui.Shift, ui.KeyF10)
	v.Frame()
	h.find("名前を変更")
	if row, ok := v.AccessNamed("削除"); !ok || row.Bounds.H < 32 {
		t.Fatalf("delete row %v", row.Bounds)
	}
	savePanelDockPNG(t, v, os.Getenv("THEN_MENU24"), "tree.png")
	v.Key(0, ui.KeyDown)
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if !v.Focused(label) {
		t.Fatal("lost row focus")
	}
	v.Key(0, ui.KeyF2)
	v.Frame()
	if d := h.app.fileDialog; !d.open || d.path != path {
		t.Fatal("wrong rename target")
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if err := v.Focus(label); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyDelete)
	v.Frame()
	if d := h.app.fileDialog; !d.open || d.path != path || d.kind != "delete" {
		t.Fatal("missing delete confirmation")
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	name := h.app.active.name()
	if err := v.Focus(name); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	h.click(name + "のタブメニュー")
	h.find("閉じたタブを開き直す")
	savePanelDockPNG(t, v, os.Getenv("THEN_MENU24"), "tabs.png")
}

func TestCardMenuAccess(t *testing.T) {
	h, _ := openCanvasFixture(t, canvasSample)
	v := h.view
	h.app.selectBoardCard("left", false)
	v.Frame()
	h.click("カードの操作")
	h.find("この順で原稿を作る")
	savePanelDockPNG(t, v, os.Getenv("THEN_MENU24"), "card.png")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if err := v.Focus("岬の場面を先にする"); err != nil {
		t.Fatal(err)
	}
	v.Key(ui.Shift, ui.KeyF10)
	v.Frame()
	h.find("投稿にする")
	if sel := h.app.home.boardSelection; !sel["right"] || len(sel) != 1 {
		t.Fatal(sel)
	}
}
