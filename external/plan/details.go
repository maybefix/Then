package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
)

func spacer() { ui.Box().Style(s.Grow(1)) }
func link(label string, click func()) {
	ui.ButtonBase().Label(label).Style(s.Height(30), s.Padding(0, 7), s.Radius(5), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Text.Alpha(.06))), s.Align(s.Center)).OnClick(click).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
	})
}
func (p *planner) editor() {
	t := p.draft
	kinds := []string{"執筆工程", "締切", "イベント"}
	kind := kinds[0]
	if t.Mark {
		kind = kinds[1]
	} else if t.Event {
		kind = kinds[2]
	}
	choice := ui.NewSignal(kind)

	name := func() {
		ui.TextInputBase(p.name).Placeholder("予定名").Label("予定名").Key("name").Style(s.Width(0), s.Grow(1), s.Height(32), s.FontSize(14), s.FontWeight(600), s.Padding(0, 8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(5))
		ui.Select(choice, kinds).Label("種類").Style(s.Width(117), s.Height(32), s.FontSize(13)).OnChange(func() {
			t.Mark = choice.Peek() == kinds[1]
			if !t.Event && choice.Peek() == kinds[2] {
				t.NoImpact = true
				t.Half = false
			}
			t.Event = choice.Peek() == kinds[2]
			p.pickEnd = false
			p.bump()
		})
	}
	dates := func() {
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
	}
	goal := func() {
		if t.Event {
			options := []string{"執筆に影響なし", "半日休み", "終日休み"}
			selected := ui.NewSignal(options[0])
			if !t.NoImpact && t.Half {
				selected.Set(options[1])
			} else if !t.NoImpact {
				selected.Set(options[2])
			}

			ui.Select(selected, options).Label("執筆への影響").Style(s.Width(140), s.Height(30), s.FontSize(13)).OnChange(func() { t.NoImpact = selected.Peek() == options[0]; t.Half = selected.Peek() == options[1]; p.bump() })
		} else {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text("目標字数").Style(s.FontSize(12))
				ui.Column().Style(s.Width(87)).Children(func() { field("未設定", p.goal) })
			})
		}
	}
	controls := func() {
		p.moreMenu(t)
		link("キャンセル", func() { p.draft = nil; p.fail("") })
		button("保存", true, p.saveDraft)
	}
	w := ui.Current().Size().Get().Width
	row := func(f func()) { ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(f) }
	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(6, 8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(7)).Children(func() {
		switch {
		case w >= 885:
			row(func() { name(); dates(); goal(); controls() })
		case w >= 535:
			row(func() { name(); controls() })
			row(func() { dates(); spacer(); goal() })
		default:
			row(name)
			row(func() { dates(); spacer(); p.moreMenu(t) })
			row(func() {
				goal()
				spacer()
				link("取消", func() { p.draft = nil; p.fail("") })
				button("保存", true, p.saveDraft)
			})
		}
	})
}
func (p *planner) moreMenu(t *task) {
	open := ui.NewSignal(false)
	anchor := ui.ButtonBase().Label("その他").Style(s.Width(32), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Radius(5), s.Hover(s.Background(s.Palette.Text.Alpha(.07))))
	anchor.OnClick(func() { open.Set(!open.Peek()) }).Children(func() { ui.Text("…").Style(s.FontSize(17)) })
	ui.Popover(anchor, open, func(panel ui.Element) {
		confirm := ui.NewSignal(false)
		panel.Style(s.Width(250), s.Gap(7), s.Padding(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(8)).Children(func() {
			p.impact()
			if !t.Event {
				p.binding(t)
			}
			if p.index >= 0 {
				ui.Dynamic(func() {
					if !confirm.Get() {
						link("予定を削除", func() { confirm.Set(true) })
						return
					}
					actions(func() {
						link("戻る", func() { confirm.Set(false) })
						button("削除を確定", false, func() {
							v := p.copyPlan()
							v.Tasks = slices.Delete(v.Tasks, p.index, p.index+1)
							if p.commit(v) {
								p.draft = nil
							}
						})
					})
				})
			}
		})
	}, ui.Placement{Side: ui.SideTop})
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
