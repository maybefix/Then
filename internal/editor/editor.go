// Package editor connects manuscript layout and document state to MyGo's native UI.
package editor

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/notation"
	"thennative/internal/platform"
	"thennative/internal/vertical"
)

type editorViewMode struct {
	paper            bool
	horizontal       bool
	paged            bool
	verticalPageFlow bool
	transparentBg    bool
	scrollbarInset   float32
}

type Editor struct {
	menuStyle            func(*ui.Menu)
	doc                  *document.Document
	layout               vertical.Layout
	geometry             vertical.Geometry
	cursorMotion         caretMotion
	pages                pageView
	paper                Paper
	scroll               scrollState
	glyphs               glyphCache
	headingGlyphs        [6]glyphCache
	headingBoldGlyphs    [6]glyphCache
	boldGlyphs           glyphCache
	monoGlyphs           glyphCache
	colorizeQuotes       bool
	manuscript           *Manuscript
	images               imageHover
	highlightLine        bool
	lineBreakMarks       bool
	lineRules            bool
	transparentBg        bool
	scrollbarInset       float32
	gutterRight          bool
	gutterBottom         bool
	paneWidth            float32
	paneHeight           float32
	narrow               map[clusterFace]float32 // em widths of narrow clusters
	rubyGlyphs           glyphCache
	tcyGlyphs            [tcyKinds]glyphCache
	sidenoteGlyphs       glyphCache
	sidenoteBoldGlyphs   glyphCache
	sidenoteMonoGlyphs   glyphCache
	sidenoteRubyGlyphs   glyphCache
	sidenoteTcyGlyphs    [tcyKinds]glyphCache
	sidenote             sidenoteState
	sidenoteVisibleSig   *ui.Signal[bool]
	sidenoteSizeSig      *ui.Signal[float32]
	OnSidenoteSizeChange func(horizontal bool, size float32)
	marked               *composition
	pending              *ui.TextInputRange
	upstream, dragging   bool
	dragStart            document.Selection
	dragUpstream         bool
	tableColumn          int
	dragTableColumn      int
	preferredOffset      float32
	canvas               ui.Element
	scrollbarEl          ui.Element
	ctx                  *ui.Context
	viewMode             *ui.Signal[editorViewMode]
	pageSig              *ui.Signal[[2]int]
	suggestSig           *ui.Signal[uint64]
	imageSig             *ui.Signal[uint64]
	focusRequested       bool
	revealAfterResize    bool
	pendingView          *ViewportState
	typewriterGuide      bool
	hadFocus, passive    bool
	panelLabel           string
	gainedFocus          bool
	stats                metrics.Sample
	links                editorLinks
	linePress            linkPress
	notice               string // a toast for the app, see TakeNotice
	placeholder          string
	notationRequest      *NotationRequest
	tidyRequest          *TidyRequest
	pluginMenuItems      []PluginMenuItem
	extraContextMenu     func(*ui.Menu)
	shared               *sharedDoc
	syncedText           ui.TextSnapshot
	peerSel              document.Selection
	peerUpstream         bool
	peerTableCol         int
	continuousMode       bool
	onBoundaryMove       func(delta int, preferredOffset float32)
	onReveal             func(smooth bool)
	onRepaint            func()
	OnChange             func()
	OnCursorChange       func()
	OnScrollChange       func()
	OnFocusChange        func(bool)
	OnNotice             func(string)
	OnRequest            func()
}

type PluginMenuItem struct {
	Label string
	Run   func()
}

func (e *Editor) SetPluginSelectionMenu(items []PluginMenuItem) {
	e.pluginMenuItems = items
}

func (e *Editor) SetExtraContextMenu(fn func(*ui.Menu)) {
	e.extraContextMenu = fn
}

