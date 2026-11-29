package editor

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
	"thennative/internal/vertical"
)

// The body of the reported manuscript (原稿用紙QA/01_字詰め確認.md).
const typesettingSample = "# 字詰めの確認\n半角スペースを表現できないじゃないかこいつ　 \n" +
	"　｜東雲《しののめ》の空が白む。漢字《かんじ》のルビも試す。\n" +
	"　これは**ABC**です。Hello worldと書く。iPhone 15を買った。\n" +
	"　**強調**と《《傍点》》の行。\n" +
	"末尾"

func TestTypesettingNarrowBoldRuby(t *testing.T) {
	for _, mode := range []struct {
		name       string
		horizontal bool
	}{{"vertical", false}, {"horizontal", true}} {
		t.Run(mode.name, func(t *testing.T) {
			e := New(typesettingSample, platform.DefaultFont(), 24)
			e.SetViewOptions(ViewOptions{Horizontal: mode.horizontal})
			view := newTester(e)
			view.Frame()
			snapshot := e.Text()
			// The caret is on the last line, so the lines above are formatted.
			e.doc.Caret, e.doc.Anchor = snapshot.Len(), snapshot.Len()
			e.showSourceLine()
			view.Frame()
			snapshot = e.Text()
			columnOf := func(prefix string) int {
				for col := 0; col < e.layout.Columns(); col++ {
					column := e.layout.Column(snapshot, col)
					var text strings.Builder
					for _, cell := range column.Cells {
						text.WriteString(cell.Text)
					}
					if strings.HasPrefix(text.String(), prefix) {
						return col
					}
				}
				t.Fatalf("no line %q", prefix)
				return 0
			}

			lineCells := func(col int) []vertical.Cell {
				var cells []vertical.Cell
				for {
					column := e.layout.Column(snapshot, col)
					cells = append(cells, column.Cells...)
					if !column.Continues {
						return cells
					}
					col++
				}
			}
			// A half-width space is narrower than the full-width one before it.
			col := columnOf("半角スペース")
			cells := lineCells(col)
			full, half := cells[len(cells)-2], cells[len(cells)-1]
			if full.Text != "　" || half.Text != " " || full.Advance() != 1 || half.Advance() >= .6 {
				t.Fatalf("spaces %+v %+v", full, half)
			}

			// Bold hides its asterisks and marks its letters.
			col = columnOf("　これはABCです")
			var bold []string
			for _, cell := range lineCells(col) {
				if cell.Decoration != nil && cell.Decoration.Bold {
					bold = append(bold, cell.Text)
				}
				if cell.Text == "H" && cell.Advance() >= 1 {
					t.Fatalf("Latin keeps a full cell: %+v", cell)
				}
			}
			if strings.Join(bold, "") != "ABC" {
				t.Fatalf("bold %q", bold)
			}
			if col := columnOf("　強調と傍点の行。"); e.layout.Column(snapshot, col).Cells[1].Decoration == nil {
				t.Fatal("強調 is not bold")
			}

			// The reading stays clear of the base glyphs.
			col = columnOf("　東雲の空")
			base := e.geometry.Cell(col, 1)
			pixels := view.Image()
			reading := base
			if mode.horizontal {
				reading.Y, reading.H = base.Y-base.H*.6, base.H*.6
				base.Y, base.H = base.Y+(base.H-24)/2, 24
			} else {
				reading.X, reading.W = base.X+base.W, 18
				base.X, base.W = base.X+(base.W-24)/2, 24
			}
			if ink := inkBounds(pixels, rectOf(reading)); ink.Empty() {
				t.Fatalf("no ruby ink near %v", reading)
			}
			if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
				file, err := os.Create(filepath.Join(dir, "go-typesetting-"+mode.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(file, pixels); err != nil {
					t.Fatal(err)
				}
				_ = file.Close()
			}
		})
	}
}

func rectOf(r ui.Rect) image.Rectangle {
	return image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H))
}
