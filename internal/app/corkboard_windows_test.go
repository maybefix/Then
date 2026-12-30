//go:build windows

package app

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
	"thennative/internal/notation"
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
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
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
	for _, label := range []string{"01-港の朝 の進捗: 執筆中", "02-灯台へ.md の進捗: 推敲中", "03-霧笛 の進捗: 完了", "04-帰路.md の進捗: 未着手", "05-記録.md の進捗: アーカイブ"} {
		if _, ok := h.view.AccessNamed(label); !ok {
			t.Errorf("progress mark %q missing", label)
		}
	}
	writeCorkboardShot(t, "go-corkboard-light", h.view.Image())
	h.click("01-港の朝 の進捗: 執筆中")
	writeCorkboardShot(t, "progress30-menu", h.view.Image())
	h.click("完了")
	if _, ok := h.view.AccessNamed("01-港の朝 の進捗: 完了"); !ok || h.app.fileProgress("01-港の朝.txt") != "done" {
		t.Fatal("card progress did not update")
	}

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
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	// Mode menu uses the concise "セクションボード" label.
	h.click("画面モード：本文")
	item, ok := h.view.AccessByRole(ui.RoleMenuItemRadio, "セクションボード")
	if !ok {
		t.Fatal("セクションボード mode menu item missing")
	}
	if _, old := h.view.AccessByRole(ui.RoleMenuItem, "この原稿の見出し別ボード"); old {
		t.Fatal("legacy verbose mode label should be removed")
	}
	h.view.ClickAt(ui.Point{X: item.Bounds.X + item.Bounds.W/2, Y: item.Bounds.Y + item.Bounds.H/2})
	h.view.Frame()
	h.view.Frame()
	if _, ok := h.view.Find("画面モード：セクションボード"); !ok {
		t.Fatal("topbar mode label did not switch to セクションボード")
	}
	writeCorkboardShot(t, "sections30-cards", h.view.Image())
	h.click("ファイル")
	if h.app.corkboard.headingPath != "" {
		t.Fatal("back")
	}
	h.click("セクション")
	h.view.Frame()
	// Open full document at the second "# 星の海" heading (line 5) via the card's "原稿全体で開く" button.
	secondCard, ok := h.view.AccessByRole(ui.RoleGroup, "H1 星の海、5行目")
	if !ok {
		t.Fatal("second heading card missing")
	}
	var fullBtn ui.Point
	foundFull := false
	for _, el := range h.view.AccessAll() {
		if el.Role == ui.RoleButton && el.Name == "原稿全体で開く" &&
			el.Bounds.X >= secondCard.Bounds.X && el.Bounds.X+el.Bounds.W <= secondCard.Bounds.X+secondCard.Bounds.W+2 &&
			el.Bounds.Y >= secondCard.Bounds.Y && el.Bounds.Y+el.Bounds.H <= secondCard.Bounds.Y+secondCard.Bounds.H+2 {
			fullBtn = ui.Point{X: el.Bounds.X + el.Bounds.W/2, Y: el.Bounds.Y + el.Bounds.H/2}
			foundFull = true
			break
		}
	}
	if !foundFull {
		t.Fatal("原稿全体で開く button missing on second heading card")
	}
	h.view.ClickAt(fullBtn)
	h.settle()
	if h.app.corkboard.open || h.app.active.editor.CaretLine() != 4 {
		t.Fatalf("jump failed: open=%v line=%d", h.app.corkboard.open, h.app.active.editor.CaretLine())
	}

	// Open section board directly from the command palette.
	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Frame()
	h.view.Type("セクションボード")
	h.view.Frame()
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	h.view.Frame()
	if !h.app.corkboard.open || h.app.corkboard.headingPath == "" {
		t.Fatalf("command palette did not open section board: open=%v heading=%q", h.app.corkboard.open, h.app.corkboard.headingPath)
	}
}

