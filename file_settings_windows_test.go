package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDocumentTabMiddleClick(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.open(fx.second)
	h.open(fx.third)
	second, third := h.tabOf(fx.second), h.tabOf(fx.third)
	center := func(tab *manuscriptTab) (float32, float32) {
		t.Helper()
		node, ok := h.view.AccessByRole(ui.RoleTab, tab.name())
		if !ok {
			t.Fatalf("no tab %q", tab.name())
		}
		return node.Bounds.X + node.Bounds.W/2, node.Bounds.Y + node.Bounds.H/2
	}
	sx, sy := center(second)
	tx, ty := center(third)
	h.view.PressButton(ui.Point{X: sx, Y: sy}, 2, 1)
	h.view.ReleaseButton(ui.Point{X: tx, Y: ty}, 2)
	h.view.PressButton(ui.Point{X: sx, Y: sy}, 2, 1)
	h.view.CancelPress()
	if len(h.app.closed) != 0 || h.app.active != third {
		t.Fatal("an interrupted middle click altered the tabs")
	}
	h.view.PressButton(ui.Point{X: sx, Y: sy}, 2, 1)
	if len(h.app.closed) != 0 || h.app.active != third {
		t.Fatal("middle press closed or selected the tab before release")
	}
	h.view.ReleaseButton(ui.Point{X: sx, Y: sy}, 2)
	if len(h.app.closed) != 1 || h.app.closed[0].Path != fx.second || h.app.active != third {
		t.Fatal("middle click did not close only the background tab")
	}

	h.open(fx.second)
	h.app.state.setSetting("documentTabsDisplayMode", tabsDisplayHover)
	h.view.MoveTo(ui.Point{X: 200, Y: topbarHeight + 3})
	h.view.Frame()
	sx, sy = center(second)
	h.view.PressButton(ui.Point{X: sx, Y: sy}, 2, 1)
	h.view.ReleaseButton(ui.Point{X: sx, Y: sy}, 2)
	if h.app.active != third || len(h.app.closed) != 2 {
		t.Fatal("middle click in the hover tab bar did not close the active tab")
	}
}

