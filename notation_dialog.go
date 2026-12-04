package main

import (
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
)

// Then's notation dialog (App.tsx's notationModal): ルビ asks for the
// reading, 文章方向 for the alignment of the lines.
type notationDialogState struct {
	open    bool
	tab     *manuscriptTab
	request editor.NotationRequest
	reading string
	err     string
	field   ui.Handle
}

var directionOptions = []struct{ value, label, description string }{
	{"start", "行頭", "対象行の文末に行頭揃え指示を付けます"},
	{"center", "中央", "対象行の文末に中央揃え指示を付けます"},
	{"end", "行末", "対象行の文末に行末揃え指示を付けます"},
}

// takeNotationRequests opens the dialog an editor command asked for.
func (a *application) takeNotationRequests() {
	for _, tab := range a.allTrackedTabs() {
		request, ok := tab.editor.TakeNotationRequest()
		if !ok || a.notation.open {
			continue
		}
		a.notation = notationDialogState{open: true, tab: tab, request: request, reading: request.Reading}
		// Then's reading field selects its text on focus.
		a.notation.field.SelectAll()
	}
}

func (a *application) notationDialog(c *ui.Context) {
	s := &a.notation
	if !s.open {
		return
	}
	if !a.hasTab(s.tab) {
		*s = notationDialogState{}
		return
	}
	t, colors := c.Theme(), portalColors(c)
	width, height := c.Size()
	title, label := "ルビ", "ルビを追加"
	if s.request.Direction {
		title, label = "行指示", "行指示を選択"
	}
	open, done := true, false
	ui.DialogBase(c.Key("notation dialog"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label(label).Width(440).MaxWidth(max(0, width-48)).MaxHeight(max(0, height-32)).
			Background(colors.band).Border(1, t.Border).Radius(10).Clip().Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.32))
		ui.Row(c).Height(46).Padding(0, 14, 0, 14).AlignItems(ui.Center).Background(colors.page).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, title).Grow(1).FontSize(15).FontWeight(650).Role(ui.RoleHeading)
			closeButton := panelButton(c, "閉じる", 28, 28, false).Radius(6)
			closeButton.Children(func() { panelIcon(c, "close", 14, t.TextMuted) })
			if closeButton.Clicked() {
				open = false
			}
		})
		syntax := func(text string) {
			ui.Column(c).Padding(7, 9, 7, 9).Border(1, t.Border).Radius(5).Background(ui.Hex("#000000").Alpha(.14)).Children(func() {
				ui.Text(c, text).FontSize(12).TextColor(t.TextMuted)
			})
		}
		ui.Column(c).Padding(14).Gap(12).Children(func() {
			if s.request.Direction {
				for _, option := range directionOptions {
					choice := ui.ButtonBase(c).Role(ui.RoleButton).Label(option.label).Description(option.description).
						MinHeight(50).Padding(8, 10, 8, 10).Gap(3).Border(1, t.Border).Radius(6).FillWidth()
					if choice.Hovered() {
						choice.Background(colors.cardHover)
					}
					choice.Children(func() {
						ui.Column(c).Gap(3).FillWidth().Children(func() {
							ui.Text(c, option.label).FontSize(13).FontWeight(700).Role(ui.RoleNone)
							ui.Text(c, option.description).FontSize(11).TextColor(t.TextMuted).Role(ui.RoleNone)
						})
					})
					if choice.Clicked() && a.notationTarget() {
						s.tab.editor.ApplyDirection(s.request.From, s.request.To, option.value)
						done = true
					}
				}
				syntax("[(al:start|center|end)]")
				ui.Row(c).Justify(ui.End).Children(func() {
					if setupButton(c, colors, "キャンセル", false, false).MinWidth(88).Clicked() {
						open = false
					}
				})
			} else {
				target := s.request.Text
				ui.Text(c, "対象").FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c.Key("ruby target"), &target).Label("対象").ReadOnly(true).FillWidth()
				ui.Text(c, "ルビ").FontSize(12).TextColor(t.TextMuted)
				field := ui.TextInput(c.Key("ruby reading"), &s.reading).Label("ルビ").
					Placeholder("読みを入力").FillWidth().Bind(&s.field)
				if field.Changed() {
					s.err = ""
				}
				syntax("[本文(rb,ルビ)]")
				if s.err != "" {
					ui.Text(c, s.err).FontSize(12).TextColor(t.Danger).Role(ui.RoleAlert)
				}
				submit := field.Submitted()
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					if setupButton(c, colors, "キャンセル", false, false).MinWidth(88).Clicked() {
						open = false
					}
					if setupButton(c, colors, "反映", false, true).MinWidth(88).Clicked() {
						submit = true
					}
				})
				if submit && a.notationTarget() {
					s.err, done = s.tab.editor.ApplyRuby(s.request.From, s.request.To, s.reading)
				}
			}
		})
	})
	if done || !open || !s.open {
		tab := s.tab
		*s = notationDialogState{}
		if tab == a.active {
			tab.editor.Focus()
		}
	}
}

// notationTarget switches to the dialog's tab, as Then's dialog acts on
// the editor it opened from.
func (a *application) notationTarget() bool {
	if a.notation.tab != a.active {
		a.notation.open = false
		return false
	}
	return true
}
