package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"thennative/internal/proofread"
)

// Tauri 版 Then (6b8766b, identifier "local.then") の app-state.json および
// 共通テンプレートを読み取り専用で検査・選択コピーする移行ロジック。
// Tauri 側のファイルやディレクトリには一切書き込まない。

type tauriMigrationSelection struct {
	History        bool
	Settings       bool
	Session        bool
	ProofreadTerms bool
	Templates      bool
}

type tauriHistoryPreview struct {
	RecentWorkspaces  []workspaceRecord
	LastWorkspacePath string
	LastFilePath      string
	LastWorkspaceName string
	ExistingCount     int
	MissingCount      int
	LibraryCount      int
}

type tauriSettingsPreview struct {
	WritingMode          string
	HasWritingMode       bool
	SkipStartupPortal    bool
	HasSkipStartupPortal bool
	Values               map[string]json.RawMessage
	ItemCount            int
	ThemeID              string
	ThemeLabel           string
	EditorFont           string
	UIFont               string
	FontSize             float64
	HasFontSize          bool
	Warnings             []string
}

type tauriSessionPreview struct {
	DocumentTabs      map[string]workspaceTabs
	CursorPositions   map[string]cursorPosition
	CollapsedFolders  map[string][]string
	CollapsedOutlines map[string][]string
	WorkspaceCount    int
	TabCount          int
	CursorCount       int
	CollapsedCount    int
}

type tauriTemplateFile struct {
	Name string
	Path string
}

type tauriMigrationPreview struct {
	SourcePath     string
	Exists         bool
	FileSize       int64
	ModifiedAt     time.Time
	History        tauriHistoryPreview
	Settings       tauriSettingsPreview
	Session        tauriSessionPreview
	ProofreadTerms []proofread.Term
	Templates      []tauriTemplateFile
	Warnings       []string
}

func (p tauriMigrationPreview) hasHistory() bool {
	return len(p.History.RecentWorkspaces) > 0 || p.History.LastWorkspacePath != ""
}

func (p tauriMigrationPreview) hasSettings() bool {
	return p.Settings.ItemCount > 0
}

func (p tauriMigrationPreview) hasSession() bool {
	return p.Session.TabCount > 0 || p.Session.CursorCount > 0 || p.Session.CollapsedCount > 0
}

func (p tauriMigrationPreview) hasProofreadTerms() bool {
	return len(p.ProofreadTerms) > 0
}

func (p tauriMigrationPreview) hasTemplates() bool {
	return len(p.Templates) > 0
}

func (p tauriMigrationPreview) defaultSelection() tauriMigrationSelection {
	return tauriMigrationSelection{
		History:        p.hasHistory(),
		Settings:       p.hasSettings(),
		Session:        p.hasSession(),
		ProofreadTerms: p.hasProofreadTerms(),
		Templates:      p.hasTemplates(),
	}
}

func (s tauriMigrationSelection) anySelected(p tauriMigrationPreview) bool {
	return (s.History && p.hasHistory()) ||
		(s.Settings && p.hasSettings()) ||
		(s.Session && p.hasSession()) ||
		(s.ProofreadTerms && p.hasProofreadTerms()) ||
		(s.Templates && p.hasTemplates())
}

type tauriMigrationResult struct {
	SourcePath          string
	BackupPath          string
	HadExistingState    bool
	PreviousStateBytes  []byte
	PreviousState       appState
	PreviousTheme       string
	PreviousUIFont      string
	PreviousStartEditor bool
	PreviousUIScale     float64
	PreviousFullscreen  bool
	PreviousShowPath    bool
	PreviousSettings    writingSettings
	PreviousProofread   proofread.Settings
	PreviousGlobalTerms []proofread.Term

	HistoryImported   bool
	WorkspacesAdded   int
	WorkspacesUpdated int
	TotalWorkspaces   int
	LastWorkspaceSet  string

	SettingsImported  bool
	SettingsCopied    int
	AppliedThemeLabel string

	SessionImported       bool
	TabWorkspacesImported int
	TabsImported          int
	CursorsImported       int
	CollapsedImported     int

	ProofreadImported bool
	TermsAdded        int
	TermsUpdated      int
	TermsSkipped      int

	TemplatesImported   bool
	TemplatesCopied     int
	TemplatesSkipped    int
	CopiedTemplatePaths []string

	Warnings   []string
	RolledBack bool
}

