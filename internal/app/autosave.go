package app

import (
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// Autosave follows Then 6b8766b (App.tsx): a manuscript tab with a file is
// written 700 ms after its last edit, without a setting. A save writes only
// over the file the tab read; when the file changed outside Then, the tab
// stops saving and asks, once it is the active tab, whether to load the file
// or overwrite it. Then does not watch files: an outside change is found
// when the next save is attempted.
const autosaveDelay = 700 * time.Millisecond

// tabSaveState is a tab's autosave and recovery bookkeeping.
type tabSaveState struct {
	afterAutosave func()
	seenRevision  uint64
	seenDirty     bool
	editedAt      time.Time
	autosaving    bool
	// failedRevision is the revision whose save failed; it is not tried
	// again until the text changes (as Tauri's effect waits for an edit).
	failed         bool
	failedRevision uint64
	// held is a text restored from recovery: like Tauri, it stays an unsaved
	// change until the next edit, and in the recovery area if the app closes.
	held         bool
	heldRevision uint64
	conflict     bool
	plannedHash  string
	recoveryDir  string
	fileID       string
	fileIDPath   string
}

// choicePrompt is Tauri's requestChoice dialog (AppDialogModal, "choice").
type choicePrompt struct {
	open                      bool
	kind                      string // "conflict" or "recovery"
	title, message, detail    string
	primaryLabel, secondLabel string
	tab                       *manuscriptTab
	item                      recoveryItem
	// kind "confirm": a question whose primary button runs confirm.
	// kind "choice": primary runs confirm, secondary runs secondary.
	danger    bool
	confirm   func()
	secondary func()
}

// wakeAfter asks for a frame after d, keeping a single timer.
func (a *application) wakeAfter(d time.Duration) {
	now := a.now()
	at := now.Add(d)
	if a.wakeAt.After(now) && !a.wakeAt.After(at) {
		return
	}
	a.wakeAt = at
	a.scheduleWake(d)
}

func (a *application) hasTab(tab *manuscriptTab) bool {
	return slices.Contains(a.tabs, tab) || a.continuousHasTab(tab)
}

// trackEdits notes each tab whose text changed since the last frame: its
// autosave waits again, and its recovery record follows.
func (a *application) trackEdits() {
	now := a.now()
	for _, tab := range a.allTrackedTabs() {
		s := &tab.save
		revision, dirty := tab.editor.Revision(), tab.editor.Dirty()
		if revision == s.seenRevision && dirty == s.seenDirty {
			continue
		}
		if revision != s.seenRevision {
			s.editedAt = now
		}
		s.seenRevision, s.seenDirty = revision, dirty
		if !tab.editor.Composing() {
			a.noteRecovery(tab)
		}
		if dirty && tab.file.Path != "" && a.autosaveDelay > 0 {
			a.wakeAfter(a.autosaveDelay)
		}
	}
}

// noteRecovery keeps the tab's recovery record in step: the whole text while
// it has unsaved edits, nothing once it is saved.
func (a *application) noteRecovery(tab *manuscriptTab) {
	r := a.recovery
	s := &tab.save
	if r == nil {
		return
	}
	if tab.file.Path == "" || !tab.editor.Dirty() {
		if s.recoveryDir != "" && !s.autosaving {
			r.put(s.recoveryDir, nil)
			s.recoveryDir = ""
		}
		return
	}
	if s.recoveryDir == "" {
		s.recoveryDir = r.newDir()
	}
	r.put(s.recoveryDir, a.recoveryRecord(tab, tab.file.Contents(tab.editor.Text().String())))
}

func (a *application) recoveryRecord(tab *manuscriptTab, contents string) *recoveryRecord {
	s := &tab.save
	if s.fileIDPath != tab.file.Path {
		s.fileID, s.fileIDPath = document.FileID(tab.file.Path), tab.file.Path
	}
	return &recoveryRecord{Format: recoveryFormat, Version: 1, Path: tab.file.Path, FileID: s.fileID,
		BaseHash: tab.file.Hash(), PlannedHash: s.plannedHash, UpdatedAt: a.now().UnixMilli(), Content: contents}
}

// runAutosaves starts the saves whose wait is over.
func (a *application) runAutosaves() {
	if a.autosaveDelay <= 0 || a.busy {
		return
	}
	now := a.now()
	for _, tab := range a.allTrackedTabs() {
		s := &tab.save
		if tab.file.Path == "" || s.autosaving || s.conflict || a.saving == tab || !tab.editor.Dirty() ||
			tab.editor.Composing() || s.failed && s.failedRevision == tab.editor.Revision() ||
			s.held && s.heldRevision == tab.editor.Revision() {
			continue
		}
		if wait := a.autosaveDelay - now.Sub(s.editedAt); wait > 0 {
			a.wakeAfter(wait)
			continue
		}
		a.autosave(tab)
	}
}

func (a *application) autosave(tab *manuscriptTab) {
	s := &tab.save
	revision, file, text := tab.editor.Revision(), tab.file, tab.editor.Text()
	contents := file.Contents(text.String())
	s.autosaving, s.plannedHash = true, document.HashText(contents)
	var planned chan struct{}
	if a.recovery != nil {
		if s.recoveryDir == "" {
			s.recoveryDir = a.recovery.newDir()
		}
		// Everything up to this text is on disk before the manuscript is touched.
		planned = a.recovery.put(s.recoveryDir, a.recoveryRecord(tab, contents))
	}
	go func() {
		if planned != nil {
			<-planned
		}
		saved, err := file.Save(file.Path, text)
		a.postFileResult(func() {
			a.finishAutosave(tab, file, revision, saved, err)
			if after := s.afterAutosave; after != nil {
				s.afterAutosave = nil
				after()
			}
		})
	}()
}

func (a *application) finishAutosave(tab *manuscriptTab, file document.File, revision uint64, saved document.File, err error) {
	s := &tab.save
	s.autosaving, s.plannedHash = false, ""
	if !a.hasTab(tab) {
		if s.recoveryDir != "" && err == nil && a.recovery != nil {
			a.recovery.put(s.recoveryDir, nil)
		}
		return
	}
	if tab.file.Path != file.Path {
		// The file moved while it was written (Then's own rename): keep the new path.
		saved = saved.Moved(tab.file.Path)
	}
	if err != nil {
		s.failed, s.failedRevision = true, revision
		switch {
		case errors.Is(err, document.ErrFileMissing):
			tab.saveError = err.Error()
		case errors.Is(err, document.ErrFileChanged):
			s.conflict = true
			tab.saveError = "ファイルが外部で変更されたため保存しませんでした（content changed）"
		default:
			tab.saveError = "保存できませんでした • " + err.Error()
		}
		a.noteRecovery(tab)
		a.bumpStatus()
		a.bumpTabs()
		a.bumpModals()
		return
	}
	if !tab.file.SameHeader(file) {
		// The front matter changed while the body was written: the tab
		// keeps it, and it stays unsaved (the revision moved on).
		saved = saved.WithHeaderOf(tab.file)
	}
	tab.file, tab.saveError, s.failed = saved, "", false
	tab.editor.MarkSavedAt(revision)
	s.seenDirty = tab.editor.Dirty()
	a.updateTreeTab(tab)
	a.projectSearch.invalidateDisk()
	a.links.refresh = true
	a.noteRecovery(tab)
	a.finishOverwriteToast()
	a.bumpStatus()
	a.bumpTabs()
	if a.panels.outline.status == panelOpen || a.panels.connections.status == panelOpen {
		a.bumpPanels()
	}
	a.bumpModals()
}

// --- dialogs --------------------------------------------------------------

func (a *application) modalOpen() bool {
	return a.prompt.open || a.linkChoice.open || a.fileDialog.open || a.templateDialog.open || a.textTemplates.dialog.open || a.helpOpen || a.choice.open || a.importResult.open ||
		a.replacement.detailsOpen || a.replacement.confirming || a.home.work.open || a.home.createOpen || a.settingsOpen || a.themePickerOpen ||
		a.ideas.quick || a.ideas.noteOpen
}

// offerPrompts opens the next recovery or conflict question, one at a time.
func (a *application) offerPrompts() {
	if a.modalOpen() || a.busy {
		return
	}
	// A text for a checkpoint is asked about when its work is open.
	if i := slices.IndexFunc(a.recoveryItems, a.recoveryAskable); i >= 0 {
		item := a.recoveryItems[i]
		primary := map[string]string{"tab": "未保存の変更として開く", "checkpoint": "チェックポイントに保存",
			"scratch": "新しいタブで開く"}[item.destination()]
		message := ""
		if item.path != "" {
			message = "「" + filepath.Base(item.path) + "」"
		}
		a.prompt = choicePrompt{open: true, kind: "recovery", title: "保存されていない編集が残っています",
			message: message, detail: item.path, primaryLabel: primary, secondLabel: "破棄", item: item}
		return
	}
	if a.portalOpen() {
		return
	}
	conflictTab := a.currentEditingTab()
	if conflictTab == nil || !conflictTab.save.conflict {
		conflictTab = nil
		for _, r := range a.references {
			if r.tab != nil && r.panel.status == panelOpen && r.tab.save.conflict {
				conflictTab = r.tab
				break
			}
		}
	}
	if conflictTab != nil {
		if conflictTab.file.Path == "" {
			conflictTab.save.conflict = false
			return
		}
		a.prompt = choicePrompt{open: true, kind: "conflict", title: "ほかのアプリでファイルが変更されました",
			message: "「" + conflictTab.name() + "」", detail: conflictTab.file.Path,
			primaryLabel: "ファイルの内容を読み込む", secondLabel: "この内容で上書きする", tab: conflictTab}
	}
}

// answerPrompt handles "primary", "secondary" or "" (closed).
func (a *application) answerPrompt(choice string) {
	p := a.prompt
	a.prompt = choicePrompt{}
	// The caret goes back to the manuscript, as after Tauri's dialogs.
	defer func() {
		if a.inWriteMode() {
			a.focusManuscript()
		}
	}()
	switch p.kind {
	case "confirm":
		if choice == "primary" && p.confirm != nil {
			p.confirm()
		}
	case "choice":
		if choice == "secondary" {
			if p.secondary != nil {
				p.secondary()
			}
		} else if p.confirm != nil {
			p.confirm()
		}
	case "recovery":
		// Closed or failed: the record stays and is offered at the next start.
		a.recoveryItems = slices.DeleteFunc(a.recoveryItems, func(item recoveryItem) bool { return item.id == p.item.id })
		if choice == "" {
			return
		}
		if choice == "primary" && !a.restoreRecovered(p.item) {
			return
		}
		if err := a.recovery.discard(p.item.id); err != nil {
			a.status = err.Error()
		}
	case "conflict":
		tab := p.tab
		if !a.hasTab(tab) {
			return
		}
		// Asked again only after the next save is refused too.
		tab.save.conflict = false
		switch choice {
		case "primary":
			a.reloadConflictedTab(tab)
		case "secondary":
			a.overwriteConflictedTab(tab)
		}
	}
}

// recoveryAskable says whether item can be asked about now: a text for a
// checkpoint waits until its work is open.
func (a *application) recoveryAskable(item recoveryItem) bool {
	if item.destination() != "checkpoint" {
		return true
	}
	work := a.checkpointWork()
	return work != "" && item.path != "" && within(item.path, work)
}

// keepBeforeConflictChoice puts the text that a choice about an outside
// change drops into a checkpoint of its work. A file outside the open work
// has nowhere to keep it, so the choice goes ahead.
func (a *application) keepBeforeConflictChoice(path, body, refused string) bool {
	work := a.checkpointWork()
	if work == "" || !within(path, work) {
		return true
	}
	id, err := a.storeTextInCheckpoint(path, body)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		return false
	}
	if id == "" {
		a.showToast(refused)
		return false
	}
	return true
}

