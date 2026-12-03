package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// File-tree operations follow Then 0.7.0 (0f39abe): createProjectEntryActions
// in src/projectEntryActions.ts, the dialogs of useAppDialog.ts and
// AppDialogModal.tsx, the tree's context menu and pointer drag in
// WorkspaceSidebar.tsx, and offerToDiscardStaleImports in src/App.tsx.

const (
	createFileTitle   = "新規ファイルを作成"
	createFolderTitle = "新規フォルダを作成"
	renameTitle       = "名前を変更"
	deleteTitle       = "項目を削除"
	staleImportTitle  = "途中で終わった取り込みがあります"
	busyFileOpToast   = "別のファイル操作の完了を待ってください"
	selfMoveToast     = "フォルダを自分自身の中へ移動できません"
	fileTreeRowMenu   = "のメニュー"
)

type fileDialog struct {
	open             bool
	kind             string // "file", "folder", "rename", "delete", "stale"
	value, extension string
	folder           string // where a new entry goes
	templates        []document.Template
	templateID       string // "" = none, otherwise Template.ID
	path, name       string // the entry renamed or deleted
	isFolder         bool
	message, detail  string
	library          string
	err              string
	focus            bool
}

// treeDrag is the value a tree row drags.
type treeDrag struct {
	path      string
	folder    bool
	paths     []string // the chosen files a drag from a chosen row carries (treeSelection)
	reference bool     // image/PDF row in materials: dragged onto canvas as a reference card
}

// single reports whether the drag carries one entry: the tree, the
// breadcrumbs and the section headers move one entry at a time.
func (d treeDrag) single() bool { return len(d.paths) <= 1 }

// treeDrop is where a drag over the tree would put its entry.
type treeDrop struct {
	target   string // the row, or the folder for "into"
	position string // "before", "after" or "into"
}

// newFileFolder is where Ctrl+N, the file menu and the launcher create:
// the folder last chosen in the tree, or the work's folder.
func (a *application) newFileFolder() string {
	if a.focusedFolder != "" && within(a.focusedFolder, a.project.Path) {
		return a.focusedFolder
	}
	return a.project.Path
}

// newDocument is Tauri's handleNewDocument: inside a work it asks for a new
// file; otherwise it opens an untitled tab.
func (a *application) newDocument() {
	if a.project == nil {
		a.addTab("", document.File{})
		return
	}
	a.askCreateFile(a.newFileFolder())
}

func (a *application) askCreateFile(folder string) {
	if a.busy || a.project == nil {
		return
	}
	root, profile := a.templateDirs()
	templates := document.ListTemplates(root, profile)
	a.fileDialog = fileDialog{open: true, kind: "file", value: "新規ノート", extension: "txt", folder: folder, templates: templates, focus: true}
}

func (a *application) askCreateFolder(folder string) {
	if a.busy {
		return
	}
	if a.project == nil {
		a.openProject()
		return
	}
	a.fileDialog = fileDialog{open: true, kind: "folder", value: "新規フォルダ", folder: folder, focus: true}
}

func (a *application) askRename(entry document.ProjectEntry) {
	if a.busy {
		return
	}
	a.fileDialog = fileDialog{open: true, kind: "rename", value: entry.Name, path: entry.Path, name: entry.Name, isFolder: entry.Folder, focus: true}
}

func (a *application) askDelete(entry document.ProjectEntry) {
	if a.busy || a.project == nil {
		return
	}
	plan, err := document.PlanDelete(a.project.Path, entry.Path)
	if err != nil {
		a.status = err.Error()
		a.showToast("削除対象を確認できませんでした")
		return
	}
	summary := "ファイルをThenのTrashへ移動します。"
	if plan.Folder {
		summary = fmt.Sprintf("配下のテキストファイル %d 件、その他ファイル %d 件、フォルダ %d 件をThenのTrashへ移動します。", plan.TextFiles, plan.OtherFiles, plan.Folders)
	}
	dirty := 0
	for _, tab := range a.tabs {
		if tab.file.Path != "" && sameOrInside(tab.file.Path, entry.Path) && tab.editor.Dirty() {
			dirty++
		}
	}
	detail := summary + " チェックポイントには影響しません。"
	if dirty > 0 {
		detail += fmt.Sprintf(" 未保存のタブ %d 件は閉じられ、未保存内容は破棄されます。", dirty)
	}
	a.fileDialog = fileDialog{open: true, kind: "delete", path: entry.Path, name: entry.Name, isFolder: entry.Folder,
		message: "「" + entry.Name + "」を削除しますか？", detail: detail}
}

