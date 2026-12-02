package ticket

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/plugin"
)

type fakeHost struct {
	projectRoot string
	selection   *plugin.Selection
	statusItems map[string]plugin.StatusItem
	openModal   string
	openViews   []string
	commands    map[string]func()
	wsListeners []func(plugin.WorkspaceSnapshot)
	now         time.Time
}

func newFakeHost(projectRoot string) *fakeHost {
	return &fakeHost{
		projectRoot: projectRoot,
		statusItems: map[string]plugin.StatusItem{},
		commands:    map[string]func(){},
		now:         time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC),
	}
}

func (f *fakeHost) GetSelection() (*plugin.Selection, error)       { return f.selection, nil }
func (f *fakeHost) MoveCursor(plugin.MoveCursorTarget) error       { return nil }
func (f *fakeHost) CreateAnchor(*int, *int) (plugin.Anchor, error) { return plugin.Anchor{}, nil }
func (f *fakeHost) ResolveAnchor(string) (*plugin.Anchor, error)   { return nil, nil }
func (f *fakeHost) RevealAnchor(string) (*plugin.Anchor, error)    { return nil, nil }
func (f *fakeHost) DeleteAnchor(string) (bool, error)              { return false, nil }
func (f *fakeHost) Now() time.Time                                 { return f.now }
func (f *fakeHost) RegisterToolView(plugin.View, func(*ui.Context)) (func(), error) {
	return func() {}, nil
}
func (f *fakeHost) RegisterScreen(plugin.Screen, func(*ui.Context)) (func(), error) {
	return func() {}, nil
}
func (f *fakeHost) RegisterModal(plugin.Modal, func(*ui.Context)) (func(), error) {
	return func() {}, nil
}
func (f *fakeHost) OpenView(id string) error  { f.openViews = append(f.openViews, id); return nil }
func (f *fakeHost) OpenModal(id string) error { f.openModal = id; return nil }
func (f *fakeHost) CloseModal(id string) bool {
	if f.openModal == "" || (id != "" && f.openModal != id) {
		return false
	}
	f.openModal = ""
	return true
}
func (f *fakeHost) SetStatusItem(item plugin.StatusItem) error {
	f.statusItems[item.ID] = item
	return nil
}
func (f *fakeHost) RemoveStatusItem(id string) error { delete(f.statusItems, id); return nil }
func (f *fakeHost) RegisterCommand(cmd plugin.Command, h func()) (func(), error) {
	f.commands[cmd.ID] = h
	return func() { delete(f.commands, cmd.ID) }, nil
}
func (f *fakeHost) OnDidChangeWorkspace(fn func(plugin.WorkspaceSnapshot)) func() {
	f.wsListeners = append(f.wsListeners, fn)
	return func() {}
}
func (f *fakeHost) OnDidChangeTextDocument(func(plugin.DocumentChange)) func() { return func() {} }
func (f *fakeHost) OnDidChangeSelection(func(plugin.Selection)) func()         { return func() {} }

func (f *fakeHost) StorageGet(key string) (any, error) {
	data, err := plugin.LoadProjectData(f.projectRoot, PluginID)
	if err != nil {
		return nil, err
	}
	return data[key], nil
}
func (f *fakeHost) StorageSet(key string, value any) error {
	data, err := plugin.LoadProjectData(f.projectRoot, PluginID)
	if err != nil {
		return err
	}
	data[key] = value
	return plugin.SaveProjectData(f.projectRoot, PluginID, data)
}
func (f *fakeHost) StorageDelete(key string) error {
	data, err := plugin.LoadProjectData(f.projectRoot, PluginID)
	if err != nil {
		return err
	}
	delete(data, key)
	return plugin.SaveProjectData(f.projectRoot, PluginID, data)
}

