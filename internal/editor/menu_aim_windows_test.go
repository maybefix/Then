package editor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

// Exercise the actual editor menu, with two neighboring submenu triggers.
func TestEditorMenuAim(t *testing.T) {
	for _, left := range []bool{false, true} {
		name, x := "right", float32(40)
		if left {
			name, x = "left", 810
		}
		t.Run(name, func(t *testing.T) {
			e := New("灯台の光", platform.DefaultFont(), 18)
			v := newTester(e)
			v.Resize(860, 700)
			v.Frame()
			rect := func(label string) ui.Rect {
				t.Helper()
				r, ok := v.Find(label)
				if !ok {
					t.Fatalf("missing %s: %v", label, v.Texts())
				}
				return r
			}
			const target = "記法をクリア"
			const other = "文章方向..."
			open := func() (ui.Point, ui.Point, ui.Point) {
				t.Helper()
				for range 3 {
					v.Key(0, ui.KeyEscape)
				}
				v.RightClickAt(ui.Point{X: x, Y: 35})
				row := rect("独自記法")
				from := ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}
				v.MoveTo(from)
				dest := rect(target)
				if (dest.X < row.X) != left {
					t.Fatalf("unexpected placement %v %v", row, dest)
				}
				next := rect("行の操作")
				y := next.Y + next.H/2
				edge := dest.X
				if left {
					edge += dest.W
				}
				to := ui.Point{X: dest.X + dest.W/2, Y: dest.Y + dest.H/2}
				// Cross the next row on a straight path toward the far child.
				cross := ui.Point{X: from.X + (edge-from.X)*(y-from.Y)/(to.Y-from.Y), Y: y}
				return from, cross, to
			}
			check := func(want string) {
				t.Helper()
				if !v.HasText(want) || v.HasText(target) == v.HasText(other) {
					t.Fatalf("want only %s submenu, got %v", want, v.Texts())
				}
			}
			from, cross, to := open()
			v.MoveTo(cross)
			check(target)
			if dir := os.Getenv("THEN_MENU_AIM_PNG"); dir != "" {
				writePagePNG(t, filepath.Join(dir, name+"-cross.png"), v.Image())
			}
			v.Advance(180 * time.Millisecond)
			v.MoveTo(ui.Point{X: cross.X + (to.X-cross.X)*.08, Y: cross.Y})
			v.Advance(160 * time.Millisecond)
			check(target)
			v.MoveTo(to)
			v.Advance(time.Second)
			check(target)
			from, cross, _ = open()
			v.MoveTo(ui.Point{X: from.X, Y: cross.Y})
			check(other)
			_, cross, _ = open()
			v.MoveTo(cross)
			v.Advance(220 * time.Millisecond)
			check(target)
			v.Advance(110 * time.Millisecond)
			check(other)
			_, cross, _ = open()
			v.MoveTo(cross)
			check(target)
			v.ClickAt(cross)
			check(other)
			v.Advance(time.Second)
			check(other)
		})
	}
}
