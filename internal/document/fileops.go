package document

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// File-tree operations follow Then 0.7.0 (0f39abe): create_text_file,
// create_project_folder, rename_project_entry, move_project_entry,
// reorder_project_entries and delete_project_entry_to_trash in
// src-tauri/src/lib.rs. Unlike Tauri, .then/project.json is rewritten field
// by field, so keys this version does not know survive.

// EntryError reports a failed operation and, when the disk was left in a
// state other than before, where things are now.
type EntryError struct {
	Err      error
	Leftover string // a full path describing what remains, if anything
}

func (e *EntryError) Error() string {
	if e.Leftover != "" {
		return e.Err.Error() + "（" + e.Leftover + "）"
	}
	return e.Err.Error()
}
func (e *EntryError) Unwrap() error { return e.Err }

func checkEntryName(name, kind string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("%sを入力してください", kind)
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return "", fmt.Errorf("%sに使えない文字が含まれています: %s", kind, name)
	}
	if name == "." || name == ".." || name == ".then" || name == ".brew" {
		return "", fmt.Errorf("%sに使えない名前です: %s", kind, name)
	}
	return name, nil
}

func isTextName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".md" || ext == ".txt"
}

// TextFileName is Tauri's normalize_text_file_name: .txt when the name has
// no .md or .txt extension.
func TextFileName(name string) (string, error) {
	name, err := checkEntryName(name, "ファイル名")
	if err != nil {
		return "", err
	}
	if !isTextName(name) {
		name += ".txt"
	}
	return name, nil
}

// WithSourceExtension keeps the source file's .md or .txt when the typed
// name has neither (withSourceTextExtension in src/utils/textFileName.ts).
func WithSourceExtension(name, source string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || isTextName(trimmed) {
		return trimmed
	}
	ext := filepath.Ext(source)
	if !isTextName(source) {
		ext = ".txt"
	}
	return trimmed + ext
}

// CreateTextFile makes folder/name with a heading of its name. An existing
// name gets "-2", "-3", ... as in Tauri.
func CreateTextFile(folder, name string) (string, error) {
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return "", errors.New("作成先のフォルダーがありません: " + folder)
	}
	name, err := TextFileName(name)
	if err != nil {
		return "", err
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		candidate := name
		if i > 1 {
			candidate = stem + "-" + strconv.Itoa(i) + ext
		}
		path := filepath.Join(folder, candidate)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.WriteString("# " + strings.TrimSuffix(candidate, ext) + "\n")
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path)
			return "", err
		}
		return path, nil
	}
}

// CreateFolder makes folder/name; an existing name is an error.
func CreateFolder(folder, name string) (string, error) {
	name, err := checkEntryName(name, "フォルダー名")
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, name)
	if _, err := os.Lstat(path); err == nil {
		return "", errors.New("同じ名前の項目が既にあります: " + path)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		return "", err
	}
	return path, nil
}

var (
	ErrMaterialsFolderExists  = errors.New("materials folder already exists")
	ErrFolderAlreadyExists    = errors.New("folder already exists")
	ErrInvalidMaterialsFolder = errors.New("name cannot be used for the materials folder")
)

func validMaterialsFolderName(name string) bool {
	return name != "" &&
		strings.TrimSpace(name) == name &&
		name != "." &&
		name != ".." &&
		!strings.EqualFold(name, ".then") &&
		!strings.EqualFold(name, ".brew") &&
		!strings.ContainsAny(name, `/\:*?"<>|`)
}

func materialsFolderNameFor(root, name string) (string, *projectDoc, error) {
	checked, err := checkEntryName(name, "フォルダー名")
	if err != nil || !validMaterialsFolderName(checked) {
		return "", nil, fmt.Errorf("%w: %s", ErrInvalidMaterialsFolder, name)
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return "", nil, err
	}
	var current string
	if err := doc.get("materialsFolder", &current); err == nil && validMaterialsFolderName(current) {
		if info, statErr := os.Stat(filepath.Join(root, current)); statErr == nil && info.IsDir() {
			return "", nil, ErrMaterialsFolderExists
		}
	}
	return checked, doc, nil
}

