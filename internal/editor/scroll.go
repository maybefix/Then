package editor

import (
	"math"

	"github.com/egoist/mygo/ui"
)

type scrollState struct {
	offset   float32
	center   bool
	position float32 // Fraction of the viewport from the left or top.
	grab     float32
	dragging bool
}

func (e *Editor) scrollLimits() (float32, float32) {
	g := e.geometry
	columns := e.layout.Columns()
	content := g.LineStart(columns) - g.LineStart(0)
	extent := g.BlockExtent()
	padding := g.BlockPadding()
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
	if e.geometry.Paged {
		e.updatePages()
		return
	}
	lo, hi := e.scrollLimits()
	e.scroll.offset = max(lo, min(hi, offset))
	e.geometry.Scroll = e.scroll.offset
}

func (e *Editor) SetTypewriter(on bool) {
	on = on && !e.geometry.Paged
	if on != e.scroll.center {
		e.scroll.center = on
		e.reveal()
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
		e.setScroll(g.Scroll + start + pitch/2 - e.typewriterTarget())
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

func (e *Editor) wheel(ev ui.InputEvent) bool {
	if e.geometry.Paged {
		return e.pageWheel(ev)
	}
	delta := ev.DY
	if !e.geometry.Horizontal && math.Abs(float64(ev.DX)) >= math.Abs(float64(ev.DY)) {
		delta = -ev.DX
	}
	e.setScroll(e.scroll.offset + delta)
	return delta != 0
}
