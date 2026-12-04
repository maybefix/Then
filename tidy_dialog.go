package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
	"thennative/internal/notation"
)

// Then's 原稿を整える dialog (ManuscriptTidyModal.tsx): it previews the
// counts on the text it opened on and applies them as one edit.
type tidyDialogState struct {
	open          bool
	tab           *manuscriptTab
	request       editor.TidyRequest
	indent, space bool
	scope         string // "selection" or "document"
	// The preview for key, as Then's useMemo.
	key    string
	result notation.TidyResult
}

func (a *application) takeTidyRequests() {
	for _, tab := range a.allTrackedTabs() {
		request, ok := tab.editor.TakeTidyRequest()
		if !ok || a.tidy.open || a.notation.open {
			continue
		}
		scope := "document"
		if request.Selection {
			scope = "selection"
		}
		a.tidy = tidyDialogState{open: true, tab: tab, request: request, indent: true, space: true, scope: scope}
	}
}

func (s *tidyDialogState) preview() notation.TidyResult {
	first, last := 0, -1
	if s.scope == "selection" && s.request.Selection {
		first, last = s.request.First, s.request.Last
	}
	key := fmt.Sprint(s.indent, s.space, first, last)
	if key != s.key {
		s.key = key
		s.result = notation.Tidy(s.request.Text, notation.TidyOptions{IndentParagraphs: s.indent, SpaceAfterExclamation: s.space},
			document.FrontMatterLines(s.request.Text), first, last)
	}
	return s.result
}

func (a *application) tidyDialog(c *ui.Context) {
	s := &a.tidy
	if !s.open {
		return
	}
	if !a.hasTab(s.tab) {
		*s = tidyDialogState{}
		return
	}
	t, colors := c.Theme(), portalColors(c)
	width, height := c.Size()
	open, done := true, false
	ui.DialogBase(c.Key("tidy dialog"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label("原稿を整える").Width(440).MaxWidth(max(0, width-48)).MaxHeight(max(0, height-32)).
			Background(colors.band).Border(1, t.Border).Radius(10).Clip().Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.32))
		ui.Row(c).Height(46).Padding(0, 14, 0, 14).AlignItems(ui.Center).Background(colors.page).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, "原稿を整える").Grow(1).FontSize(15).FontWeight(650).Role(ui.RoleHeading)
			closeButton := panelButton(c, "閉じる", 28, 28, false).Radius(6)
			closeButton.Children(func() { panelIcon(c, "close", 14, t.TextMuted) })
			if closeButton.Clicked() {
				open = false
			}
		})
		result := s.preview()
		check := func(on *bool, label, count, note string, first bool) {
			if *on {
				label += count
			}
			ui.Column(c).Gap(3).Children(func() {
				box := ui.Checkbox(c, on, label).FontSize(13)
				if first {
					box.AutoFocus()
				}
				ui.Text(c, note).FontSize(11).LineHeight(1.5).TextColor(t.TextMuted).Padding(0, 0, 0, 26)
			})
		}
		ui.Column(c).Padding(14).Gap(12).Children(func() {
			check(&s.indent, "段落の頭を字下げする", fmt.Sprintf("（%d行）", result.Indented),
				"行頭に全角スペースを入れます。字下げ済みの行、「」などの括弧で始まる行、見出し・リスト・配置指示のある行は除きます。", true)
			check(&s.space, "「！」「？」のあとを一字空ける", fmt.Sprintf("（%dか所）", result.Spaced),
				"「！？」「！！」のように続くときは最後の記号のあとに入れます。閉じ括弧・句読点・行末の前には入れません。", false)
			if s.request.Selection {
				ui.Column(c).Gap(6).Padding(8, 10, 8, 10).Border(1, t.Border).Radius(6).Children(func() {
					ui.Text(c, "対象").FontSize(12).TextColor(t.TextMuted)
					ui.RadioGroup(c, func() {
						ui.Row(c).Gap(18).Children(func() {
							ui.Radio(c, &s.scope, "selection", "選択範囲の行").FontSize(13)
							ui.Radio(c, &s.scope, "document", "文書全体").FontSize(13)
						})
					}).Label("対象")
				})
			}
			changes := result.Indented + result.Spaced
			summary := "整える箇所はありません。"
			if changes > 0 {
				summary = fmt.Sprintf("%dか所を整えます。元に戻す（Ctrl+Z）で取り消せます。", changes)
			}
			ui.Text(c, summary).FontSize(12).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if setupButton(c, colors, "キャンセル", false, false).MinWidth(88).Clicked() {
					open = false
				}
				if setupButton(c, colors, "整える", changes == 0, true).MinWidth(88).Clicked() && changes > 0 {
					if s.tab == a.active {
						s.tab.editor.ApplyTidy(s.request.Text, result)
					}
					done = true
				}
			})
		})
	})
	if done || !open {
		tab := s.tab
		*s = tidyDialogState{}
		if tab == a.active {
			tab.editor.Focus()
		}
	}
}