func New(text, family string, size float32) *Editor {
	e := &Editor{
		doc: document.New(text), geometry: vertical.Geometry{Size: size},
		preferredOffset: -1,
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
	if owner := e.panelOwner(); owner != nil && owner != e {
		return owner.CommittedText()
	}
	if e.marked != nil {
		return e.marked.base.Text
	}
	if e.sidenote.marked != nil {
		return e.sidenote.marked.base.Text
	}
	return e.Text()
}
func (e *Editor) ensureSignals() {
	if e.viewMode == nil {
		e.viewMode = ui.NewSignal(e.currentViewMode())
	}
	if e.pageSig == nil {
		e.pageSig = ui.NewSignal([2]int{e.pages.current, max(1, len(e.pages.starts)-1)})
	}
	if e.suggestSig == nil {
		e.suggestSig = ui.NewSignal(uint64(0))
	}
	if e.imageSig == nil {
		e.imageSig = ui.NewSignal(uint64(0))
	}
	if e.sidenoteVisibleSig == nil {
		e.sidenoteVisibleSig = ui.NewSignal(e.sidenoteVisible())
	}
	if e.sidenoteSizeSig == nil {
		e.sidenoteSizeSig = ui.NewSignal(e.sidenoteDimension(e.geometry.Horizontal))
	}
}

func (e *Editor) currentViewMode() editorViewMode {
	return editorViewMode{
		paper:            e.paperActive(),
		horizontal:       e.geometry.Horizontal,
		paged:            e.geometry.Paged,
		verticalPageFlow: e.pages.vertical,
		transparentBg:    e.transparentBg,
		scrollbarInset:   e.scrollbarInset,
	}
}

func (e *Editor) syncViewMode() {
	if e.viewMode != nil {
		e.viewMode.Set(e.currentViewMode())
	}
}

func (e *Editor) syncPageSig() {
	if e.pageSig != nil {
		e.pageSig.Set([2]int{e.pages.current, max(1, len(e.pages.starts)-1)})
	}
}

func (e *Editor) bumpSuggest() {
	if e.suggestSig != nil {
		e.suggestSig.Update(func(n uint64) uint64 { return n + 1 })
	}
}

func (e *Editor) bumpImagePreview() {
	if e.imageSig != nil {
		e.imageSig.Update(func(n uint64) uint64 { return n + 1 })
	}
}

func (e *Editor) repaint() {
	if e.canvas.Valid() {
		e.canvas.Repaint()
	}
	if e.sidenote.canvas.Valid() {
		e.sidenote.canvas.Repaint()
	}
	if e.scrollbarEl.Valid() {
		e.scrollbarEl.Repaint()
	}
	if e.onRepaint != nil {
		e.onRepaint()
	}
}

func (e *Editor) now() time.Time {
	if e.ctx != nil {
		return e.ctx.Now()
	}
	return time.Now()
}

func (e *Editor) setNotice(msg string) {
	e.notice = msg
	if e.OnNotice != nil && msg != "" {
		e.OnNotice(msg)
	}
}

func (e *Editor) Dirty() bool { return e.doc.Dirty() || e.Composing() }
func (e *Editor) MarkSaved() {
	e.pending = nil
	e.doc.MarkSaved()
	if e.OnChange != nil {
		e.OnChange()
	}
}
func (e *Editor) Focus() {
	e.sidenote.focusRequested = false
	e.focusRequested = true
	if e.canvas.Valid() {
		e.focusRequested = false
		e.canvas.Focus()
	}
}

// Revision names the committed text (see document.Revision).
func (e *Editor) Revision() uint64 { return e.doc.Revision() }

// MarkSavedAt records that revision was written; later edits stay unsaved.
func (e *Editor) MarkSavedAt(revision uint64) {
	if revision == e.doc.Revision() {
		e.pending = nil
	}
	e.doc.MarkSavedAt(revision)
	if e.OnChange != nil {
		e.OnChange()
	}
}

// Rename marks the text unsaved after a change outside it (the front
// matter), keeping the undo history (see document.Rename).
func (e *Editor) Rename() {
	e.doc.Rename()
	if e.OnChange != nil {
		e.OnChange()
	}
}

// Composing reports an IME composition in progress.
func (e *Editor) Composing() bool {
	if owner := e.panelOwner(); owner != nil && owner != e {
		return owner.Composing()
	}
	return e.marked != nil || e.sidenote.marked != nil
}

// HasFocus reports whether the text field (or its sidenote editor) had the
// keyboard focus in the last frame it was built.
func (e *Editor) HasFocus() bool { return e.hadFocus || e.sidenote.hadFocus }

// GainedFocus reports whether the field took the focus in the last frame.
func (e *Editor) GainedFocus() bool { return e.gainedFocus }

// SetPassive keeps a newly shown editor from taking the focus (the other
// pane of a split, Tauri's focusOnMount={false}).
func (e *Editor) SetPassive(passive bool) { e.passive = passive }

// SetPlaceholder sets muted placeholder text drawn when the document is empty
// and no IME composition is active. The placeholder is purely visual and never
// enters the document text.
func (e *Editor) SetPlaceholder(text string) {
	if e.placeholder == text {
		return
	}
	e.placeholder = text
	e.repaint()
}

// SelectedText is the selected text.
func (e *Editor) SelectedText() string {
	start, end := e.doc.Range()
	return e.Text().Slice(start, end)
}

func (e *Editor) SelectedCharacterCount(whitespace bool) int {
	first, end := e.doc.Range()
	text := e.Text()
	count := notation.CountSelection(text.Slice(first, end), whitespace)
	if first < end {
		e.layout.PageBreakLines(text.LineAt(first), text.LineAt(end-1), func(line int) {
			from, to := text.LineRange(line)
			if to < text.Len() {
				to++ // the directive's terminating newline
			}
			count -= notation.CountSelection(text.Slice(max(first, from), min(end, to)), whitespace)
		})
	}
	return count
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
	Paper                   Paper
	// Sidenote mode displays footnote definitions in an adjacent gutter.
	SidenoteMode   bool
	SidenoteWidth  float32
	SidenoteHeight float32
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
	// Preserve the visible sheet when the user zooms away from the caret.
	oldPaper := e.paper
	oldPaper.Scale, oldPaper.Spread = options.Paper.Scale, options.Paper.Spread
	keepSheet := e.paperStrip() && oldPaper == options.Paper && e.paper != options.Paper && g.Horizontal == options.Horizontal && len(e.pages.starts) > 1
	index, relativeY := e.pages.current, float32(0)
	if keepSheet {
		_, _, _, h := e.paperGrid()
		relativeY = (e.pages.sheet.Y - paperGap) / h
	}
	preserveView := (e.layout.HideComments != options.HideComments || e.layout.HideFootnotes != options.SidenoteMode) &&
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
		e.upstream, e.preferredOffset = false, -1
		e.scroll.offset, g.Scroll = 0, 0
		e.glyphs.items, e.rubyGlyphs.items, e.boldGlyphs.items, e.monoGlyphs.items = nil, nil, nil, nil
		for i := range e.headingGlyphs {
			e.headingGlyphs[i].items = nil
			e.headingGlyphs[i].horizontal = options.Horizontal
			e.headingBoldGlyphs[i].items = nil
			e.headingBoldGlyphs[i].horizontal = options.Horizontal
		}
		e.syncSidenoteGlyphDirection(options.Horizontal)
	}
	g.Horizontal, g.LineNumbers = options.Horizontal, options.LineNumbers
	if g.Paged != options.Paged || e.paper != options.Paper {
		e.pages = pageView{}
		e.scroll.offset, g.Scroll = 0, 0
	}
	g.Paged = options.Paged
	e.paper = options.Paper
	g.SecondLine, g.ColumnStride = 0, 0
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
	prevSidenote := e.sidenote.enabled
	e.sidenote.enabled = options.SidenoteMode
	if options.SidenoteWidth > 0 {
		e.sidenote.width = clampSidenoteWidth(options.SidenoteWidth)
	}
	if options.SidenoteHeight > 0 {
		e.sidenote.height = clampSidenoteHeight(options.SidenoteHeight)
	}
	if options.SidenoteMode && !prevSidenote && e.marked == nil {
		// Move body caret off a footnote definition line so it folds cleanly into the gutter.
		text := e.Text()
		sel := e.selection()
		line := text.LineAt(sel.Caret)
		if e.layout.IsFootnoteDefLine(line) {
			target := -1
			for next := line + 1; next < text.LineCount(); next++ {
				if !e.layout.IsFootnoteDefLine(next) {
					target, _ = text.LineRange(next)
					break
				}
			}
			if target < 0 {
				for prev := line - 1; prev >= 0; prev-- {
					if !e.layout.IsFootnoteDefLine(prev) {
						_, target = text.LineRange(prev)
						break
					}
				}
			}
			if target >= 0 {
				if e.shared != nil && e.shared.owner != e {
					e.peerSel = document.Selection{Anchor: target, Caret: target}
					e.peerUpstream, e.peerTableCol = false, 0
				} else {
					e.doc.Anchor, e.doc.Caret = target, target
				}
			}
		}
		e.layout.SetOpenFootnote(-1)
	} else if !options.SidenoteMode && prevSidenote {
		// Returning from sidenote mode: if editing in the gutter, keep caret at that definition in body.
		wasFocused := e.sidenote.hadFocus
		activeID := e.sidenote.activeID
		localCaret := e.sidenote.sel.Caret
		e.sidenoteUnmarkText()
		e.sidenote.hadFocus = false
		e.sidenote.activeID = ""
		if wasFocused && activeID != "" {
			if entry := e.layout.Footnotes().ByID[activeID]; entry != nil && entry.Def != nil {
				ls, le := e.Text().LineRange(entry.Def.Line)
				idx := min(le, ls+entry.Def.PrefixRunes+localCaret)
				e.doc.Anchor, e.doc.Caret = idx, idx
			}
			e.Focus()
		}
	}
	e.layout.SetHideFootnotes(options.SidenoteMode && !e.continuousMode)
	e.colorizeQuotes, e.highlightLine, e.lineBreakMarks, e.lineRules = options.ColorizeQuotes, options.HighlightLine, options.LineBreakMarks, options.LineRules
	e.scroll.center = options.Typewriter && !g.Paged
	e.scroll.smooth = options.SmoothTypewriter
	e.scroll.position = options.TypewriterPosition
	e.typewriterGuide = options.TypewriterGuide
	e.resize(g.Width, g.Height)
	switch {
	case keepSheet:
		e.setPage(index)
		cols, _, _, h := e.paperGrid()
		e.pages.panY = (float32(e.pages.current/cols) - relativeY) * h
		e.placePaper()
	case pageAnchor >= 0:
		e.restoreFoldedPageAnchor(pageAnchor)
	case preserveView && !g.Paged:
		// Compensate for both reflow and any clamping done during resize.
		e.setScroll(g.Scroll + (e.caretBlockPoint() - caretBlock))
	default:
		e.revealImmediately()
	}
	e.syncViewMode()
	e.syncSidenoteSignals()
	e.repaint()
}

