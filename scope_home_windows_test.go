//go:build windows

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestScopeHomeAndBreadcrumbs(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) { testScopeHome(t, mode) })
	}
}

func testScopeHome(t *testing.T, mode portalMode) {
	base := t.TempDir()
	library := filepath.Join(base, "試料ライブラリ")
	root := writeFileOpsFixture(t, library)
	chapter := filepath.Join(root, "10-本文", "01-前半", "01-出航.txt")
	memo := filepath.Join(library, "ライブラリのメモ.md")
	writePortalTree(t, library, map[string]string{
		"ライブラリのメモ.md":                   "# ライブラリのメモ\n",
		"海辺の試料作品/10-本文/01-前半/01-出航.txt": "# 一章\n\n## 出航\n\nHarbor の朝。\n\n## 到着\n\n灯台。\n",
	})
	for i, path := range []string{chapter, filepath.Join(root, "10-本文", "02-岬.md"), filepath.Join(root, "海辺の記録.md"),
		filepath.Join(root, "10-本文", "03-港.md"), filepath.Join(root, "00-序章.TXT"), filepath.Join(root, "資料", "メモ.md")} {
		stamp := portalNow.Add(-time.Minute - time.Duration(i)*24*time.Hour)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	project, err := document.ReadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	libraryProject, err := document.ReadProject(library)
	if err != nil {
		t.Fatal(err)
	}
	h := newPortalHarness(t, mode, portalFixture{base: base, library: library, inLibrary: root}, appState{
		LastWorkspacePath: root,
		RecentWorkspaces:  []workspaceRecord{recordFor(project, portalNow), recordFor(libraryProject, portalNow.Add(-time.Hour))},
	})
	h.click("前回の執筆を続ける 海辺の試料作品")
	h.find("作品ホーム")
	h.find("パンくず")
	if h.app.active != nil || len(h.app.visibleTabs()) != 0 || len(h.app.home.recent) != 5 || h.app.home.recent[0].Path != chapter {
		t.Fatal("expected a home with five recent files and no tab")
	}
	scopeShot(t, h, "project-home")
	h.logBounds("project-home", "海辺の試料作品", "＋ 新規ファイル", "Canvas を開く", "作品情報（状態・あらすじ）", "01-出航")
	h.click("＋ 新規ファイル")
	h.find(createFileTitle)
	scopeShot(t, h, "create")
	h.click("キャンセル")
	h.click("作品情報（状態・あらすじ）")
	h.find("「海辺の試料作品」の作品情報")
	scopeShot(t, h, "work")
	h.click("キャンセル")
	h.clickRole(ui.RoleButton, "01-出航")
	if h.app.active == nil || h.app.active.file.Path != chapter {
		t.Fatal("recent manuscript did not open")
	}
	manuscript := h.app.active
	scopeShot(t, h, "manuscript")
	if mode.width >= 960 {
		h.logBounds("manuscript", "プロジェクトを切り替え", "一章 のアウトライン")
		h.click("プロジェクトを切り替え")
		h.find("プロジェクトを検索")
		scopeShot(t, h, "workspace-switcher")
		h.click("10-本文 を展開")
		h.find("10-本文 を折りたたむ")
		scopeShot(t, h, "workspace-switcher-expanded")
		h.view.Key(0, ui.KeyEscape)
		h.view.Frame()
		h.click("10-本文 の項目")
		h.find("新規フォルダーを作成")
		scopeShot(t, h, "folder")
		h.clickRole(ui.RoleButton, "01-前半")
		h.find("10-本文 に戻る")
		scopeShot(t, h, "folder-child")
		h.click("10-本文 に戻る")
	} else {
		h.click("省略されたパンくずを表示")
		scopeShot(t, h, "overflow")
		h.clickRole(ui.RoleButton, "10-本文")
		if h.app.focusedFolder != filepath.Dir(filepath.Dir(chapter)) {
			t.Fatal("overflow did not select the folder")
		}
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	h.click("一章 のアウトライン")
	h.find("見出しを検索")
	scopeShot(t, h, "outline")
	h.clickRole(ui.RoleButton, "到着")
	if manuscript.editor.CaretLine() != 6 {
		t.Fatalf("heading caret line %d", manuscript.editor.CaretLine())
	}
	h.clickRole(ui.RoleButton, "試料ライブラリ")
	if h.app.active != nil || h.app.project.Path != library {
		t.Fatal("library crumb did not open the library home")
	}
	h.find("ライブラリ「試料ライブラリ」の作品")
	h.find("1作品 · 合計 77字")
	h.logBounds("library-home", "ライブラリ「試料ライブラリ」の作品", "再集計", "＋ 新しい作品", "作品を絞り込み")
	scopeShot(t, h, "library-home")
	h.click("表")
	scopeShot(t, h, "library-table")
	h.clickRole(ui.RoleButton, "海辺の試料作品")
	if h.app.active != manuscript || h.app.active.editor.CaretLine() != 6 {
		t.Fatal("switching scope lost the open tab or caret")
	}
	h.view.Key(ui.Cmd, ui.KeyW)
	h.settle()
	h.find("作品ホーム")
	scopeShot(t, h, "empty-tabs")
	h.click("Canvas を開く")
	h.find("ボードがありません")
	scopeShot(t, h, "canvas")
	h.click("画面モード：キャンバス")
	h.click("本文")
	h.find("作品ホーム")
	h.click("作品情報（状態・あらすじ）")
	h.clickRole(ui.RoleTextField, "あらすじ")
	h.view.Type("灯台を出発する話。")
	h.click("保存")
	if work, _, err := document.ReadWork(root); err != nil || work.Summary != "灯台を出発する話。" {
		t.Fatalf("work was not saved: %+v %v", work, err)
	}
	h.clickRole(ui.RoleButton, "試料ライブラリ")
	launchPanel(t, h.view, outlinePanelTitle)
	h.settle()
	// This row can sit below the viewport on the narrow layout.
	for n := 0; n < 6; n++ {
		row := h.box("ライブラリのメモ.md")
		panel := h.box("ファイル・見出しパネル")
		if row.Y+row.H/2 < panel.Y+panel.H-8 {
			h.clickRole(ui.RoleTreeItem, "ライブラリのメモ.md")
			break
		}
		h.view.Scroll(ui.Point{X: panel.X + panel.W/2, Y: panel.Y + panel.H/2}, 0, 80)
		h.view.Frame()
	}
	if h.app.active == nil || h.app.active.file.Path != memo {
		t.Fatal("the library-root document did not open")
	}
}

func scopeShot(t *testing.T, h *portalHarness, label string) {
	t.Helper()
	dir := os.Getenv("THEN_SCOPE_SCREENSHOTS")
	if dir == "" {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	f, err := os.Create(filepath.Join(dir, "go-scope-"+h.mode.name+"-"+label+".png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, h.view.Image())
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatalf("capture: %v, close: %v", err, closeErr)
	}
}

func TestLibraryHomeSplitColorThemes(t *testing.T) {
	luma := func(c interface {
		RGBA() (uint32, uint32, uint32, uint32)
	}) float64 {
		r, g, b, _ := c.RGBA()
		return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 65535.0
	}
	for _, themeID := range []string{"night-library-dark", "blossom-dark", "blossom-light"} {
		t.Run(themeID, func(t *testing.T) {
			fx := newSessionFixture(t)
			mode := portalModes[0]
			mode.theme = themeID
			h := startSessionWork(t, mode, fx)
			h.app.panels.outline.status = panelClosed
			h.app.openWorkspace(fx.library)
			h.settle()
			h.view.MoveTo(ui.Point{X: 0, Y: 0})
			h.view.Frame()

			heading, ok := h.view.AccessByRole(ui.RoleHeading, "試料ライブラリ")
			if !ok {
				t.Fatalf("%s: missing library heading", themeID)
			}
			img := h.view.Image()
			bgLuma := luma(img.At(int(heading.Bounds.X)+int(heading.Bounds.W)+40, int(heading.Bounds.Y)+4))
			maxContrast := 0.0
			for y := int(heading.Bounds.Y); y < int(heading.Bounds.Y+heading.Bounds.H); y++ {
				for x := int(heading.Bounds.X); x < int(heading.Bounds.X+heading.Bounds.W); x++ {
					diff := luma(img.At(x, y)) - bgLuma
					if diff < 0 {
						diff = -diff
					}
					if diff > maxContrast {
						maxContrast = diff
					}
				}
			}
			if maxContrast < 0.35 {
				t.Fatalf("%s: library heading text contrast too low against background (maxDiff=%.3f, bgLuma=%.3f)", themeID, maxContrast, bgLuma)
			}
			if dir := os.Getenv("THEN_SPLIT_THEME_SHOTS"); dir != "" {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(filepath.Join(dir, "go-library-home-"+themeID+".png"))
				if err != nil {
					t.Fatal(err)
				}
				encodeErr := png.Encode(f, img)
				if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
					t.Fatalf("save png: %v %v", encodeErr, closeErr)
				}
			}
		})
	}
}

func TestBreadcrumbsNoBookIconAndHeadingOverflowPosition(t *testing.T) {
	fx := newSessionFixture(t)
	nestedDir := filepath.Join(fx.work, "01-第一部", "02-第二章", "03-第三節")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	deepFile := filepath.Join(nestedDir, "Then開発ログ.txt")
	content := "# ThenがGoで進化する……\n\n冒頭。\n\n## Wordみたいなページ表示を導入していく\n\n中盤。\n\n### 細かな調整\n\n本文。\n"
	if err := os.WriteFile(deepFile, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	shallowDir := filepath.Join(fx.work, "02_ログ")
	if err := os.MkdirAll(shallowDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shallowFile := filepath.Join(shallowDir, "ログ.txt")
	if err := os.WriteFile(shallowFile, []byte("# ThenがGoで進化する……\n\n冒頭。\n\n## Wordみたいなページ表示を導入していく\n\n本文。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := startSessionWork(t, portalModes[0], fx)
	h.view.Resize(1280, 740)
	h.view.SetScale(1)
	shotDir := os.Getenv("THEN_BREADCRUMB_FIX_SHOTS")
	saveShot := func(name string) {
		if shotDir == "" {
			return
		}
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(shotDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, h.view.Image()); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Shallow folder + 2 headings in a wide window:
	//    No project book icon, no stray overflow under project, both H1 and H2 visible.
	h.open(shallowFile)
	h.app.active.editor.JumpToLine(5)
	h.app.bumpTopbar()
	h.view.Frame()
	h.view.Frame()

	projBtn, ok := h.view.AccessByRole(ui.RoleButton, "プロジェクトを切り替え")
	if !ok {
		t.Fatal("missing project switcher button")
	}
	// Project switcher button should be text-only (no 15px book icon + 6px gap widening it).
	// For "海辺の試料作品" (7 CJK chars @ 12px ≈ 84px + 14px padding ≈ 98px), with icon it would be >= 119px.
	if projBtn.Bounds.W > 112 {
		t.Fatalf("project breadcrumb button width = %.1f, looks like book icon is still rendered", projBtn.Bounds.W)
	}
	if _, ok := h.view.AccessByRole(ui.RoleButton, "省略されたパンくずを表示"); ok {
		t.Fatal("unexpected path overflow button when only 1 folder is in trail")
	}
	if _, ok := h.view.AccessByRole(ui.RoleButton, "省略された見出しを表示"); ok {
		t.Fatal("unexpected heading overflow button for 2 headings in wide window")
	}
	h1Btn, ok := h.view.AccessByRole(ui.RoleButton, "ThenがGoで進化する…… のアウトライン")
	if !ok {
		t.Fatal("expected H1 heading visible in wide window")
	}
	h2Btn, ok := h.view.AccessByRole(ui.RoleButton, "Wordみたいなページ表示を導入していく のアウトライン")
	if !ok {
		t.Fatal("expected H2 heading visible in wide window")
	}
	if h1Btn.Bounds.X >= h2Btn.Bounds.X {
		t.Fatalf("expected H1 (%.1f) left of H2 (%.1f)", h1Btn.Bounds.X, h2Btn.Bounds.X)
	}
	saveShot("01-wide-two-headings.png")

	// 2. Medium width (width=960, available=517): H1 folds into heading overflow AFTER the file, NOT after project.
	h.view.Resize(960, 740)
	h.view.Frame()
	h.view.Frame()
	if _, ok := h.view.AccessByRole(ui.RoleButton, "省略されたパンくずを表示"); ok {
		t.Fatal("unexpected project-level path overflow button when only H1 heading is folded")
	}
	folderBtn, ok := h.view.AccessByRole(ui.RoleButton, "02_ログ の項目")
	if !ok {
		t.Fatal("expected folder crumb visible at medium width")
	}
	headOverflow, ok := h.view.AccessByRole(ui.RoleButton, "省略された見出しを表示")
	if !ok {
		t.Fatal("expected heading overflow button at medium width")
	}
	h2Btn, ok = h.view.AccessByRole(ui.RoleButton, "Wordみたいなページ表示を導入していく のアウトライン")
	if !ok {
		t.Fatal("expected H2 visible at medium width")
	}
	if headOverflow.Bounds.X <= folderBtn.Bounds.X+folderBtn.Bounds.W || headOverflow.Bounds.X >= h2Btn.Bounds.X {
		t.Fatalf("heading overflow (%.1f) must sit after folder/file (folder end %.1f) and before H2 (%.1f)",
			headOverflow.Bounds.X, folderBtn.Bounds.X+folderBtn.Bounds.W, h2Btn.Bounds.X)
	}
	h.click("省略された見出しを表示")
	h.find("ThenがGoで進化する……")
	saveShot("02-medium-heading-overflow-open.png")
	h.clickRole(ui.RoleButton, "ThenがGoで進化する……")
	if got := h.app.active.editor.CaretLine(); got != 0 {
		t.Fatalf("clicking folded H1 jumped to line %d, want 0", got)
	}

	// 3. Deeply nested folders (3 folders) + 3 headings in a wide window:
	//    Folder overflow sits after project; heading overflow sits after file.
	h.view.Resize(1280, 740)
	h.open(deepFile)
	h.app.active.editor.JumpToLine(9)
	h.app.bumpTopbar()
	h.view.Frame()
	h.view.Frame()

	projBtn, _ = h.view.AccessByRole(ui.RoleButton, "プロジェクトを切り替え")
	pathOverflow, ok := h.view.AccessByRole(ui.RoleButton, "省略されたパンくずを表示")
	if !ok {
		t.Fatal("expected path overflow for 3 nested folders")
	}
	midFolder, ok := h.view.AccessByRole(ui.RoleButton, "02-第二章 の項目")
	if !ok {
		t.Fatal("expected 02-第二章 folder crumb")
	}
	headOverflow, ok = h.view.AccessByRole(ui.RoleButton, "省略された見出しを表示")
	if !ok {
		t.Fatal("expected heading overflow for 3 heading levels")
	}
	h3Btn, ok := h.view.AccessByRole(ui.RoleButton, "細かな調整 のアウトライン")
	if !ok {
		t.Fatal("expected H3 crumb")
	}
	if !(projBtn.Bounds.X < pathOverflow.Bounds.X && pathOverflow.Bounds.X < midFolder.Bounds.X && midFolder.Bounds.X < headOverflow.Bounds.X && headOverflow.Bounds.X < h3Btn.Bounds.X) {
		t.Fatalf("breadcrumb order invalid: proj=%.1f pathOverflow=%.1f folder=%.1f headOverflow=%.1f h3=%.1f",
			projBtn.Bounds.X, pathOverflow.Bounds.X, midFolder.Bounds.X, headOverflow.Bounds.X, h3Btn.Bounds.X)
	}
	h.click("省略された見出しを表示")
	h.find("ThenがGoで進化する……")
	saveShot("03-deep-both-overflows-open.png")
}
