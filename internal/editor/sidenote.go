package editor

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"thennative/internal/menuui"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/notation"
	"thennative/internal/vertical"
)

const (
	DefaultSidenoteWidth  float32 = 240
	MinSidenoteWidth      float32 = 140
	MaxSidenoteWidth      float32 = 480
	DefaultSidenoteHeight float32 = 160
	MinSidenoteHeight     float32 = 100
	MaxSidenoteHeight     float32 = 360
	sidenoteSashSize      float32 = 5
)

type sidenoteItem struct {
	id          string
	number      int
	defLine     int // 0-based source line of [^id]: ..., or -1 if undefined
	prefixRunes int
	content     string
	refLines    []int
	refIndices  []int

	layout   vertical.Layout
	geometry vertical.Geometry
	text     ui.TextSnapshot
	sourceOn bool

	desiredDoc float32
	docStart   float32
	docEnd     float32

	cardRect  ui.Rect
	badgeRect ui.Rect
	textRect  ui.Rect
}

type sidenoteComposition struct {
	id         string
	base       document.State
	bodySel    document.Selection
	start, end int // local rune offsets within the footnote content
	change     document.Change
	changed    bool
}

type footnotePress struct {
	x, y  float32
	id    string
	isDef bool
	valid bool
}

type sidenoteState struct {
	enabled          bool
	width, height    float32
	canvas           ui.Element
	sash             ui.Element
	items            []*sidenoteItem
	byID             map[string]*sidenoteItem
	maxDocEnd        float32
	layoutRev        uint64
	docRev           uint64
	textSnap         ui.TextSnapshot
	gutterW, gutterH float32
	horizontal       bool
	fontSize         float32
	bodyPitch        float32
	bodyPadding      float32
	paged            bool
	pageCurrent      int
	openDefLine      int
	syncActiveID     string
	syncFocused      bool

	activeID        string
	hoverID         string
	bodyHoverID     string
	hadFocus        bool
	focusRequested  bool
	inUndoRedo      bool
	revealPendingID string
	sel             document.Selection // local rune offsets within active item's content
	upstream        bool
	preferredOffset float32
	dragging        bool
	dragStart       document.Selection
	dragUpstream    bool
	marked          *sidenoteComposition
	pending         *ui.TextInputRange
	savedBodySel    document.Selection
	lastRefOcc      map[string]int

	resizing        bool
	resizeOrigin    float32
	resizeStartSize float32

	bodyPress footnotePress
}

func sidenoteFontSize(bodySize float32) float32 {
	return max(10, float32(math.Round(float64(bodySize)*.80)))
}

func clampSidenoteWidth(w float32) float32 {
	if w <= 0 {
		return DefaultSidenoteWidth
	}
	return max(MinSidenoteWidth, min(MaxSidenoteWidth, w))
}

func clampSidenoteHeight(h float32) float32 {
	if h <= 0 {
		return DefaultSidenoteHeight
	}
	return max(MinSidenoteHeight, min(MaxSidenoteHeight, h))
}

func (e *Editor) sidenoteVisible() bool {
	return e.sidenote.enabled && e.layout.HasFootnotes() && !e.continuousMode
}

func (e *Editor) sidenoteDimension(horizontal bool) float32 {
	if horizontal {
		return clampSidenoteWidth(e.sidenote.width)
	}
	return clampSidenoteHeight(e.sidenote.height)
}

func (e *Editor) clampedSidenoteSize(horizontal bool, available float32) float32 {
	size := e.sidenoteDimension(horizontal)
	if available > 0 {
		capFrac := float32(.45)
		if !horizontal {
			capFrac = .42
		}
		limit := max(96, available*capFrac)
		size = min(size, limit)
	}
	return size
}

func (e *Editor) syncSidenoteSignals() {
	if e.sidenoteVisibleSig != nil {
		e.sidenoteVisibleSig.Set(e.sidenoteVisible())
	}
	if e.sidenoteSizeSig != nil {
		e.sidenoteSizeSig.Set(e.sidenoteDimension(e.geometry.Horizontal))
	}
}

func (e *Editor) SidenoteFocused() bool     { return e.sidenote.hadFocus }
func (e *Editor) SidenoteFocusActive() bool { return e.sidenote.hadFocus || e.sidenote.focusRequested }
func (e *Editor) ActiveSidenoteID() string  { return e.sidenote.activeID }
func (e *Editor) SidenoteCount() int        { return len(e.sidenote.items) }

// isHighlightedFootnote reports whether footnote id is active or hovered in either pane.
func (e *Editor) isHighlightedFootnote(id string) bool {
	if id == "" {
		return false
	}
	st := &e.sidenote
	return (st.hadFocus && st.activeID == id) || st.hoverID == id || st.bodyHoverID == id
}

func (e *Editor) initSidenoteFonts(family, headingFamily string, bodySize float32) {
	sz := sidenoteFontSize(bodySize)
	font := ui.Font{Family: family, Size: sz, Lang: "ja"}
	e.sidenoteGlyphs = glyphCache{font: font, horizontal: e.geometry.Horizontal}
	bold := font
	bold.Family, bold.Weight = headingFamily, 700
	e.sidenoteBoldGlyphs = glyphCache{font: bold, horizontal: e.geometry.Horizontal}
	mono := font
	mono.Family = e.monoGlyphs.font.Family
	e.sidenoteMonoGlyphs = glyphCache{font: mono, horizontal: e.geometry.Horizontal}
	for kind, features := range [tcyKinds]string{tcyText: "tnum", tcyNumber: "fwid"} {
		tcy := font
		tcy.Features = features
		e.sidenoteTcyGlyphs[kind] = glyphCache{font: tcy, horizontal: true}
	}
	ruby := font
	ruby.Size *= .5
	e.sidenoteRubyGlyphs = glyphCache{font: ruby, horizontal: e.geometry.Horizontal}
}

func (e *Editor) syncSidenoteGlyphDirection(horizontal bool) {
	e.sidenoteGlyphs.horizontal = horizontal
	e.sidenoteBoldGlyphs.horizontal = horizontal
	e.sidenoteMonoGlyphs.horizontal = horizontal
	e.sidenoteRubyGlyphs.horizontal = horizontal
	e.sidenoteGlyphs.items = nil
	e.sidenoteBoldGlyphs.items = nil
	e.sidenoteMonoGlyphs.items = nil
	e.sidenoteRubyGlyphs.items = nil
}

func (e *Editor) sidenoteMeasureCluster(cluster string, font ui.Font, tight bool) float32 {
	return e.measureCluster(cluster, font, tight)
}

func (e *Editor) configureSidenoteLayout(item *sidenoteItem) {
	horizontal := e.geometry.Horizontal
	font := e.sidenoteGlyphs.font
	boldFont := e.sidenoteBoldGlyphs.font
	key := fmt.Sprintf("sn:%s:%g:%v", font.Family, font.Size, horizontal)
	item.layout.MeasureKey = key
	item.layout.Measure = func(cluster string) float32 {
		return e.sidenoteMeasureCluster(cluster, font, horizontal)
	}
	item.layout.MeasureStyled = func(cluster string, _ int, bold bool) float32 {
		f := font
		if bold {
			f = boldFont
		}
		return e.sidenoteMeasureCluster(cluster, f, horizontal)
	}
}

