package main

import (
	"encoding/base64"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func saveFixShot(t *testing.T, view *ui.Tester, dir, name string) {
	t.Helper()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, view.Image())
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatalf("encode %s: %v / %v", name, err, closeErr)
	}
}

func TestMaterialsTreeRightClickAndFolderCreation(t *testing.T) {
	shotDir := os.Getenv("THEN_MATERIALS_SPLIT_SHOTS")
	base := t.TempDir()
	library := filepath.Join(base, "試料ライブラリ")
	work := filepath.Join(library, "海辺の新作")
	writePortalTree(t, library, map[string]string{
		".then/library.json":       `{"schemaVersion":1,"id":"lib-mat","name":"試料ライブラリ","projectOrder":["海辺の新作"]}`,
		"海辺の新作/.then/project.json": `{"schemaVersion":1}`,
		"海辺の新作/本編.md":              "# 本編\n\n朝の海。\n",
		"海辺の新作/設定メモ/人物.md":         "# 人物\n",
	})
	project, err := document.ReadProject(work)
	if err != nil {
		t.Fatal(err)
	}
	if project.Materials != nil {
		t.Fatalf("expected nil Materials initially, got %+v", project.Materials)
	}

	portal := newPortalHarness(t, portalModes[0], portalFixture{base: base, library: library, inLibrary: work}, appState{
		LastWorkspacePath: work,
		LastFilePath:      filepath.Join(work, "本編.md"),
		RecentWorkspaces:  []workspaceRecord{recordFor(project, portalNow)},
	})
	portal.click("前回の執筆を続ける 海辺の新作")
	launchPanel(t, portal.view, outlinePanelTitle)
	h := &fileOpsHarness{t: t, app: portal.app, view: portal.view, root: work, mode: portalModes[0].name, updates: portal.updates}

	// 1. Without a materials folder, the section shows the action button and its context menu creates one or imports references.
	portal.find("素材フォルダーを作る")
	matHeader := portal.find("素材")
	portal.view.RightClickAt(ui.Point{X: matHeader.X + 20, Y: matHeader.Y + matHeader.H/2})
	if got := portal.view.Menu(); !reflect.DeepEqual(got, []string{"素材フォルダーを作成", "資料を取り込む"}) {
		t.Fatalf("empty materials section menu = %v, want [素材フォルダーを作成 資料を取り込む]", got)
	}
	saveFixShot(t, portal.view, shotDir, "01-materials-empty-menu.png")
	portal.view.CloseMenu()

	// Root folder context menu offers "素材フォルダにする" while no materials folder exists.
	notesFolder := filepath.Join(work, "設定メモ")
	h.reveal(notesFolder)
	r := h.row(notesFolder).Bounds
	portal.view.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	if got := portal.view.Menu(); !reflect.DeepEqual(got, []string{"開く", "連続編集で開く", "-", "ファイルを追加", "フォルダーを追加", "素材フォルダーにする", "-", "名前を変更", "-", "削除"}) {
		t.Fatalf("root folder menu without materials = %v", got)
	}
	portal.view.CloseMenu()

	// 2. Create the materials folder from the "素材" right-click menu.
	matHeader = portal.find("素材")
	portal.view.RightClickAt(ui.Point{X: matHeader.X + 20, Y: matHeader.Y + matHeader.H/2})
	if err := portal.view.ChooseMenuItem("素材フォルダーを作成"); err != nil {
		t.Fatalf("choose 素材フォルダーを作成: %v", err)
	}
	portal.view.Frame()
	if !portal.view.HasText(createMaterialsFolderTitle) || portal.app.fileDialog.value != "素材" {
		t.Fatalf("materials dialog = %+v", portal.app.fileDialog)
	}
	portal.click("作成")
	portal.settle()
	if portal.app.project.Materials == nil || portal.app.project.Materials.Name != "素材" {
		t.Fatalf("materials folder not created: %+v", portal.app.project.Materials)
	}
	portal.missing("素材フォルダーを作る")

	// 3. Right-click the "素材" header again: now "ファイルを追加", "フォルダを追加", "資料を取り込む", "リネーム" are available.
	matHeader = portal.find("素材")
	portal.view.RightClickAt(ui.Point{X: matHeader.X + 20, Y: matHeader.Y + matHeader.H/2})
	if got := portal.view.Menu(); !reflect.DeepEqual(got, []string{"ファイルを追加", "フォルダーを追加", "資料を取り込む", "-", "名前を変更"}) {
		t.Fatalf("materials section menu = %v, want [ファイルを追加 フォルダーを追加 資料を取り込む 名前を変更]", got)
	}
	saveFixShot(t, portal.view, shotDir, "02-materials-section-menu.png")
	if err := portal.view.ChooseMenuItem("フォルダーを追加"); err != nil {
		t.Fatalf("choose フォルダーを追加: %v", err)
	}
	portal.view.Frame()
	if !portal.view.HasText(createFolderTitle) {
		t.Fatalf("expected create folder dialog, got %+v", portal.app.fileDialog)
	}
	h.fill("フォルダー名", "世界観")
	portal.click("作成")
	portal.settle()
	subFolder := filepath.Join(work, "素材", "世界観")
	if info, err := os.Stat(subFolder); err != nil || !info.IsDir() {
		t.Fatalf("subfolder under materials not created: %v", err)
	}
	h.reveal(subFolder)
	if !h.hasRow(subFolder) {
		t.Fatalf("new subfolder %s not visible in file tree", subFolder)
	}
	saveFixShot(t, portal.view, shotDir, "03-materials-subfolder-created.png")

	// 4. Right-click the subfolder inside materials and create a nested folder as well.
	r = h.row(subFolder).Bounds
	portal.view.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	if got := portal.view.Menu(); !reflect.DeepEqual(got, []string{"開く", "-", "ファイルを追加", "フォルダーを追加", "資料を取り込む", "-", "名前を変更", "-", "削除"}) {
		t.Fatalf("materials subfolder menu = %v", got)
	}
	if err := portal.view.ChooseMenuItem("フォルダーを追加"); err != nil {
		t.Fatalf("choose フォルダーを追加: %v", err)
	}
	portal.view.Frame()
	h.fill("フォルダー名", "年表")
	portal.click("作成")
	portal.settle()
	nestedFolder := filepath.Join(subFolder, "年表")
	if info, err := os.Stat(nestedFolder); err != nil || !info.IsDir() {
		t.Fatalf("nested folder under materials not created: %v", err)
	}
	h.reveal(nestedFolder)
	if !h.hasRow(nestedFolder) {
		t.Fatalf("nested folder %s not visible in file tree", nestedFolder)
	}

	// 5. Verify adopting an existing root folder as materials folder via right-click menu.
	work2 := filepath.Join(library, "別の新作")
	writePortalTree(t, library, map[string]string{
		"別の新作/.then/project.json": `{"schemaVersion":1}`,
		"別の新作/本編.md":              "# 本編\n",
		"別の新作/調査/メモ.md":           "# メモ\n",
	})
	portal.app.openWorkspace(work2)
	portal.settle()
	h.root = work2
	existing := filepath.Join(work2, "調査")
	h.reveal(existing)
	r = h.row(existing).Bounds
	portal.view.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	if err := portal.view.ChooseMenuItem("素材フォルダーにする"); err != nil {
		t.Fatalf("choose 素材フォルダーにする: %v", err)
	}
	portal.view.Frame()
	portal.settle()
	if portal.app.project.Materials == nil || portal.app.project.Materials.Name != "調査" {
		t.Fatalf("existing folder not adopted as materials: %+v", portal.app.project.Materials)
	}
}

