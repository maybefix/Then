package editor

import "github.com/egoist/mygo/ui"

const scrollbarWidth float32 = 10

// WritingView reserves the scrollbar gutter along the editor's scrolling axis.
func (e *Editor) WritingView(c *ui.Context, disabled bool) {
	if e.geometry.Paged && e.pages.vertical {
		e.View(c, disabled)
		return
	}
	pane := ui.Column(c)
	if e.geometry.Horizontal && !e.geometry.Paged {
		pane.Row()
	}
	pane.Grow(1).MinWidth(0).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
		e.View(c, disabled)
		e.scrollbarView(c, disabled)
	})
}

func (e *Editor) scrollbar(bounds ui.Rect, style ui.ScrollbarStyle) ui.Scrollbar {
	if e.geometry.Paged {
		view := e.geometry.Width
		travel := float32(max(0, len(e.pages.starts)-2)) * (e.pages.sheet.W + pageGap)
		return ui.Scrollbar{Box: bounds, Horizontal: true, View: view, Content: view + travel,
			Offset: float32(e.ScrollUnit()) * travel, Style: style}
	}
	lo, hi := e.scrollLimits()
	view := e.geometry.BlockExtent()
	return ui.Scrollbar{
		Box: bounds, Horizontal: !e.geometry.Horizontal,
		View: view, Content: view + hi - lo, Offset: float32(e.ScrollUnit()) * (hi - lo),
		Style: style,
	}
}

func (e *Editor) scrollbarView(c *ui.Context, disabled bool) {
	t := c.Theme()
	style := (ui.ScrollbarStyle{
		TrackWidth: scrollbarWidth, ThumbWidth: 6, MinLength: 40,
		Track: t.Scrollbar.Alpha(.12), Thumb: t.Scrollbar, Hover: t.TextMuted, Active: t.TextMuted,
	}).Resolve(t)
	gutter := ui.Box(c).Shrink(0).Background(t.Surface).
		Role(ui.RoleScroll).Label("本文スクロール").Disabled(disabled)
	if e.geometry.Horizontal && !e.geometry.Paged {
		gutter.Width(scrollbarWidth).FillHeight()
	} else {
		gutter.Height(scrollbarWidth).FillWidth()
	}
	gutter.HandleInput(func(ev ui.InputEvent) bool {
		return e.scrollbarInput(ev, style)
	}).Draw(func(p *ui.Painter, bounds ui.Rect) {
		p.Scrollbar(e.scrollbar(bounds, style), ui.ScrollbarState{
			Hovered: gutter.Hovered(), Dragging: e.scroll.dragging,
		})
	})
}

func (e *Editor) scrollbarInput(ev ui.InputEvent, style ui.ScrollbarStyle) bool {
	bounds := ui.Rect{W: e.geometry.Width, H: scrollbarWidth}
	point := ev.X
	if e.geometry.Horizontal && !e.geometry.Paged {
		bounds.W, bounds.H = scrollbarWidth, e.geometry.Height
		point = ev.Y
	}
	bar := e.scrollbar(bounds, style)
	switch ev.Kind {
	case ui.InputScroll:
		return e.wheel(ev)
	case ui.InputPointerDown:
		if ev.Button != 0 || !bar.Scrolls() {
			return false
		}
		start, length := bar.Thumb()
		if point < start || point > start+length {
			if e.geometry.Paged {
				delta := 1
				if point > start {
					delta = -1
				}
				e.setPage(e.pages.current + delta)
				return true
			}
			delta := -bar.View
			if point > start {
				delta = bar.View
			}
			e.SetScrollUnit(float64((bar.Offset + delta) / (bar.Content - bar.View)))
			return true
		}
		e.scroll.grab, e.scroll.dragging = point-start, true
		return true
	case ui.InputPointerMove:
		if e.scroll.dragging && bar.Scrolls() {
			e.SetScrollUnit(float64(bar.OffsetAt(point-e.scroll.grab) / (bar.Content - bar.View)))
			return true
		}
	case ui.InputPointerUp:
		if ev.Button == 0 && e.scroll.dragging {
			e.scroll.dragging = false
			return true
		}
	}
	return false
}
