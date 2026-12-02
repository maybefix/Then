package document

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTauriManuscriptRoundTrip(t *testing.T) {
	raw, err := os.ReadFile("testdata/tauri-manuscripts.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Revision, Source string
		Cases            []struct {
			Name, Filename, Original, Body, Insert, EditedBody, Saved string
			From, To                                                  int
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Revision == "" || fixture.Source == "" || len(fixture.Cases) == 0 {
		t.Fatal("empty baseline fixture")
	}
	t.Logf("Then %s at %s", fixture.Source, fixture.Revision)
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.Filename)
			writeManuscript(t, path, tc.Original)
			body, file, err := Read(path)
			if err != nil || body != tc.Body {
				t.Fatalf("open = %q, %v; want %q", body, err, tc.Body)
			}
			doc := New(body)
			a, b := RuneRange(doc.Text(), ui.TextInputRange{Start: tc.From, End: tc.To})
			before := doc.State()
			change, changed := doc.Replace(a, b, tc.Insert)
			if !changed || doc.Text().String() != tc.EditedBody {
				t.Fatalf("edit = %q; want %q", doc.Text().String(), tc.EditedBody)
			}
			doc.Record(before, change)
			if _, ok := doc.Undo(); !ok || doc.Text().String() != body {
				t.Fatalf("undo = %q; want %q", doc.Text().String(), body)
			}
			if _, ok := doc.Redo(); !ok || doc.Text().String() != tc.EditedBody {
				t.Fatalf("redo = %q; want %q", doc.Text().String(), tc.EditedBody)
			}

			saved, err := file.Save(path, doc.Text())
			if err != nil {
				t.Fatal(err)
			}
			assertManuscript(t, path, tc.Saved)
			if _, err := saved.Save(path, doc.Text()); err != nil {
				t.Fatal("second save:", err)
			}
			reopened, _, err := Read(path)
			if err != nil || reopened != tc.EditedBody {
				t.Fatalf("reopen = %q, %v; want %q", reopened, err, tc.EditedBody)
			}
		})
	}
}

func TestSaveAsPreservesEnvelopeAndLeavesExternalEditIntact(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "原稿.md")
	const header = "\uFEFF---\r\ntitle: 原稿\r\n---\r\n"
	writeManuscript(t, path, header+"原文\r\n")
	_, file, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	// A change invisible in the editor still has to be detected on disk.
	const external = "---\r\ntitle: 原稿\r\n---\r\n原文\r\n"
	writeManuscript(t, path, external)
	snapshot := New("本文を編集中。\n").Text()
	if _, err := file.Save(path, snapshot); !errors.Is(err, ErrFileChanged) {
		t.Fatalf("save after external change: %v", err)
	}
	assertManuscript(t, path, external)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Save(path, snapshot); !errors.Is(err, ErrFileChanged) {
		t.Fatalf("save after external removal: %v", err)
	}
	copyPath := filepath.Join(dir, "別名.txt")
	if _, err := file.Save(copyPath, snapshot); err != nil {
		t.Fatal(err)
	}
	assertManuscript(t, copyPath, header+"本文を編集中。\r\n")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(copyPath) {
		t.Fatalf("directory after conflict and Save As: %v, %v", entries, err)
	}
}

func TestAddingBodyAfterFrontMatterAtEOF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "本文.md")
	const header = "---\r\ntitle: 見出し\r\n---"
	writeManuscript(t, path, header)
	body, file, err := Read(path)
	if err != nil || body != "" {
		t.Fatalf("open = %q, %v", body, err)
	}
	if _, err := file.Save(path, New("本文").Text()); err != nil {
		t.Fatal(err)
	}
	assertManuscript(t, path, header+"\r\n本文")
}

func writeManuscript(t *testing.T, path, value string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(value), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSaveReplacementKeepsEnvelopeAndMixedLineEndings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "原稿.md")
	const header = "\uFEFF---\r\ntitle: Harbor\r\n---\r\n"
	writeManuscript(t, path, header+"最初\r\nHarbor\nつづき\rHarbor\r\n// Harbor\n")
	body, file, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	draft := "未保存 " + body
	search := FindMatches(draft, `(Har)(bor)`, SearchOptions{Regex: true}, 0)
	next, saved, err := file.SaveReplacement(search, "$2$1")
	if err != nil || len(search.Matches) != 2 || next != "未保存 最初\nborHar\nつづき\nborHar\n// Harbor\n" {
		t.Fatalf("body %q, matches %v, error %v", next, search.Matches, err)
	}
	assertManuscript(t, path, header+"未保存 最初\r\nborHar\nつづき\rborHar\r\n// Harbor\n")

	// The newline terminating the body before the comment touches an excluded
	// range. A replace must leave it alone even though the regex matches it.
	search = FindMatches(next, "borHar\n", SearchOptions{Regex: true}, 0)
	if got, _, err := saved.SaveReplacement(search, ""); err != nil ||
		len(search.Matches) != 1 || got != "未保存 最初\nつづき\nborHar\n// Harbor\n" {
		t.Fatalf("found replacements did not match the count: %q, %v, %v", got, search.Matches, err)
	}
	assertManuscript(t, path, header+"未保存 最初\r\nつづき\rborHar\r\n// Harbor\n")
}

func assertManuscript(t *testing.T, path, want string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != want {
		t.Fatalf("saved file = %q, %v; want %q", raw, err, want)
	}
}
