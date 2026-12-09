package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/egoist/mygo/ui"
)

// treePoint is a point on the uncovered left part of a tree row.
func (h *portalHarness) treePoint(path string) (float32, float32) {
	h.t.Helper()
	tree := &fileOpsHarness{t: h.t, view: h.view}
	tree.reveal(path)
	row := h.treeRow(path).Bounds
	x, y := row.X+min(row.W/3, 40), row.Y+row.H/2
	if overlaps(ui.Rect{X: x, Y: y, W: 1, H: 1}, h.panelBox("この場面")) {
		h.t.Fatalf("row %s at %v is under the scene panel", path, row)
	}
	return x, y
}

// chooseInTree clicks a tree row with Ctrl/⌘, adding or taking it away.
func (h *portalHarness) chooseInTree(path string) {
	h.t.Helper()
	x, y := h.treePoint(path)
	h.view.Press(ui.Point{X: x, Y: y}, ui.Cmd)
	h.view.Release(ui.Point{X: x, Y: y})
	h.view.Frame()
}

// dragToMaterials drags a tree row onto the 「素材」 section.
func (h *portalHarness) dragToMaterials(path string) {
	h.t.Helper()
	x0, y0 := h.treePoint(path)
	group, ok := h.view.AccessByRole(ui.RoleGroup, "素材")
	if !ok {
		h.t.Fatal("materials drop target unavailable")
	}
	x1, y1 := group.Bounds.X+group.Bounds.W/2, group.Bounds.Y+12
	if !overlaps(ui.Rect{X: x1, Y: y1, W: 1, H: 1}, h.panelBox("この場面")) {
		h.t.Fatalf("target %v outside the scene panel", group.Bounds)
	}
	h.view.Press(ui.Point{X: x0, Y: y0}, 0)
	for i := 1; i <= 8; i++ {
		fraction := float32(i) / 8
		h.view.MoveTo(ui.Point{X: x0 + (x1-x0)*fraction, Y: y0 + (y1-y0)*fraction})
		h.view.Frame()
	}
	h.view.Release(ui.Point{X: x1, Y: y1})
	h.view.Frame()
	h.view.Frame()
}

