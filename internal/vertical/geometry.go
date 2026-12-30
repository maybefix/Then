package vertical

import (
	"math"
	"sort"

	"github.com/egoist/mygo/ui"
)

const Padding float32 = 20
const headingLineHeight float32 = 1.45

// Geometry maps display lines and their cells to the editor's local DIPs.
// Scroll increases as later display lines come into view.
type Geometry struct {
	Width, Height, Size, Scroll float32
	LineHeight, Measure         float32
	BlockInset                  float32
	// Paged uses explicit insets and measure for a sheet's text area.
	Paged                                        bool
	PageInlineStart, PageMeasure, PageBlockInset float32
	// SecondLine starts the second text column on a two-column sheet.
	SecondLine                 int
	SecondScroll, ColumnStride float32
	Horizontal, LineNumbers    bool
	// NoPadding removes the outer Padding/margins for compact embedded layouts (e.g. sidenotes).
	NoPadding bool
	Layout    *Layout
	// Chars is the manuscript paper's characters per line; zero is off.
	Chars int
}

func (g Geometry) Pitch() float32 {
	if g.LineHeight > 0 {
		return g.Size * g.LineHeight
	}
	return g.Size * 1.65
}

func (g Geometry) Advance() float32 {
	if g.Horizontal || g.Chars > 0 {
		return g.Size
	}
	return g.Size * 1.05
}

func (g Geometry) BlockExtent() float32 {
	if g.Horizontal {
		return g.Height
	}
	return g.Width
}

// BlockPoint is the distance from the edge where the first line starts.
func (g Geometry) BlockPoint(x, y float32) float32 {
	if g.Horizontal {
		return y
	}
	return g.Width - x
}

func (g Geometry) inlineArea() (start, length float32) {
	if g.NoPadding {
		if g.Horizontal {
			return 0, max(0, g.Width)
		}
		return 0, max(0, g.Height)
	}
	if g.Paged {
		return g.PageInlineStart, g.PageMeasure
	}
	extent, margins, gutter := g.Height, float32(0), float32(28)
	if g.Horizontal {
		extent, margins = g.Width, 64
	}
	if g.Chars > 0 {
		// One em per character and a pixel of slack, centred, or from the
		// start when the page is longer than the view.
		length = float32(g.Chars)*g.Size + 1
		return max(Padding, (extent-length)/2), length
	}
	if g.Measure <= 0 {
		return Padding, max(0, extent-2*Padding)
	}
	available := max(0, extent-margins)
	length = available * g.Measure
	if g.LineNumbers && !g.Horizontal {
		length = min(length, max(0, available-gutter))
	}
	return (extent - length) / 2, length
}

// InlineStart is where the measure starts and how long it is.
func (g Geometry) InlineStart() (start, length float32) { return g.inlineArea() }

func (g Geometry) BlockPadding() float32 {
	if g.NoPadding {
		return 0
	}
	if g.Paged {
		return g.PageBlockInset
	}
	if g.BlockInset > 0 {
		return g.BlockInset
	}
	return Padding
}

func (g Geometry) Rows() int {
	_, length := g.inlineArea()
	return max(1, int(length/g.Advance()))
}

func (g Geometry) hasHeadings() bool {
	return g.Layout != nil && len(g.Layout.prefix) != 0 && g.Layout.prefix[len(g.Layout.prefix)-1].headings != 0
}

func (g Geometry) heading(line int) int {
	if g.hasHeadings() && line < g.Layout.Columns() {
		return g.Layout.heading(g.Layout.paragraphAt(line))
	}
	return 0
}

func (g Geometry) LinePitch(line int) float32 {
	return g.pitch(g.heading(line))
}

func (g Geometry) pitch(level int) float32 {
	if level != 0 {
		return g.Size * HeadingScale(level) * headingLineHeight
	}
	return g.Pitch()
}

func (g Geometry) LineStart(line int) float32 {
	block := g.BlockPadding() - g.Scroll
	hasOmitted := g.Paged && g.Layout != nil && len(g.Layout.prefix) > 0 && g.Layout.prefix[len(g.Layout.prefix)-1].pageOmitted > 0
	if !g.hasHeadings() && !hasOmitted {
		return block + float32(line)*g.Pitch()
	}
	p := g.Layout.paragraphAt(line)
	before := g.Layout.prefix[p]
	if p < len(g.Layout.paragraphs) {
		if level := g.Layout.heading(p); level != 0 {
			count := line - before.count
			before.headings += count
			before.headingEmHundredths += count * headingEmHundredths[level]
		}
	}
	if hasOmitted {
		line -= before.pageOmitted
	}
	return block + float32(line-before.headings)*g.Pitch() +
		float32(before.headingEmHundredths)*(.01*g.Size*headingLineHeight)
}

