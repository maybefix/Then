package editor

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/platform"
	"thennative/internal/samples"
)

func newTester(e *Editor) *ui.Tester {
	return ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { e.View(false) })
	}, 860, 480)
}

func TestTypingSelectionAndComposition(t *testing.T) {
	e := New("窓辺\nコーヒー。", platform.DefaultFont(), 22)
	view := newTester(e)
	if active, disabled := view.TextInputActive(); !active || disabled {
		t.Fatalf("text input active=%v disabled=%v", active, disabled)
	}
	view.Key(0, ui.KeyDown)
	view.Compose("にほ", 2)
	mark, hasMark := e.MarkedRange()
	if !hasMark || mark != (ui.TextInputRange{Start: 1, End: 3}) || e.Text().String() != "窓にほ辺\nコーヒー。" {
		t.Fatalf("preedit: %q %+v %v", e.Text().String(), mark, hasMark)
	}
	b, actual, ok := e.BoundsForRange(mark)
	if !ok || b.H < 40 || actual != mark {
		t.Fatalf("candidate range: %+v %+v %v", b, actual, ok)
	}
	caret, active := view.TextCaret()
	if !active || caret.W <= 0 || caret.H <= 0 {
		t.Fatalf("native caret: %+v %v", caret, active)
	}
	view.Compose("", 0)
	if _, hasMark := e.MarkedRange(); hasMark || e.Text().String() != "窓辺\nコーヒー。" {
		t.Fatalf("cancel: %q, marked=%v", e.Text().String(), hasMark)
	}
	view.Compose("にほん", 3)
	view.Type("日本")
	if e.Text().String() != "窓日本辺\nコーヒー。" {
		t.Fatalf("commit: %q", e.Text().String())
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if e.Text().String() != "窓辺\nコーヒー。" {
		t.Fatalf("undo: %q", e.Text().String())
	}
	view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if e.Text().String() != "窓日本辺\nコーヒー。" {
		t.Fatalf("redo: %q", e.Text().String())
	}
	rect := e.geometry.Cell(0, 1)
	x, y := rect.X+rect.W/2, rect.Y
	view.Press(ui.Point{X: x, Y: y}, 0)
	view.MoveTo(ui.Point{X: x, Y: y + 2*e.geometry.Size})
	view.Release(ui.Point{X: x, Y: y + 2*e.geometry.Size})
	view.Command("copy")
	if s := view.Clipboard(); s != "日本" {
		t.Fatalf("copy mouse selection: %q; selection %+v", s, e.Selection())
	}
	view.SetClipboard("𠮷👩‍💻")
	view.Key(ui.Cmd, ui.KeyV)
	view.Key(0, ui.KeyBackspace)
	if e.Text().String() != "窓𠮷辺\nコーヒー。" {
		t.Fatalf("paste and grapheme deletion: %q", e.Text().String())
	}
	view.Key(0, ui.KeyEnter)
	if e.Text().String() != "窓𠮷\n辺\nコーヒー。" {
		t.Fatalf("newline: %q", e.Text().String())
	}
}

func TestExplicitIMECommitAfterUnmark(t *testing.T) {
	e := New("𠮷\n春\n冬", platform.DefaultFont(), 22)
	e.doc.Selection = document.Selection{Anchor: 0, Caret: 3}
	e.SetMarkedText(nil, "な\nつ😀", ui.TextInputRange{Start: 5, End: 5})
	r, ok := e.MarkedRange()
	if !ok || r.End != 5 || e.Selection().Caret() != 5 {
		t.Fatalf("marked UTF-16: %+v %v; selection %+v", r, ok, e.Selection())
	}
	e.UnmarkText()
	e.ReplaceText(&r, "夏")
	if e.Text().String() != "夏\n冬" {
		t.Fatalf("commit: %q", e.Text().String())
	}
	e.command("undo")
	if e.Text().String() != "𠮷\n春\n冬" || e.doc.Caret != 3 {
		t.Fatalf("undo: %q caret=%d", e.Text().String(), e.doc.Caret)
	}
	e.command("redo")
	if e.Text().String() != "夏\n冬" {
		t.Fatalf("redo: %q", e.Text().String())
	}
}

func TestScrollAndTypewriter(t *testing.T) {
	e := New(samples.Text(10000), platform.DefaultFont(), 22)
	view := newTester(e)
	view.Scroll(ui.Point{X: 420, Y: 180}, 0, 200)
	if e.geometry.Scroll <= 0 {
		t.Fatalf("horizontal scroll: %f", e.geometry.Scroll)
	}
	if _, _, ok := e.BoundsForRange(ui.TextInputRange{}); ok {
		t.Fatal("off-screen IME range was reported visible")
	}
	e.SetScrollUnit(1)
	e.SetTypewriter(true)
	view.Key(0, ui.KeyLeft)
	col, row := e.caret()
	r := e.geometry.Cell(col, row)
	if math.Abs(float64(r.X+r.W/2-e.geometry.Width/2)) > 0.001 {
		t.Fatalf("column is not centered: %+v, width %f", r, e.geometry.Width)
	}
	e.SetTypewriter(false)
	view.Key(0, ui.KeyHome)
	if e.geometry.Scroll != 0 {
		t.Fatalf("typewriter disabled: %f", e.geometry.Scroll)
	}
}

func TestSmoothTypewriterFollow(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		t.Run(fmt.Sprintf("horizontal-%t", horizontal), func(t *testing.T) {
			e := New(strings.Repeat("原稿の行\n", 80), platform.DefaultFont(), 22)
			opts := ViewOptions{Horizontal: horizontal, Typewriter: true, SmoothTypewriter: true}
			e.SetViewOptions(opts)
			view := newTester(e)
			view.Frame()
			before := e.scroll.offset
			e.JumpToLine(10)
			view.Frame()
			if follow := e.scroll.follow; !follow.active || !(before < e.scroll.offset && e.scroll.offset < follow.target) {
				t.Fatalf("first step: before=%g offset=%g follow=%+v", before, e.scroll.offset, follow)
			}
			e.JumpToLine(20)
			view.Advance(followFrame)
			view.Advance(followDuration)
			assertCentered := func() {
				t.Helper()
				column, _ := e.caret()
				center := e.geometry.LineStart(column) + e.geometry.LinePitch(column)/2
				if e.scroll.follow.active || math.Abs(float64(center-e.typewriterTarget())) > .01 {
					t.Fatalf("caret did not settle at fixed position: %g != %g", center, e.typewriterTarget())
				}
			}
			assertCentered()

			e.JumpToLine(30)
			view.Frame()
			e.wheel(ui.ScrollEvent{DY: 100})
			manual := e.scroll.offset
			view.Advance(followDuration)
			if e.scroll.offset != manual || e.scroll.follow.active {
				t.Fatal("animation overrode manual scrolling")
			}

			e.JumpToLine(40)
			view.Frame()
			e.SetTypewriter(false)
			if e.scroll.follow.active {
				t.Fatal("disabling typewriter left an active animation")
			}
			e.SetTypewriter(true)
			e.JumpToLine(45)
			view.Frame()
			opts.SmoothTypewriter = false
			e.SetViewOptions(opts)
			assertCentered()
			e.JumpToLine(50)
			assertCentered()
		})
	}
}

