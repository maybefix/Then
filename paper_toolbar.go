package main

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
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
	ui.Row().Key("paper toolbar").Style(s.Width(s.Fill), s.Wrap(true), s.Justify(s.SpaceBetween), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Padding(5, 8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Checkbox(spread, "見開き")
			ui.Checkbox(two, "2段組")
		})
		button := func(label, tip string, fn func()) {
			ui.Button(label).Label(tip).Tooltip(tip).Style(s.Height(24), s.PaddingX(6), s.FontSize(12)).OnClick(fn)
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			button("幅", "用紙幅に合わせる", func() { set(ed.PaperFitScale(false) * 100 * a.uiScale()) })
			button("全体", "用紙全体に合わせる", func() { set(ed.PaperFitScale(true) * 100 * a.uiScale()) })
		})
		ui.Row().Style(s.Grow(1), s.MinWidth(180), s.Justify(s.End), s.Align(s.Center), s.Gap(6)).Children(func() {
			button("−", "縮小", func() { set(zoom.Peek() - 10) })
			ui.StepSlider(zoom, 10, 300, 1).Label("用紙の表示倍率").Style(s.Width(132), s.MinWidth(32))
			button("＋", "拡大", func() { set(zoom.Peek() + 10) })
			ui.DynamicOn(zoom.Get, func(v float64) { button(fmt.Sprintf("%.0f%%", v), "100%に戻す", func() { set(100) }) })
		})
	})
}
