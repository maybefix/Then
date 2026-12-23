package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// portalFixture is the sample used against Tauri in .tmp/portal/probe-portal.mjs.
type portalFixture struct {
	base, library, outside, plain, parent, other, deleted, inLibrary, inFile string
}

const portalDraft = "\ufeff---\r\nunknown: [灯台, 7]\r\n---\r\n# 単独\r\nHarbor の外。\r\n"

func writePortalTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func newPortalFixture(t *testing.T) portalFixture {
	base := t.TempDir()
	if os.Getenv("THEN_PORTAL_SCREENSHOTS") != "" {
		// The comparison images show paths as long as the Tauri probe's .tmpportal-trial-*.
		dir, err := os.MkdirTemp(".tmp", "portal-trial-")
		if err != nil {
			t.Fatal(err)
		}
		if base, err = filepath.Abs(dir); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(base) })
	}
	f := portalFixture{base: base, library: filepath.Join(base, "試料ライブラリ"),
		outside: filepath.Join(base, "外の作品", "単独の試料作品"), plain: filepath.Join(base, "外の作品", "ただのフォルダー"),
		parent: filepath.Join(base, "作成先"), other: filepath.Join(base, "別の試料ライブラリ"),
		deleted: filepath.Join(base, "外の作品", "消えた作品")}
	f.inLibrary = filepath.Join(f.library, "海辺の試料作品")
	f.inFile = filepath.Join(f.inLibrary, "海辺の記録.md")
	writePortalTree(t, f.library, map[string]string{
		".then/library.json":         `{"schemaVersion":1,"id":"library-qa","name":"試料ライブラリ","projectOrder":["山の試料作品","海辺の試料作品"]}`,
		"港の案内.txt":                   "# 港の案内\nHarbor の入口。\n",
		"山の試料作品/.then/project.json":  `{"schemaVersion":1}`,
		"山の試料作品/山道.txt":              "# 山道\nHarbor が見える。\n",
		"海辺の試料作品/.then/project.json": `{"schemaVersion":1}`,
		"海辺の試料作品/海辺の記録.md":           "# 海辺の記録\nHarbor の朝。\n",
	})
	writePortalTree(t, f.outside, map[string]string{
		".then/project.json": `{"schemaVersion":1,"order":{".":["単独.md","章"]}}`,
		"単独.md":              portalDraft, "章/二.md": "# 二\nHarbor へ。\n", "資料/メモ.txt": "メモ\n", "表紙.png": "PNG",
	})
	writePortalTree(t, f.plain, map[string]string{"a.txt": "a\n"})
	writePortalTree(t, f.other, map[string]string{".then/library.json": `{"schemaVersion":1,"id":"other-qa","name":"別の試料ライブラリ"}`})
	if err := os.MkdirAll(f.parent, 0o700); err != nil {
		t.Fatal(err)
	}
	return f
}

