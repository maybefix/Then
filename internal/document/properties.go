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
	"time"
)

var propertyTypeNames = []string{"text", "list", "number", "checkbox", "date", "datetime"}

const maxPropertyNameBytes = 200

// libraryOfScope is Tauri's library_of_scope: the library a root or one of
// its works belongs to.
func libraryOfScope(scope string) string {
	if scope == "" {
		return ""
	}
	return libraryRootFor(scope)
}

// LibraryPropertyTypes is library_property_types: the property types saved
// in the library.json of the library scope belongs to (FM-21). Empty outside
// a library; unknown type names are left out.
func LibraryPropertyTypes(scope string) (map[string]string, error) {
	types := map[string]string{}
	library := libraryOfScope(scope)
	if library == "" {
		return types, nil
	}
	config, err := readLibraryConfig(library)
	if err != nil {
		return types, err
	}
	for name, t := range config.PropertyTypes {
		if slices.Contains(propertyTypeNames, t) {
			types[name] = t
		}
	}
	return types, nil
}

// SaveLibraryPropertyType is set_library_property_type: it remembers the type
// of a property name for every work of the library, keeping library.json's
// other fields.
func SaveLibraryPropertyType(scope, name, propertyType string) (map[string]string, error) {
	if !slices.Contains(propertyTypeNames, propertyType) {
		return nil, fmt.Errorf("unknown property type: %s", propertyType)
	}
	if strings.TrimSpace(name) == "" || len(name) > maxPropertyNameBytes {
		return nil, errors.New("invalid property name")
	}
	library := libraryOfScope(scope)
	if library == "" {
		return nil, errors.New("ライブラリまたはライブラリ内の作品ではありません")
	}
	config, err := readLibraryConfig(library)
	if err != nil {
		return nil, err
	}
	if config.PropertyTypes[name] != propertyType {
		if config.PropertyTypes == nil {
			config.PropertyTypes = map[string]string{}
		}
		config.PropertyTypes[name] = propertyType
		data, err := config.encode()
		if err == nil {
			err = writeFileReplacing(filepath.Join(library, ".then", "library.json"), data)
		}
		if err != nil {
			return nil, err
		}
	}
	return LibraryPropertyTypes(library)
}

// Template is a text template (list_text_templates): the work's
// .then/templates and the profile's templates folder.
type Template struct {
	ID, Name, Scope, Extension, Path string
}

func collectTemplates(dir, scope string) []Template {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Template
	for _, entry := range entries {
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if entry.IsDir() || ext != ".txt" && ext != ".md" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, Template{
			ID:        scope + ":" + entry.Name(),
			Name:      strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())),
			Scope:     scope,
			Extension: strings.TrimPrefix(ext, "."),
			Path:      path,
		})
	}
	return out
}

// ListTemplates lists the templates of root (when it is not empty) and of
// the profile folder, the work's first, each by name.
func ListTemplates(root, profileDir string) []Template {
	var templates []Template
	if root != "" {
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			templates = collectTemplates(filepath.Join(root, ".then", "templates"), "workspace")
		}
	}
	if profileDir != "" {
		templates = append(templates, collectTemplates(filepath.Join(profileDir, "templates"), "profile")...)
	}
	slices.SortStableFunc(templates, func(a, b Template) int {
		if a.Scope != b.Scope {
			if a.Scope == "workspace" {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return templates
}

// ProgressState is ProjectFileProgressState: the work's progress marks, by
// lower-cased relative path, and the version of project.json they came from.
type ProgressState struct {
	Progress map[string]string
	Revision uint64
	Hash     string
}

func (d *projectDoc) progressState() (ProgressState, error) {
	state := ProgressState{Progress: map[string]string{}}
	var entries map[string]struct{ Status string }
	if err := d.get("fileProgress", &entries); err != nil {
		return state, err
	}
	for path, entry := range entries {
		state.Progress[strings.ToLower(filepath.ToSlash(path))] = entry.Status
	}
	_ = d.get("revision", &state.Revision)
	sum := sha256.Sum256(d.data)
	state.Hash = hex.EncodeToString(sum[:])
	return state, nil
}

// LoadFileProgress is load_project_file_progress, without the migration of
// the old app-state paths.
func LoadFileProgress(root string) (ProgressState, error) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return ProgressState{}, errors.New("project root does not exist")
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return ProgressState{}, err
	}
	return doc.progressState()
}

// SetFileProgress is set_project_file_progress_guarded: the progress of the
// manuscript at path, saved in the work's project.json ("todo" removes the
// mark). A known version guards against a sync that went backwards; rebased
// tells that the file had moved on since it was read, and the mark was put
// on the newer version.
func SetFileProgress(root, path, status string, known *ProgressState, now time.Time) (state ProgressState, rebased bool, err error) {
	switch status {
	case "todo", "writing", "revising", "done", "archived":
	default:
		return ProgressState{}, false, fmt.Errorf("unsupported file progress status: %s", status)
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ProgressState{}, false, errors.New("file progress target does not exist")
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ProgressState{}, false, errors.New("file progress target is outside project root")
	}
	rel = filepath.ToSlash(rel)
	doc, err := readProjectDoc(root)
	if err != nil {
		return ProgressState{}, false, err
	}
	current, err := doc.progressState()
	if err != nil {
		return ProgressState{}, false, err
	}
	if known != nil {
		if current.Revision < known.Revision {
			return ProgressState{}, false, fmt.Errorf("project state rollback conflict: expected revision %d, found %d", known.Revision, current.Revision)
		}
		if current.Revision == known.Revision && known.Hash != "" && current.Hash != known.Hash {
			return ProgressState{}, false, fmt.Errorf("project state branch conflict: revision %d has different content", known.Revision)
		}
		rebased = current.Revision > known.Revision
	}
	entries := map[string]json.RawMessage{}
	if err := doc.get("fileProgress", &entries); err != nil {
		return ProgressState{}, false, err
	}
	if entries == nil {
		entries = map[string]json.RawMessage{}
	}
	key := rel
	for existing := range entries {
		if strings.EqualFold(existing, rel) {
			key = existing
		}
	}
	var old struct{ Status string }
	if raw, ok := entries[key]; ok {
		_ = json.Unmarshal(raw, &old)
	} else {
		old.Status = "todo"
	}
	if old.Status == status {
		return current, rebased, nil
	}
	if status == "todo" {
		delete(entries, key)
	} else {
		entries[key], _ = json.Marshal(struct {
			Status    string `json:"status"`
			UpdatedAt int64  `json:"updatedAt"`
		}{status, now.UnixMilli()})
	}
	doc.set("fileProgress", entries)
	if err := doc.save(); err != nil {
		return ProgressState{}, false, err
	}
	state, err = doc.progressState()
	return state, rebased, err
}
