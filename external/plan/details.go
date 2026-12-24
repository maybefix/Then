package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func spacer() { ui.Box().Style(s.Grow(1)) }
func link(label string, click func()) {
	ui.ButtonBase().Label(label).Style(s.Height(30), s.Padding(0, 7), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Text.Alpha(.06))), s.Align(s.Center)).OnClick(click).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
	})
}
func (p *planner) details(t *task) {
	kinds := []string{"執筆工程", "締切", "イベント"}
	kind := kinds[0]
	if t.Mark {
		kind = kinds[1]
	} else if t.Event {
		kind = kinds[2]
	}
	choice := ui.NewSignal(kind)

	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.TextInputBase(p.name).Placeholder("予定名").Label("予定名").Key("name").Style(s.Width(0), s.Grow(1), s.Height(32), s.FontSize(14), s.FontWeight(600), s.Padding(0, 8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(5))
		ui.Select(choice, kinds).Label("種類").Style(s.Width(117), s.Height(32), s.FontSize(13)).OnChange(func() {
			t.Mark = choice.Peek() == kinds[1]
			t.Event = choice.Peek() == kinds[2]
			p.pickEnd = false
			p.bump()
		})
	})

	actions(func() {
		for i, v := range []*ui.Signal[string]{p.start, p.end} {
			if i == 1 && t.Mark {
				break
			}
			label := []string{"開始日", "終了日"}[i]
			if i == 1 {
				ui.Text("→").Style(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
			}
			open := ui.NewSignal(false)
			anchor := ui.ButtonBase().Label(label).Style(s.Width(107), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(5), s.Hover(s.BorderColor(s.Palette.Accent)))
			anchor.OnClick(func() { p.pickEnd = i == 1; p.month = v.Peek()[:7] + "-01"; open.Set(true) }).Children(func() { ui.Text(func() string { return v.Get() + "  ▾" }).Style(s.FontSize(12)) })
			ui.Popover(anchor, open, func(panel ui.Element) {
				rev := ui.NewSignal(0)
				panel.Style(s.Width(260), s.Padding(8), s.Background(s.Palette.Surface), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() { ui.Dynamic(func() { rev.Get(); p.calendar(rev) }) })
			})
		}
		spacer()
		if t.Event {
			options := []string{"終日休み", "半日休み"}
			selected := ui.NewSignal(options[0])
			if t.Half {
				selected.Set(options[1])
			}

			ui.Select(selected, options).Label("執筆への影響").Style(s.Width(115), s.Height(30)).OnChange(func() { t.Half = selected.Peek() == options[1]; p.bump() })
		} else {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text("目標字数").Style(s.FontSize(12))
				ui.Column().Style(s.Width(87)).Children(func() { field("未設定", p.goal) })
			})
		}
	})
	if t.Event && (t.Goal > 0 || t.File != "" || t.Done) {
		note("保存すると目標・原稿連携・完了状態を解除します")
	}
	p.impact()
}
func (p *planner) binding(t *task) {
	actions(func() {
		if t.File != "" {
			status := t.File
			if t.Count >= 0 {
				status += fmt.Sprintf("   %d 字", t.Count)
			}
			ui.Text(status).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Shrink(1), s.Ellipsis("…"))
			spacer()
			link("解除", func() { t.File = ""; t.Count = 0; p.bump() })
		} else {
			link("＋ 原稿を連携", func() {
				sel, e := p.h.GetSelection()
				if e != nil || sel == nil || sel.DocumentPath == nil {
					p.fail("先に作品の原稿を開いてください")
					return
				}
				t.File = *sel.DocumentPath
				t.Count = -1
				p.bump()
			})
		}
	})
}
