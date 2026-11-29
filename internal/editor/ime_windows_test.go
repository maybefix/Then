package editor

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestWindowsIMECandidateJustBelowMarkedRows(t *testing.T) {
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
			view.ClickAt(cell.X+cell.W/2, cell.Y)
			view.Compose(tc.composing, len([]rune(tc.composing)))

			row := firstRow
			if tc.candidate > 0 {
				row = 0
			}
			cell = e.geometry.Cell(tc.candidate, row)
			markedRows := min(tc.rowsToEnd, len([]rune(tc.composing)))
			if tc.candidate > 0 {
				markedRows = len([]rune(tc.composing)) - tc.rowsToEnd
			}
			tail := e.geometry.Cell(tc.candidate, row+markedRows-1)
			anchor, active := view.TextCaret()
			if !active || anchor.X <= cell.X+cell.W || anchor.H != 1 ||
				math.Abs(float64(anchor.Y+anchor.H-tail.Y-tail.H-4)) > 1 {
				t.Fatalf("native anchor %+v, active=%v, marked cell %+v", anchor, active, cell)
			}
			mark, _ := e.MarkedRange()
			bounds, actual, ok := e.BoundsForRange(mark)
			start := e.geometry.Cell(0, firstRow)
			if !ok || bounds.X != start.X || bounds.Y != start.Y || actual.Start != mark.Start {
				t.Fatalf("marked range geometry %+v, actual %+v, ok=%v; starts at %+v", bounds, actual, ok, start)
			}
		})
	}
}

func TestWindowsIMECandidateStaysNearMarkedTextOnPage(t *testing.T) {
	e := New("隣にある長い本文です。\n短い文", platform.DefaultFont(), 22)
	e.SetViewOptions(ViewOptions{Paged: true, LineHeight: 1.82})
	view := newTester(e)
	cell := e.geometry.Cell(1, 0)
	view.ClickAt(cell.X+cell.W/2, cell.Y)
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
	view.Scroll(420, 180, 0, 50)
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
	view.ClickAt(cell.X, cell.Y+cell.H/2)
	view.Compose("日本語", 3)
	mark, _ := e.MarkedRange()
	bounds, actual, ok := e.BoundsForRange(mark)
	if !ok || bounds.X != cell.X || bounds.Y != cell.Y || bounds.W != 2*cell.W ||
		actual != (ui.TextInputRange{Start: first, End: first + 2}) {
		t.Fatalf("first-line marked bounds %+v, range %+v, visible=%v", bounds, actual, ok)
	}
	anchor, active := view.TextCaret()
	secondLine := e.geometry.Cell(1, 0)
	if !active || anchor.X != secondLine.X || anchor.Y+anchor.H != secondLine.Y+secondLine.H {
		t.Fatalf("candidate anchor %+v, active=%v, second line %+v", anchor, active, secondLine)
	}
}