func sameOrInside(path, folder string) bool {
	return path != "" && folder != "" && within(path, folder)
}

// retargetPath maps path under from to the same place under to.
func retargetPath(path, from, to string) (string, bool) {
	if samePath(path, from) {
		return to, true
	}
	if within(path, from) {
		rel, err := filepath.Rel(from, path)
		if err == nil {
			return filepath.Join(to, rel), true
		}
	}
	return "", false
}

func (a *application) submitFileDialog() {
	d := &a.fileDialog
	switch d.kind {
	case "file":
		base := strings.TrimSpace(d.value)
		if lower := strings.ToLower(base); strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".md") {
			base = strings.TrimSpace(base[:strings.LastIndex(base, ".")])
		}
		if base == "" {
			d.err = "テキストファイル名を入力してください"
			return
		}
		templateID := d.templateID
		d.open = false
		a.createFile(d.folder, base+"."+d.extension, templateID)
	case "folder", "rename":
		if strings.TrimSpace(d.value) == "" {
			d.err = "名前を入力してください"
			return
		}
		d.open = false
		if d.kind == "folder" {
			a.createFolder(d.folder, d.value)
		} else {
			a.renameEntry(d.path, d.name, d.isFolder, d.value)
		}
	case "delete":
		d.open = false
		a.deleteEntry(d.path, d.name)
	case "stale":
		d.open = false
		a.discardStaleImports(d.library)
	}
}

func (a *application) refreshProject() {
	if a.project == nil {
		return
	}
	if project, err := a.readWorkspace(a.project.Path); err == nil {
		a.project = project
	}
	a.projectSearch.invalidateDisk()
}

func (a *application) fileOpFailed(toast string, err error) {
	a.status = err.Error()
	a.showToast(toast)
}

func (a *application) createFile(folder, name, templateID string) {
	var (
		path string
		err  error
	)
	if templateID != "" {
		root, profile := a.templateDirs()
		path, err = document.CreateTextFileFromTemplate(folder, name, root, profile, templateID)
	} else {
		path, err = document.CreateTextFile(folder, name)
	}
	if err != nil {
		a.fileOpFailed("ファイルを作成できませんでした", err)
		return
	}
	a.refreshProject()
	text, file, err := document.Read(path)
	if err != nil {
		a.fileOpFailed("ファイルを作成できませんでした", err)
		return
	}
	tab := a.addTab(text, file)
	end := tab.editor.Text().Len()
	tab.editor.SelectMatch(document.Match{Start: end, End: end})
	a.showToast("「" + filepath.Base(path) + "」を作成しました")
}

func (a *application) createFolder(folder, name string) {
	if _, err := document.CreateFolder(folder, name); err != nil {
		a.fileOpFailed("フォルダを作成できませんでした", err)
		return
	}
	a.refreshProject()
	a.showToast("「" + strings.TrimSpace(name) + "」を作成しました")
}

// saveTabsUnder saves the dirty tabs of path (and inside it) before it moves,
// as Tauri does; it stops at the first failure and keeps the text.
func (a *application) saveTabsUnder(path string) error {
	for _, tab := range a.tabs {
		if tab.file.Path == "" || !sameOrInside(tab.file.Path, path) || !tab.editor.Dirty() {
			continue
		}
		tab.editor.UnmarkText()
		saved, err := tab.file.Save(tab.file.Path, tab.editor.Text())
		if err != nil {
			tab.saveError = err.Error()
			return fmt.Errorf("「%s」を保存できないため中止しました: %w", tab.name(), err)
		}
		tab.file, tab.saveError = saved, ""
		tab.editor.MarkSaved()
		tab.save.failed, tab.save.conflict = false, false
		a.noteRecovery(tab)
	}
	return nil
}

