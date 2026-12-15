package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
	"thennative/internal/export"
)

type paperSettings struct {
	Format                                                 string
	Width, Height, Top, Bottom, Inner, Outer, Zoom, Points float64
	Spread, TwoColumns                                     bool
	Gap                                                    float64
}

func defaultPaperSettings() paperSettings {
	return paperSettings{Format: "A5", Width: 148, Height: 210, Top: 18, Bottom: 16, Inner: 20, Outer: 14, Zoom: 100, Points: 10.5, Gap: 8}
}

func (p paperSettings) normalized() paperSettings {
	if _, ok := export.PageDimensions[export.PageSize(p.Format)]; !ok && p.Format != "カスタム" {
		p.Format = "A5"
	}
	limit := func(v, lo, hi float64) float64 { return min(hi, max(lo, v)) }
	p.Width = limit(p.Width, 80, 420)
	p.Height = limit(p.Height, 80, 594)
	p.Zoom = limit(p.Zoom, 10, 300)
	p.Gap = limit(p.Gap, 0, 15)
	p.Points = limit(p.Points, 6, 24)
	p.Top = limit(p.Top, 0, 30)
	p.Bottom = limit(p.Bottom, 0, 30)
	p.Inner = limit(p.Inner, 0, 30)
	p.Outer = limit(p.Outer, 0, 30)
	return p
}

func (p paperSettings) layout(uiZoom float64) editor.Paper {
	p = p.normalized()
	w, h := p.Width, p.Height
	if d, ok := export.PageDimensions[export.PageSize(p.Format)]; ok {
		w, h = d[0], d[1]
	}
	dip := func(mm float64) float32 { return float32(mm * 96 / 25.4) }
	return editor.Paper{Width: dip(w), Height: dip(h), Top: dip(p.Top), Bottom: dip(p.Bottom), Inner: dip(p.Inner), Outer: dip(p.Outer), Scale: float32(p.Zoom / 100 / uiZoom), FontSize: float32(p.Points * 96 / 72), Spread: p.Spread, TwoColumns: p.TwoColumns, Gap: dip(p.Gap)}
}

func (p *paperSettings) controls(apply func()) {
	format := bindField(&p.Format, apply)
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text("用紙").Style(style.Width(88))
		ui.Select(format, []string{"A4", "A5", "B5", "B6", "A6", "カスタム"}).Style(style.Grow(1)).Label("用紙サイズ")
	})
	slider := func(label string, v *float64, lo, hi, step float64, unit string) {
		sig := bindField(v, apply)
		ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(label).Style(style.Width(88))
			ui.StepSlider(sig, lo, hi, step).Style(style.Grow(1), style.MinWidth(0)).Label(label)
			ui.NumberInput(sig, lo, hi, step).Style(style.Width(116)).Label(label + "の値")
			ui.Text(unit).Style(style.Width(26))
		})
	}
	ui.Show(func() bool { return format.Get() == "カスタム" }, func() {
		slider("用紙幅", &p.Width, 80, 420, 1, "mm")
		slider("用紙高さ", &p.Height, 80, 594, 1, "mm")
	})
	slider("表示倍率", &p.Zoom, 10, 300, 1, "%")
	slider("本文サイズ", &p.Points, 6, 24, .5, "pt")
	ui.Checkbox(bindField(&p.Spread, apply), "見開きで表示")
	two := bindField(&p.TwoColumns, apply)
	ui.Checkbox(two, "2段組")
	ui.Show(two.Get, func() { slider("段間", &p.Gap, 0, 15, .5, "mm") })
	ui.Text("余白").Style(style.FontWeight(600))
	slider("天", &p.Top, 0, 30, 1, "mm")
	slider("地", &p.Bottom, 0, 30, 1, "mm")
	slider("ノド", &p.Inner, 0, 30, 1, "mm")
	slider("小口", &p.Outer, 0, 30, 1, "mm")
	ui.Text("A6 は文庫判です。用紙編集では原稿用紙の升目と字詰めは使いません。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}
