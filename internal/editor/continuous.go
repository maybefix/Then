package editor

import (
	"fmt"
	"math"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/vertical"
)

const (
	continuousFirstHeader float32 = 28
	continuousSeparator   float32 = 44
)

// ContinuousSection is one manuscript inside a ContinuousView.
type ContinuousSection struct {
	ID     string
	Title  string
	Editor *Editor
}

// ContinuousView presents multiple independent Editors as a single continuous
// writing canvas (or a multi-file paged/manuscript view where each file begins
// on a new page). Edits, selections, and Undo/Redo stay per-file, while
// scrolling and caret movement cross file boundaries seamlessly.
type ContinuousView struct {
	sections         []ContinuousSection
	active           int
	scroll           scrollState
	width, height    float32
	transparentBg    bool
	scrollbarInset   float32
	canvas           ui.Element
	scrollbarEl      ui.Element
	ctx              *ui.Context
	viewMode         *ui.Signal[editorViewMode]
	pageSig          *ui.Signal[[2]int]
	focusRequested   bool
	hadFocus         bool
	pageIndex        int
	lastWheel        time.Time
	dragging         bool
	dragSection      int
	revealPending    bool
	smoothReveal     bool
	wasPaged         bool
	wasHorizontal    bool
	wasTypewriter    bool
	wasTypewriterPos float32
	layoutReady      bool

	starts      []float32
	extents     []float32
	pageCounts  []int
	totalExtent float32

	OnActiveChange func(index int)
	OnOpenSingle   func(index int)
	OnFocusChange  func(bool)
}

var _ ui.TextInputClient = (*ContinuousView)(nil)

func NewContinuousView() *ContinuousView {
	return &ContinuousView{}
}

func (cv *ContinuousView) ensureSignals() {
	if cv.viewMode == nil {
		cv.viewMode = ui.NewSignal(cv.currentViewMode())
	}
	if cv.pageSig == nil {
		cv.pageSig = ui.NewSignal([2]int{cv.pageIndex, max(1, cv.totalPages())})
	}
}

func (cv *ContinuousView) currentViewMode() editorViewMode {
	mode := editorViewMode{
		transparentBg:  cv.transparentBg,
		scrollbarInset: cv.scrollbarInset,
	}
	if g, ok := cv.referenceGeometry(); ok {
		mode.horizontal = g.Horizontal
		mode.paged = g.Paged
	}
	if ed := cv.ActiveEditor(); ed != nil {
		mode.verticalPageFlow = ed.pages.vertical
	}
	return mode
}

func (cv *ContinuousView) syncViewMode() {
	if cv.viewMode != nil {
		cv.viewMode.Set(cv.currentViewMode())
	}
}

func (cv *ContinuousView) syncPageSig() {
	if cv.pageSig != nil {
		cv.pageSig.Set([2]int{cv.pageIndex, max(1, cv.totalPages())})
	}
}

func (cv *ContinuousView) repaint() {
	if cv.canvas.Valid() {
		cv.canvas.Repaint()
	}
	if cv.scrollbarEl.Valid() {
		cv.scrollbarEl.Repaint()
	}
}

func (cv *ContinuousView) now() time.Time {
	if cv.ctx != nil {
		return cv.ctx.Now()
	}
	return time.Now()
}

func (cv *ContinuousView) SetSections(sections []ContinuousSection, active int) {
	for _, s := range cv.sections {
		if s.Editor != nil {
			s.Editor.continuousMode = false
			s.Editor.onBoundaryMove = nil
			s.Editor.onReveal = nil
			s.Editor.onRepaint = nil
		}
	}
	cv.sections = sections
	cv.layoutReady = false
	if len(sections) == 0 {
		cv.active = 0
		cv.syncViewMode()
		cv.repaint()
		return
	}
	cv.active = max(0, min(active, len(sections)-1))
	for i := range cv.sections {
		idx := i
		ed := cv.sections[i].Editor
		if ed == nil {
			continue
		}
		ed.continuousMode = true
		ed.SetPassive(i != cv.active)
		ed.showSourceLine()
		ed.onBoundaryMove = func(delta int, preferredOffset float32) {
			cv.stepSection(delta, preferredOffset)
		}
		ed.onReveal = func(smooth bool) {
			if idx == cv.active {
				cv.requestReveal(smooth)
			}
		}
		ed.onRepaint = func() {
			cv.syncViewMode()
			cv.repaint()
		}
	}
	if ed := cv.ActiveEditor(); ed != nil {
		ed.claimSelection()
	}
	cv.requestReveal(false)
	cv.syncViewMode()
	cv.repaint()
}

func (cv *ContinuousView) Detach() {
	for _, s := range cv.sections {
		if s.Editor != nil {
			s.Editor.continuousMode = false
			s.Editor.onBoundaryMove = nil
			s.Editor.onReveal = nil
			s.Editor.onRepaint = nil
		}
	}
	cv.sections = nil
	cv.active = 0
	cv.layoutReady = false
	cv.syncViewMode()
	cv.repaint()
}

func (cv *ContinuousView) ActiveIndex() int { return cv.active }

func (cv *ContinuousView) ActiveEditor() *Editor {
	if cv.active < 0 || cv.active >= len(cv.sections) {
		return nil
	}
	return cv.sections[cv.active].Editor
}

func (cv *ContinuousView) Focus() {
	cv.focusRequested = true
	if cv.canvas.Valid() {
		cv.focusRequested = false
		cv.canvas.Focus()
	}
}

func (cv *ContinuousView) HasFocus() bool { return cv.hadFocus }

func (cv *ContinuousView) SetTransparentBackground(transparent bool) {
	if cv.transparentBg == transparent {
		return
	}
	cv.transparentBg = transparent
	cv.syncViewMode()
	cv.repaint()
}

func (cv *ContinuousView) SetScrollbarInset(inset float32) {
	inset = max(0, inset)
	if cv.scrollbarInset == inset {
		return
	}
	cv.scrollbarInset = inset
	cv.syncViewMode()
	cv.repaint()
}

