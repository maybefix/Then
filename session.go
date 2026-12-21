package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

// The restart state follows Then 6b8766b: the work's tabs in
// documentTabsByWorkspace, cursorPositions per manuscript, the tree's closed
// folders and file outlines per work, settings.writingMode, and the floating
// panels (Tauri's then:floating-panels:v1) in floatingPanels.

const (
	filesPanelID       = "files"
	searchPanelID      = "search"
	scenePanelID       = "scene"
	connectionsPanelID = "connections"
	propertiesPanelID  = "properties"
	ideaPanelID        = "idea"
	proofreadPanelID   = "proof"
)

type panelID struct {
	id    string
	panel *panelWindow
}

func (a *application) panelIDs() []panelID {
	p := &a.panels
	ids := []panelID{{filesPanelID, &p.outline}, {searchPanelID, &p.search}, {scenePanelID, &p.scene},
		{connectionsPanelID, &p.connections}, {propertiesPanelID, &p.properties}, {ideaPanelID, &p.ideas},
		{proofreadPanelID, &p.proofread}, {"text-templates", &p.textTemplates}}
	for _, rv := range a.plugins.views {
		id := pluginPanelID(rv.view.PluginID, rv.view.ID)
		ids = append(ids, panelID{id, a.pluginPanelWindow(id)})
	}
	return ids
}

type sessionState struct {
	signature string
	scopes    map[string]string // workspaceTabsKey → path of works entered this run
	// panelsLoaded reports that the state file had a panel layout when the
	// application started. Without one, the first manuscript of a restored
	// work opens the file panel as before.
	panelsLoaded bool
	// restoring suppresses syncSession while switching workspaces so a mid-switch
	// UI invalidation cannot overwrite the incoming workspace's saved panels
	// before they are restored.
	restoring bool
}

func panelStatusName(status panelStatus) string {
	switch status {
	case panelOpen:
		return "open"
	case panelMinimized:
		return "minimized"
	}
	return "closed"
}

func (a *application) panelLayout() *panelLayout {
	p := &a.panels
	layout := &panelLayout{Entries: map[string]panelRecord{}, Order: []string{}, Restore: []string{}, Outline: "all"}
	if p.showHeadings {
		layout.Outline = "current"
	}
	panels := a.panelIDs()
	// Tauri's order: the panels drawn last are in front.
	slices.SortStableFunc(panels, func(x, y panelID) int {
		return slices.Index(p.order, x.panel) - slices.Index(p.order, y.panel)
	})
	known := func(id string) bool { return slices.ContainsFunc(panels, func(x panelID) bool { return x.id == id }) }
	// Panels Go does not have (e.g. plugin views, reference cards) keep
	// their records, before Go's own in the order.
	if old := a.state.Panels; old != nil {
		for _, id := range old.Order {
			if record, ok := old.Entries[id]; ok && !known(id) && !slices.Contains(layout.Order, id) {
				layout.Order = append(layout.Order, id)
				layout.Entries[id] = record
			}
		}
		for id, record := range old.Entries {
			if !known(id) {
				layout.Entries[id] = record
			}
		}
		for _, id := range old.Restore {
			if !known(id) {
				layout.Restore = append(layout.Restore, id)
			}
		}
	}
	for _, item := range panels {
		record := panelRecord{Status: panelStatusName(item.panel.status), Snap: item.panel.snap.name()}
		if f := item.panel.frame; f.W > 0 && f.H > 0 {
			record.Frame = &panelFrame{float64(f.X), float64(f.Y), float64(f.W), float64(f.H)}
		}
		layout.Entries[item.id] = record
		if item.panel.status != panelClosed || record.Frame != nil || record.Snap != "" {
			layout.Order = append(layout.Order, item.id)
		}
		if item.panel.restore {
			layout.Restore = append(layout.Restore, item.id)
		}
	}
	if p.leftDock.width > 0 || p.leftDock.ratio > 0 || p.rightDock.width > 0 || p.rightDock.ratio > 0 {
		layout.Dock = &panelDockLayout{
			LeftWidth:  float64(p.leftDock.width),
			LeftRatio:  float64(p.leftDock.ratio),
			RightWidth: float64(p.rightDock.width),
			RightRatio: float64(p.rightDock.ratio),
		}
	}
	return layout
}

