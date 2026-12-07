package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTreeHeadingDragMove(t *testing.T) {
	fx := newSessionFixture(t)
	target := filepath.Join(fx.work, "移動先.md")
	const envelope = "\uFEFF---\r\nstatus: test\r\n---\r\n"
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json":    `{"schemaVersion":1,"order":{".":["海辺の記録.md","移動先.md","10-本文"]}}`,
		filepath.Base(fx.first): envelope + "# 港\r\n船。\r\n## 桟橋\r\n波。\r\n# 丘\r\n空。\r\n",
		filepath.Base(target):   "# 灯台\n光。\n",
	})
	h := startSessionWork(t, portalModes[0], fx)
	deadline := time.Now().Add(5 * time.Second)
	for !h.app.treeData.indexed && time.Now().Before(deadline) {
		h.pump()
	}
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := h.view.Find(label)
		if !ok {
			t.Fatalf("missing %s: %q", label, h.view.Texts())
		}
		return r
	}
	drag := func(source, destination ui.Rect, fraction float32, shot string) {
		t.Helper()
		x, y := source.X+source.W/2, source.Y+source.H/2
		dx, dy := destination.X+destination.W/2, destination.Y+destination.H*fraction
		h.view.Press(ui.Point{X: x, Y: y}, 0)
		for n := 1; n <= 8; n++ {
			ratio := float32(n) / 8
			h.view.MoveTo(ui.Point{X: x + (dx-x)*ratio, Y: y + (dy-y)*ratio})
			h.view.Frame()
		}
		if shot != "" {
			captureMove := h.view.Image()
			writeTaskShot(t, shot, captureMove)
		}
		h.view.Release(ui.Point{X: dx, Y: dy})
		h.view.Frame()
		h.settle()
	}
	drag(find("H1 港、1行目"), find("H1 丘、5行目"), .8, "heading-drop")
	if got := readText(t, fx.first); got != envelope+"# 丘\r\n空。\r\n# 港\r\n船。\r\n## 桟橋\r\n波。\r\n" {
		t.Fatalf("within-file move: %q status=%s", got, h.app.status)
	}
	drag(find("H1 港、3行目"), h.treeRow(target).Bounds, .5, "heading-file-drop")
	if got := readText(t, fx.first); got != envelope+"# 丘\r\n空。\r\n" {
		t.Fatalf("source after move: %q status=%s", got, h.app.status)
	}
	if got := readText(t, target); got != "# 灯台\n光。\n# 港\n船。\n## 桟橋\n波。\n" {
		t.Fatalf("target after move: %q", got)
	}
	if got := h.app.active.editor.Text().String(); got != "# 丘\n空。\n" {
		t.Fatalf("open editor after move: %q", got)
	}
}
