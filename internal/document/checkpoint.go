package document

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Checkpoints follow Then 6b8766b's checkpoint_store.rs: one JSON file per
// checkpoint in <work>/.then/checkpoints/<id>.json, schema version 1, paths
// relative to the work with "/" separators. The Go version writes the same
// fields in the same order and keeps fields it does not know when it
// rewrites a file (Tauri drops them).

const (
	CheckpointManual  = "manual"
	CheckpointShelter = "auto-before-restore"
	maxAutoShelters   = 3
)

var checkpointLock sync.Mutex

// Checkpoint is a ManuscriptSnapshot. Paths are relative to the work.
type Checkpoint struct {
	ID                                      string
	Revision                                uint64
	StorageHash                             string // SHA-256 of the file as read
	CreatedAt                               int64
	Reason                                  string
	Label, Memo                             string
	ParentIDs                               []string
	TreeName                                string
	Tree                                    []CheckpointEntry
	Files                                   []CheckpointFile
	FileCount                               int
	TotalTextLength, TotalVisibleTextLength int
}

type CheckpointEntry struct {
	Path        string            `json:"path"`
	Name        string            `json:"name"`
	Kind        string            `json:"kind"`
	Children    []CheckpointEntry `json:"children"`
	FileID      *string           `json:"fileId,omitempty"`
	ContentHash *string           `json:"contentHash,omitempty"`
}

type CheckpointFile struct {
	Path              string `json:"path"`
	Name              string `json:"name"`
	Text              string `json:"text"`
	TextHash          string `json:"textHash"`
	SemanticHash      string `json:"semanticHash"`
	LineCount         int    `json:"lineCount"`
	TextLength        int    `json:"textLength"`
	VisibleTextLength int    `json:"visibleTextLength"`
	OutlineCount      int    `json:"outlineCount"`
}

type storedTree struct {
	Path     string            `json:"path"`
	Name     string            `json:"name"`
	Children []CheckpointEntry `json:"children"`
}

type storedCheckpoint struct {
	SchemaVersion          uint32           `json:"schemaVersion"`
	Revision               uint64           `json:"revision"`
	ID                     string           `json:"id"`
	CreatedAt              int64            `json:"createdAt"`
	Reason                 string           `json:"reason"`
	Label                  string           `json:"label"`
	Memo                   string           `json:"memo"`
	ParentIDs              []string         `json:"parentIds"`
	ProjectTree            storedTree       `json:"projectTree"`
	Files                  []CheckpointFile `json:"files"`
	FileCount              int              `json:"fileCount"`
	TotalTextLength        int              `json:"totalTextLength"`
	TotalVisibleTextLength int              `json:"totalVisibleTextLength"`
}

// CheckpointDir is where a work keeps its checkpoints.
func CheckpointDir(root string) string { return filepath.Join(root, ".then", "checkpoints") }

func validCheckpointID(id string) error {
	if id == "" || len(id) > 128 {
		return errors.New("checkpoint id contains invalid characters")
	}
	for i := 0; i < len(id); i++ {
		b := id[i]
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '-' || b == '_') {
			return errors.New("checkpoint id contains invalid characters")
		}
	}
	return nil
}

