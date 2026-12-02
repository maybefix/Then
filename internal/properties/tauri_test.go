package properties

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"thennative/internal/document"
)

// testdata/tauri_6b8766b.json holds what 6b8766b's propertyModel.ts,
// frontmatterYaml.ts, frontmatter.ts and synopsis.ts give for the same cases
// (.tmp/properties/run-tauri.mjs, yaml 2.9.1).
type tauriResults struct {
	Analyze []struct {
		Text   string
		Keys   []string
		Errors []struct {
			Line    int
			Message string
		}
		Count int
	}
	Read []struct {
		Text     string
		Settings map[string]Type
		Sheet    struct {
			Rows []struct {
				Key       string
				Type      Type
				Value     any
				ReadOnly  *string
				Raw       string
				StartLine int
				LineCount int
			}
			Errors []any
		}
	}
	Ops []struct {
		Op, Text, Key, Next, Newline string
		Type                         Type
		Value                        any
		Settings                     map[string]Type
		Set                          string
		Result                       struct {
			Ok    json.RawMessage
			Error *string
		}
	}
	Replace []struct {
		Markdown, Metadata, Result string
		Parsed                     struct {
			Metadata       string
			HasFrontMatter bool
		}
	}
	Synopsis []struct {
		Metadata, Text string
		Read           struct {
			Kind string
			Text string
		}
		Write struct {
			Ok    *string
			Error *string
		}
	}
}

