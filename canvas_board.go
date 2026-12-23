package main

import (
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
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
	canvasBg, toolbarBg, toolbarBorder, toolbarControl, controlHover mygostyle.Color
	boardBg, gridMinor, gridMajor, titleBg                           mygostyle.Color
	nodeBg, nodeBgActive, nodeBorder, text, textSecondary            mygostyle.Color
	groupBg, groupBorder, groupText, inspectorBg, focusRing          mygostyle.Color
	shadow, accent, accentStrong, accentText, edge, success, corner  mygostyle.Color
	borderSubtle, borderStrong, refBg, refPreviewBg                  mygostyle.Color
}

func canvasPalette(def themeDefinition) canvasColors {
	hex := func(value, fallback string) mygostyle.Color { return mygostyle.Hex(cmpOr(value, fallback)) }
	// color-mix(in srgb, a p%, b) is a.Mix(b, 1-p).
	mix := func(a mygostyle.Color, p float32, b mygostyle.Color) mygostyle.Color { return a.Mix(b, 1-p) }
	bgRoot, bgPrimary := hex(def.status, def.bg), hex(def.bg, "#ffffff")
	bgSecondary, bgPanel := hex(def.tabs, def.bg), hex(def.surface, def.bg)
	boardBg := mix(bgRoot, .86, bgSecondary)
	if isDefaultFolioTheme(def.id) {
		// The board is white like the manuscript; the shell blue stays outside it.
		bgRoot = mygostyle.Hex(defaultFolioCanvasBg)
		boardBg = mygostyle.Hex("#ffffff")
	}
	panelStrong := hex(def.surfaceHover, def.surface)
	borderSubtle, borderStrong := hex(def.border, "#dce1e8"), hex(def.scrollbar, def.border)
	text, muted := hex(def.text, "#172033"), hex(def.textMuted, def.text)
	textSecondary := text.Mix(muted, .44)
	accent := hex(def.accent, "#193a5a")
	accentStrong := accent.Mix(mygostyle.Hex("#000000"), .22)
	if def.dark {
		accentStrong = accent.Mix(mygostyle.Hex("#ffffff"), .5)
	}
	accentSoft := accent.Alpha(.1).Over(bgPanel)
	return canvasColors{
		canvasBg:       mix(bgRoot, .94, mygostyle.Hex("#05070a")),
		toolbarBg:      mix(bgPanel, .90, bgRoot),
		toolbarBorder:  borderSubtle.Alpha(.78),
		toolbarControl: mix(panelStrong, .82, bgRoot),
		controlHover:   mix(accentSoft, .68, panelStrong),
		boardBg:        boardBg,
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
		shadow:         mygostyle.Hex("#000000").Alpha(.24),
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
	cameraSig          *ui.Signal[uint64]
	dragSig            *ui.Signal[uint64]
	selSig             *ui.Signal[uint64]
	portEl             ui.Element
	edgesEl            ui.Element
	lastClickTarget    string
	lastClickAt        time.Time
	lastClickPos       canvasPoint
}

func (v *canvasViewState) ensureSignals() {
	if v.cameraSig == nil {
		v.cameraSig = ui.NewSignal(uint64(0))
	}
	if v.dragSig == nil {
		v.dragSig = ui.NewSignal(uint64(0))
	}
	if v.selSig == nil {
		v.selSig = ui.NewSignal(uint64(0))
	}
}

func (v *canvasViewState) resetSignals() {
	v.cameraSig = nil
	v.dragSig = nil
	v.selSig = nil
	v.portEl = ui.Element{}
	v.edgesEl = ui.Element{}
}

func (v *canvasViewState) syncCamera() {
	bumpSig(v.cameraSig)
}

func (v *canvasViewState) bumpDrag() {
	bumpSig(v.dragSig)
	if v.edgesEl.Valid() {
		v.edgesEl.Repaint()
	}
}

func (v *canvasViewState) bumpSelection() {
	bumpSig(v.selSig)
	if v.edgesEl.Valid() {
		v.edgesEl.Repaint()
	}
}

func (v *canvasViewState) portPoint(win ui.Point) canvasPoint {
	if v.portEl.Valid() {
		pb := v.portEl.LayoutBounds()
		return canvasPoint{win.X - pb.X, win.Y - pb.Y}
	}
	return canvasPoint{win.X, win.Y}
}

func (v *canvasViewState) isDoubleClick(c *ui.Context, target string, pos canvasPoint, clicks int) bool {
	now := c.Now()
	if clicks == 2 || (clicks <= 1 && target != "" && target == v.lastClickTarget &&
		now.Sub(v.lastClickAt) <= 450*time.Millisecond &&
		math.Hypot(float64(pos.x-v.lastClickPos.x), float64(pos.y-v.lastClickPos.y)) <= 6) {
		v.lastClickTarget = ""
		return true
	}
	v.lastClickTarget, v.lastClickAt, v.lastClickPos = target, now, pos
	return false
}

// canvasDrag is a drag in progress: the cards it moves or resizes show where
// they go, and the board is written once, as the pointer lets go.
type canvasDrag struct {
	kind       string // "pan", "node", "resize", "marquee" or "connect"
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
	// connect port drag state (kind == "connect").
	fromID, fromSide string
	toID, toSide     string
	worldEnd         canvasPoint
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
	v.syncCamera()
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
func (a *application) boardCanvas(detached bool) {
	a.ensureSignals()
	v := &a.home.view
	v.ensureSignals()
	ui.Column().Key("canvas").Style(
		mygostyle.Grow(1), mygostyle.Width(mygostyle.Fill), mygostyle.MinHeight(0),
		mygostyle.Dynamic(func() mygostyle.Attr {
			_ = a.ui.app.Get()
			return mygostyle.Background(a.canvasColors().canvasBg)
		}),
	).Children(func() {
		ui.Dynamic(func() {
			_ = a.ui.app.Get()
			_ = a.ui.screen.Get()
			if board := a.home.board; board != nil && v.path != board.Path {
				oldCam, oldDrag, oldSel := v.cameraSig, v.dragSig, v.selSig
				*v = canvasViewState{
					path: board.Path, pan: canvasPoint{180, 120}, zoom: 1,
					status: "保存済み", pendingFit: true,
					cameraSig: oldCam, dragSig: oldDrag, selSig: oldSel,
				}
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
			v.ensureSignals()
			pal := a.canvasColors()
			a.canvasTopbar(pal, detached)
			a.canvasViewport(pal)
			a.canvasModals(pal)
		})
	})
}

func canvasIconButton(pal canvasColors, label, icon string, width, height float32, disabled bool) ui.Element {
	attrs := []mygostyle.Attr{
		mygostyle.Width(width), mygostyle.Height(height),
		mygostyle.NoShrink(true), buttonRadius(4),
		mygostyle.TextColor(pal.textSecondary),
	}
	if !disabled {
		attrs = append(attrs,
			mygostyle.Hover(mygostyle.Background(pal.controlHover), mygostyle.TextColor(pal.text)),
			mygostyle.Focused(mygostyle.Background(pal.controlHover), mygostyle.TextColor(pal.text)),
		)
	} else {
		attrs = append(attrs, mygostyle.Opacity(float32(.4)))
	}
	button := ui.ButtonBase().Key(label).Label(label).Tooltip(label).Style(attrs...).Disabled(disabled)
	return button.Children(func() {
		ui.Icon(canvasGlyphs[icon]).Style(mygostyle.Width(16), mygostyle.Height(16))
	})
}

func (a *application) canvasTopbar(pal canvasColors, detached bool) {
	v := &a.home.view
	board := a.home.board
	disabled := a.navigationDisabled()
	ui.Row().Key("canvas topbar").Style(mygostyle.Height(58), mygostyle.NoShrink(true), mygostyle.Width(mygostyle.Fill), mygostyle.Padding(0, 16), mygostyle.Gap(10), mygostyle.Align(mygostyle.Center), mygostyle.Background(pal.toolbarBg), mygostyle.BorderColor(pal.toolbarBorder), mygostyle.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Key("board cluster").Style(mygostyle.Height(42), mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(220), mygostyle.MaxWidth(410), mygostyle.Padding(3, 3, 3, 6), mygostyle.Gap(4), mygostyle.Align(mygostyle.Center), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.toolbarBorder), mygostyle.Radius(4), mygostyle.Background(pal.toolbarControl)).Children(func() {
			a.canvasBoardTitle(pal, disabled)
			canvasIconButton(pal, "ボード名を変更", "edit", 34, 34, disabled || board == nil).OnClick(func() {
				v.modal, v.modalDraft, v.focusEdit = "rename", board.Name, true
				a.bumpScreen()
			})
			canvasIconButton(pal, "ボードを作成", "plus", 34, 34, disabled).OnClick(a.createIdeaBoard)
			canvasIconButton(pal, "キャンバスボードのゴミ箱を開く", "trash", 34, 34, disabled).Tooltip("ゴミ箱").OnClick(func() {
				v.modal, v.boardMenu = "trash", false
				a.home.trashedBoards = document.TrashedCanvasBoards(a.project.Path)
				a.bumpScreen()
			})
		})
		ui.Row().Key("topbar right").Style(mygostyle.MarginStart(mygostyle.AutoMargin), mygostyle.Gap(10), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
			canvasIconButton(pal, "ファイル・見出しを開く", "reference", 34, 42, disabled).OnClick(func() {
				if detached {
					a.home.boardOutline = !a.home.boardOutline
					a.bumpScreen()
					return
				}
				a.openPanel(&a.panels.outline)
			})
			a.canvasInsertButton(pal, detached, disabled)
			canvasIconButton(pal, "全体を表示", "fit", 34, 42, board == nil).OnClick(a.fitCanvas)
			if detached {
				canvasIconButton(pal, "メイン画面に戻す", "window", 34, 42, false).OnClick(a.attachBoard)
			} else if a.window != nil {
				canvasIconButton(pal, "別ウィンドウで開く", "window", 34, 42, disabled || board == nil).OnClick(a.detachBoard)
			}
			help := canvasIconButton(pal, "操作ヘルプ", "help", 34, 42, false).Expanded(v.help).OnClick(func() {
				v.help = !v.help
				a.bumpScreen()
			})
			if v.help {
				help.Style(mygostyle.Background(pal.controlHover))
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
	"接続線: カード四辺の丸をドラッグ、または接続線ツール (E) で元のカード、先のカードの順にクリック",
	"範囲選択: Shift / Ctrl を押しながら余白をドラッグ",
	"追加選択: Shift / Ctrl を押しながらクリック",
	"パン: 余白をドラッグ",
	"ズーム: ホイール（カーソル位置を中心に拡縮）",
	"取り消し: Ctrl+Z ／ やり直し: Ctrl+Y",
	"選択中の操作: カード上部のツールバーから表示設定・複製・送る（投稿／原稿）・削除",
}

func (a *application) canvasViewport(pal canvasColors) {
	c := ui.Current()
	v := &a.home.view
	board := a.home.board
	disabled := a.navigationDisabled()
	port := ui.Box().Key("canvas viewport").Style(
		mygostyle.Grow(1), mygostyle.Width(mygostyle.Fill), mygostyle.MinHeight(0), mygostyle.Overflow(mygostyle.Clip),
		mygostyle.Dynamic(func() mygostyle.Attr {
			_ = v.dragSig.Get()
			switch {
			case v.tool != "":
				return mygostyle.Cursor(mygostyle.CursorCrosshair)
			case v.press == "bg" && v.drag.kind == "pan":
				return mygostyle.Cursor(mygostyle.CursorGrabbing)
			default:
				return mygostyle.Cursor(mygostyle.CursorGrab)
			}
		}),
	).Label("キャンバス")
	v.portEl = port
	if bounds := port.LayoutBounds(); bounds.W > 0 && bounds.H > 0 {
		v.width, v.height = bounds.W, bounds.H
	} else if v.width <= 0 || v.height <= 0 {
		if sz := c.Size().Peek(); sz.Width > 0 && sz.Height > 0 {
			v.width = sz.Width
			v.height = max(1, sz.Height-topbarHeight-a.footerHeight()-58)
		}
	}
	if v.pendingFit && v.width > 0 && v.height > 0 {
		v.pendingFit = false
		if a.home.boardSelected == "" && a.canvasNeedsInitialFit() {
			a.fitCanvasState()
		}
	}
	if board != nil && a.home.boardSelected != "" && v.width > 0 && v.height > 0 {
		for _, card := range board.Cards {
			if card.ID == a.home.boardSelected {
				a.home.boardSelection, a.home.boardSelected = map[string]bool{card.ID: true}, ""
				v.pan = canvasPoint{v.width/2 - (card.X+card.Width/2)*v.zoom, v.height/2 - (card.Y+card.Height/2)*v.zoom}
				break
			}
		}
	}
	portSize := port.Size()
	ui.Watch(portSize.Get, func(sz, _ ui.Size) {
		if sz.Width <= 0 || sz.Height <= 0 {
			return
		}
		v.width, v.height = sz.Width, sz.Height
		if v.pendingFit {
			v.pendingFit = false
			if a.home.boardSelected == "" && a.canvasNeedsInitialFit() {
				a.fitCanvas()
				return
			}
		}
		if a.home.boardSelected != "" && a.home.board != nil {
			for _, card := range a.home.board.Cards {
				if card.ID == a.home.boardSelected {
					a.home.boardSelection, a.home.boardSelected = map[string]bool{card.ID: true}, ""
					v.pan = canvasPoint{v.width/2 - (card.X+card.Width/2)*v.zoom, v.height/2 - (card.Y+card.Height/2)*v.zoom}
					v.bumpSelection()
					break
				}
			}
		}
		v.syncCamera()
	})
	port.Draw(func(p *ui.Painter, r ui.Rect) {
		if scale := p.Scale(); scale != v.deviceScale {
			v.deviceScale = scale
			c.Post(func() { v.syncCamera() })
		}
		p.Fill(r, pal.boardBg, 0)
		lines := func(step float32, color mygostyle.Color) {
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
		port.Children(func() { a.canvasCorners(pal, false) })
		return
	}
	current := *board
	posts := map[string]document.Post{}
	for _, post := range a.ideas.posts {
		posts[post.ID] = post
	}
	if !disabled {
		a.canvasWheel(port)
		a.canvasBackground(port)
		a.canvasDrops(port)
		a.canvasKeys()
	}
	port.Children(func() {
		// At 100% the cards are laid out as any element is, so their text is
		// drawn on the screen's pixels: MyGo places the glyphs under a
		// transform through it, and a pan between pixels blurred them. Other
		// zooms scale, moved by whole pixels.
		world := ui.Box().Key("canvas world").Style(
			mygostyle.Position(mygostyle.Absolute),
			mygostyle.Width(6400), mygostyle.Height(4200),
			mygostyle.Dynamic(func() mygostyle.Attr {
				_ = v.cameraSig.Get()
				pan := v.shownPan()
				if v.zoom == 1 {
					return mygostyle.Of(mygostyle.Left(pan.x), mygostyle.Top(pan.y), mygostyle.Pose(mygostyle.Transform{}))
				}
				return mygostyle.Of(
					mygostyle.Left(0), mygostyle.Top(0),
					mygostyle.Pose(mygostyle.Transform{
						X: pan.x, Y: pan.y, Scale: v.zoom,
						OriginX: mygostyle.Frac(0), OriginY: mygostyle.Frac(0),
					}),
				)
			}),
		)
		world.Children(func() {
			for _, card := range current.Cards {
				if card.Type == "group" {
					a.canvasCard(pal, current, card, document.Post{}, disabled)
				}
			}
			a.canvasEdges(pal)
			hidden := hiddenThreadCards(current.Cards)
			for _, card := range current.Cards {
				if card.Type == "group" || hidden[card.ID] || (card.Type == "reference" && card.Scope == "global") {
					continue
				}
				a.canvasCard(pal, current, card, posts[card.Post], disabled)
			}
			a.canvasThreadMarks(pal, current, hidden, disabled)
			ui.Show(func() bool {
				_ = v.dragSig.Get()
				return v.press == "bg" && v.drag.kind == "marquee"
			}, func() {
				ui.Box().Key("marquee").Style(
					mygostyle.Position(mygostyle.Absolute),
					mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.accent),
					mygostyle.Background(pal.accent.Alpha(.12)),
					mygostyle.Dynamic(func() mygostyle.Attr {
						_ = v.dragSig.Get()
						_ = v.cameraSig.Get()
						start, end := v.world(v.drag.start.x, v.drag.start.y), v.world(v.drag.end.x, v.drag.end.y)
						return mygostyle.Of(
							mygostyle.Left(min(start.x, end.x)),
							mygostyle.Top(min(start.y, end.y)),
							mygostyle.Width(max(1, float32(math.Abs(float64(end.x-start.x))))),
							mygostyle.Height(max(1, float32(math.Abs(float64(end.y-start.y))))),
						)
					}),
				).Label("範囲選択")
			})
			if len(current.Cards) == 0 {
				ui.Text("余白をダブルクリックしてカードを作成できます").Key("empty hint").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(420), mygostyle.Top(300), mygostyle.Padding(10, 12), mygostyle.FontSize(13), mygostyle.TextColor(pal.textSecondary), mygostyle.Background(pal.nodeBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.borderSubtle), mygostyle.Radius(4))
			}
		})
		v.pruneCardEditors()
		if !disabled {
			ui.Show(func() bool {
				_ = v.dragSig.Get()
				return !(v.press == "bg" && v.drag.kind == "marquee")
			}, func() {
				ui.Dynamic(func() {
					_ = v.selSig.Get()
					if a.home.board != nil {
						a.canvasFloatingBar(pal, *a.home.board)
					}
				})
			})
		}
		a.canvasTools(pal, disabled)
		a.canvasCorners(pal, true)
		if v.help {
			ui.Column().Key("canvas help").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(16), mygostyle.Top(8), mygostyle.Width(360), mygostyle.Padding(14, 16), mygostyle.Gap(6), mygostyle.Background(pal.inspectorBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.toolbarBorder), mygostyle.Radius(4), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: 0, Color: pal.shadow})).
				Label("ボードの操作").Children(func() {
				ui.Text("ボードの操作").Style(mygostyle.FontSize(13), mygostyle.FontWeight(700), mygostyle.TextColor(pal.text))
				for _, line := range canvasHelpLines {
					ui.Text("・"+line).Key(line).Style(mygostyle.FontSize(12), mygostyle.TextColor(pal.textSecondary), mygostyle.Width(mygostyle.Fill), mygostyle.LineHeight(1.45))
				}
			})
		}
	})
}

// canvasWheel zooms around the pointer, as handleWheel: the wheel over a
// card's text scrolls the text instead, unless Ctrl is held.
func (a *application) canvasWheel(port ui.Element) {
	v := &a.home.view
	port.OnScroll(func(ev ui.ScrollEvent) bool {
		board := a.home.board
		if board == nil || a.navigationDisabled() {
			return false
		}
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
	})
	port.OnPinch(func(ev ui.Pinch) {
		if a.home.board == nil || a.navigationDisabled() {
			return
		}
		v.zoomTo(v.zoom*ev.Scale, canvasPoint{ev.X, ev.Y})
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

func (a *application) canvasBackground(port ui.Element) {
	c := ui.Current()
	v := &a.home.view
	port.OnPointerMove(func(x, y float32) {
		v.pointer = canvasPoint{x, y}
	})
	port.OnPointer(func(ev ui.PointerEvent) {
		boardPtr := a.home.board
		if boardPtr == nil || a.navigationDisabled() {
			return
		}
		board := *boardPtr
		v.pointer = canvasPoint{ev.X, ev.Y}
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if v.tool == "" && v.isDoubleClick(c, "bg", canvasPoint{ev.X, ev.Y}, ev.Clicks) {
				a.createCanvasCard(board, "text", v.world(ev.X, ev.Y))
				v.press, v.drag = "bg-done", canvasDrag{}
				v.bumpDrag()
				return
			}
			v.press = "bg"
			a.finishCanvasEdit(board)
			if a.home.board != nil {
				board = *a.home.board
			}
			at := v.world(ev.X, ev.Y)
			switch v.tool {
			case "text", "group":
				a.createCanvasCard(board, v.tool, at)
				v.tool, v.press = "", "bg-done"
				a.bumpScreen()
				return
			case "edge":
				a.home.boardFrom, v.press = "", "bg-done"
				a.bumpScreen()
				return
			}
			for _, edge := range board.Edges {
				if curve, ok := canvasEdgeCurveOf(board, edge); ok && curve.distance(at) <= 8/v.zoom {
					a.home.boardSelection, a.home.boardEdge, a.home.boardEdgeDraft = nil, edge.ID, edge.Label
					v.styleOpen = false
					v.press = "bg-done"
					v.bumpSelection()
					return
				}
			}
			if ev.Mods&(ui.Shift|ui.Ctrl|ui.Super) != 0 {
				v.drag = canvasDrag{kind: "marquee", start: canvasPoint{ev.X, ev.Y}, end: canvasPoint{ev.X, ev.Y}, base: maps.Clone(a.home.boardSelection)}
			} else {
				v.drag = canvasDrag{kind: "pan", start: canvasPoint{ev.X, ev.Y}, pan: v.pan}
			}
			v.bumpDrag()
		case ui.PointerMove:
			if v.press != "bg" {
				return
			}
			d := &v.drag
			d.end = canvasPoint{ev.X, ev.Y}
			if math.Hypot(float64(ev.X-d.start.x), float64(ev.Y-d.start.y)) >= 3 {
				d.moved = true
				v.lastClickTarget = ""
			}
			if d.kind == "pan" {
				v.pan = canvasPoint{d.pan.x + ev.X - d.start.x, d.pan.y + ev.Y - d.start.y}
				v.syncCamera()
			} else if d.kind == "marquee" {
				v.bumpDrag()
			}
		case ui.PointerRelease, ui.PointerCancel:
			switch v.press {
			case "bg":
				d := v.drag
				v.press, v.drag = "", canvasDrag{}
				v.bumpDrag()
				if ev.Kind == ui.PointerCancel {
					return
				}
				if d.kind == "pan" && !d.moved {
					a.home.boardSelection, a.home.boardEdge = nil, ""
					v.styleOpen = false
					v.bumpSelection()
				}
				if d.kind == "marquee" {
					start, end := v.world(d.start.x, d.start.y), v.world(d.end.x, d.end.y)
					a.finishCanvasMarquee(board, min(start.x, end.x), min(start.y, end.y), float32(math.Abs(float64(end.x-start.x))), float32(math.Abs(float64(end.y-start.y))), d.base)
				}
			case "bg-done":
				v.press = ""
			}
		}
	})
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
	a.home.view.bumpSelection()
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

func (a *application) canvasDrops(port ui.Element) {
	v := &a.home.view
	dropAt := func(at ui.Point) canvasPoint {
		vp := v.portPoint(at)
		return v.world(vp.x, vp.y)
	}
	port.OnDrop(func(drop editor.PostTextDrop, at ui.Point) {
		if a.home.board == nil || a.navigationDisabled() || drop.ID == "" {
			return
		}
		p := dropAt(at)
		card := document.CanvasCard{Type: "post", Post: drop.ID, X: max(0, p.x-140), Y: max(0, p.y-90), Width: 280, Height: 180}
		a.applyBoardCard(*a.home.board, document.CanvasCard{}, card)
	})
	port.OnDrop(func(drop headingDrag, at ui.Point) {
		if a.home.board == nil || a.navigationDisabled() {
			return
		}
		p := dropAt(at)
		a.dropBoardHeadings(*a.home.board, drop, p.x, p.y)
	})
	port.OnDrop(func(drop treeDrag, at ui.Point) {
		if a.home.board == nil || a.navigationDisabled() {
			return
		}
		p := dropAt(at)
		a.dropBoardTreeFiles(*a.home.board, drop, p.x, p.y)
	})
}

func (a *application) canvasKeys() {
	c := ui.Current()
	v := &a.home.view
	canAct := func() bool {
		return a.home.board != nil && !a.navigationDisabled()
	}
	canBoardKey := func() bool {
		return canAct() && !c.FocusTakesText() && v.editing == "" && v.modal == ""
	}
	ui.Shortcut(ui.Cmd, ui.KeyZ, func() {
		if canAct() {
			a.stepBoardHistory(false)
		}
	})
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() {
		if canAct() {
			a.stepBoardHistory(true)
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyY, func() {
		if canAct() {
			a.stepBoardHistory(true)
		}
	})
	for key, tool := range map[ui.Key]string{ui.KeyV: "", ui.KeyC: "text", ui.KeyT: "text", ui.KeyG: "group", ui.KeyE: "edge"} {
		ui.Shortcut(0, key, func() {
			if canBoardKey() {
				v.tool, a.home.boardFrom = tool, ""
				a.bumpScreen()
			}
		})
	}
	ui.Shortcut(0, ui.KeyEscape, func() {
		if !canBoardKey() {
			return
		}
		if v.tool != "" {
			v.tool, a.home.boardFrom = "", ""
			a.bumpScreen()
			return
		}
		a.home.boardSelection, a.home.boardEdge = nil, ""
		v.styleOpen = false
		v.bumpSelection()
	})
	ui.Shortcut(0, ui.KeyEnter, func() {
		if !canBoardKey() || len(a.home.boardSelection) != 1 {
			return
		}
		board := *a.home.board
		for _, card := range board.Cards {
			if a.home.boardSelection[card.ID] && (card.Type == "text" || card.Type == "post" || card.Type == "file") {
				a.beginCanvasEdit(board, card)
				return
			}
		}
	})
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
	a.home.view.bumpSelection()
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
	a.bumpScreen()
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
	a.bumpScreen()
}

func (a *application) canvasCard(pal canvasColors, board document.CanvasBoardInfo, stored document.CanvasCard, post document.Post, disabled bool) {
	v := &a.home.view
	tint, tinted := canvasCardColor(stored.Color)
	hasThreadChildren := stored.Type == "text" && threadCounts(board.Cards)[stored.ID] > 0
	baseAttrs := []mygostyle.Attr{
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Radius(2),
		mygostyle.BorderWidth(1),
	}
	switch stored.Type {
	case "group":
		baseAttrs = append(baseAttrs, mygostyle.BorderStyle(mygostyle.Dashed), mygostyle.Padding(10))
	case "text":
		if hasThreadChildren {
			baseAttrs = append(baseAttrs, mygostyle.Padding(12, 12, 20, 12))
		} else {
			baseAttrs = append(baseAttrs, mygostyle.Padding(12))
		}
		if font := a.canvasCardFont(stored); font != "" {
			baseAttrs = append(baseAttrs, mygostyle.Font(font))
		}
	default:
		baseAttrs = append(baseAttrs, mygostyle.Padding(10), mygostyle.Gap(6))
	}
	if !disabled && v.editing != stored.ID && v.tool == "" {
		baseAttrs = append(baseAttrs, mygostyle.Cursor(mygostyle.CursorMove))
	}
	baseAttrs = append(baseAttrs, mygostyle.Dynamic(func() mygostyle.Attr {
		_ = v.dragSig.Get()
		_ = v.selSig.Get()
		card := v.placed(stored)
		selected := a.home.boardSelection[stored.ID]
		borderCol := pal.nodeBorder
		bgCol := pal.nodeBg
		var shadows []mygostyle.BoxShadow
		switch card.Type {
		case "group":
			borderCol = pal.groupBorder
			bgCol = pal.groupBg
		case "reference":
			bgCol = pal.refBg
			shadows = []mygostyle.BoxShadow{{X: 0, Y: 12, Blur: 30, Spread: 0, Color: pal.shadow}}
		default:
			shadows = []mygostyle.BoxShadow{{X: 0, Y: 12, Blur: 30, Spread: 0, Color: pal.shadow}}
		}
		if tinted && card.Type != "group" {
			borderCol = tint.Alpha(1).Mix(pal.borderStrong, .46)
			bgCol = tint.Mix(pal.nodeBg, .84)
		}
		if selected {
			borderCol = pal.accentStrong
			shadows = []mygostyle.BoxShadow{{X: 0, Y: 0, Blur: 0, Spread: 3, Color: pal.focusRing}}
			switch {
			case tinted && card.Type == "text":
				bgCol = tint.Mix(pal.nodeBgActive, .8)
			case card.Type != "group":
				bgCol = pal.nodeBgActive
			}
		}
		if a.home.boardFrom == card.ID || (v.drag.kind == "connect" && v.drag.toID == card.ID) {
			borderCol = pal.success
			shadows = []mygostyle.BoxShadow{{X: 0, Y: 0, Blur: 0, Spread: 3, Color: pal.success.Alpha(.3)}}
		}
		if card.Type == "text" {
			if card.ThreadParent != "" {
				// isThreadChild: a 3 DIP rule on the left, drawn by canvasThreadMarks.
				shadows = []mygostyle.BoxShadow{{X: -6, Y: 0, Blur: 0, Spread: 0, Color: pal.accent.Alpha(.09)}}
			}
			if v.drag.threadTarget == card.ID {
				borderCol = pal.success
				bgCol = pal.success.Mix(pal.nodeBg, .88)
				shadows = []mygostyle.BoxShadow{
					{X: 0, Y: 0, Blur: 0, Spread: 5, Color: pal.success.Alpha(.24)},
					{X: 0, Y: 14, Blur: 34, Spread: 0, Color: pal.shadow},
				}
			}
		}
		dynAttrs := []mygostyle.Attr{
			mygostyle.Left(card.X),
			mygostyle.Top(card.Y),
			mygostyle.Width(max(1, card.Width)),
			mygostyle.Height(max(1, card.Height)),
			mygostyle.BorderColor(borderCol),
			mygostyle.Background(bgCol),
		}
		if len(shadows) > 0 {
			dynAttrs = append(dynAttrs, mygostyle.Shadow(shadows[0], shadows[1:]...))
		}
		return mygostyle.Of(dynAttrs...)
	}))
	box := ui.Column().Key("node:" + stored.ID).Style(baseAttrs...)
	hoveredSig := ui.NewSignal(false)
	box.OnHover(func(in bool) { hoveredSig.Set(in) })
	if !disabled && v.editing != stored.ID {
		box.Focusable().PopoverMenu(func(m *ui.Menu) { a.cardMenu(m, stored.ID) })
		a.canvasCardPress(box, stored)
	}
	box.Children(func() {
		switch stored.Type {
		case "group":
			a.canvasGroupLabel(pal, board, stored, disabled)
		case "text":
			box.Label(cmpOr(strings.TrimSpace(stored.Title), firstLine(stored.Text), "カード"))
			if v.editing == stored.ID {
				a.canvasTextEditor(pal, board, stored)
				return
			}
			if title := strings.TrimSpace(stored.Title); title != "" {
				ui.Text(stored.Title).Key("title").Style(mygostyle.FontSize(15), mygostyle.FontWeight(750), mygostyle.LineHeight(1.35), mygostyle.TextColor(pal.text), mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0), mygostyle.Margin(0, 0, 8, 0), mygostyle.NoShrink(true)).Role(ui.RoleNone)
			}
			if a.canvasVertical(stored) {
				a.canvasVerticalText(stored.ID, stored.Text, a.canvasCardFont(stored), false)
				return
			}
			body, ink := stored.Text, pal.text
			if body == "" {
				body, ink = "アイデアを書く…", pal.textSecondary
			}
			ui.ScrollView().Key("text").Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Width(mygostyle.Fill)).TrackScroll(a.scrollState("canvas:card:" + board.Path + ":" + stored.ID)).Children(func() {
				ui.Text(body).Style(mygostyle.FontSize(14), mygostyle.LineHeight(1.55), mygostyle.TextColor(ink), mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0)).Role(ui.RoleNone)
			})
		case "post":
			box.Label(cmpOr(firstLine(post.Body), "投稿"))
			a.canvasPostCard(pal, board, stored, post)
		case "reference":
			box.Label(cmpOr(strings.TrimSpace(stored.Name), filepath.Base(filepath.FromSlash(stored.SourcePath)), "資料"))
			a.canvasReferenceCard(pal, board, stored)
		default:
			a.canvasFileCard(pal, box, board, stored)
		}
	})
	if stored.Type == "group" || !disabled {
		a.canvasCorners4(pal, hoveredSig, stored, disabled)
	}
	if !disabled && v.editing != stored.ID {
		hasThreadChildren := slices.ContainsFunc(board.Cards, func(c document.CanvasCard) bool { return c.ThreadParent == stored.ID })
		a.canvasConnectPorts(pal, hoveredSig, stored, hasThreadChildren)
	}
}

// canvasThreadMarks draws what threads add to their cards: the rule on a
// child's left, the button that opens or collapses a thread with its count
// (canvasThreadToggle), and the "ここにまとめる" badge of a drop target.
func (a *application) canvasThreadMarks(pal canvasColors, board document.CanvasBoardInfo, hidden map[string]bool, disabled bool) {
	v := &a.home.view
	counts := threadCounts(board.Cards)
	for _, stored := range board.Cards {
		if stored.Type != "text" || hidden[stored.ID] {
			continue
		}
		if stored.ThreadParent != "" {
			ui.Box().Key("thread rule:"+stored.ID).Style(
				mygostyle.Position(mygostyle.Absolute),
				mygostyle.Width(3),
				mygostyle.Background(pal.accent.Mix(pal.borderStrong, .38)),
				mygostyle.Dynamic(func() mygostyle.Attr {
					_ = v.dragSig.Get()
					card := v.placed(stored)
					return mygostyle.Of(mygostyle.Left(card.X), mygostyle.Top(card.Y), mygostyle.Height(card.Height))
				}),
			)
		}
		if count := counts[stored.ID]; count > 0 {
			label := "スレッドを閉じる"
			mark := "▾"
			if stored.ThreadCollapsed {
				label, mark = "スレッドを開く", "▸"
			}
			width := float32(36 + 7*len(fmt.Sprint(count)))
			toggle := ui.ButtonBase().Key("thread toggle:"+stored.ID).Label(label).Tooltip(label).Expanded(!stored.ThreadCollapsed).
				Style(
					mygostyle.Position(mygostyle.Absolute),
					mygostyle.Width(width), mygostyle.Height(23),
					buttonRadius(12), mygostyle.Gap(4), mygostyle.Padding(0, 7),
					mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center),
					mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.accent.Alpha(.5)),
					mygostyle.Background(pal.nodeBgActive),
					mygostyle.Hover(mygostyle.Background(pal.controlHover)),
					mygostyle.Dynamic(func() mygostyle.Attr {
						_ = v.dragSig.Get()
						card := v.placed(stored)
						return mygostyle.Of(mygostyle.Left(card.X+card.Width/2-width/2), mygostyle.Top(card.Y+card.Height-11.5))
					}),
				).Disabled(disabled)
			toggle.OnClick(func() {
				next := stored
				next.ThreadCollapsed = !stored.ThreadCollapsed
				a.finishCanvasEdit(board)
				if a.applyBoardCard(board, stored, next) {
					a.home.boardSelection, a.home.boardEdge = map[string]bool{stored.ID: true}, ""
					v.bumpSelection()
				}
			}).Children(func() {
				ui.Text(mark).Style(mygostyle.FontSize(11), mygostyle.TextColor(pal.text)).Role(ui.RoleNone)
				ui.Text(fmt.Sprint(count)).Style(mygostyle.FontSize(11), mygostyle.TextColor(pal.text)).Role(ui.RoleNone)
			})
		}
		ui.Show(func() bool {
			_ = v.dragSig.Get()
			return v.drag.threadTarget == stored.ID
		}, func() {
			ui.Text("ここにまとめる").Key("thread badge:"+stored.ID).Style(
				mygostyle.Position(mygostyle.Absolute),
				mygostyle.Height(20), mygostyle.Padding(3, 7),
				mygostyle.FontSize(10), mygostyle.FontWeight(700), mygostyle.TextColor(pal.text),
				mygostyle.Radius(10), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.success.Alpha(.54)),
				mygostyle.Background(pal.success.Mix(pal.inspectorBg, .82)),
				mygostyle.Dynamic(func() mygostyle.Attr {
					_ = v.dragSig.Get()
					card := v.placed(stored)
					return mygostyle.Of(mygostyle.Left(card.X+card.Width-10-84), mygostyle.Top(card.Y+card.Height-9-20))
				}),
			)
		})
	}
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

func canvasCardColor(code string) (mygostyle.Color, bool) {
	if hex, ok := canvasCardColors[code]; ok {
		return mygostyle.Hex(hex), true
	}
	return mygostyle.Color{}, false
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
func (a *application) canvasTextEditor(pal canvasColors, board document.CanvasBoardInfo, card document.CanvasCard) {
	v := &a.home.view
	finish := func() {
		if a.home.board != nil {
			a.finishCanvasEdit(*a.home.board)
		}
	}
	editorCol := ui.Column().Key("editor").Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Width(mygostyle.Fill))
	editorCol.OnShortcut(0, ui.KeyEscape, finish)
	editorCol.Children(func() {
		title := ui.TextInput(bindField(&v.titleDraft)).Placeholder("タイトル…").Key("title").Label("カードのタイトル").Style(
			mygostyle.Width(mygostyle.Fill), mygostyle.Height(30), mygostyle.FontSize(15),
			mygostyle.FontWeight(750), mygostyle.TextColor(pal.text),
			mygostyle.Background(mygostyle.Transparent), mygostyle.BorderWidth(0, 0, 1, 0),
			mygostyle.BorderColor(pal.borderStrong.Alpha(.68)),
			mygostyle.Focused(mygostyle.BorderColor(pal.accent)),
			mygostyle.Margin(0, 0, 8, 0), mygostyle.NoShrink(true),
		)
		title.OnShortcut(0, ui.KeyEscape, finish)
		if a.canvasVertical(card) {
			// The body's own vertical editor, as writing-mode: vertical-rl
			// turns the card's textarea.
			ce := a.canvasVerticalText(card.ID, v.draft, a.canvasCardFont(card), true)
			ce.editor.OnChange = func() {
				if v.editing == card.ID {
					v.draft = ce.editor.Text().String()
					ce.text = v.draft
				}
			}
			if v.focusEdit {
				ce.editor.Focus()
				v.focusEdit = false
			}
			return
		}
		area := ui.TextArea(bindField(&v.draft)).Placeholder("アイデアを書く…").Key("edit").Label("カードの本文").Style(
			mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Width(mygostyle.Fill),
			mygostyle.FontSize(14), mygostyle.LineHeight(1.55), mygostyle.TextColor(pal.text),
			mygostyle.Background(mygostyle.Transparent), mygostyle.BorderWidth(0),
			mygostyle.BorderColor(mygostyle.Transparent),
		)
		if v.focusEdit {
			area.AutoFocus()
			v.focusEdit = false
		}
		area.OnShortcut(0, ui.KeyEscape, finish)
	})
	ui.Watch(editorCol.FocusWithin, func(held, _ bool) {
		if v.editHeld && !held && v.editing == card.ID {
			finish()
		}
		v.editHeld = held
	})
}

func (a *application) canvasEditor(pal canvasColors, board document.CanvasBoardInfo, label string, size, lineHeight float32) {
	v := &a.home.view
	finish := func() {
		if a.home.board != nil {
			a.finishCanvasEdit(*a.home.board)
		}
	}
	area := ui.TextArea(bindField(&v.draft)).Key("edit").Label(label).Style(
		mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Width(mygostyle.Fill),
		mygostyle.FontSize(size), mygostyle.LineHeight(lineHeight), mygostyle.TextColor(pal.text),
		mygostyle.Background(mygostyle.Transparent), mygostyle.BorderWidth(0),
		mygostyle.BorderColor(mygostyle.Transparent),
	)
	if v.focusEdit {
		area.AutoFocus()
		v.focusEdit = false
	}
	area.OnShortcut(0, ui.KeyEscape, finish)
	area.OnFocusLeave(finish)
}

func (a *application) canvasGroupLabel(pal canvasColors, board document.CanvasBoardInfo, card document.CanvasCard, disabled bool) {
	v := &a.home.view
	if v.groupDraft == nil {
		v.groupDraft = map[string]string{}
	}
	draft, ok := v.groupDraft[card.ID]
	if !ok {
		draft = card.Label
	}
	draftSig := ui.NewSignal(draft)
	first := true
	ui.Watch(draftSig.Get, func(val, _ string) {
		if first {
			first = false
			return
		}
		v.groupDraft[card.ID] = val
	})
	save := func() {
		cur := draftSig.Peek()
		delete(v.groupDraft, card.ID)
		if cur != card.Label && a.home.board != nil {
			next := card
			next.Label = cur
			a.applyBoardCard(*a.home.board, card, next)
		}
	}
	input := ui.TextInput(draftSig).
		Placeholder("グループ名…").OnSubmit(save).
		Key("group name").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(22), mygostyle.FontSize(14), mygostyle.FontWeight(700), mygostyle.TextColor(pal.groupText), mygostyle.Background(mygostyle.Transparent), mygostyle.BorderWidth(0), mygostyle.BorderColor(mygostyle.Transparent)).Label("グループ名").Disabled(disabled)
	input.OnFocusLeave(save)
}