func (a *application) retargetTabs(from, to string) {
	for _, tab := range a.tabs {
		if next, ok := retargetPath(tab.file.Path, from, to); ok && tab.file.Path != "" {
			tab.file = tab.file.Moved(next)
		}
	}
	for i, file := range a.closed {
		if next, ok := retargetPath(file.Path, from, to); ok {
			a.closed[i] = file.Moved(next)
		}
	}
	if next, ok := retargetPath(a.focusedFolder, from, to); ok && a.focusedFolder != "" {
		a.focusedFolder = next
	}
	a.retargetTreePaths(from, to)
	a.retargetProofreadIgnored(from, to)
	a.retargetPluginAnchors(from, to)
	if a.project != nil && to != "" {
		if err := document.NewPostStore(a.project.Path).RetargetNotes(from, to); err != nil {
			a.status = err.Error()
		}
		_ = document.RetargetCanvasBoards(a.project.Path, [][2]string{{from, to}})
		if a.home.board != nil {
			if latest, err := document.ReadCanvasBoard(a.home.board.Root, a.home.board.Path); err == nil {
				a.home.board = &latest
			}
		}
		if a.panels.ideas.status == panelOpen {
			a.updateIdeas(true)
		}
	}
	if a.active != nil {
		a.rememberFile(a.active.file.Path)
	}
}

func (a *application) renameEntry(path, name string, folder bool, entered string) {
	if a.project == nil {
		return
	}
	next := strings.TrimSpace(entered)
	if !folder {
		next = document.WithSourceExtension(entered, name)
	}
	if next == name {
		return
	}
	if a.afterProjectAutosaves(func() { a.renameEntry(path, name, folder, entered) }) {
		return
	}
	if err := a.saveTabsUnder(path); err != nil {
		a.fileOpFailed("名前を変更できませんでした", err)
		return
	}
	before, indexErr := a.linkIndexBeforeMove()
	newPath, err := document.RenameEntry(a.project.Path, path, next)
	if err != nil {
		a.fileOpFailed("名前を変更できませんでした", err)
		a.refreshProject()
		return
	}
	a.retargetTabs(path, newPath)
	a.refreshProject()
	a.followMovedLinks(before, indexErr, path, newPath, "「"+name+"」をリネームしました")
}

func (a *application) appTrash() string {
	if a.statePath == "" || a.project == nil {
		return ""
	}
	return document.TrashFolderFor(filepath.Dir(a.statePath), a.project.Path)
}

func (a *application) deleteEntry(path, name string) {
	if a.project == nil {
		return
	}
	activeGone := a.active != nil && a.active.file.Path != "" && sameOrInside(a.active.file.Path, path)
	result, err := document.TrashEntry(a.project.Path, path, a.appTrash())
	var partial *document.EntryError
	if err != nil && !(errors.As(err, &partial) && (result.System || result.AppTrash != "")) {
		a.fileOpFailed("削除できませんでした", err)
		return
	}
	// The entry left the disk: close its tabs without asking.
	for _, tab := range slices.Clone(a.tabs) {
		if tab.file.Path != "" && sameOrInside(tab.file.Path, path) {
			a.dropTab(tab)
		}
	}
	a.closed = slices.DeleteFunc(a.closed, func(f document.File) bool { return sameOrInside(f.Path, path) })
	if sameOrInside(a.focusedFolder, path) {
		a.focusedFolder = filepath.Dir(path)
	}
	a.retargetTreePaths(path, "")
	a.retargetProofreadIgnored(path, "")
	a.refreshProject()
	if err != nil {
		a.status = err.Error()
	} else {
		a.status = ""
	}
	if result.System {
		a.showToast("「" + name + "」をゴミ箱へ移動しました")
	} else {
		a.showToast("「" + name + "」をThenのTrashへ移動しました")
	}
	if activeGone {
		if files := a.project.TextFiles(); len(files) > 0 {
			a.openPath(files[0].Path, func(tab *manuscriptTab) {
				if pristine := a.pristineTabOther(tab); pristine != nil {
					a.removeTab(pristine)
				}
			})
		}
	}
}

// dropTab removes tab without the unsaved-changes question.
func (a *application) dropTab(tab *manuscriptTab) {
	index := slices.Index(a.tabs, tab)
	if index < 0 {
		return
	}
	a.detachTab(tab, index)
}

// pristineTabOther is an empty untitled tab other than keep, left by a delete.
func (a *application) pristineTabOther(keep *manuscriptTab) *manuscriptTab {
	for _, tab := range a.tabs {
		if tab != keep && tab.file.Path == "" && !tab.editor.Dirty() && tab.editor.Text().Len() == 0 {
			return tab
		}
	}
	return nil
}