func TestWritingScrollbarAndTypewriterPosition(t *testing.T) {
	e := New(samples.Text(10000), platform.DefaultFont(), 15)
	view := ui.NewTester(func() { e.WritingView(false) }, 720, 520)
	for _, horizontal := range []bool{false, true} {
		for _, position := range []float32{.30, .46, .65} {
			e.SetViewOptions(ViewOptions{
				Horizontal: horizontal, Typewriter: true, LineHeight: 1.82,
				Measure: .75, TypewriterPosition: position, BlockInset: 48,
			})
			view.Frame()
			col, row := e.caret()
			cell := e.geometry.Cell(col, row)
			got := (cell.X + cell.W/2) / e.geometry.Width
			if horizontal {
				got = (cell.Y + cell.H/2) / e.geometry.Height
			}
			if math.Abs(float64(got-position)) > .001 {
				t.Fatalf("horizontal=%v: line center %f, want %f", horizontal, got, position)
			}
		}
		gutter, ok := view.Find("本文スクロール")
		if !ok {
			t.Fatal("missing scrollbar")
		}
		selection, scroll := e.Selection(), e.ScrollUnit()
		if horizontal {
			view.ClickAt(ui.Point{X: gutter.X + gutter.W/2, Y: gutter.Y + gutter.H - 2})
		} else {
			view.ClickAt(ui.Point{X: gutter.X + 2, Y: gutter.Y + gutter.H/2})
		}
		if e.ScrollUnit() == scroll || e.Selection() != selection {
			t.Fatalf("horizontal=%v: scrollbar did not scroll independently of selection", horizontal)
		}
	}
}

