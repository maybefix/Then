package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestPaperColumnsAndPan(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		name := "vertical"
		if horizontal {
			name = "horizontal"
		}
		t.Run(name, func(t *testing.T) {
			s := Paper{Width: 480, Height: 580, Inner: 50, Outer: 38, Top: 44, Bottom: 36, FontSize: 16, Scale: 1, Spread: true, TwoColumns: true, Gap: 32}
			opts := ViewOptions{Paged: true, Paper: s, Horizontal: horizontal, VerticalPageFlow: true, LineHeight: 1.65, LineRules: true}
			e := New(strings.Repeat("　海の見える坂道をゆっくりと下りていく。水面を渡る風が潮の香りを運んできた。\n「もうすぐ駅だね」\n", 90), platform.DefaultFont(), 16)
			e.SetViewOptions(opts)
			v := ui.NewTester(func() { e.WritingView(false) }, 560, 650)
			v.Frame()
			second := e.geometry.SecondLine
			if second <= 0 || e.pages.starts[1] != 2*second {
				t.Fatalf("columns %d, starts %v", second, e.pages.starts)
			}
			a, b := e.geometry.Cell(0, 0), e.geometry.Cell(second, 0)
			stride := b.Y - a.Y
			if horizontal {
				stride = b.X - a.X
			}
			if stride-e.geometry.PageMeasure != s.Gap {
				t.Fatalf("stride %v", stride)
			}
			save := func(suffix string) {
				if dir := os.Getenv("THEN_PAPER_PNG"); dir != "" {
					writePagePNG(t, filepath.Join(dir, name+suffix+".png"), v.Image())
				}
			}
			save("-columns")
			click := func(r ui.Rect) { v.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + 2}) }
			click(b)
			if col, _ := e.caret(); col != second {
				t.Fatalf("second column hit %d want %d", col, second)
			}
			v.Compose("なみ", 2)
			v.Type("波")
			if !strings.Contains(e.Text().String(), "波") {
				t.Fatal("column input")
			}
			bar, ok := v.Find("本文スクロール")
			if !ok {
				t.Fatal("missing scrollbar")
			}
			from, to := bar.X+bar.W-18, bar.X+2
			if horizontal {
				from, to = bar.X+18, bar.X+bar.W-2
			}
			y := bar.Y + bar.H/2
			v.Press(ui.Point{X: from, Y: y}, 0)
			v.MoveTo(ui.Point{X: to, Y: y})
			v.Release(ui.Point{X: to, Y: y})
			v.Frame()
			if e.pages.panX < 445 {
				t.Fatalf("drag only reached %v, bar %v", e.pages.panX, bar)
			}
			save("-pan")
			e.paperPage(1)
			target := e.geometry.SecondLine
			r := e.geometry.Cell(target, 0)
			e.paperPage(0)
			click(r)
			if col, _ := e.caret(); col != target || e.pages.current != 1 {
				t.Fatalf("far sheet got line %d page %d want %d at %v", col, e.pages.current, target, r)
			}
			v.Type("浜")
			if !strings.Contains(e.Text().String(), "浜") {
				t.Fatal("far sheet input")
			}
			e.Load("一枚目\n[(pb)]\n二枚目")
			v.Frame()
			if len(e.pages.starts) != 3 || e.pages.seconds[0] != 0 {
				t.Fatalf("forced break %v %v", e.pages.starts, e.pages.seconds)
			}
		})
	}
}
