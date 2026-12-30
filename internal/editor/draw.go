package editor

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/notation"
	"thennative/internal/vertical"
)

func (e *Editor) draw(p *ui.Painter, bounds ui.Rect, focused bool, theme *ui.Theme) {
	start := metrics.Now()
	clip := p.Visible()
	clip.X -= bounds.X
	clip.Y -= bounds.Y
	g := e.geometry
	ink, selection, accent := theme.Text, theme.Selection, theme.Accent
	scale := max(float32(1), p.Scale())
	hairline := 1 / scale
	snap := func(v float32) float32 { return float32(math.Round(float64(v*scale))) / scale }
	if e.scroll.center && e.typewriterGuide && !e.continuousMode {
		target := e.typewriterTarget()
		guide := ui.Rect{X: snap(bounds.X + bounds.W - target), Y: bounds.Y, W: hairline, H: bounds.H}
		if g.Horizontal {
			guide = ui.Rect{X: bounds.X, Y: snap(bounds.Y + target), W: bounds.W, H: hairline}
		}
		p.Fill(guide, theme.Accent.Alpha(.10), 0)
	}
	if e.layout.Columns() == 0 {
		e.stats.Draw, e.stats.DrawOK = start.Elapsed()
		e.stats.DrawCells = 0
		return
	}
	first, end := g.Visible(clip, e.layout.Columns())
	if g.Paged {
		first, end = e.pages.lineRange()
	}
	a, b := e.selectionRange()
	snapshot := e.Text()
	count := 0
	sourceStart := -1
	type paintedLink struct {
		document.Link
		faint bool
	}
	var links []paintedLink
	var quotes [][2]int
	var images []notation.ImageSpan
	var lineFootnoteRefs []notation.FootnoteRefSpan
	var lineFootnoteDef *notation.FootnoteDefNode
	caretColumn := -1
	highlight := e.highlightLine && (!e.continuousMode || focused)
	if focused || highlight {
		caretColumn, _ = e.caret()
	}
	if highlight && caretColumn >= first && caretColumn < end {
		// Then's highlightCurrentLine: a band behind the caret's display line.
		band := g.Cell(caretColumn, 0)
		if g.Horizontal {
			band.X, band.W = 0, bounds.W
		} else {
			band.Y, band.H = 0, bounds.H
		}
		if g.ColumnStride > 0 {
			start, length := g.ForLine(caretColumn).InlineStart()
			if g.Horizontal {
				band.X, band.W = start, length
			} else {
				band.Y, band.H = start, length
			}
		}
		band.X += bounds.X
		band.Y += bounds.Y
		p.Fill(band, accent.Alpha(.07), 0)
	}
	for col := first; col < end; col++ {
		g := g.ForLine(col)
		column := e.layout.Column(snapshot, col)
		if column.Table != nil && column.Table.Kind == "rule" {
			continue
		}
		if sourceStart != column.LineStart {
			sourceStart = column.LineStart
			quotes = quotes[:0]
			images = e.imagesOnLine(snapshot, column.LineStart)
			if e.colorizeQuotes && column.Role == "" {
				line := snapshot.LineAt(column.LineStart)
				a, z := snapshot.LineRange(line)
				quotes = quoteRanges(snapshot.Slice(a, z), quotes)
			}
			links = links[:0]
			for _, link := range e.linksOnLine(snapshot, sourceStart) {
				links = append(links, paintedLink{link, e.links.index != nil && e.links.index.CandidateCount(link) != 1})
			}
			lineFootnoteRefs = lineFootnoteRefs[:0]
			lineFootnoteDef = nil
			if e.layout.HasFootnotes() {
				lineIdx := snapshot.LineAt(sourceStart)
				idx := e.layout.Footnotes()
				lineFootnoteDef = idx.DefByLine[lineIdx]
				for _, ref := range idx.Refs {
					if ref.Line == lineIdx {
						lineFootnoteRefs = append(lineFootnoteRefs, notation.FootnoteRefSpan{ID: ref.ID, Start: ref.Start, End: ref.End})
					}
				}
			}
		}
		glyphs := &e.glyphs
		if column.Heading != 0 {
			glyphs = &e.headingGlyphs[column.Heading-1]
		}
		size := glyphs.font.Size
		firstCell := g.Cell(col, 0)
		breakSelected := a < column.End && b > column.Start
		showBreakSource := col == caretColumn || !g.Paged && breakSelected
		if column.PageBreak && !showBreakSource {
			if !g.Paged || !e.layout.IsPageBreakColumn(col-1) && !e.layout.IsPageBreakColumn(caretColumn) {
				inline, length := g.InlineStart()
				rule := ui.Rect{X: snap(bounds.X + firstCell.X + firstCell.W/2), Y: bounds.Y + inline, W: hairline, H: length}
				if g.Horizontal {
					rule = ui.Rect{X: bounds.X + inline, Y: snap(bounds.Y + firstCell.Y + firstCell.H/2), W: length, H: hairline}
				}
				color := theme.TextMuted.Alpha(.35)
				if breakSelected {
					color = accent
				}
				p.Fill(rule, color, 0)
			}
			continue
		}
		if e.lineRules && !column.PageBreak {
			// Then's visualLineRules (commit ff2d1cf5): 1 physical-pixel rule
			// snapped to device pixels along the block-end edge of each rendered
			// row or column so every line rule has identical thickness at any DPI.
			inlineStart, inlineLen := g.InlineStart()
			if inlineLen > 0 {
				ruleColor := theme.TextMuted.Alpha(.32)
				if g.Horizontal {
					p.Fill(ui.Rect{X: bounds.X + inlineStart, Y: snap(bounds.Y + firstCell.Y + firstCell.H - hairline), W: inlineLen, H: hairline}, ruleColor, 0)
				} else {
					p.Fill(ui.Rect{X: snap(bounds.X + firstCell.X), Y: bounds.Y + inlineStart, W: hairline, H: inlineLen}, ruleColor, 0)
				}
			}
		}
		// Cells advance by their own widths (narrow Latin takes less).
		unit := g.Advance() * vertical.HeadingScale(column.Heading)
		offsets := make([]float32, len(column.Cells)+1)
		offsets[0] = column.Inset
		for i, cell := range column.Cells {
			offsets[i+1] = offsets[i] + cell.Advance() + column.Gap
		}
		cellRect := func(row int) ui.Rect {
			rect := firstCell
			width := float32(1)
			if row < len(column.Cells) {
				cell := column.Cells[row]
				width = cell.Glyph()
				if column.Table != nil {
					width = min(width, cell.Advance())
				}
			}
			// firstCell already starts at the inset.
			if g.Horizontal {
				rect.X = firstCell.X + (offsets[row]-offsets[0])*unit
				rect.W = width * unit
			} else {
				rect.Y = firstCell.Y + (offsets[row]-offsets[0])*unit
				rect.H = width * unit
			}
			return rect
		}
		if g.LineNumbers {
			e.drawLineNumber(p, bounds, firstCell, col, theme.TextMuted)
		}
		if m := e.manuscript; m != nil && m.Grid && !g.Paged && !column.PageBreak {
			e.drawManuscriptCells(p, bounds, firstCell, m.Chars, accent.Alpha(.2))
		}
		if column.Table != nil {
			e.drawTableRow(p, bounds, firstCell, unit, column, theme)
		}
		for row, cell := range column.Cells {
			rect := cellRect(row)
			if cell.Spacer {
				continue
			}
			deco := cell.Decoration
			// A reading belongs to a run of visible base cells in this column.
			if deco != nil && deco.Ruby != nil && (row == 0 || rubyOf(column.Cells[row-1]) != deco.Ruby) {
				last := row + 1
				for last < len(column.Cells) && rubyOf(column.Cells[last]) == deco.Ruby {
					last++
				}
				readingRect := rect
				readingRect.X += bounds.X
				readingRect.Y += bounds.Y
				e.drawRuby(p, deco, last-row, size, readingRect, p.Visible(), accent)
			}
			if intersection := vertical.Intersect(rect, clip); intersection.W <= 0 || intersection.H <= 0 {
				continue
			}
			rect.X += bounds.X
			rect.Y += bounds.Y
			start, end := column.LineStart+cell.Start, column.LineStart+cell.End
			if a < end && start < b && a != b {
				p.Fill(rect, selection, 1)
			}
			if e.marked != nil && e.marked.start < end && start < e.marked.end {
				mark := ui.Rect{X: rect.X + rect.W - 4, Y: rect.Y, W: 2, H: rect.H}
				if g.Horizontal {
					mark = ui.Rect{X: rect.X, Y: rect.Y + (rect.H+size)/2, W: rect.W, H: 2}
				}
				p.Fill(mark, accent, 0)
			}
			code := column.Role == "code" || column.Role == "fence" || deco != nil && deco.Code
			if code {
				// Then's .pm-code and .mk-code: the text on a faint ground.
				ground := rect
				if g.Horizontal {
					ground.Y, ground.H = rect.Y+(rect.H-size*1.3)/2, size*1.3
				} else {
					ground.X, ground.W = rect.X+(rect.W-size*1.3)/2, size*1.3
				}
				p.Fill(ground, ink.Alpha(.06), 0)
			}
			if deco != nil && deco.FootnoteRef != nil {
				e.drawFootnoteRefCell(p, rect, size, cell.Text, deco.FootnoteRef.ID, accent, theme)
				count++
				continue
			}
			if deco != nil && deco.FootnoteDef != nil {
				e.drawFootnoteDefCell(p, rect, size, cell.Text, deco.FootnoteDef.ID, deco.FootnoteDef.Number, accent, theme)
				count++
				continue
			}
			if strings.TrimSpace(cell.Text) != "" {
				color := ink
				switch {
				case column.Role == "comment" || column.Role == "fence" || column.PageBreak:
					color = theme.TextMuted
				case deco != nil && deco.Note:
					color = accent
				case inFootnoteSource(lineFootnoteRefs, lineFootnoteDef, cell.Start):
					color = accent
				case inImage(images, start):
					// .mk-image: muted with a dotted underline, kept as typed.
					color = theme.TextMuted
					drawDottedUnderline(p, rect, size, color, g.Horizontal)
				case inQuote(quotes, cell.Start):
					// .japanese-quote: text-secondary mixed with a quarter of the accent.
					color = accent.Alpha(.24).Over(theme.TextMuted)
				}
				for _, link := range links {
					if start < link.FullFrom || start >= link.FullTo {
						continue
					}
					color = accent
					if link.faint {
						color = theme.TextMuted
					}
					drawLinkUnderline(p, rect, size, color, g.Horizontal, link.faint)
					break
				}
				if deco != nil && deco.TCY {
					e.drawTCY(p, cell.Text, size, rect, color)
				} else if !g.Horizontal && cell.Text == "─" {
					// Snap shared edges so a run of box-drawing strokes has
					// no seams, even with letter spacing or fractional DPI.
					bottom := rect.Y + rect.H
					if row+1 < len(column.Cells) && column.Cells[row+1].Text == "─" {
						bottom = bounds.Y + cellRect(row+1).Y
					}
					width := max(hairline, snap(size/24))
					top := snap(rect.Y)
					p.Fill(ui.Rect{X: snap(rect.X + (rect.W-width)/2), Y: top, W: width, H: snap(bottom) - top}, color, 0)
				} else {
					y := rect.Y + (rect.H-size)/2
					faces := glyphs
					switch {
					case code:
						faces = &e.monoGlyphs
					case deco != nil && deco.Bold && column.Heading != 0:
						faces = &e.headingBoldGlyphs[column.Heading-1]
					case deco != nil && deco.Bold && column.Heading == 0, column.Title && column.Heading == 0:
						faces = &e.boldGlyphs
					}
					glyph := faces.get(cell.Text)
					if cell.Width > 0 && !g.Horizontal {
						// text-orientation: mixed sets narrow text sideways.
						glyph.placement = sideways
					}
					if column.Table != nil && cell.Advance() < cell.Glyph() {
						p.Clip(rect, 0, func() { drawGlyph(p, glyph, size, rect.X+rect.W/2, y, color) })
					} else {
						drawGlyph(p, glyph, size, rect.X+rect.W/2, y, color)
					}
				}
				if deco != nil && deco.Emphasis != "" {
					drawEmphasis(p, deco.Emphasis, size, rect, g.Horizontal, accent)
				}
				count++
			}
		}
		if column.Newline && a <= column.End && column.End < b {
			rect := cellRect(len(column.Cells))
			rect.X += bounds.X
			rect.Y += bounds.Y
			p.Fill(rect, selection, 1)
		}
		if e.lineBreakMarks && !column.Continues {
			e.drawLineBreakMark(p, bounds, cellRect, column, col == caretColumn, theme.TextMuted)
		}
	}
	if m := e.manuscript; m != nil && m.Boundaries && !g.Paged {
		e.drawPageEnds(p, bounds, first, end, m, accent.Alpha(.62))
	}
	if snapshot.Len() == 0 {
		e.drawPlaceholder(p, bounds, theme)
	}
	visibleCaret := false
	if focused {
		col, row := e.caret()
		if col >= first && col < end {
			visibleCaret = true
			r := g.Caret(col, row)
			if e.marked != nil || e.dragging || e.doc.Anchor != e.doc.Caret || e.ctx == nil || e.ctx.Preferences().ReduceMotion {
				e.cursorMotion = caretMotion{}
			} else {
				var moving bool
				r, moving = e.cursorMotion.frame(p.Now(), g, e.Revision(), col, row)
				if moving {
					p.AnimationFrame()
				}
			}
			r.X += bounds.X
			r.Y += bounds.Y
			p.Fill(r, accent, 1)
		}
	}
	if !visibleCaret {
		e.cursorMotion = caretMotion{}
	}
	e.stats.Draw, e.stats.DrawOK = start.Elapsed()
	e.stats.DrawCells = count
}