// CreateMaterialsFolder creates a folder directly under root and records it as
// materialsFolder in .then/project.json, matching Tauri's
// create_project_materials_folder. An existing folder with the same name is not
// silently adopted.
func CreateMaterialsFolder(root, name string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(absRoot); err != nil || !info.IsDir() {
		return "", errors.New("作品フォルダーがありません: " + absRoot)
	}
	folderName, doc, err := materialsFolderNameFor(absRoot, name)
	if err != nil {
		return "", err
	}
	path := filepath.Join(absRoot, folderName)
	if _, err := os.Lstat(path); err == nil {
		return "", fmt.Errorf("%w: %s", ErrFolderAlreadyExists, path)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		return "", err
	}
	doc.set("materialsFolder", folderName)
	if err := doc.save(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

// SetMaterialsFolder marks an existing immediate child folder of root as the
// work's materialsFolder in .then/project.json, matching Tauri's
// set_project_materials_folder.
func SetMaterialsFolder(root, folderPath string) error {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absFolder, err := filepath.Abs(folderPath)
	if err != nil {
		return err
	}
	if info, err := os.Stat(absRoot); err != nil || !info.IsDir() {
		return errors.New("作品フォルダーがありません: " + absRoot)
	}
	if info, err := os.Stat(absFolder); err != nil || !info.IsDir() {
		return errors.New("フォルダーがありません: " + absFolder)
	}
	if !sameFilePath(filepath.Dir(absFolder), absRoot) {
		return errors.New("作品直下のフォルダーだけ素材フォルダーにできます")
	}
	folderName, doc, err := materialsFolderNameFor(absRoot, filepath.Base(absFolder))
	if err != nil {
		return err
	}
	doc.set("materialsFolder", folderName)
	return doc.save()
}

// --- .then/project.json -----------------------------------------------------

type projectDoc struct {
	root   string
	fields []libraryField
	// data is the file as read, for the state's content hash.
	data []byte
}

func projectConfigFile(root string) string { return filepath.Join(root, ".then", "project.json") }

// readProjectDoc reads the file ReadProject uses, keeping every field.
func readProjectDoc(root string) (*projectDoc, error) {
	doc := &projectDoc{root: root}
	var data []byte
	var err error
	for _, path := range []string{projectConfigFile(root), projectConfigFile(root) + ".bak", filepath.Join(root, ".brew", "project.json")} {
		data, err = os.ReadFile(path)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if err != nil {
		doc.set("schemaVersion", 1)
		return doc, nil
	}
	doc.data = data
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("作品設定を読み取れません: " + projectConfigFile(root))
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("作品設定を読み取れません: %w", err)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("作品設定を読み取れません: %w", err)
		}
		key, _ := token.(string)
		doc.fields = append(doc.fields, libraryField{key, value})
	}
	var version uint32 = 1
	if err := doc.get("schemaVersion", &version); err != nil || version != 1 {
		return nil, fmt.Errorf("未対応の作品設定のバージョン: %s", projectConfigFile(root))
	}
	return doc, nil
}

func (d *projectDoc) get(key string, v any) error {
	for _, f := range d.fields {
		if f.key == key {
			return json.Unmarshal(f.value, v)
		}
	}
	return nil
}

func (d *projectDoc) set(key string, v any) {
	data, _ := json.Marshal(v)
	for i, f := range d.fields {
		if f.key == key {
			d.fields[i].value = data
			return
		}
	}
	d.fields = append(d.fields, libraryField{key, data})
}

func (d *projectDoc) order() map[string][]string {
	order := map[string][]string{}
	_ = d.get("order", &order)
	if order == nil {
		order = map[string][]string{}
	}
	return order
}

// retargetPaths renames path keys under fileProgress, noteStars, and
// proofreadIgnored, as Tauri's retarget_file_progress_path and
// projectEntryActions do.
func (d *projectDoc) retargetPaths(from, to string, remove bool) {
	for _, key := range []string{"fileProgress", "noteStars", "proofreadIgnored"} {
		var values map[string]json.RawMessage
		if err := d.get(key, &values); err != nil || values == nil {
			continue
		}
		changed := false
		for path, value := range values {
			if path != from && !strings.HasPrefix(path, from+"/") {
				continue
			}
			delete(values, path)
			if !remove {
				values[to+path[len(from):]] = value
			}
			changed = true
		}
		if changed {
			d.set(key, values)
		}
	}
}

func renameOrderKeys(order map[string][]string, from, to string) {
	for key, names := range order {
		if key == from || strings.HasPrefix(key, from+"/") {
			delete(order, key)
			if to != "" {
				order[to+key[len(from):]] = names
			}
		}
	}
}

// orderKey is the project.json order key of folder ("." for the root).
func orderKey(root, folder string) (string, error) {
	rel, err := filepath.Rel(root, folder)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("作品の外の場所です: " + folder)
	}
	return filepath.ToSlash(rel), nil
}

var writeProjectConfig = writeProjectConfigFile