func (a *application) reloadConflictedTab(tab *manuscriptTab) {
	if !a.keepBeforeConflictChoice(tab.file.Path, tab.editor.Text().String(), "チェックポイントに保存できなかったため、読み込みませんでした") {
		return
	}
	text, file, err := document.Read(tab.file.Path)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		return
	}
	tab.editor.Load(text)
	tab.file, tab.saveError = file, ""
	tab.save.failed = false
	a.noteRecovery(tab)
	a.showToast("「" + tab.name() + "」を読み込みました")
}

func (a *application) overwriteConflictedTab(tab *manuscriptTab) {
	text, disk, err := document.Read(tab.file.Path)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		return
	}
	if !a.keepBeforeConflictChoice(tab.file.Path, text, "チェックポイントに保存できなかったため、上書きしませんでした") {
		return
	}
	tab.file = tab.file.AcceptDisk(disk)
	tab.save.failed = false
	tab.save.editedAt = time.Time{}
	a.overwriteToast = tab
}

// restoreRecovered is Tauri's restoreRecoveredText.
func (a *application) restoreRecovered(item recoveryItem) bool {
	body := document.SplitContents(item.content)
	var existing *manuscriptTab
	if item.path != "" {
		for _, tab := range a.tabs {
			if tab.file.Path != "" && tab.file.MatchesPath(item.path) {
				existing = tab
				break
			}
		}
	}
	if item.destination() == "checkpoint" {
		// A file changed outside Then stays as it is; the text goes into a
		// checkpoint of its work.
		id, err := a.storeTextInCheckpoint(item.path, body)
		if err != nil {
			a.status = err.Error()
			a.showToast(err.Error())
			return false
		}
		if id == "" {
			return false
		}
		a.showToastAction("チェックポイントに保存しました", "見る", func() { a.openCheckpointStudio(id) })
		return true
	}
	a.leavePortal()
	if item.destination() != "tab" || existing != nil && existing.editor.Dirty() {
		// Kept apart from the open manuscript's own edits, and from a file
		// changed outside Then.
		tab := a.newTab(body, document.File{}.WithHeaderOfText(item.content))
		if item.path != "" {
			tab.untitledName = filepath.Base(item.path)
		}
		tab.scope = ""
		a.insertTabAfter(tab, a.active)
		a.selectTab(tab)
		return true
	}
	text, file, err := document.Read(item.path)
	if err != nil {
		a.status = "開けませんでした • " + err.Error()
		return false
	}
	tab := existing
	if tab == nil {
		tab = a.newTab(text, file)
		if a.project == nil || !within(file.Path, a.project.Path) {
			tab.scope = ""
		}
		a.insertTabAfter(tab, a.active)
	} else {
		tab.editor.Load(text)
		tab.file = file
	}
	// The recovered text's front matter, as Tauri restores the whole text.
	if recovered := file.WithHeaderOfText(item.content); !recovered.SameHeader(file) {
		tab.file = recovered
		tab.editor.Rename()
	}
	tab.editor.ReplaceSearchBody(body)
	tab.save.held, tab.save.heldRevision = true, tab.editor.Revision()
	a.selectTab(tab)
	return true
}