func (e *Editor) Load(text string) {
	e.claimSelection()
	e.doc = document.New(text)
	e.marked, e.pending = nil, nil
	e.sidenote.marked, e.sidenote.pending = nil, nil
	e.sidenote.activeID, e.sidenote.hoverID, e.sidenote.bodyHoverID = "", "", ""
	e.sidenote.hadFocus = false
	e.sidenote.sel = document.Selection{}
	e.layout.SetOpenFootnote(-1)
	e.links.suggest = linkSuggest{}
	e.upstream, e.dragging, e.preferredOffset = false, false, -1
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
	e.syncSidenoteSignals()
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
			peer.repaint()
		}
	}
	e.repaint()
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
		e.initSidenoteFonts(family, headingFamily, size)
		e.geometry.Size = size
		e.narrow = nil
		e.measureNarrow()
		if e.geometry.Width > 0 {
			e.resize(e.geometry.Width, e.geometry.Height)
			if !e.paperActive() {
				e.revealImmediately()
			}
		}
		e.repaint()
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
	flow := e.geometry
	if e.paperActive() {
		flow = e.paperFlow()
	}
	work, changed := e.layout.ConfigureWriting(flow, text)
	if changed {
		e.upstream, e.preferredOffset = false, -1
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
		if !(e.sidenote.enabled && e.layout.IsFootnoteDefLine(e.CaretLine()) && e.CaretLine() != e.layout.OpenFootnoteLine()) {
			e.revealImmediately()
		}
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
	e.upstream, e.preferredOffset = false, -1
	start = metrics.Now()
	e.stats.Layout, e.stats.Paragraphs, e.stats.Runes = 0, 0, 0
	e.stats.LayoutOK = false
	var work vertical.Work
	if changed {
		work = e.layout.Update(e.Text(), change)
		if e.sidenote.enabled && !e.sidenote.hadFocus && !e.sidenote.inUndoRedo {
			line := e.CaretLine()
			if e.layout.IsFootnoteDefLine(line) {
				e.layout.SetOpenFootnote(line)
			} else {
				e.syncOpenFootnote()
			}
		}
	}
	e.showSourceLine()
	if changed {
		e.recordLayout(start, work)
	}
	e.syncSidenoteSignals()
	if e.shared != nil {
		e.syncedText = e.doc.Text()
		for _, peer := range e.shared.peers {
			if peer != e {
				peer.syncShared()
				peer.repaint()
			}
		}
	}
	if e.images.key != "" && e.images.revision != e.Revision() {
		e.clearImageHover()
	}
	if !(e.sidenote.enabled && e.layout.IsFootnoteDefLine(e.CaretLine()) && e.CaretLine() != e.layout.OpenFootnoteLine()) {
		e.reveal()
	}
	e.repaint()
	if e.links.suggest.open {
		e.bumpSuggest()
	}
	if e.OnChange != nil {
		e.OnChange()
	}
}