// defaultTauriStatePath returns Tauri Then's app-state.json path for reading only.
// THEN_TAURI_STATE_PATH / THEN_TAURI_STATE_DIR override it for QA and tests.
func defaultTauriStatePath() string {
	if p := strings.TrimSpace(os.Getenv("THEN_TAURI_STATE_PATH")); p != "" {
		return p
	}
	if dir := strings.TrimSpace(os.Getenv("THEN_TAURI_STATE_DIR")); dir != "" {
		return filepath.Join(dir, "app-state.json")
	}
	if runtime.GOOS == "linux" {
		if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
			return filepath.Join(xdg, "local.then", "app-state.json")
		}
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, ".local", "share", "local.then", "app-state.json")
		}
		return ""
	}
	// Windows: %AppData%\local.then\app-state.json
	// macOS:   ~/Library/Application Support/local.then/app-state.json
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "local.then", "app-state.json")
}

func (a *application) resolveTauriStatePath() string {
	if a.tauriStatePath != nil {
		return a.tauriStatePath()
	}
	return defaultTauriStatePath()
}

var tauriHiraginoFontAliases = map[string][]string{
	"ヒラギノ角ゴ Pro W3": {"Hiragino Kaku Gothic Pro", "ヒラギノ角ゴ Pro"},
	"ヒラギノ角ゴ Pro W6": {"Hiragino Kaku Gothic Pro", "ヒラギノ角ゴ Pro"},
	"ヒラギノ角ゴ Std W8": {"Hiragino Kaku Gothic Std", "ヒラギノ角ゴ Std"},
	"ヒラギノ明朝 Pro W3": {"Hiragino Mincho Pro", "ヒラギノ明朝 Pro"},
	"ヒラギノ明朝 Pro W6": {"Hiragino Mincho Pro", "ヒラギノ明朝 Pro"},
}

