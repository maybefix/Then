package editor

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/vertical"
)

// InsertTable replaces the current selection with a Markdown table and
// selects its first heading for immediate editing.
func (e *Editor) InsertTable(columns, rows int) {
	if e.Composing() || columns < 1 || columns > 10 || rows < 1 || rows > 20 {
		return
	}
	text := e.Text()
	from, to := e.doc.Range()
	before := text.Slice(max(0, from-2), from)
	after := text.Slice(to, min(text.Len(), to+2))
	prefix, suffix := "\n\n", "\n\n"
	switch {
	case before == "" || strings.HasSuffix(before, "\n\n"):
		prefix = ""
	case strings.HasSuffix(before, "\n"):
		prefix = "\n"
	}
	switch {
	case strings.HasPrefix(after, "\n\n"):
		suffix = ""
	case strings.HasPrefix(after, "\n"):
		suffix = "\n"
	}
	var table strings.Builder
	table.WriteString(prefix)
	table.WriteByte('|')
	for i := 1; i <= columns; i++ {
		fmt.Fprintf(&table, "見出し%d|", i)
	}
	table.WriteString("\n|")
	table.WriteString(strings.Repeat("---|", columns))
	for i := 0; i < rows; i++ {
		table.WriteByte('\n')
		table.WriteString(strings.Repeat("|", columns+1))
	}
	table.WriteString(suffix)
	at := from + len(prefix) + 1
	e.editTable(from, to, table.String(), document.Selection{Anchor: at, Caret: at + utf8.RuneCountInString("見出し1")})
}

func (e *Editor) tableSelection() vertical.Position {
	pos := e.caretPosition()
	if from, to := e.doc.Range(); from != to {
		pos = vertical.Position{Index: from}
	}
	return pos
}

func (e *Editor) TableColumn() (int, bool) {
	column, _, _, ok := e.layout.TableColumnAt(e.Text(), e.tableSelection())
	return column + 1, ok
}

// AlignTableColumn rewrites only the current column's rule marker.
func (e *Editor) AlignTableColumn(alignment string) {
	if e.Composing() {
		return
	}
	text, pos := e.Text(), e.tableSelection()
	_, from, to, ok := e.layout.TableColumnAt(text, pos)
	if !ok {
		return
	}
	dashes := strings.ReplaceAll(text.Slice(from, to), ":", "")
	var marker string
	switch alignment {
	case "start":
		marker = ":" + dashes
	case "center":
		marker = ":" + dashes + ":"
	case "end":
		marker = dashes + ":"
	default:
		return
	}
	caret := pos.Index
	if caret >= to {
		caret += len(marker) - (to - from)
	} else if caret > from {
		caret = from
	}
	e.editTable(from, to, marker, document.Selection{Anchor: caret, Caret: caret})
	e.tableColumn = pos.TableColumn
	e.reveal()
}

func (e *Editor) editTable(from, to int, value string, selection document.Selection) {
	begin, before := metrics.Now(), e.doc.State()
	e.pending = nil
	change, changed := e.doc.Replace(from, to, value)
	e.doc.Selection = selection
	e.tableColumn = 0
	if changed {
		e.doc.Record(before, change)
	}
	e.changed(begin, change, changed)
	e.Focus()
}
