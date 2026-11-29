package document

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTemplatesRegisterListAndCreate(t *testing.T) {
	root := t.TempDir()
	profile := t.TempDir()

	ws, err := RegisterTemplate(root, profile, "workspace", "章のひな型.md", "md", "---\ntitle: 章\n---\n# 章\n", false)
	if err != nil {
		t.Fatal(err)
	}
	if ws.ID != "workspace:章のひな型.md" || ws.Name != "章のひな型" || ws.Scope != "workspace" || ws.Extension != "md" {
		t.Fatalf("unexpected workspace template: %+v", ws)
	}
	if _, err := RegisterTemplate(root, profile, "workspace", "章のひな型", "md", "updated", false); !errors.Is(err, ErrTemplateExists) {
		t.Fatalf("duplicate without overwrite: got %v, want ErrTemplateExists", err)
	}
	ws, err = RegisterTemplate(root, profile, "workspace", "章のひな型", "md", "---\ntitle: 改訂\n---\n本文\n", true)
	if err != nil {
		t.Fatal(err)
	}

	prof, err := RegisterTemplate("", profile, "profile", "共通メモ", "txt", "共通本文\n", false)
	if err != nil {
		t.Fatal(err)
	}
	if prof.ID != "profile:共通メモ.txt" || prof.Extension != "txt" {
		t.Fatalf("unexpected profile template: %+v", prof)
	}

	list := ListTemplates(root, profile)
	if len(list) != 2 || list[0].ID != ws.ID || list[1].ID != prof.ID {
		t.Fatalf("ListTemplates order: %+v", list)
	}

	created, err := CreateTextFileFromTemplate(root, "第一章.md", root, profile, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(created)
	if err != nil || string(got) != "---\ntitle: 改訂\n---\n本文\n" {
		t.Fatalf("created from workspace template: %q, %v", got, err)
	}

	second, err := CreateTextFileFromTemplate(root, "第一章.md", root, profile, prof.ID)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(second) != "第一章-2.md" {
		t.Fatalf("expected unique suffix, got %s", filepath.Base(second))
	}
	got, err = os.ReadFile(second)
	if err != nil || string(got) != "共通本文\n" {
		t.Fatalf("created from profile template: %q, %v", got, err)
	}

	if _, err := CreateTextFileFromTemplate(root, "bad.txt", root, profile, "workspace:../secret.txt"); err == nil {
		t.Fatal("path traversal template ID accepted")
	}
	if _, err := RegisterTemplate("", profile, "workspace", "x", "txt", "", false); err == nil {
		t.Fatal("workspace template without root accepted")
	}
}
