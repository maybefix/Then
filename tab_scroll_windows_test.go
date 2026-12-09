package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Then's DocumentTabs: tabs shrink from 210 to 116 DIP to share the strip,
// then overflow into a horizontal scroll without a scrollbar that a vertical
// wheel turn moves, and the chosen tab is brought into view.
func TestDocumentTabStripScrolls(t *testing.T) {
	if got := tabStripItemWidth(0, 3, false); got != tabItemWidth {
		t.Fatalf("width before layout = %v", got)
	}
	if got := tabStripItemWidth(1000, 3, false); got != tabItemWidth {
		t.Fatalf("roomy strip width = %v", got)
	}
	if got := tabStripItemWidth(908, 6, false); got != 150 {
		t.Fatalf("shared strip width = %v, want 150", got)
	}
	if got := tabStripItemWidth(600, 20, true); got != tabItemMinWidth {
		t.Fatalf("crowded strip width = %v", got)
	}

	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	var paths []string
	for i := 1; i <= 14; i++ {
		p := filepath.Join(fx.work, fmt.Sprintf("タブ%02d.txt", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("本文%d\n", i)), 0o600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
		h.open(p)
	}
	h.view.Frame()
	tabBounds := func(path string) ui.Rect {
		t.Helper()
		node, ok := h.view.AccessByRole(ui.RoleTab, h.tabOf(path).name())
		if !ok {
			t.Fatalf("no tab for %s", filepath.Base(path))
		}
		return node.Bounds
	}
	plus, ok := h.view.AccessByRole(ui.RoleButton, "新しいタブ")
	if !ok {
		t.Fatal("no new tab button")
	}
	stripRight := plus.Bounds.X
	if h.app.tabScroll.MaxX() <= 0 {
		t.Fatal("tab strip does not overflow with 14 tabs")
	}
	// The last opened tab is active and revealed at the end.
	if r := tabBounds(paths[13]); r.X+r.W > stripRight+1 {
		t.Fatalf("active last tab not revealed: %v right of %v", r.X+r.W, stripRight)
	}
	first := tabBounds(paths[0])
	if first.X+first.W > 0 && h.app.tabScroll.X() == 0 {
		t.Fatal("strip did not scroll to reveal the active tab")
	}
	snap := func(name string) {
		dir := os.Getenv("THEN_TAB_SCROLL_SHOTS")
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
		encodeErr := png.Encode(f, h.view.Image())
		if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
			t.Fatalf("save %s: %v %v", name, encodeErr, closeErr)
		}
	}
	snap("tabs-end.png")

	// A vertical wheel turn upward scrolls the strip back to the start.
	y := plus.Bounds.Y + plus.Bounds.H/2
	for range 40 {
		h.view.Wheel(ui.Point{X: stripRight / 2, Y: y}, 0, -120, false, 0)
		h.view.Advance(40 * time.Millisecond)
		h.view.Frame()
	}
	h.view.Advance(time.Second)
	h.view.Frame()
	if h.app.tabScroll.X() != 0 {
		t.Fatalf("wheel up left the strip at %v", h.app.tabScroll.X())
	}
	if r := tabBounds(paths[0]); r.X < 0 {
		t.Fatalf("first tab still hidden at %v", r.X)
	}
	snap("tabs-start.png")
	// Wheel down goes to the end; the tabs are still clickable afterwards.
	h.view.Wheel(ui.Point{X: stripRight / 2, Y: y}, 0, 240, false, 0)
	h.view.Advance(time.Second)
	h.view.Frame()
	if h.app.tabScroll.X() <= 0 {
		t.Fatal("wheel down did not scroll the strip")
	}
	r := tabBounds(paths[5])
	h.view.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	h.view.Frame()
	if h.app.active != h.tabOf(paths[5]) {
		t.Fatal("clicking a scrolled tab did not select it")
	}
	if r := tabBounds(paths[5]); r.X < 0 || r.X+r.W > stripRight+1 {
		t.Fatalf("selected tab out of view: %v", r)
	}
	// Ctrl+wheel is left alone.
	before := h.app.tabScroll.X()
	if h.app.tabStripWheel(ui.ScrollEvent{DY: 120, Mods: ui.Ctrl}) || h.app.tabScroll.X() != before {
		t.Fatal("Ctrl+wheel scrolled the tabs")
	}
	snap("tabs-clicked.png")
}