func TestCorkSectionDrag(t *testing.T) {
	fx := newSessionFixture(t)
	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": "# 朝\n船\n## 港\n波\n# 夜\n星", "月.md": "---\nsynopsis: " + strings.Repeat("夜空の月。", 80) + "\n---\n# 月\n光"})
	h := startSessionWork(t, portalModes[0], fx)
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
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
	h.click("セクション")
	h.view.Frame()
	// Set synopses before reordering to verify they follow the moved headings.
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 1, title: "朝", occurrence: 0}, 0, "朝に出航する。")
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 1, title: "夜", occurrence: 0}, 4, "夜空の星を見る。")
	h.view.Frame()
	first, ok := h.view.AccessByRole(ui.RoleGroup, "H1 朝、1行目")
	last, ok2 := h.view.AccessByRole(ui.RoleGroup, "H1 夜、5行目")
	if !ok || !ok2 {
		t.Fatal("missing sections")
	}
	if first.Bounds.H != last.Bounds.H || first.Bounds.W != last.Bounds.W {
		t.Fatalf("section card sizes differ: %v vs %v", first.Bounds, last.Bounds)
	}
	x0, y0 := first.Bounds.X+50, first.Bounds.Y+16
	x1, y1 := last.Bounds.X+last.Bounds.W-18, last.Bounds.Y+16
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
	if got := h.app.sectionSynopsisOf(fx.first, sectionSynopsisKey{level: 1, title: "朝", occurrence: 0}); got != "朝に出航する。" {
		t.Fatalf("synopsis did not follow moved heading: %q", got)
	}
	if got := h.app.sectionSynopsisOf(fx.first, sectionSynopsisKey{level: 1, title: "夜", occurrence: 0}); got != "夜空の星を見る。" {
		t.Fatalf("night synopsis lost after reorder: %q", got)
	}
	writeCorkboardShot(t, "sections29-moved", h.view.Image())
	h.click("海辺の記録.md")
	h.click("月.md")
	h.view.Frame()
	if _, ok := h.view.AccessByRole(ui.RoleGroup, "H1 月、1行目"); !ok {
		t.Fatal("file picker did not switch the board")
	}
}

func TestCorkNewSection(t *testing.T) {
	fx := newSessionFixture(t)
	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": "# 朝\n船\n# 昼\n港\n# 夜\n星\n# 月\n海"})
	h := startSessionWork(t, portalModes[0], fx)
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.openCorkboard()
	h.view.Frame()
	h.click("セクション")
	h.click("セクションを追加")
	h.view.Frame()
	h.view.Type("帰港")
	h.click("H3")
	h.view.Frame()
	writeCorkboardShot(t, "level29-choice", h.view.Image())
	h.click("追加")
	h.settle()
	h.view.Frame()
	first, ok1 := h.view.AccessByRole(ui.RoleGroup, "H1 朝、1行目")
	last, ok2 := h.view.AccessByRole(ui.RoleGroup, "H3 帰港、9行目")
	if !ok1 || !ok2 || first.Bounds.W != last.Bounds.W || first.Bounds.H != last.Bounds.H || !strings.HasSuffix(h.app.active.editor.Text().String(), "海\n### 帰港\n") {
		t.Fatal(ok1, ok2, first.Bounds, last.Bounds)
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
	if _, ok := h.view.AccessByRole(ui.RoleGroup, "H6 終章、10行目"); !ok {
		t.Fatal("H6 heading card missing")
	}
}

func TestSectionSynopsisRestart(t *testing.T) {
	fx := newSessionFixture(t)
	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": "# 朝の港\n潮風。\n"})
	h := startSessionWork(t, portalModes[0], fx)
	h.app.openCorkboard()
	h.view.Frame()
	h.app.showCorkHeadings(fx.first)
	h.view.Frame()
	key := sectionSynopsisKey{level: 1, title: "朝の港"}
	h.app.startSectionSynopsisEdit(fx.first, key, 0, "")
	h.view.Frame()
	h.view.Type("港で再会する。")
	h.app.saveOnClose()
	again := startSessionWork(t, portalModes[0], fx)
	if got := again.app.sectionSynopsisOf(fx.first, key); got != "港で再会する。" {
		t.Fatalf("reopened synopsis %q, draft %q", got, h.app.corkboard.sectionSynDraft)
	}
	again.app.openCorkboard()
	again.view.Frame()
	if _, ok := again.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		again.click("ファイル・見出しパネルを閉じる")
	}
	again.app.showCorkHeadings(fx.first)
	again.view.Frame()
	writeCorkboardShot(t, "sections34-reopened", again.view.Image())
}

