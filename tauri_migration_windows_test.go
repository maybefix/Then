//go:build windows

package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/proofread"
)

func saveMigrationPNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("THEN_STAGE6_SCREENSHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, view.Image()); err != nil {
		t.Fatal(err)
	}
}

func makeTauriMigrationFixture(t *testing.T) (tauriStatePath, libRoot, workPath, ch1Path, ch2Path string) {
	t.Helper()
	tmp := t.TempDir()
	libRoot = filepath.Join(tmp, "わたしの作品集")
	workPath = filepath.Join(libRoot, "海辺の記録")
	if err := os.MkdirAll(filepath.Join(libRoot, ".then"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libRoot, ".then", "library.json"), []byte(`{"schemaVersion":1,"id":"lib-mig","name":"わたしの作品集","projectOrder":["海辺の記録"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workPath, ".then"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workPath, ".then", "project.json"), []byte(`{"schemaVersion":1,"order":{".":["01-序章.md","02-港.md"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ch1Path = filepath.Join(workPath, "01-序章.md")
	ch2Path = filepath.Join(workPath, "02-港.md")
	ch1Text := "# 序章\n\n朝の海風が頬を撫でた。灯台の光はまだ淡く残っている。"
	ch2Text := "# 港の記憶\n\n石畳の坂を下りると、潮の匂いが濃くなった。"
	if err := os.WriteFile(ch1Path, []byte(ch1Text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ch2Path, []byte(ch2Text), 0o644); err != nil {
		t.Fatal(err)
	}

	tauriDir := filepath.Join(tmp, "local.then")
	if err := os.MkdirAll(filepath.Join(tauriDir, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tauriDir, "templates", "プロローグ.md"), []byte("# プロローグ\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tauriStatePath = filepath.Join(tauriDir, "app-state.json")
	payload := map[string]any{
		"lastWorkspacePath": workPath,
		"lastFilePath":      ch2Path,
		"recentWorkspaces": []map[string]any{
			{
				"path":         workPath,
				"name":         "海辺の記録",
				"lastOpenedAt": portalNow.Add(-5 * time.Minute).UnixMilli(),
				"library":      map[string]any{"name": "わたしの作品集", "role": "project"},
			},
			{
				"path":         libRoot,
				"name":         "わたしの作品集",
				"lastOpenedAt": portalNow.Add(-2 * time.Hour).UnixMilli(),
				"library":      map[string]any{"name": "わたしの作品集", "role": "root"},
			},
		},
		"settings": map[string]any{
			"theme":                   "night-library-dark",
			"writingMode":             "vertical-rl",
			"fontSize":                18,
			"lineHeight":              1.9,
			"showLineNumbers":         true,
			"showLineRules":           true,
			"colorizeJapaneseQuotes":  true,
			"documentTabsDisplayMode": "always",
			"sidebarHoverMode":        "both", // Tauri-only, must be stripped
		},
		"documentTabsByWorkspace": map[string]any{
			workspaceTabsKey(workPath): map[string]any{
				"tabs": []map[string]any{
					{"path": ch1Path, "name": "01-序章.md", "activeOutlineLine": nil},
					{"path": ch2Path, "name": "02-港.md", "activeOutlineLine": nil},
				},
				"activeIndex": 1,
				"updatedAt":   portalNow.UnixMilli(),
			},
		},
		"cursorPositions": map[string]any{
			ch2Path: map[string]any{"offset": 10, "length": len([]rune(ch2Text))},
		},
		"proofreadTerms": []map[string]any{
			{"id": "pt-1", "surface": "汐見灯台", "reading": "しおみとうだい", "kind": "place", "policy": "protect", "scope": "global"},
		},
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tauriStatePath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return tauriStatePath, libRoot, workPath, ch1Path, ch2Path
}

func TestTauriMigrationSetupToPortalAndSessionRestore(t *testing.T) {
	tauriStatePath, _, workPath, _, ch2Path := makeTauriMigrationFixture(t)
	tauriHashBefore := sha256File(t, tauriStatePath)

	goStateDir := filepath.Join(t.TempDir(), "ThenNative")
	goStatePath := filepath.Join(goStateDir, "app-state.json")

	a := &application{
		settings:       defaultWritingSettings(),
		theme:          "default",
		fonts:          []string{defaultFontLabel, "Yu Mincho", "Yu Gothic UI"},
		statePath:      goStatePath,
		libraryGate:    true,
		tauriStatePath: func() string { return tauriStatePath },
		clock:          func() time.Time { return portalNow },
		defaultLibraryParent: func() string {
			return filepath.Dir(goStateDir)
		},
	}
	done := make(chan func(), 16)
	a.postFileResult = func(fn func()) { done <- fn }
	drain := func(view *ui.Tester) {
		deadline := time.Now().Add(5 * time.Second)
		for a.busy || len(done) > 0 {
			select {
			case fn := <-done:
				fn()
				view.Frame()
			case <-time.After(10 * time.Millisecond):
				if time.Now().After(deadline) {
					t.Fatal("timed out waiting for async file action")
				}
			}
		}
		view.Frame()
	}
	a.addTab("", document.File{})
	a.startPortal()
	if a.setup == nil {
		t.Fatal("expected first-run setup screen when no library is known")
	}

	view := ui.NewTester(a.view, 960, 680)
	view.Frame()

	// Open migration dialog from the first-run setup screen
	if err := view.Click("Tauri 版から引き継ぐ…"); err != nil {
		t.Fatalf("click migrate from setup: %v", err)
	}
	view.Frame()
	if !a.tauriMigration.open || !view.HasText("Tauri 版のファイルは書き換えません") || !view.HasText("検出済み") {
		t.Fatalf("migration dialog did not open cleanly: open=%v texts=%q", a.tauriMigration.open, view.Texts())
	}
	saveMigrationPNG(t, view, "go-migration-configure-light.png")

	// Execute migration
	if err := view.Click("選んだ項目を引き継ぐ"); err != nil {
		t.Fatalf("click execute migration: %v", err)
	}
	view.Frame()
	if a.tauriMigration.phase != "result" || !view.HasText("Tauri 版からの引き継ぎが完了しました") {
		t.Fatalf("migration result view missing: phase=%q texts=%q", a.tauriMigration.phase, view.Texts())
	}
	if a.theme != "night-library-dark" || a.settings.size != 18 || !a.settings.numbers || !a.settings.lineRules {
		t.Fatalf("live settings not applied: theme=%q size=%v numbers=%v lineRules=%v", a.theme, a.settings.size, a.settings.numbers, a.settings.lineRules)
	}
	saveMigrationPNG(t, view, "go-migration-result-dark-theme.png")

	// Close result -> setup dismissed cleanly -> portal now shows migrated works!
	if err := view.Click("閉じる"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	view.Frame()
	if a.setup != nil || a.portal == nil {
		t.Fatalf("expected transition from setup to portal: setup=%v portal=%v", a.setup != nil, a.portal != nil)
	}
	if !view.HasText("海辺の記録") || !view.HasText("わたしの作品集") {
		t.Fatalf("portal missing migrated workspaces: %q", view.Texts())
	}
	saveMigrationPNG(t, view, "go-migration-portal-after.png")

	// Continue from portal -> opens work and restores Tauri tabs + cursor position!
	if err := view.Click("前回の執筆を続ける 海辺の記録"); err != nil {
		t.Fatalf("click continue: %v", err)
	}
	drain(view)
	if a.project == nil || !samePath(a.project.Path, workPath) {
		t.Fatalf("work not opened: %+v", a.project)
	}
	if len(a.visibleTabs()) != 2 || a.active == nil || !samePath(a.active.file.Path, ch2Path) {
		t.Fatalf("tabs not restored from Tauri: count=%d active=%v", len(a.visibleTabs()), a.active)
	}
	if got := a.active.editor.Selection().Caret(); got != 10 {
		t.Fatalf("cursor position not restored from Tauri: got %d want 10", got)
	}

	// Check global proofread dictionary & template copied
	if len(a.proofread.globalTerms) != 1 || a.proofread.globalTerms[0].Surface != "汐見灯台" {
		t.Fatalf("global proofread terms not loaded: %+v", a.proofread.globalTerms)
	}
	if _, err := os.Stat(filepath.Join(goStateDir, "templates", "プロローグ.md")); err != nil {
		t.Fatalf("template not copied: %v", err)
	}

	// Verify Tauri-only key was NOT persisted to Go's app-state.json
	goSaved, err := os.ReadFile(goStatePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(goSaved) == "" || len(goSaved) < 10 {
		t.Fatal("Go app-state.json empty")
	}
	var rawGo map[string]json.RawMessage
	if err := json.Unmarshal(goSaved, &rawGo); err != nil {
		t.Fatal(err)
	}
	var rawSettings map[string]json.RawMessage
	if err := json.Unmarshal(rawGo["settings"], &rawSettings); err != nil {
		t.Fatal(err)
	}
	if _, leaked := rawSettings["sidebarHoverMode"]; leaked {
		t.Fatal("Tauri-only sidebarHoverMode leaked into Go app-state.json")
	}

	// Strictly read-only on Tauri source file
	if sha256File(t, tauriStatePath) != tauriHashBefore {
		t.Fatal("Tauri source file was modified")
	}
}

func TestTauriMigrationSettingsEntryRollbackAndNarrowPalette(t *testing.T) {
	tauriStatePath, _, workPath, _, _ := makeTauriMigrationFixture(t)
	goStateDir := filepath.Join(t.TempDir(), "ThenNative")
	goStatePath := filepath.Join(goStateDir, "app-state.json")
	if err := os.MkdirAll(goStateDir, 0o755); err != nil {
		t.Fatal(err)
	}

	initial := appState{
		WritingMode:       writingVertical,
		LastWorkspacePath: workPath,
		RecentWorkspaces:  []workspaceRecord{{Path: workPath, Name: "既存の作品", LastOpenedAt: portalNow.Add(-time.Hour).UnixMilli()}},
		ProofreadTerms:    []proofread.Term{{ID: "g1", Surface: "既存語", Kind: proofread.TermKindTerm, Policy: proofread.TermPolicyProtect, Scope: proofread.TermScopeGlobal}},
	}
	initial.setSetting("theme", "default")
	initial.setSetting("fontSize", 15.0)
	origBytes, err := json.MarshalIndent(initial, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goStatePath, origBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	loaded, err := loadAppState(goStatePath)
	if err != nil {
		t.Fatal(err)
	}
	a := &application{
		settings:       defaultWritingSettings(),
		theme:          "default",
		fonts:          []string{defaultFontLabel, "Yu Mincho"},
		statePath:      goStatePath,
		state:          loaded,
		tauriStatePath: func() string { return tauriStatePath },
		clock:          func() time.Time { return portalNow },
	}
	a.postFileResult = func(fn func()) { fn() }
	a.applyStartupState()
	a.addTab("原稿の本文です。", document.File{})

	view := ui.NewTester(a.view, 960, 680)
	view.Frame()

	// Entry via Settings -> 起動とツール
	a.openSettings()
	view.Frame()
	if err := view.Click("起動とツール"); err != nil {
		t.Fatalf("click startup & tools settings tab: %v", err)
	}
	view.Frame()
	if !view.HasText("Tauri 版 Then からの引き継ぎ") {
		t.Fatalf("file settings lacks migration section: %q", view.Texts())
	}
	// Scroll settings pane down so the migration button is visible inside the viewport.
	view.Scroll(ui.Point{X: 560, Y: 360}, 0, 240)
	view.Frame()
	saveMigrationPNG(t, view, "go-settings-file-migration-entry.png")

	if err := view.Click("Tauri 版から引き継ぐ…"); err != nil {
		t.Fatalf("click migrate in settings: %v", err)
	}
	view.Frame()
	if !a.tauriMigration.open || a.settingsOpen {
		t.Fatalf("expected migration open and settings paused")
	}

	if err := view.Click("選んだ項目を引き継ぐ"); err != nil {
		t.Fatalf("execute migration: %v", err)
	}
	view.Frame()
	if a.theme != "night-library-dark" || a.tauriMigration.result == nil || a.tauriMigration.result.BackupPath == "" {
		t.Fatalf("expected dark theme and backup file")
	}

	// Roll back from result screen
	if err := view.Click("取り込み前の状態に戻す"); err != nil {
		t.Fatalf("click rollback: %v", err)
	}
	view.Frame()
	if !a.tauriMigration.result.RolledBack || a.theme != "default" || a.settings.size != 15 {
		t.Fatalf("rollback failed: rolledBack=%v theme=%q size=%v", a.tauriMigration.result.RolledBack, a.theme, a.settings.size)
	}
	saveMigrationPNG(t, view, "go-migration-rolled-back.png")

	if err := view.Click("閉じる"); err != nil {
		t.Fatalf("close after rollback: %v", err)
	}
	view.Frame()
	if !a.settingsOpen {
		t.Fatal("closing migration opened from settings did not return to settings")
	}
	a.settingsOpen = false
	view.Frame()

	// Entry via Command Palette at narrow 540x520
	narrow := ui.NewTester(a.view, 540, 520)
	narrow.Frame()
	narrow.Key(ui.Cmd, ui.KeyP)
	narrow.Type("Tauri")
	narrow.Frame()
	if err := narrow.Click("Tauri 版 Then から引き継ぐ…"); err != nil {
		t.Fatalf("click palette migration command: %v", err)
	}
	narrow.Frame()
	if !a.tauriMigration.open {
		t.Fatal("command palette did not open migration dialog")
	}
	saveMigrationPNG(t, narrow, "go-migration-narrow.png")
}