func (e *Editor) drawPlaceholder(p *ui.Painter, bounds ui.Rect, theme *ui.Theme) {
	if e.placeholder == "" || e.marked != nil {
		return
	}
	g := e.geometry
	g.Layout = nil
	rows := max(1, g.Rows())
	size := e.glyphs.font.Size
	color := theme.TextMuted
	col, row := 0, 0
	for _, r := range e.placeholder {
		if r == '\n' {
			col++
			row = 0
			continue
		}
		if row >= rows {
			col++
			row = 0
		}
		if ch := string(r); strings.TrimSpace(ch) != "" {
			rect := g.Cell(col, row)
			rect.X += bounds.X
			rect.Y += bounds.Y
			glyph := e.glyphs.get(ch)
			drawGlyph(p, glyph, size, rect.X+rect.W/2, rect.Y+(rect.H-size)/2, color)
		}
		row++
	}
}

// drawManuscriptCells is the manuscript grid of one line (Then's
// data-manuscript-grid background): a square of one em per character,
// centred in the line pitch.
func (e *Editor) drawManuscriptCells(p *ui.Painter, bounds, first ui.Rect, chars int, color s.Color) {
	g := e.geometry
	size := g.Size
	start, _ := g.InlineStart()
	if g.Horizontal {
		y := bounds.Y + first.Y + (first.H-size)/2
		x := bounds.X + start
		p.Fill(ui.Rect{X: x, Y: y, W: float32(chars) * size, H: 1}, color, 0)
		p.Fill(ui.Rect{X: x, Y: y + size - 1, W: float32(chars) * size, H: 1}, color, 0)
		for i := 0; i <= chars; i++ {
			p.Fill(ui.Rect{X: x + float32(i)*size, Y: y, W: 1, H: size}, color, 0)
		}
		return
	}
	x := bounds.X + first.X + (first.W-size)/2
	y := bounds.Y + start
	p.Fill(ui.Rect{X: x, Y: y, W: 1, H: float32(chars) * size}, color, 0)
	p.Fill(ui.Rect{X: x + size - 1, Y: y, W: 1, H: float32(chars) * size}, color, 0)
	for i := 0; i <= chars; i++ {
		p.Fill(ui.Rect{X: x, Y: y + float32(i)*size, W: size, H: 1}, color, 0)
	}
}

