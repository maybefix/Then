package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
)

func galleryButton(text, label string, on bool, fn func()) ui.Element {
	b := ui.ButtonBase().Label(label).Style(s.Height(30), s.Padding(0, 9), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(fn)
	if on {
		b.Style(s.Background(s.Palette.Accent.Alpha(.13)))
	}
	b.Children(func() { ui.Text(text).Style(s.FontSize(12), s.SingleLine(true)).Role(ui.RoleNone) })
	return b
}

func (a *application) themePickerView() {
	if !a.themePickerOpen {
		return
	}
	g := &a.gallery
	if a.themePickerScroll == nil {
		a.themePickerScroll = ui.NewScrollState()
	}
	scroll := a.themePickerScroll
	size := ui.Current().Size()
	w := func() float32 { return min(1150, max(280, size.Get().Width-32)) }
	h := func() float32 { return min(810, max(240, size.Get().Height-44)) }
	rev := ui.NewSignal(uint64(0))
	query := ui.NewSignal(g.query)
	refresh := func() { bumpSig(rev) }
	reset := func() { scroll.ScrollTo(0, 0); refresh() }
	toggle := func() { g.preview = !g.preview; a.bumpModals() }
	selectID := func(id string) {
		g.selected = id
		g.dark = getThemeDefinition(id).dark
		if g.mode != 0 {
			g.mode = 1
			if g.dark {
				g.mode = 2
			}
		}
		a.bumpApp()
		refresh()
	}
	step := func(delta int) {
		list := a.galleryItems(g.group, g.query)
		if len(list) == 0 {
			return
		}
		i := slices.IndexFunc(list, func(f galleryFamily) bool { return f.name == getThemeDefinition(g.selected).label })
		if i < 0 {
			i = 0
		} else {
			i = (i + delta + len(list)) % len(list)
		}
		selectID(list[i].variant(g.dark))
	}
	open := bindDialogOpen(&a.themePickerOpen, a.finishGallery)
	ui.DialogBase(open, func(back, panel ui.Element) {
		panel.Key("theme picker dialog").Label("テーマを選択").TabStop(false).FocusRing(false).AutoFocus().Style(s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(16), s.Overflow(s.Clip))
		applyThemeShadow(panel, a.palette.def.shadowModal)
		var input *ui.TextInputElement
		panel.OnShortcut(0, ui.KeySpace, func() {
			if input == nil || !input.Focused() {
				toggle()
			}
		})
		panel.OnShortcut(0, ui.KeyEnter, func() {
			if input == nil || !input.Focused() {
				a.applyGallery()
			}
		})
		footer := func() {
			ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Height(56), s.Align(s.Center), s.Padding(0, 12), s.Gap(6), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Dynamic(func() {
					_ = rev.Get()
					d := getThemeDefinition(g.selected)
					if g.preview {
						galleryButton("‹", "前のテーマ", false, func() { step(-1) })
						galleryButton("›", "次のテーマ", false, func() { step(1) })
					}
					mode := "ライト"
					if d.dark {
						mode = "ダーク"
					}
					if w() > 490 {
						ui.Text(d.label+"  ·  "+mode).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					}
					title := "原稿で比較"
					if g.preview {
						title = "一覧に戻る"
					}
					galleryButton(title, title, false, toggle)
				})
				ui.Box().Style(s.Grow(1))
				galleryButton("キャンセル", "キャンセル", false, a.closeThemePicker)
				ui.Button("適用").Style(s.Height(32), s.Padding(0, 18), s.Radius(9), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)).OnClick(a.applyGallery)
			})
		}
		if g.preview {
			back.Style(s.Background(s.Transparent), s.Justify(s.End), s.Padding(0, 0, 12))
			panel.Style(s.Width(func() float32 { return min(610, w()) }), s.Height(58))
			footer()
			return
		}
		back.Style(s.Background(s.Hex("#111827").Alpha(.36)))
		panel.Style(s.Width(w), s.Height(h))
		ui.Row().Style(s.Width(s.Fill), s.Height(62), s.NoShrink(true), s.Align(s.Center), s.Gap(10), s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Dynamic(func() {
				if w() >= 440 {
					ui.Text("テーマを選択").Role(ui.RoleHeading).Style(s.FontSize(17), s.FontWeight(650))
				}
			})
			ui.Box().Style(s.Grow(1))
			input = ui.TextInput(query)
			input.Placeholder("テーマ名・色で検索").Label("テーマを検索").Style(s.Width(func() float32 { return min(248, w()*.45) }), s.MinWidth(0), s.Height(32)).OnChange(func() { g.query = query.Peek(); reset() })
			ui.Dynamic(func() {
				_ = rev.Get()
				if w() >= 690 {
					for i, label := range galleryModes {
						galleryButton(label, label, g.mode == i, func() {
							g.mode = i
							if i != 0 {
								g.dark = i == 2
							}
							reset()
						})
					}
				}
			})
			galleryButton("×", "テーマ選択を閉じる", false, a.closeThemePicker)
		})
		ui.Dynamic(func() {
			_ = rev.Get()
			wide := w() >= 810
			contentW := w() - 38
			if wide {
				contentW -= 174
			}
			list := a.galleryItems(g.group, g.query)
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				if wide {
					ui.ScrollView().Style(s.Width(174), s.Height(s.Fill), s.NoShrink(true), s.Background(s.Palette.Surface)).ScrollbarAxes(false, true).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(14, 10), s.Gap(4)).Children(func() {
							for i, group := range galleryGroups {
								if i == 3 {
									ui.Text("スタイル").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Margin(14, 8, 4, 8))
								}
								b := ui.ButtonBase().Label(group.title).Style(s.Height(34), s.Width(s.Fill), s.Radius(9), s.Padding(0, 10), s.Align(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover)))
								if i == g.group {
									b.Style(s.Background(s.Palette.Accent.Alpha(.12)))
								}
								b.OnClick(func() { g.group = i; reset() }).Children(func() {
									ui.Text(group.title).Style(s.FontSize(13), s.Grow(1)).Role(ui.RoleNone)
									ui.Textf("%d", len(a.galleryItems(i, ""))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
							}
						})
					})
				}
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(52), s.Padding(0, 14), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
						if wide {
							ui.Text(galleryGroups[g.group].title).Style(s.FontWeight(650), s.FontSize(14))
						} else {
							var labels []string
							for _, x := range galleryGroups {
								labels = append(labels, x.title)
							}
							group := ui.NewSignal(labels[g.group])
							ui.Select(group, labels).Label("分類").Style(s.Width(114), s.Height(30)).OnChange(func() { g.group = slices.Index(labels, group.Peek()); reset() })
							if w() < 690 {
								mode := ui.NewSignal(galleryModes[g.mode])
								ui.Select(mode, galleryModes).Label("明るさ").Style(s.Width(86), s.Height(30)).OnChange(func() {
									g.mode = slices.Index(galleryModes, mode.Peek())
									if g.mode != 0 {
										g.dark = g.mode == 2
									}
									reset()
								})
							}
						}
						if w() > 460 {
							ui.Textf("%d種類", len(list)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						}
						ui.Box().Style(s.Grow(1))
						if w() >= 410 {
							galleryButton("一覧", "一覧", !g.large, func() { g.large = false; reset() })
							galleryButton("大きく表示", "大きく表示", g.large, func() { g.large = true; reset() })
						}
					})
					cols := max(1, min(4, int(contentW/204)))
					if g.large {
						cols = max(1, min(2, int(contentW/330)))
					}
					cardW := (contentW - 14*float32(cols-1)) / float32(cols)
					cardH := cardW * .52
					if g.large {
						cardH = cardW * .60
					}
					ui.ScrollView().Key("theme picker body").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).ScrollbarAxes(false, true).TrackScroll(scroll).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(4, 16, 16, 16), s.Gap(14)).Children(func() {
							if len(list) == 0 {
								msg := "条件に合うテーマがありません"
								if g.query == "" && g.group == 1 {
									msg = "☆ でお気に入りに追加できます"
								} else if g.query == "" && g.group == 2 {
									msg = "適用したテーマがここに表示されます"
								}
								ui.Text(msg).Style(s.TextColor(s.Palette.TextMuted))
							}
							for start := 0; start < len(list); start += cols {
								ui.Row().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
									for _, f := range list[start:min(start+cols, len(list))] {
										a.galleryCard(f, cardW, cardH, selectID, refresh, toggle)
									}
								})
							}
						})
					})
				})
			})
		})
		footer()
	})
}

