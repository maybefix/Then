package main

import (
	"image/png"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func librarySearchFixture(t *testing.T) (library, coast string) {
	t.Helper()
	coast, _, _ = searchComparisonProject(t)
	library = filepath.Dir(coast)
	for path, text := range map[string]string{
		".then/library.json":        `{"schemaVersion":1,"id":"library-qa","name":"試料ライブラリ","projectOrder":["山の試料作品","海辺の試料作品","森の試料作品"]}`,
		"港の案内.txt":                  "# 港の案内\nHarbor の入口。\n",
		"メモ/散歩.md":                  "# 散歩\nHarbor を歩く。\n",
		"メモ/誤配置/.then/project.json": `{"schemaVersion":1}`,
		"メモ/誤配置/対象外.md":             "Harbor は検索しない。\n",
		"海辺の試料作品/上限.txt":            strings.Repeat("LimitProbe\n", 82),
		"山の試料作品/.then/project.json": `{"schemaVersion":1}`,
		"山の試料作品/山道.txt":             "# 山道\nHarbor が見える。\n",
		"森の試料作品/.then/project.json": `{"schemaVersion":1,"materialsFolder":"素材"}`,
		"森の試料作品/海辺の記録.md":           "# 森\nHarbor harbor を見渡す。\n",
		"森の試料作品/素材/取材.txt":          "# 森の資料\nHarbor の資料。\n",
		"森の試料作品/上限.txt":             strings.Repeat("LimitProbe\n", 81),
	} {
		file := filepath.Join(library, path)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return library, coast
}

func librarySearchSnapshot(t *testing.T, library string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(library, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestLibrarySearchComparison(t *testing.T) {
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
			library, coast := librarySearchFixture(t)
			before := librarySearchSnapshot(t, library)
			coastDraft := filepath.Join(coast, "海辺の記録.md")
			forest := filepath.Join(library, "森の試料作品")
			forestDraft := filepath.Join(forest, "海辺の記録.md")
			rootDraft := filepath.Join(library, "港の案内.txt")
			body, file, err := document.Read(coastDraft)
			if err != nil {
				t.Fatal(err)
			}
			updates := make(chan func(), 4)
			folder := coast
			app := &application{settings: defaultWritingSettings(), theme: mode.theme,
				postFileResult: func(apply func()) { updates <- apply },
				showOpenDialog: func(mygo.OpenDialogOptions) ([]string, error) { return []string{folder}, nil }}
			app.settings.family, app.settings.horizontal, app.settings.typewriter = "MS Mincho", mode.horizontal, false
			original := app.addTab(body, file)
			view := ui.NewTester(app.view, float32(mode.width), float32(mode.height))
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
				if bounds, ok := view.Find(label); ok {
					return bounds
				}
				t.Fatalf("missing %q", label)
				return ui.Rect{}
			}
			settle := func() {
				t.Helper()
				for app.busy || app.projectSearch.running {
					select {
					case apply := <-updates:
						apply()
						view.Frame()
					case <-time.After(3 * time.Second):
						t.Fatal("no background update")
					}
				}
			}
			query := func(text, summary string) {
				t.Helper()
				click("検索語")
				view.Key(ui.Cmd, ui.KeyA)
				view.Type(text)
				settle()
				find(summary)
			}
			assertDisabled := func(name string, disabled bool) {
				t.Helper()
				for _, item := range view.AccessAll() {
					if item.Name == name && item.Role == ui.RoleButton && item.Disabled == disabled {
						return
					}
				}
				t.Fatalf("expected %q disabled=%v", name, disabled)
			}
			launchPanel(t, view, outlinePanelTitle)
			click("フォルダーを開く")
			settle()
			launchPanel(t, view, searchPanelTitle)
			find("作品内のファイル")
			panel := find("検索パネル")
			query("Harbor", "現在の本文 · 3件")
			click("作品")
			settle()
			find("この作品 · 8件・5ファイル")
			click("ライブラリ")
			settle()
			find("ライブラリ全体 · 14件・10ファイル")
			wantFiles := []string{
				"海辺の試料作品/00-序章.txt", "海辺の試料作品/10-本文/02-岬.md",
				"海辺の試料作品/10-本文/01-前半/海辺の記録.md", "海辺の試料作品/海辺の記録.md",
				"海辺の試料作品/資料/取材.txt", "港の案内.txt", "メモ/散歩.md", "山の試料作品/山道.txt",
				"森の試料作品/海辺の記録.md", "森の試料作品/素材/取材.txt",
			}
			wantCounts := []int{1, 2, 1, 3, 1, 1, 1, 1, 2, 1}
			for i, group := range app.projectSearch.outcome.groups {
				if i >= len(wantFiles) || group.entry.Path != filepath.Join(library, wantFiles[i]) || group.count != wantCounts[i] {
					t.Fatalf("unexpected result group %d: %q (%d)", i, group.entry.Path, group.count)
				}
			}
			if len(app.projectSearch.outcome.groups) != len(wantFiles) {
				t.Fatal("missing result groups")
			}
			find("海辺の試料作品 › 00-序章.txt")
			if dir := os.Getenv("THEN_LIBRARY_SEARCH_SCREENSHOTS"); dir != "" {
				view.MoveTo(ui.Point{X: 0, Y: 0})
				capture, err := os.Create(filepath.Join(dir, "go-library-search-"+mode.name+"-results.png"))
				if err != nil {
					t.Fatal(err)
				}
				encodeErr := png.Encode(capture, view.Image())
				if closeErr := capture.Close(); encodeErr != nil || closeErr != nil {
					t.Fatalf("capture: %v, close: %v", encodeErr, closeErr)
				}
			}
			click("大文字と小文字を区別")
			settle()
			find("ライブラリ全体 · 9件・9ファイル")
			click("コメントを含む")
			settle()
			find("ライブラリ全体 · 12件・10ファイル")
			click("正規表現を使用")
			query("(Har)(bor)", "ライブラリ全体 · 12件・10ファイル")
			query("[", "ライブラリ全体")
			if app.projectSearch.outcome.err == nil || len(app.projectSearch.outcome.groups) != 0 {
				t.Fatal("invalid pattern did not clear the results and report an error")
			}
			query("NoLibraryHit", "ライブラリ全体 · 0件・0ファイル")
			find("プロジェクト内に一致がありません")
			query("LimitProbe", "ライブラリ全体 · 163件・2ファイル")
			outcome := app.projectSearch.outcome
			if outcome.shown != 160 || len(outcome.groups) != 2 || len(outcome.targets) != 0 ||
				len(outcome.groups[0].matches) != 80 || len(outcome.groups[1].matches) != 80 {
				t.Fatalf("wrong per-work limit: %d shown in %d groups", outcome.shown, len(outcome.groups))
			}
			find("先頭160件を表示しています")
			click("置換を表示")
			assertDisabled("ライブラリ全体は置換できません", true)
			click("置換を隠す")
			click("正規表現を使用")
			click("コメントを含む")
			click("大文字と小文字を区別")
			view.Key(ui.Cmd, ui.KeyF)
			find("ファイル内検索・置換")
			if !view.Focused("検索語") {
				t.Fatal("Ctrl+F did not focus the document search")
			}
			view.Key(0, ui.KeyEscape)
			if app.projectSearch.scope != searchLibrary {
				t.Fatal("Ctrl+F changed the floating search scope")
			}

			jump := func(path, label, wantText string, wantTabs int) {
				t.Helper()
				x, y := panel.X+panel.W/2, panel.Y+panel.H-40
				view.Scroll(ui.Point{X: x, Y: y}, 0, -2000)
				for range 18 {
					for _, item := range view.AccessAll() {
						bounds := item.Bounds
						center := bounds.Y + bounds.H/2
						if item.Role != ui.RoleButton || item.Name != label || !strings.HasPrefix(item.Description, path+" ") ||
							center < panel.Y+178 || center > panel.Y+panel.H-12 {
							continue
						}
						view.ClickAt(ui.Point{X: bounds.X + bounds.W/2, Y: center})
						settle()
						selection := app.active.editor.Selection()
						text, _ := app.active.editor.TextForRange(selection.Range)
						if app.active.file.Path != path || text != wantText || len(app.tabs) != wantTabs || !view.Focused(mode.body) {
							t.Fatalf("jump to %q: active=%q selection=%q tabs=%d, focused=%t", path, app.active.file.Path, text, len(app.tabs), view.Focused(mode.body))
						}
						return
					}
					view.Scroll(ui.Point{X: x, Y: y}, 0, 82)
				}
				t.Fatalf("could not reach %q in %s", label, path)
			}
			query("Harbor", "ライブラリ全体 · 14件・10ファイル")
			original.editor.Focus()
			view.Frame()
			view.Key(ui.Cmd, ui.KeyEnd)
			edit := strings.Repeat("港の記録。\n", 60) + "未保存LibraryMark"
			view.Type(edit)
			settle()
			move := ui.KeyUp
			if mode.horizontal {
				move = ui.KeyLeft
			}
			view.Key(ui.Shift, move)
			original.editor.SetScrollUnit(.57)
			view.Frame()
			selection, scroll := original.editor.Selection(), original.editor.ScrollUnit()
			if selection.Range.Start == selection.Range.End || scroll == 0 || original.editor.Text().String() != body+edit {
				t.Fatal("the source tab was not edited, selected and scrolled before the jump")
			}
			jump(forestDraft, "2行 1列", "Harbor", 2)
			forestTab := app.active
			if app.project.Path != forest || app.projectSearch.outcome.groups[0].entry.Path != forestDraft {
				t.Fatal("cross-work jump did not switch the tree and put the destination first")
			}
			find("森の試料作品")
			query("未保存LibraryMark", "ライブラリ全体 · 1件・1ファイル")
			if app.projectSearch.outcome.groups[0].entry.Path != coastDraft {
				t.Fatal("search did not reflect the unsaved draft in the inactive work")
			}
			view.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
			settle()
			if app.active != original || original.editor.Text().String() != body+edit || original.editor.Selection() != selection ||
				original.editor.ScrollUnit() != scroll || !view.Focused(mode.body) {
				t.Fatal("returning to the source tab changed its text, selection, scroll or focus")
			}
			view.Key(ui.Cmd, ui.KeyZ)
			settle()
			if original.editor.Text().String() != body {
				t.Fatal("Undo history did not survive the cross-work jump")
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			settle()
			if original.editor.Text().String() != body+edit {
				t.Fatal("Redo history did not survive the cross-work jump")
			}
			query("Harbor", "ライブラリ全体 · 14件・10ファイル")
			jump(rootDraft, "2行 1列", "Harbor", 3)
			if app.project.Path != library {
				t.Fatal("root result did not switch the tree to the library root")
			}
			click("直下")
			settle()
			find("ライブラリ直下 · 2件・2ファイル")
			click("ライブラリ")
			settle()
			jump(forestDraft, "2行 8列", "harbor", 3)
			if app.active != forestTab || app.project.Path != forest {
				t.Fatal("cross-work jump did not reuse the existing tab")
			}
			jump(coastDraft, "15行 1列", "Harbor", 3)
			if app.active != original || app.project.Path != coast || !original.editor.Dirty() {
				t.Fatal("jump back did not reuse the original unsaved editor")
			}
			if after := librarySearchSnapshot(t, library); !maps.Equal(before, after) {
				t.Fatal("library search or navigation wrote to the sample library")
			}

			click("文書")
			find("現在の本文 · 3件")
			click("置換を表示")
			click("置換先")
			view.Type("Beacon")
			click("3件を置換")
			if !strings.Contains(original.editor.Text().String(), "Beacon Beacon Beacon") {
				t.Fatal("document replace failed after library search")
			}
			view.Key(ui.Cmd, ui.KeyZ)
			click("作品")
			settle()
			find("この作品 · 8件・5ファイル")
			click("5ファイル・8件を置換")
			find("プロジェクト全体を置換")
			click("キャンセル")
			click("置換を隠す")
			click("ライブラリ")
			settle()
			folder = t.TempDir()
			click("フォルダーを開く")
			settle()
			assertDisabled("ライブラリ", true)
			find("この作品 · 0件・0ファイル")
			if app.projectSearch.scope != searchProject || len(app.tabs) != 3 {
				t.Fatal("opening a standalone work did not leave library search")
			}
		})
	}
}
