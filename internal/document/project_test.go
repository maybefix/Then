package document

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadProjectPortableOrder(t *testing.T) {
	const order = `{"order":{".":["Z.txt","10"]},"materialsFolder":"10","unknown":{"keep":true}}`
	for _, scenario := range []struct {
		name   string
		config map[string]string
	}{
		{"legacy", map[string]string{".brew/project.json": order}},
		{"backup", map[string]string{".then/project.json.bak": order, ".then/project.json": "{"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range scenario.config {
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Mkdir(filepath.Join(root, "10"), 0700); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"Z.txt", "a.MD", "assets.png", "10/notes.txt"} {
				if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			p, err := ReadProject(root)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Entries) != 2 || p.Entries[0].Name != "Z.txt" || p.Entries[1].Name != "a.MD" ||
				p.Materials == nil || len(p.Materials.Children) != 1 || p.Materials.Children[0].Name != "notes.txt" {
				t.Fatalf("unexpected tree: %+v", p)
			}
			for name, want := range scenario.config {
				read, err := os.ReadFile(filepath.Join(root, name))
				if err != nil || string(read) != want {
					t.Fatalf("metadata %s changed: %q, %v", name, read, err)
				}
			}
			if scenario.name == "legacy" {
				if _, err := os.Stat(filepath.Join(root, ".then")); !os.IsNotExist(err) {
					t.Fatalf("reading a legacy project created .then: %v", err)
				}
			}
		})
	}
}
