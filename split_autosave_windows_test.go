package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// Split, autosave, outside changes and recovery follow Then 6b8766b
// (App.tsx's documentSplit, the autosave effect and the conflict and
// recovery prompts; editor/saveJournal.ts; src-tauri/src/save_journal).

// startSessionWork opens the sample work directly, as a restart would.
func startSessionWork(t *testing.T, mode portalMode, fx sessionFixture) *portalHarness {
	t.Helper()
	// Existing session tests operate on the always-visible tab strip.
	return startSessionWithTabs(t, mode, fx, tabsDisplayAlways)
}
func startSessionWithTabs(t *testing.T, mode portalMode, fx sessionFixture, display string) *portalHarness {
	t.Helper()
	data, _ := json.Marshal(map[string]any{"lastWorkspacePath": fx.work, "lastFilePath": fx.first,
		"recentWorkspaces": []workspaceRecord{fx.record()}, "settings": map[string]any{"skipStartupPortal": true, "documentTabsDisplayMode": display}})
	writeSessionState(t, fx, string(data))
	h := newSessionHarness(t, mode, fx)
	if h.app.portalOpen() || h.app.active == nil || h.app.active.file.Path != fx.first {
		t.Fatalf("work did not open: portal %v, tabs %q", h.app.portalOpen(), h.tabPaths())
	}
	return h
}

func (h *portalHarness) treeRow(path string) ui.AccessInfo {
	h.t.Helper()
	for _, item := range h.view.AccessAll() {
		if item.Role == ui.RoleTreeItem && item.Description == path {
			return item
		}
	}
	h.t.Fatalf("missing row %q", path)
	return ui.AccessInfo{}
}

// treeMenu opens a row's context menu after scrolling it into view and
// checking that no other panel covers it.
func (h *portalHarness) treeMenu(path, item string) {
	h.t.Helper()
	tree, ok := h.view.AccessNamed("作品内のファイル")
	if !ok {
		h.t.Fatal("no tree")
	}
	for i := 0; i < 20; i++ {
		r, box := h.treeRow(path).Bounds, tree.Bounds
		if r.Y >= box.Y && r.Y+r.H <= box.Y+box.H {
			break
		}
		dy := float32(28)
		if r.Y < box.Y {
			dy = -28
		}
		h.view.Scroll(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}, 0, dy)
		h.view.Frame()
	}
	r := h.treeRow(path).Bounds
	if search, ok := h.view.AccessNamed(searchPanelTitle); ok && h.app.panels.search.status == panelOpen && overlaps(search.Bounds, r) {
		h.t.Fatalf("the search panel covers the row %q", path)
	}
	h.view.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	if err := h.view.ChooseMenuItem(item); err != nil {
		h.t.Fatalf("%s %s: %v (menu %v)", path, item, err, h.view.Menu())
	}
	h.view.Frame()
}

func (h *portalHarness) tabMenu(name string) []string {
	h.t.Helper()
	for _, tab := range h.app.tabs {
		if tab.name() == name {
			h.app.revealTab = tab
			h.app.bumpTabs()
			break
		}
	}
	h.view.Frame()
	h.view.Frame()
	tab, ok := h.view.AccessByRole(ui.RoleTab, name)
	if !ok {
		h.t.Fatalf("no tab %q", name)
	}
	h.view.RightClickAt(ui.Point{X: tab.Bounds.X + tab.Bounds.W/2, Y: tab.Bounds.Y + tab.Bounds.H/2})
	return h.view.Menu()
}

func (h *portalHarness) tabOf(path string) *manuscriptTab {
	h.t.Helper()
	i := slices.IndexFunc(h.app.tabs, func(tab *manuscriptTab) bool { return samePath(tab.file.Path, path) })
	if i < 0 {
		h.t.Fatalf("no tab for %s", path)
	}
	return h.app.tabs[i]
}

func (h *portalHarness) editors() []ui.AccessInfo {
	var fields []ui.AccessInfo
	for _, item := range h.view.AccessAll() {
		if item.Role == ui.RoleTextField && item.Name == h.mode.body {
			fields = append(fields, item)
		}
	}
	return fields
}

// closePrompt presses the choice dialog's 「閉じる」.
func (h *portalHarness) closePrompt() {
	h.t.Helper()
	dialog, ok := h.view.AccessNamed(h.app.prompt.title)
	if !ok {
		h.t.Fatalf("no dialog %q", h.app.prompt.title)
	}
	for _, item := range h.view.AccessAll() {
		if item.Role == ui.RoleButton && item.Name == "閉じる" && overlaps(item.Bounds, dialog.Bounds) {
			h.view.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
			h.view.Frame()
			return
		}
	}
	h.t.Fatal("no close button in the dialog")
}

