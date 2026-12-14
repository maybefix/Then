//go:build windows

package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/plugin"
	"thennative/internal/plugin/ticket"
)

// Exercise MyGo accessibility and widget layout directly. TestProcessPlugins
// separately covers the same plugins with the production IPC transport.
func initLocalViewTests(a *application) {
	a.plugins.initialized = true
	for _, impl := range officialPlugins() {
		a.registerNativePlugin(impl)
	}
	a.reloadNativePlugins()
}
func writeNativePluginShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := filepath.Join(".tmp", "native-plugins-20261201")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makePluginTestProject(t *testing.T) (projectRoot, fileA, fileB string) {
	t.Helper()
	projectRoot = t.TempDir()
	chDir := filepath.Join(projectRoot, "第一章")
	if err := os.MkdirAll(chDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fileA = filepath.Join(chDir, "a.txt")
	fileB = filepath.Join(projectRoot, "c.txt")
	if err := os.WriteFile(fileA, []byte("冒頭。追跡する範囲です。末尾。"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("別の原稿の本文です。"), 0o644); err != nil {
		t.Fatal(err)
	}
	return projectRoot, fileA, fileB
}

type testProbePlugin struct {
	manifest plugin.Manifest
	host     plugin.Host
}

func (p *testProbePlugin) Manifest() plugin.Manifest    { return p.manifest }
func (p *testProbePlugin) Activate(h plugin.Host) error { p.host = h; return nil }
func (p *testProbePlugin) Deactivate()                  { p.host = nil }

func TestNativePluginHostPermissionsAndAnchors(t *testing.T) {
	projectRoot, fileA, fileB := makePluginTestProject(t)
	project, err := document.ReadProject(projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	bodyA, docA, err := document.Read(fileA)
	if err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC)
	a := &application{
		settings:  defaultWritingSettings(),
		theme:     "default",
		statePath: filepath.Join(t.TempDir(), "app-state.json"),
		clock:     func() time.Time { return now },
	}
	a.setProject(project)
	tabA := a.addTab(bodyA, docA)

	fullPlugin := &testProbePlugin{
		manifest: plugin.Manifest{
			SchemaVersion: 1,
			ID:            "test.full",
			Name:          "Full Probe",
			Version:       "1.0.0",
			Main:          "native",
			Icon:          &plugin.Icon{Paths: []string{"M0 0h10"}},
			Permissions:   slices.Clone(plugin.AllPermissions),
		},
	}
	limitedPlugin := &testProbePlugin{
		manifest: plugin.Manifest{
			SchemaVersion: 1,
			ID:            "test.limited",
			Name:          "Limited Probe",
			Version:       "1.0.0",
			Main:          "native",
			Permissions:   []plugin.Permission{plugin.PermViews},
		},
	}
	a.registerNativePlugin(fullPlugin)
	a.registerNativePlugin(limitedPlugin)
	a.reloadNativePlugins()

	// 1. Permission enforcement.
	if _, err := limitedPlugin.host.RegisterCommand(plugin.Command{ID: "c", Title: "C"}, func() {}); err == nil || !strings.Contains(err.Error(), "権限がありません: commands") {
		t.Fatalf("missing permission err = %v", err)
	}
	if _, err := limitedPlugin.host.StorageGet("x"); err == nil || !strings.Contains(err.Error(), "権限がありません: storage") {
		t.Fatalf("missing storage permission err = %v", err)
	}
	if _, err := limitedPlugin.host.RegisterScreen(plugin.Screen{ID: "s", Title: "S"}, func() {}); err == nil || !strings.Contains(err.Error(), "iconが必要") {
		t.Fatalf("screen without manifest icon must fail: %v", err)
	}

	// 2. Views from the same plugin stay open independently.
	if _, err := fullPlugin.host.RegisterToolView(plugin.View{ID: "v1", Title: "V1"}, func() {}); err != nil {
		t.Fatal(err)
	}
	if _, err := fullPlugin.host.RegisterToolView(plugin.View{ID: "v2", Title: "V2"}, func() {}); err != nil {
		t.Fatal(err)
	}
	if err := fullPlugin.host.OpenView("v1"); err != nil {
		t.Fatal(err)
	}
	if a.pluginPanelWindow("plugin:test.full:v1").status != panelOpen {
		t.Fatal("v1 must be open")
	}
	if err := fullPlugin.host.OpenView("v2"); err != nil {
		t.Fatal(err)
	}
	if a.pluginPanelWindow("plugin:test.full:v2").status != panelOpen || a.pluginPanelWindow("plugin:test.full:v1").status != panelOpen {
		t.Fatal("opening v2 must leave v1 open")
	}

	// 3. Selection, anchors create/debounce/reveal/retarget/delete, moveCursor across files.
	tabA.editor.SelectMatch(document.Match{Start: 3, End: 5}) // "追跡"
	sel, err := fullPlugin.host.GetSelection()
	if err != nil || sel == nil || sel.Text != "追跡" || sel.DocumentPath == nil || *sel.DocumentPath != "第一章/a.txt" {
		t.Fatalf("GetSelection = %+v err=%v", sel, err)
	}
	anc, err := fullPlugin.host.CreateAnchor(nil, nil)
	if err != nil || anc.SelectedText != "追跡" {
		t.Fatalf("CreateAnchor = %+v err=%v", anc, err)
	}
	now = now.Add(200 * time.Millisecond)
	a.syncPluginHost()
	diskStore, err := plugin.LoadAnchors(projectRoot)
	if err != nil || diskStore == nil || len(diskStore.Anchors) != 1 {
		t.Fatalf("anchors.json not saved: %+v err=%v", diskStore, err)
	}

	off := 4
	if err := fullPlugin.host.MoveCursor(plugin.MoveCursorTarget{DocumentPath: "c.txt", Offset: &off}); err != nil {
		t.Fatalf("MoveCursor c.txt: %v", err)
	}
	if a.active == nil || !samePath(a.active.file.Path, fileB) {
		t.Fatalf("MoveCursor did not open c.txt")
	}

	// External edit to a.txt -> RevealAnchor reconnects and selects "追跡"!
	if err := os.WriteFile(fileA, []byte("前書き。冒頭。追跡する範囲です。末尾。"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.closeTab(tabA)
	res, err := fullPlugin.host.RevealAnchor(anc.ID)
	if err != nil || res == nil || res.From != 7 || res.To != 9 {
		t.Fatalf("RevealAnchor = %+v err=%v", res, err)
	}
	if a.active == nil || !samePath(a.active.file.Path, fileA) || a.active.editor.SelectedText() != "追跡" {
		t.Fatalf("RevealAnchor did not select text in a.txt: %q", a.active.editor.SelectedText())
	}

	// Retarget on rename & delete semantics.
	a.retargetPluginAnchors(fileA, filepath.Join(projectRoot, "第二章", "moved.txt"))
	if a.plugins.anchors[0].DocumentPath != "第二章/moved.txt" {
		t.Fatalf("retarget failed: %+v", a.plugins.anchors[0])
	}
	if del, err := fullPlugin.host.DeleteAnchor("nope"); err != nil || del {
		t.Fatalf("DeleteAnchor missing = %v, %v", del, err)
	}
	if del, err := fullPlugin.host.DeleteAnchor(anc.ID); err != nil || !del {
		t.Fatalf("DeleteAnchor existing = %v, %v", del, err)
	}

	// 4. Unreadable anchors.json must NEVER be overwritten.
	corruptRoot := t.TempDir()
	_ = os.MkdirAll(filepath.Join(corruptRoot, ".then"), 0o755)
	corruptRaw := []byte(`{"version":99,"anchors":"future"}`)
	corruptPath := filepath.Join(corruptRoot, ".then", "anchors.json")
	_ = os.WriteFile(corruptPath, corruptRaw, 0o644)
	corruptProj, _ := document.ReadProject(corruptRoot)
	a.setProject(corruptProj)
	a.persistPluginAnchors([]plugin.Anchor{{ID: "mem", PluginID: "test.full", DocumentPath: "x.txt"}})
	a.flushPluginAnchorsNow()
	if got, _ := os.ReadFile(corruptPath); string(got) != string(corruptRaw) {
		t.Fatalf("corrupt anchors.json overwritten: %q", string(got))
	}
}

func TestNativeTicketPluginEndToEndWithPNGs(t *testing.T) {
	projectRoot, fileA, _ := makePluginTestProject(t)

	// Pre-seed project with a Tauri-created Ticket storage.json to verify seamless migration!
	storageDir := filepath.Join(projectRoot, ".then", "plugin-data", ticket.PluginID)
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	seedJSON := `{
  "todoBoard.v1": [
    {
      "id": "seed-1",
      "title": "第1章の冒頭を推敲する",
      "details": "情景描写とリズムを整える",
      "ticketNumber": 1,
      "type": "scene",
      "target": "第一章",
      "status": "backlog",
      "order": 0,
      "deletedAt": null,
      "createdAt": 1733050000000,
      "updatedAt": 1733050000000
    }
  ],
  "ticket.next-number.v1": 2,
  "ticket.current.v1": "seed-1"
}`
	if err := os.WriteFile(filepath.Join(storageDir, "storage.json"), []byte(seedJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	project, err := document.ReadProject(projectRoot)
	if err != nil {
		t.Fatal(err)
	}
	bodyA, docA, err := document.Read(fileA)
	if err != nil {
		t.Fatal(err)
	}

	statePath := filepath.Join(t.TempDir(), "app-state.json")
	a := &application{
		settings:  defaultWritingSettings(),
		theme:     "default",
		statePath: statePath,
	}
	a.setProject(project)
	tabA := a.addTab(bodyA, docA)
	initLocalViewTests(a)

	view := ui.NewTester(a.view, 980, 680)
	view.UseScreenReader()
	view.Frame()

	clickLabel := func(label string) {
		t.Helper()
		if node, ok := view.AccessByRole(ui.RoleButton, label); ok {
			view.ClickAt(ui.Point{X: node.Bounds.X + node.Bounds.W/2, Y: node.Bounds.Y + node.Bounds.H/2})
			return
		}
		b, ok := view.Find(label)
		if !ok {
			t.Fatalf("could not find clickable %q", label)
		}
		view.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	}

	// 1. Existing Tauri Ticket #001 appears in center of status bar with ZERO WebView!
	if _, ok := view.Find("#001 第1章の冒頭を推敲する"); !ok {
		t.Fatal("seeded Tauri ticket #001 missing from status bar")
	}

	// 2. Open Plugin Manager via Ctrl+P -> PNGs (light & dark).
	view.Key(ui.Cmd, ui.KeyP)
	view.Frame()
	view.Type("プラグイン")
	view.Frame()
	clickLabel("プラグインストア…")
	view.Frame()
	if !a.plugins.managerOpen {
		t.Fatal("plugin manager did not open")
	}
	writeNativePluginShot(t, "store-20261214-light", view.Image())
	clickLabel("伏線管理の詳細")
	view.Frame()
	if _, ok := view.Find("永続アンカー"); !ok {
		t.Fatal("missing permission")
	}
	writeNativePluginShot(t, "store-20261214-detail", view.Image())
	clickLabel("一覧に戻る")
	view.Frame()
	view.Resize(452, 610)
	view.Frame()
	writeNativePluginShot(t, "store-20261214-narrow", view.Image())
	view.Resize(980, 680)
	view.Frame()
	a.plugins.store.query.Set("草")
	view.Frame()
	if _, ok := view.AccessByRole(ui.RoleButton, "Ticketの詳細"); ok {
		t.Fatal("keyword filter failed")
	}
	if _, ok := view.AccessByRole(ui.RoleButton, "執筆セッションの詳細"); !ok {
		t.Fatal("keyword match missing")
	}
	a.plugins.store.query.Set("")
	view.Frame()
	a.theme = "dark"
	a.refreshUI()
	view.Frame()
	writeNativePluginShot(t, "store-20261214-dark", view.Image())
	a.theme = "default"
	a.refreshUI()
	view.Frame()
	clickLabel("閉じる")
	view.Frame()

	clickLabel("パネル一覧")
	view.Frame()
	clickLabel("プラグイン")
	view.Frame()
	if !a.plugins.managerOpen {
		t.Fatal("launcher did not open store")
	}
	clickLabel("閉じる")
	view.Frame()
	// 3. Select "追跡" in editor -> press Ctrl+Alt+T -> global native "チケット詳細" modal opens OVER editor!
	tabA.editor.SelectMatch(document.Match{Start: 3, End: 5})
	view.Frame()
	view.Key(ui.Cmd|ui.Alt, ui.KeyT)
	view.Frame()
	if a.activePluginModal() == nil || a.activePluginModal().modal.ID != "ticket-detail" {
		t.Fatalf("Ctrl+Alt+T did not open ticket-detail modal: %+v", a.activePluginModal())
	}
	if _, ok := view.Find("#002"); !ok {
		t.Fatal("new ticket modal missing #002 label")
	}
	writeNativePluginShot(t, "native-ticket-detail-modal-over-editor", view.Image())

	// Type title and save -> creates #002 in storage.json!
	view.Type("表現のつながりを調整する")
	view.Frame()
	clickLabel("保存")
	view.Frame()
	if a.activePluginModal() != nil {
		t.Fatal("saving ticket did not close detail modal")
	}
	diskData, err := plugin.LoadProjectData(projectRoot, ticket.PluginID)
	if err != nil {
		t.Fatal(err)
	}
	if diskData["ticket.next-number.v1"] != float64(3) {
		t.Fatalf("expected ticket.next-number.v1 == 3, got %#v", diskData["ticket.next-number.v1"])
	}

	// 4. Open native floating tool view "未着手チケット" beside the editor -> PNG!
	a.openPanel(a.pluginPanelWindow(pluginPanelID(ticket.PluginID, "ticket-unstarted")))
	view.Frame()
	if _, ok := view.Find("#002 表現のつながりを調整する"); !ok {
		t.Fatal("sidebar 未着手チケット panel missing #002")
	}
	writeNativePluginShot(t, "native-ticket-sidebar-panel-light", view.Image())

	// 5. Switch to full-pane native "Ticket" Kanban board via topbar mode switcher -> PNGs (light & dark)!
	a.openPluginScreen(ticket.PluginID + ":ticket-board")
	view.Frame()
	if !a.plugins.screenOpen || a.screenModeLabel() != "Ticket" {
		t.Fatalf("Ticket board screen did not open: open=%v label=%q", a.plugins.screenOpen, a.screenModeLabel())
	}
	// Move #001 to "進行中" via card's "次へ →" button so multiple columns have cards.
	clickLabel("第1章の冒頭を推敲するを次へ →")
	view.Frame()
	writeNativePluginShot(t, "native-ticket-board-light", view.Image())
	a.theme = "dark"
	a.refreshUI()
	view.Frame()
	writeNativePluginShot(t, "native-ticket-board-dark", view.Image())
	a.theme = "default"
	a.refreshUI()
	view.Frame()

	// 6. Click #002 card -> delete to trash -> open Trash modal -> PNG -> restore!
	clickLabel("#002 表現のつながりを調整する")
	view.Frame()
	if a.activePluginModal() == nil {
		t.Fatal("clicking card did not open ticket detail modal")
	}
	clickLabel("削除")
	view.Frame()
	clickLabel("もう一度押して削除")
	view.Frame()
	clickLabel("ゴミ箱")
	view.Frame()
	writeNativePluginShot(t, "native-ticket-trash-modal", view.Image())
	clickLabel("復旧")
	view.Frame()
	clickLabel("閉じる")
	view.Frame()

	// 7. Disable Ticket in Plugin Manager -> status item/screen disappear, storage.json survives, disabledPlugins persists!
	a.openPluginManager()
	view.Frame()
	clickLabel("Ticketを無効にする")
	view.Frame()
	if a.enabledNativePluginCount() != 2 || len(a.plugins.statusItems) != 0 || a.plugins.screenOpen {
		t.Fatalf("disabling Ticket failed: enabled=%d status=%d screen=%v", a.enabledNativePluginCount(), len(a.plugins.statusItems), a.plugins.screenOpen)
	}
	reloadedState, err := loadAppState(statePath)
	if err != nil || !slices.Contains(reloadedState.DisabledPlugins, ticket.PluginID) {
		t.Fatalf("disabledPlugins not persisted: %+v err=%v", reloadedState.DisabledPlugins, err)
	}
	if saved, err := plugin.LoadProjectData(projectRoot, ticket.PluginID); err != nil || saved["ticket.next-number.v1"] != float64(3) {
		t.Fatalf("storage.json must survive disabling plugin: %+v err=%v", saved, err)
	}

	// Re-enable Ticket -> #001 status item immediately returns!
	clickLabel("追加できる")
	view.Frame()
	if _, ok := view.AccessByRole(ui.RoleButton, "伏線管理の詳細"); ok {
		t.Fatal("enabled item in available list")
	}
	writeNativePluginShot(t, "store-20261214-add", view.Image())
	clickLabel("Ticketを有効にする")
	view.Frame()
	if a.enabledNativePluginCount() != 3 || len(a.plugins.statusItems) != 1 {
		t.Fatalf("re-enabling Ticket did not reload status item: enabled=%d status=%+v", a.enabledNativePluginCount(), a.plugins.statusItems)
	}
	clickLabel("有効")
	view.Frame()
	clickLabel("執筆セッションを開く")
	view.Frame()
	if a.plugins.managerOpen {
		t.Fatal("store stayed open")
	}
	if _, ok := view.Find("執筆を開始"); !ok {
		t.Fatal("session panel missing")
	}
}
