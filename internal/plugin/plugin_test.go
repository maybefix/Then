package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type expectedAnchor struct {
	ID            string `json:"id"`
	PluginID      string `json:"pluginId"`
	DocumentPath  string `json:"documentPath"`
	From          int    `json:"from"`
	To            int    `json:"to"`
	SelectedText  string `json:"selectedText"`
	ContextBefore string `json:"contextBefore"`
	ContextAfter  string `json:"contextAfter"`
}

func stripAnchor(a Anchor) expectedAnchor {
	return expectedAnchor{
		ID:            a.ID,
		PluginID:      a.PluginID,
		DocumentPath:  a.DocumentPath,
		From:          a.From,
		To:            a.To,
		SelectedText:  a.SelectedText,
		ContextBefore: a.ContextBefore,
		ContextAfter:  a.ContextAfter,
	}
}

func toAnchor(e expectedAnchor) Anchor {
	return Anchor{
		ID:            e.ID,
		PluginID:      e.PluginID,
		DocumentPath:  e.DocumentPath,
		From:          e.From,
		To:            e.To,
		SelectedText:  e.SelectedText,
		ContextBefore: e.ContextBefore,
		ContextAfter:  e.ContextAfter,
	}
}

func TestPluginCoreMatchesTauri6b8766b(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tauri_plugin_expected.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fx struct {
		TextChangeCases []struct {
			Name     string     `json:"name"`
			Prev     string     `json:"prev"`
			Next     string     `json:"next"`
			Expected TextChange `json:"expected"`
		} `json:"textChangeCases"`
		CreatedAnchor expectedAnchor `json:"createdAnchor"`
		CaretAnchor   expectedAnchor `json:"caretAnchor"`
		MappedBefore  struct {
			Previous string           `json:"previous"`
			Next     string           `json:"next"`
			Changed  bool             `json:"changed"`
			Change   TextChange       `json:"change"`
			Anchors  []expectedAnchor `json:"anchors"`
		} `json:"mappedBefore"`
		MappedInside struct {
			Previous string           `json:"previous"`
			Next     string           `json:"next"`
			Changed  bool             `json:"changed"`
			Change   TextChange       `json:"change"`
			Anchors  []expectedAnchor `json:"anchors"`
		} `json:"mappedInside"`
		ResolveCases []struct {
			Name     string          `json:"name"`
			Anchor   expectedAnchor  `json:"anchor"`
			Text     string          `json:"text"`
			Expected *expectedAnchor `json:"expected"`
		} `json:"resolveCases"`
		KeybindingCases []struct {
			Binding string `json:"binding"`
			Valid   bool   `json:"valid"`
		} `json:"keybindingCases"`
		DocPathCases []struct {
			Root     string  `json:"root"`
			Abs      string  `json:"abs"`
			Expected *string `json:"expected"`
		} `json:"docPathCases"`
		MethodPermCases []struct {
			Method   string  `json:"method"`
			Expected *string `json:"expected"`
		} `json:"methodPermCases"`
		IconCases []struct {
			Name  string   `json:"name"`
			Input any      `json:"input"`
			OK    bool     `json:"ok"`
			Paths []string `json:"paths"`
		} `json:"iconCases"`
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	for _, tc := range fx.TextChangeCases {
		got := ComputeTextChange(tc.Prev, tc.Next)
		if got != tc.Expected {
			t.Errorf("ComputeTextChange(%s) = %+v, want %+v", tc.Name, got, tc.Expected)
		}
	}

	baseText := fx.MappedBefore.Previous
	gotCreated := CreateAnchor("a-1", "example.selection-notes", "chapter/one.txt", fx.CreatedAnchor.From, fx.CreatedAnchor.To, baseText, 100)
	if stripAnchor(gotCreated) != fx.CreatedAnchor {
		t.Errorf("CreateAnchor = %+v, want %+v", stripAnchor(gotCreated), fx.CreatedAnchor)
	}
	gotCaret := CreateAnchor("a-caret", "example.selection-notes", "chapter/one.txt", fx.CaretAnchor.From, fx.CaretAnchor.To, baseText, 100)
	if stripAnchor(gotCaret) != fx.CaretAnchor {
		t.Errorf("CreateAnchor(caret) = %+v, want %+v", stripAnchor(gotCaret), fx.CaretAnchor)
	}
	otherAnchor := CreateAnchor("a-other", "example.selection-notes", "chapter/two.txt", 0, 2, "別の章です。", 100)

	gotMapped, gotChange, gotChanged := MapAnchorsThroughTextChange(
		[]Anchor{gotCreated, gotCaret, otherAnchor},
		"chapter/one.txt",
		fx.MappedBefore.Previous,
		fx.MappedBefore.Next,
		200,
	)
	if gotChanged != fx.MappedBefore.Changed || gotChange != fx.MappedBefore.Change {
		t.Errorf("MapAnchors(before) changed=%v change=%+v, want %v %+v", gotChanged, gotChange, fx.MappedBefore.Changed, fx.MappedBefore.Change)
	}
	for i, want := range fx.MappedBefore.Anchors {
		if stripAnchor(gotMapped[i]) != want {
			t.Errorf("MapAnchors(before)[%d] = %+v, want %+v", i, stripAnchor(gotMapped[i]), want)
		}
	}

	gotMappedIn, gotChangeIn, gotChangedIn := MapAnchorsThroughTextChange(
		[]Anchor{gotCreated},
		"chapter/one.txt",
		fx.MappedInside.Previous,
		fx.MappedInside.Next,
		200,
	)
	if gotChangedIn != fx.MappedInside.Changed || gotChangeIn != fx.MappedInside.Change {
		t.Errorf("MapAnchors(inside) changed=%v change=%+v, want %v %+v", gotChangedIn, gotChangeIn, fx.MappedInside.Changed, fx.MappedInside.Change)
	}
	if stripAnchor(gotMappedIn[0]) != fx.MappedInside.Anchors[0] {
		t.Errorf("MapAnchors(inside)[0] = %+v, want %+v", stripAnchor(gotMappedIn[0]), fx.MappedInside.Anchors[0])
	}

	for _, rc := range fx.ResolveCases {
		got := ResolveAnchor(toAnchor(rc.Anchor), rc.Text, 300)
		if rc.Expected == nil {
			if got != nil {
				t.Errorf("ResolveAnchor(%s) = %+v, want nil", rc.Name, stripAnchor(*got))
			}
			continue
		}
		if got == nil {
			t.Errorf("ResolveAnchor(%s) = nil, want %+v", rc.Name, *rc.Expected)
			continue
		}
		if stripAnchor(*got) != *rc.Expected {
			t.Errorf("ResolveAnchor(%s) = %+v, want %+v", rc.Name, stripAnchor(*got), *rc.Expected)
		}
	}

	for _, kc := range fx.KeybindingCases {
		got := IsValidKeybinding(kc.Binding)
		if got != kc.Valid {
			t.Errorf("IsValidKeybinding(%q) = %v, want %v", kc.Binding, got, kc.Valid)
		}
	}

	for _, dc := range fx.DocPathCases {
		got, ok := DocumentPath(dc.Root, dc.Abs)
		if dc.Expected == nil {
			if ok {
				t.Errorf("DocumentPath(%q, %q) = %q, want not-ok", dc.Root, dc.Abs, got)
			}
			continue
		}
		if !ok || got != *dc.Expected {
			t.Errorf("DocumentPath(%q, %q) = (%q, %v), want (%q, true)", dc.Root, dc.Abs, got, ok, *dc.Expected)
		}
	}

	for _, mc := range fx.MethodPermCases {
		got := PermissionForMethod(mc.Method)
		want := ""
		if mc.Expected != nil {
			want = *mc.Expected
		}
		if string(got) != want {
			t.Errorf("PermissionForMethod(%q) = %q, want %q", mc.Method, got, want)
		}
	}

	for _, ic := range fx.IconCases {
		got, err := ParseViewIcon(ic.Input)
		if ic.OK {
			if err != nil {
				t.Errorf("ParseViewIcon(%s) error = %v, want ok", ic.Name, err)
			} else if !reflect.DeepEqual(got.Paths, ic.Paths) {
				t.Errorf("ParseViewIcon(%s) paths = %v, want %v", ic.Name, got.Paths, ic.Paths)
			}
		} else if err == nil {
			t.Errorf("ParseViewIcon(%s) succeeded (%+v), want error", ic.Name, got)
		}
	}
}

func TestInstallListUninstallAndStoragePreservation(t *testing.T) {
	pluginsRoot := t.TempDir()
	projectRoot := t.TempDir()

	// Install the real Tauri 6b8766b sample plugins (Selection Notes and Ticket).
	sampleDirs := []string{
		filepath.Join("..", "..", ".tmp", "tauri-6b8766b-read", "docs", "plugin-example"),
		filepath.Join("..", "..", ".tmp", "tauri-6b8766b-read", "docs", "ticket"),
	}
	for _, dir := range sampleDirs {
		if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
			t.Skipf("fixed Tauri sample plugin missing: %s", dir)
		}
		cand, err := InspectPluginDir(dir)
		if err != nil {
			t.Fatalf("InspectPluginDir(%s): %v", dir, err)
		}
		installed, err := InstallPlugin(pluginsRoot, cand.SourcePath, cand.Manifest)
		if err != nil {
			t.Fatalf("InstallPlugin(%s): %v", cand.Manifest.ID, err)
		}
		if installed.Manifest.ID != cand.Manifest.ID || len(installed.Source) == 0 {
			t.Fatalf("unexpected installed plugin: %+v", installed.Manifest)
		}
		// Duplicate install must be rejected.
		if _, err := InstallPlugin(pluginsRoot, cand.SourcePath, cand.Manifest); err == nil {
			t.Fatalf("duplicate install of %s must fail", cand.Manifest.ID)
		}
	}

	listed, err := ListInstalledPlugins(pluginsRoot)
	if err != nil {
		t.Fatalf("ListInstalledPlugins: %v", err)
	}
	if len(listed.Errors) != 0 || len(listed.Plugins) != 2 {
		t.Fatalf("listed = %d plugins, errors = %v", len(listed.Plugins), listed.Errors)
	}
	// Sorted alphabetically by name: Selection Notes < Ticket.
	if listed.Plugins[0].Manifest.Name != "Selection Notes" || listed.Plugins[1].Manifest.Name != "Ticket" {
		t.Fatalf("unexpected plugin order: %s, %s", listed.Plugins[0].Manifest.Name, listed.Plugins[1].Manifest.Name)
	}

	// Write project storage and anchors, then uninstall plugin and confirm project data survives.
	if err := SaveProjectData(projectRoot, "example.selection-notes", map[string]any{"selectionNotes.v1": []any{"n1"}}); err != nil {
		t.Fatalf("SaveProjectData: %v", err)
	}
	a := CreateAnchor("anc-1", "example.selection-notes", "chapter/one.txt", 0, 2, "冒頭文", 1234)
	if err := SaveAnchors(projectRoot, AnchorStore{Version: 1, Anchors: []Anchor{a}}); err != nil {
		t.Fatalf("SaveAnchors: %v", err)
	}

	if err := UninstallPlugin(pluginsRoot, "example.selection-notes"); err != nil {
		t.Fatalf("UninstallPlugin: %v", err)
	}
	listed2, err := ListInstalledPlugins(pluginsRoot)
	if err != nil || len(listed2.Plugins) != 1 || listed2.Plugins[0].Manifest.ID != "example.todo-board" {
		t.Fatalf("after uninstall: %+v, err=%v", listed2, err)
	}

	// Project data and anchors must still exist for reinstallation.
	data, err := LoadProjectData(projectRoot, "example.selection-notes")
	if err != nil || len(data) != 1 {
		t.Fatalf("project data must survive uninstall: data=%+v err=%v", data, err)
	}
	store, err := LoadAnchors(projectRoot)
	if err != nil || store == nil || len(store.Anchors) != 1 || store.Anchors[0].ID != "anc-1" {
		t.Fatalf("anchors must survive uninstall: store=%+v err=%v", store, err)
	}

	// Retarget anchors across case-insensitive file/folder rename.
	retargeted, changed := RetargetAnchors(store.Anchors, "CHAPTER/ONE.TXT", "part1/intro.txt", 5000)
	if !changed || retargeted[0].DocumentPath != "part1/intro.txt" {
		t.Fatalf("RetargetAnchors failed: changed=%v anchors=%+v", changed, retargeted)
	}

	// Unreadable / unsupported anchor store version must fail cleanly.
	anchorsPath, _ := AnchorsPath(projectRoot)
	if err := os.WriteFile(anchorsPath, []byte(`{"version":2,"anchors":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAnchors(projectRoot); err == nil {
		t.Fatal("version 2 anchors.json must error")
	}
}

func TestManifestValidationAndRuntimeSecurity(t *testing.T) {
	badDir := t.TempDir()
	// Manifest missing icon -> InspectPluginDir must reject.
	if err := os.WriteFile(filepath.Join(badDir, "manifest.json"), []byte(`{
		"schemaVersion": 1,
		"id": "example.no-icon",
		"name": "No Icon",
		"version": "1.0.0",
		"main": "main.js",
		"permissions": []
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(badDir, "main.js"), []byte(`console.log(1);`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectPluginDir(badDir); err == nil {
		t.Fatal("manifest without icon must be rejected on inspect/install")
	}
	// Pre-release plugin without icon still loads from already-installed directory.
	if _, err := LoadPluginFromDir(badDir); err != nil {
		t.Fatalf("LoadPluginFromDir should allow missing icon for pre-release compat: %v", err)
	}

	// Tampered manifest after approval must be rejected by InstallPlugin.
	validDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(validDir, "manifest.json"), []byte(`{
		"schemaVersion": 1,
		"id": "example.tamper",
		"name": "Tamper",
		"version": "1.0.0",
		"main": "main.js",
		"icon": {"paths": ["M0 0h10"]},
		"permissions": ["views"]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(validDir, "main.js"), []byte(`;`), 0o644); err != nil {
		t.Fatal(err)
	}
	cand, err := InspectPluginDir(validDir)
	if err != nil {
		t.Fatal(err)
	}
	cand.Manifest.Permissions = append(cand.Manifest.Permissions, PermStorage)
	if _, err := InstallPlugin(t.TempDir(), validDir, cand.Manifest); err == nil {
		t.Fatal("InstallPlugin must reject when manifest changed after approval")
	}
}

func TestUTF16RuneOffsetConversions(t *testing.T) {
	s := "A🚀B\nあ🌟い"
	// UTF-16: A(0), 🚀(1,2), B(3), \n(4), あ(5), 🌟(6,7), い(8)
	if got := RuneOffsetToUTF16(s, 0); got != 0 {
		t.Errorf("rune 0 -> %d", got)
	}
	if got := RuneOffsetToUTF16(s, 2); got != 3 { // A + 🚀 = 3 UTF-16 units
		t.Errorf("rune 2 -> %d, want 3", got)
	}
	if got := UTF16OffsetToRune(s, 3); got != 2 {
		t.Errorf("utf16 3 -> %d, want 2", got)
	}
	if got := UTF16OffsetToRune(s, 8); got != 6 { // A(1)+🚀(1)+B(1)+\n(1)+あ(1)+🌟(1) = 6 runes
		t.Errorf("utf16 8 -> %d, want 6", got)
	}
	if got := UTF16LineNumber(s, 3); got != 1 {
		t.Errorf("line at 3 = %d, want 1", got)
	}
	if got := UTF16LineNumber(s, 5); got != 2 {
		t.Errorf("line at 5 = %d, want 2", got)
	}
}
