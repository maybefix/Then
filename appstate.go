package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"thennative/internal/document"
	"thennative/internal/export"
	"thennative/internal/proofread"
)

// appState is the device-local startup state. It uses the field names and
// shapes of Then 6b8766b's app-state.json, but the Go version keeps its own
// file so the two applications never write each other's settings. Keys this
// version does not use, inside the file and inside settings, are written back
// unchanged.
type appState struct {
	// settings.skipStartupPortal. Older Go files kept it at the top level.
	SkipStartupPortal bool
	// settings.writingMode: "vertical-rl" or "horizontal-tb".
	WritingMode       string
	LastWorkspacePath string
	LastFilePath      string
	RecentWorkspaces  []workspaceRecord
	// documentTabsByWorkspace, keyed by workspaceTabsKey.
	DocumentTabs map[string]workspaceTabs
	// cursorPositions, keyed by the manuscript path.
	CursorPositions map[string]cursorPosition
	// collapsedFolderPathsByWorkspace and collapsedOutlinePathsByWorkspace,
	// keyed by the work's path as opened.
	CollapsedFolders  map[string][]string
	CollapsedOutlines map[string][]string
	// floatingPanels holds what Tauri keeps in the WebView's localStorage
	// under then:floating-panels:v1, in the same shape.
	Panels *panelLayout
	// referencePanelsByWorkspace, keyed by workspaceTabsKey.
	ReferencePanels map[string][]persistedReferencePanel
	// proofreadTerms holds global proofreading dictionary terms.
	ProofreadTerms []proofread.Term
	// Export settings persisted in app-state.json (Tauri uses localStorage).
	ExportLastLayout        *export.LayoutProfile     `json:"-"`
	ExportPresets           []export.SavedPreset      `json:"-"`
	ExportLastFrontMatter   *export.FrontMatterLayout `json:"-"`
	ExportSubmissionOptions *export.SubmissionOptions `json:"-"`
	// Disabled Go-native plugin IDs (enabled by default).
	DisabledPlugins []string `json:"-"`

	extra    map[string]json.RawMessage
	settings map[string]json.RawMessage
}

// workspaceTabs is Then's WorkspaceDocumentTabs.
type workspaceTabs struct {
	Tabs        []persistedTab `json:"tabs"`
	ActiveIndex int            `json:"activeIndex"`
	UpdatedAt   int64          `json:"updatedAt"`
}

// persistedTab is Then's PersistedDocumentTab. activeOutlineLine is kept as
// read; the Go version does not track it.
type persistedTab struct {
	Path              string          `json:"path"`
	Name              string          `json:"name"`
	FileID            *string         `json:"fileId"`
	ContentHash       *string         `json:"contentHash"`
	ActiveOutlineLine json.RawMessage `json:"activeOutlineLine"`
	ViewportState     *viewportState  `json:"viewportState"`
}

// viewportState is Then's TextEditorViewportState (UTF-16 units).
type viewportState struct {
	TextLength   int     `json:"textLength"`
	WritingMode  string  `json:"writingMode"`
	AnchorOffset int     `json:"anchorOffset"`
	AnchorRatio  float64 `json:"anchorRatio"`
}

// cursorPosition is Then's CursorPosition: a UTF-16 offset, used again only
// when the text still has the saved length.
type cursorPosition struct {
	Offset int `json:"offset"`
	Length int `json:"length"`
}

// panelLayout is the value of Then's then:floating-panels:v1.
type panelLayout struct {
	Entries map[string]panelRecord `json:"entries"`
	Order   []string               `json:"order"`
	Restore []string               `json:"restore"`
	Outline string                 `json:"outline"`
	Dock    *panelDockLayout       `json:"dock,omitempty"`
}

type panelDockLayout struct {
	LeftWidth  float64 `json:"leftWidth,omitempty"`
	LeftRatio  float64 `json:"leftRatio,omitempty"`
	RightWidth float64 `json:"rightWidth,omitempty"`
	RightRatio float64 `json:"rightRatio,omitempty"`
}

type panelRecord struct {
	Status string      `json:"status"`
	Frame  *panelFrame `json:"frame,omitempty"`
	Snap   string      `json:"snap,omitempty"`
}

