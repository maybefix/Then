package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func launchPanel(t *testing.T, view *ui.Tester, title string) {
	t.Helper()
	for _, label := range []string{"パネル一覧", title + "を開く"} {
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
}

func switchFilePanel(t *testing.T, view *ui.Tester, from, to string) {
	t.Helper()
	for _, label := range []string{filePanelScopeLabel + "：" + from, to} {
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWritingViewRoundTrip(t *testing.T) {
	for _, mode := range []struct {
		name, theme   string
		width, height int
		scale         float32
	}{
		{"standard-light", "ライト", 960, 680, 1},
		{"reference-dark", "ダーク", 720, 520, 1.25},
		{"narrow-dark", "ダーク", 540, 520, 1.25},
	} {
		t.Run(mode.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "灯台.md")
			const header = "\uFEFF---\r\ntitle: 灯台\r\nunknown: true\r\n---\r\n"
			const original = "灯台。\r\n波音。\r\n"
			if err := os.WriteFile(path, []byte(header+original), 0600); err != nil {
				t.Fatal(err)
			}
			body, file, err := document.Read(path)
			if err != nil {
				t.Fatal(err)
			}
			app := &application{settings: defaultWritingSettings(), theme: mode.theme, fonts: []string{defaultFontLabel}}
			tab := app.addTab(body, file)
			view := ui.NewTester(app.view, float32(mode.width), float32(mode.height))
			view.SetScale(mode.scale)
			if _, ok := view.Find("ファイルメニュー"); !ok {
				t.Fatal("file menu missing")
			}
			if _, ok := view.Find("保存済み"); !ok {
				t.Fatal("saved state missing")
			}
			inset := float32(0)
			if app.palette.floatingCard {
				inset = dockCardGap + app.palette.cardBorderWidth
			}
			headerHeight := 2 * app.documentTabsHeight() // Title and switchable navigation rows.
			stageHeight := float32(mode.height) - app.footerHeight() - headerHeight
			if body, ok := view.Find("縦書き本文"); !ok || body.X != inset || body.Y != headerHeight+inset ||
				body.W != float32(mode.width)-2*inset || body.H != stageHeight-10-2*inset {
				t.Fatalf("vertical writing area: %+v, found=%v", body, ok)
			}
			if gutter, ok := view.Find("本文スクロール"); !ok ||
				gutter.Y != float32(mode.height-10)-app.footerHeight()-inset || gutter.H != 10 {
				t.Fatalf("vertical writing scrollbar: %+v, found=%v", gutter, ok)
			}
			view.Key(0, ui.KeyDown)
			view.Compose("にほ", 2)
			view.Compose("", 0)
			if got := tab.editor.Text().String(); got != body {
				t.Fatalf("cancel yielded %q", got)
			}
			view.Compose("にほん", 3)
			view.Type("日本")
			if got := tab.editor.Text().String(); got != "灯日本台。\n波音。\n" {
				t.Fatalf("vertical commit yielded %q", got)
			}
			view.Key(0, ui.KeyDown)
			view.Key(ui.Shift, ui.KeyUp)
			before := tab.editor.Selection()
			if _, ok := view.Find("1 / 10文字"); !ok {
				t.Fatal("selected character count missing")
			}
			if err := view.Click("横書きに切り替え"); err != nil {
				t.Fatal(err)
			}
			if body, ok := view.Find("横書き本文"); !ok || !app.settings.horizontal ||
				body.W != float32(mode.width-10)-2*inset || body.H != stageHeight-2*inset {
				t.Fatalf("horizontal writing area: %+v, found=%v", body, ok)
			}
			if got := tab.editor.Selection(); got != before {
				t.Fatalf("switch changed selection: %+v, want %+v", got, before)
			}
			if err := view.RightClick("横書き本文"); err != nil {
				t.Fatal(err)
			}
			if err := view.Click("元に戻す"); err != nil {
				t.Fatal(err)
			}
			if got := tab.editor.Text().String(); got != body {
				t.Fatalf("context menu undo across switch yielded %q", got)
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			if got := tab.editor.Text().String(); got != "灯日本台。\n波音。\n" {
				t.Fatalf("keyboard redo yielded %q", got)
			}
			view.Key(ui.Cmd, ui.KeyZ)
			view.Key(0, ui.KeyRight)
			view.Compose("あさ", 2)
			view.Type("朝")
			if got := tab.editor.Text().String(); got != "灯台朝。\n波音。\n" {
				t.Fatalf("horizontal commit yielded %q", got)
			}
			if _, ok := view.Find("未保存"); !ok {
				t.Fatal("dirty state missing after edit")
			}
			selection := tab.editor.Selection()
			view.Key(ui.Cmd, ui.KeyN)
			view.Type("別の原稿")
			other := app.active
			if other == tab || other.editor.Text().String() != "別の原稿" {
				t.Fatal("new tab did not take focus")
			}
			view.Key(ui.Ctrl, ui.KeyTab)
			if app.active != tab || tab.editor.Selection() != selection {
				t.Fatal("returning to the original tab did not restore its selection")
			}
			saved, err := tab.file.Save(path, tab.editor.Text())
			if err != nil {
				t.Fatal(err)
			}
			tab.file = saved
			tab.editor.MarkSaved()
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, []byte(header+"灯台朝。\r\n波音。\r\n")) {
				t.Fatalf("saved bytes: %q, %v", got, err)
			}
			reopened, _, err := document.Read(path)
			if err != nil || reopened != tab.editor.Text().String() {
				t.Fatalf("reopened %q, %v", reopened, err)
			}
			view.Frame()
			if _, ok := view.Find("保存済み"); !ok {
				t.Fatal("saved state did not return")
			}
			for _, label := range []string{"設定", "執筆サポート"} {
				if err := view.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			app.scrollState("settings:body:執筆サポート").ScrollTo(0, 180)
			view.Frame()
			if err := view.Click("行番号を表示"); err != nil || !app.settings.numbers {
				t.Fatalf("line number setting did not apply: %v", err)
			}
			if err := view.Click("閉じる"); err != nil {
				t.Fatal(err)
			}
			if err := view.Click("ファイルメニュー"); err != nil {
				t.Fatal(err)
			}
			if _, ok := view.Find("保存"); !ok {
				t.Fatal("manual save action missing from the file menu")
			}
			if err := view.Click("新規ファイル"); err != nil || len(app.tabs) != 3 {
				t.Fatalf("new tab from menu was not opened: %v", err)
			}
		})
	}
}
