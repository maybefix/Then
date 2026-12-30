package editor

import (
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/vertical"
)

const caretDuration = 80 * time.Millisecond

// Only the painted caret moves. IME and hit testing always use the real position.
type caretMotion struct {
	valid      bool
	click      bool
	scroll     float32
	revision   uint64
	geometry   vertical.Geometry
	col, row   int
	lastTarget ui.Rect
	start      time.Time
	dx, dy     float32
}

func (m *caretMotion) frame(now time.Time, g vertical.Geometry, rev uint64, col, row int) (ui.Rect, bool) {
	target := g.Caret(col, row)
	shape := g
	shape.Scroll = 0 // Follow scrolling in document coordinates.
	shortEdit := m.col == col && row >= m.row-4 && row <= m.row+4
	// A wrap and an explicit line break are the same visual transition.
	adjacent := col == m.col+1 || col == m.col-1
	if !m.valid || m.revision != rev && !shortEdit && !adjacent || m.geometry != shape {
		*m = caretMotion{valid: true, revision: rev, geometry: shape, scroll: g.Scroll, col: col, row: row, lastTarget: target}
		return target, false
	}
	prev := m.lastTarget
	// Reflow can remove the previous line. Translate its saved position by
	// the scroll delta instead of looking it up in the new layout.
	if g.Horizontal {
		prev.Y -= g.Scroll - m.scroll
	} else {
		prev.X += g.Scroll - m.scroll
	}
	m.scroll = g.Scroll
	click := m.click
	m.click = false
	m.revision, m.lastTarget = rev, target
	left := max(0, 1-float32(now.Sub(m.start))/float32(caretDuration))
	weight := left * left * left
	if m.col != col || m.row != row {
		// Retarget from the current interpolated point during key repeat.
		m.dx = prev.X + m.dx*weight - target.X
		m.dy = prev.Y + m.dy*weight - target.Y
		m.col, m.row, m.start = col, row, now
		weight = 1
		// Allow the full return from the end of a long line to the next start.
		visible := prev.X+prev.W > 0 && prev.X < g.Width && prev.Y+prev.H > 0 && prev.Y < g.Height
		if !visible || !click && !adjacent && m.dx*m.dx+m.dy*m.dy > 64*g.Size*g.Size {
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
