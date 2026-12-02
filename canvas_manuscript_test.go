package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"thennative/internal/document"
)

// testdata/tauri_canvas_manuscript.json is written by
// .tmp/aux/tauri-canvas-manuscript-check.mjs from the fixed Then (6b8766b).
func TestCanvasManuscriptMatchesTauri(t *testing.T) {
	data, err := os.ReadFile("testdata/tauri_canvas_manuscript.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Orders []struct {
			Name  string
			Cards []document.CanvasCard
			Edges []document.CanvasEdge
			Order []string
		}
		Bodies []struct{ Body, Name, Card, Titled string }
		Per    []struct{ Name, Text, Out string }
		Joined []struct {
			Name, Board, Out string
			Cards            []document.CanvasCard
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, o := range fixture.Orders {
		if got := captureCardOrder(o.Cards, o.Edges); !slices.Equal(got, o.Order) {
			t.Errorf("%s order: %v, want %v", o.Name, got, o.Order)
		}
	}
	for _, b := range fixture.Bodies {
		if got := noteNameFromBody(b.Body); got != b.Name {
			t.Errorf("noteNameFromBody(%q) = %q, want %q", b.Body, got, b.Name)
		}
		if got := cardManuscriptName(document.CanvasCard{Text: b.Body}); got != b.Card {
			t.Errorf("cardManuscriptName(%q) = %q, want %q", b.Body, got, b.Card)
		}
		if got := cardManuscriptName(document.CanvasCard{Title: " ..題:名 ", Text: b.Body}); got != b.Titled {
			t.Errorf("titled name of %q = %q, want %q", b.Body, got, b.Titled)
		}
	}
	for _, p := range fixture.Per {
		if got := perCardManuscript(p.Name, p.Text); got != p.Out {
			t.Errorf("perCardManuscript(%q, %q) = %q, want %q", p.Name, p.Text, got, p.Out)
		}
	}
	for _, j := range fixture.Joined {
		if got := joinedManuscript(j.Name, j.Cards, j.Board); got != j.Out {
			t.Errorf("joinedManuscript(%q) = %q, want %q", j.Name, got, j.Out)
		}
	}
}
