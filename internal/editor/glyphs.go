package editor

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type glyphPlacement uint8

const (
	upright glyphPlacement = iota
	cornerComma
	cornerRing
	cornerDot
	sideways
)

// These glyphs can have different punctuation shapes or kana positioning in
// vertical composition. Body text keeps its ordinary upright glyphs.
const verticalForms = "ぁぃぅぇぉっゃゅょゎゕゖァィゥェォッャュョヮヵヶｧｨｩｪｫｯｬｭｮ！？：；・々〻"

type glyph struct {
	shaped    []ui.Glyph
	width     float32
	placement glyphPlacement
}

type glyphCache struct {
	font       ui.Font
	items      map[string]glyph
	horizontal bool
}

func (c *glyphCache) get(text string) glyph {
	if g, ok := c.items[text]; ok {
		return g
	}
	r, _ := utf8.DecodeRuneInString(text)
	g := glyph{shaped: ui.Shape(text, c.font)}
	if !c.horizontal {
		g.placement = fallbackFor(r)
	}
	if !c.horizontal && (g.placement != upright || strings.ContainsRune(verticalForms, r)) {
		font := c.font
		font.Features = "vert"
		form := ui.Shape(text, font)
		if len(form) != 0 && !slices.Equal(g.shaped, form) {
			g.shaped, g.placement = form, upright
		}
	}
	for _, item := range g.shaped {
		g.width = max(g.width, item.X+item.Advance)
	}
	if len(c.items) >= 4096 || c.items == nil {
		c.items = make(map[string]glyph)
	}
	c.items[text] = g
	return g
}

func fallbackFor(r rune) glyphPlacement {
	switch {
	case strings.ContainsRune("、，､", r):
		return cornerComma
	case strings.ContainsRune("。｡", r):
		return cornerRing
	case r == '．':
		return cornerDot
	case strings.ContainsRune("「」『』（）《》〈〉【】〔〕〖〗〘〙〚〛｛｝［］｟｠()[]{}—―…‥〜～ー－＿ｰ“”‘’", r):
		return sideways
	default:
		return upright
	}
}

func drawGlyph(p *ui.Painter, g glyph, size, x, y float32, color ui.Color) {
	left, base := x-g.width/2, y+.88*size
	// The OpenType forms already include the font's placement within the em.
	switch g.placement {
	case sideways:
		// Rotate the rasterized mask onto device pixels. A fractional
		// translation here would interpolate the mask a second time.
		scale := float64(p.Scale())
		center := y + size/2
		dx := float32(math.Round(float64(x+center)*scale) / scale)
		dy := float32(math.Round(float64(center-x)*scale) / scale)
		turn := ui.Rotation(90).Then(ui.Translation(dx, dy))
		p.Transform(turn, 0, 0, func() {
			p.Glyphs(g.shaped, left, base, color)
		})
	case cornerComma, cornerRing, cornerDot:
		drawCornerMark(p, g.placement, x+.32*size, y+.19*size, size, color)
	default:
		p.Glyphs(g.shaped, left, base, color)
	}
}

// Keep the fallback inside the upper-right corner of the em regardless of
// the side bearings and baseline of the font's horizontal punctuation.
func drawCornerMark(p *ui.Painter, mark glyphPlacement, x, y, size float32, color ui.Color) {
	switch mark {
	case cornerComma:
		path := new(ui.Path).MoveTo(x-.10*size, y-.08*size).
			QuadTo(x+.04*size, y-.07*size, x+.12*size, y+.11*size).
			QuadTo(x+.08*size, y+.13*size, x+.05*size, y+.08*size).
			QuadTo(x-.01*size, y+.01*size, x-.10*size, y-.08*size).Close()
		p.FillPath(path, color)
	case cornerRing:
		p.StrokePath(new(ui.Path).Circle(x, y, .09*size), .035*size, color)
	case cornerDot:
		p.Fill(ui.Rect{X: x - .05*size, Y: y - .05*size, W: .10 * size, H: .10 * size}, color, .05*size)
	}
}
