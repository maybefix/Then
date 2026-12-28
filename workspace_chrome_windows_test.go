package main

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTabsFirstWorkspace(t *testing.T) {
	for _, theme := range []string{"tui-plum-dark", "mono-press-light", "default", "dark", "standard", "nagoya-light", "fluent-light", "fluent-dark"} {
		t.Run(theme, func(t *testing.T) {
			fixture := newSessionFixture(t)
			const manuscript = "# 灯台の朝\n\n岬の先で、灯台の明かりが消えた。夜と朝の境目には、海だけがまだ眠っているように見える。\n\n「今日は船が出るよ」と、父は港の方を指さした。波は石段のいちばん下の段を静かに洗っていた。\n\n私は手帳を開いた。遠くで汽笛が一度だけ鳴った。\n"
			if err := os.WriteFile(fixture.first, []byte(manuscript), 0o644); err != nil {
				t.Fatal(err)
			}
			h := startSessionWork(t, portalModes[0], fixture)
			a, v := h.app, h.view
			v.Resize(1240, 740)
			h.open(fixture.third)
			first := h.open(fixture.first)
			a.theme = theme
			a.settings.adjacentLinks = false
			a.openPanel(&a.panels.outline)
			a.snapPanel(&a.panels.outline, snapLeft)
			a.openPanel(&a.panels.ideas)
			a.snapPanel(&a.panels.ideas, snapRight)
			a.refreshUI()
			h.settle()

			tab, ok := v.AccessByRole(ui.RoleTab, first.name())
			if !ok {
				t.Fatal("the active manuscript tab is missing")
			}
			crumbs, body := h.box("パンくず"), h.box("縦書き本文")
			if tab.Bounds.Y+tab.Bounds.H > crumbs.Y || crumbs.Y+crumbs.H > body.Y {
				t.Fatalf("tab, breadcrumb, editor are out of order: %+v, %+v, %+v", tab.Bounds, crumbs, body)
			}
			if theme == "default" || theme == "fluent-light" || theme == "fluent-dark" {
				// The selected tab is filled with the breadcrumb surface it joins.
				img := v.Image()
				joined := img.RGBAAt(int(tab.Bounds.X+5), int(tab.Bounds.Y+tab.Bounds.H)-2)
				trail := img.RGBAAt(int(crumbs.X+crumbs.W*.65), int(crumbs.Y+crumbs.H/2))
				if joined != trail {
					t.Fatalf("%s: selected tab %v does not join the breadcrumb surface %v", theme, joined, trail)
				}
			}
			if theme == "standard" {
				img := v.Image()
				x := int(crumbs.X + crumbs.W*.65)
				topbar := img.RGBAAt(x, int(crumbs.Y/2))
				trail := img.RGBAAt(x, int(crumbs.Y+crumbs.H/2))
				white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
				if topbar != white || trail != white {
					t.Fatalf("Standard should use the same white surface for tabs and breadcrumbs: tabs=%v breadcrumb=%v", topbar, trail)
				}
			}
			checkFooter := func() {
				t.Helper()
				panel, saved, count := h.box(outlinePanelTitle+"（表示中）"), h.box("保存済み"), h.box(a.statusCharacterCountText())
				if saved.Y < panel.Y || count.Y+count.H > panel.Y+panel.H || panel.X+panel.W > saved.X || saved.X+saved.W > count.X {
					t.Fatalf("panel, save state and character count are not aligned in the footer: %+v, %+v, %+v", panel, saved, count)
				}
				bulk, checkpoint := h.box("パネルを一括最小化"), h.box("保存点なし")
				if count.X+count.W > checkpoint.X || checkpoint.X+checkpoint.W > bulk.X || bulk.X+bulk.W-saved.X > 230 {
					t.Fatalf("want save state, count, checkpoint, and bulk toggle in order: saved=%+v count=%+v checkpoint=%+v bulk=%+v", saved, count, checkpoint, bulk)
				}
			}
			checkFooter()
			saveAppearancePNG(t, v, "workspace-"+theme+".png")
			h.click(outlinePanelTitle + "（表示中）")
			if a.panels.outline.status != panelMinimized {
				t.Fatal("panel switch did not minimize the outline")
			}
			h.click(outlinePanelTitle + "（最小化中）")
			if a.panels.outline.status != panelOpen || a.panels.outline.snap != snapLeft {
				t.Fatal("panel switch did not restore the docked outline")
			}

			v.Resize(480, 460)
			v.Frame()
			checkFooter()
			if got := a.panels.taskScroll.MaxX(); got != 0 {
				t.Fatalf("two panel switches should fit at minimum width, got %v DIP overflow", got)
			}
			for _, item := range a.panelItems() {
				if item.panel.status == panelClosed {
					a.hidePanel(item.panel, panelMinimized)
				}
			}
			v.Frame()
			checkFooter()
			if a.panels.taskScroll.MaxX() <= 0 {
				t.Fatal("many panel switches should scroll at minimum width")
			}
			launcher := h.box("パネル一覧")
			v.Wheel(ui.Point{X: launcher.X + launcher.W + 25, Y: launcher.Y + launcher.H/2}, 0, 160, false, 0)
			v.Frame()
			if a.panels.taskScroll.X() <= 0 {
				t.Fatal("the panel switches did not scroll horizontally")
			}
		})
	}
}