// workCapture writes the Go side of the PNGs compared with Tauri.
func (h *portalHarness) workCapture(state string) {
	h.t.Helper()
	dir := os.Getenv("THEN_WORK_SCREENSHOTS")
	if dir == "" || !map[string]bool{"standard-vertical/split": true, "narrow-horizontal/split": true,
		"standard-vertical/conflict": true, "standard-vertical/recovery": true}[h.mode.name+"/"+state] {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	f, err := os.Create(filepath.Join(dir, "go-"+state+"-"+h.mode.name+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	encodeErr := png.Encode(f, h.view.Image())
	if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
		h.t.Fatalf("capture: %v, close: %v", encodeErr, closeErr)
	}
}

// pump applies one background result.
func (h *portalHarness) pump() {
	h.t.Helper()
	select {
	case apply := <-h.updates:
		apply()
		h.view.Frame()
	case <-time.After(5 * time.Second):
		h.t.Fatal("no background result")
	}
}

func (h *portalHarness) waitAutosave(tab *manuscriptTab) {
	h.t.Helper()
	for tab.save.autosaving {
		h.pump()
	}
}

func TestDocumentSplit(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			before := portalHashes(t, fx.library)
			h := startSessionWork(t, mode, fx)
			first := h.app.active
			// The tab menu of the only tab offers 「左右に分割」 only for a real document.
			h.open(fx.second)
			h.open(fx.third)
			third := h.app.active
			if got := h.tabMenu("03-港.md"); len(got) == 0 || got[0] != "左右に分割" {
				t.Fatalf("active tab menu %v", got)
			}
			h.view.CloseMenu()
			if got := h.tabMenu("海辺の記録.md"); len(got) == 0 || got[0] != "隣のペインで開く" {
				t.Fatalf("other tab menu %v", got)
			}
			h.view.CloseMenu()

			// The tree's 「隣のペインで開く」 keeps the active tab and shows the file beside it.
			h.app.openPanel(&h.app.panels.outline)
			h.app.panels.showHeadings = false
			h.view.Frame()
			// A file made outside Then shows once its folder is opened (Tauri reads the
			// work again then; it does not watch the folder).
			outside := filepath.Join(fx.work, "10-本文", "05-外部.md")
			if err := os.WriteFile(outside, []byte("# 外部"), 0o600); err != nil {
				t.Fatal(err)
			}
			h.view.Frame()
			if slices.ContainsFunc(h.view.AccessAll(), func(item ui.AccessInfo) bool { return item.Description == outside }) {
				t.Fatal("the tree changed before it was read again")
			}
			h.treeMenu(filepath.Join(fx.work, "10-本文"), "開く")
			h.treeRow(outside)
			if h.app.toast != "「10-本文」を開きました" {
				t.Fatalf("toast %q", h.app.toast)
			}
			if err := os.Remove(outside); err != nil {
				t.Fatal(err)
			}
			h.treeMenu(filepath.Join(fx.work, "10-本文"), "開く")
			h.view.Frame()
			h.treeMenu(fx.first, "隣のペインで開く")
			h.settle()
			if h.app.active != third || h.app.besideTab() != first || h.app.split.activeRight {
				t.Fatalf("split = %+v, active %s", h.app.split, h.app.active.name())
			}
			if len(h.editors()) != 2 {
				t.Fatalf("editors %d", len(h.editors()))
			}
			h.find("左右のペインを入れ替える")
			h.find("分割表示を解除")
			// The panel was in front of the panes; close it to reach them.
			h.app.hidePanel(&h.app.panels.outline, panelClosed)
			h.view.Frame()

			h.workCapture("split")
			// Search and the breadcrumb follow the active pane.
			h.view.Key(ui.Cmd, ui.KeyF)
			h.view.Frame()
			popover := h.box("ファイル内検索・置換")
			panes := h.editors()
			leftPane := panes[0].Bounds
			if panes[1].Bounds.X < leftPane.X {
				leftPane = panes[1].Bounds
			}
			if popover.X < leftPane.X || popover.X+popover.W > leftPane.X+h.app.activePaneWidth {
				t.Fatalf("find popover %v outside the active (left) pane %v", popover, leftPane)
			}
			h.view.Type("Harbor")
			h.view.Frame()
			if h.app.quickFind.query != "Harbor" || len(h.app.quickFind.results.Matches) != 1 {
				t.Fatalf("quick find on %s: %q %d", h.app.active.name(), h.app.quickFind.query, len(h.app.quickFind.results.Matches))
			}
			h.view.Key(0, ui.KeyEscape)
			h.view.Frame()
			if _, ok := h.view.AccessByRole(ui.RoleButton, "03-港.md"); !ok {
				t.Fatal("the breadcrumb does not show the active manuscript")
			}

			// Focusing the other pane makes its tab the active one; the panes stay where they are.
			right := h.editors()[1].Bounds
			for _, field := range h.editors() {
				if field.Bounds.X > right.X {
					right = field.Bounds
				}
			}
			h.view.ClickAt(ui.Point{X: right.X + right.W/2, Y: right.Y + right.H/2})
			h.view.Frame()
			h.view.Frame()
			if h.app.active != first || h.app.besideTab() != third || !h.app.split.activeRight {
				t.Fatalf("after focusing the right pane: active %s, split %+v", h.app.active.name(), h.app.split)
			}
			if tab, _ := h.view.AccessByRole(ui.RoleTab, "海辺の記録.md"); !tab.Selected {
				t.Fatal("the focused pane's tab is not the selected tab")
			}
			// The same document is never on both sides: asking for the beside tab activates it.
			h.app.openTabBeside(third)
			h.view.Frame()
			if h.app.active != third || h.app.besideTab() != first {
				t.Fatalf("beside tab request: active %s beside %v", h.app.active.name(), h.app.besideTab())
			}
			// Swapping keeps each document's width; the divider moves by 5 with the arrows.
			h.app.setPaneWidth(40)
			h.view.Frame()
			activeRight := h.app.split.activeRight
			h.click("左右のペインを入れ替える")
			if h.app.split.activeRight == activeRight || h.app.paneWidth() != 60 {
				t.Fatalf("swap: %+v width %v", h.app.split, h.app.paneWidth())
			}
			divider := h.box("ペインの幅")
			h.view.ClickAt(ui.Point{X: divider.X + divider.W/2, Y: divider.Y + divider.H/2})
			h.view.Key(0, ui.KeyRight)
			h.view.Frame()
			if h.app.paneWidth() != 65 {
				t.Fatalf("divider key: %v", h.app.paneWidth())
			}
			h.view.Key(0, ui.KeyRight)
			h.view.Key(0, ui.KeyRight)
			h.view.Key(0, ui.KeyRight)
			h.view.Frame()
			if h.app.paneWidth() != maxPaneWidth {
				t.Fatalf("divider limit: %v", h.app.paneWidth())
			}

			// Closing the beside tab ends the split; so does 「分割表示を解除」.
			h.app.closeTab(first)
			h.view.Frame()
			if h.app.split != nil || len(h.editors()) != 1 {
				t.Fatalf("split after closing the beside tab: %+v", h.app.split)
			}
			h.app.openTabBeside(h.tabOf(fx.second))
			h.view.Frame()
			if h.app.besideTab() == nil {
				t.Fatal("no split")
			}
			h.click("分割表示を解除")
			if h.app.split != nil || h.app.active != third {
				t.Fatalf("after 分割表示を解除: %+v active %s", h.app.split, h.app.active.name())
			}

			// The split is not saved: a restart shows one pane with the same tabs.
			h.app.openTabBeside(h.tabOf(fx.second))
			h.view.Frame()
			h.closeWindow()
			raw, _ := os.ReadFile(fx.statePath)
			if strings.Contains(string(raw), `"documentSplit"`) || strings.Contains(string(raw), `PaneWidth"`) || strings.Contains(string(raw), `"activeSide"`) {
				t.Fatalf("state mentions the split: %s", raw)
			}
			h = newSessionHarness(t, mode, fx)
			if h.app.split != nil || len(h.editors()) != 1 || !reflect.DeepEqual(h.tabPaths(), []string{fx.second, fx.third}) {
				t.Fatalf("after restart: split %+v, tabs %q", h.app.split, h.tabPaths())
			}
			if after := portalHashes(t, fx.library); !reflect.DeepEqual(before, after) {
				t.Fatalf("library files changed:\n%v\n%v", before, after)
			}
		})
	}
}

