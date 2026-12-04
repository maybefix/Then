package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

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
}

func (a *application) closeQuickFind() {
	a.quickFindOpen, a.quickFind.focus = false, false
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
	if len(matches) == 0 || tab != a.active || tab != s.tab || tab.editor.Text() != s.snapshot || a.navigationDisabled() || tab.editor.Composing() {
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
	} else {
		tab.editor.ReplaceSearchMatch(matches[s.activeIndex], s.replacement)
		s.activeIndex = min(s.activeIndex, max(0, len(matches)-2))
	}
	tab.editor.Focus()
}

func (s *manuscriptSearch) field(c *ui.Context, placeholder string, disabled bool) ui.Element {
	input := ui.TextInputBase(c, &s.query).Label("検索語").Placeholder(placeholder).
		Grow(1).MinWidth(0).Disabled(disabled).FocusRing(false)
	if s.focus && !disabled {
		s.focus = false
		input.Focus().SetTextSelection(0, utf8.RuneCountInString(s.query))
	}
	return input
}

func findButton(c *ui.Context, symbol, label string, width, height, fontSize float32, disabled, popover, active bool) ui.Element {
	t, colors := c.Theme(), panelTheme(c)
	button := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Tooltip(label).
		Size(width, height).Shrink(0).FocusRingOffset(-2).Disabled(disabled)
	ink := t.TextMuted
	if popover {
		button.BorderColor(t.Border).BorderWidth(0, 0, 0, 1)
		ink = colors.secondary
	} else {
		button.KeepFocus()
	}
	if disabled {
		ink = ink.Alpha(.34)
	} else if active || button.Hovered() || button.Pressed() {
		button.Background(colors.strong)
		ink = t.Text
	}
	return button.Children(func() {
		ui.Text(c, symbol).FontSize(fontSize).TextColor(ink).SingleLine().Role(ui.RoleNone)
	})
}

func (a *application) quickFindView(c *ui.Context, tab *manuscriptTab, disabled bool) {
	s := &a.quickFind
	s.update(tab, document.SearchOptions{IncludeComments: a.searchOptions.IncludeComments}, 500)
	t := c.Theme()
	n := len(s.results.Matches)
	unavailable := disabled || n == 0
	ui.Row(c).Height(34).AlignItems(ui.Center).Children(func() {
		s.field(c, "検索", disabled).Height(34).Padding(0, 14).FontSize(14).
			OnSubmit(func() { s.move(tab, 1, true) }).
			OnShortcut(ui.Shift, ui.KeyEnter, func() { s.move(tab, -1, true) })
		ui.Row(c).Width(54).Shrink(0).Justify(ui.Center).Children(func() {
			if s.query != "" {
				count := "0/0"
				if n > 0 {
					count = fmt.Sprintf("%d/%d", s.activeIndex+1, n)
				}
				ui.Text(c, count).FontSize(12).TextColor(t.TextMuted).SingleLine()
			}
		})
		findButton(c, "↑", "前の一致", 34, 34, 16, unavailable, true, false).
			OnClick(func() { s.move(tab, -1, true) })
		findButton(c, "↓", "次の一致", 34, 34, 16, unavailable, true, false).
			OnClick(func() { s.move(tab, 1, true) })
		findButton(c, "//", "コメントを含む", 34, 34, 16, disabled, true, a.searchOptions.IncludeComments).
			Checked(a.searchOptions.IncludeComments).OnClick(func() { a.searchOptions.IncludeComments = !a.searchOptions.IncludeComments })
		label := "置換を表示"
		if s.showReplace {
			label = "置換を隠す"
		}
		findButton(c, "≡", label, 34, 34, 16, disabled, true, s.showReplace).Expanded(s.showReplace).
			OnClick(func() { s.showReplace = !s.showReplace })
	})
	ui.Row(c).Height(34).Children(func() {
		findButton(c, "×", "検索を閉じる", 34, 34, 16, disabled, true, false).OnClick(a.closeQuickFind)
	})
	if s.showReplace {
		ui.Row(c).Height(46).AlignItems(ui.Center).BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
			ui.TextInputBase(c, &s.replacement).Label("置換先").Placeholder("置換").FontSize(14).
				Height(34).Padding(0, 14).Grow(1).MinWidth(0).FocusRing(false).Disabled(disabled)
			findButton(c, "置換", "一件置換", 72, 34, 12, unavailable, true, false).
				OnClick(func() { a.replaceFind(tab, s, false) })
			findButton(c, "すべて", "すべて置換", 72, 34, 12, unavailable, true, false).
				OnClick(func() { a.replaceFind(tab, s, true) })
		})
	}
}