// drawPageEnds marks where each manuscript page ends (Then's
// manuscriptPageBoundary): a dashed line after every page's last line but
// the document's, labelled "Nページ終了 / N+1ページ開始".
func (e *Editor) drawPageEnds(p *ui.Painter, bounds ui.Rect, first, end int, m *Manuscript, color s.Color) {
	if m.Lines <= 0 || first >= end {
		return
	}
	g := e.geometry
	page := first/m.Lines + 1
	boundary := func(page int) int { return page * m.Lines }
	if e.layout.HasPageBreaks() {
		flow := e.pageFlow()
		e.layoutPages(flow, float32(m.Lines)*flow.Pitch(), m.Lines)
		pages := e.pages.starts
		page = sort.SearchInts(pages, first+1)
		boundary = func(page int) int { return pages[page] }
	}
	limit := min(end, e.layout.Columns()-1)
	start, length := g.InlineStart()
	for n := boundary(page); n <= limit; page, n = page+1, boundary(page+1) {
		cell := g.Cell(n-1, 0)
		label := fmt.Sprintf("%dページ終了 / %dページ開始", page, page+1)
		font := ui.Font{Size: 10}
		if g.Horizontal {
			y := bounds.Y + cell.Y + cell.H
			for x := float32(0); x < length; x += 6 {
				p.Fill(ui.Rect{X: bounds.X + start + x, Y: y, W: min(3, length-x), H: 1}, color, 0)
			}
			glyphs := ui.Shape(label, font)
			p.Glyphs(glyphs, bounds.X+start+length+8, y+4, color)
			continue
		}
		x := bounds.X + cell.X
		for y := float32(0); y < length; y += 6 {
			p.Fill(ui.Rect{X: x, Y: bounds.Y + start + y, W: 1, H: min(3, length-y)}, color, 0)
		}
		// The label runs down from below the page, one character a line.
		y := bounds.Y + start + length + 6
		for _, r := range label {
			glyphs := ui.Shape(string(r), font)
			width := float32(0)
			for _, glyph := range glyphs {
				width = max(width, glyph.X+glyph.Advance)
			}
			p.Glyphs(glyphs, x-width/2, y+9, color)
			y += 11
		}
	}
}

