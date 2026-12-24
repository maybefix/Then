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
	actions(func() {
		heading := "予定の編集"
		if p.index < 0 {
			heading = "新しい予定"
		}
		ui.Text(heading).Style(s.FontSize(17), s.FontWeight(700))
		spacer()
		ui.Select(choice, kinds).Label("種類").Style(s.Width(117), s.Height(32), s.FontSize(13)).OnChange(func() {
			t.Mark = choice.Peek() == kinds[1]
			t.Event = choice.Peek() == kinds[2]
			p.pickEnd = false
			p.bump()
		})
	})
	ui.TextInputBase(p.name).Placeholder("予定名").Label("予定名").Key("name").Style(s.Width(s.Fill), s.Height(42), s.FontSize(18), s.FontWeight(600), s.Padding(0, 10), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6))
	ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		for i, v := range []*ui.Signal[string]{p.start, p.end} {
			if i == 1 && t.Mark {
				break
			}
			label := []string{"開始日", "終了日"}[i]
			if t.Mark {
				label = "締切日"
			}
			ui.Column().Style(s.Width(0), s.Grow(1), s.Gap(5)).Children(func() {
				note(label)
				border := s.Palette.Border
				if (i == 1) == p.pickEnd {
					border = s.Palette.Accent
				}
				ui.TextInputBase(v).Label(label).Key(label).Style(s.Width(s.Fill), s.Height(35), s.FontSize(13), s.Padding(0, 8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(border), s.Radius(6)).OnFocus(func(focus bool) {
					if focus && p.pickEnd != (i == 1) {
						p.pickEnd = i == 1
						if d := v.Peek(); !day(d).IsZero() {
							p.month = d[:7] + "-01"
						}
						p.bump()
					}
				})
			})
		}
	})
	if t.Event {
		options := []string{"終日休み", "半日休み"}
		selected := ui.NewSignal(options[0])
		if t.Half {
			selected.Set(options[1])
		}
		actions(func() {
			ui.Text("執筆への影響").Style(s.FontSize(13))
			spacer()
			ui.Select(selected, options).Label("執筆への影響").Style(s.Width(130), s.Height(32)).OnChange(func() { t.Half = selected.Peek() == options[1]; p.bump() })
		})
		if t.Goal > 0 || t.File != "" || t.Done {
			note("保存すると目標・原稿連携・完了状態を解除します")
		}
		return
	}
	actions(func() {
		ui.Text("目標字数").Style(s.FontSize(13))
		spacer()
		ui.Column().Style(s.Width(130)).Children(func() { field("未設定", p.goal) })
	})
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
