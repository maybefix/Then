package main

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func galleryButton(text, label string, on bool, fn func()) ui.Element {
	b := ui.ButtonBase().Label(label).Style(
		s.Height(30), s.Padding(0, 10), buttonRadius(8),
		s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	).OnClick(fn)
	if on {
		b.Style(s.Background(s.Palette.Accent.Alpha(.14)))
	}
	b.Children(func() {
		ui.Text(text).Style(s.FontSize(12), s.SingleLine(true)).Role(ui.RoleNone)
	})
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
	w := func() float32 { return min(1080, max(280, size.Get().Width-32)) }
	h := func() float32 { return min(780, max(240, size.Get().Height-44)) }
	rev := ui.NewSignal(uint64(0))
	query := ui.NewSignal(g.query)
	refresh := func() { bumpSig(rev) }
	reset := func() { scroll.ScrollTo(0, 0); refresh() }
	toggle := func() { g.preview = !g.preview; a.bumpModals() }
	currentID := func() string { return a.resolvedThemeID(a.palette.def.dark) }
	choose := func(id string) {
		a.selectGalleryTheme(id)
		refresh()
	}
	revert := func() {
		a.revertGalleryTheme()
		refresh()
	}
	step := func(delta int) {
		list := a.galleryItems(g.group, g.query)
		if len(list) == 0 {
			return
		}
		curLabel := getThemeDefinition(currentID()).label
		i := slices.IndexFunc(list, func(f galleryFamily) bool { return f.name == curLabel })
		if i < 0 {
			i = 0
		} else {
			i = (i + delta + len(list)) % len(list)
		}
		choose(list[i].variant(g.dark))
	}

	open := bindDialogOpen(&a.themePickerOpen, a.finishGallery)
	ui.DialogBase(open, func(back, panel ui.Element) {
		panel.Key("theme picker dialog").Label("テーマを選択").TabStop(false).FocusRing(false).AutoFocus().Style(
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Radius(14), s.Overflow(s.Clip),
		)
		applyThemeShadow(panel, a.palette.def.shadowModal)
		var input *ui.TextInputElement
		panel.OnShortcut(0, ui.KeySpace, func() {
			if input == nil || !input.Focused() {
				toggle()
			}
		})
		panel.OnShortcut(0, ui.KeyEnter, func() {
			if input == nil || !input.Focused() {
				a.closeThemePicker()
			}
		})

		footer := func() {
			ui.Row().Style(
				s.Width(s.Fill), s.NoShrink(true), s.Height(52), s.Align(s.Center),
				s.Padding(0, 14), s.Gap(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
			).Children(func() {
				ui.Dynamic(func() {
					_ = rev.Get()
					d := getThemeDefinition(currentID())
					if g.preview {
						for _, nav := range []struct {
							glyph, label string
							delta        int
						}{{"‹", "前のテーマ", -1}, {"›", "次のテーマ", 1}} {
							d := nav.delta
							ui.ButtonBase().Label(nav.label).Style(
								s.Width(30), s.Height(30), buttonRadius(8),
								s.Align(s.Center), s.Justify(s.Center),
								s.Hover(s.Background(s.Palette.SurfaceHover)),
							).OnClick(func() { step(d) }).Children(func() {
								ui.Text(nav.glyph).Style(s.FontSize(15), s.SingleLine(true)).Role(ui.RoleNone)
							})
						}
					}
					mode := "ライト"
					if d.dark {
						mode = "ダーク"
					}
					if w() > 460 {
						ui.Text(d.label+"  ·  "+mode).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					}
					title := "原稿で比較"
					if g.preview {
						title = "一覧に戻る"
					}
					galleryButton(title, title, false, toggle)
				})
				ui.Box().Style(s.Grow(1))
				ui.Dynamic(func() {
					_ = rev.Get()
					if a.theme != g.initial {
						galleryButton("元に戻す", "元に戻す", false, revert)
					}
				})
				ui.Button("閉じる").Style(
					s.Height(32), s.Padding(0, 16), buttonRadius(8),
					s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
				).OnClick(a.closeThemePicker)
			})
		}

		if g.preview {
			back.Style(s.Background(s.Transparent), s.Justify(s.End), s.Padding(0, 0, 12))
			panel.Style(s.Width(func() float32 { return min(580, w()) }), s.Height(54))
			footer()
			return
		}

		back.Style(s.Background(s.Hex("#111827").Alpha(.32)))
		panel.Style(s.Width(w), s.Height(h))

		// Header
		ui.Row().Style(
			s.Width(s.Fill), s.Height(56), s.NoShrink(true), s.Align(s.Center),
			s.Gap(8), s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
		).Children(func() {
			ui.Dynamic(func() {
				if w() >= 440 {
					ui.Text("テーマを選択").Role(ui.RoleHeading).Style(s.FontSize(16), s.FontWeight(650))
				}
			})
			ui.Box().Style(s.Grow(1))
			input = ui.TextInput(query)
			input.Placeholder("テーマ名・色で検索").Label("テーマを検索").Style(
				s.Width(func() float32 { return min(230, w()*.44) }), s.MinWidth(0), s.Height(30),
			).OnChange(func() { g.query = query.Peek(); reset() })
			ui.Dynamic(func() {
				_ = rev.Get()
				if w() >= 660 {
					for i, label := range galleryModes {
						idx := i
						galleryButton(label, label, g.mode == idx, func() {
							g.mode = idx
							if idx != 0 {
								g.dark = idx == 2
							}
							reset()
						})
					}
				}
			})
			galleryButton("×", "テーマ選択を閉じる", false, a.closeThemePicker).Style(s.Width(30), s.Padding(0))
		})

		// Body
		ui.Dynamic(func() {
			_ = rev.Get()
			wide := w() >= 780
			contentW := w() - 36
			if wide {
				contentW -= 164
			}
			list := a.galleryItems(g.group, g.query)
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				if wide {
					ui.ScrollView().Style(
						s.Width(164), s.Height(s.Fill), s.NoShrink(true),
						s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border),
					).ScrollbarAxes(false, true).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(12, 10), s.Gap(3)).Children(func() {
							for i, group := range galleryGroups {
								idx := i
								if idx == 3 {
									ui.Text("スタイル").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Margin(12, 8, 4, 8))
								}
								b := ui.ButtonBase().Label(group.title).Style(
									s.Height(32), s.Width(s.Fill), buttonRadius(8), s.Padding(0, 10),
									s.Align(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover)),
								)
								if idx == g.group {
									b.Style(s.Background(s.Palette.Accent.Alpha(.12)))
								}
								b.OnClick(func() { g.group = idx; reset() }).Children(func() {
									ui.Text(group.title).Style(s.FontSize(12.5), s.Grow(1)).Role(ui.RoleNone)
									ui.Textf("%d", len(a.galleryItems(idx, ""))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
							}
						})
					})
				}

				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
					ui.Row().Style(
						s.Width(s.Fill), s.Height(44), s.Padding(0, 16),
						s.Align(s.Center), s.Gap(8), s.NoShrink(true),
					).Children(func() {
						if wide {
							ui.Text(galleryGroups[g.group].title).Style(s.FontWeight(650), s.FontSize(13.5))
						} else {
							var labels []string
							for _, x := range galleryGroups {
								labels = append(labels, x.title)
							}
							group := ui.NewSignal(labels[g.group])
							ui.Select(group, labels).Label("分類").Style(s.Width(114), s.Height(30)).OnChange(func() {
								g.group = slices.Index(labels, group.Peek())
								reset()
							})
							if w() < 660 {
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
						ui.Textf("%d種類", len(list)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})

					cols := max(1, min(3, int(contentW/210)))
					cardW := (contentW - 14*float32(cols-1)) / float32(cols)
					cardH := cardW * .56

					ui.ScrollView().Key("theme picker body").Style(
						s.Grow(1), s.MinHeight(0), s.Width(s.Fill),
					).ScrollbarAxes(false, true).TrackScroll(scroll).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(2, 16, 16, 16), s.Gap(16)).Children(func() {
							if len(list) == 0 {
								msg := "条件に合うテーマがありません"
								if g.query == "" && g.group == 1 {
									msg = "☆ でお気に入りに追加できます"
								} else if g.query == "" && g.group == 2 {
									msg = "選んだテーマがここに表示されます"
								}
								ui.Text(msg).Style(s.TextColor(s.Palette.TextMuted))
							}
							curID := currentID()
							for start := 0; start < len(list); start += cols {
								ui.Row().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
									for _, f := range list[start:min(start+cols, len(list))] {
										a.galleryCard(f, curID, cardW, cardH, choose, refresh, toggle)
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

func (a *application) galleryCard(f galleryFamily, curID string, w, h float32, choose func(string), refresh, toggle func()) {
	g := &a.gallery
	id := f.variant(g.dark)
	d := getThemeDefinition(id)
	pal := writingColorsForTheme(id, "")
	label := f.name
	if d.dark {
		label += "（ダーク）"
	}
	selected := id == curID
	hasBoth := f.light != "" && f.dark != ""

	ui.Column().Key(f.name).Style(s.Width(w), s.Gap(5)).Children(func() {
		b := ui.ButtonBase().Key(id).Label(label).Role(ui.RoleRadio).AccessSelected(selected).Style(
			s.Width(s.Fill), s.Height(h), s.Padding(2), buttonRadius(11),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.BorderColor(s.Palette.Accent)),
		)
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
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(8), s.Overflow(s.Clip)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
				paintThemePreview(p, r, pal)
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Box().Style(
				s.Width(8), s.Height(8), s.Radius(4), s.NoShrink(true),
				s.Background(s.Hex(d.accent)), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			)
			ui.Text(f.name).Style(
				s.FontSize(12.5), s.FontWeight(600), s.Grow(1), s.MinWidth(0),
				s.SingleLine(true), s.Ellipsis("…"),
			).Role(ui.RoleNone)
			if hasBoth {
				for i, k := range []string{f.light, f.dark} {
					variantID := k
					glyph := []string{"☀", "☾"}[i]
					btn := galleryButton(glyph, fmt.Sprintf("%sを%sで試す", f.name, galleryModes[i+1]), id == variantID, func() {
						choose(variantID)
					})
					btn.Style(s.Width(24), s.Height(24), s.Padding(0), buttonRadius(6))
				}
			}
			fav := slices.Contains(a.themeFavorites, f.name)
			star := "☆"
			if fav {
				star = "★"
			}
			favBtn := ui.ButtonBase().Label(f.name+"のお気に入り").Style(
				s.Width(24), s.Height(24), buttonRadius(6),
				s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			).OnClick(func() {
				a.toggleFavorite(f.name)
				refresh()
			})
			favBtn.Children(func() {
				col := s.Palette.TextMuted.Alpha(.45)
				if fav {
					col = s.Palette.Accent
				}
				ui.Text(star).Style(s.FontSize(12), s.TextColor(col), s.SingleLine(true)).Role(ui.RoleNone)
			})
		})
	})
}

// paintThemePreview renders a crisp, text-free miniature of the writing screen
// directly from the theme's palette tokens so zero preview PNGs are embedded.
func paintThemePreview(p *ui.Painter, r ui.Rect, pal writingPalette) {
	def := pal.def
	t := pal.theme

	p.Clip(r, 8, func() {
		// 1. Canvas / wallpaper background
		if pal.acrylic != nil {
			if g := toLinearGradient(&pal.acrylic.wallpaper); g != nil {
				p.FillGradient(r, *g, 0)
			} else {
				p.Fill(r, t.Background, 0)
			}
			for _, b := range pal.acrylic.blobs {
				glow := s.Hex(b.color).Alpha(b.alpha)
				p.FillRadialGradient(r, ui.RadialGradient{
					Center: ui.Point{X: b.cx, Y: b.cy},
					Stops: []ui.GradientStop{
						{Color: glow, At: 0},
						{Color: glow.Alpha(b.alpha * .45), At: b.radiusFrac * .55},
						{Color: s.Transparent, At: b.radiusFrac},
					},
				}, 0)
			}
		} else {
			p.Fill(r, pal.canvasBg, 0)
			if def.isGraph() {
				pal.paintGraph(p, r, 6)
			}
		}

		topH := max(float32(15), r.H*0.165)
		crumbH := max(float32(7), r.H*0.075)
		footH := max(float32(12), r.H*0.125)
		crumbY := r.Y + topH
		bodyY := crumbY + crumbH
		footY := r.Y + r.H - footH
		bodyH := max(float32(10), footY-bodyY)
		sideW := r.W * 0.29

		edBg, edText, edAccent := t.Surface, t.Text, t.Accent
		if pal.editor != nil {
			edBg, edText, edAccent = pal.editor.Background, pal.editor.Text, pal.editor.Accent
		}

		// 2. Topbar & tabs
		topRect := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: topH}
		switch {
		case pal.acrylic != nil:
			p.Fill(topRect, s.Hex(pal.acrylic.tint).Alpha(pal.acrylic.barTint), 0)
		case pal.topbarGrad != nil:
			p.FillGradient(topRect, *pal.topbarGrad, 0)
		default:
			p.Fill(topRect, pal.topbarBg, 0)
		}
		if pal.topbarAccentGrad != nil {
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y + topH - 2, W: r.W, H: 2}, *pal.topbarAccentGrad, 0)
		}

		topInk := s.Hex(def.topbarText)
		topMuted := s.Hex(def.topbarTextMuted)
		tabW := r.W * 0.23
		tabH := topH * 0.66
		tabX := r.X + 7
		tabY := r.Y + (topH-tabH)/2
		switch {
		case def.glass:
			tabFill := pal.glassTone("#ededf0", "#323235")
			p.Fill(ui.Rect{X: tabX, Y: tabY, W: tabW, H: tabH}, tabFill, tabH/2)
			p.Fill(ui.Rect{X: tabX + 6, Y: tabY + tabH/2 - 1, W: tabW - 12, H: 2}, topInk.Alpha(.75), 1)
		case pal.defaultFolio || pal.fluent:
			tr := ui.Rect{X: tabX, Y: r.Y + topH - tabH - 1, W: tabW, H: tabH + 2}
			p.FillRadii(tr, [4]float32{4, 4, 0, 0}, pal.canvasBg)
			p.Fill(ui.Rect{X: tabX + 6, Y: tr.Y + tabH/2 - 1, W: tabW - 12, H: 2}, t.Text.Alpha(.75), 1)
		case def.tuiFrame:
			tr := ui.Rect{X: tabX, Y: tabY, W: tabW, H: tabH}
			p.Fill(tr, t.Accent, 0)
			p.Fill(ui.Rect{X: tabX + 5, Y: tr.Y + tabH/2 - 1, W: tabW - 10, H: 2}, t.AccentText.Alpha(.9), 0)
		default:
			tr := ui.Rect{X: tabX, Y: tabY, W: tabW, H: tabH}
			tabFill := edBg
			if pal.acrylic != nil {
				tabFill = s.Hex(pal.acrylic.tint).Alpha(min(1, pal.acrylic.barTint+.22))
			}
			tabR := min(float32(4), max(0, def.radiusControl*0.5))
			if def.squareControls() {
				tabR = 0
			}
			p.Fill(tr, tabFill, tabR)
			p.Fill(ui.Rect{X: tabX + 5, Y: tr.Y + tabH/2 - 1, W: tabW - 10, H: 2}, edText.Alpha(.72), 1)
			p.Fill(ui.Rect{X: tabX + 2, Y: tr.Y + tr.H - 1.5, W: tabW - 4, H: 1.5}, edAccent, 0.75)
		}
		// Inactive tab stub
		p.Fill(ui.Rect{X: tabX + tabW + 8, Y: r.Y + topH/2 - 1, W: tabW * 0.55, H: 2}, topMuted.Alpha(.45), 1)

		// Topbar right controls
		ctrlW := r.W * 0.18
		ctrlH := topH * 0.62
		ctrlX := r.X + r.W - ctrlW - 6
		ctrlY := r.Y + (topH-ctrlH)/2
		if def.glass {
			glassFill := pal.glassTone("#ffffff", "#242426").Alpha(.78)
			glassEdge := pal.glassTone("#d4d4da", "#4a4a4e")
			p.Shadow(ui.Rect{X: ctrlX, Y: ctrlY, W: ctrlW, H: ctrlH}, ctrlH/2, 0, 1, 4, 0, s.Hex("#14141c").Alpha(.08))
			p.Fill(ui.Rect{X: ctrlX, Y: ctrlY, W: ctrlW, H: ctrlH}, glassFill, ctrlH/2)
			p.Border(ui.Rect{X: ctrlX, Y: ctrlY, W: ctrlW, H: ctrlH}, glassEdge, 1, ctrlH/2)
		}
		for i := range 3 {
			dx := ctrlX + ctrlW - float32(i+1)*7.5
			p.Fill(ui.Rect{X: dx, Y: r.Y + topH/2 - 1.5, W: 3, H: 3}, topMuted.Alpha(.6), 1.5)
		}
		if !def.glass && pal.topbarAccentGrad == nil && !pal.defaultFolio && !pal.fluent {
			edge := t.Border
			if pal.acrylic != nil {
				edge = pal.rimColor()
			}
			p.Line(r.X, crumbY, r.X+r.W, crumbY, 1, edge.Alpha(.75))
		}

		// 3. Breadcrumb strip
		if !def.glass && pal.acrylic == nil {
			p.Fill(ui.Rect{X: r.X, Y: crumbY, W: r.W, H: crumbH}, pal.canvasBg, 0)
			p.Line(r.X, bodyY, r.X+r.W, bodyY, 1, t.Border.Alpha(.55))
		}
		p.Fill(ui.Rect{X: r.X + 8, Y: crumbY + crumbH/2 - 0.8, W: r.W * 0.14, H: 1.6}, t.TextMuted.Alpha(.45), 0.8)
		p.Fill(ui.Rect{X: r.X + 12 + r.W*0.14, Y: crumbY + crumbH/2 - 0.8, W: r.W * 0.11, H: 1.6}, t.TextMuted.Alpha(.32), 0.8)

		// 4. Editor surface & left panel
		paintManuscript := func(er ui.Rect, radius float32, fullGlass bool) {
			if !fullGlass && pal.floatingCard && !def.shadowCard.none && pal.acrylic == nil {
				p.Shadow(er, radius, 0, 2, 6, 0, s.Hex(def.shadowCard.color).Alpha(def.shadowCard.alpha))
			}
			switch {
			case pal.acrylic != nil:
				p.Fill(er, s.Hex(pal.acrylic.tint).Alpha(pal.acrylic.cardTint), radius)
				p.Border(er, pal.rimColor(), 1, radius)
			case pal.editorGrad != nil:
				p.FillGradient(er, *pal.editorGrad, radius)
			default:
				p.Fill(er, edBg, radius)
			}
			if pal.editorRadial != nil {
				rad := pal.editorRadial
				glow := s.Hex(rad.color).Alpha(min(1, rad.alpha*1.6))
				p.FillRadialGradient(er, ui.RadialGradient{
					Center: ui.Point{X: rad.cx, Y: rad.cy},
					Stops: []ui.GradientStop{
						{Color: glow, At: 0},
						{Color: s.Transparent, At: rad.radiusFrac},
					},
				}, radius)
			}
			if def.tui {
				p.Border(er, t.Accent, 1, radius)
			} else if !fullGlass && pal.floatingCard && pal.cardBorderWidth > 0 && pal.acrylic == nil {
				p.Border(er, t.Border, 1, radius)
			}

			// Abstract vertical Japanese writing columns (no text)
			docLeft := er.X + 10
			if fullGlass {
				docLeft = r.X + sideW + 14
			}
			docRight := er.X + er.W - 12
			docW := max(float32(20), docRight-docLeft)
			colTop := er.Y + er.H*0.14
			colMaxH := er.H * 0.70

			// Heading column on the right
			headX := docRight - 6
			p.Fill(ui.Rect{X: headX, Y: colTop - 4, W: 3, H: 3}, edAccent, 1.5)
			p.Fill(ui.Rect{X: headX, Y: colTop + 2, W: 3, H: colMaxH * 0.48}, edText.Alpha(.85), 1.5)

			// Body vertical lines moving right-to-left
			lengths := [...]float32{0.76, 0.84, 0.56, 0.78, 0.66, 0.44}
			stepX := min(float32(13), max(float32(7), (docW-16)/float32(len(lengths))))
			for i, frac := range lengths {
				cx := headX - 11 - float32(i)*stepX
				if cx < docLeft+2 {
					break
				}
				lh := colMaxH * frac
				if i == 2 {
					// Subtle selection / caret accent
					p.Fill(ui.Rect{X: cx - 1.5, Y: colTop + lh*0.28, W: 5, H: 12}, edAccent.Alpha(.24), 1.5)
					p.Fill(ui.Rect{X: cx - 1.5, Y: colTop + lh*0.28 + 12, W: 5, H: 1.5}, edAccent, 0.75)
				}
				p.Fill(ui.Rect{X: cx, Y: colTop, W: 2, H: lh}, edText.Alpha(.48), 1)
			}
		}

		paintSidebar := func(pr ui.Rect, radius float32) {
			switch {
			case def.glass:
				sh := s.Hex("#14141c").Alpha(.09)
				fill := s.Hex("#ffffff").Alpha(.84)
				edge := s.Hex("#d4d4da")
				if def.dark {
					sh = s.Hex("#000000").Alpha(.24)
					fill = s.Hex("#242426").Alpha(.82)
					edge = s.Hex("#4a4a4e")
				}
				p.Shadow(pr, radius, 0, 2, 8, 0, sh)
				p.Fill(pr, fill, radius)
				p.Border(pr, edge, 1, radius)
			case pal.acrylic != nil:
				p.Fill(pr, s.Hex(pal.acrylic.tint).Alpha(min(1, pal.acrylic.barTint+.12)), radius)
				p.Border(pr, pal.rimColor(), 1, radius)
			case def.tuiFrame:
				p.Fill(pr, t.Surface, 0)
				p.Border(pr, t.Border, 1, 0)
				p.Fill(ui.Rect{X: pr.X + 6, Y: pr.Y - 1, W: pr.W * 0.42, H: 2}, t.Surface, 0)
				p.Fill(ui.Rect{X: pr.X + 8, Y: pr.Y - 0.8, W: pr.W * 0.34, H: 1.6}, t.TextMuted, 0)
			case pal.floatingCard:
				if pal.sidebarGrad != nil {
					p.FillGradient(pr, *pal.sidebarGrad, radius)
				} else {
					p.Fill(pr, s.Hex(def.sidebarBg), radius)
				}
				p.Border(pr, t.Border.Alpha(.75), 1, radius)
			default:
				p.Fill(pr, s.Hex(def.sidebarBg), 0)
				p.Line(pr.X+pr.W, pr.Y, pr.X+pr.W, pr.Y+pr.H, 1, t.Border)
			}

			// Abstract outline tree rows
			rowGap := max(float32(9), (pr.H-14)/5.4)
			widths := [...]float32{0.62, 0.72, 0.54, 0.66, 0.48}
			for i, wf := range widths {
				ry := pr.Y + 8 + float32(i)*rowGap
				if ry+5 > pr.Y+pr.H-4 {
					break
				}
				bw := max(float32(10), (pr.W-16)*wf)
				if i == 1 {
					rowRect := ui.Rect{X: pr.X + 4, Y: ry - 2, W: pr.W - 8, H: 6.5}
					switch {
					case def.tuiFrame:
						p.Fill(rowRect, t.Accent, 0)
						p.Fill(ui.Rect{X: pr.X + 8, Y: ry, W: bw, H: 2.2}, t.AccentText.Alpha(.9), 0)
					case def.glass:
						p.Fill(rowRect, t.Text.Alpha(.09), 3.25)
						p.Fill(ui.Rect{X: pr.X + 9, Y: ry, W: bw, H: 2.2}, t.Text.Alpha(.8), 1)
					default:
						rowR := min(float32(3), max(0, def.radiusControl*0.4))
						p.Fill(rowRect, t.Accent.Alpha(.16), rowR)
						p.Fill(ui.Rect{X: pr.X + 4, Y: ry - 1, W: 2, H: 4.5}, t.Accent, 1)
						p.Fill(ui.Rect{X: pr.X + 9, Y: ry, W: bw, H: 2.2}, t.Text.Alpha(.82), 1)
					}
				} else {
					indent := float32(0)
					if i == 2 || i == 4 {
						indent = 5
					}
					p.Fill(ui.Rect{X: pr.X + 8 + indent, Y: ry, W: max(float32(8), bw-indent), H: 2}, t.TextMuted.Alpha(.5), 1)
				}
			}
		}

		if def.glass {
			// Glass draws a full-bleed manuscript sheet with the translucent sidebar floating above it.
			paintManuscript(ui.Rect{X: r.X, Y: bodyY, W: r.W, H: bodyH}, 0, true)
			paintSidebar(ui.Rect{X: r.X + 6, Y: bodyY + 2, W: sideW - 2, H: bodyH - 4}, 7)
		} else if pal.floatingCard || def.tui || pal.acrylic != nil {
			pad := float32(4)
			cardR := min(float32(6), max(0, def.radiusCard*0.3))
			if def.tui {
				cardR = min(float32(2), def.radiusCard)
			}
			paintSidebar(ui.Rect{X: r.X + pad, Y: bodyY + pad, W: sideW - pad, H: bodyH - pad*2}, cardR)
			paintManuscript(ui.Rect{X: r.X + sideW + pad, Y: bodyY + pad, W: r.W - sideW - pad*2, H: bodyH - pad*2}, cardR, false)
		} else {
			paintSidebar(ui.Rect{X: r.X, Y: bodyY, W: sideW, H: bodyH}, 0)
			paintManuscript(ui.Rect{X: r.X + sideW, Y: bodyY, W: r.W - sideW, H: bodyH}, 0, false)
		}

		// 5. Footer / statusbar
		footRect := ui.Rect{X: r.X, Y: footY, W: r.W, H: footH}
		switch {
		case def.glass:
			p.Fill(footRect, edBg, 0)
			pillW := r.W * 0.24
			pillH := footH * 0.64
			pillRect := ui.Rect{X: r.X + 6, Y: footY + (footH-pillH)/2, W: pillW, H: pillH}
			fill := pal.glassTone("#ffffff", "#242426").Alpha(.82)
			edge := pal.glassTone("#d4d4da", "#4a4a4e")
			p.Shadow(pillRect, pillH/2, 0, 1, 4, 0, s.Hex("#14141c").Alpha(.08))
			p.Fill(pillRect, fill, pillH/2)
			p.Border(pillRect, edge, 1, pillH/2)
			p.Fill(ui.Rect{X: pillRect.X + 6, Y: pillRect.Y + pillH/2 - 1, W: pillW - 12, H: 2}, t.Text.Alpha(.65), 1)
			p.Fill(ui.Rect{X: r.X + r.W - r.W*0.18 - 6, Y: footY + footH/2 - 1, W: r.W * 0.18, H: 2}, t.TextMuted.Alpha(.48), 1)
		case pal.statusLine != nil:
			st := pal.statusLine
			p.Fill(footRect, st.Background, 0)
			chipW := r.W * 0.16
			if pal.defaultFolio {
				chip := ui.Rect{X: r.X + 6, Y: footY + 2.5, W: r.W * 0.14, H: footH - 5}
				p.Fill(chip, st.SurfaceHover, 2)
				p.Fill(ui.Rect{X: chip.X + 3, Y: footY + footH/2 - 1, W: chip.W - 6, H: 2}, st.Text.Alpha(.75), 1)
				p.Fill(ui.Rect{X: r.X + r.W - r.W*0.18 - 6, Y: footY + footH/2 - 1, W: r.W * 0.18, H: 2}, st.TextMuted.Alpha(.7), 1)
				return
			}
			p.Fill(ui.Rect{X: r.X + 4, Y: footY + 2, W: chipW, H: footH - 4}, st.Accent, 0)
			p.Fill(ui.Rect{X: r.X + 7, Y: footY + footH/2 - 1, W: chipW - 6, H: 2}, st.AccentText.Alpha(.9), 0)
			p.Fill(ui.Rect{X: r.X + r.W - r.W*0.2 - 6, Y: footY + footH/2 - 1, W: r.W * 0.2, H: 2}, st.Text.Alpha(.85), 0)
		case pal.acrylic != nil:
			p.Fill(footRect, s.Hex(pal.acrylic.tint).Alpha(pal.acrylic.barTint), 0)
			p.Line(r.X, footY, r.X+r.W, footY, 1, pal.rimColor())
			p.Fill(ui.Rect{X: r.X + 6, Y: footY + footH/2 - 1.5, W: r.W * 0.14, H: 3}, t.Text.Alpha(.5), 1.5)
			p.Fill(ui.Rect{X: r.X + r.W - r.W*0.18 - 6, Y: footY + footH/2 - 1, W: r.W * 0.18, H: 2}, t.TextMuted.Alpha(.55), 1)
		default:
			p.Fill(footRect, pal.status, 0)
			p.Line(r.X, footY, r.X+r.W, footY, 1, t.Border.Alpha(.75))
			p.Fill(ui.Rect{X: r.X + 6, Y: footY + 2.5, W: r.W * 0.14, H: footH - 5}, t.Surface, 2)
			p.Fill(ui.Rect{X: r.X + 9, Y: footY + footH/2 - 1, W: r.W*0.14 - 6, H: 2}, t.Text.Alpha(.65), 1)
			p.Fill(ui.Rect{X: r.X + r.W - r.W*0.18 - 6, Y: footY + footH/2 - 1, W: r.W * 0.18, H: 2}, t.TextMuted.Alpha(.5), 1)
		}
	})
}
