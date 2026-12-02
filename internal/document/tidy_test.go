package document

import (
	"encoding/json"
	"os"
	"testing"

	"thennative/internal/notation"
)

// ../notation/testdata/tauri_tidy.json comes from the pinned Then
// (.tmp/aux/tauri-tidy-check.mjs): manuscriptTidy.ts with its front matter
// rule, and the caret through the change (textOffsetMapping.ts).
func TestTidyMatchesThen(t *testing.T) {
	data, err := os.ReadFile("../notation/testdata/tauri_tidy.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text    string
		Options struct {
			IndentParagraphs      bool `json:"indentParagraphs"`
			SpaceAfterExclamation bool `json:"spaceAfterExclamation"`
		}
		From, To int
		Want     struct {
			Text             string
			Indented, Spaced int
		}
		Carets []int
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		options := notation.TidyOptions{IndentParagraphs: c.Options.IndentParagraphs, SpaceAfterExclamation: c.Options.SpaceAfterExclamation}
		first, last := 0, -1
		if c.From >= 0 {
			first, last = c.From, c.To
		}
		got := notation.Tidy(c.Text, options, FrontMatterLines(c.Text), first, last)
		if got.Text != c.Want.Text || got.Indented != c.Want.Indented || got.Spaced != c.Want.Spaced {
			t.Errorf("case %d: got %d/%d\n%s\nwant %d/%d\n%s", i, got.Indented, got.Spaced, got.Text, c.Want.Indented, c.Want.Spaced, c.Want.Text)
			continue
		}
		for offset, want := range c.Carets {
			if caret := notation.MapOffset(c.Text, got.Text, offset); caret != want {
				t.Errorf("case %d: caret %d -> %d, want %d", i, offset, caret, want)
				break
			}
		}
	}
	if len(cases) < 10 {
		t.Fatalf("only %d cases", len(cases))
	}
}