// drawLineBreakMark is Then's showLineBreakMarks: an 11px ↵ 8px past the end
// of each paragraph, or in the middle of a blank line.
func (e *Editor) drawLineBreakMark(p *ui.Painter, bounds ui.Rect, cellRect func(int) ui.Rect, column vertical.Column, active bool, color s.Color) {
	n := len(column.Cells)
	end := cellRect(n)
	var x, y float32
	switch {
	case n == 0:
		x, y = end.X+end.W/2, end.Y+end.H/2
	case e.geometry.Horizontal:
		x, y = end.X+8, end.Y+end.H/2
	default:
		x, y = end.X+end.W/2, end.Y+8
	}
	alpha := float32(.82)
	switch {
	case active:
		alpha = .95
	case n == 0:
		alpha = .56
	}
	glyphs := ui.Shape("↵", ui.Font{Size: 11})
	width := float32(0)
	for _, g := range glyphs {
		width = max(width, g.X+g.Advance)
	}
	p.Glyphs(glyphs, bounds.X+x-width/2, bounds.Y+y+4, color.Alpha(alpha))
}

// quoteRanges is Then's findJapaneseQuoteRanges, in runes: the outermost
// 「…」 pairs of a line.
func quoteRanges(line string, out [][2]int) [][2]int {
	var openings []int
	i := 0
	for _, r := range line {
		switch {
		case r == '「':
			openings = append(openings, i)
		case r == '」' && len(openings) > 0:
			from := openings[len(openings)-1]
			openings = openings[:len(openings)-1]
			if len(openings) == 0 {
				out = append(out, [2]int{from, i + 1})
			}
		}
		i++
	}
	return out
}

