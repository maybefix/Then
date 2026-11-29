package document

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type WorkInfo struct {
	Status    string `json:"status"`
	Summary   string `json:"summary"`
	UpdatedAt int64  `json:"updatedAt"`
}

func ReadWork(path string) (WorkInfo, map[string]string, error) {
	work := WorkInfo{Status: "planning"}
	config, err := readProjectDoc(path)
	if err != nil {
		return work, nil, err
	}
	if err := config.get("work", &work); err != nil {
		return work, nil, err
	}
	var entries map[string]struct{ Status string }
	if err := config.get("fileProgress", &entries); err != nil {
		return work, nil, err
	}
	progress := make(map[string]string, len(entries))
	for path, entry := range entries {
		progress[strings.ToLower(filepath.ToSlash(path))] = entry.Status
	}
	return work, progress, nil
}

func SaveWork(path, status, summary string, now time.Time) error {
	if !isProjectRoot(path) || libraryRootFor(path) == "" {
		return fmt.Errorf("ライブラリ内の作品ではありません: %s", path)
	}
	switch status {
	case "planning", "writing", "revising", "done", "paused":
	default:
		return fmt.Errorf("作品の状態が不正です: %s", status)
	}
	config, err := readProjectDoc(path)
	if err != nil {
		return err
	}
	config.set("work", WorkInfo{status, strings.TrimSpace(summary), now.UnixMilli()})
	return config.save()
}

func CreateLibraryProject(root, name string) (string, error) {
	if !isLibraryRoot(root) {
		return "", fmt.Errorf("ライブラリではありません: %s", root)
	}
	name, err := checkEntryName(name, "作品名")
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, name)
	if err := os.Mkdir(path, 0o755); err != nil {
		return "", err
	}
	meta := filepath.Join(path, ".then")
	err = os.Mkdir(meta, 0o755)
	if err == nil {
		err = os.WriteFile(projectConfigFile(path), []byte(`{"schemaVersion":1}`), 0o644)
	}
	if err != nil {
		_ = os.Remove(projectConfigFile(path))
		_ = os.Remove(meta)
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
