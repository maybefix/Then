package notation

import (
	"encoding/json"
	"os"
	"testing"
)

// testdata/tauri_notation.json comes from the pinned Then
// (.tmp/aux/tauri-notation-check.mjs): selectionEdits.ts's ルビ, 縦中横,
// 記法をクリア and 文章方向.
func TestNotationEditsMatchThen(t *testing.T) {
	data, err := os.ReadFile("testdata/tauri_notation.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Op, Text, Arg string
		From, To      int
		Want          json.RawMessage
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
	type ruby struct {
		From    int    `json:"from"`
		To      int    `json:"to"`
		Form    string `json:"form"`
		Base    string `json:"base"`
		Reading string `json:"reading"`
	}
	asResult := func(e Edit) result { return result{e.From, e.To, e.Insert, e.Anchor, e.Caret} }
	for _, c := range cases {
		var got any
		switch c.Op {
		case "tcy":
			if edit, ok := ToggleTcy(c.Text, c.From, c.To); ok {
				got = asResult(edit)
			}
		case "rubyFind":
			if found, ok := FindRuby(c.Text, c.From, c.To); ok {
				got = ruby{found.From, found.To, string(found.Form), found.Base, found.Reading}
			}
		case "rubyApply":
			got = asResult(ApplyRuby(c.Text, c.From, c.To, SanitizeArgument(c.Arg)))
		case "sanitize":
			got = SanitizeArgument(c.Arg)
		case "direction":
			got = asResult(ApplyDirection(c.Text, c.From, c.To, c.Arg))
		case "clear":
			got = "unchanged"
			if edit, ok := ClearNotation(c.Text, c.From, c.To); ok {
				got = asResult(edit)
			}
		default:
			t.Fatalf("op %q", c.Op)
		}
		gotJSON, _ := json.Marshal(got)
		var want, have any
		_ = json.Unmarshal(c.Want, &want)
		_ = json.Unmarshal(gotJSON, &have)
		wantJSON, _ := json.Marshal(want)
		haveJSON, _ := json.Marshal(have)
		if string(wantJSON) != string(haveJSON) {
			t.Errorf("%s %q %d..%d %q:\n got %s\nwant %s", c.Op, c.Text, c.From, c.To, c.Arg, haveJSON, wantJSON)
		}
	}
	if len(cases) < 50 {
		t.Fatalf("only %d cases", len(cases))
	}
}
