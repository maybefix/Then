package editor

// ViewportState is Then's TextEditorViewportState: the text at a sample point
// of the viewport and where its line sits, so a tab reopens at the same place
// after a restart. Offsets and lengths are UTF-16 units of the editor text.
// AnchorRatio is measured from the top (horizontal) or the left (vertical),
// as Tauri measures it from the scroller's rectangle.
type ViewportState struct {
	TextLength   int
	Horizontal   bool
	AnchorOffset int
	AnchorRatio  float64
}

// ViewportState samples the middle of the viewport, then 35% and 65% as
// Tauri's getViewportState does.
func (e *Editor) ViewportState() (ViewportState, bool) {
	g := e.geometry
	extent := g.BlockExtent()
	if extent <= 0 || g.Width <= 0 || g.Height <= 0 || e.layout.Columns() == 0 {
		return ViewportState{}, false
	}
	text := e.Text()
	for _, ratio := range []float32{.5, .35, .65} {
		x, y := g.Width/2, g.Height*ratio
		if !g.Horizontal {
			x, y = g.Width*ratio, g.Height/2
		}
		pos := e.positionAt(x, y)
		column, _ := e.layout.Locate(text, pos)
		block := (g.LineStart(column) + g.LinePitch(column)/2) / extent
		if !g.Horizontal {
			block = 1 - block
		}
		if block < 0 || block > 1 {
			continue
		}
		return ViewportState{text.UTF16Len(), g.Horizontal, text.UTF16Offset(pos.Index), float64(block)}, true
	}
	return ViewportState{}, false
}

// RestoreCaret places the caret at a saved UTF-16 offset when the text still
// has the saved length, as Tauri's cursorPositions do. It reports whether the
// position was used.
func (e *Editor) RestoreCaret(offset, length int) bool {
	text := e.Text()
	if e.marked != nil || length != text.UTF16Len() || offset < 0 || offset > length {
		return false
	}
	index := text.RuneOffset(offset)
	e.pending = nil
	e.preferredOffset = -1
	e.doc.Anchor, e.doc.Caret, e.upstream = index, index, false
	e.tableColumn = 0
	e.showSourceLine()
	e.revealAfterResize = true
	return true
}

// RestoreViewport scrolls to a saved viewport on the next layout. Like Tauri,
// it is skipped when the text length or writing direction differs and while
// typewriter scrolling keeps the caret at its fixed position.
func (e *Editor) RestoreViewport(v ViewportState) {
	e.pendingView = &v
}

func (e *Editor) applyPendingView() bool {
	v := e.pendingView
	e.pendingView = nil
	g := e.geometry
	text := e.Text()
	if v == nil || e.scroll.center || v.Horizontal != g.Horizontal || v.TextLength != text.UTF16Len() ||
		v.AnchorOffset < 0 || v.AnchorOffset > v.TextLength || v.AnchorRatio < 0 || v.AnchorRatio > 1 {
		return false
	}
	column, _ := e.layout.LocateStart(text, text.RuneOffset(v.AnchorOffset))
	if g.Paged {
		e.showPageFor(column)
		return true
	}
	ratio := float32(v.AnchorRatio)
	if !g.Horizontal {
		ratio = 1 - ratio
	}
	e.setScroll(g.Scroll + g.LineStart(column) + g.LinePitch(column)/2 - ratio*g.BlockExtent())
	return true
}
