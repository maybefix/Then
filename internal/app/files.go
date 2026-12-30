package app

import (
	"errors"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo"
	"thennative/internal/document"
	"thennative/internal/editor"
	"thennative/internal/platform"
)

var textFilters = []mygo.FileFilter{
	{Name: "UTF-8 テキスト", Extensions: []string{"txt", "md"}},
	{Name: "すべてのファイル", Extensions: []string{"*"}},
}

func (a *application) selectTab(tab *manuscriptTab) {
	if a.active != nil && a.active != tab {
		if a.palette.def.isGraph() {
			a.sheetMotion = a.motionStart()
		}
		a.active.editor.UnmarkText()
		a.rememberTabPosition(a.active)
	}
	tab.panelOnly = false
	a.followTabSwitch(a.active, tab)
	a.active, a.revealTab, a.status = tab, tab, ""
	a.breadcrumb.open = false
	a.home.canvas = false
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.corkboard.open = false
	a.closeContinuousMode()
	a.closePluginScreen()
	a.closeExportStudio()
	if a.libraryGate && a.project != nil {
		if a.scopeActive == nil {
			a.scopeActive = make(map[string]*manuscriptTab)
		}
		a.scopeActive[projectSearchPath(a.project.Path)] = tab
	}
	tab.editor.Focus()
	a.rememberFile(tab.file.Path)
	a.bumpApp()
}

func (a *application) addTab(text string, file document.File) *manuscriptTab {
	tab := a.newTab(text, file)
	a.insertTabAfter(tab, a.active)
	a.selectTab(tab)
	return tab
}

// newTab makes a tab of the current work without showing it.
func (a *application) newTab(text string, file document.File) *manuscriptTab {
	tab := &manuscriptTab{editor: editor.New(text, platform.DefaultFont(), float32(a.settings.size)), file: file}
	tab.editor.SetMenuStyle(a.contextMenuStyle)
	if a.libraryGate && a.project != nil {
		tab.scope = a.project.Path
	}
	if position, ok := a.savedCursor(file.Path); ok && file.Path != "" {
		tab.editor.RestoreCaret(position.Offset, position.Length)
	}
	a.wireEditor(tab)
	return tab
}

func (a *application) insertTabAfter(tab, after *manuscriptTab) {
	index := slices.Index(a.tabs, after) + 1
	a.tabs = slices.Insert(a.tabs, index, tab)
	if !tab.panelOnly {
		a.startTabMotion(tabMotion{opening: tab})
	}
	a.bumpTabs()
}

func (a *application) finishFileAction() {
	a.busy = false
	a.focusManuscript()
	a.bumpAll()
}

func (a *application) focusManuscript() {
	if a.corkboard.open && a.corkboard.sectionEdit != nil && a.corkboard.sectionEdit.editor != nil {
		a.corkboard.sectionEdit.editor.Focus()
		return
	}
	if a.continuous.open && a.continuous.view != nil {
		a.continuous.view.Focus()
		return
	}
	if a.active != nil {
		a.active.editor.Focus()
	}
}

func (a *application) visibleTabs() []*manuscriptTab {
	var tabs []*manuscriptTab
	for _, tab := range a.tabs {
		if tab.panelOnly {
			continue
		}
		if !a.libraryGate || a.project == nil || tab == a.active || tab.scope == "" || samePath(tab.scope, a.project.Path) {
			tabs = append(tabs, tab)
		}
	}
	return tabs
}

func confirmDiscard(w *mygo.Window, message string) bool {
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: w, Type: mygo.MessageWarning, Title: "未保存の変更",
		Message: message, Buttons: []string{"キャンセル", "破棄する"},
		DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	})
	return err == nil && answer.Button == 1
}

func (a *application) otherOpenFiles(except *manuscriptTab) []document.File {
	files := make([]document.File, 0, len(a.tabs))
	for _, tab := range a.tabs {
		if tab != except && tab.file.Path != "" {
			files = append(files, tab.file)
		}
	}
	return files
}

func (a *application) open() {
	if a.busy {
		return
	}
	a.busy = true
	var current string
	if a.active != nil {
		current = a.active.file.Path
	} else if a.project != nil {
		current = a.project.Path
	}
	files := a.otherOpenFiles(nil)
	go func() {
		paths, err := a.showOpenDialog(mygo.OpenDialogOptions{
			Parent: a.window, Title: "ファイルを開く", DefaultPath: current, Filters: textFilters,
		})
		if err == nil && len(paths) != 0 {
			a.readTab(paths[0], files, nil)
			return
		}
		a.postFileResult(func() {
			defer a.finishFileAction()
			if err != nil {
				a.status = "開けませんでした • " + err.Error()
			}
		})
	}()
}