func (a *application) panelSearchView(c *ui.Context, tab *manuscriptTab, disabled, scrollResults bool) {
	s := &a.search
	options := a.searchOptions
	scope := a.projectSearch.scope
	if tab == nil && scope == searchDocument {
		scope = searchProject
		a.projectSearch.scope = scope
	}
	projectScope := scope != searchDocument
	rawQuery := document.Normalize(s.query)
	_, conditions := properties.ParseSearch(rawQuery, options.Regex)
	propertySearch := len(conditions) > 0
	localLabel, localSummary := "作品", "この作品"
	if a.project != nil && a.project.Path == a.project.LibraryRoot {
		localLabel, localSummary = "直下", "ライブラリ直下"
	}
	var err error
	var documentOutcome projectSearchOutcome
	if projectScope {
		a.updateProjectSearch()
		err = a.projectSearch.outcome.err
	} else if propertySearch {
		s.results = document.Search{}
		s.searched = ""
		documentOutcome = a.searchCurrentProperties(tab, rawQuery)
	} else {
		s.update(tab, options, 0)
		err = s.results.Err
	}
	t, colors := c.Theme(), panelTheme(c)
	field := ui.Row(c).Height(36).Shrink(0).Margin(7, 10, 6).Padding(0, 4, 0, 9).
		Gap(6).AlignItems(ui.Center).Radius(6).Background(colors.strong).Border(1, t.Border)
	errorColor := t.Danger
	if err != nil {
		field.BorderColor(errorColor.Alpha(.72))
	} else if field.FocusWithin() {
		field.BorderColor(ui.Hex("#c9a84a").Alpha(.55))
	}
	field.Children(func() {
		panelIcon(c, "search", 14, colors.faint)
		s.field(c, "本文を検索", disabled).FillHeight().FontSize(12)
		ui.Row(c).Shrink(0).Gap(2).Children(func() {
			for _, option := range []struct {
				symbol, label string
				active        *bool
			}{
				{"Aa", "大文字と小文字を区別", &a.searchOptions.MatchCase},
				{".*", "正規表現を使用", &a.searchOptions.Regex},
				{"//", "コメントを含む", &a.searchOptions.IncludeComments},
			} {
				button := panelButton(c.Key(option.symbol), option.label, 27, 25, disabled).Radius(4).Checked(*option.active)
				ink := colors.faint
				if *option.active {
					button.Background(t.Accent.Alpha(.18).Over(colors.strong))
					ink = colors.accentStrong
				} else if button.Hovered() {
					button.Background(t.Accent.Alpha(.08).Over(colors.strong))
					ink = t.Text
				}
				button.Children(func() {
					ui.Text(c, option.symbol).FontSize(10).FontWeight(600).TextColor(ink).Role(ui.RoleNone)
				}).OnClick(func() { *option.active = !*option.active })
			}
		})
	})
	if err != nil {
		ui.Text(c, "正規表現に誤りがあります："+err.Error()).Role(ui.RoleAlert).
			FontSize(11).TextColor(errorColor).Padding(0, 10, 7).MinWidth(0)
	}
	ui.Row(c).Height(33).Shrink(0).Padding(0, 10, 8).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "範囲").FontSize(10).TextColor(colors.faint).Shrink(0)
		ui.Row(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			for _, button := range []struct {
				mode        searchScope
				label       string
				unavailable bool
			}{
				{searchDocument, "文書", tab == nil},
				{searchProject, localLabel, a.project == nil},
				{searchLibrary, "ライブラリ", a.project == nil || a.project.LibraryRoot == ""},
			} {
				current := button.mode == scope
				background, border, ink := colors.strong, t.Border, t.TextMuted
				if current {
					background, border, ink = t.Accent.Alpha(.10).Over(colors.strong), ui.Hex("#c9a84a").Alpha(.55), colors.accentStrong
				}
				control := panelButton(c.Key(button.mode), button.label, 0, 25, disabled || button.unavailable).
					Grow(1).MinWidth(0).Radius(5).Background(background).Border(1, border).Checked(current)
				if button.unavailable {
					control.Opacity(.42)
				}
				control.Children(func() {
					ui.Text(c, button.label).FontSize(11).TextColor(ink).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
				}).OnClick(func() { a.projectSearch.scope = button.mode })
			}
		})
	})
	ui.Column(c).Shrink(0).Padding(0, 10, 10).Gap(7).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
		label := "置換を表示"
		expanded := s.showReplace
		if expanded {
			label = "置換を隠す"
		}
		toggle := panelButton(c, label, 0, 25, disabled).FillWidth().Padding(0, 8).
			Justify(ui.SpaceBetween).Radius(5).Border(1, t.Border).Expanded(expanded)
		if toggle.Hovered() || expanded {
			toggle.BorderColor(colors.border)
		}
		toggle.Children(func() {
			ui.Text(c, "置換").FontSize(11).TextColor(t.TextMuted).Role(ui.RoleNone)
			panelIcon(c, "chevron-down", 13, t.TextMuted)
		}).OnClick(func() { s.showReplace = !s.showReplace })
		if expanded {
			ui.Column(c).Gap(4).Children(func() {
				label := "置換後"
				if options.Regex {
					label += "（$1 などを使用可）"
				}
				ui.Text(c, label).Height(15).FontSize(10).TextColor(colors.faint)
				input := ui.TextInputBase(c, &s.replacement).Label("置換先").Placeholder("置換する文字列").
					Height(28).Padding(0, 8).FontSize(12).Disabled(disabled).Radius(5).
					Background(colors.strong).Border(1, t.Border).FocusRing(false)
				if input.Focused() {
					input.BorderColor(ui.Hex("#c9a84a").Alpha(.5))
				}
			})
			label := fmt.Sprintf("%d件を置換", len(s.results.Matches))
			unavailable, replace := len(s.results.Matches) == 0, func() { a.replaceFind(tab, s, true) }
			switch scope {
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
			if propertySearch && scope != searchLibrary {
				label, unavailable, replace = "プロパティの条件を含む検索では置換できません", true, nil
			}
			action := findButton(c, label, label, 0, 25, 11, disabled || unavailable, false, false).
				FillWidth().Radius(5).Background(colors.strong).Border(1, t.Border)
			if replace != nil {
				action.OnClick(replace)
			}
		}
	})
	if r := &a.replacement; scope == searchProject && r.message != "" {
		ui.Row(c).Shrink(0).Gap(6).Padding(4, 10).AlignItems(ui.Center).Children(func() {
			ink := t.Success
			if r.failed {
				ink = t.Danger
			}
			ui.Text(c, r.message).Role(ui.RoleStatus).FontSize(11).TextColor(ink).Grow(1).MinWidth(0)
			if r.details != "" {
				findButton(c, "詳細", "作品置換の詳細", 42, 23, 11, disabled, false, false).
					OnClick(func() { r.detailsOpen = true })
			}
		})
	}
	ui.Row(c).Height(27).Padding(0, 10).Gap(6).AlignItems(ui.Center).Children(func() {
		summary := "現在の本文"
		result := a.projectSearch.outcome
		if projectScope {
			summary = localSummary
			if scope == searchLibrary {
				summary = "ライブラリ全体"
			}
			if s.query != "" && err == nil && !a.projectSearch.running {
				summary += fmt.Sprintf(" · %d件・%dファイル", result.total, result.matchedFiles)
			}
		} else if s.query != "" && err == nil {
			count := len(s.results.Matches)
			if propertySearch {
				count = documentOutcome.total
			}
			summary += fmt.Sprintf(" · %d件", count)
		}
		ui.Text(c, summary).FontSize(10).TextColor(colors.faint).Grow(1).SingleLine().Ellipsis("…").MinWidth(0)
		if scope == searchLibrary && a.projectSearch.running && err == nil && s.query != "" {
			ui.Text(c, "ほかの作品を読み込み中").FontSize(10).TextColor(colors.faint).Shrink(0)
		}
		if projectScope && result.readErrors > 0 {
			ui.Text(c, fmt.Sprintf("索引エラー %d件", result.readErrors)).FontSize(10).TextColor(colors.faint).Shrink(0)
		}
	})
	results := func() {
		if projectScope {
			a.projectSearchResults(c, a.projectSearch.outcome, scope, rawQuery, a.projectSearch.running, disabled)
		} else if propertySearch {
			a.projectSearchResults(c, documentOutcome, scope, rawQuery, false, disabled)
		} else {
			a.panelSearchResults(c, tab, s, disabled)
		}
	}
	if scrollResults {
		ui.Scroll(c.Key(scope)).Grow(1).MinHeight(0).ScrollbarAxes(false, true).Children(results)
	} else {
		results()
	}
}

