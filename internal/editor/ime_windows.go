package editor

import (
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/vertical"
)

func (e *Editor) imeTextRange(text ui.TextSnapshot, request ui.TextInputRange) ui.TextInputRange {
	a, b := e.doc.Range()
	if e.marked != nil || a == b {
		return request
	}
	selection := document.UTF16Range(text, a, b)
	if request.Start > selection.Start || request.End < selection.End || request == selection {
		return request
	}
	// Give Windows reconversion the selected text and local context. MyGo
	// takes the base offset from the returned range when it maps a replacement.
	const contextUnits = 64
	first, _ := text.LineRange(text.LineAt(a))
	_, last := text.LineRange(text.LineAt(b - 1))
	return ui.TextInputRange{
		Start: max(request.Start, text.UTF16Offset(first), selection.Start-contextUnits),
		End:   min(request.End, text.UTF16Offset(max(b, last)), selection.End+contextUnits),
	}
}

func (e *Editor) imeCaretBounds(text ui.TextSnapshot, _ ui.Rect, col, row int) ui.Rect {
	m := e.marked
	g := e.geometry
	start, end := e.doc.Range()
	if m != nil {
		start, end = m.start, m.end
		// A mark ending at a wrap belongs to the preceding display line.
		if e.doc.Caret == end {
			col, row = e.layout.Locate(text, vertical.Position{Index: m.end, Upstream: true})
		}
	}
	cell := g.Cell(col, row)
	if g.Horizontal {
		if start < end {
			column := e.layout.Column(text, col)
			for i, entry := range column.Cells {
				if !entry.Spacer && column.LineStart+entry.Start < end && start < column.LineStart+entry.End {
					cell = g.Cell(col, i)
					break
				}
			}
		}
		return ui.Rect{
			X: max(0, min(cell.X, g.Width-1)),
			Y: max(0, min(cell.Y+cell.H-1, g.Height-1)),
			W: 1, H: 1,
		}
	}
	right, top, bottom := cell.X+cell.W, cell.Y, cell.Y
	if start < end {
		right, top, bottom = e.imeVerticalExtent(text, start, end, right, top)
		bottom += 4
	}
	// MyGo puts the IMM32 candidate at (X, Y+H). Use the lower right of
	// the visible conversion range, including its first column at a wrap.
	bottom = max(1, min(bottom, g.Height))
	y := max(0, min(top, bottom-1))
	return ui.Rect{
		X: max(0, min(right+4, g.Width-1)),
		Y: y,
		W: 1, H: bottom - y,
	}
}

func (e *Editor) imeVerticalExtent(text ui.TextSnapshot, start, end int, right, top float32) (float32, float32, float32) {
	g := e.geometry
	viewport := ui.Rect{W: g.Width, H: g.Height}
	first, last := g.Visible(viewport, e.layout.Columns())
	startCol, _ := e.layout.LocateStart(text, start)
	endCol, _ := e.layout.Locate(text, vertical.Position{Index: end, Upstream: true})
	first, last = max(first, startCol), min(last, endCol+1)
	if g.Paged {
		pageFirst, pageEnd := e.pages.lineRange()
		// A second column restarts at the same block coordinate. The single
		// flow's visible range can omit it, so intersect its cells below.
		first, last = max(startCol, pageFirst), min(endCol+1, pageEnd)
	}
	bottom := top
	for col := first; col < last; col++ {
		column := e.layout.Column(text, col)
		for row, entry := range column.Cells {
			if entry.Spacer || column.LineStart+entry.Start >= end || column.LineStart+entry.End <= start {
				continue
			}
			cell := vertical.Intersect(g.Cell(col, row), viewport)
			if cell.W > 0 && cell.H > 0 {
				right, top, bottom = max(right, cell.X+cell.W), min(top, cell.Y), max(bottom, cell.Y+cell.H)
			}
		}
	}
	return right, top, bottom
}
