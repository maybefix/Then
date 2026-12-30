package editor

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/platform"
)

func saveEditorShot(t *testing.T, view *ui.Tester, dir, name string) {
	t.Helper()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	encodeErr := png.Encode(f, view.Image())
	if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
		t.Fatalf("save %s: %v %v", name, encodeErr, closeErr)
	}
}

func TestSidenoteModeToggleCollisionScrollAndNoEmptyGutter(t *testing.T) {
	// Manuscript without footnotes must not display a sidenote gutter even when enabled.
	plain := New("脚注のない原稿です。\n二行目の本文。", platform.DefaultFont(), 16)
	plain.SetViewOptions(ViewOptions{Horizontal: true, SidenoteMode: true, SidenoteWidth: 240})
	plainView := newTester(plain)
	plainView.Frame()
	if plain.sidenoteVisible() {
		t.Fatal("sidenote gutter should not be visible when manuscript has no footnotes")
	}
	if plain.sidenote.canvas.Valid() {
		t.Fatal("sidenote canvas should not mount when manuscript has no footnotes")
	}

	const src = "彼は駅前の[喫茶店(rb,きっさてん)][^cafe]に入った[^first]。\n" +
		"[^station]: 明治創業の《《古い》》駅舎。\n" +
		"雨の匂いが残る通りを抜け、駅[^station]へ向かう。\n" +
		"もう一度、あの喫茶店[^cafe]の[40(tcy)]年前の記憶が蘇る。\n" +
		"[^cafe]: 昭和[40(tcy)]年に創業した[純喫茶(rb,じゅんきっさ)]。\n" +
		"[^first]: 物語の冒頭を飾る場面。"

	for _, horizontal := range []bool{false, true} {
		t.Run(fmt.Sprintf("horizontal=%v", horizontal), func(t *testing.T) {
			e := New(src, platform.DefaultFont(), 16)
			e.SetViewOptions(ViewOptions{
				Horizontal:     horizontal,
				SidenoteMode:   false,
				SidenoteWidth:  240,
				SidenoteHeight: 160,
			})
			view := newTester(e)
			view.Frame()
			if e.sidenoteVisible() {
				t.Fatal("gutter should be hidden when SidenoteMode is false")
			}
			colsOff := e.layout.Columns()

			// Turn sidenote mode ON: text must remain untouched, definition lines fold out of body.
			e.SetViewOptions(ViewOptions{
				Horizontal:     horizontal,
				SidenoteMode:   true,
				SidenoteWidth:  240,
				SidenoteHeight: 160,
			})
			view.Frame()
			if e.Text().String() != src {
				t.Fatalf("toggling sidenote mode mutated text")
			}
			if !e.sidenoteVisible() {
				t.Fatal("gutter should be visible when SidenoteMode is true and footnotes exist")
			}
			if e.layout.Columns() >= colsOff {
				t.Fatalf("expected definition lines to fold in sidenote mode: off=%d on=%d", colsOff, e.layout.Columns())
			}
			if got := e.SidenoteCount(); got != 3 {
				t.Fatalf("sidenote count = %d, want 3 (no duplicate for repeated [^cafe])", got)
			}
			// Verify auto-numbered reference order: cafe (#1), first (#2), station (#3).
			wantOrder := []struct {
				id  string
				num int
			}{{"cafe", 1}, {"first", 2}, {"station", 3}}
			for i, w := range wantOrder {
				item := e.sidenote.items[i]
				if item.id != w.id || item.number != w.num {
					t.Fatalf("item[%d] = (%q, %d), want (%q, %d)", i, item.id, item.number, w.id, w.num)
				}
				// Verify collision avoidance: never overlaps the previous item.
				if i > 0 && item.docStart < e.sidenote.items[i-1].docEnd {
					t.Fatalf("item[%d] overlaps item[%d]: start=%v < prevEnd=%v", i, i-1, item.docStart, e.sidenote.items[i-1].docEnd)
				}
			}

			// Scroll sync: moving body scroll must shift sidenote screen coordinates identically.
			beforeCard := e.sidenote.items[0].cardRect
			e.setScroll(e.scroll.offset + 24)
			view.Frame()
			afterCard := e.sidenote.items[0].cardRect
			if e.scroll.offset > 0 {
				if horizontal {
					if afterCard.Y >= beforeCard.Y {
						t.Fatalf("horizontal scroll did not move sidenote: before=%v after=%v", beforeCard.Y, afterCard.Y)
					}
				} else {
					if afterCard.X <= beforeCard.X {
						t.Fatalf("vertical scroll did not move sidenote: before=%v after=%v", beforeCard.X, afterCard.X)
					}
				}
			}

			// Toggle OFF again: exact same source, gutter gone, body lines restored.
			e.SetViewOptions(ViewOptions{
				Horizontal:     horizontal,
				SidenoteMode:   false,
				SidenoteWidth:  240,
				SidenoteHeight: 160,
			})
			view.Frame()
			if e.Text().String() != src {
				t.Fatalf("toggling sidenote mode off mutated text")
			}
			if e.sidenoteVisible() {
				t.Fatal("gutter should disappear when sidenote mode is turned off")
			}
			if e.layout.Columns() != colsOff {
				t.Fatalf("columns after turning off = %d, want %d", e.layout.Columns(), colsOff)
			}
		})
	}
}