func TestPanelTaskbarLabelModes(t *testing.T) {
	fixture := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fixture)
	a, v := h.app, h.view
	v.Resize(2048, 720)
	for _, item := range a.panelItems() {
		a.hidePanel(item.panel, panelMinimized)
	}
	v.Frame()
	checkNames := func(show bool) {
		t.Helper()
		for _, name := range []string{searchPanelTitle, proofreadPanelTitle, textTemplatesTitle} {
			button := h.box(name + "（最小化中）")
			text, ok := v.Find(name)
			if show && (!ok || text.W < 20 || text.X < button.X || text.X+text.W > button.X+button.W) {
				t.Fatalf("label %q does not fit the switch: text=%+v switch=%+v", name, text, button)
			}
			if !show && ok {
				t.Fatalf("label %q is visible in icon mode", name)
			}
		}
	}
	checkNames(true)
	saveAppearancePNG(t, v, "panel-bar-names.png")
	v.Resize(480, 460)
	v.Frame()
	if _, ok := v.Find(searchPanelTitle); !ok || a.panels.taskScroll.MaxX() <= 0 {
		t.Fatal("narrow panel bar should keep names and scroll")
	}
	v.Resize(2048, 720)
	v.Frame()
	checkNames(true)
	h.click("設定")
	h.click("画面構成")
	for _, node := range v.AccessAll() {
		if node.Name == "パネルバーの表示" && node.Value == "名前を表示" {
			v.ClickAt(ui.Point{X: node.Bounds.X + node.Bounds.W/2, Y: node.Bounds.Y + node.Bounds.H/2})
			break
		}
	}
	h.click("アイコンのみ")
	h.click("閉じる")
	checkNames(false)
	saveAppearancePNG(t, v, "panel-bar-icons.png")
	state, err := loadAppState(fixture.statePath)
	if err != nil || state.settingBool("showPanelTaskbarLabels", true) {
		t.Fatalf("icon-only setting did not persist: %v", err)
	}
	h.click(searchPanelTitle + "（最小化中）")
	if a.panels.search.status != panelOpen {
		t.Fatal("icon-only switch did not restore the panel")
	}
}

func TestTitleNavigation(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWithTabs(t, portalModes[0], fx, tabsDisplayToggle)
	h.view.Resize(1100, 680)
	h.open(fx.third)
	h.settle()
	before := h.box("縦書き本文")
	h.box("パンくず")
	saveAppearancePNG(t, h.view, "title-crumbs.png")
	h.click("タブを表示")
	h.settle()
	if _, ok := h.view.AccessByRole(ui.RoleTab, h.app.active.name()); !ok {
		t.Fatal("active tab missing")
	}
	if after := h.box("縦書き本文"); after.Y != before.Y {
		t.Fatal("editor moved")
	}
	saveAppearancePNG(t, h.view, "title-tabs.png")
	h.click("パンくずを表示")
	h.box("パンくず")
	h.view.Resize(480, 460)
	h.settle()
	h.click("新しいタブ")
	h.settle()
	h.box("パンくずを表示")
	saveAppearancePNG(t, h.view, "title-small.png")
}

