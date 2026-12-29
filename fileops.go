package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"thennative/internal/menuui"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// File-tree operations follow Then 0.7.0 (0f39abe): createProjectEntryActions
// in src/projectEntryActions.ts, the dialogs of useAppDialog.ts and
// AppDialogModal.tsx, the tree's context menu and pointer drag in
// WorkspaceSidebar.tsx, and offerToDiscardStaleImports in src/App.tsx.

const (
	createFileTitle            = "新規ファイルを作成"
	createFolderTitle          = "新規フォルダーを作成"
	createMaterialsFolderTitle = "素材フォルダーを作成"
	renameTitle                = "名前を変更"
	deleteTitle                = "項目を削除"
	staleImportTitle           = "途中で終わった取り込みがあります"
	busyFileOpToast            = "別のファイル操作の完了を待ってください"
	selfMoveToast              = "フォルダーを自分自身の中へ移動できません"
	fileTreeRowMenu            = "のメニュー"
)

type fileDialog struct {
	heading          headingLocation
	includeChildren  bool
	sectionLevel     int
	open             bool
	kind             string // "file", "folder", "materialsFolder", "rename", "delete", "stale", "transfer"
	value, extension string
	folder           string // where a new entry goes
	templates        []document.Template
	templateID       string // "" = none, otherwise Template.ID
	path, name       string // the entry renamed or deleted
	isFolder         bool
	isReference      bool
	message, detail  string
	library          string
	transferPaths    []string
	transferDests    []document.TransferDestination
	transferDest     string
	transferMode     string // "copy" or "move"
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
	a.bumpModals()
}

func (a *application) askCreateFolder(folder string) {
	if a.busy {
		return
	}
	if a.project == nil {
		a.openProject()
		return
	}
	a.fileDialog = fileDialog{open: true, kind: "folder", value: "新規フォルダー", folder: folder, focus: true}
	a.bumpModals()
}

func (a *application) askCreateMaterialsFolder() {
	if a.busy || a.project == nil {
		return
	}
	a.fileDialog = fileDialog{open: true, kind: "materialsFolder", value: "素材", focus: true}
	a.bumpModals()
}

func (a *application) askRename(entry document.ProjectEntry) {
	if a.busy {
		return
	}
	a.fileDialog = fileDialog{open: true, kind: "rename", value: entry.Name, path: entry.Path, name: entry.Name, isFolder: entry.Folder, focus: true}
	a.bumpModals()
}

func (a *application) askRenameReference(entry document.ProjectEntry) {
	if a.busy {
		return
	}
	a.fileDialog = fileDialog{open: true, kind: "rename", value: entry.Name, path: entry.Path, name: entry.Name, isReference: true, focus: true}
	a.bumpModals()
}

