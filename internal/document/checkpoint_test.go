package document

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tauriCheckpoint is a checkpoint as 6b8766b's checkpoint_store.rs writes it
// (serde_json::to_string_pretty of StoredCheckpoint).
const tauriCheckpoint = `{
  "schemaVersion": 1,
  "revision": 1,
  "id": "snapshot-mih0k2x1-ab12cd",
  "createdAt": 1764320400000,
  "reason": "manual",
  "label": "2026/11/28 18:00",
  "memo": "",
  "parentIds": [],
  "projectTree": {
    "path": ".",
    "name": "海辺",
    "children": [
      {
        "path": "chapters",
        "name": "chapters",
        "kind": "folder",
        "children": [
          {
            "path": "chapters/one.md",
            "name": "one.md",
            "kind": "file",
            "children": [],
            "fileId": "1:2",
            "contentHash": "abc"
          }
        ]
      }
    ]
  },
  "files": [
    {
      "path": "chapters/one.md",
      "name": "one.md",
      "text": "# One\n\nBody <b>&</b>",
      "textHash": "text-hash",
      "semanticHash": "semantic-hash",
      "lineCount": 3,
      "textLength": 11,
      "visibleTextLength": 8,
      "outlineCount": 1
    }
  ],
  "fileCount": 1,
  "totalTextLength": 11,
  "totalVisibleTextLength": 8
}`

func writeCheckpointFile(t *testing.T, root, name, content string) string {
	t.Helper()
	path := filepath.Join(CheckpointDir(root), name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckpointStoreReadsTauriAndKeepsUnknownFields(t *testing.T) {
	root := t.TempDir()
	path := writeCheckpointFile(t, root, "snapshot-mih0k2x1-ab12cd.json", strings.Replace(tauriCheckpoint, `"memo": "",`, `"memo": "",
  "qaFuture": {"keep": true},`, 1))
	list, warnings, err := LoadCheckpoints(root)
	if err != nil || len(warnings) != 0 || len(list) != 1 {
		t.Fatalf("load %v %v %v", list, warnings, err)
	}
	cp := list[0]
	if cp.Label != "2026/11/28 18:00" || cp.TreeName != "海辺" || cp.Tree[0].Children[0].FileID == nil || cp.Files[0].Text != "# One\n\nBody <b>&</b>" {
		t.Fatalf("checkpoint %+v", cp)
	}
	if _, _, err := UpdateCheckpointDetails(root, cp.ID, 1, "deadbeef", "x", ""); err == nil || !strings.Contains(err.Error(), "content conflict") {
		t.Fatalf("hash conflict: %v", err)
	}
	if _, _, err := UpdateCheckpointDetails(root, cp.ID, 2, cp.StorageHash, "x", ""); err == nil || !strings.Contains(err.Error(), "revision conflict") {
		t.Fatalf("revision conflict: %v", err)
	}
	list, _, err = UpdateCheckpointDetails(root, cp.ID, 1, cp.StorageHash, "第一稿", "メモ")
	if err != nil || list[0].Revision != 2 || list[0].Label != "第一稿" {
		t.Fatalf("update %v %v", list, err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{`"qaFuture": {`, `"keep": true`, `"fileId": "1:2"`, `"text": "# One\n\nBody <b>&</b>"`, `"label": "第一稿"`, `"revision": 2`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing %s in\n%s", want, data)
		}
	}
	if backup, _ := os.ReadFile(path + ".bak"); !strings.Contains(string(backup), `"revision": 1`) {
		t.Fatal("no backup of revision 1")
	}
	// A broken primary is recovered from its backup.
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	list, _, err = LoadCheckpoints(root)
	if err != nil || len(list) != 1 || list[0].Revision != 1 {
		t.Fatalf("backup recovery %v %v", list, err)
	}
	if _, _, err := DeleteCheckpoint(root, cp.ID, 1, ""); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(CheckpointDir(root)); len(entries) != 0 {
		t.Fatalf("left %v", entries)
	}
}

func TestCheckpointStoreShelterLimitAndBrokenStore(t *testing.T) {
	root := t.TempDir()
	file := CheckpointFile{Path: "one.md", Name: "one.md", Text: "本文"}
	for i := 0; i < 5; i++ {
		if _, _, err := CreateCheckpoint(root, NewCheckpoint{ID: "shelter-" + string(rune('a'+i)), Reason: CheckpointShelter,
			Label: "復元前の退避", CreatedAt: int64(i), Files: []CheckpointFile{file}}); err != nil {
			t.Fatal(err)
		}
	}
	list, _, err := LoadCheckpoints(root)
	if err != nil || len(list) != 3 || list[0].ID != "shelter-e" || list[2].ID != "shelter-c" {
		t.Fatalf("shelters %v %v", list, err)
	}
	if _, _, err := CreateCheckpoint(root, NewCheckpoint{ID: "bad/id", Reason: CheckpointManual, Files: []CheckpointFile{file}}); err == nil {
		t.Fatal("an invalid id was accepted")
	}
	if _, _, err := CreateCheckpoint(root, NewCheckpoint{ID: "outside", Reason: CheckpointManual, Files: []CheckpointFile{{Path: "../x.md", Name: "x.md"}}}); err == nil {
		t.Fatal("a path outside the work was accepted")
	}
	// One unreadable file is a warning; a store with nothing readable is an error.
	writeCheckpointFile(t, root, "snapshot-broken.json", "{")
	if list, warnings, err := LoadCheckpoints(root); err != nil || len(list) != 3 || len(warnings) != 1 {
		t.Fatalf("partial %v %v %v", list, warnings, err)
	}
	other := t.TempDir()
	writeCheckpointFile(t, other, "snapshot-broken.json", "{")
	if _, _, err := LoadCheckpoints(other); err == nil || !strings.Contains(err.Error(), "チェックポイントを読み込めませんでした") {
		t.Fatalf("broken store: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(CheckpointDir(other), "snapshot-broken.json")); string(data) != "{" {
		t.Fatal("the broken file was changed")
	}
}
