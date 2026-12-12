package main

import (
	"image/color"
	"os"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTabsFirstWorkspace(t *testing.T) {
	for _, theme := range []string{"tui-plum-dark", "tui-ivory-light", "default", "dark", "standard", "nagoya-light"} {
		t.Run(theme, func(t *testing.T) {
			fixture := newSessionFixture(t)
			const manuscript = "# 灯台の朝\n\n岬の先で、灯台の明かりが消えた。夜と朝の境目には、海だけがまだ眠っているように見える。\n\n「今日は船が出るよ」と、父は港の方を指さした。波は石段のいちばん下の段を静かに洗っていた。\n\n私は手帳を開いた。遠くで汽笛が一度だけ鳴った。\n"
			if err := os.WriteFile(fixture.first, []byte(manuscript), 0o644); err != nil {
				t.Fatal(err)
			}
			h := startSessionWork(t, portalModes[0], fixture)
			a, v := h.app, h.view
			v.Resize(1240, 740)
			h.open(fixture.third)
			first := h.open(fixture.first)
			a.theme = theme
			a.settings.adjacentLinks = false
			a.openPanel(&a.panels.outline)
			a.snapPanel(&a.panels.outline, snapLeft)
			a.openPanel(&a.panels.ideas)
			a.snapPanel(&a.panels.ideas, snapRight)
			a.refreshUI()
			h.settle()

			tab, ok := v.AccessByRole(ui.RoleTab, first.name())
			if !ok {
				t.Fatal("the active manuscript tab is missing")
			}
			crumbs, body := h.box("パンくず"), h.box("縦書き本文")
			if tab.Bounds.Y+tab.Bounds.H > crumbs.Y || crumbs.Y+crumbs.H > body.Y {
				t.Fatalf("tab, breadcrumb, editor are out of order: %+v, %+v, %+v", tab.Bounds, crumbs, body)
			}
			if theme == "standard" {
				img := v.Image()
				x := int(crumbs.X + crumbs.W*.65)
				topbar := img.RGBAAt(x, int(crumbs.Y/2))
				trail := img.RGBAAt(x, int(crumbs.Y+crumbs.H/2))
				white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
				if topbar != white || trail != white {
					t.Fatalf("Standard should use the same white surface for tabs and breadcrumbs: tabs=%v breadcrumb=%v", topbar, trail)
				}
			}
			checkFooter := func() {
				t.Helper()
				panel, saved, count := h.box(outlinePanelTitle+"（表示中）"), h.box("保存済み"), h.box(a.statusCharacterCountText())
				if saved.Y < panel.Y || count.Y+count.H > panel.Y+panel.H || panel.X+panel.W > saved.X || saved.X+saved.W > count.X {
					t.Fatalf("panel, save state and character count are not aligned in the footer: %+v, %+v, %+v", panel, saved, count)
				}
			}
			checkFooter()
			saveAppearancePNG(t, v, "workspace-"+theme+".png")
			h.click(outlinePanelTitle + "（表示中）")
			if a.panels.outline.status != panelMinimized {
				t.Fatal("panel switch did not minimize the outline")
			}
			h.click(outlinePanelTitle + "（最小化中）")
			if a.panels.outline.status != panelOpen || a.panels.outline.snap != snapLeft {
				t.Fatal("panel switch did not restore the docked outline")
			}

			v.Resize(480, 460)
			v.Frame()
			checkFooter()
			if got := a.panels.taskScroll.MaxX(); got != 0 {
				t.Fatalf("two panel switches should fit at minimum width, got %v DIP overflow", got)
			}
			a.openPanel(&a.panels.search)
			a.openPanel(&a.panels.properties)
			v.Frame()
			checkFooter()
			if a.panels.taskScroll.MaxX() <= 0 {
				t.Fatal("many panel switches should scroll at minimum width")
			}
			launcher := h.box("パネル一覧")
			v.Wheel(ui.Point{X: launcher.X + launcher.W + 25, Y: launcher.Y + launcher.H/2}, 0, 160, false, 0)
			v.Frame()
			if a.panels.taskScroll.X() <= 0 {
				t.Fatal("the panel switches did not scroll horizontally")
			}
		})
	}
}
