package main

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
)

// Then's notation dialog (App.tsx's notationModal): ルビ asks for the
// reading, 文章方向 for the alignment of the lines.
type notationDialogState struct {
	view    *editor.Editor
	open    bool
	tab     *manuscriptTab
	request editor.NotationRequest
	reading string
	err     string
	focus   bool
}

var directionOptions = []struct{ value, label, description string }{
	{"start", "行頭", "対象行の文末に行頭揃え指示を付けます"},
	{"center", "中央", "対象行の文末に中央揃え指示を付けます"},
	{"end", "行末", "対象行の文末に行末揃え指示を付けます"},
}

// takeNotationRequests opens the dialog an editor command asked for.
func (a *application) takeNotationRequests() {
	for _, tab := range a.allTrackedTabs() {
		a.takeNotationRequest(tab, tab.editor)
	}
}

func (a *application) takeNotationRequest(tab *manuscriptTab, view *editor.Editor) {
	request, ok := view.TakeNotationRequest()
	if !ok || a.notation.open {
		return
	}
	a.notation = notationDialogState{open: true, tab: tab, view: view, request: request, reading: request.Reading, focus: true}
	a.bumpModals()
}

func (a *application) notationDialog() {
	c := ui.Current()
	s := &a.notation
	if !s.open {
		return
	}
	if !a.hasTab(s.tab) {
		*s = notationDialogState{}
		return
	}
	colors := portalColors()
	size := c.Size()
	title, label := "ルビ", "ルビを追加"
	if s.request.Direction {
		title, label = "行指示", "行指示を選択"
	}
	closeDialog := func() {
		tab, view := s.tab, s.view
		*s = notationDialogState{}
		if a.dialogEditorAvailable(tab, view) {
			view.Focus()
		}
		a.bumpModals()
	}
	openSig := bindDialogOpen(&s.open, closeDialog)
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Hex("#000000").Alpha(.32)))
		panel.Key("notation dialog").Label(label).Style(
			style.Width(440),
			style.MaxWidth(func() float32 { return max(0, size.Get().Width-48) }),
			style.MaxHeight(func() float32 { return max(0, size.Get().Height-32) }),
			style.Background(colors.band),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Radius(10), style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Color: style.Hex("#000000").Alpha(.32)}),
		)
		ui.Row().Style(style.Height(46), style.Padding(0, 14, 0, 14), style.Align(style.Center), style.Background(colors.page), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(title).Style(style.Grow(1), style.FontSize(15), style.FontWeight(650)).Role(ui.RoleHeading)
			closeButton := panelButton("閉じる", 28, 28, false).Style(style.Radius(6))
			closeButton.Children(func() { panelIcon("close", 14, style.Palette.TextMuted) })
			closeButton.OnClick(closeDialog)
		})
		syntax := func(text string) {
			ui.Column().Style(style.Padding(7, 9, 7, 9), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(5), style.Background(style.Hex("#000000").Alpha(.14))).Children(func() {
				ui.Text(text).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
		}
		ui.Column().Style(style.Padding(14), style.Gap(12)).Children(func() {
			if s.request.Direction {
				for _, option := range directionOptions {
					opt := option
					choice := ui.ButtonBase().Role(ui.RoleButton).Label(opt.label).Description(opt.description).
						Style(
							style.MinHeight(50), style.Padding(8, 10, 8, 10), style.Gap(3),
							style.BorderWidth(1), style.BorderColor(style.Palette.Border),
							style.Radius(6), style.Width(style.Fill),
							style.Hover(style.Background(colors.cardHover)),
						)
					choice.Children(func() {
						ui.Column().Style(style.Gap(3), style.Width(style.Fill)).Children(func() {
							ui.Text(opt.label).Style(style.FontSize(13), style.FontWeight(700)).Role(ui.RoleNone)
							ui.Text(opt.description).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
						})
					})
					choice.OnClick(func() {
						if a.notationTarget() {
							s.view.ApplyDirection(s.request.From, s.request.To, opt.value)
						}
						closeDialog()
					})
				}
				syntax("[(al:start|center|end)]")
				ui.Row().Style(style.Justify(style.End)).Children(func() {
					setupButton(colors, "キャンセル", false, false).Style(style.MinWidth(88)).OnClick(closeDialog)
				})
			} else {
				targetSig := ui.NewSignal(s.request.Text)
				errSig := bindField(&s.err)
				readingSig := bindField(&s.reading, func() {
					if errSig.Peek() != "" {
						errSig.Set("")
					}
				})
				submitRuby := func() {
					if !a.notationTarget() {
						closeDialog()
						return
					}
					err, done := s.view.ApplyRuby(s.request.From, s.request.To, s.reading)
					if done {
						closeDialog()
						return
					}
					errSig.Set(err)
				}
				ui.Text("対象").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.TextInput(targetSig).ReadOnly(true).Key("ruby target").Label("対象").Style(style.Width(style.Fill))
				ui.Text("ルビ").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				field := ui.TextInput(readingSig).Placeholder("読みを入力").OnSubmit(submitRuby)
				field.Key("ruby reading").Label("ルビ").Style(style.Width(style.Fill)).AutoFocus()
				if s.focus {
					s.focus = false
					field.SetTextSelection(0, len([]rune(s.reading)))
				}
				syntax("[本文(rb,ルビ)]")
				ui.Show(func() bool { return errSig.Get() != "" }, func() {
					ui.Text(errSig).Style(style.FontSize(12), style.TextColor(style.Palette.Danger)).Role(ui.RoleAlert)
				})
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					setupButton(colors, "キャンセル", false, false).Style(style.MinWidth(88)).OnClick(closeDialog)
					setupButton(colors, "反映", false, true).Style(style.MinWidth(88)).OnClick(submitRuby)
				})
			}
		})
	})
}

func (a *application) dialogEditorAvailable(tab *manuscriptTab, view *editor.Editor) bool {
	if view == tab.editor {
		return tab == a.active
	}
	for _, r := range a.references {
		if r.tab == tab && r.view == view && r.panel.status == panelOpen {
			return true
		}
	}
	return false
}

func (a *application) notationTarget() bool {
	return a.dialogEditorAvailable(a.notation.tab, a.notation.view)
}
