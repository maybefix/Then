package main

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"thennative/internal/document"
	"thennative/internal/notation"
)

// Checkpoints follow Then 6b8766b's App.tsx (buildManuscriptSnapshot, the
// create, edit, delete and restore handlers, refreshPortableProjectState)
// with the store in internal/document/checkpoint.go.

const shelterLabel = "復元前の退避"

type checkpointState struct {
	root     string
	list     []document.Checkpoint
	deleted  map[string]bool
	conflict string
	pending  bool
	studio   *checkpointStudio
	// The files panel's section (WorkspaceSidebar's renderSnapshotSection).
	shelterOpen bool
	menu        string
	edit        *checkpointEdit
}

type checkpointEdit struct {
	cp          document.Checkpoint
	label, memo string
}

type toastAction struct {
	label string
	run   func()
}

func (a *application) showToastAction(message, label string, run func()) {
	a.toastMotion = toastMotion{start: a.motionStart()}
	a.toast, a.toastAction = message, &toastAction{label, run}
	a.bumpStatus()
	a.bumpModals()
}

// --- loading ----------------------------------------------------------------

func checkpointWarning(warning string) string {
	if storageAccess.MatchString(warning) || storageOffline.MatchString(warning) {
		return portableStorageMessage(warning)
	}
	return "チェックポイントの警告: " + warning
}

var (
	storageConflict = regexp.MustCompile(`(?i)rollback conflict|branch conflict|content conflict|revision conflict`)
	storageAccess   = regexp.MustCompile(`(?i)access is denied|permission denied|read-only|readonly|os error 5|アクセスが拒否|書き込み禁止|読み取り専用`)
	storageOffline  = regexp.MustCompile(`(?i)offline|placeholder|not available|cloud file|network|os error 362|os error 1168|オフライン|クラウド.?ファイル|利用できません`)
	storageRead     = regexp.MustCompile(`(?i)failed to (read|inspect)|読み込めませんでした`)
	storageParse    = regexp.MustCompile(`(?i)failed to (parse|decode)|unsupported .*schema version|project-relative path`)
)

// portableStorageMessage is portableStorageErrorMessage.
func portableStorageMessage(message string) string {
	switch {
	case storageConflict.MatchString(message):
		return "プロジェクトの管理データに食い違いがあるため保存を止めました。現在の作業を保全し、フォルダーの状態を確認してください。"
	case storageAccess.MatchString(message):
		return "プロジェクト状態が読み取り専用です。クラウドストレージやフォルダーの権限を確認してください。"
	case storageOffline.MatchString(message):
		return "プロジェクトの管理データを読み込めません。ファイルの取得が完了しているか確認してから再試行してください。"
	case storageRead.MatchString(message):
		return "必要なファイルを読み込めません。空の状態として扱わず、元のデータを上書きしません。ファイルが利用可能になったら再試行してください。"
	case storageParse.MatchString(message):
		return "プロジェクトの管理データを確認できません。空の状態で上書きせず、保存を止めました。元のファイルとバックアップを確認してください。"
	}
	return "プロジェクトの管理データを読み書きできませんでした。フォルダーの状態を確認してください。"
}

// checkpointWork is the work whose checkpoints the screens show: a work, not
// a library root.
func (a *application) checkpointWork() string {
	if a.project == nil || samePath(a.project.Path, a.project.LibraryRoot) {
		return ""
	}
	return a.project.Path
}

// openCheckpoints reads the work's checkpoints when it opens
// (restoreWorkspaceFromState and openWorkspace replace the list).
func (a *application) openCheckpoints() {
	root := a.checkpointWork()
	a.checkpoints.list, a.checkpoints.conflict, a.checkpoints.root = nil, "", root
	a.checkpoints.deleted, a.checkpoints.menu, a.checkpoints.edit = nil, "", nil
	a.loadProgress()
	if a.checkpoints.studio != nil {
		a.closeCheckpointStudio()
	}
	if root == "" {
		return
	}
	list, warnings, err := document.LoadCheckpoints(root)
	if err != nil {
		message := portableStorageMessage(err.Error())
		a.checkpoints.conflict = message
		a.status = message + " " + err.Error()
		a.showToast(message)
		return
	}
	a.checkpoints.list = list
	if len(warnings) > 0 {
		a.showToast(checkpointWarning(warnings[0]))
	}
}

