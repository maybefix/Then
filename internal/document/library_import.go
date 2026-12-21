package document

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The library layout and import rules follow src-tauri/src/library.rs of Then
// 0.7.0 (0f39abe): a library is a folder with .then/library.json, and its works
// are the folders directly under it that hold .then/project.json (or .brew).

// FolderKind is the result of InspectFolder: "library", "libraryProject",
// "project" (a work outside any library) or "folder".
type FolderInspection struct {
	Kind, Path, Name         string
	LibraryPath, ProjectPath string
}

// InspectFolder reports where a folder sits relative to a library.
func InspectFolder(path string) (FolderInspection, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return FolderInspection{}, err
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return FolderInspection{}, errors.New("フォルダーがありません: " + root)
	}
	result := FolderInspection{Path: root, Name: filepath.Base(root), Kind: "folder"}
	for candidate := root; ; candidate = filepath.Dir(candidate) {
		if isLibraryRoot(candidate) {
			result.LibraryPath = candidate
			break
		}
		if parent := filepath.Dir(candidate); parent == candidate {
			break
		}
	}
	if result.LibraryPath != "" {
		// The work is the ancestor directly under the library.
		for candidate := root; candidate != result.LibraryPath; candidate = filepath.Dir(candidate) {
			if filepath.Dir(candidate) == result.LibraryPath {
				if isProjectRoot(candidate) {
					result.ProjectPath = candidate
				}
				break
			}
		}
	}
	switch {
	case isLibraryRoot(root):
		result.Kind = "library"
	case result.ProjectPath == root:
		result.Kind = "libraryProject"
	case result.LibraryPath == "" && isProjectRoot(root):
		result.Kind = "project"
	}
	return result, nil
}

// LibraryName is the name saved in library.json, or the folder name.
func LibraryName(root string) string {
	if config, err := readLibraryConfig(root); err == nil && strings.TrimSpace(config.Name) != "" {
		return config.Name
	}
	return filepath.Base(root)
}

// libraryConfig keeps library.json fields in Tauri's order and any newer
// fields this version does not know, so a rewrite only changes projectOrder.
type libraryConfig struct {
	SchemaVersion uint32
	ID, Name      string
	ProjectOrder  []string
	PropertyTypes map[string]string
	fields        []libraryField
}

type libraryField struct {
	key   string
	value json.RawMessage
}

func readLibraryConfig(root string) (libraryConfig, error) {
	var config libraryConfig
	data, err := os.ReadFile(filepath.Join(root, ".then", "library.json"))
	if err != nil {
		return config, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return config, errors.New("library.json を読み取れません")
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return config, fmt.Errorf("library.json を読み取れません: %w", err)
		}
		key, _ := token.(string)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return config, fmt.Errorf("library.json を読み取れません: %w", err)
		}
		switch key {
		case "schemaVersion":
			err = json.Unmarshal(value, &config.SchemaVersion)
		case "id":
			err = json.Unmarshal(value, &config.ID)
		case "name":
			err = json.Unmarshal(value, &config.Name)
		case "projectOrder":
			err = json.Unmarshal(value, &config.ProjectOrder)
		case "propertyTypes":
			err = json.Unmarshal(value, &config.PropertyTypes)
		}
		if err != nil {
			return config, fmt.Errorf("library.json の %s を読み取れません: %w", key, err)
		}
		config.fields = append(config.fields, libraryField{key, value})
	}
	if config.SchemaVersion > 1 {
		return config, fmt.Errorf("未対応のライブラリのバージョン %d", config.SchemaVersion)
	}
	return config, nil
}

// encode writes the known fields as Tauri's serde_json::to_string_pretty does
// and keeps unknown fields after them.
func (c libraryConfig) encode() ([]byte, error) {
	known := []libraryField{}
	add := func(key string, value any) error {
		data, err := json.Marshal(value)
		if err == nil {
			known = append(known, libraryField{key, data})
		}
		return err
	}
	if err := errors.Join(add("schemaVersion", c.SchemaVersion), add("id", c.ID), add("name", c.Name)); err != nil {
		return nil, err
	}
	if len(c.ProjectOrder) > 0 {
		if err := add("projectOrder", c.ProjectOrder); err != nil {
			return nil, err
		}
	}
	if len(c.PropertyTypes) > 0 {
		if err := add("propertyTypes", c.PropertyTypes); err != nil {
			return nil, err
		}
	}
	for _, field := range c.fields {
		switch field.key {
		case "schemaVersion", "id", "name", "projectOrder", "propertyTypes":
		default:
			known = append(known, field)
		}
	}
	var out bytes.Buffer
	out.WriteString("{")
	for i, field := range known {
		if i > 0 {
			out.WriteString(",")
		}
		key, _ := json.Marshal(field.key)
		var value bytes.Buffer
		if err := json.Indent(&value, field.value, "  ", "  "); err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "\n  %s: %s", key, value.Bytes())
	}
	out.WriteString("\n}")
	return out.Bytes(), nil
}

