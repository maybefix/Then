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

// Then's 原稿を整える… from the context menu and the palette: the dialog
// previews the counts, applies them as one undoable edit, and works on the
// selected lines or the whole text.
func TestTidyDialog(t *testing.T) {
	a := &application{settings: defaultWritingSettings()}
	const body = "えっ！本当\n「会話」\n二行目です"
	tab := a.addTab(body, document.File{})
	view := ui.NewTester(a.view, 960, 680)
	view.Frame()
	text := func() string { return tab.editor.Text().String() }
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
		view.Frame()
	}
	shot := func(name string) {
		t.Helper()
		dir := os.Getenv("THEN_NOTATION_SCREENSHOTS")
		if dir == "" {
			return
		}
		view.Frame()
		f, err := os.Create(filepath.Join(dir, "go-tidy-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, view.Image()); err != nil {
			t.Fatal(err)
		}
	}

	// The caret sits after 本当, which the inserted spaces move along.
	tab.editor.SelectMatch(document.Match{Start: 5, End: 5})
	view.Frame()
	if err := view.RightClick("縦書き本文"); err != nil {
		t.Fatal(err)
	}
	if err := view.Hover("行の操作"); err != nil {
		t.Fatal(err)
	}
	view.Advance(250 * time.Millisecond)
	if err := view.Click("原稿を整える..."); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	for _, s := range []string{"段落の頭を字下げする（2行）", "「！」「？」のあとを一字空ける（1か所）", "3か所を整えます。元に戻す（Ctrl+Z）で取り消せます。"} {
		if !view.HasText(s) {
			t.Fatalf("dialog lacks %q", s)
		}
	}
	if view.HasText("選択範囲の行") {
		t.Fatal("scope shown without a range")
	}
	if !view.Focused("段落の頭を字下げする（2行）") {
		t.Fatal("the first checkbox does not have the focus")
	}
	shot("document")
	click("「！」「？」のあとを一字空ける（1か所）")
	if !view.HasText("2か所を整えます。元に戻す（Ctrl+Z）で取り消せます。") {
		t.Fatal("unchecking did not update the preview")
	}
	click("「！」「？」のあとを一字空ける")
	click("整える")
	view.Frame()
	if want := "　えっ！　本当\n「会話」\n　二行目です"; text() != want || a.toast != "原稿を整えました（字下げ2行・空き1か所）" {
		t.Fatalf("tidy: %q, toast %q", text(), a.toast)
	}
	// The body has the focus back, its caret still after 本当.
	view.Type("x")
	view.Frame()
	if want := "　えっ！　本当x\n「会話」\n　二行目です"; text() != want {
		t.Fatalf("typed after tidy: %q", text())
	}
	view.Key(ui.Cmd, ui.KeyZ)
	view.Key(ui.Cmd, ui.KeyZ)
	view.Frame()
	if text() != body {
		t.Fatalf("undo: %q", text())
	}

	// With a range, the selected lines are the default scope.
	tab.editor.SelectMatch(document.Match{Start: 9, End: 12})
	view.Key(ui.Cmd, ui.KeyP)
	view.Type("原稿")
	click("原稿を整える…")
	if !view.HasText("選択範囲の行") || !view.HasText("段落の頭を字下げする（1行）") {
		t.Fatal("selection scope missing")
	}
	shot("selection")
	click("整える")
	if want := "えっ！本当\n「会話」\n　二行目です"; text() != want || a.toast != "原稿を整えました（字下げ1行）" {
		t.Fatalf("selection tidy: %q, toast %q", text(), a.toast)
	}

	// Nothing to do disables 整える; a changed text is refused.
	tab.editor.SelectMatch(document.Match{Start: 0, End: 0})
	view.Key(ui.Cmd, ui.KeyP)
	view.Type("原稿")
	click("原稿を整える…")
	click("段落の頭を字下げする（1行）")
	click("「！」「？」のあとを一字空ける（1か所）")
	if !view.HasText("整える箇所はありません。") {
		t.Fatal("no empty summary")
	}
	click("キャンセル")
	if a.tidy.open || text() != "えっ！本当\n「会話」\n　二行目です" {
		t.Fatal("cancel changed the text or kept the dialog")
	}
	tab.editor.RequestTidy()
	view.Frame()
	view.Frame()
	tab.editor.Load("別の本文")
	click("整える")
	if a.toast != "本文が変わったため、整えませんでした" {
		t.Fatalf("changed text toast %q", a.toast)
	}
}