// conflictWith is detectPortableCheckpointConflict.
func conflictWith(known, next []document.Checkpoint, allowAllRemoved bool) string {
	if !allowAllRemoved && len(known) > 0 && len(next) == 0 {
		return "チェックポイントが一度にすべて見えなくなりました。クラウド同期またはファイル取得の完了を待って再読込してください。"
	}
	for _, k := range known {
		i := slices.IndexFunc(next, func(n document.Checkpoint) bool { return n.ID == k.ID })
		if i < 0 {
			continue
		}
		n := next[i]
		if n.Revision < k.Revision {
			return "チェックポイント「" + k.Label + "」が既知の版より古くなっています。同期完了を待って再読込してください。"
		}
		if n.Revision == k.Revision && k.StorageHash != "" && n.StorageHash != "" && k.StorageHash != n.StorageHash {
			return "チェックポイント「" + k.Label + "」に同じrevisionの異なる内容が見つかりました。競合コピーを確認してください。"
		}
	}
	return ""
}

// refreshCheckpoints is refreshPortableProjectState for the checkpoint
// screen.
func (a *application) refreshCheckpoints() { a.refreshPortableState(false) }

// noticeWindowFocus reloads the work's shared state when the window comes
// back to the front, as Tauri's focus and visibilitychange listeners do.
func (a *application) noticeWindowFocus() {
	c := a.ui.ctx
	if c == nil {
		return
	}
	active := c.WindowActive().Peek()
	if active && a.windowSeen && !a.windowActive {
		a.links.refresh, a.links.includeOpen = true, true
		a.refreshPortableState(true)
		if a.panels.ideas.status == panelOpen || a.panels.connections.status == panelOpen || a.home.canvas {
			a.updateIdeas(true)
		}
		a.bumpAll()
	}
	a.windowActive, a.windowSeen = active, true
}

// refreshPortableState is refreshPortableProjectState: it reads the work's
// progress and checkpoints again, reports a sync that went backwards, and
// takes what another device saved.
func (a *application) refreshPortableState(focus bool) {
	if a.project == nil {
		return
	}
	root := a.project.Path
	progress, err := document.LoadFileProgress(root)
	cpRoot := a.checkpointWork()
	var list []document.Checkpoint
	var warnings []string
	if err == nil && cpRoot != "" {
		list, warnings, err = document.LoadCheckpoints(cpRoot)
	}
	if err != nil {
		message := portableStorageMessage(err.Error())
		a.checkpoints.conflict = message
		a.status = message + " " + err.Error()
		a.showToast(message)
		return
	}
	var knownProgress *document.ProgressState
	if a.progress != nil && a.progress.root == root {
		knownProgress = &a.progress.state
	}
	known := a.checkpoints.list
	conflict := ""
	for _, cp := range list {
		if a.checkpoints.deleted[cp.ID] {
			conflict = "削除済みのチェックポイント「" + cp.Label + "」が再出現しました。同期の巻き戻りを確認してください。"
			break
		}
	}
	if conflict == "" && knownProgress != nil {
		if progress.Revision < knownProgress.Revision {
			conflict = "同期されたproject.jsonが、すでに確認した版より古くなっています。同期完了を待って再読込してください。"
		} else if progress.Revision == knownProgress.Revision && knownProgress.Hash != "" && progress.Hash != knownProgress.Hash {
			conflict = "project.jsonに同じrevisionの異なる内容が見つかりました。競合コピーを確認してください。"
		}
	}
	if conflict == "" && cpRoot != "" {
		conflict = conflictWith(known, list, false)
	}
	if conflict != "" {
		a.checkpoints.conflict, a.status = conflict, conflict
		a.showToast(conflict)
		return
	}
	changed := knownProgress != nil && progressChanged(knownProgress.Progress, progress.Progress)
	if cpRoot != "" {
		changed = changed || len(known) != len(list)
		for _, k := range known {
			i := slices.IndexFunc(list, func(n document.Checkpoint) bool { return n.ID == k.ID })
			if i < 0 || list[i].Revision != k.Revision || list[i].StorageHash != k.StorageHash {
				changed = true
			}
		}
		a.checkpoints.list = list
	}
	a.checkpoints.conflict = ""
	a.progress = &progressRecord{root, progress}
	if terms, err := document.LoadProjectProofreadTerms(root); err == nil {
		a.proofread.projectTerms = terms
	}
	if ignored, err := document.LoadProjectProofreadIgnored(root); err == nil {
		a.proofread.ignored = ignored
	}
	a.proofread.invalidateProofreadScan()
	if a.treeData != nil && a.treeData.project == a.project {
		a.treeData.status = progress.Progress
	}
	switch {
	case len(warnings) > 0:
		a.showToast(checkpointWarning(warnings[0]))
	case changed && focus:
		a.showToast("同期されたプロジェクト状態を再読込しました")
	case changed:
		a.showToast("同期されたチェックポイントを再読込しました")
	}
	a.bumpPanels()
	a.bumpStatus()
	a.bumpScreen()
}

