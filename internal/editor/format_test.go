package editor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/platform"
)

// Then's Ctrl+B, Ctrl+I, Ctrl+0…6 and Ctrl+/ on the focused body, each one
// undoable step, and the 圏点 entry of the context menu.
func TestFormatShortcuts(t *testing.T) {
	e := New("本文の行です。\n二行目", platform.DefaultFont(), 22)
	view := newTester(e)
	view.Frame()
	sel := func(anchor, caret int) {
		e.doc.Selection = document.Selection{Anchor: anchor, Caret: caret}
		view.Frame()
	}
	want := func(step, text string, anchor, caret int) {
		t.Helper()
		view.Frame()
		if got := e.Text().String(); got != text {
			t.Fatalf("%s: text %q, want %q", step, got, text)
		}
		if e.doc.Anchor != anchor || e.doc.Caret != caret {
			t.Fatalf("%s: selection %d..%d, want %d..%d", step, e.doc.Anchor, e.doc.Caret, anchor, caret)
		}
	}

	sel(0, 2)
	view.Key(ui.Cmd, ui.KeyB)
	want("bold", "**本文**の行です。\n二行目", 6, 6)
	view.Key(ui.Cmd, ui.KeyZ)
	want("undo bold", "本文の行です。\n二行目", 0, 2)

	view.Key(ui.Cmd, ui.KeyI)
	want("emphasis", "[本文(em,goma)]の行です。\n二行目", 13, 13)
	sel(1, 3)
	view.Key(ui.Cmd, ui.KeyI)
	want("emphasis off", "本文の行です。\n二行目", 2, 2)
	if notice := e.TakeNotice(); notice != "" {
		t.Fatalf("Ctrl+I notice %q", notice)
	}

	// Empty and multi-line ranges are refused with Then's toasts.
	view.Key(ui.Cmd, ui.KeyI)
	if notice := e.TakeNotice(); notice != "圏点を付ける単一行の範囲を選択してください" {
		t.Fatalf("empty Ctrl+I notice %q", notice)
	}
	sel(1, 10)
	view.Key(ui.Cmd, ui.KeyB)
	if notice := e.TakeNotice(); notice != "太字にする単一行の範囲を選択してください" {
		t.Fatalf("multi-line Ctrl+B notice %q", notice)
	}
	want("refused", "本文の行です。\n二行目", 1, 10)

	view.Key(ui.Cmd, ui.Key2)
	want("heading", "## 本文の行です。\n## 二行目", 17, 17)
	if notice := e.TakeNotice(); notice != "見出し2を設定しました" {
		t.Fatalf("heading notice %q", notice)
	}
	view.Key(ui.Cmd, ui.Key0)
	want("heading off", "## 本文の行です。\n二行目", 14, 14)

	view.Key(ui.Cmd, ui.KeySlash)
	want("comment", "## 本文の行です。\n// 二行目", 17, 17)
	view.Key(ui.Cmd, ui.KeySlash)
	want("uncomment", "## 本文の行です。\n二行目", 14, 14)
	view.Key(ui.Cmd, ui.KeyZ)
	view.Key(ui.Cmd, ui.KeyZ)
	want("undo comment twice", "## 本文の行です。\n二行目", 14, 14)

	// Code blocks are refused unless selected fence to fence.
	e.Load("```\nx\n```")
	view.Frame()
	sel(4, 4)
	view.Key(ui.Cmd, ui.KeySlash)
	want("code", "```\nx\n```", 4, 4)
	if notice := e.TakeNotice(); notice == "" {
		t.Fatal("no notice for a comment inside code")
	}

	// The context menu's 圏点 needs a one-line range and reports the result.
	e.Load("本文の行です。")
	view.Frame()
	sel(0, 2)
	if err := view.RightClick("縦書き本文"); err != nil {
		t.Fatal(err)
	}
	if !view.HasText("独自記法") {
		t.Fatalf("menu texts %q", view.Texts())
	}
	if err := view.Hover("独自記法"); err != nil {
		t.Fatal(err)
	}
	view.Advance(250 * time.Millisecond)
	if err := view.Click("圏点"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if got := e.Text().String(); got != "[本文(em,goma)]の行です。" {
		t.Fatalf("menu 圏点 %q", got)
	}
	if notice := e.TakeNotice(); notice != "圏点を反映しました" {
		t.Fatalf("menu notice %q", notice)
	}
}
