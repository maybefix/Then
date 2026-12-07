package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/platform"
)

// Ctrl/⌘ outside a link selects the source line, as ProseMirror's paragraph
// selection does in Then 6b8766b. A drag, a cancel or Shift keeps the
// ordinary selection. (The Tester cannot hold a modifier during a drag, so
// the events go to the editor directly.)
func TestCtrlPressSelectsLine(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		e := New("一行目です\n二行目です", platform.DefaultFont(), 22)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal})
		view := newTester(e)
		view.Frame()
		point := func(at int) (float32, float32) {
			r, _, ok := e.BoundsForRange(document.UTF16Range(e.Text(), at, at+1))
			if !ok {
				t.Fatalf("no bounds for %d", at)
			}
			return r.X + r.W/2, r.Y + r.H/2
		}
		send := func(kind ui.PointerEventKind, at int, mods ui.Modifiers) {
			x, y := point(at)
			e.handlePointer(ui.PointerEvent{Kind: kind, X: x, Y: y, Mods: mods, Clicks: 1})
		}
		selected := func() (int, int) { return e.doc.Range() }
		reset := func() { e.doc.Anchor, e.doc.Caret = 0, 0 }

		send(ui.PointerPress, 7, ui.Ctrl)
		send(ui.PointerRelease, 7, ui.Ctrl)
		if a, b := selected(); a != 6 || b != 11 {
			t.Fatalf("horizontal=%v: Ctrl click selected %d-%d, want the second line 6-11", horizontal, a, b)
		}
		reset()
		send(ui.PointerPress, 1, ui.Ctrl)
		send(ui.PointerMove, 3, ui.Ctrl)
		send(ui.PointerRelease, 3, ui.Ctrl)
		if a, b := selected(); a == 0 && b == 5 || a == b {
			t.Fatalf("horizontal=%v: Ctrl drag selected %d-%d", horizontal, a, b)
		}
		reset()
		send(ui.PointerPress, 1, ui.Ctrl)
		send(ui.PointerCancel, 1, ui.Ctrl)
		if a, b := selected(); a != b {
			t.Fatalf("horizontal=%v: canceled Ctrl press selected %d-%d", horizontal, a, b)
		}
		reset()
		send(ui.PointerPress, 1, ui.Ctrl|ui.Shift)
		send(ui.PointerRelease, 1, ui.Ctrl|ui.Shift)
		if a, b := selected(); a == 0 && b == 5 {
			t.Fatalf("horizontal=%v: Ctrl+Shift click selected the line", horizontal)
		}
	}
}