// save writes the document as Tauri does: verified temporary file, the old
// file kept as project.json.bak, then the new one in place. The revision is
// increased so a running Tauri notices the change.
func (d *projectDoc) save() error {
	var revision uint64
	_ = d.get("revision", &revision)
	d.set("revision", revision+1)
	var out bytes.Buffer
	out.WriteString("{")
	for i, field := range d.fields {
		if i > 0 {
			out.WriteString(",")
		}
		key, _ := json.Marshal(field.key)
		var value bytes.Buffer
		if err := json.Indent(&value, field.value, "  ", "  "); err != nil {
			return err
		}
		fmt.Fprintf(&out, "\n  %s: %s", key, value.Bytes())
	}
	out.WriteString("\n}")
	if err := writeProjectConfig(projectConfigFile(d.root), out.Bytes()); err != nil {
		return err
	}
	d.data = out.Bytes()
	return nil
}

func writeProjectConfigFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".project.json.*.tmp")
	if err != nil {
		return err
	}
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		var check bytes.Buffer
		if written, readErr := os.ReadFile(temp.Name()); readErr != nil || json.Compact(&check, written) != nil {
			err = errors.Join(errors.New("作品設定の一時ファイルを確認できません"), readErr)
		}
	}
	if err != nil {
		_ = os.Remove(temp.Name())
		return err
	}
	backup := path + ".bak"
	_, statErr := os.Stat(path)
	hadPrimary := statErr == nil
	if hadPrimary {
		_ = os.Remove(backup)
		if err := os.Rename(path, backup); err != nil {
			_ = os.Remove(temp.Name())
			return err
		}
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		if hadPrimary {
			_ = os.Rename(backup, path)
		}
		_ = os.Remove(temp.Name())
		return err
	}
	return nil
}

// configurable reports whether root keeps a project.json. A library root
// without one is left without (Tauri's find_project_root finds none).
func configurable(root string) bool {
	if _, err := os.Stat(projectConfigFile(root)); err == nil {
		return true
	}
	return !isLibraryRoot(root)
}

// displayNames are the names of folder's entries in the tree's order.
func displayNames(root, folder string, doc *projectDoc) ([]string, error) {
	key, err := orderKey(root, folder)
	if err != nil {
		return nil, err
	}
	entries, err := listProjectEntries(folder, key, doc.order(), isLibraryRoot(root), "", nil)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name
	}
	return names, nil
}

func checkInside(root, path string) error {
	if samePathFold(root, path) {
		return errors.New("作品のフォルダーそのものは操作できません")
	}
	key, err := orderKey(root, path)
	if err != nil {
		return err
	}
	for _, part := range strings.Split(key, "/") {
		if part == ".then" || part == ".brew" {
			return errors.New("アプリの管理データは操作できません: " + path)
		}
	}
	return nil
}

func samePathFold(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// RenameEntry renames path to name in the same folder and updates
// project.json. When project.json cannot be written, the entry goes back to
// its name; if even that fails the error names where it is.
func RenameEntry(root, path, name string) (string, error) {
	if err := checkInside(root, path); err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		name, err = checkEntryName(name, "フォルダー名")
	} else if isMaterialBinaryExt(path) {
		origExt := filepath.Ext(path)
		name, err = checkEntryName(name, "ファイル名")
		if err == nil {
			if strings.EqualFold(filepath.Ext(name), origExt) {
				stem := strings.TrimSpace(name[:len(name)-len(origExt)])
				if stem == "" {
					err = errors.New("ファイル名を入力してください")
				} else {
					name = stem + origExt
				}
			} else {
				name = name + origExt
			}
		}
	} else {
		name, err = TextFileName(name)
	}
	if err != nil {
		return "", err
	}
	next := filepath.Join(filepath.Dir(path), name)
	if _, err := os.Lstat(next); err == nil && !samePathFold(next, path) {
		return "", errors.New("同じ名前の項目が既にあります: " + next)
	}
	var doc *projectDoc
	if configurable(root) {
		if doc, err = readProjectDoc(root); err != nil {
			return "", err
		}
	}
	if err := os.Rename(path, next); err != nil {
		return "", err
	}
	if doc != nil {
		parentKey, _ := orderKey(root, filepath.Dir(path))
		oldKey, _ := orderKey(root, path)
		newKey, _ := orderKey(root, next)
		order := doc.order()
		if names, ok := order[parentKey]; ok {
			for i, n := range names {
				if n == filepath.Base(path) {
					names[i] = name
				}
			}
		}
		if info.IsDir() {
			renameOrderKeys(order, oldKey, newKey)
			var materials string
			if doc.get("materialsFolder", &materials) == nil && parentKey == "." && strings.EqualFold(materials, filepath.Base(path)) {
				doc.set("materialsFolder", name)
			}
		}
		doc.set("order", order)
		doc.retargetPaths(oldKey, newKey, false)
		if err := doc.save(); err != nil {
			return "", rollback(fmt.Errorf("作品設定を更新できません: %w", err), next, path)
		}
	}
	return next, nil
}