func (e *Editor) syncSidenotes(gutterW, gutterH float32) {
	st := &e.sidenote
	snapshot := e.Text()
	horizontal := e.geometry.Horizontal
	fontSize := sidenoteFontSize(e.geometry.Size)
	openDef := e.layout.OpenFootnoteLine()
	if st.textSnap == snapshot &&
		st.layoutRev == e.layout.LineRevision() &&
		st.docRev == e.doc.Revision() &&
		st.gutterW == gutterW &&
		st.gutterH == gutterH &&
		st.horizontal == horizontal &&
		st.fontSize == fontSize &&
		st.bodyPitch == e.geometry.Pitch() &&
		st.bodyPadding == e.geometry.BlockPadding() &&
		st.paged == e.geometry.Paged &&
		st.pageCurrent == e.pages.current &&
		st.openDefLine == openDef &&
		st.syncActiveID == st.activeID &&
		st.syncFocused == st.hadFocus {
		return
	}
	st.textSnap = snapshot
	st.layoutRev = e.layout.LineRevision()
	st.docRev = e.doc.Revision()
	st.gutterW = gutterW
	st.gutterH = gutterH
	st.horizontal = horizontal
	st.fontSize = fontSize
	// LineStart changes with body spacing even when the text wraps identically.
	st.bodyPitch = e.geometry.Pitch()
	st.bodyPadding = e.geometry.BlockPadding()
	st.paged = e.geometry.Paged
	st.pageCurrent = e.pages.current
	st.openDefLine = openDef
	st.syncActiveID = st.activeID
	st.syncFocused = st.hadFocus

	idx := e.layout.Footnotes()
	if !st.enabled || !idx.HasFootnotes() || gutterW <= 0 || gutterH <= 0 {
		st.items = nil
		st.byID = nil
		st.maxDocEnd = 0
		return
	}

	pageFirst, pageEnd := 0, e.layout.Columns()
	if e.geometry.Paged && len(e.pages.starts) >= 2 {
		pageFirst, pageEnd = e.pages.lineRange()
	}

	prevByID := st.byID
	nextByID := make(map[string]*sidenoteItem, len(idx.Ordered))
	nextItems := make([]*sidenoteItem, 0, len(idx.Ordered))

	for _, entry := range idx.Ordered {
		// Never duplicate a footnote definition currently open for typing in the body.
		if entry.Def != nil && entry.Def.Line == openDef {
			continue
		}
		// Compute target document-space block position from first reference (or source line if unreferenced).
		var desiredDoc float32
		refCol := -1
		if len(entry.Refs) > 0 {
			ref := entry.Refs[0]
			lineStart, _ := snapshot.LineRange(ref.Line)
			refCol, _ = e.layout.LocateStart(snapshot, lineStart+ref.Start)
		} else if entry.Def != nil {
			lineStart, _ := snapshot.LineRange(entry.Def.Line)
			refCol, _ = e.layout.LocateStart(snapshot, lineStart)
		}
		if e.geometry.Paged && refCol >= 0 && (refCol < pageFirst || refCol >= pageEnd) {
			continue
		}
		if e.layout.Columns() > 0 && refCol >= 0 {
			desiredDoc = e.geometry.LineStart(refCol) + e.geometry.Scroll
		}

		item := prevByID[entry.ID]
		if item == nil {
			item = &sidenoteItem{id: entry.ID}
		}
		item.number = entry.Number
		item.defLine = -1
		item.prefixRunes = 0
		newContent := ""
		if entry.Def != nil {
			item.defLine = entry.Def.Line
			item.prefixRunes = entry.Def.PrefixRunes
			newContent = entry.Def.Content
		}
		item.refLines = item.refLines[:0]
		item.refIndices = item.refIndices[:0]
		for _, r := range entry.Refs {
			lineStart, _ := snapshot.LineRange(r.Line)
			item.refLines = append(item.refLines, r.Line)
			item.refIndices = append(item.refIndices, lineStart+r.Start)
		}

		contentChanged := item.content != newContent || item.text == (ui.TextSnapshot{})
		if contentChanged {
			item.content = newContent
			item.text = ui.NewTextBuffer(newContent).Snapshot()
		}

		e.configureSidenoteLayout(item)
		badgeW := e.sidenoteBadgeWidth(item)
		if horizontal {
			contentW := max(48, gutterW-12-badgeW-6-10)
			item.geometry = vertical.Geometry{
				Width:      contentW,
				Height:     10000,
				Size:       fontSize,
				LineHeight: 1.55,
				Horizontal: true,
				NoPadding:  true,
				Layout:     &item.layout,
			}
		} else {
			contentH := max(28, gutterH-36)
			item.geometry = vertical.Geometry{
				Width:      10000,
				Height:     contentH,
				Size:       fontSize,
				LineHeight: 1.50,
				Horizontal: false,
				NoPadding:  true,
				Layout:     &item.layout,
			}
		}
		_, reconfigured := item.layout.ConfigureWriting(item.geometry, item.text)
		if !reconfigured && contentChanged {
			item.layout.Reset(item.text)
		}
		showSource := st.hadFocus && st.activeID == item.id
		if showSource {
			item.layout.SetSourceLines(0, 0, 0)
		} else {
			item.layout.SetSourceLines(-1, -1, -1)
		}
		item.sourceOn = showSource

		cols := max(1, item.layout.Columns())
		extent := max(item.geometry.Pitch(), item.geometry.LineStart(cols)-item.geometry.LineStart(0))
		if horizontal {
			item.geometry.Height = extent
		} else {
			item.geometry.Width = extent
		}
		item.desiredDoc = desiredDoc
		nextByID[entry.ID] = item
		nextItems = append(nextItems, item)
	}

	// Collision avoidance in document block coordinates, preserving reference order.
	gap := float32(8)
	if !horizontal {
		gap = 10
	}
	var prevEnd float32
	for i, item := range nextItems {
		blockSize := item.geometry.Height + 14
		if !horizontal {
			blockSize = item.geometry.Width + 16
		}
		if i == 0 {
			item.docStart = max(0, item.desiredDoc)
		} else {
			item.docStart = max(item.desiredDoc, prevEnd+gap)
		}
		item.docEnd = item.docStart + blockSize
		prevEnd = item.docEnd
	}
	st.items = nextItems
	st.byID = nextByID
	st.maxDocEnd = prevEnd
	if st.activeID != "" && nextByID[st.activeID] == nil {
		st.activeID = ""
		st.sel = document.Selection{}
	}
}

func (e *Editor) sidenoteBadgeWidth(item *sidenoteItem) float32 {
	if item.number > 0 {
		if item.number >= 100 {
			return 30
		}
		return 22
	}
	label := "[^" + item.id + "]"
	font := ui.Font{Family: e.sidenoteGlyphs.font.Family, Size: max(9, e.sidenoteGlyphs.font.Size*.86), Weight: 650}
	bw := float32(0)
	for _, g := range ui.Shape(label, font) {
		bw = max(bw, g.X+g.Advance)
	}
	return min(84, max(28, bw+10))
}

func (e *Editor) updateSidenoteScreenRects(gutterW, gutterH float32) {
	st := &e.sidenote
	scroll := e.geometry.Scroll
	horizontal := e.geometry.Horizontal
	for _, item := range st.items {
		badgeW := e.sidenoteBadgeWidth(item)
		if horizontal {
			y := item.docStart - scroll
			h := item.docEnd - item.docStart
			item.cardRect = ui.Rect{X: 4, Y: y, W: max(0, gutterW-8), H: h}
			item.badgeRect = ui.Rect{X: 12, Y: y + 6, W: badgeW, H: 18}
			item.textRect = ui.Rect{X: 12 + badgeW + 6, Y: y + 7, W: item.geometry.Width, H: item.geometry.Height}
		} else {
			w := item.docEnd - item.docStart
			right := gutterW - (item.docStart - scroll)
			x := right - w
			item.cardRect = ui.Rect{X: x, Y: 4, W: w, H: max(0, gutterH-8)}
			bw := min(max(18, w-12), max(float32(28), badgeW))
			item.badgeRect = ui.Rect{X: x + w - 8 - bw, Y: 8, W: bw, H: 18}
			item.textRect = ui.Rect{X: x + 8, Y: 28, W: item.geometry.Width, H: item.geometry.Height}
		}
	}
}

func (e *Editor) sidenoteGutterView(staticDisabled bool, disabled func() bool, mode editorViewMode) {
	c := ui.Current()
	isDisabled := staticDisabled
	if disabled != nil {
		ui.Watch(disabled, func(v, _ bool) { isDisabled = v })
	}

	// Resizable divider sash between body and sidenote gutter.
	sashCursor := s.CursorResizeNS
	sashAttrs := []s.Attr{s.NoShrink(true), s.Cursor(sashCursor)}
	if mode.horizontal {
		sashCursor = s.CursorResizeEW
		sashAttrs = []s.Attr{s.Width(sidenoteSashSize), s.Height(s.Fill), s.NoShrink(true), s.Cursor(sashCursor)}
	} else {
		sashAttrs = append(sashAttrs, s.Height(sidenoteSashSize), s.Width(s.Fill))
	}
	if !mode.transparentBg {
		sashAttrs = append(sashAttrs, s.Background(s.Palette.Surface))
	}
	sashLabel := "側注ガターの高さ"
	if mode.horizontal {
		sashLabel = "側注ガターの幅"
	}
	sash := ui.Box().Key("sidenote sash").
		Role(ui.RoleSplitter).Label(sashLabel).
		Style(sashAttrs...).
		Ref(&e.sidenote.sash).
		OnPointer(func(ev ui.PointerEvent) {
			if isDisabled {
				return
			}
			e.handleSidenoteSashPointer(ev)
		}).
		Draw(func(p *ui.Painter, bounds ui.Rect) {
			theme := p.Theme()
			scale := max(float32(1), p.Scale())
			hairline := 1 / scale
			color := theme.Border
			thick := hairline
			if p.Hovered() || e.sidenote.resizing {
				color = theme.Accent
				thick = 2
			}
			if mode.horizontal {
				p.Fill(ui.Rect{X: bounds.X + (bounds.W-thick)/2, Y: bounds.Y, W: thick, H: bounds.H}, color, 0)
			} else {
				p.Fill(ui.Rect{X: bounds.X, Y: bounds.Y + (bounds.H-thick)/2, W: bounds.W, H: thick}, color, 0)
			}
		})
	if disabled != nil {
		sash.Disabled(disabled)
	} else {
		sash.Disabled(staticDisabled)
	}

	// Sidenote gutter canvas (focusable, full TextInputClient for direct Japanese IME editing).
	gutterAttrs := []s.Attr{s.NoShrink(true), s.Overflow(s.Clip), s.Cursor(s.CursorText)}
	if !mode.transparentBg {
		gutterAttrs = append(gutterAttrs, s.Background(s.Palette.Surface))
	}
	if mode.horizontal {
		gutterAttrs = append(gutterAttrs,
			s.Width(func() float32 {
				_ = e.sidenoteSizeSig.Get()
				return e.clampedSidenoteSize(true, e.paneWidth)
			}),
			s.Height(s.Fill),
		)
	} else {
		gutterAttrs = append(gutterAttrs,
			s.Height(func() float32 {
				_ = e.sidenoteSizeSig.Get()
				return e.clampedSidenoteSize(false, e.paneHeight)
			}),
			s.Width(s.Fill),
		)
	}

	gutter := ui.Box().Key("sidenote gutter").
		Label("側注").Role(ui.RoleTextField).
		TextInputClient(&sidenoteTextClient{e: e}).
		OnPointer(e.handleSidenotePointer).
		OnPointerMove(e.handleSidenotePointerMove).
		OnHover(func(in bool) {
			if !in && e.sidenote.hoverID != "" {
				e.sidenote.hoverID = ""
				e.repaint()
			}
		}).
		OnScroll(e.handleScroll).
		OnKey(e.handleSidenoteKey).
		OnFocus(func(focused bool) {
			e.sidenote.hadFocus = focused
			if focused {
				e.sidenote.focusRequested = false
				e.gainedFocus = true
				e.showSourceLine()
			} else {
				e.sidenoteUnmarkText()
				e.showSourceLine()
			}
			e.repaint()
			if e.OnFocusChange != nil {
				e.OnFocusChange(e.HasFocus())
			}
		}).
		PopoverMenu(e.sidenoteContextMenu).
		Style(gutterAttrs...).
		Ref(&e.sidenote.canvas)
	gutter.OnShortcut(0, ui.KeyEscape, func() {
		if e.sidenote.marked != nil {
			e.sidenoteCancelComposition()
			return
		}
		if item := e.activeSidenoteItem(); item != nil && len(item.refIndices) > 0 {
			e.JumpToFootnoteReference(item.id)
		} else {
			e.Focus()
		}
	})
	if disabled != nil {
		gutter.Disabled(disabled)
	} else {
		gutter.Disabled(staticDisabled)
	}
	if e.sidenote.focusRequested && !isDisabled {
		c.Post(func() {
			if e.sidenote.focusRequested && e.sidenote.canvas.Valid() && !isDisabled {
				e.sidenote.canvas.Focus()
			}
		})
	}
	gutter.Draw(func(p *ui.Painter, bounds ui.Rect) {
		e.syncSidenotes(bounds.W, bounds.H)
		if e.sidenote.revealPendingID != "" {
			id := e.sidenote.revealPendingID
			e.sidenote.revealPendingID = ""
			e.revealSidenote(id)
		}
		e.updateSidenoteScreenRects(bounds.W, bounds.H)
		theme := p.Theme()
		p.Clip(bounds, 0, func() {
			e.drawSidenotes(p, bounds, theme)
		})
	})
}

