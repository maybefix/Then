package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/properties"
)

type manuscriptSearch struct {
	focus, showReplace bool
	query, replacement string
	tab                *manuscriptTab
	snapshot           ui.TextSnapshot
	searched           string
	options            document.SearchOptions
	results            document.Search
	activeIndex        int
	rev                *ui.Signal[uint64]
}

func (s *manuscriptSearch) ensureRev() *ui.Signal[uint64] {
	if s.rev == nil {
		s.rev = ui.NewSignal(uint64(0))
	}
	return s.rev
}

func (s *manuscriptSearch) bump() {
	bumpSig(s.rev)
}

func (a *application) openQuickFind() {
	tab := a.currentEditingTab()
	if tab == nil || a.navigationDisabled() || a.activeComposing() {
		return
	}
	selection := tab.editor.Selection().Range
	if selection.Start != selection.End {
		if text, _ := tab.editor.TextForRange(selection); !strings.ContainsRune(text, '\n') {
			a.quickFind.query = text
		}
	}
	a.quickFind.activeIndex = 0
	a.continuous.quickFind.activeIndex = 0
	a.quickFindOpen, a.quickFind.focus = true, true
	a.quickFind.bump()
	a.bumpModals()
}

func (a *application) closeQuickFind() {
	a.quickFindOpen, a.quickFind.focus = false, false
	a.bumpModals()
	a.focusManuscript()
}

func (s *manuscriptSearch) update(tab *manuscriptTab, options document.SearchOptions, limit int) {
	text := tab.editor.CommittedText()
	query := document.Normalize(s.query)
	if s.searched != query {
		s.activeIndex = 0
	}
	if s.tab != tab || s.searched != query || s.snapshot != text || s.options != options {
		s.tab, s.searched, s.snapshot, s.options = tab, query, text, options
		s.results = document.Search{}
		if query != "" {
			s.results = document.FindMatches(text.String(), query, options, limit)
		}
		s.activeIndex = min(s.activeIndex, max(0, len(s.results.Matches)-1))
	}
}

func (s *manuscriptSearch) position() (index int, selected bool) {
	if s.tab == nil || s.tab.editor.Composing() {
		return 0, false
	}
	a, b := document.RuneRange(s.snapshot, s.tab.editor.Selection().Range)
	matches := s.results.Matches
	i := sort.Search(len(matches), func(i int) bool { return matches[i].Start >= a })
	return i, i < len(matches) && matches[i] == (document.Match{Start: a, End: b})
}

func (s *manuscriptSearch) move(tab *manuscriptTab, delta int, quick bool) {
	matches := s.results.Matches
	n := len(matches)
	if n == 0 || tab != s.tab || tab.editor.Text() != s.snapshot {
		return
	}
	i := s.activeIndex + delta
	if quick {
		s.activeIndex = (i + n) % n
	} else {
		current, selected := s.position()
		i = current
		if selected || delta < 0 {
			i += delta
		}
	}
	tab.editor.SelectMatch(matches[(i+n)%n])
}

func (a *application) replaceFind(tab *manuscriptTab, s *manuscriptSearch, all bool) {
	matches := s.results.Matches
	if len(matches) == 0 || tab != a.currentEditingTab() || tab != s.tab || tab.editor.Text() != s.snapshot || a.navigationDisabled() || tab.editor.Composing() {
		return
	}
	if all {
		value, count := s.results.ReplaceAll(s.replacement)
		if count > 0 {
			tab.editor.ReplaceSearchBody(value)
			s.activeIndex = 0
			a.status = fmt.Sprintf("%d件を置換しました", count)
		} else {
			a.status = "置換できる一致がありません"
		}
		a.bumpStatus()
	} else {
		tab.editor.ReplaceSearchMatch(matches[s.activeIndex], s.replacement)
		s.activeIndex = min(s.activeIndex, max(0, len(matches)-2))
	}
	s.bump()
	a.bumpModals()
	tab.editor.Focus()
}

