package main

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Acrylic themes (Go-only) paint a wallpaper of their own under the
// whole window and frost every surface over it with MyGo's glass material,
// so the wallpaper shows through blurred, as Windows 11's Acrylic and Mica
// backdrops and macOS's Liquid Glass do. The material is drawn by MyGo's
// renderer from what the window itself paints, the same on every platform.

// acrylicTransparent is the sidebar "gradient" of an Acrylic theme: fully
// transparent, so the panels' headers and grounds take the translucent
// layout of the gradient themes and the glass under them shows.
var acrylicTransparent = ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
	{Color: s.Transparent, At: 0}, {Color: s.Transparent, At: 1},
}}

// acrylic reports whether the palette frosts its surfaces.
// It is the fallback for where the OS draws no Acrylic backdrop.
func (p writingPalette) acrylicOn() bool { return p.acrylic != nil && !p.backdrop }

// glassMaterial returns the frosted glass of an Acrylic surface tinted by
// alpha of the theme's tint: bars and panels lightly, the manuscript card
// most, so that body text keeps its contrast over the wallpaper.
func (p writingPalette) glassMaterial(alpha float32) ui.Material {
	sp := p.acrylic
	return glass.Glass{Tint: s.Hex(sp.tint).Alpha(alpha)}
}

// barMaterial and cardMaterial are the two glass weights of the theme.
func (p writingPalette) barMaterial() ui.Material  { return p.glassMaterial(p.acrylic.barTint) }
func (p writingPalette) cardMaterial() ui.Material { return p.glassMaterial(p.acrylic.cardTint) }

// rimColor is the hairline that edges glass cards and bars.
func (p writingPalette) rimColor() s.Color {
	return s.Hex(p.acrylic.rim).Alpha(p.acrylic.rimAlpha)
}

type acrylicBlobKey int

// paintAcrylicWallpaper fills root with the theme's linear base; built as
// root's first children, acrylicBlobs lays the radial blobs over it in
// layers that take no input.
func (a *application) paintAcrylicWallpaper(root ui.Element) {
	if sp := a.palette.acrylic; sp != nil && a.palette.acrylicOn() {
		if g := toLinearGradient(&sp.wallpaper); g != nil {
			root.Style(ui.GradientFill(*g))
		}
	}
}

func (a *application) acrylicBlobs() {
	sp := a.palette.acrylic
	if sp == nil || !a.palette.acrylicOn() {
		return
	}
	for i, b := range sp.blobs {
		glow := s.Hex(b.color).Alpha(b.alpha)
		ui.Box().Key(acrylicBlobKey(i)).Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), ui.GradientFill(ui.RadialGradient{
			Center: ui.Point{X: b.cx, Y: b.cy},
			Stops: []ui.GradientStop{
				{Color: glow, At: 0},
				{Color: glow.Alpha(b.alpha * .45), At: b.radiusFrac * .55},
				{Color: s.Transparent, At: b.radiusFrac},
			},
		})).PassThrough(true)
	}
}
