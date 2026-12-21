package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Default (light) theme — Seamless Folio:
// Four-tier icy-blue hierarchy (outer shell #c7e0ec -> connected active tab
// & workspace layer #eef6f9 -> docked panels #f8fbfd -> pure white manuscript
// sheet #ffffff) that works consistently across Windows, macOS, and Linux
// without depending on OS backdrop materials.

const (
	defaultFolioCanvasBg = "#eef6f9"
	// Selected rows take the shell's icy blue: a navy tint turns violet beside it.
	defaultFolioSelectedBg = "#d3e6f0"
)

func isDefaultFolioTheme(id string) bool { return id == "default" }

// defaultFolioPill draws Seamless Folio's accent indicator: a slim rounded bar
// at the start of a selected tree row (vertical) or centered at the bottom of
// an active taskbar chip (horizontal).
func defaultFolioPill(p *ui.Painter, r ui.Rect, accent s.Color, horizontal bool) {
	if horizontal {
		w := min(float32(14), max(0, r.W-12))
		p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + r.H - 2.5, W: w, H: 2}, accent, 1)
		return
	}
	h := min(float32(14), max(0, r.H-10))
	p.Fill(ui.Rect{X: r.X + 2, Y: r.Y + (r.H-h)/2, W: 3, H: h}, accent, 1.5)
}

// defaultFolioSelectedRow styles a selected row in Seamless Folio's file tree:
// rounded inset surface in the shell's icy blue and a vertical accent pill.
func defaultFolioSelectedRow(row ui.Element, t *ui.Theme, sidebarBg s.Color, strong bool) {
	alpha := float32(.6)
	if strong {
		alpha = 1
	}
	accent := t.Accent
	row.Style(s.Background(s.Hex(defaultFolioSelectedBg).Alpha(alpha).Over(sidebarBg)), s.Radius(6))
	if strong {
		row.Draw(func(p *ui.Painter, r ui.Rect) { defaultFolioPill(p, r, accent, false) })
	}
}