func (a *application) askTransferEntries(paths []string) {
	if a.busy || a.project == nil || len(paths) == 0 {
		return
	}
	dests := document.LibraryTransferDestinations(a.project.Path)
	if len(dests) == 0 {
		return
	}
	dedup := make([]string, 0, len(paths))
	for _, p := range paths {
		if p != "" && !slices.ContainsFunc(dedup, func(seen string) bool { return samePath(seen, p) }) {
			dedup = append(dedup, p)
		}
	}
	if len(dedup) == 0 {
		return
	}
	a.fileDialog = fileDialog{
		open:          true,
		kind:          "transfer",
		transferPaths: dedup,
		transferDests: dests,
		transferDest:  dests[0].Path,
		transferMode:  "copy",
	}
	a.bumpModals()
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
		summary = fmt.Sprintf("配下のテキストファイル %d 件、その他ファイル %d 件、フォルダー %d 件をThenのTrashへ移動します。", plan.TextFiles, plan.OtherFiles, plan.Folders)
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
	a.bumpModals()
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
	case "section":
		title := strings.TrimSpace(d.value)
		if title == "" || strings.ContainsAny(title, "\r\n") {
			d.err = "見出しを1行で入力してください"
			a.bumpModals()
			return
		}
		d.open = false
		a.bumpModals()
		a.addCorkSection(d.path, title, d.sectionLevel)
	case "extract":
		name, err := document.TextFileName(document.WithSourceExtension(d.value, d.heading.path))
		if err != nil {
			d.err = err.Error()
			a.bumpModals()
			return
		}
		d.open = false
		a.bumpModals()
		a.writeTreeHeadings(nil, d.heading, false, name, d.includeChildren)
	case "file":
		base := strings.TrimSpace(d.value)
		if lower := strings.ToLower(base); strings.HasSuffix(lower, ".txt") || strings.HasSuffix(lower, ".md") {
			base = strings.TrimSpace(base[:strings.LastIndex(base, ".")])
		}
		if base == "" {
			d.err = "テキストファイル名を入力してください"
			a.bumpModals()
			return
		}
		templateID := d.templateID
		d.open = false
		a.bumpModals()
		a.createFile(d.folder, base+"."+d.extension, templateID)
	case "folder", "materialsFolder", "rename":
		if strings.TrimSpace(d.value) == "" {
			d.err = "名前を入力してください"
			a.bumpModals()
			return
		}
		d.open = false
		a.bumpModals()
		switch d.kind {
		case "folder":
			a.createFolder(d.folder, d.value)
		case "materialsFolder":
			a.createMaterialsFolder(d.value)
		default:
			a.renameEntry(d.path, d.name, d.isFolder, d.value)
		}
	case "delete":
		d.open = false
		a.bumpModals()
		a.deleteEntry(d.path, d.name)
	case "stale":
		d.open = false
		a.bumpModals()
		a.discardStaleImports(d.library)
	case "transfer":
		destPath := d.transferDest
		var destLabel string
		for _, dest := range d.transferDests {
			if samePath(dest.Path, destPath) {
				destPath, destLabel = dest.Path, dest.Label
				break
			}
		}
		if destLabel == "" {
			d.err = "送り先を選択してください"
			a.bumpModals()
			return
		}
		paths := slices.Clone(d.transferPaths)
		move := d.transferMode == "move"
		d.open = false
		a.bumpModals()
		a.transferEntries(paths, destPath, destLabel, move)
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
	a.bumpApp()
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
	delete(a.collapsedFolders, folder)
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
		a.fileOpFailed("フォルダーを作成できませんでした", err)
		return
	}
	delete(a.collapsedFolders, folder)
	a.refreshProject()
	a.showToast("「" + strings.TrimSpace(name) + "」を作成しました")
}

func materialsFolderErrorToast(err error, name string) string {
	switch {
	case errors.Is(err, document.ErrMaterialsFolderExists):
		return "この作品にはもう素材フォルダーがあります"
	case errors.Is(err, document.ErrFolderAlreadyExists):
		return "「" + name + "」はもうあります。別の名前にしてください"
	case errors.Is(err, document.ErrInvalidMaterialsFolder):
		return "「" + name + "」は素材フォルダーの名前に使えません"
	default:
		return "素材フォルダーを作れませんでした"
	}
}

func (a *application) createMaterialsFolder(name string) {
	if a.project == nil {
		return
	}
	trimmed := strings.TrimSpace(name)
	path, err := document.CreateMaterialsFolder(a.project.Path, trimmed)
	if err != nil {
		a.fileOpFailed(materialsFolderErrorToast(err, trimmed), err)
		return
	}
	delete(a.collapsedFolders, path)
	a.refreshProject()
	a.showToast("「" + trimmed + "」を素材フォルダーとして作成しました")
}

func (a *application) setMaterialsFolder(folderPath string) {
	if a.project == nil {
		return
	}
	name := filepath.Base(folderPath)
	if err := document.SetMaterialsFolder(a.project.Path, folderPath); err != nil {
		a.fileOpFailed(materialsFolderErrorToast(err, name), err)
		return
	}
	delete(a.collapsedFolders, folderPath)
	a.refreshProject()
	a.showToast("「" + name + "」を素材フォルダーにしました")
}

