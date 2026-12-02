package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestTableCommandsFromPalette(t *testing.T) {
	a := &application{settings: defaultWritingSettings()}
	tab := a.addTab("前𠮷後", document.File{})
	view := ui.NewTester(a.view, 960, 680)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	tab.editor.SelectMatch(document.Match{Start: 1, End: 2})
	view.Key(ui.Cmd, ui.KeyP)
	if _, ok := view.Find("コマンド検索"); !ok {
		t.Fatal("Ctrl+P did not open the command palette")
	}
	view.Type("表を挿入")
	view.Key(0, ui.KeyEnter)
	click("挿入")
	const inserted = "前\n\n|見出し1|見出し2|見出し3|\n|---|---|---|\n||||\n||||\n||||\n\n後"
	if got := tab.editor.Text().String(); got != inserted || tab.editor.SelectedText() != "見出し1" {
		t.Fatalf("inserted %q; selection %q", got, tab.editor.SelectedText())
	}
	view.Key(ui.Cmd, ui.KeyP)
	view.Type("中央揃え")
	click("表：この列を中央揃え")
	if value := tab.editor.Text().Line(3); value != "|:---:|---|---|" {
		t.Fatalf("center alignment: %q", value)
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if tab.editor.Text().String() != inserted {
		t.Fatal("alignment did not undo as one edit")
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if tab.editor.Text().String() != "前𠮷後" {
		t.Fatal("table insertion did not undo as one edit")
	}
	view.Key(ui.Cmd, ui.KeyY)
	view.Key(ui.Cmd, ui.KeyY)
	if value := tab.editor.Text().Line(3); value != "|:---:|---|---|" {
		t.Fatalf("redo: %q", value)
	}
	header, _ := tab.editor.Text().LineRange(2)
	tab.editor.SelectMatch(document.Match{Start: header + 6, End: header + 10})
	view.Key(ui.Cmd, ui.KeyP)
	click("表：この列を終了揃え（横書き：右／縦書き：下）")
	if value := tab.editor.Text().Line(3); value != "|:---:|---:|---|" {
		t.Fatalf("end alignment changed the wrong column: %q", value)
	}
	view.Key(ui.Cmd, ui.KeyP)
	click("表：この列を開始揃え（横書き：左／縦書き：上）")
	if value := tab.editor.Text().Line(3); value != "|:---:|:---|---|" {
		t.Fatalf("start alignment changed the wrong column: %q", value)
	}
}

// Then's palette runs the same formatting as Ctrl+B, Ctrl+I, Ctrl+0…6 and
// Ctrl+/; Ctrl+/ comments lines while Ctrl+Shift+/ only folds comments.
func TestFormatCommandsFromPalette(t *testing.T) {
	a := &application{settings: defaultWritingSettings()}
	tab := a.addTab("本文の行です。", document.File{})
	view := ui.NewTester(a.view, 960, 680)
	run := func(query, label string) {
		t.Helper()
		view.Key(ui.Cmd, ui.KeyP)
		view.Type(query)
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
		view.Frame()
	}
	text := func() string { return tab.editor.Text().String() }

	tab.editor.SelectMatch(document.Match{Start: 0, End: 2})
	run("太字", "太字")
	if text() != "**本文**の行です。" {
		t.Fatalf("palette bold %q", text())
	}
	run("見出し3", "見出し3")
	if text() != "### **本文**の行です。" || a.toast != "見出し3を設定しました" {
		t.Fatalf("palette heading %q, toast %q", text(), a.toast)
	}
	run("見出しを解除", "見出しを解除")
	run("コメントにする", "行をコメントにする／戻す")
	if text() != "// **本文**の行です。" {
		t.Fatalf("palette comment %q", text())
	}
	view.Key(ui.Cmd, ui.KeyP)
	view.Type("圏点")
	if err := view.Click("圏点（傍点）"); err == nil && text() != "// **本文**の行です。" {
		t.Fatalf("圏点 ran without a range: %q", text())
	}
	view.Key(0, ui.KeyEscape)
	view.Frame()

	shown := a.settings.showComments
	view.Key(ui.Cmd|ui.Shift, ui.KeySlash)
	if a.settings.showComments == shown || text() != "// **本文**の行です。" {
		t.Fatalf("Ctrl+Shift+/ showComments %v, text %q", a.settings.showComments, text())
	}
	view.Key(ui.Cmd, ui.KeySlash)
	view.Frame()
	if a.settings.showComments == shown || text() != "**本文**の行です。" {
		t.Fatalf("Ctrl+/ showComments %v, text %q", a.settings.showComments, text())
	}
	run("コメントを表示", "コメントを表示する")
	if a.settings.showComments != shown {
		t.Fatal("palette did not show comments again")
	}

	// A refused shortcut reaches the toast.
	tab.editor.SelectMatch(document.Match{Start: 0, End: 0})
	view.Key(ui.Cmd, ui.KeyI)
	view.Frame()
	if a.toast != "圏点を付ける単一行の範囲を選択してください" {
		t.Fatalf("toast %q", a.toast)
	}
}
