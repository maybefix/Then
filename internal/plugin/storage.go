package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func validateProjectRoot(rootPath string) (string, error) {
	if rootPath == "" {
		return "", errors.New("project root does not exist")
	}
	info, err := os.Stat(rootPath)
	if err != nil || !info.IsDir() {
		return "", errors.New("project root does not exist")
	}
	return canonicalPath(rootPath)
}

func ProjectDataPath(rootPath, pluginID string) (string, error) {
	if err := ValidatePluginID(pluginID); err != nil {
		return "", err
	}
	root, err := validateProjectRoot(rootPath)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".then", "plugin-data", pluginID, "storage.json"), nil
}

func LoadProjectData(rootPath, pluginID string) (map[string]any, error) {
	p, err := ProjectDataPath(rootPath, pluginID)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("failed to read plugin project data: %w", err)
	}
	data := map[string]any{}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("failed to parse plugin project data: %w", err)
	}
	if data == nil {
		data = map[string]any{}
	}
	return data, nil
}

func SaveProjectData(rootPath, pluginID string, data map[string]any) error {
	p, err := ProjectDataPath(rootPath, pluginID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("failed to create plugin project data directory: %w", err)
	}
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize plugin project data: %w", err)
	}
	if err := writeFileAtomic(p, raw); err != nil {
		return fmt.Errorf("failed to save plugin project data: %w", err)
	}
	return nil
}

func AnchorsPath(rootPath string) (string, error) {
	root, err := validateProjectRoot(rootPath)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, ".then", "anchors.json"), nil
}

var ErrUnsupportedAnchorStore = errors.New("対応していない形式です")

func LoadAnchors(rootPath string) (*AnchorStore, error) {
	p, err := AnchorsPath(rootPath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read plugin anchors: %w", err)
	}
	var probe struct {
		Version int             `json:"version"`
		Anchors json.RawMessage `json:"anchors"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("failed to parse plugin anchors: %w", err)
	}
	if probe.Version != 1 || len(probe.Anchors) == 0 || probe.Anchors[0] != '[' {
		return nil, ErrUnsupportedAnchorStore
	}
	var anchors []Anchor
	if err := json.Unmarshal(probe.Anchors, &anchors); err != nil {
		return nil, ErrUnsupportedAnchorStore
	}
	return &AnchorStore{Version: 1, Anchors: anchors}, nil
}

func SaveAnchors(rootPath string, store AnchorStore) error {
	p, err := AnchorsPath(rootPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("failed to create anchor directory: %w", err)
	}
	if store.Version == 0 {
		store.Version = 1
	}
	if store.Anchors == nil {
		store.Anchors = []Anchor{}
	}
	raw, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to serialize plugin anchors: %w", err)
	}
	if err := writeFileAtomic(p, raw); err != nil {
		return fmt.Errorf("failed to save plugin anchors: %w", err)
	}
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".then-plugin-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