func (s *manuscriptSearch) field(placeholder string, disabled bool, onChange ...func()) *ui.TextInputElement {
	rev := s.ensureRev()
	input := ui.TextInputBase(bindFieldSynced(&s.query, rev, onChange...)).Placeholder(placeholder)
	input.Label("検索語").Style(style.Grow(1), style.MinWidth(0)).Disabled(disabled).FocusRing(false)
	if s.focus && !disabled {
		s.focus = false
		input.AutoFocus()
		input.SetTextSelection(0, utf8.RuneCountInString(s.query))
	}
	first := true
	ui.Watch(rev.Get, func(_, _ uint64) {
		if first {
			first = false
			return
		}
		if s.focus && !disabled {
			s.focus = false
			input.Focus()
			input.SetTextSelection(0, utf8.RuneCountInString(s.query))
		}
	})
	return input
}

func findButton(symbol, label string, width, height, fontSize float32, disabled, popover, active bool) ui.Element {
	colors := panelTheme()
	attrs := []style.Attr{style.NoShrink(true)}
	if width > 0 {
		attrs = append(attrs, style.Width(width))
	}
	if height > 0 {
		attrs = append(attrs, style.Height(height))
	}
	ink := style.Palette.TextMuted
	if popover {
		attrs = append(attrs, style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 0, 1))
		ink = colors.secondary
	}
	if disabled {
		ink = ink.Alpha(.34)
		attrs = append(attrs, style.TextColor(ink))
	} else if active {
		ink = style.Palette.Text
		attrs = append(attrs, style.Background(colors.strong), style.TextColor(ink))
	} else {
		attrs = append(attrs, style.TextColor(ink), styleHoverPressed(style.Background(colors.strong), style.TextColor(style.Palette.Text)))
	}
	button := ui.ButtonBase().Role(ui.RoleButton).Label(label).Tooltip(label).
		Style(attrs...).FocusRingOffset(-2).Disabled(disabled)
	if !popover {
		button.KeepFocus()
	}
	return button.Children(func() {
		ui.Text(symbol).Style(style.FontSize(fontSize), style.SingleLine(true)).Role(ui.RoleNone)
	})
}

func (a *application) quickFindView(tab *manuscriptTab, disabled bool) {
	s := &a.quickFind
	s.update(tab, document.SearchOptions{IncludeComments: a.searchOptions.IncludeComments}, 500)

	ui.Row().Style(style.Height(34), style.Align(style.Center)).Children(func() {
		s.field("検索", disabled, a.bumpModals).
			OnSubmit(func() { s.move(tab, 1, true); a.bumpModals() }).
			Style(style.Height(34), style.Padding(0, 14), style.FontSize(14)).
			OnShortcut(ui.Shift, ui.KeyEnter, func() { s.move(tab, -1, true); a.bumpModals() })
		ui.Dynamic(func() {
			_ = a.ui.modals.Get()
			s.update(tab, document.SearchOptions{IncludeComments: a.searchOptions.IncludeComments}, 500)
			n := len(s.results.Matches)
			unavailable := disabled || n == 0
			ui.Row().Style(style.Width(54), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
				if s.query != "" {
					count := "0/0"
					if n > 0 {
						count = fmt.Sprintf("%d/%d", s.activeIndex+1, n)
					}
					ui.Text(count).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				}
			})
			findButton("↑", "前の一致", 34, 34, 16, unavailable, true, false).
				OnClick(func() { s.move(tab, -1, true); a.bumpModals() })
			findButton("↓", "次の一致", 34, 34, 16, unavailable, true, false).
				OnClick(func() { s.move(tab, 1, true); a.bumpModals() })
			findButton("//", "コメントを含む", 34, 34, 16, disabled, true, a.searchOptions.IncludeComments).
				Checked(a.searchOptions.IncludeComments).OnClick(func() {
				a.searchOptions.IncludeComments = !a.searchOptions.IncludeComments
				a.bumpModals()
			})
			label := "置換を表示"
			if s.showReplace {
				label = "置換を隠す"
			}
			findButton("≡", label, 34, 34, 16, disabled, true, s.showReplace).Expanded(s.showReplace).
				OnClick(func() {
					s.showReplace = !s.showReplace
					a.bumpModals()
				})
		})
	})
	ui.Row().Style(style.Height(34)).Children(func() {
		findButton("×", "検索を閉じる", 34, 34, 16, disabled, true, false).OnClick(a.closeQuickFind)
	})
	ui.Show(func() bool {
		_ = a.ui.modals.Get()
		return s.showReplace
	}, func() {
		ui.Row().Style(style.Height(46), style.Align(style.Center), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.TextInputBase(bindFieldSynced(&s.replacement, a.ui.modals)).Placeholder("置換").Label("置換先").
				Style(style.FontSize(14), style.Height(34), style.Padding(0, 14), style.Grow(1), style.MinWidth(0)).
				FocusRing(false).Disabled(disabled)
			ui.Dynamic(func() {
				_ = a.ui.modals.Get()
				unavailable := disabled || len(s.results.Matches) == 0
				findButton("置換", "一件置換", 72, 34, 12, unavailable, true, false).
					OnClick(func() { a.replaceFind(tab, s, false) })
				findButton("すべて", "すべて置換", 72, 34, 12, unavailable, true, false).
					OnClick(func() { a.replaceFind(tab, s, true) })
			})
		})
	})
}

