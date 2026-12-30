package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestWrappedCaretMotion(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		for _, mode := range []string{"type", "compose", "arrow", "reduced"} {
			e := New("", platform.DefaultFont(), 22)
			e.SetViewOptions(ViewOptions{Horizontal: horizontal})
			v := newTester(e)
			if mode == "reduced" {
				v.SetPreferences(ui.Preferences{ReduceMotion: true})
			}
			n := e.geometry.Rows()
			line := strings.Repeat("春", n)
			v.Type(line)
			forward, back := ui.KeyDown, ui.KeyUp
			if horizontal {
				forward, back = ui.KeyRight, ui.KeyLeft
			}
			if mode == "arrow" {
				v.Type("風")
				v.Key(0, back)
				if col, _ := e.caret(); col == 1 {
					v.Key(0, back)
				}
			}
			v.Advance(caretDuration)
			check := func(col int) {
				t.Helper()
				m := e.cursorMotion
				actual, _ := e.caret()
				if actual != col || (mode == "reduced" && m.valid) || (mode != "reduced" && (m.col != col || m.dx == 0 || m.dy == 0)) {
					t.Fatalf("%s horizontal=%v n=%d actual=%d want=%d motion=%+v", mode, horizontal, n, actual, col, m)
				}
			}
			switch mode {
			case "compose":
				v.Compose("か", 1)
			case "arrow":
				v.Key(0, forward)
			default:
				v.Type("風")
			}
			check(1)
			v.Advance(16 * time.Millisecond)
			if dir := os.Getenv("THEN_CURSOR_PNG"); dir != "" && mode == "type" {
				name := "vertical.png"
				if horizontal {
					name = "horizontal.png"
				}
				writePagePNG(t, filepath.Join(dir, name), v.Image())
			}
			v.Advance(caretDuration)
			switch mode {
			case "compose":
				v.Compose("", 0)
			case "arrow":
				v.Key(0, back)
			default:
				v.Key(0, ui.KeyBackspace)
			}
			check(0)
		}
	}
}

func TestEnterCaretMotion(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		for _, tail := range []string{"", "遠い島。"} {
			const line = "春の海を越えて見える"
			e := New(line+tail, platform.DefaultFont(), 22)
			e.SetViewOptions(ViewOptions{Horizontal: horizontal})
			v := newTester(e)
			before := e.geometry.Caret(0, 10)
			v.ClickAt(ui.Point{X: before.X + before.W/2, Y: before.Y + before.H/2})
			v.Advance(caretDuration)
			v.Key(0, ui.KeyEnter)
			m := e.cursorMotion
			if e.Text().String() != line+"\n"+tail || e.doc.Caret != 11 || m.col != 1 || m.row != 0 || m.dx == 0 || m.dy == 0 {
				t.Fatalf("horizontal=%v text=%q motion=%+v", horizontal, e.Text().String(), m)
			}
			v.Advance(16 * time.Millisecond)
			if dir := os.Getenv("THEN_CURSOR_PNG"); dir != "" && tail != "" && !horizontal {
				writePagePNG(t, filepath.Join(dir, "enter.png"), v.Image())
			}
			v.Advance(caretDuration)
			v.Key(0, ui.KeyEnter)
			if e.cursorMotion.col != 2 || e.cursorMotion.dx == 0 && e.cursorMotion.dy == 0 {
				t.Fatal("blank line", horizontal)
			}
			v.Advance(caretDuration)
			v.Key(0, ui.KeyBackspace)
			if e.cursorMotion.col != 1 || e.cursorMotion.dx == 0 && e.cursorMotion.dy == 0 {
				t.Fatal("join blank line", horizontal)
			}
			v.Advance(caretDuration)
			from := e.geometry.Caret(1, 0)
			v.Key(0, ui.KeyBackspace)
			m = e.cursorMotion
			if e.Text().String() != line+tail || e.doc.Caret != 10 || m.dx != from.X-before.X || m.dy != from.Y-before.Y {
				t.Fatalf("join horizontal=%v text=%q motion=%+v", horizontal, e.Text().String(), m)
			}
			v.Advance(16 * time.Millisecond)
			if dir := os.Getenv("THEN_CURSOR_PNG"); dir != "" && tail != "" && !horizontal {
				writePagePNG(t, filepath.Join(dir, "join.png"), v.Image())
			}
		}
	}
}

func TestClickCaretMotion(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		e := New("春の海を越えて遠くへ行こう。\n港には白い船が待っていた。", platform.DefaultFont(), 22)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal})
		v := newTester(e)
		point := func(col, row int) ui.Point {
			r := e.geometry.Caret(col, row)
			return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		}
		v.ClickAt(point(1, 10))
		m := e.cursorMotion
		if m.col != 1 || m.row != 10 || m.dx == 0 || m.dy == 0 || e.SelectedLength() != 0 {
			t.Fatalf("click horizontal=%v: %+v", horizontal, m)
		}
		v.Advance(16 * time.Millisecond)
		if dir := os.Getenv("THEN_CURSOR_PNG"); dir != "" && !horizontal {
			writePagePNG(t, filepath.Join(dir, "click.png"), v.Image())
		}
		v.Advance(caretDuration)
		v.Press(point(0, 2), 0)
		if e.cursorMotion.dx == 0 && e.cursorMotion.dy == 0 {
			t.Fatal("press did not animate")
		}
		v.MoveTo(point(0, 5))
		v.Release(point(0, 5))
		if e.SelectedLength() != 3 || e.cursorMotion.valid {
			t.Fatal("drag", e.SelectedLength())
		}
	}
}