func (a *application) canvasPostCard(pal canvasColors, board document.CanvasBoardInfo, card document.CanvasCard, post document.Post) {
	v := &a.home.view
	ui.Row().Key("header").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(20), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
		ui.Text("投稿").Style(mygostyle.FontSize(10), mygostyle.FontWeight(700), mygostyle.TextColor(pal.accentStrong))
		if post.ID != "" {
			if at, err := time.Parse(time.RFC3339, post.At); err == nil {
				local := at.Local()
				ui.Textf("%d:%02d", local.Hour(), local.Minute()).Style(mygostyle.FontSize(10), mygostyle.TextColor(pal.textSecondary))
			}
			if post.Note != nil {
				target := a.ideas.noteTargets[*post.Note]
				canvasCardButton(pal, strings.TrimSuffix(filepath.Base(target[1]), filepath.Ext(target[1])), target[1] == "").OnClick(func() {
					a.canvasOwner().openIdeaNote(target[0], target[1])
				})
			}
			canvasCardButton(pal, "開く", false).Style(mygostyle.MarginStart(mygostyle.AutoMargin)).OnClick(func() {
				owner := a.canvasOwner()
				owner.revealIdea(post.ID)
				if owner != a {
					owner.window.Focus()
				}
			})
		}
	})
	if v.editing == card.ID {
		a.canvasEditor(pal, board, "投稿の本文", 13, 1.6)
		return
	}
	body := cmpOr(post.Body, "元の投稿が見つかりません")
	ui.ScrollView().Key("text").Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Width(mygostyle.Fill)).TrackScroll(a.scrollState("canvas:post:" + board.Path + ":" + card.ID)).Children(func() {
		ui.Text(body).Style(mygostyle.FontSize(13), mygostyle.LineHeight(1.6), mygostyle.TextColor(pal.text), mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0)).Role(ui.RoleNone)
	})
}

