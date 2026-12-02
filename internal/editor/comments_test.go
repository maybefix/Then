package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/platform"
)

func TestJoinAcrossFoldedComments(t *testing.T) {
	const comments = "// 要点\n<!--\n覚え書き\n-->"
	for _, tc := range []struct {
		name, original, want string
		line                 int
		backward, unchanged  bool
	}{
		{"backspace", "前𠮷\n" + comments + "\n後文\n次の行", "前𠮷後文\n" + comments + "\n次の行", 5, true, false},
		{"delete", "前𠮷\n" + comments + "\n後文", "前𠮷後文\n" + comments, 0, false, false},
		{"empty later line", "前𠮷\n" + comments + "\n\n次の行", "前𠮷\n" + comments + "\n次の行", 5, true, false},
		{"empty final line", "前𠮷\n" + comments + "\n", "前𠮷\n" + comments, 0, false, false},
		{"leading comments", comments + "\n本文", "", 4, true, true},
		{"trailing comments", "本文\n" + comments, "", 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New(tc.original, platform.DefaultFont(), 22)
			e.SetViewOptions(ViewOptions{HideComments: true})
			view := newTester(e)
			start, end := e.Text().LineRange(tc.line)
			key, pos := ui.KeyDelete, end
			if tc.backward {
				key, pos = ui.KeyBackspace, start
			}
			e.handleInput(ui.InputEvent{Kind: ui.InputSelect, Start: pos, End: pos})
			before := e.doc.Selection
			view.Key(0, key)
			if tc.unchanged {
				if e.Text().String() != tc.original || e.doc.Selection != before || e.doc.CanUndo() {
					t.Fatalf("boundary changed text or selection: %q %+v", e.Text().String(), e.doc.Selection)
				}
				return
			}
			joined := document.Selection{Anchor: 2, Caret: 2}
			if got := e.Text().String(); got != tc.want || e.doc.Selection != joined {
				t.Fatalf("join got %q, selection %+v", got, e.doc.Selection)
			}
			view.Key(ui.Cmd, ui.KeyZ)
			if e.Text().String() != tc.original || e.doc.Selection != before || e.doc.CanUndo() {
				t.Fatalf("undo got %q, selection %+v", e.Text().String(), e.doc.Selection)
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			if e.Text().String() != tc.want || e.doc.Selection != joined {
				t.Fatalf("redo got %q, selection %+v", e.Text().String(), e.doc.Selection)
			}
		})
	}
}

func TestFoldedCommentJoinKeepsNormalDeletion(t *testing.T) {
	for _, tc := range []struct {
		name       string
		hide       bool
		start, end int
		key        ui.Key
		want       string
	}{
		{"comments shown", false, 2, 2, ui.KeyDelete, "本文// 注記\n結び"},
		{"within line", true, 1, 1, ui.KeyDelete, "本\n// 注記\n結び"},
		{"selection", true, 1, 3, ui.KeyDelete, "本// 注記\n結び"},
		{"active comment", true, 4, 4, ui.KeyBackspace, "本文\n/ 注記\n結び"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := New("本文\n// 注記\n結び", platform.DefaultFont(), 22)
			e.SetViewOptions(ViewOptions{HideComments: tc.hide})
			view := newTester(e)
			e.handleInput(ui.InputEvent{Kind: ui.InputSelect, Start: tc.start, End: tc.end})
			view.Key(0, tc.key)
			if got := e.Text().String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