func TestSidenoteDirectEditIMEUndoRedoAndNavigation(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		t.Run(fmt.Sprintf("horizontal=%v", horizontal), func(t *testing.T) {
			const original = "彼は駅前の喫茶店[^cafe]に入った。\n\n[^cafe]: 昭和40年創業。"
			e := New(original, platform.DefaultFont(), 16)
			e.SetViewOptions(ViewOptions{
				Horizontal:     horizontal,
				SidenoteMode:   true,
				SidenoteWidth:  240,
				SidenoteHeight: 160,
				Typewriter:     true,
			})
			view := newTester(e)
			view.Frame()

			// Jump from body reference to sidenote in gutter.
			e.JumpToFootnote("cafe")
			view.Frame()
			if !e.SidenoteFocused() || e.ActiveSidenoteID() != "cafe" {
				t.Fatalf("JumpToFootnote did not focus sidenote: focused=%v id=%q", e.SidenoteFocused(), e.ActiveSidenoteID())
			}

			// Simulate Japanese IME composition -> cancel -> composition -> commit directly in gutter
			// through MyGo's real TextInputClient pipeline.
			view.Compose("しにせ", 3)
			view.Frame()
			if !e.Composing() {
				t.Fatalf("expected Composing() true during sidenote IME preedit (bodyFocus=%v snFocus=%v)", e.hadFocus, e.sidenote.hadFocus)
			}
			if !strings.Contains(e.Text().String(), "[^cafe]: 昭和40年創業。しにせ") {
				t.Fatalf("preedit not reflected in doc: %q", e.Text().String())
			}
			// Cancel composition via empty preedit (standard MyGo IME cancel path).
			view.Compose("", 0)
			view.Frame()
			if e.Composing() || e.Text().String() != original {
				t.Fatalf("cancel composition failed: composing=%v bodyFocus=%v snFocus=%v text=%q", e.Composing(), e.hadFocus, e.sidenote.hadFocus, e.Text().String())
			}

			// Compose again, verify IME candidate bounds, and commit.
			view.Compose("しにせ", 3)
			view.Frame()
			if caret, active := view.TextCaret(); !active || caret.W <= 0 || caret.H <= 0 {
				t.Fatalf("sidenote IME native caret invalid: %+v active=%v", caret, active)
			}
			view.Type("老舗。")
			view.Frame()
			wantEdited := "彼は駅前の喫茶店[^cafe]に入った。\n\n[^cafe]: 昭和40年創業。老舗。"
			if e.Text().String() != wantEdited {
				t.Fatalf("after IME commit: got %q, want %q", e.Text().String(), wantEdited)
			}
			if !e.Dirty() {
				t.Fatal("expected editor Dirty() after sidenote edit")
			}

			// Undo & Redo from gutter.
			view.Key(ui.Cmd, ui.KeyZ)
			view.Frame()
			if e.Text().String() != original {
				t.Fatalf("undo in gutter: got %q, want %q", e.Text().String(), original)
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			view.Frame()
			if e.Text().String() != wantEdited {
				t.Fatalf("redo in gutter: got %q, want %q", e.Text().String(), wantEdited)
			}

			// Return from sidenote to body reference via Escape.
			view.Key(0, ui.KeyEscape)
			view.Frame()
			if e.SidenoteFocused() {
				t.Fatal("Escape in sidenote should return focus to body")
			}
			if e.CaretLine() != 0 {
				t.Fatalf("Escape did not jump back to reference line 0: caretLine=%d", e.CaretLine())
			}

			// Insert a new footnote in body after named [^cafe] -> gets display-aligned [^2] and [^2]: .
			e.InsertFootnote()
			view.Frame()
			if !strings.Contains(e.Text().String(), "[^2]") || !strings.Contains(e.Text().String(), "[^2]: ") {
				t.Fatalf("InsertFootnote failed: %q", e.Text().String())
			}
			if !e.SidenoteFocused() || e.ActiveSidenoteID() != "2" {
				t.Fatalf("InsertFootnote did not focus new sidenote: focused=%v id=%q", e.SidenoteFocused(), e.ActiveSidenoteID())
			}
			view.Type("新しい注記。")
			view.Frame()
			if !strings.Contains(e.Text().String(), "[^2]: 新しい注記。") {
				t.Fatalf("typing into new sidenote failed: %q", e.Text().String())
			}

			// Delete footnote and verify undo restores both reference and definition.
			beforeDelete := e.Text().String()
			e.DeleteFootnote("2")
			view.Frame()
			if strings.Contains(e.Text().String(), "[^2]") {
				t.Fatalf("DeleteFootnote left [^2] behind: %q", e.Text().String())
			}
			e.Command("undo", true)
			view.Frame()
			if e.Text().String() != beforeDelete {
				t.Fatalf("undo DeleteFootnote: got %q, want %q", e.Text().String(), beforeDelete)
			}

			// Save and reload preserves exact Markdown footnote syntax.
			path := filepath.Join(t.TempDir(), "sidenote.md")
			if err := os.WriteFile(path, []byte("\uFEFF"+original+"\r\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, file, err := document.Read(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Save(path, e.Text()); err != nil {
				t.Fatal(err)
			}
			reloaded, _, err := document.Read(path)
			if err != nil || reloaded != beforeDelete {
				t.Fatalf("save/reload mismatch: got %q err=%v", reloaded, err)
			}
		})
	}
}

func TestSidenoteMirrorSyncAndFoldedJoin(t *testing.T) {
	src := "一段目[^1]。\n[^1]: 注記。\n二段目。"
	primary := New(src, platform.DefaultFont(), 16)
	opts := ViewOptions{Horizontal: true, SidenoteMode: true, SidenoteWidth: 220}
	primary.SetViewOptions(opts)
	mirror := primary.NewMirror()
	mirror.SetViewOptions(opts)

	v1 := newTester(primary)
	v2 := newTester(mirror)
	v1.Frame()
	v2.Frame()

	// Edit sidenote in primary -> mirror immediately receives the updated footnote.
	primary.JumpToFootnote("1")
	v1.Frame()
	(&sidenoteTextClient{e: primary}).ReplaceText(nil, "追記。")
	v1.Frame()
	v2.Frame()
	if !strings.Contains(mirror.Text().String(), "[^1]: 注記。追記。") {
		t.Fatalf("mirror did not sync sidenote edit: %q", mirror.Text().String())
	}

	// Join across folded footnote definition with Backspace preserves the definition line.
	primary.JumpToLine(2)
	v1.Frame()
	v1.Key(0, ui.KeyBackspace)
	v1.Frame()
	wantJoined := "一段目[^1]。二段目。\n[^1]: 注記。追記。"
	if primary.Text().String() != wantJoined {
		t.Fatalf("join across folded footnote: got %q, want %q", primary.Text().String(), wantJoined)
	}
	v1.Key(ui.Cmd, ui.KeyZ)
	v1.Frame()
	if !strings.Contains(primary.Text().String(), "一段目[^1]。\n[^1]: 注記。追記。\n二段目。") {
		t.Fatalf("undo folded footnote join failed: %q", primary.Text().String())
	}
}

func TestSidenoteTypingAvoidsFullRebuild(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		if i == 5 {
			sb.WriteString("五番目の段落に脚注[^a]がある。\n")
		} else if i == 20 {
			sb.WriteString("二十番目の段落に脚注[^b]がある。\n")
		} else {
			sb.WriteString(fmt.Sprintf("段落%02dの通常本文。\n", i))
		}
	}
	sb.WriteString("[^a]: 注記A。\n[^b]: 注記B。")

	e := New(sb.String(), platform.DefaultFont(), 16)
	e.SetViewOptions(ViewOptions{Horizontal: true, SidenoteMode: true, SidenoteWidth: 240})
	view := newTester(e)
	view.Frame()

	// Typing in an ordinary body paragraph must only relayout 1 paragraph.
	e.JumpToLine(10)
	view.Frame()
	view.Type("あ")
	view.Frame()
	if sample := e.Sample(); sample.Paragraphs != 1 {
		t.Fatalf("ordinary typing reflowed %d paragraphs, want 1", sample.Paragraphs)
	}

	// Typing inside a sidenote in the gutter must only touch 1 paragraph in the body layout.
	e.JumpToFootnote("a")
	view.Frame()
	view.Type("追")
	view.Frame()
	if sample := e.Sample(); sample.Paragraphs != 1 {
		t.Fatalf("sidenote typing reflowed %d paragraphs, want 1", sample.Paragraphs)
	}
}

