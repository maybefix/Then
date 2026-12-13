package editor

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

type scrollState struct {
	offset   float32
	center   bool
	position float32 // Fraction of the viewport from the left or top.
	grab     float32
	dragging bool
	smooth   bool
	follow   caretFollow
}

type caretFollow struct {
	active   bool
	target   float32
	last     time.Time
	deadline time.Time
}

const (
	followFrame        = time.Second / 60
	followTimeConstant = 30 * time.Millisecond
	followDuration     = 250 * time.Millisecond
)

func (e *Editor) scrollLimits() (float32, float32) {
	g := e.geometry
	columns := e.layout.Columns()
	if columns == 0 {
		return 0, 0
	}
	content := g.LineStart(columns) - g.LineStart(0)
	padding := g.BlockPadding()
	if e.sidenoteVisible() && e.sidenote.maxDocEnd > padding {
		content = max(content, e.sidenote.maxDocEnd-padding)
	}
	extent := g.BlockExtent()
	if e.scroll.center {
		target := e.typewriterTarget()
		return padding + g.LinePitch(0)/2 - target,
			padding + content - g.LinePitch(columns-1)/2 - target
	}
	trailing := padding
	if g.Horizontal && g.BlockInset > 0 {
		trailing *= 2
	}
	usable := max(0, extent-padding-trailing)
	return 0, max(0, content-usable)
}

func (e *Editor) typewriterTarget() float32 {
	position := e.scroll.position
	if position == 0 {
		position = .5
	}
	g := e.geometry
	return g.BlockPoint(position*g.Width, position*g.Height)
}

func (e *Editor) setScroll(offset float32) {
	if e.continuousMode {
		return
	}
	if e.geometry.Paged {
		e.updatePages()
		return
	}
	lo, hi := e.scrollLimits()
	next := max(lo, min(hi, offset))
	changed := next != e.scroll.offset
	e.scroll.offset = next
	e.geometry.Scroll = e.scroll.offset
	if changed {
		e.repaint()
		if e.OnScrollChange != nil {
			e.OnScrollChange()
		}
	}
}

func (e *Editor) SetTypewriter(on bool) {
	on = on && !e.geometry.Paged
	if on != e.scroll.center {
		e.scroll.center = on
		e.revealImmediately()
	}
}

func (e *Editor) ScrollUnit() float64 {
	if e.geometry.Paged {
		last := len(e.pages.starts) - 2
		if last <= 0 {
			if e.pages.vertical {
				return 0
			}
			return 1
		}
		ratio := float64(e.pages.current) / float64(last)
		if e.pages.vertical {
			return ratio
		}
		return 1 - ratio
	}
	lo, hi := e.scrollLimits()
	if lo == hi {
		if e.geometry.Horizontal {
			return 0
		}
		return 1
	}
	if e.geometry.Horizontal {
		return float64((e.scroll.offset - lo) / (hi - lo))
	}
	// A horizontal slider moves its thumb left as later columns come into view.
	return float64((hi - e.scroll.offset) / (hi - lo))
}

func (e *Editor) SetScrollUnit(unit float64) {
	e.scroll.follow = caretFollow{}
	if e.geometry.Paged {
		if !e.pages.vertical {
			unit = 1 - unit
		}
		e.setPage(int(math.Round(unit * float64(len(e.pages.starts)-2))))
		return
	}
	lo, hi := e.scrollLimits()
	if e.geometry.Horizontal {
		e.setScroll(lo + float32(unit)*(hi-lo))
		return
	}
	e.setScroll(hi - float32(unit)*(hi-lo))
}

func (e *Editor) reveal() {
	if e.onReveal != nil {
		e.onReveal(e.scroll.smooth && !e.Composing())
		return
	}
	e.revealCaret(e.scroll.smooth && !e.Composing())
}

func (e *Editor) revealImmediately() {
	if e.onReveal != nil {
		e.onReveal(false)
		return
	}
	e.revealCaret(false)
}

func (e *Editor) revealCaret(smooth bool) {
	if !smooth {
		e.scroll.follow = caretFollow{}
	}
	column, _ := e.caret()
	if e.geometry.Paged {
		e.showPageFor(column)
		e.revealOnSheet(column)
		return
	}
	g := e.geometry
	start := g.LineStart(column)
	pitch := g.LinePitch(column)
	padding := g.BlockPadding()
	if e.scroll.center {
		target := g.Scroll + start + pitch/2 - e.typewriterTarget()
		if smooth {
			lo, hi := e.scrollLimits()
			target = max(lo, min(hi, target))
			follow := &e.scroll.follow
			// Repeated reveals on the same line should leave the current deadline alone.
			if !follow.active || math.Abs(float64(target-follow.target)) > .001 {
				follow.active, follow.target, follow.deadline = true, target, time.Time{}
			}
		} else {
			e.setScroll(target)
		}
		return
	}
	if start < padding {
		e.setScroll(g.Scroll + start - padding)
	} else if end := g.BlockExtent() - padding; start+pitch > end {
		e.setScroll(g.Scroll + start + pitch - end)
	} else {
		e.setScroll(g.Scroll)
	}
}

func (e *Editor) advanceCaretFollow(now time.Time, scale float32) bool {
	follow := &e.scroll.follow
	if !follow.active {
		return false
	}
	if follow.deadline.IsZero() {
		follow.deadline = now.Add(followDuration)
	}
	delta := follow.target - e.scroll.offset
	distance := math.Abs(float64(delta))
	pixel := 1 / float64(max(1, scale))
	if distance <= pixel || !now.Before(follow.deadline) {
		e.setScroll(follow.target)
		*follow = caretFollow{}
		return false
	}
	elapsed := followFrame
	if !follow.last.IsZero() {
		elapsed = now.Sub(follow.last)
	}
	if elapsed > 0 {
		follow.last = now
		fraction := -math.Expm1(-float64(min(elapsed, 64*time.Millisecond)) / float64(followTimeConstant))
		step := min(distance, max(pixel, distance*fraction))
		e.setScroll(e.scroll.offset + float32(math.Copysign(step, float64(delta))))
	}
	return true
}

func (e *Editor) wheel(ev ui.ScrollEvent) bool {
	if e.geometry.Paged {
		return e.pageWheel(ev)
	}
	delta := ev.DY
	if !e.geometry.Horizontal && math.Abs(float64(ev.DX)) >= math.Abs(float64(ev.DY)) {
		delta = -ev.DX
	}
	if delta != 0 {
		e.scroll.follow = caretFollow{}
	}
	e.setScroll(e.scroll.offset + delta)
	return delta != 0
}

// EdgeVisibility reports whether the first and last display lines of the
// manuscript are currently visible in the editor (or whether the editor is on
// the first/last page in paged mode).
func (e *Editor) EdgeVisibility() (atStart, atEnd bool) {
	if e.geometry.Paged {
		last := max(0, len(e.pages.starts)-2)
		return e.pages.current <= 0, e.pages.current >= last
	}
	cols := e.layout.Columns()
	if cols <= 0 {
		return true, true
	}
	g := e.geometry
	if g.Width <= 0 || g.Height <= 0 {
		return true, true
	}
	first, end := g.Visible(ui.Rect{W: g.Width, H: g.Height}, cols)
	return first <= 0, end >= cols
}
