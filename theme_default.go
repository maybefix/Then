package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Default (light) theme — Seamless Folio:
// The shell (title bar, tab strip, footer) takes the logo's navy #10233e with
// its ivory #fffbee for text. Inside it, the connected active tab & workspace
// layer and the manuscript sheet are pure white, told apart by hairline
// borders, and docked panels #f8f9fb sit one faint step below. This works consistently across Windows, macOS, and Linux
// without depending on OS backdrop materials.

const (
	defaultFolioCanvasBg = "#ffffff"
	// Selected rows take a pale tint of the shell's navy.
	defaultFolioSelectedBg = "#e1e7f0"
)

func isDefaultFolioTheme(id string) bool { return id == "default" }

// applyDefaultFolioShell keeps controls, focus rings and save-state marks
// legible on the navy title bar and footer.
func applyDefaultFolioShell(t *ui.Theme) {
	t.Border = t.Text.Alpha(.26)
	t.SurfaceHover = t.Text.Alpha(.14)
	t.Focus = t.Text
	t.Success, t.Warning, t.Danger = s.Hex("#8fd0a8"), s.Hex("#eec07a"), s.Hex("#ffaaa4")
}

// popoverThemed draws a popover opened from the title bar or footer in the
// workspace's colors: Default (light) has a navy shell around light surfaces.
func (a *application) popoverThemed(popup ui.Element, children func()) {
	base := a.palette.theme
	if !a.palette.defaultFolio || base == nil {
		children()
		return
	}
	popup.Style(s.Background(base.Background), s.BorderColor(base.Border))
	ui.Themed(base).Style(s.Width(s.Fill), s.MinHeight(0), s.Shrink(1), s.Direction(s.Vertical), s.Background(s.Transparent)).Children(children)
}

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
// rounded inset surface in a pale navy tint and a vertical accent pill.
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