// applyCheckpointResult is applyCheckpointStoreResult.
func (a *application) applyCheckpointResult(list []document.Checkpoint, allowAllRemoved bool) bool {
	if conflict := conflictWith(a.checkpoints.list, list, allowAllRemoved); conflict != "" {
		a.checkpoints.conflict, a.status = conflict, conflict
		a.showToast(conflict)
		return false
	}
	a.checkpoints.list = list
	return true
}

// canWriteCheckpoints is canWritePortableProjectState.
func (a *application) canWriteCheckpoints() bool {
	if a.checkpoints.conflict == "" {
		return true
	}
	a.status = a.checkpoints.conflict
	a.showToast("同期・取得状態を確認して再読込するまで、プロジェクト状態の保存を停止します")
	return false
}

func (a *application) reportCheckpointStorage(err error) {
	message := portableStorageMessage(err.Error())
	if storageConflict.MatchString(err.Error()) {
		a.checkpoints.conflict = message
	}
	a.status = message + " " + err.Error()
	a.showToast(message)
}

// --- building ---------------------------------------------------------------

func checkpointID(prefix string, now int64) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyz"
	suffix := make([]byte, 6)
	for i := range suffix {
		suffix[i] = digits[rand.IntN(len(digits))]
	}
	return prefix + "-" + strconv.FormatInt(now, 36) + "-" + string(suffix)
}

