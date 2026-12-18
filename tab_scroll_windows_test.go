package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestTabSwitchRetainsStrip(t *testing.T) {
	measure := func(count int) int {
		t.Helper()
		a := &application{theme: "promise-light", settings: defaultWritingSettings()}
		a.state.setSetting("documentTabsDisplayMode", tabsDisplayAlways)
		for i := range count {
			a.addTab("灯台。", document.File{Path: fmt.Sprintf("原稿%d.md", i)})
		}
		a.selectTab(a.tabs[0])
		v := ui.NewTester(a.view, 1200, 720)
		for range 3 {
			v.Frame()
		}
		before := v.Stats().Made
		for i := range 4 {
			tab := a.tabs[1-i%2]
			a.selectTab(tab)
			v.Frame()
			selected, ok := v.AccessByRole(ui.RoleTab, tab.name())
			if !ok || !selected.Selected {
				t.Fatalf("selected tab %q did not update", tab.name())
			}
		}
		return v.Stats().Made - before
	}
	if few, many := measure(2), measure(14); many > few {
		t.Fatalf("switching tabs rebuilt additional UI for the longer strip: two tabs %d, fourteen tabs %d", few, many)
	}
}

func TestSelectedTabOnColoredHeader(t *testing.T) {
	for _, id := range []string{"promise-light", "promise-dark", "workbench-light", "air-light"} {
		t.Run(id, func(t *testing.T) {
			a := &application{theme: id, settings: defaultWritingSettings()}
			a.state.setSetting("documentTabsDisplayMode", tabsDisplayAlways)
			a.addTab("港。", document.File{Path: "岬.md"})
			tab := a.addTab("灯台。", document.File{Path: "灯台の朝.md"})
			v := ui.NewTester(a.view, 1050, 640)
			v.Frame()
			selected, ok := v.AccessByRole(ui.RoleTab, tab.name())
			if !ok || !selected.Selected {
				t.Fatal("selected tab not found")
			}
			def := getThemeDefinition(id)
			if contrast := hexContrastRatio(def.text, def.surface); contrast < 4.5 {
				t.Fatalf("selected tab contrast %.2f is below 4.5", contrast)
			}
			im := v.Image()
			r := selected.Bounds
			bg := im.RGBAAt(int(r.X+r.W*.78), int(r.Y+r.H/2))
			if expect := style.Hex(def.surface); bg.R != expect.R || bg.G != expect.G || bg.B != expect.B {
				t.Fatalf("selected tab rendered on %v, want theme surface %s", bg, def.surface)
			}
			fg := style.Hex(def.text)
			visibleInk := 0
			for y := int(r.Y + 3); y < int(r.Y+r.H-3); y++ {
				for x := int(r.X + 31); x < int(r.X+100); x++ {
					pixel := im.RGBAAt(x, y)
					if abs32(float32(pixel.R)-float32(fg.R))+abs32(float32(pixel.G)-float32(fg.G))+abs32(float32(pixel.B)-float32(fg.B)) < 18 {
						visibleInk++
					}
				}
			}
			if visibleInk < 4 {
				t.Fatalf("selected tab text did not render in %s: %d matching pixels", def.text, visibleInk)
			}
			saveAppearancePNG(t, v, "selected-tab-"+id+".png")
		})
	}
}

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