func TestCorkSectionSynopsisAndFocusEdit(t *testing.T) {
	fx := newSessionFixture(t)
	initial := "# 朝の港\n潮風が吹いていた。\n船影が近づく。\n## 灯台の下\n白い石段を登る。\n# 夜明け前\n静かな波音。\n"
	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": initial})
	h := startSessionWork(t, portalModes[0], fx)
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.openCorkboard()
	h.view.Frame()
	h.click("セクション")
	h.view.Frame()

	// 1. Inline edit synopsis on the first section card and verify it is stored in .then/section-synopses.json, not in the manuscript.
	card1, ok := h.view.AccessByRole(ui.RoleGroup, "H1 朝の港、1行目")
	if !ok {
		t.Fatal("section card 1 missing")
	}
	h.view.ClickAt(ui.Point{X: card1.Bounds.X + card1.Bounds.W/2, Y: card1.Bounds.Y + 72})
	h.view.Frame()
	if h.app.corkboard.sectionSynEdit == nil {
		t.Fatal("clicking synopsis area did not enter section synopsis edit")
	}
	h.app.corkboard.sectionSynDraft = "主人公が旧友と港で再会する導入シーン。"
	h.view.Frame()
	if editField, ok := h.view.AccessByRole(ui.RoleTextField, "見出し概要"); !ok {
		t.Fatal("section synopsis textarea missing")
	} else {
		cb, eb := card1.Bounds, editField.Bounds
		if eb.X < cb.X || eb.X+eb.W > cb.X+cb.W || eb.Y < cb.Y || eb.Y+eb.H > cb.Y+cb.H {
			t.Fatalf("section synopsis textarea overflowed card bounds: card=%+v edit=%+v", cb, eb)
		}
	}
	writeCorkboardShot(t, "sections31-editing", h.view.Image())
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if h.app.corkboard.sectionSynEdit != nil {
		t.Fatal("Enter did not finish section synopsis edit")
	}
	synJSON, err := os.ReadFile(filepath.Join(fx.work, ".then", "section-synopses.json"))
	if err != nil {
		t.Fatalf("section-synopses.json missing: %v", err)
	}
	if !strings.Contains(string(synJSON), "主人公が旧友と港で再会する導入シーン。") {
		t.Fatalf("synopsis not saved to .then/section-synopses.json: %s", synJSON)
	}
	if gotDoc := h.app.active.editor.Text().String(); gotDoc != initial {
		t.Fatalf("manuscript markdown must stay clean, got %q", gotDoc)
	}

	// 2. Escape cancels section synopsis edit without saving.
	card2, ok := h.view.AccessByRole(ui.RoleGroup, "H2 灯台の下、4行目")
	if !ok {
		t.Fatal("section card 2 missing")
	}
	h.view.ClickAt(ui.Point{X: card2.Bounds.X + card2.Bounds.W/2, Y: card2.Bounds.Y + 72})
	h.view.Frame()
	h.app.corkboard.sectionSynDraft = "保存されない概要"
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	if got := h.app.sectionSynopsisOf(fx.first, sectionSynopsisKey{level: 2, title: "灯台の下", occurrence: 0}); got != "" {
		t.Fatalf("Escape should cancel synopsis edit, got %q", got)
	}
	writeCorkboardShot(t, "sections30-synopses", h.view.Image())

	// 3. Double-click card 2 header to open focused section editor.
	head2, ok := h.view.AccessByRole(ui.RoleButton, "H2 灯台の下、4行目")
	if !ok {
		t.Fatal("section card 2 header missing")
	}
	h.view.Advance(time.Second)
	h.view.ClickAt(ui.Point{X: head2.Bounds.X + head2.Bounds.W/2, Y: head2.Bounds.Y + head2.Bounds.H/2})
	h.view.ClickAt(ui.Point{X: head2.Bounds.X + head2.Bounds.W/2, Y: head2.Bounds.Y + head2.Bounds.H/2})
	h.view.Frame()
	h.view.Frame()
	se := h.app.corkboard.sectionEdit
	if se == nil {
		t.Fatal("double-clicking section card header did not open focused section editor")
	}
	if got := se.editor.Text().String(); got != "白い石段を登る。" {
		t.Fatalf("focused section editor body mismatch: %q", got)
	}

	// 4. Edit synopsis from the top synopsis bar while in focused section editor.
	h.click("セクション概要")
	h.view.Frame()
	se.synDraft = "灯台守から古い鍵を託される。"
	h.view.Frame()
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if got := h.app.sectionSynopsisOf(fx.first, sectionSynopsisKey{level: 2, title: "灯台の下", occurrence: 0}); got != "灯台守から古い鍵を託される。" {
		t.Fatalf("synopsis bar did not save synopsis: %q", got)
	}
	writeCorkboardShot(t, "section30-focus-edit", h.view.Image())

	// 5. Edit prose inside the focused section editor and verify only that section changes in the manuscript.
	se.editor.ReplaceSearchBody("白い石段を一段ずつ登り切った。\n風が頬を打つ。")
	h.app.syncSectionEditToTab(se, true)
	h.view.Frame()
	wantBody := "# 朝の港\n潮風が吹いていた。\n船影が近づく。\n## 灯台の下\n白い石段を一段ずつ登り切った。\n風が頬を打つ。\n# 夜明け前\n静かな波音。\n"
	if got := h.app.active.editor.Text().String(); got != wantBody {
		t.Fatalf("section edit did not sync cleanly to manuscript:\n got: %q\nwant: %q", got, wantBody)
	}

	// 6. Rename the heading title from the focused header bar and verify synopsis follows the new title.
	h.click("見出しタイトル：灯台の下")
	h.view.Frame()
	se.titleDraft = "白い灯台"
	h.view.Frame()
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if se.title != "白い灯台" {
		t.Fatalf("heading title not updated: %q", se.title)
	}
	if got := h.app.sectionSynopsisOf(fx.first, sectionSynopsisKey{level: 2, title: "白い灯台", occurrence: 0}); got != "灯台守から古い鍵を託される。" {
		t.Fatalf("synopsis did not migrate to renamed heading: %q", got)
	}
	if !strings.Contains(h.app.active.editor.Text().String(), "## 白い灯台\n白い石段を一段ずつ登り切った。") {
		t.Fatalf("manuscript heading line not updated: %q", h.app.active.editor.Text().String())
	}

	// 7. Navigate to next section and back to previous section.
	h.click("次 ›")
	h.view.Frame()
	if h.app.corkboard.sectionEdit == nil || h.app.corkboard.sectionEdit.title != "夜明け前" {
		t.Fatalf("next section navigation failed: %+v", h.app.corkboard.sectionEdit)
	}
	if got := h.app.corkboard.sectionEdit.editor.Text().String(); got != "静かな波音。" {
		t.Fatalf("next section body mismatch: %q", got)
	}
	h.click("‹ 前")
	h.view.Frame()
	if h.app.corkboard.sectionEdit == nil || h.app.corkboard.sectionEdit.title != "白い灯台" {
		t.Fatalf("previous section navigation failed: %+v", h.app.corkboard.sectionEdit)
	}

	// 8. Return to the section board and verify updated card state.
	h.click("← ボードへ戻る")
	h.view.Frame()
	h.view.Frame()
	if h.app.corkboard.sectionEdit != nil || !h.app.corkboard.open || h.app.corkboard.headingPath == "" {
		t.Fatalf("returning to section board failed: open=%v heading=%q edit=%v", h.app.corkboard.open, h.app.corkboard.headingPath, h.app.corkboard.sectionEdit)
	}
	if _, ok := h.view.AccessByRole(ui.RoleGroup, "H2 白い灯台、4行目"); !ok {
		t.Fatal("renamed section card missing after returning to board")
	}
	// Toggle between 概要 and 本文 display modes.
	h.click("本文")
	h.view.Frame()
	if !h.app.corkboard.sectionPreviewBody {
		t.Fatal("display toggle did not switch to 本文")
	}
	h.click("概要")
	h.view.Frame()
	if h.app.corkboard.sectionPreviewBody {
		t.Fatal("display toggle did not switch back to 概要")
	}
	writeCorkboardShot(t, "sections30-after-edit", h.view.Image())
}