func rollback(cause error, now, back string) error {
	// os.Rename replaces files on Windows: never move over something that
	// appeared at the old place meanwhile.
	if _, err := os.Lstat(back); err == nil {
		return &EntryError{Err: fmt.Errorf("%w。元の場所に別の項目があるため戻せませんでした", cause), Leftover: "いまの場所: " + now}
	}
	if err := os.Rename(now, back); err != nil {
		return &EntryError{Err: fmt.Errorf("%w。元の場所にも戻せませんでした: %v", cause, err), Leftover: "いまの場所: " + now}
	}
	return &EntryError{Err: cause}
}

// MoveEntry moves source into target. With before or after, it goes next to
// that entry of target in the tree's order; otherwise it goes last.
func MoveEntry(root, source, target, next, position string) (string, error) {
	if err := checkInside(root, source); err != nil {
		return "", err
	}
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	if t, err := os.Stat(target); err != nil || !t.IsDir() {
		return "", errors.New("移動先のフォルダーがありません: " + target)
	}
	if !info.IsDir() && !isTextName(source) {
		return "", errors.New("ファイルツリーで移動できるのはテキストファイルだけです")
	}
	if _, err := orderKey(root, target); err != nil {
		return "", err
	}
	if samePathFold(filepath.Dir(source), target) {
		return "", errors.New("すでにそのフォルダーにあります")
	}
	if info.IsDir() && (samePathFold(source, target) || within(target, source)) {
		return "", errors.New("フォルダーを自分自身の中へ移動できません")
	}
	dest := filepath.Join(target, filepath.Base(source))
	if _, err := os.Lstat(dest); err == nil {
		return "", errors.New("移動先に同じ名前の項目が既にあります: " + dest)
	}
	var doc *projectDoc
	if configurable(root) {
		if doc, err = readProjectDoc(root); err != nil {
			return "", err
		}
		oldNames, err := displayNames(root, filepath.Dir(source), doc)
		if err != nil {
			return "", err
		}
		newNames, err := displayNames(root, target, doc)
		if err != nil {
			return "", err
		}
		name := filepath.Base(source)
		oldNames = slices.DeleteFunc(oldNames, func(n string) bool { return n == name })
		at := len(newNames)
		if next != "" {
			at = slices.Index(newNames, filepath.Base(next))
			if at < 0 {
				return "", errors.New("並べる位置の項目がありません: " + next)
			}
			if position == "after" {
				at++
			}
		}
		newNames = slices.Insert(newNames, at, name)
		order := doc.order()
		oldKey, _ := orderKey(root, source)
		newKey, _ := orderKey(root, dest)
		if info.IsDir() {
			renameOrderKeys(order, oldKey, newKey)
		}
		oldParent, _ := orderKey(root, filepath.Dir(source))
		newParent, _ := orderKey(root, target)
		order[oldParent], order[newParent] = oldNames, newNames
		doc.set("order", order)
		doc.retargetPaths(oldKey, newKey, false)
	}
	if err := os.Rename(source, dest); err != nil {
		return "", err
	}
	if doc != nil {
		if err := doc.save(); err != nil {
			return "", rollback(fmt.Errorf("作品設定を更新できません: %w", err), dest, source)
		}
	}
	return dest, nil
}

// ReorderEntries saves names as folder's order.
func ReorderEntries(root, folder string, names []string) error {
	key, err := orderKey(root, folder)
	if err != nil {
		return err
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return err
	}
	order := doc.order()
	order[key] = names
	doc.set("order", order)
	return doc.save()
}

// Reorder moves name before or after next within its folder's order.
func Reorder(root, path, next, position string) error {
	doc, err := readProjectDoc(root)
	if err != nil {
		return err
	}
	folder := filepath.Dir(path)
	names, err := displayNames(root, folder, doc)
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	names = slices.DeleteFunc(names, func(n string) bool { return n == name })
	at := slices.Index(names, filepath.Base(next))
	if at < 0 {
		return errors.New("並べる位置の項目がありません: " + next)
	}
	if position == "after" {
		at++
	}
	return ReorderEntries(root, folder, slices.Insert(names, at, name))
}

// DeletePlan counts what a delete moves, as plan_delete_project_entry does.
type DeletePlan struct {
	Folder                         bool
	TextFiles, OtherFiles, Folders int
	Paths                          []string
}

