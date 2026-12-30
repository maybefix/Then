package editor

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/notation"
)

// Then's body formatting commands (editorNotationActions.ts). The same
// methods serve the shortcuts, the context menu and the command palette.

// TakeNotice returns, once, the toast the last command asked for.
func (e *Editor) TakeNotice() string {
	notice := e.notice
	e.notice = ""
	return notice
}

// CanWrapInline reports whether the selection is a non-empty range on one
// line, which ルビ, 縦中横 and 圏点 need.
func (e *Editor) CanWrapInline() bool {
	a, b := e.doc.Range()
	return notation.CanWrapInline(e.Text().String(), a, b)
}

// ToggleBold is Ctrl+B.
func (e *Editor) ToggleBold() {
	if e.Composing() {
		return
	}
	a, b := e.doc.Range()
	edit, ok := notation.ToggleBold(e.Text().String(), a, b)
	if !ok {
		e.setNotice("太字にする単一行の範囲を選択してください")
		return
	}
	e.applyFormat(edit)
}

// ToggleEmphasis is Ctrl+I. From the context menu (menu true) Then goes
// through applyInlineNotation, which words the refusal differently and
// says whether the 圏点 went on or came off.
func (e *Editor) ToggleEmphasis(menu bool) {
	if e.Composing() {
		return
	}
	a, b := e.doc.Range()
	edit, ok := notation.ToggleEmphasis(e.Text().String(), a, b)
	switch {
	case !ok && menu:
		e.setNotice("単一行の範囲を選択してください")
	case !ok:
		e.setNotice("圏点を付ける単一行の範囲を選択してください")
	default:
		e.applyFormat(edit)
		if menu {
			msg := "圏点を反映しました"
			if edit.Removed() {
				msg = "圏点を解除しました"
			}
			e.setNotice(msg)
		}
	}
}

// SetHeading is Ctrl+0…6.
func (e *Editor) SetHeading(level int) {
	if e.Composing() {
		return
	}
	a, b := e.doc.Range()
	e.applyFormat(notation.ApplyHeading(e.Text().String(), a, b, level))
	if level <= 0 {
		e.setNotice("見出しを解除しました")
	} else {
		e.setNotice(fmt.Sprintf("見出し%dを設定しました", level))
	}
}

// ToggleLineComments is Ctrl+/.
func (e *Editor) ToggleLineComments() {
	if e.Composing() {
		return
	}
	a, b := e.doc.Range()
	edit, status := notation.ToggleLineCommentsAt(e.Text().String(), a, b)
	switch status {
	case notation.LineCommentsBlocked:
		e.setNotice("コード内ではコメントにできません（ブロック全体を選ぶとまとめてコメントにできます）")
	case notation.LineCommentsChanged:
		e.applyFormat(edit)
	}
}

func (e *Editor) applyFormat(edit notation.Edit) {
	e.UnmarkText()
	e.preferredOffset = -1
	e.links.suggest = linkSuggest{}
	begin, before := metrics.Now(), e.doc.State()
	e.pending = nil
	change, changed := e.doc.Replace(edit.From, edit.To, edit.Insert)
	e.doc.Selection = document.Selection{Anchor: edit.Anchor, Caret: edit.Caret}
	e.tableColumn = 0
	if changed {
		e.doc.Record(before, change)
	}
	e.changed(begin, change, changed)
	e.reveal()
	e.Focus()
}

// formatKey handles Then's Ctrl+B, Ctrl+I, Ctrl+0…6 and Ctrl+/, which act
// only while the body has focus.
func (e *Editor) formatKey(ev ui.KeyEvent) bool {
	if ev.Mods != ui.Cmd {
		return false
	}
	switch ev.Key {
	case ui.KeyB:
		e.ToggleBold()
	case ui.KeyI:
		e.ToggleEmphasis(false)
	case ui.KeySlash:
		e.ToggleLineComments()
	case ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6:
		e.SetHeading(int(ev.Key - ui.Key0))
	default:
		return false
	}
	return true
}