func (a *application) openProject() {
	if a.busy {
		return
	}
	a.busy = true
	var current string
	if a.project != nil {
		current = a.project.Path
	} else if a.active != nil && a.active.file.Path != "" {
		current = filepath.Dir(a.active.file.Path)
	}
	if a.libraryGate {
		// Works open inside a library; others are offered for import (portal.go).
		a.busy = false
		a.pickFolder("フォルダーを開く", current, a.openWorkspace)
		return
	}
	go func() {
		paths, err := a.showOpenDialog(mygo.OpenDialogOptions{
			Parent: a.window, Title: "フォルダーを開く", DefaultPath: current, Directory: true,
		})
		var project *document.Project
		if err == nil && len(paths) != 0 {
			project, err = document.ReadProject(paths[0])
		}
		a.postFileResult(func() {
			defer a.finishFileAction()
			if err != nil {
				a.status = "フォルダーを開けませんでした • " + err.Error()
				return
			}
			if project != nil {
				a.setProjectWithReferences(project)
				a.projectSearch.invalidateDisk()
			}
		})
	}()
}

func (a *application) setProjectWithReferences(project *document.Project) {
	changed := a.project == nil || projectSearchPath(a.project.Path) != projectSearchPath(project.Path)
	if !changed {
		a.setProject(project)
		return
	}
	a.session.restoring = true
	defer func() {
		a.restoreWorkspaceReferences(project)
		a.session.restoring = false
		a.syncSession()
	}()
	a.setProject(project)
}

func (a *application) setProject(project *document.Project) {
	changed := a.project == nil || projectSearchPath(a.project.Path) != projectSearchPath(project.Path)
	defer func() {
		if changed {
			a.openCheckpoints()
			a.loadProofreadProject()
			a.loadPluginProjectAnchors()
		}
	}()
	if changed {
		if a.project != nil {
			a.flushSectionEdit(true)
			a.saveWorkspaceReferences(a.project.Path)
			a.session.signature = ""
		}
		for _, entry := range a.plugins.entries {
			if hook, ok := entry.impl.(interface{ BeforeWorkspaceChange() }); ok && entry.active {
				hook.BeforeWorkspaceChange()
			}
		}
		a.collapsedFolders, a.focusedFolder = nil, ""
		a.breadcrumb = breadcrumbState{}
		a.home.canvas = false
		a.corkboard = corkboardState{}
		a.closeContinuousMode()
		for len(a.references) > 0 {
			a.hidePanel(&a.references[0].panel, panelClosed)
		}
		a.loadTreeCollapse(project)
	}
	a.project, a.status = project, ""
	if a.textTemplates.root != project.LibraryRoot {
		a.loadTextTemplates()
	}
	a.libraryDisplayName = ""
	if project.LibraryRoot != "" {
		a.libraryDisplayName = document.LibraryName(project.LibraryRoot)
	}
	a.replacement = projectReplacement{}
	if a.libraryGate {
		a.rememberWorkspace(project)
	}
	if project.LibraryRoot == "" && a.projectSearch.scope == searchLibrary {
		a.projectSearch.scope = searchProject
	}
	a.bumpApp()
}

func (a *application) openPath(path string, afterOpen func(*manuscriptTab)) {
	if a.busy {
		return
	}
	a.busy = true
	go a.readTab(path, a.otherOpenFiles(nil), afterOpen)
}

// readTab runs while file actions are disabled and only changes tabs on the UI thread.
func (a *application) readTab(path string, open []document.File, afterOpen func(*manuscriptTab)) {
	var existing, file document.File
	for _, candidate := range open {
		if candidate.MatchesPath(path) {
			existing = candidate
			break
		}
	}
	var text string
	var err error
	if existing.Path == "" {
		text, file, err = document.Read(path)
	}
	a.postFileResult(func() {
		defer a.finishFileAction()
		if err != nil {
			a.status = "開けませんでした • " + err.Error()
			if afterOpen != nil {
				afterOpen(nil)
			}
			return
		}
		var tab *manuscriptTab
		i := slices.IndexFunc(a.tabs, func(tab *manuscriptTab) bool {
			return existing.Path != "" && tab.file.Path == existing.Path
		})
		if i >= 0 {
			tab = a.tabs[i]
			a.selectTab(tab)
		} else {
			tab = a.addTab(text, file)
		}
		if afterOpen != nil {
			afterOpen(tab)
		}
	})
}

func (a *application) save(saveAs bool) {
	a.flushSectionEdit(true)
	tab := a.currentEditingTab()
	if a.busy || tab == nil {
		return
	}
	tab.editor.UnmarkText()
	if !saveAs && tab.file.Path != "" && (!tab.editor.Dirty() || tab.save.autosaving) {
		tab.editor.Focus()
		return
	}
	a.busy, a.saving = true, tab
	a.bumpStatus()
	a.bumpTopbar()
	snapshot, current, open := tab.editor.Text(), tab.file, a.otherOpenFiles(tab)
	go func() {
		path := current.Path
		var saved document.File
		var err error
		if saveAs || path == "" {
			hint := path
			if hint == "" {
				hint = "文書.txt"
			}
			path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent: a.window, Title: "ファイルを保存", DefaultPath: hint, Filters: textFilters,
			})
		}
		if err == nil && path != "" {
			for _, candidate := range open {
				if candidate.MatchesPath(path) {
					err = errors.New("保存先は別のタブで開いています")
					break
				}
			}
			if err == nil {
				saved, err = current.Save(path, snapshot)
			}
		}
		a.window.Update(func() {
			defer a.finishFileAction()
			a.saving = nil
			if err != nil {
				tab.saveError = err.Error()
				if errors.Is(err, document.ErrFileChanged) && !errors.Is(err, document.ErrFileMissing) && !saveAs {
					tab.save.conflict = true
				}
			} else if saved.Path != "" {
				tab.editor.MarkSaved()
				tab.file, tab.saveError = saved, ""
				tab.save.failed, tab.save.conflict = false, false
				a.noteRecovery(tab)
				a.updateTreeTab(tab)
				if saveAs {
					for _, r := range a.references {
						if r.tab == tab {
							r.path = saved.Path
						}
					}
					a.invalidateTreeData()
				}
				a.projectSearch.invalidateDisk()
				a.links.refresh = true
				a.updateLinkIndex()
				a.status = ""
			}
		})
	}()
}

