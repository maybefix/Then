package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestNotationActiveLineAndSourceEditing(t *testing.T) {
	const source = "前の段落\n｜灯台《とうだい》[12(tcy)][光(em,dot)]。\n後の段落"
	e := New(source, platform.DefaultFont(), 22)
	view := newTester(e)
	visible := func(col int) string {
		var s strings.Builder
		for _, cell := range e.layout.Column(e.Text(), col).Cells {
			s.WriteString(cell.Text)
		}
		return s.String()
	}
	if got := visible(1); got != "灯台12光。" {
		t.Fatalf("inactive line: %q", got)
	}
	text := e.Text()
	cell := e.geometry.Cell(1, 2)
	want := e.layout.Column(text, 1).Position(2).Index
	view.ClickAt(ui.Point{X: cell.X + cell.W/2, Y: cell.Y})
	if e.doc.Caret != want || !strings.Contains(visible(1), "《とうだい》") {
		t.Fatalf("pointer opens source line with caret %d (want %d): %q", e.doc.Caret, want, visible(1))
	}
	view.Compose("あかり", 3)
	view.Type("明かり")
	if !strings.Contains(e.Text().String(), "明かり[12(tcy)]") {
		t.Fatalf("edit changed source notation: %q", e.Text().String())
	}
	view.Key(ui.Cmd, ui.KeyZ)
	view.Key(ui.Cmd, ui.KeyHome)
	if e.Text().String() != source || visible(1) != "灯台12光。" {
		t.Fatalf("undo/leave line: source %q, shown %q", e.Text().String(), visible(1))
	}
	view.Command("selectAll")
	view.Command("copy")
	if view.Clipboard() != source {
		t.Fatalf("copied formatted text instead of source: %q", view.Clipboard())
	}
}
