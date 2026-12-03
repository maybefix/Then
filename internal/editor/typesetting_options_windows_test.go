package editor

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"thennative/internal/platform"
)

func TestVerticalLineNumberPosition(t *testing.T) {
	e := New("一行目の本文です。\n二行目の本文です。\n三行目の本文です。", platform.DefaultFont(), 22)
	e.SetViewOptions(ViewOptions{Measure: .75})
	view := newTester(e)
	without := view.Image()
	e.SetViewOptions(ViewOptions{Measure: .75, LineNumbers: true})
	view.Frame()
	with := view.Image()
	cell := e.geometry.Cell(0, 0)
	minY, maxY := int(cell.Y), -1
	area := image.Rect(int(cell.X), int(cell.Y)-28, int(cell.X+cell.W), int(cell.Y)).Intersect(with.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if with.RGBAAt(x, y) != without.RGBAAt(x, y) {
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	if maxY < minY {
		t.Fatal("no line number drawn above the first column")
	}
	if gap := cell.Y - float32(minY+maxY+1)/2; gap < 16 || gap > 20 {
		t.Fatalf("line number center is %.1f DIP above the column, want about 18", gap)
	}
	if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
		writePagePNG(t, filepath.Join(dir, "go-vertical-line-numbers.png"), with)
	}
}

func TestQuoteRanges(t *testing.T) {
	got := quoteRanges("前「外「内」外」後「次」", nil)
	if want := [][2]int{{1, 8}, {9, 12}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := quoteRanges("「閉じない", nil); len(got) != 0 {
		t.Fatalf("unclosed %v", got)
	}
}

func TestTypesettingDisplayOptions(t *testing.T) {
	text := "一行目「会話です」と地の文。\n// 畳むコメント\n<!--\n囲んだコメント\n-->\n\n// 次のコメント\n末尾"
	for _, horizontal := range []bool{false, true} {
		e := New(text, platform.DefaultFont(), 22)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal})
		view := newTester(e)
		view.Frame()
		snapshot := e.Text()
		e.doc.Caret, e.doc.Anchor = snapshot.Len(), snapshot.Len()
		e.showSourceLine()
		shown := e.layout.Columns()
		e.SetViewOptions(ViewOptions{Horizontal: horizontal, HideComments: true, ColorizeQuotes: true, HighlightLine: true, LineBreakMarks: true})
		view.Frame()
		if folded := e.layout.Columns(); folded != shown-5 {
			t.Fatalf("horizontal %v: %d columns folded to %d", horizontal, shown, folded)
		}
		for col := 0; col < e.layout.Columns(); col++ {
			var line strings.Builder
			for _, cell := range e.layout.Column(e.Text(), col).Cells {
				line.WriteString(cell.Text)
			}
			if strings.Contains(line.String(), "コメント") {
				t.Fatalf("comment still shown in column %d", col)
			}
		}
		// The adjacent slash and HTML comments are one group.
		e.JumpToLine(3)
		if e.layout.Columns() != shown-1 {
			t.Fatalf("active comment group is incomplete: %d", e.layout.Columns())
		}
		if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
			view.Frame()
			name := "vertical"
			if horizontal {
				name = "horizontal"
			}
			file, err := os.Create(filepath.Join(dir, "go-comment-group-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, view.Image()); err != nil {
				t.Fatal(err)
			}
			_ = file.Close()
		}
		e.JumpToLine(6)
		if e.layout.Columns() != shown-4 {
			t.Fatalf("previous comment group did not close: %d", e.layout.Columns())
		}
		e.SetViewOptions(ViewOptions{Horizontal: horizontal})
		e.SetViewOptions(ViewOptions{Horizontal: horizontal, HideComments: true})
		if e.CaretLine() != 7 || e.layout.Columns() != shown-5 {
			t.Fatalf("fold toggle left caret at line %d, %d columns", e.CaretLine(), e.layout.Columns())
		}
	}
}

func TestFoldToggleAtEnd(t *testing.T) {
	e := New("本文\n// 一行目\n// 二行目", platform.DefaultFont(), 22)
	e.JumpToLine(2)
	e.SetViewOptions(ViewOptions{HideComments: true})
	if e.doc.Caret != 2 || e.doc.Anchor != 2 || e.layout.Columns() != 1 || e.doc.CanUndo() {
		t.Fatalf("fold toggle left selection %+v and %d columns", e.doc.Selection, e.layout.Columns())
	}
}