func (a *application) importReferences() {
	if a.busy || a.project == nil || a.showOpenDialog == nil {
		return
	}
	root := a.project.Path
	a.busy = true
	a.bumpModals()
	go func() {
		paths, err := a.showOpenDialog(mygo.OpenDialogOptions{
			Parent:   a.window,
			Title:    "資料を取り込む",
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "資料（画像・PDF・テキスト）", Extensions: []string{"png", "jpg", "jpeg", "webp", "pdf", "txt", "md"}},
			},
		})
		if err != nil || len(paths) == 0 {
			a.postFileResult(func() {
				defer a.finishFileAction()
				if err != nil {
					a.fileOpFailed("資料を追加できませんでした", err)
				}
			})
			return
		}
		res, importErr := document.ImportReferenceFiles(root, paths)
		a.postFileResult(func() {
			a.finishFileAction()
			if importErr != nil {
				a.fileOpFailed("資料を追加できませんでした", importErr)
				return
			}
			if len(res.Paths) == 0 && len(res.Failures) == 0 {
				return
			}
			a.refreshProject()
			if len(res.Paths) > 0 {
				if a.project != nil && a.project.Materials != nil {
					delete(a.collapsedFolders, a.project.Materials.Path)
				}
				delete(a.collapsedFolders, filepath.Dir(res.Paths[0]))
				first := res.Paths[0]
				switch strings.ToLower(filepath.Ext(first)) {
				case ".txt", ".md":
					a.openPath(first, nil)
				default:
					a.openTreeReference(first)
				}
			}
			switch {
			case len(res.Failures) > 0 && len(res.Paths) > 0:
				a.status = res.Failures[0].Message
				a.showToast(fmt.Sprintf("%d件追加、%d件失敗しました", len(res.Paths), len(res.Failures)))
			case len(res.Failures) > 0:
				a.status = res.Failures[0].Message
				a.showToast("資料を追加できませんでした")
			default:
				a.status = ""
				a.showToast(fmt.Sprintf("%d件の資料を追加しました", len(res.Paths)))
			}
		})
	}()
}

func transferShownName(path string) string {
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(base))
	if (ext == ".md" || ext == ".txt") && len(base) > len(ext) {
		return base[:len(base)-len(ext)]
	}
	return base
}

func transferDialogTitle(paths []string) string {
	if len(paths) == 1 {
		return "「" + transferShownName(paths[0]) + "」を移動・コピー"
	}
	return fmt.Sprintf("%d件を移動・コピー", len(paths))
}

func transferSuccessMessage(paths []string, destLabel string, move bool) string {
	what := fmt.Sprintf("%d件", len(paths))
	if len(paths) == 1 {
		what = "「" + transferShownName(paths[0]) + "」"
	}
	verb := "コピー"
	if move {
		verb = "移動"
	}
	return what + "を" + destLabel + "へ" + verb + "しました"
}

func transferUndoMessage(res document.TransferUndoResult) string {
	kept := ""
	if res.Skipped > 0 {
		kept = fmt.Sprintf("（送り先で変更された%d件は戻していません）", res.Skipped)
	}
	if len(res.Undone) == 0 {
		return "元に戻せませんでした" + kept
	}
	return "元に戻しました" + kept
}

func (a *application) transferEntries(paths []string, targetRoot, destLabel string, move bool) {
	if a.project == nil || len(paths) == 0 {
		return
	}
	sourceRoot := a.project.Path
	if a.afterProjectAutosaves(func() { a.transferEntries(paths, targetRoot, destLabel, move) }) {
		return
	}
	for _, p := range paths {
		if err := a.saveTabsUnder(p); err != nil {
			a.fileOpFailed("移動・コピーできませんでした", err)
			return
		}
	}
	res, err := document.TransferProjectEntries(sourceRoot, targetRoot, paths, move)
	if err != nil {
		a.fileOpFailed("移動・コピーできませんでした", err)
		a.refreshProject()
		return
	}
	if move {
		activeGone := false
		for _, entry := range res.Entries {
			if a.active != nil && a.active.file.Path != "" && sameOrInside(a.active.file.Path, entry.OldPath) {
				activeGone = true
			}
			for _, tab := range slices.Clone(a.tabs) {
				if tab.file.Path != "" && sameOrInside(tab.file.Path, entry.OldPath) {
					a.dropTab(tab)
				}
			}
			a.closed = slices.DeleteFunc(a.closed, func(f document.File) bool { return sameOrInside(f.Path, entry.OldPath) })
			a.retargetTreePaths(entry.OldPath, "")
			a.retargetProofreadIgnored(entry.OldPath, "")
		}
		a.refreshProject()
		if activeGone && a.project != nil {
			if files := a.project.TextFiles(); len(files) > 0 {
				a.openPath(files[0].Path, func(tab *manuscriptTab) {
					if pristine := a.pristineTabOther(tab); pristine != nil {
						a.removeTab(pristine)
					}
				})
			}
		}
	} else {
		a.refreshProject()
	}
	a.status = ""
	entries := slices.Clone(res.Entries)
	a.showToastAction(transferSuccessMessage(paths, destLabel, move), "元に戻す", func() {
		a.undoTransferEntries(sourceRoot, targetRoot, entries, move)
	})
}

