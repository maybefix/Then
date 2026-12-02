package plugin

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

func RandomToken() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

const maxPluginMainBytes = 2 * 1024 * 1024

func ValidatePluginID(value string) error {
	if len(value) == 0 || len(value) > 80 {
		return errors.New("plugin id must contain only lowercase ASCII letters, digits, dots, and hyphens")
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '.'
		if !ok {
			return errors.New("plugin id must contain only lowercase ASCII letters, digits, dots, and hyphens")
		}
	}
	return nil
}

func isValidIconPath(path string) bool {
	if strings.TrimSpace(path) == "" || len(path) > 1024 {
		return false
	}
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c >= 128 {
			return false
		}
		ok := (c >= 'A' && c <= 'Z') ||
			(c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') ||
			c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v' ||
			c == '.' || c == ',' || c == '+' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func ValidateIcon(icon *Icon) error {
	if icon == nil {
		return nil
	}
	if len(icon.Paths) == 0 || len(icon.Paths) > 8 {
		return errors.New("plugin icon must contain between 1 and 8 SVG paths")
	}
	for _, p := range icon.Paths {
		if !isValidIconPath(p) {
			return errors.New("plugin icon paths must be plain ASCII SVG path data up to 1024 bytes")
		}
	}
	return nil
}

// ParseViewIcon validates an optional view/screen icon object matching Then's pluginViewIcon.
func ParseViewIcon(raw any) (*Icon, error) {
	if raw == nil {
		return nil, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("view iconは1〜8本のSVG path dataで指定してください")
	}
	pathsAny, ok := m["paths"].([]any)
	if !ok || len(pathsAny) < 1 || len(pathsAny) > 8 {
		return nil, errors.New("view iconは1〜8本のSVG path dataで指定してください")
	}
	paths := make([]string, 0, len(pathsAny))
	for _, item := range pathsAny {
		s, ok := item.(string)
		if !ok || !isValidIconPath(s) {
			return nil, errors.New("view iconは1〜8本のSVG path dataで指定してください")
		}
		paths = append(paths, s)
	}
	return &Icon{Paths: paths}, nil
}

func isSafeRelativeMain(mainPath string) bool {
	if mainPath == "" {
		return false
	}
	if filepath.IsAbs(mainPath) || strings.HasPrefix(mainPath, "/") || strings.HasPrefix(mainPath, `\`) {
		return false
	}
	// Reject Windows drive prefixes even on non-Windows platforms.
	if len(mainPath) >= 2 && mainPath[1] == ':' {
		return false
	}
	norm := strings.ReplaceAll(mainPath, `\`, "/")
	for _, part := range strings.Split(norm, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

func ValidateManifest(m Manifest) error {
	if m.SchemaVersion != 1 {
		return errors.New("unsupported plugin manifest schemaVersion")
	}
	if err := ValidatePluginID(m.ID); err != nil {
		return err
	}
	if strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.Version) == "" {
		return errors.New("plugin name and version are required")
	}
	if !isSafeRelativeMain(m.Main) {
		return errors.New("plugin main must be a relative path inside the plugin directory")
	}
	for _, perm := range m.Permissions {
		if !slices.Contains(AllPermissions, perm) {
			return fmt.Errorf("unknown plugin permission: %s", perm)
		}
	}
	if err := ValidateIcon(m.Icon); err != nil {
		return err
	}
	return nil
}

func RequirePluginIcon(m Manifest) error {
	if m.Icon == nil || len(m.Icon.Paths) == 0 {
		return errors.New("plugin manifest icon is required")
	}
	return nil
}

func (m Manifest) HasPermission(p Permission) bool {
	if p == "" {
		return true
	}
	return slices.Contains(m.Permissions, p)
}

func PermissionForMethod(method string) Permission {
	switch {
	case method == "editor.getSelection":
		return PermDocumentSelection
	case method == "editor.moveCursor":
		return PermDocumentNavigate
	case strings.HasPrefix(method, "anchors."):
		return PermDocumentAnchors
	case strings.HasPrefix(method, "views."):
		return PermViews
	case strings.HasPrefix(method, "statusbar."):
		return PermStatusBar
	case strings.HasPrefix(method, "storage."):
		return PermStorage
	case strings.HasPrefix(method, "commands."):
		return PermCommands
	default:
		return ""
	}
}

// NormalizePathForCompare matches Then's storedStateModel.normalizePathForCompare.
func NormalizePathForCompare(p string) string {
	p = strings.ReplaceAll(p, "/", `\`)
	for strings.Contains(p, `\\`) {
		p = strings.ReplaceAll(p, `\\`, `\`)
	}
	for len(p) > 1 && strings.HasSuffix(p, `\`) {
		// Preserve drive root like "C:\".
		if len(p) == 3 && p[1] == ':' {
			break
		}
		p = strings.TrimSuffix(p, `\`)
	}
	return strings.ToLower(p)
}

// DocumentPath computes the project-relative slash path matching Then's pluginDocumentPath.
func DocumentPath(rootPath, absolutePath string) (string, bool) {
	if rootPath == "" || absolutePath == "" {
		return "", false
	}
	root := NormalizePathForCompare(rootPath)
	target := NormalizePathForCompare(absolutePath)
	prefix := root
	if !strings.HasSuffix(prefix, `\`) {
		prefix += `\`
	}
	if target == root || !strings.HasPrefix(target, prefix) {
		return "", false
	}
	slashAbs := collapseSlashes(strings.ReplaceAll(absolutePath, `\`, "/"))
	slashRoot := strings.TrimRight(collapseSlashes(strings.ReplaceAll(rootPath, `\`, "/")), "/")
	if len(slashAbs) <= len(slashRoot)+1 {
		return "", false
	}
	return slashAbs[len(slashRoot)+1:], true
}

func collapseSlashes(s string) string {
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	return s
}

func canonicalPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	return abs, nil
}

func pathWithinDir(dir, target string) bool {
	rel, err := filepath.Rel(dir, target)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

func LoadPluginFromDir(directory string) (LoadedPlugin, error) {
	manifestPath := filepath.Join(directory, "manifest.json")
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return LoadedPlugin{}, fmt.Errorf("failed to read %s: %w", manifestPath, err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return LoadedPlugin{}, fmt.Errorf("failed to parse %s: %w", manifestPath, err)
	}
	if manifest.Permissions == nil {
		manifest.Permissions = []Permission{}
	}
	if err := ValidateManifest(manifest); err != nil {
		return LoadedPlugin{}, err
	}

	dirCanon, err := canonicalPath(directory)
	if err != nil {
		return LoadedPlugin{}, fmt.Errorf("failed to resolve plugin directory: %w", err)
	}
	mainPath := filepath.Join(directory, filepath.FromSlash(strings.ReplaceAll(manifest.Main, `\`, "/")))
	mainCanon, err := canonicalPath(mainPath)
	if err != nil {
		return LoadedPlugin{}, fmt.Errorf("failed to resolve plugin main: %w", err)
	}
	info, err := os.Stat(mainCanon)
	if err != nil {
		return LoadedPlugin{}, fmt.Errorf("failed to inspect plugin main: %w", err)
	}
	if !pathWithinDir(dirCanon, mainCanon) || info.IsDir() {
		return LoadedPlugin{}, errors.New("plugin main must be a file inside the plugin directory")
	}
	if info.Size() > maxPluginMainBytes {
		return LoadedPlugin{}, errors.New("plugin main exceeds the 2 MiB v1 limit")
	}
	sourceBytes, err := os.ReadFile(mainCanon)
	if err != nil {
		return LoadedPlugin{}, fmt.Errorf("failed to read plugin main: %w", err)
	}
	return LoadedPlugin{
		Manifest: manifest,
		Source:   string(sourceBytes),
	}, nil
}

func ListInstalledPlugins(pluginsRoot string) (LoadedPluginsResult, error) {
	if err := os.MkdirAll(pluginsRoot, 0o755); err != nil {
		return LoadedPluginsResult{}, fmt.Errorf("failed to create plugin directory: %w", err)
	}
	entries, err := os.ReadDir(pluginsRoot)
	if err != nil {
		return LoadedPluginsResult{}, fmt.Errorf("failed to list installed plugins: %w", err)
	}
	res := LoadedPluginsResult{
		Plugins: []LoadedPlugin{},
		Errors:  []string{},
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dirPath := filepath.Join(pluginsRoot, entry.Name())
		loaded, err := LoadPluginFromDir(dirPath)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", dirPath, err))
			continue
		}
		if entry.Name() != loaded.Manifest.ID {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: directory name must match plugin id %s", dirPath, loaded.Manifest.ID))
			continue
		}
		res.Plugins = append(res.Plugins, loaded)
	}
	slices.SortFunc(res.Plugins, func(a, b LoadedPlugin) int {
		return strings.Compare(strings.ToLower(a.Manifest.Name), strings.ToLower(b.Manifest.Name))
	})
	return res, nil
}

func InspectPluginDir(sourceDir string) (InstallCandidate, error) {
	loaded, err := LoadPluginFromDir(sourceDir)
	if err != nil {
		return InstallCandidate{}, err
	}
	if err := RequirePluginIcon(loaded.Manifest); err != nil {
		return InstallCandidate{}, err
	}
	return InstallCandidate{
		SourcePath: sourceDir,
		Manifest:   loaded.Manifest,
	}, nil
}

func InstallPlugin(pluginsRoot, sourceDir string, expected Manifest) (LoadedPlugin, error) {
	loaded, err := LoadPluginFromDir(sourceDir)
	if err != nil {
		return LoadedPlugin{}, err
	}
	if err := RequirePluginIcon(loaded.Manifest); err != nil {
		return LoadedPlugin{}, err
	}
	if !reflect.DeepEqual(loaded.Manifest, expected) {
		return LoadedPlugin{}, errors.New("plugin manifest changed after approval; select it again")
	}
	if err := os.MkdirAll(pluginsRoot, 0o755); err != nil {
		return LoadedPlugin{}, fmt.Errorf("failed to create plugin directory: %w", err)
	}
	destination := filepath.Join(pluginsRoot, loaded.Manifest.ID)
	if _, err := os.Stat(destination); err == nil {
		return LoadedPlugin{}, fmt.Errorf("plugin %s is already installed", loaded.Manifest.ID)
	}
	if err := os.Mkdir(destination, 0o755); err != nil {
		return LoadedPlugin{}, fmt.Errorf("failed to create installed plugin directory: %w", err)
	}
	installErr := func() error {
		if err := copyFile(filepath.Join(sourceDir, "manifest.json"), filepath.Join(destination, "manifest.json")); err != nil {
			return fmt.Errorf("failed to install plugin manifest: %w", err)
		}
		mainRel := filepath.FromSlash(strings.ReplaceAll(loaded.Manifest.Main, `\`, "/"))
		mainDest := filepath.Join(destination, mainRel)
		if err := os.MkdirAll(filepath.Dir(mainDest), 0o755); err != nil {
			return fmt.Errorf("failed to create plugin main directory: %w", err)
		}
		if err := copyFile(filepath.Join(sourceDir, mainRel), mainDest); err != nil {
			return fmt.Errorf("failed to install plugin main: %w", err)
		}
		return nil
	}()
	if installErr != nil {
		_ = os.RemoveAll(destination)
		return LoadedPlugin{}, installErr
	}
	return LoadPluginFromDir(destination)
}

func UninstallPlugin(pluginsRoot, pluginID string) error {
	if err := ValidatePluginID(pluginID); err != nil {
		return err
	}
	if err := os.MkdirAll(pluginsRoot, 0o755); err != nil {
		return fmt.Errorf("failed to resolve installed plugin root: %w", err)
	}
	destination := filepath.Join(pluginsRoot, pluginID)
	info, err := os.Stat(destination)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("plugin %s is not installed", pluginID)
	}
	rootCanon, err := canonicalPath(pluginsRoot)
	if err != nil {
		return fmt.Errorf("failed to resolve installed plugin root: %w", err)
	}
	destCanon, err := canonicalPath(destination)
	if err != nil {
		return fmt.Errorf("failed to resolve installed plugin: %w", err)
	}
	if filepath.Dir(destCanon) != rootCanon {
		return errors.New("installed plugin removal must stay directly inside the plugin root")
	}
	installed, err := LoadPluginFromDir(destCanon)
	if err != nil {
		return err
	}
	if installed.Manifest.ID != pluginID {
		return errors.New("installed plugin directory does not match its manifest id")
	}
	if err := os.RemoveAll(destCanon); err != nil {
		return fmt.Errorf("failed to remove installed plugin: %w", err)
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
