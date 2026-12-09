package editor

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestWindowsIMECandidateOutsideMarkedRows(t *testing.T) {
	for _, tc := range []struct {
		name       string
		rowsToEnd  int
		composing  string
		candidate  int
		typewriter bool
	}{
		{"same column", 16, "日本語", 0, true},
		{"ends at wrap", 2, "日本", 0, false},
		{"continues after wrap", 2, "日本語", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New(strings.Repeat("ア", 60), platform.DefaultFont(), 22)
			view := newTester(e)
			e.SetTypewriter(tc.typewriter)
			firstRow := e.geometry.Rows() - tc.rowsToEnd
			cell := e.geometry.Cell(0, firstRow)
			view.ClickAt(ui.Point{X: cell.X + cell.W/2, Y: cell.Y})
			view.Compose(tc.composing, len([]rune(tc.composing)))

			markedRows := min(tc.rowsToEnd, len([]rune(tc.composing)))
			tail := e.geometry.Cell(0, firstRow+markedRows-1)
			top := cell.Y
			if tc.candidate > 0 {
				top = e.geometry.Cell(tc.candidate, 0).Y
			}
			anchor, active := view.TextCaret()
			if !active || anchor.X <= cell.X+cell.W || anchor.Y > top ||
				math.Abs(float64(anchor.Y+anchor.H-tail.Y-tail.H-4)) > 1 {
				t.Fatalf("native anchor %+v, active=%v, marked cell %+v", anchor, active, cell)
			}
			mark, _ := e.MarkedRange()
			bounds, actual, ok := e.BoundsForRange(mark)
			start := e.geometry.Cell(0, firstRow)
			if !ok || bounds.X != start.X || bounds.Y != start.Y || actual.Start != mark.Start {
				t.Fatalf("marked range geometry %+v, actual %+v, ok=%v; starts at %+v", bounds, actual, ok, start)
			}
			if dir := os.Getenv("THEN_IME_GEOMETRY_SCREENSHOTS"); dir != "" && tc.candidate > 0 {
				writePagePNG(t, filepath.Join(dir, "go-ime-marked-across-columns.png"), view.Image())
			}
		})
	}
}

func TestWindowsIMESelectionBeforeFirstComposition(t *testing.T) {
	e := New(strings.Repeat("春", 80), platform.DefaultFont(), 22)
	view := newTester(e)
	first := e.geometry.Rows() - 2
	for _, reversed := range []bool{false, true} {
		e.doc.Anchor, e.doc.Caret = first, first+4
		if reversed {
			e.doc.Anchor, e.doc.Caret = e.doc.Caret, e.doc.Anchor
		}
		view.Frame()
		right := e.geometry.Cell(0, first)
		tail := e.geometry.Cell(0, first+1)
		anchor, active := view.TextCaret()
		if !active || anchor.X <= right.X+right.W || anchor.Y > e.geometry.Cell(1, 0).Y ||
			math.Abs(float64(anchor.Y+anchor.H-tail.Y-tail.H-4)) > 1 {
			t.Fatalf("anchor for selection, reversed=%v: %+v (active %v)", reversed, anchor, active)
		}
	}
}

func TestWindowsIMEReconversionUsesLocalContext(t *testing.T) {
	prefix, suffix := strings.Repeat("𠮷", 70)+"灯", strings.Repeat("𠮷", 70)
	line := prefix + "原稿" + suffix
	e := New("別の段落\n"+line+"\n次の段落", platform.DefaultFont(), 22)
	lineStart := len([]rune("別の段落\n"))
	a := lineStart + len([]rune(prefix))
	b := a + 2
	e.doc.Anchor, e.doc.Caret = b, a
	selected := e.Selection().Range
	got, actual := e.TextForRange(ui.TextInputRange{End: 2048})
	if actual.Start > selected.Start || actual.End < selected.End ||
		selected.Start-actual.Start > 65 || actual.End-selected.End > 65 ||
		!strings.Contains(got, "灯原稿𠮷") || strings.ContainsRune(got, '\n') {
		t.Fatalf("local context %q, range %+v, selection %+v", got, actual, selected)
	}
	if got, actual := e.TextForRange(selected); got != "原稿" || actual != selected {
		t.Fatalf("exact selection: %q %+v", got, actual)
	}
	e.doc.Anchor, e.doc.Caret = lineStart-2, lineStart
	if got, actual := e.TextForRange(ui.TextInputRange{End: 2048}); !strings.HasSuffix(got, "落\n") || actual.End != e.Selection().Range.End {
		t.Fatalf("selection through newline: %q %+v", got, actual)
	}
}