func inQuote(quotes [][2]int, at int) bool {
	for _, q := range quotes {
		if at >= q[0] && at < q[1] {
			return true
		}
	}
	return false
}

// drawTableRow draws Then's pm-table-row: a border between and around the
// cells, one under the row and, for the header, one above it on a tinted
// ground. The rule line under the header has no height.
func (e *Editor) drawTableRow(p *ui.Painter, bounds, first ui.Rect, unit float32, column vertical.Column, theme *ui.Theme) {
	row := column.Table
	g := e.geometry
	border := theme.Border
	inline := first.Y
	if g.Horizontal {
		inline = first.X
	}
	extent := row.Tracks[len(row.Tracks)-1] * unit
	box := ui.Rect{X: first.X, Y: inline, W: first.W, H: extent}
	if g.Horizontal {
		box = ui.Rect{X: inline, Y: first.Y, W: extent, H: first.H}
	}
	box.X += bounds.X
	box.Y += bounds.Y
	if row.Kind == "header" {
		p.Fill(box, theme.SurfaceHover, 0)
	}
	line := func(r ui.Rect) { p.Fill(r, border, 0) }
	for _, track := range row.Tracks {
		at := track * unit
		if g.Horizontal {
			line(ui.Rect{X: box.X + at, Y: box.Y, W: 1, H: box.H})
		} else {
			line(ui.Rect{X: box.X, Y: box.Y + at, W: box.W, H: 1})
		}
	}
	// The block end (the bottom in horizontal text, the left in vertical).
	if g.Horizontal {
		if !column.Continues {
			line(ui.Rect{X: box.X, Y: box.Y + box.H - 1, W: box.W, H: 1})
		}
		if row.Kind == "header" && column.TableBand == 0 {
			line(ui.Rect{X: box.X, Y: box.Y, W: box.W, H: 1})
		}
	} else {
		if !column.Continues {
			line(ui.Rect{X: box.X, Y: box.Y, W: 1, H: box.H})
		}
		if row.Kind == "header" && column.TableBand == 0 {
			line(ui.Rect{X: box.X + box.W - 1, Y: box.Y, W: 1, H: box.H})
		}
	}
}

