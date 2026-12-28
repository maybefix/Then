package main

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func savePanelDockPNG(t *testing.T, v *ui.Tester, dir, name string) {
	t.Helper()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	img := v.Image()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestPanelSnapAndDockWorkflow(t *testing.T) {
	shotDir := os.Getenv("THEN_PANEL_DOCK_SCREENSHOTS")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	app, v := h.app, h.view
	app.settings.horizontal = false
	app.settings.typewriter = false
	v.Resize(1200, 720)
	v.Frame()

	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := v.Find(label)
		if !ok {
			t.Fatalf("%q is missing", label)
		}
		return r
	}
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	approx := func(a, b, tol float32) bool {
		return float32(math.Abs(float64(a-b))) <= tol
	}

	// Start on a non-floating light theme to verify full-bleed docking first;
	// floating-card docking (default, flat-light, promise-light) is verified in step 12.
	app.theme = "slate-light"
	app.refreshUI()
	v.Frame()

	// Close initial outline if opened so we start from a clean full-width stage.
	if app.panels.outline.status == panelOpen {
		app.hidePanel(&app.panels.outline, panelClosed)
		v.Frame()
	}
	fullBody := find("縦書き本文")
	if !approx(fullBody.X, 0, 1) || !approx(fullBody.W, 1200, 1) {
		t.Fatalf("expected full-width body initially, got %+v", fullBody)
	}
	areaTop := fullBody.Y
	areaHeight := float32(720) - areaTop - app.footerHeight()

	// 1. Open outline floating, then drag its title bar to the left edge to snap full left.
	launchPanel(t, v, outlinePanelTitle)
	outlineGrip := find("ファイル・見出しパネルを移動")
	gx, gy := outlineGrip.X+outlineGrip.W-10, outlineGrip.Y+outlineGrip.H/2
	v.Press(ui.Point{X: gx, Y: gy}, 0)
	v.MoveTo(ui.Point{X: 10, Y: areaTop + areaHeight*0.5})
	if app.panels.snapPreview != snapLeft {
		t.Fatalf("expected snapLeft preview while dragging to left edge, got %v", app.panels.snapPreview)
	}
	v.Release(ui.Point{X: 10, Y: areaTop + areaHeight*0.5})
	if app.panels.outline.snap != snapLeft {
		t.Fatalf("expected outline snapped to left, got %v", app.panels.outline.snap)
	}
	leftPanel := find("ファイル・見出しパネル")
	pushedBody := find("縦書き本文")
	if !approx(leftPanel.X, 0, 1) || !approx(leftPanel.Y, areaTop, 1) || !approx(leftPanel.H, areaHeight, 1) {
		t.Fatalf("docked left outline frame = %+v (area top %v height %v)", leftPanel, areaTop, areaHeight)
	}
	if !approx(pushedBody.X, leftPanel.W, 1) || !approx(pushedBody.W, 1200-leftPanel.W, 1) {
		t.Fatalf("body was not pushed by left dock: body %+v, left %+v", pushedBody, leftPanel)
	}

	// 2. Open properties floating, drag to bottom-left to trigger vertical split (outline top, properties bottom).
	launchPanel(t, v, propertiesPanelTitle)
	propGrip := find("プロパティパネルを移動")
	v.Press(ui.Point{X: propGrip.X + propGrip.W/2, Y: propGrip.Y + propGrip.H/2}, 0)
	v.MoveTo(ui.Point{X: 10, Y: areaTop + areaHeight*0.82})
	if app.panels.snapPreview != snapLeftBottom {
		t.Fatalf("expected snapLeftBottom preview, got %v", app.panels.snapPreview)
	}
	savePanelDockPNG(t, v, shotDir, "01-drag-preview.png")
	v.Release(ui.Point{X: 10, Y: areaTop + areaHeight*0.82})

	if app.panels.outline.snap != snapLeftTop || app.panels.properties.snap != snapLeftBottom {
		t.Fatalf("expected left vertical split, got outline=%v properties=%v", app.panels.outline.snap, app.panels.properties.snap)
	}
	topBox := find("ファイル・見出しパネル")
	botBox := find("プロパティパネル")
	if !approx(topBox.W, botBox.W, 1) || !approx(topBox.H+botBox.H, areaHeight, 2) || !approx(botBox.Y, topBox.Y+topBox.H, 1) {
		t.Fatalf("invalid left split geometry: top=%+v bot=%+v areaH=%v", topBox, botBox, areaHeight)
	}

	// 3. Open search floating, drag to right edge to dock full right, pushing center stage on both sides.
	launchPanel(t, v, searchPanelTitle)
	searchGrip := find("検索パネルを移動")
	v.Press(ui.Point{X: searchGrip.X + searchGrip.W/2, Y: searchGrip.Y + searchGrip.H/2}, 0)
	v.MoveTo(ui.Point{X: 1190, Y: areaTop + areaHeight*0.5})
	if app.panels.snapPreview != snapRight {
		t.Fatalf("expected snapRight preview, got %v", app.panels.snapPreview)
	}
	v.Release(ui.Point{X: 1190, Y: areaTop + areaHeight*0.5})
	if app.panels.search.snap != snapRight {
		t.Fatalf("expected search snapped to right, got %v", app.panels.search.snap)
	}
	rightBox := find("検索パネル")
	bothPushedBody := find("縦書き本文")
	if !approx(bothPushedBody.X, topBox.W, 1) || !approx(bothPushedBody.W, 1200-topBox.W-rightBox.W, 1) {
		t.Fatalf("body not pushed by both sidebars: body=%+v left=%+v right=%+v", bothPushedBody, topBox, rightBox)
	}
	savePanelDockPNG(t, v, shotDir, "02-left-split-right-full-light.png")

	// Verify quickFind stays inside the center stage (left of the right dock).
	v.Key(ui.Cmd, ui.KeyF)
	qf := find("ファイル内検索・置換")
	if qf.X+qf.W > rightBox.X+0.5 {
		t.Fatalf("quickFind overlapped right docked sidebar: qf=%+v right=%+v", qf, rightBox)
	}
	v.Key(0, ui.KeyEscape)

	// 4. Resize left sidebar width and left vertical split ratio via splitters.
	leftWidthSplitter := find("左サイドバーの幅")
	sx, sy := leftWidthSplitter.X+leftWidthSplitter.W/2, leftWidthSplitter.Y+leftWidthSplitter.H/2
	v.Press(ui.Point{X: sx, Y: sy}, 0)
	v.MoveTo(ui.Point{X: sx - 40, Y: sy})
	v.Release(ui.Point{X: sx - 40, Y: sy})
	resizedTop := find("ファイル・見出しパネル")
	resizedBot := find("プロパティパネル")
	if !approx(resizedTop.W, topBox.W-40, 2) || !approx(resizedBot.W, resizedTop.W, 1) {
		t.Fatalf("left width splitter did not resize both stacked panels: top=%+v bot=%+v (was %v)", resizedTop, resizedBot, topBox.W)
	}

	leftSplitDivider := find("左サイドバーの上下分割")
	dx, dy := leftSplitDivider.X+leftSplitDivider.W/2, leftSplitDivider.Y+leftSplitDivider.H/2
	v.Press(ui.Point{X: dx, Y: dy}, 0)
	v.MoveTo(ui.Point{X: dx, Y: dy - 40})
	v.Release(ui.Point{X: dx, Y: dy - 40})
	shorterTop := find("ファイル・見出しパネル")
	tallerBot := find("プロパティパネル")
	if !approx(shorterTop.H, topBox.H-40, 2) || !approx(tallerBot.H, botBox.H+40, 2) {
		t.Fatalf("vertical split divider did not adjust heights: top=%+v bot=%+v", shorterTop, tallerBot)
	}

	// 5. Minimize bottom-left panel -> top-left auto-expands to full height; restore -> re-splits!
	click("プロパティパネルを最小化")
	expandedOutline := find("ファイル・見出しパネル")
	if !approx(expandedOutline.H, areaHeight, 1) {
		t.Fatalf("outline did not auto-expand to full height when bottom partner minimized: %+v (areaH=%v)", expandedOutline, areaHeight)
	}
	click("プロパティ（最小化中）")
	restoredTop := find("ファイル・見出しパネル")
	restoredBot := find("プロパティパネル")
	if !approx(restoredTop.H, shorterTop.H, 2) || !approx(restoredBot.H, tallerBot.H, 2) {
		t.Fatalf("restoring minimized bottom panel did not restore split: top=%+v bot=%+v", restoredTop, restoredBot)
	}

	// 6. Bulk minimize -> full-width body; bulk restore -> exact split + right dock!
	click("パネルを一括最小化")
	unpushedBody := find("縦書き本文")
	if !approx(unpushedBody.X, 0, 1) || !approx(unpushedBody.W, 1200, 1) {
		t.Fatalf("bulk minimize did not restore full-width body: %+v", unpushedBody)
	}
	click("パネルを一括復元")
	if !approx(find("ファイル・見出しパネル").H, shorterTop.H, 2) || !approx(find("プロパティパネル").H, tallerBot.H, 2) || !approx(find("検索パネル").H, areaHeight, 1) {
		t.Fatalf("bulk restore did not preserve docked split layout")
	}

	// 7. Close top-left panel -> bottom-left auto-expands to full height!
	click("ファイル・見出しパネルを閉じる")
	expandedProp := find("プロパティパネル")
	if !approx(expandedProp.H, areaHeight, 1) || !approx(expandedProp.Y, areaTop, 1) {
		t.Fatalf("properties did not auto-expand to full height when top partner closed: %+v", expandedProp)
	}

	// Re-open outline via launcher -> re-docks at top-left automatically!
	launchPanel(t, v, outlinePanelTitle)
	if !approx(find("ファイル・見出しパネル").H, shorterTop.H, 2) || !approx(find("プロパティパネル").H, tallerBot.H, 2) {
		t.Fatalf("reopening outline did not re-split left dock")
	}

	// 8. Title-bar Snap Layout popover: move outline to top-right, then back to floating.
	click("ファイル・見出しパネルを配置")
	click("右上に配置")
	if app.panels.outline.snap != snapRightTop || app.panels.search.snap != snapRightBottom {
		t.Fatalf("popover snap to right-top failed: outline=%v search=%v", app.panels.outline.snap, app.panels.search.snap)
	}
	// Left side now only has properties -> properties auto-expanded to full height!
	if !approx(find("プロパティパネル").H, areaHeight, 1) {
		t.Fatalf("properties did not expand after outline moved to right dock: %+v", find("プロパティパネル"))
	}

	// Capture dark mode screenshot with snap popover open.
	app.theme = "ダーク"
	app.settings.horizontal = true
	app.refreshUI()
	v.Frame()
	click("ファイル・見出しパネルを配置")
	savePanelDockPNG(t, v, shotDir, "03-snap-popover-dark.png")
	click("フローティングに戻す")
	if app.panels.outline.snap != snapNone {
		t.Fatalf("unsnap via popover failed: %v", app.panels.outline.snap)
	}
	if !approx(find("検索パネル").H, areaHeight, 1) {
		t.Fatalf("search did not expand to full height after outline unsnapped: %+v", find("検索パネル"))
	}

	// 9. Tear-off drag from docked right sidebar to center -> returns to floating!
	dockedSearchGrip := find("検索パネルを移動")
	v.Press(ui.Point{X: dockedSearchGrip.X + dockedSearchGrip.W/2, Y: dockedSearchGrip.Y + dockedSearchGrip.H/2}, 0)
	v.MoveTo(ui.Point{X: 600, Y: areaTop + 120})
	v.Release(ui.Point{X: 600, Y: areaTop + 120})
	if app.panels.search.snap != snapNone {
		t.Fatalf("dragging docked search to center did not tear it off: snap=%v", app.panels.search.snap)
	}
	afterTearOffBody := find("横書き本文")
	// Horizontal mode reserves 10 DIP on the right for the vertical scrollbar.
	if afterTearOffBody.X+afterTearOffBody.W < 1185 {
		t.Fatalf("right edge of body did not reclaim space after right dock tear-off: %+v", afterTearOffBody)
	}

	// 10. Cancel drag on docked panel -> stays docked!
	dockedPropGrip := find("プロパティパネルを移動")
	v.Press(ui.Point{X: dockedPropGrip.X + dockedPropGrip.W/2, Y: dockedPropGrip.Y + dockedPropGrip.H/2}, 0)
	v.MoveTo(ui.Point{X: 600, Y: areaTop + 180})
	v.CancelPress()
	if !app.panels.properties.snap.isLeft() {
		t.Fatalf("canceling drag on docked properties did not keep it docked: %v", app.panels.properties.snap)
	}

	// 11. Narrow window fallback -> body keeps >= minCenterStageWidth, widening restores push-out!
	app.snapPanel(&app.panels.search, snapRight)
	v.Frame()
	v.Resize(500, 480)
	v.Frame()
	narrowBody := find("横書き本文")
	if narrowBody.W < 400 {
		t.Fatalf("narrow window did not fall back to overlay to protect body width: %+v", narrowBody)
	}
	v.Resize(1200, 720)
	v.Frame()
	wideBody := find("横書き本文")
	if wideBody.X <= 0 || wideBody.X+wideBody.W >= 1199 {
		t.Fatalf("widening window did not restore push-out docking: %+v", wideBody)
	}

	// 12. Floating-card theme visual checks (Flat + Promise): docked sidebars get
	// 8 DIP outer surround and 8 DIP gaps matching Tauri's floating-card layout.
	app.theme = "flat-light"
	app.settings.horizontal = false
	app.snapPanel(&app.panels.outline, snapLeftTop)
	app.refreshUI()
	v.Frame()
	flatTop := find("ファイル・見出しパネル")
	flatBot := find("プロパティパネル")
	flatRight := find("検索パネル")
	flatBody := find("縦書き本文")
	if !approx(flatTop.X, dockCardGap, 1) || !approx(flatTop.Y, areaTop+dockCardGap, 1) {
		t.Fatalf("flat-light left top card did not apply 8 DIP outer margin: %+v", flatTop)
	}
	if !approx(flatBot.Y-(flatTop.Y+flatTop.H), dockCardGap, 1) {
		t.Fatalf("flat-light stacked cards did not have 8 DIP vertical gap: top=%+v bot=%+v", flatTop, flatBot)
	}
	if !approx(flatBody.X-(flatTop.X+flatTop.W), dockCardGap, 1) {
		t.Fatalf("flat-light center card did not have 8 DIP gap from left sidebar: body=%+v left=%+v", flatBody, flatTop)
	}
	if !approx(1200-(flatRight.X+flatRight.W), dockCardGap, 1) {
		t.Fatalf("flat-light right card did not apply 8 DIP outer right margin: %+v", flatRight)
	}
	savePanelDockPNG(t, v, shotDir, "04-flat-light-rounded-sidebars.png")

	app.theme = "promise-light"
	app.refreshUI()
	v.Frame()
	savePanelDockPNG(t, v, shotDir, "05-promise-light-rounded-sidebars.png")

	// 13. Session persistence round-trip for docked zones, widths, and split ratios!
	wantLeftW := app.panels.leftDock.width
	wantLeftR := app.panels.leftDock.ratio
	wantRightW := app.panels.rightDock.width
	app.syncSession()

	h2 := newSessionHarness(t, portalModes[0], fx)
	h2.view.Resize(1200, 720)
	h2.view.Frame()
	p2 := &h2.app.panels
	if p2.outline.snap != snapLeftTop || p2.properties.snap != snapLeftBottom || p2.search.snap != snapRight {
		t.Fatalf("restored snaps mismatch: outline=%v properties=%v search=%v", p2.outline.snap, p2.properties.snap, p2.search.snap)
	}
	if !approx(p2.leftDock.width, wantLeftW, 1) || !approx(p2.leftDock.ratio, wantLeftR, 0.01) || !approx(p2.rightDock.width, wantRightW, 1) {
		t.Fatalf("restored dock geometry mismatch: left=(%v,%v) right=(%v) want=(%v,%v,%v)",
			p2.leftDock.width, p2.leftDock.ratio, p2.rightDock.width, wantLeftW, wantLeftR, wantRightW)
	}
	restoredBody := h2.find("縦書き本文")
	// promise-light adds 8 DIP outer margin for the left sidebar card + 8 DIP gap to the center card.
	if !approx(restoredBody.X, p2.leftDock.width+2*dockCardGap, 1) {
		t.Fatalf("restored session did not push body: %+v (leftW=%v)", restoredBody, p2.leftDock.width)
	}
}