func TestDeleteOrphanedFootnoteFromGutterDoesNotEatBody(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		t.Run(fmt.Sprintf("horizontal=%v", horizontal), func(t *testing.T) {
			const original = "第一段落の本文。\n第二段落の本文。\n第三段落の本文。"
			e := New(original, platform.DefaultFont(), 16)
			e.SetViewOptions(ViewOptions{
				Horizontal:     horizontal,
				SidenoteMode:   true,
				SidenoteWidth:  240,
				SidenoteHeight: 160,
			})
			view := newTester(e)
			view.Frame()

			// 1. Insert footnote in line 0 and type content in the gutter.
			e.SetTextSelection(ui.TextInputRange{Start: 4, End: 4})
			e.InsertFootnote()
			view.Frame()
			view.Type("昭和40年創業。")
			view.Frame()

			// 2. Return to body and delete the [^1] reference, leaving [^1]: 昭和40年創業。 orphaned at EOF.
			view.Key(0, ui.KeyEscape)
			view.Frame()
			txt := e.Text().String()
			refIdx := strings.Index(txt, "[^1]")
			if refIdx < 0 {
				t.Fatalf("missing [^1] in %q", txt)
			}
			refStart := len([]rune(txt[:refIdx]))
			r := document.UTF16Range(e.Text(), refStart, refStart+4)
			e.ReplaceText(&r, "")
			view.Frame()

			if !e.layout.HasFootnotes() || !e.sidenoteVisible() || e.SidenoteCount() != 1 {
				t.Fatalf("expected 1 orphaned sidenote visible: has=%v vis=%v count=%d text=%q",
					e.layout.HasFootnotes(), e.sidenoteVisible(), e.SidenoteCount(), e.Text().String())
			}
			orphanedText := e.Text().String()

			// 3. Right-click the orphaned card in the gutter and choose 「この脚注を削除」.
			gb := e.sidenote.canvas.Bounds()
			card := e.sidenote.items[0].cardRect
			pt := ui.Point{X: gb.X + card.X + card.W/2, Y: gb.Y + card.Y + card.H/2}
			view.MoveTo(pt)
			view.RightClickAt(pt)
			view.Frame()
			if err := view.Click("この脚注を削除"); err != nil {
				t.Fatalf("click delete menu item (texts=%v): %v", view.Texts(), err)
			}
			view.Frame()

			// 4. Orphaned definition must be completely gone, gutter hidden, and body untouched.
			if got := e.Text().String(); got != original {
				t.Fatalf("after deleting orphaned footnote: got %q, want %q", got, original)
			}
			if e.layout.HasFootnotes() || e.sidenoteVisible() {
				t.Fatalf("footnote index or gutter still active after delete: has=%v vis=%v", e.layout.HasFootnotes(), e.sidenoteVisible())
			}

			// 5. Repeated DeleteFootnote calls must be a no-op and never delete body text.
			e.DeleteFootnote("1")
			e.DeleteFootnote("1")
			view.Frame()
			if got := e.Text().String(); got != original {
				t.Fatalf("repeated DeleteFootnote mutated body: got %q, want %q", got, original)
			}

			// 6. Undo restores the orphaned footnote cleanly.
			view.Key(ui.Cmd, ui.KeyZ)
			view.Frame()
			if got := e.Text().String(); got != orphanedText || !e.sidenoteVisible() {
				t.Fatalf("undo delete orphaned footnote failed: got %q vis=%v", got, e.sidenoteVisible())
			}
		})
	}
}

