package vertical

import (
	"reflect"
	"strings"
	"testing"

	"thennative/internal/document"
)

func TestDecorationsRetainSourceRangesAcrossColumns(t *testing.T) {
	const raw = "前｜灯台《とうだい》[12(tcy)] [12345(tcy)][光(em,dot)]後"
	text := document.New(raw).Text()
	l := new(Layout)
	l.Configure(2, text)
	var cells []Cell
	for i := 0; i < l.Columns(); i++ {
		cells = append(cells, l.Column(text, i).Cells...)
	}
	var visible, source strings.Builder
	for _, cell := range cells {
		visible.WriteString(cell.Text)
		source.WriteString(text.Slice(cell.Start, cell.End))
	}
	if visible.String() != "前灯台12 12345光後" || source.String() != raw {
		t.Fatalf("visible %q, reconstructed source %q", visible.String(), source.String())
	}
	first, second := cells[1].Decoration, cells[2].Decoration
	tcy, emphasis := cells[3].Decoration, cells[10].Decoration
	if first == nil || second == nil || first.Ruby == nil || first.Ruby != second.Ruby || first.RubyIndex != 0 || second.RubyIndex != 1 ||
		strings.Join(first.Ruby.Reading, "") != "とうだい" || tcy == nil || !tcy.TCY || cells[5].Decoration != nil || emphasis == nil || emphasis.Emphasis != "dot" {
		t.Fatalf("incorrect display cells: %+v", cells)
	}
	if col, row := l.LocateStart(text, 7); l.Column(text, col).Cells[row].Text != "台" {
		t.Fatalf("source position inside the hidden ruby should belong to 台: col=%d row=%d", col, row)
	}
}

func TestIncrementalNotationAndFenceChangesMatchRebuild(t *testing.T) {
	d := document.New("前\n## [灯台(rb,とう だい)][12(tcy)]\n後")
	l := new(Layout)
	l.Configure(5, d.Text())
	cases := []struct {
		line        int
		replacement string
	}{
		{0, "~~~md\n前"},
		{3, "後\n~~~"},
		{2, "[光(em, dot)]"},
		{4, "~~"},
		{0, "<!--"},
		{4, "// -->"},
	}
	for i, tc := range cases {
		before := d.State()
		a, b := d.Text().LineRange(tc.line)
		change, changed := d.Replace(a, b, tc.replacement)
		if !changed {
			t.Fatalf("edit %d: no change", i)
		}
		d.Record(before, change)
		work := l.Update(d.Text(), change)
		if work.Paragraphs != change.New {
			t.Fatalf("edit %d reflowed unexpected lines: %+v", i, work)
		}
		active := d.Text().LineAt(d.Caret)
		l.SetSourceLines(active, active, active)
		full := new(Layout)
		full.Configure(5, d.Text())
		full.SetSourceLines(active, active, active)
		full.lineRevision = l.lineRevision
		if !reflect.DeepEqual(l, full) {
			t.Fatalf("edit %d: layout differs for %q", i, d.Text().String())
		}
	}
	for range cases {
		change, ok := d.Undo()
		if !ok {
			t.Fatal("missing undo step")
		}
		l.Update(d.Text(), change)
		l.SetSourceLines(-1, -1, -1)
		full := new(Layout)
		full.Configure(5, d.Text())
		full.lineRevision = l.lineRevision
		if !reflect.DeepEqual(l, full) {
			t.Fatalf("undo: layout differs for %q", d.Text().String())
		}
	}
}

func TestFoldedCommentGroupAfterEdits(t *testing.T) {
	d := document.New("// 開始\n// 境目\n// 残り\n本文\n~~~\n// コード\n~~~\n末尾")
	l := new(Layout)
	l.Configure(40, d.Text())
	l.SetSourceLines(0, 0, 0)
	l.SetHideComments(true)
	check := func(want ...int) {
		t.Helper()
		text := d.Text()
		var lines []int
		for col := 0; col < l.Columns(); col++ {
			line := l.Column(text, col)
			lines = append(lines, text.LineAt(line.LineStart))
		}
		if !reflect.DeepEqual(lines, want) {
			t.Fatalf("visible source lines: got %v, want %v", lines, want)
		}
	}
	edit := func(line int, value string) {
		t.Helper()
		before := d.State()
		a, b := d.Text().LineRange(line)
		change, ok := d.Replace(a, b, value)
		if !ok {
			t.Fatal("missing edit")
		}
		d.Record(before, change)
		l.Update(d.Text(), change)
	}
	check(0, 1, 2, 3, 4, 5, 6, 7)
	edit(1, "本文")
	check(0, 1, 3, 4, 5, 6, 7)
	edit(2, "// 追加\n// 残り")
	check(0, 1, 4, 5, 6, 7, 8)
	for range 2 {
		change, ok := d.Undo()
		if !ok {
			t.Fatal("missing undo step")
		}
		l.Update(d.Text(), change)
	}
	check(0, 1, 2, 3, 4, 5, 6, 7)
	l.SetSourceLines(3, 2, 3)
	check(3, 4, 5, 6, 7)
}
