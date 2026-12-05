// Package editor connects manuscript layout and document state to MyGo's native UI.
package editor

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/platform"
	"thennative/internal/vertical"
)

type Editor struct {
	doc                *document.Document
	layout             vertical.Layout
	geometry           vertical.Geometry
	pages              pageView
	scroll             scrollState
	glyphs             glyphCache
	headingGlyphs      [6]glyphCache
	headingBoldGlyphs  [6]glyphCache
	boldGlyphs         glyphCache
	monoGlyphs         glyphCache
	colorizeQuotes     bool
	manuscript         *Manuscript
	images             imageHover
	highlightLine      bool
	lineBreakMarks     bool
	lineRules          bool
	transparentBg      bool
	scrollbarInset     float32
	gutterRight        bool
	gutterBottom       bool
	paneWidth          float32
	paneHeight         float32
	narrow             map[clusterFace]float32 // em widths of narrow clusters
	rubyGlyphs         glyphCache
	tcyGlyphs          [tcyKinds]glyphCache
	marked             *composition
	pending            *ui.TextInputRange
	upstream, dragging bool
	dragStart          document.Selection
	dragUpstream       bool
	tableColumn        int
	dragTableColumn    int
	preferredRow       int
	focus              ui.Handle
	focusRequested     bool
	revealAfterResize  bool
	pendingView        *ViewportState
	typewriterGuide    bool
	services           ui.Services
	hadFocus, passive  bool
	gainedFocus        bool
	stats              metrics.Sample
	links              editorLinks
	linePress          linkPress
	notice             string // a toast for the app, see TakeNotice
	notationRequest    *NotationRequest
	tidyRequest        *TidyRequest
	pluginMenuItems    []PluginMenuItem
	shared             *sharedDoc
	syncedText         ui.TextSnapshot
	peerSel            document.Selection
	peerUpstream       bool
	peerTableCol       int
	continuousMode     bool
	onBoundaryMove     func(delta, preferredRow int)
	onReveal           func(smooth bool)
}

type PluginMenuItem struct {
	Label string
	Run   func()
}

func (e *Editor) SetPluginSelectionMenu(items []PluginMenuItem) {
	e.pluginMenuItems = items
}

func New(text, family string, size float32) *Editor {
	e := &Editor{
		doc: document.New(text), geometry: vertical.Geometry{Size: size},
		preferredRow: -1,
	}
	e.geometry.Layout = &e.layout
	e.SetFont(family, size)
	e.resize(800, 500)
	return e
}

func (e *Editor) Text() ui.TextSnapshot { return e.doc.Text() }

// CommittedText lets auxiliary views reuse their indexes while IME preedit
// changes the working buffer. The editor still lays out and draws the preedit.
func (e *Editor) CommittedText() ui.TextSnapshot {
	if e.marked != nil {
		return e.marked.base.Text
	}
	return e.Text()
}
func (e *Editor) Dirty() bool { return e.doc.Dirty() || e.marked != nil }
func (e *Editor) MarkSaved()  { e.pending = nil; e.doc.MarkSaved() }
func (e *Editor) Focus()      { e.focusRequested = true }

// Revision names the committed text (see document.Revision).
func (e *Editor) Revision() uint64 { return e.doc.Revision() }

// MarkSavedAt records that revision was written; later edits stay unsaved.
func (e *Editor) MarkSavedAt(revision uint64) {
	if revision == e.doc.Revision() {
		e.pending = nil
	}
	e.doc.MarkSavedAt(revision)
}

// Rename marks the text unsaved after a change outside it (the front
// matter), keeping the undo history (see document.Rename).
func (e *Editor) Rename() { e.doc.Rename() }

// Composing reports an IME composition in progress.
func (e *Editor) Composing() bool { return e.marked != nil }

// HasFocus reports whether the text field had the keyboard focus in the
// last frame it was built.
func (e *Editor) HasFocus() bool { return e.hadFocus }

// GainedFocus reports whether the field took the focus in the last frame.
func (e *Editor) GainedFocus() bool { return e.gainedFocus }

// SetPassive keeps a newly shown editor from taking the focus (the other
// pane of a split, Tauri's focusOnMount={false}).
func (e *Editor) SetPassive(passive bool) { e.passive = passive }

// SelectedText is the selected text.
func (e *Editor) SelectedText() string {
	start, end := e.doc.Range()
	return e.Text().Slice(start, end)
}