func TestSidenoteAutoRenumberInsertDeleteAndCutPaste(t *testing.T) {
	// 1. Insert footnote BEFORE an existing [^1] -> new one becomes [^1], old [^1] becomes [^2], trailing defs sorted.
	initial := "前の段落。\n後ろの段落[^1]。\n\n[^1]: 後ろの注記。"
	e := New(initial, platform.DefaultFont(), 16)
	e.SetViewOptions(ViewOptions{Horizontal: true, SidenoteMode: true, SidenoteWidth: 240})
	view := newTester(e)
	view.Frame()

	e.SetTextSelection(ui.TextInputRange{Start: 4, End: 4})
	e.InsertFootnote()
	view.Frame()
	if !e.SidenoteFocused() || e.ActiveSidenoteID() != "1" {
		t.Fatalf("inserted earlier footnote should be active as ID 1: focused=%v id=%q", e.SidenoteFocused(), e.ActiveSidenoteID())
	}
	wantAfterInsert := "前の段落[^1]。\n後ろの段落[^2]。\n\n[^1]: \n[^2]: 後ろの注記。"
	if got := e.Text().String(); got != wantAfterInsert {
		t.Fatalf("insert before [^1]:\ngot:  %q\nwant: %q", got, wantAfterInsert)
	}
	// Single Undo reverts both insertion and renumbering.
	view.Key(ui.Cmd, ui.KeyZ)
	view.Frame()
	if got := e.Text().String(); got != initial {
		t.Fatalf("undo insert+renumber: got %q, want %q", got, initial)
	}
	// Redo restores and type note content for [^1].
	view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	view.Frame()
	view.Type("前の注記。")
	view.Frame()
	wantTwo := "前の段落[^1]。\n後ろの段落[^2]。\n\n[^1]: 前の注記。\n[^2]: 後ろの注記。"
	if got := e.Text().String(); got != wantTwo {
		t.Fatalf("after typing note 1: got %q, want %q", got, wantTwo)
	}

	// 2. Cut [^1] from line 0 -> move to line 1 -> verify NO premature renumber while orphaned -> Paste after [^2].
	view.Key(0, ui.KeyEscape)
	view.Frame()
	rCut := document.UTF16Range(e.Text(), 4, 8) // "[^1]"
	e.SetTextSelection(rCut)
	view.Key(ui.Cmd, ui.KeyX)
	view.Frame()
	// Move caret to end of line 1 (after "後ろの段落[^2]。") -> [^1]: 前の注記。 is orphaned, so [^2] MUST stay [^2]!
	_, line1End := e.Text().LineRange(1)
	e.SetTextSelection(document.UTF16Range(e.Text(), line1End, line1End))
	view.Frame()
	wantMidCut := "前の段落。\n後ろの段落[^2]。\n\n[^1]: 前の注記。\n[^2]: 後ろの注記。"
	if got := e.Text().String(); got != wantMidCut {
		t.Fatalf("during cut-and-paste move, numbers must not shift prematurely:\ngot:  %q\nwant: %q", got, wantMidCut)
	}
	// Paste [^1] after [^2] -> now paired again -> swaps cleanly to [^1]=後ろの注記, [^2]=前の注記!
	view.Key(ui.Cmd, ui.KeyV)
	view.Frame()
	wantSwapped := "前の段落。\n後ろの段落[^1]。[^2]\n\n[^1]: 後ろの注記。\n[^2]: 前の注記。"
	if got := e.Text().String(); got != wantSwapped {
		t.Fatalf("after paste renumber:\ngot:  %q\nwant: %q", got, wantSwapped)
	}

	// 3. Delete [^1] -> [^2] automatically shifts down to [^1] in the same Undo step.
	e.DeleteFootnote("1")
	view.Frame()
	wantAfterDel := "前の段落。\n後ろの段落。[^1]\n\n[^1]: 前の注記。"
	if got := e.Text().String(); got != wantAfterDel {
		t.Fatalf("after DeleteFootnote(1):\ngot:  %q\nwant: %q", got, wantAfterDel)
	}
	view.Key(ui.Cmd, ui.KeyZ)
	view.Frame()
	if got := e.Text().String(); got != wantSwapped {
		t.Fatalf("undo DeleteFootnote(1)+renumber:\ngot:  %q\nwant: %q", got, wantSwapped)
	}
}