func (e *Editor) showSourceLine() {
	if (e.continuousMode && e.passive) || e.sidenote.hadFocus || (e.panelLabel != "" && !e.hadFocus) {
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

func (e *Editor) View(disabled bool) {
	e.view(disabled, nil)
}

func (e *Editor) ViewBound(disabled func() bool) {
	e.view(false, disabled)
}

// DisplayView renders the editor's typeset text without focus, pointer, key,
// scroll, drop, or context-menu handling so an enclosing control (such as a
// canvas card outside edit mode) receives all interaction.
func (e *Editor) DisplayView() {
	e.ensureSignals()
	e.ctx = ui.Current()
	e.hadFocus = false
	e.focusRequested = false
	attrs := []s.Attr{s.Grow(1), s.Overflow(s.Clip), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill)}
	if !e.transparentBg {
		attrs = append(attrs, s.Background(s.Palette.Surface))
	}
	ui.Box().
		PassThrough(true).
		Role(ui.RoleNone).
		Style(attrs...).
		Ref(&e.canvas).
		Draw(func(p *ui.Painter, bounds ui.Rect) {
			e.paneWidth, e.paneHeight = bounds.W, bounds.H
			e.resize(bounds.W, bounds.H)
			theme := p.Theme()
			p.Clip(bounds, 0, func() {
				e.draw(p, bounds, false, theme)
			})
		})
}

func (e *Editor) view(staticDisabled bool, disabled func() bool) {
	e.ensureSignals()
	ui.DynamicOn(func() editorViewMode { return e.viewMode.Get() }, func(mode editorViewMode) {
		e.viewInner(staticDisabled, disabled, mode)
	})
}

// SetTransparentBackground leaves the editor canvas transparent so an outer
// container can paint a multi-layer gradient behind the text.
func (e *Editor) SetTransparentBackground(transparent bool) {
	if e.transparentBg == transparent {
		return
	}
	e.transparentBg = transparent
	e.syncViewMode()
	e.repaint()
}

// SetScrollbarInset pulls both ends of the editor scrollbar inward so rounded
// floating-card corners never clip the track or thumb.
func (e *Editor) SetScrollbarInset(inset float32) {
	inset = max(0, inset)
	if e.scrollbarInset == inset {
		return
	}
	e.scrollbarInset = inset
	e.syncViewMode()
	e.repaint()
}

// PostTextDrop is the manuscript content supplied when a post is dragged in.
type PostTextDrop struct{ ID, Body, Card string }

func (e *Editor) canvasView(staticDisabled bool, disabled func() bool) {
	c := ui.Current()
	e.ctx = c
	if !e.passive && e.panelOwner() == nil {
		e.claimSelection()
	}
	e.syncShared()
	label := "縦書き本文"
	if e.geometry.Horizontal {
		label = "横書き本文"
	}
	if e.panelLabel != "" {
		label = e.panelLabel
	}
	attrs := []s.Attr{s.Grow(1), s.Overflow(s.Clip), s.MinWidth(0), s.MinHeight(0), s.Cursor(s.CursorText)}
	if !e.transparentBg {
		attrs = append(attrs, s.Background(s.Palette.Surface))
	}
	isDisabled := staticDisabled
	if disabled != nil {
		ui.Watch(disabled, func(v, _ bool) { isDisabled = v })
	}
	canvas := ui.Box().
		Label(label).Role(ui.RoleTextField).
		TextInputClient(e).
		OnPointer(e.handlePointer).
		OnPointerMove(func(x, y float32) {
			e.handleImagePointerMove(x, y, isDisabled)
			if !isDisabled {
				e.handleBodyFootnoteHover(x, y)
			}
		}).
		OnHover(func(in bool) {
			if !in {
				e.clearImageHover()
				if e.sidenote.bodyHoverID != "" {
					e.sidenote.bodyHoverID = ""
					e.repaint()
				}
			}
		}).
		OnScroll(e.handleScroll).
		OnKey(e.handleKey).
		OnFocus(func(focused bool) {
			e.gainedFocus = focused && !e.hadFocus
			e.hadFocus = focused
			if focused && (e.panelLabel != "" || e.panelOwner() != nil) {
				e.claimSelection()
			}
			if !focused && e.panelLabel != "" {
				e.showSourceLine()
			}
			if !focused {
				e.clearSuggest()
				if !e.sidenote.hadFocus {
					e.syncOpenFootnote()
				}
			} else {
				if e.sidenote.focusRequested {
					if e.sidenote.canvas.Valid() {
						e.sidenote.canvas.Focus()
					}
					return
				}
				e.sidenote.hadFocus = false
				e.showSourceLine()
			}
			e.repaint()
			if e.OnFocusChange != nil {
				e.OnFocusChange(e.HasFocus())
			}
		}).
		PopoverMenu(e.contextMenu).
		Style(attrs...).
		Ref(&e.canvas)
	if disabled != nil {
		canvas.Disabled(disabled)
	} else {
		canvas.Disabled(staticDisabled)
	}
	if !e.passive {
		canvas.AutoFocus()
	}
	if e.focusRequested && !isDisabled {
		e.focusRequested = false
		c.Post(func() {
			if e.canvas.Valid() && !isDisabled {
				e.canvas.Focus()
			}
		})
	}
	canvas.OnDrop(func(post PostTextDrop, at ui.Point) {
		if isDisabled || e.Composing() {
			return
		}
		b := e.canvas.Bounds()
		e.move(e.positionAt(at.X-b.X, at.Y-b.Y), false, false)
		e.ReplaceText(nil, post.Body)
		e.Focus()
	})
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
		if e.sidenoteVisible() && e.sidenote.canvas.Valid() {
			sb := e.sidenote.canvas.Bounds()
			if e.geometry.Horizontal {
				e.paneWidth += sb.W + sidenoteSashSize
			} else {
				e.paneHeight += sb.H + sidenoteSashSize
			}
		}
		e.resize(bounds.W, bounds.H)
		if e.pendingView != nil && e.applyPendingView() {
			e.revealAfterResize = false
		}
		if e.revealAfterResize {
			e.revealAfterResize = false
			e.reveal()
		}
		theme := p.Theme()
		focused := e.hadFocus
		if e.paperStrip() {
			e.drawPaperStrip(p, bounds, focused, theme)
		} else if e.geometry.Paged {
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
	ui.Dynamic(func() {
		_ = e.suggestSig.Get()
		dis := staticDisabled
		if disabled != nil {
			dis = disabled()
		}
		if !e.hadFocus || dis {
			return
		}
		e.linkSuggestions(e.canvas.Bounds())
	})
	ui.Dynamic(func() {
		_ = e.imageSig.Get()
		dis := staticDisabled
		if disabled != nil {
			dis = disabled()
		}
		if dis || e.marked != nil {
			return
		}
		e.renderImagePreview(e.canvas)
	})
	ui.OnCleanup(func() {
		e.clearImageHover()
	})
}

// measureNarrow lets the layout give Latin, digits and half-width spaces
// their own widths, as Then's proportional text-orientation: mixed does. In
// vertical text the cells carry the editor's .05em letter spacing.
func (e *Editor) measureNarrow() {
	font := e.glyphs.font
	if e.paperActive() {
		font.Size = e.paper.FontSize
	}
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
		if e.paperActive() {
			face.Size = font.Size * vertical.HeadingScale(heading)
		}
		return e.measureCluster(cluster, face, tight)
	}
}

// SetMenuStyle supplies the host window style at menu-open time.
func (e *Editor) SetMenuStyle(fn func(*ui.Menu)) { e.menuStyle = fn }