func (e *Editor) SelectedLength() int {
	start, end := e.doc.Range()
	return end - start
}

// MeasureLimit returns the 100% inline extent available for text (in editor
// content DIPs) for the requested writing direction, using the outer editor
// pane size and subtracting the continuous-view scrollbar axis so vertical and
// horizontal limits stay consistent regardless of the current writing mode.
func (e *Editor) MeasureLimit(horizontal bool) (float32, bool) {
	paneW, paneH := e.paneWidth, e.paneHeight
	if paneW <= 0 || paneH <= 0 {
		if e.geometry.Width <= 0 || e.geometry.Height <= 0 {
			return 0, false
		}
		paneW, paneH = e.geometry.Width, e.geometry.Height
	}
	if horizontal {
		return max(0, paneW-scrollbarWidth-64), true
	}
	return max(0, paneH-scrollbarWidth), true
}

type ViewOptions struct {
	Horizontal, LineNumbers, Typewriter, TypewriterGuide bool
	SmoothTypewriter                                     bool
	LineHeight, Measure, TypewriterPosition              float32
	BlockInset                                           float32
	// Then's writing settings: comments folded (showComments off), 「」
	// coloured, the caret's line banded, ↵ at each paragraph's end and
	// optional visual line rules.
	HideComments, ColorizeQuotes, HighlightLine, LineBreakMarks, LineRules bool
	// Manuscript is Then's manuscript paper (原稿用紙); nil is off.
	Manuscript              *Manuscript
	Paged, VerticalPageFlow bool
}

// Manuscript is the paper's characters per line and lines per page and
// whether its grid and page ends are drawn.
type Manuscript struct {
	Chars, Lines     int
	Grid, Boundaries bool
}

func (e *Editor) SetViewOptions(options ViewOptions) {
	e.syncShared()
	e.scroll.follow = caretFollow{}
	g := &e.geometry
	preserveView := e.layout.HideComments != options.HideComments &&
		g.Horizontal == options.Horizontal && g.Paged == options.Paged &&
		(!g.Paged || e.pages.vertical == options.VerticalPageFlow)
	var caretBlock float32
	pageAnchor := -1
	if preserveView {
		if g.Paged {
			pageAnchor = e.pageStartIndex()
		} else {
			caretBlock = e.caretBlockPoint()
		}
	}
	if g.Horizontal != options.Horizontal {
		e.upstream, e.preferredRow = false, -1
		e.scroll.offset, g.Scroll = 0, 0
		e.glyphs.items, e.rubyGlyphs.items, e.boldGlyphs.items, e.monoGlyphs.items = nil, nil, nil, nil
		for i := range e.headingGlyphs {
			e.headingGlyphs[i].items = nil
			e.headingGlyphs[i].horizontal = options.Horizontal
			e.headingBoldGlyphs[i].items = nil
			e.headingBoldGlyphs[i].horizontal = options.Horizontal
		}
	}
	g.Horizontal, g.LineNumbers = options.Horizontal, options.LineNumbers
	if g.Paged != options.Paged {
		e.pages = pageView{}
		e.scroll.offset, g.Scroll = 0, 0
	}
	g.Paged = options.Paged
	e.pages.vertical = options.VerticalPageFlow
	g.LineHeight, g.Measure, g.BlockInset = options.LineHeight, options.Measure, options.BlockInset
	e.glyphs.horizontal, e.rubyGlyphs.horizontal, e.boldGlyphs.horizontal = g.Horizontal, g.Horizontal, g.Horizontal
	e.monoGlyphs.horizontal = g.Horizontal
	e.manuscript = options.Manuscript
	g.Chars = 0
	if options.Manuscript != nil {
		g.Chars = options.Manuscript.Chars
	}
	e.measureNarrow()
	if options.HideComments && !e.layout.HideComments && e.marked == nil {
		text := e.Text()
		sel := e.selection()
		from, to := e.layout.CommentGroup(text.LineAt(sel.Caret))
		if from < to {
			target := -1
			switch {
			case to < text.LineCount():
				target, _ = text.LineRange(to)
			case from > 0:
				_, target = text.LineRange(from - 1)
			}
			if target >= 0 {
				if e.shared != nil && e.shared.owner != e {
					e.peerSel = document.Selection{Anchor: target, Caret: target}
					e.peerUpstream, e.peerTableCol = false, 0
				} else {
					e.move(vertical.Position{Index: target}, false, false)
				}
			}
		}
	}
	e.layout.SetHideComments(options.HideComments)
	e.colorizeQuotes, e.highlightLine, e.lineBreakMarks, e.lineRules = options.ColorizeQuotes, options.HighlightLine, options.LineBreakMarks, options.LineRules
	e.scroll.center = options.Typewriter && !g.Paged
	e.scroll.smooth = options.SmoothTypewriter
	e.scroll.position = options.TypewriterPosition
	e.typewriterGuide = options.TypewriterGuide
	e.resize(g.Width, g.Height)
	switch {
	case pageAnchor >= 0:
		e.restoreFoldedPageAnchor(pageAnchor)
	case preserveView && !g.Paged:
		// Compensate for both reflow and any clamping done during resize.
		e.setScroll(g.Scroll + (e.caretBlockPoint() - caretBlock))
	default:
		e.revealImmediately()
	}
}