// applyPanelLayout restores the panels from the state file, as Tauri's
// loadLayout reads its stored layout.
func (a *application) applyPanelLayout(layout *panelLayout) {
	if layout == nil || layout.Entries == nil {
		return
	}
	p := &a.panels
	a.session.panelsLoaded = true
	p.showHeadings = layout.Outline == "current"
	byID := map[string]*panelWindow{}
	for _, item := range a.panelIDs() {
		byID[item.id] = item.panel
	}
	for id, panel := range byID {
		record, ok := layout.Entries[id]
		if !ok {
			continue
		}
		switch record.Status {
		case "open":
			panel.status = panelOpen
		case "minimized":
			panel.status = panelMinimized
		default:
			panel.status = panelClosed
		}
		if f := record.Frame; f != nil && finite(f.X, f.Y, f.Width, f.Height) && f.Width > 0 && f.Height > 0 {
			panel.frame = ui.Rect{X: float32(f.X), Y: float32(f.Y), W: float32(f.Width), H: float32(f.Height)}
		}
		panel.snap = parsePanelSnapZone(record.Snap)
		panel.restore = slices.Contains(layout.Restore, id) && panel.status == panelMinimized
	}
	if d := layout.Dock; d != nil {
		if finite(d.LeftWidth) && d.LeftWidth > 0 {
			p.leftDock.width = max(minPanelWidth, min(float32(d.LeftWidth), maxDockWidth))
		}
		if finite(d.LeftRatio) && d.LeftRatio > 0 && d.LeftRatio < 1 {
			p.leftDock.ratio = max(0.2, min(float32(d.LeftRatio), 0.8))
		}
		if finite(d.RightWidth) && d.RightWidth > 0 {
			p.rightDock.width = max(minPanelWidth, min(float32(d.RightWidth), maxDockWidth))
		}
		if finite(d.RightRatio) && d.RightRatio > 0 && d.RightRatio < 1 {
			p.rightDock.ratio = max(0.2, min(float32(d.RightRatio), 0.8))
		}
	}
	p.order = nil
	for _, id := range layout.Order {
		if panel := byID[id]; panel != nil {
			p.raise(panel)
		}
	}
}

func finite(values ...float64) bool {
	return !slices.ContainsFunc(values, func(v float64) bool { return math.IsNaN(v) || math.IsInf(v, 0) })
}

// applyStartupState applies the settings and panels read at startup.
func (a *application) applyStartupState() {
	switch a.state.WritingMode {
	case writingHorizontal:
		a.settings.horizontal = true
	case writingVertical:
		a.settings.horizontal = false
	}
	a.loadWritingSettings()
	a.applyPanelLayout(a.state.Panels)
}

func writingModeName(horizontal bool) string {
	if horizontal {
		return writingHorizontal
	}
	return writingVertical
}

// rememberTabPosition keeps the caret and viewport of a tab that is left,
// closed, or open when the work changes or the window closes.
func (a *application) rememberTabPosition(tab *manuscriptTab) {
	if tab == nil || tab.file.Path == "" {
		return
	}
	text := tab.editor.Text()
	caret := tab.editor.Selection().Caret() // UTF-16, the selection head as in Tauri
	if a.state.CursorPositions == nil {
		a.state.CursorPositions = map[string]cursorPosition{}
	}
	for key := range a.state.CursorPositions {
		if samePath(key, tab.file.Path) && key != tab.file.Path {
			delete(a.state.CursorPositions, key)
		}
	}
	position := cursorPosition{caret, text.UTF16Len()}
	if a.state.CursorPositions[tab.file.Path] != position {
		a.state.CursorPositions[tab.file.Path] = position
		a.session.signature = "" // Write it with the next sync.
	}
	if view, ok := tab.editor.ViewportState(); ok {
		tab.viewport = &viewportState{view.TextLength, writingModeName(view.Horizontal), view.AnchorOffset, view.AnchorRatio}
	}
}

func (a *application) savedCursor(path string) (cursorPosition, bool) {
	if position, ok := a.state.CursorPositions[path]; ok {
		return position, true
	}
	for key, position := range a.state.CursorPositions {
		if samePath(key, path) {
			return position, true
		}
	}
	return cursorPosition{}, false
}

// restoreTabViewport applies the saved viewport after newTab restores the caret.
func (tab *manuscriptTab) restoreTabViewport(view *viewportState) {
	if view != nil && (view.WritingMode == writingVertical || view.WritingMode == writingHorizontal) {
		tab.viewport = view
		tab.editor.RestoreViewport(editor.ViewportState{TextLength: view.TextLength,
			Horizontal: view.WritingMode == writingHorizontal, AnchorOffset: view.AnchorOffset, AnchorRatio: view.AnchorRatio})
	}
}