func (a *application) promptDialog() {
	c := ui.Current()
	if !a.prompt.open {
		a.offerPrompts()
	}
	p := &a.prompt
	if !p.open {
		return
	}
	colors := portalColors()
	sz := c.Size().Get()
	width, height := sz.Width, sz.Height
	openSig := ui.NewSignal(true)
	answered := false
	finish := func(ans string) {
		if answered {
			return
		}
		answered = true
		openSig.Set(false)
		a.answerPrompt(ans)
		a.bumpAll()
	}
	firstWatch := true
	ui.Watch(openSig.Get, func(v, _ bool) {
		if firstWatch {
			firstWatch = false
			return
		}
		if !v && !answered {
			finish("")
		}
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Hex("#000000").Alpha(.32)))
		panel.Key("choice dialog").Label(p.title).Style(
			style.Width(440), style.MaxWidth(max(0, width-32)), style.MaxHeight(max(0, height-32)),
			style.Background(colors.band), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Radius(10), style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Color: style.Hex("#000000").Alpha(.32)}),
		)
		ui.Row().Style(style.Padding(10, 14, 10, 14), style.Align(style.Center), style.Background(colors.page), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(p.title).Style(style.Grow(1), style.FontSize(15), style.FontWeight(650)).Role(ui.RoleHeading)
			closeButton := panelButton("閉じる", 28, 28, false).Style(buttonRadius(6))
			closeButton.Children(func() { panelIcon("close", 14, style.Palette.TextMuted) })
			closeButton.OnClick(func() { finish("") })
		})
		ui.Column().Style(style.Padding(14), style.Gap(12)).Children(func() {
			if p.message != "" {
				ui.Text(p.message).Style(style.FontSize(14), style.LineHeight(1.6))
			}
			if p.detail != "" {
				ui.Text(p.detail).Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(style.Palette.TextMuted))
			}
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				setupButton(colors, cmpOr(p.secondLabel, "キャンセル"), false, false).Style(style.MinWidth(88)).OnClick(func() {
					finish("secondary")
				})
				setupButton(colors, p.primaryLabel, false, true).Style(style.MinWidth(88)).AutoFocus().OnClick(func() {
					finish("primary")
				})
			})
		})
	})
}