func TestPanelDockUnitTransitions(t *testing.T) {
	app := &application{settings: defaultWritingSettings(), theme: "ライト"}
	app.addTab(strings.Repeat("本文のテスト。\n", 20), document.File{Path: "test.md"})
	p := &app.panels
	p.outline.status = panelOpen
	p.search.status = panelOpen
	p.scene.status = panelOpen

	// Snap outline to left full, then snap search to left-top -> outline shifts to left-bottom.
	app.snapPanel(&p.outline, snapLeft)
	app.snapPanel(&p.search, snapLeftTop)
	if p.search.snap != snapLeftTop || p.outline.snap != snapLeftBottom {
		t.Fatalf("auto-split top failed: search=%v outline=%v", p.search.snap, p.outline.snap)
	}
	// Snap scene to left-full -> evicts both search and outline back to floating.
	app.snapPanel(&p.scene, snapLeft)
	if p.scene.snap != snapLeft || p.search.snap != snapNone || p.outline.snap != snapNone {
		t.Fatalf("full-zone eviction failed: scene=%v search=%v outline=%v", p.scene.snap, p.search.snap, p.outline.snap)
	}
	// Snap outline to left-bottom -> scene shifts to left-top.
	app.snapPanel(&p.outline, snapLeftBottom)
	if p.scene.snap != snapLeftTop || p.outline.snap != snapLeftBottom {
		t.Fatalf("auto-split bottom failed: scene=%v outline=%v", p.scene.snap, p.outline.snap)
	}
	// Snap search to left-bottom -> replaces outline (evicted), scene stays top.
	app.snapPanel(&p.search, snapLeftBottom)
	if p.scene.snap != snapLeftTop || p.search.snap != snapLeftBottom || p.outline.snap != snapNone {
		t.Fatalf("bottom replacement failed: scene=%v search=%v outline=%v", p.scene.snap, p.search.snap, p.outline.snap)
	}
}