func TestSidenoteInsertStaysAtReferenceAndFocusesGutter(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("長い原稿の段落が続いて画面の外まで伸びている本文テキスト。")
	}
	longDoc := b.String()

	for _, horizontal := range []bool{false, true} {
		name := "vertical"
		if horizontal {
			name = "horizontal"
		}
		t.Run(name, func(t *testing.T) {
			e := New(longDoc, platform.DefaultFont(), 16)
			e.SetViewOptions(ViewOptions{Horizontal: horizontal, SidenoteMode: true, SidenoteWidth: 240, SidenoteHeight: 150, Measure: .85})
			view := ui.NewTester(func() { e.WritingView(false) }, 900, 600)
			view.Frame()

			// Place caret near the top (line 1, after "長い原稿") and ensure scroll is at top.
			line1Start, _ := e.Text().LineRange(1)
			e.SetTextSelection(document.UTF16Range(e.Text(), line1Start+4, line1Start+4))
			view.Frame()
			scrollBefore := e.scroll.offset

			// 1. Insert FIRST footnote (0 -> 1, gutter dynamically mounts).
			e.InsertFootnote()
			view.Frame()
			view.Frame()

			if !e.SidenoteFocused() {
				t.Fatalf("expected sidenote gutter focused after 0->1 InsertFootnote")
			}
			if e.ActiveSidenoteID() != "1" {
				t.Fatalf("expected active sidenote 1, got %q", e.ActiveSidenoteID())
			}
			if e.scroll.offset > scrollBefore+200 {
				t.Fatalf("body scroll jumped to EOF on 0->1 InsertFootnote: before=%.1f after=%.1f", scrollBefore, e.scroll.offset)
			}
			if e.CaretLine() != 1 {
				t.Fatalf("body caret jumped away from line 1: got line %d", e.CaretLine())
			}

			// Typing goes straight into the sidenote gutter, NOT the body.
			view.Type("最初の注記")
			view.Frame()
			if !strings.HasSuffix(e.Text().String(), "\n\n[^1]: 最初の注記") {
				t.Fatalf("typed text did not land in [^1] definition: tail=%q", e.Text().String()[len(e.Text().String())-40:])
			}
			if e.scroll.offset > scrollBefore+200 {
				t.Fatalf("body scroll jumped while typing in sidenote: before=%.1f after=%.1f", scrollBefore, e.scroll.offset)
			}

			// 2. Escape back to body, move to line 2, insert SECOND footnote (1 -> 2, gutter already mounted).
			view.Key(0, ui.KeyEscape)
			view.Frame()
			if e.SidenoteFocused() {
				t.Fatalf("expected Escape to return focus to body")
			}
			line2Start, _ := e.Text().LineRange(2)
			e.SetTextSelection(document.UTF16Range(e.Text(), line2Start+4, line2Start+4))
			view.Frame()
			e.InsertFootnote()
			view.Frame()
			view.Frame()

			if !e.SidenoteFocused() || e.ActiveSidenoteID() != "2" {
				t.Fatalf("expected sidenote 2 focused after 1->2 InsertFootnote: focused=%v id=%q", e.SidenoteFocused(), e.ActiveSidenoteID())
			}
			if e.scroll.offset > scrollBefore+240 {
				t.Fatalf("body scroll jumped to EOF on 1->2 InsertFootnote: before=%.1f after=%.1f", scrollBefore, e.scroll.offset)
			}
			view.Type("二つ目の注記")
			view.Frame()
			if !strings.HasSuffix(e.Text().String(), "\n[^2]: 二つ目の注記") {
				t.Fatalf("typed text did not land in [^2] definition: tail=%q", e.Text().String()[len(e.Text().String())-40:])
			}

			// 3. Undo typing + Undo insert + Redo insert must NOT jump body scroll to EOF.
			view.Key(ui.Cmd, ui.KeyZ) // undo typing "二つ目の注記"
			view.Frame()
			if e.scroll.offset > scrollBefore+240 {
				t.Fatalf("body scroll jumped on Undo sidenote typing: %.1f", e.scroll.offset)
			}
			view.Key(ui.Cmd, ui.KeyZ) // undo InsertFootnote #2
			view.Frame()
			if e.SidenoteFocused() {
				t.Fatalf("expected Undo of InsertFootnote to return focus to body")
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ) // redo InsertFootnote #2
			view.Frame()
			view.Frame()
			if !e.SidenoteFocused() || e.ActiveSidenoteID() != "2" {
				t.Fatalf("expected Redo of InsertFootnote to focus sidenote 2: focused=%v id=%q", e.SidenoteFocused(), e.ActiveSidenoteID())
			}
			if e.scroll.offset > scrollBefore+240 {
				t.Fatalf("body scroll jumped to EOF on Redo InsertFootnote: before=%.1f after=%.1f", scrollBefore, e.scroll.offset)
			}
		})
	}

	// Sidenote Mode OFF: InsertFootnote MUST still move caret to EOF definition line for inline editing.
	eOff := New(longDoc, platform.DefaultFont(), 16)
	eOff.SetViewOptions(ViewOptions{Horizontal: true, SidenoteMode: false, Measure: .85})
	vOff := ui.NewTester(func() { eOff.WritingView(false) }, 900, 600)
	vOff.Frame()
	eOff.SetTextSelection(document.UTF16Range(eOff.Text(), 4, 4))
	vOff.Frame()
	eOff.InsertFootnote()
	vOff.Frame()
	if eOff.CaretLine() != eOff.Text().LineCount()-1 {
		t.Fatalf("sidenote OFF should move body caret to definition line at EOF: got line %d want %d", eOff.CaretLine(), eOff.Text().LineCount()-1)
	}
}

