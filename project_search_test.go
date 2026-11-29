package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thennative/internal/document"
)

func TestProjectSearchLimitUsesSavedTreeOrder(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		".then/project.json": `{"materialsFolder":"資料","order":{".":["z.md","資料","a.md"]}}`,
		"z.md":               strings.Repeat("Harbor\n", 79), "資料/note.txt": "Harbor\nHarbor\n", "a.md": "Harbor",
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	project, err := document.ReadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	request := projectSearchRequest{project: project, scope: searchProject, query: "Harbor"}
	outcome := readProjectSearchCorpus(request).search(request)
	if outcome.total != 82 || outcome.matchedFiles != 3 || len(outcome.groups) != 2 {
		t.Fatalf("got %d total matches, %d matched files and %d visible groups", outcome.total, outcome.matchedFiles, len(outcome.groups))
	}
	first, second := outcome.groups[0], outcome.groups[1]
	if first.entry.Name != "note.txt" || first.count != 2 || len(first.matches) != 1 ||
		second.entry.Name != "z.md" || second.count != 79 || len(second.matches) != 79 {
		t.Fatalf("got %s (%d of %d) then %s (%d of %d)", first.entry.Name, len(first.matches), first.count,
			second.entry.Name, len(second.matches), second.count)
	}
	if err := os.WriteFile(filepath.Join(root, "資料/note.txt"), []byte("Harbor が外部で変更"), 0600); err != nil {
		t.Fatal(err)
	}
	writes := (projectReplacePlan{targets: outcome.targets, replacement: "Beacon"}).write()
	if len(writes) != 3 || writes[0].err != nil || writes[0].count != 79 ||
		writes[1].err != document.ErrFileChanged || writes[2].err != nil || writes[2].count != 1 {
		t.Fatalf("replacement must include matches past the display limit and skip the stale version: %+v", writes)
	}
	if got, err := os.ReadFile(filepath.Join(root, "資料/note.txt")); err != nil || string(got) != "Harbor が外部で変更" {
		t.Fatalf("outside edit changed: %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "a.md")); err != nil || string(got) != "Beacon" {
		t.Fatalf("unlisted result was not saved: %q, %v", got, err)
	}
}
