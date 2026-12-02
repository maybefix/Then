package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestManuscriptSearchRoundTrip(t *testing.T) {
	for _, typewriter := range []bool{false, true} {
		t.Run(fmt.Sprintf("typewriter-%t", typewriter), func(t *testing.T) {
			const header = "\ufeff---\r\ntitle: 灯🔦\r\nunknown: [値, true]\r\n---\r\n"
			const query, replacement = "灯🔦", "火🕯️"
			gap := strings.Repeat("波の音が聞こえる。\n", 45)
			first, second := gap+"## ", "\n"+gap+"### "
			body := first + query + second + query + "\n"
			path := filepath.Join(t.TempDir(), "灯台.md")
			toCRLF := func(text string) string { return strings.ReplaceAll(text, "\n", "\r\n") }
			if err := os.WriteFile(path, []byte(header+toCRLF(body)), 0600); err != nil {
				t.Fatal(err)
			}
			opened, file, err := document.Read(path)
			if err != nil {
				t.Fatal(err)
			}
			app := &application{settings: defaultWritingSettings(), theme: "ダーク"}
			app.settings.typewriter = typewriter
			tab := app.addTab(opened, file)
			other := app.addTab("別の原稿、"+query, document.File{})
			app.selectTab(tab)
			view := ui.NewTester(app.view, 480, 520)
			view.SetScale(1.25)
			click := func(label string) {
				t.Helper()
				if err := view.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			count := func(label string) {
				t.Helper()
				if _, ok := view.Find(label); !ok {
					t.Fatalf("missing result position %q", label)
				}
			}
			starts := []int{ui.UTF16Len(first), ui.UTF16Len(first + query + second)}
			matchRange := func(n int) ui.TextInputRange {
				start := starts[n-1]
				return ui.TextInputRange{Start: start, End: start + ui.UTF16Len(query)}
			}
			assertMatch := func(n int) {
				t.Helper()
				count("現在の本文 · 2件")
				selection := tab.editor.Selection()
				if selection.Range != matchRange(n) || !selection.Reversed {
					t.Fatalf("result %d selected %+v", n, selection)
				}
				bounds, _, visible := tab.editor.BoundsForRange(selection.Range)
				if !visible {
					t.Fatalf("result %d is off-screen", n)
				}
				if typewriter {
					label := "縦書き本文"
					if app.settings.horizontal {
						label = "横書き本文"
					}
					area, ok := view.Find(label)
					got, want := bounds.X+bounds.W/2, area.W*.46
					if app.settings.horizontal {
						got, want = bounds.Y+bounds.H/2, area.H*.46
					}
					if !ok || math.Abs(float64(got-want)) > .01 {
						t.Fatalf("result %d is at %.2f DIP, fixed position %.2f DIP", n, got, want)
					}
				}
			}
			if _, _, visible := tab.editor.BoundsForRange(matchRange(1)); visible {
				t.Fatal("first result should begin outside the viewport")
			}
			launchPanel(t, view, outlinePanelTitle)
			switchFilePanel(t, view, fileTreeTitle, documentOutlineTitle)
			launchPanel(t, view, searchPanelTitle)
			count("検索語句を入力")
			beforeQuery, scroll := tab.editor.Selection(), tab.editor.ScrollUnit()
			view.Compose("とう", 2)
			view.Type(query)
			count("現在の本文 · 2件")
			if tab.editor.Selection() != beforeQuery || tab.editor.ScrollUnit() != scroll {
				t.Fatal("typing in the floating search moved the body")
			}
			view.Key(0, ui.KeyF3)
			assertMatch(1)
			view.Key(0, ui.KeyF3)
			assertMatch(2)
			view.Key(ui.Shift, ui.KeyF3)
			assertMatch(1)
			view.Key(ui.Shift, ui.KeyF3)
			assertMatch(2)
			view.Key(0, ui.KeyF3)
			assertMatch(1)
			view.Key(0, ui.KeyF3)
			assertMatch(2)
			view.Key(ui.Ctrl, ui.KeyTab)
			count("現在の本文 · 1件")
			if app.active != other || other.editor.SelectedLength() != 0 {
				t.Fatal("search did not follow the active tab")
			}
			view.Key(ui.Ctrl, ui.KeyTab)
			assertMatch(2)
			click("横書きに切り替え")
			assertMatch(2)
			view.Key(ui.Shift, ui.KeyF3)
			assertMatch(1)
			if tab.editor.Dirty() || tab.editor.Text().String() != body {
				t.Fatal("search changed the manuscript")
			}
			selection := tab.editor.Selection()
			click("置換を表示")
			click("置換先")
			view.Type(replacement)
			click("2件を置換")
			want := first + replacement + second + replacement + "\n"
			if got := tab.editor.Text().String(); got != want || !tab.editor.Dirty() {
				t.Fatal("replace all did not write both matches")
			}
			line := strings.Count(first, "\n") + 1
			if _, ok := view.Find(fmt.Sprintf("H2 %s、%d行目", replacement, line)); !ok {
				t.Fatal("the open outline did not reflect the replaced heading")
			}
			count("現在の本文 · 0件")
			view.Key(ui.Cmd, ui.KeyZ)
			if tab.editor.Text().String() != body || tab.editor.Selection() != selection || tab.editor.Dirty() {
				t.Fatal("one undo did not restore the original text and selection")
			}
			assertMatch(1)
			view.Key(ui.Cmd, ui.KeyZ)
			if tab.editor.Text().String() != body || tab.editor.Selection() != selection || tab.editor.Dirty() {
				t.Fatal("search added an undo entry")
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			if tab.editor.Text().String() != want {
				t.Fatal("redo did not restore the replacements")
			}
			if other.editor.Dirty() || other.editor.Text().String() != "別の原稿、"+query {
				t.Fatal("replacements changed the other tab")
			}
			if _, err := tab.file.Save(path, tab.editor.Text()); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != header+toCRLF(want) {
				t.Fatalf("saved manuscript changed its format or contents: %v", err)
			}
			reopened, file, err := document.Read(path)
			if err != nil || reopened != want {
				t.Fatalf("reloading the replaced manuscript failed: %v", err)
			}
			app.removeTab(tab)
			app.addTab(reopened, file)
			view.Frame()
			count("現在の本文 · 0件")
			count("保存済み")
		})
	}
}

func TestManuscriptSearchSingleReplaceAndNoMatches(t *testing.T) {
	app := &application{settings: defaultWritingSettings()}
	tab := app.addTab("雪👩‍💻雪 雪👩‍💻雪", document.File{})
	view := ui.NewTester(app.view, 720, 520)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	launchPanel(t, view, searchPanelTitle)
	view.Key(0, ui.KeyF3)
	view.Type("不一致")
	view.Key(0, ui.KeyF3)
	if _, ok := view.Find("現在の本文 · 0件"); !ok || tab.editor.Dirty() || tab.editor.SelectedLength() != 0 {
		t.Fatal("an empty or unmatched query affected the document")
	}
	click("検索パネルを閉じる")
	view.Key(ui.Cmd, ui.KeyF)
	view.Type("💻")
	if _, ok := view.Find("1/2"); !ok {
		t.Fatal("partial emoji grapheme did not match")
	}
	view.Key(0, ui.KeyEnter)
	view.Key(ui.Shift, ui.KeyEnter)
	selection := tab.editor.Selection()
	if selection.Range != (ui.TextInputRange{Start: 4, End: 6}) {
		t.Fatalf("emoji range was %+v", selection)
	}
	click("置換を表示")
	click("一件置換")
	if got := tab.editor.Text().String(); got != "雪👩‍雪 雪👩‍💻雪" {
		t.Fatalf("replace with an empty string yielded %q", got)
	}
	if _, ok := view.Find("1/1"); !ok {
		t.Fatal("single replacement did not update the count")
	}
	view.Key(ui.Cmd, ui.KeyZ)
	if tab.editor.Selection() != selection {
		t.Fatal("undo did not restore selection after single replacement")
	}
	view.Key(0, ui.KeyF3)
	if _, ok := view.Find("2/2"); !ok {
		t.Fatal("search did not update after undo")
	}
	view.Key(0, ui.KeyEscape)
	if _, ok := view.Find("検索語"); ok {
		t.Fatal("escape did not close search")
	}
	view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if got := tab.editor.Text().String(); got != "雪👩‍雪 雪👩‍💻雪" {
		t.Fatalf("redo after closing search yielded %q", got)
	}
}
