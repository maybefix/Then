package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
	"thennative/internal/plugin/writing"
)

// Miniatures illustrate the tools without reading the open manuscript or its history.
func storePreview(id string) {
	dark := ui.Current().Theme().Dark
	ui.Box().Style(s.Width(s.Fill), s.Height(132), s.NoShrink(true), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
		bg, ink := s.Hex("#e2eaff"), s.Hex("#5368c6")
		switch id {
		case writing.SessionID:
			bg, ink = s.Hex("#ddf5e9"), s.Hex("#158159")
		case writing.ForeshadowID:
			bg, ink = s.Hex("#f1e6fc"), s.Hex("#8651b9")
		}
		paper := s.Hex("#ffffff")
		if dark {
			bg = ink.Alpha(.21)
			paper = s.Hex("#282b35")
			switch id {
			case writing.SessionID:
				ink = s.Hex("#64d6a3")
			case writing.ForeshadowID:
				ink = s.Hex("#cc9ffa")
			default:
				ink = s.Hex("#92abff")
			}
		}
		p.Fill(r, bg, 0)
		origin := r.X + r.W/2 - 100
		box := func(x, y, w, h, rad float32, c s.Color) {
			p.Fill(ui.Rect{X: origin + x, Y: r.Y + y, W: w, H: h}, c, rad)
		}
		card := func(x, y, w, h float32) {
			box(x, y+3, w, h, 7, ink.Alpha(.15))
			box(x, y, w, h, 7, paper)
		}
		switch id {
		case writing.SessionID:
			card(5, 25, 190, 82)
			for x := 0; x < 11; x++ {
				for y := 0; y < 7; y++ {
					n := (x*31 + y*17 + x*y*7) % 13
					box(94+float32(x*8), 39+float32(y*8), 6, 6, 1.5, ink.Alpha(.10+.075*float32(n)))
				}
			}
			for i, amount := range []float64{1, .72} {
				var pts [65][2]float32
				for j := range pts {
					a := float64(j) * math.Pi / 32 * amount
					pts[j] = [2]float32{origin + 49 + 26*float32(math.Sin(a)), r.Y + 66 - 26*float32(math.Cos(a))}
				}
				color := ink
				if i == 0 {
					color = ink.Alpha(.14)
				}
				p.StrokePolyline(pts[:], 5, color)
			}
			p.Line(origin+49, r.Y+52, origin+49, r.Y+66, 3, ink)
			p.Line(origin+49, r.Y+66, origin+59, r.Y+71, 3, ink)
		case writing.ForeshadowID:
			box(24, 33, 2, 66, 1, ink.Alpha(.45))
			for i := 0; i < 3; i++ {
				y := float32(16 + i*36)
				box(19, y+8, 12, 12, 6, ink)
				if i < 2 {
					box(22, y+11, 6, 6, 3, paper)
				}
				w := []float32{132, 108, 148}[i]
				card(43, y, w, 28)
				box(54, y+8, 39, 4, 2, ink)
				box(54, y+16, w-36, 3, 1.5, ink.Alpha(.24))
				if i == 2 {
					box(158, y+7, 24, 9, 4.5, ink.Alpha(.3))
				}
			}
		default:
			for i := 0; i < 3; i++ {
				x := float32(4 + 66*i)
				box(x, 18, 32, 5, 2, ink.Alpha(.65))
				for j := 0; j < []int{3, 2, 1}[i]; j++ {
					y := float32(30 + 30*j)
					card(x, y, 59, 24)
					box(x+7, y+6, 16, 4, 2, ink.Alpha(.8))
					box(x+7, y+14, 38, 3, 1.5, ink.Alpha(.3))
				}
			}
		}
	})
}
