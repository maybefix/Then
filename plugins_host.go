package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"thennative/internal/plugin/bridge"
	"thennative/pluginsdk"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/notation"
	"thennative/internal/plugin"
	"thennative/internal/plugin/ticket"
	"thennative/internal/plugin/writing"
)

const pluginAnchorSaveDelay = 180 * time.Millisecond

type nativePluginEntry struct {
	impl     plugin.NativePlugin
	manifest plugin.Manifest
	enabled  bool
	active   bool
}

type registeredCommand struct {
	cmd     plugin.Command
	handler func()
}

type registeredView struct {
	view   plugin.View
	render func()
}

type registeredScreen struct {
	screen plugin.Screen
	render func()
}

type registeredModal struct {
	modal  plugin.Modal
	render func()
}

type workspaceListener struct {
	id       uint64
	pluginID string
	fn       func(plugin.WorkspaceSnapshot)
}

type documentListener struct {
	id       uint64
	pluginID string
	fn       func(plugin.DocumentChange)
}

type selectionListener struct {
	id       uint64
	pluginID string
	fn       func(plugin.Selection)
}

type pluginHostState struct {
	initialized bool
	entries     []nativePluginEntry
	nextSubID   uint64

	commands    []registeredCommand
	views       []registeredView
	screens     []registeredScreen
	modals      []registeredModal
	statusItems []plugin.StatusItem

	workspaceSubs []workspaceListener
	documentSubs  []documentListener
	selectionSubs []selectionListener

	screenOpen      bool
	activeScreenKey string
	activeModalKey  string

	panels map[string]*panelWindow

	anchors               []plugin.Anchor
	anchorsProject        string
	anchorsUnreadableRoot string
	anchorsDirty          bool
	anchorsSaveDue        time.Time

	lastDocPath      string
	lastDocText      string
	lastDocCount     tabCount
	docVersion       int
	lastSelKey       string
	lastWorkspaceKey string

	storageMu    sync.Mutex
	storageLocks map[string]*sync.Mutex

	svgCache    map[string]*ui.SVG
	managerOpen bool
	store       pluginStoreState
}

// initNativePlugins registers built-in Go-native plugins (no WebView) and activates enabled ones.
func officialPlugins() []pluginsdk.Plugin {
	return []pluginsdk.Plugin{ticket.New(), writing.NewSession(), writing.NewForeshadow()}
}
func pluginChild() bool {
	if len(os.Args) != 3 || os.Args[1] != "--then-plugin" {
		return false
	}
	for _, impl := range officialPlugins() {
		if impl.Manifest().ID == os.Args[2] {
			if err := pluginsdk.Serve(impl); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			break
		}
	}
	return true
}
func (a *application) initNativePlugins() {
	if a.plugins.initialized {
		return
	}
	a.plugins.initialized = true
	path, err := os.Executable()
	if err != nil {
		a.status = err.Error()
		return
	}
	for _, impl := range officialPlugins() {
		m := impl.Manifest()
		a.registerNativePlugin(&bridge.Process{Spec: m, Path: path, Args: []string{"--then-plugin", m.ID}})
	}
	a.loadDownloads()
	a.reloadNativePlugins()
}

func (a *application) registerNativePlugin(impl plugin.NativePlugin) {
	if impl == nil {
		return
	}
	m := impl.Manifest()
	for i := range a.plugins.entries {
		if a.plugins.entries[i].manifest.ID == m.ID {
			return
		}
	}
	enabled := !slices.Contains(a.state.DisabledPlugins, m.ID)
	a.plugins.entries = append(a.plugins.entries, nativePluginEntry{
		impl:     impl,
		manifest: m,
		enabled:  enabled,
	})
}

func (a *application) enabledNativePluginCount() int {
	n := 0
	for _, e := range a.plugins.entries {
		if e.enabled {
			n++
		}
	}
	return n
}

func (a *application) reloadNativePlugins() {
	for i := range a.plugins.entries {
		a.deactivateNativeEntry(&a.plugins.entries[i])
	}
	a.plugins.commands = nil
	a.plugins.views = nil
	a.plugins.screens = nil
	a.plugins.modals = nil
	a.plugins.statusItems = nil
	a.plugins.workspaceSubs = nil
	a.plugins.documentSubs = nil
	a.plugins.selectionSubs = nil
	a.plugins.activeModalKey = ""
	a.plugins.screenOpen = false

	for i := range a.plugins.entries {
		if a.plugins.entries[i].enabled {
			a.activateNativeEntry(&a.plugins.entries[i])
		}
	}
}

func (a *application) setNativePluginEnabled(pluginID string, enabled bool) {
	for i := range a.plugins.entries {
		e := &a.plugins.entries[i]
		if e.manifest.ID != pluginID {
			continue
		}
		if e.enabled == enabled {
			return
		}
		e.enabled = enabled
		if enabled {
			a.activateNativeEntry(e)
			a.showToast(fmt.Sprintf("プラグイン「%s」を有効にしました", e.manifest.Name))
		} else {
			a.deactivateNativeEntry(e)
			a.showToast(fmt.Sprintf("プラグイン「%s」を無効にしました", e.manifest.Name))
		}
		a.saveDisabledNativePlugins()
		return
	}
}