func (a *application) panelSearchView(tab *manuscriptTab, disabled, scrollResults bool) {
	s := &a.search
	rev := s.ensureRev()
	colors := panelTheme()
	errorColor := style.Palette.Danger
	localLabel, localSummary := "作品", "この作品"
	if a.project != nil && a.project.Path == a.project.LibraryRoot {
		localLabel, localSummary = "直下", "ライブラリ直下"
	}

	type searchSnapshot struct {
		scope           searchScope
		projectScope    bool
		rawQuery        string
		propertySearch  bool
		err             error
		documentOutcome projectSearchOutcome
	}
	compute := func() searchSnapshot {
		curTab := a.currentEditingTab()
		options := a.searchOptions
		scope := a.projectSearch.scope
		if curTab == nil && scope == searchDocument {
			scope = searchProject
			a.projectSearch.scope = scope
		}
		projectScope := scope != searchDocument
		rawQuery := document.Normalize(s.query)
		_, conditions := properties.ParseSearch(rawQuery, options.Regex)
		propertySearch := len(conditions) > 0
		var err error
		var documentOutcome projectSearchOutcome
		if projectScope {
			a.updateProjectSearch()
			err = a.projectSearch.outcome.err
		} else if propertySearch {
			s.results = document.Search{}
			s.searched = ""
			documentOutcome = a.searchCurrentProperties(curTab, rawQuery)
		} else {
			s.update(curTab, options, 0)
			err = s.results.Err
		}
		return searchSnapshot{scope, projectScope, rawQuery, propertySearch, err, documentOutcome}
	}

	var fieldEl ui.Element
	field := ui.Row().Ref(&fieldEl).Style(
		style.Height(36), style.NoShrink(true), style.Padding(0, 4, 0, 9), style.Gap(6),
		style.Align(style.Center), style.Radius(6), style.Background(colors.strong),
		style.BorderWidth(1), style.Margin(7, 10, 6),
		style.BorderColor(func() style.Color {
			_ = rev.Get()
			snap := compute()
			if snap.err != nil {
				return errorColor.Alpha(.72)
			}
			if fieldEl.Valid() && fieldEl.FocusWithin() {
				if a.palette.def.winUIPreview {
					return style.Palette.Accent
				}
				return style.Hex("#c9a84a").Alpha(.55)
			}
			return style.Palette.Border
		}),
	)
	preview := a.palette.def.winUIPreview
	if preview {
		field.Style(style.Background(style.Palette.Surface), style.Radius(4), style.BorderColor(style.Palette.Border))
		field.Draw(func(p *ui.Painter, r ui.Rect) {
			ink, h := style.Palette.TextMuted, float32(1)
			if fieldEl.FocusWithin() {
				ink, h = style.Palette.Accent, 2
			}
			if compute().err != nil {
				ink = errorColor
			}
			p.Fill(ui.Rect{X: r.X + 2, Y: r.Y + r.H - h, W: max(0, r.W-4), H: h}, ink, 1)
		})
	}
	field.Children(func() {
		panelIcon("search", 14, colors.faint)
		s.field("本文を検索", disabled, s.bump).Style(style.Height(style.Fill), style.FontSize(a.palette.def.previewSize(12, 14)))
		ui.Dynamic(func() {
			_ = rev.Get()
			t := ui.Current().Theme()
			ui.Row().Style(style.NoShrink(true), style.Gap(2)).Children(func() {
				for _, option := range []struct {
					symbol, label string
					active        *bool
				}{
					{"Aa", "大文字と小文字を区別", &a.searchOptions.MatchCase},
					{".*", "正規表現を使用", &a.searchOptions.Regex},
					{"//", "コメントを含む", &a.searchOptions.IncludeComments},
				} {
					option := option
					attrs := []style.Attr{buttonRadius(4)}
					if *option.active {
						attrs = append(attrs,
							style.Background(t.Accent.Alpha(.18).Over(colors.strong)),
							style.TextColor(colors.accentStrong),
						)
					} else {
						attrs = append(attrs,
							style.TextColor(colors.faint),
							style.Hover(style.Background(t.Accent.Alpha(.08).Over(colors.strong)), style.TextColor(style.Palette.Text)),
						)
					}
					button := panelButton(option.label, a.palette.def.previewSize(27, 32), a.palette.def.previewSize(25, 30), disabled).Key(option.symbol).Style(attrs...).Checked(*option.active)
					button.Children(func() {
						ui.Text(option.symbol).Style(style.FontSize(a.palette.def.previewSize(10, 12)), style.FontWeight(600)).Role(ui.RoleNone)
					}).OnClick(func() {
						*option.active = !*option.active
						s.bump()
					})
				}
			})
		})
	})

	ui.Dynamic(func() {
		_ = rev.Get()
		snap := compute()
		if snap.err != nil {
			ui.Text("正規表現に誤りがあります："+snap.err.Error()).Role(ui.RoleAlert).
				Style(style.FontSize(11), style.TextColor(errorColor), style.MinWidth(0), style.Padding(0, 10, 7))
		}
	})

	scopeHeight := float32(25)
	if preview {
		scopeHeight = 34
	}
	ui.Row().Style(style.Height(scopeHeight+8), style.NoShrink(true), style.Gap(8), style.Align(style.Center), style.Padding(0, 10, 8)).Children(func() {
		ui.Text("範囲").Style(style.FontSize(a.palette.def.previewSize(10, 12)), style.TextColor(colors.faint), style.NoShrink(true))
		ui.Dynamic(func() {
			_ = rev.Get()
			t := ui.Current().Theme()
			snap := compute()
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				for _, button := range []struct {
					mode        searchScope
					label       string
					unavailable bool
				}{
					{searchDocument, "文書", a.currentEditingTab() == nil},
					{searchProject, localLabel, a.project == nil},
					{searchLibrary, "ライブラリ", a.project == nil || a.project.LibraryRoot == ""},
				} {
					button := button
					current := button.mode == snap.scope
					background, border, ink := colors.strong, style.Palette.Border, style.Palette.TextMuted
					if current {
						background, border, ink = t.Accent.Alpha(.10).Over(colors.strong), style.Hex("#c9a84a").Alpha(.55), colors.accentStrong
					}
					attrs := []style.Attr{
						style.Grow(1), style.MinWidth(0), style.Radius(5),
						style.Background(background), style.BorderWidth(1), style.BorderColor(border),
					}
					if button.unavailable {
						attrs = append(attrs, style.Opacity(float32(.42)))
					}
					if preview {
						attrs = append(attrs, style.BorderWidth(0), style.Background(style.Transparent), style.Hover(style.Background(t.SurfaceHover)))
					}
					control := panelButton(button.label, 0, scopeHeight, disabled || button.unavailable).Key(button.mode).
						Style(attrs...).Checked(current)
					if preview && current {
						control.Draw(func(p *ui.Painter, r ui.Rect) { fluentPill(p, r, t.Accent, true) })
					}
					control.Children(func() {
						ui.Text(button.label).Style(style.FontSize(a.palette.def.previewSize(11, 14)), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Role(ui.RoleNone)
					}).OnClick(func() {
						a.projectSearch.scope = button.mode
						s.bump()
					})
				}
			})
		})
	})

	ui.Column().Style(style.NoShrink(true), style.Gap(7), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0), style.Padding(0, 10, 10)).Children(func() {
		ui.Dynamic(func() {
			_ = rev.Get()
			label := "置換を表示"
			expanded := s.showReplace
			if expanded {
				label = "置換を隠す"
			}
			toggleAttrs := []style.Attr{
				style.Width(style.Fill), style.Padding(0, 8), style.Justify(style.SpaceBetween),
				style.Radius(5), style.BorderWidth(1),
			}
			if expanded {
				toggleAttrs = append(toggleAttrs, style.BorderColor(colors.border))
			} else {
				toggleAttrs = append(toggleAttrs, style.BorderColor(style.Palette.Border), style.Hover(style.BorderColor(colors.border)))
			}
			toggle := panelButton(label, 0, 25, disabled).Style(toggleAttrs...).Expanded(expanded)
			toggle.Children(func() {
				ui.Text("置換").Style(style.FontSize(a.palette.def.previewSize(11, 14)), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
				panelIcon("chevron-down", 13, style.Palette.TextMuted)
			}).OnClick(func() {
				s.showReplace = !s.showReplace
				s.bump()
			})
		})
		ui.Show(func() bool {
			_ = rev.Get()
			return s.showReplace
		}, func() {
			ui.Column().Style(style.Gap(4)).Children(func() {
				ui.Text(func() string {
					_ = rev.Get()
					label := "置換後"
					if a.searchOptions.Regex {
						label += "（$1 などを使用可）"
					}
					return label
				}).Style(style.Height(15), style.FontSize(10), style.TextColor(colors.faint))
				ui.TextInputBase(bindFieldSynced(&s.replacement, rev)).Placeholder("置換する文字列").Label("置換先").
					Style(
						style.Height(28), style.Padding(0, 8), style.FontSize(12), style.Radius(5),
						style.Background(colors.strong), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
						style.Focused(style.BorderColor(style.Hex("#c9a84a").Alpha(.5))),
					).Disabled(disabled).FocusRing(false)
			})
			ui.Dynamic(func() {
				_ = rev.Get()
				snap := compute()
				label := fmt.Sprintf("%d件を置換", len(s.results.Matches))
				unavailable, replace := len(s.results.Matches) == 0, func() { a.replaceFind(a.currentEditingTab(), s, true) }
				switch snap.scope {
				case searchLibrary:
					label, unavailable, replace = "ライブラリ全体は置換できません", true, nil
				case searchProject:
					result := a.projectSearch.outcome
					label = fmt.Sprintf("%dファイル・%d件を置換", result.matchedFiles, result.total)
					unavailable, replace = a.projectSearch.running || result.total == 0, a.confirmProjectReplace
					if a.replacement.writing {
						label = "置換中…"
					}
				}
				if snap.propertySearch && snap.scope != searchLibrary {
					label, unavailable, replace = "プロパティの条件を含む検索では置換できません", true, nil
				}
				action := findButton(label, label, 0, 25, 11, disabled || unavailable, false, false).
					Style(style.Width(style.Fill), buttonRadius(5), style.Background(colors.strong), style.BorderWidth(1), style.BorderColor(style.Palette.Border))
				if replace != nil {
					action.OnClick(replace)
				}
			})
		})
	})

	ui.Dynamic(func() {
		_ = rev.Get()
		snap := compute()
		if r := &a.replacement; snap.scope == searchProject && r.message != "" {
			ui.Row().Style(style.NoShrink(true), style.Gap(6), style.Padding(4, 10), style.Align(style.Center)).Children(func() {
				ink := style.Palette.Success
				if r.failed {
					ink = style.Palette.Danger
				}
				ui.Text(r.message).Role(ui.RoleStatus).Style(style.FontSize(11), style.TextColor(ink), style.Grow(1), style.MinWidth(0))
				if r.details != "" {
					findButton("詳細", "作品置換の詳細", 42, 23, 11, disabled, false, false).
						OnClick(func() {
							r.detailsOpen = true
							a.bumpModals()
						})
				}
			})
		}
		ui.Row().Style(style.Height(27), style.Padding(0, 10), style.Gap(6), style.Align(style.Center)).Children(func() {
			summary := "現在の本文"
			result := a.projectSearch.outcome
			if snap.projectScope {
				summary = localSummary
				if snap.scope == searchLibrary {
					summary = "ライブラリ全体"
				}
				if s.query != "" && snap.err == nil && !a.projectSearch.running {
					summary += fmt.Sprintf(" · %d件・%dファイル", result.total, result.matchedFiles)
				}
			} else if s.query != "" && snap.err == nil {
				count := len(s.results.Matches)
				if snap.propertySearch {
					count = snap.documentOutcome.total
				}
				summary += fmt.Sprintf(" · %d件", count)
			}
			ui.Text(summary).Style(style.FontSize(a.palette.def.previewSize(10, 12)), style.TextColor(colors.faint), style.Grow(1), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			if snap.scope == searchLibrary && a.projectSearch.running && snap.err == nil && s.query != "" {
				ui.Text("ほかの作品を読み込み中").Style(style.FontSize(10), style.TextColor(colors.faint), style.NoShrink(true))
			}
			if snap.projectScope && result.readErrors > 0 {
				ui.Textf("索引エラー %d件", result.readErrors).Style(style.FontSize(10), style.TextColor(colors.faint), style.NoShrink(true))
			}
		})
	})

	results := func() {
		ui.Dynamic(func() {
			_ = rev.Get()
			snap := compute()
			if snap.projectScope {
				a.projectSearchResults(a.projectSearch.outcome, snap.scope, snap.rawQuery, a.projectSearch.running, disabled)
			} else if snap.propertySearch {
				a.projectSearchResults(snap.documentOutcome, snap.scope, snap.rawQuery, false, disabled)
			} else {
				a.panelSearchResults(a.currentEditingTab(), s, disabled)
			}
		})
	}
	if scrollResults {
		ui.ScrollView().Key("search results").Style(style.Grow(1), style.MinHeight(0)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:search:results")).Children(results)
	} else {
		results()
	}
}

func (a *application) panelSearchResults(tab *manuscriptTab, s *manuscriptSearch, disabled bool) {
	matches := s.results.Matches
	if s.results.Err != nil {
		return
	}
	if len(matches) == 0 {
		message := "検索語句を入力"
		if s.query != "" {
			message = "現在の本文に一致がありません"
		}
		ui.Text(message).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Padding(10, 14))
		return
	}
	snapshot := s.snapshot
	a.outline.update(snapshot)
	ui.Column().Style(style.Padding(0, 6, 12), style.Gap(1)).Children(func() {
		a.searchResultHeader(tab.name(), len(matches), "")
		for i, match := range matches[:min(searchResultLimit, len(matches))] {
			match := match
			a.searchResultRow(snapshot, match, &a.outline, "", disabled, func() {
				if a.currentEditingTab() == tab && tab.editor.Text() == snapshot {
					tab.editor.SelectMatch(match)
					if a.continuous.open && a.continuous.view != nil {
						a.continuous.view.RevealActive(false)
						a.continuous.view.Focus()
					} else {
						tab.editor.Focus()
					}
				}
			}).Key(i)
		}
		if len(matches) > searchResultLimit {
			searchLimitNotice(searchResultLimit)
		}
	})
}

func searchLocation(snapshot ui.TextSnapshot, match document.Match) (line, column int) {
	line = snapshot.LineAt(match.Start)
	start, _ := snapshot.LineRange(line)
	return line, snapshot.UTF16Offset(match.Start) - snapshot.UTF16Offset(start) + 1
}

func (a *application) searchResultHeader(name string, count int, path string) {
	colors := panelTheme()
	header := ui.Row().Style(style.Height(25), style.Padding(0, 8), style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween))
	if path != "" {
		header.Label(name).Tooltip(path)
	}
	header.Children(func() {
		ui.Text(name).Style(style.FontSize(a.palette.def.previewSize(11, 14)), style.FontWeight(600), style.TextColor(colors.secondary), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		ui.Text(strconv.Itoa(count)+"件").Style(style.FontSize(a.palette.def.previewSize(10, 12)), style.TextColor(colors.faint), style.NoShrink(true))
	})
}

func searchLimitNotice(shown int) {
	ui.Textf("先頭%d件を表示しています", shown).
		Style(style.FontSize(10), style.TextColor(panelTheme().faint), style.Padding(6, 8))
}

func (a *application) searchResultRow(snapshot ui.TextSnapshot, match document.Match, outline *manuscriptOutline,
	path string, disabled bool, onClick func()) ui.Element {
	colors := panelTheme()
	line, column := searchLocation(snapshot, match)
	label := fmt.Sprintf("%d行 %d列", line+1, column)
	title := "本文"
	if heading := outline.headingAt(line); heading >= 0 {
		title = outline.headings[heading].Title
	}
	item := ui.ButtonBase().Label(label).Style(
		style.Width(style.Fill), style.Height(a.palette.def.previewSize(48, 60)), style.NoShrink(true),
		style.Padding(0, 8, 0, 14), style.Direction(style.Vertical), style.Gap(4),
		style.Align(style.Stretch), style.Justify(style.Center), buttonRadius(5),
		style.Hover(style.Background(style.Hex("#ffffff").Alpha(.035))),
	).FocusRingOffset(-2).Disabled(disabled)
	if path != "" {
		item.Tooltip(path + " " + label)
	}
	item.Description(title)
	return item.Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
			ui.Text(title).Style(style.FontSize(a.palette.def.previewSize(10, 12)), style.TextColor(colors.faint), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
			ui.Text(label).Style(style.FontSize(a.palette.def.previewSize(10, 12)), style.TextColor(colors.faint), style.NoShrink(true), style.SingleLine(true)).Role(ui.RoleNone)
		})
		matchStart, matchEnd := snapshot.UTF16Offset(match.Start), snapshot.UTF16Offset(match.End)
		from := snapshot.RuneOffset(max(0, matchStart-36))
		to := snapshot.RuneOffset(min(snapshot.UTF16Len(), matchEnd+54))
		before := strings.ReplaceAll(snapshot.Slice(from, match.Start), "\n", " ↵ ")
		after := strings.ReplaceAll(snapshot.Slice(match.End, to), "\n", " ↵ ")
		if matchStart > 36 {
			before = "…" + before
		}
		if matchEnd+54 < snapshot.UTF16Len() {
			after += "…"
		}
		ui.RichText(func() {
			ui.Text(before).Role(ui.RoleNone)
			if match.Start == match.End {
				ui.Text("│").Style(style.TextColor(colors.accentStrong)).Role(ui.RoleNone)
			} else {
				ui.Text(strings.ReplaceAll(snapshot.Slice(match.Start, min(match.End, match.Start+256)), "\n", " ↵ ")).
					Style(style.FontWeight(600), style.TextColor(style.Palette.Text), style.Background(style.Palette.Accent.Alpha(.28))).Role(ui.RoleNone)
			}
			ui.Text(after).Role(ui.RoleNone)
		}).Style(style.FontSize(a.palette.def.previewSize(11, 14)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).
			Role(ui.RoleNone)
	}).OnClick(onClick)
}