// ForLine returns a single column's local coordinate system.
func (g Geometry) ForLine(line int) Geometry {
	if g.SecondLine > 0 && line >= g.SecondLine {
		g.Scroll = g.SecondScroll
		g.PageInlineStart += g.ColumnStride
	}
	g.SecondLine = 0
	return g
}

func (g Geometry) Cell(column, row int) ui.Rect {
	g = g.ForLine(column)
	level := g.heading(column)
	inline, _ := g.inlineArea()
	advance := g.Advance() * HeadingScale(level)
	offset, width := float32(row), float32(1)
	if g.Layout != nil {
		offset, width = g.Layout.Offset(column, row)
	}
	inline += offset * advance
	block := g.LineStart(column)
	pitch := g.pitch(level)
	if g.Paged && g.Layout != nil && g.Layout.IsPageBreakColumn(column) && block <= g.BlockPadding()+.001 {
		// Source for a leading directive occupies the sheet margin.
		block -= pitch
	}
	if g.Horizontal {
		return ui.Rect{X: inline, Y: block, W: advance * width, H: pitch}
	}
	return ui.Rect{
		X: g.Width - block - pitch, Y: inline, W: pitch, H: advance * width,
	}
}

// InlineOffset measures from the text area's origin so the goal survives
// a change of page or column in a multi-column spread.
func (g Geometry) InlineOffset(column, row int) float32 {
	offset, _ := g.Layout.Offset(column, row)
	return offset * g.Advance() * HeadingScale(g.heading(column))
}

func (g Geometry) RowAtOffset(column int, offset float32) int {
	advance := g.Advance() * HeadingScale(g.heading(column))
	if advance <= 0 {
		return 0
	}
	return g.Layout.RowAt(column, offset/advance)
}

func (g Geometry) Caret(column, row int) ui.Rect {
	r := g.Cell(column, row)
	size := g.Size * HeadingScale(g.heading(column))
	if g.Horizontal {
		r.Y += (r.H - size) / 2
		r.W, r.H = 2, size
		return r
	}
	r.X += (r.W - size) / 2
	r.W, r.H = size, 2
	return r
}

func (g Geometry) Hit(x, y float32, columns int) (column, row int) {
	return g.HitLines(x, y, 0, columns)
}

// HitLines restricts the hit to the display lines shown on a sheet.
func (g Geometry) HitLines(x, y float32, first, end int) (column, row int) {
	inline := y
	if g.Horizontal {
		inline = x
	}
	start, _ := g.inlineArea()
	column = max(first, g.LineAt(g.BlockPoint(x, y), end))
	advance := g.Advance() * HeadingScale(g.heading(column))
	if g.Layout != nil {
		return column, max(0, g.Layout.RowAt(column, (inline-start)/advance))
	}
	row = int(math.Floor(float64((inline-start)/advance + .5)))
	return column, max(0, row)
}

// LineAt takes a block coordinate measured from the start edge of the viewport.
func (g Geometry) LineAt(point float32, columns int) int {
	line := sort.Search(columns, func(i int) bool { return g.LineStart(i+1) > point })
	return max(0, min(line, columns-1))
}

// Visible takes a local clip and returns the intersecting display lines.
func (g Geometry) Visible(clip ui.Rect, columns int) (int, int) {
	a, b := g.BlockPoint(clip.X, clip.Y), g.BlockPoint(clip.X+clip.W, clip.Y+clip.H)
	first := sort.Search(columns, func(i int) bool { return g.LineStart(i+1) > min(a, b) })
	end := sort.Search(columns, func(i int) bool { return g.LineStart(i) >= max(a, b) })
	return first, end
}

func Intersect(a, b ui.Rect) ui.Rect {
	x, y := max(a.X, b.X), max(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(0, min(a.X+a.W, b.X+b.W)-x), H: max(0, min(a.Y+a.H, b.Y+b.H)-y)}
}