func (e *Editor) handleSidenoteSashPointer(ev ui.PointerEvent) {
	st := &e.sidenote
	horizontal := e.geometry.Horizontal
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			if item, _ := e.sidenoteHitItem(ev.X, ev.Y); item != nil {
				st.hoverID = item.id
			}
			return
		}
		if ev.Clicks == 2 {
			if horizontal {
				st.width = DefaultSidenoteWidth
			} else {
				st.height = DefaultSidenoteHeight
			}
			e.syncSidenoteSignals()
			if e.OnSidenoteSizeChange != nil {
				e.OnSidenoteSizeChange(horizontal, e.sidenoteDimension(horizontal))
			}
			e.repaint()
			return
		}
		st.resizing = true
		if horizontal {
			st.resizeOrigin = ev.Window.X
			st.resizeStartSize = e.sidenoteDimension(true)
		} else {
			st.resizeOrigin = ev.Window.Y
			st.resizeStartSize = e.sidenoteDimension(false)
		}
		if st.sash.Valid() {
			st.sash.Repaint()
		}
	case ui.PointerMove:
		if !st.resizing {
			return
		}
		if horizontal {
			// Gutter is on the right: dragging left increases width.
			delta := st.resizeOrigin - ev.Window.X
			next := clampSidenoteWidth(st.resizeStartSize + delta)
			if e.paneWidth > 0 {
				next = min(next, max(MinSidenoteWidth, e.paneWidth*.45))
			}
			st.width = next
		} else {
			// Gutter is on the bottom: dragging up increases height.
			delta := st.resizeOrigin - ev.Window.Y
			next := clampSidenoteHeight(st.resizeStartSize + delta)
			if e.paneHeight > 0 {
				next = min(next, max(MinSidenoteHeight, e.paneHeight*.42))
			}
			st.height = next
		}
		e.syncSidenoteSignals()
		if e.OnSidenoteSizeChange != nil {
			e.OnSidenoteSizeChange(horizontal, e.sidenoteDimension(horizontal))
		}
		e.repaint()
	case ui.PointerRelease, ui.PointerCancel:
		if st.resizing {
			st.resizing = false
			if st.sash.Valid() {
				st.sash.Repaint()
			}
		}
	}
}

func (e *Editor) drawSidenotes(p *ui.Painter, bounds ui.Rect, theme *ui.Theme) {
	st := &e.sidenote
	if !e.transparentBg {
		p.Fill(bounds, theme.Text.Alpha(.018), 0)
	}
	clip := ui.Rect{W: bounds.W, H: bounds.H}
	for _, item := range st.items {
		if vertical.Intersect(item.cardRect, clip).W <= 0 || vertical.Intersect(item.cardRect, clip).H <= 0 {
			continue
		}
		e.drawSidenoteItem(p, bounds, item, theme)
	}
}

func (e *Editor) drawSidenoteItem(p *ui.Painter, bounds ui.Rect, item *sidenoteItem, theme *ui.Theme) {
	st := &e.sidenote
	active := st.hadFocus && st.activeID == item.id
	highlighted := e.isHighlightedFootnote(item.id)
	accent := theme.Accent
	ink := theme.Text

	card := item.cardRect
	card.X += bounds.X
	card.Y += bounds.Y
	if active {
		p.Fill(card, accent.Alpha(.09), 4)
	} else if highlighted {
		p.Fill(card, accent.Alpha(.05), 4)
	}

	// Subtle directional accent indicator bar.
	barColor := theme.Border
	if active {
		barColor = accent
	} else if highlighted {
		barColor = accent.Alpha(.65)
	}
	if e.geometry.Horizontal {
		p.Fill(ui.Rect{X: card.X + 2, Y: card.Y + 4, W: 2, H: max(0, card.H-8)}, barColor, 1)
	} else {
		p.Fill(ui.Rect{X: card.X + 4, Y: card.Y + 2, W: max(0, card.W-8), H: 2}, barColor, 1)
	}

	// Clickable footnote number badge.
	badge := item.badgeRect
	badge.X += bounds.X
	badge.Y += bounds.Y
	badgeText := "[^" + item.id + "]"
	badgeColor := theme.TextMuted
	if item.number > 0 {
		badgeText = strconv.Itoa(item.number)
		badgeColor = accent
	}
	if active {
		p.Fill(badge, accent.Alpha(.20), 4)
	} else if highlighted {
		p.Fill(badge, accent.Alpha(.12), 4)
	} else if item.number > 0 {
		p.Fill(badge, accent.Alpha(.08), 4)
	}
	badgeFont := ui.Font{Family: e.sidenoteGlyphs.font.Family, Size: max(9, e.sidenoteGlyphs.font.Size*.86), Weight: 650}
	badgeGlyphs := ui.Shape(badgeText, badgeFont)
	bw := float32(0)
	for _, g := range badgeGlyphs {
		bw = max(bw, g.X+g.Advance)
	}
	p.Glyphs(badgeGlyphs, badge.X+(badge.W-bw)/2, badge.Y+badge.H*.74, badgeColor)

	// Draw sidenote content text (or placeholder when empty and unfocused).
	tr := item.textRect
	tr.X += bounds.X
	tr.Y += bounds.Y
	if item.content == "" && !active {
		ph := "脚注を入力…"
		if item.defLine < 0 {
			ph = "定義を入力…"
		}
		phFont := ui.Font{Family: e.sidenoteGlyphs.font.Family, Size: max(9, e.sidenoteGlyphs.font.Size*.92), Lang: "ja"}
		if e.geometry.Horizontal {
			p.Glyphs(ui.Shape(ph, phFont), tr.X, tr.Y+phFont.Size*.95, theme.TextMuted.Alpha(.55))
		} else {
			y := tr.Y + 2
			cx := tr.X + tr.W - item.geometry.Pitch()/2
			for _, r := range ph {
				if y+phFont.Size > tr.Y+tr.H {
					break
				}
				g := e.sidenoteGlyphs.get(string(r))
				drawGlyph(p, g, phFont.Size, cx, y, theme.TextMuted.Alpha(.55))
				y += phFont.Size * 1.05
			}
		}
		return
	}

	g := item.geometry
	a, b := 0, 0
	if active {
		a, b = st.sel.Range()
	}
	cols := item.layout.Columns()
	size := e.sidenoteGlyphs.font.Size
	for col := 0; col < cols; col++ {
		column := item.layout.Column(item.text, col)
		firstCell := g.Cell(col, 0)
		unit := g.Advance()
		offsets := make([]float32, len(column.Cells)+1)
		offsets[0] = column.Inset
		for i, cell := range column.Cells {
			offsets[i+1] = offsets[i] + cell.Advance() + column.Gap
		}
		cellRect := func(row int) ui.Rect {
			rect := firstCell
			width := float32(1)
			if row < len(column.Cells) {
				width = column.Cells[row].Glyph()
			}
			if g.Horizontal {
				rect.X = firstCell.X + (offsets[row]-offsets[0])*unit
				rect.W = width * unit
			} else {
				rect.Y = firstCell.Y + (offsets[row]-offsets[0])*unit
				rect.H = width * unit
			}
			return rect
		}
		for row, cell := range column.Cells {
			rect := cellRect(row)
			rect.X += tr.X
			rect.Y += tr.Y
			start, end := column.LineStart+cell.Start, column.LineStart+cell.End
			if active && a < end && start < b && a != b {
				p.Fill(rect, theme.Selection, 1)
			}
			if active && st.marked != nil && st.marked.id == item.id && st.marked.start < end && start < st.marked.end {
				mark := ui.Rect{X: rect.X + rect.W - 3, Y: rect.Y, W: 2, H: rect.H}
				if g.Horizontal {
					mark = ui.Rect{X: rect.X, Y: rect.Y + (rect.H+size)/2, W: rect.W, H: 2}
				}
				p.Fill(mark, accent, 0)
			}
			deco := cell.Decoration
			if deco != nil && deco.Ruby != nil && (row == 0 || rubyOf(column.Cells[row-1]) != deco.Ruby) {
				last := row + 1
				for last < len(column.Cells) && rubyOf(column.Cells[last]) == deco.Ruby {
					last++
				}
				e.drawSidenoteRuby(p, deco, last-row, size, rect, p.Visible(), accent)
			}
			if deco != nil && deco.Code {
				ground := rect
				if g.Horizontal {
					ground.Y, ground.H = rect.Y+(rect.H-size*1.25)/2, size*1.25
				} else {
					ground.X, ground.W = rect.X+(rect.W-size*1.25)/2, size*1.25
				}
				p.Fill(ground, ink.Alpha(.06), 0)
			}
			if strings.TrimSpace(cell.Text) != "" {
				color := ink
				if deco != nil && deco.Note {
					color = accent
				}
				if deco != nil && deco.TCY {
					e.drawSidenoteTCY(p, cell.Text, size, rect, color)
				} else {
					faces := &e.sidenoteGlyphs
					switch {
					case deco != nil && deco.Code:
						faces = &e.sidenoteMonoGlyphs
					case deco != nil && deco.Bold:
						faces = &e.sidenoteBoldGlyphs
					}
					glyph := faces.get(cell.Text)
					if cell.Width > 0 && !g.Horizontal {
						glyph.placement = sideways
					}
					drawGlyph(p, glyph, size, rect.X+rect.W/2, rect.Y+(rect.H-size)/2, color)
				}
				if deco != nil && deco.Emphasis != "" {
					drawEmphasis(p, deco.Emphasis, size, rect, g.Horizontal, accent)
				}
			}
		}
	}

	// Caret when actively editing this sidenote.
	if active {
		col, row := e.sidenoteCaret(item)
		r := g.Caret(col, row)
		r.X += tr.X
		r.Y += tr.Y
		p.Fill(r, accent, 1)
	}
}

