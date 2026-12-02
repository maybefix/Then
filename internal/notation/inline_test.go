package notation

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestTauriInlineRanges(t *testing.T) {
	data, err := os.ReadFile("testdata/tauri-inlines.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Revision, Source string
		Cases            []struct {
			Text  string
			Marks []Mark
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Revision == "" || fixture.Source == "" || len(fixture.Cases) == 0 {
		t.Fatal("empty Then baseline")
	}
	t.Logf("Then %s at %s", fixture.Source, fixture.Revision)
	for _, tc := range fixture.Cases {
		t.Run(tc.Text, func(t *testing.T) {
			got := Parse(tc.Text)
			if len(got) == 0 && len(tc.Marks) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.Marks) {
				t.Errorf("got %#v; want %#v", got, tc.Marks)
			}
		})
	}
}
