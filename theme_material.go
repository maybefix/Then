package main

import (
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Window materials (Go-only themes). Fluent sets the window on Mica and
// Acrylic on the Acrylic backdrop: the OS draws them behind the window
// (Windows 11 22H2 and later system backdrops, macOS vibrancy), with the
// desktop showing through. Then leaves its chrome clear over them and fills
// the panels and the manuscript card with translucent layers, as WinUI apps
// do. Where the OS shows no material (ui.Context.Vibrancy is false: Linux,
// older Windows), Fluent draws its solid tokens and Acrylic its own
// wallpaper under frosted glass (theme_acrylic.go).

// syncWindowMaterial keeps the window's backdrop at the theme's material.
// The window is created with one (main.go), since Windows shows a material
// only in a window created with one; themes without one remove it.
func (a *application) syncWindowMaterial(material string) {
	if a.windowMaterialSynced && a.lastWindowMaterial == material {
		return
	}
	a.windowMaterialSynced, a.lastWindowMaterial = true, material
	if a.setWindowMaterial != nil {
		a.setWindowMaterial(material)
		return
	}
	if a.window != nil {
		a.window.SetVibrancy(mygo.Vibrancy(material))
	}
}

// applyBackdrop finishes the palette for the window: shown reports whether
// the OS draws the theme's material behind the view.
func (p *writingPalette) applyBackdrop(shown bool) {
	p.backdrop = p.def.material != "" && shown
	if !p.backdrop {
		return
	}
	p.canvasBg = s.Transparent
	p.sidebarGrad = &acrylicTransparent
	p.layer, p.card, p.stroke = s.Hex(p.def.layer), s.Hex(p.def.card), s.Hex(p.def.stroke)
}

// isFluentTheme reports whether id is one of the Fluent themes.
func isFluentTheme(id string) bool { return strings.HasPrefix(id, "fluent-") }

// applyFluentTokens sets what Fluent 2 asks of the theme beyond its colors:
// the focus visual in the primary text color rather than the accent
// (Fluent's two-tone focus stroke), and subtle fills that are translucent
// (SubtleFillColorSecondary / Tertiary), so a hover shows on any layer. The
// theme leaves the UI font alone: it stays the user's setting.
func applyFluentTokens(t *ui.Theme, dark bool) {
	t.Focus = t.Text
	if dark {
		t.SurfaceHover = s.Hex("#ffffff0f")
	} else {
		t.SurfaceHover = s.Hex("#0000000a")
	}
}

// fluentPill draws Fluent's selection indicator: a 3 DIP accent pill, 16
// DIPs long, at the start of a selected list item (vertical) or under a
// selected navigation item (horizontal), as NavigationView and ListView do.
func fluentPill(p *ui.Painter, r ui.Rect, accent s.Color, horizontal bool) {
	if horizontal {
		w := min(float32(16), r.W)
		p.Fill(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + r.H - 3, W: w, H: 3}, accent, 1.5)
		return
	}
	h := min(float32(16), r.H-6)
	p.Fill(ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: 3, H: h}, accent, 1.5)
}

// fluentSelectedRow styles a selected row of a Fluent list: a subtle fill,
// rounded by the control corner, with the accent pill.
func fluentSelectedRow(row ui.Element, t *ui.Theme, strong bool) {
	fill := t.SurfaceHover
	if strong {
		if t.Dark {
			fill = s.Hex("#ffffff15")
		} else {
			fill = s.Hex("#00000010")
		}
	}
	accent := t.Accent
	row.Style(s.Background(fill), s.Radius(4))
	if strong {
		row.Draw(func(p *ui.Painter, r ui.Rect) { fluentPill(p, r, accent, false) })
	}
}

// liquidGlass gives an Acrylic surface over the window's material the look
// of Liquid Glass: a rim lit from the top left and the bottom right (a
// conic gradient around the border) and a soft sheen down from its top
// edge, over the translucent fill.
func (p writingPalette) liquidGlass(el ui.Element, radius float32) {
	lit, dim, sheen := float32(.95), float32(.25), float32(.28)
	if p.def.dark {
		lit, dim, sheen = .42, .08, .09
	}
	white := s.Hex("#ffffff")
	el.Style(s.BorderWidth(1), s.BorderColor(p.stroke), ui.BorderGradient(ui.ConicGradient{Angle: 0, Stops: []ui.GradientStop{
		{Color: white.Alpha(dim), At: 0},
		{Color: white.Alpha(dim), At: .05},
		{Color: white.Alpha(lit * .55), At: .375},
		{Color: white.Alpha(dim), At: .55},
		{Color: white.Alpha(dim), At: .7},
		{Color: white.Alpha(lit), At: .875},
		{Color: white.Alpha(dim), At: 1},
	}}))
	el.Draw(func(pp *ui.Painter, r ui.Rect) {
		band := min(r.H, 64)
		pp.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: band}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: white.Alpha(sheen), At: 0}, {Color: white.Alpha(0), At: 1},
		}}, radius)
	})
}
