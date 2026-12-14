package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"thennative/internal/plugin"
)

func TestGoPlugin(t *testing.T) {
	m := plugin.Manifest{SchemaVersion: 1, ID: "demo.go-uppercase", Version: "1.0.0", Name: "大文字変換", Permissions: []plugin.Permission{plugin.PermViews, plugin.PermDocumentSelection}}
	test := func(src, input, expected string) {
		t.Helper()
		data, err := build(src, m)
		if err != nil {
			t.Fatal(err)
		}
		local := filepath.Join(t.TempDir(), "example.thenplugin")
		if err = os.WriteFile(local, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = plugin.ReadLocalBundle(local); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
		defer server.Close()
		d, err := plugin.FetchBundle(context.Background(), server.Client(), server.URL+"/demo.thenplugin")
		if err != nil {
			t.Fatal(err)
		}
		if output, err := d.Run(input); err != nil || output != expected {
			t.Fatalf("output %q, err %v", output, err)
		}
	}
	test("../../docs/examples/go/transform.go", "Thenのabc", "THENのABC")
	src := filepath.Join(t.TempDir(), "probe.go")
	if err := os.WriteFile(src, []byte(`package main
 import "os"
 func Transform(s string)string{
 if _,e:=os.ReadFile("go.mod");e==nil||len(os.Environ())!=0||s!=""{return "unexpected access"}
 return "ok"
 }`), 0600); err != nil {
		t.Fatal(err)
	}
	m.Permissions = []plugin.Permission{plugin.PermViews}
	test(src, "secret", "ok")
}