func (cv *ContinuousView) SetActive(index int, reveal bool) {
	if len(cv.sections) == 0 {
		return
	}
	index = max(0, min(index, len(cv.sections)-1))
	prev := cv.active
	if prev != index {
		if old := cv.ActiveEditor(); old != nil {
			old.UnmarkText()
			old.SetPassive(true)
			old.showSourceLine()
		}
		cv.active = index
		if cur := cv.ActiveEditor(); cur != nil {
			cur.SetPassive(false)
			cur.claimSelection()
			cur.showSourceLine()
		}
		if cv.OnActiveChange != nil {
			cv.OnActiveChange(index)
		}
	}
	if reveal {
		cv.requestReveal(false)
	}
}

func (cv *ContinuousView) RevealActive(smooth bool) {
	cv.requestReveal(smooth)
}

func (cv *ContinuousView) requestReveal(smooth bool) {
	cv.revealPending = true
	cv.smoothReveal = smooth
}

func (cv *ContinuousView) stepSection(delta int, preferredOffset float32) {
	if len(cv.sections) == 0 || delta == 0 {
		return
	}
	next := cv.active + delta
	if next < 0 || next >= len(cv.sections) {
		return
	}
	cv.SetActive(next, false)
	ed := cv.ActiveEditor()
	if ed == nil {
		return
	}
	ed.syncShared()
	if cv.width > 0 && cv.height > 0 {
		ed.resize(cv.width, cv.height)
	}
	cols := max(1, ed.layout.Columns())
	var pos vertical.Position
	if delta > 0 {
		col := ed.layout.Column(ed.Text(), 0)
		row := 0
		if preferredOffset >= 0 {
			row = ed.geometry.RowAtOffset(0, preferredOffset)
		}
		pos = col.Position(row)
		ed.preferredOffset = preferredOffset
	} else {
		col := ed.layout.Column(ed.Text(), cols-1)
		row := len(col.Cells)
		if preferredOffset >= 0 {
			row = ed.geometry.RowAtOffset(cols-1, preferredOffset)
		}
		pos = col.Position(row)
		ed.preferredOffset = preferredOffset
	}
	ed.pending = nil
	ed.move(pos, false, false)
	cv.requestReveal(cv.scroll.smooth && !ed.Composing())
}

func (cv *ContinuousView) referenceGeometry() (vertical.Geometry, bool) {
	ed := cv.ActiveEditor()
	if ed == nil && len(cv.sections) > 0 {
		ed = cv.sections[0].Editor
	}
	if ed == nil {
		return vertical.Geometry{}, false
	}
	return ed.geometry, true
}

func (cv *ContinuousView) syncOptionsFromActive() {
	ed := cv.ActiveEditor()
	if ed == nil {
		return
	}
	cv.scroll.center = ed.scroll.center && !ed.geometry.Paged
	cv.scroll.smooth = ed.scroll.smooth
	cv.scroll.position = ed.scroll.position
}

func (cv *ContinuousView) layoutSections(width, height float32) {
	prevW, prevH := cv.width, cv.height
	cv.width, cv.height = width, height
	n := len(cv.sections)
	if cap(cv.starts) < n {
		cv.starts = make([]float32, n)
		cv.extents = make([]float32, n)
		cv.pageCounts = make([]int, n)
	} else {
		cv.starts = cv.starts[:n]
		cv.extents = cv.extents[:n]
		cv.pageCounts = cv.pageCounts[:n]
	}
	if n == 0 {
		cv.totalExtent = 0
		return
	}
	for i := range cv.sections {
		ed := cv.sections[i].Editor
		ed.syncShared()
		ed.continuousMode = true
		ed.resize(width, height)
		if ed.geometry.Paged {
			ed.updatePages()
			cv.pageCounts[i] = max(1, len(ed.pages.starts)-1)
		} else {
			cv.pageCounts[i] = 1
		}
	}
	g, ok := cv.referenceGeometry()
	if !ok {
		return
	}
	padding := g.BlockPadding()
	cursor := padding + continuousFirstHeader
	for i := range cv.sections {
		ed := cv.sections[i].Editor
		cols := ed.layout.Columns()
		ext := ed.geometry.LineStart(cols) - ed.geometry.LineStart(0)
		if ext < ed.geometry.Pitch() {
			ext = ed.geometry.Pitch()
		}
		cv.starts[i] = cursor
		cv.extents[i] = ext
		cursor += ext
		if i+1 < n {
			cursor += continuousSeparator
		}
	}
	cv.totalExtent = max(0, cursor-padding)
	cv.syncOptionsFromActive()
	resized := prevW != width || prevH != height
	if !cv.layoutReady || cv.wasPaged != g.Paged || cv.wasHorizontal != g.Horizontal ||
		cv.wasTypewriter != cv.scroll.center || cv.wasTypewriterPos != cv.scroll.position ||
		(resized && (cv.scroll.center || g.Paged)) {
		cv.layoutReady = true
		cv.wasPaged = g.Paged
		cv.wasHorizontal = g.Horizontal
		cv.wasTypewriter = cv.scroll.center
		cv.wasTypewriterPos = cv.scroll.position
		cv.scroll.follow = caretFollow{}
		cv.requestReveal(false)
	}
}

func (cv *ContinuousView) syncSectionScrolls() {
	g, ok := cv.referenceGeometry()
	if !ok || g.Paged || len(cv.starts) < len(cv.sections) {
		return
	}
	padding := g.BlockPadding()
	for i := range cv.sections {
		ed := cv.sections[i].Editor
		s := cv.scroll.offset - (cv.starts[i] - padding)
		ed.geometry.Scroll = s
		ed.scroll.offset = s
	}
}