func drawDottedUnderline(p *ui.Painter, rect ui.Rect, size float32, color s.Color, horizontal bool) {
	if horizontal {
		rect.Y, rect.H = rect.Y+(rect.H+size)/2+1, 1
	} else {
		rect.X, rect.W = rect.X+(rect.W+size)/2+1, 1
	}
	for i := float32(0); i < max(rect.W, rect.H); i += 3 {
		dot := rect
		if horizontal {
			dot.X, dot.W = rect.X+i, min(1, rect.W-i)
		} else {
			dot.Y, dot.H = rect.Y+i, min(1, rect.H-i)
		}
		p.Fill(dot, color.Alpha(.55), 0)
	}
}

func drawLinkUnderline(p *ui.Painter, rect ui.Rect, size float32, color s.Color, horizontal, faint bool) {
	if horizontal {
		rect.Y, rect.H = rect.Y+(rect.H+size)/2+1, 1
	} else {
		rect.X, rect.W = rect.X+(rect.W+size)/2+1, 1
	}
	if !faint {
		p.Fill(rect, color.Alpha(.7), 0)
		return
	}
	for i := float32(0); i < max(rect.W, rect.H); i += 5 {
		dash := rect
		if horizontal {
			dash.X, dash.W = rect.X+i, min(3, rect.W-i)
		} else {
			dash.Y, dash.H = rect.Y+i, min(3, rect.H-i)
		}
		p.Fill(dash, color.Alpha(.55), 0)
	}
}

