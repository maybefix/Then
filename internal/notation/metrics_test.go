package notation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The expected values come from running 6b8766b's createDocumentAst
// (editor/ast/documentAst.ts) on the same samples.
func TestMetricsMatch6b8766b(t *testing.T) {
	var samples []string
	var expected []struct {
		Text, TextHash, SemanticHash                                         string
		LineCount, TextLength, VisibleTextLength, OutlineCount, OutlineRoots int
	}
	for name, target := range map[string]any{"samples": &samples, "expected": &expected} {
		data, err := os.ReadFile("testdata/metrics_6b8766b_" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, target); err != nil {
			t.Fatal(err)
		}
	}
	for i, sample := range samples {
		body := strings.ReplaceAll(strings.ReplaceAll(sample, "\r\n", "\n"), "\r", "\n")
		want := expected[i]
		if body != want.Text {
			t.Fatalf("%d: text %q, want %q", i, body, want.Text)
		}
		got := Metrics(body)
		roots := 0
		for _, h := range Headings(body) {
			if h.Depth == 0 {
				roots++
			}
		}
		if got.TextHash != want.TextHash || got.SemanticHash != want.SemanticHash || got.LineCount != want.LineCount ||
			got.TextLength != want.TextLength || got.VisibleTextLength != want.VisibleTextLength ||
			got.OutlineCount != want.OutlineCount || roots != want.OutlineRoots {
			t.Errorf("%d: got %+v roots %d, want %+v", i, got, roots, want)
		}
	}
}
