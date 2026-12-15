package editor

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const scrollbarWidth float32 = 10

// WritingView reserves the scrollbar gutter along the editor's scrolling axis.
func (e *Editor) WritingView(disabled bool) {
	e.writingView(disabled, nil)
}

func (e *Editor) WritingViewBound(disabled func() bool) {
	e.writingView(false, disabled)
}

func (e *Editor) writingView(staticDisabled bool, disabled func() bool) {
	e.ensureSignals()
	ui.DynamicOn(func() editorViewMode { return e.viewMode.Get() }, func(mode editorViewMode) {
		if mode.paged && mode.verticalPageFlow && !mode.paper {
			e.gutterRight, e.gutterBottom = false, false
			e.viewInner(staticDisabled, disabled, mode)
			return
		}
		rightGutter := mode.horizontal && !mode.paged
		e.gutterRight, e.gutterBottom = rightGutter, !rightGutter
		dir := s.Vertical
		if rightGutter {
			dir = s.Horizontal
		}
		ui.Box().Style(
			s.Direction(dir), s.Grow(1), s.MinWidth(0), s.MinHeight(0),
			s.Width(s.Fill), s.Align(s.Stretch),
		).Children(func() {
			e.viewInner(staticDisabled, disabled, mode)
			e.scrollbarView(staticDisabled, disabled, mode)
		})
	})
}

func (e *Editor) viewInner(staticDisabled bool, disabled func() bool, mode editorViewMode) {
	dir := s.Vertical
	if mode.horizontal {
		dir = s.Horizontal
	}
	ui.Box().Key("editor content").Style(
		s.Direction(dir), s.Grow(1), s.MinWidth(0), s.MinHeight(0),
		s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch),
	).Children(func() {
		if mode.paged {
			ui.Box().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
				e.canvasView(staticDisabled, disabled)
				if mode.paper {
					return
				}
				if disabled != nil {
					e.pageButtons(disabled)
				} else {
					e.pageButtons(func() bool { return staticDisabled })
				}
			})
		} else {
			e.canvasView(staticDisabled, disabled)
		}
		ui.Show(func() bool { return e.sidenoteVisibleSig.Get() }, func() {
			e.sidenoteGutterView(staticDisabled, disabled, mode)
		})
	})
}

