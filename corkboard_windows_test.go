//go:build windows

package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func writeCorkboardShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := filepath.Join(".tmp", "corkboard-20261130")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCorkboardViewEditReorderAndNavigation(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.RemoveAll(fx.work); err != nil {
		t.Fatal(err)
	}
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{
  "schemaVersion": 1,
  "materialsFolder": "素材",
  "order": {
    ".": ["01-港の朝.txt", "02-灯台へ.md", "03-霧笛.txt", "04-帰路.md", "05-記録.md", "20-第二章"],
    "20-第二章": ["01-出航.txt", "02-夜海.md"]
  },
  "fileProgress": {
    "01-港の朝.txt": {"status": "writing"},
    "02-灯台へ.md": {"status": "revising"},
    "03-霧笛.txt": {"status": "done"},
    "04-帰路.md": {"status": "todo"},
    "05-記録.md": {"status": "archived"}
  }
}`,
		"01-港の朝.txt":       "\uFEFF---\r\nunknown: [灯台, 7]\r\nsynopsis: 霧が晴れる前の港で、古い手紙を見つける場面。\r\n---\r\n# 第一話\r\n港の石畳は濡れていた。遠くで汽笛が鳴る。\r\n",
		"02-灯台へ.md":        "---\nsynopsis: 灯台守と再会し、鍵を受け取る。\n---\n石段を登り切ると、海風が一気に強くなった。",
		"03-霧笛.txt":        "---\ntags: [夜]\n---\n霧笛が三度鳴り、船影が浮かび上がる。",
		"04-帰路.md":         "---\nsynopsis: |\n  一行目の読み取り専用概要\n  二行目の続き\n---\n帰り道は静かだった。",
		"05-記録.md":         "---\nsynopsis: [unclosed\n---\n壊れたYAMLのある原稿。",
		"20-第二章/01-出航.txt": "---\nsynopsis: 新しい船が出る朝。\n---\n帆を上げて外海へ出た。",
		"20-第二章/02-夜海.md":  "---\nsynopsis: 星明かりの航海。\n---\n波は穏やかだった。",
		"素材/登場人物.md":       "---\nsynopsis: 素材ノート\n---\n灯台守のメモ。",
	})

	openTabPath := filepath.Join(fx.work, "02-灯台へ.md")
	fx.first = openTabPath
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()
	// Close the floating files panel so the corkboard cards are unobstructed for inspection.
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}

	// Switch to コルクボード via the topbar mode switcher.
	h.click("画面モード：本文")
	item, ok := h.view.AccessByRole(ui.RoleMenuItemRadio, "コルクボード")
	if !ok {
		t.Fatal("コルクボード mode menu item missing")
	}
	h.view.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
	h.view.Frame()
	h.view.Frame()

	if !h.app.corkboard.open {
		t.Fatal("corkboard did not open")
	}
	if _, ok := h.view.Find("画面モード：コルクボード"); !ok {
		t.Fatal("topbar mode label did not switch to コルクボード")
	}
	// Document tabs must be hidden in corkboard mode.
	if _, ok := h.view.AccessByRole(ui.RoleTab, "02-灯台へ.md"); ok {
		t.Fatal("document tabs should be hidden in corkboard mode")
	}
	// Header summary and 5 manuscript cards (folder 20-第二章 and 素材 are excluded).
	hasSummary := func(prefix string) bool {
		for _, item := range h.view.AccessAll() {
			if strings.HasPrefix(item.Name, prefix) {
				return true
			}
		}
		return false
	}
	if !hasSummary("5 ファイル · ") {
		t.Fatal("corkboard header file count missing")
	}
	// .txt hides extension; .md keeps extension.
	if _, ok := h.view.AccessByRole(ui.RoleButton, "01-港の朝"); !ok {
		t.Fatal("card 01-港の朝 (.txt extension stripped) missing")
	}
	if _, ok := h.view.AccessByRole(ui.RoleButton, "02-灯台へ.md"); !ok {
		t.Fatal("card 02-灯台へ.md missing")
	}
	if _, ok := h.view.AccessByRole(ui.RoleButton, "登場人物.md"); ok {
		t.Fatal("material note should not appear as a corkboard card")
	}
	if _, ok := h.view.AccessByRole(ui.RoleButton, "20-第二章"); ok {
		t.Fatal("subfolder should not appear as a corkboard card")
	}
	for _, label := range []string{"執筆中", "推敲中", "完了", "未着手", "アーカイブ"} {
		if _, ok := h.view.AccessNamed(label); !ok {
			t.Errorf("progress mark %q missing", label)
		}
	}
	writeCorkboardShot(t, "go-corkboard-light", h.view.Image())

	// 1. Edit closed BOM+CRLF manuscript's synopsis inline and verify byte preservation.
	closedPath := filepath.Join(fx.work, "01-港の朝.txt")
	card1, ok := h.view.AccessByRole(ui.RoleGroup, "01-港の朝")
	if !ok {
		t.Fatal("card group 01-港の朝 missing")
	}
	h.view.ClickAt(ui.Point{X: card1.Bounds.X + card1.Bounds.W/2, Y: card1.Bounds.Y + card1.Bounds.H/2})
	h.view.Frame()
	if !samePath(h.app.corkboard.editing, closedPath) {
		t.Fatalf("expected editing %q, got %q", closedPath, h.app.corkboard.editing)
	}
	h.app.corkboard.draft = "朝霧の港で古い封筒を拾う場面。"
	h.view.Frame()
	writeCorkboardShot(t, "go-corkboard-editing", h.view.Image())
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if h.app.corkboard.editing != "" {
		t.Fatalf("editing did not finish on Enter: %q", h.app.corkboard.editing)
	}
	rawClosed, err := os.ReadFile(closedPath)
	if err != nil {
		t.Fatal(err)
	}
	wantClosed := "\uFEFF---\r\nunknown: [灯台, 7]\r\nsynopsis: 朝霧の港で古い封筒を拾う場面。\r\n---\r\n# 第一話\r\n港の石畳は濡れていた。遠くで汽笛が鳴る。\r\n"
	if string(rawClosed) != wantClosed {
		t.Fatalf("closed BOM+CRLF file mismatch:\n got: %q\nwant: %q", string(rawClosed), wantClosed)
	}

	// 2. Escape cancels editing without writing.
	card3, ok := h.view.AccessByRole(ui.RoleGroup, "03-霧笛")
	if !ok {
		t.Fatal("card group 03-霧笛 missing")
	}
	h.view.ClickAt(ui.Point{X: card3.Bounds.X + card3.Bounds.W/2, Y: card3.Bounds.Y + card3.Bounds.H/2})
	h.view.Frame()
	h.app.corkboard.draft = "破棄されるべき概要"
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	raw3, err := os.ReadFile(filepath.Join(fx.work, "03-霧笛.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw3), "破棄されるべき概要") {
		t.Fatal("Esc should not write synopsis")
	}

	// 3. Edit open tab's synopsis inline: updates tab front matter without disk overwrite.
	card2, ok := h.view.AccessByRole(ui.RoleGroup, "02-灯台へ.md")
	if !ok {
		t.Fatal("card group 02-灯台へ.md missing")
	}
	h.view.ClickAt(ui.Point{X: card2.Bounds.X + card2.Bounds.W/2, Y: card2.Bounds.Y + card2.Bounds.H/2})
	h.view.Frame()
	h.app.corkboard.draft = "灯台守から真鍮の鍵を受け取る。"
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	openTab := h.app.openTabForPath(openTabPath)
	if openTab == nil {
		t.Fatal("open tab missing")
	}
	if meta, _ := openTab.file.Metadata(); !strings.Contains(meta, "灯台守から真鍮の鍵を受け取る。") {
		t.Fatalf("open tab front matter not updated: %q", meta)
	}

	// 4. Readonly synopsis (block scalar) cannot enter edit mode.
	card4, ok := h.view.AccessByRole(ui.RoleGroup, "04-帰路.md")
	if !ok {
		t.Fatal("card group 04-帰路.md missing")
	}
	h.view.ClickAt(ui.Point{X: card4.Bounds.X + card4.Bounds.W/2, Y: card4.Bounds.Y + card4.Bounds.H/2})
	h.view.Frame()
	if h.app.corkboard.editing != "" {
		t.Fatalf("readonly synopsis entered edit mode: %q", h.app.corkboard.editing)
	}

	// 5. External change conflict prompt: "この概要で上書きする" keeps external body.
	h.view.ClickAt(ui.Point{X: card1.Bounds.X + card1.Bounds.W/2, Y: card1.Bounds.Y + card1.Bounds.H/2})
	h.view.Frame()
	external := "\uFEFF---\r\nunknown: [灯台, 7]\r\nsynopsis: 朝霧の港で古い封筒を拾う場面。\r\n---\r\n# 第一話\r\n他アプリで追記した本文。\r\n"
	if err := os.WriteFile(closedPath, []byte(external), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.corkboard.draft = "競合後に上書きした概要。"
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if !h.app.prompt.open || h.app.prompt.title != "ほかのアプリでファイルが変更されました" {
		t.Fatalf("expected conflict prompt, got %+v", h.app.prompt)
	}
	h.click("この概要で上書きする")
	h.view.Frame()
	rawAfterConflict, err := os.ReadFile(closedPath)
	if err != nil {
		t.Fatal(err)
	}
	wantAfterConflict := "\uFEFF---\r\nunknown: [灯台, 7]\r\nsynopsis: 競合後に上書きした概要。\r\n---\r\n# 第一話\r\n他アプリで追記した本文。\r\n"
	if string(rawAfterConflict) != wantAfterConflict {
		t.Fatalf("conflict overwrite mismatch:\n got: %q\nwant: %q", string(rawAfterConflict), wantAfterConflict)
	}

	// 6. Drag-and-drop reorder: drag card 03-霧笛 before card 01-港の朝.
	card1, _ = h.view.AccessByRole(ui.RoleGroup, "01-港の朝")
	card3, _ = h.view.AccessByRole(ui.RoleGroup, "03-霧笛")
	x0, y0 := card3.Bounds.X+card3.Bounds.W/2, card3.Bounds.Y+16
	x1, y1 := card1.Bounds.X+20, card1.Bounds.Y+16
	h.view.Press(ui.Point{X: x0, Y: y0}, 0)
	for i := 1; i <= 8; i++ {
		h.view.MoveTo(ui.Point{X: x0 + (x1-x0)*float32(i)/8, Y: y0 + (y1-y0)*float32(i)/8})
		h.view.Frame()
	}
	h.view.Release(ui.Point{X: x1, Y: y1})
	h.view.Frame()
	h.view.Frame()
	reordered := h.app.corkboardFiles(fx.work)
	if len(reordered) < 2 || reordered[0].Name != "03-霧笛.txt" || reordered[1].Name != "01-港の朝.txt" {
		names := make([]string, len(reordered))
		for i, e := range reordered {
			names[i] = e.Name
		}
		t.Fatalf("drag reorder failed, got order %v", names)
	}

	// 7. Clicking another manuscript folder in binder switches corkboard folder.
	subFolder := filepath.Join(fx.work, "20-第二章")
	h.app.collapsedFolders = map[string]bool{subFolder: true}
	if !h.app.handleCorkboardFolderClick(subFolder) {
		t.Fatal("handleCorkboardFolderClick should take a different manuscript folder")
	}
	if h.app.collapsedFolders[subFolder] {
		t.Fatal("collapsed folder should expand when clicked in corkboard mode")
	}
	h.view.Frame()
	if !hasSummary("2 ファイル · ") {
		t.Fatal("corkboard did not switch to 20-第二章")
	}
	// Clicking the already-shown folder returns false (normal toggle).
	if h.app.handleCorkboardFolderClick(subFolder) {
		t.Fatal("clicking already-shown folder should fall through to toggle")
	}
	// Clicking material folder returns false.
	if h.app.handleCorkboardFolderClick(filepath.Join(fx.work, "素材")) {
		t.Fatal("clicking material folder should not switch corkboard")
	}

	// Switch back to root for dark screenshot.
	h.app.handleCorkboardFolderClick(fx.work)
	h.app.theme = "dark"
	h.view.Frame()
	writeCorkboardShot(t, "go-corkboard-dark", h.view.Image())

	// 8. Double-clicking a card header opens the file in write mode.
	head3, ok := h.view.AccessByRole(ui.RoleButton, "03-霧笛")
	if !ok {
		t.Fatal("card head 03-霧笛 missing")
	}
	h.view.Advance(time.Second)
	h.view.ClickAt(ui.Point{X: head3.Bounds.X + head3.Bounds.W/2, Y: head3.Bounds.Y + head3.Bounds.H/2})
	h.view.ClickAt(ui.Point{X: head3.Bounds.X + head3.Bounds.W/2, Y: head3.Bounds.Y + head3.Bounds.H/2})
	h.settle()
	h.view.Frame()
	if h.app.corkboard.open {
		t.Fatal("double-clicking card should return to write mode")
	}
	if h.app.active == nil || !samePath(h.app.active.file.Path, filepath.Join(fx.work, "03-霧笛.txt")) {
		t.Fatalf("expected 03-霧笛.txt to open, got %v", h.app.active)
	}

	// 9. Narrow window renders responsive 2-column corkboard grid cleanly.
	narrow := startSessionWork(t, portalModes[2], fx)
	if _, ok := narrow.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		narrow.click("ファイル・見出しパネルを閉じる")
	}
	narrow.app.openCorkboard()
	narrow.view.Frame()
	narrow.view.Frame()
	writeCorkboardShot(t, "go-corkboard-narrow", narrow.view.Image())
}

func TestCorkboardSections(t *testing.T) {
	fx := newSessionFixture(t)

	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": "# 星の海\n船を出す。\n## 夜明け\n空が白む。\n# 星の海\n港へ戻る。"})
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.openCorkboard()
	h.view.Frame()
	h.click("見出し別")
	h.view.Frame()
	writeCorkboardShot(t, "sections29", h.view.Image())
	h.click("ファイル別")
	if h.app.corkboard.headingPath != "" {
		t.Fatal("back")
	}
	h.click("見出し別")
	h.view.Frame()
	h.click("H1 星の海、5行目")
	h.settle()
	if h.app.corkboard.open || h.app.active.editor.CaretLine() != 4 {
		t.Fatal("jump failed")
	}
}

func TestCorkSectionDrag(t *testing.T) {
	fx := newSessionFixture(t)
	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": "# 朝\n船\n## 港\n波\n# 夜\n星", "月.md": "---\nsynopsis: " + strings.Repeat("夜空の月。", 80) + "\n---\n# 月\n光"})
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.openCorkboard()
	h.view.Frame()
	short, _ := h.view.AccessByRole(ui.RoleGroup, "海辺の記録.md")
	long, _ := h.view.AccessByRole(ui.RoleGroup, "月.md")
	if short.Bounds.H != 176 || long.Bounds.H != short.Bounds.H || long.Bounds.W != short.Bounds.W {
		t.Fatalf("card sizes: %v %v", short.Bounds, long.Bounds)
	}
	writeCorkboardShot(t, "cards29-equal", h.view.Image())
	h.click("見出し別")
	h.view.Frame()
	first, ok := h.view.AccessByRole(ui.RoleButton, "H1 朝、1行目")
	last, ok2 := h.view.AccessByRole(ui.RoleButton, "H1 夜、5行目")
	if !ok || !ok2 {
		t.Fatal("missing sections")
	}
	x0, y0 := first.Bounds.X+50, first.Bounds.Y+40
	x1, y1 := last.Bounds.X+last.Bounds.W-18, last.Bounds.Y+40
	h.view.Press(ui.Point{X: x0, Y: y0}, 0)
	for i := 1; i <= 10; i++ {
		h.view.MoveTo(ui.Point{X: x0 + (x1-x0)*float32(i)/10, Y: y0 + (y1-y0)*float32(i)/10})
		h.view.Frame()
	}
	writeCorkboardShot(t, "sections29-drag", h.view.Image())
	h.view.Release(ui.Point{X: x1, Y: y1})
	h.view.Frame()
	h.settle()
	h.view.Frame()
	want := "# 夜\n星\n# 朝\n船\n## 港\n波"
	b, err := os.ReadFile(fx.first)
	if err != nil || string(b) != want || h.app.active.editor.Text().String() != want || !h.app.corkboard.open {
		t.Fatalf("move %q %v %s", b, err, h.app.status)
	}
	writeCorkboardShot(t, "sections29-moved", h.view.Image())
	h.click("原稿を切り替え")
	h.click("月.md")
	h.view.Frame()
	if _, ok := h.view.AccessByRole(ui.RoleButton, "H1 月、1行目"); !ok {
		t.Fatal("file picker did not switch the board")
	}
}

func TestCorkNewSection(t *testing.T) {
	fx := newSessionFixture(t)
	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": "# 朝\n船\n# 昼\n港\n# 夜\n星\n# 月\n海"})
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.openCorkboard()
	h.view.Frame()
	h.click("見出し別")
	h.click("セクションを追加")
	h.view.Frame()
	h.view.Type("帰港")
	h.click("H3")
	h.view.Frame()
	writeCorkboardShot(t, "level29-choice", h.view.Image())
	h.click("追加")
	h.settle()
	h.view.Frame()
	first, last := h.find("H1 朝、1行目"), h.find("H3 帰港、9行目")
	if first.W != last.W || first.H != last.H || !strings.HasSuffix(h.app.active.editor.Text().String(), "海\n### 帰港\n") {
		t.Fatal(first, last)
	}
	writeCorkboardShot(t, "level29-result", h.view.Image())
	h.click("セクションを追加")
	if h.app.fileDialog.sectionLevel != 3 {
		t.Fatal("last level")
	}
	h.view.Type("終章")
	h.click("H6")
	h.click("追加")
	h.settle()
	h.find("H6 終章、10行目")
}
