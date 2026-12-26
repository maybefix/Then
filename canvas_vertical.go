package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
)

// canvasCardEditor shows a vertical card's text with the body's vertical
// typesetting (internal/vertical through internal/editor): kinsoku, Latin
// turned as text-orientation: mixed, punctuation set in its place. The card
// keeps one per card while it shows.
type canvasCardEditor struct {
	editor     *editor.Editor
	text, font string
	used       bool
}

const canvasCardPlaceholder = "アイデアを書く…"

func (v *canvasViewState) cardEditor(id, text, font string) *canvasCardEditor {
	if v.cardEditors == nil {
		v.cardEditors = map[string]*canvasCardEditor{}
	}
	ce := v.cardEditors[id]
	if ce == nil {
		ce = &canvasCardEditor{editor: editor.New(text, font, 14), text: text, font: font}
		ce.editor.SetPassive(true)
		ce.editor.SetTransparentBackground(true)
		ce.editor.SetPlaceholder(canvasCardPlaceholder)
		// The card's own 12 DIPs pad it, so the text starts at the edge.
		ce.editor.SetViewOptions(editor.ViewOptions{LineHeight: 1.55, Measure: 1, BlockInset: .01})
		v.cardEditors[id] = ce
	}
	if ce.font != font {
		ce.font = font
		ce.editor.SetFont(font, 14)
	}
	if ce.text != text && ce.editor.Text().String() != text {
		ce.editor.Load(text)
	}
	ce.text, ce.used = text, true
	return ce
}

// pruneCardEditors drops the editors of cards no longer shown vertical.
func (v *canvasViewState) pruneCardEditors() {
	for id, ce := range v.cardEditors {
		if !ce.used {
			delete(v.cardEditors, id)
		}
		ce.used = false
	}
}

// canvasVerticalText shows the text of a vertical card. Outside edit mode,
// DisplayView renders the typeset text non-interactively so presses, drags,
// and double-clicks go to the card just as they do on a horizontal card.
func (a *application) canvasVerticalText(id, text, font string, editing bool) *canvasCardEditor {
	ce := a.home.view.cardEditor(id, text, font)
	ce.editor.SetMenuStyle(a.contextMenuStyle)
	if !editing {
		ce.editor.OnChange = nil
		if ce.editor.Text().String() != text {
			ce.editor.Load(text)
		}
	}
	area := ui.Box().Key("vertical text").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	if !editing {
		area.PassThrough(true)
	}
	area.Children(func() {
		if editing {
			ce.editor.View(false)
		} else {
			ce.editor.DisplayView()
		}
	})
	return ce
}
