package main

import (
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
	"thennative/internal/platform"
)

// The board follows the fixed Then's canvas (CanvasWindowApp.tsx and
// components/canvas/canvas.css, 6b8766b): a grid the cards sit on, panned by
// dragging the background and zoomed by the wheel, a top bar with the board's
// name and actions, the creation tools at the bottom, and the save status,
// history and zoom in the bottom corners.

const (
	canvasMinZoom = 0.35
	canvasMaxZoom = 1.8
)

// canvasColors are canvas.css's --canvas-* colors, mixed from the theme as
// its color-mix() does.
type canvasColors struct {
	canvasBg, toolbarBg, toolbarBorder, toolbarControl, controlHover ui.Color
	boardBg, gridMinor, gridMajor, titleBg                           ui.Color
	nodeBg, nodeBgActive, nodeBorder, text, textSecondary            ui.Color
	groupBg, groupBorder, groupText, inspectorBg, focusRing          ui.Color
	shadow, accent, accentStrong, accentText, edge, success, corner  ui.Color
	borderSubtle, borderStrong, refBg, refPreviewBg                  ui.Color
}

func canvasPalette(def themeDefinition) canvasColors {
	hex := func(value, fallback string) ui.Color { return ui.Hex(cmpOr(value, fallback)) }
	// color-mix(in srgb, a p%, b) is a.Mix(b, 1-p).
	mix := func(a ui.Color, p float32, b ui.Color) ui.Color { return a.Mix(b, 1-p) }
	bgRoot, bgPrimary := hex(def.status, def.bg), hex(def.bg, "#ffffff")
	bgSecondary, bgPanel := hex(def.tabs, def.bg), hex(def.surface, def.bg)
	panelStrong := hex(def.surfaceHover, def.surface)
	borderSubtle, borderStrong := hex(def.border, "#dce1e8"), hex(def.scrollbar, def.border)
	text, muted := hex(def.text, "#172033"), hex(def.textMuted, def.text)
	textSecondary := text.Mix(muted, .44)
	accent := hex(def.accent, "#193a5a")
	accentStrong := accent.Mix(ui.Hex("#000000"), .22)
	if def.dark {
		accentStrong = accent.Mix(ui.Hex("#ffffff"), .5)
	}
	accentSoft := accent.Alpha(.1).Over(bgPanel)
	return canvasColors{
		canvasBg:       mix(bgRoot, .94, ui.Hex("#05070a")),
		toolbarBg:      mix(bgPanel, .90, bgRoot),
		toolbarBorder:  borderSubtle.Alpha(.78),
		toolbarControl: mix(panelStrong, .82, bgRoot),
		controlHover:   mix(accentSoft, .68, panelStrong),
		boardBg:        mix(bgRoot, .86, bgSecondary),
		gridMinor:      text.Alpha(.07),
		gridMajor:      text.Alpha(.11),
		titleBg:        mix(bgPrimary, .88, bgRoot),
		nodeBg:         mix(panelStrong, .88, bgRoot),
		nodeBgActive:   mix(panelStrong, .82, accentSoft),
		nodeBorder:     borderStrong.Alpha(.72),
		text:           text,
		textSecondary:  textSecondary,
		groupBg:        mix(hex(def.warning, "#9b6519"), .13, bgPanel),
		groupBorder:    mix(hex(def.warning, "#9b6519"), .62, borderSubtle),
		groupText:      mix(hex(def.warning, "#9b6519"), .62, text),
		inspectorBg:    mix(bgPanel, .94, bgRoot),
		focusRing:      accent.Alpha(.42),
		shadow:         ui.Hex("#000000").Alpha(.24),
		accent:         accent,
		accentStrong:   accentStrong,
		accentText:     hex(def.onAccent, "#ffffff"),
		edge:           mix(accent, .68, textSecondary),
		success:        hex(def.success, "#2f7d4a"),
		corner:         text.Alpha(.62),
		borderSubtle:   borderSubtle,
		borderStrong:   borderStrong,
		refBg:          mix(panelStrong, .92, accentSoft),
		refPreviewBg:   mix(bgPanel, .88, bgRoot),
	}
}

type canvasViewState struct {
	path               string
	pan                canvasPoint
	zoom               float32
	tool               string // "", "text", "group" or "edge"
	press              string // what the pointer holds: "bg", "card:<id>" or "resize:<id>"
	drag               canvasDrag
	editing, draft     string
	titleDraft         string
	editHeld           bool // the editor held the focus in the last frame
	styleOpen          bool
	cardEditors        map[string]*canvasCardEditor
	styleTitle         string
	editBase           document.Post
	editFile           document.File
	editFileKind       string
	editFilePath       string
	focusEdit          bool
	help               bool
	boardMenu          bool
	refMenu            bool
	refQuery           string
	refPreviews        map[string]*canvasRefPreview
	modal, modalDraft  string
	modalBoard         document.CanvasBoardInfo
	transferDests      []document.TransferDestination
	transferDest       string
	transferMode       string
	transferRefs       string
	transferRefCount   int
	purge              []document.TrashedBoard
	purgeName          string
	manuscript         canvasManuscriptState
	width, height      float32
	status             string
	groupDraft         map[string]string
	pendingFit, offset bool
	pointer            canvasPoint // the pointer in the viewport, as of this frame
	deviceScale        float32     // device pixels per DIP, as the viewport last drew
}

// canvasDrag is a drag in progress: the cards it moves or resizes show where
// they go, and the board is written once, as the pointer lets go.
type canvasDrag struct {
	kind       string // "pan", "node", "resize" or "marquee"
	ids        map[string]bool
	dx, dy     float32 // world DIPs for node and resize
	start, end canvasPoint
	pan        canvasPoint
	corner     string
	moved      bool
	base       map[string]bool
	// primary is the card the pointer holds; canThread, that it alone is a
	// text card, which a drop on another card puts in that card's thread.
	primary      string
	canThread    bool
	threadTarget string
}

func (v *canvasViewState) world(x, y float32) canvasPoint {
	pan := v.shownPan()
	return canvasPoint{(x - pan.x) / v.zoom, (y - pan.y) / v.zoom}
}

// shownPan is the pan the board is drawn at: on whole device pixels.
func (v *canvasViewState) shownPan() canvasPoint {
	scale := max(v.deviceScale, 1)
	snap := func(value float32) float32 { return float32(math.Round(float64(value*scale))) / scale }
	return canvasPoint{snap(v.pan.x), snap(v.pan.y)}
}

// zoomTo zooms around center, a point in the viewport, as zoomTo does.
func (v *canvasViewState) zoomTo(next float32, center canvasPoint) {
	next = min(canvasMaxZoom, max(canvasMinZoom, next))
	if math.Abs(float64(next-1)) < .005 {
		next = 1 // the wheel and ±10% land on 100% exactly, where text is sharpest
	}
	if float32(math.Abs(float64(next-v.zoom))) < .0001 {
		return
	}
	ratio := next / v.zoom
	v.pan = canvasPoint{center.x - (center.x-v.pan.x)*ratio, center.y - (center.y-v.pan.y)*ratio}
	v.zoom = next
}

// placed is the card where it shows: moved or resized by the drag.
func (v *canvasViewState) placed(card document.CanvasCard) document.CanvasCard {
	d := v.drag
	if !d.ids[card.ID] {
		return card
	}
	switch d.kind {
	case "node":
		card.X, card.Y = card.X+d.dx, card.Y+d.dy
	case "resize":
		minW, minH := float32(150), float32(90)
		if card.Type == "group" {
			minW, minH = 260, 160
		}
		card.X, card.Y, card.Width, card.Height = canvasResize(card, d.corner, d.dx, d.dy, minW, minH)
	}
	return card
}

// canvasResize is resizeCanvasRect (canvasResize.ts): the opposite corner
// stays, and the dragged sides stop at the minimum size.
func canvasResize(card document.CanvasCard, corner string, dx, dy, minW, minH float32) (x, y, w, h float32) {
	right, bottom := card.X+card.Width, card.Y+card.Height
	x, y, w, h = card.X, card.Y, max(minW, card.Width+dx), max(minH, card.Height+dy)
	if corner == "nw" || corner == "sw" {
		x = min(card.X+dx, right-minW)
		w = right - x
	}
	if corner == "nw" || corner == "ne" {
		y = min(card.Y+dy, bottom-minH)
		h = bottom - y
	}
	return x, y, w, h
}

func (a *application) canvasColors() canvasColors {
	return canvasPalette(a.canvasOwner().palette.def)
}

// boardCanvas is the canvas: the board's top bar over the board.
func (a *application) boardCanvas(c *ui.Context, detached bool) {
	v := &a.home.view
	if board := a.home.board; board != nil && v.path != board.Path {
		*v = canvasViewState{path: board.Path, pan: canvasPoint{180, 120}, zoom: 1, status: "保存済み", pendingFit: true}
	} else if board == nil {
		v.path = ""
		if v.status == "" || v.status == "保存済み" {
			v.status = "ボードがありません"
		}
	}
	if v.zoom == 0 {
		v.zoom = 1
	}
	if a.home.boards == nil && a.project != nil {
		a.home.boards = document.CanvasBoards(a.project.Path)
	}
	pal := a.canvasColors()
	ui.Column(c.Key("canvas")).Grow(1).FillWidth().MinHeight(0).Background(pal.canvasBg).Children(func() {
		a.canvasTopbar(c, pal, detached)
		a.canvasViewport(c, pal)
		a.canvasModals(c, pal)
	})
}