func (cv *ContinuousView) typewriterTarget() float32 {
	g, ok := cv.referenceGeometry()
	if !ok {
		return 0
	}
	pos := cv.scroll.position
	if pos == 0 {
		pos = .5
	}
	return g.BlockPoint(pos*g.Width, pos*g.Height)
}

func (cv *ContinuousView) scrollLimits() (float32, float32) {
	g, ok := cv.referenceGeometry()
	if !ok || len(cv.sections) == 0 || len(cv.starts) < len(cv.sections) || len(cv.extents) < len(cv.sections) {
		return 0, 0
	}
	extent := g.BlockExtent()
	padding := g.BlockPadding()
	if cv.scroll.center {
		target := cv.typewriterTarget()
		firstEd := cv.sections[0].Editor
		lastIdx := len(cv.sections) - 1
		lastEd := cv.sections[lastIdx].Editor
		lastCols := max(1, lastEd.layout.Columns())
		lo := cv.starts[0] + firstEd.geometry.LinePitch(0)/2 - target
		hi := cv.starts[lastIdx] + cv.extents[lastIdx] - lastEd.geometry.LinePitch(lastCols-1)/2 - target
		if hi < lo {
			hi = lo
		}
		return lo, hi
	}
	trailing := padding
	if g.Horizontal && g.BlockInset > 0 {
		trailing *= 2
	}
	usable := max(0, extent-padding-trailing)
	return 0, max(0, cv.totalExtent-usable)
}

func (cv *ContinuousView) setScroll(offset float32) {
	lo, hi := cv.scrollLimits()
	cv.scroll.offset = max(lo, min(hi, offset))
	cv.syncSectionScrolls()
}

func (cv *ContinuousView) totalPages() int {
	total := 0
	for _, c := range cv.pageCounts {
		total += max(1, c)
	}
	return max(1, total)
}

func (cv *ContinuousView) locateGlobalPage(globalPage int) (secIdx, localPage int) {
	if len(cv.sections) == 0 {
		return 0, 0
	}
	p := max(0, min(globalPage, cv.totalPages()-1))
	for i, c := range cv.pageCounts {
		c = max(1, c)
		if p < c {
			return i, p
		}
		p -= c
	}
	last := len(cv.sections) - 1
	return last, max(0, cv.pageCounts[last]-1)
}

func (cv *ContinuousView) globalPageFor(secIdx, localPage int) int {
	page := 0
	for i := 0; i < secIdx && i < len(cv.pageCounts); i++ {
		page += max(1, cv.pageCounts[i])
	}
	if secIdx >= 0 && secIdx < len(cv.pageCounts) {
		page += max(0, min(localPage, max(1, cv.pageCounts[secIdx])-1))
	}
	return page
}

func (cv *ContinuousView) setGlobalPage(index int, moveCaret bool) {
	if len(cv.sections) == 0 {
		return
	}
	total := cv.totalPages()
	index = max(0, min(index, total-1))
	prevPage := cv.pageIndex
	cv.pageIndex = index
	secIdx, localPage := cv.locateGlobalPage(index)
	ed := cv.sections[secIdx].Editor
	ed.setPage(localPage)
	if secIdx != cv.active {
		cv.SetActive(secIdx, false)
	}
	if moveCaret && index != prevPage {
		first, _ := ed.pageBodyRange(localPage)
		col := ed.layout.Column(ed.Text(), first)
		ed.move(col.Position(0), false, false)
	}
}

func (cv *ContinuousView) revealCaret(smooth bool) {
	ed := cv.ActiveEditor()
	if ed == nil || len(cv.starts) <= cv.active {
		return
	}
	if !smooth {
		cv.scroll.follow = caretFollow{}
	}
	col, _ := ed.caret()
	if ed.geometry.Paged {
		ed.updatePages()
		local := ed.pages.pageOf(col)
		ed.setPage(local)
		ed.revealOnSheet(col)
		cv.pageIndex = cv.globalPageFor(cv.active, local)
		return
	}
	cv.syncSectionScrolls()
	g := ed.geometry
	start := g.LineStart(col)
	pitch := g.LinePitch(col)
	padding := g.BlockPadding()
	if cv.scroll.center {
		target := cv.scroll.offset + start + pitch/2 - cv.typewriterTarget()
		if smooth {
			lo, hi := cv.scrollLimits()
			target = max(lo, min(hi, target))
			follow := &cv.scroll.follow
			if !follow.active || math.Abs(float64(target-follow.target)) > .001 {
				follow.active, follow.target, follow.deadline = true, target, time.Time{}
			}
		} else {
			cv.setScroll(target)
		}
		return
	}
	if start < padding {
		cv.setScroll(cv.scroll.offset + start - padding)
	} else if end := g.BlockExtent() - padding; start+pitch > end {
		cv.setScroll(cv.scroll.offset + start + pitch - end)
	} else {
		cv.setScroll(cv.scroll.offset)
	}
}

func (cv *ContinuousView) advanceCaretFollow(now time.Time, scale float32) bool {
	follow := &cv.scroll.follow
	if !follow.active {
		return false
	}
	if follow.deadline.IsZero() {
		follow.deadline = now.Add(followDuration)
	}
	delta := follow.target - cv.scroll.offset
	distance := math.Abs(float64(delta))
	pixel := 1 / float64(max(1, scale))
	if distance <= pixel || !now.Before(follow.deadline) {
		cv.setScroll(follow.target)
		*follow = caretFollow{}
		return false
	}
	elapsed := followFrame
	if !follow.last.IsZero() {
		elapsed = now.Sub(follow.last)
	}
	if elapsed > 0 {
		follow.last = now
		fraction := -math.Expm1(-float64(min(elapsed, 64*time.Millisecond)) / float64(followTimeConstant))
		step := min(distance, max(pixel, distance*fraction))
		cv.setScroll(cv.scroll.offset + float32(math.Copysign(step, float64(delta))))
	}
	return true
}

