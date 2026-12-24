package main

import (
	"encoding/json"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	plugin "thennative/pluginsdk"
)

type base struct {
	h       plugin.Host
	rev     *ui.Signal[int]
	problem string
	ready   bool
}

func (b *base) bump() { b.rev.Set(b.rev.Peek() + 1) }
func (b *base) load(ws plugin.WorkspaceSnapshot, data any) {
	b.ready = false
	b.problem = ""
	defer b.bump()
	if !ws.HasProject {
		b.problem = "作品を開いてください。"
		return
	}
	v, e := b.h.StorageGet("records.v1")
	if e == nil && v != nil {
		var raw []byte
		raw, e = json.Marshal(v)
		if e == nil {
			e = json.Unmarshal(raw, data)
		}
	}
	if e != nil {
		b.problem = fmt.Sprint("読み込みに失敗しました。", e)
		return
	}
	b.ready = true
}
func (b *base) save(data any) bool {
	if !b.ready {
		return false
	}
	defer b.bump()
	if err := b.h.StorageSet("records.v1", data); err != nil {
		b.problem = "保存できませんでした。" + err.Error()
		return false
	}
	b.problem = ""
	return true
}
func (b *base) panel(content func()) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).ScrollbarAxes(false, true).Children(func() {
		ui.Dynamic(func() {
			b.rev.Get()
			ui.Column().Style(s.Padding(12), s.Gap(10), s.Width(s.Fill)).Children(func() {
				if b.problem != "" {
					note(b.problem)
				}
				if b.ready {
					content()
				}
			})
		})
	})
}
func note(t string) {
	ui.Text(t).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
}
func title(t string) { ui.Text(t).Style(s.FontWeight(700), s.FontSize(14), s.Width(s.Fill)) }
func actions(f func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(f)
}
func button(t string, primary bool, f func()) {
	ink, bg := s.Palette.Text, s.Palette.Surface
	if primary {
		ink, bg = s.Palette.AccentText, s.Palette.Accent
	}
	ui.ButtonBase().Role(ui.RoleButton).Label(t).Style(s.Height(30), s.Padding(0, 10), s.Radius(6), s.Background(bg), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.BorderColor(s.Palette.Accent)), s.Align(s.Center)).OnClick(f).Children(func() {
		ui.Text(t).Style(s.FontSize(12), s.TextColor(ink)).Role(ui.RoleNone)
	})
}
func field(label string, v *ui.Signal[string]) {
	ui.TextInputBase(v).Placeholder(label).Key(label).Label(label).Style(s.Width(s.Fill), s.Height(32), s.Padding(0, 8), s.FontSize(13), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(5))
}
func dateInput(label string, v *ui.Signal[string]) {
	actions(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Column().Style(s.Grow(1), s.MinWidth(98)).Children(func() { field(label, v) })
		for _, step := range []int{-1, 1} {
			button(fmt.Sprintf("%+d日", step), false, func() {
				if !day(v.Peek()).IsZero() {
					v.Set(shift(v.Peek(), step))
				}
			})
		}
	})
}
