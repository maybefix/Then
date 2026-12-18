package main

import (
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// canvasPort is the canvas viewport's rectangle in the window.
func canvasPort(t *testing.T, h *portalHarness) ui.Rect {
	t.Helper()
	var port ui.AccessInfo
	for _, node := range h.view.AccessAll() {
		if node.Name == "キャンバス" && node.Bounds.W*node.Bounds.H > port.Bounds.W*port.Bounds.H {
			port = node
		}
	}
	if port.Bounds.W == 0 {
		t.Fatal("canvas viewport missing")
	}
	return port.Bounds
}

// canvasAt is where the board point p shows in the window.
func canvasAt(t *testing.T, h *portalHarness, p canvasPoint) (float32, float32) {
	t.Helper()
	port, v := canvasPort(t, h), h.app.home.view
	return port.X + v.pan.x + p.x*v.zoom, port.Y + v.pan.y + p.y*v.zoom
}

func dragCanvas(h *portalHarness, sx, sy, x, y float32) {
	h.view.Press(ui.Point{X: sx, Y: sy}, 0)
	for n := 1; n <= 8; n++ {
		ratio := float32(n) / 8
		h.view.MoveTo(ui.Point{X: sx + (x-sx)*ratio, Y: sy + (y-sy)*ratio})
		h.view.Frame()
	}
	h.view.Release(ui.Point{X: x, Y: y})
	h.view.Frame()
	h.view.Frame()
}

func openCanvasFixture(t *testing.T, board string) (*portalHarness, sessionFixture) {
	t.Helper()
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	writePortalTree(t, fx.work, map[string]string{".then/boards/outline.canvas": board})
	h.app.openCanvas()
	h.view.Frame()
	h.click("ファイル・見出しパネルを閉じる")
	if h.app.home.board == nil {
		t.Fatal("the canvas did not open the board")
	}
	return h, fx
}

const canvasSample = `{"then":{"name":"場面の構想"},"nodes":[{"id":"left","type":"text","x":24,"y":42,"width":220,"height":130,"text":"港の場面を加える","future":42},{"id":"right","type":"text","x":385,"y":42,"width":220,"height":130,"text":"岬の場面を先にする"},{"id":"lamp","type":"text","x":200,"y":260,"width":220,"height":130,"text":"灯台の灯りを\n最後に描く"},{"id":"grp","type":"group","x":640,"y":20,"width":300,"height":260,"label":"第二章"}],"edges":[{"id":"e1","fromNode":"left","toNode":"right","fromSide":"right","toSide":"left","label":"順序"}]}`

func TestCanvasMatchesFixedLayout(t *testing.T) {
	h, _ := openCanvasFixture(t, canvasSample)
	a := h.app
	port := canvasPort(t, h)
	if a.home.view.pan != (canvasPoint{180, 120}) || a.home.view.zoom != 1 {
		t.Fatalf("initial view: %+v", a.home.view)
	}
	for _, label := range []string{"ボードを切り替え", "ボード名を変更", "ボードを作成", "ファイル・見出しを開く", "投稿を追加", "全体を表示", "操作ヘルプ", "作成ツール", "元に戻す", "やり直す", "100%に戻す"} {
		if _, ok := h.view.AccessNamed(label); !ok {
			t.Errorf("%s missing", label)
		}
	}
	tools, _ := h.view.AccessNamed("作成ツール")
	if tools.Bounds.W != 248 || tools.Bounds.H != 50 || math.Abs(float64(tools.Bounds.X+124-(port.X+port.W/2))) > 1 {
		t.Errorf("creation tools at %+v in %+v", tools.Bounds, port)
	}
	card, ok := h.view.AccessNamed("港の場面を加える")
	if !ok {
		t.Fatal("text card missing")
	}
	if x, y := canvasAt(t, h, canvasPoint{24, 42}); card.Bounds.X != x || card.Bounds.Y != y || card.Bounds.W != 220 {
		t.Errorf("card at %+v, want %v,%v", card.Bounds, x, y)
	}
	if _, ok := h.view.AccessNamed("カードのその他の操作"); ok {
		t.Error("cards still have the old header bar")
	}
	writeTaskShot(t, "canvas-idle", h.view.Image())

	// The wheel zooms around the pointer.
	before := a.home.view.world(60, 420)
	h.view.Wheel(ui.Point{X: port.X + 60, Y: port.Y + 420}, 0, -120, false, 0)
	h.view.Frame()
	if a.home.view.zoom <= 1 {
		t.Fatalf("wheel did not zoom in: %v", a.home.view.zoom)
	}
	// The pan is drawn on whole pixels, so the point may move by under one.
	if after := a.home.view.world(60, 420); math.Abs(float64(after.x-before.x)) > 1 || math.Abs(float64(after.y-before.y)) > 1 {
		t.Fatalf("zoom moved the point under the pointer: %v → %v", before, after)
	}
	h.click("100%に戻す")
	if a.home.view.zoom != 1 {
		t.Fatalf("100%%: %v", a.home.view.zoom)
	}
	// Dragging the background pans.
	pan := a.home.view.pan
	dragCanvas(h, port.X+40, port.Y+430, port.X+100, port.Y+460)
	if got := a.home.view.pan; math.Abs(float64(got.x-pan.x-60)) > .01 || math.Abs(float64(got.y-pan.y-30)) > .01 {
		t.Fatalf("pan: %v → %v", pan, got)
	}
	h.click("全体を表示")
	if a.home.view.zoom >= 1 || a.home.view.zoom < canvasMinZoom {
		t.Fatalf("fit: %v", a.home.view.zoom)
	}
	h.click("100%に戻す")
	a.home.view.pan = canvasPoint{180, 120}
	a.home.view.syncCamera()
	h.view.Frame()

	// A press on a card selects it; the floating bar shows over it.
	x, y := canvasAt(t, h, canvasPoint{24 + 110, 42 + 65})
	h.view.ClickAt(ui.Point{X: x, Y: y})
	h.view.Frame()
	if !maps.Equal(a.home.boardSelection, map[string]bool{"left": true}) {
		t.Fatalf("card click: %v", a.home.boardSelection)
	}
	writeTaskShot(t, "canvas-selected", h.view.Image())
	// Dragging the card moves it once, as one step of history.
	h.view.Advance(time.Second)
	dragCanvas(h, x, y, x+50, y+40)
	if moved := a.home.board.Cards[0]; moved.X != 74 || moved.Y != 82 || len(a.home.boardUndo) != 1 {
		t.Fatalf("card drag: %+v, history %d", moved, len(a.home.boardUndo))
	}
	saved, err := document.ReadCanvasBoard(a.home.board.Root, a.home.board.Path)
	if err != nil || saved.Cards[0].X != 74 {
		t.Fatalf("drag not saved: %+v %v", saved.Cards, err)
	}
	h.click("元に戻す")
	if a.home.board.Cards[0].X != 24 {
		t.Fatalf("undo drag: %+v", a.home.board.Cards[0])
	}
	// The south-east corner resizes.
	cx, cy := canvasAt(t, h, canvasPoint{24 + 220 + 4 - 5, 42 + 130 + 4 - 5})
	dragCanvas(h, cx, cy, cx+40, cy-100)
	if card := a.home.board.Cards[0]; card.Width != 260 || card.Height != 90 || card.X != 24 {
		t.Fatalf("resize: %+v", card)
	}
	// A click on the background clears the selection.
	h.view.ClickAt(ui.Point{X: port.X + 40, Y: port.Y + 430})
	h.view.Frame()
	if len(a.home.boardSelection) != 0 {
		t.Fatalf("background click kept %v", a.home.boardSelection)
	}
	// A click on an edge selects it, with its own floating bar.
	curve, _ := canvasEdgeCurveOf(*a.home.board, a.home.board.Edges[0])
	ex, ey := canvasAt(t, h, curve.at(.5))
	h.view.ClickAt(ui.Point{X: ex, Y: ey})
	h.view.Frame()
	if a.home.boardEdge != "e1" {
		t.Fatalf("edge click at %v,%v: %q", ex, ey, a.home.boardEdge)
	}
	writeTaskShot(t, "canvas-edge-selected", h.view.Image())
	h.click("双方向の矢印")
	if edge := a.home.board.Edges[0]; edge.Connector != "bidirectional" {
		t.Fatalf("connector: %+v", edge)
	}
}

func TestCanvasCreateEditAndConnect(t *testing.T) {
	h, _ := openCanvasFixture(t, canvasSample)
	a := h.app
	port := canvasPort(t, h)
	// A double click on the background makes a text card and edits it.
	h.view.ClickAt(ui.Point{X: port.X + 120, Y: port.Y + 440})
	h.view.ClickAt(ui.Point{X: port.X + 120, Y: port.Y + 440})
	h.view.Frame()
	board := *a.home.board
	created := board.Cards[len(board.Cards)-1]
	if len(board.Cards) != 5 || created.Type != "text" || created.Width != 260 || created.Height != 150 || a.home.view.editing != created.ID {
		t.Fatalf("double click: %+v editing %q", created, a.home.view.editing)
	}
	h.view.Type("新しい場面")
	h.view.Frame()
	h.view.ClickAt(ui.Point{X: port.X + 700, Y: port.Y + 440})
	h.view.Frame()
	if text := a.home.board.Cards[4].Text; text != "新しい場面" || a.home.view.editing != "" {
		t.Fatalf("card text: %q editing %q", text, a.home.view.editing)
	}
	// The group tool makes a group where the background is clicked.
	h.click("グループ")
	h.view.ClickAt(ui.Point{X: port.X + 700, Y: port.Y + 440})
	h.view.Frame()
	group := a.home.board.Cards[len(a.home.board.Cards)-1]
	if group.Type != "group" || group.Label != "グループ" || group.Width != 640 || a.home.view.tool != "" {
		t.Fatalf("group tool: %+v tool %q", group, a.home.view.tool)
	}
	h.click("元に戻す")
	// The edge tool joins two cards, from the first clicked.
	h.click("接続線")
	lx, ly := canvasAt(t, h, canvasPoint{300, 270})
	rx, ry := canvasAt(t, h, canvasPoint{385 + 110, 42 + 65})
	h.view.ClickAt(ui.Point{X: lx, Y: ly})
	h.view.Frame()
	h.view.Advance(time.Second)
	h.view.ClickAt(ui.Point{X: rx, Y: ry})
	h.view.Frame()
	edges := a.home.board.Edges
	if len(edges) != 2 || edges[1].FromNode != "lamp" || edges[1].ToNode != "right" || edges[1].FromSide != "" || a.home.view.tool != "" {
		t.Fatalf("edge tool: %+v", edges)
	}
	// Shift adds to the selection; the floating bar turns both into posts.
	h.view.Advance(time.Second)
	h.view.ClickAt(ui.Point{X: lx, Y: ly})
	h.view.Frame()
	h.view.Advance(time.Second)
	h.view.Press(ui.Point{X: rx, Y: ry}, ui.Shift)
	h.view.Release(ui.Point{X: rx, Y: ry})
	h.view.Frame()
	if !maps.Equal(a.home.boardSelection, map[string]bool{"lamp": true, "right": true}) {
		t.Fatalf("shift click: %v", a.home.boardSelection)
	}
	h.click("送る")
	h.click("投稿にする")
	if len(a.ideas.posts) != 2 || a.home.board.Cards[1].Type != "post" || a.home.board.Cards[2].Type != "post" {
		t.Fatalf("posts: %+v", a.home.board.Cards)
	}
	writeTaskShot(t, "canvas-posts", h.view.Image())
	h.click("元に戻す")
	if len(a.ideas.posts) != 0 || a.home.board.Cards[1].Type != "text" {
		t.Fatalf("undo posts: %+v", a.home.board.Cards)
	}
	// The marquee adds what it touches to what was selected.
	a.finishCanvasMarquee(*a.home.board, 0, 0, 300, 100, map[string]bool{"lamp": true})
	if !maps.Equal(a.home.boardSelection, map[string]bool{"left": true, "lamp": true}) {
		t.Fatalf("marquee: %v", a.home.boardSelection)
	}
	if hits := boardMarqueeHits(a.home.board.Cards, 0, 0, 1000, 60); !slices.Equal(hits, []string{"left", "right", "grp"}) {
		t.Fatalf("marquee hits: %v", hits)
	}
	h.view.Frame()
	h.click("選択を複製")
	if len(a.home.board.Cards) != 7 || len(a.home.boardSelection) != 2 {
		t.Fatalf("duplicate: %+v", a.home.board.Cards)
	}
	h.view.Key(0, ui.KeyDelete)
	h.view.Frame()
	if len(a.home.board.Cards) != 5 {
		t.Fatalf("delete: %+v", a.home.board.Cards)
	}
	// Renaming the board keeps its cards.
	h.click("ボード名を変更")
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Type("港の構想")
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if a.home.board.Name != "港の構想" || len(a.home.board.Cards) != 5 {
		t.Fatalf("rename: %+v", a.home.board)
	}
}

func TestCanvasHeadingCardAndDetachedView(t *testing.T) {
	h, fx := openCanvasFixture(t, canvasSample)
	a := h.app
	a.openPanel(&a.panels.outline)
	h.view.Frame()
	row, ok := h.view.AccessByRole(ui.RoleTreeItem, "H1 港、1行目")
	if !ok {
		t.Fatal("could not find the 港 heading")
	}
	port := canvasPort(t, h)
	dragCanvas(h, row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2, port.X+port.W-160, port.Y+port.H-120)
	h.click("ファイル・見出しパネルを閉じる")
	board := *a.home.board
	heading := board.Cards[len(board.Cards)-1]
	if len(board.Cards) != 5 || heading.Subpath != "#港" || heading.Heading.Line != 1 {
		t.Fatalf("heading card: %+v", board.Cards)
	}
	if _, body := a.boardFileBody(board, heading); body != "Harbor の夕方。" {
		t.Fatalf("heading card body: %q", body)
	}
	writeTaskShot(t, "canvas-heading-card", h.view.Image())
	detached := &application{project: a.project, palette: a.palette}
	detached.home.board, detached.home.boardOwner, detached.home.boardOutline = &board, a, true
	detached.home.boardOutlineFile = fx.third
	view := ui.NewTester(detached.detachedBoardView, 960, 640)
	view.Frame()
	view.Frame()
	if _, ok := view.AccessNamed("メイン画面に戻す"); !ok {
		t.Fatal("detached canvas lacks the way back")
	}
	writeTaskShot(t, "canvas-detached-view", view.Image())
}

func TestCanvasCardStyle(t *testing.T) {
	h, _ := openCanvasFixture(t, canvasSample)
	a := h.app
	x, y := canvasAt(t, h, canvasPoint{385 + 110, 42 + 65})
	h.view.ClickAt(ui.Point{X: x, Y: y})
	h.view.Frame()
	h.click("表示設定")
	if _, ok := h.view.AccessByRole(ui.RoleHeading, "表示設定"); !ok {
		t.Fatal("display settings did not open")
	}
	h.find("1枚のカードに適用")
	h.click("カード色: 青")
	h.click("縦書き")
	h.click("本文")
	h.clickRole(ui.RoleTextField, "選択カードのタイトル")
	h.view.Type("岬")
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	card := a.home.board.Cards[1]
	if card.Color != "5" || card.WritingMode != "vertical-rl" || card.FontSource != "editor" || card.Title != "岬" {
		t.Fatalf("style: %+v", card)
	}
	saved, err := document.ReadCanvasBoard(a.home.board.Root, a.home.board.Path)
	if err != nil || saved.Cards[1] != card {
		t.Fatalf("style not saved: %+v %v", saved.Cards, err)
	}
	writeTaskShot(t, "canvas-style", h.view.Image())
	// A group's selection styles the text cards inside it.
	if got := canvasStyleTargets(*a.home.board, map[string]bool{"grp": true}); len(got) != 0 {
		t.Fatalf("empty group styled %v", got)
	}
	h.click("カード色: 標準")
	h.click("横書き")
	if card := a.home.board.Cards[1]; card.Color != "" || card.WritingMode != "horizontal-tb" {
		t.Fatalf("reset: %+v", card)
	}
	h.click("元に戻す")
	h.click("元に戻す")
	// New cards take the canvas settings' defaults.
	a.settings.canvasVertical, a.settings.canvasEditorFont = true, true
	port := canvasPort(t, h)
	h.view.Advance(time.Second)
	h.view.ClickAt(ui.Point{X: port.X + 120, Y: port.Y + 440})
	h.view.ClickAt(ui.Point{X: port.X + 120, Y: port.Y + 440})
	h.view.Frame()
	h.view.Type("灯台の灯り、ABC 123。")
	h.view.Frame()
	h.view.ClickAt(ui.Point{X: port.X + 700, Y: port.Y + 440})
	h.view.Frame()
	created := a.home.board.Cards[len(a.home.board.Cards)-1]
	if created.WritingMode != "vertical-rl" || created.FontSource != "editor" || created.Text != "灯台の灯り、ABC 123。" {
		t.Fatalf("defaults: %+v", created)
	}
	writeTaskShot(t, "canvas-vertical-cards", h.view.Image())
}

func TestCanvasBoardMenuAndTrash(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	h, fx := openCanvasFixture(t, canvasSample)
	a := h.app
	h.click("ボードを作成")
	h.find("ボードを作成")
	if a.home.view.modalDraft != a.scopeName()+" ボード" {
		t.Fatalf("create draft: %q", a.home.view.modalDraft)
	}
	h.click("作成")
	if a.home.board == nil || a.home.board.Name != a.scopeName()+" ボード" || len(a.home.boards) != 2 {
		t.Fatalf("create: %+v %d", a.home.board, len(a.home.boards))
	}
	h.click("ボードを切り替え")
	writeTaskShot(t, "canvas-board-menu", h.view.Image())
	first := a.home.boards[0].Name
	h.click(fmt.Sprintf("「%s」を下へ移動", first))
	if a.home.boards[1].Name != first {
		t.Fatalf("move down: %v", a.home.boards)
	}
	h.click(fmt.Sprintf("「%s」をゴミ箱へ移動", a.home.board.Name))
	h.find("ゴミ箱へ移動")
	writeTaskShot(t, "canvas-board-delete", h.view.Image())
	h.click("ゴミ箱へ移動")
	if len(a.home.boards) != 1 || a.home.board == nil || a.home.board.Name != "場面の構想" {
		t.Fatalf("trash: %+v %v", a.home.board, a.home.boards)
	}
	h.click("キャンバスボードのゴミ箱を開く")
	h.find("ゴミ箱")
	writeTaskShot(t, "canvas-board-trash", h.view.Image())
	h.click("復元")
	if len(a.home.boards) != 2 || len(a.home.trashedBoards) != 0 {
		t.Fatalf("restore: %v %v", a.home.boards, a.home.trashedBoards)
	}
	h.click("閉じる")
	// Rename through the modal.
	h.click("ボード名を変更")
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Type("港の構想")
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if a.home.board.Name != "港の構想" {
		t.Fatalf("rename: %+v", a.home.board)
	}
	// Trash the restored board and delete it for good.
	for _, board := range a.home.boards {
		if board.Name != "港の構想" {
			a.trashBoard(board)
		}
	}
	h.view.Frame()
	h.click("キャンバスボードのゴミ箱を開く")
	h.click("完全に削除")
	h.click("完全に削除")
	if len(document.TrashedCanvasBoards(fx.work)) != 0 || a.home.view.status != "ボードを完全に削除しました" {
		t.Fatalf("purge: %v %q", document.TrashedCanvasBoards(fx.work), a.home.view.status)
	}
}

// At 100% the cards sit on whole device pixels without a transform, so their
// text is as sharp as the body's (a pan between pixels blurred it).
func TestCanvasCardsOnDevicePixels(t *testing.T) {
	h, _ := openCanvasFixture(t, canvasSample)
	h.view.SetScale(1.25)
	h.app.home.view.pan = canvasPoint{180.37, 120.61}
	h.app.home.view.syncCamera()
	h.view.Frame()
	h.view.Frame()
	card, ok := h.view.AccessNamed("港の場面を加える")
	if !ok {
		t.Fatal("card missing")
	}
	for _, v := range []float32{card.Bounds.X, card.Bounds.Y} {
		if px := v * 1.25; math.Abs(float64(px-float32(math.Round(float64(px))))) > .01 {
			t.Fatalf("card at %v is between device pixels", card.Bounds)
		}
	}
	h.app.home.view.zoomTo(1.003, canvasPoint{100, 100})
	if h.app.home.view.zoom != 1 {
		t.Fatalf("zoom near 100%% stays off it: %v", h.app.home.view.zoom)
	}
}

func TestCanvasCardsPaintAtReducedZoom(t *testing.T) {
	h, _ := openCanvasFixture(t, canvasSample)
	v := &h.app.home.view
	h.view.SetScale(1.25)
	v.zoomTo(.46, canvasPoint{})
	h.view.Frame()
	h.view.Frame()
	img := h.view.Image()
	writeTaskShot(t, "canvas-reduced", img)
	x, y := canvasAt(t, h, canvasPoint{54, 56})
	got := img.At(int(x*1.25), int(y*1.25))
	want := h.app.canvasColors().nodeBg
	r, g, b, _ := got.RGBA()
	if uint8(r>>8) != want.R || uint8(g>>8) != want.G || uint8(b>>8) != want.B {
		t.Fatalf("card background at (%v, %v) is %v, want %v", x, y, got, want)
	}
}

func TestCanvasManuscriptFromCards(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	h, fx := openCanvasFixture(t, canvasSample)
	a := h.app
	a.selectBoardCard("left", false)
	a.selectBoardCard("right", true)
	h.view.Frame()
	h.click("送る")
	h.click("この順で原稿を作る")
	h.find("作る先")
	if got := a.home.view.manuscript.order; !slices.Equal(got, []string{"left", "right"}) {
		t.Fatalf("order: %v", got)
	}
	writeTaskShot(t, "canvas-manuscript-dialog", h.view.Image())
	h.click("カード1を下へ")
	if got := a.home.view.manuscript.order; !slices.Equal(got, []string{"right", "left"}) {
		t.Fatalf("move: %v", got)
	}
	h.click("カードごとに原稿を作る")
	cards := a.home.board.Cards
	if cards[0].Type != "file" || cards[0].File != "港の場面を加える.txt" || cards[1].File != "岬の場面を先にする.txt" {
		t.Fatalf("cards: %+v", cards[:2])
	}
	path := filepath.Join(fx.work, "港の場面を加える.txt")
	if data, err := os.ReadFile(path); err != nil || string(data) != "---\nsynopsis: 港の場面を加える\n---\n# 港の場面を加える\n" {
		t.Fatalf("manuscript: %q %v", data, err)
	}
	if a.home.view.status != "原稿を 2 本作りました" {
		t.Fatalf("status: %q", a.home.view.status)
	}
	writeTaskShot(t, "canvas-manuscript-cards", h.view.Image())
	// Undoing the conversion trashes the manuscripts nobody wrote to.
	h.click("元に戻す")
	if a.home.board.Cards[0].Type != "text" || a.home.view.status != "カードを元に戻し、原稿 2 本をゴミ箱へ移しました" {
		t.Fatalf("undo: %+v %q", a.home.board.Cards[0], a.home.view.status)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("unchanged manuscript left after undo")
	}
	// One manuscript of the cards, opened.
	a.selectBoardCard("left", false)
	a.selectBoardCard("lamp", true)
	h.view.Frame()
	h.click("送る")
	h.click("この順で原稿を作る")
	h.click("1本の原稿につなげる")
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Type("まとめ")
	h.click("原稿を作る")
	joined := filepath.Join(fx.work, "まとめ.txt")
	data, err := os.ReadFile(joined)
	if err != nil || !strings.Contains(string(data), "  - 場面の構想#left\n  - 場面の構想#lamp\n") || !strings.Contains(string(data), "# まとめ\n\n港の場面を加える\n\n灯台の灯りを\n最後に描く\n") {
		t.Fatalf("joined: %q %v", data, err)
	}
	h.settle()
	if a.home.canvas || a.active == nil || !samePath(a.active.file.Path, joined) {
		t.Fatalf("joined manuscript not opened: canvas %v", a.home.canvas)
	}
}

func TestCanvasThreads(t *testing.T) {
	h, _ := openCanvasFixture(t, canvasSample)
	a := h.app
	card := func(id string) document.CanvasCard {
		for _, c := range a.home.board.Cards {
			if c.ID == id {
				return c
			}
		}
		t.Fatalf("no card %s", id)
		return document.CanvasCard{}
	}
	// Dropping 岬 on 港's body puts it in 港's thread, indented below it.
	sx, sy := canvasAt(t, h, canvasPoint{385 + 110, 42 + 20})
	tx, ty := canvasAt(t, h, canvasPoint{24 + 110, 42 + 65})
	h.view.Press(ui.Point{X: sx, Y: sy}, 0)
	for n := 1; n <= 8; n++ {
		h.view.MoveTo(ui.Point{X: sx + (tx-sx)*float32(n)/8, Y: sy + (ty-sy)*float32(n)/8})
		h.view.Frame()
	}
	if a.home.view.drag.threadTarget != "left" {
		t.Fatalf("drop target: %q", a.home.view.drag.threadTarget)
	}
	h.find("ここにまとめる")
	writeTaskShot(t, "canvas-thread-drop", h.view.Image())
	h.view.Release(ui.Point{X: tx, Y: ty})
	h.view.Frame()
	h.view.Frame()
	child := card("right")
	if child.ThreadParent != "left" || child.ThreadOrder != 1 || child.X != 24+28 || child.Y != 42+130+16 {
		t.Fatalf("attach: %+v", child)
	}
	if a.home.view.status != "「港の場面を加える」のスレッドに追加しました" || len(a.home.boardUndo) != 1 {
		t.Fatalf("status %q, history %d", a.home.view.status, len(a.home.boardUndo))
	}
	writeTaskShot(t, "canvas-thread", h.view.Image())
	// Moving the parent moves its thread.
	h.view.Advance(time.Second)
	px, py := canvasAt(t, h, canvasPoint{24 + 110, 42 + 20})
	dragCanvas(h, px, py, px, py+30)
	if c := card("right"); c.Y != 42+130+16+30 {
		t.Fatalf("thread did not follow its parent: %+v", c)
	}
	h.click("元に戻す")
	// Collapsing hides the thread.
	h.click("スレッドを閉じる")
	if !card("left").ThreadCollapsed {
		t.Fatal("not collapsed")
	}
	if _, ok := h.view.AccessNamed("岬の場面を先にする"); ok {
		t.Fatal("collapsed thread still shown")
	}
	h.click("スレッドを開く")
	// A small move inside the thread puts the card back in its place.
	h.view.Advance(time.Second)
	cx, cy := canvasAt(t, h, canvasPoint{52 + 110, 188 + 20})
	dragCanvas(h, cx, cy, cx+20, cy+10)
	if c := card("right"); c.ThreadParent != "left" || c.X != 52 || c.Y != 188 || a.home.view.status != "カードをスレッド内に戻しました" {
		t.Fatalf("snap back: %+v %q", c, a.home.view.status)
	}
	// Far away, it leaves the thread.
	h.view.Advance(time.Second)
	dragCanvas(h, cx, cy, cx+500, cy+150)
	if c := card("right"); c.ThreadParent != "" || a.home.view.status != "カードをスレッドから外しました" {
		t.Fatalf("detach: %+v %q", c, a.home.view.status)
	}
	// Deleting a parent lets its children go.
	h.click("元に戻す")
	a.selectBoardCard("left", false)
	h.view.Frame()
	h.view.Key(0, ui.KeyDelete)
	h.view.Frame()
	if c := card("right"); c.ThreadParent != "" {
		t.Fatalf("child kept a deleted parent: %+v", c)
	}
}

func TestCanvasSendMenuAndPortDragConnect(t *testing.T) {
	shotDir := os.Getenv("THEN_CANVAS_CONNECT_SHOTS")
	h, _ := openCanvasFixture(t, canvasSample)
	a := h.app

	// 1. Selecting a card shows the send dropdown and edge ports, without the old connect button in the bar.
	a.selectBoardCard("left", false)
	h.view.Frame()
	h.find("送る")
	if _, ok := h.view.Find("このカードから接続線を引く"); ok {
		t.Fatal("connect button should be removed from the floating bar")
	}
	if _, ok := h.view.Find("投稿にする"); ok {
		t.Fatal("direct 投稿にする button should be inside the 送る menu")
	}
	saveFixShot(t, h.view, shotDir, "01-card-selected-ports.png")

	// 2. Clicking 「送る」 opens the menu with 「投稿にする」 and 「この順で原稿を作る」.
	h.click("送る")
	h.find("投稿にする")
	h.find("この順で原稿を作る")
	saveFixShot(t, h.view, shotDir, "02-send-menu-open.png")
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()

	// 3. Dragging from the right port of "lamp" to the left side of "right" previews and creates an arrow edge.
	beforeEdges := len(a.home.board.Edges)
	a.selectBoardCard("lamp", false)
	h.view.Frame()
	lampPort := h.find("灯台の灯りをの右辺から接続線を引く")
	startPt := ui.Point{X: lampPort.X + lampPort.W/2, Y: lampPort.Y + lampPort.H/2}
	rightCard := a.home.board.Cards[1]
	targetAnchor := canvasPortCenter(rightCard, "left")
	tx, ty := canvasAt(t, h, targetAnchor)
	endPt := ui.Point{X: tx, Y: ty}

	h.view.Press(startPt, 0)
	h.view.MoveTo(endPt)
	h.view.Frame()
	if a.home.view.drag.kind != "connect" || a.home.view.drag.fromID != "lamp" || a.home.view.drag.toID != "right" {
		t.Fatalf("connect drag preview state = %+v", a.home.view.drag)
	}
	saveFixShot(t, h.view, shotDir, "03-port-drag-preview.png")

	h.view.Release(endPt)
	h.view.Frame()
	if len(a.home.board.Edges) != beforeEdges+1 {
		t.Fatalf("edge not created by port drag: before=%d after=%d", beforeEdges, len(a.home.board.Edges))
	}
	created := a.home.board.Edges[len(a.home.board.Edges)-1]
	if created.FromNode != "lamp" || created.FromSide != "right" || created.ToNode != "right" || created.ToSide != "left" || created.Connector != "arrow" {
		t.Fatalf("unexpected created edge: %+v", created)
	}
	saveFixShot(t, h.view, shotDir, "04-port-connected.png")

	// 4. Dragging a port to empty canvas cancels without adding an edge.
	a.selectBoardCard("lamp", false)
	h.view.Frame()
	lampPort = h.find("灯台の灯りをの右辺から接続線を引く")
	startPt = ui.Point{X: lampPort.X + lampPort.W/2, Y: lampPort.Y + lampPort.H/2}
	emptyX, emptyY := canvasAt(t, h, canvasPoint{20, 420})
	h.view.Press(startPt, 0)
	h.view.MoveTo(ui.Point{X: emptyX, Y: emptyY})
	h.view.Frame()
	h.view.Release(ui.Point{X: emptyX, Y: emptyY})
	h.view.Frame()
	if len(a.home.board.Edges) != beforeEdges+1 {
		t.Fatalf("empty drop should not add an edge: %d", len(a.home.board.Edges))
	}
}