// parseCSSFontCandidates splits a CSS font-family stack like
// `"Hiragino Mincho Pro", "ヒラギノ明朝 Pro", serif` into individual names,
// expanding Tauri's Hiragino font aliases.
func parseCSSFontCandidates(cssValue string) []string {
	var out []string
	add := func(name string) {
		if name == "" {
			return
		}
		lower := strings.ToLower(name)
		if lower == "serif" || lower == "sans-serif" || lower == "monospace" || lower == "system-ui" || lower == "ui-sans-serif" || lower == "ui-serif" {
			return
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, part := range strings.Split(cssValue, ",") {
		name := strings.Trim(strings.TrimSpace(part), `"'`)
		if aliases, ok := tauriHiraginoFontAliases[name]; ok {
			for _, a := range aliases {
				add(a)
			}
		}
		add(name)
	}
	return out
}

// matchInstalledFont resolves a CSS font-family stack against installedFonts.
// When installedFonts has no enumerated system fonts (len <= 1), it accepts the
// primary font name without warning.
func matchInstalledFont(cssValue string, installedFonts []string) (resolved string, requested string, installed bool) {
	candidates := parseCSSFontCandidates(cssValue)
	if len(candidates) == 0 {
		return "", "", false
	}
	requested = candidates[0]
	var systemFonts []string
	for _, f := range installedFonts {
		if f != "" && f != defaultFontLabel {
			systemFonts = append(systemFonts, f)
		}
	}
	if len(systemFonts) == 0 {
		return requested, requested, true
	}
	for _, cand := range candidates {
		for _, f := range systemFonts {
			if strings.EqualFold(f, cand) {
				return f, requested, true
			}
		}
	}
	return "", requested, false
}

// inspectTauriState reads Tauri's app-state.json (strictly read-only) and
// builds a validated preview of all items Go can safely import.
func inspectTauriState(path string, installedFonts []string) (tauriMigrationPreview, error) {
	preview := tauriMigrationPreview{
		SourcePath: path,
		Settings: tauriSettingsPreview{
			Values: map[string]json.RawMessage{},
		},
		Session: tauriSessionPreview{
			DocumentTabs:      map[string]workspaceTabs{},
			CursorPositions:   map[string]cursorPosition{},
			CollapsedFolders:  map[string][]string{},
			CollapsedOutlines: map[string][]string{},
		},
	}
	if strings.TrimSpace(path) == "" {
		return preview, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return preview, nil
		}
		return preview, fmt.Errorf("Tauri 版の設定ファイルを確認できませんでした: %w", err)
	}
	if info.IsDir() {
		return preview, errors.New("指定されたパスはフォルダーです。app-state.json を選んでください")
	}
	preview.Exists = true
	preview.FileSize = info.Size()
	preview.ModifiedAt = info.ModTime()

	data, err := os.ReadFile(path)
	if err != nil {
		return preview, fmt.Errorf("Tauri 版の設定ファイルを読み込めませんでした: %w", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return preview, errors.New("Tauri 版の設定ファイル（app-state.json）の JSON 形式を読み取れませんでした")
	}

	preview.History = parseTauriHistory(raw)
	if preview.History.MissingCount > 0 {
		preview.Warnings = append(preview.Warnings,
			fmt.Sprintf("最近開いた作品のうち %d 件は現在この場所に存在しません（履歴としては引き継ぎ可能です）", preview.History.MissingCount))
	}

	preview.Settings = parseTauriSettings(raw, installedFonts)
	preview.Warnings = append(preview.Warnings, preview.Settings.Warnings...)

	preview.Session = parseTauriSession(raw)

	if rawTerms, ok := raw["proofreadTerms"]; ok {
		var terms []proofread.Term
		if json.Unmarshal(rawTerms, &terms) == nil && len(terms) > 0 {
			preview.ProofreadTerms = proofread.NormalizeTerms(terms, proofread.TermScopeGlobal)
		}
	}

	preview.Templates = scanTauriTemplates(filepath.Dir(path))
	return preview, nil
}

func parseTauriHistory(raw map[string]json.RawMessage) tauriHistoryPreview {
	var out tauriHistoryPreview
	if v, ok := raw["lastWorkspacePath"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			out.LastWorkspacePath = strings.TrimSpace(s)
		}
	}
	if v, ok := raw["lastFilePath"]; ok {
		var s string
		if json.Unmarshal(v, &s) == nil {
			out.LastFilePath = strings.TrimSpace(s)
		}
	}
	if v, ok := raw["recentWorkspaces"]; ok {
		var records []workspaceRecord
		if json.Unmarshal(v, &records) == nil {
			byKey := make(map[string]workspaceRecord, len(records))
			for _, r := range records {
				p := strings.TrimSpace(r.Path)
				if p == "" {
					continue
				}
				r.Path = p
				if strings.TrimSpace(r.Name) == "" {
					r.Name = filepath.Base(p)
				}
				if r.Library != nil && r.Library.Role != "root" && r.Library.Role != "project" {
					r.Library = nil
				}
				key := workspaceTabsKey(p)
				if existing, ok := byKey[key]; !ok || r.LastOpenedAt > existing.LastOpenedAt ||
					(r.LastOpenedAt == existing.LastOpenedAt && existing.Library == nil && r.Library != nil) {
					byKey[key] = r
				}
			}
			merged := make([]workspaceRecord, 0, len(byKey))
			for _, r := range byKey {
				merged = append(merged, r)
			}
			slices.SortFunc(merged, func(a, b workspaceRecord) int {
				if a.LastOpenedAt != b.LastOpenedAt {
					if a.LastOpenedAt > b.LastOpenedAt {
						return -1
					}
					return 1
				}
				return strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path))
			})
			if len(merged) > maxRecentWorkspaces {
				merged = merged[:maxRecentWorkspaces]
			}
			out.RecentWorkspaces = merged
		}
	}
	for _, r := range out.RecentWorkspaces {
		if r.Library != nil {
			out.LibraryCount++
		}
		if samePath(r.Path, out.LastWorkspacePath) {
			out.LastWorkspaceName = r.Name
		}
		if info, err := os.Stat(r.Path); err == nil && info.IsDir() {
			out.ExistingCount++
		} else {
			out.MissingCount++
		}
	}
	if out.LastWorkspacePath != "" && out.LastWorkspaceName == "" {
		out.LastWorkspaceName = filepath.Base(out.LastWorkspacePath)
	}
	return out
}

