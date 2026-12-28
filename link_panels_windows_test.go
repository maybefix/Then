package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func (h *portalHarness) waitLinkIndex() {
	h.t.Helper()
	for h.app.links.loading {
		h.pump()
	}
	if h.app.links.index == nil {
		h.t.Fatal("link index unavailable")
	}
}

func (h *portalHarness) linkCapture(state string) {
	h.t.Helper()
	dir := os.Getenv("THEN_LINK_SCREENSHOTS")
	if dir == "" || h.mode.name != "standard-vertical" && h.mode.name != "narrow-horizontal" {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	file, err := os.Create(filepath.Join(dir, "go-binder-"+state+"-"+h.mode.name+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	encode := png.Encode(file, h.view.Image())
	if closeErr := file.Close(); encode != nil || closeErr != nil {
		h.t.Fatalf("capture: %v, close: %v", encode, closeErr)
	}
}

func TestBinderLinkPanels(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			note := filepath.Join(fx.work, "資料", "人物", "汐見.md")
			chart := filepath.Join(fx.work, "資料", "航路.md")
			draft := "\uFEFF---\r\nunknown: [灯台, 7]\r\nmaterials: ['[[汐見|人]]', '[[消えた]]']\r\n---\r\n# 海辺\r\nHarbor の朝。\n"
			writePortalTree(t, fx.work, map[string]string{
				".then/project.json": `{"schemaVersion":1,"materialsFolder":"資料","order":{".":["海辺の記録.md","資料","10-本文"]}}`,
				"海辺の記録.md":           draft,
				"10-本文/02-岬.md":      "---\nunknown: [灯台]\nsynopsis: '[[人物/汐見]]'\n---\n# 岬\nHarbor\n// [[人物/汐見]]\n",
				"10-本文/03-港.md":      "---\nmaterials:\n  - [[人物/汐見]]\n---\n# 港\n",
				"資料/人物/汐見.md":        "人物ノート\n@[[海辺の記録.md]]\n",
				"資料/地名/汐見.md":        "地名ノート\n",
				"資料/航路.md":           "[[人物/汐見]]\n@[[海辺の記録.md]]\n",
			})
			h := startSessionWork(t, mode, fx)
			first := h.app.active
			clock := enableAutosave(h, filepath.Join(fx.base, "recovery"))
			h.openAuxPanel("この場面")
			h.waitLinkIndex()
			h.find("素材")
			h.find("消えた")
			h.click("素材を追加")
			h.view.Type("航")
			h.view.Frame()
			h.find("航路")
			if _, ok := h.view.AccessByRole(ui.RoleOption, "人物/汐見"); ok {
				t.Fatal("already listed ambiguous candidate offered")
			}
			h.linkCapture("materials")
			h.view.Key(0, ui.KeyEnter)
			h.view.Frame()
			h.find("「航路」を素材から外す")
			h.click("「航路」を素材から外す")

			// The tree and the scene overlap in narrow mode. Only use the
			// uncovered part of the source row and the topmost drop target.
			tree := &fileOpsHarness{t: t, view: h.view}
			tree.reveal(chart)
			source := h.treeRow(chart).Bounds
			group, ok := h.view.AccessByRole(ui.RoleGroup, "素材")
			if !ok {
				t.Fatal("materials drop target unavailable")
			}
			dest, panel := group.Bounds, h.panelBox("この場面")
			x0, y0 := source.X+source.W/3, source.Y+source.H/2
			x1, y1 := dest.X+dest.W/2, dest.Y+12
			treeList, _ := h.view.AccessNamed("作品内のファイル")
			if !overlaps(source, treeList.Bounds) || overlaps(ui.Rect{X: x0, Y: y0, W: 1, H: 1}, panel) ||
				!overlaps(ui.Rect{X: x1, Y: y1, W: 1, H: 1}, panel) {
				t.Fatalf("source %v, tree %v, scene %v, target %v", source, treeList.Bounds, panel, dest)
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
			h.find("「航路」を素材から外す")
			h.saveNow(clock, first)
			written, _ := os.ReadFile(fx.first)
			if !strings.HasPrefix(string(written), "\uFEFF---\r\nunknown: [灯台, 7]\r\n") ||
				!strings.HasSuffix(string(written), "\r\n---\r\n# 海辺\r\nHarbor の朝。\n") {
				t.Fatalf("changed original bytes %q", written)
			}
			h.waitLinkIndex()

			h.clickRole(ui.RoleButton, "汐見")
			h.find("リンクの行き先")
			h.click("リンクを「人物/汐見」に直して開く")
			if h.app.active.file.Path != note {
				t.Fatalf("material opened %s", h.app.active.file.Path)
			}
			if metadata, _ := first.file.Metadata(); !strings.Contains(metadata, "[[人物/汐見|人]]") {
				t.Fatalf("repair lost suffix %q", metadata)
			}
			if written, _ := os.ReadFile(fx.first); !strings.Contains(string(written), "[[人物/汐見|人]]") {
				t.Fatalf("repair was not written before opening: %q", written)
			}
			h.waitLinkIndex()
			h.openAuxPanel("つながり")
			h.waitLinkIndex()
			h.find("原稿に登場")
			h.find("概要 · コメント 1か所")
			h.find("リンク元")
			h.find("本文 1か所")
			h.linkCapture("connections")
			h.clickRole(ui.RoleButton, "02-岬")
			if h.app.active.file.Path != fx.second {
				t.Fatal("backlink did not open source")
			}
			h.app.showTabBeside(h.tabOf(note))
			h.view.Frame()
			h.app.selectTab(h.tabOf(note))
			h.view.Frame()
			h.find("原稿に登場")

			h.open(fx.third)
			h.click("この場面（表示中）")
			h.click("この場面（最小化中）")
			h.find("人物/汐見")
			if _, ok := h.view.AccessByRole(ui.RoleButton, "素材を追加"); ok {
				t.Fatal("add on read-only YAML")
			}
			h.clickRole(ui.RoleButton, "人物/汐見")
			if h.app.active.file.Path != note {
				t.Fatal("read-only material did not open")
			}
		})
	}
}

func TestPropertyValueSearchPanel(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			writePortalTree(t, fx.work, map[string]string{
				"10-本文/02-岬.md": "---\nUnknown: [古い灯台]\n---\nHarbor Harbor\n",
				"10-本文/03-港.md": "---\nunknown: [別の値]\n---\nHarbor\n",
			})
			h := startSessionWork(t, mode, fx)
			h.openAuxPanel("プロパティ")
			h.clickRole(ui.RoleButton, "灯台")
			h.settle()
			if h.app.projectSearch.scope != searchProject || h.app.search.query != "[unknown:灯台]" {
				t.Fatalf("query %q, scope %v", h.app.search.query, h.app.projectSearch.scope)
			}
			h.find("この作品 · 2件・2ファイル")
			h.find("Unknown: 古い灯台")
			h.find("unknown: 灯台, 7")
			h.linkCapture("property-search")
			h.typeInto(ui.RoleTextField, "検索語", "Harbor [unknown:灯台]")
			h.settle()
			outcome := h.app.projectSearch.outcome
			if outcome.total != 3 || outcome.matchedFiles != 2 || len(outcome.targets) != 0 {
				t.Fatalf("mixed query %+v", outcome)
			}
			// First result should land on actual body text, not a YAML value.
			h.app.scrollState("panel:search:results").ScrollTo(0, 80)
			h.view.Frame()
			h.clickRole(ui.RoleButton, "2行 1列")
			start, end := h.app.active.editor.Selection().Range.Start, h.app.active.editor.Selection().Range.End
			if end-start != len("Harbor") {
				t.Fatalf("not a body selection: %d to %d", start, end)
			}
		})
	}
}

