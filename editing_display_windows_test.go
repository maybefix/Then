package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestEditingDisplayPalette(t *testing.T) {
	a := &application{settings: defaultWritingSettings(), fonts: []string{defaultFontLabel}}
	a.settings.msChars = 32
	a.settings.msLines = 16
	a.settings.paper.TwoColumns = true
	const text = "波の音。\n遠くに灯台が見える。"
	tab := a.addTab(text, document.File{})
	v := ui.NewTester(a.view, 1100, 820)
	search := func(q string) {
		v.Key(ui.Cmd, ui.KeyP)
		v.Frame()
		v.Type(q)
		v.Frame()
	}
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
		v.Frame()
	}
	for i, d := range editingDisplays {
		search("本文表示")
		if i == 1 {
			saveSettingsPNG(t, v, "palette.png")
		}
		click("本文表示：" + d.name)
		if a.tablePalette.open || tab.settings.display() != d || tab.editor.Text().String() != text {
			t.Fatalf("switch %s: %+v", d.name, tab.settings)
		}
		b := &application{settings: defaultWritingSettings(), state: a.state}
		b.loadWritingSettings()
		if b.settings.display() != d || b.settings.msChars != 32 || b.settings.msLines != 16 || !b.settings.paper.TwoColumns {
			t.Fatalf("restore %s: %+v", d.name, b.settings)
		}
	}
	// Legacy alias "編集表示" still finds the display commands and settings.
	search("編集表示")
	if !v.HasText("本文表示：連続表示") {
		t.Fatal("legacy alias 編集表示 did not match 本文表示 commands")
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	search("原稿用紙")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if !tab.settings.manuscript || tab.settings.paged {
		t.Fatal("manuscript shortcut")
	}
	search("本文表示の設定")
	v.Key(0, ui.KeyEnter)
	v.Frame()
	if !a.settingsOpen || a.settingsTab != editingDisplayTab {
		t.Fatal("settings shortcut")
	}
	saveSettingsPNG(t, v, "manuscript.png")
	click("原稿用紙（ページ）")
	if _, ok := v.Find("ページ送り"); !ok || !tab.settings.paged || !tab.settings.manuscript {
		t.Fatal("paged manuscript controls")
	}
	click("用紙編集")
	if _, ok := v.Find("用紙サイズ"); !ok || !tab.settings.paperMode || tab.settings.manuscript {
		t.Fatal("paper controls")
	}
	saveSettingsPNG(t, v, "paper.png")
}
