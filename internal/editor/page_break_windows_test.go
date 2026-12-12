package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/platform"
)

func TestForcedPageBreaks(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		for _, tc := range []struct {
			name, text string
			pages      int
			secondLine int
		}{
			{"middle", "前\n[(pb)]\n次", 2, 2},
			{"edges", "[(pb)]\n前\n次\n［＃改ページ］\n", 1, -1},
			{"only", "[(pb)]\n［＃改ページ］\n", 1, -1},
			{"exact", "前\n中\n[(pb)]\n［＃改ページ］\n次", 2, 4},
			{"after", "前\n中\n後\n[(pb)]\n次", 3, 2},
		} {
			t.Run(fmt.Sprintf("%s/horizontal=%v", tc.name, horizontal), func(t *testing.T) {
				e := New(tc.text, platform.DefaultFont(), 20)
				e.SetViewOptions(ViewOptions{Paged: true, Horizontal: horizontal, Manuscript: &Manuscript{Chars: 18, Lines: 2}})
				e.resize(540, 300)
				if got := len(e.pages.starts) - 1; got != tc.pages {
					t.Fatalf("got %d pages (%v), want %d", got, e.pages.starts, tc.pages)
				}
				if tc.secondLine >= 0 {
					e.setPage(1)
					first, _ := e.Text().LineRange(tc.secondLine)
					column, _ := e.layout.LocateStart(e.Text(), first)
					if e.pageStartIndex() != first || e.geometry.LineStart(column) != e.geometry.PageBlockInset {
						t.Fatalf("page did not start at source line %d (start index %d, display column %d)", tc.secondLine, e.pageStartIndex(), column)
					}
				}
			})
		}
	}
}

func TestForcedPageBreakEditing(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		t.Run(fmt.Sprintf("horizontal=%v", horizontal), func(t *testing.T) {
			const original = "前の本文後の本文"
			const inserted = "前の本文\n[(pb)]\n後の本文"
			e := New(original, platform.DefaultFont(), 20)
			e.SetViewOptions(ViewOptions{Paged: true, Horizontal: horizontal})
			view := newTester(e)
			e.SetTextSelection(ui.TextInputRange{Start: 4, End: 4})
			e.InsertPageBreak()
			view.Frame()
			if e.Text().String() != inserted || e.pages.current != 1 || e.pageStartIndex() != 12 {
				t.Fatalf("insert: %q, page=%d, start=%d", e.Text().String(), e.pages.current, e.pageStartIndex())
			}
			e.command("undo")
			if e.Text().String() != original || len(e.pages.starts) != 2 {
				t.Fatalf("undo: %q, pages=%v", e.Text().String(), e.pages.starts)
			}
			e.command("redo")
			if e.Text().String() != inserted || e.pages.current != 1 {
				t.Fatalf("redo: %q, page=%d", e.Text().String(), e.pages.current)
			}
			e.JumpToLine(1)
			cell := e.geometry.Cell(1, 1)
			view.ClickAt(ui.Point{X: cell.X + 1, Y: cell.Y + 1})
			if e.CaretLine() != 1 {
				t.Fatal("page margin click did not reach the directive")
			}
			e.SetTextSelection(ui.TextInputRange{Start: 5, End: 11})
			if got := e.SelectedCharacterCount(true); got != 0 {
				t.Fatalf("selected directive count = %d", got)
			}
			view.Compose("にほ", 2)
			if _, ok := e.MarkedRange(); !ok || len(e.pages.starts) != 2 {
				t.Fatalf("composition did not update pagination: %q, %v", e.Text().String(), e.pages.starts)
			}
			view.Compose("", 0)
			if e.Text().String() != inserted || len(e.pages.starts) != 3 {
				t.Fatalf("cancel composition = %q, pages=%v", e.Text().String(), e.pages.starts)
			}
			path := filepath.Join(t.TempDir(), "原稿.md")
			if err := os.WriteFile(path, []byte("\uFEFF前の本文後の本文\r\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, file, err := document.Read(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Save(path, e.Text()); err != nil {
				t.Fatal(err)
			}
			reopened, _, err := document.Read(path)
			if err != nil || reopened != inserted {
				t.Fatalf("reopen: %q, %v", reopened, err)
			}
			fresh := New(reopened, platform.DefaultFont(), 20)
			fresh.SetViewOptions(ViewOptions{Paged: true, Horizontal: horizontal})
			fresh.resize(860, 480)
			if len(fresh.pages.starts) != 3 {
				t.Fatalf("reopened pages = %v", fresh.pages.starts)
			}
		})
	}
}

func TestForcedPageBreakRendering(t *testing.T) {
	const text = "# 海辺\n漢字《かんじ》と[12(tcy)]時の《《静けさ》》。\n[(pb)]\n［＃改ページ］\n## 沖へ\n港の灯が遠ざかった。\n![挿絵](art.png)"
	for _, horizontal := range []bool{false, true} {
		e := New(text, platform.DefaultFont(), 20)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal, Typewriter: true})
		view := newTester(e)
		e.JumpToLine(4)
		e.revealImmediately()
		view.Frame()
		if col, _ := e.caret(); col != 4 {
			t.Fatalf("typewriter movement landed on display line %d", col)
		}
		dir := os.Getenv("THEN_PAGE_BREAK_SCREENSHOTS")
		if dir != "" {
			writePagePNG(t, filepath.Join(dir, fmt.Sprintf("page-break-scroll-horizontal-%v.png", horizontal)), view.Image())
		}
		e.SetViewOptions(ViewOptions{Paged: true, Horizontal: horizontal})
		e.JumpToLine(4)
		view.Frame()
		if e.pages.current != 1 {
			t.Fatalf("expected second page, got %d", e.pages.current)
		}
		if dir != "" {
			writePagePNG(t, filepath.Join(dir, fmt.Sprintf("page-break-paged-horizontal-%v.png", horizontal)), view.Image())
		}
	}
}