func (a *application) checkpointTree(root string, entries []document.ProjectEntry) ([]document.CheckpointEntry, error) {
	out := make([]document.CheckpointEntry, 0, len(entries))
	for _, entry := range entries {
		rel, err := document.RelativeStoredPath(root, entry.Path)
		if err != nil {
			return nil, err
		}
		e := document.CheckpointEntry{Path: rel, Name: entry.Name, Kind: "file", Children: []document.CheckpointEntry{}}
		if entry.Folder {
			e.Kind = "folder"
			if e.Children, err = a.checkpointTree(root, entry.Children); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// openBody is the editor text of an open tab of path.
func (a *application) openBody(path string) (string, bool) {
	for _, tab := range a.tabs {
		if tab.file.Path != "" && samePath(tab.file.Path, path) {
			return tab.editor.Text().String(), true
		}
	}
	return "", false
}

// buildCheckpoint is buildManuscriptSnapshot. override replaces the text of
// one manuscript (a recovered or conflicting text).
func (a *application) buildCheckpoint(label, memo, reason string, override *document.ComparisonFile) (document.NewCheckpoint, error) {
	root := a.checkpointWork()
	if root == "" {
		return document.NewCheckpoint{}, errors.New("先にフォルダーを開いてください")
	}
	files := a.project.TextFiles()
	if override != nil && !slices.ContainsFunc(files, func(e document.ProjectEntry) bool { return samePath(e.Path, override.Path) }) {
		return document.NewCheckpoint{}, errors.New("作品フォルダーにない原稿です: " + override.Path)
	}
	var missing []string
	var out []document.CheckpointFile
	for _, entry := range files {
		var body string
		overridden := override != nil && samePath(entry.Path, override.Path)
		if overridden {
			body = document.Normalize(override.Text)
		} else if text, ok := a.openBody(entry.Path); ok {
			body = text
		} else if text, _, err := document.Read(entry.Path); err == nil {
			body = text
		} else {
			missing = append(missing, entry.Name)
			continue
		}
		rel, err := document.RelativeStoredPath(root, entry.Path)
		if err != nil {
			return document.NewCheckpoint{}, err
		}
		m := notation.Metrics(body)
		outline := m.OutlineCount
		if overridden {
			// Tauri counts only the top level for the overriding text.
			outline = 0
			for _, h := range notation.Headings(body) {
				if h.Depth == 0 {
					outline++
				}
			}
		}
		out = append(out, document.CheckpointFile{Path: rel, Name: entry.Name, Text: body, TextHash: m.TextHash,
			SemanticHash: m.SemanticHash, LineCount: m.LineCount, TextLength: m.TextLength,
			VisibleTextLength: m.VisibleTextLength, OutlineCount: outline})
	}
	if len(missing) > 0 {
		more := ""
		if len(missing) > 3 {
			more = "..."
		}
		return document.NewCheckpoint{}, errors.New("チェックポイントを作るには原稿の解析完了が必要です: " + strings.Join(missing[:min(3, len(missing))], ", ") + more)
	}
	if len(out) == 0 {
		return document.NewCheckpoint{}, errors.New("保存できる原稿がありません")
	}
	tree, err := a.checkpointTree(root, a.project.TreeEntries())
	if err != nil {
		return document.NewCheckpoint{}, err
	}
	now := a.now().UnixMilli()
	prefix := "snapshot"
	if reason != document.CheckpointManual {
		prefix = "shelter"
	}
	var parents []string
	if len(a.checkpoints.list) > 0 {
		parents = []string{a.checkpoints.list[0].ID}
	}
	return document.NewCheckpoint{ID: checkpointID(prefix, now), Reason: reason, Label: label, Memo: memo, CreatedAt: now,
		ParentIDs: parents, TreeName: a.project.Name, Tree: tree, Files: out}, nil
}

// storeCheckpoint writes cp; false when the store refused or the list
// conflicts.
func (a *application) storeCheckpoint(cp document.NewCheckpoint) (bool, error) {
	list, warnings, err := document.CreateCheckpoint(a.checkpointWork(), cp)
	if err != nil {
		return false, err
	}
	if !a.applyCheckpointResult(list, false) {
		return false, nil
	}
	if len(warnings) > 0 {
		a.showToast(checkpointWarning(warnings[0]))
		return false, nil
	}
	return true, nil
}

// createCheckpoint is handleCreateManuscriptSnapshot with a draft.
func (a *application) createCheckpoint(label, memo string) string {
	if a.checkpointWork() == "" {
		a.showToast("先にフォルダーを開いてください")
		return ""
	}
	if !a.canWriteCheckpoints() {
		return ""
	}
	cp, err := a.buildCheckpoint(label, memo, document.CheckpointManual, nil)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		return ""
	}
	ok, err := a.storeCheckpoint(cp)
	if err != nil {
		a.reportCheckpointStorage(err)
		return ""
	}
	if !ok {
		return ""
	}
	a.showToast("チェックポイントを作成しました")
	a.bumpPanels()
	a.bumpStatus()
	a.bumpScreen()
	return cp.ID
}

// jaDateTime is toLocaleDateString("ja-JP") and toLocaleTimeString with
// two-digit hours and minutes: "2026/11/29 09:05".
func (a *application) jaDateTime() string {
	now := a.now()
	return fmt.Sprintf("%d/%d/%d %02d:%02d", now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute())
}

// quickCheckpoint is handleQuickCreateManuscriptSnapshot (Ctrl/⌘+Shift+S,
// the top bar, the files panel's "+" and the status bar).
func (a *application) quickCheckpoint() {
	if a.checkpoints.pending {
		return
	}
	a.checkpoints.pending = true
	defer func() { a.checkpoints.pending = false }()
	label := a.jaDateTime()
	if id := a.createCheckpoint(label, ""); id != "" {
		a.showToastAction("保存点「"+label+"」を作りました", "見る", func() { a.openCheckpointStudio(id) })
	}
}

// storeTextInCheckpoint keeps one manuscript's text in a checkpoint of its
// work and returns its id; "" when it could not, with err for a failure the
// caller reports.
func (a *application) storeTextInCheckpoint(path, body string) (string, error) {
	if a.checkpointWork() == "" || !a.canWriteCheckpoints() {
		return "", nil
	}
	cp, err := a.buildCheckpoint(filepath.Base(path)+" "+a.jaDateTime(), "", document.CheckpointManual,
		&document.ComparisonFile{Path: path, Text: body})
	if err != nil {
		return "", err
	}
	ok, err := a.storeCheckpoint(cp)
	if err != nil || !ok {
		return "", err
	}
	return cp.ID, nil
}

// --- details and delete --------------------------------------------------------

func (a *application) askCheckpointDetails(cp document.Checkpoint) {
	if !a.canWriteCheckpoints() {
		return
	}
	a.checkpoints.edit = &checkpointEdit{cp: cp, label: cp.Label, memo: cp.Memo}
	a.bumpModals()
}

func (a *application) saveCheckpointDetails() {
	e := a.checkpoints.edit
	a.checkpoints.edit = nil
	a.bumpModals()
	if e == nil {
		return
	}
	label := strings.TrimSpace(e.label)
	if label == "" {
		label = e.cp.Label
	}
	if label == e.cp.Label && e.memo == e.cp.Memo {
		return
	}
	list, _, err := document.UpdateCheckpointDetails(a.checkpointWork(), e.cp.ID, e.cp.Revision, e.cp.StorageHash, label, e.memo)
	if err != nil {
		a.reportCheckpointStorage(err)
		return
	}
	if !a.applyCheckpointResult(list, false) {
		return
	}
	a.showToast("チェックポイントの名前とメモを変更しました")
	a.bumpPanels()
	a.bumpStatus()
	a.bumpScreen()
}

func (a *application) askDeleteCheckpoint(cp document.Checkpoint) {
	if cp.Reason != document.CheckpointManual {
		a.showToast("復元前の退避は自動管理のため削除できません")
		return
	}
	if !a.canWriteCheckpoints() {
		return
	}
	a.prompt = choicePrompt{open: true, kind: "confirm", title: "チェックポイントを削除", message: "「" + cp.Label + "」を削除しますか？",
		detail: "削除したチェックポイントには戻れません。", primaryLabel: "削除", secondLabel: "キャンセル", danger: true,
		confirm: func() { a.deleteCheckpoint(cp) }}
	a.bumpModals()
}

func (a *application) deleteCheckpoint(cp document.Checkpoint) {
	list, _, err := document.DeleteCheckpoint(a.checkpointWork(), cp.ID, cp.Revision, cp.StorageHash)
	if err != nil {
		a.reportCheckpointStorage(err)
		return
	}
	if a.checkpoints.deleted == nil {
		a.checkpoints.deleted = map[string]bool{}
	}
	a.checkpoints.deleted[cp.ID] = true
	if !a.applyCheckpointResult(list, true) {
		return
	}
	if s := a.checkpoints.studio; s != nil && s.selected == cp.ID {
		s.selected, s.compare = "", "current"
	}
	a.showToast("チェックポイントを削除しました")
	a.bumpPanels()
	a.bumpStatus()
	a.bumpScreen()
	a.bumpModals()
}

// --- restoring ----------------------------------------------------------------

func (a *application) shelterBeforeRestore() bool {
	cp, err := a.buildCheckpoint(shelterLabel, "", document.CheckpointShelter, nil)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		return false
	}
	ok, err := a.storeCheckpoint(cp)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		return false
	}
	return ok
}