func PlanDelete(root, path string) (DeletePlan, error) {
	var plan DeletePlan
	if err := checkInside(root, path); err != nil {
		return plan, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return plan, err
	}
	plan.Folder = info.IsDir()
	err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != path && (d.Name() == ".then" || d.Name() == ".brew") {
			return filepath.SkipDir
		}
		plan.Paths = append(plan.Paths, p)
		switch {
		case d.IsDir():
			if p != path {
				plan.Folders++
			}
		case isTextName(p):
			plan.TextFiles++
		default:
			plan.OtherFiles++
		}
		return nil
	})
	return plan, err
}

// TrashResult says where a deleted entry went.
type TrashResult struct {
	System   bool   // the desktop's recycle bin
	AppTrash string // the full path in the app's trash otherwise
}

// systemTrash sends path to the desktop's recycle bin (trash_windows.go).
var systemTrash = sendToSystemTrash

// TrashEntry moves path to the recycle bin, or to appTrash when the recycle
// bin refuses it, then removes it from project.json. Nothing is deleted for
// good. When project.json cannot be updated the entry stays in the trash and
// the error says so.
func TrashEntry(root, path, appTrash string) (TrashResult, error) {
	if _, err := PlanDelete(root, path); err != nil {
		return TrashResult{}, err
	}
	info, _ := os.Stat(path)
	result, err := moveToTrash(path, appTrash)
	if err != nil {
		return result, err
	}
	if configurable(root) {
		doc, err := readProjectDoc(root)
		if err == nil {
			parentKey, _ := orderKey(root, filepath.Dir(path))
			key, _ := orderKey(root, path)
			order := doc.order()
			if names, ok := order[parentKey]; ok {
				order[parentKey] = slices.DeleteFunc(names, func(n string) bool { return n == filepath.Base(path) })
			}
			if info.IsDir() {
				renameOrderKeys(order, key, "")
			}
			doc.set("order", order)
			doc.retargetPaths(key, "", true)
			err = doc.save()
		}
		if err != nil {
			where := "ごみ箱"
			if !result.System {
				where = result.AppTrash
			}
			return result, &EntryError{Err: fmt.Errorf("削除した項目の作品設定を更新できません: %w", err), Leftover: "移動先: " + where}
		}
	}
	return result, nil
}

func moveToTrash(path, appTrash string) (TrashResult, error) {
	// THEN_NATIVE_NO_SYSTEM_TRASH keeps tests and QA runs out of the desktop's recycle bin.
	if os.Getenv("THEN_NATIVE_NO_SYSTEM_TRASH") == "" && systemTrash(path) == nil {
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			return TrashResult{System: true}, nil
		}
	}
	if appTrash == "" {
		return TrashResult{}, errors.New("ごみ箱へ移せませんでした: " + path)
	}
	if err := os.MkdirAll(appTrash, 0o755); err != nil {
		return TrashResult{}, err
	}
	dest := filepath.Join(appTrash, strconv.FormatInt(time.Now().UnixMilli(), 10)+"-"+filepath.Base(path))
	if err := os.Rename(path, dest); err != nil {
		return TrashResult{}, fmt.Errorf("ごみ箱へ移せませんでした: %w", err)
	}
	return TrashResult{AppTrash: dest}, nil
}

// TrashFolderFor is the app trash of root under the state folder, keyed like
// Tauri's hash_path_for_trash.
func TrashFolderFor(stateDir, root string) string {
	if stateDir == "" {
		return ""
	}
	hash := uint64(0xcbf29ce484222325)
	for _, b := range []byte(root) {
		hash ^= uint64(b)
		hash *= 0x100000001b3
	}
	return filepath.Join(stateDir, "trash", fmt.Sprintf("%016x", hash))
}

// StaleImports lists copies left in library/.then/importing by an import
// that did not finish (list_stale_imports).
func StaleImports(library string) ([]string, error) {
	dir := filepath.Join(library, ".then", "importing")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = filepath.Join(dir, e.Name())
	}
	slices.Sort(paths)
	return paths, nil
}

// DiscardStaleImports moves .then/importing to the trash (Tauri removes it
// for good). The source folders were only read, so nothing else changes.
func DiscardStaleImports(library, appTrash string) (TrashResult, error) {
	dir := filepath.Join(library, ".then", "importing")
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return TrashResult{}, nil
	}
	result, err := moveToTrash(dir, appTrash)
	if err != nil {
		return result, &EntryError{Err: err, Leftover: "残っている場所: " + dir}
	}
	return result, nil
}
