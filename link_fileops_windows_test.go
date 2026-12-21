package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBinderTreeLinkFollow(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			body := filepath.Join(fx.work, "10-本文")
			cape := fx.second
			const initial = "\uFEFF---\r\nstatus: 下書き\r\nsynopsis: '[[02-岬#見出し|表示]]'\r\n---\r\n通常 [[02-岬]]\n// [[02-岬.md]]\r\n@[[10-本文/02-岬.md]]\r\n"
			const closed = "\uFEFF---\r\nstatus: 要確認\r\n---\r\n// [[02-岬]] [[未確定]]\n@[[10-本文/02-岬.md]]\r\n"
			const conflict = "// [[02-岬]]\n"
			writePortalTree(t, fx.work, map[string]string{
				"海辺の記録.md":        initial,
				"10-本文/02-岬.md":   "# 岬\n@[[10-本文/02-岬.md]]\n",
				"10-本文/03-港.md":   closed,
				"20-空き/04-灯台.txt": conflict,
				"資料/メモ.txt":       "@[[10-本文/02-岬.md]]\n",
				"資料/A/未確定.md":     "A\n",
				"資料/B/未確定.md":     "B\n",
			})
			h := startSessionWork(t, mode, fx)
			draft := h.app.active
			conflictingPath := filepath.Join(fx.work, "20-空き", "04-灯台.txt")
			conflicting := h.open(conflictingPath)
			conflicting.editor.JumpToLine(1)
			h.settle()
			h.view.Type("未保存")
			writePortalTree(t, filepath.Dir(conflictingPath), map[string]string{"04-灯台.txt": conflict + "外部追記\n"})
			h.app.selectTab(draft)
			draft.editor.JumpToLine(3)
			h.settle()
			h.view.Type("// [[02-岬]]")
			h.openAuxPanel(outlinePanelTitle)
			tree := &fileOpsHarness{t: t, app: h.app, view: h.view, updates: h.updates, root: fx.work}
			tree.menu(cape, "名前を変更")
			tree.fill("テキストファイル名", "02-新岬")
			blockedPath := filepath.Join(fx.work, "資料", "メモ.txt")
			blocked, err := os.Open(blockedPath)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = blocked.Close() })
			h.click("変更")
			_ = blocked.Close()
			if !strings.Contains(h.app.toast, "3ファイルのリンクを書き換えました") ||
				!strings.Contains(h.app.toast, "外部変更・削除で1ファイル") ||
				!strings.Contains(h.app.toast, "保存できなかったファイルが1件") || !strings.Contains(h.app.status, blockedPath) {
				t.Fatalf("rename result %q, status %q", h.app.toast, h.app.status)
			}
			if got := readLinkFixture(t, blockedPath); got != "@[[10-本文/02-岬.md]]\n" {
				t.Fatalf("failed write changed the file: %q", got)
			}
			wantDraft := "\uFEFF---\r\nstatus: 下書き\r\nsynopsis: '[[02-新岬#見出し|表示]]'\r\n---\r\n通常 [[02-岬]]\n// [[02-新岬.md]]\r\n@[[10-本文/02-新岬.md]]\r\n// [[02-新岬]]"
			wantClosed := strings.ReplaceAll(closed, "02-岬", "02-新岬")
			if got := readLinkFixture(t, fx.first); got != wantDraft {
				t.Fatalf("open dirty draft bytes %q", got)
			}
			if got := readLinkFixture(t, fx.third); got != wantClosed {
				t.Fatalf("closed draft bytes %q", got)
			}
			if got := readLinkFixture(t, conflictingPath); got != conflict+"外部追記\n" || !conflicting.editor.Dirty() {
				t.Fatalf("conflict bytes %q, dirty %v", got, conflicting.editor.Dirty())
			}

			tree.menu(body, "名前を変更")
			tree.fill("フォルダー名", "10-本編")
			h.click("変更")
			newBody := filepath.Join(fx.work, "10-本編")
			wantDraft = strings.ReplaceAll(wantDraft, "10-本文/", "10-本編/")
			wantClosed = strings.ReplaceAll(wantClosed, "10-本文/", "10-本編/")
			movedSource := filepath.Join(newBody, filepath.Base(fx.third))
			if got := readLinkFixture(t, movedSource); got != wantClosed {
				t.Fatalf("closed source moved with folder: %q", got)
			}
			if got := readLinkFixture(t, fx.first); got != wantDraft {
				t.Fatalf("folder rename draft bytes %q", got)
			}
			h.waitLinkIndex()
			newCape := filepath.Join(newBody, "02-新岬.md")
			empty := filepath.Join(fx.work, "20-空き")
			tree.drag(newCape, empty, .5)
			h.settle()
			wantDraft = strings.ReplaceAll(wantDraft, "10-本編/", "20-空き/")
			if got := readLinkFixture(t, fx.first); got != wantDraft {
				t.Fatalf("drag move draft bytes %q (%s)", got, h.app.toast)
			}
			if _, err := os.Stat(newCape); !os.IsNotExist(err) {
				t.Fatalf("source after drag: %v", err)
			}
			if r, ok := h.view.AccessByRole(ui.RoleTextField, "テキストファイル名"); ok && r.Bounds.W > 0 {
				t.Fatal("rename dialog stayed open")
			}
		})
	}
}
