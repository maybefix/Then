package editor

import "thennative/internal/notation"

// InsertPageBreak splits the current source line at the caret when needed.
func (e *Editor) InsertPageBreak() {
	if e.Composing() {
		return
	}
	text, at := e.Text(), e.selection().Caret
	start, end := text.LineRange(text.LineAt(at))
	insert := notation.PageBreakMark
	if at > start {
		insert = "\n" + insert
	}
	caret := at + len(insert) + 1
	if at < end || at == text.Len() {
		insert += "\n"
	}
	e.applyFormat(notation.Edit{From: at, To: at, Insert: insert, Anchor: caret, Caret: caret})
}

// Then's ルビ, 縦中横, 記法をクリア and 文章方向 (editorNotationActions.ts),
// from the context menu and the command palette.

// NotationRequest asks the app to open Then's notation dialog for the
// range From..To: ルビ (Direction false) or 文章方向.
type NotationRequest struct {
	Direction bool
	From, To  int
	// Text is the range, shown as the ルビ dialog's 対象; Reading the
	// reading of a ruby already there.
	Text, Reading string
}

// TakeNotationRequest returns, once, the dialog the last command asked
// for.
func (e *Editor) TakeNotationRequest() (NotationRequest, bool) {
	request := e.notationRequest
	e.notationRequest = nil
	if request == nil {
		return NotationRequest{}, false
	}
	return *request, true
}

// RequestRuby is ルビ…: it asks for the dialog, with the reading of a ruby
// the range already is.
func (e *Editor) RequestRuby() {
	if e.Composing() {
		return
	}
	text := e.Text().String()
	a, b := e.doc.Range()
	if !notation.CanWrapInline(text, a, b) {
		e.setNotice("ルビを付ける単一行の範囲を選択してください")
		return
	}
	r := []rune(text)
	request := &NotationRequest{From: a, To: b, Text: string(r[a:b])}
	if ruby, ok := notation.FindRuby(text, a, b); ok {
		request.Reading = ruby.Reading
	}
	e.notationRequest = request
	if e.OnRequest != nil {
		e.OnRequest()
	}
}

// RequestDirection is 文章方向….
func (e *Editor) RequestDirection() {
	if e.Composing() {
		return
	}
	a, b := e.doc.Range()
	e.notationRequest = &NotationRequest{Direction: true, From: a, To: b}
	if e.OnRequest != nil {
		e.OnRequest()
	}
}

// clamp is Then's normalizeSelectionRange on the current text.
func (e *Editor) clamp(from, to int) (string, int, int) {
	text := e.Text().String()
	n := len([]rune(text))
	a := max(0, min(n, min(from, to)))
	return text, a, max(a, min(n, max(from, to)))
}

// ApplyRuby is the ルビ dialog's 反映 on the range it opened for. It
// returns the dialog's error, "" when it may close; a range that no longer
// fits is a toast and keeps the dialog.
func (e *Editor) ApplyRuby(from, to int, reading string) (string, bool) {
	if e.Composing() {
		return "", false
	}
	text, a, b := e.clamp(from, to)
	if !notation.CanWrapInline(text, a, b) {
		e.setNotice("単一行の範囲を選択してください")
		return "", false
	}
	reading = notation.SanitizeArgument(reading)
	if reading == "" {
		return "ルビを入力してください", false
	}
	e.applyFormat(notation.ApplyRuby(text, a, b, reading))
	e.setNotice("ルビを反映しました")
	return "", true
}

// ToggleTcy is 縦中横: on, or off when the range is one already.
func (e *Editor) ToggleTcy() {
	if e.Composing() {
		return
	}
	a, b := e.doc.Range()
	edit, ok := notation.ToggleTcy(e.Text().String(), a, b)
	if !ok {
		e.setNotice("単一行の範囲を選択してください")
		return
	}
	e.applyFormat(edit)
	msg := "縦中横を反映しました"
	if edit.Removed() {
		msg = "縦中横を解除しました"
	}
	e.setNotice(msg)
}

// ClearNotation is 記法をクリア.
func (e *Editor) ClearNotation() {
	if e.Composing() {
		return
	}
	a, b := e.doc.Range()
	edit, ok := notation.ClearNotation(e.Text().String(), a, b)
	if !ok {
		e.setNotice("クリアできる記法がありません")
		return
	}
	e.applyFormat(edit)
	e.setNotice("記法をクリアしました")
}

// ApplyDirection is the 文章方向 dialog's choice (start, center or end) on
// the range it opened for.
func (e *Editor) ApplyDirection(from, to int, direction string) {
	if e.Composing() {
		return
	}
	text, a, b := e.clamp(from, to)
	e.applyFormat(notation.ApplyDirection(text, a, b, direction))
	e.setNotice("文章方向を反映しました")
}