func (e *Editor) Load(text string) {
	e.claimSelection()
	e.doc = document.New(text)
	e.marked, e.pending = nil, nil
	e.links.suggest = linkSuggest{}
	e.upstream, e.dragging, e.preferredRow = false, false, -1
	e.tableColumn = 0
	e.scroll.offset = 0
	e.scroll.follow = caretFollow{}
	e.pages.current = 0
	e.stats = metrics.Sample{}
	start := metrics.Now()
	work := e.layout.Reset(e.Text())
	e.showSourceLine()
	e.recordLayout(start, work)
	e.revealImmediately()
	if e.shared != nil {
		e.syncedText = e.doc.Text()
		for _, peer := range e.shared.peers {
			if peer == e {
				continue
			}
			peer.doc = e.doc
			peer.marked, peer.pending = nil, nil
			peer.links.suggest = linkSuggest{}
			peer.peerSel = document.Selection{}
			peer.peerUpstream, peer.peerTableCol = false, 0
			peer.syncedText = ui.TextSnapshot{}
			peer.scroll.offset = 0
			peer.scroll.follow = caretFollow{}
			peer.pages.current = 0
		}
	}
}

func (e *Editor) SetFont(family string, size float32) {
	e.SetFonts(family, family, size)
}

func (e *Editor) SetFonts(family, headingFamily string, size float32) {
	if e.glyphs.font.Family != family || e.boldGlyphs.font.Family != headingFamily || e.glyphs.font.Size != size {
		font := ui.Font{Family: family, Size: size, Lang: "ja"}
		e.glyphs = glyphCache{font: font, horizontal: e.geometry.Horizontal}
		for kind, features := range [tcyKinds]string{tcyText: "tnum", tcyNumber: "fwid"} {
			tcy := font
			tcy.Features = features
			e.tcyGlyphs[kind] = glyphCache{font: tcy, horizontal: true}
		}
		bold := font
		bold.Family, bold.Weight = headingFamily, 700
		e.boldGlyphs = glyphCache{font: bold, horizontal: e.geometry.Horizontal}
		mono := font
		mono.Family = platform.MonoFont()
		e.monoGlyphs = glyphCache{font: mono, horizontal: e.geometry.Horizontal}
		for i := range e.headingGlyphs {
			heading := bold
			heading.Size *= vertical.HeadingScale(i + 1)
			e.headingBoldGlyphs[i] = glyphCache{font: heading, horizontal: e.geometry.Horizontal}
			heading.Weight = 600
			e.headingGlyphs[i] = glyphCache{font: heading, horizontal: e.geometry.Horizontal}
		}
		font.Size *= .5
		e.rubyGlyphs = glyphCache{font: font, horizontal: e.geometry.Horizontal}
		e.geometry.Size = size
		e.narrow = nil
		e.measureNarrow()
		if e.geometry.Width > 0 {
			e.resize(e.geometry.Width, e.geometry.Height)
			e.revealImmediately()
		}
	}
}

type clusterFace struct {
	text string
	font ui.Font
}

func (e *Editor) measureCluster(cluster string, font ui.Font, tight bool) float32 {
	if e.narrow == nil {
		e.narrow = make(map[clusterFace]float32)
	}
	key := clusterFace{cluster, font}
	em, ok := e.narrow[key]
	if !ok {
		width := float32(0)
		for _, g := range ui.Shape(cluster, font) {
			width = max(width, g.X+g.Advance)
		}
		em = min(1, width/font.Size)
		if em <= 0 {
			em = .5
		}
		e.narrow[key] = em
	}
	if tight {
		return em
	}
	return (em + .05) / 1.05
}

