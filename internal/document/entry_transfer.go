package document

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// TransferredEntry records one file moved or copied across works in a library,
// matching Tauri's entry_transfer::TransferredEntry (U5).
type TransferredEntry struct {
	OldPath          string
	NewPath          string
	Kind             string // "text" or "material"
	ContentHash      string
	SourceOrderIndex int
	HasSourceOrder   bool
}

// TransferEntriesResult is returned by TransferProjectEntries.
type TransferEntriesResult struct {
	Entries                []TransferredEntry
	CreatedMaterialsFolder string
}

// TransferUndoResult is returned by UndoTransferProjectEntries.
type TransferUndoResult struct {
	Undone  []TransferredEntry
	Skipped int
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func isMaterialBinaryExt(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".pdf":
		return true
	default:
		return false
	}
}

func transferEntryKind(p string) string {
	if isTextName(filepath.Base(p)) {
		return "text"
	}
	if isMaterialBinaryExt(p) {
		return "material"
	}
	return ""
}

func libraryRefsDir(root string, doc *projectDoc) string {
	var migration struct {
		ReferencesFolder string `json:"referencesFolder"`
	}
	_ = doc.get("ideaMigration", &migration)
	name := strings.TrimSpace(migration.ReferencesFolder)
	if name == "" || !filepath.IsLocal(name) {
		name = "資料"
	}
	return filepath.Join(root, filepath.FromSlash(name))
}

func materialsDirForTransfer(root string, doc *projectDoc) string {
	var materials string
	_ = doc.get("materialsFolder", &materials)
	if !validMaterialsFolderName(materials) {
		return ""
	}
	dir := filepath.Join(root, materials)
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return ""
}

func hasReservedComponent(rel string) bool {
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == ".then" || part == ".brew" {
			return true
		}
	}
	return false
}

func checkTransferSource(root string, doc *projectDoc, path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("ファイルだけ他の作品へ送れます")
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", errors.New("作品の外のファイルは送れません")
	}
	if hasReservedComponent(rel) {
		return "", errors.New("管理ファイルは送れません")
	}
	kind := transferEntryKind(path)
	if kind == "" {
		return "", errors.New("ノート・画像・PDF だけ送れます")
	}
	if isLibraryRoot(root) {
		first := strings.Split(filepath.ToSlash(rel), "/")[0]
		if isProjectRoot(filepath.Join(root, first)) {
			return "", errors.New("作品内のファイルはライブラリ直下から送れません")
		}
		if kind == "material" {
			refs := libraryRefsDir(root, doc)
			if !pathWithinDir(refs, path) {
				return "", errors.New("画像・PDF は資料フォルダーの中だけ送れます")
			}
		}
		return kind, nil
	}
	materials := materialsDirForTransfer(root, doc)
	if materials == "" || !pathWithinDir(materials, path) {
		return "", errors.New("素材のファイルだけ他の作品へ送れます")
	}
	return kind, nil
}

