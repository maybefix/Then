package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/bmp"

	"thennative/internal/document"
)

func saveRegressionPNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("THEN_MYGO10_REGRESS_SHOTS")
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
	defer f.Close()
	if err := png.Encode(f, view.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestRegressionAccentBlendNotGray verifies R1: active file rows in the file
// tree and active search controls blend concrete theme accent colors rather
// than unresolved Palette tokens (which would blend as black/gray).
func TestRegressionAccentBlendNotGray(t *testing.T) {
	dir := t.TempDir()
	pathA := filepath.Join(dir, "chapter-01.md")
	pathB := filepath.Join(dir, "chapter-02.md")
	if err := os.WriteFile(pathA, []byte("海辺の灯台で風が鳴る。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathB, []byte("# 第二章\n波の音が遠くで響く。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	absDiff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}

	checkTree := func(themeID, shotName string) {
		t.Helper()
		project, err := document.ReadProject(dir)
		if err != nil {
			t.Fatal(err)
		}
		app := &application{
			settings: defaultWritingSettings(),
			theme:    themeID,
			fonts:    []string{defaultFontLabel},
			project:  project,
		}
		app.addTab("海辺の灯台で風が鳴る。\n", document.File{Path: pathA})
		app.panels.showHeadings = false
		app.openPanel(&app.panels.outline)
		view := ui.NewTester(app.view, 1100, 680)
		view.Frame()
		app.bumpAll()
		view.Frame()

		// Find the active file row in the tree.
		var rowBounds ui.Rect
		for _, n := range view.AccessAll() {
			if n.Role == ui.RoleTreeItem && strings.Contains(n.Name, "chapter-01") {
				rowBounds = n.Bounds
				break
			}
		}
		if rowBounds.W <= 0 || rowBounds.H <= 0 {
			t.Fatalf("[%s] active tree row not found", themeID)
		}
		th := app.palette.theme
		want := th.Resolve(th.Accent.Alpha(.1).Over(th.Background))
		blackBlend := th.Resolve(style.RGBA(0, 0, 0, .1).Over(th.Background))
		if app.palette.defaultFolio {
			sb := style.Hex(app.palette.def.sidebarBg)
			want = th.Resolve(style.Hex(defaultFolioSelectedBg))
			blackBlend = th.Resolve(style.RGBA(0, 0, 0, .11).Over(sb))
		}
		img := view.Image()
		sx := int(rowBounds.X + rowBounds.W*0.62)
		sy := int(rowBounds.Y + rowBounds.H*0.5)
		px := img.RGBAAt(sx, sy)
		if absDiff(px.R, want.R) > 3 || absDiff(px.G, want.G) > 3 || absDiff(px.B, want.B) > 3 {
			t.Errorf("[%s] active tree row pixel (%d,%d) = %v, want %v (black-blend would be %v)", themeID, sx, sy, px, want, blackBlend)
		}
		saveRegressionPNG(t, view, shotName)
	}

	checkTree("default", "r1-tree-light.png")
	checkTree("dark", "r1-tree-dark.png")

	// Search panel: active option button ("Aa") and active scope button ("文書") should blend concrete accent.
	project, err := document.ReadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := &application{
		settings: defaultWritingSettings(),
		theme:    "default",
		fonts:    []string{defaultFontLabel},
		project:  project,
	}
	app.addTab("# 第一章\n海辺の灯台で風が鳴る。\n", document.File{Path: pathA})
	app.search.query = "灯台"
	app.searchOptions.MatchCase = true
	app.openPanel(&app.panels.search)
	view := ui.NewTester(app.view, 1100, 680)
	view.Frame()
	app.bumpAll()
	view.Frame()

	aaBounds, ok := view.Find("大文字と小文字を区別")
	if !ok {
		t.Fatalf("search MatchCase button not found")
	}
	img := view.Image()
	// Sample corner inside the active button (away from "Aa" glyph center).
	sx, sy := int(aaBounds.X+3), int(aaBounds.Y+3)
	px := img.RGBAAt(sx, sy)
	if int(px.B)-int(px.R) < 4 {
		t.Errorf("active search Aa button pixel (%d,%d) = %v looks neutral gray (expected accent tint)", sx, sy, px)
	}
	saveRegressionPNG(t, view, "r1-search-light.png")
}

// TestRegressionPanelScrollSurvivesTyping verifies R2: scrolling the outline
// panel (and search results) survives typing (OnChange / OnCursorChange / search.bump).
func TestRegressionPanelScrollSurvivesTyping(t *testing.T) {
	var b strings.Builder
	for i := range 80 {
		b.WriteString("# 見出し")
		b.WriteString(string(rune('A' + i%26)))
		b.WriteString(strings.Repeat("x", i%3))
		b.WriteString("\n本文テキスト\n")
	}
	app := &application{settings: defaultWritingSettings(), theme: "default", fonts: []string{defaultFontLabel}}
	app.addTab(b.String(), document.File{Path: "a.md"})
	view := ui.NewTester(app.view, 1100, 600)
	view.Frame()
	app.panels.showHeadings = true
	app.openPanel(&app.panels.outline)
	app.bumpAll()
	view.Frame()

	firstVisible := func() string {
		for _, n := range view.AccessAll() {
			if strings.HasPrefix(n.Name, "H1 ") && n.Bounds.Y > 124 {
				return n.Name
			}
		}
		return ""
	}
	start := firstVisible()
	if start == "" {
		t.Fatalf("outline rows not found")
	}
	r, _ := view.Find(start)
	for range 8 {
		view.Scroll(ui.Point{X: r.X + 10, Y: r.Y + 40}, 0, 200)
	}
	scrolled := firstVisible()
	if scrolled == start {
		t.Fatalf("could not scroll the outline panel")
	}
	app.active.editor.OnChange()
	app.active.editor.OnCursorChange()
	view.Frame()
	afterType := firstVisible()
	if afterType != scrolled {
		t.Errorf("outline scroll reset after typing: scrolled=%q afterType=%q", scrolled, afterType)
	}
	saveRegressionPNG(t, view, "r2-outline-scrolled.png")
}

// TestRegressionSettingsScrollSurvivesToggle verifies R3: toggling a checkbox
// inside the Settings modal preserves the body ScrollView offset, while
// closing and reopening Settings starts back at the top.
func TestRegressionSettingsScrollSurvivesToggle(t *testing.T) {
	app := &application{settings: defaultWritingSettings(), theme: "default", fonts: []string{defaultFontLabel}}
	app.addTab("本文", document.File{Path: "a.md"})
	view := ui.NewTester(app.view, 960, 520)
	view.Frame()
	if err := view.Click("設定"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("執筆サポート"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	target := "前後の原稿へのリンクを表示"
	for range 30 {
		if b, ok := view.Find(target); ok && b.Y > 120 && b.Y+b.H < 440 {
			break
		}
		view.Scroll(ui.Point{X: 600, Y: 300}, 0, 120)
	}
	before, ok := view.Find(target)
	if !ok {
		t.Fatalf("%q not found", target)
	}
	if err := view.Click(target); err != nil {
		t.Fatal(err)
	}
	view.Advance(300 * time.Millisecond)
	view.Frame()
	after, ok := view.Find(target)
	if !ok || after.Y-before.Y > 4 || before.Y-after.Y > 4 {
		t.Errorf("settings body scroll jumped after toggling: before Y=%v after=%+v", before.Y, after)
	}
}

// TestRegressionWebPAndBMPDecode verifies R4: WebP and BMP decoders are
// registered for ui.DecodeBitmapScaled and Canvas reference cards render WebP.
func TestRegressionWebPAndBMPDecode(t *testing.T) {
	// 1x1 VP8L lossless WebP (valid minimal WebP).
	webpBytes, err := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ui.DecodeBitmapScaled(webpBytes, 1600); err != nil {
		t.Fatalf("WebP decode failed: %v", err)
	}

	// 8x8 BMP encoded with golang.org/x/image/bmp.
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.SetRGBA(x, y, color.RGBA{R: 48, G: 132, B: 210, A: 255})
		}
	}
	var bmpBuf bytes.Buffer
	if err := bmp.Encode(&bmpBuf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := ui.DecodeBitmapScaled(bmpBuf.Bytes(), 1600); err != nil {
		t.Fatalf("BMP decode failed: %v", err)
	}

	// Render a Canvas reference card backed by a .webp file.
	fx := newSessionFixture(t)
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{"schemaVersion":1,"materialsFolder":"素材"}`,
	})
	webpPath := filepath.Join(fx.work, "素材", "資料", "sample.webp")
	if err := os.MkdirAll(filepath.Dir(webpPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(webpPath, webpBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	boardJSON := `{"then":{"version":1,"name":"WebP資料","updatedAt":100},"nodes":[` +
		`{"id":"r-webp","type":"reference","x":24,"y":24,"width":240,"height":200,"scope":"project","sourcePath":"素材/資料/sample.webp","name":"sample.webp","kind":"image","size":44,"imported":true}` +
		`],"edges":[]}`
	writePortalTree(t, fx.work, map[string]string{".then/boards/webp.canvas": boardJSON})

	h := startSessionWork(t, portalModes[0], fx)
	h.app.openCanvas()
	h.view.Frame()
	h.click("ファイル・見出しパネルを閉じる")
	h.app.home.view.pan = canvasPoint{24, 24}
	h.view.Frame()
	if _, ok := h.view.AccessNamed("sample.webp"); !ok {
		t.Fatalf("Canvas WebP reference card not rendered")
	}
	for _, n := range h.view.AccessAll() {
		if strings.Contains(n.Name, "読み込めません") || strings.Contains(n.Name, "表示できません") {
			t.Errorf("Canvas WebP card showed load error: %q", n.Name)
		}
	}
	saveRegressionPNG(t, h.view, "r4-canvas-webp.png")
}

// TestRegressionResizeRetainedPanelsAndTopbar verifies C1: resizing the window
// between non-breakpoint sizes updates panel/topbar layout without rebuilding
// UI nodes or losing search input focus / outline scroll.
func TestRegressionResizeRetainedPanelsAndTopbar(t *testing.T) {
	var b strings.Builder
	for i := range 60 {
		b.WriteString("# 見出し")
		b.WriteString(string(rune('A' + i%26)))
		b.WriteString("\n本文。\n")
	}
	app := &application{settings: defaultWritingSettings(), theme: "default", fonts: []string{defaultFontLabel}}
	app.addTab(b.String(), document.File{Path: "a.md"})
	app.panels.showHeadings = true
	app.openPanel(&app.panels.outline)
	app.openPanel(&app.panels.search)
	view := ui.NewTester(app.view, 1200, 760)
	view.Frame()

	// Scroll outline panel down.
	firstVisible := func() string {
		for _, n := range view.AccessAll() {
			if strings.HasPrefix(n.Name, "H1 ") && n.Bounds.Y > 124 {
				return n.Name
			}
		}
		return ""
	}
	start := firstVisible()
	r, _ := view.Find(start)
	for range 6 {
		view.Scroll(ui.Point{X: r.X + 10, Y: r.Y + 40}, 0, 200)
	}
	scrolled := firstVisible()
	if scrolled == start {
		t.Fatalf("could not scroll outline")
	}

	// Focus the search input and settle.
	if err := view.Click("検索語"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	beforeMade := view.Stats().Made

	// Resize across several sizes well above compact/dock breakpoints.
	for _, sz := range [][2]float32{{1180, 750}, {1140, 730}, {1220, 770}, {1160, 740}} {
		view.Resize(sz[0], sz[1])
	}
	afterMade := view.Stats().Made
	if delta := afterMade - beforeMade; delta != 0 {
		t.Errorf("window resize rebuilt %d UI nodes (want 0 retained rebuilds)", delta)
	}
	if got := firstVisible(); got != scrolled {
		t.Errorf("outline scroll changed on resize: before=%q after=%q", scrolled, got)
	}
	// Search input should still have focus so typing updates query.
	view.Type("本文")
	view.Frame()
	if app.search.query != "本文" {
		t.Errorf("search input lost focus across resize: query=%q, want %q", app.search.query, "本文")
	}
}

// TestRegressionSystemThemeUpdatesOpenSettingsModal verifies C2: when the app
// follows the system theme ("システム") and the window appearance switches to
// dark while Settings is open, Settings updates immediately to Dark.
func TestRegressionSystemThemeUpdatesOpenSettingsModal(t *testing.T) {
	app := &application{
		settings: defaultWritingSettings(),
		theme:    "システム",
		fonts:    []string{defaultFontLabel},
	}
	app.addTab("本文", document.File{Path: "a.md"})
	view := ui.NewTester(app.view, 960, 620)
	view.Frame()
	if err := view.Click("設定"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if app.palette.def.dark {
		t.Fatalf("expected light palette initially under system theme")
	}

	// Simulate OS switching to dark mode while Settings is open.
	app.ui.ctx.Post(func() {
		app.ui.ctx.SetTheme(ui.DarkTheme())
	})
	view.Frame()
	view.Frame()

	if !app.palette.def.dark {
		t.Fatalf("app.palette did not switch to dark after system appearance change")
	}
	// Check pixel inside Settings dialog body is dark (not stale light background).
	dialogBounds, ok := view.Find("設定")
	if !ok {
		t.Fatalf("settings dialog header not found")
	}
	img := view.Image()
	px := img.RGBAAt(int(dialogBounds.X+40), int(dialogBounds.Y+120))
	if int(px.R)+int(px.G)+int(px.B) > 200 {
		t.Errorf("settings modal background pixel remained light after OS dark switch: %v", px)
	}
	saveRegressionPNG(t, view, "c2-settings-system-dark.png")
}

// TestRegressionEmptyOutlineDoesNotStealFocusOnTyping verifies C3: having the
// outline panel open with 0 headings does not steal focus from the editor when
// typing triggers panel refreshes.
func TestRegressionEmptyOutlineDoesNotStealFocusOnTyping(t *testing.T) {
	app := &application{settings: defaultWritingSettings(), theme: "default", fonts: []string{defaultFontLabel}}
	app.addTab("見出しのない本文", document.File{Path: "a.md"})
	view := ui.NewTester(app.view, 1000, 600)
	view.Frame()
	app.panels.showHeadings = true
	app.openPanel(&app.panels.outline)
	app.bumpAll()
	view.Frame()

	app.active.editor.Focus()
	view.Frame()
	if !app.active.editor.HasFocus() {
		t.Fatalf("editor did not receive focus")
	}
	// Typing updates text and bumps panels.
	view.Type("あ")
	view.Frame()
	if !app.active.editor.HasFocus() {
		t.Errorf("editor lost focus after typing with empty outline panel open")
	}
}
