package editor

import "thennative/internal/metrics"

// joinAcrossFoldedComments moves the later line to the end of the earlier
// one, leaving the intervening comment lines after the joined text.
func (e *Editor) joinAcrossFoldedComments(backward bool) bool {
	if !e.layout.HideComments || e.doc.Anchor != e.doc.Caret {
		return false
	}
	text := e.Text()
	line := text.LineAt(e.doc.Caret)
	if from, to := e.layout.CommentGroup(line); from < to {
		return false
	}
	start, end := text.LineRange(line)
	edge, neighbor := end, line+1
	if backward {
		edge, neighbor = start, line-1
	}
	if e.doc.Caret != edge {
		return false
	}
	from, to := e.layout.CommentGroup(neighbor)
	if from == to {
		return false
	}
	earlier, later := line, to
	if backward {
		earlier, later = from-1, line
	}
	if earlier < 0 || later >= text.LineCount() {
		return true
	}

	begin, before := metrics.Now(), e.doc.State()
	_, join := text.LineRange(earlier)
	a, b := text.LineRange(later)
	content := text.Slice(a, b)
	if later+1 == text.LineCount() {
		a--
	} else {
		b++
	}
	change, _ := e.doc.Replace(a, b, "")
	if insert, changed := e.doc.Replace(join, join, content); changed {
		change = change.Then(insert)
	}
	e.doc.Anchor, e.doc.Caret = join, join
	e.tableColumn = 0
	e.doc.Record(before, change)
	e.changed(begin, change, true)
	return true
}

// joinAcrossFoldedFootnotes joins two body lines across folded footnote
// definitions in sidenote mode without mutating the footnote definitions.
func (e *Editor) joinAcrossFoldedFootnotes(backward bool) bool {
	if !e.layout.HideFootnotes || e.doc.Anchor != e.doc.Caret {
		return false
	}
	text := e.Text()
	line := text.LineAt(e.doc.Caret)
	if from, to := e.layout.FootnoteDefGroup(line); from < to {
		return false
	}
	start, end := text.LineRange(line)
	edge, neighbor := end, line+1
	if backward {
		edge, neighbor = start, line-1
	}
	if e.doc.Caret != edge {
		return false
	}
	from, to := e.layout.FootnoteDefGroup(neighbor)
	if from == to {
		return false
	}
	earlier, later := line, to
	if backward {
		earlier, later = from-1, line
	}
	if earlier < 0 || later >= text.LineCount() {
		return true
	}

	begin, before := metrics.Now(), e.doc.State()
	_, join := text.LineRange(earlier)
	a, b := text.LineRange(later)
	content := text.Slice(a, b)
	if later+1 == text.LineCount() {
		a--
	} else {
		b++
	}
	change, _ := e.doc.Replace(a, b, "")
	if insert, changed := e.doc.Replace(join, join, content); changed {
		change = change.Then(insert)
	}
	e.doc.Anchor, e.doc.Caret = join, join
	e.tableColumn = 0
	e.doc.Record(before, change)
	e.changed(begin, change, true)
	return true
}

func (e *Editor) caretBlockPoint() float32 {
	col, row := e.caret()
	r := e.geometry.Caret(col, row)
	return e.geometry.BlockPoint(r.X, r.Y)
}

func (e *Editor) restoreFoldedPageAnchor(index int) {
	text := e.Text()
	if e.layout.HideComments {
		from, to := e.layout.CommentGroup(text.LineAt(index))
		if line := e.CaretLine(); from < to && (line < from || line >= to) {
			switch {
			case to < text.LineCount():
				index, _ = text.LineRange(to)
			case from > 0:
				_, index = text.LineRange(from - 1)
			}
		}
	}
	col, _ := e.layout.LocateStart(text, index)
	e.showPageFor(col)
}
