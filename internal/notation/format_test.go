package notation

import (
	"encoding/json"
	"os"
	"testing"
)

// testdata/tauri_format.json comes from the pinned Then
// (.tmp/aux/tauri-format-check.mjs): selectionEdits.ts and lineComments.ts.
func TestFormatEditsMatchThen(t *testing.T) {
	data, err := os.ReadFile("testdata/tauri_format.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Op, Text        string
		From, To, Level int
		Want            json.RawMessage
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	type result struct {
		From   int    `json:"from"`
		To     int    `json:"to"`
		Insert string `json:"insert"`
		Anchor int    `json:"anchor"`
		Caret  int    `json:"caret"`
	}
	for _, c := range cases {
		var got any
		var edit Edit
		ok := true
		switch c.Op {
		case "bold":
			edit, ok = ToggleBold(c.Text, c.From, c.To)
		case "emphasis":
			edit, ok = ToggleEmphasis(c.Text, c.From, c.To)
		case "heading":
			edit = ApplyHeading(c.Text, c.From, c.To, c.Level)
		case "comment":
			var status LineCommentResult
			edit, status = ToggleLineCommentsAt(c.Text, c.From, c.To)
			switch status {
			case LineCommentsUnchanged:
				got = "unchanged"
			case LineCommentsBlocked:
				got = "blocked"
			}
		}
		if got == nil && ok {
			got = result{edit.From, edit.To, edit.Insert, edit.Anchor, edit.Caret}
		}
		gotJSON, _ := json.Marshal(got)
		var want, have any
		_ = json.Unmarshal(c.Want, &want)
		_ = json.Unmarshal(gotJSON, &have)
		wantJSON, _ := json.Marshal(want)
		haveJSON, _ := json.Marshal(have)
		if string(wantJSON) != string(haveJSON) {
			t.Errorf("%s %q %d..%d level %d:\n got %s\nwant %s", c.Op, c.Text, c.From, c.To, c.Level, haveJSON, wantJSON)
		}
	}
	if len(cases) < 30 {
		t.Fatalf("only %d cases", len(cases))
	}
}