func (h *portalHarness) waitIdle() {
	h.t.Helper()
	for h.app.busy {
		h.pump()
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBinderMaterialMultiDropAndClosedUndo(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			note := filepath.Join(fx.work, "資料", "人物", "汐見.md")
			memo := filepath.Join(fx.work, "資料", "海図.md")
			lamp := filepath.Join(fx.work, "資料", "灯台.md")
			route := filepath.Join(fx.work, "資料", "航路.md")
			tide := filepath.Join(fx.work, "資料", "潮#目.md")
			head := "\uFEFF---\r\nstatus: 下書き\r\nmaterials: "
			tail := "\r\n---\r\n# 海辺\r\nHarbor の朝。\nCR の行\r\n"
			draft := head + "['[[航路]]', '[[汐見]]']" + tail
			writePortalTree(t, fx.work, map[string]string{
				".then/project.json": `{"schemaVersion":1,"materialsFolder":"資料","order":{".":["海辺の記録.md","資料","10-本文"]}}`,
				"海辺の記録.md":           draft,
				"資料/人物/汐見.md":        "人物ノート\n",
				"資料/地名/汐見.md":        "地名ノート\n",
				"資料/航路.md":           "航路ノート\n",
				"資料/灯台.md":           "灯台ノート\n",
				"資料/海図.md":           "海図\n",
				"資料/潮#目.md":          "書けない名前\n",
			})
			h := startSessionWork(t, mode, fx)
			first := h.app.active
			clock := enableAutosave(h, filepath.Join(fx.base, "recovery"))
			h.openAuxPanel("この場面")
			h.waitLinkIndex()
			if !h.app.treeSelect.has(fx.first) || len(h.app.treeSelect.paths) != 1 {
				t.Fatalf("selection does not start at the shown file: %v", h.app.treeSelect.paths)
			}

			// The shown manuscript is chosen at first; with it in the drag the
			// section refuses the drop (Tauri's dragState.notes).
			for _, path := range []string{lamp, memo, tide, route} {
				h.chooseInTree(path)
			}
			if h.app.active != first {
				t.Fatal("Ctrl/⌘ click opened a file")
			}
			h.dragToMaterials(lamp)
			if metadata, _ := first.file.Metadata(); !strings.Contains(metadata, "materials: ['[[航路]]', '[[汐見]]']") {
				t.Fatalf("drop with a manuscript chosen changed %q", metadata)
			}
			h.chooseInTree(fx.first)
			order := h.app.treeSelect.inOrder("")
			names := map[string]string{memo: "海図", lamp: "灯台"}
			var expected []string
			for _, path := range order {
				if name, ok := names[path]; ok {
					expected = append(expected, name)
				}
			}
			if len(order) != 4 || len(expected) != 2 {
				t.Fatalf("chosen %q", order)
			}
			if !h.treeRowSelected(lamp) || !h.treeRowSelected(memo) || h.app.treeSelect.has(fx.first) {
				t.Fatal("chosen rows are not marked")
			}
			h.dragToMaterials(lamp)
			// One write, in the tree's order, as a block list (Tauri's addMaterials gives the same bytes).
			if strings.Join(expected, ",") != "海図,灯台" {
				t.Fatalf("tree order %q", expected)
			}
			added := "\r\n  - \"[[航路]]\"\r\n  - \"[[汐見]]\"\r\n  - \"[[海図]]\"\r\n  - \"[[灯台]]\""
			if metadata, _ := first.file.Metadata(); !strings.Contains(metadata, "materials:"+added) {
				t.Fatalf("multi drop wrote %q, want %s", metadata, added)
			}
			h.find("「灯台」を素材から外す")
			h.find("「海図」を素材から外す")
			h.linkCapture("materials-multi-drop")
			h.saveNow(clock, first)
			dropped := strings.TrimSuffix(head, " ") + added + tail
			if got := readText(t, fx.first); got != dropped {
				t.Fatalf("after drop %q, want %q", got, dropped)
			}
			h.waitLinkIndex()

			fixed := strings.Replace(dropped, "\"[[汐見]]\"", "\"[[人物/汐見]]\"", 1)
			fix := func() {
				t.Helper()
				h.clickRole(ui.RoleButton, "汐見")
				h.find("リンクの行き先")
				h.click("リンクを「人物/汐見」に直して開く")
				h.waitIdle()
				if h.app.active.file.Path != note {
					t.Fatalf("fix opened %s", h.app.active.file.Path)
				}
				if got := readText(t, fx.first); got != fixed {
					t.Fatalf("fixed %q, want %q", got, fixed)
				}
				h.find("リンクを「人物/汐見」に直しました")
				tab := h.tabOf(fx.first)
				h.click(tab.name() + "を閉じる")
				for _, open := range h.app.tabs {
					if samePath(open.file.Path, fx.first) {
						t.Fatal("manuscript tab stays open")
					}
				}
			}
			reopen := func() {
				t.Helper()
				h.open(fx.first)
				h.waitLinkIndex()
				h.find("「灯台」を素材から外す")
			}

			// Closed tab: written back from disk against the hash read.
			fix()
			h.click("元に戻す")
			h.waitIdle()
			h.find("リンクを「汐見」に戻しました")
			if got := readText(t, fx.first); got != dropped {
				t.Fatalf("closed undo %q, want %q", got, dropped)
			}
			h.linkCapture("material-closed-undo")

			// Changed outside: left as it is.
			reopen()
			fix()
			changed := fixed + "外で足した行\n"
			if err := os.WriteFile(fx.first, []byte(changed), 0o644); err != nil {
				t.Fatal(err)
			}
			h.click("元に戻す")
			h.waitIdle()
			h.find("リンクを戻しませんでした（そのファイルが変わっています）")
			if got := readText(t, fx.first); got != changed {
				t.Fatalf("changed file was rewritten: %q", got)
			}
			if err := os.WriteFile(fx.first, []byte(dropped), 0o644); err != nil {
				t.Fatal(err)
			}

			// A write that fails says so and keeps the fixed bytes.
			reopen()
			fix()
			name, err := syscall.UTF16PtrFromString(fx.first)
			if err != nil {
				t.Fatal(err)
			}
			handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
				nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
			if err != nil {
				t.Fatal(err)
			}
			h.click("元に戻す")
			h.waitIdle()
			_ = syscall.CloseHandle(handle)
			h.find("戻したリンクを保存できませんでした")
			if got := readText(t, fx.first); got != fixed {
				t.Fatalf("failed undo changed %q", got)
			}
			if err := os.WriteFile(fx.first, []byte(dropped), 0o644); err != nil {
				t.Fatal(err)
			}

			// Closed and opened again: the new tab takes the undo.
			reopen()
			fix()
			reopened := h.open(fx.first)
			h.click("元に戻す")
			h.find("リンクを「汐見」に戻しました")
			if metadata, _ := reopened.file.Metadata(); !strings.Contains(metadata, "materials:"+added) {
				t.Fatalf("reopened undo %q", metadata)
			}
			h.saveNow(clock, reopened)
			if got := readText(t, fx.first); got != dropped {
				t.Fatalf("reopened undo wrote %q, want %q", got, dropped)
			}
			for _, path := range []string{note, memo, lamp, route, tide} {
				if strings.Contains(readText(t, path), "materials") {
					t.Fatalf("note %s changed", path)
				}
			}
		})
	}
}

func (h *portalHarness) treeRowSelected(path string) bool {
	h.t.Helper()
	return h.treeRow(path).Selected
}