func TestBinderBacklinksFollowDiskRefresh(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.openAuxPanel("つながり")
	h.waitLinkIndex()
	if len(h.app.links.index.Backlinks(fx.first)) != 0 {
		t.Fatal("unexpected initial backlink")
	}
	writePortalTree(t, fx.work, map[string]string{"10-本文/02-岬.md": "@[[海辺の記録.md]]\n"})
	h.view.SetWindowActive(false)
	h.view.Frame()
	h.view.SetWindowActive(true)
	h.view.Frame()
	h.waitLinkIndex()
	h.find("本文 1か所")
	if h.app.links.index == nil {
		t.Fatal("link index lost on focus")
	}
}

func TestBinderNoteMentions(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			person := filepath.Join(fx.work, "資料", "人物", "汐見.md")
			place := filepath.Join(fx.work, "資料", "地名", "汐見.md")
			longName := filepath.Join(fx.work, "資料", "汐見ミナ.md")
			const initial = "\uFEFF---\r\nmaterials: ['[[人物/汐見]]']\r\n---\r\n" +
				"汐見ミナ。汐見。[[汐見]] @[[資料/人物/汐見.md]]\r\n// [[人物/汐見]] 汐見\r\n"
			writePortalTree(t, fx.work, map[string]string{
				".then/project.json": `{"schemaVersion":1,"materialsFolder":"資料"}`,
				"海辺の記録.md":           initial,
				"10-本文/02-岬.md":      "汐見。灯。\n",
				"10-本文/03-港.md":      "灯。\n",
				"資料/人物/汐見.md":        "人物ノート\n",
				"資料/汐見ミナ.md":         "長い名前のノート\n",
				"資料/灯.md":            "短い名前のノート\n",
			})
			h := startSessionWork(t, mode, fx)
			clock := enableAutosave(h, filepath.Join(fx.base, "recovery"))
			draft := h.app.active
			h.open(person)
			h.openAuxPanel("つながり")
			h.waitLinkIndex()
			expect := func(name, summary string) {
				t.Helper()
				row, ok := h.view.AccessByRole(ui.RoleButton, name)
				// MyGo 1.0 prepends the tooltip (relative path) before the explicit description.
				desc := row.Description
				if i := strings.LastIndex(desc, "\n"); i >= 0 {
					desc = desc[i+1:]
				}
				if !ok || desc != summary {
					t.Fatalf("row %q: %v %q, want %q", name, ok, row.Description, summary)
				}
			}
			focusBack := func() {
				h.view.SetWindowActive(false)
				h.view.Frame()
				h.view.SetWindowActive(true)
				h.view.Frame()
				h.waitLinkIndex()
			}
			expect("海辺の記録", "素材 · 本文 3か所 · コメント 1か所")
			expect("02-岬", "本文 1か所")
			if h.box("02-岬").Y >= h.box("海辺の記録").Y {
				t.Fatal("rows not in relative path order")
			}
			h.find("2")
			h.linkCapture("note-mentions-unique")
			h.clickRole(ui.RoleButton, "02-岬")
			if h.app.active.file.Path != fx.second {
				t.Fatal("plain mention did not open the manuscript")
			}
			h.open(longName)
			expect("海辺の記録", "本文 1か所")
			h.open(filepath.Join(fx.work, "資料", "灯.md"))
			h.find("0")
			h.missing("02-岬")

			h.app.selectTab(draft)
			draft.editor.JumpToLine(2)
			h.view.Frame()
			h.view.Type("汐見。")
			h.view.Frame()
			h.open(person)
			expect("海辺の記録", "素材 · 本文 3か所 · コメント 1か所")
			focusBack()
			expect("海辺の記録", "素材 · 本文 4か所 · コメント 1か所")
			h.app.selectTab(draft)
			h.saveNow(clock, draft)
			h.open(person)
			h.waitLinkIndex()
			expect("海辺の記録", "素材 · 本文 4か所 · コメント 1か所")
			beforeRename := readLinkFixture(t, fx.first)
			if beforeRename != initial+"汐見。" {
				t.Fatalf("saved manuscript %q", beforeRename)
			}

			writePortalTree(t, fx.work, map[string]string{
				"10-本文/03-港.md": "汐見が外で書き足された。汐見。\n",
				"資料/地名/汐見.md":   "地名ノート\n",
			})
			focusBack()
			expect("海辺の記録", "素材 · 本文 1か所 · コメント 1か所 · 「汐見」3か所")
			expect("02-岬", "「汐見」1か所")
			expect("03-港", "「汐見」2か所")
			if h.box("海辺の記録").Y >= h.box("02-岬").Y {
				t.Fatal("undecided row preceded a decided row")
			}
			h.find("1")
			h.linkCapture("note-mentions-ambiguous")
			h.open(place)
			h.find("0")
			expect("海辺の記録", "「汐見」3か所")
			h.open(person)

			h.openAuxPanel(outlinePanelTitle)
			tree := &fileOpsHarness{t: t, app: h.app, view: h.view, updates: h.updates, root: fx.work}
			tree.menu(person, "名前を変更")
			tree.fill("テキストファイル名", "汐見ユキ")
			h.click("変更")
			// The rename reports back from the background before the index
			// is read again; wait for the index that knows the new name.
			renamed := filepath.Join(fx.work, "資料", "人物", "汐見ユキ.md")
			for {
				h.view.Frame()
				h.waitLinkIndex()
				if _, ok := h.app.links.index.File(renamed); ok && !h.app.links.refresh {
					break
				}
				h.pump()
			}
			h.click("ファイル・見出しパネルを閉じる")
			expect("海辺の記録", "素材 · 本文 1か所 · コメント 1か所")
			h.missing("03-港")
			if got := readLinkFixture(t, fx.first); got != strings.ReplaceAll(beforeRename, "人物/汐見", "人物/汐見ユキ") {
				t.Fatalf("rename changed prose or file envelope: %q", got)
			}
			h.open(place)
			expect("03-港", "本文 2か所")
			moved := filepath.Join(fx.work, "資料", "03-港.md")
			if err := os.Rename(fx.third, moved); err != nil {
				t.Fatal(err)
			}
			focusBack()
			h.missing("03-港")
			if got := readLinkFixture(t, moved); got != "汐見が外で書き足された。汐見。\n" {
				t.Fatalf("move changed prose: %q", got)
			}
		})
	}
}