func parseTauriSettings(raw map[string]json.RawMessage, installedFonts []string) tauriSettingsPreview {
	out := tauriSettingsPreview{
		Values: map[string]json.RawMessage{},
	}
	rawSettingsBytes, ok := raw["settings"]
	if !ok {
		return out
	}
	var src map[string]json.RawMessage
	if err := json.Unmarshal(rawSettingsBytes, &src); err != nil || len(src) == 0 {
		return out
	}

	setVal := func(key string, val any) {
		b, err := json.Marshal(val)
		if err == nil {
			out.Values[key] = b
			out.ItemCount++
		}
	}
	readBool := func(key string) (bool, bool) {
		rawVal, ok := src[key]
		if !ok {
			return false, false
		}
		var b bool
		if json.Unmarshal(rawVal, &b) == nil {
			return b, true
		}
		return false, false
	}
	readFloat := func(key string) (float64, bool) {
		rawVal, ok := src[key]
		if !ok {
			return 0, false
		}
		var f float64
		if json.Unmarshal(rawVal, &f) == nil && finite(f) {
			return f, true
		}
		return 0, false
	}
	readString := func(key string) (string, bool) {
		rawVal, ok := src[key]
		if !ok {
			return "", false
		}
		var s string
		if json.Unmarshal(rawVal, &s) == nil {
			return strings.TrimSpace(s), true
		}
		return "", false
	}

	// Theme
	if theme, ok := readString("theme"); ok && theme != "" {
		norm := normalizeAppTheme(theme)
		setVal("theme", norm)
		out.ThemeID = norm
		out.ThemeLabel = getThemeDefinition(norm).label
	}

	// Writing mode
	if mode, ok := readString("writingMode"); ok && (mode == writingVertical || mode == writingHorizontal) {
		out.WritingMode = mode
		out.HasWritingMode = true
		out.ItemCount++
	}

	// Startup portal
	if skip, ok := readBool("skipStartupPortal"); ok {
		out.SkipStartupPortal = skip
		out.HasSkipStartupPortal = true
		out.ItemCount++
	}

	// Fonts
	if family, ok := readString("editorFontFamily"); ok && family != "" {
		if resolved, requested, found := matchInstalledFont(family, installedFonts); found && resolved != "" {
			setVal("editorFontFamily", cssFamily(resolved))
			out.EditorFont = resolved
		} else if requested != "" {
			out.Warnings = append(out.Warnings,
				fmt.Sprintf("本文フォント「%s」はこの端末で見つからないため、標準の和文フォントを使用します", requested))
		}
	}
	if family, ok := readString("uiFontFamily"); ok && family != "" {
		if resolved, requested, found := matchInstalledFont(family, installedFonts); found && resolved != "" {
			setVal("uiFontFamily", cssFamily(resolved))
			out.UIFont = resolved
		} else if requested != "" {
			out.Warnings = append(out.Warnings,
				fmt.Sprintf("UIフォント「%s」はこの端末で見つからないため、既定のUIフォントを使用します", requested))
		}
	}
	headingCustom := false
	if srcMode, ok := readString("headingFontSource"); ok && (srcMode == "body" || srcMode == "custom") {
		setVal("headingFontSource", srcMode)
		headingCustom = srcMode == "custom"
	}
	if family, ok := readString("headingFontFamily"); ok && family != "" {
		if resolved, requested, found := matchInstalledFont(family, installedFonts); found && resolved != "" {
			setVal("headingFontFamily", cssFamily(resolved))
		} else if requested != "" && headingCustom {
			out.Warnings = append(out.Warnings,
				fmt.Sprintf("見出し・太字フォント「%s」はこの端末で見つからないため、本文フォントを使用します", requested))
		}
	}

	// Enum string settings
	for _, spec := range []struct {
		key     string
		allowed []string
	}{
		{"startPageFontSource", []string{"ui", "editor"}},
		{"documentTabsDisplayMode", []string{tabsDisplayAlways, tabsDisplayHover}},
		{"editorDisplayMode", []string{"continuous", "paged"}},
		{"pageFlowDirection", []string{"horizontal-rtl", "vertical"}},
		{"canvasDefaultWritingMode", []string{writingVertical, writingHorizontal}},
		{"canvasDefaultFontSource", []string{"ui", "editor"}},
	} {
		if val, ok := readString(spec.key); ok && slices.Contains(spec.allowed, val) {
			setVal(spec.key, val)
		}
	}

	// Numeric settings (clamped per Tauri storedStateModel.ts)
	if v, ok := readFloat("uiFontScale"); ok {
		setVal("uiFontScale", min(uiFontScaleMax, max(uiFontScaleMin, v)))
	}
	if v, ok := readFloat("fontSize"); ok {
		clamped := min(24.0, max(12.0, v))
		setVal("fontSize", clamped)
		out.FontSize = clamped
		out.HasFontSize = true
	}
	if v, ok := readFloat("lineHeight"); ok {
		setVal("lineHeight", min(2.4, max(1.4, v)))
	}
	if v, ok := readFloat("editorMeasureVertical"); ok && v >= 30 && v <= 100 {
		setVal("editorMeasureVertical", math.Round(v))
	}
	if v, ok := readFloat("editorMeasureHorizontal"); ok && v >= 30 && v <= 100 {
		setVal("editorMeasureHorizontal", math.Round(v))
	}
	if v, ok := readFloat("typewriterOffset"); ok {
		setVal("typewriterOffset", min(65.0, max(30.0, v)))
	}

	// Boolean settings (strictly whitelisted to Go-supported keys)
	for _, key := range []string{
		"focusModeUsesNativeFullscreen",
		"showOutlineGuides",
		"showWorkspacePaths",
		"showStatusFilePath",
		"showCheckpointStatus",
		"showCheckpointSection",
		"showDocumentTabs",
		"typewriterScroll",
		"showTypewriterGuide",
		"showLineBreakMarks",
		"showLineNumbers",
		"showLineRules",
		"highlightCurrentLine",
		"colorizeJapaneseQuotes",
		"showComments",
		"countWhitespace",
		"countCode",
	} {
		if b, ok := readBool(key); ok {
			setVal(key, b)
		}
	}

	// Manuscript paper settings
	if rawMs, ok := src["manuscript"]; ok {
		var m manuscriptSettingsState
		// Start from Tauri defaults so partial objects normalize identically.
		m = manuscriptSettingsState{
			LayoutMode:         "normal",
			CharactersPerLine:  20,
			LinesPerPage:       20,
			ShowGrid:           true,
			ShowPageBoundaries: true,
			FontSize:           21,
		}
		if json.Unmarshal(rawMs, &m) == nil {
			if m.LayoutMode != "manuscript" {
				m.LayoutMode = "normal"
			}
			clampInt := func(v, low, high, fallback float64) float64 {
				if !finite(v) || v == 0 {
					return fallback
				}
				return min(high, max(low, math.Round(v)))
			}
			m.CharactersPerLine = clampInt(m.CharactersPerLine, 5, 80, 20)
			m.LinesPerPage = clampInt(m.LinesPerPage, 5, 80, 20)
			m.FontSize = clampInt(m.FontSize, 12, 40, 21)
			setVal("manuscript", m)
		}
	}

	// Proofread settings
	if rawPr, ok := src["proofread"]; ok {
		stored := proofread.DefaultSettings()
		if json.Unmarshal(rawPr, &stored) == nil {
			setVal("proofread", proofread.NormalizeSettings(stored))
		}
	}

	return out
}

