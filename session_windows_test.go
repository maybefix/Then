package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// The restart state follows Then 6b8766b (App.tsx's restoreWorkspaceFromState,
// editor/workspaceDocumentTabs.ts and components/layout/floatingPanelState.ts).

const sessionDraft = "\ufeff---\r\nunknown: [灯台, 7]\r\n---\r\n# 海辺の記録\r\nHarbor の朝。\r\n"

type sessionFixture struct {
	base, library, work, first, second, third, statePath string
}

func newSessionFixture(t *testing.T) sessionFixture {
	base := t.TempDir()
	if os.Getenv("THEN_SESSION_SCREENSHOTS") != "" {
		dir, err := os.MkdirTemp(".tmp", "session-trial-")
		if err != nil {
			t.Fatal(err)
		}
		if base, err = filepath.Abs(dir); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(base) })
	}
	f := sessionFixture{base: base, library: filepath.Join(base, "試料ライブラリ")}
	f.work = filepath.Join(f.library, "海辺の試料作品")
	f.first = filepath.Join(f.work, "海辺の記録.md")
	f.second = filepath.Join(f.work, "10-本文", "02-岬.md")
	f.third = filepath.Join(f.work, "10-本文", "03-港.md")
	f.statePath = filepath.Join(base, "state", "app-state.json")
	var long strings.Builder
	long.WriteString("# 岬\n")
	for i := 1; i <= 160; i++ {
		fmt.Fprintf(&long, "第%d行 Harbor の波が岬に寄せる。\n", i)
	}
	writePortalTree(t, f.library, map[string]string{
		".then/library.json":              `{"schemaVersion":1,"id":"session-qa","name":"試料ライブラリ","projectOrder":["海辺の試料作品"]}`,
		"海辺の試料作品/.then/project.json":      `{"schemaVersion":1,"qaUnknown":{"keep":true},"order":{".":["海辺の記録.md","10-本文"]}}`,
		"海辺の試料作品/海辺の記録.md":                sessionDraft,
		"海辺の試料作品/10-本文/02-岬.md":           long.String(),
		"海辺の試料作品/10-本文/03-港.md":           "# 港\nHarbor の夕方。\n",
		"海辺の試料作品/20-空き/.keep":             "",
		"海辺の試料作品/20-空き/04-灯台.txt":         "灯台\n",
		"海辺の試料作品/資料/メモ.txt":               "メモ\n",
		"海辺の試料作品/.then/../10-本文/.gitkeep": "",
	})
	return f
}

func (f sessionFixture) record() workspaceRecord {
	return workspaceRecord{f.work, "海辺の試料作品", portalNow.Add(-3 * time.Minute).UnixMilli(), &recordLibrary{"試料ライブラリ", "project"}}
}

// newSessionHarness starts the application as main does from the state file.
func newSessionHarness(t *testing.T, mode portalMode, fx sessionFixture) *portalHarness {
	t.Helper()
	h := &portalHarness{t: t, mode: mode, updates: make(chan func(), 16)}
	loaded, err := loadAppState(fx.statePath)
	if err != nil {
		t.Fatal(err)
	}
	h.app = &application{settings: defaultWritingSettings(), theme: mode.theme, statePath: fx.statePath, state: loaded,
		libraryGate: true, clock: func() time.Time { return portalNow },
		defaultLibraryParent: func() string { return fx.base },
		postFileResult:       func(apply func()) { h.updates <- apply },
		showOpenDialog:       func(mygo.OpenDialogOptions) ([]string, error) { return nil, nil }}
	h.app.settings.family, h.app.settings.horizontal, h.app.settings.typewriter = "MS Mincho", mode.horizontal, false
	h.app.addTab("", document.File{})
	h.app.applyStartupState()
	h.app.startPortal()
	h.view = ui.NewTester(h.app.view, float32(mode.width), float32(mode.height))
	// Functional checks read final bounds with the tester clock stopped.
	h.view.SetPreferences(ui.Preferences{ReduceMotion: true})
	h.view.SetScale(mode.scale)
	h.view.UseScreenReader()
	h.view.Frame()
	return h
}

func writeSessionState(t *testing.T, fx sessionFixture, raw string) {
	t.Helper()
	writePortalTree(t, filepath.Dir(fx.statePath), map[string]string{"app-state.json": raw})
}