func storedFolders(entries []document.CheckpointEntry, visit func(document.CheckpointEntry)) {
	for _, entry := range entries {
		if entry.Kind == "folder" {
			visit(entry)
			storedFolders(entry.Children, visit)
		}
	}
}

// restoreTreeOrder is restoreSnapshotTreeOrder: each folder's order as
// saved, or only the folders in only when it is not nil.
func restoreTreeOrder(root string, cp document.Checkpoint, only map[string]bool) error {
	order := func(folder string, children []document.CheckpointEntry) error {
		if only != nil && !only[document.ComparePathKey(folder)] {
			return nil
		}
		if info, err := os.Stat(folder); err != nil || !info.IsDir() {
			return errors.New("folder does not exist")
		}
		var names []string
		for _, child := range children {
			if _, err := os.Stat(document.StoredPathAbs(root, child.Path)); err == nil {
				names = append(names, child.Name)
			}
		}
		return document.ReorderEntries(root, folder, names)
	}
	if err := order(root, cp.Tree); err != nil {
		return err
	}
	var err error
	storedFolders(cp.Tree, func(e document.CheckpointEntry) {
		if err == nil {
			err = order(document.StoredPathAbs(root, e.Path), e.Children)
		}
	})
	return err
}

// restoreWrite writes body to path over its current file, keeping that
// file's BOM, front matter and line endings, or as a new file.
func restoreWrite(source, target, body string) (string, document.File, error) {
	_, file, err := document.Read(source)
	if err != nil {
		file = document.File{}
	}
	saved, err := file.SaveBody(target, body)
	if err != nil {
		return "", document.File{}, err
	}
	text, saved, err := document.Read(target)
	return text, saved, err
}