func overlaps(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

type testClock struct {
	now time.Time
	app *application
}

func (c *testClock) get() time.Time { return c.now }
func (c *testClock) advance(d time.Duration) {
	c.now = c.now.Add(d)
	if c.app != nil {
		c.app.onWake()
	}
}

func enableAutosave(h *portalHarness, root string) *testClock {
	clock := &testClock{now: portalNow, app: h.app}
	h.app.clock = clock.get
	h.app.autosaveDelay = autosaveDelay
	if root != "" {
		h.app.recovery = openRecovery(root, portalNow)
		h.t.Cleanup(func() {
			if h.app.recovery.lock != nil {
				_ = h.app.recovery.lock.Close()
			}
		})
	}
	return clock
}

func recoveryDirs(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			dirs = append(dirs, entry.Name())
		}
	}
	return dirs
}

func TestAutosaveAndOutsideChanges(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, mode, fx)
			root := filepath.Join(fx.base, "recovery")
			clock := enableAutosave(h, root)
			tab := h.app.active
			h.view.Frame()
			end := tab.editor.Text().Len()
			tab.editor.SelectMatch(document.Match{Start: end, End: end})
			h.view.Frame()
			h.view.Type("追記")
			h.view.Frame()
			// The edit is kept for recovery at once; the manuscript waits 700 ms.
			h.app.recovery.flush()
			dirs := recoveryDirs(t, root)
			if len(dirs) != 1 || !strings.HasPrefix(dirs[0], h.app.recovery.run+"-") {
				t.Fatalf("recovery folders %v", dirs)
			}
			data, _ := os.ReadFile(filepath.Join(root, dirs[0], "recovery.json"))
			var record recoveryRecord
			if json.Unmarshal(data, &record) != nil || record.Path != fx.first || !strings.HasSuffix(record.Content, "Harbor の朝。\r\n追記") ||
				!strings.HasPrefix(record.Content, sessionDraft[:15]) || record.BaseHash != document.HashText(sessionDraft) {
				t.Fatalf("recovery record %s", data)
			}
			clock.advance(600 * time.Millisecond)
			h.view.Frame()
			if tab.save.autosaving {
				t.Fatal("saved before 700 ms")
			}
			clock.advance(150 * time.Millisecond)
			h.view.Frame()
			if !tab.save.autosaving {
				t.Fatal("no autosave after 700 ms")
			}
			h.waitAutosave(tab)
			want := sessionDraft + "追記"
			if got, _ := os.ReadFile(fx.first); string(got) != want || tab.editor.Dirty() || tab.saveError != "" {
				t.Fatalf("saved %q (dirty %v, error %q)", got, tab.editor.Dirty(), tab.saveError)
			}
			h.app.recovery.flush()
			if dirs := recoveryDirs(t, root); len(dirs) != 0 {
				t.Fatalf("recovery after the save: %v", dirs)
			}

			// A background tab is written too.
			second := h.open(fx.second)
			h.app.selectTab(tab)
			h.view.Frame()
			second.editor.ReplaceSearchBody(second.editor.Text().String() + "背景\n")
			h.view.Frame()
			clock.advance(time.Second)
			h.view.Frame()
			h.waitAutosave(second)
			if got, _ := os.ReadFile(fx.second); !strings.HasSuffix(string(got), "背景\n") || second.editor.Dirty() {
				t.Fatalf("background tab not saved: %q", got)
			}

			// Changed outside Then: the save stops and the active tab asks.
			outside := sessionDraft + "外部\r\n"
			if err := os.WriteFile(fx.first, []byte(outside), 0o600); err != nil {
				t.Fatal(err)
			}
			h.view.Type("一")
			h.view.Frame()
			clock.advance(time.Second)
			h.view.Frame()
			h.waitAutosave(tab)
			if !h.app.prompt.open || h.app.prompt.title != "ほかのアプリでファイルが変更されました" ||
				h.app.prompt.message != "「海辺の記録.md」" || h.app.prompt.detail != fx.first {
				t.Fatalf("conflict prompt %+v", h.app.prompt)
			}
			h.find("ファイルの内容を読み込む")
			h.find("この内容で上書きする")
			h.workCapture("conflict")
			if tab.saveError != "ファイルが外部で変更されたため保存しませんでした（content changed）" {
				t.Fatalf("status %q", tab.saveError)
			}
			if got, _ := os.ReadFile(fx.first); string(got) != outside {
				t.Fatalf("overwritten: %q", got)
			}
			h.app.recovery.flush()
			if dirs := recoveryDirs(t, root); len(dirs) != 1 {
				t.Fatalf("the refused edit is not kept for recovery: %v", dirs)
			}
			h.click("この内容で上書きする")
			h.view.Frame()
			h.waitAutosave(tab)
			if got, _ := os.ReadFile(fx.first); string(got) != sessionDraft+"追記一" || tab.editor.Dirty() {
				t.Fatalf("overwrite %q", got)
			}
			if h.app.toast != "「海辺の記録.md」を上書きしました" {
				t.Fatalf("toast %q", h.app.toast)
			}

			// Loading the file instead takes its text and drops the edit.
			if err := os.WriteFile(fx.first, []byte(outside), 0o600); err != nil {
				t.Fatal(err)
			}
			h.view.Type("二")
			h.view.Frame()
			clock.advance(time.Second)
			h.view.Frame()
			h.waitAutosave(tab)
			h.click("ファイルの内容を読み込む")
			if got := tab.editor.Text().String(); got != "# 海辺の記録\nHarbor の朝。\n外部\n" || tab.editor.Dirty() {
				t.Fatalf("reloaded %q", got)
			}
			if h.app.toast != "「海辺の記録.md」を読み込みました" {
				t.Fatalf("toast %q", h.app.toast)
			}

			// Closing the question saves nothing until the next edit.
			if err := os.WriteFile(fx.first, []byte(sessionDraft), 0o600); err != nil {
				t.Fatal(err)
			}
			h.view.Type("三")
			h.view.Frame()
			clock.advance(time.Second)
			h.view.Frame()
			h.waitAutosave(tab)
			h.closePrompt()
			clock.advance(time.Second)
			h.view.Frame()
			if h.app.prompt.open || tab.save.autosaving {
				t.Fatalf("asked or saved again without an edit: %+v", h.app.prompt)
			}

			// Deleted outside Then: the save fails with a message, without the question.
			if err := os.Remove(fx.first); err != nil {
				t.Fatal(err)
			}
			h.view.Type("四")
			h.view.Frame()
			clock.advance(time.Second)
			h.view.Frame()
			h.waitAutosave(tab)
			if h.app.prompt.open || tab.saveError != "原稿が見つからないため保存できませんでした" || !tab.editor.Dirty() {
				t.Fatalf("deleted file: prompt %v, status %q", h.app.prompt.open, tab.saveError)
			}
			h.find("原稿が見つからないため保存できませんでした")
			h.app.recovery.flush()
			if dirs := recoveryDirs(t, root); len(dirs) != 1 {
				t.Fatalf("the unsaved edit is not kept: %v", dirs)
			}
		})
	}
}

