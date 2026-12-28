package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

const fileOpsProjectJSON = `{"schemaVersion":1,"order":{".":["海辺の記録.md","10-本文"],"10-本文":["02-岬.md","01-前半"]},"materialsFolder":"資料","qaUnknown":{"keep":true}}`

const fileOpsDraft = "\uFEFF---\r\nunknown: [灯台, 7]\r\n---\r\n# 海辺の記録\r\nHarbor の朝。\r\n"

func writeFileOpsFixture(t *testing.T, library string) string {
	t.Helper()
	root := filepath.Join(library, "海辺の試料作品")
	for path, body := range map[string]string{
		".then/library.json":                  `{"schemaVersion":1,"id":"library-qa","name":"試料ライブラリ","projectOrder":["海辺の試料作品"]}`,
		"海辺の試料作品/.then/project.json":          fileOpsProjectJSON,
		"海辺の試料作品/海辺の記録.md":                    fileOpsDraft,
		"海辺の試料作品/10-本文/02-岬.md":               "# 岬\nHarbor の灯。\n",
		"海辺の試料作品/10-本文/03-港.md":               "# 港\n",
		"海辺の試料作品/10-本文/01-前半/01-出航.txt":       "出航\n",
		"海辺の試料作品/00-序章.TXT":                   "序章\n",
		"海辺の試料作品/資料/メモ.md":                    "メモ\n",
		"海辺の試料作品/20-空き/.then-placeholder.bin": "",
	} {
		path = filepath.Join(library, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func projectOrder(t *testing.T, root string) (map[string][]string, map[string]any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".then", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(config["order"])
	var order map[string][]string
	_ = json.Unmarshal(raw, &order)
	return order, config
}

type fileOpsHarness struct {
	t       *testing.T
	app     *application
	view    *ui.Tester
	updates chan func()
	root    string
	mode    string
}

func newFileOpsHarness(t *testing.T, mode struct {
	name, theme   string
	width, height int
	scale         float32
	horizontal    bool
}) *fileOpsHarness {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	library := filepath.Join(t.TempDir(), "試料ライブラリ")
	root := writeFileOpsFixture(t, library)
	state := t.TempDir()
	updates := make(chan func(), 4)
	app := &application{settings: defaultWritingSettings(), theme: mode.theme, statePath: filepath.Join(state, "app-state.json"),
		postFileResult: func(apply func()) { updates <- apply },
		showOpenDialog: func(mygo.OpenDialogOptions) ([]string, error) { return nil, nil }}
	app.settings.family, app.settings.horizontal, app.settings.typewriter = "MS Mincho", mode.horizontal, false
	// The tree is measured without the checkpoint section (Tauri's showCheckpointSection off),
	// which the checkpoint tests cover.
	app.state.setSettingBool("showCheckpointSection", false)
	body, file, err := document.Read(filepath.Join(root, "海辺の記録.md"))
	if err != nil {
		t.Fatal(err)
	}
	app.addTab(body, file)
	project, err := document.ReadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	app.setProject(project)
	view := ui.NewTester(app.view, float32(mode.width), float32(mode.height))
	view.SetScale(mode.scale)
	view.UseScreenReader()
	app.openPanel(&app.panels.outline)
	view.Frame()
	return &fileOpsHarness{t: t, app: app, view: view, updates: updates, root: root, mode: mode.name}
}

func (h *fileOpsHarness) row(path string) ui.AccessInfo {
	h.t.Helper()
	for _, item := range h.view.AccessAll() {
		if item.Role == ui.RoleTreeItem && item.Description == path {
			return item
		}
	}
	h.t.Fatalf("missing row %q", path)
	return ui.AccessInfo{}
}

func (h *fileOpsHarness) hasRow(path string) bool {
	for _, item := range h.view.AccessAll() {
		if item.Role == ui.RoleTreeItem && item.Description == path {
			return true
		}
	}
	return false
}

func (h *fileOpsHarness) menu(path, item string) {
	h.t.Helper()
	h.reveal(path)
	r := h.row(path).Bounds
	h.view.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	if err := h.view.ChooseMenuItem(item); err != nil {
		h.t.Fatalf("%s %s: %v (menu %v)", path, item, err, h.view.Menu())
	}
	h.view.Frame()
}

func (h *fileOpsHarness) click(label string) {
	h.t.Helper()
	if err := h.view.Click(label); err != nil {
		h.t.Fatalf("click %q: %v", label, err)
	}
	h.view.Frame()
}

func (h *fileOpsHarness) fill(label, value string) {
	h.t.Helper()
	for _, item := range h.view.AccessAll() {
		if item.Name == label && item.Role == ui.RoleTextField {
			h.view.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
			break
		}
	}
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Type(value)
	h.view.Frame()
}

func (h *fileOpsHarness) settle() {
	for {
		select {
		case apply := <-h.updates:
			apply()
			h.view.Frame()
		default:
			return
		}
	}
}

func (h *fileOpsHarness) finishFileAction() {
	h.t.Helper()
	for h.app.busy {
		select {
		case apply := <-h.updates:
			apply()
			h.view.Frame()
		case <-time.After(5 * time.Second):
			h.t.Fatal("no file action result")
		}
	}
}

func (h *fileOpsHarness) open(path string) {
	h.t.Helper()
	h.reveal(path)
	r := h.row(path).Bounds
	h.view.ClickAt(ui.Point{X: r.X + r.W/3, Y: r.Y + r.H/2})
	h.finishFileAction()
	h.view.Frame()
}

// reveal scrolls the tree until path's row is fully shown.
func (h *fileOpsHarness) reveal(path string) {
	h.t.Helper()
	tree, ok := h.view.AccessNamed("作品内のファイル")
	if !ok {
		h.t.Fatal("no tree")
	}
	last := ui.Rect{Y: -1}
	for i := 0; i < 20; i++ {
		r := h.row(path).Bounds
		if r == last {
			return // the tree cannot scroll further
		}
		last = r
		tree, _ = h.view.AccessNamed("作品内のファイル")
		box := tree.Bounds
		if os.Getenv("THEN_FILEOPS_DEBUG") != "" {
			h.t.Logf("reveal %v in %v", r, box)
		}
		switch {
		case r.Y+r.H > box.Y+box.H-48:
			h.view.Scroll(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 0, 36)
		case r.Y < box.Y+48:
			h.view.Scroll(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 0, -36)
		default:
			return
		}
		h.view.Frame()
	}
	h.t.Fatalf("cannot reveal %q", path)
}

func (h *fileOpsHarness) drag(from, to string, part float32) {
	h.t.Helper()
	h.reveal(to)
	h.reveal(from)
	a, b := h.row(from).Bounds, h.row(to).Bounds
	tree, _ := h.view.AccessNamed("作品内のファイル")
	box := tree.Bounds
	top, bottom := min(a.Y, b.Y), max(a.Y+a.H, b.Y+b.H)
	if bottom-top <= box.H-48 {
		// Keep the pointer away from the scroll edges throughout the drag.
		shift := (top + bottom - 2*box.Y - box.H) / 2
		h.view.Scroll(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 0, shift)
		h.view.Frame()
		a, b = h.row(from).Bounds, h.row(to).Bounds
	}
	if os.Getenv("THEN_FILEOPS_DEBUG") != "" {
		h.t.Logf("drag %v -> %v (window %v)", a, b, h.view.Image().Bounds())
	}
	x0, y0 := a.X+a.W/3, a.Y+a.H/2
	x1, y1 := b.X+b.W/3, b.Y+b.H*part
	h.view.Press(ui.Point{X: x0, Y: y0}, 0)
	for i := 1; i <= 8; i++ {
		h.view.MoveTo(ui.Point{X: x0 + (x1-x0)*float32(i)/8, Y: y0 + (y1-y0)*float32(i)/8})
		h.view.Frame()
	}
	// If drag auto-scroll shifted the tree in a narrow viewport, aim at the target's live bounds.
	if live := h.row(to).Bounds; live.H > 0 {
		x1, y1 = live.X+live.W/3, live.Y+live.H*part
		h.view.MoveTo(ui.Point{X: x1, Y: y1})
		h.view.Frame()
	}
	h.view.Release(ui.Point{X: x1, Y: y1})
	h.view.Frame()
	h.view.Frame()
}

func (h *fileOpsHarness) capture(state string) {
	h.t.Helper()
	dir := os.Getenv("THEN_FILEOPS_SCREENSHOTS")
	if dir == "" {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	f, err := os.Create(filepath.Join(dir, "go-fileops-"+h.mode+"-"+state+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, h.view.Image()); err != nil {
		h.t.Fatal(err)
	}
}

func (h *fileOpsHarness) toast(want string) {
	h.t.Helper()
	if h.app.toast != want {
		h.t.Fatalf("toast %q, want %q (status %q)", h.app.toast, want, h.app.status)
	}
	h.app.toast = ""
	h.view.Frame()
}

var fileOpsModes = []struct {
	name, theme   string
	width, height int
	scale         float32
	horizontal    bool
}{
	{"standard-vertical", "ライト", 960, 680, 1, false},
	{"standard-horizontal", "ライト", 960, 680, 1, true},
	{"narrow-vertical", "ダーク", 540, 520, 1.25, false},
	{"narrow-horizontal", "ダーク", 540, 520, 1.25, true},
}

func TestFileTreeOperations(t *testing.T) {
	for _, mode := range fileOpsModes {
		t.Run(mode.name, func(t *testing.T) {
			h := newFileOpsHarness(t, mode)
			root, view, app := h.root, h.view, h.app
			body := filepath.Join(root, "10-本文")
			draft := filepath.Join(root, "海辺の記録.md")
			h.capture("tree")

			// Create: context menu, defaults, -2, empty and invalid names.
			r := h.row(body).Bounds
			view.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			if got := view.Menu(); !reflect.DeepEqual(got, []string{"開く", "連続編集で開く", "-", "ファイルを追加", "フォルダーを追加", "-", "名前を変更", "-", "削除"}) {
				t.Fatalf("folder menu %v", got)
			}
			view.CloseMenu()
			r = h.row(filepath.Join(body, "02-岬.md")).Bounds
			view.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			if got := view.Menu(); !reflect.DeepEqual(got, []string{"開く", "パネルで開く", "隣のペインで開く", "-", "名前を変更", "-", "削除"}) {
				t.Fatalf("file menu %v", got)
			}
			view.CloseMenu()
			h.menu(body, "ファイルを追加")
			if !view.HasText(createFileTitle) || app.fileDialog.value != "新規ノート" || app.fileDialog.extension != "txt" {
				t.Fatalf("create dialog %+v", app.fileDialog)
			}
			h.capture("create-file-dialog")
			h.click("作成")
			h.toast("「新規ノート.txt」を作成しました")
			if app.active.name() != "新規ノート.txt" || app.active.editor.Text().String() != "# 新規ノート\n" {
				t.Fatalf("new tab %q", app.active.name())
			}
			h.menu(body, "ファイルを追加")
			h.click("作成")
			h.toast("「新規ノート-2.txt」を作成しました")
			h.menu(body, "ファイルを追加")
			h.fill("テキストファイル名", "  ")
			h.click("作成")
			if !view.HasText("テキストファイル名を入力してください") || !app.fileDialog.open {
				t.Fatalf("empty name accepted %+v toast=%q", app.fileDialog, app.toast)
			}
			h.capture("create-file-empty")
			h.fill("テキストファイル名", "章/一")
			h.click("作成")
			h.toast("ファイルを作成できませんでした")
			if !strings.Contains(app.status, "章/一") {
				t.Fatalf("status %q", app.status)
			}
			// Launcher's フォルダを追加 and a duplicate.
			h.click("パネル一覧")
			h.click("フォルダーを追加")
			if !view.HasText(createFolderTitle) || app.fileDialog.value != "新規フォルダー" {
				t.Fatalf("folder dialog %+v", app.fileDialog)
			}
			h.click("作成")
			h.toast("「新規フォルダー」を作成しました")
			h.click("パネル一覧")
			h.click("フォルダーを追加")
			h.click("作成")
			h.toast("フォルダーを作成できませんでした")
			if !strings.Contains(app.status, filepath.Join(root, "新規フォルダー")) {
				t.Fatalf("status %q", app.status)
			}
			order, config := projectOrder(t, root)
			if !reflect.DeepEqual(order["10-本文"], []string{"02-岬.md", "01-前半"}) || config["qaUnknown"] == nil {
				t.Fatalf("create changed project.json: %v", config)
			}

			// Rename an open tab with unsaved text: saved first, the tab follows.
			cape := filepath.Join(body, "02-岬.md")
			h.open(cape)
			view.Type("追記した。")
			view.Frame()
			if !app.active.editor.Dirty() {
				t.Fatal("edit not dirty")
			}
			edited := app.active.editor.Text().String()
			h.menu(cape, "名前を変更")
			if app.fileDialog.value != "02-岬.md" || !view.HasText("テキストファイル名") {
				t.Fatalf("rename dialog %+v", app.fileDialog)
			}
			h.capture("rename-dialog")
			h.fill("テキストファイル名", "04-灯台")
			h.click("変更")
			h.toast("「02-岬.md」の名前を変更しました")
			renamed := filepath.Join(body, "04-灯台.md")
			if data, _ := os.ReadFile(renamed); string(data) != edited {
				t.Fatalf("renamed file %q", data)
			}
			if app.active.file.Path != renamed || app.active.editor.Dirty() || app.active.name() != "04-灯台.md" {
				t.Fatalf("tab %q dirty=%v", app.active.file.Path, app.active.editor.Dirty())
			}
			order, config = projectOrder(t, root)
			if !reflect.DeepEqual(order["10-本文"], []string{"04-灯台.md", "01-前半"}) || config["qaUnknown"] == nil || config["materialsFolder"] != "資料" {
				t.Fatalf("project.json %v", config)
			}
			h.capture("renamed")
			// Collision: the text stays, saved, the tab stays.
			view.Type("二度目。")
			view.Frame()
			second := app.active.editor.Text().String()
			h.menu(renamed, "名前を変更")
			h.fill("テキストファイル名", "03-港")
			h.click("変更")
			h.toast("名前を変更できませんでした")
			if app.active.file.Path != renamed || app.active.editor.Text().String() != second {
				t.Fatal("tab changed by a failed rename")
			}
			// Write failure: the file is held open by another reader.
			held, err := os.Open(renamed)
			if err != nil {
				t.Fatal(err)
			}
			h.menu(renamed, "名前を変更")
			h.fill("テキストファイル名", "05-波止場")
			h.click("変更")
			held.Close()
			h.toast("名前を変更できませんでした")
			if _, err := os.Stat(renamed); err != nil || app.active.file.Path != renamed {
				t.Fatal("failed rename moved the file")
			}
			h.capture("rename-failed")
			// Folder rename keeps tabs inside.
			h.menu(body, "名前を変更")
			if app.fileDialog.value != "10-本文" || !view.HasText("フォルダー名") {
				t.Fatalf("folder rename %+v", app.fileDialog)
			}
			h.fill("フォルダー名", "10-本編")
			h.click("変更")
			h.toast("「10-本文」の名前を変更しました")
			body = filepath.Join(root, "10-本編")
			renamed = filepath.Join(body, "04-灯台.md")
			if app.active.file.Path != renamed {
				t.Fatalf("tab not retargeted: %q", app.active.file.Path)
			}
			order, _ = projectOrder(t, root)
			if !reflect.DeepEqual(order["."], []string{"海辺の記録.md", "10-本編"}) || order["10-本編"] == nil || order["10-本文"] != nil {
				t.Fatalf("order %v", order)
			}

			// Drag: into an empty folder (unsaved text saved), reorder, before/after across folders, into itself.
			port := filepath.Join(body, "03-港.md")
			h.open(port)
			view.Type("移動前の追記。")
			view.Frame()
			portText := app.active.editor.Text().String()
			empty := filepath.Join(root, "20-空き")
			h.drag(port, empty, .5)
			h.toast("「03-港.md」を移動しました")
			moved := filepath.Join(empty, "03-港.md")
			if data, _ := os.ReadFile(moved); string(data) != portText || app.active.file.Path != moved || app.active.editor.Dirty() {
				t.Fatalf("moved %q tab %q", data, app.active.file.Path)
			}
			order, _ = projectOrder(t, root)
			if !reflect.DeepEqual(order["20-空き"], []string{"03-港.md"}) || !reflect.DeepEqual(order["10-本編"], []string{"04-灯台.md", "01-前半", "新規ノート-2.txt", "新規ノート.txt"}) {
				t.Fatalf("order %v", order)
			}
			h.capture("moved-into")
			toggle := func(path string) {
				h.reveal(path)
				r := h.row(path).Bounds
				view.ClickAt(ui.Point{X: r.X + r.W/3, Y: r.Y + r.H/2})
				view.Frame()
			}
			toggle(body) // keeps the narrow panel's rows in view
			h.reveal(draft)
			h.click("海辺の記録.mdの見出しを折りたたむ")
			// Let the disclosure finish before measuring the drag endpoints.
			view.Advance(150 * time.Millisecond)
			view.Frame()
			h.drag(filepath.Join(root, "00-序章.TXT"), draft, .15)
			h.toast("並び順を保存しました")
			order, _ = projectOrder(t, root)
			if order["."][0] != "00-序章.TXT" || order["."][1] != "海辺の記録.md" {
				t.Fatalf("reorder %v", order["."])
			}
			h.drag(moved, draft, .85)
			h.toast("「03-港.md」を移動しました")
			order, _ = projectOrder(t, root)
			if !reflect.DeepEqual(order["."][:3], []string{"00-序章.TXT", "海辺の記録.md", "03-港.md"}) {
				t.Fatalf("cross-folder %v", order["."])
			}
			before := order
			toggle(body)
			h.drag(body, filepath.Join(body, "01-前半"), .5)
			if app.toast != "" {
				t.Fatalf("self move toast %q", app.toast)
			}
			if order, _ = projectOrder(t, root); !reflect.DeepEqual(order, before) {
				t.Fatal("self move changed the order")
			}

			// Delete: confirm text, cancel, unsaved tab, app trash.
			h.open(renamed)
			view.Type("未保存の追記。")
			view.Frame()
			h.menu(renamed, "削除")
			if !view.HasText("「04-灯台.md」を削除しますか？") ||
				!view.HasText("ファイルをThenのTrashへ移動します。 チェックポイントには影響しません。 未保存のタブ 1 件は閉じられ、未保存内容は破棄されます。") {
				t.Fatalf("delete dialog %+v", app.fileDialog)
			}
			h.capture("delete-confirm")
			h.click("キャンセル")
			if _, err := os.Stat(renamed); err != nil || app.active.file.Path != renamed {
				t.Fatal("cancel deleted")
			}
			h.menu(renamed, "削除")
			h.click("削除")
			h.toast("「04-灯台.md」をThenのTrashへ移動しました")
			h.finishFileAction() // the deleted tab was active: the work's first manuscript opens
			view.Frame()
			if _, err := os.Stat(renamed); !os.IsNotExist(err) {
				t.Fatal("not deleted")
			}
			for _, tab := range app.tabs {
				if tab.file.Path == renamed {
					t.Fatal("deleted tab kept")
				}
			}
			trash := document.TrashFolderFor(filepath.Dir(app.statePath), root)
			entries, _ := os.ReadDir(trash)
			if len(entries) != 1 || !strings.HasSuffix(entries[0].Name(), "-04-灯台.md") {
				t.Fatalf("trash %v", entries)
			}
			order, _ = projectOrder(t, root)
			if !reflect.DeepEqual(order["10-本編"], []string{"01-前半", "新規ノート-2.txt", "新規ノート.txt"}) {
				t.Fatalf("delete order %v", order)
			}
			h.capture("deleted")
			h.menu(body, "削除")
			if !view.HasText("配下のテキストファイル 3 件、その他ファイル 0 件、フォルダー 1 件をThenのTrashへ移動します。 チェックポイントには影響しません。") {
				t.Fatalf("folder delete %+v", app.fileDialog)
			}
			h.click("キャンセル")

			// The manuscript kept its BOM, front matter and CRLF through all this.
			if data, _ := os.ReadFile(draft); string(data) != fileOpsDraft {
				t.Fatalf("draft changed %q", data)
			}
		})
	}
}

func TestStaleImportPrompt(t *testing.T) {
	mode := fileOpsModes[0]
	h := newFileOpsHarness(t, mode)
	library := filepath.Dir(h.root)
	staging := filepath.Join(library, ".then", "importing", "import-1764000000000")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(staging, "単独.md"), []byte("途中のコピー\n"), 0o644)
	project, err := document.ReadProject(h.root)
	if err != nil {
		t.Fatal(err)
	}
	// Restored at startup: no question, as in Tauri.
	h.app.enterProject(project, "", true)
	h.view.Frame()
	if h.app.fileDialog.open {
		t.Fatal("asked at startup")
	}
	h.app.enterProject(project, "", false)
	h.view.Frame()
	if !h.view.HasText(staleImportTitle) || !h.view.HasText("完了しなかった取り込みのコピーが1件残っています。削除しますか？") ||
		!h.view.HasText("取り込み元のフォルダーには影響しません。") {
		t.Fatalf("stale dialog %+v", h.app.fileDialog)
	}
	h.capture("stale-import")
	h.click("キャンセル")
	if _, err := os.Stat(staging); err != nil {
		t.Fatal("cancel removed the copy")
	}
	h.app.enterProject(project, "", false)
	h.view.Frame()
	h.click("削除")
	if _, err := os.Stat(filepath.Join(library, ".then", "importing")); !os.IsNotExist(err) {
		t.Fatal("importing kept")
	}
	trash := document.TrashFolderFor(filepath.Dir(h.app.statePath), library)
	if entries, _ := os.ReadDir(trash); len(entries) != 1 {
		t.Fatalf("trash %v", entries)
	}
	h.app.enterProject(project, "", false)
	h.view.Frame()
	if h.app.fileDialog.open {
		t.Fatal("asked again with nothing left")
	}
}