func parseTauriSession(raw map[string]json.RawMessage) tauriSessionPreview {
	out := tauriSessionPreview{
		DocumentTabs:      map[string]workspaceTabs{},
		CursorPositions:   map[string]cursorPosition{},
		CollapsedFolders:  map[string][]string{},
		CollapsedOutlines: map[string][]string{},
	}

	if v, ok := raw["documentTabsByWorkspace"]; ok {
		var rawTabs map[string]workspaceTabs
		if json.Unmarshal(v, &rawTabs) == nil {
			for wsKey, session := range rawTabs {
				normKey := workspaceTabsKey(wsKey)
				if normKey == "" {
					continue
				}
				var kept []persistedTab
				for _, tab := range session.Tabs {
					p := strings.TrimSpace(tab.Path)
					if p == "" {
						continue
					}
					tab.Path = p
					if strings.TrimSpace(tab.Name) == "" {
						tab.Name = filepath.Base(p)
					}
					if tab.ViewportState != nil {
						vp := tab.ViewportState
						if (vp.WritingMode != writingVertical && vp.WritingMode != writingHorizontal) ||
							vp.TextLength < 0 || vp.AnchorOffset < 0 || !finite(vp.AnchorRatio) {
							tab.ViewportState = nil
						}
					}
					kept = append(kept, tab)
				}
				if len(kept) == 0 {
					continue
				}
				activeIdx := session.ActiveIndex
				if activeIdx < 0 {
					activeIdx = 0
				}
				if activeIdx >= len(kept) {
					activeIdx = len(kept) - 1
				}
				out.DocumentTabs[normKey] = workspaceTabs{
					Tabs:        kept,
					ActiveIndex: activeIdx,
					UpdatedAt:   session.UpdatedAt,
				}
				out.WorkspaceCount++
				out.TabCount += len(kept)
			}
		}
	}

	if v, ok := raw["cursorPositions"]; ok {
		var rawCursors map[string]cursorPosition
		if json.Unmarshal(v, &rawCursors) == nil {
			for p, pos := range rawCursors {
				p = strings.TrimSpace(p)
				if p == "" || pos.Offset < 0 || pos.Length < 0 {
					continue
				}
				out.CursorPositions[p] = pos
			}
			out.CursorCount = len(out.CursorPositions)
		}
	}

	parseCollapsed := func(key string, dst map[string][]string) int {
		v, ok := raw[key]
		if !ok {
			return 0
		}
		var m map[string][]string
		if json.Unmarshal(v, &m) != nil {
			return 0
		}
		count := 0
		for ws, list := range m {
			ws = strings.TrimSpace(ws)
			if ws == "" || len(list) == 0 {
				continue
			}
			var cleaned []string
			for _, item := range list {
				item = strings.TrimSpace(item)
				if item != "" && !slices.Contains(cleaned, item) {
					cleaned = append(cleaned, item)
				}
			}
			if len(cleaned) > 0 {
				dst[ws] = cleaned
				count++
			}
		}
		return count
	}
	out.CollapsedCount += parseCollapsed("collapsedFolderPathsByWorkspace", out.CollapsedFolders)
	out.CollapsedCount += parseCollapsed("collapsedOutlinePathsByWorkspace", out.CollapsedOutlines)

	return out
}