func canvasIconButton(c *ui.Context, pal canvasColors, label, icon string, width, height float32, disabled bool) ui.Element {
	button := ui.ButtonBase(c.Key(label)).Label(label).Tooltip(label).Size(width, height).Shrink(0).Radius(4).Disabled(disabled)
	ink := pal.textSecondary
	if !disabled && (button.Hovered() || button.Focused()) {
		button.Background(pal.controlHover)
		ink = pal.text
	}
	if disabled {
		button.Opacity(.4)
	}
	return button.Children(func() { ui.Icon(c, canvasGlyphs[icon]).Size(16, 16).TextColor(ink) })
}

func (a *application) canvasTopbar(c *ui.Context, pal canvasColors, detached bool) {
	v := &a.home.view
	board := a.home.board
	disabled := a.navigationDisabled()
	ui.Row(c.Key("canvas topbar")).Height(58).Shrink(0).FillWidth().Padding(0, 16).Gap(10).AlignItems(ui.Center).
		Background(pal.toolbarBg).BorderWidth(0, 0, 1, 0).BorderColor(pal.toolbarBorder).Children(func() {
		ui.Row(c.Key("board cluster")).Height(42).Grow(1).Shrink(1).MinWidth(220).MaxWidth(410).Padding(3, 3, 3, 6).Gap(4).
			AlignItems(ui.Center).Border(1, pal.toolbarBorder).Radius(4).Background(pal.toolbarControl).Children(func() {
			a.canvasBoardTitle(c, pal, disabled)
			canvasIconButton(c, pal, "ボード名を変更", "edit", 34, 34, disabled || board == nil).OnClick(func() {
				v.modal, v.modalDraft, v.focusEdit = "rename", board.Name, true
			})
			canvasIconButton(c, pal, "ボードを作成", "plus", 34, 34, disabled).OnClick(a.createIdeaBoard)
			canvasIconButton(c, pal, "キャンバスボードのゴミ箱を開く", "trash", 34, 34, disabled).Tooltip("ゴミ箱").OnClick(func() {
				v.modal, v.boardMenu = "trash", false
				a.home.trashedBoards = document.TrashedCanvasBoards(a.project.Path)
			})
		})
		ui.Row(c.Key("topbar right")).MarginStart(ui.Auto).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
			canvasIconButton(c, pal, "ファイル・見出しを開く", "reference", 34, 42, disabled).OnClick(func() {
				if detached {
					a.home.boardOutline = !a.home.boardOutline
					return
				}
				a.openPanel(&a.panels.outline)
			})
			a.canvasInsertButton(c, pal, detached, disabled)
			canvasIconButton(c, pal, "全体を表示", "fit", 34, 42, board == nil).OnClick(a.fitCanvas)
			if detached {
				canvasIconButton(c, pal, "メイン画面に戻す", "window", 34, 42, false).OnClick(a.attachBoard)
			} else if a.window != nil {
				canvasIconButton(c, pal, "別ウィンドウで開く", "window", 34, 42, disabled || board == nil).OnClick(a.detachBoard)
			}
			help := canvasIconButton(c, pal, "操作ヘルプ", "help", 34, 42, false).Expanded(v.help).OnClick(func() { v.help = !v.help })
			if v.help {
				help.Background(pal.controlHover)
			}
		})
	})
}

var canvasHelpLines = []string{
	"カード作成: 余白をダブルクリック、またはカードツール (C／T)",
	"カード編集: ダブルクリック、または選択して Enter",
	"カード移動: カード面をそのままドラッグ",
	"サイズ変更: カードの四隅をドラッグ",
	"グループ: グループツール (G) で余白をクリック",
	"接続線: 接続線ツール (E) で元のカード、先のカードの順にクリック",
	"範囲選択: Shift / Ctrl を押しながら余白をドラッグ",
	"追加選択: Shift / Ctrl を押しながらクリック",
	"パン: 余白をドラッグ",
	"ズーム: ホイール（カーソル位置を中心に拡縮）",
	"取り消し: Ctrl+Z ／ やり直し: Ctrl+Y",
	"選択中の操作: カード上部のツールバーから複製・接続・送信・削除",
}

func (a *application) canvasViewport(c *ui.Context, pal canvasColors) {
	v := &a.home.view
	board := a.home.board
	disabled := a.navigationDisabled()
	port := ui.Box(c.Key("canvas viewport")).Grow(1).FillWidth().MinHeight(0).Clip().Label("キャンバス")
	if bounds := port.Bounds(); bounds.W > 0 && bounds.H > 0 {
		v.width, v.height = bounds.W, bounds.H
	} else if v.width <= 0 || v.height <= 0 {
		if cw, ch := c.Size(); cw > 0 && ch > 0 {
			v.width = cw
			v.height = max(1, ch-topbarHeight-taskbarHeight-statusbarHeight-58)
		}
	}
	if x, y, ok := port.PointerPosition(); ok {
		v.pointer = canvasPoint{x, y}
	}
	if v.pendingFit && v.width > 0 && v.height > 0 {
		v.pendingFit = false
		if a.home.boardSelected == "" && a.canvasNeedsInitialFit() {
			a.fitCanvas()
		}
	}
	port.Draw(func(p *ui.Painter, r ui.Rect) {
		v.deviceScale = p.Scale()
		p.Fill(r, pal.boardBg, 0)
		lines := func(step float32, color ui.Color) {
			for x := r.X; x < r.X+r.W; x += step {
				p.Line(x+.5, r.Y, x+.5, r.Y+r.H, 1, color)
			}
			for y := r.Y; y < r.Y+r.H; y += step {
				p.Line(r.X, y+.5, r.X+r.W, y+.5, 1, color)
			}
		}
		lines(28, pal.gridMinor)
		lines(112, pal.gridMajor)
	})
	if board == nil {
		port.Children(func() { a.canvasCorners(c, pal, false) })
		return
	}
	current := *board
	posts := map[string]document.Post{}
	for _, post := range a.ideas.posts {
		posts[post.ID] = post
	}
	if !disabled {
		a.canvasWheel(port, current)
		a.canvasBackground(c, port, current)
		a.canvasDrops(port, current)
		a.canvasKeys(c, current)
	}
	if v.tool != "" {
		port.Cursor(ui.CursorCrosshair)
	} else if v.press == "bg" && v.drag.kind == "pan" {
		port.Cursor(ui.CursorGrabbing)
	} else {
		port.Cursor(ui.CursorGrab)
	}
	port.Children(func() {
		// At 100% the cards are laid out as any element is, so their text is
		// drawn on the screen's pixels: MyGo places the glyphs under a
		// transform through it, and a pan between pixels blurred them. Other
		// zooms scale, moved by whole pixels.
		pan := v.shownPan()
		world := ui.Box(c.Key("canvas world")).Absolute().Left(0).Top(0).Size(6400, 4200)
		if v.zoom == 1 {
			world.Left(pan.x).Top(pan.y)
		} else {
			world.TransformOrigin(0, 0).Transform(ui.Scaling(v.zoom, v.zoom).Then(ui.Translation(pan.x, pan.y)))
		}
		world.Children(func() {
			for _, card := range current.Cards {
				if card.Type == "group" {
					a.canvasCard(c.Key(card.ID), pal, current, card, document.Post{}, disabled)
				}
			}
			a.canvasEdges(c, pal, current)
			hidden := hiddenThreadCards(current.Cards)
			for _, card := range current.Cards {
				if card.Type == "group" || hidden[card.ID] || (card.Type == "reference" && card.Scope == "global") {
					continue
				}
				a.canvasCard(c.Key(card.ID), pal, current, card, posts[card.Post], disabled)
			}
			a.canvasThreadMarks(c, pal, current, hidden, disabled)
			if v.press == "bg" && v.drag.kind == "marquee" {
				s, e := v.world(v.drag.start.x, v.drag.start.y), v.world(v.drag.end.x, v.drag.end.y)
				ui.Box(c.Key("marquee")).Absolute().Left(min(s.x, e.x)).Top(min(s.y, e.y)).
					Size(max(1, float32(math.Abs(float64(e.x-s.x)))), max(1, float32(math.Abs(float64(e.y-s.y))))).
					Border(1, pal.accent).Background(pal.accent.Alpha(.12)).Label("範囲選択")
			}
			if len(current.Cards) == 0 {
				ui.Text(c.Key("empty hint"), "余白をダブルクリックしてカードを作成できます").Absolute().Left(420).Top(300).
					Padding(10, 12).FontSize(13).TextColor(pal.textSecondary).Background(pal.nodeBg).
					Border(1, pal.borderSubtle).Radius(4)
			}
		})
		v.pruneCardEditors()
		if !disabled {
			a.canvasFloatingBar(c, pal, current)
		}
		a.canvasTools(c, pal, disabled)
		a.canvasCorners(c, pal, true)
		if v.help {
			ui.Column(c.Key("canvas help")).Absolute().Right(16).Top(8).Width(360).Padding(14, 16).Gap(6).
				Background(pal.inspectorBg).Border(1, pal.toolbarBorder).Radius(4).Shadow(0, 14, 34, 0, pal.shadow).
				Label("ボードの操作").Children(func() {
				ui.Text(c, "ボードの操作").FontSize(13).FontWeight(700).TextColor(pal.text)
				for _, line := range canvasHelpLines {
					ui.Text(c.Key(line), "・"+line).FontSize(12).TextColor(pal.textSecondary).FillWidth().LineHeight(1.45)
				}
			})
		}
	})
}

