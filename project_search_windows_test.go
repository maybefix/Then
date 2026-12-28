package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func searchComparisonProject(t *testing.T) (root, onDisk, longDraft string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "海辺の試料作品")
	const primary = "海辺の記録.md"
	const chapter = "10-本文/02-岬.md"
	const nested = "10-本文/01-前半/" + primary
	const material = "資料/取材.txt"
	const intro = "00-序章.txt"
	const header = "\ufeff---\r\nunknown: [灯台, 7]\r\n---\r\n"
	onDisk = header + strings.ReplaceAll(panelComparisonSample, "\n", "\r\n")
	longDraft = "# 続き\nHarbor へ続く道。\n" + strings.Repeat("遠くの港に灯台が見える。船が岸から離れていく。\n", 75)
	for path, content := range map[string]string{
		primary: onDisk, nested: longDraft,
		intro: "# 序章\nHarbor から出発する。\n", chapter: "# 岬\n🚢 harbor HARBOR\n// Harbor memo\n",
		material: "# 取材\nHarbor の資料。\n", "10-本文/01-前半/灯台.TXT": "# 灯台\n朝が来た。\n",
		"20-空き/.then/hidden.md": "# 対象外\nHarbor\n", ".brew/hidden.txt": "対象外 Harbor",
		"表紙.png":             "Harbor",
		".then/project.json": `{"schemaVersion":1,"materialsFolder":"資料","order":{".":["海辺の記録.md","10-本文"],"10-本文":["02-岬.md","01-前半"]}}`,
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root, onDisk, longDraft
}

