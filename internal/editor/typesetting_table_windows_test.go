package editor

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
	"thennative/internal/vertical"
)

func TestTypesettingTable(t *testing.T) {
	text := "前の段落\n| 名前 | 年齢 | 備考 |\n| --- | :---: | ---: |\n| 汐見 | 17 | 灯台守の娘 |\n| Mina | 9 | |\n後の段落"
	for _, horizontal := range []bool{false, true} {
		e := New(text, platform.DefaultFont(), 22)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal})
		view := newTester(e)
		view.Frame()
		snapshot := e.Text()
		rows := map[string]int{}
		for col := 0; col < e.layout.Columns(); col++ {
			column := e.layout.Column(snapshot, col)
			if column.Table != nil {
				rows[column.Table.Kind]++
				if column.Continues {
					t.Fatalf("table row wraps: %+v", column)
				}
				for _, cell := range column.Cells {
					if cell.Text == "|" && !cell.Spacer {
						t.Fatalf("pipe shown in %+v", column)
					}
				}
			}
		}
		if rows["header"] != 1 || rows["rule"] != 1 || rows["body"] != 2 {
			t.Fatalf("rows %v", rows)
		}
		// The rule takes no block space: the first body row follows the header.
		if e.geometry.LineStart(3)-e.geometry.LineStart(1) > e.geometry.LineStart(2)-e.geometry.LineStart(0)+1 {
			t.Fatalf("rule has height: %v %v %v", e.geometry.LineStart(1), e.geometry.LineStart(2), e.geometry.LineStart(3))
		}
		// Cells of one column line up across rows.
		x := func(col, row int) float32 {
			r := e.geometry.Cell(col, row)
			if horizontal {
				return r.X
			}
			return r.Y
		}
		find := func(col int, text string) int {
			for row, cell := range e.layout.Column(snapshot, col).Cells {
				if cell.Text == text {
					return row
				}
			}
			t.Fatalf("no %q in column %d", text, col)
			return 0
		}
		if a, b := x(1, find(1, "名")), x(3, find(3, "汐")); a != b {
			t.Fatalf("first column %v != %v", a, b)
		}
		end := func(col, row int) float32 {
			r := e.geometry.Cell(col, row)
			if horizontal {
				return r.X + r.W
			}
			return r.Y + r.H
		}
		if a, b := end(3, find(3, "娘")), end(1, find(1, "考")); a-b > 1 || b-a > 1 {
			t.Fatalf("end-aligned column ends differ: %v %v", a, b)
		}
		if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
			name := "vertical"
			if horizontal {
				name = "horizontal"
			}
			file, err := os.Create(filepath.Join(dir, "go-typesetting-table-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, view.Image()); err != nil {
				t.Fatal(err)
			}
			_ = file.Close()
		}
	}
}