func scanTauriTemplates(tauriDir string) []tauriTemplateFile {
	if tauriDir == "" {
		return nil
	}
	tplDir := filepath.Join(tauriDir, "templates")
	entries, err := os.ReadDir(tplDir)
	if err != nil {
		return nil
	}
	var out []tauriTemplateFile
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".txt" && ext != ".md" {
			continue
		}
		out = append(out, tauriTemplateFile{
			Name: name,
			Path: filepath.Join(tplDir, name),
		})
	}
	slices.SortFunc(out, func(a, b tauriTemplateFile) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

func cloneAppState(src appState) appState {
	data, err := json.Marshal(src)
	if err != nil {
		return src
	}
	var dst appState
	if err := json.Unmarshal(data, &dst); err != nil {
		return src
	}
	return dst
}

// createGoStateBackup copies the existing Go app-state.json to a timestamped
// backup file beside it before migration modifies anything.
func createGoStateBackup(statePath string, now time.Time) (backupPath string, hadExisting bool, prevBytes []byte, err error) {
	if statePath == "" {
		return "", false, nil, nil
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil, nil
		}
		return "", false, nil, err
	}
	dir := filepath.Dir(statePath)
	base := fmt.Sprintf("app-state.before-tauri-import-%s.json", now.Format("20060102-150405"))
	backupPath = filepath.Join(dir, base)
	// Avoid clobbering an identical-second backup.
	for i := 2; i < 100; i++ {
		if _, statErr := os.Stat(backupPath); errors.Is(statErr, fs.ErrNotExist) {
			break
		}
		backupPath = filepath.Join(dir, fmt.Sprintf("app-state.before-tauri-import-%s-%d.json", now.Format("20060102-150405"), i))
	}
	if err := writeReplacing(backupPath, data); err != nil {
		return "", true, data, err
	}
	return backupPath, true, data, nil
}