// showRestored puts restored texts in their open tabs and closes the tabs of
// deleted files.
func (a *application) showRestored(restored map[string]document.File, texts map[string]string, moved map[string]string, deleted []string) {
	for _, tab := range slices.Clone(a.tabs) {
		if tab.file.Path == "" {
			continue
		}
		if slices.ContainsFunc(deleted, func(p string) bool { return samePath(p, tab.file.Path) }) {
			a.dropTab(tab)
			continue
		}
		key := document.ComparePathKey(tab.file.Path)
		if to, ok := moved[key]; ok {
			key = to
		}
		if file, ok := restored[key]; ok {
			tab.editor.Load(texts[key])
			tab.file, tab.saveError = file, ""
			tab.save.failed, tab.save.conflict = false, false
			a.noteRecovery(tab)
		}
	}
	a.refreshProject()
	a.invalidateTreeData()
	if a.active != nil {
		a.rememberFile(a.active.file.Path)
	}
}

// restoreCheckpoint is handleRestoreManuscriptSnapshot after its question.
func (a *application) restoreCheckpoint(cp document.Checkpoint, confirmed bool) bool {
	root := a.checkpointWork()
	if root == "" || !a.canWriteCheckpoints() || !a.shelterBeforeRestore() {
		return false
	}
	keep := map[string]bool{}
	for _, f := range cp.Files {
		keep[document.ComparePathKey(document.StoredPathAbs(root, f.Path))] = true
	}
	var toDelete []string
	for _, entry := range a.project.TextFiles() {
		if !keep[document.ComparePathKey(entry.Path)] {
			toDelete = append(toDelete, entry.Path)
		}
	}
	fail := func(err error) bool {
		a.status = err.Error()
		a.showToast(err.Error())
		a.refreshProject()
		return false
	}
	var err error
	storedFolders(cp.Tree, func(e document.CheckpointEntry) {
		if err == nil {
			err = os.MkdirAll(document.StoredPathAbs(root, e.Path), 0o755)
		}
	})
	if err != nil {
		return fail(err)
	}
	restored, texts := map[string]document.File{}, map[string]string{}
	for _, f := range cp.Files {
		path := document.StoredPathAbs(root, f.Path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fail(err)
		}
		text, file, err := restoreWrite(path, path, f.Text)
		if err != nil {
			return fail(err)
		}
		restored[document.ComparePathKey(path)], texts[document.ComparePathKey(path)] = file, text
	}
	for _, path := range toDelete {
		if _, err := document.TrashEntry(root, path, a.appTrash()); err != nil && !errors.Is(err, os.ErrNotExist) {
			if _, statErr := os.Stat(path); statErr == nil {
				return fail(err)
			}
		}
	}
	a.refreshProject()
	if err := restoreTreeOrder(root, cp, nil); err != nil {
		return fail(err)
	}
	a.showRestored(restored, texts, nil, toDelete)
	if !confirmed {
		if len(toDelete) > 0 {
			a.showToast(fmt.Sprintf("チェックポイントに戻しました（追加ファイル%d件を削除）", len(toDelete)))
		} else {
			a.showToast("チェックポイントに戻しました")
		}
	}
	a.bumpAll()
	return true
}

