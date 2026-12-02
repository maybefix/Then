package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestTreeSelection(t *testing.T) {
	root := t.TempDir()
	at := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	file := func(name string) treeRow {
		return treeRow{ProjectEntry: document.ProjectEntry{Name: name, Path: at(name)}}
	}
	folder := func(name string, children ...treeRow) treeRow {
		return treeRow{ProjectEntry: document.ProjectEntry{Name: name, Path: at(name), Folder: true}, children: children}
	}
	image := treeRow{ProjectEntry: document.ProjectEntry{Name: "地図.png", Path: at("資料/地図.png")}, reference: true}
	manuscripts := []treeRow{file("海辺.md"), folder("10-本文", file("10-本文/02-岬.md"))}
	materials := []treeRow{image, file("資料/海図.md"), folder("資料/人物", file("資料/人物/汐見.md")), file("資料/灯台.md")}
	order := treeOrder(manuscripts, materials)
	want := []string{at("海辺.md"), at("10-本文/02-岬.md"), at("資料/海図.md"), at("資料/人物/汐見.md"), at("資料/灯台.md"), at("資料/地図.png")}
	if !slices.Equal(order, want) {
		t.Fatalf("order %q", order)
	}

	var s treeSelection
	s.sync(root, at("海辺.md"), order)
	if !s.has(at("海辺.md")) || len(s.paths) != 1 {
		t.Fatalf("start %v", s.paths)
	}
	s.toggle(at("海辺.md"))
	s.toggle(at("資料/灯台.md"))
	s.toggle(at("資料/海図.md"))
	if got := s.dragPaths(at("資料/灯台.md"), false, 0); !slices.Equal(got, []string{at("資料/海図.md"), at("資料/灯台.md")}) {
		t.Fatalf("drag from a chosen row %q", got)
	}
	// Not chosen: alone, unless Ctrl/⌘ adds it (Tauri's isAdditiveSelection).
	if got := s.dragPaths(at("資料/人物/汐見.md"), false, 0); !slices.Equal(got, []string{at("資料/人物/汐見.md")}) {
		t.Fatalf("drag from another row %q", got)
	}
	for _, mods := range []ui.Modifiers{ui.Ctrl, ui.Super} {
		got := s.dragPaths(at("資料/人物/汐見.md"), false, mods)
		if !slices.Equal(got, []string{at("資料/海図.md"), at("資料/人物/汐見.md"), at("資料/灯台.md")}) {
			t.Fatalf("drag with %v %q", mods, got)
		}
	}
	if got := s.dragPaths(at("資料/人物"), true, ui.Ctrl); !slices.Equal(got, []string{at("資料/人物")}) {
		t.Fatalf("folder drag %q", got)
	}
	if (treeDrag{paths: []string{at("a"), at("b")}}).single() || !(treeDrag{paths: []string{at("a")}}).single() || !(treeDrag{}).single() {
		t.Fatal("single")
	}

	// The same shown file keeps the choice; another one not chosen replaces it.
	s.sync(root, at("海辺.md"), order)
	if s.has(at("海辺.md")) || len(s.paths) != 2 {
		t.Fatalf("kept %v", s.paths)
	}
	s.sync(root, at("資料/灯台.md"), order)
	if len(s.paths) != 2 {
		t.Fatalf("chosen shown file reset %v", s.paths)
	}
	s.sync(root, at("10-本文/02-岬.md"), order)
	if !s.has(at("10-本文/02-岬.md")) || len(s.paths) != 1 {
		t.Fatalf("another file %v", s.paths)
	}
	s.sync(at("別の作品"), "", nil)
	if len(s.paths) != 0 {
		t.Fatalf("another work %v", s.paths)
	}
}
