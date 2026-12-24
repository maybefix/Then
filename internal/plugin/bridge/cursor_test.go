package bridge

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestSurfaceCursor(t *testing.T) {
	v := surface{render: func() { ui.Box().Style(s.Width(50), s.Height(30), s.Cursor(s.CursorResizeEW)) }}
	v.handle(message{Op: "frame", W: 100, H: 80, Scale: 1})
	for _, x := range []float32{20, 80} {
		r := v.handle(message{Op: "pointer", Pointer: ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: 15}})
		if (s.CursorShape(r.Cursor) == s.CursorResizeEW) != (x < 50) {
			t.Fatalf("x=%v cursor=%d", x, r.Cursor)
		}
	}
}
