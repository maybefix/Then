package editor

import (
	"github.com/egoist/mygo/ui"
	"thennative/internal/vertical"
)

// Paper uses unzoomed DIPs (96 per inch). Scale affects painting and hit
// testing only. A zero Scale selects the original viewport-sized pages.
type Paper struct {
	Width, Height, Top, Bottom, Inner, Outer float32
	FontSize, Scale                          float32
	Spread, TwoColumns                       bool
	Gap                                      float32
}

func (e *Editor) paperActive() bool { return e.geometry.Paged && e.paper.Scale > 0 }
func (e *Editor) paperStrip() bool  { return e.paperActive() && !e.continuousMode }

func (e *Editor) paperFlow() vertical.Geometry {
	g := e.pageFlow()
	g.Size = e.paper.FontSize
	g.PageMeasure = e.paper.Height - e.paper.Top - e.paper.Bottom
	if g.Horizontal {
		g.PageMeasure = e.paper.Width - e.paper.Inner - e.paper.Outer
	}
	if e.paper.TwoColumns {
		g.PageMeasure = (g.PageMeasure - e.paper.Gap) / 2
	}
	return g
}

// PageSummary tracks the active sheet and total for the status bar.
func (e *Editor) PageSummary() (int, int) {
	e.ensureSignals()
	pg := e.pageSig.Get()
	return pg[0] + 1, pg[1]
}

const paperGap float32 = 18

// PaperFitScale uses the actual canvas after panels and gutters are laid out.
func (e *Editor) PaperFitScale(whole bool) float64 {
	cols, _, _, _ := e.paperGrid()
	width := (e.geometry.Width - float32(cols+1)*paperGap) / (float32(cols) * e.paper.Width)
	if whole {
		width = min(width, (e.geometry.Height-2*paperGap)/e.paper.Height)
	}
	return float64(width)
}

func (e *Editor) paperGrid() (cols, rows int, w, h float32) {
	cols = 1
	if e.paper.Spread && !e.continuousMode {
		cols = 2
	}
	rows = (max(1, len(e.pages.starts)-1) + cols - 1) / cols
	w = e.paper.Width*e.paper.Scale + paperGap
	h = e.paper.Height*e.paper.Scale + paperGap
	return
}

// panX is measured from the reading edge, panY from the top of the strip.
func (e *Editor) placePaper() {
	g, p, s := &e.geometry, &e.pages, e.paper
	cols, rows, w, h := e.paperGrid()
	width := float32(cols)*w + paperGap
	p.panX = min(max(0, p.panX), max(0, width-g.Width))
	p.panY = min(max(0, p.panY), max(0, float32(rows)*h+paperGap-g.Height))
	x := max(paperGap, (g.Width-width)/2+paperGap) + float32(p.current%cols)*w - p.panX
	if !g.Horizontal {
		x = g.Width - x - (w - paperGap)
	}
	y := paperGap + float32(p.current/cols)*h - p.panY
	p.sheet = ui.Rect{X: x, Y: y, W: w - paperGap, H: h - paperGap}
	left := s.Inner
	// In a vertical spread the first page sits on the right, spine on its left.
	if (p.current%2 == 0) == g.Horizontal {
		left = s.Outer
	}
	p.content = ui.Rect{X: x + left*s.Scale, Y: y + s.Top*s.Scale, W: (s.Width - s.Inner - s.Outer) * s.Scale, H: (s.Height - s.Top - s.Bottom) * s.Scale}
	g.PageInlineStart, g.PageMeasure, g.PageBlockInset = p.content.Y, p.content.H, g.Width-p.content.X-p.content.W
	if g.Horizontal {
		g.PageInlineStart, g.PageMeasure, g.PageBlockInset = p.content.X, p.content.W, p.content.Y
	}
	g.SecondLine, g.ColumnStride = 0, 0
	if s.TwoColumns {
		g.PageMeasure = e.paperFlow().PageMeasure * s.Scale
		g.ColumnStride = g.PageMeasure + s.Gap*s.Scale
		if p.current < len(p.seconds) && p.seconds[p.current] > 0 {
			g.SecondLine = p.seconds[p.current]
			g.SecondScroll = e.pageFlow().LineStart(g.SecondLine)
		}
	}
}

func (e *Editor) paperPage(index int) {
	e.pages.current = index
	e.placePaper()
	e.geometry.Scroll = e.pageFlow().LineStart(e.pages.starts[index])
}

func (e *Editor) paperAt(x, y float32) int {
	cols, rows, w, h := e.paperGrid()
	row := min(rows-1, max(0, int((y+e.pages.panY-paperGap/2)/h)))
	if !e.geometry.Horizontal {
		x = e.geometry.Width - x
	}
	col := min(cols-1, max(0, int((x+e.pages.panX-max(paperGap/2, (e.geometry.Width-float32(cols)*w)/2))/w)))
	return min(len(e.pages.starts)-2, row*cols+col)
}

func (e *Editor) drawPaperStrip(p *ui.Painter, bounds ui.Rect, focused bool, theme *ui.Theme) {
	current := e.pages.current
	cols, _, _, h := e.paperGrid()
	start := int(e.pages.panY/h) * cols
	end := min(len(e.pages.starts)-1, (int((e.pages.panY+bounds.H)/h)+1)*cols)
	p.Clip(bounds, 0, func() {
		p.Fill(bounds, theme.Text.Alpha(.07), 0)
		for i := start; i < end; i++ {
			e.paperPage(i)
			e.drawPage(p, bounds, focused, theme)
		}
	})
	e.paperPage(current)
}

func (e *Editor) panPaper(dx, dy float32) {
	p := &e.pages
	if !e.geometry.Horizontal {
		dx = -dx
	}
	p.panX += dx
	p.panY += dy
	e.placePaper()
	if p.sheet.Y+p.sheet.H <= 0 || p.sheet.Y >= e.geometry.Height || p.sheet.X+p.sheet.W <= 0 || p.sheet.X >= e.geometry.Width {
		e.paperPage(e.paperAt(e.geometry.Width/2, e.geometry.Height/2))
		e.scroll.offset = e.geometry.Scroll
		e.syncPageSig()
	}
	e.repaint()
	if e.OnScrollChange != nil {
		e.OnScrollChange()
	}
}

func (e *Editor) revealPaper(col int) {
	_, row := e.caret()
	r := e.geometry.Caret(col, row)
	shift := func(at, end, extent float32) float32 { return min(0, at-6) + max(0, end+6-extent) }
	dx, dy := shift(r.X, r.X+r.W, e.geometry.Width), shift(r.Y, r.Y+r.H, e.geometry.Height)
	if dx != 0 || dy != 0 {
		e.panPaper(dx, dy)
	}
}
