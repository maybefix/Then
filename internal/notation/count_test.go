package notation

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// The expected counts come from Then 6b8766b's documentAst and
// displayedCharacterCount (.tmp/aux/tauri-char-count-check.mjs).
func TestCountCharactersMatchesThen(t *testing.T) {
	data, err := os.ReadFile("testdata/tauri-char-count.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string]map[string]any
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for name, c := range cases {
		body := c["body"].(string)
		for _, ws := range []bool{true, false} {
			for _, code := range []bool{true, false} {
				want := int(c[fmt.Sprintf("%v|%v", ws, code)].(float64))
				if got := CountCharacters(body, ws, code); got != want {
					t.Errorf("%s whitespace=%v code=%v: got %d, want %d", name, ws, code, got, want)
				}
			}
		}
	}
	if got := CountSelection("あ い\n　う", false); got != 3 {
		t.Fatalf("selection %d", got)
	}
}