func TestRecoveryAfterUnfinishedRun(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			root := filepath.Join(fx.base, "recovery")
			second, _ := os.ReadFile(fx.second)
			third, _ := os.ReadFile(fx.third)
			missing := filepath.Join(fx.work, "消えた.md")
			put := func(name, path, base, content string) {
				record := &recoveryRecord{Format: recoveryFormat, Version: 1, Path: path, BaseHash: base,
					FileID: document.FileID(path), UpdatedAt: portalNow.UnixMilli(), Content: content}
				if err := writeRecoveryRecord(filepath.Join(root, name), record); err != nil {
					t.Fatal(err)
				}
			}
			// A run that ended without closing (no lock held): the manuscript as Then left it,
			// one changed outside Then since, one gone, and one already holding the text.
			put("111x1-tab1", fx.second, document.HashText(string(second)), string(second)+"続きの一文\n")
			put("111x1-tab2", fx.third, document.HashText("# 港\n"), "# 港\n未保存の港\n")
			put("111x1-tab3", missing, document.HashText("# 消\n"), "# 消\n残した本文\n")
			put("111x1-tab4", fx.first, document.HashText(sessionDraft), sessionDraft)
			if err := os.WriteFile(filepath.Join(root, "111x1.lock"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			// A run that is still open keeps its folder.
			put("222x2-tab1", fx.second, "", "別の実行")
			held, err := lockFile(filepath.Join(root, "222x2.lock"))
			if err != nil {
				t.Fatal(err)
			}
			defer held.Close()

			h := startSessionWork(t, mode, fx)
			enableAutosave(h, root)
			h.app.recoveryItems = h.app.recovery.scan()
			h.app.bumpModals()
			h.view.Frame()
			if got := recoveryDirs(t, root); !reflect.DeepEqual(got, []string{"111x1-tab1", "111x1-tab2", "111x1-tab3", "222x2-tab1"}) {
				t.Fatalf("after the scan: %v", got)
			}
			if _, err := os.Stat(filepath.Join(root, "111x1.lock")); !os.IsNotExist(err) {
				t.Fatal("the lock of the ended run was kept")
			}
			p := h.app.prompt
			if !p.open || p.title != "保存されていない編集が残っています" || p.message != "「02-岬.md」" || p.detail != fx.second ||
				p.primaryLabel != "未保存の変更として開く" || p.secondLabel != "破棄" {
				t.Fatalf("first prompt %+v", p)
			}
			h.find("未保存の変更として開く")
			h.workCapture("recovery")
			h.click("未保存の変更として開く")
			tab := h.app.active
			if !samePath(tab.file.Path, fx.second) || !tab.editor.Dirty() || !strings.HasSuffix(tab.editor.Text().String(), "続きの一文\n") {
				t.Fatalf("restored tab %s dirty %v", tab.file.Path, tab.editor.Dirty())
			}
			if got, _ := os.ReadFile(fx.second); string(got) != string(second) {
				t.Fatal("the manuscript was written before the person chose")
			}
			// Changed outside Then: the text goes into a checkpoint of its work,
			// the file untouched.
			p = h.app.prompt
			if !p.open || p.message != "「03-港.md」" || p.primaryLabel != "チェックポイントに保存" {
				t.Fatalf("second prompt %+v", p)
			}
			tabsBefore := len(h.app.tabs)
			h.click("チェックポイントに保存")
			if len(h.app.tabs) != tabsBefore || h.app.toast != "チェックポイントに保存しました" || h.app.toastAction == nil || h.app.toastAction.label != "見る" {
				t.Fatalf("checkpoint toast %q %+v, tabs %d", h.app.toast, h.app.toastAction, len(h.app.tabs))
			}
			list, _, err := document.LoadCheckpoints(fx.work)
			if err != nil || len(list) != 1 || list[0].Label != "03-港.md 2026/11/28 18:00" || list[0].Reason != "manual" {
				t.Fatalf("checkpoints %+v, %v", list, err)
			}
			if i := slices.IndexFunc(list[0].Files, func(f document.CheckpointFile) bool { return f.Path == "10-本文/03-港.md" }); i < 0 ||
				list[0].Files[i].Text != "# 港\n未保存の港\n" {
				t.Fatalf("checkpoint files %+v", list[0].Files)
			}
			if got, _ := os.ReadFile(fx.third); string(got) != string(third) {
				t.Fatal("the changed manuscript was written")
			}
			// Gone: closing the question keeps the record for the next start.
			p = h.app.prompt
			if !p.open || p.message != "「消えた.md」" || p.primaryLabel != "新しいタブで開く" {
				t.Fatalf("third prompt %+v", p)
			}
			h.closePrompt()
			if h.app.prompt.open {
				t.Fatal("another prompt")
			}
			h.app.recovery.flush()
			got := recoveryDirs(t, root)
			if !slices.Contains(got, "111x1-tab3") || !slices.Contains(got, "222x2-tab1") ||
				slices.Contains(got, "111x1-tab1") || slices.Contains(got, "111x1-tab2") {
				t.Fatalf("after the answers: %v", got)
			}
			// The restored edit stays unsaved until the next edit, as in Tauri.
			clock := &testClock{now: portalNow.Add(time.Second), app: h.app}
			h.app.clock = clock.get
			h.view.Frame()
			if tab.save.autosaving || !tab.editor.Dirty() {
				t.Fatal("the restored text was saved without an edit")
			}
			h.app.selectTab(tab)
			h.view.Frame()
			end := tab.editor.Text().Len()
			tab.editor.SelectMatch(document.Match{Start: end, End: end})
			h.view.Frame()
			h.view.Type("。")
			h.view.Frame()
			clock.advance(time.Second)
			h.view.Frame()
			h.waitAutosave(tab)
			if got, _ := os.ReadFile(fx.second); string(got) != string(second)+"続きの一文\n。" || tab.editor.Dirty() {
				t.Fatalf("restored text not saved: %q", got)
			}
			// A normal close leaves no lock and no folder of this run.
			h.app.closeRecovery()
			for _, name := range recoveryDirs(t, root) {
				if strings.HasPrefix(name, h.app.recovery.run+"-") {
					t.Fatalf("this run left %s", name)
				}
			}
			if _, err := os.Stat(h.app.recovery.lockPath(h.app.recovery.run)); !os.IsNotExist(err) {
				t.Fatal("this run left its lock")
			}
		})
	}
}