// restoreCheckpointFile is handleRestoreManuscriptSnapshotFiles for one file
// with the "overwrite" policy, as the checkpoint screen calls it.
func (a *application) restoreCheckpointFile(cp document.Checkpoint, rel, relocatedFrom string) bool {
	root := a.checkpointWork()
	if root == "" || !a.canWriteCheckpoints() || !a.shelterBeforeRestore() {
		return false
	}
	i := slices.IndexFunc(cp.Files, func(f document.CheckpointFile) bool { return f.Path == rel })
	if i < 0 {
		a.showToast("復元するファイルまたはフォルダーを選択してください")
		return false
	}
	path := document.StoredPathAbs(root, rel)
	source := path
	moved := map[string]string{}
	if relocatedFrom != "" {
		source = relocatedFrom
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		a.status = err.Error()
		a.showToast(a.status)
		return false
	}
	_, file, readErr := document.Read(source)
	if relocatedFrom != "" {
		if _, err := document.TrashEntry(root, relocatedFrom, a.appTrash()); err != nil {
			if _, statErr := os.Stat(relocatedFrom); statErr == nil {
				a.status = err.Error()
				a.showToast(a.status)
				return false
			}
		}
		moved[document.ComparePathKey(relocatedFrom)] = document.ComparePathKey(path)
	}
	if readErr != nil {
		file = document.File{}
	}
	if _, err := file.SaveBody(path, cp.Files[i].Text); err != nil {
		a.status = err.Error()
		a.showToast(a.status)
		a.refreshProject()
		return false
	}
	text, saved, err := document.Read(path)
	if err != nil {
		a.status = err.Error()
		a.showToast(a.status)
		return false
	}
	for _, tab := range a.tabs {
		if to, ok := moved[document.ComparePathKey(tab.file.Path)]; ok && tab.file.Path != "" {
			tab.file = tab.file.Moved(document.StoredPathAbs(root, rel))
			_ = to
		}
	}
	a.showRestored(map[string]document.File{document.ComparePathKey(path): saved}, map[string]string{document.ComparePathKey(path): text}, nil, nil)
	a.bumpAll()
	return true
}