// canvasWheel zooms around the pointer, as handleWheel: the wheel over a
// card's text scrolls the text instead, unless Ctrl is held.
func (a *application) canvasWheel(port ui.Element, board document.CanvasBoardInfo) {
	v := &a.home.view
	port.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputScroll:
			if ev.Mods&ui.Ctrl == 0 && canvasCardAt(board.Cards, v.world(ev.X, ev.Y), false) != "" {
				return false
			}
			delta := ev.DY
			if delta == 0 {
				delta = ev.DX
			}
			if delta == 0 {
				return true
			}
			delta = max(-240, min(240, delta))
			v.zoomTo(v.zoom*float32(math.Exp(float64(-delta*.0015))), canvasPoint{ev.X, ev.Y})
			return true
		case ui.InputZoom:
			v.zoomTo(v.zoom*ev.Scale, canvasPoint{ev.X, ev.Y})
			return true
		}
		return false
	})
}

// canvasCardAt is the topmost card at p: text, file and post cards over
// groups, the last drawn first. groups picks groups too.
func canvasCardAt(cards []document.CanvasCard, p canvasPoint, groups bool) string {
	hit := ""
	for _, card := range cards {
		if card.Type == "group" && (!groups || hit != "") {
			continue
		}
		if p.x >= card.X && p.x < card.X+card.Width && p.y >= card.Y && p.y < card.Y+card.Height {
			hit = card.ID
		}
	}
	return hit
}

func (a *application) canvasBackground(c *ui.Context, port ui.Element, board document.CanvasBoardInfo) {
	v := &a.home.view
	x, y, hasPointer := port.PointerPosition()
	if port.DoubleClicked() && v.tool == "" && hasPointer {
		a.createCanvasCard(board, "text", v.world(x, y))
		v.press, v.drag = "bg-done", canvasDrag{}
		return
	}
	if canvasHeld(port) {
		if !hasPointer {
			return
		}
		if v.press != "bg" && v.press != "bg-done" {
			v.press = "bg"
			a.finishCanvasEdit(board)
			at := v.world(x, y)
			switch v.tool {
			case "text", "group":
				a.createCanvasCard(board, v.tool, at)
				v.tool, v.press = "", "bg-done"
				return
			case "edge":
				a.home.boardFrom, v.press = "", "bg-done"
				return
			}
			for _, edge := range board.Edges {
				if curve, ok := canvasEdgeCurveOf(board, edge); ok && curve.distance(at) <= 8/v.zoom {
					a.home.boardSelection, a.home.boardEdge, a.home.boardEdgeDraft = nil, edge.ID, edge.Label
					v.press = "bg-done"
					return
				}
			}
			if c.Modifiers()&(ui.Shift|ui.Ctrl|ui.Super) != 0 {
				v.drag = canvasDrag{kind: "marquee", start: canvasPoint{x, y}, end: canvasPoint{x, y}, base: maps.Clone(a.home.boardSelection)}
			} else {
				v.drag = canvasDrag{kind: "pan", start: canvasPoint{x, y}, pan: v.pan}
			}
		}
		if v.press == "bg" {
			d := &v.drag
			d.end = canvasPoint{x, y}
			if math.Hypot(float64(x-d.start.x), float64(y-d.start.y)) >= 3 {
				d.moved = true
			}
			if d.kind == "pan" {
				v.pan = canvasPoint{d.pan.x + x - d.start.x, d.pan.y + y - d.start.y}
			}
		}
		return
	}
	switch v.press {
	case "bg":
		d := v.drag
		v.press, v.drag = "", canvasDrag{}
		if d.kind == "pan" && !d.moved {
			a.home.boardSelection, a.home.boardEdge = nil, ""
		}
		if d.kind == "marquee" {
			s, e := v.world(d.start.x, d.start.y), v.world(d.end.x, d.end.y)
			a.finishCanvasMarquee(board, min(s.x, e.x), min(s.y, e.y), float32(math.Abs(float64(e.x-s.x))), float32(math.Abs(float64(e.y-s.y))), d.base)
		}
	case "bg-done":
		v.press = ""
	}
}

// finishCanvasMarquee adds the cards the rectangle touches to base; a
// rectangle under 4 DIPs is a click, which keeps base.
func (a *application) finishCanvasMarquee(board document.CanvasBoardInfo, x, y, width, height float32, base map[string]bool) {
	a.home.boardEdge = ""
	selection := maps.Clone(base)
	if width >= 4 || height >= 4 {
		if selection == nil {
			selection = map[string]bool{}
		}
		hidden := hiddenThreadCards(board.Cards)
		for _, id := range boardMarqueeHits(board.Cards, x, y, width, height) {
			if hidden[id] {
				continue
			}
			selection[id] = true
		}
	}
	a.home.boardSelection = selection
}

func canvasEdgeCurveOf(board document.CanvasBoardInfo, edge document.CanvasEdge) (canvasCurve, bool) {
	var from, to document.CanvasCard
	for _, card := range board.Cards {
		if card.ID == edge.FromNode {
			from = card
		}
		if card.ID == edge.ToNode {
			to = card
		}
	}
	if from.ID == "" || to.ID == "" || from.ID == to.ID {
		return canvasCurve{}, false
	}
	return canvasEdgeCurve(from, to, edge), true
}

func (a *application) canvasDrops(port ui.Element, board document.CanvasBoardInfo) {
	v := &a.home.view
	dropped, ok := ui.Drop[any](port)
	if !ok {
		return
	}
	x, y, _ := port.PointerPosition()
	at := v.world(x, y)
	switch drop := dropped.(type) {
	case editor.PostTextDrop:
		if drop.ID == "" {
			return
		}
		card := document.CanvasCard{Type: "post", Post: drop.ID, X: max(0, at.x-140), Y: max(0, at.y-90), Width: 280, Height: 180}
		a.applyBoardCard(board, document.CanvasCard{}, card)
	case headingDrag:
		a.dropBoardHeadings(board, drop, at.x, at.y)
	case treeDrag:
		a.dropBoardTreeFiles(board, drop, at.x, at.y)
	}
}

func (a *application) canvasKeys(c *ui.Context, board document.CanvasBoardInfo) {
	v := &a.home.view
	c.OnWindowShortcut(ui.Cmd, ui.KeyZ, func() { a.stepBoardHistory(false) })
	c.OnWindowShortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { a.stepBoardHistory(true) })
	c.OnWindowShortcut(ui.Cmd, ui.KeyY, func() { a.stepBoardHistory(true) })
	if c.FocusTakesText() || v.editing != "" || v.modal != "" {
		return
	}
	for key, tool := range map[ui.Key]string{ui.KeyV: "", ui.KeyC: "text", ui.KeyT: "text", ui.KeyG: "group", ui.KeyE: "edge"} {
		c.OnWindowShortcut(0, key, func() { v.tool, a.home.boardFrom = tool, "" })
	}
	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if v.tool != "" {
			v.tool, a.home.boardFrom = "", ""
			return
		}
		a.home.boardSelection, a.home.boardEdge = nil, ""
	})
	if len(a.home.boardSelection) == 1 {
		for _, card := range board.Cards {
			if a.home.boardSelection[card.ID] && (card.Type == "text" || card.Type == "post" || card.Type == "file") {
				c.OnWindowShortcut(0, ui.KeyEnter, func() { a.beginCanvasEdit(board, card) })
			}
		}
	}
}

func (a *application) createCanvasCard(board document.CanvasBoardInfo, kind string, at canvasPoint) {
	mode, font := "horizontal-tb", "ui"
	if s := a.canvasOwner().settings; s.canvasVertical {
		mode = "vertical-rl"
	}
	if a.canvasOwner().settings.canvasEditorFont {
		font = "editor"
	}
	card := document.CanvasCard{Type: "text", X: max(0, at.x-130), Y: max(0, at.y-75), Width: 260, Height: 150, WritingMode: mode, FontSource: font}
	if kind == "group" {
		card = document.CanvasCard{Type: "group", Label: "グループ", X: max(0, at.x-260), Y: max(0, at.y-140), Width: 640, Height: 360}
	}
	if !a.applyBoardCard(board, document.CanvasCard{}, card) {
		return
	}
	created := a.home.board.Cards[len(a.home.board.Cards)-1]
	a.home.boardSelection, a.home.boardEdge = map[string]bool{created.ID: true}, ""
	if kind == "text" {
		a.beginCanvasEdit(*a.home.board, created)
	}
}

func (a *application) beginCanvasEdit(board document.CanvasBoardInfo, card document.CanvasCard) {
	v := &a.home.view
	switch card.Type {
	case "text":
		v.editing, v.draft, v.titleDraft, v.focusEdit, v.editHeld = card.ID, card.Text, card.Title, true, false
	case "post":
		for _, post := range a.ideas.posts {
			if post.ID == card.Post {
				v.editing, v.draft, v.editBase, v.focusEdit, v.editHeld = card.ID, post.Body, post, true, false
			}
		}
	case "file":
		a.beginCanvasFileEdit(board, card)
	}
}