func (cv *ContinuousView) sectionAt(x, y float32) int {
	if len(cv.sections) == 0 {
		return 0
	}
	g, ok := cv.referenceGeometry()
	if !ok {
		return 0
	}
	if g.Paged {
		secIdx, _ := cv.locateGlobalPage(cv.pageIndex)
		return secIdx
	}
	bp := g.BlockPoint(x, y) + cv.scroll.offset
	for i := 0; i < len(cv.starts); i++ {
		if i+1 < len(cv.starts) {
			mid := (cv.starts[i] + cv.extents[i] + cv.starts[i+1]) / 2
			if bp < mid {
				return i
			}
		} else {
			return i
		}
	}
	return len(cv.sections) - 1
}

func (cv *ContinuousView) handlePointer(ev ui.PointerEvent) {
	ed := cv.ActiveEditor()
	if ed == nil {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		cv.scroll.follow = caretFollow{}
		hit := cv.sectionAt(ev.X, ev.Y)
		if hit != cv.active {
			cv.SetActive(hit, false)
			ed = cv.ActiveEditor()
		}
		cv.syncSectionScrolls()
		cv.dragging = true
		cv.dragSection = cv.active
		ed.handlePointer(ev)
		cv.repaint()
	case ui.PointerMove:
		if cv.dragging {
			g, ok := cv.referenceGeometry()
			if ok && !g.Paged {
				point := g.BlockPoint(ev.X, ev.Y)
				delta := (min(0, point) + max(0, point-g.BlockExtent())) * .35
				if delta != 0 {
					cv.setScroll(cv.scroll.offset + delta)
				}
			}
			cv.syncSectionScrolls()
			if cv.dragSection >= 0 && cv.dragSection < len(cv.sections) {
				cv.sections[cv.dragSection].Editor.handlePointer(ev)
			}
			cv.repaint()
		}
	case ui.PointerRelease, ui.PointerCancel:
		if (ev.Kind == ui.PointerCancel || ev.Button == 0) && cv.dragging {
			cv.dragging = false
			cv.syncSectionScrolls()
			if cv.dragSection >= 0 && cv.dragSection < len(cv.sections) {
				cv.sections[cv.dragSection].Editor.handlePointer(ev)
			}
			cv.repaint()
		}
	}
}

func (cv *ContinuousView) handleScroll(ev ui.ScrollEvent) bool {
	if cv.wheel(ev) {
		cv.repaint()
		return true
	}
	return false
}

func (cv *ContinuousView) handleKey(ev ui.KeyEvent) bool {
	ed := cv.ActiveEditor()
	if ed == nil {
		return false
	}
	cv.syncSectionScrolls()
	if ed.handleKey(ev) {
		cv.repaint()
		return true
	}
	return false
}

func (cv *ContinuousView) SetTextSelection(r ui.TextInputRange) {
	if ed := cv.ActiveEditor(); ed != nil {
		cv.syncSectionScrolls()
		ed.SetTextSelection(r)
		cv.repaint()
	}
}

func (cv *ContinuousView) Command(name string, run bool) bool {
	if ed := cv.ActiveEditor(); ed != nil {
		cv.syncSectionScrolls()
		ok := ed.Command(name, run)
		if ok && run {
			cv.repaint()
		}
		return ok
	}
	return false
}

func (cv *ContinuousView) wheel(ev ui.ScrollEvent) bool {
	g, ok := cv.referenceGeometry()
	if !ok {
		return false
	}
	if g.Paged {
		if ev.DY > -3 && ev.DY < 3 {
			return ev.DX != 0 || ev.DY != 0
		}
		now := cv.now()
		if !cv.lastWheel.IsZero() && now.Sub(cv.lastWheel) >= 0 && now.Sub(cv.lastWheel) < 280*time.Millisecond {
			return true
		}
		cv.lastWheel = now
		delta := 1
		if ev.DY < 0 {
			delta = -1
		}
		cv.setGlobalPage(cv.pageIndex+delta, true)
		cv.syncPageSig()
		return true
	}
	delta := ev.DY
	if !g.Horizontal && math.Abs(float64(ev.DX)) >= math.Abs(float64(ev.DY)) {
		delta = -ev.DX
	}
	if delta != 0 {
		cv.scroll.follow = caretFollow{}
	}
	cv.setScroll(cv.scroll.offset + delta)
	return delta != 0
}

func (cv *ContinuousView) ScrollUnit() float64 {
	g, ok := cv.referenceGeometry()
	if !ok {
		return 0
	}
	if g.Paged {
		last := cv.totalPages() - 1
		if last <= 0 {
			if cv.ActiveEditor() != nil && cv.ActiveEditor().pages.vertical {
				return 0
			}
			return 1
		}
		ratio := float64(cv.pageIndex) / float64(last)
		if cv.ActiveEditor() != nil && cv.ActiveEditor().pages.vertical {
			return ratio
		}
		return 1 - ratio
	}
	lo, hi := cv.scrollLimits()
	if lo == hi {
		if g.Horizontal {
			return 0
		}
		return 1
	}
	if g.Horizontal {
		return float64((cv.scroll.offset - lo) / (hi - lo))
	}
	return float64((hi - cv.scroll.offset) / (hi - lo))
}

func (cv *ContinuousView) SetScrollUnit(unit float64) {
	cv.scroll.follow = caretFollow{}
	g, ok := cv.referenceGeometry()
	if !ok {
		return
	}
	if g.Paged {
		if cv.ActiveEditor() == nil || !cv.ActiveEditor().pages.vertical {
			unit = 1 - unit
		}
		cv.setGlobalPage(int(math.Round(unit*float64(cv.totalPages()-1))), true)
		return
	}
	lo, hi := cv.scrollLimits()
	if g.Horizontal {
		cv.setScroll(lo + float32(unit)*(hi-lo))
		return
	}
	cv.setScroll(hi - float32(unit)*(hi-lo))
}

