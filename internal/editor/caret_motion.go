package editor

import (
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/vertical"
)

const caretDuration = 80 * time.Millisecond

// Only the painted caret moves. IME and hit testing always use the real position.
type caretMotion struct {
	valid    bool
	revision uint64
	geometry vertical.Geometry
	col, row int
	start    time.Time
	dx, dy   float32
}

func (m *caretMotion) frame(now time.Time, g vertical.Geometry, rev uint64, col, row int) (ui.Rect, bool) {
	target := g.Caret(col, row)
	shape := g
	shape.Scroll = 0 // Follow scrolling in document coordinates.
	// A previous row on the same line is still addressable after typing.
	typing := m.col == col && row >= m.row && row-m.row <= 4
	if !m.valid || m.revision != rev && !typing || m.geometry != shape {
		*m = caretMotion{valid: true, revision: rev, geometry: shape, col: col, row: row}
		return target, false
	}
	m.revision = rev
	left := max(0, 1-float32(now.Sub(m.start))/float32(caretDuration))
	weight := left * left * left
	if m.col != col || m.row != row {
		// Retarget from the current interpolated point during key repeat.
		prev := g.Caret(m.col, m.row)
		m.dx = prev.X + m.dx*weight - target.X
		m.dy = prev.Y + m.dy*weight - target.Y
		m.col, m.row, m.start = col, row, now
		weight = 1
		if m.dx*m.dx+m.dy*m.dy > 64*g.Size*g.Size {
			m.dx, m.dy = 0, 0
		}
	}
	if weight == 0 || m.dx == 0 && m.dy == 0 {
		return target, false
	}
	target.X += m.dx * weight
	target.Y += m.dy * weight
	return target, true
}
