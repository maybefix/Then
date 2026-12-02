package vertical

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestKinsokuAndClusters(t *testing.T) {
	text := document.New("あい、う「えー」\n𠮷が👩‍💻\n").Text()
	l := new(Layout)
	l.Configure(2, text)
	want := []string{"あ", "い、", "う", "「え", "ー」", "𠮷が", "👩‍💻", ""}
	if l.Columns() != len(want) {
		t.Fatalf("columns: %d, want %d", l.Columns(), len(want))
	}
	for i, s := range want {
		col := l.Column(text, i)
		if got := text.Slice(col.Start, col.End); got != s {
			t.Errorf("column %d: %q, want %q", i, got, s)
		}
	}
	line, _ := text.LineRange(1)
	if index := l.Boundary(text, line+1, 1); index != line+3 {
		t.Fatalf("combined kana split at %d", index)
	}
}

func TestIncrementalLayoutMatchesFullLayout(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 27))
	d := document.New("一、二。\n三\n四「五」\n\nｶﾞ")
	l := new(Layout)
	l.Configure(3, d.Text())
	for i := range 300 {
		a := rng.IntN(d.Text().Len() + 1)
		b := min(d.Text().Len(), a+rng.IntN(4))
		value := []string{"雨", "\n", "", "ー「𠮷\n山」", "が"}[rng.IntN(5)]
		before := d.State()
		if change, changed := d.Replace(a, b, value); changed {
			d.Record(before, change)
			l.Update(d.Text(), change)
		}
		if i%7 == 0 {
			if change, changed := d.Undo(); changed {
				l.Update(d.Text(), change)
			}
		}
		if i%11 == 0 {
			if change, changed := d.Redo(); changed {
				l.Update(d.Text(), change)
			}
		}
		full := new(Layout)
		full.Configure(3, d.Text())
		full.lineRevision = l.lineRevision
		if !reflect.DeepEqual(l, full) {
			t.Fatalf("splice %d differs from full layout for %q", i, d.Text().String())
		}
	}
}

func TestGeometry(t *testing.T) {
	g := Geometry{Width: 240, Height: 180, Size: 20, Scroll: 90}
	r := g.Cell(4, 3)
	c, row := g.Hit(r.X+r.W/2, r.Y+3, 10)
	if c != 4 || row != 3 {
		t.Fatalf("hit: %d, %d", c, row)
	}
	a, b := g.Visible(ui.Rect{W: g.Width, H: g.Height}, 10)
	if a != 2 || b != 10 {
		t.Fatalf("visible columns: %d..%d", a, b)
	}
}
