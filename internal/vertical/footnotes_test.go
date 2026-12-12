package vertical

import (
	"reflect"
	"strings"
	"testing"

	"thennative/internal/document"
)

func TestFootnoteAutoNumberingAndIncrementalUpdate(t *testing.T) {
	src := "彼は[喫茶店(rb,きっさてん)][^cafe]に入った。\n" +
		"[^station]: 明治創業の駅。\n" +
		"駅[^station]から歩き、再び[^cafe]を思う。\n" +
		"[^cafe]: 昭和40年に創業した喫茶店。"
	d := document.New(src)
	l := new(Layout)
	l.Configure(40, d.Text())

	// Check formatted cells on line 0: "彼は喫茶店1に入った。"
	col0 := l.Column(d.Text(), 0)
	var b strings.Builder
	for _, c := range col0.Cells {
		b.WriteString(c.Text)
	}
	if b.String() != "彼は喫茶店1に入った。" {
		t.Fatalf("line 0 formatted = %q, want %q", b.String(), "彼は喫茶店1に入った。")
	}
	// Check line 1 definition prefix has number 2 (station is referenced second).
	col1 := l.Column(d.Text(), 1)
	if len(col1.Cells) == 0 || col1.Cells[0].Decoration == nil || col1.Cells[0].Decoration.FootnoteDef == nil {
		t.Fatalf("line 1 cell 0 missing FootnoteDef decoration: %+v", col1.Cells)
	}
	if col1.Cells[0].Decoration.FootnoteDef.Number != 2 || col1.Cells[0].Text != "2" {
		t.Fatalf("station def badge = %+v, want #2", col1.Cells[0])
	}

	// Insert a new reference [^intro] at the start of line 0 -> cafe becomes 2, station becomes 3.
	before := d.State()
	change, ok := d.Replace(0, 0, "序[^intro]・")
	if !ok {
		t.Fatal("replace failed")
	}
	d.Record(before, change)
	l.Update(d.Text(), change)

	full := new(Layout)
	full.Configure(40, d.Text())
	full.lineRevision = l.lineRevision
	if !reflect.DeepEqual(l, full) {
		t.Fatalf("incremental footnote renumber differs from full rebuild")
	}
	if got := l.Footnotes().NumberFor("intro"); got != 1 {
		t.Fatalf("intro number = %d, want 1", got)
	}
	if got := l.Footnotes().NumberFor("cafe"); got != 2 {
		t.Fatalf("cafe number = %d, want 2", got)
	}
	if got := l.Footnotes().NumberFor("station"); got != 3 {
		t.Fatalf("station number = %d, want 3", got)
	}

	// Undo restores original numbering and matches full rebuild.
	uChange, ok := d.Undo()
	if !ok {
		t.Fatal("undo failed")
	}
	l.Update(d.Text(), uChange)
	fullUndo := new(Layout)
	fullUndo.Configure(40, d.Text())
	fullUndo.lineRevision = l.lineRevision
	if !reflect.DeepEqual(l, fullUndo) {
		t.Fatalf("undo footnote layout differs from full rebuild")
	}
}

func TestFootnoteFoldingAndBoundarySkip(t *testing.T) {
	src := "前文[^1]。\n[^1]: 注記内容。\n後文。"
	d := document.New(src)
	l := new(Layout)
	l.Configure(40, d.Text())
	l.SetHideFootnotes(true)

	if l.Columns() != 2 {
		t.Fatalf("folded columns = %d, want 2 (line 0 and line 2)", l.Columns())
	}
	_, end0 := d.Text().LineRange(0)
	start2, _ := d.Text().LineRange(2)
	if next := l.Boundary(d.Text(), end0, 1); next != start2 {
		t.Fatalf("Boundary forward across folded def = %d, want %d", next, start2)
	}
	if prev := l.Boundary(d.Text(), start2, -1); prev != end0 {
		t.Fatalf("Boundary backward across folded def = %d, want %d", prev, end0)
	}

	// Unfolding restores all 3 lines without mutating the document.
	l.SetHideFootnotes(false)
	if l.Columns() != 3 {
		t.Fatalf("unfolded columns = %d, want 3", l.Columns())
	}
	if d.Text().String() != src {
		t.Fatalf("toggling HideFootnotes mutated text: %q", d.Text().String())
	}
}

func TestFootnoteRefKinsokuNoStart(t *testing.T) {
	// Line width = 4 cells. "あいうえ[^1]お": [^1] must not start column 2 alone.
	d := document.New("あいうえ[^1]お\n[^1]: 注")
	l := new(Layout)
	l.Configure(4, d.Text())
	if l.Columns() < 2 {
		t.Fatalf("expected wrap into >=2 columns, got %d", l.Columns())
	}
	col1 := l.Column(d.Text(), 1)
	if len(col1.Cells) > 0 && col1.Cells[0].Decoration != nil && col1.Cells[0].Decoration.FootnoteRef != nil {
		t.Fatalf("footnote ref started new display line (violates kinsoku): %+v", col1.Cells)
	}
}

func TestDeletingLastFootnoteDefinitionClearsFootnoteIndex(t *testing.T) {
	// Reproduces deleting an orphaned trailing [^1]: ... definition line:
	// l.footnoteLines drops from 1 to 0 during a line-count change, and
	// l.Footnotes() must be cleared instead of retaining a stale entry.
	d := document.New("第一段落。\n第二段落。\n\n[^1]: 孤立した脚注。")
	l := new(Layout)
	l.Configure(40, d.Text())
	l.SetHideFootnotes(true)
	if !l.HasFootnotes() || len(l.Footnotes().Defs) != 1 {
		t.Fatalf("expected 1 orphaned footnote def, got %+v", l.Footnotes())
	}

	ls, le := d.Text().LineRange(3)
	before := d.State()
	change, ok := d.Replace(ls-1, le, "")
	if !ok {
		t.Fatal("replace failed")
	}
	d.Record(before, change)
	l.Update(d.Text(), change)

	if l.HasFootnotes() || len(l.Footnotes().Defs) != 0 || len(l.Footnotes().Ordered) != 0 {
		t.Fatalf("stale footnote remained after deleting last definition: %+v", l.Footnotes())
	}
	full := new(Layout)
	full.Configure(40, d.Text())
	full.SetHideFootnotes(true)
	full.lineRevision = l.lineRevision
	if !reflect.DeepEqual(l, full) {
		t.Fatalf("layout after deleting last footnote differs from full rebuild")
	}
}