func (e *Editor) drawLineNumber(p *ui.Painter, bounds, r ui.Rect, line int, color s.Color) {
	label := strconv.Itoa(line + 1)
	font := ui.Font{Size: 10}
	glyphs := ui.Shape(label, font)
	width := float32(0)
	if len(glyphs) > 0 {
		last := glyphs[len(glyphs)-1]
		width = last.X + last.Advance
	}
	g := e.geometry.ForLine(line)
	if g.PageInlineStart != e.geometry.PageInlineStart && g.ColumnStride-g.PageMeasure < max(22, width+12) {
		return
	}
	inlineStart, _ := g.InlineStart()
	// Place the numeral's center about 18 DIP above the column, as in Tauri.
	x, y := r.X+(r.W-width)/2, inlineStart-14
	if e.geometry.Horizontal {
		x, y = inlineStart-width-10, r.Y+r.H/2+3
	}
	p.Glyphs(glyphs, x+bounds.X, y+bounds.Y, color)
}

func inFootnoteSource(refs []notation.FootnoteRefSpan, def *notation.FootnoteDefNode, local int) bool {
	if def != nil && local < def.PrefixRunes {
		return true
	}
	for _, r := range refs {
		if local >= r.Start && local < r.End {
			return true
		}
	}
	return false
}

func (e *Editor) drawFootnoteRefCell(p *ui.Painter, rect ui.Rect, baseSize float32, label, id string, accent s.Color, theme *ui.Theme) {
	highlighted := e.isHighlightedFootnote(id)
	numSize := max(8.5, baseSize*.62)
	font := ui.Font{Family: e.glyphs.font.Family, Size: numSize, Weight: 650}
	glyphs := ui.Shape(label, font)
	w := float32(0)
	for _, g := range glyphs {
		w = max(w, g.X+g.Advance)
	}
	if e.geometry.Horizontal {
		// Superscript raised toward the top of the base character em.
		top := rect.Y + (rect.H-baseSize)/2 - numSize*.14
		cx := rect.X + rect.W/2
		if highlighted {
			pill := ui.Rect{X: cx - w/2 - 3, Y: top - 1, W: w + 6, H: numSize + 3}
			p.Fill(pill, accent.Alpha(.18), 3)
		}
		p.Glyphs(glyphs, cx-w/2, top+numSize*.86, accent)
		return
	}
	// Vertical writing: upright small superscript shifted slightly toward the right edge of the column.
	cx := rect.X + rect.W/2 + baseSize*.24
	cy := rect.Y + rect.H/2
	if highlighted {
		pill := ui.Rect{X: cx - w/2 - 3, Y: cy - numSize/2 - 1, W: w + 6, H: numSize + 3}
		p.Fill(pill, accent.Alpha(.18), 3)
	}
	p.Glyphs(glyphs, cx-w/2, cy+numSize*.36, accent)
}

func (e *Editor) drawFootnoteDefCell(p *ui.Painter, rect ui.Rect, baseSize float32, label, id string, number int, accent s.Color, theme *ui.Theme) {
	highlighted := e.isHighlightedFootnote(id)
	numSize := max(9, baseSize*.72)
	font := ui.Font{Family: e.glyphs.font.Family, Size: numSize, Weight: 650}
	glyphs := ui.Shape(label, font)
	w := float32(0)
	for _, g := range glyphs {
		w = max(w, g.X+g.Advance)
	}
	color := theme.TextMuted
	bg := theme.TextMuted.Alpha(.10)
	if number > 0 {
		color = accent
		bg = accent.Alpha(.10)
	}
	if highlighted {
		bg = accent.Alpha(.20)
	}
	pillW := max(w+6, numSize*1.25)
	pillH := numSize + 4
	cx := rect.X + rect.W/2
	cy := rect.Y + rect.H/2
	p.Fill(ui.Rect{X: cx - pillW/2, Y: cy - pillH/2, W: pillW, H: pillH}, bg, 3)
	p.Glyphs(glyphs, cx-w/2, cy+numSize*.36, color)
}
