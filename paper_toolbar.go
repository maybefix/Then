package main

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
)

var (
	paperSpreadIcon  = writingIcon("1.6", `<rect x="2" y="4" width="9" height="16" rx="1.4"/><rect x="13" y="4" width="9" height="16" rx="1.4"/>`)
	paperColumnsIcon = writingIcon("1.6", `<path d="M3 5h7M3 10h7M3 15h7M3 20h5M14 5h7M14 10h7M14 15h7M14 20h5"/>`)
	paperRowsIcon    = writingIcon("1.6", `<path d="M4 3v7M9 3v7M14 3v7M19 3v7M4 14v7M9 14v7M14 14v7M19 14v7"/>`)
	paperWidthIcon   = writingIcon("1.6", `<path d="M2 5v14M22 5v14M5 12h14M8 9l-3 3 3 3M16 9l3 3-3 3"/>`)
	paperWholeIcon   = writingIcon("1.6", `<path d="M7 3H3v4M17 3h4v4M7 21H3v-4M17 21h4v-4"/><rect x="8" y="6" width="8" height="12" rx="1"/>`)
	paperMinusIcon   = writingIcon("1.8", `<path d="M5 12h14"/>`)
)

// Keep the slider mounted while dragging, including when tabs share settings.
func (a *application) paperToolbar(ed *editor.Editor) {
	p := &a.settings.paper
	apply := func() {
		a.applyAllEditorSettings()
		a.state.setSetting("editorPaper", *p)
		a.bumpStatus()
	}
	zoom := bindFieldSynced(&p.Zoom, a.ui.status, apply)
	spread := bindFieldSynced(&p.Spread, a.ui.status, apply)
	two := bindFieldSynced(&p.TwoColumns, a.ui.status, apply)
	set := func(v float64) { zoom.Set(max(10, min(300, math.Floor(v)))); ed.Focus() }
	radius := a.palette.def.radiusBtn
	button := func(tip, label string, icon *ui.SVG, width float32, toggle *ui.Signal[bool], active bool, fn func()) {
		b := panelButton(tip, width, 24, false).Key(tip).Style(buttonRadius(radius), s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.TextColor(s.Palette.TextMuted), styleHoverPressed(s.Background(s.Palette.Text.Alpha(.07)), s.TextColor(s.Palette.Text)))
		if toggle != nil {
			b.Role(ui.RoleCheckBox).Checked(active)
		}
		if active {
			b.Style(s.Background(s.Palette.Accent.Alpha(.11)), s.TextColor(s.Palette.Text), styleHoverPressed(s.Background(s.Palette.Accent.Alpha(.16))))
		}
		b.OnClick(fn).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.NoShrink(true))
			}
			if label != "" {
				ui.Text(label).Style(s.FontSize(12), s.NoShrink(true))
			}
		})
	}
	toggle := func(label string, sig *ui.Signal[bool], icon *ui.SVG) {
		ui.DynamicOn(sig.Get, func(on bool) { button(label, label, icon, 72, sig, on, func() { sig.Set(!on) }) })
	}
	ui.Row().Key("paper toolbar").Style(s.Width(s.Fill), s.Wrap(true), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Padding(4, 8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
			toggle("見開き", spread, paperSpreadIcon)
			ui.DynamicOn(func() bool { _ = a.ui.app.Get(); return a.settings.horizontal }, func(horizontal bool) {
				icon := paperRowsIcon
				if horizontal {
					icon = paperColumnsIcon
				}
				toggle("2段組", two, icon)
			})
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Box().Style(s.Width(1), s.Height(14), s.Background(s.Palette.Border))
			button("用紙幅に合わせる", "", paperWidthIcon, 28, nil, false, func() { set(ed.PaperFitScale(false) * 100 * a.uiScale()) })
			button("用紙全体に合わせる", "", paperWholeIcon, 28, nil, false, func() { set(ed.PaperFitScale(true) * 100 * a.uiScale()) })
		})
		ui.Row().Style(s.Grow(1), s.MinWidth(176), s.Justify(s.End), s.Align(s.Center)).Children(func() {
			button("縮小", "", paperMinusIcon, 24, nil, false, func() { set(zoom.Peek() - 10) })
			// Keep MyGo's keyboard, drag and accessibility behavior. Its track
			// reserves half the native 20 DIP thumb at either end.
			ui.StepSlider(zoom, 10, 300, 1).Label("用紙の表示倍率").Style(s.Width(128), s.MinWidth(64)).Draw(func(p *ui.Painter, r ui.Rect) {
				y := r.Y + r.H/2
				x := r.X + 10 + (r.W-20)*float32((zoom.Peek()-10)/290)
				ink := p.Theme().TextMuted
				if p.Hovered() {
					ink = p.Theme().Text
				}
				p.Fill(ui.Rect{X: r.X + 5, Y: y - 1, W: r.W - 10, H: 2}, p.Theme().Text.Alpha(.22), 1)
				p.Fill(ui.Rect{X: x - 2, Y: y - 6, W: 4, H: 12}, ink, 2)
			})
			button("拡大", "", writingIcons["plus"], 24, nil, false, func() { set(zoom.Peek() + 10) })
			ui.DynamicOn(zoom.Get, func(v float64) {
				button("100%に戻す", fmt.Sprintf("%.0f%%", v), nil, 48, nil, false, func() { set(100) })
			})
		})
	})
}
