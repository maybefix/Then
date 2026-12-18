package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/plugin"
)

func TestExternalStore(t *testing.T) {
	data, err := os.ReadFile("docs/examples/go/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var b plugin.Bundle
	if err = json.Unmarshal(data, &b.Manifest); err != nil {
		t.Fatal(err)
	}
	build := func(version string) []byte {
		path := filepath.Join(t.TempDir(), "example.exe")
		if out, e := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w -X main.version="+version, "-o", path, "./docs/examples/go").CombinedOutput(); e != nil {
			t.Fatalf("%s %v", out, e)
		}
		bin, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		m := b.Manifest
		m.Version = version
		pkg, e := plugin.PackNative(m, bin)
		if e != nil {
			t.Fatal(e)
		}
		return pkg
	}
	first, second := build("1.0.0"), build("1.1.0")
	var version atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch version.Load() {
		case 0:
			w.Write(first)
		case 1:
			w.Write(second)
		default:
			w.Write(second[:len(second)-1])
		}
	}))
	defer srv.Close()
	client := srv.Client()
	root, file, _ := makePluginTestProject(t)
	project, err := document.ReadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	_, doc, err := document.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	posted := make(chan func(), 32)
	a := &application{settings: defaultWritingSettings(), theme: "default", statePath: filepath.Join(t.TempDir(), "app-state.json"), postFileResult: func(f func()) { posted <- f }}
	a.setProject(project)
	tab := a.addTab("小説Then", doc)
	a.initNativePlugins()
	defer a.destroyPluginRuntime()
	v := ui.NewTester(a.view, 980, 680)
	v.UseScreenReader()
	v.Frame()
	click := func(label string) {
		t.Helper()
		n, ok := v.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		v.ClickAt(ui.Point{X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2})
		v.Frame()
	}
	a.openPluginManager()
	v.Frame()
	click("外部から追加")
	st := &a.plugins.store
	st.transfer.url.Set(srv.URL + "/plugin.thenplugin")
	fetch := func(old *externalPlugin) {
		t.Helper()
		st.transfer.client = client
		if old == nil {
			click("ダウンロードして確認")
		} else {
			click("更新を確認")
		}
		for st.transfer.busy {
			select {
			case apply := <-posted:
				apply()
			case <-time.After(5 * time.Second):
				t.Fatal("timeout")
			}
		}
		v.Frame()
		if st.transfer.pending == nil {
			t.Fatal(st.transfer.message)
		}
	}
	fetch(nil)
	writeNativePluginShot(t, "external-review-20261215", v.Image())
	if a.entryIndex(b.Manifest.ID) >= 0 {
		t.Fatal("installed before confirmation")
	}
	click("インストール")
	i := a.entryIndex(b.Manifest.ID)
	if i < 0 || !a.plugins.entries[i].active {
		t.Fatal("not activated")
	}
	ext := a.plugins.entries[i].impl.(*externalPlugin)

	if err := ext.download.CheckUpdate(ext.download); err == nil {
		t.Fatal("accepted same version")
	}
	bad := ext.download
	bad.Bundle.Manifest.Version = "1.0.1"
	if err := a.installDownload(bad); err == nil || !a.plugins.entries[i].active || a.plugins.entries[i].manifest.Version != "1.0.0" {
		t.Fatal("rollback", err)
	}
	v.Frame()
	v.Advance(5 * time.Second)
	v.Frame()
	version.Store(1)
	fetch(ext)
	writeNativePluginShot(t, "external-update-20261215", v.Image())
	click("更新する")
	if a.plugins.entries[i].manifest.Version != "1.1.0" {
		t.Fatal("update failed")
	}
	version.Store(2)
	if _, err = plugin.FetchBundle(context.Background(), client, srv.URL); err == nil {
		t.Fatal("bad checksum")
	}
	fresh := &application{statePath: a.statePath}
	fresh.initNativePlugins()

	j := fresh.entryIndex(b.Manifest.ID)
	if j < 0 || fresh.plugins.entries[j].manifest.Version != "1.1.0" {
		t.Fatal("previous version lost")
	}
	fresh.destroyPluginRuntime()
	click("大文字変換を開く")
	tab.editor.SelectMatch(document.Match{Start: 0, End: 6})
	v.Frame()
	before := v.Image()
	writeNativePluginShot(t, "ipc-before", before)
	v.ClickAt(ui.Point{X: 760, Y: 250})
	v.Frame()
	after := v.Image()
	writeNativePluginShot(t, "ipc-output", after)
	changed := false
	for y := 330; y < 353; y++ {
		for x := 637; x < 908; x++ {
			if before.At(x, y) != after.At(x, y) {
				changed = true
			}
		}
	}
	if !changed {
		t.Fatal("plugin result did not repaint")
	}
	a.openPluginManager()
	v.Frame()
	st.query.Set("外部")
	v.Frame()
	click("大文字変換の詳細")
	click("プラグインを削除")
	click("削除を確定")
	if ds, err := plugin.Downloads(a.downloadDir()); err != nil || len(ds) != 0 || a.entryIndex(b.Manifest.ID) >= 0 {
		t.Fatal(ds, err)
	}
}