// Tests Then's FileSettings.tsx remaining controls: showOutlineGuides,
// showDocumentTabs, and documentTabsDisplayMode ("always" / "hover").
func TestFileSettingsOutlineGuidesAndDocumentTabs(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	mode := portalModes[0]
	fx := newSessionFixture(t)
	// Add nested headings to the second manuscript so both root and nested
	// outline guide lines are exercised in the file tree.
	nested := "# 第一章\n本文です。\n## 第一節\n小見出しの本文です。\n### 補遺\n細部です。\n"
	if err := os.WriteFile(fx.second, []byte(nested), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, mode, fx)
	h.open(fx.second)
	h.open(fx.third)
	h.open(fx.second)
	// Open the file panel if not already open.
	if h.app.panels.outline.status != panelOpen {
		h.click("パネルを開く")
		h.click("ファイル・見出し")
	}
	// Expand headings of 02-岬.md in the file tree if collapsed.
	secondHeadingBtn := filepath.Base(fx.second) + "の見出しを展開"
	if _, ok := h.view.Find(secondHeadingBtn); ok {
		h.click(secondHeadingBtn)
	}
	h.find("H1 第一章、1行目")
	h.find("H2 第一節、3行目")
	h.find("H3 補遺、5行目")

	// Guides are on by default: capture the file tree image before turning off.
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	beforeGuides := h.view.Image()
	saveSettingsPNG(t, h.view, "go-outline-guides-on.png")

	// Open File & Startup settings and capture the full category.
	h.click("設定")
	h.click("画面構成")
	saveSettingsPNG(t, h.view, "go-file-settings-all.png")

	// Toggle showOutlineGuides off.
	h.clickTreeSetting("見出しのガイド線を表示")
	if h.app.showOutlineGuides() || h.app.state.settingBool("showOutlineGuides", true) {
		t.Fatal("showOutlineGuides did not turn off")
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	afterGuides := h.view.Image()
	saveSettingsPNG(t, h.view, "go-outline-guides-off.png")
	if imagesEqual(beforeGuides, afterGuides) {
		t.Fatal("turning showOutlineGuides off did not change the rendered file tree")
	}
	if settings, _ := rawState(t, fx.statePath)["settings"].(map[string]any); settings["showOutlineGuides"] != false {
		t.Fatalf("stored showOutlineGuides = %v", settings["showOutlineGuides"])
	}

	// Hide document tabs: tab bar disappears and display mode selector disables.
	h.click("設定")
	h.click("画面構成")
	h.click("タブを表示")
	if h.app.showDocumentTabs() {
		t.Fatal("showDocumentTabs did not turn off")
	}
	var modeDisabled bool
	for _, node := range h.view.AccessAll() {
		if node.Name == "タブバーの表示方法" && node.Disabled {
			modeDisabled = true
			break
		}
	}
	if !modeDisabled {
		t.Fatal("display mode select not disabled when tabs hidden")
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	if _, ok := h.view.AccessByRole(ui.RoleTab, filepath.Base(fx.second)); ok {
		t.Fatal("document tab still visible when showDocumentTabs is false")
	}
	saveSettingsPNG(t, h.view, "go-tabs-hidden.png")
	if settings, _ := rawState(t, fx.statePath)["settings"].(map[string]any); settings["showDocumentTabs"] != false {
		t.Fatalf("stored showDocumentTabs = %v", settings["showDocumentTabs"])
	}

	// Re-enable document tabs and switch display mode to hover.
	h.click("設定")
	h.click("画面構成")
	h.click("タブを表示")
	h.click("常に表示")
	h.click("上端にカーソルを寄せたときだけ表示")
	if !h.app.showDocumentTabs() || h.app.documentTabsDisplayMode() != tabsDisplayHover {
		t.Fatalf("hover mode not applied: show=%v mode=%q", h.app.showDocumentTabs(), h.app.documentTabsDisplayMode())
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	if settings, _ := rawState(t, fx.statePath)["settings"].(map[string]any); settings["showDocumentTabs"] != true || settings["documentTabsDisplayMode"] != "hover" {
		t.Fatalf("stored tab settings: %v", settings)
	}

	// Move pointer into the editor body: hover tab bar should stay hidden.
	h.view.MoveTo(ui.Point{X: 500, Y: 200})
	h.view.Frame()
	if _, ok := h.view.AccessByRole(ui.RoleTab, filepath.Base(fx.second)); ok {
		t.Fatal("hover tab bar should be hidden when pointer is in editor body")
	}
	saveSettingsPNG(t, h.view, "go-tabs-hover-closed.png")

	// Move pointer to the 6 DIP top trigger strip below the topbar: tab bar appears.
	h.view.MoveTo(ui.Point{X: 200, Y: topbarHeight + 3})
	h.view.Frame()
	thirdTab, ok := h.view.AccessByRole(ui.RoleTab, filepath.Base(fx.third))
	if !ok {
		t.Fatal("hover tab bar did not open when hovering top trigger strip")
	}
	saveSettingsPNG(t, h.view, "go-tabs-hover-open.png")

	// Move onto the third tab inside the 35 DIP overlay and click it to switch.
	h.view.MoveTo(ui.Point{X: thirdTab.Bounds.X + thirdTab.Bounds.W/2, Y: thirdTab.Bounds.Y + thirdTab.Bounds.H/2})
	h.view.Frame()
	if _, ok := h.view.AccessByRole(ui.RoleTab, filepath.Base(fx.third)); !ok {
		t.Fatal("hover tab bar closed while pointer was over the tab")
	}
	h.view.ClickAt(ui.Point{X: thirdTab.Bounds.X + thirdTab.Bounds.W/2, Y: thirdTab.Bounds.Y + thirdTab.Bounds.H/2})
	h.view.Frame()
	if h.app.active == nil || !samePath(h.app.active.file.Path, fx.third) {
		t.Fatalf("clicking hover tab did not switch active tab: got %v", h.app.active)
	}

	// Move pointer back into the editor body: hover tab bar closes again.
	h.view.MoveTo(ui.Point{X: 500, Y: 220})
	h.view.Frame()
	if _, ok := h.view.AccessByRole(ui.RoleTab, filepath.Base(fx.third)); ok {
		t.Fatal("hover tab bar did not close after pointer left")
	}
}

func TestFileSettingsColorizeFileTreeNames(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.open(fx.first)
	if h.app.panels.outline.status != panelOpen {
		h.click("パネルを開く")
		h.click("ファイル・見出し")
	}
	h.app.setFileProgress(fx.first, "done")
	h.app.setFileProgress(fx.second, "writing")
	h.app.setFileProgress(fx.third, "revising")
	h.app.bumpPanels()
	h.view.Frame()

	if h.app.colorizeFileTreeNames() || h.app.state.settingBool("colorizeFileTreeNames", false) {
		t.Fatal("colorizeFileTreeNames should be off by default")
	}
	treeBox := h.panelBox("ファイル・見出し")
	treeRect := image.Rect(int(treeBox.X), int(treeBox.Y), int(treeBox.X+treeBox.W), int(treeBox.Y+treeBox.H))

	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	offImg := h.view.Image()
	saveSettingsPNG(t, h.view, "tree-name-color-off.png")

	h.click("設定")
	h.click("画面構成")
	saveSettingsPNG(t, h.view, "file-settings-tree-name-color.png")
	h.clickTreeSetting("ファイルツリーのファイル名を進捗の色で表示")
	if !h.app.colorizeFileTreeNames() || !h.app.state.settingBool("colorizeFileTreeNames", false) {
		t.Fatal("colorizeFileTreeNames did not turn on")
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	onImg := h.view.Image()
	saveSettingsPNG(t, h.view, "tree-name-color-on.png")
	if imagesEqualInRect(offImg, onImg, treeRect) {
		t.Fatal("turning colorizeFileTreeNames on did not change the rendered file tree")
	}
	if settings, _ := rawState(t, fx.statePath)["settings"].(map[string]any); settings["colorizeFileTreeNames"] != true {
		t.Fatalf("stored colorizeFileTreeNames = %v", settings["colorizeFileTreeNames"])
	}

	h.click("設定")
	h.click("画面構成")
	h.clickTreeSetting("ファイルツリーのファイル名を進捗の色で表示")
	if h.app.colorizeFileTreeNames() {
		t.Fatal("colorizeFileTreeNames did not turn back off")
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	restoredImg := h.view.Image()
	if !imagesEqualInRect(offImg, restoredImg, treeRect) {
		t.Fatal("turning colorizeFileTreeNames back off did not restore the file tree rendering")
	}
	if settings, _ := rawState(t, fx.statePath)["settings"].(map[string]any); settings["colorizeFileTreeNames"] != false {
		t.Fatalf("stored colorizeFileTreeNames after restore = %v", settings["colorizeFileTreeNames"])
	}
}

func TestFileSettingsTreeCountsOnInteraction(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.open(fx.first)
	if h.app.panels.outline.status != panelOpen {
		launchPanel(t, h.view, outlinePanelTitle)
	}
	h.settle()
	outside := ui.Point{X: 0, Y: 0}
	h.view.MoveTo(outside)
	const label = "ファイルツリーの文字数を操作中のファイルにだけ表示"
	countIsVisible := func(path string, want bool) {
		t.Helper()
		h.view.Frame()
		row := h.treeRow(path).Bounds
		got := false
		for _, item := range h.view.AccessAll() {
			if strings.HasSuffix(item.Name, "字") && item.Bounds.W > 0 && item.Bounds.Y >= row.Y && item.Bounds.Y+item.Bounds.H <= row.Y+row.H {
				got = true
				break
			}
		}
		if got != want {
			t.Fatalf("%s: count visible = %v, want %v", filepath.Base(path), got, want)
		}
	}
	countIsVisible(fx.second, true)
	saveSettingsPNG(t, h.view, "file-tree-counts-always.png")
	setConditional := func() {
		t.Helper()
		h.click("設定")
		h.click("画面構成")
		h.clickTreeSetting(label)
		saveSettingsPNG(t, h.view, "file-tree-count-settings.png")
		h.view.Key(0, ui.KeyEscape)
		h.view.MoveTo(outside)
	}
	setConditional()
	if !h.app.showFileTreeCountsOnInteraction() {
		t.Fatal("setting was not enabled")
	}
	if settings, _ := rawState(t, fx.statePath)["settings"].(map[string]any); settings["showFileTreeCountsOnInteraction"] != true {
		t.Fatalf("conditional counts setting was not saved: %v", settings)
	}
	countIsVisible(fx.first, true)
	countIsVisible(fx.second, false)
	countIsVisible(filepath.Dir(fx.second), true)
	saveSettingsPNG(t, h.view, "file-tree-counts-idle.png")

	row := h.treeRow(fx.third)
	if err := h.view.Focus(row.Name); err != nil {
		t.Fatal(err)
	}
	if !h.view.Focused(row.Name) {
		t.Fatalf("tree row did not receive keyboard focus: %q", row.Name)
	}
	saveSettingsPNG(t, h.view, "file-tree-counts-focus.png")
	countIsVisible(fx.third, true)
	h.view.Key(0, ui.KeyEnter)
	h.settle()
	countIsVisible(fx.third, true)
	countIsVisible(fx.first, false)

	row = h.treeRow(fx.first)
	h.view.MoveTo(ui.Point{X: row.Bounds.X + row.Bounds.W/2, Y: row.Bounds.Y + row.Bounds.H/2})
	countIsVisible(fx.first, true)
	countIsVisible(fx.third, true)
	countIsVisible(fx.second, false)
	saveSettingsPNG(t, h.view, "file-tree-counts-hover.png")
	menu, ok := h.view.AccessNamed(filepath.Base(fx.first) + fileTreeRowMenu)
	if !ok {
		t.Fatal("hovered file has no row menu")
	}
	h.view.ClickAt(ui.Point{X: menu.Bounds.X + menu.Bounds.W/2, Y: menu.Bounds.Y + menu.Bounds.H/2})
	h.view.MoveTo(outside)
	h.find("隣のペインで開く")
	saveSettingsPNG(t, h.view, "file-tree-row-menu.png")
	h.view.Key(0, ui.KeyEscape)
	countIsVisible(fx.first, false)
	setConditional()
	if h.app.showFileTreeCountsOnInteraction() {
		t.Fatal("setting was not disabled")
	}
	countIsVisible(fx.first, true)
}

func imagesEqual(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	return imagesEqualInRect(a, b, a.Bounds())
}

func imagesEqualInRect(a, b image.Image, rect image.Rectangle) bool {
	bounds := rect.Intersect(a.Bounds()).Intersect(b.Bounds())
	if bounds.Empty() {
		return false
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, a1 := a.At(x, y).RGBA()
			r2, g2, b2, a2 := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				return false
			}
		}
	}
	return true
}

// TestDocumentTabIconsSetting checks the optional note/manuscript icons in
// the document tabs: off by default, stored, and drawn only when on.
func TestDocumentTabIconsSetting(t *testing.T) {
	fx := newSessionFixture(t)
	config := `{"schemaVersion":1,"materialsFolder":"資料","order":{".":["海辺の記録.md","10-本文"]}}`
	if err := os.WriteFile(filepath.Join(fx.work, ".then", "project.json"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Resize(1000, 900)
	h.open(fx.third)
	h.open(filepath.Join(fx.work, "資料", "メモ.txt"))
	h.open(fx.first)
	if !h.app.isNoteTab(h.app.tabs[1]) && !h.app.isNoteTab(h.app.tabs[2]) {
		t.Fatal("the memo did not open as a note")
	}
	if h.app.showDocumentTabIcons() {
		t.Fatal("showDocumentTabIcons should be off by default")
	}
	tabsRect := image.Rect(0, 0, 1000, 90)
	h.view.MoveTo(ui.Point{X: 500, Y: 600})
	h.view.Frame()
	offImg := h.view.Image()
	saveSettingsPNG(t, h.view, "tab-icons-off.png")

	h.click("設定")
	h.click("画面構成")
	h.click("タブにファイルの種類のアイコンを表示")
	if !h.app.showDocumentTabIcons() {
		t.Fatal("showDocumentTabIcons did not turn on")
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.MoveTo(ui.Point{X: 500, Y: 600})
	h.view.Frame()
	onImg := h.view.Image()
	saveSettingsPNG(t, h.view, "tab-icons-on.png")
	if imagesEqualInRect(offImg, onImg, tabsRect) {
		t.Fatal("turning the tab icons on did not change the tab strip")
	}
	if settings, _ := rawState(t, fx.statePath)["settings"].(map[string]any); settings["showDocumentTabIcons"] != true {
		t.Fatalf("stored showDocumentTabIcons = %v", settings["showDocumentTabIcons"])
	}

	h.click("設定")
	h.click("画面構成")
	h.click("タブにファイルの種類のアイコンを表示")
	h.view.Key(0, ui.KeyEscape)
	h.view.MoveTo(ui.Point{X: 500, Y: 600})
	h.view.Frame()
	if !imagesEqualInRect(offImg, h.view.Image(), tabsRect) {
		t.Fatal("turning the tab icons back off did not restore the tab strip")
	}
}

func (h *portalHarness) clickTreeSetting(label string) {
	h.t.Helper()
	h.app.scrollState("settings:body:画面構成").ScrollTo(0, 320)
	h.view.Frame()
	h.click(label)
}