// writeFileReplacing writes through a temporary file in the same folder, so a
// failed write never leaves a truncated library.json.
func writeFileReplacing(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(temp.Name())
	}
	return err
}

func validEntryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("名前を入力してください")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		return "", errors.New("名前に使えない文字が含まれています")
	}
	return name, nil
}

func insideLibrary(path string) bool {
	for candidate := path; ; candidate = filepath.Dir(candidate) {
		if isLibraryRoot(candidate) {
			return true
		}
		if filepath.Dir(candidate) == candidate {
			return false
		}
	}
}

// CreateLibraryFolder makes parent/name a new library. An existing folder is
// never turned into one, so its files cannot become library-root files.
func CreateLibraryFolder(parent, name string) (string, error) {
	folder, err := validEntryName(name)
	if err != nil {
		return "", err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	if insideLibrary(parent) {
		return "", errors.New("ライブラリの中に別のライブラリは作れません")
	}
	path := filepath.Join(parent, folder)
	if _, err := os.Lstat(path); err == nil {
		return "", errors.New("同じ名前のフォルダーが既にあります: " + path)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		return "", err
	}
	config := libraryConfig{SchemaVersion: 1, ID: "lib-" + strconv.FormatInt(time.Now().UnixMilli(), 10), Name: folder}
	data, err := config.encode()
	if err == nil {
		err = os.Mkdir(filepath.Join(path, ".then"), 0o755)
	}
	if err == nil {
		err = writeFileReplacing(filepath.Join(path, ".then", "library.json"), data)
	}
	if err != nil {
		if removeErr := os.RemoveAll(path); removeErr != nil {
			return "", fmt.Errorf("%w。作成途中のフォルダーが残っています: %s", err, path)
		}
		return "", err
	}
	return path, nil
}

// ImportReport describes a finished import.
type ImportReport struct {
	ProjectPath, Name string
	FileCount         int
	CheckpointCount   int
	Warnings          []string
}

// ImportError is a failed import. Leftover is the full path of a copy that
// could not be removed (empty when nothing was left behind).
type ImportError struct {
	Err      error
	Leftover string
}

func (e *ImportError) Error() string { return e.Err.Error() }
func (e *ImportError) Unwrap() error { return e.Err }

// Hooks used by tests to fail a step after the copy was made.
var (
	importRename      = os.Rename
	importWriteConfig = writeFileReplacing
)

// ImportProject copies source into library, verifies the copy byte for byte
// and only then gives it its final name and adds it to library.json's
// projectOrder. The source folder is only read.
func ImportProject(source, library string) (ImportReport, error) {
	fail := func(err error, leftover string) (ImportReport, error) {
		return ImportReport{}, &ImportError{Err: err, Leftover: leftover}
	}
	source, err := filepath.Abs(source)
	if err != nil {
		return fail(err, "")
	}
	library, err = filepath.Abs(library)
	if err != nil {
		return fail(err, "")
	}
	if info, err := os.Stat(source); err != nil || !info.IsDir() {
		return fail(errors.New("取り込み元のフォルダーがありません"), "")
	}
	if !isLibraryRoot(library) {
		return fail(errors.New("取り込み先のライブラリがありません"), "")
	}
	if isLibraryRoot(source) {
		return fail(errors.New("ライブラリは作品として取り込めません"), "")
	}
	if strings.EqualFold(filepath.Dir(source), library) {
		return fail(errors.New("この作品は既にライブラリの中にあります"), "")
	}
	if within(library, source) || within(source, library) {
		return fail(errors.New("ライブラリの中のフォルダーや、ライブラリを含むフォルダーは取り込めません"), "")
	}
	config, err := readLibraryConfig(library)
	if err != nil {
		return fail(err, "")
	}

	stagingRoot := filepath.Join(library, ".then", "importing")
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		return fail(fmt.Errorf("取り込み用のフォルダーを作れません: %w", err), "")
	}
	staging := filepath.Join(stagingRoot, "import-"+strconv.FormatInt(time.Now().UnixNano(), 10))
	discard := func(err error, path string) (ImportReport, error) {
		if removeErr := os.RemoveAll(path); removeErr != nil {
			return fail(err, path)
		}
		_ = os.Remove(stagingRoot) // Only succeeds when no other import is pending.
		return fail(err, "")
	}
	if err := copyTree(source, staging); err != nil {
		return discard(err, staging)
	}
	report, err := verifyCopy(source, staging)
	if err != nil {
		return discard(err, staging)
	}
	if err := ensureProjectConfig(staging); err != nil {
		return discard(err, staging)
	}
	name := filepath.Base(source)
	target := filepath.Join(library, name)
	for i := 2; exists(target); i++ {
		target = filepath.Join(library, fmt.Sprintf("%s (%d)", name, i))
	}
	if err := importRename(staging, target); err != nil {
		return discard(fmt.Errorf("検証したコピーをライブラリへ移せません: %w", err), staging)
	}
	_ = os.Remove(stagingRoot)

	config.ProjectOrder = append(append([]string(nil), config.ProjectOrder...), filepath.Base(target))
	data, err := config.encode()
	if err == nil {
		err = importWriteConfig(filepath.Join(library, ".then", "library.json"), data)
	}
	if err != nil {
		return discard(fmt.Errorf("library.json を更新できません: %w", err), target)
	}
	report.ProjectPath, report.Name = target, filepath.Base(target)
	return report, nil
}