type panelFrame struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// persistedReferencePanel stores an open or minimized reference panel
// (image, PDF, note, or manuscript) per workspace so it reappears when
// returning to that library or work.
type persistedReferencePanel struct {
	Path    string      `json:"path"`
	Text    bool        `json:"text,omitempty"`
	Status  string      `json:"status"`
	Frame   *panelFrame `json:"frame,omitempty"`
	Snap    string      `json:"snap,omitempty"`
	Restore bool        `json:"restore,omitempty"`
	Page    int         `json:"page,omitempty"`
	Zoom    float64     `json:"zoom,omitempty"`
}

const (
	writingVertical   = "vertical-rl"
	writingHorizontal = "horizontal-tb"
)

// stateField decodes one known key. A key that does not decode stays in the
// extra keys and is written back as it was.
func stateField[T any](raw map[string]json.RawMessage, key string, value *T) {
	data, ok := raw[key]
	if !ok {
		return
	}
	var decoded T
	if string(data) == "null" || json.Unmarshal(data, &decoded) == nil {
		*value = decoded
		delete(raw, key)
	}
}

func (s *appState) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		raw = map[string]json.RawMessage{}
	}
	*s = appState{}
	var settings map[string]json.RawMessage
	stateField(raw, "settings", &settings)
	if settings == nil {
		settings = map[string]json.RawMessage{}
	}
	// The Go version wrote skipStartupPortal at the top level before it
	// followed Tauri's settings object.
	if _, ok := settings["skipStartupPortal"]; !ok {
		if legacy, ok := raw["skipStartupPortal"]; ok {
			settings["skipStartupPortal"] = legacy
		}
	}
	delete(raw, "skipStartupPortal")
	stateField(settings, "skipStartupPortal", &s.SkipStartupPortal)
	var mode string
	stateField(settings, "writingMode", &mode)
	if mode == writingVertical || mode == writingHorizontal {
		s.WritingMode = mode
	} else if mode != "" {
		settings["writingMode"], _ = json.Marshal(mode)
	}
	stateField(raw, "lastWorkspacePath", &s.LastWorkspacePath)
	stateField(raw, "lastFilePath", &s.LastFilePath)
	stateField(raw, "recentWorkspaces", &s.RecentWorkspaces)
	stateField(raw, "documentTabsByWorkspace", &s.DocumentTabs)
	stateField(raw, "cursorPositions", &s.CursorPositions)
	stateField(raw, "collapsedFolderPathsByWorkspace", &s.CollapsedFolders)
	stateField(raw, "collapsedOutlinePathsByWorkspace", &s.CollapsedOutlines)
	stateField(raw, "floatingPanels", &s.Panels)
	stateField(raw, "referencePanelsByWorkspace", &s.ReferencePanels)
	var rawTerms []proofread.Term
	stateField(raw, "proofreadTerms", &rawTerms)
	if len(rawTerms) > 0 {
		s.ProofreadTerms = proofread.NormalizeTerms(rawTerms, proofread.TermScopeGlobal)
	}
	stateField(raw, "exportLastLayout", &s.ExportLastLayout)
	stateField(raw, "exportPresets", &s.ExportPresets)
	stateField(raw, "exportLastFrontMatter", &s.ExportLastFrontMatter)
	stateField(raw, "exportSubmissionOptions", &s.ExportSubmissionOptions)
	stateField(raw, "disabledPlugins", &s.DisabledPlugins)
	normalized := make(map[string]workspaceTabs, len(s.DocumentTabs))
	for key, session := range s.DocumentTabs {
		session.Tabs = slices.DeleteFunc(session.Tabs, func(tab persistedTab) bool { return tab.Path == "" })
		session.ActiveIndex = max(0, session.ActiveIndex)
		normalized[workspaceTabsKey(key)] = session
	}
	if len(normalized) > 0 {
		s.DocumentTabs = normalized
	}
	if len(s.ReferencePanels) > 0 {
		normalizedRefs := make(map[string][]persistedReferencePanel, len(s.ReferencePanels))
		for key, refs := range s.ReferencePanels {
			refs = slices.DeleteFunc(refs, func(ref persistedReferencePanel) bool { return ref.Path == "" })
			if len(refs) > 0 {
				normalizedRefs[workspaceTabsKey(key)] = refs
			}
		}
		if len(normalizedRefs) > 0 {
			s.ReferencePanels = normalizedRefs
		} else {
			s.ReferencePanels = nil
		}
	}
	s.extra, s.settings = raw, settings
	return nil
}