func (cv *ContinuousView) contextMenu(m *ui.Menu) {
	ed := cv.ActiveEditor()
	if ed == nil {
		return
	}
	ed.contextMenu(m)
	if cv.OnOpenSingle != nil && cv.active >= 0 && cv.active < len(cv.sections) {
		idx := cv.active
		m.Separator()
		m.Item("このファイルを単独タブで開く").OnClick(func() {
			cv.OnOpenSingle(idx)
		})
	}
}

// WritingView renders the continuous manuscript canvas plus its scrollbar gutter.
func (cv *ContinuousView) WritingView(disabled bool) {
	cv.writingView(disabled, nil)
}

func (cv *ContinuousView) WritingViewBound(disabled func() bool) {
	cv.writingView(false, disabled)
}

func (cv *ContinuousView) writingView(staticDisabled bool, disabled func() bool) {
	cv.ensureSignals()
	ui.DynamicOn(func() editorViewMode { return cv.viewMode.Get() }, func(mode editorViewMode) {
		if len(cv.sections) == 0 {
			return
		}
		if mode.paged && mode.verticalPageFlow {
			cv.viewInner(staticDisabled, disabled, mode)
			return
		}
		dir := mygostyle.Vertical
		if mode.horizontal && !mode.paged {
			dir = mygostyle.Horizontal
		}
		ui.Box().Style(
			mygostyle.Direction(dir), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.MinHeight(0),
			mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Stretch),
		).Children(func() {
			cv.viewInner(staticDisabled, disabled, mode)
			if disabled != nil {
				cv.scrollbarView(disabled, mode)
			} else {
				cv.scrollbarView(func() bool { return staticDisabled }, mode)
			}
		})
	})
}

func (cv *ContinuousView) viewInner(staticDisabled bool, disabled func() bool, mode editorViewMode) {
	if mode.paged {
		ui.Box().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.MinHeight(0), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
			cv.canvasView(staticDisabled, disabled, mode)
			if disabled != nil {
				cv.pageButtons(disabled, mode)
			} else {
				cv.pageButtons(func() bool { return staticDisabled }, mode)
			}
		})
		return
	}
	cv.canvasView(staticDisabled, disabled, mode)
}

func (cv *ContinuousView) pageButtons(disabled func() bool, mode editorViewMode) {
	c := ui.Current()
	size := c.Size()
	for _, dir := range []int{-1, 1} {
		d := dir
		label, arrow := "前のページ", "›"
		if d > 0 {
			label, arrow = "次のページ", "‹"
		}
		if mode.verticalPageFlow {
			arrow = "⌃"
			if d > 0 {
				arrow = "⌄"
			}
		}
		edgeAttr := mygostyle.Dynamic(func() mygostyle.Attr {
			sz := size.Get()
			margin := float32(0)
			if sz.Width >= 480 && sz.Height >= 360 {
				margin = 20
			}
			edge := max(0, margin-10)
			if mode.verticalPageFlow {
				if d < 0 {
					return mygostyle.Top(edge)
				}
				return mygostyle.Bottom(edge)
			}
			if d < 0 {
				return mygostyle.Right(edge)
			}
			return mygostyle.Left(edge)
		})
		var posStyle mygostyle.Attr
		if mode.verticalPageFlow {
			posStyle = mygostyle.Of(mygostyle.Position(mygostyle.Absolute), mygostyle.Radius(7), mygostyle.Width(46), mygostyle.Height(20), mygostyle.Left(mygostyle.Percent(50)), mygostyle.Translate(-23, 0), edgeAttr)
		} else {
			posStyle = mygostyle.Of(mygostyle.Position(mygostyle.Absolute), mygostyle.Radius(7), mygostyle.Width(20), mygostyle.Height(46), mygostyle.Top(mygostyle.Percent(50)), mygostyle.Translate(0, -23), edgeAttr)
		}
		ui.Button(arrow).Key(label).Label(label).Tooltip(label).Style(posStyle).
			Disabled(func() bool {
				if disabled != nil && disabled() {
					return true
				}
				pg := cv.pageSig.Get()
				return pg[0]+d < 0 || pg[0]+d >= pg[1]
			}).
			OnClick(func() {
				cv.setGlobalPage(cv.pageIndex+d, true)
				cv.syncPageSig()
				cv.repaint()
			})
	}
}