// ValidStoredPath is validate_stored_project_path.
func ValidStoredPath(path string) error {
	if path == "" || strings.Contains(path, `\`) {
		return errors.New("project-relative path is not normalized")
	}
	parts := strings.Split(path, "/")
	first := parts[0]
	if first == "" || first == "." || first == ".." || strings.Contains(first, ":") || strings.EqualFold(first, ".then") {
		return errors.New("project-relative path is not allowed")
	}
	for _, part := range parts[1:] {
		if part == "" || part == "." || part == ".." {
			return errors.New("project-relative path is not normalized")
		}
	}
	if filepath.IsAbs(path) {
		return errors.New("project-relative path must not be absolute")
	}
	return nil
}

func validEntry(entry CheckpointEntry) error {
	if err := ValidStoredPath(entry.Path); err != nil {
		return err
	}
	if entry.Kind != "file" && entry.Kind != "folder" {
		return errors.New("checkpoint tree entry kind is invalid")
	}
	for _, child := range entry.Children {
		if err := validEntry(child); err != nil {
			return err
		}
	}
	return nil
}

func (s storedCheckpoint) validate() error {
	if s.SchemaVersion != 1 {
		return fmt.Errorf("unsupported checkpoint schema version: %d", s.SchemaVersion)
	}
	if s.Revision == 0 {
		return errors.New("checkpoint revision must be positive")
	}
	if err := validCheckpointID(s.ID); err != nil {
		return err
	}
	if s.Reason != CheckpointManual && s.Reason != CheckpointShelter {
		return errors.New("checkpoint reason is invalid")
	}
	for _, id := range s.ParentIDs {
		if err := validCheckpointID(id); err != nil {
			return err
		}
	}
	if s.ProjectTree.Path != "." {
		return errors.New("checkpoint project root path must be '.'")
	}
	for _, entry := range s.ProjectTree.Children {
		if err := validEntry(entry); err != nil {
			return err
		}
	}
	if len(s.Files) == 0 {
		return errors.New("checkpoint must contain at least one file")
	}
	seen := map[string]bool{}
	for _, file := range s.Files {
		if err := ValidStoredPath(file.Path); err != nil {
			return err
		}
		key := strings.ToLower(file.Path)
		if seen[key] {
			return errors.New("checkpoint contains duplicate file paths")
		}
		seen[key] = true
	}
	if s.FileCount != len(s.Files) {
		return errors.New("checkpoint file count does not match files")
	}
	return nil
}

// parseCheckpoint reads a checkpoint the way serde does: unknown fields are
// ignored, missing parentIds and children default to empty.
func parseCheckpoint(path string, data []byte) (storedCheckpoint, error) {
	if !utf8.Valid(data) {
		return storedCheckpoint{}, fmt.Errorf("failed to decode %s: stream did not contain valid UTF-8", path)
	}
	var s storedCheckpoint
	if err := json.Unmarshal(data, &s); err != nil {
		return storedCheckpoint{}, fmt.Errorf("failed to parse %s: %v", path, err)
	}
	if err := s.validate(); err != nil {
		return storedCheckpoint{}, err
	}
	return s, nil
}

func checkpointFile(root, id string) (string, error) {
	if err := validCheckpointID(id); err != nil {
		return "", err
	}
	return filepath.Join(CheckpointDir(root), id+".json"), nil
}

// readCheckpoint returns the checkpoint and the bytes it came from. A
// readable but invalid file is recovered from its .json.bak, as Tauri does.
func readCheckpoint(path string) (storedCheckpoint, []byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return storedCheckpoint{}, nil, fmt.Errorf("failed to read %s: %v", path, err)
	}
	stem := strings.TrimSuffix(filepath.Base(path), ".json")
	s, primary := parseCheckpoint(path, data)
	if primary == nil && s.ID != stem {
		primary = errors.New("checkpoint id does not match its filename")
	}
	if primary == nil {
		return s, data, nil
	}
	if strings.Contains(primary.Error(), "unsupported checkpoint schema version") {
		return storedCheckpoint{}, nil, primary
	}
	backup := path + ".bak"
	if _, err := os.Stat(backup); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return storedCheckpoint{}, nil, primary
		}
		return storedCheckpoint{}, nil, err
	}
	data, err = os.ReadFile(backup)
	if err != nil {
		return storedCheckpoint{}, nil, fmt.Errorf("%v; checkpoint backup recovery failed: failed to read %s: %v", primary, backup, err)
	}
	s, err = parseCheckpoint(backup, data)
	if err != nil {
		return storedCheckpoint{}, nil, fmt.Errorf("%v; checkpoint backup recovery failed: %v", primary, err)
	}
	if s.ID != stem {
		return storedCheckpoint{}, nil, fmt.Errorf("%v; checkpoint backup id does not match its filename", primary)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return storedCheckpoint{}, nil, fmt.Errorf("failed to restore checkpoint backup: %v", err)
	}
	return s, data, nil
}

func runtimeCheckpoint(s storedCheckpoint, data []byte) Checkpoint {
	sum := sha256.Sum256(data)
	return Checkpoint{ID: s.ID, Revision: s.Revision, StorageHash: hex.EncodeToString(sum[:]), CreatedAt: s.CreatedAt,
		Reason: s.Reason, Label: s.Label, Memo: s.Memo, ParentIDs: s.ParentIDs, TreeName: s.ProjectTree.Name,
		Tree: s.ProjectTree.Children, Files: s.Files, FileCount: s.FileCount,
		TotalTextLength: s.TotalTextLength, TotalVisibleTextLength: s.TotalVisibleTextLength}
}

// listCheckpoints returns the readable checkpoints, newest first, and one
// warning per file it could not read. A store with files but none readable is
// an error, never an empty list.
func listCheckpoints(root string) ([]Checkpoint, []string, error) {
	dir := CheckpointDir(root)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("チェックポイント一覧を読み込めませんでした: %v", err)
	}
	var out []Checkpoint
	var warnings []string
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		s, data, err := readCheckpoint(filepath.Join(dir, entry.Name()))
		if err != nil {
			warnings = append(warnings, entry.Name()+" を読み込めませんでした: "+err.Error())
			continue
		}
		out = append(out, runtimeCheckpoint(s, data))
	}
	slices.SortStableFunc(out, func(a, b Checkpoint) int {
		switch {
		case a.CreatedAt > b.CreatedAt:
			return -1
		case a.CreatedAt < b.CreatedAt:
			return 1
		}
		return 0
	})
	if len(out) == 0 && len(warnings) > 0 {
		return nil, nil, errors.New("チェックポイントを読み込めませんでした。最初のエラー: " + warnings[0])
	}
	return out, warnings, nil
}

func pruneShelters(root string) error {
	list, warnings, err := listCheckpoints(root)
	if err != nil || len(warnings) > 0 {
		// Older shelters stay while the store is only partly visible.
		return err
	}
	kept := 0
	for _, cp := range list {
		if cp.Reason != CheckpointShelter {
			continue
		}
		if kept++; kept <= maxAutoShelters {
			continue
		}
		path, err := checkpointFile(root, cp.ID)
		if err != nil {
			return err
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("failed to prune old shelter: %v", err)
		}
	}
	return nil
}

// LoadCheckpoints is load_project_checkpoints without the legacy migration:
// it prunes old shelters and lists the work's checkpoints.
func LoadCheckpoints(root string) ([]Checkpoint, []string, error) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, nil, errors.New("project root does not exist")
	}
	checkpointLock.Lock()
	defer checkpointLock.Unlock()
	if _, _, err := listCheckpoints(root); err != nil {
		return nil, nil, err
	}
	if err := pruneShelters(root); err != nil {
		return nil, nil, err
	}
	return listCheckpoints(root)
}

func marshalCheckpoint(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

// writeVerified writes data next to path, syncs it and reads it back.
func writeVerified(path string, data []byte) (string, error) {
	temp := fmt.Sprintf("%s.tmp-%d-%d", path, os.Getpid(), time.Now().UnixMilli())
	file, err := os.Create(temp)
	if err != nil {
		return "", fmt.Errorf("failed to create temporary checkpoint: %v", err)
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(temp)
		return "", fmt.Errorf("failed to write temporary checkpoint: %v", err)
	}
	back, err := os.ReadFile(temp)
	if err == nil && !bytes.Equal(back, data) {
		err = errors.New("temporary checkpoint changed during verification")
	}
	if err == nil {
		_, err = parseCheckpoint(temp, back)
	}
	if err != nil {
		os.Remove(temp)
		return "", fmt.Errorf("temporary checkpoint verification failed: %v", err)
	}
	return temp, nil
}

// NewCheckpoint is what CreateCheckpoint stores.
type NewCheckpoint struct {
	ID, Reason, Label, Memo string
	CreatedAt               int64
	ParentIDs               []string
	TreeName                string
	Tree                    []CheckpointEntry
	Files                   []CheckpointFile
}

func nonNilEntries(entries []CheckpointEntry) []CheckpointEntry {
	out := make([]CheckpointEntry, len(entries))
	for i, entry := range entries {
		entry.Children = nonNilEntries(entry.Children)
		out[i] = entry
	}
	return out
}

// CreateCheckpoint is create_project_checkpoint. It returns the work's
// checkpoints after the write.
func CreateCheckpoint(root string, cp NewCheckpoint) ([]Checkpoint, []string, error) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, nil, errors.New("project root does not exist")
	}
	checkpointLock.Lock()
	defer checkpointLock.Unlock()
	s := storedCheckpoint{SchemaVersion: 1, Revision: 1, ID: cp.ID, CreatedAt: cp.CreatedAt, Reason: cp.Reason,
		Label: cp.Label, Memo: cp.Memo, ParentIDs: append([]string{}, cp.ParentIDs...),
		ProjectTree: storedTree{Path: ".", Name: cp.TreeName, Children: nonNilEntries(cp.Tree)},
		Files:       append([]CheckpointFile{}, cp.Files...), FileCount: len(cp.Files)}
	for _, file := range cp.Files {
		s.TotalTextLength += file.TextLength
		s.TotalVisibleTextLength += file.VisibleTextLength
	}
	if err := s.validate(); err != nil {
		return nil, nil, err
	}
	path, err := checkpointFile(root, s.ID)
	if err != nil {
		return nil, nil, err
	}
	if _, err := os.Stat(path); err == nil {
		return nil, nil, errors.New("checkpoint already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	if err := os.MkdirAll(CheckpointDir(root), 0o755); err != nil {
		return nil, nil, fmt.Errorf("failed to create checkpoint directory: %v", err)
	}
	data, err := marshalCheckpoint(s)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to serialize checkpoint: %v", err)
	}
	temp, err := writeVerified(path, data)
	if err != nil {
		return nil, nil, err
	}
	if err := os.Rename(temp, path); err != nil {
		os.Remove(temp)
		return nil, nil, fmt.Errorf("failed to promote checkpoint: %v", err)
	}
	if s.Reason == CheckpointShelter {
		if err := pruneShelters(root); err != nil {
			return nil, nil, err
		}
	}
	return listCheckpoints(root)
}

func checkExpected(s storedCheckpoint, data []byte, revision uint64, hash string) error {
	if s.Revision != revision {
		return fmt.Errorf("checkpoint revision conflict: expected %d, found %d", revision, s.Revision)
	}
	sum := sha256.Sum256(data)
	if hash != "" && hex.EncodeToString(sum[:]) != hash {
		return fmt.Errorf("checkpoint content conflict: revision %d has different content", revision)
	}
	return nil
}

// replaceFields rewrites the top-level values of a JSON object in place and
// keeps every other key, known or not, in its order.
func replaceFields(data []byte, values map[string]any) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("checkpoint is not an object")
	}
	var out bytes.Buffer
	out.WriteByte('{')
	first := true
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := token.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if value, ok := values[key]; ok {
			if raw, err = marshalCheckpoint(value); err != nil {
				return nil, err
			}
		}
		if !first {
			out.WriteByte(',')
		}
		first = false
		name, _ := marshalCheckpoint(key)
		out.Write(name)
		out.WriteByte(':')
		out.Write(raw)
	}
	out.WriteByte('}')
	var indented bytes.Buffer
	if err := json.Indent(&indented, out.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	return indented.Bytes(), nil
}

// UpdateCheckpointDetails is update_project_checkpoint_metadata.
func UpdateCheckpointDetails(root, id string, revision uint64, hash, label, memo string) ([]Checkpoint, []string, error) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, nil, errors.New("project root does not exist")
	}
	checkpointLock.Lock()
	defer checkpointLock.Unlock()
	path, err := checkpointFile(root, id)
	if err != nil {
		return nil, nil, err
	}
	s, data, err := readCheckpoint(path)
	if err != nil {
		return nil, nil, err
	}
	if err := checkExpected(s, data, revision, hash); err != nil {
		return nil, nil, err
	}
	next, err := replaceFields(data, map[string]any{"revision": s.Revision + 1, "label": label, "memo": memo})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to serialize checkpoint: %v", err)
	}
	temp, err := writeVerified(path, next)
	if err != nil {
		return nil, nil, err
	}
	backup := path + ".bak"
	if err := os.Remove(backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		os.Remove(temp)
		return nil, nil, fmt.Errorf("failed to replace checkpoint backup: %v", err)
	}
	if err := os.Rename(path, backup); err != nil {
		os.Remove(temp)
		return nil, nil, fmt.Errorf("failed to back up checkpoint: %v", err)
	}
	if err := os.Rename(temp, path); err != nil {
		rollback := os.Rename(backup, path)
		os.Remove(temp)
		if rollback != nil {
			return nil, nil, fmt.Errorf("failed to promote checkpoint: %v; checkpoint rollback failed: %v", err, rollback)
		}
		return nil, nil, fmt.Errorf("failed to promote checkpoint: %v", err)
	}
	return listCheckpoints(root)
}

// DeleteCheckpoint is delete_project_checkpoint.
func DeleteCheckpoint(root, id string, revision uint64, hash string) ([]Checkpoint, []string, error) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, nil, errors.New("project root does not exist")
	}
	checkpointLock.Lock()
	defer checkpointLock.Unlock()
	path, err := checkpointFile(root, id)
	if err != nil {
		return nil, nil, err
	}
	s, data, err := readCheckpoint(path)
	if err != nil {
		return nil, nil, err
	}
	if err := checkExpected(s, data, revision, hash); err != nil {
		return nil, nil, err
	}
	stamp := time.Now().UnixMilli()
	tombstone := fmt.Sprintf("%s.deleted-%d", path, stamp)
	backup := path + ".bak"
	backupTombstone := fmt.Sprintf("%s.bak.deleted-%d", path, stamp)
	hadBackup := false
	if _, err := os.Stat(backup); err == nil {
		if err := os.Rename(backup, backupTombstone); err != nil {
			return nil, nil, fmt.Errorf("failed to stage checkpoint backup deletion: %v", err)
		}
		hadBackup = true
	}
	if err := os.Rename(path, tombstone); err != nil {
		if hadBackup {
			os.Rename(backupTombstone, backup)
		}
		return nil, nil, fmt.Errorf("failed to stage checkpoint deletion: %v", err)
	}
	if err := os.Remove(tombstone); err != nil {
		rollback := os.Rename(tombstone, path)
		if hadBackup {
			os.Rename(backupTombstone, backup)
		}
		if rollback != nil {
			return nil, nil, fmt.Errorf("failed to delete checkpoint: %v; checkpoint deletion rollback failed: %v", err, rollback)
		}
		return nil, nil, fmt.Errorf("failed to delete checkpoint: %v", err)
	}
	var warnings []string
	if hadBackup {
		if err := os.Remove(backupTombstone); err != nil {
			warnings = append(warnings, "削除済みチェックポイントのバックアップを消去できませんでした: "+err.Error())
		}
	}
	list, more, err := listCheckpoints(root)
	return list, append(warnings, more...), err
}

// RelativeStoredPath is path relative to root with "/" separators.
func RelativeStoredPath(root, path string) (string, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	if err := ValidStoredPath(rel); err != nil {
		return "", errors.New("checkpoint path is outside project root")
	}
	return rel, nil
}

// StoredPathAbs is the absolute path of a stored relative path.
func StoredPathAbs(root, rel string) string {
	return filepath.Join(append([]string{root}, strings.Split(rel, "/")...)...)
}