func (s appState) MarshalJSON() ([]byte, error) {
	out := make(map[string]any, len(s.extra)+10)
	for key, value := range s.extra {
		out[key] = value
	}
	settings := make(map[string]any, len(s.settings)+2)
	for key, value := range s.settings {
		settings[key] = value
	}
	settings["skipStartupPortal"] = s.SkipStartupPortal
	if s.WritingMode != "" {
		settings["writingMode"] = s.WritingMode
	}
	out["settings"] = settings
	set := func(key string, value any, present bool) {
		if present {
			out[key] = value
		}
	}
	set("lastWorkspacePath", s.LastWorkspacePath, s.LastWorkspacePath != "")
	set("lastFilePath", s.LastFilePath, s.LastFilePath != "")
	out["recentWorkspaces"] = s.RecentWorkspaces
	set("documentTabsByWorkspace", s.DocumentTabs, len(s.DocumentTabs) > 0)
	set("cursorPositions", s.CursorPositions, len(s.CursorPositions) > 0)
	set("collapsedFolderPathsByWorkspace", s.CollapsedFolders, len(s.CollapsedFolders) > 0)
	set("collapsedOutlinePathsByWorkspace", s.CollapsedOutlines, len(s.CollapsedOutlines) > 0)
	set("floatingPanels", s.Panels, s.Panels != nil)
	set("referencePanelsByWorkspace", s.ReferencePanels, len(s.ReferencePanels) > 0)
	set("proofreadTerms", s.ProofreadTerms, len(s.ProofreadTerms) > 0)
	set("exportLastLayout", s.ExportLastLayout, s.ExportLastLayout != nil)
	set("exportPresets", s.ExportPresets, len(s.ExportPresets) > 0)
	set("disabledPlugins", s.DisabledPlugins, len(s.DisabledPlugins) > 0)
	set("exportLastFrontMatter", s.ExportLastFrontMatter, s.ExportLastFrontMatter != nil)
	set("exportSubmissionOptions", s.ExportSubmissionOptions, s.ExportSubmissionOptions != nil)
	return json.Marshal(out)
}

// settingBool reads a boolean in Tauri's settings object.
func (s *appState) settingBool(key string, fallback bool) bool {
	var value bool
	if raw, ok := s.settings[key]; ok && json.Unmarshal(raw, &value) == nil {
		return value
	}
	return fallback
}

func (s *appState) setSettingBool(key string, value bool) {
	if s.settings == nil {
		s.settings = map[string]json.RawMessage{}
	}
	s.settings[key], _ = json.Marshal(value)
}

