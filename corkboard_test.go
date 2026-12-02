package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"thennative/internal/document"
	"thennative/internal/properties"
)

type tauriCorkboardFixture struct {
	ReadCases []struct {
		Name  string `json:"name"`
		MD    string `json:"md"`
		State struct {
			Kind string `json:"kind"`
			Text string `json:"text"`
		} `json:"state"`
	} `json:"readCases"`
	WriteCases []struct {
		Name  string `json:"name"`
		MD    string `json:"md"`
		Text  string `json:"text"`
		Out   string `json:"out"`
		Error string `json:"error"`
	} `json:"writeCases"`
	ConflictFlow struct {
		FirstStatus       string `json:"firstStatus"`
		OverwrittenStatus string `json:"overwrittenStatus"`
		FinalContent      string `json:"finalContent"`
	} `json:"conflictFlow"`
}

func synopsisKindName(kind properties.SynopsisKind) string {
	switch kind {
	case properties.SynopsisNone:
		return "none"
	case properties.SynopsisText:
		return "text"
	case properties.SynopsisReadOnly:
		return "readonly"
	case properties.SynopsisError:
		return "error"
	default:
		return "unknown"
	}
}

func TestCorkboardMatchesTauri(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "tauri_corkboard.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fx tauriCorkboardFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	for _, tc := range fx.ReadCases {
		path := filepath.Join(dir, "read-"+tc.Name+".md")
		if err := os.WriteFile(path, []byte(tc.MD), 0o644); err != nil {
			t.Fatal(err)
		}
		_, file, err := document.Read(path)
		if err != nil {
			t.Fatalf("read %s: %v", tc.Name, err)
		}
		meta, has := file.Metadata()
		kind, text := properties.SynopsisNone, ""
		if has {
			kind, text = properties.Synopsis(meta)
		}
		if gotKind := synopsisKindName(kind); gotKind != tc.State.Kind {
			t.Errorf("read %s: kind = %q, want %q", tc.Name, gotKind, tc.State.Kind)
		}
		if text != tc.State.Text {
			t.Errorf("read %s: text = %q, want %q", tc.Name, text, tc.State.Text)
		}
	}

	for _, tc := range fx.WriteCases {
		path := filepath.Join(dir, "write-"+tc.Name+".md")
		if err := os.WriteFile(path, []byte(tc.MD), 0o644); err != nil {
			t.Fatal(err)
		}
		body, file, err := document.Read(path)
		if err != nil {
			t.Fatalf("write read %s: %v", tc.Name, err)
		}
		meta, _ := file.Metadata()
		nextMeta, werr := properties.WriteSynopsis(meta, tc.Text)
		if tc.Error != "" {
			if werr == nil {
				t.Errorf("write %s: expected error %q, got nil", tc.Name, tc.Error)
			} else if werr.Error() != tc.Error {
				t.Errorf("write %s: error = %q, want %q", tc.Name, werr.Error(), tc.Error)
			}
			continue
		}
		if werr != nil {
			t.Errorf("write %s: unexpected error: %v", tc.Name, werr)
			continue
		}
		got := file.Contents(body)
		if nextMeta != meta {
			got = file.WithMetadata(body, nextMeta).Contents(body)
		}
		if got != tc.Out {
			t.Errorf("write %s:\n got: %q\nwant: %q", tc.Name, got, tc.Out)
		}
	}

	// Verify conflict + overwrite flow matches Tauri's synopsisWriter.ts.
	conflictPath := filepath.Join(dir, "01.md")
	if err := os.WriteFile(conflictPath, []byte("---\nunknown: keep\nsynopsis: 元の概要\n---\n古い本文"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &application{}
	base := app.corkboardDiskRead(conflictPath, true)
	if !base.ok {
		t.Fatal("failed to read base file")
	}
	// External modification before saving synopsis.
	if err := os.WriteFile(conflictPath, []byte("---\nunknown: keep\nsynopsis: 元の概要\n---\n外部変更された本文"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.saveCorkboardSynopsis(conflictPath, "新しい概要", base)
	if !app.prompt.open || app.prompt.kind != "choice" || app.prompt.secondLabel != "この概要で上書きする" {
		t.Fatalf("expected conflict prompt, got %+v", app.prompt)
	}
	// Choose secondary ("この概要で上書きする").
	app.answerPrompt("secondary")
	finalBytes, err := os.ReadFile(conflictPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(finalBytes) != fx.ConflictFlow.FinalContent {
		t.Errorf("conflict final content:\n got: %q\nwant: %q", string(finalBytes), fx.ConflictFlow.FinalContent)
	}
}

func TestCorkboardGridColumns(t *testing.T) {
	cases := []struct {
		width float32
		want  int
	}{
		{180, 1},
		{200, 1},
		{415, 1},
		{416, 2},
		{631, 2},
		{632, 3},
		{912, 4},
	}
	for _, tc := range cases {
		if got := corkboardGridColumns(tc.width); got != tc.want {
			t.Errorf("corkboardGridColumns(%v) = %d, want %d", tc.width, got, tc.want)
		}
	}
}