func TestWindowsIMECandidateStaysNearMarkedTextOnPage(t *testing.T) {
	e := New("隣にある長い本文です。\n短い文", platform.DefaultFont(), 22)
	e.SetViewOptions(ViewOptions{Paged: true, LineHeight: 1.82})
	view := newTester(e)
	cell := e.geometry.Cell(1, 0)
	view.ClickAt(ui.Point{X: cell.X + cell.W/2, Y: cell.Y})
	view.Compose("日本", 2)
	anchor, active := view.TextCaret()
	tail := e.geometry.Cell(1, 1)
	if !active || anchor.X != cell.X+cell.W+4 || math.Abs(float64(anchor.Y+anchor.H-tail.Y-tail.H-4)) > .01 {
		t.Fatalf("candidate anchor %+v, active=%v, first cell %+v, last cell %+v", anchor, active, cell, tail)
	}
}

func TestWindowsIMEAnchorUpdatesAfterScrollAndCancel(t *testing.T) {
	e := New(strings.Repeat("ア", 1500), platform.DefaultFont(), 22)
	view := newTester(e)
	view.Key(0, ui.KeyDown)
	before, _ := view.TextCaret()
	view.Compose("にほ", 2)
	view.Scroll(ui.Point{X: 420, Y: 180}, 0, 50)
	if scroll := e.geometry.Scroll; scroll <= 0 {
		t.Fatalf("expected horizontal scroll, got %f", scroll)
	}
	// The first column has left the viewport at this offset.
	index := e.Selection().Caret()
	if _, _, ok := e.BoundsForRange(ui.TextInputRange{Start: index, End: index}); ok {
		t.Fatal("offscreen caret returned valid geometry")
	}
	e.SetScrollUnit(1)
	view.Frame()
	view.Compose("", 0)
	after, active := view.TextCaret()
	_, row := e.caret()
	if !active || row != 1 || before != after {
		t.Fatalf("cancel returned anchor %+v (active %v), want %+v at the original row 1", after, active, before)
	}
}

func TestWindowsIMECandidateBelowHorizontalMarkedText(t *testing.T) {
	e := New(strings.Repeat("ア", 60), platform.DefaultFont(), 22)
	e.SetViewOptions(ViewOptions{Horizontal: true, LineHeight: 1.82, Measure: .75})
	view := newTester(e)
	first := e.geometry.Rows() - 2
	cell := e.geometry.Cell(0, first)
	view.ClickAt(ui.Point{X: cell.X, Y: cell.Y + cell.H/2})
	view.Compose("日本語", 3)
	mark, _ := e.MarkedRange()
	bounds, actual, ok := e.BoundsForRange(mark)
	tail := e.geometry.Cell(0, first+1)
	if !ok || bounds.X != cell.X || bounds.Y != cell.Y || math.Abs(float64(bounds.X+bounds.W-tail.X-tail.W)) > .01 ||
		actual != (ui.TextInputRange{Start: first, End: first + 2}) {
		t.Fatalf("first-line marked bounds %+v, range %+v, visible=%v", bounds, actual, ok)
	}
	anchor, active := view.TextCaret()
	secondLine := e.geometry.Cell(1, 0)
	if !active || anchor.X != secondLine.X || anchor.Y+anchor.H != secondLine.Y+secondLine.H {
		t.Fatalf("candidate anchor %+v, active=%v, second line %+v", anchor, active, secondLine)
	}
}