func (e *Editor) resize(width, height float32) {
	start := metrics.Now()
	previousExtent := e.geometry.BlockExtent()
	text := e.Text()
	pageAnchor := -1
	if e.geometry.Paged && len(e.pages.starts) >= 2 && (width != e.geometry.Width || height != e.geometry.Height) {
		first, _ := e.pages.lineRange()
		col, _ := e.caret()
		if e.pages.pageOf(col) != e.pages.current && first < e.layout.Columns() {
			pageAnchor = e.pageStartIndex()
		}
	}
	e.geometry.Width, e.geometry.Height = width, height
	if e.geometry.Paged {
		e.sizePage()
	}
	work, changed := e.layout.ConfigureWriting(e.geometry, text)
	if changed {
		e.upstream, e.preferredRow = false, -1
		e.showSourceLine()
		e.recordLayout(start, work)
	}
	if e.continuousMode {
		if e.geometry.Paged {
			e.updatePages()
		}
		return
	}
	if pageAnchor >= 0 {
		line, _ := e.layout.LocateStart(text, pageAnchor)
		e.showPageFor(line)
	} else if changed || previousExtent != e.geometry.BlockExtent() && (e.scroll.center || e.geometry.Paged) {
		e.revealImmediately()
	} else {
		e.setScroll(e.scroll.offset)
	}
}

func (e *Editor) recordLayout(start metrics.Instant, work vertical.Work) {
	e.stats.Layout, e.stats.LayoutOK = start.Elapsed()
	e.stats.Paragraphs, e.stats.Runes = work.Paragraphs, work.Runes
}

func (e *Editor) changed(start metrics.Instant, change document.Change, changed bool) {
	e.stats.Edit, e.stats.EditOK = start.Elapsed()
	e.upstream, e.preferredRow = false, -1
	start = metrics.Now()
	e.stats.Layout, e.stats.Paragraphs, e.stats.Runes = 0, 0, 0
	e.stats.LayoutOK = false
	var work vertical.Work
	if changed {
		work = e.layout.Update(e.Text(), change)
	}
	e.showSourceLine()
	if changed {
		e.recordLayout(start, work)
	}
	if e.shared != nil {
		e.syncedText = e.doc.Text()
	}
	e.reveal()
}

func (e *Editor) showSourceLine() {
	if e.continuousMode && e.passive {
		e.layout.SetSourceLines(-1, -1, -1)
		return
	}
	text := e.Text()
	sel := e.selection()
	line := text.LineAt(sel.Caret)
	first, last := line, line
	if m := e.marked; m != nil {
		first, last = min(line, text.LineAt(m.start)), max(line, text.LineAt(m.end))
	}
	e.layout.SetSourceLines(line, first, last)
}

// Lines is the number of display lines, as the manuscript paper counts them.
func (e *Editor) Lines() int { return e.layout.Columns() }

func (e *Editor) Sample() metrics.Sample {
	s := e.stats
	s.Memory()
	return s
}

func (e *Editor) caret() (column, row int) {
	sel := e.selection()
	upstream := e.upstream
	if e.shared != nil && e.shared.owner != e {
		upstream = e.peerUpstream
	}
	if sel.Caret < sel.Anchor && !upstream {
		// The first selected rune can be inside a grapheme. Keep its cell visible.
		return e.layout.LocateStart(e.Text(), sel.Caret)
	}
	return e.layout.Locate(e.Text(), e.caretPosition())
}

func (e *Editor) caretPosition() vertical.Position {
	if e.shared != nil && e.shared.owner != e {
		return vertical.Position{Index: e.peerSel.Caret, Upstream: e.peerUpstream, TableColumn: e.peerTableCol}
	}
	return vertical.Position{Index: e.doc.Caret, Upstream: e.upstream, TableColumn: e.tableColumn}
}

func (e *Editor) View(c *ui.Context, disabled bool) {
	if e.geometry.Paged {
		ui.Box(c).Grow(1).MinWidth(0).MinHeight(0).Clip().Children(func() {
			e.canvasView(c, disabled)
			e.pageButtons(c, disabled)
		})
		return
	}
	e.canvasView(c, disabled)
}

