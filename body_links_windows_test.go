package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func readLinkFixture(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (h *portalHarness) bodyLinkPoint(needle string) (float32, float32) {
	h.t.Helper()
	h.view.Frame()
	label := "縦書き本文"
	if h.app.active.settings.horizontal {
		label = "横書き本文"
	}
	editor := h.app.active.editor
	body := editor.Text()
	before, _, ok := strings.Cut(body.String(), needle)
	if !ok {
		h.t.Fatalf("missing %q in %s", needle, body.String())
	}
	at := len([]rune(before))
	canvas := h.box(label)
	r, _, ok := editor.BoundsForRange(document.UTF16Range(body, at, at+1))
	if !ok {
		h.t.Fatalf("link %q outside %v, %v", needle, canvas, r)
	}
	return canvas.X + r.X + r.W/2, canvas.Y + r.Y + r.H/2
}

func TestBinderBodyLinks(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			person := filepath.Join(fx.work, "資料", "人物", "汐見.md")
			const body = "\uFEFF---\r\nstatus: 下書き\r\n---\r\n本文 [[航路]]\r\n// [[汐見#岬|人]]\n@[[資料/航路.md]]\r\n// [[未作成]]\r\n"
			writePortalTree(t, fx.work, map[string]string{
				".then/project.json": `{"schemaVersion":1,"materialsFolder":"資料"}`,
				"海辺の記録.md":           body,
				"資料/人物/汐見.md":        "人物ノート\n[[航路]]\n",
				"資料/地名/汐見.md":        "地名ノート\n",
				"資料/航路.md":           "航路ノート\n",
			})
			h := startSessionWork(t, mode, fx)
			if h.app.panels.outline.status == panelOpen {
				h.click("ファイル・見出しパネルを閉じる")
			}
			draft := h.app.active
			h.waitLinkIndex()
			view := h.view
			click := func(needle string, mods ui.Modifiers) {
				x, y := h.bodyLinkPoint(needle)
				view.Press(ui.Point{X: x, Y: y}, mods)
				view.Release(ui.Point{X: x, Y: y})
				h.settle()
				view.Advance(time.Second)
			}
			// Ctrl/⌘ outside a link selects the source line, as ProseMirror's
			// paragraph selection does in 6b8766b; on a link it opens.
			selectsLine := func(needle string) {
				t.Helper()
				text := draft.editor.Text()
				before, _, _ := strings.Cut(text.String(), needle)
				start, end := text.LineRange(text.LineAt(len([]rune(before))))
				if got := draft.editor.Selection(); got.Range != document.UTF16Range(text, start, end) {
					t.Fatalf("Ctrl click on %q selected %v, want line %d-%d", needle, got, start, end)
				}
			}
			click("航路]]", ui.Cmd)
			if h.app.active != draft || h.app.linkChoice.open {
				t.Fatal("plain name in manuscript opened")
			}
			selectsLine("本文 [[航路]]")
			draft.editor.JumpToLine(0)
			click("// [[汐見", ui.Cmd)
			if h.app.linkChoice.open {
				t.Fatal("Ctrl click before a link opened it")
			}
			selectsLine("// [[汐見")
			draft.editor.JumpToLine(0)
			click("本文", 0)
			if draft.editor.SelectedLength() != 0 {
				t.Fatal("plain click selected text")
			}
			draft.editor.JumpToLine(1)
			h.linkCapture("body-link-states")
			click("汐見#", 0)
			if h.app.linkChoice.open {
				t.Fatal("same-line click opened a link")
			}
			view.Key(ui.Cmd, ui.KeyA)
			click("汐見#", ui.Cmd)
			if h.app.linkChoice.open {
				t.Fatal("link opened from a selection")
			}
			draft.editor.JumpToLine(0)
			x, y := h.bodyLinkPoint("汐見#")
			x2, y2 := h.bodyLinkPoint("|人")
			view.MoveTo(ui.Point{X: x, Y: y})
			view.Press(ui.Point{X: x, Y: y}, 0)
			down := draft.editor.Selection()
			view.MoveTo(ui.Point{X: x2, Y: y2})
			move := draft.editor.Selection()
			view.Release(ui.Point{X: x2, Y: y2})
			h.settle()
			if h.app.linkChoice.open || draft.editor.SelectedLength() == 0 {
				t.Fatalf("drag (%v,%v) to (%v,%v): down %v move %v final %v, choice %v", x, y, x2, y2, down, move, draft.editor.Selection(), h.app.linkChoice.open)
			}
			view.Advance(time.Second)
			draft.editor.JumpToLine(1)
			click("汐見#", ui.Cmd)
			h.find("リンクの行き先")
			h.linkCapture("body-link-choices")
			h.click("リンクを「人物/汐見」に直して開く")
			if h.app.active.file.Path != person {
				t.Fatalf("修正先 %q", h.app.active.file.Path)
			}
			if got := readLinkFixture(t, fx.first); got != strings.Replace(body, "汐見#", "人物/汐見#", 1) {
				t.Fatalf("repair bytes %q", got)
			}
			h.click("元に戻す")
			if got := readLinkFixture(t, fx.first); got != body {
				t.Fatalf("toast undo bytes %q", got)
			}
			click("[[航路]]", 0)
			if filepath.Base(h.app.active.file.Path) != "航路.md" {
				t.Fatal("name in note did not open")
			}
			h.app.selectTab(draft)
			click("@[[", 0)
			if filepath.Base(h.app.active.file.Path) != "航路.md" {
				t.Fatal("path in body did not open")
			}
			h.app.selectTab(draft)
			click("未作成", ui.Cmd)
			if h.app.active != draft || h.app.linkChoice.open {
				t.Fatal("missing destination opened")
			}

			draft.editor.JumpToLine(4)
			h.settle()
			view.Type("[[")
			if _, ok := view.AccessByRole(ui.RoleList, "ノートの名前"); ok {
				t.Fatal("suggestions in a plain manuscript line")
			}
			view.Key(ui.Cmd, ui.KeyZ)
			view.Type("// [[")
			view.Frame()
			h.find("ノートの名前")
			view.Compose("こう", 2)
			view.Frame()
			if _, ok := view.AccessByRole(ui.RoleList, "ノートの名前"); ok {
				t.Fatal("suggestions covered the IME composition")
			}
			view.Type("航")
			view.Frame()
			if info, ok := view.AccessByRole(ui.RoleListItem, "航路"); !ok || !info.Selectable {
				t.Fatalf("no suggestion after IME commit: %q", view.Texts())
			}
			if _, ok := view.AccessByRole(ui.RoleListItem, "人物/汐見"); ok {
				t.Fatal("unfiltered suggestion after IME commit")
			}
			h.linkCapture("body-link-suggest")
			view.Key(0, ui.KeyEnter)
			if !strings.HasSuffix(draft.editor.Text().String(), "// [[航路]]") {
				t.Fatalf("completion text %q", draft.editor.Text().String())
			}
			view.Key(ui.Cmd, ui.KeyZ)
			if !strings.HasSuffix(draft.editor.Text().String(), "// [[航") {
				t.Fatal("completion undo did not restore the input")
			}
		})
	}
}
