//go:build windows

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func makeSamplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := range 80 {
		for x := range 120 {
			c := color.RGBA{R: 56, G: 110, B: 168, A: 255}
			if (x/12+y/12)%2 == 0 {
				c = color.RGBA{R: 224, G: 236, B: 248, A: 255}
			}
			if x > 24 && x < 96 && y > 20 && y < 60 {
				c = color.RGBA{R: 214, G: 140, B: 68, A: 255}
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeExtrasShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := filepath.Join(".tmp", "canvas-extras-20261130")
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

func TestCanvasReferenceCardsAndNoteFileCards(t *testing.T) {
	fx := newSessionFixture(t)
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{"schemaVersion":1,"materialsFolder":"素材"}`,
		"素材/登場人物.md":         "\uFEFF---\r\ntags: [主人公]\r\n---\r\n灯台守のメモです。\r\n港の北に住む。",
		"素材/開いているノート.md":     "---\ntags: [場所]\n---\nタブで開いているノート本文",
		"素材/資料/年表メモ.txt":     "1920年 灯台が建つ\n1925年 霧笛を設置",
		"素材/資料/海図.pdf":       writingTreePDF(),
		"10-本文/01-港.md":      "\uFEFF---\r\nunknown: keep\r\nsynopsis: 霧の朝の出発\r\n---\r\n港の本文です。",
	})
	pngPath := filepath.Join(fx.work, "素材", "資料", "地図.png")
	if err := os.MkdirAll(filepath.Dir(pngPath), 0o755); err != nil {
		t.Fatal(err)
	}
	pngBytes := makeSamplePNG(t)
	if err := os.WriteFile(pngPath, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	boardJSON := `{"then":{"version":1,"name":"資料とノート","updatedAt":100},"nodes":[` +
		`{"id":"r-img","type":"reference","x":20,"y":20,"width":230,"height":195,"scope":"project","sourcePath":"素材/資料/地図.png","name":"地図.png","kind":"image","size":512,"imported":true},` +
		`{"id":"r-pdf","type":"reference","x":265,"y":20,"width":210,"height":195,"scope":"project","sourcePath":"素材/資料/海図.pdf","name":"海図.pdf","kind":"pdf","size":1024,"imported":true},` +
		`{"id":"r-txt","type":"reference","x":490,"y":20,"width":210,"height":195,"scope":"project","sourcePath":"素材/資料/年表メモ.txt","name":"年表メモ.txt","kind":"text","size":48,"imported":true},` +
		`{"id":"r-miss","type":"reference","x":715,"y":20,"width":185,"height":140,"scope":"project","sourcePath":"素材/資料/欠損.png","name":"欠損.png","kind":"image","size":100,"imported":true},` +
		`{"id":"f-note","type":"file","x":20,"y":235,"width":260,"height":170,"file":"素材/登場人物.md","color":"4"},` +
		`{"id":"f-open","type":"file","x":300,"y":235,"width":240,"height":170,"file":"素材/開いているノート.md"},` +
		`{"id":"f-ms","type":"file","x":560,"y":235,"width":220,"height":170,"file":"10-本文/01-港.md"}` +
		`],"edges":[]}`
	writePortalTree(t, fx.work, map[string]string{".then/boards/refs.canvas": boardJSON})

	h := startSessionWork(t, portalModes[0], fx)
	openNotePath := filepath.Join(fx.work, "素材", "開いているノート.md")
	h.app.openPath(openNotePath, nil)
	h.settle()

	h.app.openCanvas()
	h.view.Frame()
	h.click("ファイル・見出しパネルを閉じる")
	h.app.home.view.pan = canvasPoint{24, 24}
	h.view.Frame()

	// Verify all cards render and capture PNG for visual inspection.
	for _, label := range []string{"地図.png", "海図.pdf", "年表メモ.txt", "欠損.png", "登場人物", "開いているノート", "01-港"} {
		if _, ok := h.view.AccessNamed(label); !ok {
			t.Errorf("card %q missing", label)
		}
	}
	writeExtrasShot(t, "canvas-refs-and-notes", h.view.Image())

	// 1. Edit a closed note file card inline and verify BOM/CRLF/frontmatter preservation.
	noteCard, _ := h.view.AccessNamed("登場人物")
	h.view.Advance(time.Second)
	h.view.ClickAt(ui.Point{X: noteCard.Bounds.X + noteCard.Bounds.W/2, Y: noteCard.Bounds.Y + noteCard.Bounds.H/2})
	h.view.ClickAt(ui.Point{X: noteCard.Bounds.X + noteCard.Bounds.W/2, Y: noteCard.Bounds.Y + noteCard.Bounds.H/2})
	h.view.Frame()
	if h.app.home.view.editing != "f-note" {
		t.Fatalf("note card did not enter edit: %q", h.app.home.view.editing)
	}
	if _, ok := h.view.AccessNamed("ノートの本文"); !ok {
		t.Fatal("note body textarea missing")
	}
	h.app.home.view.draft = "灯台守のメモを書き換えました。\n二行目。"
	h.app.finishCanvasEdit(*h.app.home.board)
	h.view.Frame()
	gotNote, err := os.ReadFile(filepath.Join(fx.work, "素材", "登場人物.md"))
	if err != nil {
		t.Fatal(err)
	}
	wantNote := "\uFEFF---\r\ntags: [主人公]\r\n---\r\n灯台守のメモを書き換えました。\r\n二行目。"
	if string(gotNote) != wantNote {
		t.Fatalf("saved note bytes mismatch:\ngot:  %q\nwant: %q", string(gotNote), wantNote)
	}

	// 2. Edit a manuscript file card's synopsis inline and verify BOM/CRLF/body/unknown frontmatter stay intact.
	msCard, _ := h.view.AccessNamed("01-港")
	h.view.Advance(time.Second)
	h.view.ClickAt(ui.Point{X: msCard.Bounds.X + msCard.Bounds.W/2, Y: msCard.Bounds.Y + msCard.Bounds.H/2})
	h.view.ClickAt(ui.Point{X: msCard.Bounds.X + msCard.Bounds.W/2, Y: msCard.Bounds.Y + msCard.Bounds.H/2})
	h.view.Frame()
	if h.app.home.view.editing != "f-ms" {
		t.Fatalf("manuscript card did not enter synopsis edit: %q", h.app.home.view.editing)
	}
	if _, ok := h.view.AccessNamed("概要"); !ok {
		t.Fatal("manuscript synopsis textarea missing")
	}
	h.app.home.view.draft = "新しい港の概要"
	h.app.finishCanvasEdit(*h.app.home.board)
	h.view.Frame()
	gotMS, err := os.ReadFile(filepath.Join(fx.work, "10-本文", "01-港.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(gotMS), "\uFEFF---\r\n") || !strings.Contains(string(gotMS), "unknown: keep") ||
		!strings.Contains(string(gotMS), "新しい港の概要") || !strings.HasSuffix(string(gotMS), "\r\n港の本文です。") {
		t.Fatalf("saved manuscript unexpected: %q", string(gotMS))
	}

	// 3. Drop image reference + note file from tree onto canvas (away from existing cards).
	beforeCount := len(h.app.home.board.Cards)
	h.app.dropBoardTreeFiles(*h.app.home.board, treeDrag{
		path:  pngPath,
		paths: []string{pngPath, filepath.Join(fx.work, "素材", "登場人物.md")},
	}, 900, 500)
	h.view.Frame()
	if len(h.app.home.board.Cards) != beforeCount+2 {
		t.Fatalf("drop did not add 2 cards: %d -> %d", beforeCount, len(h.app.home.board.Cards))
	}
	addedRef := h.app.home.board.Cards[beforeCount]
	addedNote := h.app.home.board.Cards[beforeCount+1]
	if addedRef.Type != "reference" || addedRef.SourcePath != "素材/資料/地図.png" || addedRef.Width != 380 || addedRef.Height != 260 {
		t.Fatalf("dropped ref card: %+v", addedRef)
	}
	if addedNote.Type != "file" || addedNote.File != "素材/登場人物.md" || addedNote.Width != 300 || addedNote.Height != 240 {
		t.Fatalf("dropped note card: %+v", addedNote)
	}

	// 4. Double-clicking a note card that is already open in a tab jumps to that tab.
	openCard, _ := h.view.AccessNamed("開いているノート")
	h.view.Advance(time.Second)
	h.view.ClickAt(ui.Point{X: openCard.Bounds.X + openCard.Bounds.W/2, Y: openCard.Bounds.Y + openCard.Bounds.H/2})
	h.view.ClickAt(ui.Point{X: openCard.Bounds.X + openCard.Bounds.W/2, Y: openCard.Bounds.Y + openCard.Bounds.H/2})
	h.settle()
	if h.app.home.canvas {
		t.Fatal("double-clicking open-in-tab note did not leave canvas")
	}
	if h.app.active == nil || !samePath(h.app.active.file.Path, openNotePath) {
		t.Fatalf("active tab after open-in-tab double click: %v", h.app.active)
	}

	// 5. Detached window "資料を追加" popover lists references, notes, manuscripts, and posts.
	h.app.openCanvas()
	h.view.Frame()
	detached := &application{project: h.app.project, settings: h.app.settings}
	detached.home.board, detached.home.boardOwner = h.app.home.board, h.app
	detached.updateIdeas(true)
	view := ui.NewTester(detached.detachedBoardView, 960, 680)
	view.Frame()
	addBtn, ok := view.AccessNamed("資料を追加")
	if !ok {
		t.Fatal("detached window missing 資料を追加 button")
	}
	view.ClickAt(ui.Point{X: addBtn.Bounds.X + addBtn.Bounds.W/2, Y: addBtn.Bounds.Y + addBtn.Bounds.H/2})
	view.Frame()
	if _, ok := view.AccessNamed("資料を検索"); !ok {
		t.Fatal("detached insert popover search input missing")
	}
	writeExtrasShot(t, "canvas-detached-insert", view.Image())
	// Insert a reference from the popover.
	refBtn, ok := view.AccessNamed("年表メモ.txt")
	if !ok {
		t.Fatal("年表メモ.txt missing in insert popover")
	}
	prevLen := len(detached.home.board.Cards)
	view.ClickAt(ui.Point{X: refBtn.Bounds.X + refBtn.Bounds.W/2, Y: refBtn.Bounds.Y + refBtn.Bounds.H/2})
	view.Frame()
	if len(detached.home.board.Cards) != prevLen+1 {
		t.Fatalf("popover did not insert reference: %d -> %d", prevLen, len(detached.home.board.Cards))
	}
}

func TestCanvasBoardTransferModal(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	fx := newSessionFixture(t)
	workB := filepath.Join(fx.library, "別の作品")
	writePortalTree(t, fx.library, map[string]string{
		".then/library.json":      `{"schemaVersion":1,"id":"lib-test","name":"作品集","projectOrder":["海辺の記録","別の作品"]}`,
		"別の作品/.then/project.json": `{"schemaVersion":1}`,
	})
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{"schemaVersion":1,"materialsFolder":"素材"}`,
		"素材/設定ノート.md":        "---\ntags: [設定]\n---\n灯台の仕組みメモ",
		"素材/資料/メモ資料.txt":     "資料テキスト",
		"10-本文/01-港.md":      "---\nsynopsis: 朝の港\n---\n本文",
	})
	boardJSON := `{"then":{"version":1,"name":"送るボード","updatedAt":100},"nodes":[` +
		`{"id":"f1","type":"file","x":30,"y":30,"width":260,"height":160,"file":"素材/設定ノート.md"},` +
		`{"id":"f2","type":"file","x":320,"y":30,"width":260,"height":160,"file":"10-本文/01-港.md"},` +
		`{"id":"r1","type":"reference","x":30,"y":220,"width":300,"height":200,"scope":"project","sourcePath":"素材/資料/メモ資料.txt","name":"メモ資料.txt","kind":"text","size":18,"imported":true},` +
		`{"id":"r2","type":"reference","x":360,"y":220,"width":300,"height":200,"scope":"project","sourcePath":"素材/資料/消えた.png","name":"消えた.png","kind":"image","size":10,"imported":true}` +
		`],"edges":[{"id":"e1","fromNode":"f1","toNode":"r1"},{"id":"e2","fromNode":"r1","toNode":"r2"}]}`
	writePortalTree(t, fx.work, map[string]string{".then/boards/send-me.canvas": boardJSON})

	h := startSessionWork(t, portalModes[0], fx)
	h.app.openCanvas()
	h.view.Frame()
	h.click("ファイル・見出しパネルを閉じる")

	// Open board menu and click the transfer button.
	h.click("ボードを切り替え")
	h.click("「送るボード」を移動・コピー")
	if h.app.home.view.modal != "transfer" {
		t.Fatalf("transfer modal did not open: %q", h.app.home.view.modal)
	}
	if h.app.home.view.transferRefCount != 2 {
		t.Fatalf("transfer ref count: %d, want 2", h.app.home.view.transferRefCount)
	}
	writeExtrasShot(t, "canvas-transfer-modal", h.view.Image())

	// Copy to 別の作品 with references copied.
	h.app.home.view.transferDest = workB
	h.app.home.view.transferMode = "copy"
	h.app.home.view.transferRefs = "copy"
	h.view.Frame()
	h.click("実行")

	if !strings.Contains(h.app.home.view.status, "「送るボード」を作品「別の作品」へコピーしました") {
		t.Fatalf("copy status: %q", h.app.home.view.status)
	}
	workBBoards := document.CanvasBoards(workB)
	if len(workBBoards) != 1 {
		t.Fatalf("workB boards: %+v", workBBoards)
	}
	// f1->text, f2->text, r1->copied ref, r2 dropped along with e2.
	if len(workBBoards[0].Cards) != 3 || len(workBBoards[0].Edges) != 1 {
		t.Fatalf("workB board content: cards=%+v edges=%+v", workBBoards[0].Cards, workBBoards[0].Edges)
	}
	if workBBoards[0].Cards[0].Type != "text" || workBBoards[0].Cards[0].Text != "灯台の仕組みメモ" {
		t.Fatalf("converted note card: %+v", workBBoards[0].Cards[0])
	}
	if workBBoards[0].Cards[1].Type != "text" || workBBoards[0].Cards[1].Text != "朝の港" {
		t.Fatalf("converted manuscript card: %+v", workBBoards[0].Cards[1])
	}
	if _, err := os.Stat(filepath.Join(workB, "素材", "資料", "メモ資料.txt")); err != nil {
		t.Fatalf("copied reference missing in workB: %v", err)
	}
	// Original board remains in fx.work after copy.
	if len(document.CanvasBoards(fx.work)) != 1 {
		t.Fatal("original board disappeared after copy")
	}

	// Move to library root dropping references.
	h.click("ボードを切り替え")
	h.click("「送るボード」を移動・コピー")
	h.app.home.view.transferDest = fx.library
	h.app.home.view.transferMode = "move"
	h.app.home.view.transferRefs = "drop"
	h.view.Frame()
	h.click("実行")

	if !strings.Contains(h.app.home.view.status, "へ移動しました（元のボードはゴミ箱にあります）") {
		t.Fatalf("move status: %q", h.app.home.view.status)
	}
	libBoards := document.CanvasBoards(fx.library)
	if len(libBoards) != 1 || len(libBoards[0].Cards) != 2 || len(libBoards[0].Edges) != 0 {
		t.Fatalf("library board after move+drop: %+v", libBoards)
	}
	if len(document.CanvasBoards(fx.work)) != 0 || len(document.TrashedCanvasBoards(fx.work)) != 1 {
		t.Fatalf("source board not trashed: active=%d trash=%d", len(document.CanvasBoards(fx.work)), len(document.TrashedCanvasBoards(fx.work)))
	}
}
