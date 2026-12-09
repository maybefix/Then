package editor

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestPagedWriting(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		name := "vertical-rtl"
		if horizontal {
			name = "horizontal-down"
		}
		t.Run(name, func(t *testing.T) {
			text := "# 字詰めの確認\n" + strings.Repeat("原稿と Hello world 15。\n", 7) + "最終ページ"
			e := New(text, platform.DefaultFont(), 20)
			e.SetViewOptions(ViewOptions{Paged: true, Horizontal: horizontal, VerticalPageFlow: horizontal,
				Manuscript: &Manuscript{Chars: 18, Lines: 4, Grid: true, Boundaries: true}})
			view := newTester(e)
			view.Frame()
			if got := e.pages.content; got.W < 130 || got.H < 130 || e.pages.sheet.X != 20 || e.pages.sheet.Y != 20 {
				t.Fatalf("sheet %v, content %v", e.pages.sheet, got)
			}
			if len(e.pages.starts) != 4 || e.pages.starts[1] != 4 || e.pages.starts[2] != 8 {
				t.Fatalf("page starts %v", e.pages.starts)
			}
			if dir := os.Getenv("THEN_PAGE_SCREENSHOTS"); dir != "" {
				writePagePNG(t, filepath.Join(dir, "go-paged-"+name+".png"), view.Image())
			}

			// Click an actual page button and then turn a page with the wheel.
			x, y := float32(20), float32(240)
			if horizontal {
				x, y = 430, 460
			}
			view.ClickAt(ui.Point{X: x, Y: y})
			if e.pages.current != 1 || e.Selection().Caret() != 0 {
				t.Fatalf("button changed page to %d and selection to %+v", e.pages.current, e.Selection())
			}
			view.Scroll(ui.Point{X: 420, Y: 180}, 0, 80)
			view.Scroll(ui.Point{X: 420, Y: 180}, 0, -80)
			if e.pages.current != 2 {
				t.Fatalf("wheel or throttle left page %d", e.pages.current)
			}
			view.Advance(300 * time.Millisecond)
			view.Scroll(ui.Point{X: 420, Y: 180}, 0, -80)
			if e.pages.current != 1 {
				t.Fatalf("wheel back left page %d", e.pages.current)
			}
			if _, _, visible := e.BoundsForRange(ui.TextInputRange{}); visible {
				t.Fatal("first page caret reported visible on another page")
			}
			r := e.geometry.Cell(4, 0)
			view.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			if col, _ := e.caret(); col != 4 {
				t.Fatalf("clicked line 4, caret on %d", col)
			}
			view.Key(0, ui.KeyPageDown)
			if e.pages.current != 2 {
				t.Fatalf("PageDown left page %d", e.pages.current)
			}
			before := e.Text().String()
			view.Type("文")
			if e.Text().String() == before || e.pages.current != 2 {
				t.Fatal("editing the last page did not keep the caret there")
			}
			if dir := os.Getenv("THEN_PAGE_SCREENSHOTS"); dir != "" {
				writePagePNG(t, filepath.Join(dir, "go-paged-last-"+name+".png"), view.Image())
			}
		})
	}
}

func TestPageBreaksFitDisplayLines(t *testing.T) {
	e := New("# 長い見出し\n"+strings.Repeat("本文です。\n", 30), platform.DefaultFont(), 20)
	e.SetViewOptions(ViewOptions{Paged: true, Horizontal: true})
	e.resize(540, 220)
	g := e.geometry
	for i := 1; i < len(e.pages.starts); i++ {
		first, end := e.pages.starts[i-1], e.pages.starts[i]
		if g.LineStart(end)-g.LineStart(first) > e.pages.content.H+.001 {
			t.Fatalf("lines %d..%d overflow the page", first, end)
		}
		if end < e.layout.Columns() && g.LineStart(end+1)-g.LineStart(first) <= e.pages.content.H {
			t.Fatalf("another line fits after line %d", end-1)
		}
	}
}

func writePagePNG(t *testing.T, name string, pixels image.Image) {
	t.Helper()
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, pixels); err != nil {
		t.Fatal(err)
	}
}