// workspaceTabsKey is Then's workspaceDocumentTabsKey.
func workspaceTabsKey(path string) string {
	var b strings.Builder
	slash := false
	for _, r := range path {
		if r == '/' || r == '\\' {
			if !slash {
				b.WriteByte('\\')
			}
			slash = true
			continue
		}
		slash = false
		b.WriteRune(r)
	}
	return strings.ToLower(strings.TrimRight(b.String(), `\`))
}

type workspaceRecord struct {
	Path         string         `json:"path"`
	Name         string         `json:"name"`
	LastOpenedAt int64          `json:"lastOpenedAt"`
	Library      *recordLibrary `json:"library,omitempty"`
}

type recordLibrary struct {
	Name string `json:"name"`
	Role string `json:"role"` // "root" or "project"
}

const maxRecentWorkspaces = 12

// defaultStatePath is %AppData%\ThenNative\app-state.json. THEN_NATIVE_STATE_DIR
// points it elsewhere for QA.
func defaultStatePath() string {
	if dir := os.Getenv("THEN_NATIVE_STATE_DIR"); dir != "" {
		return filepath.Join(dir, "app-state.json")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ThenNative", "app-state.json")
}

func loadAppState(path string) (appState, error) {
	var state appState
	if path == "" {
		return state, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return state, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &state)
	}
	return state, err
}

func samePath(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// saveState writes the startup state. A failure is shown but never blocks
// writing.
func (a *application) saveState() {
	if a.statePath == "" {
		return
	}
	data, err := json.MarshalIndent(a.state, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(a.statePath), 0o755)
	}
	if err == nil {
		err = writeReplacing(a.statePath, data)
	}
	if err != nil {
		a.status = "起動時の状態を保存できませんでした • " + err.Error()
	}
}

func writeReplacing(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".app-state.*.tmp")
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

func recordFor(project *document.Project, now time.Time) workspaceRecord {
	record := workspaceRecord{Path: project.Path, Name: project.Name, LastOpenedAt: now.UnixMilli()}
	if root := project.LibraryRoot; root != "" {
		record.Library = &recordLibrary{Name: document.LibraryName(root), Role: "project"}
		if samePath(root, project.Path) {
			record.Library.Role = "root"
			record.Name = record.Library.Name
		}
	}
	return record
}

// rememberWorkspace puts an opened work or library first in the history.
func (a *application) rememberWorkspace(project *document.Project) {
	record := recordFor(project, a.now())
	a.state.RecentWorkspaces = slices.DeleteFunc(a.state.RecentWorkspaces, func(r workspaceRecord) bool { return samePath(r.Path, record.Path) })
	a.state.RecentWorkspaces = slices.Insert(a.state.RecentWorkspaces, 0, record)
	if len(a.state.RecentWorkspaces) > maxRecentWorkspaces {
		a.state.RecentWorkspaces = a.state.RecentWorkspaces[:maxRecentWorkspaces]
	}
	if !samePath(a.state.LastWorkspacePath, project.Path) {
		a.state.LastFilePath = ""
	}
	a.state.LastWorkspacePath = project.Path
	a.saveState()
}

// rememberFile keeps the last manuscript of the open work.
func (a *application) rememberFile(path string) {
	if a.project == nil || path == "" || samePath(a.state.LastFilePath, path) {
		return
	}
	if rel, err := filepath.Rel(a.project.Path, path); err != nil || strings.HasPrefix(rel, "..") {
		return
	}
	a.state.LastFilePath = path
	a.saveState()
}

// rememberImport points the source's history entry and "last opened" at the
// imported copy, as Tauri's recordImportedProject does.
func (a *application) rememberImport(source string, report document.ImportReport, libraryName string) {
	for i, r := range a.state.RecentWorkspaces {
		if samePath(r.Path, source) {
			a.state.RecentWorkspaces[i] = workspaceRecord{Path: report.ProjectPath, Name: report.Name,
				LastOpenedAt: r.LastOpenedAt, Library: &recordLibrary{Name: libraryName, Role: "project"}}
		}
	}
	if samePath(a.state.LastWorkspacePath, source) {
		a.state.LastWorkspacePath = report.ProjectPath
		if rel, err := filepath.Rel(source, a.state.LastFilePath); err == nil && !strings.HasPrefix(rel, "..") {
			a.state.LastFilePath = filepath.Join(report.ProjectPath, rel)
		}
	}
	if len(a.state.ReferencePanels) > 0 {
		oldKey := workspaceTabsKey(source)
		if refs, ok := a.state.ReferencePanels[oldKey]; ok {
			updated := make([]persistedReferencePanel, 0, len(refs))
			for _, ref := range refs {
				if next, ok := retargetPath(ref.Path, source, report.ProjectPath); ok {
					ref.Path = next
				}
				updated = append(updated, ref)
			}
			delete(a.state.ReferencePanels, oldKey)
			a.state.ReferencePanels[workspaceTabsKey(report.ProjectPath)] = updated
		}
	}
	a.saveState()
}

// knownLibraries lists library roots from the history, newest first.
func (a *application) knownLibraries() []workspaceRecord {
	var libraries []workspaceRecord
	for _, r := range a.sortedRecent() {
		if r.Library != nil && r.Library.Role == "root" {
			libraries = append(libraries, r)
		}
	}
	return libraries
}

func (a *application) hasKnownLibrary() bool {
	return slices.ContainsFunc(a.state.RecentWorkspaces, func(r workspaceRecord) bool { return r.Library != nil })
}

func (a *application) sortedRecent() []workspaceRecord {
	recent := slices.Clone(a.state.RecentWorkspaces)
	slices.SortStableFunc(recent, func(x, y workspaceRecord) int {
		switch {
		case x.LastOpenedAt > y.LastOpenedAt:
			return -1
		case x.LastOpenedAt < y.LastOpenedAt:
			return 1
		}
		return 0
	})
	return recent
}

func (a *application) now() time.Time {
	if a.clock != nil {
		return a.clock()
	}
	return time.Now()
}