func TestPerformanceSamples(t *testing.T) {
	for _, n := range []int{1000, 10000, 100000} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			e := New(samples.Text(n), platform.DefaultFont(), 22)
			view := newTester(e)
			view.Frame()
			if e.Text().Len() != n {
				t.Fatalf("sample length: %d", e.Text().Len())
			}
			view.Type("字")
			view.Frame()
			m := e.Sample()
			if !m.EditOK || !m.LayoutOK || !m.DrawOK || !m.HeapOK || m.Paragraphs != 1 || m.Runes >= n || m.DrawCells <= 0 || m.DrawCells >= n {
				t.Fatalf("invalid measurements: %+v", m)
			}
			t.Logf("edit=%s layout=%s (%d paragraphs, %d runes) draw-CPU=%s (%d cells) Go-heap=%d bytes",
				m.Edit, m.Layout, m.Paragraphs, m.Runes, m.Draw, m.DrawCells, m.HeapBytes)
		})
	}
}

func TestEditorRetainedWorkBudget(t *testing.T) {
	e := New(samples.Text(10000), platform.DefaultFont(), 15)
	view := ui.NewTester(func() { e.WritingView(false) }, 720, 520)
	view.Frame()
	before := view.Stats()
	view.Type("あいうえお")
	view.Compose("にほんご", 4)
	view.Type("日本語")
	view.Key(0, ui.KeyDown)
	view.Scroll(ui.Point{X: 360, Y: 260}, 0, 120)
	after := view.Stats()
	if made := after.Made - before.Made; made != 0 {
		t.Errorf("typing/IME/scroll created %d UI nodes, want 0", made)
	}
	if shaped := after.Shaped - before.Shaped; shaped != 0 {
		t.Errorf("typing/IME/scroll shaped %d UI text nodes, want 0", shaped)
	}
	if u := view.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if st := view.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
	if w := view.OwnedWrites(); len(w) > 0 {
		t.Errorf("owned writes: %v", w)
	}
}

func TestPlaceholderAndDisplayView(t *testing.T) {
	e := New("", platform.DefaultFont(), 16)
	e.SetPlaceholder("アイデアを書く…")
	e.SetPassive(true)
	clicked := false
	view := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				clicked = true
			}
		}).Children(func() {
			e.DisplayView()
		})
	}, 260, 150)
	view.Frame()
	if e.Text().String() != "" {
		t.Fatalf("placeholder leaked into document: %q", e.Text().String())
	}
	view.ClickAt(ui.Point{X: 130, Y: 75})
	view.Type("無視")
	view.Frame()
	if !clicked {
		t.Fatal("DisplayView blocked pointer press from parent box")
	}
	if e.HasFocus() || e.Text().String() != "" {
		t.Fatalf("DisplayView accepted focus or input: focus=%v text=%q", e.HasFocus(), e.Text().String())
	}
}
