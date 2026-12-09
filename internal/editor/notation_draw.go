package editor

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/vertical"
)

func rubyOf(cell vertical.Cell) *vertical.Ruby {
	if cell.Decoration == nil {
		return nil
	}
	return cell.Decoration.Ruby
}

func (e *Editor) drawRuby(p *ui.Painter, deco *vertical.Decoration, count int, baseSize float32, rect, clip ui.Rect, color s.Color) {
	ruby := deco.Ruby
	// Divide a reading at the same base-cell boundary if it wraps.
	boundary := func(i int) int { return (i*len(ruby.Reading) + ruby.Cells/2) / ruby.Cells }
	reading := ruby.Reading[boundary(deco.RubyIndex):boundary(deco.RubyIndex+count)]
	if len(reading) == 0 {
		return
	}
	size := baseSize * .5
	room := baseSize * float32(count)
	step := min(size*1.04, room/float32(len(reading)))
	margin := (room - step*float32(len(reading))) / 2
	if e.geometry.Horizontal {
		x := rect.X + margin + step/2
		// The reading sits just outside the base glyph (Then: display: ruby).
		y := rect.Y + (rect.H-baseSize)/2 - size*1.06
		for _, char := range reading {
			if x+step/2 > clip.X && x-step/2 < clip.X+clip.W {
				e.drawReading(p, char, size, step, x, y, color)
			}
			x += step
		}
		return
	}
	x := rect.X + rect.W/2 + baseSize*.5 + size*.5 + baseSize*.03
	y := rect.Y + margin
	for _, char := range reading {
		if y+step > clip.Y && y < clip.Y+clip.H {
			e.drawReading(p, char, size, step, x, y, color)
		}
		y += step
	}
}

func (e *Editor) drawReading(p *ui.Painter, char string, size, step, x, y float32, color s.Color) {
	g := e.rubyGlyphs.get(char)
	shapedSize := e.rubyGlyphs.font.Size
	if target := min(size, step); target != shapedSize {
		scale := target / shapedSize
		p.Transform(ui.Scaling(scale, scale).Around(x, y), func() {
			drawGlyph(p, g, shapedSize, x, y, color)
		})
	} else {
		drawGlyph(p, g, size, x, y, color)
	}
}

type tcyKind uint8

const (
	tcyText tcyKind = iota
	tcyNumber
	tcyPunctuation
	tcyKinds
)

func classifyTCY(text string) tcyKind {
	if text != "" && strings.Trim(text, "0123456789０１２３４５６７８９") == "" {
		return tcyNumber
	}
	if text != "" && strings.Trim(text, "!?！？‼⁇⁈⁉") == "" {
		return tcyPunctuation
	}
	return tcyText
}

func (e *Editor) drawTCY(p *ui.Painter, text string, size float32, rect ui.Rect, color s.Color) {
	kind := classifyTCY(text)
	cache := &e.tcyGlyphs[kind]
	g := cache.get(text)
	shapedSize := cache.font.Size
	x, y := rect.X+rect.W/2, rect.Y
	height := size
	if kind == tcyPunctuation {
		height *= .975 // Keep the smaller punctuation near the cell's trailing edge.
		y += size - height
	}
	scaleY := height / shapedSize
	scaleX := scaleY
	if g.width*scaleX > size {
		scaleX = size / g.width
	}
	if scaleX != 1 || scaleY != 1 {
		p.Transform(ui.Scaling(scaleX, scaleY).Around(x, y), func() {
			drawGlyph(p, g, shapedSize, x, y, color)
		})
	} else {
		drawGlyph(p, g, size, x, y, color)
	}
}

func drawEmphasis(p *ui.Painter, style string, size float32, rect ui.Rect, horizontal bool, color s.Color) {
	x, y := rect.X+rect.W/2+size*.61, rect.Y+size*.5
	if horizontal {
		x, y = rect.X+rect.W/2, rect.Y+rect.H/2-size*.63
	}
	if style == "dot" {
		r := size * .065
		p.Fill(ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}, color, r)
		return
	}
	// Sesame-shaped emphasis mark used for "goma" and "auto".
	p.FillPath(new(ui.Path).MoveTo(x-size*.075, y-size*.095).
		QuadTo(x+size*.095, y-size*.05, x+size*.055, y+size*.095).
		QuadTo(x-size*.085, y+size*.045, x-size*.075, y-size*.095).Close(), color)
}