// moveEntry is the drop of a dragged row (handleMoveProjectEntryToFolder and
// handleSidebarEntryReorder).
func (a *application) moveEntry(drag treeDrag, drop treeDrop) {
	if a.project == nil {
		return
	}
	if a.busy {
		a.showToast(busyFileOpToast)
		return
	}
	root := a.project.Path
	name := filepath.Base(drag.path)
	targetFolder := drop.target
	if drop.position != "into" {
		targetFolder = filepath.Dir(drop.target)
	}
	if samePath(filepath.Dir(drag.path), targetFolder) {
		if drop.position == "into" {
			return
		}
		if err := document.Reorder(root, drag.path, drop.target, drop.position); err != nil {
			a.fileOpFailed("並び順を保存できませんでした", err)
			return
		}
		a.refreshProject()
		a.status = ""
		a.showToast("並び順を保存しました")
		return
	}
	if drag.folder && sameOrInside(targetFolder, drag.path) {
		a.showToast(selfMoveToast)
		return
	}
	if a.afterProjectAutosaves(func() { a.moveEntry(drag, drop) }) {
		return
	}
	if err := a.saveTabsUnder(drag.path); err != nil {
		a.fileOpFailed("移動できませんでした", err)
		return
	}
	next, position := "", ""
	if drop.position != "into" {
		next, position = drop.target, drop.position
	}
	before, indexErr := a.linkIndexBeforeMove()
	newPath, err := document.MoveEntry(root, drag.path, targetFolder, next, position)
	if err != nil {
		a.fileOpFailed("移動できませんでした", err)
		a.refreshProject()
		return
	}
	a.retargetTabs(drag.path, newPath)
	if drag.folder {
		a.focusedFolder = newPath
	} else {
		a.focusedFolder = targetFolder
	}
	a.refreshProject()
	a.followMovedLinks(before, indexErr, drag.path, newPath, "「"+name+"」を移動しました")
}

// --- stale imports --------------------------------------------------------

// offerStaleImports asks to discard copies an unfinished import left in the
// library, as Tauri does after opening a library or one of its works.
func (a *application) offerStaleImports(library string) {
	if library == "" {
		return
	}
	stale, err := document.StaleImports(library)
	if err != nil {
		a.status = err.Error()
		return
	}
	if len(stale) == 0 {
		return
	}
	a.fileDialog = fileDialog{open: true, kind: "stale", library: library,
		message: fmt.Sprintf("完了しなかった取り込みのコピーが%d件残っています。削除しますか？", len(stale)),
		detail:  "取り込み元のフォルダには影響しません。"}
}

func (a *application) discardStaleImports(library string) {
	trash := ""
	if a.statePath != "" {
		trash = document.TrashFolderFor(filepath.Dir(a.statePath), library)
	}
	if _, err := document.DiscardStaleImports(library, trash); err != nil {
		a.status = err.Error()
		a.showToast("途中で終わった取り込みを削除できませんでした: " + filepath.Join(library, ".then", "importing"))
	}
}

// --- view -----------------------------------------------------------------

// entryMenu is the tree's context menu and the row's "…" menu.
func (a *application) entryMenu(m *ui.Menu, entry document.ProjectEntry) {
	disabled := a.busy
	if m.Item("開く").Disabled(disabled).Chosen() {
		if entry.Folder {
			// Tauri reads the work's files again when a folder is opened.
			a.refreshProject()
			a.focusedFolder = entry.Path
			delete(a.collapsedFolders, entry.Path)
			a.showToast("「" + entry.Name + "」を開きました")
		} else {
			a.openPath(entry.Path, nil)
		}
	}
	if entry.Folder && a.manuscriptFolderOf(entry.Path) != "" && m.Item("連続編集で開く").Disabled(disabled).Chosen() {
		a.openContinuousMode(entry.Path)
	}
	if !entry.Folder && a.writingMode() && m.Item("隣のペインで開く").Disabled(disabled).Chosen() {
		a.openFileBeside(entry.Path)
	}
	if entry.Folder {
		if m.Item("ファイルを追加").Disabled(disabled).Chosen() {
			a.askCreateFile(entry.Path)
		}
		if m.Item("フォルダを追加").Disabled(disabled).Chosen() {
			a.askCreateFolder(entry.Path)
		}
	}
	if m.Item("リネーム").Disabled(disabled).Chosen() {
		a.askRename(entry)
	}
	if !a.isMaterialsFolder(entry.Path) && m.Item("削除").Disabled(disabled).Chosen() {
		a.askDelete(entry)
	}
}

func (a *application) sectionMenu(m *ui.Menu, folder string) {
	if m.Item("ファイルを追加").Disabled(a.busy).Chosen() {
		a.askCreateFile(folder)
	}
	if m.Item("フォルダを追加").Disabled(a.busy).Chosen() {
		a.askCreateFolder(folder)
	}
}

