package editor

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestSidewaysGlyphUsesWholeDevicePixels(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5} {
		size := 20 / scale
		g := (&glyphCache{font: ui.Font{Family: platform.DefaultFont(), Size: size}}).get("H")
		g.placement = sideways
		offset := float32(.05)
		view := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, _ ui.Rect) {
				drawGlyph(p, g, size, 60/scale, (35+offset)/scale, s.RGB(0, 0, 0))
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

func TestVerticalArrows(t *testing.T) {
	// Under UAX #50 / CSS text-orientation: mixed, arrows (vo=R) rotate 90°
	// clockwise in vertical writing: → points down, ← points up, ↓ points left,
	// ↑ points right. Horizontal mode and TCY keep them upright.
	const size = 40
	for name, family := range map[string]string{
		"default": platform.DefaultFont(), "Mincho": "MS Mincho", "Gothic": "Yu Gothic",
	} {
		t.Run(name, func(t *testing.T) {
			e := New("窓←↑→↓↔⇒⇐⇔", family, size)
			pixels := newTester(e).Image()
			for _, sym := range []string{"←", "↑", "→", "↓", "↔", "⇒", "⇐", "⇔", "➜", "⬅", "￫"} {
				if g := e.glyphs.get(sym); g.placement != sideways {
					t.Errorf("%s: placement = %v, want sideways", sym, g.placement)
				}
			}
			if g := e.glyphs.get("→\uFE0F"); g.placement != upright {
				t.Errorf("emoji presentation arrow: placement = %v, want upright", g.placement)
			}
			if g := e.tcyGlyphs[tcyText].get("→"); g.placement != upright {
				t.Errorf("TCY arrow: placement = %v, want upright", g.placement)
			}
			checkDir := func(pixels image.Image, rect image.Rectangle, sym, want string) {
				t.Helper()
				r := softInkBounds(pixels, rect)
				if r.Empty() {
					t.Fatalf("%s: missing glyph in %v", sym, rect)
				}
				midX := (r.Min.X + r.Max.X) / 2
				midY := (r.Min.Y + r.Max.Y) / 2
				top := softInkBounds(pixels, image.Rect(r.Min.X, r.Min.Y, r.Max.X, midY))
				bot := softInkBounds(pixels, image.Rect(r.Min.X, midY, r.Max.X, r.Max.Y))
				left := softInkBounds(pixels, image.Rect(r.Min.X, r.Min.Y, midX, r.Max.Y))
				right := softInkBounds(pixels, image.Rect(midX, r.Min.Y, r.Max.X, r.Max.Y))
				switch want {
				case "down":
					if bot.Dx() <= top.Dx() {
						t.Errorf("%s: expected downward arrowhead (bot width %d > top width %d, bounds %v)", sym, bot.Dx(), top.Dx(), r)
					}
				case "up":
					if top.Dx() <= bot.Dx() {
						t.Errorf("%s: expected upward arrowhead (top width %d > bot width %d, bounds %v)", sym, top.Dx(), bot.Dx(), r)
					}
				case "left":
					if left.Dy() <= right.Dy() {
						t.Errorf("%s: expected leftward arrowhead (left height %d > right height %d, bounds %v)", sym, left.Dy(), right.Dy(), r)
					}
				case "right":
					if right.Dy() <= left.Dy() {
						t.Errorf("%s: expected rightward arrowhead (right height %d > left height %d, bounds %v)", sym, right.Dy(), left.Dy(), r)
					}
				}
			}
			wantVertical := []struct {
				row  int
				sym  string
				want string
			}{
				{1, "←", "up"},
				{2, "↑", "right"},
				{3, "→", "down"},
				{4, "↓", "left"},
			}
			for _, tc := range wantVertical {
				cell := e.geometry.Cell(0, tc.row)
				x, y := int(cell.X+(cell.W-size)/2), int(cell.Y)
				checkDir(pixels, image.Rect(x, y, x+size, y+size), tc.sym, tc.want)
			}

			// Horizontal mode keeps arrows upright.
			e.SetViewOptions(ViewOptions{Horizontal: true})
			hpixels := newTester(e).Image()
			for _, sym := range []string{"←", "↑", "→", "↓"} {
				if g := e.glyphs.get(sym); g.placement != upright {
					t.Errorf("horizontal %s: placement = %v, want upright", sym, g.placement)
				}
			}
			wantHoriz := []struct {
				row  int
				sym  string
				want string
			}{
				{1, "←", "left"},
				{2, "↑", "up"},
				{3, "→", "right"},
				{4, "↓", "down"},
			}
			for _, tc := range wantHoriz {
				cell := e.geometry.Cell(0, tc.row)
				x, y := int(cell.X), int(cell.Y+(cell.H-size)/2)
				checkDir(hpixels, image.Rect(x, y, x+size, y+size), tc.sym, tc.want)
			}
		})
	}

	if dir := os.Getenv("THEN_ARROW_SCREENSHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		sample := "## パフォーマンス低下してる説→そうでした→Codexに直させました\n矢印の確認：← ↑ → ↓ ↔ ↕ ⇒ ⇐ ⇔\n末尾"
		for _, mode := range []struct {
			name       string
			horizontal bool
		}{{"vertical", false}, {"horizontal", true}} {
			e := New(sample, platform.DefaultFont(), 24)
			e.SetViewOptions(ViewOptions{Horizontal: mode.horizontal, LineNumbers: true, LineRules: true})
			view := newTester(e)
			view.Frame()
			snap := e.Text()
			e.doc.Caret, e.doc.Anchor = snap.Len(), snap.Len()
			e.showSourceLine()
			view.Frame()
			f, err := os.Create(filepath.Join(dir, "go-arrows-"+mode.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, view.Image()); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
		}
	}
}

func TestBoxDrawingLightHorizontalOrientation(t *testing.T) {
	const size = 32
	for _, mode := range []struct {
		name       string
		horizontal bool
	}{
		{"vertical", false},
		{"horizontal", true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			e := New("本文───続き", platform.DefaultFont(), size)
			e.SetViewOptions(ViewOptions{Horizontal: mode.horizontal})
			view := newTester(e)
			for _, scale := range []float32{1, 1.25, 1.5} {
				view.SetScale(scale)
				pixels := view.Image()
				first, last := e.geometry.Cell(0, 2), e.geometry.Cell(0, 4)
				px := func(v float32) int { return int(v * scale) }
				x0, y0 := px(first.X+first.W/2), px(first.Y+first.H/2)
				x1, y1 := px(last.X+last.W/2), px(last.Y+last.H/2)
				half := px(size / 2)
				if mode.horizontal {
					for x := x0; x <= x1; x++ {
						if softInkBounds(pixels, image.Rect(x, y0-half, x+1, y0+half)).Empty() {
							t.Fatalf("gap at x=%d (scale %g)", x, scale)
						}
					}
				} else {
					for y := y0; y <= y1; y++ {
						if softInkBounds(pixels, image.Rect(x0-half, y, x0+half, y+1)).Empty() {
							t.Fatalf("gap at y=%d (scale %g)", y, scale)
						}
					}
				}
				if dir := os.Getenv("THEN_BOX_DRAWING_SCREENSHOTS"); dir != "" && scale == 1.25 {
					var buf bytes.Buffer
					if err := png.Encode(&buf, pixels); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dir, "box-drawing-"+mode.name+".png"), buf.Bytes(), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
		})
	}
}

func TestVerticalFullwidthEqualsOrientation(t *testing.T) {
	const size = 40
	for name, family := range map[string]string{
		"default":   platform.DefaultFont(),
		"Mincho":    "MS Mincho",
		"Gothic":    "Yu Gothic",
		"Yu Mincho": "Yu Mincho",
	} {
		t.Run(name, func(t *testing.T) {
			if name != "default" && !slices.ContainsFunc(ui.FontFamilies(), func(font ui.FontFamily) bool {
				return strings.EqualFold(font.Name, family)
			}) {
				t.Skipf("optional Windows font %q is not installed", family)
			}
			e := New("窓＝＝＝゠", family, size)
			pixels := newTester(e).Image()
			for _, tc := range []struct {
				row int
				sym string
			}{
				{1, "＝"},
				{2, "＝"},
				{3, "＝"},
				{4, "゠"},
			} {
				cell := e.geometry.Cell(0, tc.row)
				x, y := int(cell.X+(cell.W-size)/2), int(cell.Y)
				r := softInkBounds(pixels, image.Rect(x, y, x+size, y+size)).Sub(image.Pt(x, y))
				if r.Empty() {
					t.Fatalf("%s: missing glyph at row %d", tc.sym, tc.row)
				}
				if r.Dy() <= r.Dx() {
					t.Errorf("vertical %s (%s): expected taller-than-wide vertical bars, got bounds %v", tc.sym, family, r)
				}
			}
			if g := e.tcyGlyphs[tcyText].get("＝"); g.placement != upright {
				t.Errorf("TCY ＝: placement = %v, want upright", g.placement)
			}

			// Horizontal mode keeps ＝ and ゠ horizontal (wider than tall).
			e.SetViewOptions(ViewOptions{Horizontal: true})
			hpixels := newTester(e).Image()
			for _, tc := range []struct {
				row int
				sym string
			}{
				{1, "＝"},
				{4, "゠"},
			} {
				cell := e.geometry.Cell(0, tc.row)
				x, y := int(cell.X), int(cell.Y+(cell.H-size)/2)
				r := softInkBounds(hpixels, image.Rect(x, y, x+size, y+size)).Sub(image.Pt(x, y))
				if r.Empty() {
					t.Fatalf("horizontal %s: missing glyph", tc.sym)
				}
				if r.Dx() <= r.Dy() {
					t.Errorf("horizontal %s (%s): expected wider-than-tall horizontal bars, got bounds %v", tc.sym, family, r)
				}
			}
		})
	}

	if dir := os.Getenv("THEN_EQUALS_SCREENSHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		sample := "文：；！？\n＜＞｜￣\n〝文〟〰\n─━│–\n前文\n＝＝＝\nジャン゠バルジャン\n後文"
		for _, mode := range []struct {
			name       string
			horizontal bool
		}{{"vertical", false}, {"horizontal", true}} {
			e := New(sample, platform.DefaultFont(), 24)
			e.SetViewOptions(ViewOptions{Horizontal: mode.horizontal, LineNumbers: true, LineRules: true})
			view := newTester(e)
			view.Frame()
			f, err := os.Create(filepath.Join(dir, "go-equals-"+mode.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, view.Image()); err != nil {
				t.Fatal(err)
			}
			_ = f.Close()
		}
	}
}

func inkBounds(pixels image.Image, rect image.Rectangle) image.Rectangle {
	return inkBoundsThreshold(pixels, rect, 0x9000)
}

func softInkBounds(pixels image.Image, rect image.Rectangle) image.Rectangle {
	return inkBoundsThreshold(pixels, rect, 0xe000)
}

func inkBoundsThreshold(pixels image.Image, rect image.Rectangle, threshold uint32) image.Rectangle {
	var bounds image.Rectangle
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			r, g, b, _ := pixels.At(x, y).RGBA()
			if max(r, g, b) < threshold {
				bounds = bounds.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return bounds
}

func TestVerticalSymbolOrientation(t *testing.T) {
	for _, family := range []string{platform.DefaultFont(), "MS Mincho", "Yu Gothic"} {
		e := New("文：；", family, 40)
		newTester(e).Image()
		for _, r := range "：；＜＞━│┌" {
			if e.glyphs.get(string(r)).placement != sideways || e.tcyGlyphs[tcyText].get(string(r)).placement != upright {
				t.Errorf("%s %c orientation", family, r)
			}
		}
		for _, r := range "｜￣〝〞〟〰｢｣‐‑‒–‗․‹›‾⁅⁆" {
			if fallbackFor(r) != sideways {
				t.Errorf("%c fallback", r)
			}
		}
	}
}