func rawState(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// closeWindow does what onClose does before the window closes.
func (h *portalHarness) closeWindow() {
	h.app.rememberTabPosition(h.app.active)
	h.app.session.signature = ""
	h.app.syncSession()
}

func (h *portalHarness) open(path string) *manuscriptTab {
	h.t.Helper()
	var opened *manuscriptTab
	h.app.openPath(path, func(tab *manuscriptTab) { opened = tab })
	h.settle()
	if opened == nil {
		h.t.Fatalf("could not open %s: %s", path, h.app.status)
	}
	return opened
}

func (h *portalHarness) tabPaths() []string {
	var paths []string
	for _, tab := range h.app.visibleTabs() {
		paths = append(paths, tab.file.Path)
	}
	return paths
}

func (h *portalHarness) captureSession(state string) {
	h.t.Helper()
	dir := os.Getenv("THEN_SESSION_SCREENSHOTS")
	if dir == "" || !map[string]bool{"standard-vertical/restored": true, "standard-vertical/moved-missing": true,
		"standard-vertical/autosave-dirty": true, "standard-vertical/autosave-saved": true,
		"narrow-horizontal/restored": true}[h.mode.name+"/"+state] {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	f, err := os.Create(filepath.Join(dir, "go-session-"+h.mode.name+"-"+state+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	encodeErr := png.Encode(f, h.view.Image())
	if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
		h.t.Fatalf("capture: %v, close: %v", encodeErr, closeErr)
	}
}

func TestRestoredTabsAutosave(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			data, err := json.Marshal(map[string]any{
				"lastWorkspacePath": fx.work, "lastFilePath": fx.third,
				"recentWorkspaces": []workspaceRecord{fx.record()},
				"settings":         map[string]any{"skipStartupPortal": true},
				"documentTabsByWorkspace": map[string]workspaceTabs{workspaceTabsKey(fx.work): {
					Tabs:        []persistedTab{{Path: fx.first, Name: filepath.Base(fx.first)}, {Path: fx.third, Name: filepath.Base(fx.third)}},
					ActiveIndex: 1,
				}},
			})
			if err != nil {
				t.Fatal(err)
			}
			writeSessionState(t, fx, string(data))
			h := newSessionHarness(t, mode, fx)
			if !reflect.DeepEqual(h.tabPaths(), []string{fx.first, fx.third}) || h.app.active.file.Path != fx.third {
				t.Fatalf("restored tabs = %q", h.tabPaths())
			}
			h.app.autosaveDelay = autosaveDelay
			h.app.clock = h.app.ui.ctx.Now
			tab := h.app.active
			const original = "# 港\nHarbor の夕方。\n"
			end := tab.editor.Text().Len()
			tab.editor.SelectMatch(document.Match{Start: end, End: end})
			h.view.Frame()
			beforeCount := tab.characters(h.app.settings.countWhitespace, h.app.settings.countCode)
			h.find("保存済み")
			h.view.Compose("ついき", 3)
			h.find("未保存")
			h.view.Advance(time.Second)
			assertFileBytes(t, fx.third, original)
			h.view.Type("追記")
			h.find("未保存")
			h.find(fmt.Sprintf("%d文字", beforeCount+2))
			h.captureSession("autosave-dirty")
			h.view.Advance(500 * time.Millisecond)
			assertFileBytes(t, fx.third, original)
			h.view.Advance(200 * time.Millisecond)
			h.find("自動保存中")
			h.waitAutosave(tab)
			h.find("保存済み")
			assertFileBytes(t, fx.third, original+"追記")
			h.captureSession("autosave-saved")
			h.find("保存点なし")
			h.app.quickCheckpoint()
			h.view.Frame()
			label, _, checkpoint := h.app.checkpointStatusLabel()
			if checkpoint == nil || checkpoint.Reason != document.CheckpointManual {
				t.Fatal("expected a manual checkpoint")
			}
			h.find(label)
			h.find("保存済み")
			saveAppearancePNG(t, h.view, "save-status-"+mode.name+".png")
		})
	}
}

