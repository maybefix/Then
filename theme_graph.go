package main

import (
	"math"
	"time"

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

// Only the paper moves. The editor and its IME target keep their final bounds.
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
		since := time.Time(start)
		if since.IsZero() || ui.Current().Now().Sub(since) >= turnDuration {
			return
		}

		ui.Box().Key("graph sheet").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
			t := float32(p.Now().Sub(since)) / float32(turnDuration)
			if t >= 1 || p.ReduceMotion() {
				return
			}
			p.AnimationFrame()
			paintGraphSheet(p, r, a.palette.def, max(0, t))
		})
	})
}

const turnDuration = 660 * time.Millisecond

// The reference sheet starts slightly clockwise. Its upper left corner
// travels farther than the lower one. Ink appears after the sheet lands.
func sheetPose(t float32) (lift, cover float32) {
	u := min(1, max(0, t/.68))
	// A short acceleration followed by a long, soft landing.
	lift = (1 - u) * (1 - u) * (1 - u) * (1 + 3*u)
	v := min(1, max(0, (t-.59)/.41))
	return lift, 1 - v*v*(3-2*v)
}

func paintGraphSheet(p *ui.Painter, r ui.Rect, d themeDefinition, t float32) {
	lift, cover := sheetPose(t)
	paper := s.Hex(d.editorBg)
	p.Fill(r, paper.Alpha(cover), 0)
	if lift < .001 {
		return
	}
	// Rotate about the top left, allowing the raised edge to cross the
	// card border into the margin. Only the surrounding stage clips it.
	dx := min(155, r.W*.165) * lift
	dy := -min(18, r.H*.033) * lift
	angle := min(.034, r.W*.06/max(1, r.H)) * lift
	sin, cos := math.Sincos(float64(angle))
	c, b := float32(cos), float32(sin)
	pose := ui.Matrix{A: c, B: b, C: -b, D: c, X: dx + (1-c)*r.X + b*r.Y, Y: dy - b*r.X + (1-c)*r.Y}
	shadow := s.Hex("#302927").Alpha(.12)
	if d.dark {
		shadow = s.Hex("#000000").Alpha(.48)
	}
	p.Transform(pose, func() {
		p.Shadow(r, 0, -6*lift, 5*lift, 4+30*lift, 0, shadow.Alpha(min(1, lift*14)))
		p.Fill(r, paper, 0)
		p.Border(r, s.Hex(d.border).Alpha((1-lift)*.65*min(1, lift*18)), 1, 0)
	})
}