func portalHashes(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if entry.IsDir() {
			out[rel+`\`] = [32]byte{}
			return nil
		}
		data, err := os.ReadFile(path)
		out[rel] = sha256.Sum256(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type portalMode struct {
	name, theme, body string
	width, height     int
	scale             float32
	horizontal        bool
}

var portalModes = []portalMode{
	{"standard-vertical", "ライト", "縦書き本文", 960, 680, 1, false},
	{"standard-horizontal", "ライト", "横書き本文", 960, 680, 1, true},
	{"narrow-vertical", "ダーク", "縦書き本文", 540, 520, 1.25, false},
	{"narrow-horizontal", "ダーク", "横書き本文", 540, 520, 1.25, true},
}

type portalHarness struct {
	t       *testing.T
	app     *application
	view    *ui.Tester
	updates chan func()
	picks   []string
	mode    portalMode
	fx      portalFixture
}

var portalNow = time.Date(2026, 11, 28, 18, 0, 0, 0, time.Local)

// newPortalHarness starts the application as main does, with the given state.
func newPortalHarness(t *testing.T, mode portalMode, fx portalFixture, state appState) *portalHarness {
	h := &portalHarness{t: t, mode: mode, fx: fx, updates: make(chan func(), 16)}
	statePath := filepath.Join(fx.base, "state", "app-state.json")
	data, _ := json.Marshal(state)
	writePortalTree(t, filepath.Dir(statePath), map[string]string{"app-state.json": string(data)})
	loaded, err := loadAppState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	h.app = &application{settings: defaultWritingSettings(), theme: mode.theme, statePath: statePath, state: loaded,
		libraryGate: true, clock: func() time.Time { return portalNow },
		defaultLibraryParent: func() string { return fx.parent },
		postFileResult:       func(apply func()) { h.updates <- apply },
		showOpenDialog: func(o mygo.OpenDialogOptions) ([]string, error) {
			if len(h.picks) == 0 {
				return nil, nil
			}
			pick := h.picks[0]
			h.picks = h.picks[1:]
			return []string{pick}, nil
		}}
	h.app.settings.family, h.app.settings.horizontal, h.app.settings.typewriter = "MS Mincho", mode.horizontal, false
	h.app.addTab("", document.File{})
	h.app.startPortal()
	h.view = ui.NewTester(h.app.view, float32(mode.width), float32(mode.height))
	// Functional checks read final bounds with the tester clock stopped.
	h.view.SetPreferences(ui.Preferences{ReduceMotion: true})
	h.view.SetScale(mode.scale)
	h.view.UseScreenReader()
	return h
}

func (h *portalHarness) click(label string) {
	h.t.Helper()
	if err := h.view.Click(label); err != nil {
		h.t.Fatalf("click %q: %v\n%q", label, err, h.view.Texts())
	}
	h.settle()
}

// clickRole clicks the element with the role and name, not a text showing the same words.
func (h *portalHarness) clickRole(role ui.AccessRole, name string) {
	h.t.Helper()
	item, ok := h.view.AccessByRole(role, name)
	if !ok || item.Bounds.W == 0 {
		h.t.Fatalf("missing %v %q", role, name)
	}
	h.view.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
	h.settle()
}

func (h *portalHarness) settle() {
	h.t.Helper()
	for h.app.busy && !h.app.replacement.confirming || h.app.projectSearch.running {
		select {
		case apply := <-h.updates:
			apply()
			h.view.Frame()
		case <-time.After(5 * time.Second):
			h.t.Fatal("no background update")
		}
	}
	h.view.Frame()
}

func (h *portalHarness) find(label string) ui.Rect {
	h.t.Helper()
	if bounds, ok := h.view.Find(label); ok {
		return bounds
	}
	for _, item := range h.view.AccessAll() {
		if item.Name == label {
			return item.Bounds
		}
	}
	h.t.Fatalf("missing %q in %q", label, h.view.Texts())
	return ui.Rect{}
}

// box is the bounds of the control or text named label, preferring a control.
func (h *portalHarness) box(label string) ui.Rect {
	h.t.Helper()
	var text *ui.AccessInfo
	for _, item := range h.view.AccessAll() {
		if item.Name != label || item.Bounds.W == 0 {
			continue
		}
		if item.Role != ui.RoleText {
			return item.Bounds
		}
		if text == nil {
			text = &item
		}
	}
	if text != nil {
		return text.Bounds
	}
	return h.find(label)
}

func (h *portalHarness) missing(label string) {
	h.t.Helper()
	if _, ok := h.view.Find(label); ok {
		h.t.Fatalf("unexpected %q", label)
	}
}

func (h *portalHarness) capture(state string) {
	h.t.Helper()
	dir := os.Getenv("THEN_PORTAL_SCREENSHOTS")
	if dir == "" {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	f, err := os.Create(filepath.Join(dir, "go-portal-"+h.mode.name+"-"+state+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	encodeErr := png.Encode(f, h.view.Image())
	if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
		h.t.Fatalf("capture: %v, close: %v", encodeErr, closeErr)
	}
}

func (h *portalHarness) logBounds(state string, labels ...string) {
	h.t.Helper()
	var parts []string
	for _, label := range labels {
		r := h.box(label)
		parts = append(parts, label+" "+formatRect(r))
	}
	h.t.Logf("%s %s: %s", h.mode.name, state, strings.Join(parts, " | "))
}

func formatRect(r ui.Rect) string {
	var parts []string
	for _, v := range []float32{r.X, r.Y, r.W, r.H} {
		parts = append(parts, strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0"))
	}
	return strings.Join(parts, ",")
}

func (fx portalFixture) records() (inside, outside, root workspaceRecord) {
	inside = workspaceRecord{fx.inLibrary, "海辺の試料作品", portalNow.Add(-3 * time.Minute).UnixMilli(), &recordLibrary{"試料ライブラリ", "project"}}
	outside = workspaceRecord{fx.outside, "単独の試料作品", portalNow.Add(-2 * time.Hour).UnixMilli(), nil}
	root = workspaceRecord{fx.library, "試料ライブラリ", portalNow.Add(-26 * time.Hour).UnixMilli(), &recordLibrary{"試料ライブラリ", "root"}}
	return
}

func readState(t *testing.T, app *application) appState {
	t.Helper()
	state, err := loadAppState(app.statePath)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// TestStartupPortalComparison follows the Tauri probe's scenarios in the four
// display conditions.
func TestStartupPortalComparison(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			t.Run("portal", func(t *testing.T) { portalHistory(t, mode) })
			t.Run("setup", func(t *testing.T) { portalSetup(t, mode) })
			t.Run("import", func(t *testing.T) { portalImportKnown(t, mode, false) })
			t.Run("deleted", func(t *testing.T) { portalDeleted(t, mode) })
			if mode.name == "standard-vertical" {
				t.Run("skip-inside", func(t *testing.T) { portalSkipInside(t, mode) })
				t.Run("import-duplicate", func(t *testing.T) { portalImportKnown(t, mode, true) })
				t.Run("setup-create", func(t *testing.T) { portalSetupCreate(t, mode) })
				t.Run("import-locked", func(t *testing.T) { portalImportLocked(t, mode) })
				t.Run("import-write-failure", func(t *testing.T) { portalImportWriteFailure(t, mode) })
				t.Run("open-folder", func(t *testing.T) { portalOpenFolder(t, mode) })
				t.Run("setup-existing", func(t *testing.T) { portalSetupExisting(t, mode) })
			}
		})
	}
}

func portalHistory(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	inside, outside, root := fx.records()
	h := newPortalHarness(t, mode, fx, appState{LastWorkspacePath: fx.inLibrary, LastFilePath: fx.inFile,
		RecentWorkspaces: []workspaceRecord{inside, outside, root}})
	if h.app.setup != nil || h.app.portal == nil {
		t.Fatal("a known library still opened the setup screen")
	}
	h.find("執筆するライブラリか作品を選んでください。")
	h.find("最近のライブラリ・プロジェクト")
	h.find("選択すると、そのまま執筆画面へ移動します")
	h.find("取り込みが必要")
	h.find("3分前")
	h.find("2時間前")
	h.find("昨日")
	if item, ok := h.view.AccessNamed("次回から前回のライブラリ・作品を直接開く"); !ok || item.Checked {
		t.Fatal("skip setting missing or checked")
	}
	h.logBounds("portal", "前回の執筆を続ける 海辺の試料作品", "新しい原稿を始める", "フォルダーを開く", "履歴を消去",
		"海辺の試料作品 前回 試料ライブラリ "+fx.inLibrary+" 3分前", "単独の試料作品 取り込みが必要 "+fx.outside+" 2時間前",
		"試料ライブラリ ライブラリ "+fx.library+" 昨日", "設定", "ヘルプ", "次回から前回のライブラリ・作品を直接開く")
	h.capture("portal")
	if mode.name != "standard-vertical" {
		return
	}
	h.click("次回から前回のライブラリ・作品を直接開く")
	if !readState(t, h.app).SkipStartupPortal {
		t.Fatal("skip setting was not saved")
	}
	h.click("前回の執筆を続ける 海辺の試料作品")
	if h.app.portalOpen() || h.app.project == nil || h.app.project.Path != fx.inLibrary || h.app.active.file.Path != fx.inFile {
		t.Fatalf("continue did not restore the work and its manuscript: %+v", h.app.active.file)
	}
	if len(h.app.tabs) != 1 {
		t.Fatalf("restored into %d tabs", len(h.app.tabs))
	}
	h.find("海辺の記録.md")
}

func portalSkipInside(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	inside, _, root := fx.records()
	h := newPortalHarness(t, mode, fx, appState{SkipStartupPortal: true, LastWorkspacePath: fx.inLibrary, LastFilePath: fx.inFile,
		RecentWorkspaces: []workspaceRecord{inside, root}})
	if h.app.portalOpen() || h.app.project == nil || h.app.active.file.Path != fx.inFile || len(h.app.tabs) != 1 {
		t.Fatal("skipStartupPortal did not open the editor directly")
	}
	h.find("ファイルツリー")
}

func portalDeleted(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	_, _, root := fx.records()
	h := newPortalHarness(t, mode, fx, appState{SkipStartupPortal: true, LastWorkspacePath: fx.deleted,
		LastFilePath:     filepath.Join(fx.deleted, "本文.md"),
		RecentWorkspaces: []workspaceRecord{{fx.deleted, "消えた作品", portalNow.Add(-time.Minute).UnixMilli(), &recordLibrary{"試料ライブラリ", "project"}}, root}})
	const message = "前回の作業フォルダーを開けませんでした。プロジェクトの管理データを読み書きできませんでした。フォルダーの状態を確認してください。"
	h.find(message)
	h.find(fx.deleted)
	h.logBounds("deleted", message+"\n"+fx.deleted, "前回の執筆を続ける 消えた作品")
	h.capture("deleted")
	h.click("前回の執筆を続ける 消えた作品")
	if !h.app.portalOpen() {
		t.Fatal("a deleted work left the portal")
	}
	h.find(message)
	if mode.name != "standard-vertical" {
		return
	}
	h.click("ヘルプ")
	h.find("基本の操作")
	h.find("作品と原稿を作る")
	h.click("閉じる")
	h.click("履歴を消去")
	h.find("最近開いたライブラリや作品はありません。")
	h.missing(message)
	if item, ok := h.view.AccessNamed("前回の執筆を続ける"); !ok || !item.Disabled {
		t.Fatal("continue stayed enabled without a last work")
	}
	if state := readState(t, h.app); state.LastWorkspacePath != "" || len(state.RecentWorkspaces) != 0 {
		t.Fatalf("history was not cleared: %+v", state)
	}
	h.click("設定")
	if h.app.portalOpen() || !h.app.settingsOpen {
		t.Fatal("設定 did not open the editor's settings")
	}
}

func portalSetup(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	_, outside, _ := fx.records()
	h := newPortalHarness(t, mode, fx, appState{SkipStartupPortal: true, LastWorkspacePath: fx.outside,
		LastFilePath: filepath.Join(fx.outside, "単独.md"), RecentWorkspaces: []workspaceRecord{outside}})
	if h.app.setup == nil {
		t.Fatal("no known library did not open the setup screen")
	}
	for _, text := range []string{"はじめに", "ライブラリを準備します", "取り込む作品", "元のフォルダーは変更しません",
		"新しいフォルダー " + filepath.Join(fx.parent, "わたしの作品集") + " を作ります。"} {
		h.find(text)
	}
	if item, ok := h.view.AccessByRole(ui.RoleTextField, "ライブラリ名"); !ok || item.Value != "わたしの作品集" || h.app.setup.name != "わたしの作品集" {
		t.Fatalf("library name field %q %q", item.Value, h.app.setup.name)
	}
	if item, ok := h.view.AccessNamed("単独の試料作品 " + fx.outside); !ok || !item.Checked {
		t.Fatal("the outside work is not a selected candidate")
	}
	h.logBounds("setup", "ライブラリを準備します", "ライブラリ名", "作成する場所 "+fx.parent, "変更…",
		"単独の試料作品 "+fx.outside, "＋ ほかの作品フォルダーを追加…", "作成済みのライブラリを開く…", "あとで", "作成して1件を取り込む")
	h.capture("setup")
	if mode.name != "standard-vertical" {
		return
	}
	h.click("単独の試料作品 " + fx.outside)
	h.find("ライブラリを作成")
	h.click("単独の試料作品 " + fx.outside)
	h.picks = []string{fx.other}
	h.click("変更…")
	h.find("新しいフォルダー " + filepath.Join(fx.other, "わたしの作品集") + " を作ります。")
	h.picks = []string{fx.inLibrary}
	h.click("＋ ほかの作品フォルダーを追加…")
	h.find("「海辺の試料作品」は既にライブラリの中にあります。")
	h.picks = []string{fx.plain}
	h.click("＋ ほかの作品フォルダーを追加…")
	h.find("作成して2件を取り込む")
	if item, ok := h.view.AccessNamed("ただのフォルダー " + fx.plain); !ok || !item.Checked {
		t.Fatal("the added folder is not a selected candidate")
	}
	h.click("あとで")
	if h.app.setup != nil || h.app.portal == nil {
		t.Fatal("あとで did not return to the portal")
	}
	h.find(outsideLibraryMessage)
	h.capture("setup-later-portal")
	h.click("前回の執筆を続ける 単独の試料作品")
	if h.app.setup == nil || h.app.choice.open {
		t.Fatal("continuing with an outside work and no library did not open setup")
	}
	if _, err := os.Stat(filepath.Join(fx.parent, "わたしの作品集")); err == nil {
		t.Fatal("setup created a library without confirmation")
	}
}

func portalSetupCreate(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	_, outside, _ := fx.records()
	h := newPortalHarness(t, mode, fx, appState{SkipStartupPortal: true, LastWorkspacePath: fx.outside,
		LastFilePath: filepath.Join(fx.outside, "単独.md"), RecentWorkspaces: []workspaceRecord{outside}})
	sourceBefore := portalHashes(t, fx.outside)
	existing := filepath.Join(fx.parent, "わたしの作品集")
	if err := os.Mkdir(existing, 0o700); err != nil {
		t.Fatal(err)
	}
	h.click("作成して1件を取り込む")
	h.find("ライブラリを作成できませんでした: 同じ名前のフォルダーが既にあります: " + existing)
	h.capture("setup-collision")
	if entries, _ := os.ReadDir(existing); len(entries) != 0 {
		t.Fatal("the existing folder was written to")
	}
	h.clickRole(ui.RoleTextField, "ライブラリ名")
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Type("試料の作品集")
	library := filepath.Join(fx.parent, "試料の作品集")
	h.find("新しいフォルダー " + library + " を作ります。")
	h.click("作成して1件を取り込む")
	h.find("完了")
	h.find("ライブラリを開く")
	h.capture("setup-finished")
	if !reflect.DeepEqual(portalHashes(t, fx.outside), sourceBefore) {
		t.Fatal("the source changed")
	}
	copy := filepath.Join(library, "単独の試料作品")
	copied := portalHashes(t, copy)
	if !reflect.DeepEqual(copied, sourceBefore) {
		t.Fatal("the copy differs from the source")
	}
	data, _ := os.ReadFile(filepath.Join(library, ".then", "library.json"))
	if !strings.Contains(string(data), "\"name\": \"試料の作品集\"") || !strings.Contains(string(data), "\"projectOrder\": [\n    \"単独の試料作品\"\n  ]") {
		t.Fatalf("library.json:\n%s", data)
	}
	state := readState(t, h.app)
	if len(state.RecentWorkspaces) != 1 || state.RecentWorkspaces[0].Path != copy || state.LastWorkspacePath != copy ||
		state.LastFilePath != filepath.Join(copy, "単独.md") {
		t.Fatalf("history after setup %+v", state)
	}
	h.click("ライブラリを開く")
	if h.app.portalOpen() || h.app.project == nil || h.app.project.Path != library || h.app.project.LibraryRoot != library {
		t.Fatal("ライブラリを開く did not open the library root")
	}
	h.capture("setup-opened")
}

func portalSetupExisting(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	_, outside, _ := fx.records()
	h := newPortalHarness(t, mode, fx, appState{SkipStartupPortal: true, LastWorkspacePath: fx.outside, RecentWorkspaces: []workspaceRecord{outside}})
	h.picks = []string{fx.plain}
	h.click("作成済みのライブラリを開く…")
	h.find("「ただのフォルダー」はライブラリではありません。ライブラリのフォルダーを選んでください。")
	h.picks = []string{fx.library}
	h.click("作成済みのライブラリを開く…")
	if h.app.portalOpen() || h.app.project == nil || h.app.project.Path != fx.library {
		t.Fatal("an existing library did not open")
	}
}

func portalImportKnown(t *testing.T, mode portalMode, duplicate bool) {
	fx := newPortalFixture(t)
	_, outside, root := fx.records()
	if duplicate {
		writePortalTree(t, filepath.Join(fx.library, "単独の試料作品"), map[string]string{".then/project.json": `{"schemaVersion":1}`, "既存.md": "既存\n"})
	}
	h := newPortalHarness(t, mode, fx, appState{SkipStartupPortal: true, LastWorkspacePath: fx.outside,
		LastFilePath: filepath.Join(fx.outside, "単独.md"), RecentWorkspaces: []workspaceRecord{outside, root}})
	if h.app.setup != nil {
		t.Fatal("a known library opened setup")
	}
	suffix := ""
	if duplicate {
		suffix = "-duplicate"
	}
	h.find(outsideLibraryMessage)
	h.logBounds("outside-alert", outsideLibraryMessage+"\n"+fx.outside, "前回の執筆を続ける 単独の試料作品")
	h.capture("outside-alert" + suffix)
	h.click("前回の執筆を続ける 単独の試料作品")
	if !h.app.choice.open {
		t.Fatal("no import choice")
	}
	h.find("「単独の試料作品」はライブラリに入っていません。作品はライブラリの中で開きます。")
	h.find("取り込みでは元のフォルダーには書き込まず、ライブラリ内へコピーしてから検証します。")
	h.logBounds("import-choice", importChoiceTitle, "「試料ライブラリ」に取り込む", "別のライブラリに取り込む…", "新しいライブラリを作って取り込む…", "キャンセル")
	h.capture("import-choice" + suffix)
	libraryBefore := portalHashes(t, fx.library)
	sourceBefore := portalHashes(t, fx.outside)
	if mode.name == "standard-vertical" && !duplicate {
		h.click("キャンセル")
		if h.app.choice.open || !h.app.portalOpen() || !reflect.DeepEqual(portalHashes(t, fx.library), libraryBefore) {
			t.Fatal("cancel changed the library or left the portal")
		}
		h.missing(outsideLibraryMessage)
		h.click("前回の執筆を続ける 単独の試料作品")
	}
	h.click("「試料ライブラリ」に取り込む")
	name := "単独の試料作品"
	if duplicate {
		name += " (2)"
	}
	copy := filepath.Join(fx.library, name)
	h.find(importDoneTitle)
	h.find("「" + name + "」をライブラリに取り込みました（5ファイル・チェックポイント0件）。")
	h.find("元のフォルダーはそのまま残っています: " + fx.outside)
	h.logBounds("imported", importDoneTitle, "元のフォルダーを表示", "作品を開く")
	h.capture("imported" + suffix)
	if !reflect.DeepEqual(portalHashes(t, fx.outside), sourceBefore) || !reflect.DeepEqual(portalHashes(t, copy), sourceBefore) {
		t.Fatal("source changed or copy differs")
	}
	data, _ := os.ReadFile(filepath.Join(fx.library, ".then", "library.json"))
	want := "{\n  \"schemaVersion\": 1,\n  \"id\": \"library-qa\",\n  \"name\": \"試料ライブラリ\",\n  \"projectOrder\": [\n    \"山の試料作品\",\n    \"海辺の試料作品\",\n    \"" + name + "\"\n  ]\n}"
	if string(data) != want {
		t.Fatalf("library.json:\n%s", data)
	}
	if _, err := os.Stat(filepath.Join(fx.library, ".then", "importing")); err == nil {
		t.Fatal("the staging folder was left")
	}
	h.click("作品を開く")
	if h.app.portalOpen() || h.app.project == nil || h.app.project.Path != copy || h.app.project.LibraryRoot != fx.library {
		t.Fatal("作品を開く did not open the copy")
	}
	primary := filepath.Join(copy, "単独.md")
	if h.app.active != nil || len(h.app.visibleTabs()) != 0 {
		t.Fatal("an imported work opened with a manuscript tab")
	}
	state := readState(t, h.app)
	if state.LastWorkspacePath != copy || state.RecentWorkspaces[0].Path != copy || state.RecentWorkspaces[0].Library == nil {
		t.Fatalf("history after import %+v", state)
	}
	h.find("作品ホーム")
	h.capture("imported-editor" + suffix)
	if !duplicate {
		h.clickRole(ui.RoleButton, "単独.md")
		if h.app.active == nil || h.app.active.file.Path != primary {
			t.Fatal("the recent document did not open the imported copy")
		}
		launchPanel(t, h.view, outlinePanelTitle)
		portalRegressions(t, h, copy, primary)
	}
}

// portalRegressions checks the writing tools on the imported work.
func portalRegressions(t *testing.T, h *portalHarness, copy, primary string) {
	launchPanel(t, h.view, searchPanelTitle)
	panel := h.find("検索パネル")
	files := h.find("ファイル・見出しパネル")
	h.t.Logf("%s panels: search %s files %s", h.mode.name, formatRect(panel), formatRect(files))
	query := func(text, summary string) {
		t.Helper()
		h.click("検索語")
		h.view.Key(ui.Cmd, ui.KeyA)
		h.view.Type(text)
		h.settle()
		h.find(summary)
	}
	query("Harbor", "現在の本文 · 1件")
	h.click("作品")
	h.find("この作品 · 2件・2ファイル")
	h.click("ライブラリ")
	h.find("ライブラリ全体 · 5件・5ファイル")
	h.click("置換を表示")
	h.find("ライブラリ全体は置換できません")
	h.view.Key(ui.Cmd, ui.KeyF)
	h.view.Frame()
	if !h.view.Focused("検索語") {
		t.Fatal("Ctrl+F did not focus the quick search")
	}
	h.view.Key(0, ui.KeyEscape)
	h.click("作品")
	h.click("置換先")
	h.view.Type("Beacon")
	h.settle()
	h.click("2ファイル・2件を置換")
	h.find("2ファイルの2件を置換します。")
	h.click("置換")
	h.find("この作品 · 0件・0ファイル")
	data, _ := os.ReadFile(primary)
	if string(data) != strings.Replace(portalDraft, "Harbor", "Beacon", 1) {
		t.Fatalf("project replace broke the manuscript format: %q", data)
	}
	original, _ := os.ReadFile(filepath.Join(h.fx.outside, "単独.md"))
	if string(original) != portalDraft {
		t.Fatal("project replace wrote to the source folder")
	}
	h.click("文書")
	h.app.active.editor.Focus()
	h.view.Frame()
	h.view.Key(ui.Cmd, ui.KeyZ)
	if text := h.app.active.editor.Text().String(); !strings.Contains(text, "Harbor の外。") || !h.app.active.editor.Dirty() {
		t.Fatalf("Undo after the saved replacement: %q", text)
	}
	// The save command's write path (the window-bound dialog is not used for an existing file).
	if _, err := h.app.active.file.Save(primary, h.app.active.editor.Text()); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(primary)
	if string(data) != portalDraft {
		t.Fatalf("saving kept BOM, front matter and CRLF: %q", data)
	}
}

func portalImportLocked(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	_, outside, root := fx.records()
	h := newPortalHarness(t, mode, fx, appState{SkipStartupPortal: true, LastWorkspacePath: fx.outside, RecentWorkspaces: []workspaceRecord{outside, root}})
	libraryBefore := portalHashes(t, fx.library)
	locked := filepath.Join(fx.outside, "章", "二.md")
	name, _ := syscall.UTF16PtrFromString(locked)
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(handle)
	h.click("前回の執筆を続ける 単独の試料作品")
	h.click("「試料ライブラリ」に取り込む")
	h.find(importFailedTitle)
	h.find(importUntouchedDetail)
	if !strings.Contains(h.app.importResult.message, locked) {
		t.Fatalf("failure message %q", h.app.importResult.message)
	}
	h.logBounds("import-failed", importFailedTitle, "キャンセル", "閉じる")
	h.capture("import-failed")
	if !reflect.DeepEqual(portalHashes(t, fx.library), libraryBefore) {
		t.Fatal("a failed import left files in the library")
	}
	h.click("閉じる")
	if !h.app.portalOpen() || h.app.importResult.open {
		t.Fatal("closing the failure left the portal")
	}
}

func portalImportWriteFailure(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	_, outside, root := fx.records()
	h := newPortalHarness(t, mode, fx, appState{SkipStartupPortal: true, LastWorkspacePath: fx.outside, RecentWorkspaces: []workspaceRecord{outside, root}})
	config := filepath.Join(fx.library, ".then", "library.json")
	libraryBefore := portalHashes(t, fx.library)
	if err := os.Chmod(config, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(config, 0o644) })
	h.click("前回の執筆を続ける 単独の試料作品")
	h.click("「試料ライブラリ」に取り込む")
	h.find(importFailedTitle)
	if !strings.HasPrefix(h.app.importResult.message, "library.json を更新できません") || h.app.importResult.detail != importUntouchedDetail {
		t.Fatalf("write failure %q / %q", h.app.importResult.message, h.app.importResult.detail)
	}
	if !reflect.DeepEqual(portalHashes(t, fx.library), libraryBefore) {
		t.Fatal("the verified copy was left after library.json could not be written")
	}
	h.capture("import-write-failed")

	// A copy that cannot be removed is reported with its full path.
	h.click("閉じる")
	leftover := filepath.Join(fx.library, "残ったコピー")
	h.app.importer = func(string, string) (document.ImportReport, error) {
		return document.ImportReport{}, &document.ImportError{Err: os.ErrPermission, Leftover: leftover}
	}
	h.click("前回の執筆を続ける 単独の試料作品")
	h.click("「試料ライブラリ」に取り込む")
	h.find("元のフォルダーは変更していません。作成途中のコピーを削除できませんでした: " + leftover)
}

func portalOpenFolder(t *testing.T, mode portalMode) {
	fx := newPortalFixture(t)
	inside, _, root := fx.records()
	h := newPortalHarness(t, mode, fx, appState{LastWorkspacePath: fx.inLibrary, RecentWorkspaces: []workspaceRecord{inside, root}})
	h.picks = []string{fx.outside}
	h.click("フォルダーを開く")
	h.find(importChoiceTitle)
	h.picks = []string{fx.plain}
	h.click("別のライブラリに取り込む…")
	h.find(notLibraryToast)
	if !h.app.portalOpen() {
		t.Fatal("a non-library target left the portal")
	}
	h.picks = []string{fx.outside, fx.other}
	h.click("フォルダーを開く")
	h.click("別のライブラリに取り込む…")
	h.find(importDoneTitle)
	h.click("作品を開く")
	copy := filepath.Join(fx.other, "単独の試料作品")
	if h.app.portalOpen() || h.app.project == nil || h.app.project.Path != copy {
		t.Fatal("the work imported into another library did not open")
	}
	// The editor's フォルダを開く follows the same rule: a folder inside a work opens the work.
	chapter := filepath.Join(fx.inLibrary, "章")
	if err := os.Mkdir(chapter, 0o700); err != nil {
		t.Fatal(err)
	}
	h.picks = []string{chapter}
	h.app.openProject()
	h.settle()
	if h.app.project.Path != fx.inLibrary {
		t.Fatal("a folder inside a library work did not open the work")
	}
	h.picks = []string{fx.plain}
	h.app.openProject()
	h.settle()
	if !h.app.choice.open || h.app.project.Path != fx.inLibrary {
		t.Fatal("an outside folder opened without the import choice")
	}
	h.click("キャンセル")
	h.picks = []string{fx.plain}
	h.app.openProject()
	h.settle()
	h.click("新しいライブラリを作って取り込む…")
	if h.app.setup == nil {
		t.Fatal("新しいライブラリを作って取り込む did not open setup")
	}
	if item, ok := h.view.AccessNamed("ただのフォルダー " + fx.plain); !ok || !item.Checked {
		t.Fatal("the chosen folder is not the setup candidate")
	}
	h.click("あとで")
	if h.app.setup != nil || h.app.portalOpen() || h.app.project.Path != fx.inLibrary {
		t.Fatal("あとで from the editor did not return to the open work")
	}
}
