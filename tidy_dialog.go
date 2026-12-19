package main

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
	"thennative/internal/notation"
)

// Then's 原稿を整える dialog (ManuscriptTidyModal.tsx): it previews the
// counts on the text it opened on and applies them as one edit.
type tidyDialogState struct {
	view          *editor.Editor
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
		a.takeTidyRequest(tab, tab.editor)
	}
}

func (a *application) takeTidyRequest(tab *manuscriptTab, view *editor.Editor) {
	request, ok := view.TakeTidyRequest()
	if !ok || a.tidy.open || a.notation.open {
		return
	}
	scope := "document"
	if request.Selection {
		scope = "selection"
	}
	a.tidy = tidyDialogState{open: true, tab: tab, view: view, request: request, indent: true, space: true, scope: scope}
	a.bumpModals()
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

func (a *application) tidyDialog() {
	c := ui.Current()
	s := &a.tidy
	if !s.open {
		return
	}
	if !a.hasTab(s.tab) {
		*s = tidyDialogState{}
		return
	}
	colors := portalColors()
	size := c.Size()
	closeDialog := func() {
		tab, view := s.tab, s.view
		*s = tidyDialogState{}
		if a.dialogEditorAvailable(tab, view) {
			view.Focus()
		}
		a.bumpModals()
	}
	openSig := bindDialogOpen(&s.open, closeDialog)
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Hex("#000000").Alpha(.32)))
		panel.Key("tidy dialog").Label("原稿を整える").Style(
			style.Width(440),
			style.MaxWidth(func() float32 { return max(0, size.Get().Width-48) }),
			style.MaxHeight(func() float32 { return max(0, size.Get().Height-32) }),
			style.Background(colors.band),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Radius(10), style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Color: style.Hex("#000000").Alpha(.32)}),
		)
		ui.Row().Style(style.Height(46), style.Padding(0, 14, 0, 14), style.Align(style.Center), style.Background(colors.page), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("原稿を整える").Style(style.Grow(1), style.FontSize(15), style.FontWeight(650)).Role(ui.RoleHeading)
			closeButton := panelButton("閉じる", 28, 28, false).Style(style.Radius(6))
			closeButton.Children(func() { panelIcon("close", 14, style.Palette.TextMuted) })
			closeButton.OnClick(closeDialog)
		})
		result := s.preview()
		check := func(on *bool, label, count, note string, first bool) {
			if *on {
				label += count
			}
			sig := bindField(on, a.bumpModals)
			ui.Column().Style(style.Gap(3)).Children(func() {
				box := ui.Checkbox(sig, label).Style(style.FontSize(13))
				if first {
					box.AutoFocus()
				}
				ui.Text(note).Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Palette.TextMuted), style.Padding(0, 0, 0, 26))
			})
		}
		ui.Column().Style(style.Padding(14), style.Gap(12)).Children(func() {
			check(&s.indent, "段落の頭を字下げする", fmt.Sprintf("（%d行）", result.Indented),
				"行頭に全角スペースを入れます。字下げ済みの行、「」などの括弧で始まる行、見出し・リスト・配置指示のある行は除きます。", true)
			check(&s.space, "「！」「？」のあとを一字空ける", fmt.Sprintf("（%dか所）", result.Spaced),
				"「！？」「！！」のように続くときは最後の記号のあとに入れます。閉じ括弧・句読点・行末の前には入れません。", false)
			if s.request.Selection {
				scopeSig := bindField(&s.scope, a.bumpModals)
				ui.Column().Style(style.Gap(6), style.Padding(8, 10, 8, 10), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(6)).Children(func() {
					ui.Text("対象").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					ui.RadioGroup(func() {
						ui.Row().Style(style.Gap(18)).Children(func() {
							ui.Radio(scopeSig, "selection", "選択範囲の行").Style(style.FontSize(13))
							ui.Radio(scopeSig, "document", "文書全体").Style(style.FontSize(13))
						})
					}).Label("対象")
				})
			}
			changes := result.Indented + result.Spaced
			summary := "整える箇所はありません。"
			if changes > 0 {
				summary = fmt.Sprintf("%dか所を整えます。元に戻す（Ctrl+Z）で取り消せます。", changes)
			}
			ui.Text(summary).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				setupButton(colors, "キャンセル", false, false).Style(style.MinWidth(88)).OnClick(closeDialog)
				setupButton(colors, "整える", changes == 0, true).Style(style.MinWidth(88)).OnClick(func() {
					if changes > 0 {
						if a.dialogEditorAvailable(s.tab, s.view) {
							s.view.ApplyTidy(s.request.Text, result)
						}
						closeDialog()
					}
				})
			})
		})
	})
}