// finishOverwriteToast reports the overwrite once its save is through.
func (a *application) finishOverwriteToast() {
	tab := a.overwriteToast
	if tab == nil || tab.save.autosaving {
		return
	}
	if !a.hasTab(tab) || tab.save.conflict || tab.save.failed {
		a.overwriteToast = nil
		return
	}
	if !tab.editor.Dirty() {
		a.overwriteToast = nil
		a.showToast("「" + tab.name() + "」を上書きしました")
	}
}

// --- closing ----------------------------------------------------------------

// saveOnClose writes every file tab with unsaved edits before the window
// closes. A tab that cannot be written keeps its recovery record, which the
// next start offers (Tauri leaves the journal for the same reason).
func (a *application) saveOnClose() {
	a.flushSectionEdit(true)
	for _, tab := range a.tabs {
		if tab.file.Path == "" || !tab.editor.Dirty() || tab.save.conflict || tab.save.autosaving ||
			tab.save.held && tab.save.heldRevision == tab.editor.Revision() {
			continue
		}
		tab.editor.UnmarkText()
		revision := tab.editor.Revision()
		if a.recovery != nil {
			if tab.save.recoveryDir == "" {
				tab.save.recoveryDir = a.recovery.newDir()
			}
			contents := tab.file.Contents(tab.editor.Text().String())
			tab.save.plannedHash = document.HashText(contents)
			<-a.recovery.put(tab.save.recoveryDir, a.recoveryRecord(tab, contents))
			tab.save.plannedHash = ""
		}
		saved, err := tab.file.Save(tab.file.Path, tab.editor.Text())
		if err != nil {
			continue
		}
		tab.file = saved
		tab.editor.MarkSavedAt(revision)
		a.noteRecovery(tab)
	}
}

// closeRecovery ends this run's area: records of saved tabs go, the lock goes.
func (a *application) closeRecovery() {
	if a.recovery == nil {
		return
	}
	for _, tab := range a.tabs {
		if !tab.editor.Dirty() && tab.save.recoveryDir != "" {
			a.recovery.put(tab.save.recoveryDir, nil)
			tab.save.recoveryDir = ""
		}
	}
	a.recovery.close()
}

// unsavedOutsideRecovery reports edits nothing would keep after closing:
// untitled tabs, and every tab when there is no recovery area.
func (a *application) unsavedOutsideRecovery() bool {
	return slices.ContainsFunc(a.tabs, func(tab *manuscriptTab) bool {
		return tab.editor.Dirty() && (tab.file.Path == "" || a.recovery == nil)
	})
}