func (e *Editor) drawSidenoteRuby(p *ui.Painter, deco *vertical.Decoration, count int, baseSize float32, rect, clip ui.Rect, color s.Color) {
	ruby := deco.Ruby
	boundary := func(i int) int { return (i*len(ruby.Reading) + ruby.Cells/2) / ruby.Cells }
	reading := ruby.Reading[boundary(deco.RubyIndex):boundary(deco.RubyIndex+count)]
	if len(reading) == 0 {
		return
	}
	size := baseSize * .5
	room := baseSize * float32(count)
	step := min(size*1.04, room/float32(len(reading)))
	margin := (room - step*float32(len(reading))) / 2
	drawChar := func(ch string, x, y float32) {
		g := e.sidenoteRubyGlyphs.get(ch)
		shapedSize := e.sidenoteRubyGlyphs.font.Size
		if target := min(size, step); target != shapedSize && shapedSize > 0 {
			sc := target / shapedSize
			p.Transform(ui.Scaling(sc, sc).Around(x, y), func() {
				drawGlyph(p, g, shapedSize, x, y, color)
			})
		} else {
			drawGlyph(p, g, size, x, y, color)
		}
	}
	if e.geometry.Horizontal {
		x := rect.X + margin + step/2
		y := rect.Y + (rect.H-baseSize)/2 - size*1.06
		for _, ch := range reading {
			if x+step/2 > clip.X && x-step/2 < clip.X+clip.W {
				drawChar(ch, x, y)
			}
			x += step
		}
		return
	}
	x := rect.X + rect.W/2 + baseSize*.5 + size*.5 + baseSize*.03
	y := rect.Y + margin
	for _, ch := range reading {
		if y+step > clip.Y && y < clip.Y+clip.H {
			drawChar(ch, x, y)
		}
		y += step
	}
}

func (e *Editor) drawSidenoteTCY(p *ui.Painter, text string, size float32, rect ui.Rect, color s.Color) {
	kind := classifyTCY(text)
	cache := &e.sidenoteTcyGlyphs[kind]
	g := cache.get(text)
	shapedSize := cache.font.Size
	if shapedSize <= 0 {
		return
	}
	x, y := rect.X+rect.W/2, rect.Y
	height := size
	if kind == tcyPunctuation {
		height *= .975
		y += size - height
	}
	scaleY := height / shapedSize
	scaleX := scaleY
	if g.width*scaleX > size {
		scaleX = size / g.width
	}
	if scaleX != 1 || scaleY != 1 {
		p.Transform(ui.Scaling(scaleX, scaleY).Around(x, y), func() {
			drawGlyph(p, g, shapedSize, x, y, color)
		})
	} else {
		drawGlyph(p, g, size, x, y, color)
	}
}

func (e *Editor) activeSidenoteItem() *sidenoteItem {
	st := &e.sidenote
	if st.activeID == "" {
		return nil
	}
	return st.byID[st.activeID]
}

func (e *Editor) sidenoteCaret(item *sidenoteItem) (int, int) {
	if item == nil || item.layout.Columns() == 0 {
		return 0, 0
	}
	sel := e.sidenote.sel
	n := item.text.Len()
	caret := max(0, min(sel.Caret, n))
	anchor := max(0, min(sel.Anchor, n))
	if caret < anchor && !e.sidenote.upstream {
		return item.layout.LocateStart(item.text, caret)
	}
	return item.layout.Locate(item.text, vertical.Position{Index: caret, Upstream: e.sidenote.upstream})
}

func (e *Editor) sidenoteHitItem(x, y float32) (*sidenoteItem, bool) {
	for _, item := range e.sidenote.items {
		r := item.cardRect
		if x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H {
			b := item.badgeRect
			onBadge := x >= b.X && x <= b.X+b.W && y >= b.Y && y <= b.Y+b.H
			return item, onBadge
		}
	}
	return nil, false
}

func (e *Editor) sidenotePositionAt(item *sidenoteItem, x, y float32) vertical.Position {
	if item == nil || item.layout.Columns() == 0 {
		return vertical.Position{}
	}
	lx, ly := x-item.textRect.X, y-item.textRect.Y
	col, row := item.geometry.Hit(lx, ly, item.layout.Columns())
	return item.layout.Column(item.text, col).Position(row)
}

func (e *Editor) handleSidenotePointerMove(x, y float32) {
	if e.sidenote.canvas.Valid() {
		b := e.sidenote.canvas.Bounds()
		e.syncSidenotes(b.W, b.H)
		e.updateSidenoteScreenRects(b.W, b.H)
	}
	item, _ := e.sidenoteHitItem(x, y)
	next := ""
	if item != nil {
		next = item.id
	}
	if e.sidenote.hoverID != next {
		e.sidenote.hoverID = next
		e.repaint()
	}
}

func (e *Editor) handleSidenotePointer(ev ui.PointerEvent) {
	st := &e.sidenote
	if st.canvas.Valid() {
		b := st.canvas.Bounds()
		e.syncSidenotes(b.W, b.H)
		e.updateSidenoteScreenRects(b.W, b.H)
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			if item, _ := e.sidenoteHitItem(ev.X, ev.Y); item != nil {
				st.hoverID = item.id
			}
			return
		}
		e.claimSelection()
		e.UnmarkText()
		st.pending = nil
		item, onBadge := e.sidenoteHitItem(ev.X, ev.Y)
		if item == nil {
			return
		}
		if onBadge && len(item.refIndices) > 0 {
			e.sidenoteUnmarkText()
			e.JumpToFootnoteReference(item.id)
			return
		}
		if st.activeID != item.id {
			e.sidenoteUnmarkText()
			if !st.hadFocus {
				st.savedBodySel = e.doc.Selection
			}
			st.activeID = item.id
			// Ensure source lines update for hit testing if needed.
			if st.canvas.Valid() {
				b := st.canvas.Bounds()
				st.hadFocus = true
				e.syncSidenotes(b.W, b.H)
				e.updateSidenoteScreenRects(b.W, b.H)
			}
		} else if !st.hadFocus {
			st.savedBodySel = e.doc.Selection
		}
		pos := e.sidenotePositionAt(item, ev.X, ev.Y)
		st.dragging = true
		st.dragStart = st.sel
		st.dragUpstream = st.upstream
		st.preferredOffset = -1
		if ev.Mods&ui.Shift == 0 {
			st.sel.Anchor = pos.Index
		}
		st.sel.Caret = pos.Index
		st.upstream = pos.Upstream
		e.focusSidenote()
		e.repaint()
	case ui.PointerMove:
		if st.dragging {
			item := e.activeSidenoteItem()
			if item == nil {
				return
			}
			pos := e.sidenotePositionAt(item, ev.X, ev.Y)
			st.sel.Caret = pos.Index
			st.upstream = pos.Upstream
			e.repaint()
		}
	case ui.PointerRelease, ui.PointerCancel:
		if (ev.Kind == ui.PointerCancel || ev.Button == 0) && st.dragging {
			if ev.Kind == ui.PointerCancel {
				st.sel = st.dragStart
				st.upstream = st.dragUpstream
			} else if item := e.activeSidenoteItem(); item != nil {
				pos := e.sidenotePositionAt(item, ev.X, ev.Y)
				st.sel.Caret = pos.Index
				st.upstream = pos.Upstream
			}
			st.dragging = false
			e.repaint()
		}
	}
}

func (e *Editor) focusSidenote() {
	e.focusRequested = false
	e.sidenote.focusRequested = true
	if e.sidenote.canvas.Valid() {
		e.sidenote.canvas.Focus()
	}
}

// RequestSidenoteFocus schedules keyboard focus on the sidenote gutter across a
// modal/dialog unmount so closing the Command Palette cannot steal focus back to
// the body canvas.
func (e *Editor) RequestSidenoteFocus() {
	if !e.sidenoteVisible() || e.sidenote.activeID == "" {
		return
	}
	e.focusRequested = false
	e.sidenote.focusRequested = true
	if e.ctx != nil {
		e.ctx.Post(func() {
			if e.sidenote.focusRequested && e.sidenote.canvas.Valid() {
				e.sidenote.canvas.Focus()
			}
		})
	}
}

func (e *Editor) revealSidenote(id string) {
	if e.geometry.Paged || e.continuousMode {
		return
	}
	if e.sidenote.canvas.Valid() {
		b := e.sidenote.canvas.Bounds()
		e.syncSidenotes(b.W, b.H)
		e.updateSidenoteScreenRects(b.W, b.H)
	}
	item := e.sidenote.byID[id]
	if item == nil {
		return
	}
	g := e.geometry
	extent := g.BlockExtent()
	if extent <= 0 {
		return
	}
	margin := float32(16)
	start := item.docStart - g.Scroll
	end := item.docEnd - g.Scroll
	if start < margin {
		e.setScroll(g.Scroll + start - margin)
	} else if end > extent-margin {
		e.setScroll(g.Scroll + end - (extent - margin))
	}
}

