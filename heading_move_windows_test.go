package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTreeHeadingExtract(t *testing.T) {
	testHeadingExtract(t, false)
}

func TestOutlineHeadingExtract(t *testing.T) {
	testHeadingExtract(t, true)
}

func testHeadingExtract(t *testing.T, outline bool) {
	for _, children := range []bool{true, false} {
		fx := newSessionFixture(t)
		const prefix = "\uFEFF---\r\nstatus: test\r\n---\r\n"
		writePortalTree(t, fx.work, map[string]string{filepath.Base(fx.first): prefix + "# 港\r\n船。\r\n## 桟橋\r\n波。\r\n# 丘\r\n空。"})
		h := startSessionWork(t, portalModes[0], fx)
		deadline := time.Now().Add(5 * time.Second)
		for !h.app.treeData.indexed && time.Now().Before(deadline) {
			h.pump()
		}
		shot := "tree-extract28b"
		if outline {
			shot = "outline-extract28b"
			h.app.panels.showHeadings = true
			h.app.bumpPanels()
			h.view.Frame()
			if _, ok := h.view.Find("現在の原稿の見出し"); !ok {
				t.Fatal("outline missing")
			}
		}
		if err := h.view.RightClick("H1 港、1行目"); err != nil {
			t.Fatal(err)
		}
		if err := h.view.ChooseMenuItem("別ファイルへ切り出す…"); err != nil {
			t.Fatal(err, h.view.Menu())
		}
		h.view.Frame()
		if !children {
			if err := h.view.Click("子階層も含める"); err != nil {
				t.Fatal(err)
			}
		}
		h.view.Frame()
		writeTaskShot(t, shot, h.view.Image())
		if err := h.view.Click("切り出す"); err != nil {
			t.Fatal(err)
		}
		h.view.Frame()
		h.settle()
		want, out := "# 丘\r\n空。", "# 港\n船。\n"
		if children {
			out += "## 桟橋\n波。\n"
		} else {
			want = "## 桟橋\r\n波。\r\n" + want
		}
		if got := readText(t, fx.first); got != prefix+want {
			t.Fatalf("source %q status %s", got, h.app.status)
		}
		path := filepath.Join(filepath.Dir(fx.first), "港"+filepath.Ext(fx.first))
		if got := readText(t, path); got != out {
			t.Fatal(got)
		}
		if _, err := extractSection(&headingMoveFile{body: "# 港"}, outlineHeadingKey{0, 1, "港"}, path, true); err == nil || readText(t, path) != out {
			t.Fatal("collision")
		}
	}
}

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