func (cv *ContinuousView) canvasView(staticDisabled bool, disabled func() bool, mode editorViewMode) {
	c := ui.Current()
	cv.ctx = c
	ed := cv.ActiveEditor()
	if ed == nil {
		return
	}
	if ed.panelOwner() == nil {
		ed.claimSelection()
	}
	for i := range cv.sections {
		cv.sections[i].Editor.ctx = c
		cv.sections[i].Editor.ensureSignals()
	}
	label := "縦書き連続本文"
	if mode.horizontal {
		label = "横書き連続本文"
	}
	attrs := []mygostyle.Attr{mygostyle.Grow(1), mygostyle.Overflow(mygostyle.Clip), mygostyle.MinWidth(0), mygostyle.MinHeight(0), mygostyle.Cursor(mygostyle.CursorText)}
	if !mode.transparentBg {
		attrs = append(attrs, mygostyle.Background(mygostyle.Palette.Surface))
	}
	isDisabled := staticDisabled
	if disabled != nil {
		ui.Watch(disabled, func(v, _ bool) { isDisabled = v })
	}
	canvas := ui.Box().
		Label(label).Role(ui.RoleTextField).
		TextInputClient(cv).
		OnPointer(cv.handlePointer).
		OnPointerMove(func(x, y float32) {
			if cur := cv.ActiveEditor(); cur != nil {
				cv.syncSectionScrolls()
				cur.handleImagePointerMove(x, y, isDisabled)
			}
		}).
		OnHover(func(in bool) {
			if !in {
				if cur := cv.ActiveEditor(); cur != nil {
					cur.clearImageHover()
				}
			}
		}).
		OnScroll(cv.handleScroll).
		OnKey(cv.handleKey).
		OnFocus(func(focused bool) {
			cv.hadFocus = focused
			for i := range cv.sections {
				cv.sections[i].Editor.hadFocus = focused && i == cv.active
			}
			if !focused {
				if cur := cv.ActiveEditor(); cur != nil {
					cur.clearSuggest()
				}
			}
			cv.repaint()
			if cv.OnFocusChange != nil {
				cv.OnFocusChange(focused)
			}
		}).
		AutoFocus().
		PopoverMenu(cv.contextMenu).
		Style(attrs...).
		Ref(&cv.canvas)
	if disabled != nil {
		canvas.Disabled(disabled)
	} else {
		canvas.Disabled(staticDisabled)
	}
	if cv.focusRequested && !isDisabled {
		cv.focusRequested = false
		c.Post(func() {
			if cv.canvas.Valid() && !isDisabled {
				cv.canvas.Focus()
			}
		})
	}
	canvas.OnDrop(func(post PostTextDrop, at ui.Point) {
		cur := cv.ActiveEditor()
		if cur == nil || isDisabled || cur.Composing() {
			return
		}
		b := cv.canvas.Bounds()
		x, y := at.X-b.X, at.Y-b.Y
		hit := cv.sectionAt(x, y)
		if hit != cv.active {
			cv.SetActive(hit, false)
			cur = cv.ActiveEditor()
		}
		cv.syncSectionScrolls()
		cur.move(cur.positionAt(x, y), false, false)
		cur.ReplaceText(nil, post.Body)
		cv.Focus()
		cv.repaint()
	})
	canvas.Draw(func(p *ui.Painter, bounds ui.Rect) {
		if bounds.W <= 0 || bounds.H <= 0 {
			return
		}
		cv.layoutSections(bounds.W, bounds.H)
		if cv.revealPending {
			smooth := cv.smoothReveal
			cv.revealPending = false
			cv.smoothReveal = false
			cv.revealCaret(smooth)
		}
		g, ok := cv.referenceGeometry()
		if !ok {
			return
		}
		theme := p.Theme()
		focused := cv.hadFocus
		if g.Paged {
			cv.drawPaged(p, bounds, focused, theme)
			return
		}
		if cv.advanceCaretFollow(p.Now(), p.Scale()) {
			p.AnimationFrame()
		}
		cv.setScroll(cv.scroll.offset)
		p.Clip(bounds, 0, func() {
			cv.drawContinuous(p, bounds, focused, theme)
		})
	})
	ui.Dynamic(func() {
		cur := cv.ActiveEditor()
		if cur == nil {
			return
		}
		cur.ensureSignals()
		_ = cur.suggestSig.Get()
		dis := staticDisabled
		if disabled != nil {
			dis = disabled()
		}
		if !cv.hadFocus || dis {
			return
		}
		cur.linkSuggestions(cv.canvas.Bounds())
	})
	ui.Dynamic(func() {
		cur := cv.ActiveEditor()
		if cur == nil {
			return
		}
		cur.ensureSignals()
		_ = cur.imageSig.Get()
		dis := staticDisabled
		if disabled != nil {
			dis = disabled()
		}
		if dis || cur.marked != nil {
			return
		}
		cur.renderImagePreview(cv.canvas)
	})
}

func (cv *ContinuousView) drawPaged(p *ui.Painter, bounds ui.Rect, focused bool, theme *ui.Theme) {
	secIdx, localPage := cv.locateGlobalPage(cv.pageIndex)
	if secIdx < 0 || secIdx >= len(cv.sections) {
		return
	}
	sec := cv.sections[secIdx]
	ed := sec.Editor
	ed.setPage(localPage)
	ed.drawPage(p, bounds, focused && secIdx == cv.active, theme)

	// Subtle file name header and global page counter on the sheet margins.
	sheet := ed.pages.sheet
	sheet.X += bounds.X
	sheet.Y += bounds.Y
	font := ui.Font{Size: 10.5}
	titleGlyphs := ui.Shape(sec.Title, font)
	titleW := float32(0)
	for _, gl := range titleGlyphs {
		titleW = max(titleW, gl.X+gl.Advance)
	}
	if ed.geometry.Horizontal {
		p.Glyphs(titleGlyphs, sheet.X+14, sheet.Y+18, theme.TextMuted)
	} else {
		p.Glyphs(titleGlyphs, sheet.X+sheet.W-14-titleW, sheet.Y+18, theme.TextMuted)
	}
	counter := fmt.Sprintf("%d / %d", cv.pageIndex+1, cv.totalPages())
	countGlyphs := ui.Shape(counter, ui.Font{Size: 10})
	p.Glyphs(countGlyphs, sheet.X+14, sheet.Y+sheet.H-10, theme.TextMuted)
}