func (a *application) canvasFileCard(pal canvasColors, box ui.Element, board document.CanvasBoardInfo, card document.CanvasCard) {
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
	ui.Row().Key("header").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(20), mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween), mygostyle.NoShrink(true)).Children(func() {
		ui.Text(kind).Style(mygostyle.FontSize(10), mygostyle.FontWeight(700), mygostyle.TextColor(pal.accentStrong))
		if !view.missing && view.path != "" {
			canvasCardButton(pal, "開く", false).Tooltip(card.File).OnClick(func() { a.openBoardFile(view.path, card) })
		}
	})
	titleInk := pal.text
	if view.missing {
		titleInk = pal.textSecondary.Alpha(.6)
	}
	ui.Text(view.title).Key("title").Style(mygostyle.FontSize(14), mygostyle.FontWeight(700), mygostyle.LineHeight(1.3), mygostyle.TextColor(titleInk), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0))
	if v.editing == card.ID && view.editable {
		label := "ノートの本文"
		if view.kind == "synopsis" {
			label = "概要"
		}
		a.canvasEditor(pal, board, label, 13, 1.6)
		return
	}
	textInk := pal.text
	if view.kind == "body" && view.openInTab {
		textInk = pal.textSecondary
	}
	ui.ScrollView().Key("text").Style(mygostyle.Grow(1), mygostyle.MinHeight(0), mygostyle.Width(mygostyle.Fill)).TrackScroll(a.scrollState("canvas:file:" + board.Path + ":" + card.ID)).Children(func() {
		ui.Text(view.text).Style(mygostyle.FontSize(13), mygostyle.LineHeight(1.6), mygostyle.TextColor(textInk), mygostyle.Width(mygostyle.Fill), mygostyle.MinWidth(0)).Role(ui.RoleNone)
	})
}

