package document

import (
	"slices"
	"testing"
)

func TestSearchCommentRolesAndCaptures(t *testing.T) {
	const body = "港🚢Harbor harbor\n　// Harbor\n<!--\nHarbor\n-->\n" +
		"~~~\n// Harbor\n~~~\n\\// Harbor\n"
	options := SearchOptions{}
	got := FindMatches(body, "Harbor", options, 0)
	if want := []Match{{2, 8}, {9, 15}, {50, 56}, {65, 71}}; !slices.Equal(got.Matches, want) {
		t.Fatalf("matches = %v, want %v", got.Matches, want)
	}
	options.MatchCase = true
	options.Regex = true
	got = FindMatches(body, "(?<place>Har)(bor)", options, 1)
	want := "港🚢borHar-Harx-Harbor-$ harbor\n　// Harbor\n<!--\nHarbor\n-->\n" +
		"~~~\n// borHar-Harx-Harbor-$\n~~~\n\\// borHar-Harx-Harbor-$\n"
	if text, n := got.ReplaceAll("$2$<place>-$1x-$&-$$"); got.Err != nil || len(got.Matches) != 1 || text != want || n != 3 {
		t.Fatalf("replace all = %q (%d), matches %v, error %v", text, n, got.Matches, got.Err)
	}
	options.IncludeComments = true
	if got := FindMatches(body, "(Har)(bor)", options, 0); len(got.Matches) != 5 {
		t.Fatalf("including comments: %v", got.Matches)
	}
	literal := FindMatches("Harbor harbor", "harbor", SearchOptions{}, 0)
	if text, n := literal.ReplaceAll("$&"); text != "$& $&" || n != 2 {
		t.Fatalf("literal replacement = %q (%d)", text, n)
	}
	regex := FindMatches("港a波", "a", options, 0)
	if text, n := regex.ReplaceAll("$`|$&|$'|$0|$9"); text != "港港|a|波|$0|$9波" || n != 1 {
		t.Fatalf("context replacement = %q (%d)", text, n)
	}
}

func TestSearchMultilineAndUnsupportedPatterns(t *testing.T) {
	options := SearchOptions{Regex: true}
	got := FindMatches("港\n// Harbor\n波", "^(港|波)$", options, 0)
	if got.Err != nil || !slices.Equal(got.Matches, []Match{{0, 1}, {12, 13}}) {
		t.Fatalf("multiline matches = %v, error %v", got.Matches, got.Err)
	}
	if got := FindMatches("港\n波", "^", options, 0); !slices.Equal(got.Matches, []Match{{0, 0}, {2, 2}}) {
		t.Fatalf("zero-length matches = %v", got.Matches)
	}
	for _, pattern := range []string{"(?<=bor)Har", "(harbor) \\1", "["} {
		const text = "borHar harbor harbor"
		got := FindMatches(text, pattern, options, 0)
		if got.Err == nil || len(got.Matches) != 0 {
			t.Fatalf("%q: matches %v, error %v", pattern, got.Matches, got.Err)
		}
		if value, n := got.ReplaceAll("X"); value != text || n != 0 {
			t.Fatalf("%q: invalid search replaced the body: %q (%d)", pattern, value, n)
		}
	}
	got = FindMatches("a", "a*", options, 0)
	if text, n := got.ReplaceAll("X"); text != "X" || n != 1 {
		t.Fatalf("adjacent empty match: %q (%d)", text, n)
	}
}