func (cv *ContinuousView) drawContinuous(p *ui.Painter, bounds ui.Rect, focused bool, theme *ui.Theme) {
	g, ok := cv.referenceGeometry()
	if !ok {
		return
	}
	scale := max(float32(1), p.Scale())
	hairline := 1 / scale
	snap := func(v float32) float32 { return float32(math.Round(float64(v*scale))) / scale }

	// Single typewriter guide line across the unified canvas.
	if cv.scroll.center && cv.ActiveEditor() != nil && cv.ActiveEditor().typewriterGuide {
		target := cv.typewriterTarget()
		guide := ui.Rect{X: snap(bounds.X + bounds.W - target), Y: bounds.Y, W: hairline, H: bounds.H}
		if g.Horizontal {
			guide = ui.Rect{X: bounds.X, Y: snap(bounds.Y + target), W: bounds.W, H: hairline}
		}
		p.Fill(guide, theme.Accent.Alpha(.10), 0)
	}

	viewExtent := g.BlockExtent()
	inlineStart, inlineLen := g.InlineStart()
	labelFont := ui.Font{Size: 11}
	ruleColor := theme.TextMuted.Alpha(.34)
	labelColor := theme.TextMuted.Alpha(.82)

	drawLabel := func(title string, blockPos float32, isFirst bool) {
		if blockPos < -120 || blockPos > viewExtent+120 {
			return
		}
		glyphs := ui.Shape(title, labelFont)
		tw := float32(0)
		for _, gl := range glyphs {
			tw = max(tw, gl.X+gl.Advance)
		}
		if g.Horizontal {
			y := bounds.Y + blockPos
			if isFirst {
				y = bounds.Y + blockPos - 10
			}
			p.Glyphs(glyphs, bounds.X+inlineStart, y, labelColor)
			return
		}
		// Vertical writing: place the subtle file name above the inline measure
		// (and well above line numbers when shown, or in the bottom margin when
		// the top margin is too tight), aligned with the section's start edge.
		x := bounds.X + bounds.W - blockPos - tw
		var y float32
		if g.LineNumbers {
			if inlineStart >= 44 {
				y = bounds.Y + inlineStart - 34
			} else {
				y = bounds.Y + min(bounds.H-10, inlineStart+inlineLen+18)
			}
		} else {
			y = bounds.Y + max(float32(16), inlineStart-14)
		}
		p.Glyphs(glyphs, x, y, labelColor)
	}

	// First section's file name header.
	if len(cv.sections) > 0 {
		firstPos := cv.starts[0] - cv.scroll.offset
		drawLabel(cv.sections[0].Title, firstPos, true)
	}

	for i := range cv.sections {
		start := cv.starts[i] - cv.scroll.offset
		end := start + cv.extents[i]
		if end >= -60 && start <= viewExtent+60 {
			cv.sections[i].Editor.draw(p, bounds, focused && i == cv.active, theme)
		}
		if i+1 < len(cv.sections) {
			nextStart := cv.starts[i+1] - cv.scroll.offset
			sepMid := (end + nextStart) / 2
			if sepMid >= -40 && sepMid <= viewExtent+40 {
				if g.Horizontal {
					y := snap(bounds.Y + sepMid)
					p.Fill(ui.Rect{X: bounds.X + inlineStart, Y: y, W: inlineLen, H: hairline}, ruleColor, 0)
					drawLabel(cv.sections[i+1].Title, sepMid+17, false)
				} else {
					x := snap(bounds.X + bounds.W - sepMid)
					p.Fill(ui.Rect{X: x, Y: bounds.Y + inlineStart, W: hairline, H: inlineLen}, ruleColor, 0)
					drawLabel(cv.sections[i+1].Title, nextStart, false)
				}
			}
		}
	}
}

// --- Scrollbar ------------------------------------------------------------

func (cv *ContinuousView) scrollbar(bounds ui.Rect, style ui.ScrollbarStyle) ui.Scrollbar {
	g, ok := cv.referenceGeometry()
	if !ok {
		return ui.Scrollbar{Box: bounds, Style: style}
	}
	if g.Paged {
		view := cv.width
		sheetW := float32(0)
		if ed := cv.ActiveEditor(); ed != nil {
			sheetW = ed.pages.sheet.W
		}
		travel := float32(max(0, cv.totalPages()-1)) * (sheetW + pageGap)
		return ui.Scrollbar{Box: bounds, Horizontal: true, View: view, Content: view + travel,
			Offset: float32(cv.ScrollUnit()) * travel, Style: style}
	}
	lo, hi := cv.scrollLimits()
	view := g.BlockExtent()
	return ui.Scrollbar{
		Box: bounds, Horizontal: !g.Horizontal,
		View: view, Content: view + hi - lo, Offset: float32(cv.ScrollUnit()) * (hi - lo),
		Style: style,
	}
}

func (cv *ContinuousView) clampedScrollbarInset(length float32) float32 {
	if cv.scrollbarInset <= 0 || length <= 0 {
		return 0
	}
	return min(cv.scrollbarInset, length/4)
}

func (cv *ContinuousView) scrollbarBox(bounds ui.Rect) ui.Rect {
	g, ok := cv.referenceGeometry()
	if ok && g.Horizontal && !g.Paged {
		inset := cv.clampedScrollbarInset(bounds.H)
		bounds.Y += inset
		bounds.H = max(0, bounds.H-2*inset)
		return bounds
	}
	inset := cv.clampedScrollbarInset(bounds.W)
	bounds.X += inset
	bounds.W = max(0, bounds.W-2*inset)
	return bounds
}

func (cv *ContinuousView) resolvedScrollbarStyle(t *ui.Theme) ui.ScrollbarStyle {
	rounded := cv.scrollbarInset > 0
	trackColor := t.Scrollbar.Alpha(.12)
	if rounded {
		trackColor = mygostyle.Transparent
	}
	return (ui.ScrollbarStyle{
		TrackWidth: scrollbarWidth, ThumbWidth: 6, MinLength: 40,
		Track: trackColor, Thumb: t.Scrollbar, Hover: t.TextMuted, Active: t.TextMuted,
	}).Resolve(t)
}

func (cv *ContinuousView) scrollbarView(disabled func() bool, mode editorViewMode) {
	c := ui.Current()
	rounded := mode.scrollbarInset > 0
	attrs := []mygostyle.Attr{mygostyle.NoShrink(true)}
	if !mode.transparentBg {
		attrs = append(attrs, mygostyle.Background(mygostyle.Palette.Surface))
	}
	if mode.horizontal && !mode.paged {
		attrs = append(attrs, mygostyle.Width(scrollbarWidth), mygostyle.Height(mygostyle.Fill))
	} else {
		attrs = append(attrs, mygostyle.Height(scrollbarWidth), mygostyle.Width(mygostyle.Fill))
	}
	ui.Box().
		Role(ui.RoleScroll).Label("連続本文スクロール").
		Disabled(disabled).
		Style(attrs...).
		Ref(&cv.scrollbarEl).
		OnScroll(cv.handleScroll).
		OnPointer(func(ev ui.PointerEvent) {
			cv.scrollbarPointer(ev, cv.resolvedScrollbarStyle(c.Theme()))
		}).
		Draw(func(p *ui.Painter, bounds ui.Rect) {
			t := p.Theme()
			st := cv.resolvedScrollbarStyle(t)
			box := cv.scrollbarBox(bounds)
			bar := cv.scrollbar(box, st)
			hovered := p.Hovered()
			if rounded && bar.Scrolls() && (hovered || cv.scroll.dragging) {
				pill := box
				if bar.Horizontal {
					pill.Y += (pill.H - 6) / 2
					pill.H = 6
				} else {
					pill.X += (pill.W - 6) / 2
					pill.W = 6
				}
				p.Fill(pill, t.Scrollbar.Alpha(.12), 3)
			}
			p.Scrollbar(bar, ui.ScrollbarState{Hovered: hovered, Dragging: cv.scroll.dragging})
		})
}