func TestSplitPaneWidthUpdatesImmediately(t *testing.T) {
	shotDir := os.Getenv("THEN_MATERIALS_SPLIT_SHOTS")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.open(fx.second)
	h.open(fx.first)
	h.app.openTabBeside(h.tabOf(fx.second))
	h.view.Frame()

	paneRects := func() (left, right ui.Rect) {
		t.Helper()
		eds := h.editors()
		if len(eds) != 2 {
			t.Fatalf("expected 2 editors, got %d", len(eds))
		}
		a, b := eds[0].Bounds, eds[1].Bounds
		if a.X <= b.X {
			return a, b
		}
		return b, a
	}

	left0, right0 := paneRects()
	div0 := h.box("ペインの幅")
	if math.Abs(float64(left0.W-right0.W)) > 4 {
		t.Fatalf("initial split not balanced: left=%v right=%v", left0, right0)
	}
	saveFixShot(t, h.view, shotDir, "04-split-initial.png")

	// Drag the divider right by 140px and verify bounds update BEFORE release.
	startPt := ui.Point{X: div0.X + div0.W/2, Y: div0.Y + div0.H/2}
	dragPt := ui.Point{X: startPt.X + 140, Y: startPt.Y}
	h.view.Press(startPt, 0)
	h.view.MoveTo(dragPt)
	h.view.Frame()

	leftDrag, rightDrag := paneRects()
	divDrag := h.box("ペインの幅")
	if leftDrag.W <= left0.W+100 || rightDrag.W >= right0.W-100 {
		t.Fatalf("pane widths did not update live during drag: before=(%v,%v) during=(%v,%v)", left0.W, right0.W, leftDrag.W, rightDrag.W)
	}
	if divDrag.X <= div0.X+100 {
		t.Fatalf("divider did not move live during drag: before=%v during=%v", div0.X, divDrag.X)
	}
	saveFixShot(t, h.view, shotDir, "05-split-dragged-live.png")

	h.view.Release(dragPt)
	h.view.Frame()

	// Keyboard shortcut immediately updates visual width and accessible value.
	h.view.ClickAt(ui.Point{X: divDrag.X + divDrag.W/2, Y: divDrag.Y + divDrag.H/2})
	h.view.Key(0, ui.KeyLeft)
	h.view.Frame()
	leftKey, _ := paneRects()
	divKey := h.box("ペインの幅")
	if leftKey.W >= leftDrag.W-10 || divKey.X >= divDrag.X-10 {
		t.Fatalf("left arrow did not shrink left pane immediately: drag=%v key=%v", leftDrag.W, leftKey.W)
	}

	// Quick find popover stays inside the active pane even after live resizing.
	h.view.Key(ui.Cmd, ui.KeyF)
	h.view.Frame()
	pop1 := h.box("ファイル内検索・置換")
	h.view.ClickAt(ui.Point{X: divKey.X + divKey.W/2, Y: divKey.Y + divKey.H/2})
	h.view.Key(0, ui.KeyLeft)
	h.view.Key(0, ui.KeyLeft)
	h.view.Frame()
	pop2 := h.box("ファイル内検索・置換")
	if pop2.X >= pop1.X-10 {
		t.Fatalf("quick find popover did not follow active pane resize: before=%v after=%v", pop1, pop2)
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()

	// Double-click resets back to 50% immediately from a non-50% width.
	h.app.setPaneWidth(65)
	h.view.Frame()
	leftWide, rightWide := paneRects()
	if leftWide.W <= rightWide.W+100 {
		t.Fatalf("setPaneWidth(65) did not update layout immediately: left=%v right=%v", leftWide, rightWide)
	}
	divNow := h.box("ペインの幅")
	pt := ui.Point{X: divNow.X + divNow.W/2, Y: divNow.Y + divNow.H/2}
	h.view.ClickCount(pt, 2)
	h.view.Frame()
	leftReset, rightReset := paneRects()
	if math.Abs(float64(leftReset.W-rightReset.W)) > 4 || h.app.paneWidth() != 50 {
		t.Fatalf("double-click did not reset split immediately: pct=%v left=%v right=%v", h.app.paneWidth(), leftReset, rightReset)
	}
	saveFixShot(t, h.view, shotDir, "06-split-reset.png")

	// Same-file split also updates live during divider drag.
	h.app.closeDocumentSplit()
	h.view.Frame()
	h.app.openSameFileSplit(h.app.active)
	h.view.Frame()
	sLeft0, _ := paneRects()
	sDiv0 := h.box("ペインの幅")
	sStart := ui.Point{X: sDiv0.X + sDiv0.W/2, Y: sDiv0.Y + sDiv0.H/2}
	sEnd := ui.Point{X: sStart.X - 120, Y: sStart.Y}
	h.view.Press(sStart, 0)
	h.view.MoveTo(sEnd)
	h.view.Frame()
	sLeftDrag, _ := paneRects()
	h.view.Release(sEnd)
	if sLeftDrag.W >= sLeft0.W-90 {
		t.Fatalf("same-file split did not resize live during drag: before=%v during=%v", sLeft0.W, sLeftDrag.W)
	}
}

func TestMaterialsImportAndEntryTransfer(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	shotDir := os.Getenv("THEN_MATERIALS_TRANSFER_SHOTS")
	const pngB64 = "iVBORw0KGgoAAAANSUhEUgAAAEAAAAAsCAIAAABaPSmoAAAAgklEQVR4nO3PoQ2AQBBE0WuFRqiDUAQNQTHXAgqLx6ERCBybEMwwXO4nX+/OS3ndii7ZFwBwLwDgXgDAvQCAewEA94LfAea+fQgAgJeAY19uFQO4igDRIwAAAAAAUDmgm7KiCBA9AgCgekAzjIoiQPQIAAAAmrufBcAdAHcA3AFwdwKHX1FHmCxFHgAAAABJRU5ErkJggg=="
	pngBytes, err := base64.StdEncoding.DecodeString(pngB64)
	if err != nil {
		t.Fatal(err)
	}

	base := t.TempDir()
	library := filepath.Join(base, "試料ライブラリ")
	workA := filepath.Join(library, "海辺の新作")
	workB := filepath.Join(library, "山の続編")
	outside := filepath.Join(base, "外部資料")
	writePortalTree(t, library, map[string]string{
		".then/library.json":       `{"schemaVersion":1,"id":"lib-tr","name":"試料ライブラリ","projectOrder":["海辺の新作","山の続編"]}`,
		"海辺の新作/.then/project.json": `{"schemaVersion":1}`,
		"海辺の新作/本編.md":              "# 本編\n\n朝の海。\n",
		"山の続編/.then/project.json":  `{"schemaVersion":1}`,
		"山の続編/序章.md":               "# 序章\n\n山の朝。\n",
	})
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	externalMap := filepath.Join(outside, "地図.png")
	if err := os.WriteFile(externalMap, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	project, err := document.ReadProject(workA)
	if err != nil {
		t.Fatal(err)
	}
	portal := newPortalHarness(t, portalModes[0], portalFixture{base: base, library: library, inLibrary: workA}, appState{
		LastWorkspacePath: workA,
		LastFilePath:      filepath.Join(workA, "本編.md"),
		RecentWorkspaces:  []workspaceRecord{recordFor(project, portalNow)},
	})
	portal.app.showOpenDialog = func(opts mygo.OpenDialogOptions) ([]string, error) {
		if !opts.Multiple {
			t.Errorf("expected Multiple=true for reference import, got %+v", opts)
		}
		return []string{externalMap}, nil
	}

	portal.click("前回の執筆を続ける 海辺の新作")
	launchPanel(t, portal.view, outlinePanelTitle)
	h := &fileOpsHarness{t: t, app: portal.app, view: portal.view, root: workA, mode: portalModes[0].name, updates: portal.updates}

	// 1. Import reference from the empty "素材" section right-click menu.
	matHeader := portal.find("素材")
	portal.view.RightClickAt(ui.Point{X: matHeader.X + 20, Y: matHeader.Y + matHeader.H/2})
	if got := portal.view.Menu(); !reflect.DeepEqual(got, []string{"素材フォルダーを作成", "資料を取り込む"}) {
		t.Fatalf("empty materials menu = %v", got)
	}
	if err := portal.view.ChooseMenuItem("資料を取り込む"); err != nil {
		t.Fatalf("choose 資料を取り込む: %v", err)
	}
	portal.settle()
	importedMap := filepath.Join(workA, "素材", "資料", "地図.png")
	if _, err := os.Stat(importedMap); err != nil {
		t.Fatalf("imported map missing: %v", err)
	}
	if portal.app.toast != "1件の資料を追加しました" {
		t.Fatalf("import toast = %q", portal.app.toast)
	}
	portal.find("資料 地図.pngパネル")
	saveFixShot(t, portal.view, shotDir, "01-reference-imported.png")
	portal.click("資料パネルを閉じる")

	// Add a material note referencing the imported map.
	notePath := filepath.Join(workA, "素材", "メモ.md")
	if err := os.WriteFile(notePath, []byte("# メモ\n\n@[[素材/資料/地図.png]]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	portal.app.refreshProject()
	portal.view.Frame()

	// Verify context menus for material note and material reference (no ellipsis "…").
	h.reveal(notePath)
	rNote := h.row(notePath).Bounds
	portal.view.RightClickAt(ui.Point{X: rNote.X + rNote.W/2, Y: rNote.Y + rNote.H/2})
	if got := portal.view.Menu(); !reflect.DeepEqual(got, []string{"開く", "パネルで開く", "隣のペインで開く", "-", "名前を変更", "移動・コピー", "-", "削除"}) {
		t.Fatalf("material note menu = %v", got)
	}
	portal.view.CloseMenu()

	h.reveal(importedMap)
	rMap := h.row(importedMap).Bounds
	portal.view.RightClickAt(ui.Point{X: rMap.X + rMap.W/2, Y: rMap.Y + rMap.H/2})
	if got := portal.view.Menu(); !reflect.DeepEqual(got, []string{"開く", "-", "名前を変更", "移動・コピー", "-", "削除"}) {
		t.Fatalf("material reference menu = %v", got)
	}
	portal.view.CloseMenu()

	// 2. Multi-select note + map, copy to workB via 「移動・コピー」, then undo.
	portal.app.treeSelect.replace(notePath, importedMap)
	portal.app.bumpPanels()
	portal.view.Frame()
	h.reveal(notePath)
	rNote = h.row(notePath).Bounds
	portal.view.RightClickAt(ui.Point{X: rNote.X + rNote.W/2, Y: rNote.Y + rNote.H/2})
	if err := portal.view.ChooseMenuItem("移動・コピー"); err != nil {
		t.Fatalf("choose 移動・コピー: %v", err)
	}
	portal.view.Frame()
	if !portal.view.HasText("2件を移動・コピー") {
		t.Fatalf("transfer dialog missing title: %+v", portal.app.fileDialog)
	}
	portal.app.fileDialog.transferDest = workB
	portal.app.fileDialog.transferMode = "copy"
	portal.app.bumpModals()
	portal.view.Frame()
	saveFixShot(t, portal.view, shotDir, "02-transfer-dialog.png")

	portal.click("実行")
	portal.settle()
	copiedNote := filepath.Join(workB, "素材", "メモ.md")
	copiedMap := filepath.Join(workB, "素材", "資料", "地図.png")
	data, err := os.ReadFile(copiedNote)
	if err != nil {
		t.Fatalf("copied note missing: %v", err)
	}
	if !strings.Contains(string(data), "@[[素材/資料/地図.png]]") {
		t.Fatalf("copied note link mismatch: %q", string(data))
	}
	if _, err := os.Stat(copiedMap); err != nil {
		t.Fatalf("copied map missing: %v", err)
	}
	if portal.app.toastAction == nil || portal.app.toastAction.label != "元に戻す" {
		t.Fatalf("missing undo action in toast: %q %+v", portal.app.toast, portal.app.toastAction)
	}
	saveFixShot(t, portal.view, shotDir, "03-transfer-toast-undo.png")

	portal.click("元に戻す")
	portal.settle()
	if _, err := os.Stat(copiedNote); !os.IsNotExist(err) {
		t.Fatal("undo copy did not remove copied note")
	}
	if _, err := os.Stat(copiedMap); !os.IsNotExist(err) {
		t.Fatal("undo copy did not remove copied map")
	}
	if portal.app.toast != "元に戻しました" {
		t.Fatalf("undo toast = %q", portal.app.toast)
	}

	// 3. Move a single note to workB, then undo move.
	portal.app.treeSelect.replace(notePath)
	h.reveal(notePath)
	rNote = h.row(notePath).Bounds
	portal.view.RightClickAt(ui.Point{X: rNote.X + rNote.W/2, Y: rNote.Y + rNote.H/2})
	if err := portal.view.ChooseMenuItem("移動・コピー"); err != nil {
		t.Fatalf("choose 移動・コピー for move: %v", err)
	}
	portal.view.Frame()
	if !portal.view.HasText("「メモ」を移動・コピー") {
		t.Fatalf("single transfer title missing: %+v", portal.app.fileDialog)
	}
	portal.app.fileDialog.transferDest = workB
	portal.app.fileDialog.transferMode = "move"
	portal.app.bumpModals()
	portal.view.Frame()
	portal.click("実行")
	portal.settle()
	if _, err := os.Stat(notePath); !os.IsNotExist(err) {
		t.Fatal("moved note still exists at source")
	}
	if _, err := os.Stat(copiedNote); err != nil {
		t.Fatalf("moved note missing at target: %v", err)
	}
	portal.click("元に戻す")
	portal.settle()
	if _, err := os.Stat(notePath); err != nil {
		t.Fatalf("undo move did not restore source note: %v", err)
	}
	if _, err := os.Stat(copiedNote); !os.IsNotExist(err) {
		t.Fatal("undo move left target note behind")
	}
}
