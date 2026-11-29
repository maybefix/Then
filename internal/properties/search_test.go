package properties

import (
	"reflect"
	"testing"
)

func TestPropertyConditions(t *testing.T) {
	raw := "Harbor  [ TAGS : 古い ] [publish:TRUE] [rank:2.0] [empty:] [date:2026-10] [slug] [東京(rb,とうきょう)]"
	text, conditions := ParseSearch(raw, false)
	want := []SearchCondition{{"TAGS", "古い", true}, {"publish", "TRUE", true}, {"rank", "2.0", true}, {"empty", "", true},
		{"date", "2026-10", true}, {"slug", "", false}}
	if text != "Harbor [東京(rb,とうきょう)]" || !reflect.DeepEqual(conditions, want) {
		t.Fatalf("query %q %+v", text, conditions)
	}
	if text, conditions := ParseSearch(raw, true); text != raw || len(conditions) > 0 {
		t.Fatalf("regex changed %q %+v", text, conditions)
	}
	metadata := "Tags: &alias [古い灯台, 7]\npublish: true\nrank: 2\nempty: []\ndate: 2026-10-12\nslug: path\ncopy: *alias"
	summary, ok := MatchSearch(metadata, conditions)
	if !ok || summary != "Tags: 古い灯台, 7 / publish: true / rank: 2 / empty:  / date: 2026-10-12 / slug: path" {
		t.Fatalf("result %q %v", summary, ok)
	}
	for _, fixture := range []struct {
		query, metadata string
		want            bool
	}{
		{"[copy:7.0]", metadata, true},
		{"[copy:old]", metadata, false},
		{"[rank:2]", "rank: 21", false},
		{"[rank:2]", "rank: '21'", true},
		{"[key:]", "key:", true},
		{"[key:]", "key: ' '", false},
		{"[key]", "key: a\nkey: b", false},
		{"[key]", "key: [", false},
	} {
		_, conditions := ParseSearch(fixture.query, false)
		if _, got := MatchSearch(fixture.metadata, conditions); got != fixture.want {
			t.Errorf("%s with %q = %v", fixture.query, fixture.metadata, got)
		}
	}
}
