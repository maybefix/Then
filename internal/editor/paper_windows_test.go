package editor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestPaperEditing(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		name := "vertical"
		if horizontal {
			name = "horizontal"
		}
		t.Run(name, func(t *testing.T) {
			family := platform.DefaultFont()
			text := "# 海辺の町\n" + strings.Repeat("　海の見える坂道を、ゆっくりと下りていった。朝の光が、水面にきらきらと反射している。\n「次の列車は 10:15 だよ」\n", 60)
			e := New(text, family, 14)
			s := Paper{Width: 400, Height: 560, Inner: 50, Outer: 30, Top: 40, Bottom: 36, FontSize: 16, Scale: 1, Spread: true}
			apply := func() {
				e.SetFont(family, s.FontSize*s.Scale)
				e.SetViewOptions(ViewOptions{Paper: s, Paged: true, VerticalPageFlow: true, Horizontal: horizontal, LineHeight: 1.7})
			}
			apply()
			v := newTester(e)
			v.Frame()
			starts := slices.Clone(e.pages.starts)
			lineStarts := make([]int, e.layout.Columns())
			for i := range lineStarts {
				lineStarts[i] = e.layout.Column(e.Text(), i).Start
			}
			if len(starts) < 6 {
				t.Fatal(starts)
			}
			for _, zoom := range []float32{.5, 1.35, 3, .85} {
				s.Scale = zoom
				apply()
				e.resize(520, 370)
				v.Frame()
				if !slices.Equal(starts, e.pages.starts) || e.pages.sheet.W != s.Width*zoom {
					t.Fatalf("zoom %v: %v vs %v", zoom, starts, e.pages.starts)
				}
				for i, index := range lineStarts {
					if e.layout.Column(e.Text(), i).Start != index {
						t.Fatalf("line %d moved at zoom %v", i, zoom)
					}
				}
			}
			if dir := os.Getenv("THEN_PAPER_PNG"); dir != "" {
				writePagePNG(t, filepath.Join(dir, name+".png"), v.Image())
			}
			e.paperPage(1)
			r := e.geometry.Cell(starts[1], 0)
			e.paperPage(0)
			v.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			if col, _ := e.caret(); col != starts[1] || e.pages.current != 1 {
				t.Fatalf("second sheet: caret %d page %d want %d at %v", col, e.pages.current, starts[1], r)
			}
			v.Compose("はる", 2)
			mark, marked := e.MarkedRange()
			if _, _, visible := e.BoundsForRange(mark); !marked || !visible {
				t.Fatal("composition on second sheet is not visible")
			}
			v.Type("春")
			if !strings.Contains(e.Text().String(), "春") {
				t.Fatal("input lost")
			}
			v.Scroll(ui.Point{X: 420, Y: 200}, 0, 100)
			if e.pages.panY != 100 {
				t.Fatalf("scroll %v", e.pages.panY)
			}
			s.Spread = false
			apply()
			v.Frame()
			if e.pages.current != 1 {
				t.Fatal("lost caret page")
			}
			if dir := os.Getenv("THEN_PAPER_PNG"); dir != "" {
				writePagePNG(t, filepath.Join(dir, name+"-single.png"), v.Image())
			}
			s.Inner += 90
			s.Top += 90
			apply()
			v.Frame()
			if len(e.pages.starts) <= len(starts) {
				t.Fatal("larger margins should reduce page capacity")
			}
			e.SetViewOptions(ViewOptions{Paged: true})
			if e.paperActive() || e.pages.sheet.X != 20 {
				t.Fatal("original pages not restored")
			}
		})
	}
}