func TestCorkSectionFixedHeaderScrollAndDenseGrid(t *testing.T) {
	fx := newSessionFixture(t)
	var b strings.Builder
	titles := []string{
		"Thenエディタ", "縦書きが成功している", "やはり構造の整理", "全文再解析の課題", "独自Undoの実装",
		"今後の展望について", "未知領域のアプローチ", "パフォーマンス改善", "擬似AST版の検証", "完全AST化への道",
		"プロトタイプ開発", "縦書きエディタの現状", "現在の課題まとめ", "テーマ機能の実装", "一日中縦書きエディタ",
		"エクスポートを実装", "エディタとしての環境", "細々とした実装", "タイプライタースクロール", "横書き対応",
	}
	for i, title := range titles {
		if i%4 == 1 {
			b.WriteString("## " + title + "\n")
		} else {
			b.WriteString("# " + title + "\n")
		}
		b.WriteString("このセクションでは「" + title + "」に関する試行錯誤と設計の意図を記録している。細かな調整を重ねた。\n")
	}
	writePortalTree(t, fx.work, map[string]string{"Then開発ログ.md": b.String(), "別原稿.md": "# 序章\nメモ"})
	fx.first = filepath.Join(fx.work, "Then開発ログ.md")
	h := startSessionWork(t, portalModes[0], fx)
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.switchToSectionBoardMode()
	h.view.Frame()
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 1, title: "Thenエディタ", occurrence: 0}, 0, "名前の由来と初期コンセプトの記録。")
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 1, title: "独自Undoの実装", occurrence: 0}, 8, "タイプライター位置を保ったまま元に戻せる設計の要点。")
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 2, title: "今後の展望について", occurrence: 0}, 10, "アイデア連携とプラグイン拡張の方向性を整理する節。")
	h.app.bumpScreen()
	h.view.Frame()
	writeCorkboardShot(t, "sections31-dense", h.view.Image())

	// Verify the top toolbar stays fixed while the cards scroll underneath.
	headerBefore, ok := h.view.AccessByRole(ui.RoleButton, "セクション")
	if !ok {
		t.Fatal("section mode button missing")
	}
	cardBefore, ok := h.view.AccessByRole(ui.RoleGroup, "H1 Thenエディタ、1行目")
	if !ok {
		t.Fatal("first card missing")
	}
	h.view.Scroll(ui.Point{X: cardBefore.Bounds.X + 40, Y: cardBefore.Bounds.Y + 40}, 0, 260)
	h.view.Frame()
	headerAfter, ok := h.view.AccessByRole(ui.RoleButton, "セクション")
	if !ok {
		t.Fatal("section mode button missing after scroll")
	}
	cardAfter, ok := h.view.AccessByRole(ui.RoleGroup, "H1 Thenエディタ、1行目")
	if !ok {
		t.Fatal("first card missing after scroll")
	}
	if headerAfter.Bounds.Y != headerBefore.Bounds.Y {
		t.Fatalf("top toolbar moved on scroll: before=%v after=%v", headerBefore.Bounds.Y, headerAfter.Bounds.Y)
	}
	if cardAfter.Bounds.Y >= cardBefore.Bounds.Y {
		t.Fatalf("cards did not scroll under fixed header: before=%v after=%v", cardBefore.Bounds.Y, cardAfter.Bounds.Y)
	}
	writeCorkboardShot(t, "sections31-scrolled", h.view.Image())
}

