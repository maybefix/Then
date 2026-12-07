package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestAppTypingRetainedWorkBudget verifies that the full application view
// achieves MyGo 1.0's retained performance goals: steady-state typing, IME
// composition, caret navigation, and scrolling create zero UI nodes and emit
// zero reactive-model violations (Untracked, StaticEffects, OwnedWrites).
func TestAppTypingRetainedWorkBudget(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		name := "vertical"
		if horizontal {
			name = "horizontal"
		}
		t.Run(name, func(t *testing.T) {
			fx := newSessionFixture(t)
			mode := portalModes[0]
			mode.horizontal = horizontal
			h := startSessionWork(t, mode, fx)
			// Close the initial file-tree panel so we measure pure writing mode.
			if h.app.panels.outline.status == panelOpen {
				h.click("ファイル・見出しパネルを閉じる")
			}
			h.app.settings.adjacentLinks = false
			h.app.refreshUI()
			h.view.Frame()
			h.view.Frame()

			bodyLabel := "縦書き本文"
			if horizontal {
				bodyLabel = "横書き本文"
			}
			h.click(bodyLabel)
			// Perform one initial edit so the tab transitions clean -> dirty once.
			h.view.Type("。")
			h.view.Frame()
			h.view.Frame()

			// 1. Steady-state typing: 10 characters must create 0 UI nodes.
			beforeType := h.view.Stats()
			for _, ch := range []string{"春", "の", "海", "ひ", "ね", "も", "す", "の", "た", "り"} {
				h.view.Type(ch)
				h.view.Frame()
			}
			afterType := h.view.Stats()
			madeType := afterType.Made - beforeType.Made
			if madeType != 0 {
				t.Errorf("steady-state typing created %d UI nodes (want 0); before=%+v after=%+v", madeType, beforeType, afterType)
			}

			// 2. IME composition & commit: 0 UI nodes created.
			beforeIME := h.view.Stats()
			h.view.Compose("はる", 2)
			h.view.Frame()
			h.view.Compose("はるのうみ", 5)
			h.view.Frame()
			h.view.Compose("春の海", 3)
			h.view.Frame()
			h.view.Type("春の海")
			h.view.Frame()
			afterIME := h.view.Stats()
			madeIME := afterIME.Made - beforeIME.Made
			if madeIME != 0 {
				t.Errorf("IME compose+commit created %d UI nodes (want 0); before=%+v after=%+v", madeIME, beforeIME, afterIME)
			}

			// 3. Caret movement & wheel scrolling: 0 UI nodes created.
			beforeNav := h.view.Stats()
			for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown} {
				h.view.Key(0, key)
				h.view.Frame()
			}
			bodyBox := h.find(bodyLabel)
			center := ui.Point{X: bodyBox.X + bodyBox.W/2, Y: bodyBox.Y + bodyBox.H/2}
			h.view.Wheel(center, 0, -120, false, 0)
			h.view.Frame()
			h.view.Wheel(center, 0, 120, false, 0)
			h.view.Frame()
			afterNav := h.view.Stats()
			madeNav := afterNav.Made - beforeNav.Made
			if madeNav != 0 {
				t.Errorf("caret move + scroll created %d UI nodes (want 0); before=%+v after=%+v", madeNav, beforeNav, afterNav)
			}

			// 4. Reactive discipline checks across the entire app view.
			if u := h.view.Untracked(); len(u) != 0 {
				t.Errorf("untracked signal reads: %v", u)
			}
			if s := h.view.StaticEffects(); len(s) != 0 {
				t.Errorf("static effects: %v", s)
			}
			if w := h.view.OwnedWrites(); len(w) != 0 {
				t.Errorf("owned signal writes: %v", w)
			}

			// Sanity check that the typed text actually reached the manuscript.
			if !strings.Contains(h.app.active.editor.Text().String(), "春の海ひねもすのたり春の海") {
				t.Fatalf("typed text missing from editor: %q", h.app.active.editor.Text().String())
			}

			t.Logf("%s retained budget: typing Made=%d Measured=%d Arranged=%d Painted=%d Reused=%d | IME Made=%d | nav+scroll Made=%d",
				name,
				madeType,
				afterType.Measured-beforeType.Measured,
				afterType.Arranged-beforeType.Arranged,
				afterType.Painted-beforeType.Painted,
				afterType.Reused-beforeType.Reused,
				madeIME, madeNav,
			)
		})
	}
}
