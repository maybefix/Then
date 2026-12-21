package document

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func hashTree(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if entry.IsDir() {
			out[rel+"/"] = [32]byte{}
			return nil
		}
		data, err := os.ReadFile(path)
		out[rel] = sha256.Sum256(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The fixture mirrors .tmp/portal/probe-portal.mjs used against Tauri.
func importFixture(t *testing.T) (library, outside string) {
	base := t.TempDir()
	library = filepath.Join(base, "試料ライブラリ")
	writeTree(t, library, map[string]string{
		".then/library.json":         `{"schemaVersion":1,"id":"library-qa","name":"試料ライブラリ","projectOrder":["山の試料作品","海辺の試料作品"],"propertyTypes":{"date":"date"},"future":{"keep":[1,2]}}`,
		"港の案内.txt":                   "# 港の案内\nHarbor の入口。\n",
		"山の試料作品/.then/project.json":  `{"schemaVersion":1}`,
		"海辺の試料作品/.then/project.json": `{"schemaVersion":1}`,
		"海辺の試料作品/海辺の記録.md":           "# 海辺の記録\n",
	})
	outside = filepath.Join(base, "外の作品", "単独の試料作品")
	writeTree(t, outside, map[string]string{
		".then/project.json":            `{"schemaVersion":1,"order":{".":["単独.md","章"]},"fileProgress":{"消えた.md":{"status":"draft"}}}`,
		".then/checkpoints/a.json":      `{"createdAt":1}`,
		".then/checkpoints/broken.json": `{`,
		"単独.md":                         "\ufeff---\r\nunknown: [灯台, 7]\r\n---\r\n# 単独\r\nHarbor の外。\r\n",
		"章/二.md":                        "# 二\nHarbor へ。\n",
		"資料/メモ.txt":                     "メモ\n",
		"表紙.png":                        "PNG",
	})
	return library, outside
}

func TestInspectFolder(t *testing.T) {
	library, outside := importFixture(t)
	for _, c := range []struct {
		path, kind, library, project string
	}{
		{library, "library", library, ""},
		{filepath.Join(library, "海辺の試料作品"), "libraryProject", library, filepath.Join(library, "海辺の試料作品")},
		{outside, "project", "", ""},
		{filepath.Dir(outside), "folder", "", ""},
	} {
		got, err := InspectFolder(c.path)
		if err != nil || got.Kind != c.kind || got.LibraryPath != c.library || got.ProjectPath != c.project {
			t.Errorf("InspectFolder(%s) = %+v, %v", c.path, got, err)
		}
	}
	chapter := filepath.Join(library, "海辺の試料作品", "章")
	if err := os.Mkdir(chapter, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, _ := InspectFolder(chapter); got.Kind != "folder" || got.ProjectPath != filepath.Join(library, "海辺の試料作品") {
		t.Errorf("chapter inside a work = %+v", got)
	}
	if _, err := InspectFolder(filepath.Join(outside, "消えた")); err == nil {
		t.Error("a missing folder was inspected")
	}
	if LibraryName(library) != "試料ライブラリ" || LibraryName(outside) != "単独の試料作品" {
		t.Error("unexpected library names")
	}
}

func TestCreateLibraryFolder(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "作成先")
	path, err := CreateLibraryFolder(parent, " 試料の作品集 ")
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(parent, "試料の作品集") || !isLibraryRoot(path) || LibraryName(path) != "試料の作品集" {
		t.Fatalf("created %s", path)
	}
	config, err := readLibraryConfig(path)
	if err != nil || config.SchemaVersion != 1 || !strings.HasPrefix(config.ID, "lib-") || len(config.ProjectOrder) != 0 {
		t.Fatalf("library.json = %+v, %v", config, err)
	}
	_, err = CreateLibraryFolder(parent, "試料の作品集")
	if err == nil || err.Error() != "同じ名前のフォルダーが既にあります: "+path {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := CreateLibraryFolder(path, "内側"); err == nil {
		t.Fatal("a library was created inside a library")
	}
	for _, name := range []string{"", "  ", "a/b", "a:b"} {
		if _, err := CreateLibraryFolder(parent, name); err == nil {
			t.Fatalf("accepted the name %q", name)
		}
	}
}

func TestImportProjectCopiesVerifiesAndOrders(t *testing.T) {
	library, outside := importFixture(t)
	before := hashTree(t, outside)
	report, err := ImportProject(outside, library)
	if err != nil {
		t.Fatal(err)
	}
	copy := filepath.Join(library, "単独の試料作品")
	if report.ProjectPath != copy || report.Name != "単独の試料作品" || report.FileCount != 7 || report.CheckpointCount != 1 {
		t.Fatalf("report %+v", report)
	}
	wantWarnings := []string{"取り込み元で読み込めないチェックポイントが 1 件あります", "進捗ラベルの対象が見つかりません: 消えた.md"}
	if !reflect.DeepEqual(report.Warnings, wantWarnings) {
		t.Fatalf("warnings %q", report.Warnings)
	}
	if !reflect.DeepEqual(hashTree(t, outside), before) {
		t.Fatal("the source folder changed")
	}
	if !reflect.DeepEqual(hashTree(t, copy), before) {
		t.Fatal("the copy differs from the source")
	}
	data, _ := os.ReadFile(filepath.Join(library, ".then", "library.json"))
	const want = "{\n  \"schemaVersion\": 1,\n  \"id\": \"library-qa\",\n  \"name\": \"試料ライブラリ\",\n  \"projectOrder\": [\n" +
		"    \"山の試料作品\",\n    \"海辺の試料作品\",\n    \"単独の試料作品\"\n  ],\n  \"propertyTypes\": {\n    \"date\": \"date\"\n  },\n" +
		"  \"future\": {\n    \"keep\": [\n      1,\n      2\n    ]\n  }\n}"
	if string(data) != want {
		t.Fatalf("library.json:\n%s", data)
	}
	if _, err := os.Stat(filepath.Join(library, ".then", "importing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("staging folder left: %v", err)
	}
	paths, _ := LibraryProjectPaths(library)
	var names []string
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	if !reflect.DeepEqual(names, []string{"山の試料作品", "海辺の試料作品", "単独の試料作品"}) {
		t.Fatalf("library order %q", names)
	}
	project, err := ReadProject(copy)
	if err != nil || project.LibraryRoot != library {
		t.Fatalf("imported work is not a library work: %+v %v", project, err)
	}

	// A second import of the same folder gets Tauri's "(2)" name.
	second, err := ImportProject(outside, library)
	if err != nil || second.Name != "単独の試料作品 (2)" {
		t.Fatalf("second import %+v %v", second, err)
	}
	config, _ := readLibraryConfig(library)
	if got := config.ProjectOrder[len(config.ProjectOrder)-1]; got != "単独の試料作品 (2)" {
		t.Fatalf("projectOrder ends with %q", got)
	}

	// A plain folder becomes a work.
	plain := filepath.Join(filepath.Dir(outside), "ただのフォルダー")
	writeTree(t, plain, map[string]string{"a.txt": "a\n"})
	third, err := ImportProject(plain, library)
	if err != nil || !markerFile(third.ProjectPath, ".then", "project.json") || markerFile(plain, ".then", "project.json") {
		t.Fatalf("plain folder import %+v %v", third, err)
	}
}

func TestImportProjectRejects(t *testing.T) {
	library, outside := importFixture(t)
	for _, c := range []struct{ source, library, message string }{
		{filepath.Join(outside, "なし"), library, "取り込み元のフォルダーがありません"},
		{outside, filepath.Dir(outside), "取り込み先のライブラリがありません"},
		{library, library, "ライブラリは作品として取り込めません"},
		{filepath.Join(library, "海辺の試料作品"), library, "この作品は既にライブラリの中にあります"},
		{filepath.Dir(library), library, "ライブラリの中のフォルダーや、ライブラリを含むフォルダーは取り込めません"},
	} {
		if _, err := ImportProject(c.source, c.library); err == nil || err.Error() != c.message {
			t.Errorf("ImportProject(%s, %s) = %v, want %s", c.source, c.library, err, c.message)
		}
	}
}

func TestImportProjectFailureCleansUp(t *testing.T) {
	library, outside := importFixture(t)
	libraryBefore := hashTree(t, library)
	sourceBefore := hashTree(t, outside)
	failed := errors.New("試料の書き込みエラー")

	importRename = func(string, string) error { return failed }
	_, err := ImportProject(outside, library)
	importRename = os.Rename
	var importErr *ImportError
	if !errors.As(err, &importErr) || importErr.Leftover != "" || !strings.Contains(err.Error(), "試料の書き込みエラー") {
		t.Fatalf("rename failure %v", err)
	}
	if !reflect.DeepEqual(hashTree(t, library), libraryBefore) || !reflect.DeepEqual(hashTree(t, outside), sourceBefore) {
		t.Fatal("a failed rename left files behind")
	}

	importWriteConfig = func(string, []byte) error { return failed }
	_, err = ImportProject(outside, library)
	importWriteConfig = writeFileReplacing
	if !errors.As(err, &importErr) || importErr.Leftover != "" || !strings.HasPrefix(err.Error(), "library.json を更新できません") {
		t.Fatalf("library.json failure %v", err)
	}
	if !reflect.DeepEqual(hashTree(t, library), libraryBefore) {
		t.Fatal("a failed library.json update left the copy")
	}
}