// restoreCheckpointOrder is handleRestoreManuscriptSnapshotOrder.
func (a *application) restoreCheckpointOrder(cp document.Checkpoint) bool {
	root := a.checkpointWork()
	if root == "" || !a.canWriteCheckpoints() || !a.shelterBeforeRestore() {
		return false
	}
	existing := map[string]bool{document.ComparePathKey(root): true}
	var visit func([]document.ProjectEntry)
	visit = func(entries []document.ProjectEntry) {
		for _, e := range entries {
			if e.Folder {
				existing[document.ComparePathKey(e.Path)] = true
				visit(e.Children)
			}
		}
	}
	visit(a.project.TreeEntries())
	if err := restoreTreeOrder(root, cp, existing); err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		return false
	}
	a.refreshProject()
	a.bumpAll()
	return true
}

// askRestoreCheckpoint is the files panel's 「この時点に戻す」.
func (a *application) askRestoreCheckpoint(cp document.Checkpoint) {
	if a.checkpointWork() == "" {
		a.showToast("このチェックポイントのプロジェクトを開いてください")
		return
	}
	if !a.canWriteCheckpoints() {
		return
	}
	a.prompt = choicePrompt{open: true, kind: "confirm", title: "チェックポイントに戻す", message: "「" + cp.Label + "」に戻しますか？",
		detail: "現在の状態は「" + shelterLabel + "」として自動保存されます。", primaryLabel: "戻す", secondLabel: "キャンセル",
		confirm: func() { a.restoreCheckpoint(cp, false) }}
	a.bumpModals()
}

// --- the status bar -----------------------------------------------------------------

func (a *application) showCheckpointStatus() bool {
	return a.checkpointWork() != "" && a.state.settingBool("showCheckpointStatus", true)
}

// projectVisibleLength is the work's VisibleTextLength, or false while the
// tree has not read every manuscript.
func (a *application) projectVisibleLength() (int, bool) {
	a.loadTreeData()
	if !a.treeData.indexed {
		return 0, false
	}
	live := a.treeFileInfo()
	total := 0
	for _, entry := range a.project.TextFiles() {
		key := projectSearchPath(entry.Path)
		info, ok := live[key]
		if !ok {
			info, ok = a.treeData.files[key]
		}
		if !ok || !info.readable {
			return 0, false
		}
		total += info.visible
	}
	return total, true
}

func latestManual(list []document.Checkpoint) *document.Checkpoint {
	for i := range list {
		if list[i].Reason == document.CheckpointManual {
			return &list[i]
		}
	}
	return nil
}

// checkpointAge is formatSnapshotAge.
func (a *application) checkpointAge(createdAt int64) string {
	now := a.now()
	minutes := (now.UnixMilli() - createdAt) / 60000
	switch {
	case minutes < 1:
		return "たった今"
	case minutes < 60:
		return fmt.Sprintf("%d分前", minutes)
	case minutes < 24*60:
		return fmt.Sprintf("%d時間前", minutes/60)
	}
	t := msTime(createdAt)
	return fmt.Sprintf("%d月%d日", t.Month(), t.Day())
}

func signedCount(n int) string {
	switch {
	case n == 0:
		return "±0"
	case n > 0:
		return "+" + formatCount(n)
	}
	return "−" + formatCount(-n)
}

// checkpointStatusLabel is CheckpointStatus's text and tooltip.
func (a *application) checkpointStatusLabel() (string, string, *document.Checkpoint) {
	latest := latestManual(a.checkpoints.list)
	if latest == nil {
		return "保存点なし", "現在の原稿の状態を手動の保存点として記録する（Ctrl+Shift+S）", nil
	}
	label := "保存点 " + a.checkpointAge(latest.CreatedAt)
	if total, ok := a.projectVisibleLength(); ok {
		label += " · " + signedCount(total-latest.TotalVisibleTextLength) + "字"
	}
	return label, "手動で作った保存点「" + latest.Label + "」との差分を見る", latest
}