func canvasCardButton(pal canvasColors, label string, disabled bool) ui.Element {
	attrs := []mygostyle.Attr{
		mygostyle.Height(20), mygostyle.Padding(0, 8), mygostyle.MinWidth(0), mygostyle.Shrink(1),
		mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.borderSubtle), buttonRadius(4),
		mygostyle.TextColor(pal.textSecondary),
	}
	if !disabled {
		attrs = append(attrs, mygostyle.Hover(mygostyle.BorderColor(pal.borderStrong), mygostyle.TextColor(pal.text)))
	} else {
		attrs = append(attrs, mygostyle.Opacity(float32(.5)))
	}
	button := ui.ButtonBase().Key("button:" + label).Label(label).Style(attrs...).Disabled(disabled)
	return button.Children(func() {
		ui.Text(label).Style(mygostyle.FontSize(10), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.MinWidth(0)).Role(ui.RoleNone)
	})
}

// canvasCardPress selects the card as the pointer goes down on it and drags
// the selection, as startNodeDrag; with the edge tool it picks the edge's
// ends, and a double click edits the card.
func (a *application) canvasCardPress(box ui.Element, stored document.CanvasCard) {
	c := ui.Current()
	v := &a.home.view
	key := "card:" + stored.ID
	box.OnPointer(func(ev ui.PointerEvent) {
		boardPtr := a.home.board
		if boardPtr == nil || a.navigationDisabled() || v.editing == stored.ID {
			return
		}
		board := *boardPtr
		card := stored
		for _, item := range board.Cards {
			if item.ID == stored.ID {
				card = item
				break
			}
		}
		vp := v.portPoint(ev.Window)
		v.pointer = vp
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			if v.tool == "" && v.isDoubleClick(c, key, vp, ev.Clicks) {
				if card.Type == "file" {
					view := a.boardFileView(board, card)
					if !view.missing {
						if card.Heading != (document.CanvasHeading{}) || (view.kind == "body" && view.openInTab) {
							a.openBoardFile(view.path, card)
						} else if view.editable {
							a.home.boardSelection, a.home.boardEdge = map[string]bool{card.ID: true}, ""
							v.bumpSelection()
							a.beginCanvasEdit(board, card)
						}
					}
					v.press, v.drag = key, canvasDrag{}
					v.bumpDrag()
					return
				}
				a.beginCanvasEdit(board, card)
				v.press, v.drag = key, canvasDrag{}
				v.bumpDrag()
				return
			}
			v.press = key
			if v.editing != card.ID {
				a.finishCanvasEdit(board)
				if a.home.board != nil {
					board = *a.home.board
				}
			}
			if v.tool == "edge" {
				a.connectBoardCard(board, card)
				v.drag = canvasDrag{}
				v.bumpSelection()
				a.bumpScreen()
				return
			}
			if v.tool != "" {
				v.drag = canvasDrag{}
				return
			}
			additive := ev.Mods&(ui.Shift|ui.Ctrl|ui.Super) != 0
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
			v.drag = canvasDrag{kind: "node", ids: ids, start: vp, primary: card.ID, canThread: card.Type == "text" && len(base) == 1}
			v.bumpDrag()
		case ui.PointerMove:
			if v.press != key || v.drag.kind != "node" {
				return
			}
			d := &v.drag
			d.dx, d.dy = (vp.x-d.start.x)/v.zoom, (vp.y-d.start.y)/v.zoom
			if math.Hypot(float64(vp.x-d.start.x), float64(vp.y-d.start.y)) >= 3 {
				d.moved = true
				v.lastClickTarget = ""
			}
			d.threadTarget = ""
			if d.canThread && d.moved {
				d.threadTarget = findThreadDropTarget(v.placedCards(board.Cards), d.primary, d.ids, v.world(vp.x, vp.y), threadDropMargin/v.zoom)
			}
			v.bumpDrag()
		case ui.PointerRelease, ui.PointerCancel:
			if v.press == key {
				if ev.Kind == ui.PointerCancel {
					v.press, v.drag = "", canvasDrag{}
					v.bumpDrag()
					return
				}
				a.endCanvasDrag(board)
			}
		}
	})
}

