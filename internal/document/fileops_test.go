package document

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const fileOpsConfig = `{"schemaVersion":1,"order":{".":["海辺の記録.md","10-本文"],"10-本文":["02-岬.md","01-前半"]},"materialsFolder":"資料","qaUnknown":{"keep":true},"fileProgress":{"10-本文/02-岬.md":{"status":"draft","updatedAt":1}}}`

func fileOpsFixture(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "海辺の試料作品")
	for path, body := range map[string]string{
		".then/project.json": fileOpsConfig, "海辺の記録.md": "\uFEFF---\r\nunknown: 1\r\n---\r\n本文\r\n",
		"10-本文/02-岬.md": "# 岬\n", "10-本文/03-港.md": "# 港\n", "10-本文/01-前半/01-出航.txt": "出航\n",
		"00-序章.TXT": "序章\n", "資料/メモ.md": "メモ\n", "20-空き/.keep": "",
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func readConfig(t *testing.T, root string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".then", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	return config
}

func orderOf(t *testing.T, root string) map[string][]string {
	t.Helper()
	raw, _ := json.Marshal(readConfig(t, root)["order"])
	var order map[string][]string
	_ = json.Unmarshal(raw, &order)
	return order
}

func TestCreateEntries(t *testing.T) {
	root := fileOpsFixture(t)
	body := filepath.Join(root, "10-本文")
	first, err := CreateTextFile(body, "新規ノート.txt")
	if err != nil || filepath.Base(first) != "新規ノート.txt" {
		t.Fatal(first, err)
	}
	second, err := CreateTextFile(body, "新規ノート.txt")
	if err != nil || filepath.Base(second) != "新規ノート-2.txt" {
		t.Fatal(second, err)
	}
	if data, _ := os.ReadFile(second); string(data) != "# 新規ノート-2\n" {
		t.Fatalf("%q", data)
	}
	if path, err := CreateTextFile(root, "灯台"); err != nil || filepath.Base(path) != "灯台.txt" {
		t.Fatal(path, err)
	}
	if _, err := CreateTextFile(root, "章/一"); err == nil {
		t.Fatal("invalid name accepted")
	}
	if _, err := CreateFolder(root, "新規フォルダー"); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateFolder(root, "新規フォルダー"); err == nil {
		t.Fatal("duplicate folder accepted")
	}
	if _, err := CreateFolder(root, "a:b"); err == nil {
		t.Fatal("invalid folder accepted")
	}
	if !reflect.DeepEqual(orderOf(t, root), map[string][]string{".": {"海辺の記録.md", "10-本文"}, "10-本文": {"02-岬.md", "01-前半"}}) {
		t.Fatal("create changed the order")
	}
}

func TestRenameKeepsConfig(t *testing.T) {
	root := fileOpsFixture(t)
	if got := WithSourceExtension("04-灯台", "02-岬.md"); got != "04-灯台.md" {
		t.Fatal(got)
	}
	cape := filepath.Join(root, "10-本文", "02-岬.md")
	next, err := RenameEntry(root, cape, "04-灯台.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(next); err != nil {
		t.Fatal(err)
	}
	config := readConfig(t, root)
	if config["qaUnknown"] == nil || config["materialsFolder"] != "資料" || config["revision"] != float64(1) {
		t.Fatalf("fields lost: %v", config)
	}
	if progress := config["fileProgress"].(map[string]any); progress["10-本文/04-灯台.md"] == nil || len(progress) != 1 {
		t.Fatalf("progress not retargeted: %v", progress)
	}
	if got := orderOf(t, root)["10-本文"]; !reflect.DeepEqual(got, []string{"04-灯台.md", "01-前半"}) {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(root, ".then", "project.json.bak")); err != nil {
		t.Fatal("no backup", err)
	}
	if _, err := RenameEntry(root, next, "03-港.md"); err == nil {
		t.Fatal("collision accepted")
	}
	folder, err := RenameEntry(root, filepath.Join(root, "10-本文"), "10-本編")
	if err != nil {
		t.Fatal(err)
	}
	order := orderOf(t, root)
	if !reflect.DeepEqual(order["."], []string{"海辺の記録.md", "10-本編"}) || order["10-本編"] == nil || order["10-本文"] != nil {
		t.Fatal(order)
	}
	if _, err := RenameEntry(root, filepath.Join(root, "資料"), "素材"); err != nil {
		t.Fatal(err)
	}
	if readConfig(t, root)["materialsFolder"] != "素材" {
		t.Fatal("materialsFolder not renamed")
	}
	_ = folder
}

func TestRenameRollsBackWhenConfigFails(t *testing.T) {
	root := fileOpsFixture(t)
	before, _ := os.ReadFile(filepath.Join(root, ".then", "project.json"))
	defer func(w func(string, []byte) error) { writeProjectConfig = w }(writeProjectConfig)
	writeProjectConfig = func(string, []byte) error { return errors.New("disk full") }
	cape := filepath.Join(root, "10-本文", "02-岬.md")
	if _, err := RenameEntry(root, cape, "04-灯台"); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatal(err)
	}
	if _, err := os.Stat(cape); err != nil {
		t.Fatal("not rolled back", err)
	}
	after, _ := os.ReadFile(filepath.Join(root, ".then", "project.json"))
	if string(before) != string(after) {
		t.Fatal("config changed")
	}
	// The rollback itself fails: the error names where the file is now.
	five := filepath.Join(root, "10-本文", "05.md")
	os.WriteFile(five, []byte("五\n"), 0o644)
	writeProjectConfig = func(string, []byte) error {
		_ = os.WriteFile(five, []byte("blocker"), 0o644) // occupies the old name
		return errors.New("disk full")
	}
	_, err := RenameEntry(root, five, "06")
	var entryErr *EntryError
	if !errors.As(err, &entryErr) || !strings.Contains(entryErr.Leftover, filepath.Join(root, "10-本文", "06.txt")) {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "10-本文", "06.txt")); string(data) != "五\n" {
		t.Fatal("manuscript lost")
	}
}

