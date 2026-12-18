package editor

import (
	"math"
	"sort"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/vertical"
)

const pageGap = 28

type pageView struct {
	vertical       bool
	sheet, content ui.Rect
	panX, panY     float32
	current        int
	starts         []int // start of each page, followed by the end of the document
	breaks         []int
	seconds        []int
	revision       uint64
	block, pitch   float32
	lines          int
	lastWheel      time.Time
}

func (e *Editor) sizePage() {
	if e.paperActive() {
		e.placePaper()
		return
	}
	g, page := &e.geometry, &e.pages
	margin := float32(0)
	if g.Width >= 480 && g.Height >= 360 {
		margin = 20
	}
	w, h := max(1, g.Width-2*margin), max(1, g.Height-2*margin)
	pad := func(extent, limit float32) float32 {
		return max(28, min(limit, float32(math.Round(float64(extent)*.08))))
	}
	x, y := pad(w, 72), pad(h, 64)
	cw, ch := max(1, w-2*x), max(1, h-2*y)
	if m := e.manuscript; m != nil {
		inline, block := float32(m.Chars)*g.Size+1, float32(m.Lines)*g.Pitch()
		cw, ch = block, inline
		if g.Horizontal {
			cw, ch = inline, block
		}
		w, h = max(w, cw+2*x), max(h, ch+2*y)
		x, y = (w-cw)/2, (h-ch)/2
	}
	page.panX = min(page.panX, max(0, w+2*margin-g.Width))
	page.panY = min(page.panY, max(0, h+2*margin-g.Height))
	sheetX := margin - page.panX
	if !page.vertical {
		sheetX = g.Width - margin - w + page.panX
	}
	page.sheet = ui.Rect{X: sheetX, Y: margin - page.panY, W: w, H: h}
	page.content = ui.Rect{X: sheetX + x, Y: page.sheet.Y + y, W: cw, H: ch}
	g.PageInlineStart, g.PageMeasure = page.content.Y, ch
	g.PageBlockInset = g.Width - page.content.X - cw
	if g.Horizontal {
		g.PageInlineStart, g.PageMeasure = page.content.X, cw
		g.PageBlockInset = page.content.Y
	}
}

func (p *pageView) lineRange() (int, int) {
	return p.starts[p.current], p.starts[p.current+1]
}

func (p *pageView) pageOf(line int) int {
	return min(len(p.starts)-2, sort.Search(len(p.starts)-1, func(i int) bool { return p.starts[i+1] > line }))
}

func (e *Editor) updatePages() {
	g, p := &e.geometry, &e.pages
	block, lines := p.content.W, 0
	if g.Horizontal {
		block = p.content.H
	}
	if e.manuscript != nil {
		lines = e.manuscript.Lines
	}
	flow := e.pageFlow()
	if e.paperActive() {
		s := e.paper
		block = s.Width - s.Inner - s.Outer
		if g.Horizontal {
			block = s.Height - s.Top - s.Bottom
		}
		e.layoutPages(e.paperFlow(), block, 0)
		e.placePaper()
	} else {
		e.layoutPages(flow, block, lines)
	}
	first, _ := p.lineRange()
	g.Scroll = flow.LineStart(first)
	e.scroll.offset = g.Scroll
	e.syncPageSig()
}

func (e *Editor) pageFlow() vertical.Geometry {
	flow := e.geometry
	flow.SecondLine = 0
	flow.Paged, flow.Scroll, flow.PageBlockInset = true, 0, 0
	return flow
}

