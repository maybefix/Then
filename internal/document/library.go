package document

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func isLibraryRoot(path string) bool {
	return markerFile(path, ".then", "library.json")
}

func isProjectRoot(path string) bool {
	return !isLibraryRoot(path) && (markerFile(path, ".then", "project.json") ||
		markerFile(path, ".brew", "project.json"))
}

func markerFile(root, dir, name string) bool {
	info, err := os.Stat(filepath.Join(root, dir, name))
	return err == nil && info.Mode().IsRegular()
}

func libraryRootFor(path string) string {
	if isLibraryRoot(path) {
		return path
	}
	parent := filepath.Dir(path)
	if parent != path && isLibraryRoot(parent) && isProjectRoot(path) {
		return parent
	}
	return ""
}

// LibraryProjectPaths lists marked immediate children in the library's saved order.
func LibraryProjectPaths(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var config struct {
		SchemaVersion *uint32
		ID, Name      *string
		ProjectOrder  []string
	}
	data, err := os.ReadFile(filepath.Join(root, ".then", "library.json"))
	var order []string
	if err == nil && json.Unmarshal(data, &config) == nil && config.SchemaVersion != nil &&
		*config.SchemaVersion <= 1 && config.ID != nil && config.Name != nil {
		order = config.ProjectOrder
	}
	var paths []string
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") && isProjectRoot(path) {
			paths = append(paths, path)
		}
	}
	slices.SortStableFunc(paths, func(a, b string) int {
		left, right := filepath.Base(a), filepath.Base(b)
		leftRank, rightRank := slices.Index(order, left), slices.Index(order, right)
		if leftRank == -1 {
			leftRank = len(order)
		}
		if rightRank == -1 {
			rightRank = len(order)
		}
		if rank := cmp.Compare(leftRank, rightRank); rank != 0 {
			return rank
		}
		return strings.Compare(strings.ToLower(left), strings.ToLower(right))
	})
	return paths, nil
}