// finishCanvasEdit writes the card being edited, as its blur does.
func (a *application) finishCanvasEdit(board document.CanvasBoardInfo) {
	v := &a.home.view
	id := v.editing
	if id == "" {
		return
	}
	v.editing = ""
	for _, card := range board.Cards {
		if card.ID != id {
			continue
		}
		switch card.Type {
		case "text":
			if v.draft != card.Text || v.titleDraft != card.Title {
				next := card
				next.Text, next.Title = v.draft, v.titleDraft
				a.applyBoardCard(board, card, next)
			}
		case "post":
			if v.editBase.ID != "" && v.draft != v.editBase.Body && strings.TrimSpace(v.draft) != "" {
				a.finishPost(a.ideas.store.Edit(v.editBase, v.draft, time.Now()))
			}
		case "file":
			a.finishCanvasFileEdit()
		}
	}
}

func (a *application) canvasCard(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo, stored document.CanvasCard, post document.Post, disabled bool) {
	v := &a.home.view
	card := v.placed(stored)
	selected := a.home.boardSelection[card.ID]
	if a.home.boardSelected == card.ID && v.width > 0 && v.height > 0 {
		a.home.boardSelection, a.home.boardSelected = map[string]bool{card.ID: true}, ""
		v.pan = canvasPoint{v.width/2 - (card.X+card.Width/2)*v.zoom, v.height/2 - (card.Y+card.Height/2)*v.zoom}
	}
	box := ui.Column(c.Key("node:"+stored.ID)).Absolute().Left(card.X).Top(card.Y).Size(max(1, card.Width), max(1, card.Height)).
		Radius(2).Border(1, pal.nodeBorder).Background(pal.nodeBg)
	switch card.Type {
	case "group":
		box.BorderStyle(ui.BorderDashed).Border(1, pal.groupBorder).Background(pal.groupBg).Padding(10)
	case "text":
		box.Padding(12).Shadow(0, 12, 30, 0, pal.shadow)
	case "reference":
		box.Padding(10).Gap(6).Background(pal.refBg).Shadow(0, 12, 30, 0, pal.shadow)
	default:
		box.Padding(10).Gap(6).Shadow(0, 12, 30, 0, pal.shadow)
	}
	tint, tinted := canvasCardColor(card.Color)
	if tinted && card.Type != "group" {
		box.Border(1, tint.Alpha(1).Mix(pal.borderStrong, .46)).Background(tint.Mix(pal.nodeBg, .84))
	}
	if selected {
		box.Border(1, pal.accentStrong).Shadow(0, 0, 0, 3, pal.focusRing)
		switch {
		case tinted && card.Type == "text":
			box.Background(tint.Mix(pal.nodeBgActive, .8))
		case card.Type != "group":
			box.Background(pal.nodeBgActive)
		}
	}
	if card.Type == "text" {
		if font := a.canvasCardFont(card); font != "" {
			box.Font(font)
		}
	}
	if a.home.boardFrom == card.ID {
		box.Border(1, pal.success).Shadow(0, 0, 0, 3, pal.success.Alpha(.3))
	}
	if card.Type == "text" {
		if card.ThreadParent != "" {
			// isThreadChild: a 3 DIP rule on the left, drawn by canvasThreadMarks.
			box.Shadow(-6, 0, 0, 0, pal.accent.Alpha(.09))
		}
		if threadCounts(board.Cards)[card.ID] > 0 {
			box.Padding(12, 12, 20, 12)
		}
		if v.drag.threadTarget == card.ID {
			box.Border(1, pal.success).Background(pal.success.Mix(pal.nodeBg, .88)).
				Shadow(0, 0, 0, 5, pal.success.Alpha(.24)).Shadow(0, 14, 34, 0, pal.shadow)
		}
	}
	if !disabled && v.editing != card.ID {
		a.canvasCardPress(c, box, board, stored)
		if v.tool == "" {
			box.Cursor(ui.CursorMove)
		}
	}
	box.Children(func() {
		switch card.Type {
		case "group":
			a.canvasGroupLabel(c, pal, board, stored, disabled)
		case "text":
			box.Label(cmpOr(strings.TrimSpace(card.Title), firstLine(card.Text), "カード"))
			if v.editing == card.ID {
				a.canvasTextEditor(c, pal, board, card)
				return
			}
			if title := strings.TrimSpace(card.Title); title != "" {
				ui.Text(c.Key("title"), card.Title).FontSize(15).FontWeight(750).LineHeight(1.35).TextColor(pal.text).
					FillWidth().MinWidth(0).Margin(0, 0, 8, 0).Shrink(0).Role(ui.RoleNone)
			}
			body, ink := card.Text, pal.text
			if body == "" {
				body, ink = "アイデアを書く…", pal.textSecondary
			}
			if a.canvasVertical(card) {
				a.canvasVerticalText(c, card.ID, body, a.canvasCardFont(card), card.Text == "", false)
				return
			}
			ui.Scroll(c.Key("text")).Grow(1).MinHeight(0).FillWidth().Children(func() {
				ui.Text(c, body).FontSize(14).LineHeight(1.55).TextColor(ink).FillWidth().MinWidth(0).Role(ui.RoleNone)
			})
		case "post":
			box.Label(cmpOr(firstLine(post.Body), "投稿"))
			a.canvasPostCard(c, pal, board, card, post)
		case "reference":
			box.Label(cmpOr(strings.TrimSpace(card.Name), filepath.Base(filepath.FromSlash(card.SourcePath)), "資料"))
			a.canvasReferenceCard(c, pal, board, card)
		default:
			a.canvasFileCard(c, pal, box, board, card)
		}
	})
	if card.Type == "group" || !disabled {
		a.canvasCorners4(c, pal, box, board, stored, selected, disabled)
	}
}

// canvasThreadMarks draws what threads add to their cards: the rule on a
// child's left, the button that opens or collapses a thread with its count
// (canvasThreadToggle), and the "ここにまとめる" badge of a drop target.
func (a *application) canvasThreadMarks(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo, hidden map[string]bool, disabled bool) {
	v := &a.home.view
	counts := threadCounts(board.Cards)
	for _, stored := range board.Cards {
		if stored.Type != "text" || hidden[stored.ID] {
			continue
		}
		card := v.placed(stored)
		if card.ThreadParent != "" {
			ui.Box(c.Key("thread rule:"+card.ID)).Absolute().Left(card.X).Top(card.Y).Size(3, card.Height).
				Background(pal.accent.Mix(pal.borderStrong, .38))
		}
		if count := counts[card.ID]; count > 0 {
			label := "スレッドを閉じる"
			mark := "▾"
			if card.ThreadCollapsed {
				label, mark = "スレッドを開く", "▸"
			}
			width := float32(36 + 7*len(fmt.Sprint(count)))
			toggle := ui.ButtonBase(c.Key("thread toggle:"+card.ID)).Label(label).Tooltip(label).Expanded(!card.ThreadCollapsed).
				Absolute().Left(card.X+card.Width/2-width/2).Top(card.Y+card.Height-11.5).Size(width, 23).Radius(12).Gap(4).
				Padding(0, 7).AlignItems(ui.Center).Justify(ui.Center).Disabled(disabled).
				Border(1, pal.accent.Alpha(.5)).Background(pal.nodeBgActive)
			if toggle.Hovered() {
				toggle.Background(pal.controlHover)
			}
			toggle.OnClick(func() {
				next := stored
				next.ThreadCollapsed = !stored.ThreadCollapsed
				a.finishCanvasEdit(board)
				if a.applyBoardCard(board, stored, next) {
					a.home.boardSelection, a.home.boardEdge = map[string]bool{stored.ID: true}, ""
				}
			}).Children(func() {
				ui.Text(c, mark).FontSize(11).TextColor(pal.text).Role(ui.RoleNone)
				ui.Text(c, fmt.Sprint(count)).FontSize(11).TextColor(pal.text).Role(ui.RoleNone)
			})
		}
		if v.drag.threadTarget == card.ID {
			ui.Text(c.Key("thread badge"), "ここにまとめる").Absolute().Left(card.X+card.Width-10-84).Top(card.Y+card.Height-9-20).
				Height(20).Padding(3, 7).FontSize(10).FontWeight(700).TextColor(pal.text).Radius(10).
				Border(1, pal.success.Alpha(.54)).Background(pal.success.Mix(pal.inspectorBg, .82))
		}
	}
}

// canvasHeld reports whether the primary button holds the element down,
// wherever the pointer went since, as a drag needs.
func canvasHeld(e ui.Element) bool {
	e.Pressed()
	button, ok := e.PressedButton()
	return ok && button == 0
}

func firstLine(text string) string {
	return strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
}

// canvasVertical reports whether a text card is vertical: its writingMode,
// or the canvas settings' default for a card without one.
func (a *application) canvasVertical(card document.CanvasCard) bool {
	if card.WritingMode == "" {
		return a.canvasOwner().settings.canvasVertical
	}
	return card.WritingMode == "vertical-rl"
}

