package writing

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	plus   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2" stroke-linecap="round"><path d="M5 12H19M12 5V19"/></svg>`))
	down   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2" stroke-linecap="round"><path d="M6 9L12 15L18 9"/></svg>`))
	right  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="2" stroke-linecap="round"><path d="M9 6L15 12L9 18"/></svg>`))
	pencil = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="1.8" stroke-linejoin="round"><path d="M4 16L16 4L20 8L8 20L3 21ZM13 7L17 11"/></svg>`))
)

func tiny(label string, icon *ui.SVG, fn func()) {
	ui.ButtonBase().Role(ui.RoleButton).Label(label).Tooltip(label).Style(s.Width(26), s.Height(26), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(fn).Children(func() {
		ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
	})
}
func matches(status, filter string) bool {
	return filter == "すべて" || filter == status || filter == "未回収" && status == "一部回収"
}
func (p *Foreshadow) tabs() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
		for _, f := range []string{"すべて", "未回収", "回収済"} {
			n := 0
			for _, t := range p.items {
				if matches(t.Status, f) {
					n++
				}
			}
			ink := s.Palette.TextMuted
			selected := p.filter == f
			if selected {
				ink = s.Palette.Accent
			}
			b := ui.ButtonBase().Key(f).Role(ui.RoleButton).Label(f).Style(s.Grow(1), s.MinWidth(0), s.Height(32), s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(func() { p.filter = f; p.bump() })
			if selected {
				b.Draw(func(c *ui.Painter, r ui.Rect) { c.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, ink, 1) })
			}
			b.Children(func() {
				ui.Text(f).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(ink)).Role(ui.RoleNone)
				ui.Text(fmt.Sprint(n)).Style(s.FontSize(11), s.TextColor(ink)).Role(ui.RoleNone)
			})
		}
		tiny("伏線を新規作成", plus, func() { p.edit(thread{Status: "未配置"}) })
	})
}
func statusPill(status string) {
	ink := s.Palette.Accent
	if status == "取り下げ" || status == "未配置" {
		ink = s.Palette.TextMuted
	}
	if status == "回収済" {
		if ui.Current().Theme().Dark {
			ink = s.Hex("#74d7bd")
		} else {
			ink = s.Hex("#16715d")
		}
	}
	ui.Box().Style(s.Padding(3, 7), s.Radius(10), s.Background(ink.Alpha(.11)), s.NoShrink(true)).Children(func() {
		ui.Text(status).Style(s.FontSize(11), s.TextColor(ink), s.FontWeight(600)).Role(ui.RoleNone)
	})
}
func (p *Foreshadow) timeline(l link, first, last bool) {
	ink := s.Palette.Accent
	ui.ButtonBase().Key(l.Anchor).Role(ui.RoleButton).Label(l.Kind+"へ移動").Tooltip(l.Path+" を開く").Style(s.Width(s.Fill), s.Padding(7, 6, 8, 26), s.Radius(5), s.Hover(s.Background(s.Palette.SurfaceHover))).Draw(func(c *ui.Painter, r ui.Rect) {
		x, y := r.X+10, r.Y+14
		if !first {
			c.Line(x, r.Y, x, y-4, 1.4, s.Palette.Border)
		}
		if !last {
			c.Line(x, y+4, x, r.Y+r.H, 1.4, s.Palette.Border)
		}
		c.Fill(ui.Rect{X: x - 4, Y: y - 4, W: 8, H: 8}, ink, 4)
		if l.Kind != "回収" {
			c.Fill(ui.Rect{X: x - 2.5, Y: y - 2.5, W: 5, H: 5}, s.Palette.Surface, 3)
		}
	}).OnClick(func() {
		a, e := p.h.RevealAnchor(l.Anchor)
		p.problem = ""
		if e != nil || a == nil {
			p.problem = "参照先が見つかりません。登録時の引用を表示しています。"
		}
		p.bump()
	}).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(l.Kind).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(ink))
				ui.Text(strings.ReplaceAll(l.Path, "/", "  ›  ")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			})
			ui.Text(l.Quote).Style(s.FontSize(13), s.LineHeight(1.55), s.Width(s.Fill), s.MaxLines(3), s.Ellipsis("…"))
		})
	})
}
func (p *Foreshadow) thread(t thread) {
	open := p.selection == nil && p.expanded == t.ID
	icon := right
	if open {
		icon = down
	}
	label := t.Name
	if p.selection != nil {
		label = "ここに" + p.kind + "を登録"
	}
	ui.Column().Key(t.ID).Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), s.Radius(8), s.Padding(5)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.ButtonBase().Role(ui.RoleButton).Label(label).Expanded(open).Style(s.Grow(1), s.MinWidth(0), s.Padding(7, 5), s.Align(s.Center), s.Gap(6), s.Radius(5), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(func() {
				if p.selection != nil {
					p.commit(t)
					return
				}
				p.expanded = t.ID
				if open {
					p.expanded = ""
				}
				p.bump()
			}).Children(func() {
				ui.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				ui.Text(t.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(650), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
				statusPill(t.Status)
			})
			if open {
				tiny("伏線を編集", pencil, func() { p.edit(t) })
			}
		})
		if !open {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 4, 3)).Children(func() {
			if t.Memo != "" {
				ui.Text(t.Memo).Style(s.Padding(3, 7, 7), s.Width(s.Fill), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.LineHeight(1.5))
			}
			for i, l := range t.Links {
				p.timeline(l, i == 0, i == len(t.Links)-1)
			}
			if len(t.Links) == 0 {
				note("本文を選び、右クリックで「既存の伏線に追加」を選んでください。")
			}
		})
	})
}
func (p *Foreshadow) render() {
	p.panel(func() {
		if p.selection != nil {
			ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(6), s.Background(s.Palette.Accent.Alpha(.07)), s.Gap(5)).Children(func() {
				note(p.kind + "  /  " + *p.selection.DocumentPath)
				ui.Text(p.selection.Text).Style(s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.55), s.MaxLines(4), s.Ellipsis("…"))
			})
		}
		if t := p.draft; t != nil {
			title("伏線の名前")
			ui.TextInputBase(p.name).Placeholder("例　止まった懐中時計").OnSubmit(func() { p.commit(*t) }).Key("name").Label("名前").Style(s.Width(s.Fill), s.Height(34), s.Padding(0, 9), s.FontSize(13), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(5)).AutoFocus()
			ui.TextArea(p.memo).Placeholder("回収予定・メモ（任意）").Label("メモ").Style(s.Width(s.Fill), s.Height(76), s.Padding(9), s.FontSize(13), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(5))
			if p.selection == nil {
				ui.Select(p.status, states).Label("状態").Style(s.Width(s.Fill))
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Justify(s.End)).Children(func() {
				button("キャンセル", false, p.reset)
				button("保存", true, func() { p.commit(*t) })
			})
			if t.ID != "" {
				for i, item := range p.items {
					if item.ID == t.ID {
						actions(func() {
							if p.confirm == t.ID {
								button("削除する", true, func() { p.remove(i) })
								button("戻る", false, func() { p.confirm = ""; p.bump() })
							} else {
								button("伏線を削除", false, func() { p.remove(i) })
							}
						})
					}
				}
			}
			return
		}
		if p.selection != nil {
			actions(func() {
				ui.Text("対象の伏線を選択").Style(s.FontSize(13), s.FontWeight(650), s.Grow(1))
				button("キャンセル", false, p.reset)
			})
		} else {
			p.tabs()
		}
		shown := 0
		for _, t := range p.items {
			if matches(t.Status, p.filter) {
				shown++
				p.thread(t)
			}
		}
		if shown == 0 {
			if len(p.items) == 0 {
				title("最初の伏線を登録")
				note("本文を選択して右クリックし、「新しい伏線を登録」を選びます。執筆前の構想は右上の＋から追加できます。")
			} else {
				note("該当する伏線はありません。")
			}
		}
	})
}