func TestCorkSectionDelete(t *testing.T) {
	fx := newSessionFixture(t)
	initial := "# 第1章\n導入の文章。\n## シーンA\n港の場面。\n## シーンB\n灯台の場面。\n# 第2章\n次の章の文章。\n"
	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": initial})
	h := startSessionWork(t, portalModes[0], fx)
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.switchToSectionBoardMode()
	h.view.Frame()
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 2, title: "シーンA", occurrence: 0}, 2, "港の概要")
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 2, title: "シーンB", occurrence: 0}, 4, "灯台の概要")
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 1, title: "第2章", occurrence: 0}, 6, "第2章の概要")
	h.app.bumpScreen()
	h.view.Frame()

	// 1. Right-click a leaf section ("シーンB") and delete via context menu + confirm prompt.
	cardB, ok := h.view.AccessByRole(ui.RoleGroup, "H2 シーンB、5行目")
	if !ok {
		t.Fatal("シーンB card missing")
	}
	h.view.RightClickAt(ui.Point{X: cardB.Bounds.X + 40, Y: cardB.Bounds.Y + 40})
	h.view.Frame()
	writeCorkboardShot(t, "sections32-contextmenu", h.view.Image())
	delItem, ok := h.view.AccessByRole(ui.RoleMenuItem, "このセクションを削除…")
	if !ok {
		t.Fatal("delete section menu item missing")
	}
	h.view.ClickAt(ui.Point{X: delItem.Bounds.X + delItem.Bounds.W/2, Y: delItem.Bounds.Y + delItem.Bounds.H/2})
	h.view.Frame()
	if !h.app.prompt.open || h.app.prompt.kind != "confirm" {
		t.Fatalf("expected confirm prompt for leaf section, got %+v", h.app.prompt)
	}
	h.click("削除")
	h.view.Frame()
	wantAfterLeaf := "# 第1章\n導入の文章。\n## シーンA\n港の場面。\n# 第2章\n次の章の文章。\n"
	if got := h.app.active.editor.Text().String(); got != wantAfterLeaf {
		t.Fatalf("after deleting leaf section:\n got: %q\nwant: %q", got, wantAfterLeaf)
	}
	if got := h.app.sectionSynopsisOf(fx.first, sectionSynopsisKey{level: 2, title: "シーンB", occurrence: 0}); got != "" {
		t.Fatalf("deleted section synopsis should be removed, got %q", got)
	}
	if got := h.app.sectionSynopsisOf(fx.first, sectionSynopsisKey{level: 1, title: "第2章", occurrence: 0}); got != "第2章の概要" {
		t.Fatalf("remaining section synopsis lost: %q", got)
	}

	// Undo in write mode restores the deleted section.
	h.app.switchToWriteMode()
	h.view.Frame()
	h.view.Key(ui.Cmd, ui.KeyZ)
	h.view.Frame()
	if got := h.app.active.editor.Text().String(); got != initial {
		t.Fatalf("undo did not restore deleted section: %q", got)
	}

	// 2. Deleting a parent heading with children offers choice: body-only keeps children.
	h.app.switchToSectionBoardMode()
	h.view.Frame()
	card1, ok := h.view.AccessByRole(ui.RoleGroup, "H1 第1章、1行目")
	if !ok {
		t.Fatal("第1章 card missing")
	}
	h.view.RightClickAt(ui.Point{X: card1.Bounds.X + 40, Y: card1.Bounds.Y + 40})
	h.view.Frame()
	delItem, ok = h.view.AccessByRole(ui.RoleMenuItem, "このセクションを削除…")
	if !ok {
		t.Fatal("delete menu item missing on parent card")
	}
	h.view.ClickAt(ui.Point{X: delItem.Bounds.X + delItem.Bounds.W/2, Y: delItem.Bounds.Y + delItem.Bounds.H/2})
	h.view.Frame()
	if !h.app.prompt.open || h.app.prompt.kind != "choice" {
		t.Fatalf("expected choice prompt for parent heading with children, got %+v", h.app.prompt)
	}
	h.click("この見出しの本文だけ削除")
	h.view.Frame()
	wantBodyOnly := "## シーンA\n港の場面。\n## シーンB\n灯台の場面。\n# 第2章\n次の章の文章。\n"
	if got := h.app.active.editor.Text().String(); got != wantBodyOnly {
		t.Fatalf("body-only delete mismatch:\n got: %q\nwant: %q", got, wantBodyOnly)
	}

	// 3. Pure function check for includeChildren=true.
	withChildrenRemoved, ok := deleteSectionInDocument(initial, notation.Heading{Line: 0, Level: 1, Title: "第1章"}, true)
	if !ok || withChildrenRemoved != "# 第2章\n次の章の文章。\n" {
		t.Fatalf("includeChildren delete mismatch: ok=%v got=%q", ok, withChildrenRemoved)
	}
}