// canvasCardColors are canvas.css's --canvas-card-color for data-color 1 to 6.
var canvasCardColors = map[string]string{"1": "#e06c75", "2": "#dd8b46", "3": "#d6b84c", "4": "#63a76f", "5": "#548dc7", "6": "#9a72c7"}

func canvasCardColor(code string) (ui.Color, bool) {
	if hex, ok := canvasCardColors[code]; ok {
		return ui.Hex(hex), true
	}
	return ui.Color{}, false
}

// canvasCardFont is the family a text card shows its text in: the editor's
// for fontSource "editor", else the UI's ("" for the default).
func (a *application) canvasCardFont(card document.CanvasCard) string {
	owner := a.canvasOwner()
	source := card.FontSource
	if source == "" && owner.settings.canvasEditorFont {
		source = "editor"
	}
	if source == "editor" {
		if family := owner.settings.family; family != "" && family != defaultFontLabel {
			return family
		}
		return platform.DefaultFont()
	}
	return owner.uiFontFamily()
}

// canvasTextEditor edits a text card's title and text, as the card's input
// and textarea; both are written when the focus leaves the card.
func (a *application) canvasTextEditor(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo, card document.CanvasCard) {
	v := &a.home.view
	editor := ui.Column(c.Key("editor")).Grow(1).MinHeight(0).FillWidth()
	editor.Children(func() {
		title := ui.TextInput(c.Key("title"), &v.titleDraft).Label("カードのタイトル").Placeholder("タイトル…").FillWidth().Height(30).
			FontSize(15).FontWeight(750).TextColor(pal.text).Background(ui.Transparent).Border(0, ui.Transparent).
			BorderWidth(0, 0, 1, 0).BorderColor(pal.borderStrong.Alpha(.68)).Margin(0, 0, 8, 0).Shrink(0)
		if title.Focused() {
			title.BorderColor(pal.accent)
		}
		title.OnShortcut(0, ui.KeyEscape, func() { a.finishCanvasEdit(board) })
		if a.canvasVertical(card) {
			// The body's own vertical editor, as writing-mode: vertical-rl
			// turns the card's textarea.
			ce := a.canvasVerticalText(c, card.ID, v.draft, a.canvasCardFont(card), false, true)
			if v.focusEdit {
				ce.editor.Focus()
				v.focusEdit = false
			}
			v.draft = ce.editor.Text().String()
			ce.text = v.draft
			return
		}
		area := ui.TextArea(c.Key("edit"), &v.draft).Label("カードの本文").Placeholder("アイデアを書く…").Grow(1).MinHeight(0).FillWidth().
			FontSize(14).LineHeight(1.55).TextColor(pal.text).Background(ui.Transparent).Border(0, ui.Transparent)
		if v.focusEdit {
			area.Focus()
			v.focusEdit = false
		}
		area.OnShortcut(0, ui.KeyEscape, func() { a.finishCanvasEdit(board) })
	})
	held := editor.FocusWithin()
	if v.editHeld && !held {
		a.finishCanvasEdit(board)
	}
	v.editHeld = held
}

func (a *application) canvasEditor(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo, label string, size, lineHeight float32) {
	v := &a.home.view
	area := ui.TextArea(c.Key("edit"), &v.draft).Label(label).Grow(1).MinHeight(0).FillWidth().FontSize(size).LineHeight(lineHeight).
		TextColor(pal.text).Background(ui.Transparent).Border(0, ui.Transparent)
	if v.focusEdit {
		area.Focus()
		v.focusEdit = false
	}
	area.OnShortcut(0, ui.KeyEscape, func() { a.finishCanvasEdit(board) })
	if area.FocusLeft() {
		a.finishCanvasEdit(board)
	}
}

func (a *application) canvasGroupLabel(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo, card document.CanvasCard, disabled bool) {
	v := &a.home.view
	if v.groupDraft == nil {
		v.groupDraft = map[string]string{}
	}
	draft, ok := v.groupDraft[card.ID]
	if !ok {
		draft = card.Label
	}
	input := ui.TextInput(c.Key("group name"), &draft).FillWidth().Height(22).FontSize(14).FontWeight(700).
		TextColor(pal.groupText).Placeholder("グループ名…").Label("グループ名").Background(ui.Transparent).Border(0, ui.Transparent).Disabled(disabled)
	v.groupDraft[card.ID] = draft
	save := func() {
		delete(v.groupDraft, card.ID)
		if draft != card.Label {
			next := card
			next.Label = draft
			a.applyBoardCard(board, card, next)
		}
	}
	input.OnSubmit(save)
	if input.FocusLeft() {
		save()
	} else if !input.Focused() && draft == card.Label {
		delete(v.groupDraft, card.ID)
	}
}

func (a *application) canvasPostCard(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo, card document.CanvasCard, post document.Post) {
	v := &a.home.view
	ui.Row(c.Key("header")).FillWidth().Height(20).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Text(c, "投稿").FontSize(10).FontWeight(700).TextColor(pal.accentStrong)
		if post.ID != "" {
			if at, err := time.Parse(time.RFC3339, post.At); err == nil {
				local := at.Local()
				ui.Text(c, fmt.Sprintf("%d:%02d", local.Hour(), local.Minute())).FontSize(10).TextColor(pal.textSecondary)
			}
			if post.Note != nil {
				target := a.ideas.noteTargets[*post.Note]
				canvasCardButton(c, pal, strings.TrimSuffix(filepath.Base(target[1]), filepath.Ext(target[1])), target[1] == "").OnClick(func() {
					a.canvasOwner().openIdeaNote(target[0], target[1])
				})
			}
			canvasCardButton(c, pal, "開く", false).MarginStart(ui.Auto).OnClick(func() {
				owner := a.canvasOwner()
				owner.revealIdea(post.ID)
				if owner != a {
					owner.window.Focus()
				}
			})
		}
	})
	if v.editing == card.ID {
		a.canvasEditor(c, pal, board, "投稿の本文", 13, 1.6)
		return
	}
	body := cmpOr(post.Body, "元の投稿が見つかりません")
	ui.Scroll(c.Key("text")).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Text(c, body).FontSize(13).LineHeight(1.6).TextColor(pal.text).FillWidth().MinWidth(0).Role(ui.RoleNone)
	})
}

func (a *application) canvasFileCard(c *ui.Context, pal canvasColors, box ui.Element, board document.CanvasBoardInfo, card document.CanvasCard) {
	v := &a.home.view
	view := a.boardFileView(board, card)
	box.Label(cmpOr(view.title, "ファイル"))
	kind := ""
	if !view.missing {
		switch {
		case card.Heading != (document.CanvasHeading{}):
			kind = "見出し"
		case view.role == "note":
			kind = "ノート"
		default:
			kind = "原稿"
		}
	}
	ui.Row(c.Key("header")).FillWidth().Height(20).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Shrink(0).Children(func() {
		ui.Text(c, kind).FontSize(10).FontWeight(700).TextColor(pal.accentStrong)
		if !view.missing && view.path != "" {
			canvasCardButton(c, pal, "開く", false).Tooltip(card.File).OnClick(func() { a.openBoardFile(view.path, card) })
		}
	})
	titleInk := pal.text
	if view.missing {
		titleInk = pal.textSecondary.Alpha(.6)
	}
	ui.Text(c.Key("title"), view.title).FontSize(14).FontWeight(700).LineHeight(1.3).TextColor(titleInk).SingleLine().Ellipsis("…").FillWidth().MinWidth(0)
	if v.editing == card.ID && view.editable {
		label := "ノートの本文"
		if view.kind == "synopsis" {
			label = "概要"
		}
		a.canvasEditor(c, pal, board, label, 13, 1.6)
		return
	}
	textInk := pal.text
	if view.kind == "body" && view.openInTab {
		textInk = pal.textSecondary
	}
	ui.Scroll(c.Key("text")).Grow(1).MinHeight(0).FillWidth().Children(func() {
		ui.Text(c, view.text).FontSize(13).LineHeight(1.6).TextColor(textInk).FillWidth().MinWidth(0).Role(ui.RoleNone)
	})
}

func canvasCardButton(c *ui.Context, pal canvasColors, label string, disabled bool) ui.Element {
	button := ui.ButtonBase(c.Key("button:"+label)).Label(label).Height(20).Padding(0, 8).MinWidth(0).Shrink(1).
		Border(1, pal.borderSubtle).Radius(4).Disabled(disabled)
	ink := pal.textSecondary
	if !disabled && button.Hovered() {
		button.Border(1, pal.borderStrong)
		ink = pal.text
	}
	if disabled {
		button.Opacity(.5)
	}
	return button.Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(ink).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
	})
}

