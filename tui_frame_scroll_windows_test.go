package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The terminal-style frame of Modus and Console lies over the manuscript
// card. It must only draw: the wheel over the body has to reach the editor,
// with and without the side-note gutter.
func TestTUIFrameThemesKeepBodyWheel(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 80; i++ {
		b.WriteString("長い本文の段落です。雨の匂いが残る通りを抜けて駅へ向かう。")
		if i%10 == 0 {
			b.WriteString("[^n]")
		}
		b.WriteString("\n")
	}
	b.WriteString("[^n]: 脚注の内容。\n")
	for _, theme := range []string{"modus-light", "modus-dark", "console-light", "console-dark"} {
		for _, horizontal := range []bool{false, true} {
			for _, sidenote := range []bool{false, true} {
				fx := newSessionFixture(t)
				if err := os.WriteFile(fx.first, []byte(b.String()), 0o600); err != nil {
					t.Fatal(err)
				}
				h := startSessionWork(t, portalModes[0], fx)
				h.app.theme = theme
				h.app.settings.sidenoteMode = sidenote
				h.app.settings.horizontal = horizontal
				h.app.applyAllEditorSettings()
				h.app.refreshUI()
				h.view.Frame()
				h.view.Frame()
				if !h.app.palette.def.tuiFrame {
					t.Fatalf("%s is not a framed terminal theme", theme)
				}
				e := h.app.active.editor
				if sidenote && e.SidenoteCount() == 0 {
					t.Fatalf("%s: side notes were not shown", theme)
				}
				before := e.ScrollUnit()
				h.view.Scroll(ui.Point{X: 600, Y: 300}, 0, 200)
				h.view.Frame()
				if e.ScrollUnit() == before {
					t.Fatalf("%s horizontal=%v sidenote=%v: wheel over the body did not scroll (unit %v)", theme, horizontal, sidenote, before)
				}
			}
		}
	}
}