func TestSidenoteVisualShots(t *testing.T) {
	dir := os.Getenv("THEN_SIDENOTE_SHOTS")
	const sample = "# 駅前の記憶\n" +
		"彼は駅前の[喫茶店(rb,きっさてん)][^cafe]に入った[^opening]。扉の鈴が小さく鳴り、焙煎した豆の香りが迎える。\n" +
		"[^station]: 明治末期に建てられた赤煉瓦の駅舎。戦災を免れた数少ない建物の一つ。\n" +
		"窓の外には[40(tcy)]年変わらぬ駅[^station]の時計塔が見える。彼は再び喫茶店[^cafe]の奥の席へ視線を戻した。\n" +
		"カウンターの隅では《《古びた》》振り子時計が静かに時を刻んでいる[^clock]。\n" +
		"[^cafe]: 昭和[40(tcy)]年に創業した[純喫茶(rb,じゅんきっさ)]。深煎りのネルドリップが名物。\n" +
		"[^opening]: 物語の冒頭を示す注記。同じ行に複数の参照がある場合の衝突回避を確認する。\n" +
		"[^clock]: 創業当時から動くドイツ製の壁掛け時計。"

	// 1. Vertical writing + Sidenote Mode ON (bottom gutter)
	ev := New(sample, platform.DefaultFont(), 16)
	ev.SetViewOptions(ViewOptions{Horizontal: false, SidenoteMode: true, SidenoteHeight: 165, Measure: .85})
	vv := ui.NewTester(func() { ev.WritingView(false) }, 960, 620)
	ev.JumpToFootnote("cafe")
	vv.Frame()
	saveEditorShot(t, vv, dir, "01-vertical-sidenote-on.png")

	// 2. Horizontal writing + Sidenote Mode ON (right gutter)
	eh := New(sample, platform.DefaultFont(), 16)
	eh.SetViewOptions(ViewOptions{Horizontal: true, SidenoteMode: true, SidenoteWidth: 250, Measure: .85})
	vh := ui.NewTester(func() { eh.WritingView(false) }, 960, 620)
	eh.JumpToFootnote("cafe")
	vh.Frame()
	saveEditorShot(t, vh, dir, "02-horizontal-sidenote-on.png")

	// 3. Horizontal writing + Sidenote Mode OFF (inline definitions, no gutter)
	eoff := New(sample, platform.DefaultFont(), 16)
	eoff.SetViewOptions(ViewOptions{Horizontal: true, SidenoteMode: false, Measure: .80})
	voff := ui.NewTester(func() { eoff.WritingView(false) }, 960, 620)
	voff.Frame()
	saveEditorShot(t, voff, dir, "03-horizontal-sidenote-off.png")

	// 4. Vertical writing + No footnotes + Sidenote Mode ON (no gutter displayed)
	eno := New("# 脚注のない原稿\n静かな朝だった。窓を開けると海の匂いがした。", platform.DefaultFont(), 16)
	eno.SetViewOptions(ViewOptions{Horizontal: false, SidenoteMode: true, SidenoteHeight: 165, Measure: .85})
	vno := ui.NewTester(func() { eno.WritingView(false) }, 960, 620)
	vno.Frame()
	saveEditorShot(t, vno, dir, "04-vertical-no-footnotes-no-gutter.png")
}

func TestSidenoteFollowsLineHeight(t *testing.T) {
	const source = "駅を出た。\n海へ続く道。\n風が吹く。\n灯台が見える[^a]。\n[^a]: 岬の先端にある。"
	for _, horizontal := range []bool{false, true} {
		t.Run(fmt.Sprintf("horizontal=%v", horizontal), func(t *testing.T) {
			e := New(source, platform.DefaultFont(), 16)
			options := ViewOptions{Horizontal: horizontal, SidenoteMode: true, LineHeight: 1.5}
			e.SetViewOptions(options)
			v := newTester(e)
			for i, height := range []float32{1.5, 2.5, 1.5} {
				options.LineHeight = height
				e.SetViewOptions(options)
				v.Frame()
				item := e.sidenote.byID["a"]
				if item == nil {
					t.Fatal("missing note")
				}
				want := e.geometry.LineStart(3) + e.geometry.Scroll
				if item.docStart != want {
					t.Fatalf("line height %.1f: note at %v, reference at %v", height, item.docStart, want)
				}
				saveEditorShot(t, v, os.Getenv("THEN_SIDENOTE_SHOTS"), fmt.Sprintf("spacing-%t-%d.png", horizontal, i))
			}
		})
	}
}