func within(path, folder string) bool {
	// Windows paths compare without case.
	rel, err := filepath.Rel(strings.ToLower(folder), strings.ToLower(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func copyTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("読み取れません: %s: %w", path, pathless(err))
		}
		rel, _ := filepath.Rel(source, path)
		to := filepath.Join(target, rel)
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			return errors.New("シンボリックリンクを含むフォルダーは取り込めません: " + path)
		case entry.IsDir():
			return os.MkdirAll(to, 0o755)
		case !entry.Type().IsRegular():
			return nil
		}
		return copyFile(path, to)
	})
}

// pathless drops the path a *fs.PathError repeats after our own message.
func pathless(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("コピーできません: %s: %w", from, pathless(err))
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("コピーできません: %s: %w", to, pathless(err))
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("コピーできません: %s: %w", from, pathless(err))
	}
	if info, statErr := in.Stat(); statErr == nil {
		_ = os.Chtimes(to, info.ModTime(), info.ModTime())
	}
	return nil
}

type fingerprint struct {
	size int64
	hash [32]byte
}

func fingerprintTree(root string) (map[string]fingerprint, int, error) {
	files, folders := map[string]fingerprint{}, 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("読み取れません: %s: %w", path, pathless(err))
		}
		if path == root {
			return nil
		}
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			return errors.New("シンボリックリンクを含むフォルダーは取り込めません: " + path)
		case entry.IsDir():
			folders++
			return nil
		case !entry.Type().IsRegular():
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("読み取れません: %s: %w", path, pathless(err))
		}
		rel, _ := filepath.Rel(root, path)
		files[filepath.ToSlash(rel)] = fingerprint{int64(len(data)), sha256.Sum256(data)}
		return nil
	})
	return files, folders, err
}

// verifyCopy compares folder and file counts and every file's size and
// SHA-256, as Tauri's verify_copy does, then counts checkpoints.
func verifyCopy(source, copy string) (ImportReport, error) {
	var report ImportReport
	sourceFiles, sourceFolders, err := fingerprintTree(source)
	if err != nil {
		return report, err
	}
	copyFiles, copyFolders, err := fingerprintTree(copy)
	if err != nil {
		return report, err
	}
	if sourceFolders != copyFolders {
		return report, fmt.Errorf("フォルダー数が一致しません（元 %d / コピー %d）", sourceFolders, copyFolders)
	}
	if len(sourceFiles) != len(copyFiles) {
		return report, fmt.Errorf("ファイル数が一致しません（元 %d / コピー %d）", len(sourceFiles), len(copyFiles))
	}
	for path, want := range sourceFiles {
		got, ok := copyFiles[path]
		if !ok {
			return report, errors.New("コピーされていません: " + path)
		}
		if got != want {
			return report, errors.New("内容が一致しません: " + path)
		}
	}
	report.FileCount = len(sourceFiles)
	entries, err := os.ReadDir(filepath.Join(copy, ".then", "checkpoints"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return report, err
	}
	unreadable := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(copy, ".then", "checkpoints", entry.Name()))
		var value map[string]any
		if err != nil || json.Unmarshal(data, &value) != nil {
			unreadable++
			continue
		}
		report.CheckpointCount++
	}
	if unreadable > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf("取り込み元で読み込めないチェックポイントが %d 件あります", unreadable))
	}
	var progress struct{ FileProgress map[string]json.RawMessage }
	if data, err := os.ReadFile(filepath.Join(copy, ".then", "project.json")); err == nil && json.Unmarshal(data, &progress) == nil {
		for key := range progress.FileProgress {
			if info, err := os.Stat(filepath.Join(copy, filepath.FromSlash(key))); err != nil || !info.Mode().IsRegular() {
				report.Warnings = append(report.Warnings, "進捗ラベルの対象が見つかりません: "+key)
			}
		}
	}
	return report, nil
}

// ensureProjectConfig gives a plain folder a project.json so the copy is a
// library work. A legacy .brew config is read as it is.
func ensureProjectConfig(root string) error {
	if markerFile(root, ".then", "project.json") || markerFile(root, ".brew", "project.json") {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(root, ".then"), 0o755); err != nil {
		return err
	}
	return writeFileReplacing(filepath.Join(root, ".then", "project.json"), []byte("{\n  \"schemaVersion\": 1\n}"))
}