func TestProjectSearchComparison(t *testing.T) {
	root, _, longDraft := searchComparisonProject(t)
	const primary = "海辺の記録.md"
	const chapter = "10-本文/02-岬.md"
	const nested = "10-本文/01-前半/" + primary
	const material = "資料/取材.txt"
	const intro = "00-序章.txt"
	for _, mode := range []struct {
		name, theme, body string
		width, height     int
		scale             float32
		horizontal        bool
	}{
		{"standard-vertical", "ライト", "縦書き本文", 960, 680, 1, false},
		{"standard-horizontal", "ライト", "横書き本文", 960, 680, 1, true},
		{"narrow-vertical", "ダーク", "縦書き本文", 540, 520, 1.25, false},
		{"narrow-horizontal", "ダーク", "横書き本文", 540, 520, 1.25, true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			body, file, err := document.Read(filepath.Join(root, primary))
			if err != nil {
				t.Fatal(err)
			}
			updates := make(chan func(), 4)
			app := &application{settings: defaultWritingSettings(), theme: mode.theme,
				postFileResult: func(apply func()) { updates <- apply },
				showOpenDialog: func(mygo.OpenDialogOptions) ([]string, error) { return []string{root}, nil }}
			app.settings.family, app.settings.horizontal, app.settings.typewriter = "MS Mincho", mode.horizontal, false
			// The tree is measured without the checkpoint section (Tauri's showCheckpointSection off),
			// which the checkpoint tests cover.
			app.state.setSettingBool("showCheckpointSection", false)
			original := app.addTab(body, file)
			view := ui.NewTester(app.view, float32(mode.width), float32(mode.height))
			// Compare settled geometry with the reference layout.
			view.SetPreferences(ui.Preferences{ReduceMotion: true})
			view.SetScale(mode.scale)
			view.UseScreenReader()
			click := func(label string) {
				t.Helper()
				if err := view.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			find := func(label string) ui.Rect {
				t.Helper()
				if r, ok := view.Find(label); ok {
					return r
				}
				t.Fatalf("missing %q", label)
				return ui.Rect{}
			}
			applyUpdate := func() {
				t.Helper()
				select {
				case apply := <-updates:
					apply()
					view.Frame()
				case <-time.After(3 * time.Second):
					t.Fatal("no background update")
				}
			}
			settle := func() {
				t.Helper()
				for app.projectSearch.running || app.busy {
					applyUpdate()
				}
			}
			query := func(value string) {
				t.Helper()
				click("検索語")
				view.Key(ui.Cmd, ui.KeyA)
				view.Type(value)
				settle()
			}
			selected := func(tab *manuscriptTab) string {
				text, _ := tab.editor.TextForRange(tab.editor.Selection().Range)
				return text
			}
			result := func(path, label string) (ui.AccessInfo, bool) {
				for _, item := range view.AccessAll() {
					if item.Name == label && item.Role == ui.RoleButton &&
						strings.Contains(item.Description, filepath.Join(root, path)+" "+label) {
						return item, true
					}
				}
				return ui.AccessInfo{}, false
			}
			launchPanel(t, view, outlinePanelTitle)
			click("フォルダーを開く")
			settle()
			launchPanel(t, view, searchPanelTitle)
			panel := find("検索パネル")
			find("作品内のファイル")
			query("Harbor")
			find("現在の本文 · 3件")
			click("作品")
			settle()
			find("この作品 · 8件・5ファイル")
			want := []struct {
				path, excerptMatch string
				line, column       int
			}{
				{intro, "Harbor", 2, 1}, {chapter, "harbor", 2, 4},
				{chapter, "HARBOR", 2, 11}, {nested, "Harbor", 2, 1},
				{primary, "Harbor", 15, 1}, {primary, "harbor", 15, 8},
				{primary, "HARBOR", 15, 15}, {material, "Harbor", 2, 1},
			}
			var i int
			for _, group := range app.projectSearch.outcome.groups {
				for _, match := range group.matches {
					if i >= len(want) {
						t.Fatalf("unexpected result in %s", group.entry.Path)
					}
					line, column := searchLocation(group.text, match)
					item := want[i]
					if group.entry.Path != filepath.Join(root, item.path) ||
						group.text.Slice(match.Start, match.End) != item.excerptMatch ||
						line+1 != item.line || column != item.column {
						t.Fatalf("misordered result %d: %s %d:%d", i, group.entry.Path, line+1, column)
					}
					i++
				}
			}
			if i != len(want) {
				t.Fatalf("rendered %d results, want %d", i, len(want))
			}
			first, ok := result(intro, fmt.Sprintf("%d行 %d列", want[0].line, want[0].column))
			if !ok || first.Bounds.H != 60 || first.Bounds.Y != panel.Y+223 || !strings.Contains(first.Description, "序章") {
				t.Fatalf("first result: %+v", first)
			}
			if dir := os.Getenv("THEN_PROJECT_SEARCH_SCREENSHOTS"); dir != "" {
				view.MoveTo(ui.Point{X: 0, Y: 0})
				f, err := os.Create(filepath.Join(dir, "go-project-search-"+mode.name+"-results.png"))
				if err != nil {
					t.Fatal(err)
				}
				encodeErr := png.Encode(f, view.Image())
				if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
					t.Fatalf("capture: %v, close: %v", encodeErr, closeErr)
				}
			}

			(&fileOpsHarness{t: t, view: view}).reveal(filepath.Join(root, "10-本文"))
			click("10-本文")
			find("この作品 · 8件・5ファイル")
			click("10-本文")
			click("大文字と小文字を区別")
			settle()
			find("この作品 · 4件・4ファイル")
			click("コメントを含む")
			settle()
			find("この作品 · 7件・5ファイル")
			click("正規表現を使用")
			settle()
			query("(Har)(bor)")
			find("この作品 · 7件・5ファイル")
			query("[")
			if app.projectSearch.outcome.err == nil {
				t.Fatal("invalid expression appeared to be valid")
			}
			query("unknown")
			find("この作品 · 0件・0ファイル")
			find("プロジェクト内に一致がありません")
			click("正規表現を使用")
			click("コメントを含む")
			click("大文字と小文字を区別")
			query("Harbor")

			jump := func(path, label, selection string, tabs int) {
				t.Helper()
				scrollX, scrollY := panel.X+panel.W/2, panel.Y+panel.H-40
				view.Scroll(ui.Point{X: scrollX, Y: scrollY}, 0, -1000)
				for attempt := 0; attempt < 8; attempt++ {
					item, ok := result(path, label)
					b := item.Bounds
					y := b.Y + b.H/2
					if ok && y >= panel.Y+178 && y < panel.Y+panel.H-12 {
						view.ClickAt(ui.Point{X: b.X + b.W/2, Y: y})
						settle()
						if app.active.file.Path != filepath.Join(root, path) || len(app.tabs) != tabs ||
							selected(app.active) != selection || !view.Focused(mode.body) {
							t.Fatalf("jump %q: active=%q tabs=%d selection=%q focus=%v", path,
								app.active.file.Path, len(app.tabs), selected(app.active), view.Focused(mode.body))
						}
						return
					}
					view.Scroll(ui.Point{X: scrollX, Y: scrollY}, 0, 82)
				}
				t.Fatalf("could not reach %s in %q", label, path)
			}
			jump(nested, "2行 1列", "Harbor", 2)
			second := app.active
			view.Key(ui.Cmd, ui.KeyEnd)
			view.Type("未保存Harbor")
			settle()
			view.Key(ui.Cmd, ui.KeyHome)
			move := ui.KeyDown
			if mode.horizontal {
				move = ui.KeyRight
			}
			view.Key(ui.Shift, move)
			second.editor.SetScrollUnit(.57)
			view.Frame()
			selection, scroll := second.editor.Selection(), second.editor.ScrollUnit()
			if selected(second) == "" || scroll == 0 {
				t.Fatalf("expected an origin selection and scroll position, got %q and %v", selected(second), scroll)
			}
			jump(primary, "15行 1列", "Harbor", 2)
			view.Key(ui.Ctrl, ui.KeyTab)
			if app.active != second || second.editor.Selection() != selection || second.editor.ScrollUnit() != scroll ||
				!view.Focused(mode.body) {
				t.Fatal("returning from the search jump changed the source editor's selection or scroll")
			}
			view.Key(ui.Cmd, ui.KeyZ)
			if second.editor.Text().String() != longDraft {
				t.Fatal("Undo history was lost on the source tab")
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			if second.editor.Text().String() != longDraft+"未保存Harbor" {
				t.Fatal("Redo history was lost on the source tab")
			}
			view.Key(ui.Ctrl, ui.KeyTab)
			if app.active != original {
				t.Fatal("could not return to the original tab")
			}
			query("未保存Harbor")
			find("この作品 · 1件・1ファイル")
			jump(nested, "78行 1列", "未保存Harbor", 2)
			if app.active != second {
				t.Fatal("result did not reuse the unsaved tab")
			}
			if data, err := os.ReadFile(filepath.Join(root, nested)); err != nil || string(data) != longDraft {
				t.Fatalf("search navigation wrote to the manuscript: %v", err)
			}

			view.Key(ui.Ctrl, ui.KeyTab)
			click("文書")
			query("Harbor")
			find("現在の本文 · 3件")
			click("置換を表示")
			click("置換先")
			view.Type("borHar")
			click("3件を置換")
			if !strings.Contains(original.editor.Text().String(), "borHar borHar borHar") {
				t.Fatal("document replacement did not operate on the active tab")
			}
			view.Key(ui.Cmd, ui.KeyZ)
			if original.editor.Text().String() != body {
				t.Fatal("Undo failed after document replacement")
			}
			view.Key(ui.Cmd, ui.KeyF)
			find("ファイル内検索・置換")
			if !view.Focused("検索語") {
				t.Fatal("Ctrl+F did not focus the quick search input")
			}
			view.Key(0, ui.KeyEscape)
			switchFilePanel(t, view, fileTreeTitle, documentOutlineTitle)
			click("H1 海辺の記録、1行目")
			if original.editor.CaretLine() != 0 || !view.Focused(mode.body) {
				t.Fatal("outline jump did not focus and reveal the first heading")
			}
			switchFilePanel(t, view, documentOutlineTitle, fileTreeTitle)
			// Narrow layouts can push the row below the tree's visible area, so
			// scroll it into view before pressing it.
			tree := &fileOpsHarness{t: t, app: app, view: view, updates: updates, root: root, mode: mode.name}
			target := filepath.Join(root, nested)
			tree.reveal(target)
			b := tree.row(target).Bounds
			view.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
			settle()
			if app.active != second || !view.Focused(mode.body) || len(app.tabs) != 2 {
				t.Fatal("tree navigation no longer selects and focuses the existing tab")
			}
		})
	}
}