// endCanvasDrag writes where the drag left the cards, as one step of history.
func (a *application) endCanvasDrag(board document.CanvasBoardInfo) {
	v := &a.home.view
	d := v.drag
	v.press, v.drag = "", canvasDrag{}
	v.bumpDrag()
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
			a.bumpScreen()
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
func (a *application) canvasCorners4(pal canvasColors, hoveredSig *ui.Signal[bool], stored document.CanvasCard, disabled bool) {
	v := &a.home.view
	for _, corner := range []string{"nw", "ne", "sw", "se"} {
		west, north := corner[1] == 'w', corner[0] == 'n'
		cursor := mygostyle.CursorResizeNESW
		if corner == "nw" || corner == "se" {
			cursor = mygostyle.CursorResizeNWSE
		}
		attrs := []mygostyle.Attr{
			mygostyle.Position(mygostyle.Absolute),
			mygostyle.Width(18), mygostyle.Height(18),
			mygostyle.Dynamic(func() mygostyle.Attr {
				_ = v.dragSig.Get()
				_ = v.selSig.Get()
				card := v.placed(stored)
				x, y := card.X+card.Width-13, card.Y+card.Height-13
				if west {
					x = card.X - 5
				}
				if north {
					y = card.Y - 5
				}
				opacity := float32(.46)
				if a.home.boardSelection[stored.ID] || hoveredSig.Get() {
					opacity = .86
				}
				return mygostyle.Of(mygostyle.Left(x), mygostyle.Top(y), mygostyle.Opacity(opacity))
			}),
		}
		if !disabled {
			attrs = append(attrs, mygostyle.Cursor(cursor))
		}
		handle := ui.Box().Key("resize:" + stored.ID + ":" + corner).Style(attrs...).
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
		key := "resize:" + stored.ID
		handle.OnPointer(func(ev ui.PointerEvent) {
			boardPtr := a.home.board
			if boardPtr == nil || a.navigationDisabled() {
				return
			}
			board := *boardPtr
			vp := v.portPoint(ev.Window)
			v.pointer = vp
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				v.press = key
				a.finishCanvasEdit(board)
				a.home.boardSelection, a.home.boardEdge = map[string]bool{stored.ID: true}, ""
				v.drag = canvasDrag{kind: "resize", ids: map[string]bool{stored.ID: true}, corner: corner, start: vp}
				v.bumpSelection()
				v.bumpDrag()
			case ui.PointerMove:
				if v.press == key && v.drag.kind == "resize" && v.drag.corner == corner {
					v.drag.dx, v.drag.dy = (vp.x-v.drag.start.x)/v.zoom, (vp.y-v.drag.start.y)/v.zoom
					v.bumpDrag()
				}
			case ui.PointerRelease, ui.PointerCancel:
				if v.press == key && v.drag.corner == corner {
					if ev.Kind == ui.PointerCancel {
						v.press, v.drag = "", canvasDrag{}
						v.bumpDrag()
						return
					}
					a.endCanvasDrag(board)
				}
			}
		})
	}
}

