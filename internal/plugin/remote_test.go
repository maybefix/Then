package plugin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestBundleLimits(t *testing.T) {
	data, err := os.ReadFile("../../docs/examples/uppercase.json")
	if err != nil {
		t.Fatal(err)
	}
	d := Download{Source: "https://example.org/uppercase.json"}
	if err = json.Unmarshal(data, &d.Bundle); err != nil {
		t.Fatal(err)
	}
	if err = d.validate(true); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"http://example.org", "https://a:b@example.org", "https://example.org/?token=a", "file:///example"} {
		if validSource(source) {
			t.Fatal(source)
		}
	}
	for _, id := range []string{"..", "then.writing-session", "example.todo-board", "a/b", "a..b"} {
		x := d
		x.Bundle.Manifest.ID = id
		if x.validate(false) == nil {
			t.Fatal(id)
		}
	}
	next := d
	next.Bundle.Manifest.Version = "1.0.10"
	if next.CheckUpdate(d) != nil || d.CheckUpdate(next) == nil {
		t.Fatal("wrong version order")
	}
	next.Source = "https://other.example.org/uppercase.json"
	if next.CheckUpdate(d) == nil {
		t.Fatal("changed origin")
	}
	next.Source = d.Source
	next.Bundle.Manifest.ID = "demo.other"
	if next.CheckUpdate(d) == nil {
		t.Fatal("changed ID")
	}
	d.Bundle.Manifest.Permissions = []Permission{PermViews}
	if result, e := d.Run("secret"); e != nil || result != "" {
		t.Fatal("selection exposed without permission", e)
	}
	d.Bundle.Manifest.Permissions = []Permission{PermViews, PermStorage}
	if d.validate(false) == nil {
		t.Fatal("unexpected permission")
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/ok", 302)
			return
		}
		if r.URL.Path == "/ok" {
			w.Write(data)
			return
		}
		w.Write([]byte(strings.Repeat(" ", maxBundle+1)))
	}))
	defer srv.Close()
	for _, path := range []string{"/redirect", "/large"} {
		if _, err := FetchBundle(context.Background(), srv.Client(), srv.URL+path); err == nil {
			t.Fatal(path)
		}
	}
}
