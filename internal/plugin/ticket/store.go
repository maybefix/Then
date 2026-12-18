package ticket

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	plugin "thennative/pluginsdk"
)

const (
	PluginID = "example.todo-board"

	storageKeyBoard      = "todoBoard.v1"
	storageKeyCurrent    = "ticket.current.v1"
	storageKeyNextNumber = "ticket.next-number.v1"

	StatusBacklog = "backlog"
	StatusDoing   = "doing"
	StatusDone    = "done"

	TypeWant     = "want"
	TypeIssue    = "issue"
	TypeScene    = "scene"
	TypeResearch = "research"
	TypeOther    = "other"
)

var StatusOrder = []string{StatusBacklog, StatusDoing, StatusDone}

var TypeOrder = []string{TypeWant, TypeIssue, TypeScene, TypeResearch, TypeOther}

func StatusLabel(status string) string {
	switch status {
	case StatusBacklog:
		return "未着手"
	case StatusDoing:
		return "進行中"
	case StatusDone:
		return "完了"
	default:
		return "未着手"
	}
}

func StatusFromLabel(label string) string {
	switch label {
	case "未着手":
		return StatusBacklog
	case "進行中":
		return StatusDoing
	case "完了":
		return StatusDone
	default:
		return StatusBacklog
	}
}

func TypeLabel(typ string) string {
	switch typ {
	case TypeWant:
		return "Want"
	case TypeIssue:
		return "課題"
	case TypeScene:
		return "シーン"
	case TypeResearch:
		return "調査"
	case TypeOther:
		return "その他"
	default:
		return "Want"
	}
}

func TypeFromLabel(label string) string {
	switch label {
	case "Want":
		return TypeWant
	case "課題":
		return TypeIssue
	case "シーン":
		return TypeScene
	case "調査":
		return TypeResearch
	case "その他":
		return TypeOther
	default:
		return TypeWant
	}
}