func (a *application) saveDisabledNativePlugins() {
	var disabled []string
	for _, e := range a.plugins.entries {
		if !e.enabled {
			disabled = append(disabled, e.manifest.ID)
		}
	}
	a.state.DisabledPlugins = disabled
	if a.statePath != "" {
		a.saveState()
	}
}

func (a *application) activateNativeEntry(e *nativePluginEntry) {
	if e == nil || e.active {
		return
	}
	h := &scopedNativeHost{app: a, manifest: e.manifest}
	if err := e.impl.Activate(h); err != nil {
		a.status = fmt.Sprintf("プラグイン「%s」の起動に失敗しました: %v", e.manifest.Name, err)
		a.showToast(fmt.Sprintf("プラグイン「%s」でエラーが発生しました", e.manifest.Name))
		a.cleanupPluginRegistrations(e.manifest.ID)
		return
	}
	e.active = true
	// Replay current workspace immediately so the plugin loads current project data.
	ws := a.pluginWorkspaceSnapshot()
	for _, sub := range slices.Clone(a.plugins.workspaceSubs) {
		if sub.pluginID == e.manifest.ID && sub.fn != nil {
			sub.fn(ws)
		}
	}
}

func (a *application) deactivateNativeEntry(e *nativePluginEntry) {
	if e == nil || !e.active {
		return
	}
	e.impl.Deactivate()
	e.active = false
	a.cleanupPluginRegistrations(e.manifest.ID)
}

func (a *application) cleanupPluginRegistrations(pluginID string) {
	a.plugins.commands = slices.DeleteFunc(a.plugins.commands, func(c registeredCommand) bool {
		return c.cmd.PluginID == pluginID
	})
	a.plugins.views = slices.DeleteFunc(a.plugins.views, func(v registeredView) bool {
		return v.view.PluginID == pluginID
	})
	a.plugins.screens = slices.DeleteFunc(a.plugins.screens, func(s registeredScreen) bool {
		return s.screen.PluginID == pluginID
	})
	a.plugins.modals = slices.DeleteFunc(a.plugins.modals, func(m registeredModal) bool {
		return m.modal.PluginID == pluginID
	})
	a.plugins.statusItems = slices.DeleteFunc(a.plugins.statusItems, func(s plugin.StatusItem) bool {
		return s.PluginID == pluginID
	})
	a.plugins.workspaceSubs = slices.DeleteFunc(a.plugins.workspaceSubs, func(s workspaceListener) bool {
		return s.pluginID == pluginID
	})
	a.plugins.documentSubs = slices.DeleteFunc(a.plugins.documentSubs, func(s documentListener) bool {
		return s.pluginID == pluginID
	})
	a.plugins.selectionSubs = slices.DeleteFunc(a.plugins.selectionSubs, func(s selectionListener) bool {
		return s.pluginID == pluginID
	})
	if a.plugins.screenOpen && a.activePluginScreen() == nil {
		a.plugins.screenOpen = false
	}
	if a.plugins.activeModalKey != "" && a.activePluginModal() == nil {
		a.plugins.activeModalKey = ""
	}
}

func (a *application) destroyPluginRuntime() {
	a.flushPluginAnchorsNow()
	for i := range a.plugins.entries {
		a.deactivateNativeEntry(&a.plugins.entries[i])
	}
}

func (a *application) pluginStorageLock(pluginID string) *sync.Mutex {
	a.plugins.storageMu.Lock()
	defer a.plugins.storageMu.Unlock()
	if a.plugins.storageLocks == nil {
		a.plugins.storageLocks = map[string]*sync.Mutex{}
	}
	mu := a.plugins.storageLocks[pluginID]
	if mu == nil {
		mu = &sync.Mutex{}
		a.plugins.storageLocks[pluginID] = mu
	}
	return mu
}

func pluginPanelID(pluginID, viewID string) string {
	return "plugin:" + pluginID + ":" + viewID
}

func (a *application) pluginPanelWindow(id string) *panelWindow {
	if a.plugins.panels == nil {
		a.plugins.panels = map[string]*panelWindow{}
	}
	pw := a.plugins.panels[id]
	if pw == nil {
		pw = &panelWindow{}
		if a.state.Panels != nil && a.state.Panels.Entries != nil {
			if rec, ok := a.state.Panels.Entries[id]; ok {
				switch rec.Status {
				case "open":
					pw.status = panelOpen
				case "minimized":
					pw.status = panelMinimized
				default:
					pw.status = panelClosed
				}
				if f := rec.Frame; f != nil && finite(f.X, f.Y, f.Width, f.Height) && f.Width > 0 && f.Height > 0 {
					pw.frame = ui.Rect{X: float32(f.X), Y: float32(f.Y), W: float32(f.Width), H: float32(f.Height)}
				}
				pw.restore = slices.Contains(a.state.Panels.Restore, id) && pw.status == panelMinimized
				if pw.status == panelOpen {
					a.panels.raise(pw)
				}
			}
		}
		a.plugins.panels[id] = pw
	}
	return pw
}

func (a *application) isPluginPanel(panel *panelWindow) bool {
	return a.pluginViewForPanel(panel) != nil
}

func (a *application) pluginViewForPanel(panel *panelWindow) *registeredView {
	for i := range a.plugins.views {
		v := &a.plugins.views[i]
		if a.plugins.panels[pluginPanelID(v.view.PluginID, v.view.ID)] == panel {
			return v
		}
	}
	return nil
}