func moveFileCrossDevice(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyReferenceFile(src, dst); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

type transferMarks struct {
	progress json.RawMessage
	hasProg  bool
	star     json.RawMessage
	hasStar  bool
}

func relSlashKey(root, path string) (string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func readTransferMarks(root string, doc *projectDoc, path string) transferMarks {
	key, ok := relSlashKey(root, path)
	if !ok {
		return transferMarks{}
	}
	var m transferMarks
	var progress map[string]json.RawMessage
	if doc.get("fileProgress", &progress) == nil && progress != nil {
		if v, exists := progress[key]; exists {
			m.progress, m.hasProg = v, true
		}
	}
	var stars map[string]json.RawMessage
	if doc.get("noteStars", &stars) == nil && stars != nil {
		if v, exists := stars[key]; exists {
			m.star, m.hasStar = v, true
		}
	}
	return m
}

func takeTransferMarks(root string, doc *projectDoc, path string) transferMarks {
	m := readTransferMarks(root, doc, path)
	key, ok := relSlashKey(root, path)
	if !ok {
		return m
	}
	doc.retargetPaths(key, "", true)
	return m
}

func putTransferMarks(root string, doc *projectDoc, path string, m transferMarks) {
	key, ok := relSlashKey(root, path)
	if !ok {
		return
	}
	if m.hasProg {
		var progress map[string]json.RawMessage
		_ = doc.get("fileProgress", &progress)
		if progress == nil {
			progress = map[string]json.RawMessage{}
		}
		progress[key] = m.progress
		doc.set("fileProgress", progress)
	}
	if m.hasStar {
		var stars map[string]json.RawMessage
		_ = doc.get("noteStars", &stars)
		if stars == nil {
			stars = map[string]json.RawMessage{}
		}
		stars[key] = m.star
		doc.set("noteStars", stars)
	}
}

func removeOrderEntry(root string, doc *projectDoc, folder, name string) {
	key, err := orderKey(root, folder)
	if err != nil {
		return
	}
	order := doc.order()
	names, ok := order[key]
	if !ok {
		return
	}
	next := slices.DeleteFunc(slices.Clone(names), func(item string) bool { return item == name })
	order[key] = next
	doc.set("order", order)
}

func insertOrderEntry(root string, doc *projectDoc, folder, name string, index int, hasIndex bool) {
	key, err := orderKey(root, folder)
	if err != nil {
		return
	}
	names, err := displayNames(root, folder, doc)
	if err != nil {
		names = slices.Clone(doc.order()[key])
	}
	names = slices.DeleteFunc(names, func(item string) bool { return item == name })
	at := len(names)
	if hasIndex && index >= 0 && index < len(names) {
		at = index
	}
	names = slices.Insert(names, at, name)
	order := doc.order()
	order[key] = names
	doc.set("order", order)
}

// rewriteSentPathLinks rewrites path links (`@[[...]]`) in markdown that point
// to any file transferred together in the same batch, matching Tauri's
// rewriteSentPathLinks in src/entryTransfer.ts.
func rewriteSentPathLinks(markdown string, changes map[string]string) (string, bool) {
	if len(changes) == 0 {
		return markdown, false
	}
	var b strings.Builder
	at := 0
	for _, link := range scanFileLinks(markdown, true) {
		if !link.Path {
			continue
		}
		next, ok := changes[linkKey(link.Target)]
		if !ok || next == link.Target {
			continue
		}
		b.WriteString(markdown[at:link.From])
		b.WriteString(next)
		at = link.To
	}
	if at == 0 {
		return markdown, false
	}
	b.WriteString(markdown[at:])
	return b.String(), true
}

// TransferProjectEntries moves or copies material notes, images, and PDFs
// between scopes in the same library (matching Tauri's transfer_project_entries
// + rewriteSentLinks).
func TransferProjectEntries(sourceRoot, targetRoot string, sourcePaths []string, moveEntries bool) (TransferEntriesResult, error) {
	var result TransferEntriesResult
	absSource, err := filepath.Abs(sourceRoot)
	if err != nil {
		return result, err
	}
	absTarget, err := filepath.Abs(targetRoot)
	if err != nil {
		return result, err
	}
	if sameFilePath(absSource, absTarget) {
		return result, errors.New("同じ場所へは送れません")
	}
	if !sameLibrary(absSource, absTarget) {
		return result, errors.New("同じライブラリ内の作品へだけ送れます")
	}
	if len(sourcePaths) == 0 {
		return result, errors.New("送るファイルがありません")
	}

	sourceDoc, err := readProjectDoc(absSource)
	if err != nil {
		return result, err
	}
	targetDoc, err := readProjectDoc(absTarget)
	if err != nil {
		return result, err
	}

	type sourceItem struct {
		path string
		kind string
	}
	var sources []sourceItem
	for _, raw := range sourcePaths {
		absPath, err := filepath.Abs(raw)
		if err != nil {
			return result, err
		}
		kind, err := checkTransferSource(absSource, sourceDoc, absPath)
		if err != nil {
			return result, err
		}
		if !slices.ContainsFunc(sources, func(s sourceItem) bool { return sameFilePath(s.path, absPath) }) {
			sources = append(sources, sourceItem{path: absPath, kind: kind})
		}
	}

	// Prepare destination folders.
	notesFolder := absTarget
	var createdMaterials string
	if !isLibraryRoot(absTarget) {
		var existing string
		_ = targetDoc.get("materialsFolder", &existing)
		dir, err := ideaNoteDir(absTarget, existing)
		if err != nil {
			return result, err
		}
		notesFolder = dir
		if !strings.EqualFold(filepath.Base(dir), existing) {
			createdMaterials = filepath.Base(dir)
			targetDoc.set("materialsFolder", createdMaterials)
		}
	}
	refsFolder := filepath.Join(notesFolder, "資料")
	if isLibraryRoot(absTarget) {
		refsFolder = libraryRefsDir(absTarget, targetDoc)
	}
	needRefs := slices.ContainsFunc(sources, func(s sourceItem) bool { return s.kind == "material" })
	createdRefs := false
	if needRefs {
		if _, err := os.Stat(refsFolder); errors.Is(err, os.ErrNotExist) {
			if mkErr := os.MkdirAll(refsFolder, 0o755); mkErr != nil {
				if createdMaterials != "" {
					_ = os.Remove(filepath.Join(absTarget, createdMaterials))
				}
				return result, mkErr
			}
			createdRefs = true
		}
	}
	undoFolders := func() {
		if createdRefs {
			_ = os.Remove(refsFolder)
		}
		if createdMaterials != "" {
			_ = os.Remove(filepath.Join(absTarget, createdMaterials))
		}
	}

	type planned struct {
		source, target string
		kind           string
		orderIndex     int
		hasOrder       bool
	}
	var plan []planned
	reserved := map[string]bool{}
	for _, item := range sources {
		folder := notesFolder
		if item.kind == "material" {
			folder = refsFolder
		}
		base := filepath.Base(item.path)
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		var dst string
		for i := 1; ; i++ {
			cand := base
			if i > 1 {
				cand = fmt.Sprintf("%s-%d%s", stem, i, ext)
			}
			full := filepath.Join(folder, cand)
			key := strings.ToLower(full)
			if _, statErr := os.Lstat(full); errors.Is(statErr, os.ErrNotExist) && !reserved[key] {
				dst = full
				reserved[key] = true
				break
			}
		}
		orderIdx, hasOrder := 0, false
		if moveEntries && item.kind == "text" {
			if names, err := displayNames(absSource, filepath.Dir(item.path), sourceDoc); err == nil {
				if idx := slices.Index(names, filepath.Base(item.path)); idx >= 0 {
					orderIdx, hasOrder = idx, true
				}
			}
		}
		plan = append(plan, planned{
			source: item.path, target: dst, kind: item.kind,
			orderIndex: orderIdx, hasOrder: hasOrder,
		})
	}

	var done []planned
	rollbackFiles := func() {
		for i := len(done) - 1; i >= 0; i-- {
			item := done[i]
			if moveEntries {
				_ = moveFileCrossDevice(item.target, item.source)
			} else {
				_ = os.Remove(item.target)
			}
		}
	}
	for _, item := range plan {
		var opErr error
		if moveEntries {
			opErr = moveFileCrossDevice(item.source, item.target)
		} else {
			opErr = copyReferenceFile(item.source, item.target)
		}
		if opErr != nil {
			rollbackFiles()
			undoFolders()
			return result, opErr
		}
		done = append(done, item)
	}

	// Update project.json on target (and source when moving).
	for _, item := range plan {
		if item.kind != "text" {
			continue
		}
		var marks transferMarks
		if moveEntries {
			removeOrderEntry(absSource, sourceDoc, filepath.Dir(item.source), filepath.Base(item.source))
			marks = takeTransferMarks(absSource, sourceDoc, item.source)
		} else {
			marks = readTransferMarks(absSource, sourceDoc, item.source)
		}
		insertOrderEntry(absTarget, targetDoc, notesFolder, filepath.Base(item.target), 0, false)
		putTransferMarks(absTarget, targetDoc, item.target, marks)
	}
	if configurable(absTarget) || createdMaterials != "" {
		if err := targetDoc.save(); err != nil {
			rollbackFiles()
			undoFolders()
			return result, err
		}
	}
	if moveEntries && configurable(absSource) {
		if err := sourceDoc.save(); err != nil {
			// Best effort rollback.
			rollbackFiles()
			undoFolders()
			return result, err
		}
	}

	// Rewrite `@[[...]]` path links between files sent together.
	changes := make(map[string]string, len(plan))
	for _, item := range plan {
		fromRel, ok1 := relSlashKey(absSource, item.source)
		toRel, ok2 := relSlashKey(absTarget, item.target)
		if ok1 && ok2 {
			changes[linkKey(fromRel)] = toRel
		}
	}
	entries := make([]TransferredEntry, 0, len(plan))
	for _, item := range plan {
		if item.kind == "text" && len(changes) > 0 {
			if raw, file, err := ReadContents(item.target); err == nil {
				if updated, changed := rewriteSentPathLinks(raw, changes); changed {
					_ = file.SaveContents(updated)
				}
			}
		}
		data, err := os.ReadFile(item.target)
		if err != nil {
			return result, err
		}
		entries = append(entries, TransferredEntry{
			OldPath:          item.source,
			NewPath:          item.target,
			Kind:             item.kind,
			ContentHash:      sha256Hex(data),
			SourceOrderIndex: item.orderIndex,
			HasSourceOrder:   item.hasOrder,
		})
	}
	result.Entries = entries
	result.CreatedMaterialsFolder = createdMaterials
	return result, nil
}

// UndoTransferProjectEntries reverses a previous TransferProjectEntries call:
// moved files return to their original paths and copied files move to trash,
// skipping any file modified or removed at the destination.
func UndoTransferProjectEntries(sourceRoot, targetRoot string, entries []TransferredEntry, moved bool, appTrash string) (TransferUndoResult, error) {
	var result TransferUndoResult
	absSource, err := filepath.Abs(sourceRoot)
	if err != nil {
		return result, err
	}
	absTarget, err := filepath.Abs(targetRoot)
	if err != nil {
		return result, err
	}
	if !sameLibrary(absSource, absTarget) {
		return result, errors.New("同じライブラリ内の作品へだけ戻せます")
	}
	sourceDoc, err := readProjectDoc(absSource)
	if err != nil {
		return result, err
	}
	targetDoc, err := readProjectDoc(absTarget)
	if err != nil {
		return result, err
	}
	for _, entry := range entries {
		data, readErr := os.ReadFile(entry.NewPath)
		unchanged := readErr == nil && sha256Hex(data) == entry.ContentHash
		inside := pathWithinDir(absTarget, entry.NewPath) && pathWithinDir(absSource, entry.OldPath)
		_, origErr := os.Lstat(entry.OldPath)
		if !unchanged || !inside || (moved && origErr == nil) {
			result.Skipped++
			continue
		}
		if moved {
			if err := os.MkdirAll(filepath.Dir(entry.OldPath), 0o755); err != nil {
				return result, err
			}
			if err := moveFileCrossDevice(entry.NewPath, entry.OldPath); err != nil {
				return result, err
			}
			if entry.Kind == "text" {
				marks := takeTransferMarks(absTarget, targetDoc, entry.NewPath)
				removeOrderEntry(absTarget, targetDoc, filepath.Dir(entry.NewPath), filepath.Base(entry.NewPath))
				insertOrderEntry(absSource, sourceDoc, filepath.Dir(entry.OldPath), filepath.Base(entry.OldPath), entry.SourceOrderIndex, entry.HasSourceOrder)
				putTransferMarks(absSource, sourceDoc, entry.OldPath, marks)
			}
		} else {
			if _, trashErr := moveToTrash(entry.NewPath, appTrash); trashErr != nil {
				result.Skipped++
				continue
			}
			if entry.Kind == "text" {
				takeTransferMarks(absTarget, targetDoc, entry.NewPath)
				removeOrderEntry(absTarget, targetDoc, filepath.Dir(entry.NewPath), filepath.Base(entry.NewPath))
			}
		}
		result.Undone = append(result.Undone, entry)
	}
	if len(result.Undone) > 0 {
		if configurable(absTarget) {
			if err := targetDoc.save(); err != nil {
				return result, err
			}
		}
		if moved && configurable(absSource) {
			if err := sourceDoc.save(); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}
