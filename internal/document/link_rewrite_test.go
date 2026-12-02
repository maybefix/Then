package document

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkRewriteValidatesNewDestination(t *testing.T) {
	const original = "\uFEFF---\r\nkey: '[[旧#見出し|表示]]'\r\n---\r\n// [[旧]]\r@[[旧.md]]\n"
	for _, tc := range []struct {
		name, want string
		unresolved int
	}{
		{"新.md", "\uFEFF---\r\nkey: '[[新.md#見出し|表示]]'\r\n---\r\n// [[新.md]]\r@[[新.md]]\n", 0},
		{"新#注.md", "\uFEFF---\r\nkey: '[[旧#見出し|表示]]'\r\n---\r\n// [[旧]]\r@[[新#注.md]]\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "原稿.md")
			old, next := filepath.Join(root, "旧.md"), filepath.Join(root, tc.name)
			for path, text := range map[string]string{source: original, old: "旧", filepath.Join(root, "新.txt"): "新"} {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			before, err := ReadLinkIndex(root, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(old, next); err != nil {
				t.Fatal(err)
			}
			after, err := ReadLinkIndex(root, before, nil)
			if err != nil {
				t.Fatal(err)
			}
			plan := NewLinkRewrite(before, after, func(name string) (string, bool) { return next, name == old })
			if files := plan.Sources(); len(files) != 1 || files[0] != source {
				t.Fatalf("sources %q", files)
			}
			got, changed, unresolved := plan.Rewrite(source, original)
			if got != tc.want || !changed || unresolved != tc.unresolved {
				t.Fatalf("rewrite %q, changed %v, unresolved %d", got, changed, unresolved)
			}
			for _, link := range scanFileLinks(got, false) {
				if link.Target == "旧" {
					continue
				}
				if found := after.Candidates(link); len(found) != 1 || found[0].Path != next {
					t.Fatalf("%q resolves to %v, want %q", link.Target, found, next)
				}
			}
		})
	}
}