func (a *application) isMaterialsFolder(path string) bool {
	return a.project != nil && a.project.Materials != nil && samePath(a.project.Materials.Path, path)
}

// rowDropZone is Tauri's updateDropTargetFromPoint for one row: a folder's
// middle 28-72% takes the entry in, otherwise it goes before or after.
func (a *application) rowDropZone(row ui.Element, entry document.ProjectEntry, drag treeDrag) (treeDrop, bool) {
	if drag.reference || samePath(drag.path, entry.Path) || drag.folder && within(entry.Path, drag.path) {
		return treeDrop{}, false
	}
	_, y, _ := row.PointerPosition()
	h := row.LayoutBounds().H
	if h <= 0 {
		h = 28
	}
	if entry.Folder && y > h*.28 && y < h*.72 {
		if samePath(filepath.Dir(drag.path), entry.Path) {
			return treeDrop{}, false
		}
		return treeDrop{target: entry.Path, position: "into"}, true
	}
	if a.isMaterialsFolder(entry.Path) {
		return treeDrop{target: entry.Path, position: "into"}, true
	}
	position := "after"
	if y < h/2 {
		position = "before"
	}
	return treeDrop{target: entry.Path, position: position}, true
}

// treeRowDrag makes row draggable and a drop target, and draws the drop line.
func (a *application) treeRowDrag(row ui.Element, entry document.ProjectEntry, mods ui.Modifiers, disabled bool) {
	if disabled || a.isMaterialsFolder(entry.Path) {
		if !disabled {
			a.treeFolderDrop(row, entry.Path)
		}
		return
	}
	paths := a.treeSelect.dragPaths(entry.Path, entry.Folder, mods)
	row.Drag(treeDrag{path: entry.Path, folder: entry.Folder, paths: paths})
	if row.Dragging() && !entry.Folder && !a.treeSelect.has(entry.Path) {
		a.treeSelect.replace(paths...)
	}
	if drag, ok := ui.DragOver[treeDrag](row); ok && drag.single() {
		if drop, ok := a.rowDropZone(row, entry, drag); ok {
			accent := ui.Hex("#2f6feb")
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				switch drop.position {
				case "into":
					p.Stroke(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, accent, 1.5, 4)
				case "before":
					p.Fill(ui.Rect{X: r.X + 8, Y: r.Y, W: r.W - 16, H: 2}, accent, 1)
				default:
					p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + r.H - 2, W: r.W - 16, H: 2}, accent, 1)
				}
			})
		}
	}
	if drag, ok := ui.Drop[treeDrag](row); ok && drag.single() {
		if drop, ok := a.rowDropZone(row, entry, drag); ok {
			a.treeSelect.replace()
			a.moveEntry(drag, drop)
		}
	}
}

// treeFolderDrop makes a section header take entries into its folder.
func (a *application) treeFolderDrop(header ui.Element, folder string) {
	if drag, ok := ui.DragOver[treeDrag](header); ok && !drag.reference && drag.single() && !samePath(filepath.Dir(drag.path), folder) && !(drag.folder && sameOrInside(folder, drag.path)) {
		accent := ui.Hex("#2f6feb")
		header.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Stroke(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, accent, 1.5, 4)
		})
	}
	if drag, ok := ui.Drop[treeDrag](header); ok && !drag.reference && drag.single() {
		a.treeSelect.replace()
		a.moveEntry(drag, treeDrop{target: folder, position: "into"})
	}
}

