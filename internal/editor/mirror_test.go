package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestMirrorSharedDocumentEditsSelectionsUndoAndLoad(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 40; i++ {
		b.WriteString("第")
		b.WriteString(string(rune('0' + (i / 10))))
		b.WriteString(string(rune('0' + (i % 10))))
		b.WriteString("行の本文です。\n")
	}
	primary := New(b.String(), "MS Mincho", 15)
	primary.SetViewOptions(ViewOptions{Horizontal: false, LineHeight: 1.8, Measure: 0.75})
	primary.JumpToLine(0)

	mirror := primary.NewMirror()
	mirror.SetViewOptions(ViewOptions{Horizontal: false, LineHeight: 1.8, Measure: 0.75})

	// Activate mirror and jump to line 35 while primary stays at line 0.
	mirror.ActivateShared()
	mirror.SetPassive(false)
	primary.SetPassive(true)
	mirror.JumpToLine(35)
	if mirror.CaretLine() != 35 {
		t.Fatalf("mirror caret line = %d, want 35", mirror.CaretLine())
	}
	if primary.CaretLine() != 0 {
		t.Fatalf("primary caret line = %d, want 0", primary.CaretLine())
	}

	// Edit at line 35 in mirror; primary should keep its caret at line 0 and see the edit.
	mirror.ReplaceText(nil, "【末尾追記】")
	primary.syncShared()
	if !strings.Contains(primary.Text().String(), "【末尾追記】") {
		t.Fatalf("primary did not observe mirror edit")
	}
	if primary.CaretLine() != 0 {
		t.Fatalf("primary caret shifted after distant edit: got line %d, want 0", primary.CaretLine())
	}
	if !primary.Dirty() || !mirror.Dirty() {
		t.Fatalf("shared dirty mismatch: primary=%v mirror=%v", primary.Dirty(), mirror.Dirty())
	}

	// Switch back to primary, insert text at line 0; mirror's caret at line 35 should shift forward cleanly.
	primary.ActivateShared()
	primary.SetPassive(false)
	mirror.SetPassive(true)
	beforeMirrorOffset := mirror.selection().Caret
	primary.ReplaceText(nil, "先頭追加\n")
	mirror.syncShared()
	wantMirrorOffset := beforeMirrorOffset + len([]rune("先頭追加\n"))
	if got := mirror.selection().Caret; got != wantMirrorOffset {
		t.Fatalf("mirror caret offset after earlier insert = %d, want %d", got, wantMirrorOffset)
	}
	if mirror.CaretLine() != 36 {
		t.Fatalf("mirror caret line after prepending a line = %d, want 36", mirror.CaretLine())
	}

	// IME preedit in primary is committed cleanly when mirror claims ownership.
	primary.SetMarkedText(nil, "かな", ui.TextInputRange{Start: 0, End: 2})
	if !primary.Composing() {
		t.Fatal("primary should be composing")
	}
	mirror.ActivateShared()
	if primary.Composing() {
		t.Fatal("primary composition should unmark when mirror claims selection")
	}
	if !strings.Contains(mirror.Text().String(), "かな") {
		t.Fatal("mirror did not receive unmarked composition text")
	}

	// Undo on mirror undoes the committed IME edit on the shared document.
	mirror.command("undo")
	primary.syncShared()
	if strings.Contains(primary.Text().String(), "かな") {
		t.Fatal("undo on mirror did not remove primary's committed composition")
	}

	// Load replaces the underlying document for both peers.
	primary.ActivateShared()
	primary.Load("差し替え後の本文")
	mirror.syncShared()
	if mirror.Text().String() != "差し替え後の本文" {
		t.Fatalf("mirror text after Load = %q", mirror.Text().String())
	}

	// Detaching mirror leaves primary as a standalone editor owning Selection.
	mirror.DetachMirror()
	if primary.shared != nil || mirror.shared != nil {
		t.Fatalf("shared not cleared after DetachMirror: primary=%v mirror=%v", primary.shared, mirror.shared)
	}
	primary.doc.Selection = document.Selection{Anchor: 2, Caret: 4}
	if got := primary.SelectedText(); got != "替え" {
		t.Fatalf("standalone primary selection = %q, want 替え", got)
	}
}

func TestPanelMirrorMarkdownAndComposition(t *testing.T) {
	const src = "# 見出し\n**強調**と[東京(rb,とうきょう)]\n本文"
	tab := New(src, "MS Mincho", 16)
	panel := tab.NewMirror()
	panel.SetPanelLabel("ノート本文")
	panel.SetViewOptions(ViewOptions{Horizontal: true})
	panel.resize(400, 360)
	col := panel.layout.Column(panel.Text(), 0)
	if col.Heading != 1 || len(col.Cells) != 3 {
		t.Fatalf("heading %#v", col)
	}
	if got := panel.layout.Column(panel.Text(), 1); len(got.Cells) != 5 {
		t.Fatalf("formatted inline cells: %#v", got.Cells)
	}
	panel.ActivateShared()
	panel.JumpToLine(2)
	panel.SetMarkedText(nil, "かな", ui.TextInputRange{End: 2})
	if !tab.Composing() || tab.CommittedText().String() != src {
		t.Fatal("tab exposed panel preedit for saving")
	}
	panel.UnmarkText()
	if tab.Composing() || !strings.Contains(tab.Text().String(), "かな") {
		t.Fatal("panel did not commit")
	}
	tab.ActivateShared()
	tab.command("undo")
	if panel.Text().String() != src {
		t.Fatal("shared undo failed")
	}
	panel.DetachMirror()
}

func TestMirrorInitialFolding(t *testing.T) {
	for _, src := range []string{"", "本文", "本文[^a]\n// コメント\n[^a]: 脚注"} {
		for _, options := range []ViewOptions{{SidenoteMode: true}, {HideComments: true}, {HideComments: true, SidenoteMode: true}, {Horizontal: true, SidenoteMode: true}} {
			tab := New(src, "MS Mincho", 16)
			panel := tab.NewMirror()
			panel.SetViewOptions(options)
			panel.resize(360, 320)
			if panel.Lines() < 1 || panel.Text().String() != src || tab.Dirty() {
				t.Fatalf("initial folding changed %q with %+v", src, options)
			}
			panel.DetachMirror()
		}
	}
}