func (a *application) undoTransferEntries(sourceRoot, targetRoot string, entries []document.TransferredEntry, move bool) {
	if a.busy {
		return
	}
	trash := ""
	if a.statePath != "" {
		trash = document.TrashFolderFor(filepath.Dir(a.statePath), targetRoot)
	}
	res, err := document.UndoTransferProjectEntries(sourceRoot, targetRoot, entries, move, trash)
	if err != nil {
		a.fileOpFailed("元に戻せませんでした", err)
		return
	}
	a.refreshProject()
	a.status = ""
	a.showToast(transferUndoMessage(res))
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
	if !folder && !isReferenceFileExt(name) {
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
	a.followMovedLinks(before, indexErr, path, newPath, "「"+name+"」の名前を変更しました")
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
		detail:  "取り込み元のフォルダーには影響しません。"}
	a.bumpModals()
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
	a.contextMenuStyle(m)
	disabled := a.busy
	open := menuui.Item(m, "開く")
	if !entry.Folder {
		open.Shortcut(0, ui.KeyEnter)
	}
	open.Disabled(disabled).OnClick(func() {
		if entry.Folder {
			// Tauri reads the work's files again when a folder is opened.
			a.refreshProject()
			a.focusedFolder = entry.Path
			delete(a.collapsedFolders, entry.Path)
			a.showToast("「" + entry.Name + "」を開きました")
			a.bumpPanels()
		} else {
			a.openPath(entry.Path, nil)
		}
	})
	if entry.Folder && a.manuscriptFolderOf(entry.Path) != "" {
		menuui.Item(m, "連続編集で開く").Disabled(disabled).OnClick(func() {
			a.openContinuousMode(entry.Path)
		})
	}
	if !entry.Folder {
		menuui.Item(m, "パネルで開く").Disabled(disabled).OnClick(func() { a.openTextPanel(entry.Path) })
	}
	if !entry.Folder && a.writingMode() {
		menuui.Item(m, "隣のペインで開く").Disabled(disabled).OnClick(func() {
			a.openFileBeside(entry.Path)
		})
	}
	if entry.Folder {
		m.Separator()
		menuui.Item(m, "ファイルを追加").Disabled(disabled).OnClick(func() {
			a.askCreateFile(entry.Path)
		})
		menuui.Item(m, "フォルダーを追加").Disabled(disabled).OnClick(func() {
			a.askCreateFolder(entry.Path)
		})
		if a.canImportReferencesIn(entry.Path) {
			menuui.Item(m, "資料を取り込む").Disabled(disabled).OnClick(func() {
				a.importReferences()
			})
		}
		if a.project != nil && a.project.Materials == nil &&
			!samePath(a.project.Path, a.project.LibraryRoot) &&
			samePath(filepath.Dir(entry.Path), a.project.Path) {
			menuui.Item(m, "素材フォルダーにする").Disabled(disabled).OnClick(func() {
				a.setMaterialsFolder(entry.Path)
			})
		}
	}
	m.Separator()
	menuui.Item(m, "名前を変更").Shortcut(0, ui.KeyF2).Disabled(disabled).OnClick(func() {
		a.askRename(entry)
	})
	if a.canTransferTreePath(entry.Path, entry.Folder) {
		menuui.Item(m, "移動・コピー").Disabled(disabled).OnClick(func() {
			a.askTransferEntries(a.transferPathsFor(entry.Path))
		})
	}
	if !a.isMaterialsFolder(entry.Path) {
		m.Separator()
		menuui.Item(m, "削除").Shortcut(0, ui.KeyDelete).Disabled(disabled).OnClick(func() {
			a.askDelete(entry)
		})
	}
}

func (a *application) referenceMenu(m *ui.Menu, entry document.ProjectEntry) {
	a.contextMenuStyle(m)
	disabled := a.busy
	menuui.Item(m, "開く").Shortcut(0, ui.KeyEnter).Disabled(disabled).OnClick(func() {
		a.openTreeReference(entry.Path)
	})
	m.Separator()
	menuui.Item(m, "名前を変更").Shortcut(0, ui.KeyF2).Disabled(disabled).OnClick(func() {
		a.askRenameReference(entry)
	})
	if a.canTransferTreePath(entry.Path, false) {
		menuui.Item(m, "移動・コピー").Disabled(disabled).OnClick(func() {
			a.askTransferEntries(a.transferPathsFor(entry.Path))
		})
	}
	m.Separator()
	menuui.Item(m, "削除").Shortcut(0, ui.KeyDelete).Disabled(disabled).OnClick(func() {
		a.askDelete(entry)
	})
}