func (e *Editor) sidenoteContextMenu(m *ui.Menu) {
	e.styleMenu(m)
	st := &e.sidenote
	var item *sidenoteItem
	if st.hoverID != "" {
		item = st.byID[st.hoverID]
	}
	if item == nil {
		item = e.activeSidenoteItem()
	}
	if item != nil && len(item.refIndices) > 0 {
		id := item.id
		menuui.Item(m, "参照位置へ移動").OnClick(func() {
			e.JumpToFootnoteReference(id)
		})
		m.Separator()
	}
	a, b := st.sel.Range()
	hasSel := item != nil && st.activeID == item.id && a < b
	for _, entry := range []struct {
		label, cmd string
		mods       ui.Modifiers
		key        ui.Key
		disabled   bool
	}{
		{"元に戻す", "undo", ui.Cmd, ui.KeyZ, !e.doc.CanUndo()},
		{"やり直す", "redo", ui.Cmd | ui.Shift, ui.KeyZ, !e.doc.CanRedo()},
		{},
		{"切り取り", "cut", ui.Cmd, ui.KeyX, !hasSel},
		{"コピー", "copy", ui.Cmd, ui.KeyC, !hasSel},
		{"貼り付け", "paste", ui.Cmd, ui.KeyV, item == nil},
		{"すべて選択", "selectAll", ui.Cmd, ui.KeyA, item == nil},
	} {
		if entry.label == "" {
			m.Separator()
			continue
		}
		cmd := entry.cmd
		menuui.Item(m, entry.label).Shortcut(entry.mods, entry.key).Disabled(entry.disabled).OnClick(func() {
			if item != nil && st.activeID != item.id {
				st.activeID = item.id
			}
			e.sidenoteCommand(cmd)
			e.focusSidenote()
		})
	}
	if item != nil {
		id := item.id
		m.Separator()
		menuui.Item(m, "この脚注を削除").OnClick(func() {
			e.DeleteFootnote(id)
		})
	}
}

func (e *Editor) handleSidenoteKey(ev ui.KeyEvent) bool {
	e.claimSelection()
	if e.sidenoteKey(ev) {
		e.repaint()
		return true
	}
	return false
}

func (e *Editor) sidenoteKey(ev ui.KeyEvent) bool {
	st := &e.sidenote
	extend := ev.Mods&ui.Shift != 0
	if ev.Mods == ui.Cmd || ev.Mods == ui.Cmd|ui.Shift {
		switch ev.Key {
		case ui.KeyA:
			return e.sidenoteCommand("selectAll")
		case ui.KeyC:
			return e.sidenoteCommand("copy")
		case ui.KeyX:
			return e.sidenoteCommand("cut")
		case ui.KeyV:
			return e.sidenoteCommand("paste")
		case ui.KeyZ:
			if extend {
				return e.sidenoteCommand("redo")
			}
			return e.sidenoteCommand("undo")
		case ui.KeyY:
			return e.sidenoteCommand("redo")
		}
	}
	if st.marked != nil {
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			e.sidenoteCancelComposition()
			return true
		}
		return false
	}
	item := e.activeSidenoteItem()
	if item == nil {
		return false
	}
	if ev.Key == ui.KeyEscape && ev.Mods == 0 {
		if len(item.refIndices) > 0 {
			e.JumpToFootnoteReference(item.id)
		} else {
			e.Focus()
		}
		return true
	}
	if ev.Mods&^(ui.Shift|ui.Cmd) != 0 {
		return false
	}
	st.pending = nil
	inlineBack, inlineForward := ui.KeyUp, ui.KeyDown
	lineBack, lineForward := ui.KeyRight, ui.KeyLeft
	if e.geometry.Horizontal {
		inlineBack, inlineForward = ui.KeyLeft, ui.KeyRight
		lineBack, lineForward = ui.KeyUp, ui.KeyDown
	}
	moveLocal := func(to vertical.Position) {
		if !extend {
			st.sel.Anchor = to.Index
		}
		st.sel.Caret = to.Index
		st.upstream = to.Upstream
	}
	switch ev.Key {
	case inlineBack, inlineForward:
		st.preferredOffset = -1
		idx := max(0, min(st.sel.Caret, item.text.Len()))
		dir := 1
		if ev.Key == inlineBack {
			dir = -1
		}
		if a, b := st.sel.Range(); a != b && !extend {
			idx = b
			if dir < 0 {
				idx = a
			}
		} else {
			idx = item.layout.Boundary(item.text, idx, dir)
		}
		moveLocal(vertical.Position{Index: idx})
	case lineBack, lineForward:
		col, row := e.sidenoteCaret(item)
		if st.preferredOffset < 0 {
			st.preferredOffset = item.geometry.InlineOffset(col, row)
		}
		delta := 1
		if ev.Key == lineBack {
			delta = -1
		}
		next := max(0, min(col+delta, item.layout.Columns()-1))
		moveLocal(item.layout.Column(item.text, next).Position(item.geometry.RowAtOffset(next, st.preferredOffset)))
	case ui.KeyHome, ui.KeyEnd:
		st.preferredOffset = -1
		col, _ := e.sidenoteCaret(item)
		column := item.layout.Column(item.text, col)
		to := column.Position(0)
		if ev.Key == ui.KeyEnd {
			to = column.Position(len(column.Cells))
		}
		if ev.Mods&ui.Cmd != 0 {
			to = vertical.Position{}
			if ev.Key == ui.KeyEnd {
				to.Index = item.text.Len()
			}
		}
		moveLocal(to)
	case ui.KeyBackspace, ui.KeyDelete:
		e.sidenoteDelete(ev.Key == ui.KeyBackspace)
	case ui.KeyEnter:
		// Keep footnote definitions single-line so Enter never breaks Markdown syntax.
		return true
	default:
		return false
	}
	return true
}

func (e *Editor) sidenoteDelete(backward bool) {
	item := e.activeSidenoteItem()
	if item == nil {
		return
	}
	a, b := e.sidenote.sel.Range()
	a = max(0, min(a, item.text.Len()))
	b = max(0, min(b, item.text.Len()))
	if a == b {
		if cluster := item.layout.ClusterStart(item.text, a); cluster < a {
			a, b = cluster, item.layout.Boundary(item.text, a, 1)
		} else if backward {
			a = item.layout.Boundary(item.text, a, -1)
		} else {
			b = item.layout.Boundary(item.text, b, 1)
		}
	}
	if a == b {
		return
	}
	r := document.UTF16Range(item.text, a, b)
	(&sidenoteTextClient{e: e}).ReplaceText(&r, "")
}

func (e *Editor) sidenoteCommand(name string) bool {
	st := &e.sidenote
	e.sidenoteUnmarkText()
	st.pending = nil
	st.preferredOffset = -1
	switch name {
	case "undo", "redo":
		return e.command(name)
	}
	item := e.activeSidenoteItem()
	if item == nil {
		return false
	}
	switch name {
	case "selectAll":
		st.sel = document.Selection{Anchor: 0, Caret: item.text.Len()}
		st.upstream = false
	case "copy", "cut":
		a, b := st.sel.Range()
		a = max(0, min(a, item.text.Len()))
		b = max(0, min(b, item.text.Len()))
		if a < b {
			if e.ctx != nil {
				e.ctx.Clipboard().SetText(item.text.Slice(a, b))
			}
			if name == "cut" {
				(&sidenoteTextClient{e: e}).ReplaceText(nil, "")
			}
		}
	case "paste", "pasteAndMatchStyle":
		if e.ctx != nil {
			if text := e.ctx.Clipboard().Text(); text != "" {
				(&sidenoteTextClient{e: e}).ReplaceText(nil, text)
			}
		}
	case "delete":
		e.sidenoteDelete(false)
	default:
		return false
	}
	return true
}

// sanitizeSidenoteInput converts line breaks into spaces so a single-line footnote
// definition remains valid Markdown.
func sanitizeSidenoteInput(value string) string {
	value = document.Normalize(value)
	return strings.ReplaceAll(value, "\n", " ")
}

// ensureFootnoteDefRange returns the absolute rune range [contentStart, contentEnd]
// of id's definition content in e.doc. If id has no definition yet, it creates one
// at the end of the document and returns the resulting document.Change.
func (e *Editor) ensureFootnoteDefRange(id string) (contentStart, contentEnd int, createdChange document.Change, created bool) {
	text := e.Text()
	idx := e.layout.Footnotes()
	if entry := idx.ByID[id]; entry != nil && entry.Def != nil {
		lineStart, lineEnd := text.LineRange(entry.Def.Line)
		return lineStart + entry.Def.PrefixRunes, lineEnd, document.Change{}, false
	}
	// Create a new [^id]:  definition at the end of the document.
	docLen := text.Len()
	sep := "\n\n"
	if docLen == 0 {
		sep = ""
	} else {
		lastLine := text.LineCount() - 1
		if e.layout.IsFootnoteDefLine(lastLine) || strings.TrimSpace(text.Line(lastLine)) == "" {
			sep = "\n"
		}
	}
	prefix := sep + notation.FormatFootnoteDef(id, "")
	change, changed := e.doc.Replace(docLen, docLen, prefix)
	newLen := e.doc.Text().Len()
	return newLen, newLen, change, changed
}

func (e *Editor) mapSavedBodySel(editStart, editEnd, insertedRunes int) {
	delta := insertedRunes - (editEnd - editStart)
	if delta == 0 {
		return
	}
	adjust := func(pos int) int {
		if pos >= editEnd {
			return max(0, pos+delta)
		}
		if pos > editStart {
			return editStart + insertedRunes
		}
		return pos
	}
	e.sidenote.savedBodySel.Anchor = adjust(e.sidenote.savedBodySel.Anchor)
	e.sidenote.savedBodySel.Caret = adjust(e.sidenote.savedBodySel.Caret)
}

func (e *Editor) changedSidenote(start metrics.Instant, change document.Change, changed bool) {
	e.stats.Edit, e.stats.EditOK = start.Elapsed()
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
		for _, peer := range e.shared.peers {
			if peer != e {
				peer.syncShared()
				peer.repaint()
			}
		}
	}
	e.syncSidenoteSignals()
	if e.sidenote.canvas.Valid() {
		b := e.sidenote.canvas.Bounds()
		e.syncSidenotes(b.W, b.H)
		e.updateSidenoteScreenRects(b.W, b.H)
	}
	if e.sidenote.activeID != "" {
		e.revealSidenote(e.sidenote.activeID)
	}
	e.repaint()
	if e.OnChange != nil {
		e.OnChange()
	}
}

