package main

import (
	"github.com/egoist/mygo/ui"
	"os"
	"testing"
	"time"
)

func TestGraphPaper(t *testing.T) {
	for _, id := range []string{"index-light", "graph-light", "graph-dark", "modus-light", "shaping-light", "shaping-dark", "blue-sky-light", "blue-sky-dark", "workbench-light", "dandelion-dark"} {
		pal := writingColorsForTheme(id, "")
		if !pal.def.squareControls() || pal.theme.Radius != 0 || pal.def.radiusBtn != 0 {
			t.Errorf("%s tabs rounded", id)
		}
	}
	fx := newSessionFixture(t)
	h := startSessionWithTabs(t, portalModes[0], fx, tabsDisplayAlways)
	a, v := h.app, h.view
	a.theme = "graph-light"
	a.refreshUI()
	v.Resize(1080, 680)
	v.SetScale(1)
	one := h.open(fx.first)
	two := h.open(fx.second)
	a.openPanel(&a.panels.outline)
	a.snapPanel(&a.panels.outline, snapLeft)
	h.settle()
	a.selectTab(one)
	v.Frame()
	if !time.Time(a.sheetMotion).IsZero() {
		t.Fatal("reduced motion")
	}
	v.SetPreferences(ui.Preferences{})
	v.Frame()
	a.selectTab(two)
	v.Frame()
	if time.Time(a.sheetMotion).IsZero() {
		t.Fatal("missing sheet motion")
	}
	dir := os.Getenv("THEN_GRAPH_DIR")
	v.Advance(42 * time.Millisecond)
	v.Frame()
	saveThemeVerifyPNG(t, v, dir, "slide.png")
	v.Advance(400 * time.Millisecond)
	v.Frame()
	saveThemeVerifyPNG(t, v, dir, "graph.png")
	a.theme = "graph-dark"
	a.refreshUI()
	v.Frame()
	v.Frame()
	saveThemeVerifyPNG(t, v, dir, "dark.png")
	a.switchEditingDisplay(editingDisplays[1])
	two.editor.Focus()
	v.Frame()
	v.Advance(400 * time.Millisecond)
	v.Frame()
	before, _ := two.editor.PageSummary()
	v.Key(0, ui.KeyPageDown)
	v.Frame()
	v.Advance(48 * time.Millisecond)
	v.Frame()
	if page, _ := two.editor.PageSummary(); page == before {
		t.Fatal("page did not advance")
	}
	saveThemeVerifyPNG(t, v, dir, "dark-page.png")
	if r, g, b, _ := v.Image().At(800, 300).RGBA(); max(r, g, b) > 0x5000 {
		t.Fatal("light sheet during dark page turn")
	}
	a.switchEditingDisplay(editingDisplays[0])
	for _, id := range []string{"shaping-light", "shaping-dark", "blue-sky-light", "index-light"} {
		a.theme = id
		a.refreshUI()
		v.Frame()
		v.Frame()
		saveThemeVerifyPNG(t, v, dir, id+".png")
	}
}