func (a *application) sectionMenu(m *ui.Menu, folder string) {
	a.contextMenuStyle(m)
	menuui.Item(m, "ファイルを追加").Disabled(a.busy).OnClick(func() {
		a.askCreateFile(folder)
	})
	menuui.Item(m, "フォルダーを追加").Disabled(a.busy).OnClick(func() {
		a.askCreateFolder(folder)
	})
	if a.isMaterialsFolder(folder) {
		menuui.Item(m, "資料を取り込む").Disabled(a.busy).OnClick(func() {
			a.importReferences()
		})
		entry := *a.project.Materials
		m.Separator()
		menuui.Item(m, "名前を変更").Disabled(a.busy).OnClick(func() {
			a.askRename(entry)
		})
	}
}

func (a *application) emptyMaterialsSectionMenu(m *ui.Menu) {
	a.contextMenuStyle(m)
	menuui.Item(m, "素材フォルダーを作成").Disabled(a.busy).OnClick(func() {
		a.askCreateMaterialsFolder()
	})
	menuui.Item(m, "資料を取り込む").Disabled(a.busy).OnClick(func() {
		a.importReferences()
	})
}

func isReferenceFileExt(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".pdf":
		return true
	default:
		return false
	}
}

func (a *application) isMaterialsFolder(path string) bool {
	return a.project != nil && a.project.Materials != nil && samePath(a.project.Materials.Path, path)
}

func (a *application) isInMaterials(path string) bool {
	return a.project != nil && a.project.Materials != nil && sameOrInside(path, a.project.Materials.Path)
}

func (a *application) canImportReferencesIn(folderPath string) bool {
	if a.project == nil {
		return false
	}
	if samePath(a.project.Path, a.project.LibraryRoot) {
		return true
	}
	return a.isInMaterials(folderPath)
}

func (a *application) canTransferTreePath(path string, isFolder bool) bool {
	if a.project == nil || isFolder || len(document.LibraryTransferDestinations(a.project.Path)) == 0 {
		return false
	}
	if samePath(a.project.Path, a.project.LibraryRoot) {
		return true
	}
	return a.isInMaterials(path)
}

func (a *application) transferPathsFor(path string) []string {
	if a.treeSelect.has(path) && len(a.treeSelect.paths) >= 2 {
		var out []string
		for _, candidate := range a.treeSelect.inOrder(path) {
			if a.canTransferTreePath(candidate, false) {
				out = append(out, candidate)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return []string{path}
}

// rowDropZone is Tauri's updateDropTargetFromPoint for one row: a folder's
// middle 28-72% takes the entry in, otherwise it goes before or after.
func (a *application) rowDropZone(row ui.Element, entry document.ProjectEntry, drag treeDrag, at ui.Point) (treeDrop, bool) {
	if drag.reference || samePath(drag.path, entry.Path) || drag.folder && within(entry.Path, drag.path) {
		return treeDrop{}, false
	}
	_, y, _ := row.WindowToLocal(at.X, at.Y)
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
	c := ui.Current()
	row.DragFrom(func() any {
		curMods := mods
		if c != nil {
			curMods = c.Modifiers()
		}
		paths := a.treeSelect.dragPaths(entry.Path, entry.Folder, curMods)
		return treeDrag{path: entry.Path, folder: entry.Folder, paths: paths}
	}).OnDragging(func(on bool) {
		if on && !entry.Folder && !a.treeSelect.has(entry.Path) {
			curMods := mods
			if c != nil {
				curMods = c.Modifiers()
			}
			paths := a.treeSelect.dragPaths(entry.Path, entry.Folder, curMods)
			a.treeSelect.replace(paths...)
			a.bumpPanels()
		}
	})
	var activeDrop treeDrop
	var hasDrop bool
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if !hasDrop {
			return
		}
		accent := s.Hex("#2f6feb")
		switch activeDrop.position {
		case "into":
			p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, accent, 1.5, 4)
		case "before":
			p.Fill(ui.Rect{X: r.X + 8, Y: r.Y, W: r.W - 16, H: 2}, accent, 1)
		default:
			p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + r.H - 2, W: r.W - 16, H: 2}, accent, 1)
		}
	})
	row.OnDragMove(func(drag treeDrag, at ui.Point) {
		if !drag.single() {
			if hasDrop {
				hasDrop = false
				row.Repaint()
			}
			return
		}
		drop, ok := a.rowDropZone(row, entry, drag, at)
		if hasDrop != ok || activeDrop != drop {
			hasDrop, activeDrop = ok, drop
			row.Repaint()
		}
	}).OnDragOver(func(drag treeDrag, over bool) {
		if !over && hasDrop {
			hasDrop = false
			row.Repaint()
		}
	}).OnDrop(func(drag treeDrag, at ui.Point) {
		if hasDrop {
			hasDrop = false
			row.Repaint()
		}
		if !drag.single() {
			return
		}
		if drop, ok := a.rowDropZone(row, entry, drag, at); ok {
			a.treeSelect.replace()
			a.moveEntry(drag, drop)
		}
	})
}