func (e *Editor) layoutPages(flow vertical.Geometry, block float32, lines int) {
	p := &e.pages
	revision, pitch := e.layout.LineRevision(), flow.Pitch()
	if len(p.starts) < 2 || p.revision != revision || p.block != block || p.pitch != pitch || p.lines != lines {
		anchor := 0
		if len(p.starts) >= 2 {
			anchor, _ = p.lineRange()
		}
		p.revision, p.block, p.pitch, p.lines = revision, block, pitch, lines
		p.starts = append(p.starts[:0], 0)
		p.seconds = p.seconds[:0]
		p.breaks = e.layout.PageBreaks(p.breaks[:0])
		total := e.layout.Columns()
		columnEnd := func(first, stop int) int {
			end := min(total, first+lines)
			if lines == 0 || e.layout.HasPageBreaks() {
				limit := flow.LineStart(first) + block
				if lines > 0 {
					limit = flow.LineStart(first) + float32(lines)*pitch
				}
				end = first + sort.Search(total-first, func(i int) bool {
					return flow.LineStart(first+i+1) > limit+.001
				})
			}
			return min(stop, max(first+1, end))
		}
		for first := 0; first < total; {
			stop := total
			if i := sort.SearchInts(p.breaks, first+1); i < len(p.breaks) {
				stop = p.breaks[i]
			}
			first = columnEnd(first, stop)
			if e.paperActive() && e.paper.TwoColumns {
				second := 0
				if first < stop {
					second = first
					first = columnEnd(first, stop)
				}
				p.seconds = append(p.seconds, second)
			}
			p.starts = append(p.starts, first)
		}
		if total == 0 {
			p.starts = append(p.starts, 0)
		}
		p.current = p.pageOf(anchor)
	}
}

func (e *Editor) showPageFor(line int) {
	e.updatePages()
	e.setPage(e.pages.pageOf(line))
}

func (e *Editor) pageStartIndex() int {
	if len(e.pages.starts) < 2 {
		return -1
	}
	first, _ := e.pageBodyRange(e.pages.current)
	line := e.layout.Column(e.Text(), first)
	if line.Table != nil {
		return line.Start
	}
	return line.Position(0).Index
}

func (e *Editor) pageBodyRange(index int) (first, end int) {
	first, end = e.pages.starts[index], e.pages.starts[index+1]
	for first+1 < end && e.layout.PageOmitted(first) {
		first++
	}
	for first+1 < end && e.layout.PageOmitted(end-1) {
		end--
	}
	return first, end
}

func (e *Editor) setPage(index int) {
	p := &e.pages
	index = max(0, min(index, len(p.starts)-2))
	if index == p.current {
		return
	}
	p.current, p.panX, p.panY = index, 0, 0
	if e.paperActive() {
		cols, _, w, h := e.paperGrid()
		p.panY = float32(index/cols) * h
		if float32(cols)*w+paperGap > e.geometry.Width {
			p.panX = float32(index%cols) * w
		}
	}
	e.sizePage()
	e.updatePages()
	e.syncPageSig()
	e.repaint()
	if e.OnScrollChange != nil {
		e.OnScrollChange()
	}
}

func (e *Editor) revealOnSheet(column int) {
	if e.paperActive() {
		e.revealPaper(column)
		return
	}
	g, p := e.geometry, &e.pages
	if p.sheet.W <= g.Width && p.sheet.H <= g.Height {
		return
	}
	_, row := e.caret()
	r := g.Caret(column, row)
	shift := func(at, end, extent float32) float32 {
		return min(0, at-4) + max(0, end+4-extent)
	}
	dx, dy := shift(r.X, r.X+r.W, g.Width), shift(r.Y, r.Y+r.H, g.Height)
	if !p.vertical {
		dx = -dx
	}
	p.panX, p.panY = max(0, p.panX+dx), max(0, p.panY+dy)
	e.sizePage()
}

func (e *Editor) pageWheel(ev ui.ScrollEvent) bool {
	if e.paperStrip() {
		if ev.Mods&ui.Shift != 0 && ev.DX == 0 {
			e.panPaper(ev.DY, 0)
		} else {
			e.panPaper(ev.DX, ev.DY)
		}
		return true
	}
	if ev.DY > -3 && ev.DY < 3 {
		return ev.DX != 0 || ev.DY != 0
	}
	p := &e.pages
	now := e.now()
	if !p.lastWheel.IsZero() && now.Sub(p.lastWheel) >= 0 && now.Sub(p.lastWheel) < 280*time.Millisecond {
		return true
	}
	p.lastWheel = now
	delta := 1
	if ev.DY < 0 {
		delta = -1
	}
	e.setPage(p.current + delta)
	return true
}