// canvasConnectPorts draws draggable edge connection ports on the four sides of
// a card. Ports appear when the card is hovered or selected, or while dragging
// a connection from another card, so cards can be linked without cluttering the
// floating action bar.
func (a *application) canvasConnectPorts(pal canvasColors, hoveredSig *ui.Signal[bool], stored document.CanvasCard, hasThreadChildren bool) {
	v := &a.home.view
	sides := []struct{ id, label string }{
		{"top", "上辺"}, {"right", "右辺"}, {"bottom", "下辺"}, {"left", "左辺"},
	}
	cardName := cmpOr(strings.TrimSpace(stored.Title), firstLine(stored.Text), strings.TrimSpace(stored.Label), strings.TrimSpace(stored.Name), "カード")
	for _, side := range sides {
		if hasThreadChildren && side.id == "bottom" {
			continue
		}
		side := side
		portHovered := ui.NewSignal(false)
		portVisible := func() bool {
			_ = v.selSig.Get()
			_ = v.dragSig.Get()
			return a.home.boardSelection[stored.ID] || hoveredSig.Get() || portHovered.Get() || v.drag.kind == "connect"
		}
		key := "port:" + stored.ID + ":" + side.id
		port := ui.Box().Key(key).
			Role(ui.RoleButton).Label(cardName+"の"+side.label+"から接続線を引く").
			Tooltip("ドラッグして他のカードと接続").
			Hidden(func() bool { return !portVisible() }).
			Style(
				mygostyle.Position(mygostyle.Absolute),
				mygostyle.Width(18), mygostyle.Height(18),
				mygostyle.Cursor(mygostyle.CursorPointer),
				mygostyle.Dynamic(func() mygostyle.Attr {
					_ = v.dragSig.Get()
					c := canvasPortCenter(v.placed(stored), side.id)
					return mygostyle.Of(mygostyle.Left(c.x-9), mygostyle.Top(c.y-9))
				}),
			).
			OnHover(func(in bool) { portHovered.Set(in) }).
			Draw(func(p *ui.Painter, r ui.Rect) {
				isSource := v.drag.kind == "connect" && v.drag.fromID == stored.ID && v.drag.fromSide == side.id
				isTarget := v.drag.kind == "connect" && v.drag.toID == stored.ID && v.drag.toSide == side.id
				size := float32(10)
				if p.Hovered() || isSource || isTarget {
					size = 12
				}
				circle := ui.Rect{
					X: r.X + (r.W-size)/2,
					Y: r.Y + (r.H-size)/2,
					W: size,
					H: size,
				}
				fill := pal.nodeBg
				stroke := pal.accent
				switch {
				case isTarget:
					fill, stroke = pal.success, pal.nodeBg
				case isSource || p.Hovered():
					fill, stroke = pal.accent, pal.nodeBg
				}
				p.Fill(circle, fill, size/2)
				p.Border(circle, stroke, 1.8, size/2)
			})
		port.OnPointer(func(ev ui.PointerEvent) {
			boardPtr := a.home.board
			if boardPtr == nil || a.navigationDisabled() {
				return
			}
			board := *boardPtr
			vp := v.portPoint(ev.Window)
			v.pointer = vp
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				v.press = key
				a.finishCanvasEdit(board)
				if a.home.board != nil {
					board = *a.home.board
				}
				c := canvasPortCenter(v.placed(stored), side.id)
				v.drag = canvasDrag{
					kind:     "connect",
					fromID:   stored.ID,
					fromSide: side.id,
					start:    vp,
					worldEnd: c,
				}
				v.bumpDrag()
			case ui.PointerMove:
				if v.press != key || v.drag.kind != "connect" {
					return
				}
				wp := v.world(vp.x, vp.y)
				v.drag.worldEnd = wp
				hidden := hiddenThreadCards(board.Cards)
				placed := v.placedCards(board.Cards)
				v.drag.toID, v.drag.toSide = findConnectTarget(placed, hidden, stored.ID, wp, 22/max(v.zoom, 0.25))
				v.bumpDrag()
			case ui.PointerRelease, ui.PointerCancel:
				if v.press != key {
					return
				}
				d := v.drag
				v.press, v.drag = "", canvasDrag{}
				v.bumpDrag()
				if ev.Kind == ui.PointerCancel || d.kind != "connect" || d.toID == "" || d.toID == d.fromID {
					return
				}
				edge := document.CanvasEdge{
					FromNode:  d.fromID,
					FromSide:  d.fromSide,
					ToNode:    d.toID,
					ToSide:    d.toSide,
					Connector: "arrow",
				}
				if a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{After: edge}, nil) {
					a.home.boardSelection, a.home.boardEdge = map[string]bool{d.toID: true}, ""
					v.status = "接続線を作成しました"
					v.bumpSelection()
					a.bumpScreen()
				}
			}
		})
	}
}