func TestMoveAndReorder(t *testing.T) {
	root := fileOpsFixture(t)
	cape := filepath.Join(root, "10-本文", "02-岬.md")
	empty := filepath.Join(root, "20-空き")
	moved, err := MoveEntry(root, cape, empty, "", "")
	if err != nil || moved != filepath.Join(empty, "02-岬.md") {
		t.Fatal(moved, err)
	}
	order := orderOf(t, root)
	if !reflect.DeepEqual(order["10-本文"], []string{"01-前半", "03-港.md"}) || !reflect.DeepEqual(order["20-空き"], []string{"02-岬.md"}) {
		t.Fatal(order)
	}
	if readConfig(t, root)["qaUnknown"] == nil {
		t.Fatal("unknown field lost")
	}
	if err := Reorder(root, filepath.Join(root, "00-序章.TXT"), filepath.Join(root, "海辺の記録.md"), "before"); err != nil {
		t.Fatal(err)
	}
	if got := orderOf(t, root)["."]; !reflect.DeepEqual(got, []string{"00-序章.TXT", "海辺の記録.md", "10-本文", "20-空き", "資料"}) {
		t.Fatal(got)
	}
	port := filepath.Join(root, "10-本文", "03-港.md")
	if _, err := MoveEntry(root, port, root, filepath.Join(root, "海辺の記録.md"), "after"); err != nil {
		t.Fatal(err)
	}
	if got := orderOf(t, root)["."]; !reflect.DeepEqual(got, []string{"00-序章.TXT", "海辺の記録.md", "03-港.md", "10-本文", "20-空き", "資料"}) {
		t.Fatal(got)
	}
	body := filepath.Join(root, "10-本文")
	if _, err := MoveEntry(root, body, filepath.Join(body, "01-前半"), "", ""); err == nil {
		t.Fatal("moved into itself")
	}
	os.WriteFile(filepath.Join(body, "00-序章.TXT"), []byte("x"), 0o644)
	if _, err := MoveEntry(root, filepath.Join(root, "00-序章.TXT"), body, "", ""); err == nil {
		t.Fatal("collision accepted")
	}
	if _, err := MoveEntry(root, filepath.Join(body, "01-前半"), empty, "", ""); err != nil {
		t.Fatal(err)
	}
	if order := orderOf(t, root); order["10-本文/01-前半"] != nil {
		t.Fatal("old folder key kept", order)
	}
	// A failed config write puts the entry back.
	defer func(w func(string, []byte) error) { writeProjectConfig = w }(writeProjectConfig)
	writeProjectConfig = func(string, []byte) error { return errors.New("locked") }
	if _, err := MoveEntry(root, filepath.Join(empty, "02-岬.md"), body, "", ""); err == nil {
		t.Fatal("failure not reported")
	}
	if _, err := os.Stat(filepath.Join(empty, "02-岬.md")); err != nil {
		t.Fatal("not rolled back")
	}
}

func TestTrashEntry(t *testing.T) {
	root := fileOpsFixture(t)
	defer func(f func(string) error) { systemTrash = f }(systemTrash)
	systemTrash = func(string) error { return errors.New("no recycle bin") }
	plan, err := PlanDelete(root, filepath.Join(root, "10-本文"))
	if err != nil || !plan.Folder || plan.TextFiles != 3 || plan.Folders != 1 {
		t.Fatalf("%+v %v", plan, err)
	}
	if _, err := PlanDelete(root, filepath.Join(root, ".then", "project.json")); err == nil {
		t.Fatal(".then accepted")
	}
	trash := filepath.Join(t.TempDir(), "trash")
	result, err := TrashEntry(root, filepath.Join(root, "10-本文"), trash)
	if err != nil || result.System || !strings.HasPrefix(result.AppTrash, trash) {
		t.Fatal(result, err)
	}
	if data, err := os.ReadFile(filepath.Join(result.AppTrash, "02-岬.md")); err != nil || string(data) != "# 岬\n" {
		t.Fatal("trash lost the file", err)
	}
	order := orderOf(t, root)
	if !reflect.DeepEqual(order["."], []string{"海辺の記録.md"}) || order["10-本文"] != nil {
		t.Fatal(order)
	}
	if progress := readConfig(t, root)["fileProgress"].(map[string]any); len(progress) != 0 {
		t.Fatal(progress)
	}
	systemTrash = func(path string) error { return os.Rename(path, filepath.Join(trash, "system-"+filepath.Base(path))) }
	result, err = TrashEntry(root, filepath.Join(root, "00-序章.TXT"), trash)
	if err != nil || !result.System {
		t.Fatal(result, err)
	}
}