// SetTransparentBackground leaves the editor canvas transparent so an outer
// container can paint a multi-layer gradient behind the text.
func (e *Editor) SetTransparentBackground(transparent bool) { e.transparentBg = transparent }

// SetScrollbarInset pulls both ends of the editor scrollbar inward so rounded
// floating-card corners never clip the track or thumb.
func (e *Editor) SetScrollbarInset(inset float32) { e.scrollbarInset = max(0, inset) }

// PostTextDrop is the manuscript content supplied when a post is dragged in.
type PostTextDrop struct{ ID, Body, Card string }

func (e *Editor) canvasView(c *ui.Context, disabled bool) {
	if !e.passive {
		e.claimSelection()
	}
	e.syncShared()
	e.services = c.Services()
	label := "縦書き本文"
	if e.geometry.Horizontal {
		label = "横書き本文"
	}
	canvas := ui.Box(c).Grow(1).Clip().
		MinWidth(0).MinHeight(0).Cursor(ui.CursorText).
		Label(label).Role(ui.RoleTextField).HandleTextInput(e).
		HandleInput(e.handleInput).Disabled(disabled)
	if !e.transparentBg {
		canvas.Background(c.Theme().Surface)
	}
	if !e.passive {
		canvas.AutoFocus()
	}
	canvas.Bind(&e.focus)
	if e.focusRequested && !disabled {
		e.focusRequested = false
		e.focus.RequestFocus()
	}
	canvas.PopoverMenu(e.contextMenu)
	focused := canvas.Focused()
	e.gainedFocus = focused && !e.hadFocus
	e.hadFocus = focused
	if !focused || disabled {
		e.links.suggest = linkSuggest{}
	} else {
		e.linkSuggestions(c, canvas.Bounds())
	}
	e.imagePreview(c, canvas, disabled)
	if !disabled && !e.Composing() {
		if post, ok := ui.Drop[PostTextDrop](canvas); ok {
			x, y, _ := canvas.PointerPosition()
			e.move(e.positionAt(x, y), false, false)
			e.ReplaceText(nil, post.Body)
			e.Focus()
		}
	}
	theme := c.Theme()
	gutterRight, gutterBottom := e.gutterRight, e.gutterBottom
	e.gutterRight, e.gutterBottom = false, false
	canvas.Draw(func(p *ui.Painter, bounds ui.Rect) {
		e.paneWidth, e.paneHeight = bounds.W, bounds.H
		if gutterRight {
			e.paneWidth += scrollbarWidth
		}
		if gutterBottom {
			e.paneHeight += scrollbarWidth
		}
		e.resize(bounds.W, bounds.H)
		if e.pendingView != nil && e.applyPendingView() {
			e.revealAfterResize = false
		}
		if e.revealAfterResize {
			e.revealAfterResize = false
			e.reveal()
		}
		if e.geometry.Paged {
			e.drawPage(p, bounds, focused, theme)
		} else {
			if e.advanceCaretFollow(p.Now(), p.Scale()) {
				p.AnimationFrame()
			}
			p.Clip(bounds, 0, func() {
				e.draw(p, bounds, focused, theme)
			})
		}
	})
}

// measureNarrow lets the layout give Latin, digits and half-width spaces
// their own widths, as Then's proportional text-orientation: mixed does. In
// vertical text the cells carry the editor's .05em letter spacing.
func (e *Editor) measureNarrow() {
	font := e.glyphs.font
	if font.Size <= 0 {
		return
	}
	horizontal := e.geometry.Horizontal
	tight := horizontal || e.geometry.Chars > 0
	e.layout.Manuscript = e.geometry.Chars > 0
	e.layout.MeasureKey = fmt.Sprintf("%q|%q|%g|%v|%d", font.Family, e.boldGlyphs.font.Family, font.Size, horizontal, e.geometry.Chars)
	e.layout.Measure = func(cluster string) float32 {
		return e.measureCluster(cluster, font, tight)
	}
	e.layout.MeasureStyled = func(cluster string, heading int, bold bool) float32 {
		face := e.boldGlyphs.font // bold and manuscript headings at body size
		if heading > 0 {
			face = e.headingGlyphs[heading-1].font
			if bold {
				face = e.headingBoldGlyphs[heading-1].font
			}
		}
		return e.measureCluster(cluster, face, tight)
	}
}
