package document

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

type diffCaseTree struct {
	Path, Name, Kind string
	Children         []diffCaseTree
}

func (t diffCaseTree) node() TreeNode {
	n := TreeNode{Path: t.Path, Name: t.Name, Folder: t.Kind != "file"}
	for _, c := range t.Children {
		n.Children = append(n.Children, c.node())
	}
	return n
}

// The expected values come from 6b8766b's buildComparisonEntries,
// buildProjectDiff, diffChars and leadingParagraphs on the same cases.
func TestCheckpointDiffMatches6b8766b(t *testing.T) {
	var cases []struct {
		Left, Right      []ComparisonFile
		OldTree, NewTree diffCaseTree
		Detect           bool
	}
	type row struct {
		OldLine, NewLine, GapBefore int
		Segments                    []string
	}
	type file struct {
		Key, Name, Folder, Kind, RelocationLabel string
		Plus, Minus                              int
		Rows                                     []row
		Leading                                  []string
	}
	type order struct {
		Folder        string
		Before, After []string
	}
	type result struct {
		Entries        []struct{ Key, Match string }
		Files          []file
		UnchangedCount int
		OrderChanges   []order
		Plus, Minus    int
		Summary        string
		Empty          bool
	}
	var expected []result
	for name, target := range map[string]any{"cases": &cases, "expected": &expected} {
		data, err := os.ReadFile("testdata/checkpoint_diff_6b8766b_" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, target); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range cases {
		entries := BuildComparisonEntries(c.Left, c.Right, c.Detect)
		d := BuildProjectDiff(entries, c.OldTree.node(), c.NewTree.node())
		var got result
		for _, e := range entries {
			got.Entries = append(got.Entries, struct{ Key, Match string }{e.Key, e.Match})
		}
		for _, f := range d.Files {
			out := file{Key: f.Key, Name: f.Name, Folder: f.Folder, Kind: f.Kind, RelocationLabel: f.RelocationLabel, Plus: f.Plus, Minus: f.Minus, Rows: []row{}, Leading: []string{}}
			for _, r := range f.Rows {
				var segments []string
				for _, s := range RowSegments(r) {
					segments = append(segments, string(s.Kind)+s.Text)
				}
				out.Rows = append(out.Rows, row{r.OldLine, r.NewLine, r.GapBefore, segments})
			}
			source := f.New
			if source == nil {
				source = f.Old
			}
			for _, p := range LeadingParagraphs(source.Text, 3) {
				out.Leading = append(out.Leading, strconv.Itoa(p.Line)+":"+p.Text)
			}
			got.Files = append(got.Files, out)
		}
		got.OrderChanges = []order{}
		for _, o := range d.OrderChanges {
			got.OrderChanges = append(got.OrderChanges, order{o.Folder, o.Before, o.After})
		}
		got.UnchangedCount, got.Plus, got.Minus, got.Summary, got.Empty = d.UnchangedCount, d.Plus, d.Minus, d.Summary, d.Empty
		want := expected[i]
		// Then writes フォルダー where Tauri writes フォルダ.
		want.Summary = strings.ReplaceAll(want.Summary, "フォルダの", "フォルダーの")
		if len(want.Files) == 0 {
			want.Files = nil
		}
		for j := range want.Files {
			if want.Files[j].Rows == nil {
				want.Files[j].Rows = []row{}
			}
		}
		if !reflect.DeepEqual(got, want) {
			g, _ := json.Marshal(got)
			w, _ := json.Marshal(want)
			t.Errorf("case %d:\n got %s\nwant %s", i, g, w)
		}
	}
}