func (cv *ContinuousView) scrollbarPointer(ev ui.PointerEvent, style ui.ScrollbarStyle) {
	g, ok := cv.referenceGeometry()
	if !ok {
		return
	}
	bounds := ui.Rect{W: cv.width, H: scrollbarWidth}
	point := ev.X
	if g.Horizontal && !g.Paged {
		inset := cv.clampedScrollbarInset(cv.height)
		bounds.W, bounds.H = scrollbarWidth, max(0, cv.height-2*inset)
		point = ev.Y - inset
	} else {
		inset := cv.clampedScrollbarInset(cv.width)
		bounds.W = max(0, cv.width-2*inset)
		point = ev.X - inset
	}
	bar := cv.scrollbar(bounds, style)
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || !bar.Scrolls() {
			return
		}
		cv.scroll.follow = caretFollow{}
		start, length := bar.Thumb()
		if point < start || point > start+length {
			if g.Paged {
				delta := 1
				if point > start {
					delta = -1
				}
				cv.setGlobalPage(cv.pageIndex+delta, true)
				cv.syncPageSig()
				cv.repaint()
				return
			}
			delta := -bar.View
			if point > start {
				delta = bar.View
			}
			cv.SetScrollUnit(float64((bar.Offset + delta) / (bar.Content - bar.View)))
			cv.repaint()
			return
		}
		cv.scroll.grab, cv.scroll.dragging = point-start, true
		cv.repaint()
	case ui.PointerMove:
		if cv.scroll.dragging && bar.Scrolls() {
			cv.SetScrollUnit(float64(bar.OffsetAt(point-cv.scroll.grab) / (bar.Content - bar.View)))
			cv.repaint()
		}
	case ui.PointerRelease, ui.PointerCancel:
		if (ev.Kind == ui.PointerCancel || ev.Button == 0) && cv.scroll.dragging {
			cv.scroll.dragging = false
			cv.repaint()
		}
	}
}

// --- ui.TextInputClient delegation to the active section ------------------

func (cv *ContinuousView) TextForRange(r ui.TextInputRange) (string, ui.TextInputRange) {
	if ed := cv.ActiveEditor(); ed != nil {
		return ed.TextForRange(r)
	}
	return "", ui.TextInputRange{}
}

func (cv *ContinuousView) Selection() ui.TextInputSelection {
	if ed := cv.ActiveEditor(); ed != nil {
		return ed.Selection()
	}
	return ui.TextInputSelection{}
}

func (cv *ContinuousView) MarkedRange() (ui.TextInputRange, bool) {
	if ed := cv.ActiveEditor(); ed != nil {
		return ed.MarkedRange()
	}
	return ui.TextInputRange{}, false
}

func (cv *ContinuousView) SetMarkedText(r *ui.TextInputRange, value string, selected ui.TextInputRange) {
	if ed := cv.ActiveEditor(); ed != nil {
		ed.SetMarkedText(r, value, selected)
	}
}

func (cv *ContinuousView) ReplaceText(r *ui.TextInputRange, value string) {
	if ed := cv.ActiveEditor(); ed != nil {
		ed.ReplaceText(r, value)
	}
}

func (cv *ContinuousView) UnmarkText() {
	if ed := cv.ActiveEditor(); ed != nil {
		ed.UnmarkText()
	}
}

func (cv *ContinuousView) BoundsForRange(r ui.TextInputRange) (ui.Rect, ui.TextInputRange, bool) {
	if ed := cv.ActiveEditor(); ed != nil {
		cv.syncSectionScrolls()
		return ed.BoundsForRange(r)
	}
	return ui.Rect{}, r, false
}

func (cv *ContinuousView) IndexForPoint(pt ui.Point) (int, bool) {
	if ed := cv.ActiveEditor(); ed != nil {
		cv.syncSectionScrolls()
		return ed.IndexForPoint(pt)
	}
	return 0, false
}

// PageSummary returns the current global page (1-based) and total page count
// in paged mode.
func (cv *ContinuousView) PageSummary() (current, total int) {
	if cv.pageSig != nil {
		_ = cv.pageSig.Get()
	}
	return cv.pageIndex + 1, cv.totalPages()
}

// JumpToSection selects section index, moves its caret to line 0 (or keeps
// caret when keepCaret is true), and reveals it.
func (cv *ContinuousView) JumpToSection(index int, keepCaret bool) {
	if index < 0 || index >= len(cv.sections) {
		return
	}
	cv.SetActive(index, false)
	if !keepCaret {
		if ed := cv.ActiveEditor(); ed != nil {
			ed.move(vertical.Position{Index: 0}, false, false)
		}
	}
	cv.requestReveal(false)
	cv.Focus()
}

// SelectSectionMatch selects a search match in section index and reveals it.
func (cv *ContinuousView) SelectSectionMatch(index int, m document.Match) {
	if index < 0 || index >= len(cv.sections) {
		return
	}
	cv.SetActive(index, false)
	if ed := cv.ActiveEditor(); ed != nil {
		ed.SelectMatch(m)
	}
	cv.requestReveal(false)
}
