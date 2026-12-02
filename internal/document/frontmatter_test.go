package document

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWithMetadataKeepsTheFileBytes(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, raw, metadata, want string }{
		{"bom-crlf", utf8BOM + "---\r\ntitle: 港\r\n---\r\n本文\r\n二行目", "title: 港\nsynopsis: 朝",
			utf8BOM + "---\r\ntitle: 港\r\nsynopsis: 朝\r\n---\r\n本文\r\n二行目"},
		{"none", "本文\n次", "a: 1", "---\na: 1\n---\n本文\n次"},
		{"clear", "---\na: 1\n---\n本文", "", "本文"},
		{"rule", "---\na: 1\n---\n---\n場面", "", "---\n---\n---\n場面"},
		{"mixed", "---\na: 1\n---\n一\r\n二\n三\r四", "a: 2", "---\na: 2\n---\n一\r\n二\n三\r四"},
		{"ends", "---\na: 1\n---", "a: 2", "---\na: 2\n---"},
	} {
		path := filepath.Join(dir, c.name+".md")
		if err := os.WriteFile(path, []byte(c.raw), 0o644); err != nil {
			t.Fatal(err)
		}
		body, file, err := Read(path)
		if err != nil {
			t.Fatal(err)
		}
		next := file.WithMetadata(body, c.metadata)
		if got := next.Contents(body); got != c.want {
			t.Errorf("%s: contents %q, want %q", c.name, got, c.want)
		}
		if metadata, _ := next.Metadata(); c.metadata != "" && Normalize(metadata) != c.metadata {
			t.Errorf("%s: metadata %q", c.name, metadata)
		}
		saved, err := next.Save(path, ui.NewTextBuffer(body).Snapshot())
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		data, _ := os.ReadFile(path)
		if string(data) != c.want {
			t.Errorf("%s: saved %q, want %q", c.name, data, c.want)
		}
		if !saved.SameHeader(next) {
			t.Errorf("%s: saved header differs", c.name)
		}
	}
}

func TestRenameKeepsHistoryAndMarksUnsaved(t *testing.T) {
	d := New("あ")
	before := d.State()
	change, _ := d.Replace(1, 1, "い")
	d.Record(before, change)
	d.MarkSaved()
	d.Rename()
	if !d.Dirty() {
		t.Fatal("a renamed text is still saved")
	}
	if _, ok := d.Undo(); !ok || d.Text().String() != "あ" || !d.Dirty() {
		t.Fatalf("undo after rename: %q dirty %v", d.Text().String(), d.Dirty())
	}
	if _, ok := d.Redo(); !ok || d.Text().String() != "あい" || !d.Dirty() {
		t.Fatalf("redo after rename: %q dirty %v", d.Text().String(), d.Dirty())
	}
	d.MarkSaved()
	if _, ok := d.Undo(); !ok || !d.Dirty() {
		t.Fatal("undo past the save is saved")
	}
	if _, ok := d.Redo(); !ok || d.Dirty() {
		t.Fatal("redo to the saved text is unsaved")
	}
}
