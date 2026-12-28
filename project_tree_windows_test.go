package main

import (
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

func TestManuscriptIndexesIgnoreIMEPreedit(t *testing.T) {
	h := startSessionWork(t, portalModes[0], newSessionFixture(t))
	tab := h.app.active
	before := tab.editor.Text()
	key := projectSearchPath(tab.file.Path)
	tree := h.app.treeFileInfo()[key]
	var search manuscriptSearch
	search.query = "Harbor"
	search.update(tab, document.SearchOptions{}, 100)
	for _, preedit := range []string{"にほん", "日本"} {
		h.view.Compose(preedit, len([]rune(preedit)))
		if tab.editor.Text() == before {
			t.Fatal("editor did not receive preedit")
		}
		h.app.treeFileInfo()
		h.app.outline.update(tab.editor.CommittedText())
		search.update(tab, document.SearchOptions{}, 100)
		if tab.tree.snapshot != before || h.app.outline.snapshot != before || search.snapshot != before {
			t.Fatal("an auxiliary view indexed uncommitted text")
		}
	}
	tab.editor.ReplaceText(nil, "日本")
	if after := h.app.treeFileInfo()[key]; tab.tree.snapshot != tab.editor.Text() ||
		tab.tree.snapshot == before || after.visible == tree.visible {
		t.Fatalf("tree did not index the committed edit: before %d, after %d", tree.visible, after.visible)
	}
}

func TestProjectTreeComparison(t *testing.T) {
	root := filepath.Join(t.TempDir(), "海辺の試料作品")
	const primary = "海辺の記録.md"
	const chapter = "10-本文/02-岬.md"
	const firstHalf = "10-本文/01-前半"
	const nested = firstHalf + "/" + primary
	const lighthouse = firstHalf + "/灯台.TXT"
	const header = "\uFEFF---\r\nunknown: [灯台, 7]\r\n---\r\n"
	onDisk := header + strings.ReplaceAll(panelComparisonSample, "\n", "\r\n")
	longDraft := "# 続き\n" + strings.Repeat("遠くの港に灯台が見える。船が岸から離れていく。\n", 75)
	config := `{"schemaVersion":1,"order":{".":["海辺の記録.md","10-本文"],"10-本文":["02-岬.md","01-前半"]}}`
	for path, contents := range map[string]string{
		primary: onDisk, "00-序章.txt": "# 序章\n灯台が見える。\n",
		chapter: "# 岬\n波が静まった。\n", nested: longDraft, lighthouse: "# 灯台\n朝が来た。\n",
		"20-空き/.then/hidden.md": "# 対象外\n", ".brew/hidden.txt": "対象外",
		"表紙.png": "", ".then/project.json": config,
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}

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
			updates := make(chan func(), 1)
			picker := make(chan mygo.OpenDialogOptions, 1)
			app := &application{settings: defaultWritingSettings(), theme: mode.theme,
				postFileResult: func(apply func()) { updates <- apply },
				showOpenDialog: func(options mygo.OpenDialogOptions) ([]string, error) {
					picker <- options
					return []string{root}, nil
				}}
			app.settings.family, app.settings.horizontal, app.settings.typewriter = "MS Mincho", mode.horizontal, false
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
				r, ok := view.Find(label)
				if !ok {
					t.Fatalf("missing %q", label)
				}
				return r
			}
			row := func(path string) (ui.AccessInfo, bool) {
				for _, item := range view.AccessAll() {
					if item.Role == ui.RoleTreeItem && item.Description == filepath.Join(root, path) {
						return item, true
					}
				}
				return ui.AccessInfo{}, false
			}
			requireRow := func(path string) ui.AccessInfo {
				t.Helper()
				item, ok := row(path)
				if !ok {
					t.Fatalf("missing row %q", path)
				}
				return item
			}
			capture := func(state string) {
				t.Helper()
				dir := os.Getenv("THEN_PROJECT_TREE_SCREENSHOTS")
				if dir == "" {
					return
				}
				view.MoveTo(ui.Point{X: 0, Y: 0})
				f, err := os.Create(filepath.Join(dir, "go-tree-"+mode.name+"-"+state+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, view.Image())
				if closeErr := f.Close(); err != nil || closeErr != nil {
					t.Fatalf("capture: %v, close: %v", err, closeErr)
				}
			}
			applyFileResult := func(path string) {
				t.Helper()
				for app.busy {
					select {
					case apply := <-updates:
						apply()
						view.Frame()
					case <-time.After(2 * time.Second):
						t.Fatalf("no file-open result for %q", path)
					}
				}
			}
			open := func(path string, tabs int) {
				t.Helper()
				(&fileOpsHarness{t: t, view: view}).reveal(filepath.Join(root, path))
				r := requireRow(path).Bounds
				view.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
				applyFileResult(path)
				if app.active.file.Path != filepath.Join(root, path) || len(app.tabs) != tabs ||
					!view.Focused(mode.body) || !requireRow(path).Selected {
					t.Fatalf("opening %q: active=%q tabs=%d focus=%v selected=%v",
						path, app.active.file.Path, len(app.tabs), view.Focused(mode.body), requireRow(path).Selected)
				}
			}

			click("ファイルメニュー")
			find("フォルダーを開く")
			view.Key(0, ui.KeyEscape)
			launchPanel(t, view, outlinePanelTitle)
			find("フォルダーを開く")
			find("フォルダー未選択")
			click("フォルダーを開く")
			applyFileResult(root)
			options := <-picker
			if !options.Directory || options.DefaultPath != root || app.project == nil || app.project.Path != root {
				t.Fatalf("folder chooser did not open the requested project: %+v, %+v", options, app.project)
			}

			paths := []string{primary, "10-本文", chapter, firstHalf, nested, lighthouse, "20-空き", "00-序章.txt"}
			// Check the original row geometry with the new inline outlines folded.
			for _, path := range []string{primary, chapter, nested, lighthouse, "00-序章.txt"} {
				app.toggleFileOutline(projectSearchPath(filepath.Join(root, path)))
			}
			view.Frame()
			titles := []string{primary, "10-本文", "02-岬.md", "01-前半", primary, "灯台", "20-空き", "00-序章"}
			yOffsets := []float32{122, 162, 198, 238, 274, 310, 350, 386}
			levels := []int{2, 2, 3, 3, 4, 4, 2, 2}
			panel := find(outlinePanelTitle + "パネル")
			treeBox := find("作品内のファイル")
			for i, path := range paths {
				item := requireRow(path)
				wantY := panel.Y + yOffsets[i]
				// MyGo 1.0 clips AccessInfo.Bounds to the ScrollView viewport.
				wantH := min(float32(36), max(0, treeBox.Y+treeBox.H-wantY))
				if item.Name != titles[i] || item.Level != levels[i] || item.Bounds.H != wantH ||
					item.Bounds.Y != wantY || item.Selected != (path == primary) {
					t.Fatalf("row %q at %+v (panel %+v, tree %+v), want title %q, level %d, Y %v, H %v",
						path, item, panel, treeBox, titles[i], levels[i], wantY, wantH)
				}
			}
			if _, ok := row("表紙.png"); ok || requireRow("20-空き").Expandable {
				t.Fatal("non-manuscripts or hidden metadata appeared in the tree")
			}
			capture("files")

			click("10-本文")
			if _, visible := row(nested); visible || requireRow("10-本文").Expanded {
				t.Fatal("collapsing the parent left its descendants visible")
			}
			click("10-本文")
			click("01-前半")
			if _, visible := row(nested); visible || requireRow(firstHalf).Expanded {
				t.Fatal("collapsing the second level left its manuscripts visible")
			}
			click("01-前半")
			open(nested, 2)
			second := app.active
			if second.editor.Text().String() != longDraft || requireRow(primary).Selected {
				t.Fatal("opening the nested manuscript did not move the active marker to its path")
			}
			open(primary, 2)
			if app.active != original {
				t.Fatal("returning from the nested manuscript did not reuse the original editor")
			}
			switchFilePanel(t, view, fileTreeTitle, documentOutlineTitle)
			find("H1 海辺の記録、1行目")
			find("42字")
			capture("outline")
			switchFilePanel(t, view, documentOutlineTitle, fileTreeTitle)
			launchPanel(t, view, searchPanelTitle)
			find("検索パネル")
			find(outlinePanelTitle + "パネル")
			capture("search")

			open(nested, 2)
			view.Key(ui.Cmd, ui.KeyEnd)
			view.Type("追")
			view.Key(ui.Cmd, ui.KeyHome)
			move := ui.KeyDown
			if mode.horizontal {
				move = ui.KeyRight
			}
			view.Key(ui.Shift, move)
			second.editor.SetScrollUnit(.57)
			view.Frame()
			selection, scroll := second.editor.Selection(), second.editor.ScrollUnit()
			if selection.Range.Start == selection.Range.End || scroll == 0 {
				t.Fatalf("test requires a selection and scroll, got %+v and %v", selection, scroll)
			}
			open(primary, 2)
			view.Key(ui.Ctrl, ui.KeyTab)
			if app.active != second || !requireRow(nested).Selected || requireRow(primary).Selected ||
				!view.Focused(mode.body) || second.editor.Selection() != selection || second.editor.ScrollUnit() != scroll {
				t.Fatal("switching back via the tab shortcut did not preserve the editor or tree selection")
			}
			open(primary, 2)
			open(nested, 2)
			if second.editor.Selection() != selection || second.editor.ScrollUnit() != scroll {
				t.Fatal("reselecting the tab via the tree changed the editor selection or scroll")
			}
			view.Key(ui.Cmd, ui.KeyZ)
			if got := second.editor.Text().String(); got != longDraft {
				t.Fatal("Undo did not restore the original text after tab switches")
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			if got := second.editor.Text().String(); got != longDraft+"追" {
				t.Fatal("Redo did not restore the edit after tab switches")
			}
			if data, err := os.ReadFile(filepath.Join(root, primary)); err != nil || string(data) != onDisk {
				t.Fatalf("file navigation changed the original manuscript: %v", err)
			}
			if data, err := os.ReadFile(filepath.Join(root, ".then", "project.json")); err != nil || string(data) != config {
				t.Fatalf("file navigation changed the project configuration: %v", err)
			}
		})
	}
}
