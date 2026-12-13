package editor

import (
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/vertical"
)

var _ ui.TextInputClient = (*Editor)(nil)

type composition struct {
	base        document.State
	tableColumn int
	start, end  int
	change      document.Change
	changed     bool
}

func (e *Editor) firstCellInput(start, end int, value string) (int, int, string, string) {
	if e.marked == nil && start == end && start == e.doc.Caret && value != "" {
		return e.layout.EmptyTableEdit(e.Text(), e.caretPosition())
	}
	return start, end, "", ""
}

func (e *Editor) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	text := e.Text()
	r = e.imeTextRange(text, r)
	a, b := document.RuneRange(text, r)
	return text.Slice(a, b), document.UTF16Range(text, a, b)
}

func (e *Editor) Selection() ui.TextInputSelection {
	a, b := e.doc.Range()
	return ui.TextInputSelection{Range: document.UTF16Range(e.Text(), a, b), Reversed: e.doc.Caret < e.doc.Anchor}
}

func (e *Editor) MarkedRange() (ui.TextInputRange, bool) {
	if e.marked == nil {
		return ui.TextInputRange{}, false
	}
	return document.UTF16Range(e.Text(), e.marked.start, e.marked.end), true
}

func (e *Editor) target(r *ui.TextInputRange) (int, int) {
	if r != nil {
		return document.RuneRange(e.Text(), *r)
	}
	if e.marked != nil {
		return e.marked.start, e.marked.end
	}
	return e.doc.Range()
}

func (m *composition) add(c document.Change, changed bool) {
	if !changed {
		return
	}
	if m.changed {
		c = m.change.Then(c)
	}
	m.change, m.changed = c, true
}

func (e *Editor) SetMarkedText(r *ui.TextInputRange, value string, selected ui.TextInputRange) {
	e.claimSelection()
	e.pending = nil
	if value == "" {
		e.cancelComposition()
		return
	}
	begin := metrics.Now()
	start, end := e.target(r)
	value = document.Normalize(value)
	start, end, prefix, suffix := e.firstCellInput(start, end, value)
	if e.marked == nil {
		e.marked = &composition{base: e.doc.State(), tableColumn: e.tableColumn}
	}
	m := e.marked
	change, changed := e.doc.Replace(start, end, prefix+value+suffix)
	e.tableColumn = 0
	m.add(change, changed)
	start += len(prefix) // Markdown pipes are ASCII.
	m.start, m.end = start, start+utf8.RuneCountInString(value)
	snapshot := e.Text()
	offset := snapshot.UTF16Offset(start)
	n := snapshot.UTF16Offset(m.end) - offset
	selected.Start = max(0, min(selected.Start, n)) + offset
	selected.End = max(0, min(selected.End, n)) + offset
	a, b := document.RuneRange(snapshot, selected)
	e.doc.Selection = document.Selection{Anchor: a, Caret: b}
	e.changed(begin, change, changed)
}

// InsertText applies an explicit editor command as its own undo step.
func (e *Editor) InsertText(selection ui.TextInputRange, value string) {
	if e.Composing() {
		return
	}
	e.pending = nil
	e.ReplaceText(&selection, value)
}

func (e *Editor) ReplaceText(r *ui.TextInputRange, value string) {
	e.claimSelection()
	begin := metrics.Now()
	start, end := e.target(r)
	amend := r != nil && e.pending != nil && *r == *e.pending
	e.pending = nil
	before := e.doc.State()
	var prefix, suffix string
	if !amend {
		start, end, prefix, suffix = e.firstCellInput(start, end, value)
	}
	change, changed := e.doc.Replace(start, end, prefix+value+suffix)
	e.doc.Caret -= len(suffix)
	e.doc.Anchor = e.doc.Caret
	e.tableColumn = 0
	switch m := e.marked; {
	case m != nil:
		m.add(change, changed)
		if m.changed {
			e.doc.Record(m.base, m.change)
		}
		e.marked = nil
	case changed && amend:
		e.doc.Amend(change)
	case changed:
		e.doc.Record(before, change)
	}
	e.changed(begin, change, changed)
	if changed {
		e.armLinkSuggest(value)
	}
}

func (e *Editor) UnmarkText() {
	if m := e.marked; m != nil {
		begin := metrics.Now()
		e.marked = nil
		if m.changed {
			r := document.UTF16Range(e.Text(), m.start, m.end)
			e.pending = &r
			e.doc.Record(m.base, m.change)
		}
		e.changed(begin, document.Change{}, false)
		if m.changed {
			e.armLinkSuggest(e.Text().Slice(m.start, m.end))
		}
	}
}

func (e *Editor) cancelComposition() {
	if m := e.marked; m != nil {
		begin := metrics.Now()
		e.marked = nil
		e.doc.Restore(m.base)
		e.tableColumn = m.tableColumn
		e.changed(begin, m.change.Reverse(), m.changed)
	}
}

func (e *Editor) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	text := e.Text()
	a, b := document.RuneRange(text, r)
	var col, row int
	switch {
	case a < b:
		col, row = e.layout.LocateStart(text, a)
	case a == e.doc.Caret:
		col, row = e.caret()
	default:
		col, row = e.layout.Locate(text, vertical.Position{Index: a})
	}
	if e.geometry.Paged {
		first, end := e.pages.lineRange()
		if col < first || col >= end {
			return ui.Rect{}, r, false
		}
	}
	bounds := e.geometry.Caret(col, row)
	actual := document.UTF16Range(text, a, a)
	if a < b {
		column := e.layout.Column(text, col)
		first := row
		if first < len(column.Cells) {
			last := first
			for last+1 < len(column.Cells) && !column.Cells[last+1].Spacer && column.LineStart+column.Cells[last+1].Start < b {
				last++
			}
			bounds = e.geometry.Cell(col, first)
			tail := e.geometry.Cell(col, last)
			if e.geometry.Horizontal {
				bounds.W = tail.X - bounds.X + tail.W
			} else {
				bounds.H = tail.Y - bounds.Y + tail.H
			}
			actual = document.UTF16Range(text, column.LineStart+column.Cells[first].Start, column.LineStart+column.Cells[last].End)
		} else if column.Newline {
			bounds = e.geometry.Cell(col, row)
			actual = document.UTF16Range(text, a, min(b, a+1))
		}
	}
	viewport := ui.Rect{W: e.geometry.Width, H: e.geometry.Height}
	bounds = vertical.Intersect(bounds, viewport)
	visible := bounds.W > 0 && bounds.H > 0
	if visible && r.Start == r.End && a == e.doc.Caret {
		bounds = e.imeCaretBounds(text, bounds, col, row)
	}
	return bounds, actual, visible
}

func (e *Editor) IndexForPoint(p ui.Point) (int, bool) {
	if p.X < 0 || p.Y < 0 || p.X >= e.geometry.Width || p.Y >= e.geometry.Height {
		return 0, false
	}
	return e.Text().UTF16Offset(e.positionAt(p.X, p.Y).Index), true
}
