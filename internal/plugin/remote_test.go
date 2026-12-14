package plugin

import (
	"bytes"
	"testing"
)

func TestBundleLimits(t *testing.T) {
	m := Manifest{ID: "demo.test", SchemaVersion: 1, Version: "1.0.0", Name: "test", Main: NativeMain}
	data, err := PackNative(m, []byte("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	src := "https://example.org/sample.thenplugin"
	d, err := readBundle(src, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"http://example.org", "file:///test", "https://a:b@example.org", "https://example.org/?token=x"} {
		if validSource(s) {
			t.Fatal(s)
		}
	}
	next := d
	next.Bundle.Manifest.Version = "1.0.10"
	if next.CheckUpdate(d) != nil || d.CheckUpdate(next) == nil {
		t.Fatal("version")
	}
	next.Source = "https://example.org/other"
	if next.CheckUpdate(d) == nil {
		t.Fatal("origin")
	}
	data[len(data)-1] ^= 1
	for _, b := range [][]byte{data, []byte("THEN-GO1"), []byte("{}")} {
		if _, e := readBundle(src, bytes.NewReader(b)); e == nil {
			t.Fatal("invalid package accepted")
		}
	}
	for _, id := range []string{"..", "then.writing-session", "example.todo-board", "a/b", "a..b"} {
		m.ID = id
		if _, e := PackNative(m, []byte("x")); e == nil {
			t.Fatal(id)
		}
	}
}
