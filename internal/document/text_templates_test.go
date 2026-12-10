package document

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestTextTemplateFolderOrderStorage(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".then/library.json":        `{"schemaVersion":1}`,
		".then/text-templates.json": `{"folders":["A","B"],"entries":[]}`,
	})
	old, err := ReadTextTemplates(root)
	if err != nil || !slices.Equal(old.OrderedFolders(), []string{"", "A", "B"}) {
		t.Fatalf("previous file format = %+v, %v", old, err)
	}
	if _, err := UpdateTextTemplates(root, func(data *TextTemplates) error {
		data.FolderOrder = []string{"B", "", "A"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateTextTemplates(root, func(data *TextTemplates) error {
		data.Folders = []string{"A", "C"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	data, err := ReadTextTemplates(root)
	if err != nil || !slices.Equal(data.FolderOrder, []string{"", "A", "C"}) {
		t.Fatalf("after deleting and adding folders = %+v, %v", data, err)
	}
	// Entries preserve manual insertion/reordering order instead of forcing title sort.
	if _, err := UpdateTextTemplates(root, func(col *TextTemplates) error {
		col.Entries = []TextTemplate{
			{ID: "z", Title: "ん", Body: "最後"},
			{ID: "a", Title: "あ", Body: "最初"},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	data, err = ReadTextTemplates(root)
	if err != nil || len(data.Entries) != 2 || data.Entries[0].ID != "z" || data.Entries[1].ID != "a" {
		t.Fatalf("entry manual order was not preserved: %+v, %v", data.Entries, err)
	}
}

func TestTextTemplateLibraryStorage(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	for _, dir := range []string{root, other} {
		writeTree(t, dir, map[string]string{".then/library.json": `{"schemaVersion":1}`})
	}
	body := "一行目\n　二行目😀\n"
	entries := []TextTemplate{{ID: "first", Title: "定型文", Body: body, Folder: "シリーズA"}, {ID: "second", Title: "定型文", Body: "別の文章"}}
	want, err := UpdateTextTemplates(root, func(t *TextTemplates) error {
		t.Folders, t.Entries = []string{"空き", "シリーズA"}, entries
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if actual, err := ReadTextTemplates(root); err != nil || !reflect.DeepEqual(actual, want) || actual.Entries[0].Body != body {
		t.Fatalf("round trip = %+v, %v", actual, err)
	}
	if isolated, err := ReadTextTemplates(other); err != nil || len(isolated.Entries) != 0 || len(isolated.Folders) != 0 {
		t.Fatalf("different library = %+v, %v", isolated, err)
	}
	if _, err := UpdateTextTemplates(root, func(t *TextTemplates) error {
		t.Folders = append(t.Folders, "子/孫")
		return nil
	}); err == nil {
		t.Fatal("accepted a nested folder name")
	}
	if actual, err := ReadTextTemplates(root); err != nil || !reflect.DeepEqual(actual, want) {
		t.Fatalf("invalid update changed collection = %+v, %v", actual, err)
	}

	path := filepath.Join(root, ".then", textTemplatesFile)
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateTextTemplates(root, func(*TextTemplates) error {
		t.Fatal("update ran on a corrupt collection")
		return nil
	}); err == nil {
		t.Fatal("corrupt collection was accepted")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "{" {
		t.Fatalf("corrupt file was replaced: %q, %v", data, err)
	}
}
