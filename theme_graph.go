package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (pal writingPalette) stageBackground() s.Color {
	if pal.def.isGraph() {
		return s.Transparent
	}
	return pal.canvasBg
}
func (pal writingPalette) stagePaper() (float32, s.Color) {
	if pal.def.isGraph() {
		return 24, s.Transparent
	}
	return 8, pal.canvasBg
}

func (d themeDefinition) isGraph() bool { return d.id == "graph-light" || d.id == "graph-dark" }

func (pal writingPalette) graphBackdrop() {
	ui.Box().Key("graph backdrop").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) { pal.paintGraph(p, r, 16) })
}

func (pal writingPalette) paintGraph(p *ui.Painter, r ui.Rect, step float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	ink := s.Hex("#777371")
	if pal.def.dark {
		ink = s.Hex("#aaa4a0")
	}
	for x, i := step/2, 0; x < r.W; x, i = x+step, i+1 {
		alpha := float32(.105)
		if i%5 == 0 {
			alpha = .18
		}
		p.Fill(ui.Rect{X: r.X + x, Y: r.Y, W: 1, H: r.H}, ink.Alpha(alpha), 0)
	}
	for y, i := step/2, 0; y < r.H; y, i = y+step, i+1 {
		alpha := float32(.105)
		if i%5 == 0 {
			alpha = .18
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y + y, W: r.W, H: 1}, ink.Alpha(alpha), 0)
	}
	bg := pal.canvasBg
	for _, axis := range []struct{ angle, length float32 }{{0, r.H}, {90, r.W}} {
		fade := min(.4, step*2.4/axis.length)
		p.FillGradient(r, ui.LinearGradient{Angle: axis.angle, Stops: []ui.GradientStop{
			{At: 0, Color: bg}, {At: fade, Color: bg.Alpha(0)}, {At: 1 - fade, Color: bg.Alpha(0)}, {At: 1, Color: bg},
		}}, 0)
	}
}

// Keep the live text and IME target stationary under a sliding blank sheet.
func (a *application) sheetEntrance(summary func() (int, int), start motionTime) {
	initial := true
	type sheet struct {
		page    int
		display editingDisplay
	}
	ui.DynamicOn(func() sheet {
		_ = a.ui.app.Get()
		page, _ := summary()
		return sheet{page, a.settings.display()}
	}, func(sheet) {
		if !initial {
			start = a.motionStart()
		}
		initial = false
		v := start.progress(320)
		if v == nil {
			return
		}
		ui.Box().Key("graph sheet").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
			s.Opacity(func() float32 { return min(1, (1-v.Get())*5) })).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
			f := 1 - v.Get()
			p.Clip(r, 0, func() {
				under, shadow := s.Hex("#faf9f8"), s.Hex("#393332").Alpha(.19)
				if a.palette.def.dark {
					under, shadow = s.Hex(a.palette.def.surface), s.Hex("#000000").Alpha(.5)
				}
				p.Fill(r, under, 0)
				r.X += r.W * .15 * f
				r.Y -= 12 * f
				p.Shadow(r, 0, -3, 6, 20, 0, shadow)
				p.Fill(r, s.Hex(a.palette.def.editorBg), 0)
			})
		})
	})
}