func TestTitleTabsJoinWorkspace(t *testing.T) {
	for _, theme := range []string{"default", "fluent-light", "fluent-dark"} {
		t.Run(theme, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWithTabs(t, portalModes[0], fx, tabsDisplayToggle)
			h.view.Resize(980, 540)
			h.open(fx.third)
			h.app.theme = theme
			h.app.refreshUI()
			h.settle()
			h.click("タブを表示")
			h.settle()
			saveAppearancePNG(t, h.view, "title-"+theme+".png")
			tab, ok := h.view.AccessByRole(ui.RoleTab, h.app.active.name())
			if !ok {
				t.Fatal("missing active tab")
			}
			img := h.view.Image()
			x, y := int(tab.Bounds.X+5), int(h.app.pinnedHeight(tabbarHeight)+tabbarHeight)
			fill := img.RGBAAt(x, y-4)
			for i := y - 2; i <= y+1; i++ {
				if got := img.RGBAAt(x, i); got != fill {
					t.Fatalf("seam at (%d,%d): %v, want %v", x, i, got, fill)
				}
			}
		})
	}
}

func TestTaskFileCap(t *testing.T) {
	for _, c := range []struct {
		names           []float32
		rest, available float32
		limit           float32
		fits            bool
	}{
		{nil, 200, 300, 160, true},
		{nil, 301, 300, 72, false},
		{[]float32{400}, 100, 300, 160, true},
		{[]float32{400}, 200, 300, 100, true},
		{[]float32{400, 50}, 150, 300, 100, true},
		{[]float32{400, 400}, 200, 300, 72, false},
	} {
		if limit, fits := taskFileCap(c.names, c.rest, c.available); limit != c.limit || fits != c.fits {
			t.Errorf("taskFileCap(%v, %v, %v) = %v, %v; want %v, %v", c.names, c.rest, c.available, limit, fits, c.limit, c.fits)
		}
	}
}

// A note with a long file name shortens its own chip and leaves the other
// panels' names in place.
func TestPanelTaskbarLongFileName(t *testing.T) {
	fixture := newSessionFixture(t)
	const title = "メモ用（アイデアパネルに書ききれない長い覚え書きと登場人物の設定をまとめたノート）"
	path := filepath.Join(fixture.work, "資料", title+".txt")
	if err := os.WriteFile(path, []byte("メモ\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fixture)
	a, v := h.app, h.view
	v.Resize(1240, 740)
	a.theme = "default"
	a.openPanel(&a.panels.outline)
	a.openPanel(&a.panels.ideas)
	a.refreshUI()
	h.settle()
	outline, ideas := h.box(outlinePanelTitle+"（表示中）"), h.box(ideaPanelTitle+"（表示中）")
	a.openTextPanel(path)
	h.settle()
	if len(a.references) != 1 {
		t.Fatalf("references = %d, want the note panel", len(a.references))
	}
	if got := h.box(outlinePanelTitle + "（表示中）"); got.W != outline.W {
		t.Fatalf("outline chip = %v DIP, want its name kept at %v", got.W, outline.W)
	}
	if got := h.box(ideaPanelTitle + "（表示中）"); got.W != ideas.W {
		t.Fatalf("ideas chip = %v DIP, want its name kept at %v", got.W, ideas.W)
	}
	file := func() ui.Rect {
		for _, item := range a.taskPanelItems() {
			if item.reference {
				return h.box(item.title + "（表示中）")
			}
		}
		t.Fatal("no file chip")
		return ui.Rect{}
	}
	if got := file(); got.W != taskFileMaxWidth {
		t.Fatalf("file chip = %v DIP, want %v", got.W, taskFileMaxWidth)
	}
	saveAppearancePNG(t, v, "taskbar-long-file.png")
	// Leave about 100 DIP for the file name beside the two panel names.
	v.Resize((outline.W+ideas.W+8+100)/.43, 740)
	v.Frame()
	if got := file(); got.W >= taskFileMaxWidth || got.W < taskFileMinWidth || a.panels.taskScroll.MaxX() != 0 {
		t.Fatalf("narrow file chip = %v DIP with %v overflow, want a shorter chip that fits", got.W, a.panels.taskScroll.MaxX())
	}
	if got := h.box(outlinePanelTitle + "（表示中）"); got.W != outline.W {
		t.Fatalf("narrow outline chip = %v DIP, want its name kept at %v", got.W, outline.W)
	}
	saveAppearancePNG(t, v, "taskbar-long-file-narrow.png")
}