// fileDialogs draws the create, rename, delete and stale-import dialogs in
// the shape of Tauri's AppDialogModal (440 DIP wide).
func (a *application) fileDialogs(c *ui.Context) {
	d := &a.fileDialog
	if !d.open {
		return
	}
	t, p := c.Theme(), portalColors(c)
	width, height := c.Size()
	title := map[string]string{"file": createFileTitle, "folder": createFolderTitle, "rename": renameTitle,
		"delete": deleteTitle, "stale": staleImportTitle}[d.kind]
	confirm := map[string]string{"file": "作成", "folder": "作成", "rename": "変更", "delete": "削除", "stale": "削除"}[d.kind]
	ui.DialogBase(c.Key("file dialog"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label(title).Width(440).MaxWidth(max(0, width-32)).MaxHeight(max(0, height-32)).
			Background(p.band).Border(1, t.Border).Radius(10).Clip().Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.32))
		ui.Row(c).Padding(10, 14, 10, 14).AlignItems(ui.Center).Background(p.page).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, title).Grow(1).FontSize(15).FontWeight(650).Role(ui.RoleHeading)
			panelButton(c, "閉じる", 28, 28, false).Radius(6).OnClick(func() { d.open = false }).
				Children(func() { panelIcon(c, "close", 14, t.TextMuted) })
		})
		ui.Scroll(c).MinHeight(0).Shrink(1).Children(func() {
			ui.Column(c).Padding(14).Gap(12).Children(func() {
				switch d.kind {
				case "file", "folder", "rename":
					label := "フォルダ名"
					placeholder := ""
					switch {
					case d.kind == "file":
						label, placeholder = "テキストファイル名", "例: chapter-01"
					case d.kind == "folder":
						placeholder = "例: 第一章"
					case !d.isFolder:
						label = "テキストファイル名"
					}
					ui.Column(c).Gap(6).Children(func() {
						ui.Text(c, label).FontSize(12).TextColor(t.TextMuted).Role(ui.RoleNone)
						input := ui.TextInput(c, &d.value).Label(label).Placeholder(placeholder).Height(34).FontSize(14)
						input.OnShortcut(0, ui.KeyEnter, a.submitFileDialog)
						if d.focus {
							d.focus = false
							input.Focus().SetTextSelection(0, len([]rune(d.value)))
						}
					})
					if d.kind == "file" {
						ui.Column(c).Gap(6).Children(func() {
							ui.Text(c, "形式").FontSize(12).TextColor(t.TextMuted)
							ui.RadioGroup(c, func() {
								ui.Row(c).Gap(18).Children(func() {
									ui.Radio(c, &d.extension, "txt", ".txt テキスト").FontSize(13)
									ui.Radio(c, &d.extension, "md", ".md Markdown").FontSize(13)
								})
							})
						})
						ui.Column(c).Gap(6).Children(func() {
							ui.Text(c, "テンプレート").FontSize(12).TextColor(t.TextMuted).Role(ui.RoleNone)
							options := make([]string, 1+len(d.templates))
							ids := make([]string, 1+len(d.templates))
							options[0], ids[0] = "なし", ""
							counts := map[string]int{}
							rawLabels := make([]string, len(d.templates))
							for i, tpl := range d.templates {
								scopeLabel := "共通"
								if tpl.Scope == "workspace" {
									scopeLabel = "ワークスペース"
								}
								rawLabels[i] = tpl.Name + "（" + scopeLabel + "）"
								counts[rawLabels[i]]++
							}
							selected := options[0]
							for i, tpl := range d.templates {
								label := rawLabels[i]
								if counts[label] > 1 && tpl.Extension != "" {
									label = tpl.Name + "." + tpl.Extension + "（" + map[bool]string{true: "ワークスペース", false: "共通"}[tpl.Scope == "workspace"] + "）"
								}
								options[i+1], ids[i+1] = label, tpl.ID
								if tpl.ID == d.templateID {
									selected = label
								}
							}
							if ui.Select(c, &selected, options).Label("テンプレート").Height(34).FillWidth().Changed() {
								d.templateID = ""
								for i, opt := range options {
									if opt == selected {
										d.templateID = ids[i]
										break
									}
								}
							}
							ui.Text(c, "選択したテキストを、そのまま新規ファイルの本文へコピーします").FontSize(11).LineHeight(1.5).TextColor(t.TextMuted)
						})
					}
				default:
					ui.Text(c, d.message).FontSize(14).LineHeight(1.6)
					ui.Text(c, d.detail).FontSize(12).LineHeight(1.6).TextColor(t.TextMuted)
				}
				if d.err != "" {
					ui.Text(c, d.err).FontSize(12).TextColor(t.Danger).Role(ui.RoleAlert)
				}
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					cancel := setupButton(c, p, "キャンセル", false, false).MinWidth(88)
					if d.kind == "delete" || d.kind == "stale" {
						cancel.AutoFocus()
					}
					if cancel.Clicked() {
						d.open = false
					}
					ok := setupButton(c, p, confirm, false, true).MinWidth(88)
					if d.kind == "delete" || d.kind == "stale" {
						ok.Background(t.Danger).Border(1, t.Danger)
					}
					if ok.Clicked() {
						a.submitFileDialog()
					}
				})
			})
		})
	})
}
