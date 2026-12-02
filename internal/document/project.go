package document

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Project struct {
	Path, Name    string
	LibraryRoot   string
	Entries       []ProjectEntry
	Materials     *ProjectEntry
	References    map[string][]ProjectEntry // image/PDF rows by parent folder, outside the manuscript index
	materialIndex int
}

type ProjectEntry struct {
	Path, Name string
	Folder     bool
	Children   []ProjectEntry
}

func (e ProjectEntry) Title() string {
	// Then hides the extension only for plain text.
	if !e.Folder && len(e.Name) > 4 && strings.EqualFold(e.Name[len(e.Name)-4:], ".txt") {
		return e.Name[:len(e.Name)-4]
	}
	return e.Name
}

// TextFiles returns the files in the project's saved tree order, including materials.
func (p *Project) TextFiles() []ProjectEntry {
	var files []ProjectEntry
	var walk func([]ProjectEntry)
	walk = func(entries []ProjectEntry) {
		for _, entry := range entries {
			if entry.Folder {
				walk(entry.Children)
			} else {
				files = append(files, entry)
			}
		}
	}
	if p.Materials == nil {
		walk(p.Entries)
	} else {
		walk(p.Entries[:p.materialIndex])
		walk(p.Materials.Children)
		walk(p.Entries[p.materialIndex:])
	}
	return files
}

type projectConfig struct {
	SchemaVersion   uint32
	Order           map[string][]string
	MaterialsFolder string
	IdeaMigration   json.RawMessage
}

// ReadProject reads the portable directory order and lists manuscripts without
// opening them or migrating the project's metadata.
func ReadProject(path string) (*Project, error) {
	root, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	config, err := readProjectConfig(root)
	if err != nil {
		return nil, err
	}
	library := libraryRootFor(root)
	referenceFolder := config.MaterialsFolder
	if library == root {
		var migration struct{ ReferencesFolder string }
		_ = json.Unmarshal(config.IdeaMigration, &migration)
		referenceFolder = migration.ReferencesFolder
		if referenceFolder == "" {
			referenceFolder = "資料"
		}
	}
	if referenceFolder == "." || referenceFolder == ".." || strings.ContainsAny(referenceFolder, `/\`) {
		referenceFolder = ""
	}
	references := make(map[string][]ProjectEntry)
	entries, err := listProjectEntries(root, ".", config.Order, library == root, referenceFolder, references)
	if err != nil {
		return nil, err
	}
	project := &Project{Path: root, Name: filepath.Base(root), LibraryRoot: library, Entries: entries, References: references}
	for i, entry := range entries {
		if library != root && entry.Folder && strings.EqualFold(entry.Name, config.MaterialsFolder) {
			project.Materials = &entry
			project.materialIndex = i
			project.Entries = slices.Delete(entries, i, i+1)
			break
		}
	}
	return project, nil
}

func readProjectConfig(root string) (projectConfig, error) {
	path := filepath.Join(root, ".then", "project.json")
	config, parseErr, readErr := loadProjectConfig(path)
	switch {
	case readErr != nil && !errors.Is(readErr, os.ErrNotExist):
		return config, readErr
	case readErr == nil && parseErr == nil:
		return config, nil
	}
	backup, backupParseErr, backupReadErr := loadProjectConfig(path + ".bak")
	switch {
	case backupReadErr == nil:
		return backup, backupParseErr
	case !errors.Is(backupReadErr, os.ErrNotExist):
		return backup, backupReadErr
	case parseErr != nil:
		return config, parseErr
	}
	legacy, parseErr, readErr := loadProjectConfig(filepath.Join(root, ".brew", "project.json"))
	if errors.Is(readErr, os.ErrNotExist) {
		return projectConfig{}, nil
	}
	return legacy, errors.Join(parseErr, readErr)
}

func loadProjectConfig(path string) (config projectConfig, parseErr, readErr error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return config, nil, err
	}
	// A missing schemaVersion is supported by the Tauri project format.
	config.SchemaVersion = 1
	if err := json.Unmarshal(data, &config); err != nil {
		return config, fmt.Errorf("%s: %w", path, err), nil
	}
	if config.SchemaVersion != 1 {
		return config, nil, fmt.Errorf("%s: 未対応の作品設定のバージョン %d", path, config.SchemaVersion)
	}
	return config, nil, nil
}

func listProjectEntries(folder, key string, order map[string][]string, libraryBoundary bool, referenceFolder string, references map[string][]ProjectEntry) ([]ProjectEntry, error) {
	files, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	entries := make([]ProjectEntry, 0, len(files))
	for _, file := range files {
		name := file.Name()
		if name == ".then" || name == ".brew" {
			continue
		}
		entry := ProjectEntry{Path: filepath.Join(folder, name), Name: name, Folder: file.IsDir()}
		if entry.Folder {
			if libraryBoundary && isProjectRoot(entry.Path) {
				continue
			}
			childKey := name
			if key != "." {
				childKey = key + "/" + name
			}
			childReferences := referenceFolder
			if key == "." {
				childReferences = ""
				if strings.EqualFold(name, referenceFolder) {
					childReferences = name
				}
			}
			entry.Children, err = listProjectEntries(entry.Path, childKey, order, libraryBoundary, childReferences, references)
			if err != nil {
				return nil, err
			}
		} else {
			ext := strings.ToLower(filepath.Ext(name))
			if len(ext) == len(name) || !file.Type().IsRegular() {
				continue
			}
			switch ext {
			case ".md", ".txt":
			case ".png", ".jpg", ".jpeg", ".webp", ".pdf":
				if key != "." && referenceFolder != "" {
					references[folder] = append(references[folder], entry)
				}
				continue
			default:
				continue
			}
		}
		entries = append(entries, entry)
	}
	slices.SortStableFunc(references[folder], func(a, b ProjectEntry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	rank := make(map[string]int, len(order[key]))
	for i, name := range order[key] {
		rank[name] = i + 1
	}
	slices.SortStableFunc(entries, func(a, b ProjectEntry) int {
		if aRank, bRank := rank[a.Name], rank[b.Name]; aRank != bRank {
			// Entries omitted from the saved order follow the explicitly ordered ones.
			switch {
			case aRank == 0:
				return 1
			case bRank == 0:
				return -1
			default:
				return cmp.Compare(aRank, bRank)
			}
		}
		if a.Folder != b.Folder {
			if a.Folder {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return entries, nil
}

// TreeEntries is the work's top level in tree order, with the materials
// folder where it sits.
func (p *Project) TreeEntries() []ProjectEntry {
	if p.Materials == nil {
		return p.Entries
	}
	return slices.Insert(slices.Clone(p.Entries), p.materialIndex, *p.Materials)
}

// FileRole reports whether path is a "note" (inside the materials folder), a
// "manuscript" (outside materials), or "" (not a text file in the project).
func (p *Project) FileRole(path string) string {
	if p == nil || path == "" {
		return ""
	}
	if p.IsNote(path) {
		return "note"
	}
	if projectContainsFile(p.Entries, path) {
		return "manuscript"
	}
	return ""
}

// IsNote reports whether the project lists path as a text file under materials.
func (p *Project) IsNote(path string) bool {
	return p != nil && p.Materials != nil && path != "" && projectContainsFile(p.Materials.Children, path)
}

func projectContainsFile(entries []ProjectEntry, path string) bool {
	for _, entry := range entries {
		if entry.Folder {
			if projectContainsFile(entry.Children, path) {
				return true
			}
		} else if sameFilePath(entry.Path, path) {
			return true
		}
	}
	return false
}

func sameFilePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}