func (e *Editor) hit(x, y float32) (int, int) {
	if e.paperStrip() && len(e.pages.starts) >= 2 {
		current := e.pages.current
		e.paperPage(e.paperAt(x, y))
		defer e.paperPage(current)
	}
	if e.geometry.Paged {
		first, end := e.pages.lineRange()
		g := e.geometry
		if g.SecondLine > 0 {
			point := y
			if g.Horizontal {
				point = x
			}
			if point >= g.PageInlineStart+(g.PageMeasure+g.ColumnStride)/2 {
				first = g.SecondLine
			} else {
				end = g.SecondLine
			}
			g = g.ForLine(first)
		}
		caret, _ := e.caret()
		for _, column := range []int{caret, first, end - 1, end - 2} {
			if column < first || column >= end || !e.layout.IsPageBreakColumn(column) {
				continue
			}
			cell := g.Cell(column, 0)
			if g.Horizontal && y >= cell.Y && y < cell.Y+cell.H ||
				!g.Horizontal && x >= cell.X && x < cell.X+cell.W {
				inline, _ := g.InlineStart()
				point := x
				if !g.Horizontal {
					point = y
				}
				return column, e.layout.RowAt(column, (point-inline)/g.Advance())
			}
		}
		return g.HitLines(x, y, first, end)
	}
	return e.geometry.Hit(x, y, e.layout.Columns())
}

func (e *Editor) drawPage(p *ui.Painter, bounds ui.Rect, focused bool, theme *ui.Theme) {
	page, g := &e.pages, e.geometry
	sheet, clip := page.sheet, page.content
	sheet.X += bounds.X
	sheet.Y += bounds.Y
	clip.X += bounds.X
	clip.Y += bounds.Y
	p.Shadow(sheet, 0, 0, 3, 12, 0, theme.Text.Alpha(.15))
	p.Fill(sheet, theme.Surface, 0)
	p.Border(sheet, theme.TextMuted.Alpha(.48), 1, 0)
	label := ui.Shape(strconv.Itoa(page.current+1), ui.Font{Size: 10})
	width := float32(0)
	for _, glyph := range label {
		width = max(width, glyph.X+glyph.Advance)
	}
	if !e.paperActive() || e.paper.Bottom*e.paper.Scale >= 22 {
		p.Glyphs(label, sheet.X+sheet.W-12-width, sheet.Y+sheet.H-10, theme.TextMuted)
	}
	if m := e.manuscript; m != nil {
		if m.Grid {
			p.Clip(clip, 0, func() {
				for line := 0; line < m.Lines; line++ {
					block := float32(line) * g.Pitch()
					r := ui.Rect{X: page.content.X + page.content.W - block - g.Pitch(), W: g.Pitch()}
					if g.Horizontal {
						r = ui.Rect{Y: page.content.Y + block, H: g.Pitch()}
					}
					e.drawManuscriptCells(p, bounds, r, m.Chars, theme.Accent.Alpha(.2))
				}
			})
		}
	}
	p.Clip(sheet, 0, func() { e.draw(p, bounds, focused, theme) })
}

func (e *Editor) pageButtons(disabled func() bool) {
	e.ensureSignals()
	c := ui.Current()
	size := c.Size()
	p := &e.pages
	for _, dir := range []int{-1, 1} {
		d := dir
		label, arrow := "前のページ", "›"
		if d > 0 {
			label, arrow = "次のページ", "‹"
		}
		if p.vertical {
			arrow = "⌃"
			if d > 0 {
				arrow = "⌄"
			}
		}
		edgeAttr := s.Dynamic(func() s.Attr {
			sz := size.Get()
			margin := float32(0)
			if sz.Width >= 480 && sz.Height >= 360 {
				margin = 20
			}
			edge := max(0, margin-10)
			if p.vertical {
				if d < 0 {
					return s.Top(edge)
				}
				return s.Bottom(edge)
			}
			if d < 0 {
				return s.Right(edge)
			}
			return s.Left(edge)
		})
		var posStyle s.Attr
		if p.vertical {
			posStyle = s.Of(s.Position(s.Absolute), s.Radius(7), s.Width(46), s.Height(20), s.Left(s.Percent(50)), s.Translate(-23, 0), edgeAttr)
		} else {
			posStyle = s.Of(s.Position(s.Absolute), s.Radius(7), s.Width(20), s.Height(46), s.Top(s.Percent(50)), s.Translate(0, -23), edgeAttr)
		}
		ui.Button(arrow).Key(label).Label(label).Tooltip(label).Style(posStyle).
			Disabled(func() bool {
				if disabled != nil && disabled() {
					return true
				}
				pg := e.pageSig.Get()
				return pg[0]+d < 0 || pg[0]+d >= pg[1]
			}).
			OnClick(func() {
				e.setPage(p.current + d)
			})
	}
}