func (a *application) panelSearchResults(c *ui.Context, tab *manuscriptTab, s *manuscriptSearch, disabled bool) {
	t := c.Theme()
	matches := s.results.Matches
	if s.results.Err != nil {
		return
	}
	if len(matches) == 0 {
		message := "検索語句を入力"
		if s.query != "" {
			message = "現在の本文に一致がありません"
		}
		ui.Text(c, message).FontSize(12).TextColor(t.TextMuted).Padding(10, 14)
		return
	}
	snapshot := s.snapshot
	a.outline.update(snapshot)
	ui.Column(c).Padding(0, 6, 12).Gap(1).Children(func() {
		searchResultHeader(c, tab.name(), len(matches), "")
		for i, match := range matches[:min(searchResultLimit, len(matches))] {
			searchResultRow(c.Key(i), snapshot, match, &a.outline, "", disabled, func() {
				if a.active == tab && tab.editor.Text() == snapshot {
					tab.editor.SelectMatch(match)
					tab.editor.Focus()
				}
			})
		}
		if len(matches) > searchResultLimit {
			searchLimitNotice(c, searchResultLimit)
		}
	})
}

func searchLocation(snapshot ui.TextSnapshot, match document.Match) (line, column int) {
	line = snapshot.LineAt(match.Start)
	start, _ := snapshot.LineRange(line)
	return line, snapshot.UTF16Offset(match.Start) - snapshot.UTF16Offset(start) + 1
}