// sidenoteTextClient implements ui.TextInputClient and ui.TextInputSelectionSetter
// for direct editing and Japanese IME input inside the sidenote gutter.
type sidenoteTextClient struct{ e *Editor }

var _ ui.TextInputClient = (*sidenoteTextClient)(nil)

func (c *sidenoteTextClient) activeSnapshot() (*sidenoteItem, ui.TextSnapshot) {
	item := c.e.activeSidenoteItem()
	if item == nil {
		return nil, ui.NewTextBuffer("").Snapshot()
	}
	return item, item.text
}

func (c *sidenoteTextClient) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	_, text := c.activeSnapshot()
	a, b := document.RuneRange(text, r)
	return text.Slice(a, b), document.UTF16Range(text, a, b)
}

func (c *sidenoteTextClient) Selection() ui.TextInputSelection {
	_, text := c.activeSnapshot()
	a, b := c.e.sidenote.sel.Range()
	a = max(0, min(a, text.Len()))
	b = max(0, min(b, text.Len()))
	return ui.TextInputSelection{
		Range:    document.UTF16Range(text, a, b),
		Reversed: c.e.sidenote.sel.Caret < c.e.sidenote.sel.Anchor,
	}
}

func (c *sidenoteTextClient) MarkedRange() (ui.TextInputRange, bool) {
	m := c.e.sidenote.marked
	if m == nil {
		return ui.TextInputRange{}, false
	}
	_, text := c.activeSnapshot()
	return document.UTF16Range(text, max(0, min(m.start, text.Len())), max(0, min(m.end, text.Len()))), true
}

func (c *sidenoteTextClient) SetTextSelection(r ui.TextInputRange) {
	e := c.e
	e.claimSelection()
	e.sidenoteUnmarkText()
	e.sidenote.pending = nil
	_, text := c.activeSnapshot()
	a, b := document.RuneRange(text, r)
	e.sidenote.sel = document.Selection{Anchor: a, Caret: b}
	e.sidenote.upstream = false
	e.repaint()
}

func (c *sidenoteTextClient) target(r *ui.TextInputRange) (int, int) {
	_, text := c.activeSnapshot()
	if r != nil {
		return document.RuneRange(text, *r)
	}
	if m := c.e.sidenote.marked; m != nil {
		return max(0, min(m.start, text.Len())), max(0, min(m.end, text.Len()))
	}
	a, b := c.e.sidenote.sel.Range()
	return max(0, min(a, text.Len())), max(0, min(b, text.Len()))
}

func (m *sidenoteComposition) add(c document.Change, changed bool) {
	if !changed {
		return
	}
	if m.changed {
		c = m.change.Then(c)
	}
	m.change, m.changed = c, true
}

func (c *sidenoteTextClient) SetMarkedText(r *ui.TextInputRange, value string, selected ui.TextInputRange) {
	e := c.e
	st := &e.sidenote
	e.claimSelection()
	st.pending = nil
	if value == "" {
		e.sidenoteCancelComposition()
		return
	}
	item := e.activeSidenoteItem()
	if item == nil {
		return
	}
	begin := metrics.Now()
	start, end := c.target(r)
	value = sanitizeSidenoteInput(value)
	if st.marked == nil {
		base := e.doc.State()
		if entry := e.layout.Footnotes().ByID[item.id]; entry != nil && entry.Def != nil {
			ls, le := e.Text().LineRange(entry.Def.Line)
			cs := min(ls+entry.Def.PrefixRunes, le)
			base.Selection = document.Selection{Anchor: min(cs+start, le), Caret: min(cs+end, le)}
		}
		st.marked = &sidenoteComposition{
			id:      item.id,
			base:    base,
			bodySel: st.savedBodySel,
		}
	}
	m := st.marked
	contentStart, contentEnd, createChange, created := e.ensureFootnoteDefRange(item.id)
	m.add(createChange, created)
	absStart := min(contentStart+start, contentEnd)
	absEnd := min(contentStart+end, contentEnd)
	change, changed := e.doc.Replace(absStart, absEnd, value)
	e.mapSavedBodySel(absStart, absEnd, utf8.RuneCountInString(value))
	if created {
		change = createChange.Then(change)
		changed = true
	}
	m.add(change, changed)
	m.start, m.end = start, start+utf8.RuneCountInString(value)

	// Recompute selection within the updated footnote content.
	newText := e.doc.Text()
	line := newText.LineAt(absStart)
	lineStart, lineEnd := newText.LineRange(line)
	newContent := newText.Slice(contentStart, lineEnd)
	_ = lineStart
	snap := ui.NewTextBuffer(newContent).Snapshot()
	offset := snap.UTF16Offset(m.start)
	n := snap.UTF16Offset(m.end) - offset
	selected.Start = max(0, min(selected.Start, n)) + offset
	selected.End = max(0, min(selected.End, n)) + offset
	a, b := document.RuneRange(snap, selected)
	st.sel = document.Selection{Anchor: a, Caret: b}
	e.restoreSidenoteBodySelection(item.id)
	e.changedSidenote(begin, change, changed)
}

func (c *sidenoteTextClient) ReplaceText(r *ui.TextInputRange, value string) {
	e := c.e
	st := &e.sidenote
	e.claimSelection()
	item := e.activeSidenoteItem()
	if item == nil {
		return
	}
	begin := metrics.Now()
	start, end := c.target(r)
	amend := r != nil && st.pending != nil && *r == *st.pending
	st.pending = nil
	value = sanitizeSidenoteInput(value)
	before := e.doc.State()
	contentStart, contentEnd, createChange, created := e.ensureFootnoteDefRange(item.id)
	absStart := min(contentStart+start, contentEnd)
	absEnd := min(contentStart+end, contentEnd)
	if !created {
		before.Selection = document.Selection{Anchor: absStart, Caret: absEnd}
	}
	change, changed := e.doc.Replace(absStart, absEnd, value)
	insRunes := utf8.RuneCountInString(value)
	e.mapSavedBodySel(absStart, absEnd, insRunes)
	if created {
		change = createChange.Then(change)
		changed = true
	}
	newLocal := start + insRunes
	st.sel = document.Selection{Anchor: newLocal, Caret: newLocal}
	st.upstream = false
	e.doc.Selection = document.Selection{Anchor: contentStart + newLocal, Caret: contentStart + newLocal}
	switch m := st.marked; {
	case m != nil:
		m.add(change, changed)
		if m.changed {
			e.doc.Record(m.base, m.change)
		}
		st.marked = nil
	case changed && amend && e.doc.CanUndo():
		e.doc.Amend(change)
	case changed:
		e.doc.Record(before, change)
	}
	e.restoreSidenoteBodySelection(item.id)
	e.changedSidenote(begin, change, changed)
}

func (c *sidenoteTextClient) UnmarkText() {
	c.e.sidenoteUnmarkText()
}

func (e *Editor) sidenoteUnmarkText() {
	st := &e.sidenote
	m := st.marked
	if m == nil {
		return
	}
	begin := metrics.Now()
	st.marked = nil
	if m.changed {
		if item := st.byID[m.id]; item != nil {
			r := document.UTF16Range(item.text, max(0, min(m.start, item.text.Len())), max(0, min(m.end, item.text.Len())))
			st.pending = &r
		}
		e.doc.Record(m.base, m.change)
	}
	e.changedSidenote(begin, document.Change{}, false)
}

func (e *Editor) sidenoteCancelComposition() {
	st := &e.sidenote
	m := st.marked
	if m == nil {
		return
	}
	begin := metrics.Now()
	st.marked = nil
	e.doc.Restore(m.base)
	st.savedBodySel = m.bodySel
	st.sel = document.Selection{Anchor: m.start, Caret: m.start}
	e.changedSidenote(begin, m.change.Reverse(), m.changed)
}

func (c *sidenoteTextClient) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	e := c.e
	item := e.activeSidenoteItem()
	if item == nil || !e.sidenote.canvas.Valid() {
		return ui.Rect{}, r, false
	}
	gb := e.sidenote.canvas.Bounds()
	e.syncSidenotes(gb.W, gb.H)
	e.updateSidenoteScreenRects(gb.W, gb.H)
	text := item.text
	a, b := document.RuneRange(text, r)
	var col, row int
	switch {
	case a < b:
		col, row = item.layout.LocateStart(text, a)
	case a == e.sidenote.sel.Caret:
		col, row = e.sidenoteCaret(item)
	default:
		col, row = item.layout.Locate(text, vertical.Position{Index: a})
	}
	g := item.geometry
	bounds := g.Caret(col, row)
	actual := document.UTF16Range(text, a, a)
	if a < b {
		column := item.layout.Column(text, col)
		if row < len(column.Cells) {
			last := row
			for last+1 < len(column.Cells) && !column.Cells[last+1].Spacer && column.LineStart+column.Cells[last+1].Start < b {
				last++
			}
			bounds = g.Cell(col, row)
			tail := g.Cell(col, last)
			if g.Horizontal {
				bounds.W = tail.X - bounds.X + tail.W
			} else {
				bounds.H = tail.Y - bounds.Y + tail.H
			}
			actual = document.UTF16Range(text, column.LineStart+column.Cells[row].Start, column.LineStart+column.Cells[last].End)
		}
	}
	bounds.X += item.textRect.X
	bounds.Y += item.textRect.Y
	viewport := ui.Rect{W: gb.W, H: gb.H}
	bounds = vertical.Intersect(bounds, viewport)
	visible := bounds.W > 0 && bounds.H > 0
	if visible && r.Start == r.End && a == e.sidenote.sel.Caret {
		// Place Windows IME candidate cleanly beside/below the composition range.
		if g.Horizontal {
			bounds = ui.Rect{
				X: max(0, min(bounds.X, gb.W-1)),
				Y: max(0, min(bounds.Y+bounds.H, gb.H-1)),
				W: 1, H: 1,
			}
		} else {
			bounds = ui.Rect{
				X: max(0, min(bounds.X+bounds.W+4, gb.W-1)),
				Y: max(0, min(bounds.Y, gb.H-1)),
				W: 1, H: max(1, min(bounds.H+4, gb.H-bounds.Y)),
			}
		}
	}
	return bounds, actual, visible
}

