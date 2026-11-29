package editor

import (
	"github.com/egoist/mygo/ui"
	"thennative/internal/vertical"
)

func (e *Editor) imeCaretBounds(text ui.TextSnapshot, _ ui.Rect, col, row int) ui.Rect {
	m := e.marked
	composing := m != nil && m.start <= e.doc.Caret && e.doc.Caret <= m.end
	g := e.geometry
	var markBottom float32
	if composing {
		// When the mark ends at a wrap, it still belongs to the preceding
		// column. Otherwise align with the first marked row in this column.
		if e.doc.Caret == m.end {
			col, row = e.layout.Locate(text, vertical.Position{Index: m.end, Upstream: true})
		}
		column := e.layout.Column(text, col)
		if column.Table != nil {
			found := false
			for i, cell := range column.Cells {
				if !cell.Spacer && column.LineStart+cell.Start < m.end && m.start < column.LineStart+cell.End {
					if !found {
						row, found = i, true
					}
					tail := g.Cell(col, i)
					markBottom = tail.Y + tail.H
				}
			}
		} else {
			first := max(m.start, column.Start)
			if anchorCol, anchorRow := e.layout.Locate(text, vertical.Position{Index: first}); anchorCol == col {
				row = anchorRow
			}
			end := min(m.end, column.End)
			if endCol, endRow := e.layout.Locate(text, vertical.Position{Index: end, Upstream: true}); endCol == col {
				markBottom = g.Cell(col, endRow).Y
			}
		}
	}

	cell := g.Cell(col, row)
	if g.Horizontal {
		return ui.Rect{
			X: max(0, min(cell.X, g.Width-1)),
			Y: max(0, min(cell.Y+cell.H-1, g.Height-1)),
			W: 1, H: 1,
		}
	}
	// MyGo sends (X, Y+H) to IMM32. Keep the list close to the active
	// column, just past the composition on that column.
	y := cell.Y
	if composing {
		y = max(cell.Y+cell.H, markBottom) + 4
	}
	return ui.Rect{
		X: max(0, min(cell.X+cell.W+4, g.Width-1)),
		Y: max(0, min(y-1, g.Height-1)),
		W: 1, H: 1,
	}
}