// canvasCardPress selects the card as the pointer goes down on it and drags
// the selection, as startNodeDrag; with the edge tool it picks the edge's
// ends, and a double click edits the card.
func (a *application) canvasCardPress(c *ui.Context, box ui.Element, board document.CanvasBoardInfo, card document.CanvasCard) {
	v := &a.home.view
	key := "card:" + card.ID
	if box.DoubleClicked() && v.tool == "" {
		if card.Type == "file" {
			view := a.boardFileView(board, card)
			if !view.missing {
				if card.Heading != (document.CanvasHeading{}) || (view.kind == "body" && view.openInTab) {
					a.openBoardFile(view.path, card)
				} else if view.editable {
					a.home.boardSelection, a.home.boardEdge = map[string]bool{card.ID: true}, ""
					a.beginCanvasEdit(board, card)
				}
			}
			v.press, v.drag = key, canvasDrag{}
			return
		}
		a.beginCanvasEdit(board, card)
		v.press, v.drag = key, canvasDrag{}
		return
	}
	if canvasHeld(box) {
		if v.press != key {
			v.press = key
			if v.editing != card.ID {
				a.finishCanvasEdit(board)
			}
			if v.tool == "edge" {
				a.connectBoardCard(board, card)
				v.drag = canvasDrag{}
				return
			}
			if v.tool != "" {
				v.drag = canvasDrag{}
				return
			}
			additive := c.Modifiers()&(ui.Shift|ui.Ctrl|ui.Super) != 0
			base := []string{card.ID}
			if a.home.boardSelection[card.ID] {
				base = base[:0]
				for id := range a.home.boardSelection {
					base = append(base, id)
				}
			}
			ids := map[string]bool{}
			for _, id := range base {
				ids[id] = true
				for _, item := range board.Cards {
					if item.ID == id && item.Type == "text" {
						maps.Copy(ids, threadDescendants(board.Cards, id))
					}
				}
			}
			for _, group := range board.Cards {
				if group.Type != "group" || !ids[group.ID] {
					continue
				}
				for _, item := range board.Cards {
					cx, cy := item.X+item.Width/2, item.Y+item.Height/2
					if item.Type != "group" && cx >= group.X && cx <= group.X+group.Width && cy >= group.Y && cy <= group.Y+group.Height {
						ids[item.ID] = true
					}
				}
			}
			a.selectBoardCard(card.ID, additive)
			v.drag = canvasDrag{kind: "node", ids: ids, start: v.pointer, primary: card.ID, canThread: card.Type == "text" && len(base) == 1}
		}
		if v.drag.kind == "node" {
			d := &v.drag
			d.dx, d.dy = (v.pointer.x-d.start.x)/v.zoom, (v.pointer.y-d.start.y)/v.zoom
			if math.Hypot(float64(v.pointer.x-d.start.x), float64(v.pointer.y-d.start.y)) >= 3 {
				d.moved = true
			}
			d.threadTarget = ""
			if d.canThread && d.moved {
				d.threadTarget = findThreadDropTarget(v.placedCards(board.Cards), d.primary, d.ids, v.world(v.pointer.x, v.pointer.y), threadDropMargin/v.zoom)
			}
		}
		return
	}
	if v.press == key {
		a.endCanvasDrag(board)
	}
}

// endCanvasDrag writes where the drag left the cards, as one step of history.
func (a *application) endCanvasDrag(board document.CanvasBoardInfo) {
	v := &a.home.view
	d := v.drag
	v.press, v.drag = "", canvasDrag{}
	if d.kind == "resize" && (d.dx != 0 || d.dy != 0) || d.kind == "node" && d.moved {
		v.drag = d
		after := v.placedCards(board.Cards)
		v.drag = canvasDrag{}
		status := "保存済み"
		if d.kind == "node" && d.canThread {
			// The drop: into the thread of the card under it; out of its
			// thread past the thread's margin; else back in its place there.
			var primary document.CanvasCard
			for _, card := range after {
				if card.ID == d.primary {
					primary = card
				}
			}
			release := v.world(v.pointer.x, v.pointer.y)
			switch {
			case d.threadTarget != "":
				after = attachToThread(after, d.primary, d.threadTarget)
				label := "カード"
				for _, card := range after {
					if card.ID == d.threadTarget {
						label = cmpOr(truncateRunes(strings.TrimSpace(card.Title), 24), truncateRunes(firstLine(card.Text), 24), "カード")
					}
				}
				status = "「" + label + "」のスレッドに追加しました"
			case primary.ThreadParent != "" && shouldDetachFromThread(after, d.primary, release, threadDetachMargin/v.zoom):
				after = detachFromThread(after, d.primary)
				status = "カードをスレッドから外しました"
			case primary.ThreadParent != "":
				after = attachToThread(after, d.primary, primary.ThreadParent)
				status = "カードをスレッド内に戻しました"
			}
		}
		if a.applyBoardChanges(board, threadChanges(board.Cards, after), nil, nil) {
			v.status = status
		}
	}
}

// placedCards are the cards where they show, moved or resized by the drag.
func (v *canvasViewState) placedCards(cards []document.CanvasCard) []document.CanvasCard {
	placed := make([]document.CanvasCard, len(cards))
	for i, card := range cards {
		placed[i] = v.placed(card)
	}
	return placed
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	return string(runes[:min(n, len(runes))])
}

// canvasCorners4 draws the four resize handles (canvasResizeHandle): L marks
// 8 DIPs long, 5 DIPs outside the corners, stronger while the card is
// selected or hovered.
func (a *application) canvasCorners4(c *ui.Context, pal canvasColors, box ui.Element, board document.CanvasBoardInfo, stored document.CanvasCard, selected, disabled bool) {
	v := &a.home.view
	card := v.placed(stored)
	opacity := float32(.46)
	if selected || box.Hovered() {
		opacity = .86
	}
	for _, corner := range []string{"nw", "ne", "sw", "se"} {
		west, north := corner[1] == 'w', corner[0] == 'n'
		x, y := card.X+card.Width-13, card.Y+card.Height-13
		if west {
			x = card.X - 5
		}
		if north {
			y = card.Y - 5
		}
		handle := ui.Box(c.Key("resize:"+stored.ID+":"+corner)).Absolute().Left(x).Top(y).Size(18, 18).Opacity(opacity).
			Draw(func(p *ui.Painter, r ui.Rect) {
				ox, oy := r.X+4, r.Y+4
				if !west {
					ox = r.X + r.W - 4 - 8
				}
				if !north {
					oy = r.Y + r.H - 4 - 8
				}
				hx, vy := ox, oy
				if !west {
					hx = ox + 7
				}
				if !north {
					vy = oy + 7
				}
				p.Fill(ui.Rect{X: ox, Y: vy, W: 8, H: 2}, pal.corner, 0)
				p.Fill(ui.Rect{X: hx, Y: oy, W: 2, H: 8}, pal.corner, 0)
			})
		if disabled {
			continue
		}
		if corner == "nw" || corner == "se" {
			handle.Cursor(ui.CursorResizeNWSE)
		} else {
			handle.Cursor(ui.CursorResizeNESW)
		}
		key := "resize:" + stored.ID
		if canvasHeld(handle) {
			if v.press != key {
				v.press = key
				a.finishCanvasEdit(board)
				a.home.boardSelection, a.home.boardEdge = map[string]bool{stored.ID: true}, ""
				v.drag = canvasDrag{kind: "resize", ids: map[string]bool{stored.ID: true}, corner: corner, start: v.pointer}
			}
			if d := &v.drag; d.corner == corner {
				d.dx, d.dy = (v.pointer.x-d.start.x)/v.zoom, (v.pointer.y-d.start.y)/v.zoom
			}
		} else if v.press == key && v.drag.corner == corner {
			a.endCanvasDrag(board)
		}
	}
}

func (a *application) canvasEdges(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo) {
	v := &a.home.view
	type drawn struct {
		curve    canvasCurve
		style    string
		label    string
		selected bool
	}
	var edges []drawn
	cards := map[string]document.CanvasCard{}
	for _, card := range board.Cards {
		cards[card.ID] = v.placed(card)
	}
	hidden := hiddenThreadCards(board.Cards)
	for _, edge := range board.Edges {
		from, to := cards[edge.FromNode], cards[edge.ToNode]
		if from.ID == "" || to.ID == "" || from.ID == to.ID || hidden[from.ID] || hidden[to.ID] {
			continue
		}
		edges = append(edges, drawn{canvasEdgeCurve(from, to, edge), canvasConnector(edge), edge.Label, a.home.boardEdge == edge.ID})
	}
	// threadPath: down the parent's left, then into the child's top left.
	var rails [][2]document.CanvasCard
	for _, child := range board.Cards {
		parent := cards[child.ThreadParent]
		if child.Type == "text" && parent.ID != "" && parent.Type == "text" && !hidden[child.ID] && !hidden[parent.ID] {
			rails = append(rails, [2]document.CanvasCard{parent, cards[child.ID]})
		}
	}
	if len(edges) == 0 && len(rails) == 0 {
		return
	}
	railInk := pal.accent.Mix(pal.borderStrong, .36)
	ui.Box(c.Key("edges")).Absolute().Left(0).Top(0).Size(6400, 4200).Draw(func(p *ui.Painter, r ui.Rect) {
		for _, rail := range rails {
			parent, child := rail[0], rail[1]
			x, startY := r.X+parent.X+14, r.Y+parent.Y+parent.Height
			endX, endY := r.X+child.X+4, r.Y+child.Y
			turnY := max(startY+8, endY-10)
			var path ui.Path
			path.MoveTo(x, startY).LineTo(x, turnY).QuadTo(x, endY, endX, endY)
			p.StrokePath(&path, 2.5, railInk)
		}
		for _, edge := range edges {
			k := edge.curve
			ink, width := pal.edge, float32(3)
			if edge.selected {
				ink, width = pal.accentStrong, 4
			}
			var path ui.Path
			path.MoveTo(r.X+k.start.x, r.Y+k.start.y).CubeTo(r.X+k.p1.x, r.Y+k.p1.y, r.X+k.p2.x, r.Y+k.p2.y, r.X+k.end.x, r.Y+k.end.y)
			if edge.style == "dashed" {
				path.Dash(0, 10, 8)
			}
			p.StrokePath(&path, width, ink)
			arrow := func(tip, control canvasPoint) {
				dx, dy := tip.x-control.x, tip.y-control.y
				length := float32(math.Hypot(float64(dx), float64(dy)))
				if length == 0 {
					return
				}
				ux, uy := dx/length, dy/length
				bx, by := tip.x-ux*14, tip.y-uy*14
				var head ui.Path
				head.MoveTo(r.X+bx-uy*5.5, r.Y+by+ux*5.5).LineTo(r.X+tip.x, r.Y+tip.y).LineTo(r.X+bx+uy*5.5, r.Y+by-ux*5.5)
				p.StrokePath(&head, width, ink)
			}
			if edge.style == "arrow" || edge.style == "bidirectional" {
				arrow(k.end, k.p2)
			}
			if edge.style == "bidirectional" {
				arrow(k.start, k.p1)
			}
			if edge.label != "" {
				x, y := r.X+k.mid.x-float32(len([]rune(edge.label)))*6.5, r.Y+k.mid.y-8-13
				for _, o := range [][2]float32{{-2, 0}, {2, 0}, {0, -2}, {0, 2}, {-1.5, -1.5}, {1.5, 1.5}, {-1.5, 1.5}, {1.5, -1.5}} {
					p.Text(x+o[0], y+o[1], edge.label, 13, pal.boardBg)
				}
				p.Text(x, y, edge.label, 13, pal.textSecondary)
			}
		}
	})
}