func (c *sidenoteTextClient) IndexForPoint(pt ui.Point) (int, bool) {
	e := c.e
	item := e.activeSidenoteItem()
	if item == nil {
		return 0, false
	}
	r := item.textRect
	if pt.X < r.X || pt.Y < r.Y || pt.X >= r.X+r.W || pt.Y >= r.Y+r.H {
		return 0, false
	}
	return item.text.UTF16Offset(e.sidenotePositionAt(item, pt.X, pt.Y).Index), true
}

// --- Body footnote interaction & navigation ---

func (e *Editor) footnoteAt(x, y float32) (id string, isDef bool, ok bool) {
	if e.layout.Columns() == 0 {
		return "", false, false
	}
	col, row := e.hit(x, y)
	g := e.geometry
	rect := g.Cell(col, row)
	if g.Horizontal && x < rect.X || !g.Horizontal && y < rect.Y {
		row--
		rect = g.Cell(col, row)
	}
	text := e.Text()
	line := e.layout.Column(text, col)
	if row < 0 || row >= len(line.Cells) || x < rect.X || x >= rect.X+rect.W || y < rect.Y || y >= rect.Y+rect.H {
		return "", false, false
	}
	cell := line.Cells[row]
	if cell.Decoration != nil {
		if cell.Decoration.FootnoteRef != nil {
			return cell.Decoration.FootnoteRef.ID, false, true
		}
		if cell.Decoration.FootnoteDef != nil {
			return cell.Decoration.FootnoteDef.ID, true, true
		}
	}
	// On the raw caret line, check source offsets against the footnote AST.
	lineIdx := text.LineAt(line.LineStart)
	local := cell.Start
	idx := e.layout.Footnotes()
	if def := idx.DefByLine[lineIdx]; def != nil && local < def.PrefixRunes {
		return def.ID, true, true
	}
	for _, ref := range idx.Refs {
		if ref.Line == lineIdx && local >= ref.Start && local < ref.End {
			return ref.ID, false, true
		}
	}
	return "", false, false
}

func (e *Editor) beginFootnotePress(ev ui.PointerEvent) {
	e.sidenote.bodyPress = footnotePress{}
	if ev.Clicks > 1 || e.marked != nil || ev.Mods&ui.Shift != 0 {
		return
	}
	id, isDef, ok := e.footnoteAt(ev.X, ev.Y)
	if !ok {
		return
	}
	col, _ := e.hit(ev.X, ev.Y)
	text := e.Text()
	clickedLine := text.LineAt(e.layout.Column(text, col).LineStart)
	// Single-click activates formatted footnote badges on non-caret lines;
	// on the raw caret line, Ctrl/Cmd+click activates so plain click edits source.
	if clickedLine != e.CaretLine() || !e.hadFocus || ev.Mods&(ui.Ctrl|ui.Super) != 0 {
		e.sidenote.bodyPress = footnotePress{x: ev.X, y: ev.Y, id: id, isDef: isDef, valid: true}
	}
}

func (e *Editor) updateFootnotePress(ev ui.PointerEvent) {
	press := &e.sidenote.bodyPress
	if !press.valid {
		return
	}
	if math.Abs(float64(ev.X-press.x)) > 3 || math.Abs(float64(ev.Y-press.y)) > 3 {
		press.valid = false
	}
}

func (e *Editor) finishFootnotePress(ev ui.PointerEvent, canceled bool) bool {
	e.updateFootnotePress(ev)
	press := e.sidenote.bodyPress
	e.sidenote.bodyPress = footnotePress{}
	if !press.valid || canceled || ev.Clicks > 1 {
		return false
	}
	if press.isDef {
		e.JumpToFootnoteReference(press.id)
	} else {
		e.JumpToFootnote(press.id)
	}
	return true
}

func (e *Editor) handleBodyFootnoteHover(x, y float32) {
	next := ""
	if e.layout.HasFootnotes() {
		if id, _, ok := e.footnoteAt(x, y); ok {
			next = id
		}
	}
	if e.sidenote.bodyHoverID != next {
		e.sidenote.bodyHoverID = next
		e.repaint()
	}
}

// FootnoteAtCaret reports the footnote ID if the caret is inside a reference or definition.
func (e *Editor) FootnoteAtCaret() (id string, isDef bool, ok bool) {
	if e.sidenote.hadFocus && e.sidenote.activeID != "" {
		return e.sidenote.activeID, true, true
	}
	text := e.Text()
	caret := e.selection().Caret
	lineIdx := text.LineAt(caret)
	lineStart, _ := text.LineRange(lineIdx)
	local := caret - lineStart
	idx := e.layout.Footnotes()
	if def := idx.DefByLine[lineIdx]; def != nil {
		return def.ID, true, true
	}
	for _, ref := range idx.Refs {
		if ref.Line == lineIdx && local >= ref.Start && local <= ref.End {
			return ref.ID, false, true
		}
	}
	return "", false, false
}

// JumpToFootnote moves focus from a body reference to its footnote (in the sidenote
// gutter when sidenote mode is active, or to the definition line in the body when off).
func (e *Editor) JumpToFootnote(id string) {
	if id == "" || e.Composing() {
		return
	}
	if e.sidenoteVisible() {
		st := &e.sidenote
		st.savedBodySel = e.doc.Selection
		st.activeID = id
		if st.canvas.Valid() {
			b := st.canvas.Bounds()
			e.syncSidenotes(b.W, b.H)
			e.updateSidenoteScreenRects(b.W, b.H)
			e.revealSidenote(id)
		} else {
			st.revealPendingID = id
		}
		end := 0
		if item := st.byID[id]; item != nil {
			end = item.text.Len()
		}
		st.sel = document.Selection{Anchor: end, Caret: end}
		st.upstream = false
		st.preferredOffset = -1
		e.focusSidenote()
		e.showSourceLine()
		e.repaint()
		return
	}
	idx := e.layout.Footnotes()
	entry := idx.ByID[id]
	if entry == nil || entry.Def == nil {
		e.setNotice("この脚注の定義が見つかりません")
		return
	}
	lineStart, lineEnd := e.Text().LineRange(entry.Def.Line)
	target := min(lineStart+entry.Def.PrefixRunes, lineEnd)
	e.pending = nil
	e.preferredOffset = -1
	e.move(vertical.Position{Index: target}, false, true)
	e.Focus()
}

// JumpToFootnoteReference moves focus from a footnote back to its reference in the body.
// Repeated calls cycle through multiple references to the same identifier.
func (e *Editor) JumpToFootnoteReference(id string) {
	if id == "" || e.Composing() {
		return
	}
	idx := e.layout.Footnotes()
	entry := idx.ByID[id]
	if entry == nil || len(entry.Refs) == 0 {
		e.Focus()
		return
	}
	if e.sidenote.lastRefOcc == nil {
		e.sidenote.lastRefOcc = make(map[string]int)
	}
	occ := 0
	if len(entry.Refs) > 1 {
		occ = e.sidenote.lastRefOcc[id] % len(entry.Refs)
		e.sidenote.lastRefOcc[id] = (occ + 1) % len(entry.Refs)
	}
	ref := entry.Refs[occ]
	lineStart, _ := e.Text().LineRange(ref.Line)
	target := lineStart + ref.End
	e.sidenoteUnmarkText()
	e.sidenote.hadFocus = false
	e.pending = nil
	e.preferredOffset = -1
	e.move(vertical.Position{Index: target}, false, true)
	e.Focus()
}

// InsertFootnote inserts a new [^N] reference at the body caret and creates its
// matching [^N]:  definition in a single Undo transaction.
func (e *Editor) InsertFootnote() {
	if e.Composing() {
		return
	}
	e.claimSelection()
	e.UnmarkText()
	e.sidenoteUnmarkText()
	e.preferredOffset = -1
	e.links.suggest = linkSuggest{}
	e.pending = nil

	begin, before := metrics.Now(), e.doc.State()
	tempID := notation.NextFootnoteID(e.layout.Footnotes())
	refText := notation.FormatFootnoteRef(tempID)

	_, insertAt := e.doc.Range()
	text := e.Text()
	lastLine := text.LineCount() - 1
	sep := "\n\n"
	if text.Len() == 0 {
		sep = ""
	} else if e.layout.IsFootnoteDefLine(lastLine) || strings.TrimSpace(text.Line(lastLine)) == "" {
		sep = "\n"
	}
	defSuffix := sep + notation.FormatFootnoteDef(tempID, "")

	change1, changed1 := e.doc.Replace(insertAt, insertAt, refText)
	refEnd := insertAt + utf8.RuneCountInString(refText)
	docEnd := e.doc.Text().Len()
	change2, changed2 := e.doc.Replace(docEnd, docEnd, defSuffix)
	change := change1
	if changed2 {
		if changed1 {
			change = change1.Then(change2)
		} else {
			change = change2
		}
	}

	finalID := tempID
	afterInsert := e.doc.Text().String()
	if renumbered, mapping, renumChanged := notation.RenumberFootnotes(afterInsert, false); renumChanged {
		if mapped, ok := mapping[tempID]; ok {
			finalID = mapped
		}
		if rc, ok := e.replaceMinimal(afterInsert, renumbered); ok {
			change = change.Then(rc)
			refEnd = notation.MapOffset(afterInsert, renumbered, refEnd)
		}
	}

	defCaret := e.doc.Text().Len()
	snap := e.doc.Text()
	fnIdx := notation.ParseFootnotes(snap.String())
	if entry := fnIdx.ByID[finalID]; entry != nil && entry.Def != nil {
		_, le := snap.LineRange(entry.Def.Line)
		defCaret = le
	}
	// Record the Undo transaction with after.Selection at the definition line so Redo
	// restores focus to the sidenote, while keeping the live body caret at refEnd in
	// sidenote mode so the body viewport never jumps to EOF.
	e.doc.Selection = document.Selection{Anchor: defCaret, Caret: defCaret}
	e.tableColumn = 0
	e.doc.Record(before, change)
	if e.sidenote.enabled {
		e.doc.Selection = document.Selection{Anchor: refEnd, Caret: refEnd}
	}
	e.changed(begin, change, true)

	if e.sidenote.enabled {
		e.layout.SetOpenFootnote(-1)
		e.JumpToFootnote(finalID)
	} else {
		e.reveal()
		e.Focus()
	}
}

