package document

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLegacyIdeasMigration(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "作品")
	const old = ".then/references/imports/maps/岬.png"
	const next = "素材-2/資料/maps/岬.png"
	const config = `{"schemaVersion":1,"workId":"w-coast","custom":true,"ideaThreads":[
		{"id":"idea-inbox","kind":"inbox","fragments":[{"id":"f1","body":" 海辺 ","used":true,"createdAt":1000,"updatedAt":3000,"originRef":{"source":"canvas","sourceId":"n1"}}]},
		{"id":"idea-sample-scene","title":"港/岬","starred":true,"fragments":[{"id":"f2","body":"先の場面"},{"id":"f3","body":"最初の場面"}]}]}`
	writeTree(t, root, map[string]string{
		".then/library.json":                      `{"schemaVersion":1,"id":"lib","name":"ライブラリ"}`,
		"作品/.then/project.json":                   config,
		"作品/素材/.keep":                             "",
		"作品/" + old:                               "reference",
		"作品/.then/boards/board.canvas":            `{"nodes":[{"id":"n","type":"reference","sourcePath":"` + old + `"}],"edges":[]}`,
		"作品/.then/reference-layouts/default.json": `{"ideaThreadsMode":"profile","otherIdea":{"mode":"workspace","ideaThreads":[{"threadId":"idea-sample-scene","items":[{"sourceType":"idea","fragmentId":"f3"},{"sourceType":"reference","sourcePath":"` + old + `"}]}]}}`,
	})
	now := time.Unix(10, 0).UTC()
	changed, err := MigrateWorkspaceIdeas(work, now)
	if err != nil || !changed {
		t.Fatalf("migration: %v, %v", changed, err)
	}
	read := func(relative string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(work, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := read("素材-2/港／岬.md"); got != "# 港/岬\n\n最初の場面\n\n@[["+next+"]]\n\n先の場面\n" {
		t.Fatalf("note: %q", got)
	}
	if read(next) != "reference" || !strings.Contains(read(".then/boards/board.canvas"), next) ||
		!strings.Contains(read(".then/reference-layouts/default.json"), next) {
		t.Fatal("reference was not moved and retargeted")
	}
	if _, err := os.Stat(filepath.Join(work, filepath.FromSlash(old))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old reference: %v", err)
	}
	setting := read(".then/project.json")
	for _, entry := range []string{`"ideaThreads": []`, `"custom": true`, `"noteStars"`, `"idea-sample-scene:rescued"`} {
		if !strings.Contains(setting, entry) {
			t.Fatalf("project missing %q: %s", entry, setting)
		}
	}
	backup, err := filepath.Glob(filepath.Join(work, ".then", "backups", "idea-*", "project.json"))
	if err != nil || len(backup) != 1 {
		t.Fatalf("backup: %v %v", backup, err)
	}
	if original, err := os.ReadFile(backup[0]); err != nil || string(original) != config {
		t.Fatalf("backup project: %q %v", original, err)
	}
	posts, _, err := NewPostStore(work).Load()
	if err != nil || len(posts) != 1 || posts[0].ID != "p-idea-"+HashText("w-coast|f1")[:16] ||
		posts[0].Body != " 海辺 " || !posts[0].Filed || posts[0].Edited != "1970-01-01T00:00:03Z" {
		t.Fatalf("posts: %+v %v", posts, err)
	}
	if changed, err := MigrateWorkspaceIdeas(work, now.Add(time.Hour)); err != nil || changed {
		t.Fatalf("repeated migration: %v %v", changed, err)
	}
}

func TestLegacyIdeasRollbackAndRetry(t *testing.T) {
	root := t.TempDir()
	const old = ".then/references/imports/岬.png"
	const config = `{"schemaVersion":1,"snippets":[{"id":"legacy","title":"付箋","text":""}]}`
	writeTree(t, root, map[string]string{".then/project.json": config, old: "reference"})
	original := writeProjectConfig
	t.Cleanup(func() { writeProjectConfig = original })
	forced := errors.New("injected commit failure")
	writeProjectConfig = func(string, []byte) error { return forced }
	if changed, err := MigrateWorkspaceIdeas(root, time.Now()); changed || !errors.Is(err, forced) {
		t.Fatalf("failure: %v %v", changed, err)
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(old)))
	if err != nil || string(data) != "reference" {
		t.Fatalf("reference rollback: %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".then", "posts.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("post rollback: %v", err)
	}
	writeProjectConfig = original
	if changed, err := MigrateWorkspaceIdeas(root, time.Now()); err != nil || !changed {
		t.Fatalf("retry: %v %v", changed, err)
	}
	posts, _, err := NewPostStore(root).Load()
	if err != nil || len(posts) != 1 || posts[0].Body != "付箋" {
		t.Fatalf("legacy post: %+v %v", posts, err)
	}
}

func TestLegacyProfileIdeas(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{".then/library.json": `{"schemaVersion":1,"id":"lib","name":"L"}`})
	raw := []byte(`[{"id":"idea-inbox","kind":"inbox","fragments":[{"id":"f1","body":"プロファイル"}]},{"id":"named","title":"浜","fragments":[{"id":"f2","body":"考え"}]}]`)
	for range 2 {
		if changed, err := MigrateProfileIdeas(root, raw, time.Now()); err != nil || !changed {
			t.Fatalf("profile migration: %v %v", changed, err)
		}
	}
	posts, _, err := NewPostStore(root).Load()
	if err != nil || len(posts) != 1 || posts[0].Work != nil || posts[0].ID != "p-idea-"+HashText("profile|f1")[:16] {
		t.Fatalf("profile posts: %+v %v", posts, err)
	}
	if body, err := os.ReadFile(filepath.Join(root, "浜.md")); err != nil || string(body) != "# 浜\n\n考え\n" {
		t.Fatalf("profile note: %q %v", body, err)
	}
}
