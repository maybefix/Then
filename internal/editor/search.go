package editor

import (
	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/vertical"
)

// SelectMatch keeps the caret at the start so a long match is revealed from
// its first line. It uses the same selection and scroll state as manual movement.
func (e *Editor) SelectMatch(match document.Match) {
	e.pending = nil
	e.preferredOffset = -1
	e.doc.Anchor = match.End
	e.move(vertical.Position{Index: match.Start}, true, true)
	e.revealAfterResize = true
}

func (e *Editor) ReplaceSearchMatch(match document.Match, replacement string) {
	e.replaceSearch(match, replacement, -1)
}

// ReplaceSearchBody commits one undo transaction, keeping the caret in the
// unchanged prefix/suffix or clamping it within the changed span.
func (e *Editor) ReplaceSearchBody(value string) {
	old := []rune(e.Text().String())
	next := []rune(document.Normalize(value))
	first, end, nextEnd := 0, len(old), len(next)
	for first < min(end, nextEnd) && old[first] == next[first] {
		first++
	}
	for end > first && nextEnd > first && old[end-1] == next[nextEnd-1] {
		end--
		nextEnd--
	}
	caret := e.doc.Caret
	if caret > first && caret >= end {
		caret += nextEnd - end
	} else if caret > first {
		caret = min(caret, nextEnd)
	}
	e.replaceSearch(document.Match{Start: first, End: end}, string(next[first:nextEnd]), caret)
}

func (e *Editor) replaceSearch(match document.Match, replacement string, caret int) {
	replacement = document.Normalize(replacement)
	if e.marked != nil || e.Text().Slice(match.Start, match.End) == replacement {
		return
	}
	start := metrics.Now()
	e.pending = nil
	before := e.doc.State()
	change, changed := e.doc.Replace(match.Start, match.End, replacement)
	e.tableColumn = 0
	if caret >= 0 {
		e.doc.Selection = document.Selection{Anchor: caret, Caret: caret}
	}
	e.doc.Record(before, change)
	e.changed(start, change, changed)
}
