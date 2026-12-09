package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSplitTabSwitchDoesNotCrash(t *testing.T) {
	for _, theme := range []string{"ライト", "Flat Light", "ダーク"} {
		t.Run(theme, func(t *testing.T) {
			fx := newSessionFixture(t)
			mode := portalModes[0]
			mode.theme = theme
			h := startSessionWork(t, mode, fx)
			h.app.panels.outline.status = panelClosed
			h.view.Frame()

			first := h.app.active
			second := h.open(fx.second)
			third := h.open(fx.third)
			h.app.selectTab(first)
			h.view.Frame()

			// Open two different files side-by-side: first (left, active) | second (right, beside).
			h.app.openTabBeside(second)
			h.view.Frame()
			if h.app.active != first || h.app.besideTab() != second {
				t.Fatalf("expected split first|second, got active=%v beside=%v", h.app.active, h.app.besideTab())
			}

			// 1. Click the OTHER split tab (second) in the tab bar.
			tabBtn, ok := h.view.AccessByRole(ui.RoleTab, second.name())
			if !ok {
				t.Fatalf("missing tab %q", second.name())
			}
			h.view.ClickAt(ui.Point{X: tabBtn.Bounds.X + tabBtn.Bounds.W/2, Y: tabBtn.Bounds.Y + tabBtn.Bounds.H/2})
			h.view.Frame()
			if h.app.active != second || h.app.besideTab() != first {
				t.Fatalf("after clicking beside tab in tabbar: active=%s beside=%v", h.app.active.name(), h.app.besideTab())
			}

			// 2. Click the first tab back in the tab bar.
			tabBtn, ok = h.view.AccessByRole(ui.RoleTab, first.name())
			if !ok {
				t.Fatalf("missing tab %q", first.name())
			}
			h.view.ClickAt(ui.Point{X: tabBtn.Bounds.X + tabBtn.Bounds.W/2, Y: tabBtn.Bounds.Y + tabBtn.Bounds.H/2})
			h.view.Frame()
			if h.app.active != first || h.app.besideTab() != second {
				t.Fatalf("after clicking first tab back: active=%s beside=%v", h.app.active.name(), h.app.besideTab())
			}

			// 3. Click a 3rd tab (third) in the tab bar while first | second are split.
			tabBtn, ok = h.view.AccessByRole(ui.RoleTab, third.name())
			if !ok {
				t.Fatalf("missing tab %q", third.name())
			}
			h.view.ClickAt(ui.Point{X: tabBtn.Bounds.X + tabBtn.Bounds.W/2, Y: tabBtn.Bounds.Y + tabBtn.Bounds.H/2})
			h.view.Frame()
			if h.app.active != third || h.app.besideTab() != second {
				t.Fatalf("after clicking third tab: active=%s beside=%v", h.app.active.name(), h.app.besideTab())
			}

			// 4. Switch via Ctrl+Tab while split.
			h.view.Key(ui.Ctrl, ui.KeyTab)
			h.view.Frame()
			h.view.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
			h.view.Frame()

			// 4b. Click the inactive pane's header title button.
			if beside := h.app.besideTab(); beside != nil {
				if hdr, ok := h.view.AccessByRole(ui.RoleButton, beside.name()); ok {
					h.view.ClickAt(ui.Point{X: hdr.Bounds.X + hdr.Bounds.W/2, Y: hdr.Bounds.Y + hdr.Bounds.H/2})
					h.view.Frame()
				}
			}

			// 5. Close active tab via tab bar while split.
			closeBtn, ok := h.view.AccessByRole(ui.RoleButton, third.name()+"を閉じる")
			if ok {
				h.view.ClickAt(ui.Point{X: closeBtn.Bounds.X + closeBtn.Bounds.W/2, Y: closeBtn.Bounds.Y + closeBtn.Bounds.H/2})
				h.view.Frame()
			}

			// 6. Same-file split -> switch to another tab in the tab bar.
			h.app.openSameFileSplit(h.app.active)
			h.view.Frame()
			if !h.app.sameFileSplit() {
				t.Fatal("expected same-file split")
			}
			other := first
			if h.app.active == first {
				other = second
			}
			tabBtn, ok = h.view.AccessByRole(ui.RoleTab, other.name())
			if !ok {
				t.Fatalf("missing tab %q", other.name())
			}
			h.view.ClickAt(ui.Point{X: tabBtn.Bounds.X + tabBtn.Bounds.W/2, Y: tabBtn.Bounds.Y + tabBtn.Bounds.H/2})
			h.view.Frame()
			if h.app.active != other || h.app.split != nil {
				t.Fatalf("after leaving same-file split via tab bar: active=%v split=%+v", h.app.active, h.app.split)
			}
		})
	}
}
