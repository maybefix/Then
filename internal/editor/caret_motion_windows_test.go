package editor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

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
		if e.Text().String() != "春の" || e.cursorMotion.dx != 0 || e.cursorMotion.dy != 0 {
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