func TestStaleImports(t *testing.T) {
	library := t.TempDir()
	if stale, err := StaleImports(library); err != nil || len(stale) != 0 {
		t.Fatal(stale, err)
	}
	copy := filepath.Join(library, ".then", "importing", "import-1")
	os.MkdirAll(copy, 0o755)
	os.WriteFile(filepath.Join(copy, "a.md"), []byte("a"), 0o644)
	stale, err := StaleImports(library)
	if err != nil || len(stale) != 1 || stale[0] != copy {
		t.Fatal(stale, err)
	}
	defer func(f func(string) error) { systemTrash = f }(systemTrash)
	systemTrash = func(string) error { return errors.New("no recycle bin") }
	trash := filepath.Join(t.TempDir(), "trash")
	result, err := DiscardStaleImports(library, trash)
	if err != nil || result.AppTrash == "" {
		t.Fatal(result, err)
	}
	if _, err := os.Stat(filepath.Join(library, ".then", "importing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("importing kept")
	}
	if _, err := os.Stat(filepath.Join(result.AppTrash, "import-1", "a.md")); err != nil {
		t.Fatal("copy not in trash")
	}
}

func TestMaterialsFolderCreateAndSet(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".then/project.json": `{"schemaVersion":1,"order":{".":["本編.md"]},"qaUnknown":{"keep":true}}`,
		"本編.md":              "# 本編\n",
		"第一章/場面.md":          "# 場面\n",
		"既存フォルダー/メモ.md":      "# メモ\n",
	})

	// Existing folder with same name is rejected (not silently adopted).
	if _, err := CreateMaterialsFolder(root, "既存フォルダー"); !errors.Is(err, ErrFolderAlreadyExists) {
		t.Fatalf("expected ErrFolderAlreadyExists, got %v", err)
	}
	if _, ok := readConfig(t, root)["materialsFolder"]; ok {
		t.Fatal("failed create wrote materialsFolder")
	}

	// Invalid names are rejected.
	for _, bad := range []string{"", "  ", ".then", ".brew", "a/b", "a:b", ".."} {
		if _, err := CreateMaterialsFolder(root, bad); !errors.Is(err, ErrInvalidMaterialsFolder) {
			t.Fatalf("bad name %q: got %v", bad, err)
		}
	}

	// Create materials folder and preserve existing keys.
	created, err := CreateMaterialsFolder(root, "資料")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(created); err != nil || !info.IsDir() {
		t.Fatalf("created folder missing: %v", err)
	}
	cfg := readConfig(t, root)
	if cfg["materialsFolder"] != "資料" || cfg["qaUnknown"] == nil {
		t.Fatalf("unexpected project.json: %v", cfg)
	}
	proj, err := ReadProject(root)
	if err != nil || proj.Materials == nil || proj.Materials.Name != "資料" {
		t.Fatalf("ReadProject after create: %+v, %v", proj, err)
	}

	// Second creation is rejected while the first exists.
	if _, err := CreateMaterialsFolder(root, "素材2"); !errors.Is(err, ErrMaterialsFolderExists) {
		t.Fatalf("expected ErrMaterialsFolderExists, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "素材2")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("rejected second materials folder left directory on disk")
	}

	// Recorded but missing materials folder can be replaced.
	if err := os.Remove(created); err != nil {
		t.Fatal(err)
	}
	// Nested folder cannot be adopted.
	if err := SetMaterialsFolder(root, filepath.Join(root, "第一章", "場面.md")); err == nil {
		t.Fatal("accepted file for SetMaterialsFolder")
	}
	nested := filepath.Join(root, "第一章", "入れ子")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := SetMaterialsFolder(root, nested); err == nil {
		t.Fatal("accepted nested folder for SetMaterialsFolder")
	}
	// Immediate child folder can be adopted.
	if err := SetMaterialsFolder(root, filepath.Join(root, "既存フォルダー")); err != nil {
		t.Fatal(err)
	}
	if readConfig(t, root)["materialsFolder"] != "既存フォルダー" {
		t.Fatalf("materialsFolder not updated: %v", readConfig(t, root))
	}
	// Once adopted, another SetMaterialsFolder is rejected.
	if err := SetMaterialsFolder(root, filepath.Join(root, "第一章")); !errors.Is(err, ErrMaterialsFolderExists) {
		t.Fatalf("expected ErrMaterialsFolderExists on second adopt, got %v", err)
	}
}