func (a *application) canvasEdges(pal canvasColors) {
	v := &a.home.view
	railInk := pal.accent.Mix(pal.borderStrong, .36)
	v.edgesEl = ui.Box().Key("edges").PassThrough(true).Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(0), mygostyle.Top(0), mygostyle.Width(6400), mygostyle.Height(4200)).Draw(func(p *ui.Painter, r ui.Rect) {
		boardPtr := a.home.board
		if boardPtr == nil {
			return
		}
		board := *boardPtr
		type drawn struct {
			curve    canvasCurve
			style    string
			label    string
			selected bool
		}
		cards := map[string]document.CanvasCard{}
		for _, card := range board.Cards {
			cards[card.ID] = v.placed(card)
		}
		hidden := hiddenThreadCards(board.Cards)
		var edges []drawn
		for _, edge := range board.Edges {
			from, to := cards[edge.FromNode], cards[edge.ToNode]
			if from.ID == "" || to.ID == "" || from.ID == to.ID || hidden[from.ID] || hidden[to.ID] {
				continue
			}
			edges = append(edges, drawn{canvasEdgeCurve(from, to, edge), canvasConnector(edge), edge.Label, a.home.boardEdge == edge.ID})
		}
		// threadPath: down the parent's left, then into the child's top left.
		for _, child := range board.Cards {
			parent := cards[child.ThreadParent]
			if child.Type == "text" && parent.ID != "" && parent.Type == "text" && !hidden[child.ID] && !hidden[parent.ID] {
				cCard := cards[child.ID]
				x, startY := r.X+parent.X+14, r.Y+parent.Y+parent.Height
				endX, endY := r.X+cCard.X+4, r.Y+cCard.Y
				turnY := max(startY+8, endY-10)
				var path ui.Path
				path.MoveTo(x, startY).LineTo(x, turnY).QuadTo(x, endY, endX, endY)
				p.StrokePath(&path, 2.5, railInk)
			}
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
				layout := p.ShapeText(edge.label, mygostyle.FontSize(13), 0)
				x, y := r.X+k.mid.x-float32(len([]rune(edge.label)))*6.5, r.Y+k.mid.y-8-13
				for _, o := range [][2]float32{{-2, 0}, {2, 0}, {0, -2}, {0, 2}, {-1.5, -1.5}, {1.5, 1.5}, {-1.5, 1.5}, {1.5, -1.5}} {
					p.Text(layout, x+o[0], y+o[1], pal.boardBg)
				}
				p.Text(layout, x, y, pal.textSecondary)
			}
		}
		if v.drag.kind == "connect" {
			if from, ok := cards[v.drag.fromID]; ok {
				var k canvasCurve
				ink := pal.accentStrong
				if to, ok := cards[v.drag.toID]; ok && v.drag.toID != v.drag.fromID {
					k = canvasEdgeCurve(from, to, document.CanvasEdge{
						FromNode: from.ID, FromSide: v.drag.fromSide,
						ToNode: to.ID, ToSide: v.drag.toSide,
					})
					ink = pal.success
				} else {
					k = canvasDraftEdgeCurve(from, v.drag.fromSide, v.drag.worldEnd)
				}
				var path ui.Path
				path.MoveTo(r.X+k.start.x, r.Y+k.start.y).CubeTo(r.X+k.p1.x, r.Y+k.p1.y, r.X+k.p2.x, r.Y+k.p2.y, r.X+k.end.x, r.Y+k.end.y)
				p.StrokePath(&path, 3, ink)
				dx, dy := k.end.x-k.p2.x, k.end.y-k.p2.y
				if length := float32(math.Hypot(float64(dx), float64(dy))); length > 0 {
					ux, uy := dx/length, dy/length
					bx, by := k.end.x-ux*14, k.end.y-uy*14
					var head ui.Path
					head.MoveTo(r.X+bx-uy*5.5, r.Y+by+ux*5.5).LineTo(r.X+k.end.x, r.Y+k.end.y).LineTo(r.X+bx+uy*5.5, r.Y+by-ux*5.5)
					p.StrokePath(&head, 3, ink)
				}
			}
		}
	})
}

// canvasTools is the creation palette, centred 18 DIPs above the bottom, or
// 58 when the canvas is under 720 DIPs wide.
func (a *application) canvasTools(pal canvasColors, disabled bool) {
	v := &a.home.view
	tools := []struct{ value, icon, label, key string }{
		{"", "select", "選択", "V"}, {"text", "text", "カード", "C"}, {"group", "group", "グループ", "G"}, {"edge", "edge", "接続線", "E"},
	}
	ui.Row().Key("creation tools").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Width(248), mygostyle.Height(50),
		mygostyle.Padding(4), mygostyle.Gap(2), mygostyle.Align(mygostyle.Center),
		mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.toolbarBorder), mygostyle.Radius(10),
		mygostyle.Background(pal.toolbarBg.Alpha(.94)),
		mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 16, Blur: 42, Spread: 0, Color: pal.shadow}),
		mygostyle.Dynamic(func() mygostyle.Attr {
			_ = v.cameraSig.Get()
			bottom := float32(18)
			if v.width <= 720 {
				bottom = 58
			}
			return mygostyle.Of(mygostyle.Left(v.width/2-124), mygostyle.Bottom(bottom))
		}),
	).Label("作成ツール").Children(func() {
		for _, tool := range tools {
			active := v.tool == tool.value
			attrs := []mygostyle.Attr{mygostyle.Width(58), mygostyle.Height(40), buttonRadius(4)}
			if active {
				attrs = append(attrs,
					mygostyle.Background(pal.accent),
					mygostyle.Shadow(mygostyle.BoxShadow{Spread: 1, Color: pal.accent.Alpha(.68)}),
					mygostyle.TextColor(pal.accentText),
				)
			} else {
				attrs = append(attrs,
					mygostyle.TextColor(pal.textSecondary),
					mygostyle.Hover(mygostyle.Background(pal.controlHover), mygostyle.TextColor(pal.text)),
				)
			}
			button := ui.ButtonBase().Key("tool:" + tool.label).Label(tool.label).Tooltip(tool.label + " (" + tool.key + ")").
				Style(attrs...).Disabled(disabled).AccessSelected(active)
			button.OnClick(func() {
				v.tool, a.home.boardFrom = tool.value, ""
				a.bumpScreen()
			})
			button.Children(func() {
				ui.Column().Style(mygostyle.Gap(3), mygostyle.Align(mygostyle.Center)).Children(func() {
					ui.Icon(canvasGlyphs[tool.icon]).Style(mygostyle.Width(15), mygostyle.Height(15))
					ui.Text(tool.label).Style(mygostyle.FontSize(11), mygostyle.SingleLine(true)).Role(ui.RoleNone)
				})
			})
		}
	})
}