func TestFoldToggleKeepsCaretBlockPosition(t *testing.T) {
	text := strings.Repeat("前の段落\n", 32) +
		"// 畳むコメント\n<!--\n補足です。\n-->\n本文の続き。\n" +
		strings.Repeat("後ろの段落\n", 32)
	for _, name := range []string{"vertical", "horizontal"} {
		t.Run(name, func(t *testing.T) {
			e := New(text, platform.DefaultFont(), 22)
			options := ViewOptions{Horizontal: name == "horizontal", HighlightLine: true}
			e.SetViewOptions(options)
			view := newTester(e)
			e.JumpToLine(34)
			view.Frame()
			col, _ := e.caret()
			e.setScroll(e.geometry.LineStart(col) + e.scroll.offset - 160)
			save := func(suffix string) {
				view.Frame()
				if dir := os.Getenv("THEN_COMMENT_FOLD_SCREENSHOTS"); dir != "" {
					writePagePNG(t, filepath.Join(dir, "go-comment-scroll-"+name+"-"+suffix+".png"), view.Image())
				}
			}
			save("before")
			before := e.caretBlockPoint()
			options.HideComments = true
			e.SetViewOptions(options)
			save("folded")
			if e.CaretLine() != 36 || math.Abs(float64(e.caretBlockPoint()-before)) > .01 {
				t.Fatalf("fold moved caret to line %d at %g, want line 36 at %g", e.CaretLine(), e.caretBlockPoint(), before)
			}
			// The caret stays offscreen when the user has scrolled elsewhere.
			e.setScroll(0)
			before = e.caretBlockPoint()
			options.HideComments = false
			e.SetViewOptions(options)
			if math.Abs(float64(e.caretBlockPoint()-before)) > .01 || e.scroll.offset < 0 || e.scroll.offset > 5*e.geometry.Pitch() {
				t.Fatalf("unfold followed the offscreen caret: point %g, offset %g", e.caretBlockPoint(), e.scroll.offset)
			}
		})
	}
}

func TestFoldToggleKeepsPageAnchor(t *testing.T) {
	const text = "冒頭\n二行目\n三行目\n// 畳む一行目\n// 畳む二行目\n折り畳みの次\nその続き\n最後の行"
	for _, horizontal := range []bool{false, true} {
		e := New(text, platform.DefaultFont(), 22)
		options := ViewOptions{Horizontal: horizontal, Paged: true, VerticalPageFlow: horizontal,
			Manuscript: &Manuscript{Chars: 18, Lines: 3, Grid: true}}
		e.SetViewOptions(options)
		view := newTester(e)
		view.Frame()
		e.setPage(1)
		options.HideComments = true
		e.SetViewOptions(options)
		view.Frame()
		index, _ := e.Text().LineRange(5)
		if e.pages.current != 1 || e.pageStartIndex() != index || e.CaretLine() != 0 {
			t.Fatalf("horizontal %v: page %d starts at %d, caret at line %d", horizontal, e.pages.current, e.pageStartIndex(), e.CaretLine())
		}
		options.HideComments = false
		e.SetViewOptions(options)
		if e.pages.current != 1 || e.CaretLine() != 0 {
			t.Fatalf("horizontal %v: unfolding changed page to %d, caret to line %d", horizontal, e.pages.current, e.CaretLine())
		}
	}
}

func TestTypesettingTCYGlyphs(t *testing.T) {
	const text = "数字[1(tcy)]と[12(tcy)]と[２０２６(tcy)]。\n記号[！？(tcy)]と[!?️(tcy)]と[‼(tcy)]。\n英字[AB(tcy)]と長い[12345(tcy)]。\n末尾"
	e := New(text, platform.DefaultFont(), 30)
	view := newTester(e)
	e.JumpToLine(3)
	view.Frame()
	pixels := view.Image()
	want := map[string]tcyKind{"1": tcyNumber, "12": tcyNumber, "２０２６": tcyNumber, "！？": tcyPunctuation, "!?": tcyPunctuation, "‼": tcyPunctuation, "AB": tcyText}
	for col := 0; col < e.layout.Columns(); col++ {
		for row, cell := range e.layout.Column(e.Text(), col).Cells {
			kind, combined := want[cell.Text]
			if cell.Decoration == nil || !cell.Decoration.TCY {
				continue
			}
			if !combined || classifyTCY(cell.Text) != kind || cell.Advance() != 1 {
				t.Fatalf("unexpected combined cell %+v", cell)
			}
			if ink := inkBounds(pixels, rectOf(e.geometry.Cell(col, row))); ink.Empty() {
				t.Fatalf("no glyphs drawn for %q", cell.Text)
			}
			delete(want, cell.Text)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing combined cells: %v", want)
	}
	if e.tcyGlyphs[tcyNumber].font.Features != "fwid" || e.tcyGlyphs[tcyText].font.Features != "tnum" ||
		e.tcyGlyphs[tcyPunctuation].font.Features != "" {
		t.Fatal("incorrect OpenType features for combined glyphs")
	}
	if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
		file, err := os.Create(filepath.Join(dir, "go-tcy-glyphs-vertical.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := png.Encode(file, pixels); err != nil {
			t.Fatal(err)
		}
	}
	e.SetViewOptions(ViewOptions{Horizontal: true})
	for col := 0; col < e.layout.Columns(); col++ {
		for _, cell := range e.layout.Column(e.Text(), col).Cells {
			if cell.Decoration != nil && cell.Decoration.TCY {
				t.Fatalf("horizontal writing combines %q", cell.Text)
			}
		}
	}
}
