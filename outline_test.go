package main

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestManuscriptOutlineNavigationAndEditing(t *testing.T) {
	for _, typewriter := range []bool{false, true} {
		t.Run(fmt.Sprintf("typewriter-%t", typewriter), func(t *testing.T) {
			gap := strings.Repeat("波の音を聞く。\n", 45)
			prefix := "港🚢\n# 章\n" + gap
			middle := "## 同名 ###\n````go\n# 除外\n````\n" + gap
			body := prefix + middle + "## 同名\n"
			first := fmt.Sprintf("H2 同名、%d行目", strings.Count(prefix, "\n")+1)
			secondLine := strings.Count(prefix+middle, "\n") + 1
			second := fmt.Sprintf("H2 同名、%d行目", secondLine)
			renamed := fmt.Sprintf("H2 同名の改稿、%d行目", secondLine)
			added := fmt.Sprintf("H3 追記、%d行目", secondLine+1)
			app := &application{settings: defaultWritingSettings(), theme: "ダーク"}
			app.settings.typewriter = typewriter
			tab := app.addTab(body, document.File{Path: "灯台.md"})
			empty := app.addTab("別の本文\n~~~\n# 除外\n~~~\n", document.File{})
			other := app.addTab("### 別の原稿\n", document.File{})
			app.selectTab(tab)
			view := ui.NewTester(app.view, 480, 520)
			view.SetScale(1.25)
			click := func(label string) {
				t.Helper()
				if err := view.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			shows := func(label string, want bool) ui.Rect {
				t.Helper()
				r, ok := view.Find(label)
				if ok != want {
					t.Fatalf("found %q = %t, want %t", label, ok, want)
				}
				return r
			}
			toggle := func() { view.Key(ui.Cmd|ui.Shift, ui.KeyO) }
			point := func(text string) ui.TextInputRange {
				start := ui.UTF16Len(text)
				return ui.TextInputRange{Start: start, End: start}
			}
			assertCaret := func(want ui.TextInputRange) {
				t.Helper()
				if got := tab.editor.Selection(); got != (ui.TextInputSelection{Range: want}) {
					t.Fatalf("selection = %+v, want caret %+v", got, want)
				}
				label := "縦書き本文"
				if app.settings.horizontal {
					label = "横書き本文"
				}
				if !view.Focused(label) {
					t.Fatalf("%s did not regain focus", label)
				}
				area := shows(label, true)
				// The first cell gives the writing coordinates on all platforms.
				bounds, _, visible := tab.editor.BoundsForRange(ui.TextInputRange{Start: want.Start, End: want.Start + 1})
				if !visible {
					t.Fatal("caret is outside the writing area")
				}
				if typewriter {
					got, target := bounds.X+bounds.W/2, area.W*.46
					if app.settings.horizontal {
						got, target = bounds.Y+bounds.H/2, area.H*.46
					}
					if math.Abs(float64(got-target)) > .01 {
						t.Fatalf("caret at %.2f DIP, fixed position %.2f DIP", got, target)
					}
				}
			}

			view.Key(ui.Shift, ui.KeyDown)
			original := tab.editor.Text()
			selection := tab.editor.Selection()
			if _, _, visible := tab.editor.BoundsForRange(point(prefix)); visible {
				t.Fatal("first duplicate must start outside the vertical viewport")
			}
			launchPanel(t, view, outlinePanelTitle)
			switchFilePanel(t, view, fileTreeTitle, documentOutlineTitle)
			shows("保存済み", true)
			shows("H1 章、2行目", true)
			shows(second, true)
			shows(fmt.Sprintf("H1 除外、%d行目", strings.Count(prefix, "\n")+3), false)
			if tab.editor.Selection() != selection || tab.editor.Text() != original {
				t.Fatal("opening the outline changed the selection or text")
			}
			click(first)
			assertCaret(point(prefix))
			view.Key(ui.Cmd, ui.KeyZ)
			assertCaret(point(prefix))
			if tab.editor.Text() != original || tab.editor.Dirty() {
				t.Fatal("opening or jumping changed the saved document or added an undo entry")
			}

			click("横書きに切り替え")
			assertCaret(point(prefix))
			if _, _, visible := tab.editor.BoundsForRange(point(prefix + middle)); visible {
				t.Fatal("second duplicate must start outside the horizontal viewport")
			}
			toggle()
			shows(first, false)
			toggle()
			if !view.Focused(first) {
				t.Fatal("opening with the shortcut did not focus the current heading")
			}
			view.Key(0, ui.KeyDown)
			if !view.Focused(second) {
				t.Fatal("Down did not move focus to the second duplicate")
			}
			view.Key(0, ui.KeyEnter)
			assertCaret(point(prefix + middle))
			view.Key(0, ui.KeyEnd)
			view.Type("の改稿")
			shows(renamed, true)
			shows(second, false)
			shows("未保存", true)
			click(first)
			shows("未保存", true)
			view.Key(ui.Cmd, ui.KeyZ)
			shows(second, true)
			shows(renamed, false)
			shows("保存済み", true)
			if tab.editor.Text().String() != body {
				t.Fatal("one undo after a jump did not restore the original manuscript")
			}
			click(first)
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			shows(renamed, true)

			view.Key(ui.Cmd, ui.KeyEnd)
			view.Type("### 追記")
			shows(added, true)
			click(added)
			for range 3 {
				view.Key(ui.Shift, ui.KeyRight)
			}
			view.Key(0, ui.KeyDelete)
			shows(added, false)
			view.Key(ui.Cmd, ui.KeyZ)
			shows(added, true)
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			shows(added, false)

			view.Key(ui.Ctrl, ui.KeyTab)
			if app.active != empty || !view.Focused("横書き本文") {
				t.Fatal("switching to a tab without headings did not focus its body")
			}
			shows("見出しがありません", true)
			shows(renamed, false)
			view.Key(ui.Ctrl, ui.KeyTab)
			if app.active != other {
				t.Fatal("did not switch to the other manuscript")
			}
			shows("H3 別の原稿、1行目", true)
			shows("見出しがありません", false)
			view.Key(ui.Ctrl, ui.KeyTab)
			shows(renamed, true)
			toggle()
			toggle()
			view.Key(0, ui.KeyEscape)
			shows("現在の原稿の見出し", false)
			if !view.Focused("横書き本文") {
				t.Fatal("Escape did not restore body focus")
			}
		})
	}
}

func TestManuscriptOutlineScrollAndSearchFocus(t *testing.T) {
	var text strings.Builder
	for i := range 35 {
		fmt.Fprintf(&text, "# 見出し%d\n", i+1)
	}
	app := &application{settings: defaultWritingSettings()}
	tab := app.addTab(text.String(), document.File{})
	view := ui.NewTester(app.view, 480, 420)
	const last = "H1 見出し35、35行目"
	view.Key(ui.Cmd|ui.Shift, ui.KeyO)
	view.Key(0, ui.KeyEnd)
	area, found := view.Find("現在の原稿の見出し")
	item, visible := view.Find(last)
	if !found || !visible || !view.Focused(last) || item.Y < area.Y || item.Y+item.H > area.Y+area.H {
		t.Fatalf("End left the last heading outside the outline: item %+v, panel %+v", item, area)
	}
	view.Key(0, ui.KeyEnter)
	if tab.editor.CaretLine() != 34 || !view.Focused("縦書き本文") {
		t.Fatal("the last outline entry did not move focus and the caret to the body")
	}
	view.Key(ui.Cmd, ui.KeyF)
	view.Type("見出し12")
	if tab.editor.CaretLine() != 34 {
		t.Fatal("typing a quick find query moved the body caret")
	}
	view.Key(0, ui.KeyEnter)
	if _, ok := view.Find("1/1"); !ok || tab.editor.CaretLine() != 11 || !view.Focused("検索語") {
		t.Fatal("search did not work with the outline open")
	}
	view.Key(0, ui.KeyEscape)
	if _, ok := view.Find("現在の原稿の見出し"); !ok || !view.Focused("縦書き本文") {
		t.Fatal("closing search also closed the outline or did not return body focus")
	}
}

func TestOutlineRenameUpdatesHeadingComposition(t *testing.T) {
	const opening, marker, title, renamed = "# 序章\n", "## ", "窓辺", "窓辺の章"
	for _, mode := range []string{"縦書き", "横書き"} {
		t.Run(mode, func(t *testing.T) {
			app := &application{settings: defaultWritingSettings()}
			app.settings.typewriter = false
			tab := app.addTab(opening+marker+title+" ###\n本文", document.File{})
			view := ui.NewTester(app.view, 860, 520)
			click := func(label string) {
				t.Helper()
				if err := view.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			inlineKey := ui.KeyDown
			if mode == "横書き" {
				click("横書きに切り替え")
				inlineKey = ui.KeyRight
			}
			launchPanel(t, view, outlinePanelTitle)
			switchFilePanel(t, view, fileTreeTitle, documentOutlineTitle)
			launchPanel(t, view, searchPanelTitle)
			outlineLabel := func(name string) string { return "H2 " + name + "、2行目" }
			lineStart, titleStart := ui.UTF16Len(opening), ui.UTF16Len(opening+marker)
			assertDisplay := func(name string, active bool) float32 {
				t.Helper()
				r := ui.TextInputRange{Start: titleStart, End: titleStart + ui.UTF16Len(name)}
				bounds, actual, visible := tab.editor.BoundsForRange(r)
				wantStart := lineStart
				if active {
					wantStart = titleStart
				}
				source, _ := tab.editor.TextForRange(r)
				if _, found := view.Find(outlineLabel(name)); !found || !visible ||
					actual.Start != wantStart || actual.End != r.End || source != name {
					t.Fatalf("heading %q: outline=%v body=%q, actual=%+v, visible=%v", name, found, source, actual, visible)
				}
				if mode == "横書き" {
					return bounds.W
				}
				return bounds.H
			}

			originalWidth := assertDisplay(title, false)
			click(outlineLabel(title))
			if tab.editor.Selection().Caret() != lineStart || !view.Focused(mode+"本文") {
				t.Fatal("outline did not move to the first source character")
			}
			assertDisplay(title, true)
			for range ui.UTF16Len(marker + title) {
				view.Key(0, inlineKey)
			}
			view.Type("の章")
			assertDisplay(renamed, true)
			click("H1 序章、1行目")
			renamedWidth := assertDisplay(renamed, false)
			if renamedWidth <= originalWidth {
				t.Fatal("renaming did not extend the composed heading")
			}

			view.Key(ui.Cmd, ui.KeyZ)
			assertDisplay(title, true)
			click("H1 序章、1行目")
			if assertDisplay(title, false) != originalWidth {
				t.Fatal("Undo did not restore the composed heading")
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			assertDisplay(renamed, true)
			click("H1 序章、1行目")
			if assertDisplay(renamed, false) != renamedWidth {
				t.Fatal("Redo did not restore the composed heading")
			}
		})
	}
}