func TestWrappedTableInputAndGeometry(t *testing.T) {
	const original = "表の前\n|短い見出し|空セル|備考|\n|---|:---:|---:|\n|長いセルの文字が同じ列の中で何度も折り返される。原文の位置は各文字からたどれる。|   |釘|\n|不足|"
	for _, horizontal := range []bool{false, true} {
		for _, paged := range []bool{false, true} {
			name := "vertical"
			if horizontal {
				name = "horizontal"
			}
			if paged {
				name += "-paged"
			}
			t.Run(name, func(t *testing.T) {
				e := New(original, platform.DefaultFont(), 22)
				e.SetViewOptions(ViewOptions{Horizontal: horizontal, Paged: paged})
				view := newTester(e)
				view.Frame()
				snapshot := e.Text()
				var wrapped []int
				var tracks []float32
				for col := 0; col < e.layout.Columns(); col++ {
					column := e.layout.Column(snapshot, col)
					if column.Table == nil || column.Table.Kind == "rule" {
						continue
					}
					if tracks == nil {
						tracks = column.Table.Tracks
					}
					if len(tracks) != len(column.Table.Tracks) || &tracks[0] != &column.Table.Tracks[0] {
						t.Fatalf("table track origins differ on display line %d", col)
					}
					if snapshot.LineAt(column.LineStart) == 3 {
						wrapped = append(wrapped, col)
					}
				}
				if len(wrapped) < 2 {
					t.Fatal("long data cell did not wrap")
				}
				first := [2]vertical.Position{}
				points := [2]ui.Point{}
				for i, col := range wrapped {
					column := e.layout.Column(snapshot, col)
					for row, cell := range column.Cells {
						if cell.Spacer {
							continue
						}
						r := e.geometry.Cell(col, row)
						x, y := r.X+r.W*.25, r.Y+r.H*.5
						inline := r.X
						if !horizontal {
							x, y = r.X+r.W*.5, r.Y+r.H*.25
							inline = r.Y
						}
						start, _ := e.geometry.InlineStart()
						track := 0
						if cell.Text == "釘" {
							track = 2
						}
						end := inline + r.W
						if !horizontal {
							end = inline + r.H
						}
						if inline < start+tracks[track]*e.geometry.Advance() || end > start+tracks[track+1]*e.geometry.Advance()+.01 {
							t.Fatalf("glyph %q escapes its track", cell.Text)
						}
						want := column.LineStart + cell.Start
						pos := e.positionAt(x, y)
						gotCol, gotRow := e.layout.Locate(snapshot, pos)
						if pos.Index != want || gotCol != col || gotRow != row {
							t.Fatalf("hit %+v -> (%d,%d), want source %d and (%d,%d)", pos, gotCol, gotRow, want, col, row)
						}
						if i < 2 && first[i].Index == 0 {
							first[i], points[i] = pos, ui.Point{X: x, Y: y}
						}
					}
				}
				view.Press(points[0].X, points[0].Y)
				view.Move(points[1].X, points[1].Y)
				view.Release(points[1].X, points[1].Y)
				if got, want := e.SelectedText(), snapshot.Slice(first[0].Index, first[1].Index); got != want {
					t.Fatalf("drag selects %q, want %q", got, want)
				}
				if col, _ := e.caret(); col != wrapped[1] {
					t.Fatalf("drag caret is on display line %d, want %d", col, wrapped[1])
				}
				if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
					file, err := os.Create(filepath.Join(dir, "go-markdown-table-wrap-"+name+".png"))
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(file, view.Image()); err != nil {
						t.Fatal(err)
					}
					if err := file.Close(); err != nil {
						t.Fatal(err)
					}
				}

				clickTrack := func(col, track int) {
					t.Helper()
					r := e.geometry.Cell(col, 0)
					start, _ := e.geometry.InlineStart()
					middle := start + (tracks[track]+tracks[track+1])*e.geometry.Advance()/2
					x, y := r.X+r.W/2, middle
					if horizontal {
						x, y = middle, r.Y+r.H/2
					}
					view.ClickAt(x, y)
				}
				clickTrack(wrapped[0], 1)
				view.Type("春")
				if got := e.Text().Line(3); got != "|長いセルの文字が同じ列の中で何度も折り返される。原文の位置は各文字からたどれる。|春|釘|" {
					t.Fatalf("typing in padded empty cell: %q", got)
				}
				view.Key(ui.Cmd, ui.KeyZ)
				clickTrack(wrapped[0], 1)
				view.Compose("にほ", 2)
				if got := e.Text().Line(3); got != "|長いセルの文字が同じ列の中で何度も折り返される。原文の位置は各文字からたどれる。|にほ|釘|" {
					t.Fatalf("IME preedit: %q", got)
				}
				view.Compose("", 0)
				if e.Text().String() != original {
					t.Fatal("IME cancel did not restore padding")
				}
				view.Compose("にほん", 3)
				view.Type("日本")
				committed := e.Text().String()
				if e.Text().Line(3) != "|長いセルの文字が同じ列の中で何度も折り返される。原文の位置は各文字からたどれる。|日本|釘|" {
					t.Fatalf("IME commit: %q", committed)
				}
				view.Key(ui.Cmd, ui.KeyZ)
				if e.Text().String() != original {
					t.Fatal("IME undo did not restore source")
				}
				view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
				if e.Text().String() != committed {
					t.Fatal("IME redo did not restore commit")
				}
				view.Key(ui.Cmd, ui.KeyZ)
				col, _ := e.layout.Locate(e.Text(), vertical.Position{Index: e.Text().Len()})
				clickTrack(col, 2)
				if column, ok := e.TableColumn(); !ok || column != 3 {
					t.Fatalf("missing cell targets column %d, ok=%v", column, ok)
				}
				view.Compose("さ", 1)
				view.Type("桜")
				if got := e.Text().Line(4); got != "|不足||桜|" {
					t.Fatalf("IME in missing cell: %q", got)
				}
				view.Key(ui.Cmd, ui.KeyZ)
				if e.Text().String() != original {
					t.Fatal("missing cell delimiters were not undone with IME text")
				}
				view.Key(ui.Cmd, ui.KeyY)
				if got := e.Text().Line(4); got != "|不足||桜|" {
					t.Fatalf("redo missing cell: %q", got)
				}
			})
		}
	}
}