func TestCorkThemeRadiiSquareAndRounded(t *testing.T) {
	fx := newSessionFixture(t)
	writePortalTree(t, fx.work, map[string]string{
		"海辺の記録.md": "# 朝の港\n潮風が吹く。\n## 灯台\n白い塔が見える。\n# 夜明け\n静かな海。\n",
		"別原稿.md":   "# 序章\nメモ",
	})
	h := startSessionWork(t, portalModes[0], fx)
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.switchToSectionBoardMode()
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 1, title: "朝の港", occurrence: 0}, 0, "旧友と再会する場面。")

	// Default rounded theme keeps rounded radii.
	card, btn, segO, segI, inp, rib := h.app.corkRadii()
	if card <= 0 || btn <= 0 || segO <= 0 || segI <= 0 || inp <= 0 || rib <= 0 {
		t.Fatalf("default theme should stay rounded: card=%v btn=%v seg=%v/%v inp=%v rib=%v", card, btn, segO, segI, inp, rib)
	}

	// Square themes (Index, Shaping, Paper) render sharp 0-radius cards, segments, buttons, and inputs.
	for _, themeID := range []string{"index-light", "shaping-light", "paper-light"} {
		h.app.theme = themeID
		h.app.bumpAll()
		h.view.Frame()
		card, btn, segO, segI, inp, rib = h.app.corkRadii()
		if card != 0 || btn != 0 || segO != 0 || segI != 0 || inp != 0 || rib != 0 {
			t.Fatalf("square theme %s should use 0 radius: card=%v btn=%v seg=%v/%v inp=%v rib=%v", themeID, card, btn, segO, segI, inp, rib)
		}
		if themeID == "index-light" {
			writeCorkboardShot(t, "sections32-square-index", h.view.Image())
		}
		if themeID == "shaping-light" {
			writeCorkboardShot(t, "sections32-square-shaping", h.view.Image())
		}
	}
}