func (a *application) scopeTabs(scope string) []*manuscriptTab {
	var tabs []*manuscriptTab
	for _, tab := range a.tabs {
		if !tab.panelOnly && tab.scope != "" && samePath(tab.scope, scope) && tab.file.Path != "" {
			tabs = append(tabs, tab)
		}
	}
	return tabs
}

// workspaceSession is Then's createWorkspaceDocumentTabs for one work.
func (a *application) workspaceSession(scope string, previous workspaceTabs) workspaceTabs {
	tabs := a.scopeTabs(scope)
	active := a.scopeActive[projectSearchPath(scope)]
	if a.active != nil && samePath(a.active.scope, scope) {
		active = a.active
	}
	session := workspaceTabs{Tabs: make([]persistedTab, 0, len(tabs)), ActiveIndex: max(0, slices.Index(tabs, active)),
		UpdatedAt: previous.UpdatedAt}
	for _, tab := range tabs {
		saved := persistedTab{Path: tab.file.Path, Name: tab.name(), ActiveOutlineLine: json.RawMessage("null"),
			ViewportState: tab.viewport}
		if hash := tab.file.Hash(); hash != "" {
			saved.ContentHash = &hash
		}
		if id := tab.identity(); id != "" {
			saved.FileID = &id
		}
		session.Tabs = append(session.Tabs, saved)
	}
	return session
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for key, on := range m {
		if on {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}

// syncSession writes the restart state when the tabs, panels, tree or
// writing direction changed since the last write, like Tauri's debounced
// app-state save. It runs after each frame of the editor.
func (a *application) syncSession() {
	if a.statePath == "" || a.portalOpen() || a.session.restoring {
		return
	}
	a.state.WritingMode = writingModeName(a.settings.horizontal)
	a.state.Panels = a.panelLayout()
	a.storeWritingSettings()
	sessions := map[string]workspaceTabs{}
	for key, scope := range a.session.scopes {
		sessions[key] = a.workspaceSession(scope, a.state.DocumentTabs[key])
	}
	var folders, outlines []string
	var refs []persistedReferencePanel
	if a.project != nil {
		folders, outlines = sortedKeys(a.collapsedFolders), sortedKeys(a.collapsedFileOutlines)
		refs = a.currentWorkspaceReferences()
	}
	signature, _ := json.Marshal([]any{a.state.WritingMode, a.state.Panels, sessions, folders, outlines, refs, a.state.settings})
	if string(signature) == a.session.signature {
		return
	}
	a.session.signature = string(signature)
	if a.state.DocumentTabs == nil {
		a.state.DocumentTabs = map[string]workspaceTabs{}
	}
	now := a.now().UnixMilli()
	for key, session := range sessions {
		previous := a.state.DocumentTabs[key]
		previous.UpdatedAt = session.UpdatedAt
		before, _ := json.Marshal(previous)
		after, _ := json.Marshal(session)
		if string(before) != string(after) || session.UpdatedAt == 0 {
			session.UpdatedAt = now
		}
		a.state.DocumentTabs[key] = session
	}
	if a.project != nil {
		setList := func(m *map[string][]string, values []string) {
			if *m == nil {
				*m = map[string][]string{}
			}
			for key := range *m {
				if samePath(key, a.project.Path) {
					delete(*m, key)
				}
			}
			if len(values) > 0 {
				(*m)[a.project.Path] = values
			}
		}
		setList(&a.state.CollapsedFolders, folders)
		setList(&a.state.CollapsedOutlines, outlines)
		a.setWorkspaceReferences(a.project.Path, refs)
	}
	a.saveState()
}

// loadTreeCollapse reads the work's closed folders and file outlines.
func (a *application) loadTreeCollapse(project *document.Project) {
	read := func(m map[string][]string, key func(string) string) map[string]bool {
		var out map[string]bool
		for workspace, paths := range m {
			if !samePath(workspace, project.Path) {
				continue
			}
			for _, path := range paths {
				if out == nil {
					out = map[string]bool{}
				}
				out[key(path)] = true
			}
		}
		return out
	}
	a.collapsedFolders = read(a.state.CollapsedFolders, func(path string) string { return path })
	a.collapsedFileOutlines = read(a.state.CollapsedOutlines, treePathKey)
}

// noteScope records a work whose tabs this run writes back.
func (a *application) noteScope(path string) {
	if a.session.scopes == nil {
		a.session.scopes = map[string]string{}
	}
	a.session.scopes[workspaceTabsKey(path)] = path
}

type restoredTab struct {
	saved persistedTab
	path  string
	index int
}

// restoreWorkspaceTabs is Then's loadWorkspaceDocumentTabs: a saved tab is
// found by its path, or else by a file ID or content hash that only one
// unclaimed manuscript has. It returns the restore notice ("" for none) and
// whether any tab opened.
func (a *application) restoreWorkspaceTabs(project *document.Project) (string, bool) {
	session, ok := a.state.DocumentTabs[workspaceTabsKey(project.Path)]
	if !ok || len(session.Tabs) == 0 {
		return "", false
	}
	files := project.TextFiles()
	byPath := make(map[string]string, len(files))
	for _, entry := range files {
		byPath[workspaceTabsKey(entry.Path)] = entry.Path
	}
	var ids, hashes map[string][]string
	identify := func() {
		if ids != nil {
			return
		}
		ids, hashes = map[string][]string{}, map[string][]string{}
		for _, entry := range files {
			if id := document.FileID(entry.Path); id != "" {
				ids[id] = append(ids[id], entry.Path)
			}
			if _, file, err := document.Read(entry.Path); err == nil && file.Hash() != "" {
				hashes[file.Hash()] = append(hashes[file.Hash()], entry.Path)
			}
		}
	}
	used := map[string]bool{}
	unique := func(candidates []string) string {
		var found string
		for _, path := range candidates {
			if !used[workspaceTabsKey(path)] {
				if found != "" {
					return ""
				}
				found = path
			}
		}
		return found
	}
	var restored []restoredTab
	var missing []string
	moved := 0
	for i, saved := range session.Tabs {
		path := byPath[workspaceTabsKey(saved.Path)]
		if used[workspaceTabsKey(path)] {
			path = ""
		}
		if path == "" && saved.FileID != nil {
			identify()
			path = unique(ids[*saved.FileID])
		}
		if path == "" && saved.ContentHash != nil {
			identify()
			path = unique(hashes[*saved.ContentHash])
		}
		if path == "" {
			missing = append(missing, saved.Name)
			continue
		}
		used[workspaceTabsKey(path)] = true
		restored = append(restored, restoredTab{saved, path, i})
	}
	var opened []*manuscriptTab
	var sources []int
	for _, r := range restored {
		text, file, err := document.Read(r.path)
		if err != nil {
			missing = append(missing, r.saved.Name)
			continue
		}
		if !samePath(r.path, r.saved.Path) {
			moved++
			// Tauri moves the remembered cursor with the tab.
			if position, ok := a.savedCursor(r.saved.Path); ok {
				for key := range a.state.CursorPositions {
					if samePath(key, r.saved.Path) {
						delete(a.state.CursorPositions, key)
					}
				}
				a.state.CursorPositions[r.path] = position
			}
		}
		tab := a.newTab(text, file)
		tab.scope = project.Path
		tab.restoreTabViewport(r.saved.ViewportState)
		opened = append(opened, tab)
		sources = append(sources, r.index)
	}
	var notice []string
	if moved > 0 {
		notice = append(notice, fmt.Sprintf("移動したタブ %d件を追跡しました", moved))
	}
	if len(missing) > 0 {
		notice = append(notice, fmt.Sprintf("見つからないタブ %d件を除外しました", len(missing)))
	}
	if len(opened) == 0 {
		return strings.Join(notice, " / "), false
	}
	active := slices.Index(sources, session.ActiveIndex)
	if active < 0 {
		active = slices.IndexFunc(sources, func(i int) bool { return i > session.ActiveIndex })
	}
	if active < 0 {
		active = len(opened) - 1
	}
	a.tabs = append(a.tabs, opened...)
	a.selectTab(opened[active])
	return strings.Join(notice, " / "), true
}

// identity is Then's fileId for the tab's file, read once per path.
func (tab *manuscriptTab) identity() string {
	if tab.fileIDPath != tab.file.Path {
		tab.fileIDPath, tab.fileID = tab.file.Path, document.FileID(tab.file.Path)
	}
	return tab.fileID
}