func TestRestartRestoresTabsAndPanels(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			before := portalHashes(t, fx.library)
			// An older Go state file: skipStartupPortal at the top level, and keys
			// the Go version does not use.
			legacy := map[string]any{"skipStartupPortal": true, "lastWorkspacePath": fx.work, "lastFilePath": fx.first,
				"recentWorkspaces": []workspaceRecord{fx.record()}, "qaUnknown": map[string]any{"keep": []any{1, "二"}},
				"settings": map[string]any{"theme": "dark", "qaSetting": 3}}
			data, _ := json.Marshal(legacy)
			writeSessionState(t, fx, string(data))

			h := newSessionHarness(t, mode, fx)
			if h.app.portalOpen() || !reflect.DeepEqual(h.tabPaths(), []string{fx.first}) {
				t.Fatalf("legacy state did not reopen the last manuscript: portal %v, tabs %q", h.app.portalOpen(), h.tabPaths())
			}
			h.open(fx.second)
			second := h.app.active
			h.open(fx.third)
			if got := h.tabPaths(); !reflect.DeepEqual(got, []string{fx.first, fx.second, fx.third}) {
				t.Fatalf("tabs = %q", got)
			}
			// Caret and scroll position in the long manuscript.
			h.app.selectTab(second)
			h.view.Frame()
			start, _ := second.editor.Text().LineRange(90)
			caret := second.editor.Text().UTF16Offset(start) + 3
			second.editor.RestoreCaret(caret, second.editor.Text().UTF16Len())
			h.view.Frame()
			second.editor.SetScrollUnit(.55)
			h.view.Frame()
			wantView, ok := second.editor.ViewportState()
			if !ok {
				t.Fatal("no viewport state")
			}
			h.app.selectTab(h.app.tabs[slices.IndexFunc(h.app.tabs, func(tab *manuscriptTab) bool { return tab.file.Path == fx.third })])
			// The frames Tauri saved after the same drag in .tmp/session/probe-session.mjs.
			searchFrame := ui.Rect{X: 464, Y: 29, W: 420, H: 530}
			if mode.width < 960 {
				searchFrame = ui.Rect{X: 44, Y: 0, W: 420, H: 399}
			}
			// Panels: search open at a moved frame in front, the file panel
			// minimized for the bulk restore, showing this document's headings.
			h.app.openPanel(&h.app.panels.outline)
			h.app.panels.showHeadings = true
			h.app.openPanel(&h.app.panels.search)
			h.app.panels.search.frame = searchFrame
			h.app.hidePanel(&h.app.panels.outline, panelMinimized)
			h.app.panels.outline.restore = true
			// Tree: the 10-本文 folder and the first manuscript's outline are closed.
			h.app.toggleFolder(filepath.Join(fx.work, "10-本文"))
			h.app.toggleFileOutline(treePathKey(fx.first))
			h.view.Frame()
			h.closeWindow()

			raw := rawState(t, fx.statePath)
			settings := raw["settings"].(map[string]any)
			wantMode := writingModeName(mode.horizontal)
			if raw["skipStartupPortal"] != nil || settings["skipStartupPortal"] != true || settings["writingMode"] != wantMode ||
				settings["theme"] != "dark" || settings["qaSetting"] != float64(3) {
				t.Fatalf("settings = %v (top level skip %v)", settings, raw["skipStartupPortal"])
			}
			if !reflect.DeepEqual(raw["qaUnknown"], map[string]any{"keep": []any{float64(1), "二"}}) {
				t.Fatalf("unknown key = %v", raw["qaUnknown"])
			}
			tabs := raw["documentTabsByWorkspace"].(map[string]any)[workspaceTabsKey(fx.work)].(map[string]any)
			list := tabs["tabs"].([]any)
			if len(list) != 3 || tabs["activeIndex"] != float64(2) {
				t.Fatalf("saved tabs = %v", tabs)
			}
			saved := list[1].(map[string]any)
			if saved["path"] != fx.second || saved["name"] != "02-岬.md" || saved["fileId"] == nil ||
				saved["contentHash"] == nil || saved["viewportState"] == nil {
				t.Fatalf("saved tab = %v", saved)
			}
			cursor := raw["cursorPositions"].(map[string]any)[fx.second].(map[string]any)
			if cursor["offset"] != float64(caret) || cursor["length"] != float64(second.editor.Text().UTF16Len()) {
				t.Fatalf("cursor = %v, want %d", cursor, caret)
			}
			panels := raw["floatingPanels"].(map[string]any)
			entries := panels["entries"].(map[string]any)
			if panels["outline"] != "current" || entries["files"].(map[string]any)["status"] != "minimized" ||
				entries["search"].(map[string]any)["status"] != "open" ||
				!reflect.DeepEqual(entries["search"].(map[string]any)["frame"], map[string]any{"x": float64(searchFrame.X), "y": float64(searchFrame.Y), "width": float64(searchFrame.W), "height": float64(searchFrame.H)}) ||
				!reflect.DeepEqual(panels["order"], []any{"files", "search"}) || !reflect.DeepEqual(panels["restore"], []any{"files"}) {
				t.Fatalf("panels = %v", panels)
			}
			folders := raw["collapsedFolderPathsByWorkspace"].(map[string]any)[fx.work]
			outlines := raw["collapsedOutlinePathsByWorkspace"].(map[string]any)[fx.work]
			if !reflect.DeepEqual(folders, []any{filepath.Join(fx.work, "10-本文")}) || !reflect.DeepEqual(outlines, []any{treePathKey(fx.first)}) {
				t.Fatalf("tree = %v, %v", folders, outlines)
			}

			// Restart: the same tabs, panels, tree and writing direction.
			h = newSessionHarness(t, mode, fx)
			if got := h.tabPaths(); !reflect.DeepEqual(got, []string{fx.first, fx.second, fx.third}) || h.app.active.file.Path != fx.third {
				t.Fatalf("restored tabs = %q, active %q", got, h.app.active.file.Path)
			}
			p := h.app.panels
			if p.outline.status != panelMinimized || !p.outline.restore || p.search.status != panelOpen || p.front() != &h.app.panels.search ||
				p.search.frame != searchFrame || !p.showHeadings || h.app.settings.horizontal != mode.horizontal {
				t.Fatalf("restored panels %+v, horizontal %v", p, h.app.settings.horizontal)
			}
			if !h.app.collapsedFolders[filepath.Join(fx.work, "10-本文")] || !h.app.collapsedFileOutlines[treePathKey(fx.first)] {
				t.Fatalf("restored tree %v %v", h.app.collapsedFolders, h.app.collapsedFileOutlines)
			}
			h.find("02-岬.md")
			h.find(searchPanelTitle)
			h.captureSession("restored")
			second = h.app.tabs[1]
			h.app.selectTab(second)
			h.view.Frame()
			h.view.Frame()
			gotView, _ := second.editor.ViewportState()
			if second.editor.Selection().Caret() != caret || gotView.AnchorOffset != wantView.AnchorOffset ||
				math.Abs(gotView.AnchorRatio-wantView.AnchorRatio) > .02 {
				t.Fatalf("caret %d (want %d), viewport %+v (want %+v)", second.editor.Selection().Caret(), caret, gotView, wantView)
			}
			h.captureSession("restored-position")

			// Writing, search and save still work in a restored tab.
			saveActive := func() {
				t.Helper()
				tab := h.app.active
				saved, err := tab.file.Save(tab.file.Path, tab.editor.Text())
				if err != nil {
					t.Fatal(err)
				}
				tab.file = saved
				tab.editor.MarkSaved()
			}
			h.app.selectTab(h.app.tabs[0])
			h.view.Frame()
			first := h.app.active
			first.editor.ReplaceSearchMatch(document.FindMatches(first.editor.Text().String(), "Harbor", document.SearchOptions{}, 1).Matches[0], "Beacon")
			saveActive()
			assertFileBytes(t, fx.first, strings.Replace(sessionDraft, "Harbor", "Beacon", 1))
			first.editor.ReplaceSearchMatch(document.FindMatches(first.editor.Text().String(), "Beacon", document.SearchOptions{}, 1).Matches[0], "Harbor")
			saveActive()
			// End on 03-港 as the Tauri trial did.
			h.app.selectTab(h.app.tabs[2])
			h.view.Frame()
			h.closeWindow()
			if after := portalHashes(t, fx.library); !reflect.DeepEqual(before, after) {
				t.Fatal("the library changed")
			}
			if mode.name != "standard-vertical" && mode.name != "narrow-horizontal" {
				return
			}

			// A renamed manuscript follows its file ID; a deleted one is left out.
			moved := filepath.Join(fx.work, "10-本文", "02-岬（改）.md")
			if err := os.Rename(fx.second, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(fx.third); err != nil {
				t.Fatal(err)
			}
			h = newSessionHarness(t, mode, fx)
			if got := h.tabPaths(); !reflect.DeepEqual(got, []string{fx.first, moved}) || h.app.active.file.Path != moved {
				// The active tab was deleted; Tauri selects the last restored one.
				t.Fatalf("tabs after move = %q, active %q", got, h.app.active.file.Path)
			}
			if h.app.toast != "移動したタブ 1件を追跡しました / 見つからないタブ 1件を除外しました" {
				t.Fatalf("notice = %q", h.app.toast)
			}
			h.find("移動したタブ 1件を追跡しました / 見つからないタブ 1件を除外しました")
			h.captureSession("moved-missing")
			h.app.selectTab(h.app.tabs[1])
			h.view.Frame()
			if h.app.active.editor.Selection().Caret() != caret {
				t.Fatalf("the cursor did not follow the move: %d", h.app.active.editor.Selection().Caret())
			}
			h.view.Frame()
			h.closeWindow()
			if _, ok := readState(t, h.app).CursorPositions[fx.second]; ok {
				t.Fatal("the old cursor key remained")
			}

			// From the portal, 前回の執筆を続ける reopens the saved tabs.
			state := readState(t, h.app)
			state.SkipStartupPortal = false
			data, _ = json.Marshal(state)
			writeSessionState(t, fx, string(data))
			h = newSessionHarness(t, mode, fx)
			if !h.app.portalOpen() {
				t.Fatal("portal skipped")
			}
			h.click("前回の執筆を続ける 海辺の試料作品")
			if got := h.tabPaths(); !reflect.DeepEqual(got, []string{fx.first, moved}) || h.app.active.file.Path != moved {
				t.Fatalf("continue opened %q, active %q", got, h.app.active.file.Path)
			}
			if p := h.app.panels; p.search.status != panelOpen || !p.showHeadings {
				t.Fatalf("continue lost the panels: %+v", p)
			}

			// Writing direction from the top bar is restored.
			h.click(map[bool]string{false: "横書きに切り替え", true: "縦書きに切り替え"}[mode.horizontal])
			h.closeWindow()
			if got := readState(t, h.app).WritingMode; got != writingModeName(!mode.horizontal) {
				t.Fatalf("writing mode = %q", got)
			}

			// A deleted work shows the portal's message and keeps the saved tabs.
			state = readState(t, h.app)
			state.SkipStartupPortal = true
			data, _ = json.Marshal(state)
			writeSessionState(t, fx, string(data))
			if err := os.RemoveAll(fx.work); err != nil {
				t.Fatal(err)
			}
			h = newSessionHarness(t, mode, fx)
			if !h.app.portalOpen() || h.app.portal.alert == nil || !strings.HasPrefix(h.app.portal.alert.message, "前回の作業フォルダーを開けませんでした。") {
				t.Fatalf("deleted work: portal %v", h.app.portal)
			}
			if h.app.settings.horizontal == mode.horizontal {
				t.Fatal("writing direction was not restored")
			}
			if len(readState(t, h.app).DocumentTabs[workspaceTabsKey(fx.work)].Tabs) != 2 {
				t.Fatal("the portal dropped the saved tabs")
			}
		})
	}
}