// canvasCorners shows the save status at the bottom left, and history and
// zoom at the bottom right.
func (a *application) canvasCorners(pal canvasColors, loaded bool) {
	v := &a.home.view
	ui.Row().Key("save status").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Left(12), mygostyle.Bottom(10), mygostyle.Height(26), mygostyle.Padding(0, 11), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.toolbarBorder), mygostyle.Radius(999), mygostyle.Background(pal.toolbarBg.Alpha(.9))).Children(func() {
		ui.Box().Style(mygostyle.Width(6), mygostyle.Height(6), mygostyle.Radius(3), mygostyle.Background(pal.success))
		ui.Text(v.status).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(pal.textSecondary), mygostyle.SingleLine(true))
	})
	disabled := a.navigationDisabled() || !loaded
	ui.Row().Key("zoom controls").Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(12), mygostyle.Bottom(10), mygostyle.Height(38), mygostyle.Padding(3), mygostyle.Gap(2), mygostyle.Align(mygostyle.Center), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.toolbarBorder), mygostyle.Radius(4), mygostyle.Background(pal.inspectorBg), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: 0, Color: pal.shadow})).Children(func() {
		boardBarButton("元に戻す", "undo", "", disabled || len(a.home.boardUndo) == 0, false).Tooltip("元に戻す (Ctrl+Z)").
			OnClick(func() { a.stepBoardHistory(false) })
		boardBarButton("やり直す", "redo", "", disabled || len(a.home.boardRedo) == 0, false).Tooltip("やり直す (Ctrl+Y)").
			OnClick(func() { a.stepBoardHistory(true) })
		boardBarDivider("divider zoom")
		boardBarButton("縮小", "", "-", disabled, false).OnClick(func() { v.zoomTo(v.zoom-.1, canvasPoint{v.width / 2, v.height / 2}) })
		zoomAttrs := []mygostyle.Attr{
			mygostyle.MinWidth(44), mygostyle.Height(30), mygostyle.Padding(0, 6), buttonRadius(5),
			mygostyle.TextColor(mygostyle.Palette.TextMuted),
		}
		if !disabled {
			zoomAttrs = append(zoomAttrs,
				mygostyle.Hover(mygostyle.Background(mygostyle.Palette.SurfaceHover), mygostyle.TextColor(mygostyle.Palette.Text)),
				mygostyle.Focused(mygostyle.Background(mygostyle.Palette.SurfaceHover), mygostyle.TextColor(mygostyle.Palette.Text)),
			)
		} else {
			zoomAttrs = append(zoomAttrs, mygostyle.Opacity(float32(.4)))
		}
		ui.ButtonBase().Key("100%に戻す").Label("100%に戻す").Tooltip("100%に戻す").Style(zoomAttrs...).Disabled(disabled).
			OnClick(func() { v.zoomTo(1, canvasPoint{v.width / 2, v.height / 2}) }).Children(func() {
			ui.Text(func() string {
				_ = v.cameraSig.Get()
				z := v.zoom
				if z == 0 {
					z = 1
				}
				return fmt.Sprintf("%d%%", int(math.Round(float64(z*100))))
			}).Style(mygostyle.FontSize(12), mygostyle.SingleLine(true)).Role(ui.RoleNone)
		})
		boardBarButton("拡大", "", "+", disabled, false).OnClick(func() { v.zoomTo(v.zoom+.1, canvasPoint{v.width / 2, v.height / 2}) })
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

// fitCanvasState computes the pan and zoom that show every card with 70 DIPs
// around them, at 100% at most, without writing to reactive signals.
func (a *application) fitCanvasState() {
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

// fitCanvas shows every card with 70 DIPs around them, at 100% at most.
func (a *application) fitCanvas() {
	a.fitCanvasState()
	a.home.view.syncCamera()
}

// canvasFloatingBar is canvasFloatingBar: centred 52 DIPs above the
// selection's top, or the selected edge's midpoint, in the viewport, kept
// 170 DIPs inside its sides and 10 below its top; hidden during a marquee.
func (a *application) canvasFloatingBar(pal canvasColors, board document.CanvasBoardInfo) {
	v := &a.home.view
	var storedSelected []document.CanvasCard
	for _, card := range board.Cards {
		if a.home.boardSelection[card.ID] {
			storedSelected = append(storedSelected, card)
		}
	}
	var edge document.CanvasEdge
	switch {
	case len(storedSelected) > 0:
	case a.home.boardEdge != "":
		for _, candidate := range board.Edges {
			if _, ok := canvasEdgeCurveOf(board, candidate); ok && candidate.ID == a.home.boardEdge {
				edge = candidate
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
		items = append(items, 32, 32, 7, boardSendMenuWidth, 7, 32, 32)
	}
	barWidth := float32(10 + 3*(len(items)-1))
	for _, item := range items {
		barWidth += item
	}
	barPos := func() (center, top float32) {
		var anchor canvasPoint
		if len(storedSelected) > 0 {
			left, topY, right := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1))
			for _, card := range storedSelected {
				p := v.placed(card)
				left, topY, right = min(left, p.X), min(topY, p.Y), max(right, p.X+p.Width)
			}
			anchor = canvasPoint{(left + right) / 2, topY}
		} else if curve, ok := canvasEdgeCurveOf(board, edge); ok {
			anchor = curve.mid
		}
		sx, sy := anchor.x*v.zoom+v.pan.x, anchor.y*v.zoom+v.pan.y
		return min(max(sx, 170), max(170, v.width-170)), max(10, sy-56)
	}
	bar := ui.Row().Key("floating bar").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Width(barWidth), mygostyle.Height(40),
		mygostyle.Padding(4), mygostyle.Gap(3), mygostyle.Align(mygostyle.Center),
		mygostyle.Background(pal.inspectorBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.toolbarBorder),
		mygostyle.Radius(4), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: 0, Color: pal.shadow}),
		mygostyle.Dynamic(func() mygostyle.Attr {
			_ = v.cameraSig.Get()
			_ = v.dragSig.Get()
			center, top := barPos()
			return mygostyle.Of(mygostyle.Left(center-barWidth/2), mygostyle.Top(top))
		}),
	).Label("選択の操作")
	bar.Children(func() {
		if edge.ID != "" {
			a.boardEdgeBar(board, edge)
			return
		}
		styled := canvasStyleTargets(board, a.home.boardSelection)
		styleBtn := boardBarButton("表示設定", "style", "", len(styled) == 0, v.styleOpen).OnClick(func() {
			v.styleOpen = !v.styleOpen
			v.bumpSelection()
		})
		styleBtn.Expanded(v.styleOpen)
		a.boardCardBar(board, storedSelected)
	})
	if edge.ID == "" && v.styleOpen {
		if styled := canvasStyleTargets(board, a.home.boardSelection); len(styled) > 0 {
			a.canvasStylePopover(pal, board, styled, len(storedSelected) == 1 && storedSelected[0].Type == "text", barPos)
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
func (a *application) canvasStylePopover(pal canvasColors, board document.CanvasBoardInfo, targets []document.CanvasCard, single bool, barPos func() (float32, float32)) {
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
		attrs := []mygostyle.Attr{
			mygostyle.Height(32), mygostyle.Width(width), buttonRadius(5),
			mygostyle.BorderWidth(1),
		}
		if active {
			attrs = append(attrs, mygostyle.BorderColor(pal.accent), mygostyle.Background(pal.accent), mygostyle.TextColor(pal.accentText))
		} else {
			attrs = append(attrs,
				mygostyle.BorderColor(pal.toolbarBorder), mygostyle.Background(pal.toolbarControl), mygostyle.TextColor(pal.textSecondary),
				mygostyle.Hover(mygostyle.Background(pal.controlHover), mygostyle.TextColor(pal.text)),
			)
		}
		button := ui.ButtonBase().Key("style:" + label).Label(label).Style(attrs...).AccessSelected(active)
		return button.Children(func() {
			ui.Text(label).Style(mygostyle.FontSize(12)).Role(ui.RoleNone)
		})
	}
	section := func(label string, body func()) {
		ui.Column().Key("section:"+label).Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6)).Children(func() {
			ui.Text(label).Style(mygostyle.FontSize(11), mygostyle.FontWeight(700), mygostyle.TextColor(pal.textSecondary))
			body()
		})
	}
	ui.Column().Key("style popover").Style(
		mygostyle.Position(mygostyle.Absolute),
		mygostyle.Width(260), mygostyle.Padding(12), mygostyle.Gap(10),
		mygostyle.Background(pal.inspectorBg), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.toolbarBorder),
		mygostyle.Radius(4), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 18, Blur: 42, Spread: 0, Color: pal.shadow}),
		mygostyle.Dynamic(func() mygostyle.Attr {
			_ = v.cameraSig.Get()
			_ = v.dragSig.Get()
			center, top := barPos()
			return mygostyle.Of(mygostyle.Left(center-130), mygostyle.Top(top+50))
		}),
	).Label("表示設定").
		Children(func() {
			ui.Text("表示設定").Style(mygostyle.FontSize(13), mygostyle.FontWeight(720), mygostyle.TextColor(pal.text)).Role(ui.RoleHeading)
			ui.Textf("%d枚のカードに適用", len(targets)).Style(mygostyle.FontSize(12), mygostyle.TextColor(pal.textSecondary))
			if single {
				card := targets[0]
				v.styleTitle = card.Title
				section("タイトル", func() {
					save := func() {
						if v.styleTitle != card.Title {
							update(func(next *document.CanvasCard) { next.Title = v.styleTitle })
						}
					}
					input := ui.TextInput(bindField(&v.styleTitle)).Placeholder("タイトルを追加").OnSubmit(save).
						Key("style title:"+card.ID).Label("選択カードのタイトル").
						Style(
							mygostyle.Width(mygostyle.Fill), mygostyle.Height(32), mygostyle.FontSize(12),
							mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.toolbarBorder), buttonRadius(5),
							mygostyle.Background(pal.toolbarControl),
							mygostyle.Focused(mygostyle.BorderColor(pal.accent)),
						)
					input.OnFocusLeave(save)
				})
			}
			section("カード色", func() {
				ui.Row().Key("colors").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(5)).Children(func() {
					for _, entry := range []struct{ value, label string }{{"", "標準"}, {"1", "赤"}, {"2", "橙"}, {"3", "黄"}, {"4", "緑"}, {"5", "青"}, {"6", "紫"}} {
						active := sameColor && color == entry.value
						attrs := []mygostyle.Attr{
							mygostyle.Height(30), mygostyle.Grow(1), mygostyle.MinWidth(0),
							buttonRadius(5), mygostyle.BorderWidth(1),
						}
						if active {
							attrs = append(attrs,
								mygostyle.BorderColor(pal.accent), mygostyle.Background(pal.controlHover),
								mygostyle.Shadow(mygostyle.BoxShadow{Spread: 2, Color: pal.focusRing}),
							)
						} else {
							attrs = append(attrs, mygostyle.BorderColor(pal.toolbarBorder), mygostyle.Background(pal.toolbarControl))
						}
						button := ui.ButtonBase().Key("color:" + entry.label).Label("カード色: " + entry.label).Tooltip(entry.label).Style(attrs...).AccessSelected(active)
						button.OnClick(func() { update(func(next *document.CanvasCard) { next.Color = entry.value }) })
						tint, ok := canvasCardColor(entry.value)
						button.Children(func() {
							ui.Box().Style(mygostyle.Width(15), mygostyle.Height(15), mygostyle.Radius(8), mygostyle.BorderWidth(1), mygostyle.BorderColor(pal.borderStrong.Alpha(.8)), mygostyle.Background(pal.nodeBg)).Draw(func(p *ui.Painter, r ui.Rect) {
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
				ui.Row().Key("modes").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6)).Children(func() {
					choice("横書き", sameMode && mode == "horizontal-tb", 115).OnClick(func() {
						update(func(next *document.CanvasCard) { next.WritingMode = "horizontal-tb" })
					})
					choice("縦書き", sameMode && mode == "vertical-rl", 115).OnClick(func() {
						update(func(next *document.CanvasCard) { next.WritingMode = "vertical-rl" })
					})
				})
			})
			section("フォント", func() {
				ui.Row().Key("fonts").Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(6)).Children(func() {
					choice("UI", sameFont && font == "ui", 115).OnClick(func() { update(func(next *document.CanvasCard) { next.FontSource = "ui" }) })
					choice("本文", sameFont && font == "editor", 115).OnClick(func() { update(func(next *document.CanvasCard) { next.FontSource = "editor" }) })
				})
			})
		})
}
