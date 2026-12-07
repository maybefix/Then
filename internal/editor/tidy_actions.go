package editor

import (
	"fmt"
	"strings"

	"thennative/internal/notation"
)

// TidyRequest asks the app for Then's 原稿を整える dialog on the text as it
// was: First..Last are the lines a range touches, Selection false without
// one.
type TidyRequest struct {
	Text        string
	Selection   bool
	First, Last int
}

// TakeTidyRequest returns, once, the dialog the last command asked for.
func (e *Editor) TakeTidyRequest() (TidyRequest, bool) {
	request := e.tidyRequest
	e.tidyRequest = nil
	if request == nil {
		return TidyRequest{}, false
	}
	return *request, true
}

// RequestTidy is 原稿を整える… (App.tsx's openManuscriptTidy).
func (e *Editor) RequestTidy() {
	if e.Composing() {
		return
	}
	text := e.Text().String()
	request := &TidyRequest{Text: text}
	a, b := e.doc.Range()
	if a != b {
		r := []rune(text)
		lineAt := func(offset int) int { return strings.Count(string(r[:offset]), "\n") }
		request.Selection = true
		request.First = lineAt(a)
		// A range ending at the head of a line leaves that line out.
		last := lineAt(b)
		if r[b-1] == '\n' {
			last--
		}
		request.Last = max(request.First, last)
	}
	e.tidyRequest = request
	if e.OnRequest != nil {
		e.OnRequest()
	}
}

// ApplyTidy is the dialog's 整える: before is the text it opened on.
func (e *Editor) ApplyTidy(before string, result notation.TidyResult) {
	if e.Composing() {
		return
	}
	current := e.Text().String()
	if current != before {
		e.setNotice("本文が変わったため、整えませんでした")
		return
	}
	caret := notation.MapOffset(current, result.Text, e.doc.Caret)
	from, to, insert := notation.TextChange(current, result.Text)
	e.applyFormat(notation.Edit{From: from, To: to, Insert: insert, Anchor: caret, Caret: caret})
	var parts []string
	if result.Indented > 0 {
		parts = append(parts, fmt.Sprintf("字下げ%d行", result.Indented))
	}
	if result.Spaced > 0 {
		parts = append(parts, fmt.Sprintf("空き%dか所", result.Spaced))
	}
	e.setNotice("原稿を整えました（" + strings.Join(parts, "・") + "）")
}
