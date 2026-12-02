package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func sha256File(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// TestTauriMigrationMatchesTauri6b8766b verifies that inspectTauriState and
// mergeTauriState produce values consistent with Tauri 6b8766b's normalizeState
// output while stripping Tauri-only settings keys.
func TestTauriMigrationMatchesTauri6b8766b(t *testing.T) {
	fixtureBytes, err := os.ReadFile(filepath.Join("testdata", "tauri_migration_expected.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx struct {
		Input      json.RawMessage `json:"input"`
		Normalized json.RawMessage `json:"normalized"`
	}
	if err := json.Unmarshal(fixtureBytes, &fx); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}

	tmp := t.TempDir()
	tauriStateFile := filepath.Join(tmp, "tauri", "app-state.json")
	if err := os.MkdirAll(filepath.Dir(tauriStateFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tauriStateFile, fx.Normalized, 0o644); err != nil {
		t.Fatal(err)
	}
	beforeHash := sha256File(t, tauriStateFile)

	fonts := []string{defaultFontLabel, "Yu Gothic UI", "ヒラギノ明朝 Pro", "Noto Sans JP"}
	preview, err := inspectTauriState(tauriStateFile, fonts)
	if err != nil {
		t.Fatalf("inspectTauriState: %v", err)
	}
	if !preview.Exists || !preview.hasHistory() || !preview.hasSettings() || !preview.hasSession() || !preview.hasProofreadTerms() {
		t.Fatalf("expected all JSON categories present: %+v", preview)
	}
	if preview.Settings.ThemeID != "night-library-dark" {
		t.Fatalf("theme = %q", preview.Settings.ThemeID)
	}
	if preview.Settings.EditorFont != "ヒラギノ明朝 Pro" {
		t.Fatalf("editor font alias match = %q", preview.Settings.EditorFont)
	}
	if preview.Settings.UIFont != "Yu Gothic UI" {
		t.Fatalf("ui font = %q", preview.Settings.UIFont)
	}

	// Ensure Tauri-only keys are NOT included in preview.Settings.Values
	for _, forbidden := range []string{"sidebarHoverMode", "zoneModeOpacity", "exportOpensInWindow", "exportFontFamily", "checkpointSectionCollapsed"} {
		if _, leaked := preview.Settings.Values[forbidden]; leaked {
			t.Fatalf("Tauri-only key %q leaked into migration settings", forbidden)
		}
	}

	goDir := filepath.Join(tmp, "go")
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	updated, res, err := mergeTauriState(appState{}, preview, preview.defaultSelection(), goDir, now)
	if err != nil {
		t.Fatalf("mergeTauriState: %v", err)
	}
	if !res.HistoryImported || !res.SettingsImported || !res.SessionImported || !res.ProofreadImported {
		t.Fatalf("unexpected result flags: %+v", res)
	}
	if updated.WritingMode != writingHorizontal || !updated.SkipStartupPortal {
		t.Fatalf("writingMode=%q skip=%v", updated.WritingMode, updated.SkipStartupPortal)
	}
	if len(updated.RecentWorkspaces) != 2 || updated.LastWorkspacePath == "" || updated.LastFilePath == "" {
		t.Fatalf("history mismatch: %+v", updated.RecentWorkspaces)
	}
	if len(updated.DocumentTabs) != 1 || res.TabsImported != 2 || len(updated.CursorPositions) != 2 {
		t.Fatalf("session mismatch: tabs=%+v cursors=%+v", updated.DocumentTabs, updated.CursorPositions)
	}
	if len(updated.ProofreadTerms) != 1 || updated.ProofreadTerms[0].Surface != "汐見港" {
		t.Fatalf("proofreadTerms mismatch: %+v", updated.ProofreadTerms)
	}

	// Round-trip marshal and verify loaded live settings match Tauri normalized values
	marshaled, err := json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	var reloaded appState
	if err := json.Unmarshal(marshaled, &reloaded); err != nil {
		t.Fatal(err)
	}
	app := &application{
		settings: defaultWritingSettings(),
		fonts:    fonts,
		state:    reloaded,
	}
	app.applyMigratedSettings()
	if app.theme != "night-library-dark" || !app.settings.horizontal || app.settings.size != 18 || app.settings.lineHeight != 2.0 {
		t.Fatalf("live settings mismatch: theme=%q horiz=%v size=%v lh=%v", app.theme, app.settings.horizontal, app.settings.size, app.settings.lineHeight)
	}
	if !app.settings.manuscript || app.settings.msChars != 25 || app.settings.msLines != 15 || app.settings.msSize != 24 || app.settings.msBoundaries {
		t.Fatalf("manuscript mismatch: %+v", app.settings)
	}
	if !app.settings.paged || !app.settings.verticalPageFlow || !app.settings.customHeadingFont || app.settings.headingFamily != "Noto Sans JP" {
		t.Fatalf("display/heading mismatch: %+v", app.settings)
	}
	if app.proofread.settings.MaxSentenceLength != 85 || app.proofread.settings.MaxCommasPerSentence != 4 || !slices.Contains(app.proofread.settings.DisabledRules, "colloquial") {
		t.Fatalf("proofread settings mismatch: %+v", app.proofread.settings)
	}
	if !app.focusNativeFullscreen || app.uiFontScale != 1.15 || !app.startPageEditorFont || app.documentTabsDisplayMode() != tabsDisplayHover {
		t.Fatalf("appearance/file settings mismatch: fs=%v scale=%v startFont=%v tabsMode=%q",
			app.focusNativeFullscreen, app.uiFontScale, app.startPageEditorFont, app.documentTabsDisplayMode())
	}

	// Verify Tauri's source file was strictly untouched
	if afterHash := sha256File(t, tauriStateFile); afterHash != beforeHash {
		t.Fatalf("Tauri source file was modified: %s != %s", afterHash, beforeHash)
	}
}

func TestTauriMigrationReadOnlySelectiveAndTemplates(t *testing.T) {
	tmp := t.TempDir()
	tauriDir := filepath.Join(tmp, "local.then")
	tauriTplDir := filepath.Join(tauriDir, "templates")
	goDir := filepath.Join(tmp, "ThenNative")
	goTplDir := filepath.Join(goDir, "templates")
	for _, d := range []string{tauriTplDir, goTplDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Tauri templates: one new, one colliding with existing Go template (different case)
	newTplPath := filepath.Join(tauriTplDir, "章テンプレート.md")
	dupTplPath := filepath.Join(tauriTplDir, "Shared.txt")
	if err := os.WriteFile(newTplPath, []byte("# 第N章\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dupTplPath, []byte("tauri version"), 0o644); err != nil {
		t.Fatal(err)
	}
	existingGoTpl := filepath.Join(goTplDir, "shared.txt")
	if err := os.WriteFile(existingGoTpl, []byte("go existing version"), 0o644); err != nil {
		t.Fatal(err)
	}

	tauriStatePath := filepath.Join(tauriDir, "app-state.json")
	tauriJSON := `{
  "lastWorkspacePath": "C:\\missing\\work",
  "recentWorkspaces": [{"path": "C:\\missing\\work", "name": "消えた作品", "lastOpenedAt": 1700000000000}],
  "settings": {
    "theme": "sepia",
    "editorFontFamily": "\"NonExistentNovelFont\"",
    "fontSize": 20,
    "writingMode": "vertical-rl",
    "sidebarHoverMode": "left"
  },
  "cursorPositions": {"C:\\missing\\work\\a.md": {"offset": 10, "length": 100}},
  "proofreadTerms": [{"id": "t1", "surface": "黒曜石", "reading": "こくようせき", "kind": "term", "policy": "protect"}]
}`
	if err := os.WriteFile(tauriStatePath, []byte(tauriJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	tauriHashBefore := sha256File(t, tauriStatePath)
	tplHashBefore := sha256File(t, newTplPath)

	preview, err := inspectTauriState(tauriStatePath, []string{defaultFontLabel, "Yu Mincho"})
	if err != nil {
		t.Fatal(err)
	}
	if preview.History.MissingCount != 1 {
		t.Fatalf("expected 1 missing workspace, got %d", preview.History.MissingCount)
	}
	if !slices.ContainsFunc(preview.Settings.Warnings, func(w string) bool { return strings.Contains(w, "NonExistentNovelFont") }) {
		t.Fatalf("expected missing font warning, got %v", preview.Settings.Warnings)
	}
	if len(preview.Templates) != 2 {
		t.Fatalf("expected 2 templates, got %d", len(preview.Templates))
	}

	// Selective copy: ONLY History + Templates (Settings, Session, ProofreadTerms unchecked)
	initialGo := appState{
		WritingMode: writingHorizontal,
		RecentWorkspaces: []workspaceRecord{
			{Path: `C:\existing\go-work`, Name: "Go作品", LastOpenedAt: 1700000005000},
		},
	}
	sel := tauriMigrationSelection{History: true, Templates: true}
	updated, res, err := mergeTauriState(initialGo, preview, sel, goDir, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !res.HistoryImported || res.SettingsImported || res.SessionImported || res.ProofreadImported || !res.TemplatesImported {
		t.Fatalf("selective flags wrong: %+v", res)
	}
	if updated.WritingMode != writingHorizontal {
		t.Fatalf("unchecked settings changed WritingMode to %q", updated.WritingMode)
	}
	if len(updated.CursorPositions) != 0 || len(updated.ProofreadTerms) != 0 {
		t.Fatalf("unchecked session/terms were copied")
	}
	if len(updated.RecentWorkspaces) != 2 || updated.RecentWorkspaces[0].Name != "Go作品" {
		t.Fatalf("recent workspaces merge order unexpected: %+v", updated.RecentWorkspaces)
	}
	if res.TemplatesCopied != 1 || res.TemplatesSkipped != 1 {
		t.Fatalf("templates copied=%d skipped=%d", res.TemplatesCopied, res.TemplatesSkipped)
	}
	// Existing Go template must NOT be overwritten
	if got, _ := os.ReadFile(existingGoTpl); string(got) != "go existing version" {
		t.Fatalf("existing Go template was overwritten: %q", string(got))
	}
	// New template must exist
	if got, err := os.ReadFile(filepath.Join(goTplDir, "章テンプレート.md")); err != nil || string(got) != "# 第N章\n" {
		t.Fatalf("copied template mismatch: err=%v body=%q", err, string(got))
	}

	// Tauri source files must be untouched
	if sha256File(t, tauriStatePath) != tauriHashBefore || sha256File(t, newTplPath) != tplHashBefore {
		t.Fatal("Tauri files were modified during migration")
	}
}

func TestTauriMigrationInvalidAndMissingSource(t *testing.T) {
	tmp := t.TempDir()
	missing, err := inspectTauriState(filepath.Join(tmp, "nope.json"), nil)
	if err != nil || missing.Exists {
		t.Fatalf("missing file: exists=%v err=%v", missing.Exists, err)
	}
	badPath := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(badPath, []byte("{not valid json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectTauriState(badPath, nil); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestTauriMigrationBackupAndRollback(t *testing.T) {
	tmp := t.TempDir()
	goDir := filepath.Join(tmp, "ThenNative")
	tauriDir := filepath.Join(tmp, "local.then")
	if err := os.MkdirAll(filepath.Join(goDir, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tauriDir, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}

	goStatePath := filepath.Join(goDir, "app-state.json")
	origState := appState{
		WritingMode:       writingVertical,
		LastWorkspacePath: `C:\go\original`,
		RecentWorkspaces:  []workspaceRecord{{Path: `C:\go\original`, Name: "元の作品", LastOpenedAt: 1700000000000}},
	}
	origState.setSetting("theme", "default")
	origState.setSetting("fontSize", 15.0)
	origBytes, err := json.MarshalIndent(origState, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goStatePath, origBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	keepTpl := filepath.Join(goDir, "templates", "既存.md")
	if err := os.WriteFile(keepTpl, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}

	tauriStatePath := filepath.Join(tauriDir, "app-state.json")
	if err := os.WriteFile(tauriStatePath, []byte(`{
  "lastWorkspacePath": "C:\\tauri\\work",
  "recentWorkspaces": [{"path": "C:\\tauri\\work", "name": "Tauri作品", "lastOpenedAt": 1750000000000}],
  "settings": {"theme": "dark", "fontSize": 22, "writingMode": "horizontal-tb"}
}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tauriDir, "templates", "新規.md"), []byte("from tauri"), 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := loadAppState(goStatePath)
	if err != nil {
		t.Fatal(err)
	}
	app := &application{
		settings:       defaultWritingSettings(),
		theme:          "default",
		fonts:          []string{defaultFontLabel},
		statePath:      goStatePath,
		state:          loaded,
		tauriStatePath: func() string { return tauriStatePath },
		clock:          func() time.Time { return time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC) },
	}
	app.applyStartupState()

	app.openTauriMigration(false)
	app.executeTauriMigration()

	res := app.tauriMigration.result
	if res == nil || res.BackupPath == "" {
		t.Fatalf("expected backup path in result: %+v", res)
	}
	backupBytes, err := os.ReadFile(res.BackupPath)
	if err != nil || string(backupBytes) != string(origBytes) {
		t.Fatalf("backup mismatch: err=%v", err)
	}
	if app.theme != "dark" || app.settings.size != 22 || !app.settings.horizontal {
		t.Fatalf("migrated settings did not apply live: theme=%q size=%v horiz=%v", app.theme, app.settings.size, app.settings.horizontal)
	}
	copiedTpl := filepath.Join(goDir, "templates", "新規.md")
	if _, err := os.Stat(copiedTpl); err != nil {
		t.Fatalf("expected copied template to exist: %v", err)
	}

	// Roll back!
	app.rollbackTauriMigration()
	if !res.RolledBack {
		t.Fatal("expected RolledBack=true")
	}
	if app.theme != "default" || app.settings.size != 15 || app.settings.horizontal {
		t.Fatalf("rollback did not restore live settings: theme=%q size=%v horiz=%v", app.theme, app.settings.size, app.settings.horizontal)
	}
	if app.state.LastWorkspacePath != `C:\go\original` || len(app.state.RecentWorkspaces) != 1 {
		t.Fatalf("rollback did not restore state: %+v", app.state)
	}
	restoredBytes, err := os.ReadFile(goStatePath)
	if err != nil || string(restoredBytes) != string(origBytes) {
		t.Fatalf("restored app-state.json does not match original bytes")
	}
	if _, err := os.Stat(copiedTpl); !os.IsNotExist(err) {
		t.Fatalf("rollback should have removed copied template, err=%v", err)
	}
	if got, err := os.ReadFile(keepTpl); err != nil || string(got) != "keep me" {
		t.Fatalf("rollback damaged pre-existing Go template: err=%v got=%q", err, string(got))
	}
}
