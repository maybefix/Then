package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// Then's ルビ…, 縦中横, 記法をクリア and 文章方向… from the context menu and
// the command palette, with the ルビ and 行指示 dialogs.
func TestNotationCommands(t *testing.T) {
	a := &application{settings: defaultWritingSettings()}
	tab := a.addTab("本文の行です。\n二行目", document.File{})
	view := ui.NewTester(a.view, 960, 680)
	view.Frame()
	text := func() string { return tab.editor.Text().String() }
	want := func(step, body, toast string) {
		t.Helper()
		view.Frame()
		if text() != body || a.toast != toast {
			t.Fatalf("%s: text %q, toast %q; want %q, %q", step, text(), a.toast, body, toast)
		}
	}
	menu := func(path ...string) {
		t.Helper()
		if err := view.RightClick("縦書き本文"); err != nil {
			t.Fatal(err)
		}
		for i, label := range path {
			if i < len(path)-1 {
				if err := view.Hover(label); err != nil {
					t.Fatalf("%v hover %q: %v", path, label, err)
				}
				view.Advance(250 * time.Millisecond)
			} else {
				if err := view.Click(label); err != nil {
					t.Fatalf("%v click %q: %v", path, label, err)
				}
			}
		}
		view.Frame()
	}
	palette := func(query, label string) {
		t.Helper()
		view.Key(ui.Cmd, ui.KeyP)
		view.Type(query)
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
		view.Frame()
	}
	// THEN_NOTATION_SCREENSHOTS=<dir> keeps the dialogs as PNG.
	shot := func(name string) {
		t.Helper()
		dir := os.Getenv("THEN_NOTATION_SCREENSHOTS")
		if dir == "" {
			return
		}
		view.Frame()
		f, err := os.Create(filepath.Join(dir, "go-notation-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, view.Image()); err != nil {
			t.Fatal(err)
		}
	}
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
		view.Frame()
	}

	// ルビ… opens the dialog on the range; Enter applies the reading.
	tab.editor.SelectMatch(document.Match{Start: 0, End: 2})
	view.Frame()
	if err := view.RightClick("縦書き本文"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"独自記法", "行の操作"} {
		if !view.HasText(label) {
			t.Fatalf("menu lacks %q in %q", label, view.Texts())
		}
	}
	view.Key(0, ui.KeyEscape)
	menu("独自記法", "ルビ...")
	if _, ok := view.Find("ルビを追加"); !ok {
		t.Fatal("ルビ... did not open the dialog")
	}
	if !view.Focused("ルビ") {
		t.Fatal("the reading field does not have the focus")
	}
	view.Key(0, ui.KeyEnter)
	view.Frame()
	if !view.HasText("ルビを入力してください") {
		t.Fatal("an empty reading was not refused")
	}
	shot("ruby-empty")
	view.Type("ほんぶん)")
	view.Key(0, ui.KeyEnter)
	want("ruby", "[本文(rb,ほんぶん)]の行です。\n二行目", "ルビを反映しました")
	if _, ok := view.Find("ルビを追加"); ok || !view.Focused("縦書き本文") {
		t.Fatal("the dialog stayed open or the body lost the focus")
	}

	// On a ruby already there the dialog shows its reading and replaces it.
	tab.editor.SelectMatch(document.Match{Start: 1, End: 3})
	palette("ルビ", "ルビ…")
	shot("ruby-existing")
	view.Type("よみ")
	click("反映")
	want("ruby again", "[本文(rb,よみ)]の行です。\n二行目", "ルビを反映しました")
	view.Key(ui.Cmd, ui.KeyZ)
	want("undo ruby", "[本文(rb,ほんぶん)]の行です。\n二行目", "ルビを反映しました")
	tab.editor.SelectMatch(document.Match{Start: 1, End: 3})
	palette("ルビ", "ルビ…")
	click("キャンセル")
	want("cancel", "[本文(rb,ほんぶん)]の行です。\n二行目", "ルビを反映しました")

	// 縦中横 toggles; 記法をクリア takes off what the caret is in.
	tab.editor.SelectMatch(document.Match{Start: 14, End: 16})
	palette("縦中横", "縦中横")
	want("tcy", "[本文(rb,ほんぶん)]の[行で(tcy)]す。\n二行目", "縦中横を反映しました")
	tab.editor.SelectMatch(document.Match{Start: 15, End: 17})
	menu("独自記法", "縦中横")
	want("tcy off", "[本文(rb,ほんぶん)]の行です。\n二行目", "縦中横を解除しました")
	tab.editor.SelectMatch(document.Match{Start: 4, End: 4})
	menu("独自記法", "記法をクリア")
	want("clear", "本文の行です。\n二行目", "記法をクリアしました")
	palette("クリア", "記法をクリア")
	want("nothing to clear", "本文の行です。\n二行目", "クリアできる記法がありません")

	// 文章方向… asks for the alignment of the lines the range touches.
	tab.editor.SelectMatch(document.Match{Start: 3, End: 10})
	menu("行の操作", "文章方向...")
	if _, ok := view.Find("行指示を選択"); !ok {
		t.Fatal("文章方向... did not open the dialog")
	}
	shot("direction")
	click("中央")
	want("direction", "本文の行です。[(al:center)]\n二行目[(al:center)]", "文章方向を反映しました")
	view.Key(ui.Cmd, ui.KeyZ)
	want("undo direction", "本文の行です。\n二行目", "文章方向を反映しました")
	palette("文章方向", "文章方向…")
	click("行末")
	want("direction palette", "本文の行です。[(al:end)]\n二行目[(al:end)]", "文章方向を反映しました")

	// Without a one-line range the inline notations are disabled.
	tab.editor.SelectMatch(document.Match{Start: 0, End: 0})
	view.Frame()
	for _, label := range []string{"ルビ...", "縦中横", "圏点"} {
		if err := view.RightClick("縦書き本文"); err != nil {
			t.Fatal(err)
		}
		if err := view.Hover("独自記法"); err != nil {
			t.Fatal(err)
		}
		view.Advance(250 * time.Millisecond)
		if info, ok := view.AccessNamed(label); !ok || !info.Disabled {
			t.Fatalf("%s was enabled without a range (ok=%v disabled=%v)", label, ok, info.Disabled)
		}
		view.Key(0, ui.KeyEscape)
		view.Frame()
	}
	view.Frame()
	if _, ok := view.Find("ルビを追加"); ok || text() != "本文の行です。[(al:end)]\n二行目[(al:end)]" {
		t.Fatalf("a disabled item ran: %q", text())
	}
}
