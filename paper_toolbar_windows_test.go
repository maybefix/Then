package main

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestPaperToolbarDocked(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	a, v := h.app, h.view
	v.Resize(1320, 800)
	v.SetScale(1)
	tab := h.open(fx.second)
	tab.editor.Load(strings.Repeat("　海の見える坂道をゆっくりと下りていく。水面を渡る風が潮の香りを運んできた。\n「もうすぐ駅だね」\n", 120))
	a.theme = "standard"
	a.settings.horizontal = false
	a.settings.paperMode, a.settings.paged = true, true
	a.settings.paper = defaultPaperSettings()
	a.applyAllEditorSettings()
	a.refreshUI()
	a.openPanel(&a.panels.outline)
	a.openIdeas("")
	a.snapPanel(&a.panels.outline, snapLeft)
	a.snapPanel(&a.panels.ideas, snapRight)
	v.Frame()
	v.Frame()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
		v.Frame()
	}
	saveSettingsPNG(t, v, "standard-off.png")
	click("見開き")
	click("2段組")
	click("拡大")
	if !tab.settings.paper.Spread || !tab.settings.paper.TwoColumns || tab.settings.paper.Zoom != 110 {
		t.Fatal(tab.settings.paper)
	}
	saveSettingsPNG(t, v, "docked.png")
	click("縮小")
	if tab.settings.paper.Zoom != 100 {
		t.Fatal(tab.settings.paper)
	}
	click("用紙全体に合わせる")
	if tab.settings.paper.Zoom >= 100 || tab.settings.paper.Zoom <= 10 {
		t.Fatal(tab.settings.paper)
	}
	saveSettingsPNG(t, v, "fit.png")
	bar, ok := v.Find("用紙の表示倍率")
	if !ok {
		t.Fatal("zoom missing")
	}
	v.ClickAt(ui.Point{X: bar.X + bar.W*.6, Y: bar.Y + bar.H/2})
	v.Frame()
	if tab.settings.paper.Zoom <= 100 {
		t.Fatal("slider", tab.settings.paper)
	}
	click("100%に戻す")
	if tab.settings.paper.Zoom != 100 {
		t.Fatal("reset", tab.settings.paper)
	}
	a.theme = "console-dark"
	a.refreshUI()
	v.Frame()
	v.Frame()
	saveSettingsPNG(t, v, "dark.png")
}