func (a *application) pluginIconSVG(icon *plugin.Icon) *ui.SVG {
	if icon == nil || len(icon.Paths) == 0 {
		return nil
	}
	key := strings.Join(icon.Paths, "\n")
	if a.plugins.svgCache == nil {
		a.plugins.svgCache = map[string]*ui.SVG{}
	}
	if cached, ok := a.plugins.svgCache[key]; ok {
		return cached
	}
	if err := plugin.ValidateIcon(icon); err != nil {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">`)
	for _, d := range icon.Paths {
		b.WriteString(`<path d="`)
		b.WriteString(d)
		b.WriteString(`"/>`)
	}
	b.WriteString(`</svg>`)
	svg, err := ui.ParseSVG([]byte(b.String()))
	if err != nil {
		return nil
	}
	a.plugins.svgCache[key] = svg
	return svg
}

func (a *application) pluginIconForManifest(pluginID string, override *plugin.Icon) *ui.SVG {
	if override != nil && len(override.Paths) > 0 {
		return a.pluginIconSVG(override)
	}
	for _, e := range a.plugins.entries {
		if e.manifest.ID == pluginID {
			return a.pluginIconSVG(e.manifest.Icon)
		}
	}
	return nil
}

func (a *application) activePluginScreen() *registeredScreen {
	for i := range a.plugins.screens {
		sc := &a.plugins.screens[i]
		if a.plugins.activeScreenKey == sc.screen.PluginID+":"+sc.screen.ID {
			return sc
		}
	}
	return nil
}

func (a *application) activePluginModal() *registeredModal {
	for i := range a.plugins.modals {
		m := &a.plugins.modals[i]
		if a.plugins.activeModalKey == m.modal.PluginID+":"+m.modal.ID {
			return m
		}
	}
	return nil
}

func (a *application) pluginSelectionCommands() []plugin.Command {
	var out []plugin.Command
	for _, rc := range a.plugins.commands {
		if slices.Contains(rc.cmd.Menus, plugin.MenuEditorSelection) {
			out = append(out, rc.cmd)
		}
	}
	return out
}

func (a *application) pluginWorkspaceSnapshot() plugin.WorkspaceSnapshot {
	if a.project == nil {
		return plugin.WorkspaceSnapshot{Name: nil, HasProject: false}
	}
	name := a.project.Name
	return plugin.WorkspaceSnapshot{Name: &name, HasProject: true}
}

func (a *application) closePluginScreen() {
	if a.plugins.screenOpen {
		a.plugins.screenOpen = false
		a.bumpApp()
	}
}

func (a *application) openPluginScreen(screenKey string) {
	a.commitCorkboardEdit()
	a.closeContinuousMode()
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.home.canvas = false
	a.corkboard.open = false
	a.focusMode = false
	a.plugins.activeScreenKey = screenKey
	a.plugins.screenOpen = true
	a.bumpApp()
}

func (a *application) executePluginCommand(pluginID, commandID string) {
	for _, rc := range a.plugins.commands {
		if rc.cmd.PluginID == pluginID && rc.cmd.ID == commandID && rc.handler != nil {
			rc.handler()
			return
		}
	}
}

func (a *application) findPluginProjectFile(documentPath string) string {
	if a.project == nil || documentPath == "" {
		return ""
	}
	var found string
	var walk func(entries []document.ProjectEntry)
	walk = func(entries []document.ProjectEntry) {
		for _, e := range entries {
			if found != "" {
				return
			}
			if e.Folder {
				walk(e.Children)
				continue
			}
			if rel, ok := plugin.DocumentPath(a.project.Path, e.Path); ok && rel == documentPath {
				found = e.Path
				return
			}
		}
	}
	walk(a.project.Entries)
	if found == "" && a.project.Materials != nil {
		walk(a.project.Materials.Children)
	}
	return found
}

func (a *application) readPluginDocumentText(documentPath string) (string, error) {
	absPath := a.findPluginProjectFile(documentPath)
	if absPath == "" {
		return "", fmt.Errorf("文書が見つかりません: %s", documentPath)
	}
	if tab := a.currentEditingTab(); tab != nil && samePath(tab.file.Path, absPath) {
		return tab.editor.Text().String(), nil
	}
	for _, tab := range a.tabs {
		if tab.file.Path != "" && samePath(tab.file.Path, absPath) {
			return tab.editor.Text().String(), nil
		}
	}
	body, _, err := document.Read(absPath)
	if err != nil {
		return "", err
	}
	return body, nil
}

func (a *application) currentPluginSelection() *plugin.Selection {
	tab := a.currentEditingTab()
	if tab == nil {
		return nil
	}
	text := tab.editor.Text().String()
	sel := tab.editor.Selection()
	from := sel.Range.Start
	to := sel.Range.End
	head := to
	if sel.Reversed {
		head = from
	}
	var docPath *string
	if a.project != nil && tab.file.Path != "" {
		if rel, ok := plugin.DocumentPath(a.project.Path, tab.file.Path); ok {
			docPath = &rel
		}
	}
	rFrom := plugin.UTF16OffsetToRune(text, from)
	rTo := plugin.UTF16OffsetToRune(text, to)
	runes := []rune(text)
	rFrom = max(0, min(len(runes), rFrom))
	rTo = max(rFrom, min(len(runes), rTo))
	return &plugin.Selection{
		DocumentPath: docPath,
		From:         from,
		To:           to,
		Head:         head,
		Line:         plugin.UTF16LineNumber(text, head),
		Text:         string(runes[rFrom:rTo]),
	}
}

func (a *application) revealPluginRange(documentPath string, fromU16, toU16 int) error {
	absPath := a.findPluginProjectFile(documentPath)
	if absPath == "" {
		return fmt.Errorf("文書が見つかりません: %s", documentPath)
	}
	a.closePluginScreen()
	a.commitCorkboardEdit()
	a.closeContinuousMode()
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.home.canvas = false
	a.corkboard.open = false

	applySel := func(tab *manuscriptTab) {
		if tab == nil {
			return
		}
		text := tab.editor.Text().String()
		rFrom := plugin.UTF16OffsetToRune(text, fromU16)
		rTo := plugin.UTF16OffsetToRune(text, toU16)
		if rTo < rFrom {
			rTo = rFrom
		}
		tab.editor.SelectMatch(document.Match{Start: rFrom, End: rTo})
		tab.editor.Focus()
	}

	if a.active != nil && a.active.file.Path != "" && samePath(a.active.file.Path, absPath) {
		applySel(a.active)
		return nil
	}
	for _, tab := range a.tabs {
		if tab.file.Path != "" && samePath(tab.file.Path, absPath) {
			a.selectTab(tab)
			applySel(tab)
			return nil
		}
	}
	body, file, err := document.Read(absPath)
	if err != nil {
		return err
	}
	tab := a.addTab(body, file)
	applySel(tab)
	return nil
}

func (a *application) resolvePluginAnchor(pluginID, anchorID string) (*plugin.Anchor, error) {
	idx := -1
	for i := range a.plugins.anchors {
		if a.plugins.anchors[i].ID == anchorID && a.plugins.anchors[i].PluginID == pluginID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("アンカーが見つかりません: %s", anchorID)
	}
	anchor := a.plugins.anchors[idx]
	text, err := a.readPluginDocumentText(anchor.DocumentPath)
	if err != nil {
		return nil, err
	}
	resolved := plugin.ResolveAnchor(anchor, text, a.now().UnixMilli())
	if resolved == nil {
		return nil, nil
	}
	if resolved.From != anchor.From || resolved.To != anchor.To ||
		resolved.ContextBefore != anchor.ContextBefore || resolved.ContextAfter != anchor.ContextAfter {
		next := slices.Clone(a.plugins.anchors)
		next[idx] = *resolved
		a.persistPluginAnchors(next)
	}
	return resolved, nil
}

func (a *application) loadPluginProjectAnchors() {
	a.flushPluginAnchorsNow()
	a.plugins.anchors = nil
	a.plugins.anchorsUnreadableRoot = ""
	a.plugins.anchorsDirty = false
	a.plugins.anchorsProject = ""

	if a.project == nil {
		return
	}
	root := a.project.Path
	a.plugins.anchorsProject = root
	store, err := plugin.LoadAnchors(root)
	if err != nil {
		a.plugins.anchorsUnreadableRoot = root
		a.status = fmt.Sprintf("アンカーの読み込みに失敗しました: %v", err)
		return
	}
	if store != nil {
		a.plugins.anchors = store.Anchors
	}
}

func (a *application) persistPluginAnchors(anchors []plugin.Anchor) {
	a.plugins.anchors = anchors
	if a.project == nil {
		return
	}
	a.plugins.anchorsProject = a.project.Path
	a.plugins.anchorsDirty = true
	a.plugins.anchorsSaveDue = a.now().Add(pluginAnchorSaveDelay)
	if a.wake != nil {
		a.wake(pluginAnchorSaveDelay)
	}
}

func (a *application) tickPluginAnchorSave() {
	if !a.plugins.anchorsDirty {
		return
	}
	if !a.now().Before(a.plugins.anchorsSaveDue) {
		a.flushPluginAnchorsNow()
	}
}

func (a *application) flushPluginAnchorsNow() {
	if !a.plugins.anchorsDirty {
		return
	}
	root := a.plugins.anchorsProject
	a.plugins.anchorsDirty = false
	if root == "" || samePath(a.plugins.anchorsUnreadableRoot, root) {
		return
	}
	store := plugin.AnchorStore{
		Version: 1,
		Anchors: a.plugins.anchors,
	}
	if err := plugin.SaveAnchors(root, store); err != nil {
		a.status = fmt.Sprintf("アンカーの保存に失敗しました: %v", err)
	}
}

func (a *application) retargetPluginAnchors(oldAbsPath, newAbsPath string) {
	if a.project == nil || oldAbsPath == "" || newAbsPath == "" {
		return
	}
	oldRel, ok1 := plugin.DocumentPath(a.project.Path, oldAbsPath)
	newRel, ok2 := plugin.DocumentPath(a.project.Path, newAbsPath)
	if !ok1 || !ok2 {
		return
	}
	next, changed := plugin.RetargetAnchors(a.plugins.anchors, oldRel, newRel, a.now().UnixMilli())
	if changed {
		a.persistPluginAnchors(next)
	}
}

// syncPluginHost runs once per frame to push workspace, document edit, and selection
// changes to active Go-native plugins and flush debounced anchor saves.
func (a *application) syncPluginHost() {
	if a.plugins.screenOpen && a.activePluginScreen() == nil {
		a.plugins.screenOpen = false
	}
	if a.plugins.activeModalKey != "" && a.activePluginModal() == nil {
		a.plugins.activeModalKey = ""
	}
	a.tickPluginAnchorSave()

	// Workspace change dispatch.
	wsKey := ""
	if a.project != nil {
		wsKey = projectSearchPath(a.project.Path)
	}
	if wsKey != a.plugins.lastWorkspaceKey {
		a.plugins.lastWorkspaceKey = wsKey
		ws := a.pluginWorkspaceSnapshot()
		for _, sub := range slices.Clone(a.plugins.workspaceSubs) {
			if sub.fn != nil {
				sub.fn(ws)
			}
		}
	}

	// Document edit tracking (anchor mapping + OnDidChangeTextDocument).
	curPath := ""
	curText := ""
	if tab := a.currentEditingTab(); tab != nil {
		curPath = tab.file.Path
		curText = tab.editor.CommittedText().String()
	}
	if !samePath(curPath, a.plugins.lastDocPath) || len(a.plugins.documentSubs) == 0 {
		a.plugins.lastDocCount.valid = false
	}
	if curPath != "" && samePath(curPath, a.plugins.lastDocPath) && curText != a.plugins.lastDocText {
		var relPath string
		var relPtr *string
		if a.project != nil {
			if rel, ok := plugin.DocumentPath(a.project.Path, curPath); ok {
				relPath = rel
				relPtr = &rel
			}
		}
		hasAnchorForDoc := false
		if relPath != "" {
			for _, anc := range a.plugins.anchors {
				if anc.DocumentPath == relPath {
					hasAnchorForDoc = true
					break
				}
			}
		}
		if hasAnchorForDoc {
			mapped, _, changed := plugin.MapAnchorsThroughTextChange(
				a.plugins.anchors, relPath, a.plugins.lastDocText, curText, a.now().UnixMilli(),
			)
			if changed {
				a.persistPluginAnchors(mapped)
			}
		}
		if len(a.plugins.documentSubs) > 0 {
			a.plugins.docVersion++
			ws, code := a.settings.countWhitespace, a.settings.countCode
			prev := a.plugins.lastDocCount
			if !prev.valid || prev.whitespace != ws || prev.code != code {
				prev.n = notation.CountCharacters(a.plugins.lastDocText, ws, code)
			}
			tab := a.currentEditingTab()
			delta := tab.characters(ws, code) - prev.n
			a.plugins.lastDocCount = tab.count
			ev := plugin.DocumentChange{
				CharacterDelta: delta,
				DocumentPath:   relPtr,
				Version:        a.plugins.docVersion,
				Changes:        plugin.ComputeTextChange(a.plugins.lastDocText, curText),
				Text:           curText,
			}
			for _, sub := range slices.Clone(a.plugins.documentSubs) {
				if sub.fn != nil {
					sub.fn(ev)
				}
			}
		}
	}
	a.plugins.lastDocPath = curPath
	a.plugins.lastDocText = curText

	// Selection change dispatch.
	if len(a.plugins.selectionSubs) > 0 {
		sel := a.currentPluginSelection()
		selKey := "nil"
		if sel != nil {
			dp := ""
			if sel.DocumentPath != nil {
				dp = *sel.DocumentPath
			}
			selKey = fmt.Sprintf("%s:%d:%d:%d:%s", dp, sel.From, sel.To, sel.Head, sel.Text)
		}
		if selKey != a.plugins.lastSelKey {
			a.plugins.lastSelKey = selKey
			if sel != nil {
				for _, sub := range slices.Clone(a.plugins.selectionSubs) {
					if sub.fn != nil {
						sub.fn(*sel)
					}
				}
			}
		}
	}
}

// scopedNativeHost implements plugin.Host for a single Go-native plugin with
// strict runtime permission enforcement matching Then Plugin API v1.
type scopedNativeHost struct {
	app      *application
	manifest plugin.Manifest
}

func (h *scopedNativeHost) require(perm plugin.Permission) error {
	if !h.manifest.HasPermission(perm) {
		return fmt.Errorf("権限がありません: %s", perm)
	}
	return nil
}

func (h *scopedNativeHost) Now() time.Time {
	return h.app.now()
}

func (h *scopedNativeHost) GetSelection() (*plugin.Selection, error) {
	if err := h.require(plugin.PermDocumentSelection); err != nil {
		return nil, err
	}
	return h.app.currentPluginSelection(), nil
}

func (h *scopedNativeHost) MoveCursor(target plugin.MoveCursorTarget) error {
	if err := h.require(plugin.PermDocumentNavigate); err != nil {
		return err
	}
	if target.AnchorID != "" {
		resolved, err := h.app.resolvePluginAnchor(h.manifest.ID, target.AnchorID)
		if err != nil {
			return err
		}
		if resolved == nil {
			return errors.New("アンカーを現在の文書へ再接続できませんでした")
		}
		return h.app.revealPluginRange(resolved.DocumentPath, resolved.From, resolved.To)
	}
	docPath := target.DocumentPath
	if tab := h.app.currentEditingTab(); docPath == "" && h.app.project != nil && tab != nil && tab.file.Path != "" {
		docPath, _ = plugin.DocumentPath(h.app.project.Path, tab.file.Path)
	}
	if docPath == "" {
		return errors.New("移動先の文書が指定されていません")
	}
	from := 0
	if target.From != nil {
		from = *target.From
	} else if target.Offset != nil {
		from = *target.Offset
	}
	to := from
	if target.To != nil {
		to = *target.To
	}
	return h.app.revealPluginRange(docPath, from, to)
}

func (h *scopedNativeHost) CreateAnchor(from, to *int) (plugin.Anchor, error) {
	if err := h.require(plugin.PermDocumentAnchors); err != nil {
		return plugin.Anchor{}, err
	}
	tab := h.app.currentEditingTab()
	if h.app.project == nil || tab == nil || tab.file.Path == "" {
		return plugin.Anchor{}, errors.New("プロジェクト内の文書を開いてください")
	}
	docPath, ok := plugin.DocumentPath(h.app.project.Path, tab.file.Path)
	if !ok {
		return plugin.Anchor{}, errors.New("プロジェクト外の文書にはアンカーを作成できません")
	}
	sel := h.app.currentPluginSelection()
	if sel == nil {
		return plugin.Anchor{}, errors.New("エディタが準備できていません")
	}
	f, t := sel.From, sel.To
	if from != nil {
		f = *from
	}
	if to != nil {
		t = *to
	}
	anc := plugin.CreateAnchor(
		plugin.RandomToken(),
		h.manifest.ID,
		docPath,
		f,
		t,
		tab.editor.Text().String(),
		h.app.now().UnixMilli(),
	)
	h.app.persistPluginAnchors(append(slices.Clone(h.app.plugins.anchors), anc))
	return anc, nil
}

func (h *scopedNativeHost) ResolveAnchor(anchorID string) (*plugin.Anchor, error) {
	if err := h.require(plugin.PermDocumentAnchors); err != nil {
		return nil, err
	}
	if anchorID == "" {
		return nil, errors.New("anchorId が必要です")
	}
	return h.app.resolvePluginAnchor(h.manifest.ID, anchorID)
}

func (h *scopedNativeHost) RevealAnchor(anchorID string) (*plugin.Anchor, error) {
	if err := h.require(plugin.PermDocumentAnchors); err != nil {
		return nil, err
	}
	if anchorID == "" {
		return nil, errors.New("anchorId が必要です")
	}
	resolved, err := h.app.resolvePluginAnchor(h.manifest.ID, anchorID)
	if err != nil {
		return nil, err
	}
	if resolved != nil {
		if err := h.app.revealPluginRange(resolved.DocumentPath, resolved.From, resolved.To); err != nil {
			return nil, err
		}
	}
	return resolved, nil
}

func (h *scopedNativeHost) DeleteAnchor(anchorID string) (bool, error) {
	if err := h.require(plugin.PermDocumentAnchors); err != nil {
		return false, err
	}
	if anchorID == "" {
		return false, errors.New("anchorId が必要です")
	}
	next := make([]plugin.Anchor, 0, len(h.app.plugins.anchors))
	deleted := false
	for _, item := range h.app.plugins.anchors {
		if item.ID == anchorID && item.PluginID == h.manifest.ID {
			deleted = true
			continue
		}
		next = append(next, item)
	}
	h.app.persistPluginAnchors(next)
	return deleted, nil
}

func (h *scopedNativeHost) StorageGet(key string) (any, error) {
	if err := h.require(plugin.PermStorage); err != nil {
		return nil, err
	}
	if h.app.project == nil {
		return nil, errors.New("プロジェクトを開いてください")
	}
	if key == "" {
		return nil, errors.New("storage key が必要です")
	}
	mu := h.app.pluginStorageLock(h.manifest.ID)
	mu.Lock()
	defer mu.Unlock()
	data, err := plugin.LoadProjectData(h.app.project.Path, h.manifest.ID)
	if err != nil {
		return nil, err
	}
	val, ok := data[key]
	if !ok {
		return nil, nil
	}
	return val, nil
}

func (h *scopedNativeHost) StorageSet(key string, value any) error {
	if err := h.require(plugin.PermStorage); err != nil {
		return err
	}
	if h.app.project == nil {
		return errors.New("プロジェクトを開いてください")
	}
	if key == "" || len(utf16.Encode([]rune(key))) > 200 {
		return errors.New("storage key が不正です")
	}
	mu := h.app.pluginStorageLock(h.manifest.ID)
	mu.Lock()
	defer mu.Unlock()
	data, err := plugin.LoadProjectData(h.app.project.Path, h.manifest.ID)
	if err != nil {
		return err
	}
	data[key] = value
	return plugin.SaveProjectData(h.app.project.Path, h.manifest.ID, data)
}

func (h *scopedNativeHost) StorageDelete(key string) error {
	if err := h.require(plugin.PermStorage); err != nil {
		return err
	}
	if h.app.project == nil {
		return errors.New("プロジェクトを開いてください")
	}
	if key == "" || len(utf16.Encode([]rune(key))) > 200 {
		return errors.New("storage key が不正です")
	}
	mu := h.app.pluginStorageLock(h.manifest.ID)
	mu.Lock()
	defer mu.Unlock()
	data, err := plugin.LoadProjectData(h.app.project.Path, h.manifest.ID)
	if err != nil {
		return err
	}
	delete(data, key)
	return plugin.SaveProjectData(h.app.project.Path, h.manifest.ID, data)
}

func (h *scopedNativeHost) RegisterCommand(cmd plugin.Command, handler func()) (func(), error) {
	if err := h.require(plugin.PermCommands); err != nil {
		return nil, err
	}
	cmd.PluginID = h.manifest.ID
	cmd.ID = strings.TrimSpace(cmd.ID)
	cmd.Title = strings.TrimSpace(cmd.Title)
	cmd.Keybinding = strings.TrimSpace(cmd.Keybinding)
	if cmd.ID == "" || cmd.Title == "" || handler == nil {
		return nil, errors.New("command id と title が必要です")
	}
	for _, m := range cmd.Menus {
		if m != plugin.MenuEditorSelection {
			return nil, errors.New("未対応のコマンドメニューが指定されました")
		}
	}
	if cmd.Keybinding != "" && !plugin.IsValidKeybinding(cmd.Keybinding) {
		return nil, errors.New("ショートカットは Mod/Ctrl/Cmd を含む形式で指定してください")
	}
	h.app.plugins.commands = slices.DeleteFunc(h.app.plugins.commands, func(rc registeredCommand) bool {
		return rc.cmd.PluginID == cmd.PluginID && rc.cmd.ID == cmd.ID
	})
	h.app.plugins.commands = append(h.app.plugins.commands, registeredCommand{cmd: cmd, handler: handler})
	id := cmd.ID
	return func() {
		h.app.plugins.commands = slices.DeleteFunc(h.app.plugins.commands, func(rc registeredCommand) bool {
			return rc.cmd.PluginID == h.manifest.ID && rc.cmd.ID == id
		})
	}, nil
}

func (h *scopedNativeHost) RegisterToolView(view plugin.View, render func()) (func(), error) {
	if err := h.require(plugin.PermViews); err != nil {
		return nil, err
	}
	view.PluginID = h.manifest.ID
	view.ID = strings.TrimSpace(view.ID)
	view.Title = strings.TrimSpace(view.Title)
	if view.ID == "" || view.Title == "" || render == nil {
		return nil, errors.New("view id と title が必要です")
	}
	if err := plugin.ValidateIcon(view.Icon); err != nil {
		return nil, err
	}
	h.app.plugins.views = slices.DeleteFunc(h.app.plugins.views, func(rv registeredView) bool {
		return rv.view.PluginID == view.PluginID && rv.view.ID == view.ID
	})
	h.app.plugins.views = append(h.app.plugins.views, registeredView{view: view, render: render})
	h.app.pluginPanelWindow(pluginPanelID(view.PluginID, view.ID))
	h.app.bumpDock()
	id := view.ID
	return func() {
		h.app.plugins.views = slices.DeleteFunc(h.app.plugins.views, func(rv registeredView) bool {
			return rv.view.PluginID == h.manifest.ID && rv.view.ID == id
		})
		h.app.bumpDock()
	}, nil
}

func (h *scopedNativeHost) RegisterScreen(screen plugin.Screen, render func()) (func(), error) {
	if err := h.require(plugin.PermViews); err != nil {
		return nil, err
	}
	screen.PluginID = h.manifest.ID
	screen.ID = strings.TrimSpace(screen.ID)
	screen.Title = strings.TrimSpace(screen.Title)
	if screen.ID == "" || screen.Title == "" || render == nil {
		return nil, errors.New("screen id と title が必要です")
	}
	if h.manifest.Icon == nil || len(h.manifest.Icon.Paths) == 0 {
		return nil, errors.New("画面を登録するプラグインにはmanifestのiconが必要です")
	}
	if err := plugin.ValidateIcon(screen.Icon); err != nil {
		return nil, err
	}
	h.app.plugins.screens = slices.DeleteFunc(h.app.plugins.screens, func(rs registeredScreen) bool {
		return rs.screen.PluginID == screen.PluginID && rs.screen.ID == screen.ID
	})
	h.app.plugins.screens = append(h.app.plugins.screens, registeredScreen{screen: screen, render: render})
	h.app.bumpTopbar()
	id := screen.ID
	return func() {
		h.app.plugins.screens = slices.DeleteFunc(h.app.plugins.screens, func(rs registeredScreen) bool {
			return rs.screen.PluginID == h.manifest.ID && rs.screen.ID == id
		})
		if h.app.plugins.screenOpen && h.app.activePluginScreen() == nil {
			h.app.plugins.screenOpen = false
			h.app.bumpApp()
		}
	}, nil
}

func (h *scopedNativeHost) RegisterModal(modal plugin.Modal, render func()) (func(), error) {
	if err := h.require(plugin.PermViews); err != nil {
		return nil, err
	}
	modal.PluginID = h.manifest.ID
	modal.ID = strings.TrimSpace(modal.ID)
	modal.Title = strings.TrimSpace(modal.Title)
	if modal.ID == "" || modal.Title == "" || render == nil {
		return nil, errors.New("modal id と title が必要です")
	}
	h.app.plugins.modals = slices.DeleteFunc(h.app.plugins.modals, func(rm registeredModal) bool {
		return rm.modal.PluginID == modal.PluginID && rm.modal.ID == modal.ID
	})
	h.app.plugins.modals = append(h.app.plugins.modals, registeredModal{modal: modal, render: render})
	id := modal.ID
	return func() {
		h.app.plugins.modals = slices.DeleteFunc(h.app.plugins.modals, func(rm registeredModal) bool {
			return rm.modal.PluginID == h.manifest.ID && rm.modal.ID == id
		})
		if h.app.plugins.activeModalKey == h.manifest.ID+":"+id {
			h.app.plugins.activeModalKey = ""
			h.app.bumpModals()
		}
	}, nil
}

func (h *scopedNativeHost) OpenView(id string) error {
	if err := h.require(plugin.PermViews); err != nil {
		return err
	}
	for _, sc := range h.app.plugins.screens {
		if sc.screen.PluginID == h.manifest.ID && sc.screen.ID == id {
			h.app.openPluginScreen(sc.screen.PluginID + ":" + sc.screen.ID)
			h.app.bumpApp()
			return nil
		}
	}
	for _, v := range h.app.plugins.views {
		if v.view.PluginID == h.manifest.ID && v.view.ID == id {
			h.app.closePluginScreen()
			h.app.openPanel(h.app.pluginPanelWindow(pluginPanelID(v.view.PluginID, v.view.ID)))
			h.app.bumpApp()
			return nil
		}
	}
	return fmt.Errorf("登録されていないviewです: %s", id)
}

func (h *scopedNativeHost) OpenModal(id string) error {
	if err := h.require(plugin.PermViews); err != nil {
		return err
	}
	for _, m := range h.app.plugins.modals {
		if m.modal.PluginID == h.manifest.ID && m.modal.ID == id {
			h.app.plugins.activeModalKey = h.manifest.ID + ":" + id
			h.app.bumpModals()
			return nil
		}
	}
	return fmt.Errorf("登録されていないmodalです: %s", id)
}

func (h *scopedNativeHost) CloseModal(id string) bool {
	if err := h.require(plugin.PermViews); err != nil {
		return false
	}
	active := h.app.activePluginModal()
	if active == nil || active.modal.PluginID != h.manifest.ID {
		return false
	}
	if id != "" && active.modal.ID != id {
		return false
	}
	h.app.plugins.activeModalKey = ""
	h.app.bumpModals()
	return true
}

func (h *scopedNativeHost) SetStatusItem(item plugin.StatusItem) error {
	if err := h.require(plugin.PermStatusBar); err != nil {
		return err
	}
	item.PluginID = h.manifest.ID
	item.ID = strings.TrimSpace(item.ID)
	item.Text = strings.TrimSpace(item.Text)
	item.Tooltip = strings.TrimSpace(item.Tooltip)
	item.CommandID = strings.TrimSpace(item.CommandID)
	if item.ID == "" || item.Text == "" || len(utf16.Encode([]rune(item.Text))) > 160 {
		return errors.New("status itemのidと160文字以内のtextが必要です")
	}
	h.app.plugins.statusItems = slices.DeleteFunc(h.app.plugins.statusItems, func(it plugin.StatusItem) bool {
		return it.PluginID == item.PluginID && it.ID == item.ID
	})
	h.app.plugins.statusItems = append(h.app.plugins.statusItems, item)
	h.app.bumpStatus()
	return nil
}

func (h *scopedNativeHost) RemoveStatusItem(id string) error {
	if err := h.require(plugin.PermStatusBar); err != nil {
		return err
	}
	h.app.plugins.statusItems = slices.DeleteFunc(h.app.plugins.statusItems, func(it plugin.StatusItem) bool {
		return it.PluginID == h.manifest.ID && it.ID == id
	})
	h.app.bumpStatus()
	return nil
}

func (h *scopedNativeHost) OnDidChangeWorkspace(fn func(plugin.WorkspaceSnapshot)) func() {
	if fn == nil {
		return func() {}
	}
	h.app.plugins.nextSubID++
	id := h.app.plugins.nextSubID
	h.app.plugins.workspaceSubs = append(h.app.plugins.workspaceSubs, workspaceListener{
		id: id, pluginID: h.manifest.ID, fn: fn,
	})
	return func() {
		h.app.plugins.workspaceSubs = slices.DeleteFunc(h.app.plugins.workspaceSubs, func(s workspaceListener) bool {
			return s.id == id
		})
	}
}

func (h *scopedNativeHost) OnDidChangeTextDocument(fn func(plugin.DocumentChange)) func() {
	if fn == nil || !h.manifest.HasPermission(plugin.PermDocumentRead) {
		return func() {}
	}
	h.app.plugins.nextSubID++
	id := h.app.plugins.nextSubID
	h.app.plugins.documentSubs = append(h.app.plugins.documentSubs, documentListener{
		id: id, pluginID: h.manifest.ID, fn: fn,
	})
	return func() {
		h.app.plugins.documentSubs = slices.DeleteFunc(h.app.plugins.documentSubs, func(s documentListener) bool {
			return s.id == id
		})
	}
}

func (h *scopedNativeHost) OnDidChangeSelection(fn func(plugin.Selection)) func() {
	if fn == nil || !h.manifest.HasPermission(plugin.PermDocumentSelection) {
		return func() {}
	}
	h.app.plugins.nextSubID++
	id := h.app.plugins.nextSubID
	h.app.plugins.selectionSubs = append(h.app.plugins.selectionSubs, selectionListener{
		id: id, pluginID: h.manifest.ID, fn: fn,
	})
	return func() {
		h.app.plugins.selectionSubs = slices.DeleteFunc(h.app.plugins.selectionSubs, func(s selectionListener) bool {
			return s.id == id
		})
	}
}