func TestBackspaceMotion(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		e := New("", platform.DefaultFont(), 22)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal})
		v := newTester(e)
		v.Type("春の風i")
		v.Advance(caretDuration)
		before := e.geometry.Caret(0, 4)
		v.Key(0, ui.KeyBackspace)
		end := e.geometry.Caret(0, 3)
		m := e.cursorMotion
		if e.Text().String() != "春の風" || e.doc.Caret != 3 || m.dx != before.X-end.X || m.dy != before.Y-end.Y || m.dx+m.dy <= 0 {
			t.Fatalf("backspace horizontal=%v: %+v -> %+v, motion %+v", horizontal, before, end, m)
		}
		v.Advance(16 * time.Millisecond)
		v.Key(0, ui.KeyBackspace)
		if e.doc.Caret != 2 || e.cursorMotion.dx+e.cursorMotion.dy <= 0 {
			t.Fatal("repeat", horizontal)
		}
		v.Advance(16 * time.Millisecond)
		if dir := os.Getenv("THEN_CURSOR_PNG"); dir != "" && horizontal {
			writePagePNG(t, filepath.Join(dir, "backspace.png"), v.Image())
		}
		v.Type("\n")
		v.Advance(caretDuration)
		v.Key(0, ui.KeyBackspace)
		if e.Text().String() != "春の" || e.cursorMotion.dx == 0 || e.cursorMotion.dy == 0 {
			t.Fatal("line join", horizontal)
		}
	}
}

func TestCaretMotion(t *testing.T) {
	e := New("春の窓辺に光が差し込む。", platform.DefaultFont(), 22)
	v := newTester(e)
	v.Key(0, ui.KeyDown)
	if e.doc.Caret != 1 || e.cursorMotion.dy == 0 {
		t.Fatalf("caret %d, motion %+v", e.doc.Caret, e.cursorMotion)
	}
	v.Advance(20 * time.Millisecond)
	if dir := os.Getenv("THEN_CURSOR_PNG"); dir != "" {
		writePagePNG(t, filepath.Join(dir, "mid.png"), v.Image())
	}
	v.Compose("に", 1)
	if !e.cursorMotion.valid || e.cursorMotion.row != 2 || e.cursorMotion.dy == 0 {
		t.Fatal("composition did not follow typing")
	}

	for _, horizontal := range []bool{false, true} {
		g := e.geometry
		g.Horizontal = horizontal
		now := time.Unix(100, 0)
		var m caretMotion
		start, _ := m.frame(now, g, 1, 0, 0)
		if r, active := m.frame(now, g, 1, 0, 1); !active || r != start {
			t.Fatal("start", r)
		}
		now = now.Add(caretDuration / 2)
		mid, _ := m.frame(now, g, 1, 0, 1)
		if mid == start || mid == g.Caret(0, 1) {
			t.Fatal("midpoint", mid)
		}
		if r, _ := m.frame(now, g, 1, 0, 2); r != mid {
			t.Fatal("jump", r, mid)
		}
		if r, active := m.frame(now.Add(caretDuration), g, 1, 0, 2); active || r != g.Caret(0, 2) {
			t.Fatal("end", r)
		}
		if _, active := m.frame(now.Add(caretDuration), g, 2, 0, 3); !active {
			t.Fatal("typing did not animate")
		}
		ed := New("", platform.DefaultFont(), 22)
		ed.SetViewOptions(ViewOptions{Horizontal: horizontal})
		view := newTester(ed)
		view.Type("春")
		if ed.doc.Caret != 1 || ed.cursorMotion.dx == 0 && ed.cursorMotion.dy == 0 {
			t.Fatal("typing", horizontal, ed.cursorMotion)
		}
		view.Advance(16 * time.Millisecond)
		if dir := os.Getenv("THEN_CURSOR_PNG"); dir != "" && horizontal {
			writePagePNG(t, filepath.Join(dir, "typing.png"), view.Image())
		}
	}
}

func TestVisualArrowGoal(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		e := New("", platform.DefaultFont(), 22)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal})
		v := newTester(e)
		v.Type("あんな感じになるんですかね。\n短\n「千本桜」、ELLEGARDEN「風の日」\n　あんな感じになるんです")
		back, forward, name := ui.KeyRight, ui.KeyLeft, "vertical.png"
		if horizontal {
			back, forward, name = ui.KeyUp, ui.KeyDown, "horizontal.png"
		}
		check := func(want int) {
			t.Helper()
			c, r := e.caret()
			if c != want || (c == 1 && r != 1) || (c != 1 && (e.geometry.InlineOffset(c, r) < 11.49*e.geometry.Advance() || e.geometry.InlineOffset(c, r) > 12.51*e.geometry.Advance())) {
				t.Fatalf("horizontal=%v col=%d row=%d want col=%d", horizontal, c, r, want)
			}
		}
		check(3)
		v.Key(0, back)
		check(2)
		v.Advance(caretDuration)
		if dir := os.Getenv("THEN_ARROW_PNG"); dir != "" {
			writePagePNG(t, filepath.Join(dir, name), v.Image())
		}
		v.Key(0, back)
		check(1)
		v.Key(0, back)
		check(0)
		anchor := e.doc.Caret
		for i := 1; i <= 3; i++ {
			v.Key(ui.Shift, forward)
			check(i)
			if e.doc.Anchor != anchor {
				t.Fatal("selection anchor moved")
			}
		}
	}
}