func (a *application) galleryCard(f galleryFamily, w, h float32, choose func(string), refresh, toggle func()) {
	g := &a.gallery
	id := f.variant(g.dark)
	d := getThemeDefinition(id)
	label := f.name
	if d.dark {
		label += "（ダーク）"
	}
	selected := id == g.selected
	large := g.large
	ui.Column().Key(f.name).Style(s.Width(w), s.Gap(4)).Children(func() {
		b := ui.ButtonBase().Key(id).Label(label).Role(ui.RoleRadio).AccessSelected(selected).Style(s.Width(s.Fill), s.Height(h), s.Padding(2), s.Radius(11), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.BorderColor(s.Palette.Accent)))
		if selected {
			b.Style(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
		}
		b.OnClick(func() {
			if selected {
				toggle()
			} else {
				choose(id)
			}
		}).Children(func() {
			key := id
			if large {
				key += "-full"
			}
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(8), s.Overflow(s.Clip)).PassThrough(true).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
					p.ImageRegion(g.image(key), ui.Rect{}, r)
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex(d.accent)), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
			ui.Text(f.name).Style(s.FontSize(12), s.FontWeight(600), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
			for i, k := range []string{f.light, f.dark} {
				if k != "" {
					galleryButton([]string{"☀", "☾"}[i], fmt.Sprintf("%sを%sで試す", f.name, galleryModes[i+1]), id == k, func() { choose(k) }).Style(s.Width(26), s.Height(25), s.Padding(0))
				}
			}
			star := "☆"
			if slices.Contains(a.themeFavorites, f.name) {
				star = "★"
			}
			galleryButton(star, f.name+"のお気に入り", false, func() { a.toggleFavorite(f.name); refresh() }).Style(s.Width(26), s.Height(25), s.Padding(0))
		})
	})
}
