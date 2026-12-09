package editor

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestHeadingDrawingAndSourceMapping(t *testing.T) {
	const heading = "## 窓"
	text := "前\n# 窓\n" + heading + "\n### 窓\n#### 窓\n##### 窓\n###### 窓\n" +
		"# " + strings.Repeat("長い見出し", 16) + " ###\n" +
		"```md\n# 窓\n```\n<!--\n## 窓\n-->\n後"
	for _, mode := range []struct {
		name       string
		horizontal bool
	}{
		{"vertical", false},
		{"horizontal", true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			e := New(text, platform.DefaultFont(), 24)
			e.SetViewOptions(ViewOptions{Horizontal: mode.horizontal})
			view := newTester(e)
			ink := func(pixels image.Image, cell ui.Rect) image.Rectangle {
				rect := image.Rect(int(cell.X), int(cell.Y), int(cell.X+cell.W), int(cell.Y+cell.H))
				return inkBounds(pixels, rect.Intersect(pixels.Bounds()))
			}
			pixels := view.Image()
			snapshot := e.Text()
			previousSize := float32(100)
			for level := 1; level <= 6; level++ {
				column := e.layout.Column(snapshot, level)
				cell := e.geometry.Cell(level, 0)
				size := cell.H
				if mode.horizontal {
					size = cell.W
				}
				if column.Heading != level || len(column.Cells) != 1 || column.Cells[0].Text != "窓" ||
					size >= previousSize || ink(pixels, cell).Empty() {
					t.Fatalf("H%d has incorrect size, hidden prefix or ink: %+v, %+v", level, column, cell)
				}
				previousSize = size
			}
			large, small := ink(pixels, e.geometry.Cell(1, 0)), ink(pixels, e.geometry.Cell(6, 0))
			if large.Dx() <= small.Dx() || large.Dy() <= small.Dy() {
				t.Fatalf("rendered H1 (%v) is no larger than H6 (%v)", large, small)
			}
			clickCell := func(column, row int) {
				cell := e.geometry.Cell(column, row)
				if mode.horizontal {
					view.ClickAt(ui.Point{X: cell.X, Y: cell.Y + cell.H/2})
				} else {
					view.ClickAt(ui.Point{X: cell.X + cell.W/2, Y: cell.Y})
				}
			}
			clickCell(2, 0)
			start, _ := snapshot.LineRange(2)
			if e.doc.Caret != start+len("## ") {
				t.Fatalf("click at heading title placed the caret in its marker: %d", e.doc.Caret)
			}
			view.Key(ui.Cmd, ui.KeyHome)

			longTitle := e.layout.Column(snapshot, 7)
			following := e.layout.Column(snapshot, 8)
			first, second := e.geometry.Cell(7, 0), e.geometry.Cell(8, 0)
			if !longTitle.Continues || longTitle.Heading != 1 || following.Heading != 1 ||
				following.Start != longTitle.End || ink(pixels, second).Empty() ||
				(mode.horizontal && (second.X != first.X || second.Y <= first.Y)) ||
				(!mode.horizontal && (second.Y != first.Y || second.X >= first.X)) {
				t.Fatalf("wrapped heading does not continue in writing order: %+v -> %+v", first, second)
			}
			_, longEnd := snapshot.LineRange(7)
			lastCol, lastRow := e.layout.LocateStart(snapshot, longEnd-1)
			if cell := e.layout.Column(snapshot, lastCol).Cells[lastRow]; cell.Text != "#" {
				t.Fatalf("inactive heading lost its closing hashes: %+v", cell)
			}

			// Click a continuation cell while the prefix is hidden. After
			// reflow it must still refer to the same source position.
			want := following.Position(2).Index
			clickCell(8, 2)
			col, row := e.caret()
			if e.doc.Caret != want || e.layout.Column(snapshot, col).Position(row).Index != want ||
				e.layout.Column(snapshot, 7).Cells[0].Text != "#" {
				t.Fatalf("click/reveal moved source index %d to %d (display %d,%d)", want, e.doc.Caret, col, row)
			}

			view.Key(ui.Cmd, ui.KeyHome)
			if column := e.layout.Column(snapshot, 7); column.Cells[0].Text != "長" {
				t.Fatalf("heading prefix still visible after leaving: %+v", column)
			}
			view.Key(ui.Cmd, ui.KeyEnd)
			pixels = view.Image()
			for _, line := range []int{9, 12} {
				start, end := snapshot.LineRange(line)
				col, _ := e.layout.LocateStart(snapshot, start)
				column := e.layout.Column(snapshot, col)
				if column.Heading != 0 || column.Cells[0].Text != "#" || column.End != end ||
					ink(pixels, e.geometry.Cell(col, 0)).Empty() {
					t.Fatalf("literal line %d received heading formatting: %+v", line, column)
				}
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyHome)
			view.Key(ui.Cmd, ui.KeyC)
			if got := view.Clipboard(); got != text {
				t.Fatalf("copy changed heading source: %q", got)
			}
		})
	}
}