func assertFileBytes(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s = %q, %v; want %q", path, got, err, want)
	}
}

func TestAppStateKeepsUnknownKeysAndReadsTauriShapes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app-state.json")
	const raw = `{"settings":{"skipStartupPortal":true,"writingMode":"horizontal-tb","fontSize":17},` +
		`"lastWorkspacePath":"C:\\Lib\\作品","recentWorkspaces":[],"snapshots":[{"id":"s1"}],` +
		`"documentTabsByWorkspace":{"C:/Lib/作品/":{"tabs":[{"path":"C:\\Lib\\作品\\a.md","name":"a.md","fileId":null,` +
		`"contentHash":"ab","activeOutlineLine":4,"viewportState":{"textLength":9,"writingMode":"vertical-rl","anchorOffset":3,"anchorRatio":0.4}},` +
		`{"path":"","name":"x"}],"activeIndex":-2,"updatedAt":5}},"cursorPositions":{"C:\\Lib\\作品\\a.md":{"offset":2,"length":9}},` +
		`"collapsedFolderPathsByWorkspace":"broken"}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := loadAppState(path)
	if err != nil {
		t.Fatal(err)
	}
	session := state.DocumentTabs[`c:\lib\作品`]
	if !state.SkipStartupPortal || state.WritingMode != writingHorizontal || len(session.Tabs) != 1 || session.ActiveIndex != 0 ||
		session.Tabs[0].ViewportState.AnchorOffset != 3 || state.CursorPositions[`C:\Lib\作品\a.md`].Offset != 2 {
		t.Fatalf("state = %+v", state)
	}
	a := &application{statePath: path, state: state}
	a.saveState()
	out := rawState(t, path)
	if !reflect.DeepEqual(out["snapshots"], []any{map[string]any{"id": "s1"}}) || out["collapsedFolderPathsByWorkspace"] != "broken" ||
		out["settings"].(map[string]any)["fontSize"] != float64(17) {
		t.Fatalf("unknown or undecodable keys were not kept: %v", out)
	}
	saved := out["documentTabsByWorkspace"].(map[string]any)[`c:\lib\作品`].(map[string]any)["tabs"].([]any)[0].(map[string]any)
	if saved["activeOutlineLine"] != float64(4) || saved["fileId"] != nil {
		t.Fatalf("tab = %v", saved)
	}
}
