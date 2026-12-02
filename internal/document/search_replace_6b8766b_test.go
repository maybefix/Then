package document

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The expected values come from Then 6b8766b (src/search/textSearch.ts and
// src/search/editorFindReplace.ts), using the cases of
// scripts/test-search-sidebar-regex.mjs and
// scripts/test-project-search-actions.mjs that Go's RE2 syntax can express.
func TestReplaceSkipsCommentsLikeThen6b8766b(t *testing.T) {
	const withComment = "Harbor\n// Harbor\nHarbor"
	regex := SearchOptions{Regex: true, MatchCase: true}
	for _, c := range []struct {
		query, replacement, want string
		count                    int
	}{
		// Context tokens see the whole body, comment lines included.
		{"Harbor", "$`<$&>$'", "<Harbor>\n// Harbor\nHarbor\n// Harbor\nHarbor\n// Harbor\n<Harbor>", 2},
		{"^Harbor$", "Beacon", "Beacon\n// Harbor\nBeacon", 2},
		// A match that touches a comment line is skipped by both search and replace.
		{`Harbor\n// Harbor`, "X", withComment, 0},
		{`Harbor\n`, "X", withComment, 0},
		{`\nHarbor`, "X", withComment, 0},
		{"$", ">", "Harbor>\n// Harbor\nHarbor>", 2},
	} {
		search := FindMatches(withComment, c.query, regex, 0)
		got, n := search.ReplaceAll(c.replacement)
		if search.Err != nil || got != c.want || n != c.count || len(search.Matches) != c.count {
			t.Errorf("%q: got %q (%d), matches %v, error %v; want %q (%d)",
				c.query, got, n, search.Matches, search.Err, c.want, c.count)
		}
	}

	const tokens = "$$|$&|$`|$'|$01|$0|$12|$99|$2|$<first>|$<missing$&>"
	for query, want := range map[string]string{
		"(?<first>Har)(bor)?": "$|Harbor|| Har|Har|$0|Har2|$99|bor|Har| $|Har|Harbor ||Har|$0|Har2|$99||Har|",
		"(Har)(bor)?":         "$|Harbor|| Har|Har|$0|Har2|$99|bor|$<first>|$<missingHarbor> $|Har|Harbor ||Har|$0|Har2|$99||$<first>|$<missingHar>",
	} {
		search := FindMatches("Harbor Har", query, SearchOptions{Regex: true}, 0)
		if got, _ := search.ReplaceAll(tokens); got != want {
			t.Errorf("%q: tokens = %q, want %q", query, got, want)
		}
	}
}

func TestProjectReplacementKeepsCommentsAndLineEndings(t *testing.T) {
	dir := t.TempDir()
	for name, newline := range map[string]string{"lf": "\n", "crlf": "\r\n"} {
		manuscript := func(lines ...string) string { return strings.Join(lines, newline) + newline }
		header := []string{"\uFEFF---", "title: Harbor", "---"}
		comments := []string{"　// Harbor", "<!--", "Harbor", "  -->  "}
		original := manuscript(append(append(append([]string{}, header...), "Harbor harbor HARBOR"), append(comments, "Harbor!")...)...)

		path := filepath.Join(dir, name+".md")
		replace := func(query, replacement string, options SearchOptions, wantCount int, want string) {
			t.Helper()
			writeManuscript(t, path, original)
			body, file, err := Read(path)
			if err != nil {
				t.Fatal(err)
			}
			// A display limit must not shrink what the project replacement writes.
			search := FindMatches(body, query, options, 1)
			if all := FindMatches(body, query, options, 0); len(all.Matches) != wantCount {
				t.Fatalf("%s %q: %d matches, want %d", name, query, len(all.Matches), wantCount)
			}
			if _, _, err := file.SaveReplacement(search, replacement); err != nil {
				t.Fatal(err)
			}
			assertManuscript(t, path, want)
			after, _, _ := Read(path)
			if n := len(FindMatches(after, query, options, 0).Matches); n != 0 {
				t.Fatalf("%s %q: %d matches remain", name, query, n)
			}
		}
		replace("Harbor", "", SearchOptions{}, 4,
			manuscript(append(append(append([]string{}, header...), "  "), append(comments, "!")...)...))
		replace("(?<first>Har)(bor)", "$2$<first>$$", SearchOptions{Regex: true, MatchCase: true, IncludeComments: true}, 4,
			manuscript(append(append([]string{}, header...), "borHar$ harbor HARBOR", "　// borHar$", "<!--", "borHar$", "  -->  ", "borHar$!")...))
	}

	path := filepath.Join(dir, "mixed.md")
	writeManuscript(t, path, "\uFEFF---\r\ntitle: Harbor\r\n---\r\nHarbor\r\nfin\n// Harbor\r<!--\r\nHarbor\n-->\r尾")
	body, file, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	search := FindMatches(body, `(Harbor)\nfin`, SearchOptions{Regex: true, MatchCase: true}, 0)
	if len(search.Matches) != 1 {
		t.Fatalf("mixed matches = %v", search.Matches)
	}
	if _, _, err := file.SaveReplacement(search, "$1!"); err != nil {
		t.Fatal(err)
	}
	assertManuscript(t, path, "\uFEFF---\r\ntitle: Harbor\r\n---\r\nHarbor!\n// Harbor\r<!--\r\nHarbor\n-->\r尾")
}

func TestProjectReplacementSkipsAFileChangedAfterTheSearch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.md")
	writeManuscript(t, path, "# C\n照合語。\n")
	body, file, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	search := FindMatches(body, "照合語", SearchOptions{}, 0)
	// Same number of matches, different text: the confirmed version is gone.
	const external = "# C\n他の人が書いた照合語。\n"
	if err := os.WriteFile(path, []byte(external), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := file.SaveReplacement(search, "照合済"); err != ErrFileChanged {
		t.Fatalf("error = %v, want ErrFileChanged", err)
	}
	assertManuscript(t, path, external)
}