// treeFolderDrop makes a section header take entries into its folder.
func (a *application) treeFolderDrop(header ui.Element, folder string) {
	over := false
	header.Draw(func(p *ui.Painter, r ui.Rect) {
		if !over {
			return
		}
		accent := s.Hex("#2f6feb")
		p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, accent, 1.5, 4)
	})
	header.OnDragOver(func(drag treeDrag, in bool) {
		next := in && !drag.reference && drag.single() && !samePath(filepath.Dir(drag.path), folder) && !(drag.folder && sameOrInside(folder, drag.path))
		if over != next {
			over = next
			header.Repaint()
		}
	}).OnDrop(func(drag treeDrag, _ ui.Point) {
		if over {
			over = false
			header.Repaint()
		}
		if !drag.reference && drag.single() {
			a.treeSelect.replace()
			a.moveEntry(drag, treeDrop{target: folder, position: "into"})
		}
	})
}

// fileDialogs draws the create, rename, delete and stale-import dialogs in
// the shape of Tauri's AppDialogModal (440 DIP wide).
func (a *application) fileDialogs() {
	c := ui.Current()
	d := &a.fileDialog
	if !d.open {
		return
	}
	p := portalColors()
	size := c.Size()
	title := map[string]string{"section": "原稿の末尾にセクションを追加", "file": createFileTitle, "folder": createFolderTitle, "materialsFolder": createMaterialsFolderTitle, "rename": renameTitle,
		"delete": deleteTitle, "stale": staleImportTitle}[d.kind]
	if d.kind == "extract" {
		title = "見出しを別ファイルへ切り出す"
	}
	if d.kind == "transfer" {
		title = transferDialogTitle(d.transferPaths)
	}
	confirm := map[string]string{"section": "追加", "extract": "切り出す", "file": "作成", "folder": "作成", "materialsFolder": "作成", "rename": "変更", "delete": "削除", "stale": "削除", "transfer": "実行"}[d.kind]
	openSig := bindDialogOpen(&d.open, func() {
		a.bumpModals()
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Hex("#000000").Alpha(.32)))
		panel.Key("file dialog").Label(title).Style(
			s.Width(440),
			s.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
			s.MaxHeight(func() float32 { return max(0, size.Get().Height-32) }),
			s.Background(p.band),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Radius(10), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.Hex("#000000").Alpha(.32)}),
		)
		ui.Row().Style(s.Padding(10, 14, 10, 14), s.Align(s.Center), s.Background(p.page), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(title).Style(s.Grow(1), s.FontSize(15), s.FontWeight(650)).Role(ui.RoleHeading)
			panelButton("閉じる", 28, 28, false).Style(buttonRadius(6)).OnClick(func() { openSig.Set(false) }).
				Children(func() { panelIcon("close", 14, s.Palette.TextMuted) })
		})
		ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).TrackScroll(a.scrollState("modal:fileops:" + d.kind)).Children(func() {
			ui.Column().Style(s.Padding(14), s.Gap(12)).Children(func() {
				errSig := bindField(&d.err)
				switch d.kind {
				case "file", "folder", "materialsFolder", "rename", "extract", "section":
					label := "フォルダー名"
					placeholder := ""
					switch {
					case d.kind == "section":
						label, placeholder = "見出し", "例　旅立ち"
					case d.kind == "file":
						label, placeholder = "テキストファイル名", "例: chapter-01"
					case d.kind == "folder":
						placeholder = "例: 第一章"
					case d.kind == "materialsFolder":
						placeholder = "例: 素材"
					case d.isReference:
						label = "ファイル名"
					case !d.isFolder:
						label = "テキストファイル名"
					}
					valSig := bindField(&d.value, func() {
						if errSig.Peek() != "" {
							errSig.Set("")
						}
					})
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
						input := ui.TextInput(valSig).Placeholder(placeholder).OnSubmit(a.submitFileDialog)
						input.Label(label).Style(s.Height(34), s.FontSize(14))
						if d.focus {
							d.focus = false
							input.AutoFocus()
							input.SetTextSelection(0, len([]rune(d.value)))
						}
					})
					if d.kind == "section" {
						ui.Text("見出しレベル").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						level := bindField(&d.sectionLevel)
						ui.Row().Style(s.Gap(10)).Children(func() {
							for i := 1; i <= 6; i++ {
								ui.Radio(level, i, fmt.Sprintf("H%d", i)).Style(s.FontSize(13))
							}
						})
					}
					if d.kind == "extract" {
						ui.Checkbox(bindField(&d.includeChildren), "子階層も含める")
					}
					if d.kind == "file" {
						extSig := bindField(&d.extension)
						ui.Column().Style(s.Gap(6)).Children(func() {
							ui.Text("形式").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
							ui.RadioGroup(func() {
								ui.Row().Style(s.Gap(18)).Children(func() {
									ui.Radio(extSig, "txt", ".txt テキスト").Style(s.FontSize(13))
									ui.Radio(extSig, "md", ".md Markdown").Style(s.FontSize(13))
								})
							})
						})
						ui.Column().Style(s.Gap(6)).Children(func() {
							ui.Text("テンプレート").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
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
							tplSig := ui.NewSignal(selected)
							ui.Select(tplSig, options).Label("テンプレート").Style(s.Height(34), s.Width(s.Fill)).OnChange(func() {
								cur := tplSig.Peek()
								d.templateID = ""
								for i, opt := range options {
									if opt == cur {
										d.templateID = ids[i]
										break
									}
								}
							})
							ui.Text("選択したテキストを、そのまま新規ファイルの本文へコピーします").Style(s.FontSize(11), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
						})
					}
				case "transfer":
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text("送り先").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
						options := make([]string, len(d.transferDests))
						selected := ""
						for i, dest := range d.transferDests {
							options[i] = dest.Label
							if samePath(dest.Path, d.transferDest) {
								selected = dest.Label
							}
						}
						if selected == "" && len(options) > 0 {
							selected = options[0]
							d.transferDest = d.transferDests[0].Path
						}
						destSig := ui.NewSignal(selected)
						ui.Select(destSig, options).Label("送り先").Style(s.Height(34), s.Width(s.Fill)).OnChange(func() {
							cur := destSig.Peek()
							for _, dest := range d.transferDests {
								if dest.Label == cur {
									d.transferDest = dest.Path
									break
								}
							}
						})
					})
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text("方法").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						modeSig := bindField(&d.transferMode)
						ui.RadioGroup(func() {
							ui.Column().Style(s.Gap(8)).Children(func() {
								ui.Radio(modeSig, "copy", "コピー（元に残す）").Style(s.FontSize(13))
								ui.Radio(modeSig, "move", "移動（元から取り除く）").Style(s.FontSize(13))
							})
						})
					})
				default:
					ui.Text(d.message).Style(s.FontSize(14), s.LineHeight(1.6))
					ui.Text(d.detail).Style(s.FontSize(12), s.LineHeight(1.6), s.TextColor(s.Palette.TextMuted))
				}
				ui.Show(func() bool { return errSig.Get() != "" }, func() {
					ui.Text(errSig).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
				})
				ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
					cancel := setupButton(p, "キャンセル", false, false).Style(s.MinWidth(88))
					if d.kind == "delete" || d.kind == "stale" {
						cancel.AutoFocus()
					}
					cancel.OnClick(func() {
						openSig.Set(false)
					})
					ok := setupButton(p, confirm, false, true).Style(s.MinWidth(88))
					if d.kind == "delete" || d.kind == "stale" {
						ok.Style(s.Background(s.Palette.Danger), s.BorderWidth(1), s.BorderColor(s.Palette.Danger))
					}
					ok.OnClick(func() {
						a.submitFileDialog()
					})
				})
			})
		})
	})
}
