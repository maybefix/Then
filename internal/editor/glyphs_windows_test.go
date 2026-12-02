package editor

import (
	"bytes"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestSidewaysGlyphUsesWholeDevicePixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		size := 20 / scale
		g := (&glyphCache{font: ui.Font{Family: platform.DefaultFont(), Size: size}}).get("H")
		g.placement = sideways
		offset := float32(.05)
		view := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Draw(func(p *ui.Painter, _ ui.Rect) {
				drawGlyph(p, g, size, 60/scale, (35+offset)/scale, ui.RGB(0, 0, 0))
			})
		}, 100, 90)
		view.SetScale(scale)
		first := view.Image()
		before := bytes.Clone(first.Pix)
		offset = .27
		view.Frame()
		if inkBounds(first, image.Rect(45, 35, 75, 60)).Empty() || !bytes.Equal(before, view.Image().Pix) {
			t.Fatalf("sideways glyph at scale %g changes coverage within the same device pixel", scale)
		}
	}
}

func TestVerticalJapanesePunctuation(t *testing.T) {
	for name, family := range map[string]string{
		"default": platform.DefaultFont(), "Mincho": "MS Mincho", "Gothic": "Yu Gothic",
	} {
		t.Run(name, func(t *testing.T) {
			if name != "default" && !slices.ContainsFunc(ui.FontFamilies(), func(font ui.FontFamily) bool {
				return strings.EqualFold(font.Name, family)
			}) {
				t.Skipf("optional Windows font %q is not installed", family)
			}
			const size = 40
			e := New("窓、。「」ーっ", family, size)
			pixels := newTester(e).Image()
			for row, mark := range []string{"、", "。", "「", "」", "ー", "っ"} {
				cell := e.geometry.Cell(0, row+1)
				x, y := int(cell.X+(cell.W-size)/2), int(cell.Y)
				r := inkBounds(pixels, image.Rect(x, y, x+size, y+size)).Sub(image.Pt(x, y))
				if r.Empty() {
					t.Fatalf("%s: missing glyph at row %d", mark, row+1)
				}
				switch mark {
				case "、", "。":
					if r.Min.X < size*3/5 || r.Max.Y > size/2 {
						t.Errorf("%s: outside upper-right of cell: %v", mark, r)
					}
				case "「":
					if r.Dx() <= r.Dy() || r.Min.Y < size/2 {
						t.Errorf("%s: expected horizontal bracket in lower half: %v", mark, r)
					}
				case "」":
					if r.Dx() <= r.Dy() || r.Max.Y > size/2 {
						t.Errorf("%s: expected horizontal bracket in upper half: %v", mark, r)
					}
				case "ー":
					if r.Dy() < 2*r.Dx() || r.Min.X > size/2 || r.Max.X < size/2 {
						t.Errorf("%s: expected a centered vertical stroke: %v", mark, r)
					}
				case "っ":
					g := e.glyphs.get(mark)
					if g.placement != upright || slices.Equal(g.shaped, ui.Shape(mark, e.glyphs.font)) {
						t.Errorf("%s: expected a small kana vertical form", mark)
					}
				}
			}
		})
	}
}

func inkBounds(pixels image.Image, rect image.Rectangle) image.Rectangle {
	var bounds image.Rectangle
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			r, g, b, _ := pixels.At(x, y).RGBA()
			if max(r, g, b) < 0x9000 {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bounds
}