func TestSectionBodyReplaceEdges(t *testing.T) {
	// Empty middle section -> add lines -> delete back to empty.
	full := "# A\n# B\n末尾"
	next, end := replaceSectionBodyInDocument(full, 1, 1, "一段落目\n二段落目")
	if next != "# A\n一段落目\n二段落目\n# B\n末尾" || end != 3 {
		t.Fatalf("insert into empty section: %q end=%d", next, end)
	}
	restored, end2 := replaceSectionBodyInDocument(next, 1, end, "")
	if restored != full || end2 != 1 {
		t.Fatalf("clear back to empty section: %q end=%d", restored, end2)
	}
	// Preserve trailing newline when replacing last section.
	withNL := "# A\n前\n# B\n旧\n"
	updated, end3 := replaceSectionBodyInDocument(withNL, 3, 4, "新1\n新2")
	if updated != "# A\n前\n# B\n新1\n新2\n" || end3 != 5 {
		t.Fatalf("trailing newline not preserved: %q end=%d", updated, end3)
	}
}

func TestCorkSectionInlineRename(t *testing.T) {
	fx := newSessionFixture(t)
	initial := "# 朝の港\n潮風が吹く。\n## 灯台の下\n白い石段を登る。\n# 夜明け前\n静かな波音。\n"
	writePortalTree(t, fx.work, map[string]string{"海辺の記録.md": initial})
	h := startSessionWork(t, portalModes[0], fx)
	h.app.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.switchToSectionBoardMode()
	h.app.saveSectionSynopsis(fx.first, sectionSynopsisKey{level: 2, title: "灯台の下", occurrence: 0}, 2, "灯台守と出会う場面。")
	h.view.Frame()

	// 1. Open inline rename from card's "セクション名を変更" button on card 2 ("H2 灯台の下、3行目").
	card2, ok := h.view.AccessByRole(ui.RoleGroup, "H2 灯台の下、3行目")
	if !ok {
		t.Fatal("section card 2 missing")
	}
	var renamePt ui.Point
	foundRename := false
	for _, el := range h.view.AccessAll() {
		if el.Role == ui.RoleButton && el.Name == "セクション名を変更" &&
			el.Bounds.X >= card2.Bounds.X && el.Bounds.X+el.Bounds.W <= card2.Bounds.X+card2.Bounds.W+2 &&
			el.Bounds.Y >= card2.Bounds.Y && el.Bounds.Y+el.Bounds.H <= card2.Bounds.Y+card2.Bounds.H+2 {
			renamePt = ui.Point{X: el.Bounds.X + el.Bounds.W/2, Y: el.Bounds.Y + el.Bounds.H/2}
			foundRename = true
			break
		}
	}
	if !foundRename {
		t.Fatal("セクション名を変更 button missing on card 2")
	}
	h.view.ClickAt(renamePt)
	h.view.Frame()
	if h.app.corkboard.sectionTitleEdit == nil {
		t.Fatal("clicking セクション名を変更 did not enter title edit mode")
	}
	h.app.corkboard.sectionTitleDraft = "白い灯台の入口"
	h.view.Frame()
	if editField, ok := h.view.AccessByRole(ui.RoleTextField, "セクション名"); !ok {
		t.Fatal("inline section title input missing")
	} else {
		cb, eb := card2.Bounds, editField.Bounds
		if eb.X < cb.X || eb.X+eb.W > cb.X+cb.W || eb.Y < cb.Y || eb.Y+eb.H > cb.Y+cb.H {
			t.Fatalf("section title input overflowed card bounds: card=%+v edit=%+v", cb, eb)
		}
	}
	writeCorkboardShot(t, "sections33-rename-editing", h.view.Image())

	// Commit with Enter: heading line updates, level (##) preserved, synopsis follows new title.
	h.view.Key(0, ui.KeyEnter)
	h.settle()
	h.view.Frame()
	if h.app.corkboard.sectionTitleEdit != nil {
		t.Fatal("Enter did not commit section title edit")
	}
	wantDoc := "# 朝の港\n潮風が吹く。\n## 白い灯台の入口\n白い石段を登る。\n# 夜明け前\n静かな波音。\n"
	if got := h.app.active.editor.Text().String(); got != wantDoc {
		t.Fatalf("manuscript after inline section rename:\n got: %q\nwant: %q", got, wantDoc)
	}
	if got := h.app.sectionSynopsisOf(fx.first, sectionSynopsisKey{level: 2, title: "白い灯台の入口", occurrence: 0}); got != "灯台守と出会う場面。" {
		t.Fatalf("synopsis did not follow renamed section title: %q", got)
	}
	if _, ok := h.view.AccessByRole(ui.RoleGroup, "H2 白い灯台の入口、3行目"); !ok {
		t.Fatal("renamed section card did not update on board")
	}
	writeCorkboardShot(t, "sections33-renamed", h.view.Image())

	// 2. Right-click context menu "セクション名を変更" + Escape cancels without mutating manuscript.
	card1, ok := h.view.AccessByRole(ui.RoleGroup, "H1 朝の港、1行目")
	if !ok {
		t.Fatal("section card 1 missing")
	}
	h.view.RightClickAt(ui.Point{X: card1.Bounds.X + card1.Bounds.W/2, Y: card1.Bounds.Y + 40})
	h.view.Frame()
	menuItem, ok := h.view.AccessByRole(ui.RoleMenuItem, "セクション名を変更")
	if !ok {
		t.Fatal("context menu item セクション名を変更 missing")
	}
	h.view.ClickAt(ui.Point{X: menuItem.Bounds.X + menuItem.Bounds.W/2, Y: menuItem.Bounds.Y + menuItem.Bounds.H/2})
	h.view.Frame()
	if h.app.corkboard.sectionTitleEdit == nil {
		t.Fatal("context menu セクション名を変更 did not enter title edit")
	}
	h.app.corkboard.sectionTitleDraft = "キャンセルされる名前"
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	if h.app.corkboard.sectionTitleEdit != nil || h.app.active.editor.Text().String() != wantDoc {
		t.Fatalf("Escape should cancel rename without changing document")
	}
}