// canvasTools is the creation palette, centred 18 DIPs above the bottom, or
// 58 when the canvas is under 720 DIPs wide.
func (a *application) canvasTools(c *ui.Context, pal canvasColors, disabled bool) {
	v := &a.home.view
	bottom := float32(18)
	if v.width <= 720 {
		bottom = 58
	}
	tools := []struct{ value, icon, label, key string }{
		{"", "select", "選択", "V"}, {"text", "text", "カード", "C"}, {"group", "group", "グループ", "G"}, {"edge", "edge", "接続線", "E"},
	}
	ui.Row(c.Key("creation tools")).Absolute().Left(v.width/2-124).Bottom(bottom).Size(248, 50).Padding(4).Gap(2).
		AlignItems(ui.Center).Border(1, pal.toolbarBorder).Radius(10).Background(pal.toolbarBg.Alpha(.94)).
		Shadow(0, 16, 42, 0, pal.shadow).Label("作成ツール").Children(func() {
		for _, tool := range tools {
			active := v.tool == tool.value
			button := ui.ButtonBase(c.Key("tool:"+tool.label)).Label(tool.label).Tooltip(tool.label+" ("+tool.key+")").
				Size(58, 40).Radius(4).Disabled(disabled).AccessSelected(active)
			ink := pal.textSecondary
			switch {
			case active:
				button.Background(pal.accent).Shadow(0, 0, 0, 1, pal.accent.Alpha(.68))
				ink = pal.accentText
			case button.Hovered():
				button.Background(pal.controlHover)
				ink = pal.text
			}
			button.OnClick(func() { v.tool, a.home.boardFrom = tool.value, "" })
			button.Children(func() {
				ui.Column(c).Gap(3).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, canvasGlyphs[tool.icon]).Size(15, 15).TextColor(ink)
					ui.Text(c, tool.label).FontSize(11).TextColor(ink).SingleLine().Role(ui.RoleNone)
				})
			})
		}
	})
}

// canvasCorners shows the save status at the bottom left, and history and
// zoom at the bottom right.
func (a *application) canvasCorners(c *ui.Context, pal canvasColors, loaded bool) {
	v := &a.home.view
	ui.Row(c.Key("save status")).Absolute().Left(12).Bottom(10).Height(26).Padding(0, 11).Gap(6).AlignItems(ui.Center).
		Border(1, pal.toolbarBorder).Radius(999).Background(pal.toolbarBg.Alpha(.9)).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(pal.success)
		ui.Text(c, v.status).FontSize(11.5).TextColor(pal.textSecondary).SingleLine()
	})
	disabled := a.navigationDisabled() || !loaded
	ui.Row(c.Key("zoom controls")).Absolute().Right(12).Bottom(10).Height(38).Padding(3).Gap(2).AlignItems(ui.Center).
		Border(1, pal.toolbarBorder).Radius(4).Background(pal.inspectorBg).Shadow(0, 10, 26, 0, pal.shadow).Children(func() {
		boardBarButton(c, "元に戻す", "undo", "", disabled || len(a.home.boardUndo) == 0, false).Tooltip("元に戻す (Ctrl+Z)").
			OnClick(func() { a.stepBoardHistory(false) })
		boardBarButton(c, "やり直す", "redo", "", disabled || len(a.home.boardRedo) == 0, false).Tooltip("やり直す (Ctrl+Y)").
			OnClick(func() { a.stepBoardHistory(true) })
		boardBarDivider(c, "divider zoom")
		center := canvasPoint{v.width / 2, v.height / 2}
		boardBarButton(c, "縮小", "", "-", disabled, false).OnClick(func() { v.zoomTo(v.zoom-.1, center) })
		boardBarButton(c, "100%に戻す", "", fmt.Sprintf("%d%%", int(math.Round(float64(v.zoom*100)))), disabled, false).
			MinWidth(44).OnClick(func() { v.zoomTo(1, center) })
		boardBarButton(c, "拡大", "", "+", disabled, false).OnClick(func() { v.zoomTo(v.zoom+.1, center) })
	})
}

// canvasVisibleCards returns the cards currently drawn on the board.
func canvasVisibleCards(cards []document.CanvasCard) []document.CanvasCard {
	hidden := hiddenThreadCards(cards)
	out := make([]document.CanvasCard, 0, len(cards))
	for _, card := range cards {
		if hidden[card.ID] || (card.Type == "reference" && card.Scope == "global") {
			continue
		}
		out = append(out, card)
	}
	return out
}

// canvasNeedsInitialFit reports whether the default pan (180, 120) leaves the
// board's cards clipped off the top/left edge or outside the visible viewport.
func (a *application) canvasNeedsInitialFit() bool {
	v := &a.home.view
	board := a.home.board
	if board == nil || v.width <= 0 || v.height <= 0 {
		return false
	}
	cards := canvasVisibleCards(board.Cards)
	if len(cards) == 0 {
		return false
	}
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	anyVisible := false
	for _, card := range cards {
		minX, minY = min(minX, card.X), min(minY, card.Y)
		maxX, maxY = max(maxX, card.X+card.Width), max(maxY, card.Y+card.Height)
		sx, sy := card.X*v.zoom+v.pan.x, card.Y*v.zoom+v.pan.y
		if sx >= 0 && sy >= 0 && sx+card.Width*v.zoom <= v.width && sy+card.Height*v.zoom <= v.height {
			anyVisible = true
		}
	}
	if minX*v.zoom+v.pan.x < 0 || minY*v.zoom+v.pan.y < 0 {
		return true
	}
	if !anyVisible && (minX*v.zoom+v.pan.x > v.width-60 || minY*v.zoom+v.pan.y > v.height-60 || maxX*v.zoom+v.pan.x < 60 || maxY*v.zoom+v.pan.y < 60) {
		return true
	}
	return false
}

// fitCanvas shows every card with 70 DIPs around them, at 100% at most.
func (a *application) fitCanvas() {
	v := &a.home.view
	board := a.home.board
	if board == nil || v.width == 0 {
		v.pan, v.zoom = canvasPoint{180, 120}, 1
		return
	}
	cards := canvasVisibleCards(board.Cards)
	if len(cards) == 0 {
		v.pan, v.zoom = canvasPoint{180, 120}, 1
		return
	}
	minX, minY := float32(math.Inf(1)), float32(math.Inf(1))
	maxX, maxY := float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, card := range cards {
		minX, minY = min(minX, card.X), min(minY, card.Y)
		maxX, maxY = max(maxX, card.X+card.Width), max(maxY, card.Y+card.Height)
	}
	minX, minY, maxX, maxY = minX-70, minY-70, maxX+70, maxY+70
	v.zoom = min(canvasMaxZoom, max(canvasMinZoom, min(v.width/(maxX-minX), v.height/(maxY-minY), 1)))
	v.pan = canvasPoint{v.width/2 - (minX+maxX)/2*v.zoom, v.height/2 - (minY+maxY)/2*v.zoom}
}