func (a *application) closeTab(tab *manuscriptTab) {
	if a.busy || tab == nil {
		return
	}
	for _, r := range a.references {
		if r.tab == tab && len(a.visibleTabs()) > 1 {
			visible := a.visibleTabs()
			index := slices.Index(visible, tab)
			if index >= 0 {
				a.startTabMotion(tabMotion{index: index, label: tab.name(), count: len(visible)})
			}
			tab.panelOnly = true
			a.leaveTab(tab, index)
			return
		}
	}
	if !tab.editor.Dirty() {
		a.removeTab(tab)
		return
	}
	a.busy = true
	name := tab.name()
	go func() {
		discard := confirmDiscard(a.window, "「"+name+"」の未保存の変更を破棄しますか？")
		a.window.Update(func() {
			if discard {
				a.removeTab(tab)
			}
			a.finishFileAction()
		})
	}()
}

func (a *application) removeTab(tab *manuscriptTab) {
	index := slices.Index(a.tabs, tab)
	if index < 0 {
		return
	}
	a.detachTab(tab, index)
	if tab.file.Path != "" {
		a.closed = append(a.closed, tab.file)
		if len(a.closed) > 10 {
			a.closed = slices.Delete(a.closed, 0, 1)
		}
	}
}

func (a *application) detachTab(tab *manuscriptTab, index int) {
	for _, r := range a.references {
		if r.tab == tab {
			tab.panelOnly = false
			a.hidePanel(&r.panel, panelClosed)
			break
		}
	}
	a.rememberTabPosition(tab)
	if tab.save.recoveryDir != "" && a.recovery != nil {
		// The person chose what to keep (Tauri's forgetDocumentJournal).
		a.recovery.put(tab.save.recoveryDir, nil)
		tab.save.recoveryDir = ""
	}
	visible := a.visibleTabs()
	visibleIndex := slices.Index(visible, tab)
	if visibleIndex >= 0 {
		a.startTabMotion(tabMotion{index: visibleIndex, label: tab.name(), count: len(visible)})
	}
	a.tabs = slices.Delete(a.tabs, index, index+1)
	a.leaveTab(tab, visibleIndex)
}
func (a *application) leaveTab(tab *manuscriptTab, visibleIndex int) {
	for scope, selected := range a.scopeActive {
		if selected == tab {
			delete(a.scopeActive, scope)
		}
	}
	if tab != a.active {
		split := a.split
		a.dropStaleSplit()
		if split != a.split {
			a.bumpApp()
		} else {
			a.bumpTabs()
		}
		return
	}
	a.active, a.revealTab = nil, nil
	a.quickFindOpen, a.quickFind.focus = false, false
	if visible := a.visibleTabs(); len(visible) > 0 {
		a.selectTab(visible[min(max(0, visibleIndex), len(visible)-1)])
	} else if a.project == nil {
		a.addTab("", document.File{})
	} else {
		a.refreshScopeHome()
		a.bumpApp()
	}
}

func (a *application) reopenTab() {
	if a.busy || len(a.closed) == 0 {
		return
	}
	i := len(a.closed) - 1
	path := a.closed[i].Path
	a.closed = slices.Delete(a.closed, i, i+1)
	a.openPath(path, nil)
}

func (a *application) onClose(ev *mygo.CloseEvent) {
	if !a.allowClose && !a.busy {
		a.saveOnClose()
	}
	dirty := a.unsavedOutsideRecovery()
	if a.allowClose || !a.busy && !dirty {
		a.exitNativeFullscreenOnClose()
		a.rememberTabPosition(a.active)
		a.rememberBesidePosition()
		a.session.signature = ""
		a.syncSession()
		a.flushPluginAnchorsNow()
		a.closeRecovery()
		return
	}
	ev.PreventDefault()
	if a.busy {
		return
	}
	a.busy = true
	go func() {
		discard := confirmDiscard(a.window, "開いているタブの未保存の変更を破棄しますか？")
		a.window.Update(func() {
			a.finishFileAction()
			if discard {
				a.allowClose = true
				a.window.Close()
			}
		})
	}()
}
