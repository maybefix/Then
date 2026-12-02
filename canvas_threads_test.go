package main

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"thennative/internal/document"
)

// testdata/tauri_canvas_threads.json is written by
// .tmp/aux/tauri-canvas-threads-check.mjs from the fixed Then (6b8766b).
func TestCanvasThreadsMatchTauri(t *testing.T) {
	data, err := os.ReadFile("testdata/tauri_canvas_threads.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Nodes       []document.CanvasCard
		Descendants map[string][]string
		Hidden      []string
		Drops       []struct {
			ID, Target string
			X, Y       float32
		}
		Detaches []struct {
			ID     string
			X, Y   float32
			Detach bool
		}
		Attaches []struct {
			ID, Parent string
			Nodes      []document.CanvasCard
		}
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	keys := func(m map[string]bool) []string { return slices.Sorted(maps.Keys(m)) }
	for id, want := range f.Descendants {
		if got := keys(threadDescendants(f.Nodes, id)); !slices.Equal(got, want) {
			t.Errorf("descendants of %s: %v, want %v", id, got, want)
		}
	}
	if got := keys(hiddenThreadCards(f.Nodes)); !slices.Equal(got, f.Hidden) {
		t.Errorf("hidden: %v, want %v", got, f.Hidden)
	}
	for _, d := range f.Drops {
		moving := threadDescendants(f.Nodes, d.ID)
		moving[d.ID] = true
		if got := findThreadDropTarget(f.Nodes, d.ID, moving, canvasPoint{d.X, d.Y}, threadDropMargin); got != d.Target {
			t.Errorf("drop %s at %v,%v: %q, want %q", d.ID, d.X, d.Y, got, d.Target)
		}
	}
	for _, d := range f.Detaches {
		if got := shouldDetachFromThread(f.Nodes, d.ID, canvasPoint{d.X, d.Y}, threadDetachMargin); got != d.Detach {
			t.Errorf("detach %s at %v,%v: %v, want %v", d.ID, d.X, d.Y, got, d.Detach)
		}
	}
	for _, a := range f.Attaches {
		if got := attachToThread(f.Nodes, a.ID, a.Parent); !slices.Equal(got, a.Nodes) {
			t.Errorf("attach %s to %s:\n got %+v\nwant %+v", a.ID, a.Parent, got, a.Nodes)
		}
	}
}