// canvasFloatingBar is canvasFloatingBar: centred 52 DIPs above the
// selection's top, or the selected edge's midpoint, in the viewport, kept
// 170 DIPs inside its sides and 10 below its top; hidden during a marquee.
func (a *application) canvasFloatingBar(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo) {
	v := &a.home.view
	if v.press == "bg" && v.drag.kind == "marquee" {
		return
	}
	var selected []document.CanvasCard
	for _, card := range board.Cards {
		if a.home.boardSelection[card.ID] {
			selected = append(selected, v.placed(card))
		}
	}
	var edge document.CanvasEdge
	var anchor canvasPoint
	switch {
	case len(selected) > 0:
		left, top, right := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1))
		for _, card := range selected {
			left, top, right = min(left, card.X), min(top, card.Y), max(right, card.X+card.Width)
		}
		anchor = canvasPoint{(left + right) / 2, top}
	case a.home.boardEdge != "":
		for _, candidate := range board.Edges {
			if curve, ok := canvasEdgeCurveOf(board, candidate); ok && candidate.ID == a.home.boardEdge {
				edge, anchor = candidate, curve.mid
			}
		}
		if edge.ID == "" {
			return
		}
	default:
		v.styleOpen = false
		return
	}
	var items []float32
	if edge.ID != "" {
		for _, connector := range boardConnectors {
			items = append(items, max(32, float32(len([]rune(connector.label)))*12+8))
		}
		items = append(items, 110, 7, 32)
	} else {
		items = append(items, 32, 32)
		if len(selected) == 1 {
			items = append(items, 32)
		}
		items = append(items, 7, 32, 32, 7, 32)
	}
	barWidth := float32(10 + 3*(len(items)-1))
	for _, item := range items {
		barWidth += item
	}
	sx, sy := anchor.x*v.zoom+v.pan.x, anchor.y*v.zoom+v.pan.y
	center := min(max(sx, 170), max(170, v.width-170))
	bar := ui.Row(c.Key("floating bar")).Absolute().Left(center-barWidth/2).Top(max(10, sy-52)).
		Size(barWidth, 40).Padding(4).Gap(3).AlignItems(ui.Center).Background(pal.inspectorBg).Border(1, pal.toolbarBorder).Radius(4).
		Shadow(0, 14, 34, 0, pal.shadow).Label("選択の操作")
	bar.Children(func() {
		if edge.ID != "" {
			a.boardEdgeBar(c, board, edge)
			return
		}
		var stored []document.CanvasCard
		for _, card := range board.Cards {
			if a.home.boardSelection[card.ID] {
				stored = append(stored, card)
			}
		}
		styled := canvasStyleTargets(board, a.home.boardSelection)
		style := boardBarButton(c, "表示設定", "style", "", len(styled) == 0, v.styleOpen).OnClick(func() { v.styleOpen = !v.styleOpen })
		style.Expanded(v.styleOpen)
		a.boardCardBar(c, board, stored)
	})
	if edge.ID == "" && v.styleOpen {
		if styled := canvasStyleTargets(board, a.home.boardSelection); len(styled) > 0 {
			a.canvasStylePopover(c, pal, board, styled, len(selected) == 1 && selected[0].Type == "text", center-130, max(10, sy-52)+50)
		}
	}
}

// canvasStyleTargets are the text cards the display settings change: those
// selected and those inside selected groups, as selectedTextNodesForStyle.
func canvasStyleTargets(board document.CanvasBoardInfo, selection map[string]bool) []document.CanvasCard {
	var targets []document.CanvasCard
	for _, card := range board.Cards {
		if card.Type != "text" {
			continue
		}
		inside := selection[card.ID]
		cx, cy := card.X+card.Width/2, card.Y+card.Height/2
		for _, group := range board.Cards {
			if group.Type == "group" && selection[group.ID] && cx >= group.X && cx <= group.X+group.Width && cy >= group.Y && cy <= group.Y+group.Height {
				inside = true
			}
		}
		if inside {
			targets = append(targets, card)
		}
	}
	return targets
}

// canvasStylePopover is canvasStylePopover: 260 DIPs wide, 10 below the bar.
func (a *application) canvasStylePopover(c *ui.Context, pal canvasColors, board document.CanvasBoardInfo, targets []document.CanvasCard, single bool, x, y float32) {
	v := &a.home.view
	owner := a.canvasOwner()
	shared := func(get func(document.CanvasCard) string) (string, bool) {
		first := get(targets[0])
		for _, card := range targets[1:] {
			if get(card) != first {
				return "", false
			}
		}
		return first, true
	}
	color, sameColor := shared(func(card document.CanvasCard) string { return card.Color })
	mode, sameMode := shared(func(card document.CanvasCard) string {
		if card.WritingMode == "" && owner.settings.canvasVertical || card.WritingMode == "vertical-rl" {
			return "vertical-rl"
		}
		return "horizontal-tb"
	})
	font, sameFont := shared(func(card document.CanvasCard) string {
		if card.FontSource == "" && owner.settings.canvasEditorFont || card.FontSource == "editor" {
			return "editor"
		}
		return "ui"
	})
	update := func(change func(*document.CanvasCard)) {
		var changes []document.CanvasCardChange
		for _, card := range targets {
			next := card
			change(&next)
			if next != card {
				changes = append(changes, document.CanvasCardChange{Before: card, After: next})
			}
		}
		if len(changes) > 0 {
			a.applyBoardChanges(board, changes, nil, nil)
		}
	}
	choice := func(label string, active bool, width float32) ui.Element {
		button := ui.ButtonBase(c.Key("style:"+label)).Label(label).Height(32).Width(width).Radius(5).AccessSelected(active).
			Border(1, pal.toolbarBorder).Background(pal.toolbarControl)
		ink := pal.textSecondary
		switch {
		case active:
			button.Border(1, pal.accent).Background(pal.accent)
			ink = pal.accentText
		case button.Hovered():
			button.Background(pal.controlHover)
			ink = pal.text
		}
		return button.Children(func() { ui.Text(c, label).FontSize(12).TextColor(ink).Role(ui.RoleNone) })
	}
	section := func(label string, body func()) {
		ui.Column(c.Key("section:" + label)).FillWidth().Gap(6).Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(700).TextColor(pal.textSecondary)
			body()
		})
	}
	ui.Column(c.Key("style popover")).Absolute().Left(x).Top(y).Width(260).Padding(12).Gap(10).Label("表示設定").
		Background(pal.inspectorBg).Border(1, pal.toolbarBorder).Radius(4).Shadow(0, 18, 42, 0, pal.shadow).Children(func() {
		ui.Text(c, "表示設定").FontSize(13).FontWeight(720).TextColor(pal.text).Role(ui.RoleHeading)
		ui.Text(c, fmt.Sprintf("%d枚のカードに適用", len(targets))).FontSize(12).TextColor(pal.textSecondary)
		if single {
			card := targets[0]
			section("タイトル", func() {
				input := ui.TextInput(c.Key("style title:"+card.ID), &v.styleTitle).Label("選択カードのタイトル").Placeholder("タイトルを追加").
					FillWidth().Height(32).FontSize(12).Border(1, pal.toolbarBorder).Radius(5).Background(pal.toolbarControl)
				if input.Focused() {
					input.Border(1, pal.accent)
				}
				save := func() {
					if v.styleTitle != card.Title {
						update(func(next *document.CanvasCard) { next.Title = v.styleTitle })
					}
				}
				input.OnSubmit(save)
				if input.FocusLeft() {
					save()
				} else if !input.Focused() {
					v.styleTitle = card.Title
				}
			})
		}
		section("カード色", func() {
			ui.Row(c.Key("colors")).FillWidth().Gap(5).Children(func() {
				for _, entry := range []struct{ value, label string }{{"", "標準"}, {"1", "赤"}, {"2", "橙"}, {"3", "黄"}, {"4", "緑"}, {"5", "青"}, {"6", "紫"}} {
					active := sameColor && color == entry.value
					button := ui.ButtonBase(c.Key("color:"+entry.label)).Label("カード色: "+entry.label).Tooltip(entry.label).Height(30).Grow(1).
						MinWidth(0).Radius(5).AccessSelected(active).Border(1, pal.toolbarBorder).Background(pal.toolbarControl)
					if active {
						button.Border(1, pal.accent).Background(pal.controlHover).Shadow(0, 0, 0, 2, pal.focusRing)
					}
					button.OnClick(func() { update(func(next *document.CanvasCard) { next.Color = entry.value }) })
					tint, ok := canvasCardColor(entry.value)
					button.Children(func() {
						ui.Box(c).Size(15, 15).Radius(8).Border(1, pal.borderStrong.Alpha(.8)).Background(pal.nodeBg).Draw(func(p *ui.Painter, r ui.Rect) {
							if ok {
								p.Fill(r, tint, 7.5)
								return
							}
							p.Line(r.X+3, r.Y+r.H-3, r.X+r.W-3, r.Y+3, 1.2, pal.textSecondary)
						})
					})
				}
			})
		})
		section("書字方向", func() {
			ui.Row(c.Key("modes")).FillWidth().Gap(6).Children(func() {
				choice("横書き", sameMode && mode == "horizontal-tb", 115).OnClick(func() {
					update(func(next *document.CanvasCard) { next.WritingMode = "horizontal-tb" })
				})
				choice("縦書き", sameMode && mode == "vertical-rl", 115).OnClick(func() {
					update(func(next *document.CanvasCard) { next.WritingMode = "vertical-rl" })
				})
			})
		})
		section("フォント", func() {
			ui.Row(c.Key("fonts")).FillWidth().Gap(6).Children(func() {
				choice("UI", sameFont && font == "ui", 115).OnClick(func() { update(func(next *document.CanvasCard) { next.FontSource = "ui" }) })
				choice("本文", sameFont && font == "editor", 115).OnClick(func() { update(func(next *document.CanvasCard) { next.FontSource = "editor" }) })
			})
		})
	})
}