func (e *Editor) scrollbar(bounds ui.Rect, style ui.ScrollbarStyle) ui.Scrollbar {
	if e.paperStrip() {
		cols, _, w, _ := e.paperGrid()
		width := float32(cols)*w + paperGap
		offset := e.pages.panX
		if !e.geometry.Horizontal {
			offset = max(0, width-e.geometry.Width) - offset
		}
		return ui.Scrollbar{Box: bounds, Horizontal: true, View: e.geometry.Width, Content: width, Offset: offset, Style: style}
	}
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

func (e *Editor) clampedScrollbarInset(length float32) float32 {
	if e.scrollbarInset <= 0 || length <= 0 {
		return 0
	}
	return min(e.scrollbarInset, length/4)
}

func (e *Editor) scrollbarBox(bounds ui.Rect) ui.Rect {
	if e.geometry.Horizontal && !e.geometry.Paged {
		inset := e.clampedScrollbarInset(bounds.H)
		bounds.Y += inset
		bounds.H = max(0, bounds.H-2*inset)
		return bounds
	}
	inset := e.clampedScrollbarInset(bounds.W)
	bounds.X += inset
	bounds.W = max(0, bounds.W-2*inset)
	return bounds
}

func (e *Editor) resolvedScrollbarStyle(t *ui.Theme) ui.ScrollbarStyle {
	rounded := e.scrollbarInset > 0
	trackColor := t.Scrollbar.Alpha(.12)
	if rounded {
		trackColor = s.Transparent
	}
	return (ui.ScrollbarStyle{
		TrackWidth: scrollbarWidth, ThumbWidth: 6, MinLength: 40,
		Track: trackColor, Thumb: t.Scrollbar, Hover: t.TextMuted, Active: t.TextMuted,
	}).Resolve(t)
}

func (e *Editor) scrollbarView(staticDisabled bool, disabled func() bool, mode editorViewMode) {
	c := ui.Current()
	rounded := mode.scrollbarInset > 0
	attrs := []s.Attr{s.NoShrink(true)}
	if !mode.transparentBg {
		attrs = append(attrs, s.Background(s.Palette.Surface))
	}
	if mode.horizontal && !mode.paged {
		attrs = append(attrs, s.Width(scrollbarWidth), s.Height(s.Fill))
	} else {
		attrs = append(attrs, s.Height(scrollbarWidth), s.Width(s.Fill))
	}
	sb := ui.Box().
		Role(ui.RoleScroll).Label("本文スクロール").
		Style(attrs...).
		Ref(&e.scrollbarEl).
		OnScroll(e.handleScroll).
		OnPointer(func(ev ui.PointerEvent) {
			e.scrollbarPointer(ev, e.resolvedScrollbarStyle(c.Theme()))
		}).
		Draw(func(p *ui.Painter, bounds ui.Rect) {
			t := p.Theme()
			st := e.resolvedScrollbarStyle(t)
			box := e.scrollbarBox(bounds)
			bar := e.scrollbar(box, st)
			hovered := p.Hovered()
			if rounded && bar.Scrolls() && (hovered || e.scroll.dragging) {
				pill := box
				if bar.Horizontal {
					pill.Y += (pill.H - 6) / 2
					pill.H = 6
				} else {
					pill.X += (pill.W - 6) / 2
					pill.W = 6
				}
				p.Fill(pill, t.Scrollbar.Alpha(.12), 3)
			}
			p.Scrollbar(bar, ui.ScrollbarState{
				Hovered: hovered, Dragging: e.scroll.dragging,
			})
		})
	if disabled != nil {
		sb.Disabled(disabled)
	} else {
		sb.Disabled(staticDisabled)
	}
}

func (e *Editor) scrollbarPointer(ev ui.PointerEvent, style ui.ScrollbarStyle) {
	bounds := ui.Rect{W: e.geometry.Width, H: scrollbarWidth}
	point := ev.X
	if e.geometry.Horizontal && !e.geometry.Paged {
		inset := e.clampedScrollbarInset(e.geometry.Height)
		bounds.W, bounds.H = scrollbarWidth, max(0, e.geometry.Height-2*inset)
		point = ev.Y - inset
	} else {
		inset := e.clampedScrollbarInset(e.geometry.Width)
		bounds.W = max(0, e.geometry.Width-2*inset)
		point = ev.X - inset
	}
	bar := e.scrollbar(bounds, style)
	move := func(offset float32) {
		if e.paperStrip() {
			e.panPaper(offset-bar.Offset, 0)
			return
		}
		e.SetScrollUnit(float64(offset / (bar.Content - bar.View)))
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || !bar.Scrolls() {
			return
		}
		e.scroll.follow = caretFollow{}
		start, length := bar.Thumb()
		if point < start || point > start+length {
			if e.geometry.Paged && !e.paperStrip() {
				delta := 1
				if point > start {
					delta = -1
				}
				e.setPage(e.pages.current + delta)
				return
			}
			delta := -bar.View
			if point > start {
				delta = bar.View
			}
			move(bar.Offset + delta)
			return
		}
		e.scroll.grab, e.scroll.dragging = point-start, true
		e.repaint()
	case ui.PointerMove:
		if e.scroll.dragging && bar.Scrolls() {
			move(bar.OffsetAt(point - e.scroll.grab))
		}
	case ui.PointerRelease, ui.PointerCancel:
		if (ev.Kind == ui.PointerCancel || ev.Button == 0) && e.scroll.dragging {
			e.scroll.dragging = false
			e.repaint()
		}
	}
}