func searchResultHeader(c *ui.Context, name string, count int, path string) {
	colors := panelTheme(c)
	header := ui.Row(c).Height(25).Padding(0, 8).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if path != "" {
		header.Label(name).Tooltip(path)
	}
	header.Children(func() {
		ui.Text(c, name).FontSize(11).FontWeight(600).TextColor(colors.secondary).SingleLine().Ellipsis("…").MinWidth(0)
		ui.Text(c, strconv.Itoa(count)+"件").FontSize(10).TextColor(colors.faint).Shrink(0)
	})
}

func searchLimitNotice(c *ui.Context, shown int) {
	ui.Text(c, fmt.Sprintf("先頭%d件を表示しています", shown)).
		FontSize(10).TextColor(panelTheme(c).faint).Padding(6, 8)
}

func searchResultRow(c *ui.Context, snapshot ui.TextSnapshot, match document.Match, outline *manuscriptOutline,
	path string, disabled bool, onClick func()) {
	t, colors := c.Theme(), panelTheme(c)
	line, column := searchLocation(snapshot, match)
	label := fmt.Sprintf("%d行 %d列", line+1, column)
	title := "本文"
	if heading := outline.headingAt(line); heading >= 0 {
		title = outline.headings[heading].Title
	}
	item := ui.ButtonBase(c).Label(label).FillWidth().Height(48).Shrink(0).Padding(0, 8, 0, 14).
		Column().Gap(4).AlignItems(ui.Stretch).Justify(ui.Center).Radius(5).FocusRingOffset(-2).Disabled(disabled)
	if path != "" {
		item.Tooltip(path + " " + label)
	}
	item.Description(title)
	if item.Hovered() {
		item.Background(ui.Hex("#ffffff").Alpha(.035))
	}
	item.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, title).FontSize(10).TextColor(colors.faint).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Role(ui.RoleNone)
			ui.Text(c, label).FontSize(10).TextColor(colors.faint).Shrink(0).SingleLine().Role(ui.RoleNone)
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
		ui.RichText(c).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0).
			Role(ui.RoleNone).Children(func() {
			ui.Text(c, before).Role(ui.RoleNone)
			if match.Start == match.End {
				ui.Text(c, "│").TextColor(colors.accentStrong).Role(ui.RoleNone)
			} else {
				ui.Text(c, strings.ReplaceAll(snapshot.Slice(match.Start, min(match.End, match.Start+256)), "\n", " ↵ ")).
					FontWeight(600).TextColor(t.Text).Background(t.Accent.Alpha(.28)).Role(ui.RoleNone)
			}
			ui.Text(c, after).Role(ui.RoleNone)
		})
	}).OnClick(onClick)
}