func (e *Editor) replaceMinimal(oldText, newText string) (document.Change, bool) {
	if oldText == newText {
		return document.Change{}, false
	}
	oldRunes := []rune(oldText)
	newRunes := []rune(newText)
	prefix := 0
	for prefix < len(oldRunes) && prefix < len(newRunes) && oldRunes[prefix] == newRunes[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(oldRunes)-prefix && suffix < len(newRunes)-prefix &&
		oldRunes[len(oldRunes)-1-suffix] == newRunes[len(newRunes)-1-suffix] {
		suffix++
	}
	return e.doc.Replace(prefix, len(oldRunes)-suffix, string(newRunes[prefix:len(newRunes)-suffix]))
}

// autoRenumberFootnotes aligns paired numeric footnote IDs and sorts trailing
// definitions when the user finishes editing a line or pastes footnotes.
func (e *Editor) autoRenumberFootnotes(amend bool) bool {
	if e.Composing() || e.dragging || !e.layout.HasFootnotes() {
		return false
	}
	current := e.Text().String()
	renumbered, mapping, changed := notation.RenumberFootnotes(current, false)
	if !changed {
		return false
	}
	e.claimSelection()
	begin, before := metrics.Now(), e.doc.State()
	anchor := notation.MapOffset(current, renumbered, e.doc.Anchor)
	caret := notation.MapOffset(current, renumbered, e.doc.Caret)
	change, ok := e.replaceMinimal(current, renumbered)
	if !ok {
		return false
	}
	e.doc.Selection = document.Selection{Anchor: anchor, Caret: caret}
	e.tableColumn = 0
	if amend && e.doc.CanUndo() {
		e.doc.Amend(change)
	} else {
		e.doc.Record(before, change)
	}
	if e.sidenote.activeID != "" {
		if mapped, exists := mapping[e.sidenote.activeID]; exists {
			e.sidenote.activeID = mapped
		}
	}
	e.changed(begin, change, true)
	return true
}

// RenumberFootnotes explicitly renumbers numeric footnote IDs in body appearance
// order and sorts trailing definitions (Command Palette action).
func (e *Editor) RenumberFootnotes() {
	if e.Composing() {
		return
	}
	e.claimSelection()
	e.UnmarkText()
	e.sidenoteUnmarkText()
	current := e.Text().String()
	renumbered, mapping, changed := notation.RenumberFootnotes(current, true)
	if !changed {
		e.setNotice("振り直す脚注番号はありません")
		return
	}
	begin, before := metrics.Now(), e.doc.State()
	anchor := notation.MapOffset(current, renumbered, e.doc.Anchor)
	caret := notation.MapOffset(current, renumbered, e.doc.Caret)
	change, ok := e.replaceMinimal(current, renumbered)
	if !ok {
		return
	}
	e.doc.Selection = document.Selection{Anchor: anchor, Caret: caret}
	e.tableColumn = 0
	e.doc.Record(before, change)
	if e.sidenote.activeID != "" {
		if mapped, exists := mapping[e.sidenote.activeID]; exists {
			e.sidenote.activeID = mapped
		}
	}
	e.changed(begin, change, true)
	e.setNotice("脚注番号を振り直しました")
}

// DeleteFootnote removes the footnote definition and all references for id in a
// single Undo transaction.
func (e *Editor) DeleteFootnote(id string) {
	if id == "" || e.Composing() {
		return
	}
	e.claimSelection()
	e.UnmarkText()
	e.sidenoteUnmarkText()
	idx := e.layout.Footnotes()
	entry := idx.ByID[id]
	if entry == nil {
		return
	}

	type delSpan struct{ from, to int }
	var spans []delSpan
	text := e.Text()
	for _, ref := range entry.Refs {
		ls, _ := text.LineRange(ref.Line)
		spans = append(spans, delSpan{ls + ref.Start, ls + ref.End})
	}
	for _, def := range idx.Defs {
		if def.ID != id || def.Line < 0 || def.Line >= text.LineCount() {
			continue
		}
		if parsed, ok := notation.ParseFootnoteDef(text.Line(def.Line)); !ok || parsed.ID != id {
			continue
		}
		ls, le := text.LineRange(def.Line)
		from, to := ls, le
		if def.Line+1 < text.LineCount() {
			to = le + 1 // remove trailing newline
		} else if def.Line > 0 {
			from = ls - 1 // remove leading newline on last line
			if def.Line >= 2 && text.Line(def.Line-1) == "" {
				prevStart, _ := text.LineRange(def.Line - 1)
				from = prevStart - 1
			}
		}
		spans = append(spans, delSpan{from, to})
	}
	if len(spans) == 0 {
		return
	}
	// Sort descending so earlier replacements don't shift later rune offsets.
	sort.Slice(spans, func(i, j int) bool { return spans[i].from > spans[j].from })
	// Merge any overlapping ranges.
	merged := spans[:0]
	for _, sp := range spans {
		if len(merged) > 0 && sp.to >= merged[len(merged)-1].from {
			merged[len(merged)-1].from = min(merged[len(merged)-1].from, sp.from)
			continue
		}
		merged = append(merged, sp)
	}

	begin, before := metrics.Now(), e.doc.State()
	var total document.Change
	hasChange := false
	lastPos := 0
	for _, sp := range merged {
		c, ok := e.doc.Replace(sp.from, sp.to, "")
		if ok {
			if hasChange {
				total = total.Then(c)
			} else {
				total = c
				hasChange = true
			}
			lastPos = sp.from
		}
	}
	if !hasChange {
		return
	}
	n := e.doc.Text().Len()
	caret := max(0, min(lastPos, n))
	afterDelete := e.doc.Text().String()
	if renumbered, _, renumChanged := notation.RenumberFootnotes(afterDelete, false); renumChanged {
		if rc, ok := e.replaceMinimal(afterDelete, renumbered); ok {
			total = total.Then(rc)
			caret = notation.MapOffset(afterDelete, renumbered, caret)
		}
	}
	e.doc.Selection = document.Selection{Anchor: caret, Caret: caret}
	e.tableColumn = 0
	e.doc.Record(before, total)
	e.sidenote.activeID = ""
	e.sidenote.hoverID = ""
	e.sidenote.bodyHoverID = ""
	e.sidenote.hadFocus = false
	e.changed(begin, total, true)
	e.Focus()
}

func (e *Editor) restoreSidenoteBodySelection(id string) {
	if !e.sidenote.enabled {
		return
	}
	text := e.Text()
	n := text.Len()
	sel := e.sidenote.savedBodySel
	sel.Anchor = max(0, min(sel.Anchor, n))
	sel.Caret = max(0, min(sel.Caret, n))
	if !e.layout.IsFootnoteDefLine(text.LineAt(sel.Caret)) {
		e.doc.Selection = sel
		return
	}
	if entry := e.layout.Footnotes().ByID[id]; entry != nil && len(entry.Refs) > 0 {
		ls, _ := text.LineRange(entry.Refs[0].Line)
		pos := min(ls+entry.Refs[0].End, n)
		e.doc.Selection = document.Selection{Anchor: pos, Caret: pos}
		e.sidenote.savedBodySel = e.doc.Selection
	}
}

// syncAfterUndoRedo keeps body/sidenote focus consistent when undo/redo restores
// a selection inside a folded footnote definition line.
func (e *Editor) syncAfterUndoRedo() {
	if !e.sidenote.enabled {
		return
	}
	e.layout.SetOpenFootnote(-1)
	text := e.Text()
	line := text.LineAt(e.doc.Caret)
	def := e.layout.Footnotes().DefByLine[line]
	if def != nil {
		lineStart, lineEnd := text.LineRange(line)
		contentStart := min(lineStart+def.PrefixRunes, lineEnd)
		a := max(0, e.doc.Anchor-contentStart)
		b := max(0, e.doc.Caret-contentStart)
		st := &e.sidenote
		st.activeID = def.ID
		st.sel = document.Selection{Anchor: a, Caret: b}
		st.upstream = false
		if entry := e.layout.Footnotes().ByID[def.ID]; entry != nil && len(entry.Refs) > 0 {
			ls, _ := text.LineRange(entry.Refs[0].Line)
			pos := min(ls+entry.Refs[0].End, text.Len())
			st.savedBodySel = document.Selection{Anchor: pos, Caret: pos}
		}
		e.restoreSidenoteBodySelection(def.ID)
		if st.canvas.Valid() {
			gb := st.canvas.Bounds()
			e.syncSidenotes(gb.W, gb.H)
			e.updateSidenoteScreenRects(gb.W, gb.H)
			e.revealSidenote(def.ID)
		} else {
			st.revealPendingID = def.ID
		}
		e.focusSidenote()
		return
	}
	if e.sidenote.hadFocus {
		e.sidenote.hadFocus = false
		e.sidenote.activeID = ""
		e.Focus()
	}
}

// syncOpenFootnote keeps a footnote definition line unfolded ONLY while the user
// is actively typing it directly in the body in sidenote mode.
func (e *Editor) syncOpenFootnote() {
	if !e.sidenote.enabled || e.sidenote.hadFocus {
		e.layout.SetOpenFootnote(-1)
		return
	}
	openLine := e.layout.OpenFootnoteLine()
	if openLine >= 0 && e.CaretLine() != openLine {
		e.layout.SetOpenFootnote(-1)
	}
}