// mergeTauriState applies the user's selected categories from preview into a
// cloned copy of current, and copies any selected templates into stateDir/templates
// without overwriting existing Go templates. Tauri's files are strictly read-only.
func mergeTauriState(current appState, preview tauriMigrationPreview, sel tauriMigrationSelection, stateDir string, now time.Time) (appState, tauriMigrationResult, error) {
	updated := cloneAppState(current)
	if updated.settings == nil {
		updated.settings = map[string]json.RawMessage{}
	}
	res := tauriMigrationResult{
		SourcePath:    preview.SourcePath,
		PreviousState: cloneAppState(current),
	}

	if sel.History && preview.hasHistory() {
		res.HistoryImported = true
		existingByKey := make(map[string]workspaceRecord, len(updated.RecentWorkspaces))
		for _, r := range updated.RecentWorkspaces {
			if strings.TrimSpace(r.Path) != "" {
				existingByKey[workspaceTabsKey(r.Path)] = r
			}
		}
		for _, r := range preview.History.RecentWorkspaces {
			key := workspaceTabsKey(r.Path)
			if prev, exists := existingByKey[key]; !exists {
				existingByKey[key] = r
				res.WorkspacesAdded++
			} else if r.LastOpenedAt > prev.LastOpenedAt || (prev.Library == nil && r.Library != nil) {
				existingByKey[key] = r
				res.WorkspacesUpdated++
			}
		}
		merged := make([]workspaceRecord, 0, len(existingByKey))
		for _, r := range existingByKey {
			merged = append(merged, r)
		}
		slices.SortFunc(merged, func(a, b workspaceRecord) int {
			if a.LastOpenedAt != b.LastOpenedAt {
				if a.LastOpenedAt > b.LastOpenedAt {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(a.Path), strings.ToLower(b.Path))
		})
		if len(merged) > maxRecentWorkspaces {
			merged = merged[:maxRecentWorkspaces]
		}
		updated.RecentWorkspaces = merged
		res.TotalWorkspaces = len(merged)
		if preview.History.LastWorkspacePath != "" {
			updated.LastWorkspacePath = preview.History.LastWorkspacePath
			updated.LastFilePath = preview.History.LastFilePath
			res.LastWorkspaceSet = preview.History.LastWorkspaceName
		}
		if preview.History.MissingCount > 0 {
			res.Warnings = append(res.Warnings,
				fmt.Sprintf("最近開いた作品のうち %d 件は現在ディスク上に見つかりません", preview.History.MissingCount))
		}
	}

	if sel.Settings && preview.hasSettings() {
		res.SettingsImported = true
		if preview.Settings.HasWritingMode {
			updated.WritingMode = preview.Settings.WritingMode
		}
		if preview.Settings.HasSkipStartupPortal {
			updated.SkipStartupPortal = preview.Settings.SkipStartupPortal
		}
		for k, v := range preview.Settings.Values {
			updated.settings[k] = slices.Clone(v)
		}
		res.SettingsCopied = preview.Settings.ItemCount
		res.AppliedThemeLabel = preview.Settings.ThemeLabel
		res.Warnings = append(res.Warnings, preview.Settings.Warnings...)
	}

	if sel.Session && preview.hasSession() {
		res.SessionImported = true
		if len(preview.Session.DocumentTabs) > 0 {
			if updated.DocumentTabs == nil {
				updated.DocumentTabs = map[string]workspaceTabs{}
			}
			for key, session := range preview.Session.DocumentTabs {
				updated.DocumentTabs[key] = session
				res.TabWorkspacesImported++
				res.TabsImported += len(session.Tabs)
			}
		}
		if len(preview.Session.CursorPositions) > 0 {
			if updated.CursorPositions == nil {
				updated.CursorPositions = map[string]cursorPosition{}
			}
			for p, pos := range preview.Session.CursorPositions {
				for existingKey := range updated.CursorPositions {
					if samePath(existingKey, p) && existingKey != p {
						delete(updated.CursorPositions, existingKey)
					}
				}
				updated.CursorPositions[p] = pos
				res.CursorsImported++
			}
		}
		mergeCollapseMap := func(dst *map[string][]string, src map[string][]string) int {
			if len(src) == 0 {
				return 0
			}
			if *dst == nil {
				*dst = map[string][]string{}
			}
			count := 0
			for ws, list := range src {
				for existingKey := range *dst {
					if samePath(existingKey, ws) && existingKey != ws {
						delete(*dst, existingKey)
					}
				}
				(*dst)[ws] = slices.Clone(list)
				count++
			}
			return count
		}
		res.CollapsedImported += mergeCollapseMap(&updated.CollapsedFolders, preview.Session.CollapsedFolders)
		res.CollapsedImported += mergeCollapseMap(&updated.CollapsedOutlines, preview.Session.CollapsedOutlines)
	}

	if sel.ProofreadTerms && preview.hasProofreadTerms() {
		res.ProofreadImported = true
		merged := proofread.MergeTermsAt(updated.ProofreadTerms, preview.ProofreadTerms, now.UnixMilli())
		updated.ProofreadTerms = merged.Terms
		res.TermsAdded = merged.Added
		res.TermsUpdated = merged.Updated
		res.TermsSkipped = max(0, len(preview.ProofreadTerms)-merged.Added-merged.Updated)
	}

	if sel.Templates && preview.hasTemplates() && stateDir != "" {
		res.TemplatesImported = true
		targetDir := filepath.Join(stateDir, "templates")
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			return current, res, fmt.Errorf("テンプレート保存先フォルダーを作成できませんでした: %w", err)
		}
		existingNames := map[string]bool{}
		if entries, err := os.ReadDir(targetDir); err == nil {
			for _, e := range entries {
				existingNames[strings.ToLower(e.Name())] = true
			}
		}
		for _, tpl := range preview.Templates {
			if existingNames[strings.ToLower(tpl.Name)] {
				res.TemplatesSkipped++
				continue
			}
			body, err := os.ReadFile(tpl.Path)
			if err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("テンプレート「%s」を読み込めませんでした: %v", tpl.Name, err))
				continue
			}
			dstPath := filepath.Join(targetDir, tpl.Name)
			if err := writeReplacing(dstPath, body); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("テンプレート「%s」をコピーできませんでした: %v", tpl.Name, err))
				continue
			}
			existingNames[strings.ToLower(tpl.Name)] = true
			res.TemplatesCopied++
			res.CopiedTemplatePaths = append(res.CopiedTemplatePaths, dstPath)
		}
	}

	return updated, res, nil
}

// applyMigratedSettings reloads live UI/editor/proofread settings from a.state.
func (a *application) applyMigratedSettings() {
	switch a.state.WritingMode {
	case writingHorizontal:
		a.settings.horizontal = true
	case writingVertical:
		a.settings.horizontal = false
	}
	a.loadWritingSettings()
	a.proofread.invalidateProofreadScan()
	a.session.signature = ""
}
