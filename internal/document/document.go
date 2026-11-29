// Package document owns the text, selection and committed undo transactions.
package document

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type Selection struct{ Anchor, Caret int }

func (s Selection) Range() (int, int) {
	return min(s.Anchor, s.Caret), max(s.Anchor, s.Caret)
}

// Change describes a splice in the paragraph cache. Counts include the
// paragraphs on either side of any inserted or removed newline.
type Change struct{ First, Old, New int }

func (c Change) Reverse() Change { return Change{c.First, c.New, c.Old} }

// Then combines a splice and a subsequent splice in the resulting document.
func (c Change) Then(next Change) Change {
	first := min(c.First, next.First)
	end := max(c.First+c.New, next.First+next.Old)
	return Change{first, end - first + c.Old - c.New, end - first + next.New - next.Old}
}

type State struct {
	Text ui.TextSnapshot
	Selection
	id uint64
}

type transaction struct {
	before, after State
	change        Change
}

type Document struct {
	buffer *ui.TextBuffer
	Selection
	undo, redo      []transaction
	id, next, saved uint64
}

func New(text string) *Document { return &Document{buffer: ui.NewTextBuffer(Normalize(text))} }

func Normalize(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func (d *Document) Text() ui.TextSnapshot { return d.buffer.Snapshot() }
func (d *Document) State() State          { return State{d.Text(), d.Selection, d.id} }
func (d *Document) Dirty() bool           { return d.id != d.saved }
func (d *Document) MarkSaved()            { d.saved = d.id }

// Revision names the current text; undo and redo return to earlier names.
func (d *Document) Revision() uint64 { return d.id }

// Rename gives the text and every state in its history new names. It is for
// a change outside the text, as Then's front matter, after which none of
// them is what was saved; undo and redo still return to their states.
func (d *Document) Rename() {
	names := map[uint64]uint64{}
	rename := func(id *uint64) {
		next, ok := names[*id]
		if !ok {
			d.next++
			next = d.next
			names[*id] = next
		}
		*id = next
	}
	rename(&d.id)
	for _, list := range [][]transaction{d.undo, d.redo} {
		for i := range list {
			rename(&list[i].before.id)
			rename(&list[i].after.id)
		}
	}
}

// MarkSavedAt records that the text of revision was written.
func (d *Document) MarkSavedAt(revision uint64) { d.saved = revision }
func (d *Document) CanUndo() bool               { return len(d.undo) > 0 }
func (d *Document) CanRedo() bool               { return len(d.redo) > 0 }

func (d *Document) Restore(s State) {
	d.buffer.Restore(s.Text)
	d.Selection, d.id = s.Selection, s.id
}

// Replace mutates the working buffer. The caller decides when to record it,
// so multiple preedit updates can be committed as a single transaction.
func (d *Document) Replace(start, end int, text string) (Change, bool) {
	old := d.Text()
	a, b := min(start, end), max(start, end)
	start, end = max(0, min(a, old.Len())), max(0, min(b, old.Len()))
	text = Normalize(text)
	caret := start + utf8.RuneCountInString(text)
	d.Selection = Selection{caret, caret}
	if old.Slice(start, end) == text {
		return Change{}, false
	}
	first := old.LineAt(start)
	d.buffer.Replace(start, end, text)
	return Change{first, old.LineAt(end) - first + 1, strings.Count(text, "\n") + 1}, true
}

func (d *Document) Record(before State, c Change) {
	d.next++
	d.id = d.next
	d.undo = append(d.undo, transaction{before, d.State(), c})
	if len(d.undo) > 256 {
		copy(d.undo, d.undo[1:])
		d.undo[256] = transaction{}
		d.undo = d.undo[:256]
	}
	d.redo = nil
}

// Amend joins an IME result that follows an unmark callback to its transaction.
func (d *Document) Amend(c Change) {
	t := &d.undo[len(d.undo)-1]
	t.change = t.change.Then(c)
	t.after = d.State()
}

func (d *Document) Undo() (Change, bool) {
	if len(d.undo) == 0 {
		return Change{}, false
	}
	last := len(d.undo) - 1
	t := d.undo[last]
	d.undo[last] = transaction{}
	d.undo = d.undo[:last]
	d.redo = append(d.redo, t)
	d.Restore(t.before)
	return t.change.Reverse(), true
}

func (d *Document) Redo() (Change, bool) {
	if len(d.redo) == 0 {
		return Change{}, false
	}
	last := len(d.redo) - 1
	t := d.redo[last]
	d.redo[last] = transaction{}
	d.redo = d.redo[:last]
	d.undo = append(d.undo, t)
	d.Restore(t.after)
	return t.change, true
}

func UTF16Range(text ui.TextSnapshot, a, b int) ui.TextInputRange {
	return ui.TextInputRange{Start: text.UTF16Offset(a), End: text.UTF16Offset(b)}
}

// RuneRange expands nonempty ranges through a partial surrogate pair and
// snaps a collapsed range inside a pair to its beginning.
func RuneRange(text ui.TextSnapshot, r ui.TextInputRange) (int, int) {
	lo, hi := min(r.Start, r.End), max(r.Start, r.End)
	a, b := text.RuneOffset(lo), text.RuneOffset(hi)
	if hi > lo && b < text.Len() && text.UTF16Offset(b) < hi {
		b++
	}
	return a, b
}