// Task matches the JSON schema written by Tauri's docs/ticket/main.js
// in <project>/.then/plugin-data/example.todo-board/storage.json.
type Task struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Details      string `json:"details"`
	TicketNumber int    `json:"ticketNumber"`
	Type         string `json:"type"`
	Target       string `json:"target"`
	Status       string `json:"status"`
	Order        int    `json:"order"`
	DeletedAt    *int64 `json:"deletedAt"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

func TicketLabel(num int) string {
	if num < 0 {
		num = 0
	}
	return fmt.Sprintf("#%03d", num)
}

func (t Task) Label() string {
	return TicketLabel(t.TicketNumber)
}

type EditorRequest struct {
	TaskID      string
	Title       string
	Details     string
	Target      string
	Type        string
	Status      string
	MakeCurrent bool
}

type editorFormState struct {
	editingID     string
	numberLabel   string
	title         string
	typeLabel     string
	statusLabel   string
	target        string
	details       string
	makeCurrent   bool
	confirmDelete bool
	message       string
	focusTitle    bool
}

type dragState struct {
	active      bool
	pressed     bool
	taskID      string
	startPos    ui.Point
	pointerPos  ui.Point
	hoverStatus string
	hoverBefore string
}

// Plugin is the Go-native implementation of Then's Ticket plugin (example.todo-board).
// It runs purely in Go + MyGo Native UI (no WebView) while keeping 100% storage
// compatibility with Tauri's .then/plugin-data/example.todo-board/storage.json.
type Plugin struct {
	host     plugin.Host
	disposes []func()

	tasks           []Task
	nextNumber      int
	currentTicketID string
	hasProject      bool

	// Board UI state
	boardSearch           string
	boardSearchSig        *ui.Signal[string]
	boardMessage          string
	trashOpen             bool
	trashConfirmPermanent string
	drag                  dragState
	colEls                map[string]ui.Element
	cardEls               map[string]ui.Element

	// Sidebar tool view status messages
	toolMessage map[string]string

	// Shared detail modal form state
	form editorFormState

	// Reactive signals for retained 1.0 UI
	uiRev          *ui.Signal[uint64]
	formRev        *ui.Signal[uint64]
	titleSig       *ui.Signal[string]
	typeSig        *ui.Signal[string]
	statusSig      *ui.Signal[string]
	targetSig      *ui.Signal[string]
	detailsSig     *ui.Signal[string]
	makeCurrentSig *ui.Signal[bool]
	scrollStates   map[string]*ui.ScrollState
}

func New() *Plugin {
	p := &Plugin{
		nextNumber:  1,
		toolMessage: map[string]string{},
	}
	p.ensureSignals()
	return p
}

func (p *Plugin) ensureSignals() {
	if p.uiRev == nil {
		p.uiRev = ui.NewSignal(uint64(0))
	}
	if p.formRev == nil {
		p.formRev = ui.NewSignal(uint64(0))
	}
	if p.boardSearchSig == nil {
		p.boardSearchSig = ui.NewSignal(p.boardSearch)
	}
	if p.titleSig == nil {
		p.titleSig = ui.NewSignal(p.form.title)
	}
	if p.typeSig == nil {
		p.typeSig = ui.NewSignal(p.form.typeLabel)
	}
	if p.statusSig == nil {
		p.statusSig = ui.NewSignal(p.form.statusLabel)
	}
	if p.targetSig == nil {
		p.targetSig = ui.NewSignal(p.form.target)
	}
	if p.detailsSig == nil {
		p.detailsSig = ui.NewSignal(p.form.details)
	}
	if p.makeCurrentSig == nil {
		p.makeCurrentSig = ui.NewSignal(p.form.makeCurrent)
	}
}

func (p *Plugin) bumpUI() {
	if p.uiRev != nil {
		p.uiRev.Update(func(n uint64) uint64 { return n + 1 })
	}
}

func (p *Plugin) bumpForm() {
	if p.formRev != nil {
		p.formRev.Update(func(n uint64) uint64 { return n + 1 })
	}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{
		SchemaVersion: 1,
		ID:            PluginID,
		Name:          "Ticket",
		Version:       "2.2.4",
		Main:          "native",
		Description:   "プロジェクト単位でチケットを整理する、カンバン・全面モーダル・ゴミ箱を備えたプラグイン",
		Icon: &plugin.Icon{
			Paths: []string{
				"M4 5h16v14H4z",
				"M9.5 5v14M14.5 5v14",
				"M6.5 8h1M11.5 8h1M16.5 8h1",
			},
		},
		Permissions: []plugin.Permission{
			plugin.PermDocumentSelection,
			plugin.PermViews,
			plugin.PermStatusBar,
			plugin.PermStorage,
			plugin.PermCommands,
		},
	}
}

func (p *Plugin) Activate(host plugin.Host) error {
	p.host = host
	p.disposes = nil
	p.nextNumber = 1
	p.toolMessage = map[string]string{}

	addDispose := func(d func()) {
		if d != nil {
			p.disposes = append(p.disposes, d)
		}
	}

	if d, err := host.RegisterModal(
		plugin.Modal{ID: "ticket-detail", Title: "チケット詳細"},
		p.renderDetailModal,
	); err != nil {
		return err
	} else {
		addDispose(d)
	}

	if d, err := host.RegisterToolView(
		plugin.View{
			ID:    "ticket-unstarted",
			Title: "未着手チケット",
			Icon:  &plugin.Icon{Paths: []string{"M5 4h14v16H5z", "M8 8h8M8 12h5"}},
		},
		func() { p.renderToolView(StatusBacklog, true) },
	); err != nil {
		return err
	} else {
		addDispose(d)
	}

	if d, err := host.RegisterToolView(
		plugin.View{
			ID:    "ticket-doing",
			Title: "進行中チケット",
			Icon:  &plugin.Icon{Paths: []string{"M12 3a9 9 0 1 0 9 9", "M12 7v5l3 2"}},
		},
		func() { p.renderToolView(StatusDoing, false) },
	); err != nil {
		return err
	} else {
		addDispose(d)
	}

	if d, err := host.RegisterScreen(
		plugin.Screen{ID: "ticket-board", Title: "Ticket"},
		p.renderBoardScreen,
	); err != nil {
		return err
	} else {
		addDispose(d)
	}

	if d, err := host.RegisterCommand(
		plugin.Command{
			ID:         "create-from-selection",
			Title:      "選択範囲からチケットを作成…",
			Keybinding: "Mod+Alt+T",
			Menus:      []plugin.MenuLocation{plugin.MenuEditorSelection},
		},
		p.handleCreateFromSelection,
	); err != nil {
		return err
	} else {
		addDispose(d)
	}

	if d, err := host.RegisterCommand(
		plugin.Command{
			ID:    "open-current-ticket",
			Title: "Ticket: 現在のチケットを開く",
		},
		func() {
			if p.currentTicketID != "" {
				_ = p.OpenEditor(EditorRequest{TaskID: p.currentTicketID})
			} else {
				_ = p.host.OpenView("ticket-board")
			}
		},
	); err != nil {
		return err
	} else {
		addDispose(d)
	}

	if d, err := host.RegisterCommand(
		plugin.Command{
			ID:    "create-ticket",
			Title: "Ticket: 新しいチケットを作成",
		},
		func() {
			_ = p.OpenEditor(EditorRequest{Status: StatusBacklog})
		},
	); err != nil {
		return err
	} else {
		addDispose(d)
	}

	addDispose(host.OnDidChangeWorkspace(func(ws plugin.WorkspaceSnapshot) {
		p.ReloadForWorkspace(ws.HasProject)
	}))

	return nil
}

func (p *Plugin) Deactivate() {
	for i := len(p.disposes) - 1; i >= 0; i-- {
		p.disposes[i]()
	}
	p.disposes = nil
	if p.host != nil {
		_ = p.host.RemoveStatusItem("current-ticket")
	}
	p.tasks = nil
	p.currentTicketID = ""
	p.hasProject = false
	p.host = nil
}

func (p *Plugin) nowMs() int64 {
	if p.host != nil {
		return p.host.Now().UnixMilli()
	}
	return time.Now().UnixMilli()
}

func (p *Plugin) Tasks() []Task {
	return slices.Clone(p.tasks)
}

func (p *Plugin) NextTicketNumber() int {
	return p.nextNumber
}

func (p *Plugin) CurrentTicketID() string {
	return p.currentTicketID
}

func (p *Plugin) ReloadForWorkspace(hasProject bool) {
	p.hasProject = hasProject
	p.currentTicketID = ""
	p.tasks = nil
	p.nextNumber = 1
	p.trashOpen = false
	p.trashConfirmPermanent = ""
	p.boardMessage = ""
	p.drag = dragState{}
	if p.host != nil {
		p.host.CloseModal("ticket-detail")
		_ = p.host.RemoveStatusItem("current-ticket")
	}
	if !hasProject {
		return
	}
	_ = p.Load()
}

func normalizeTasks(raw []Task, nowMs int64) []Task {
	out := make([]Task, 0, len(raw))
	for i, item := range raw {
		title := strings.TrimSpace(item.Title)
		if item.ID == "" || title == "" {
			continue
		}
		item.Title = title
		if !slices.Contains(TypeOrder, item.Type) {
			item.Type = TypeWant
		}
		if !slices.Contains(StatusOrder, item.Status) {
			item.Status = StatusBacklog
		}
		if item.Order < 0 {
			item.Order = i
		}
		if item.CreatedAt == 0 {
			item.CreatedAt = nowMs
		}
		if item.UpdatedAt == 0 {
			item.UpdatedAt = nowMs
		}
		out = append(out, item)
	}
	// Assign missing ticket numbers sequentially above existing max.
	maxNum := 0
	for _, t := range out {
		if t.TicketNumber > maxNum {
			maxNum = t.TicketNumber
		}
	}
	next := maxNum + 1
	for i := range out {
		if out[i].TicketNumber <= 0 {
			out[i].TicketNumber = next
			next++
		}
	}
	return out
}

func (p *Plugin) Load() error {
	if p.host == nil || !p.hasProject {
		return nil
	}
	storedTasks, err := p.host.StorageGet(storageKeyBoard)
	if err != nil {
		return err
	}
	storedNext, err := p.host.StorageGet(storageKeyNextNumber)
	if err != nil {
		return err
	}
	var parsed []Task
	if storedTasks != nil {
		b, err := json.Marshal(storedTasks)
		if err == nil {
			_ = json.Unmarshal(b, &parsed)
		}
	}
	p.tasks = normalizeTasks(parsed, p.nowMs())

	minNext := 1
	for _, t := range p.tasks {
		if t.TicketNumber+1 > minNext {
			minNext = t.TicketNumber + 1
		}
	}
	storedNextInt := 0
	switch v := storedNext.(type) {
	case float64:
		if v == float64(int(v)) && int(v) > 0 {
			storedNextInt = int(v)
		}
	case int:
		if v > 0 {
			storedNextInt = v
		}
	case int64:
		if v > 0 {
			storedNextInt = int(v)
		}
	}
	p.nextNumber = max(1, max(storedNextInt, minNext))
	if storedNextInt != p.nextNumber {
		_ = p.host.StorageSet(storageKeyNextNumber, p.nextNumber)
	}

	cur, err := p.host.StorageGet(storageKeyCurrent)
	if err == nil {
		if s, ok := cur.(string); ok {
			p.currentTicketID = s
		} else {
			p.currentTicketID = ""
		}
	}
	p.syncCurrentStatus()
	p.bumpUI()
	return nil
}

func (p *Plugin) persistTasks() error {
	if p.host == nil || !p.hasProject {
		return errors.New("プロジェクトを開いてください")
	}
	if err := p.host.StorageSet(storageKeyBoard, p.tasks); err != nil {
		return err
	}
	if p.currentTicketID != "" {
		found := false
		for _, t := range p.tasks {
			if t.ID == p.currentTicketID && t.DeletedAt == nil {
				found = true
				break
			}
		}
		if found {
			p.syncCurrentStatus()
		} else {
			_ = p.SetCurrentTicket("")
		}
	}
	p.bumpUI()
	return nil
}

func (p *Plugin) syncCurrentStatus() {
	if p.host == nil {
		return
	}
	var current *Task
	for i := range p.tasks {
		if p.tasks[i].ID == p.currentTicketID && p.tasks[i].DeletedAt == nil {
			current = &p.tasks[i]
			break
		}
	}
	if current == nil {
		p.currentTicketID = ""
		_ = p.host.RemoveStatusItem("current-ticket")
		return
	}
	_ = p.host.SetStatusItem(plugin.StatusItem{
		ID:        "current-ticket",
		Text:      fmt.Sprintf("%s %s", current.Label(), current.Title),
		Tooltip:   "現在のチケット。クリックして詳細を開く",
		CommandID: "open-current-ticket",
	})
}

func (p *Plugin) SetCurrentTicket(taskID string) error {
	p.currentTicketID = taskID
	if p.host != nil && p.hasProject {
		if taskID != "" {
			if err := p.host.StorageSet(storageKeyCurrent, taskID); err != nil {
				return err
			}
		} else {
			if err := p.host.StorageDelete(storageKeyCurrent); err != nil {
				return err
			}
		}
	}
	p.syncCurrentStatus()
	return nil
}

func (p *Plugin) maxOrderInStatus(status, excludeID string) int {
	m := -1
	for _, t := range p.tasks {
		if t.ID != excludeID && t.Status == status && t.DeletedAt == nil && t.Order > m {
			m = t.Order
		}
	}
	return m
}

func (p *Plugin) CreateTask(title, typ, status, target, details string) (Task, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Task{}, errors.New("チケット名を入力してください。")
	}
	if !slices.Contains(TypeOrder, typ) {
		typ = TypeWant
	}
	if !slices.Contains(StatusOrder, status) {
		status = StatusBacklog
	}
	now := p.nowMs()
	num := p.nextNumber
	p.nextNumber++
	task := Task{
		ID:           "todo-" + plugin.RandomToken(),
		Title:        title,
		Details:      strings.TrimSpace(details),
		TicketNumber: num,
		Type:         typ,
		Target:       strings.TrimSpace(target),
		Status:       status,
		Order:        p.maxOrderInStatus(status, "") + 1,
		DeletedAt:    nil,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	prev := slices.Clone(p.tasks)
	p.tasks = append([]Task{task}, p.tasks...)
	if err := p.persistTasks(); err != nil {
		p.tasks = prev
		p.nextNumber = num
		return Task{}, err
	}
	if err := p.host.StorageSet(storageKeyNextNumber, p.nextNumber); err != nil {
		return task, err
	}
	return task, nil
}

func (p *Plugin) UpdateTask(taskID, title, typ, status, target, details string) (Task, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Task{}, errors.New("タイトルを入力してください。")
	}
	idx := -1
	for i := range p.tasks {
		if p.tasks[i].ID == taskID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Task{}, errors.New("チケットが見つかりません。")
	}
	prev := slices.Clone(p.tasks)
	cur := p.tasks[idx]
	nextStatus := cur.Status
	if slices.Contains(StatusOrder, status) {
		nextStatus = status
	}
	nextType := cur.Type
	if slices.Contains(TypeOrder, typ) {
		nextType = typ
	}
	nextOrder := cur.Order
	if nextStatus != cur.Status {
		nextOrder = p.maxOrderInStatus(nextStatus, taskID) + 1
	}
	cur.Title = title
	cur.Type = nextType
	cur.Status = nextStatus
	cur.Target = strings.TrimSpace(target)
	cur.Details = details
	cur.Order = nextOrder
	cur.UpdatedAt = p.nowMs()
	p.tasks[idx] = cur
	if err := p.persistTasks(); err != nil {
		p.tasks = prev
		return Task{}, err
	}
	return cur, nil
}

func (p *Plugin) MoveTask(taskID, status string) error {
	return p.ReorderTask(taskID, status, "")
}

func (p *Plugin) ReorderTask(taskID, status, beforeTaskID string) error {
	if !slices.Contains(StatusOrder, status) {
		return nil
	}
	idx := -1
	for i := range p.tasks {
		if p.tasks[i].ID == taskID && p.tasks[i].DeletedAt == nil {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	prev := slices.Clone(p.tasks)
	moving := p.tasks[idx]
	moving.Status = status
	moving.UpdatedAt = p.nowMs()

	var remaining []Task
	var dest []Task
	for _, t := range p.tasks {
		if t.ID == taskID {
			continue
		}
		if t.Status == status && t.DeletedAt == nil {
			dest = append(dest, t)
		} else {
			remaining = append(remaining, t)
		}
	}
	slices.SortStableFunc(dest, func(a, b Task) int { return a.Order - b.Order })
	insertIdx := len(dest)
	if beforeTaskID != "" {
		for i, t := range dest {
			if t.ID == beforeTaskID {
				insertIdx = i
				break
			}
		}
	}
	dest = slices.Insert(dest, insertIdx, moving)
	for i := range dest {
		dest[i].Order = i
	}
	p.tasks = append(remaining, dest...)
	if err := p.persistTasks(); err != nil {
		p.tasks = prev
		return err
	}
	return nil
}

func (p *Plugin) SoftDeleteTask(taskID string) error {
	idx := -1
	for i := range p.tasks {
		if p.tasks[i].ID == taskID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	prev := slices.Clone(p.tasks)
	now := p.nowMs()
	p.tasks[idx].DeletedAt = &now
	p.tasks[idx].UpdatedAt = now
	if err := p.persistTasks(); err != nil {
		p.tasks = prev
		return err
	}
	return nil
}

func (p *Plugin) RestoreTask(taskID string) error {
	idx := -1
	for i := range p.tasks {
		if p.tasks[i].ID == taskID && p.tasks[i].DeletedAt != nil {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	prev := slices.Clone(p.tasks)
	t := p.tasks[idx]
	t.Order = p.maxOrderInStatus(t.Status, taskID) + 1
	t.DeletedAt = nil
	t.UpdatedAt = p.nowMs()
	p.tasks[idx] = t
	if err := p.persistTasks(); err != nil {
		p.tasks = prev
		return err
	}
	return nil
}

func (p *Plugin) PermanentDeleteTask(taskID string) error {
	prev := slices.Clone(p.tasks)
	p.tasks = slices.DeleteFunc(slices.Clone(p.tasks), func(t Task) bool { return t.ID == taskID })
	if len(p.tasks) == len(prev) {
		return nil
	}
	if err := p.persistTasks(); err != nil {
		p.tasks = prev
		return err
	}
	return nil
}

func (p *Plugin) OpenEditor(req EditorRequest) error {
	var existing *Task
	if req.TaskID != "" {
		for i := range p.tasks {
			if p.tasks[i].ID == req.TaskID && p.tasks[i].DeletedAt == nil {
				existing = &p.tasks[i]
				break
			}
		}
	}
	f := editorFormState{focusTitle: true}
	if existing != nil {
		f.editingID = existing.ID
		f.numberLabel = existing.Label()
		f.title = existing.Title
		f.typeLabel = TypeLabel(existing.Type)
		f.statusLabel = StatusLabel(existing.Status)
		f.target = existing.Target
		f.details = existing.Details
		f.makeCurrent = existing.ID == p.currentTicketID || req.MakeCurrent
	} else {
		f.numberLabel = TicketLabel(p.nextNumber)
		f.title = req.Title
		typ := req.Type
		if typ == "" {
			typ = TypeWant
		}
		st := req.Status
		if st == "" {
			st = StatusBacklog
		}
		f.typeLabel = TypeLabel(typ)
		f.statusLabel = StatusLabel(st)
		f.target = req.Target
		f.details = req.Details
		f.makeCurrent = req.MakeCurrent
	}
	p.form = f
	p.ensureSignals()
	p.titleSig.Set(f.title)
	p.typeSig.Set(f.typeLabel)
	p.statusSig.Set(f.statusLabel)
	p.targetSig.Set(f.target)
	p.detailsSig.Set(f.details)
	p.makeCurrentSig.Set(f.makeCurrent)
	p.bumpForm()
	if p.host != nil {
		return p.host.OpenModal("ticket-detail")
	}
	return nil
}

func (p *Plugin) handleCreateFromSelection() {
	if p.host == nil {
		return
	}
	sel, err := p.host.GetSelection()
	if err != nil || sel == nil || sel.DocumentPath == nil || strings.TrimSpace(sel.Text) == "" {
		return
	}
	_ = p.OpenEditor(EditorRequest{
		Title:   "",
		Details: sel.Text,
		Target:  *sel.DocumentPath,
		Type:    TypeIssue,
		Status:  StatusBacklog,
	})
}

func formatDateJP(tsMs int64) string {
	tm := time.UnixMilli(tsMs).Local()
	return fmt.Sprintf("%d/%d %02d:%02d", int(tm.Month()), tm.Day(), tm.Hour(), tm.Minute())
}