func TestIdeaDarkContinuousCardAndTabHeight(t *testing.T) {
	shotDir := os.Getenv("THEN_PANEL_DOCK_SCREENSHOTS")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	app, v := h.app, h.view
	app.settings.horizontal = false
	app.settings.typewriter = false
	v.Resize(1200, 720)
	// Add a second tab so active vs inactive tabs are both visible.
	app.openPath(fx.second, nil)
	v.Frame()

	// Seed sample posts directly in memory so the test stays sandbox-safe (no os.Link needed).
	app.ideas.scope = app.project.Path
	app.ideas.filter = ideaInbox
	app.ideas.posts = []document.Post{
		{ID: "p1", At: "2026-12-05T08:10:00+09:00", Body: "ダークモードのアイデアパネル配色を確認する。背景とカードの明度差が落ち着いていること。"},
		{ID: "p2", At: "2026-12-04T21:45:00+09:00", Body: "角丸テーマではサイドバーもカード形式で統一する。"},
		{ID: "p3", At: "2026-12-04T21:46:00+09:00", ReplyTo: "p2", Body: "返信カードの左線もテーマのボーダーに合わせる。"},
	}

	// 1. Rounded tabs + custom tab heights in flat-light.
	app.theme = "flat-light"
	app.openPanel(&app.panels.outline)
	app.snapPanel(&app.panels.outline, snapLeft)
	app.openPanel(&app.panels.ideas)
	app.snapPanel(&app.panels.ideas, snapRight)
	app.refreshUI()
	v.Frame()
	const defaultHeight = 46
	if got := app.documentTabsHeight(); got != defaultHeight {
		t.Fatalf("default documentTabsHeight = %v, want %v", got, defaultHeight)
	}
	savePanelDockPNG(t, v, shotDir, "06-rounded-tabs-flat-light.png")

	// Set compact tab height (26px) and verify body shifts up accordingly.
	bodyDefault := h.find("縦書き本文")
	app.state.setSetting("documentTabsHeight", 26)
	app.refreshUI()
	v.Frame()
	if got := app.documentTabsHeight(); got != 26 {
		t.Fatalf("documentTabsHeight = %v, want 26", got)
	}
	bodyCompact := h.find("縦書き本文")
	if diff := (bodyDefault.Y - bodyCompact.Y) - (defaultHeight - 26); math.Abs(float64(diff)) > 1 {
		t.Fatalf("body did not shift up when tab height changed to 26: defaultY=%v compactY=%v", bodyDefault.Y, bodyCompact.Y)
	}
	savePanelDockPNG(t, v, shotDir, "07-compact-tabs-26px.png")

	// Clamp out-of-range heights.
	app.state.setSetting("documentTabsHeight", 10)
	if got := app.documentTabsHeight(); got != minTabbarHeight {
		t.Fatalf("low clamp = %v, want %v", got, minTabbarHeight)
	}
	app.state.setSetting("documentTabsHeight", 99)
	if got := app.documentTabsHeight(); got != maxTabbarHeight {
		t.Fatalf("high clamp = %v, want %v", got, maxTabbarHeight)
	}
	app.state.setSetting("documentTabsHeight", tabbarHeight)
	v.Frame()

	// 2. Dark themes (flat-dark and promise-dark) with docked Idea panel.
	app.theme = "flat-dark"
	v.Frame()
	savePanelDockPNG(t, v, shotDir, "08-idea-panel-flat-dark.png")

	app.theme = "promise-dark"
	v.Frame()
	savePanelDockPNG(t, v, shotDir, "09-idea-panel-promise-dark.png")

	app.theme = "index-light"
	v.Frame()
	savePanelDockPNG(t, v, shotDir, "09b-index-light-snap-icon.png")

	// 3. Continuous editing mode in flat-light with docked sidebars:
	// header bar must sit inside the rounded center card aligned with sidebars.
	app.theme = "flat-light"
	app.openContinuousMode(app.project.Path)
	v.Frame()
	leftCard := h.find("ファイル・見出しパネル")
	singleBtn := h.find("単独タブで開く")
	if singleBtn.Y < leftCard.Y {
		t.Fatalf("continuous header floated above the rounded card: btn=%+v leftCard=%+v", singleBtn, leftCard)
	}
	savePanelDockPNG(t, v, shotDir, "10-continuous-flat-light.png")
}