func TestTicketLifecycleAndTauriStorageCompat(t *testing.T) {
	proj1 := t.TempDir()
	proj2 := t.TempDir()

	// Pre-seed proj2 with an exact Tauri docs/ticket/main.js storage.json file!
	p2StorageDir := filepath.Join(proj2, ".then", "plugin-data", PluginID)
	if err := os.MkdirAll(p2StorageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tauriJSON := `{
  "todoBoard.v1": [
    {
      "id": "second-project-ticket",
      "title": "別プロジェクトを確認する",
      "details": "切り替え後に自動で表示される",
      "ticketNumber": 12,
      "type": "issue",
      "target": "第2章",
      "status": "backlog",
      "order": 0,
      "deletedAt": null,
      "createdAt": 1700000000000,
      "updatedAt": 1700000000000
    }
  ],
  "ticket.next-number.v1": 13,
  "ticket.current.v1": "second-project-ticket"
}`
	if err := os.WriteFile(filepath.Join(p2StorageDir, "storage.json"), []byte(tauriJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	host := newFakeHost(proj1)
	p := New()
	if err := p.Activate(host); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	defer p.Deactivate()

	// Replay proj1 workspace.
	name1 := "Proj1"
	for _, fn := range host.wsListeners {
		fn(plugin.WorkspaceSnapshot{Name: &name1, HasProject: true})
	}

	// 1. Create #001 and mark as current ticket.
	t1, err := p.CreateTask("第1章を推敲する", TypeIssue, StatusBacklog, "第1章", "語尾と段落の流れを確認する")
	if err != nil {
		t.Fatal(err)
	}
	if t1.TicketNumber != 1 || p.NextTicketNumber() != 2 {
		t.Fatalf("t1=#%d next=%d", t1.TicketNumber, p.NextTicketNumber())
	}
	if err := p.SetCurrentTicket(t1.ID); err != nil {
		t.Fatal(err)
	}
	if got := host.statusItems["current-ticket"].Text; got != "#001 第1章を推敲する" {
		t.Fatalf("status item = %q", got)
	}

	// 2. Create #002 and manually reorder #002 before #001 (must NOT renumber!).
	t2, err := p.CreateTask("登場人物の動機を整理する", TypeWant, StatusBacklog, "主人公", "選択に説得力を持たせる")
	if err != nil {
		t.Fatal(err)
	}
	if t2.TicketNumber != 2 || p.NextTicketNumber() != 3 {
		t.Fatalf("t2=#%d next=%d", t2.TicketNumber, p.NextTicketNumber())
	}
	if err := p.ReorderTask(t2.ID, StatusBacklog, t1.ID); err != nil {
		t.Fatal(err)
	}
	ordered := p.visibleTasksForStatus(StatusBacklog, "")
	if len(ordered) != 2 || ordered[0].TicketNumber != 2 || ordered[1].TicketNumber != 1 {
		t.Fatalf("reorder failed: %+v", ordered)
	}

	// 3. Edit #001 -> keeps #001, updates status bar text!
	edited, err := p.UpdateTask(t1.ID, "第1章を再推敲する", TypeScene, StatusDoing, "第1章・冒頭", "視点と語尾")
	if err != nil || edited.TicketNumber != 1 || edited.Status != StatusDoing {
		t.Fatalf("UpdateTask = %+v err=%v", edited, err)
	}
	if got := host.statusItems["current-ticket"].Text; got != "#001 第1章を再推敲する" {
		t.Fatalf("status bar after edit = %q", got)
	}

	// 4. Soft delete #002 -> trash -> restore -> soft delete -> permanent delete -> #003 (never reuses #002!).
	if err := p.SoftDeleteTask(t2.ID); err != nil {
		t.Fatal(err)
	}
	if len(p.deletedTasks()) != 1 {
		t.Fatalf("expected 1 trashed ticket")
	}
	if err := p.RestoreTask(t2.ID); err != nil {
		t.Fatal(err)
	}
	if len(p.deletedTasks()) != 0 || len(p.visibleTasksForStatus(StatusBacklog, "")) != 1 {
		t.Fatalf("restore failed")
	}
	if err := p.SoftDeleteTask(t2.ID); err != nil {
		t.Fatal(err)
	}
	if err := p.PermanentDeleteTask(t2.ID); err != nil {
		t.Fatal(err)
	}
	t3, err := p.CreateTask("伏線を確認する", TypeResearch, StatusBacklog, "全章", "回収漏れ確認")
	if err != nil || t3.TicketNumber != 3 || p.NextTicketNumber() != 4 {
		t.Fatalf("deleted number must not be reused: t3=#%d next=%d err=%v", t3.TicketNumber, p.NextTicketNumber(), err)
	}

	// Verify disk JSON written in Tauri-compatible format.
	rawBytes, err := os.ReadFile(filepath.Join(proj1, ".then", "plugin-data", PluginID, "storage.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rawMap map[string]any
	if err := json.Unmarshal(rawBytes, &rawMap); err != nil {
		t.Fatal(err)
	}
	if rawMap[storageKeyNextNumber] != float64(4) || rawMap[storageKeyCurrent] != t1.ID {
		t.Fatalf("unexpected storage.json keys: %+v", rawMap)
	}

	// 5. Selection command opens modal with selection text & documentPath without changing title.
	docRel := "chapter/one.txt"
	host.selection = &plugin.Selection{DocumentPath: &docRel, From: 0, To: 4, Head: 4, Line: 1, Text: "推敲する"}
	host.commands["create-from-selection"]()
	if host.openModal != "ticket-detail" || p.form.title != "" || p.form.details != "推敲する" || p.form.target != "chapter/one.txt" {
		t.Fatalf("create-from-selection form = %+v modal=%q", p.form, host.openModal)
	}

	// 6. Switch workspace to proj2 -> closes stale modal and loads Tauri-created #012 ticket!
	host.projectRoot = proj2
	name2 := "Proj2"
	for _, fn := range host.wsListeners {
		fn(plugin.WorkspaceSnapshot{Name: &name2, HasProject: true})
	}
	if host.openModal != "" {
		t.Fatalf("switching projects must close open ticket modal")
	}
	if got := host.statusItems["current-ticket"].Text; got != "#012 別プロジェクトを確認する" {
		t.Fatalf("proj2 status item = %q", got)
	}
	if p.NextTicketNumber() != 13 {
		t.Fatalf("proj2 nextNumber = %d, want 13", p.NextTicketNumber())
	}
}