func loadTauri(t *testing.T) tauriResults {
	t.Helper()
	data, err := os.ReadFile("testdata/tauri_6b8766b.json")
	if err != nil {
		t.Fatal(err)
	}
	var r tauriResults
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func valueOf(raw any) Value {
	switch v := raw.(type) {
	case nil:
		return Value{}
	case string:
		return TextValue(v)
	case bool:
		return BoolValue(v)
	case []any:
		items := []string{}
		for _, item := range v {
			items = append(items, item.(string))
		}
		return ListValue(items)
	}
	panic("value")
}

func plain(v Value) any {
	switch v.Kind {
	case Scalar:
		return v.Text
	case Bool:
		return v.Bool
	case Items:
		items := []any{}
		for _, item := range v.List {
			items = append(items, item)
		}
		return items
	}
	return nil
}

func TestAnalyzeMatchesTauri(t *testing.T) {
	for _, c := range loadTauri(t).Analyze {
		got := Analyze(c.Text)
		if Count(c.Text) != c.Count {
			t.Errorf("%q: count %d, Tauri %d", c.Text, Count(c.Text), c.Count)
		}
		if len(got.Errors) > 0 != (len(c.Errors) > 0) {
			t.Errorf("%q: errors %v, Tauri %v", c.Text, got.Errors, c.Errors)
			continue
		}
		if len(c.Errors) == 0 && !reflect.DeepEqual(got.Keys, c.Keys) && (len(got.Keys) > 0 || len(c.Keys) > 0) {
			t.Errorf("%q: keys %q, Tauri %q", c.Text, got.Keys, c.Keys)
		}
		// The first problem: same line and message. yaml.v3 reports one
		// mistake where the yaml package may report several.
		if len(c.Errors) > 0 && (got.Errors[0].Line != c.Errors[0].Line || got.Errors[0].Message != c.Errors[0].Message) {
			t.Errorf("%q: first error %v, Tauri %v", c.Text, got.Errors[0], c.Errors[0])
		}
	}
}

func TestReadMatchesTauri(t *testing.T) {
	for _, c := range loadTauri(t).Read {
		sheet := Read(c.Text, Settings(c.Settings))
		if len(sheet.Errors) > 0 != (len(c.Sheet.Errors) > 0) {
			t.Errorf("%q: errors %v, Tauri %v", c.Text, sheet.Errors, c.Sheet.Errors)
			continue
		}
		if len(sheet.Rows) != len(c.Sheet.Rows) {
			t.Errorf("%q: %d rows, Tauri %d", c.Text, len(sheet.Rows), len(c.Sheet.Rows))
			continue
		}
		for i, want := range c.Sheet.Rows {
			got := sheet.Rows[i]
			readOnly := ""
			if want.ReadOnly != nil {
				readOnly = *want.ReadOnly
			}
			if got.Key != want.Key || got.Type != want.Type || string(got.ReadOnly) != readOnly || got.Raw != want.Raw ||
				got.StartLine != want.StartLine || got.LineCount != want.LineCount || !reflect.DeepEqual(plain(got.Value), want.Value) {
				t.Errorf("%q settings %v row %d:\n got  %+v %v\n want %+v", c.Text, c.Settings, i, got, plain(got.Value), want)
			}
		}
	}
}

func TestEditsMatchTauri(t *testing.T) {
	for _, op := range loadTauri(t).Ops {
		var got string
		var err error
		var added []Added
		switch op.Op {
		case "set":
			got, err = SetValue(op.Text, op.Key, op.Type, valueOf(op.Value), Settings(op.Settings))
		case "rename":
			got, err = Rename(op.Text, op.Key, op.Next)
		case "remove":
			got, err = Remove(op.Text, op.Key)
		case "add":
			got, err = Add(op.Text, op.Key, op.Type, valueOf(op.Value))
		case "missing":
			set := Set{ID: "t", Name: "テンプレート", Metadata: op.Set}
			if op.Set == "article" {
				set = ArticleSet
			}
			got, added, err = AddMissing(op.Text, set, Settings(op.Settings))
		case "format":
			newline := op.Newline
			if newline == "" {
				newline = "\n"
			}
			got = Format(op.Key, op.Type, valueOf(op.Value), newline)
		}
		if op.Result.Error != nil {
			if err == nil {
				t.Errorf("%s %q %q: no error, Tauri %q", op.Op, op.Text, op.Key, *op.Result.Error)
			} else if err.Error() != *op.Result.Error {
				t.Errorf("%s %q %q: error %q, Tauri %q", op.Op, op.Text, op.Key, err, *op.Result.Error)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s %q %q: %v", op.Op, op.Text, op.Key, err)
			continue
		}
		if op.Op == "missing" {
			var want struct {
				Metadata string
				Added    []struct {
					Key  string
					Type *Type
				}
			}
			_ = json.Unmarshal(op.Result.Ok, &want)
			if got != want.Metadata || len(added) != len(want.Added) {
				t.Errorf("missing %q: %q %v, Tauri %q %v", op.Text, got, added, want.Metadata, want.Added)
				continue
			}
			for i, a := range want.Added {
				wantType := Type("")
				if a.Type != nil {
					wantType = *a.Type
				}
				if added[i].Key != a.Key || added[i].Type != wantType {
					t.Errorf("missing %q added %d: %v, Tauri %v %v", op.Text, i, added[i], a.Key, wantType)
				}
			}
			continue
		}
		var want string
		_ = json.Unmarshal(op.Result.Ok, &want)
		if got != want {
			t.Errorf("%s %q %q %v:\n got  %q\n want %q", op.Op, op.Text, op.Key, op.Value, got, want)
		}
	}
}

func TestReplaceFrontMatterMatchesTauri(t *testing.T) {
	for _, c := range loadTauri(t).Replace {
		if got := document.ReplaceFrontMatter(c.Markdown, c.Metadata); got != c.Result {
			t.Errorf("%q with %q:\n got  %q\n want %q", c.Markdown, c.Metadata, got, c.Result)
		}
	}
}

func TestSynopsisMatchesTauri(t *testing.T) {
	kinds := map[SynopsisKind]string{SynopsisNone: "none", SynopsisText: "text", SynopsisReadOnly: "readonly", SynopsisError: "error"}
	for _, c := range loadTauri(t).Synopsis {
		kind, text := Synopsis(c.Metadata)
		if kinds[kind] != c.Read.Kind || text != c.Read.Text {
			t.Errorf("%q: %s %q, Tauri %s %q", c.Metadata, kinds[kind], text, c.Read.Kind, c.Read.Text)
		}
		got, err := WriteSynopsis(c.Metadata, c.Text)
		switch {
		case c.Write.Error != nil:
			if err == nil || err.Error() != *c.Write.Error {
				t.Errorf("write %q %q: %v, Tauri %q", c.Metadata, c.Text, err, *c.Write.Error)
			}
		case err != nil:
			t.Errorf("write %q %q: %v", c.Metadata, c.Text, err)
		case strings.TrimSuffix(got, "\n") != *c.Write.Ok && got != *c.Write.Ok:
			t.Errorf("write %q %q: %q, Tauri %q", c.Metadata, c.Text, got, *c.Write.Ok)
		}
	}
}
