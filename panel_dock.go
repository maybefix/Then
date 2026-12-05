package main

import (
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
)

type panelSnapZone uint8

const (
	snapNone panelSnapZone = iota
	snapLeft
	snapLeftTop
	snapLeftBottom
	snapRight
	snapRightTop
	snapRightBottom
)

func (z panelSnapZone) isSnapped() bool { return z != snapNone }
func (z panelSnapZone) isLeft() bool {
	return z == snapLeft || z == snapLeftTop || z == snapLeftBottom
}
func (z panelSnapZone) isRight() bool {
	return z == snapRight || z == snapRightTop || z == snapRightBottom
}
func (z panelSnapZone) isTop() bool    { return z == snapLeftTop || z == snapRightTop }
func (z panelSnapZone) isBottom() bool { return z == snapLeftBottom || z == snapRightBottom }
func (z panelSnapZone) isFull() bool   { return z == snapLeft || z == snapRight }

func (z panelSnapZone) fullZone() panelSnapZone {
	if z.isLeft() {
		return snapLeft
	}
	if z.isRight() {
		return snapRight
	}
	return snapNone
}

func (z panelSnapZone) topZone() panelSnapZone {
	if z.isLeft() {
		return snapLeftTop
	}
	if z.isRight() {
		return snapRightTop
	}
	return snapNone
}

func (z panelSnapZone) bottomZone() panelSnapZone {
	if z.isLeft() {
		return snapLeftBottom
	}
	if z.isRight() {
		return snapRightBottom
	}
	return snapNone
}

func (z panelSnapZone) sameSide(other panelSnapZone) bool {
	return (z.isLeft() && other.isLeft()) || (z.isRight() && other.isRight())
}

func (z panelSnapZone) name() string {
	switch z {
	case snapLeft:
		return "left"
	case snapLeftTop:
		return "left-top"
	case snapLeftBottom:
		return "left-bottom"
	case snapRight:
		return "right"
	case snapRightTop:
		return "right-top"
	case snapRightBottom:
		return "right-bottom"
	}
	return ""
}

func parsePanelSnapZone(name string) panelSnapZone {
	switch name {
	case "left":
		return snapLeft
	case "left-top":
		return snapLeftTop
	case "left-bottom":
		return snapLeftBottom
	case "right":
		return snapRight
	case "right-top":
		return snapRightTop
	case "right-bottom":
		return snapRightBottom
	}
	return snapNone
}

func (z panelSnapZone) previewLabel(split bool) string {
	switch z {
	case snapLeft:
		return "左に固定"
	case snapLeftTop:
		if split {
			return "左上に分割"
		}
		return "左上に固定"
	case snapLeftBottom:
		if split {
			return "左下に分割"
		}
		return "左下に固定"
	case snapRight:
		return "右に固定"
	case snapRightTop:
		if split {
			return "右上に分割"
		}
		return "右上に固定"
	case snapRightBottom:
		if split {
			return "右下に分割"
		}
		return "右下に固定"
	}
	return ""
}

const (
	defaultDockWidth     float32 = 300
	maxDockWidth         float32 = 520
	minCenterStageWidth  float32 = 320
	minDockSplitHeight   float32 = 144
	defaultDockRatio     float32 = 0.5
	snapTriggerMargin    float32 = 28
	snapSplitUpperBand   float32 = 0.38
	snapSplitLowerBand   float32 = 0.62
	snapTearOffThreshold float32 = 8
)

type dockSideState struct {
	width float32
	ratio float32
}

func (s *dockSideState) resolvedWidth() float32 {
	if s.width <= 0 {
		return defaultDockWidth
	}
	return max(minPanelWidth, min(s.width, maxDockWidth))
}

func (s *dockSideState) resolvedRatio() float32 {
	if s.ratio <= 0 || s.ratio >= 1 {
		return defaultDockRatio
	}
	return max(0.2, min(s.ratio, 0.8))
}

type dockSideLayout struct {
	top     *panelWindow
	bottom  *panelWindow
	width   float32 // rendered sidebar width (0 if empty)
	pushed  bool    // true when pushing out the center stage; false when narrow overlay fallback
	topH    float32 // height of top panel (or full height when single panel)
	bottomH float32 // height of bottom panel (0 when single panel)
}

func (s dockSideLayout) empty() bool { return s.top == nil && s.bottom == nil }
func (s dockSideLayout) split() bool { return s.top != nil && s.bottom != nil }

const dockCardGap float32 = 8

func (s dockSideLayout) rectFor(panel *panelWindow, left, floatingCard bool, totalWidth, totalHeight float32) (ui.Rect, bool) {
	if s.empty() {
		return ui.Rect{}, false
	}
	margin := float32(0)
	if floatingCard {
		margin = dockCardGap
	}
	x := margin
	if !left {
		x = max(margin, totalWidth-margin-s.width)
	}
	if panel == s.top {
		if s.bottom == nil {
			return ui.Rect{X: x, Y: margin, W: s.width, H: max(0, totalHeight-2*margin)}, true
		}
		return ui.Rect{X: x, Y: margin, W: s.width, H: s.topH}, true
	}
	if panel == s.bottom {
		if s.top == nil {
			return ui.Rect{X: x, Y: margin, W: s.width, H: max(0, totalHeight-2*margin)}, true
		}
		y := margin + s.topH + margin
		return ui.Rect{X: x, Y: y, W: s.width, H: max(0, totalHeight-margin-y)}, true
	}
	return ui.Rect{}, false
}

type dockLayout struct {
	left, right  dockSideLayout
	leftPush     float32
	rightPush    float32
	floatingCard bool
	outerMargin  float32
}

func (d dockLayout) rectFor(panel *panelWindow, totalWidth, totalHeight float32) (rect ui.Rect, side panelSnapZone, split bool, pushed bool, ok bool) {
	if r, hit := d.left.rectFor(panel, true, d.floatingCard, totalWidth, totalHeight); hit {
		if d.left.split() {
			if panel == d.left.top {
				return r, snapLeftTop, true, d.left.pushed, true
			}
			return r, snapLeftBottom, true, d.left.pushed, true
		}
		return r, snapLeft, false, d.left.pushed, true
	}
	if r, hit := d.right.rectFor(panel, false, d.floatingCard, totalWidth, totalHeight); hit {
		if d.right.split() {
			if panel == d.right.top {
				return r, snapRightTop, true, d.right.pushed, true
			}
			return r, snapRightBottom, true, d.right.pushed, true
		}
		return r, snapRight, false, d.right.pushed, true
	}
	return ui.Rect{}, snapNone, false, false, false
}

func (a *application) allPanelWindows() []*panelWindow {
	p := &a.panels
	list := []*panelWindow{
		&p.outline, &p.search, &p.scene, &p.connections, &p.properties, &p.ideas, &p.proofread,
	}
	for _, rv := range a.plugins.views {
		list = append(list, a.pluginPanelWindow(pluginPanelID(rv.view.PluginID, rv.view.ID)))
	}
	if a.treeReference.panel.status != panelClosed || a.treeReference.panel.snap.isSnapped() {
		list = append(list, &a.treeReference.panel)
	}
	return list
}

func (a *application) dockSideRef(side panelSnapZone) *dockSideState {
	if side.isRight() {
		return &a.panels.rightDock
	}
	return &a.panels.leftDock
}

// openDockedOnSide returns the currently open docked panels on side, excluding
// exclude and any panel currently torn off in mid-drag.
func (a *application) openDockedOnSide(side panelSnapZone, exclude *panelWindow) []*panelWindow {
	var out []*panelWindow
	for _, pw := range a.allPanelWindows() {
		if pw == exclude || pw.status != panelOpen || !pw.snap.sameSide(side) {
			continue
		}
		if pw.dragging && pw.dragTornOff {
			continue
		}
		out = append(out, pw)
	}
	return out
}

func orderSidePanels(panels []*panelWindow) (top, bottom *panelWindow) {
	if len(panels) == 0 {
		return nil, nil
	}
	if len(panels) == 1 {
		return panels[0], nil
	}
	for _, pw := range panels {
		if pw.snap.isTop() && top == nil {
			top = pw
		} else if pw.snap.isBottom() && bottom == nil {
			bottom = pw
		}
	}
	for _, pw := range panels {
		if pw == top || pw == bottom {
			continue
		}
		if top == nil {
			top = pw
		} else if bottom == nil {
			bottom = pw
		}
	}
	return top, bottom
}

func computeSplitHeights(totalHeight, ratio float32) (topH, bottomH float32) {
	if totalHeight <= 0 {
		return 0, 0
	}
	minH := min(minDockSplitHeight, totalHeight*0.5)
	topH = float32(math.Round(float64(totalHeight * ratio)))
	topH = max(minH, min(topH, totalHeight-minH))
	bottomH = max(0, totalHeight-topH)
	return topH, bottomH
}

func (a *application) computeDockLayout(width, height float32) dockLayout {
	floatingCard := a.palette.floatingCard && !a.focusMode
	outerMargin := float32(0)
	innerGap := float32(0)
	if floatingCard {
		outerMargin = dockCardGap
		// Writing, continuous, and scopeHome stages already provide 8 DIP padding
		// around their center card; corkboard and canvas fill their stage directly.
		if a.corkboard.open || a.home.canvas {
			innerGap = dockCardGap
		}
	}
	pushPad := outerMargin + innerGap
	d := dockLayout{floatingCard: floatingCard, outerMargin: outerMargin}
	leftPanels := a.openDockedOnSide(snapLeft, nil)
	rightPanels := a.openDockedOnSide(snapRight, nil)
	d.left.top, d.left.bottom = orderSidePanels(leftPanels)
	d.right.top, d.right.bottom = orderSidePanels(rightPanels)

	hasLeft, hasRight := !d.left.empty(), !d.right.empty()
	if !hasLeft && !hasRight {
		return d
	}

	leftWant := a.panels.leftDock.resolvedWidth()
	rightWant := a.panels.rightDock.resolvedWidth()
	maxPerSide := max(minPanelWidth, min(maxDockWidth, width*0.48))
	leftWant = min(leftWant, maxPerSide)
	rightWant = min(rightWant, maxPerSide)

	switch {
	case hasLeft && hasRight:
		budget := width - minCenterStageWidth - 2*pushPad
		if budget >= 2*minPanelWidth {
			if leftWant+rightWant <= budget {
				d.left.width, d.right.width = leftWant, rightWant
			} else {
				// Scale both widths proportionally within budget, keeping >= minPanelWidth.
				scale := budget / (leftWant + rightWant)
				lw := max(minPanelWidth, float32(math.Round(float64(leftWant*scale))))
				rw := max(minPanelWidth, budget-lw)
				if lw+rw > budget {
					lw = max(minPanelWidth, budget-rw)
				}
				d.left.width, d.right.width = lw, rw
			}
			d.left.pushed, d.right.pushed = true, true
			d.leftPush, d.rightPush = d.left.width+pushPad, d.right.width+pushPad
		} else if singleBudget := width - minCenterStageWidth - pushPad; singleBudget >= minPanelWidth {
			// Fit left sidebar in push mode; right falls back to snapped overlay.
			d.left.width = min(leftWant, singleBudget)
			d.left.pushed = true
			d.leftPush = d.left.width + pushPad
			d.right.width = min(rightWant, max(minPanelWidth, width-2*outerMargin))
			d.right.pushed = false
		} else {
			// Window too narrow for push docking; both fall back to snapped overlays.
			d.left.width = min(leftWant, max(0, width-2*outerMargin))
			d.right.width = min(rightWant, max(0, width-2*outerMargin))
			d.left.pushed, d.right.pushed = false, false
		}
	case hasLeft:
		budget := width - minCenterStageWidth - pushPad
		if budget >= minPanelWidth {
			d.left.width = min(leftWant, budget)
			d.left.pushed = true
			d.leftPush = d.left.width + pushPad
		} else {
			d.left.width = min(leftWant, max(0, width-2*outerMargin))
			d.left.pushed = false
		}
	case hasRight:
		budget := width - minCenterStageWidth - pushPad
		if budget >= minPanelWidth {
			d.right.width = min(rightWant, budget)
			d.right.pushed = true
			d.rightPush = d.right.width + pushPad
		} else {
			d.right.width = min(rightWant, max(0, width-2*outerMargin))
			d.right.pushed = false
		}
	}

	usableSplitH := max(0, height-3*outerMargin)
	usableFullH := max(0, height-2*outerMargin)
	if d.left.split() {
		d.left.topH, d.left.bottomH = computeSplitHeights(usableSplitH, a.panels.leftDock.resolvedRatio())
	} else if !d.left.empty() {
		d.left.topH = usableFullH
	}
	if d.right.split() {
		d.right.topH, d.right.bottomH = computeSplitHeights(usableSplitH, a.panels.rightDock.resolvedRatio())
	} else if !d.right.empty() {
		d.right.topH = usableFullH
	}
	return d
}

// snapPanel snaps panel to zone (or unsnaps to floating when zone == snapNone).
func (a *application) snapPanel(panel *panelWindow, zone panelSnapZone) {
	if panel == nil {
		return
	}
	panel.snapMenuOpen = false
	if zone == snapNone {
		panel.snap = snapNone
		a.panels.raise(panel)
		return
	}
	// Preserve a valid floating restore frame before docking.
	if !panel.snap.isSnapped() && panel.frame.W == 0 && panel.shown.W > 0 {
		panel.frame = panel.shown
	}
	sideState := a.dockSideRef(zone)
	if sideState.width <= 0 {
		w := panel.frame.W
		if w <= 0 {
			w = panel.shown.W
		}
		if w <= 0 {
			w = defaultDockWidth
		}
		sideState.width = max(minPanelWidth, min(w, 420))
	}
	if sideState.ratio <= 0 || sideState.ratio >= 1 {
		sideState.ratio = defaultDockRatio
	}

	others := a.openDockedOnSide(zone, panel)
	switch {
	case zone.isFull():
		for _, other := range others {
			other.snap = snapNone
		}
		panel.snap = zone
	case zone.isTop():
		switch len(others) {
		case 0:
			panel.snap = zone
		case 1:
			others[0].snap = zone.bottomZone()
			panel.snap = zone
		default:
			top, bottom := orderSidePanels(others)
			if top != nil {
				top.snap = snapNone
			}
			if bottom != nil {
				bottom.snap = zone.bottomZone()
			}
			panel.snap = zone
		}
	case zone.isBottom():
		switch len(others) {
		case 0:
			panel.snap = zone
		case 1:
			others[0].snap = zone.topZone()
			panel.snap = zone
		default:
			top, bottom := orderSidePanels(others)
			if bottom != nil {
				bottom.snap = snapNone
			}
			if top != nil {
				top.snap = zone.topZone()
			}
			panel.snap = zone
		}
	}
	if panel.status != panelOpen {
		panel.status = panelOpen
		panel.restore = false
	}
	a.panels.raise(panel)
}

// reconcilePanelSnapOnOpen adjusts panel.snap when reopening a closed or
// minimized panel so it cleanly re-docks without evicting already-open panels
// if its saved slot is already taken.
func (a *application) reconcilePanelSnapOnOpen(panel *panelWindow) {
	if panel == nil || !panel.snap.isSnapped() {
		return
	}
	others := a.openDockedOnSide(panel.snap, panel)
	switch len(others) {
	case 0:
		return
	case 1:
		other := others[0]
		if panel.snap.isFull() {
			panel.snap = snapNone
			return
		}
		if panel.snap.isTop() {
			if other.snap.isFull() || other.snap.isBottom() {
				other.snap = panel.snap.bottomZone()
				return
			}
			panel.snap = snapNone
			return
		}
		if panel.snap.isBottom() {
			if other.snap.isFull() || other.snap.isTop() {
				other.snap = panel.snap.topZone()
				return
			}
			panel.snap = snapNone
			return
		}
	default:
		panel.snap = snapNone
	}
}

// detectSnapZone maps a pointer position inside the writing area to one of the
// 6 snap zones, accounting for whether panels are already docked on that side.
func (a *application) detectSnapZone(panel *panelWindow, px, py, width, height float32) panelSnapZone {
	if width <= 0 || height <= 0 {
		return snapNone
	}
	var side panelSnapZone
	switch {
	case px <= snapTriggerMargin:
		side = snapLeft
	case px >= width-snapTriggerMargin:
		side = snapRight
	default:
		return snapNone
	}
	others := a.openDockedOnSide(side, panel)
	if len(others) == 0 {
		return side
	}
	cy := max(0, min(py, height))
	frac := cy / height
	switch {
	case frac < snapSplitUpperBand:
		return side.topZone()
	case frac > snapSplitLowerBand:
		return side.bottomZone()
	default:
		return side
	}
}

func (a *application) snapPreviewRect(zone panelSnapZone, width, height float32) (ui.Rect, bool) {
	if !zone.isSnapped() || width <= 0 || height <= 0 {
		return ui.Rect{}, false
	}
	floatingCard := a.palette.floatingCard && !a.focusMode
	sideState := a.dockSideRef(zone)
	w := sideState.resolvedWidth()
	if a.panels.draggingPanel != nil && sideState.width <= 0 {
		if pw := a.panels.draggingPanel.frame.W; pw > 0 {
			w = max(minPanelWidth, min(pw, 420))
		} else if pw := a.panels.draggingPanel.shown.W; pw > 0 {
			w = max(minPanelWidth, min(pw, 420))
		}
	}
	maxW := max(minPanelWidth, min(maxDockWidth, width*0.48))
	w = min(w, min(maxW, width))
	if floatingCard {
		m := dockCardGap
		x := m
		if zone.isRight() {
			x = max(m, width-m-w)
		}
		var y, h float32
		if zone.isFull() {
			y, h = m, max(0, height-2*m)
		} else {
			topH, botH := computeSplitHeights(max(0, height-3*m), sideState.resolvedRatio())
			if zone.isTop() {
				y, h = m, topH
			} else {
				y, h = m+topH+m, botH
			}
		}
		return ui.Rect{X: x, Y: y, W: w, H: h}, !zone.isFull()
	}
	x := float32(0)
	if zone.isRight() {
		x = max(0, width-w)
	}
	var y, h float32
	if zone.isFull() {
		y, h = 0, height
	} else {
		topH, botH := computeSplitHeights(height, sideState.resolvedRatio())
		if zone.isTop() {
			y, h = 0, topH
		} else {
			y, h = topH, botH
		}
	}
	const inset float32 = 4
	rect := ui.Rect{
		X: x + inset,
		Y: y + inset,
		W: max(0, w-inset*2),
		H: max(0, h-inset*2),
	}
	split := !zone.isFull()
	return rect, split
}

func (a *application) snapPreviewOverlay(c *ui.Context, width, height float32) {
	zone := a.panels.snapPreview
	if !zone.isSnapped() || a.panels.draggingPanel == nil {
		return
	}
	rect, split := a.snapPreviewRect(zone, width, height)
	if rect.W <= 0 || rect.H <= 0 {
		return
	}
	t := c.Theme()
	fillAlpha := float32(0.18)
	if t.Dark {
		fillAlpha = 0.24
	}
	radius := float32(8)
	if a.palette.floatingCard && !a.focusMode && a.palette.def.radiusCard > 0 {
		radius = a.palette.def.radiusCard
	}
	ui.Box(c.Key("snap preview")).Absolute().Left(rect.X).Top(rect.Y).Size(rect.W, rect.H).
		ZIndex(19).AlignItems(ui.Center).Justify(ui.Center).
		Background(t.Accent.Alpha(fillAlpha)).Border(2, t.Accent.Alpha(0.85)).Radius(radius).
		Children(func() {
			ui.Box(c).Padding(5, 12).Radius(999).Background(t.Background.Alpha(0.95)).Border(1, t.Accent).
				Children(func() {
					ui.Text(c, zone.previewLabel(split)).FontSize(12).FontWeight(650).TextColor(t.Text).SingleLine().Role(ui.RoleNone)
				})
		})
}

func (a *application) dockSplitters(c *ui.Context, dock dockLayout, width, height float32, disabled bool) {
	t := c.Theme()
	drawHighlight := func(horizontal bool) func(*ui.Painter, ui.Rect) {
		return func(p *ui.Painter, r ui.Rect) {
			if horizontal {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + 3, W: r.W, H: 2}, t.Accent, 0)
			} else {
				p.Fill(ui.Rect{X: r.X + 3, Y: r.Y, W: 2, H: r.H}, t.Accent, 0)
			}
		}
	}
	m := dock.outerMargin
	splitterTop := m
	splitterHeight := max(0, height-2*m)

	// Left sidebar width splitter.
	if dock.left.pushed && dock.left.width > 0 {
		maxW := max(minPanelWidth, min(maxDockWidth, width-minCenterStageWidth-dock.rightPush-m))
		leftSplitterX := dock.left.width - 4
		if dock.floatingCard {
			leftSplitterX = m + dock.left.width
		}
		splitter := ui.Box(c.Key("dock left width splitter")).Absolute().
			Left(leftSplitterX).Top(splitterTop).Width(8).Height(splitterHeight).
			ZIndex(2).Role(ui.RoleSplitter).Label("左サイドバーの幅").
			Value(strconv.Itoa(int(math.Round(float64(dock.left.width))))).
			Cursor(ui.CursorResizeEW).Focusable().Disabled(disabled)
		if splitter.Hovered() || splitter.Focused() || splitter.Pressed() {
			splitter.Draw(drawHighlight(false))
		}
		if dx, _, pressed := splitter.Dragged(); pressed && dx != 0 {
			a.panels.leftDock.width = max(minPanelWidth, min(dock.left.width+dx, maxW))
		}
		if splitter.DoubleClicked() {
			a.panels.leftDock.width = min(defaultDockWidth, maxW)
		}
		splitter.OnShortcut(0, ui.KeyLeft, func() {
			a.panels.leftDock.width = max(minPanelWidth, dock.left.width-16)
		})
		splitter.OnShortcut(0, ui.KeyRight, func() {
			a.panels.leftDock.width = min(maxW, dock.left.width+16)
		})
	}

	// Right sidebar width splitter.
	if dock.right.pushed && dock.right.width > 0 {
		maxW := max(minPanelWidth, min(maxDockWidth, width-minCenterStageWidth-dock.leftPush-m))
		rightSplitterX := width - dock.right.width - 4
		if dock.floatingCard {
			rightSplitterX = width - m - dock.right.width - 8
		}
		splitter := ui.Box(c.Key("dock right width splitter")).Absolute().
			Left(rightSplitterX).Top(splitterTop).Width(8).Height(splitterHeight).
			ZIndex(2).Role(ui.RoleSplitter).Label("右サイドバーの幅").
			Value(strconv.Itoa(int(math.Round(float64(dock.right.width))))).
			Cursor(ui.CursorResizeEW).Focusable().Disabled(disabled)
		if splitter.Hovered() || splitter.Focused() || splitter.Pressed() {
			splitter.Draw(drawHighlight(false))
		}
		if dx, _, pressed := splitter.Dragged(); pressed && dx != 0 {
			a.panels.rightDock.width = max(minPanelWidth, min(dock.right.width-dx, maxW))
		}
		if splitter.DoubleClicked() {
			a.panels.rightDock.width = min(defaultDockWidth, maxW)
		}
		splitter.OnShortcut(0, ui.KeyLeft, func() {
			a.panels.rightDock.width = min(maxW, dock.right.width+16)
		})
		splitter.OnShortcut(0, ui.KeyRight, func() {
			a.panels.rightDock.width = max(minPanelWidth, dock.right.width-16)
		})
	}

	// Vertical split dividers for stacked top/bottom sidebars.
	usableSplitH := max(0, height-3*m)
	renderVerticalDivider := func(key, label string, x, w, topH float32, side *dockSideState) {
		if usableSplitH <= 0 {
			return
		}
		dividerTop := topH - 4
		if dock.floatingCard {
			dividerTop = m + topH
		}
		divider := ui.Box(c.Key(key)).Absolute().
			Left(x).Top(dividerTop).Width(w).Height(8).
			ZIndex(2).Role(ui.RoleSplitter).Label(label).
			Value(strconv.Itoa(int(math.Round(float64(side.resolvedRatio() * 100))))).
			Cursor(ui.CursorResizeNS).Focusable().Disabled(disabled)
		if divider.Hovered() || divider.Focused() || divider.Pressed() {
			divider.Draw(drawHighlight(true))
		}
		if _, dy, pressed := divider.Dragged(); pressed && dy != 0 {
			minR := min(0.45, minDockSplitHeight/usableSplitH)
			next := (topH + dy) / usableSplitH
			side.ratio = max(minR, min(next, 1-minR))
		}
		if divider.DoubleClicked() {
			side.ratio = defaultDockRatio
		}
		divider.OnShortcut(0, ui.KeyUp, func() {
			minR := min(0.45, minDockSplitHeight/usableSplitH)
			side.ratio = max(minR, side.resolvedRatio()-0.05)
		})
		divider.OnShortcut(0, ui.KeyDown, func() {
			minR := min(0.45, minDockSplitHeight/usableSplitH)
			side.ratio = min(1-minR, side.resolvedRatio()+0.05)
		})
	}
	if dock.left.split() {
		renderVerticalDivider("dock left split divider", "左サイドバーの上下分割", m, dock.left.width, dock.left.topH, &a.panels.leftDock)
	}
	if dock.right.split() {
		renderVerticalDivider("dock right split divider", "右サイドバーの上下分割", max(m, width-m-dock.right.width), dock.right.width, dock.right.topH, &a.panels.rightDock)
	}
}

func (a *application) populateSnapMenu(m *ui.Menu, panel *panelWindow) {
	zones := []struct {
		zone  panelSnapZone
		label string
	}{
		{snapLeft, "左に固定"},
		{snapLeftTop, "左上に配置"},
		{snapLeftBottom, "左下に配置"},
		{snapRight, "右に固定"},
		{snapRightTop, "右上に配置"},
		{snapRightBottom, "右下に配置"},
	}
	for i, item := range zones {
		if i == 3 {
			m.Separator()
		}
		if m.Item(item.label).Radio(panel.snap == item.zone).Chosen() {
			a.snapPanel(panel, item.zone)
		}
	}
	if panel.snap.isSnapped() {
		m.Separator()
		if m.Item("フローティングに戻す").Chosen() {
			a.snapPanel(panel, snapNone)
		}
	}
}

func (a *application) panelSnapPopover(c *ui.Context, panel *panelWindow, anchor ui.Element, disabled bool) {
	ui.PopoverBase(c.Key("snap popover"), anchor, &panel.snapMenuOpen, func(popup ui.Element) {
		t, colors := c.Theme(), panelTheme(c)
		popup.AttachTo(anchor, ui.AnchorBottomEnd, ui.AnchorTopEnd).Margin(4, 0, 0).
			Width(214).Padding(8).Background(t.Background).Border(1, colors.border).Radius(8)
		if !t.Dark {
			popup.Shadow(0, 10, 24, 0, ui.Hex("#000000").Alpha(.2))
		}
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "パネルの配置").FontSize(11).FontWeight(600).TextColor(t.TextMuted).SingleLine().Role(ui.RoleNone)
			// 2x3 visual snap layout grid: Left (full, top, bottom) and Right (full, top, bottom).
			renderSide := func(heading string, full, top, bottom panelSnapZone, fullLabel, topLabel, bottomLabel string) {
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Text(c, heading).FontSize(10.5).TextColor(t.TextMuted).SingleLine().Role(ui.RoleNone)
					ui.Row(c).Gap(4).Children(func() {
						// Full-height sidebar tile
						a.snapZoneTile(c, panel, full, fullLabel, 44, 52, disabled)
						// Top / Bottom split stack
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							a.snapZoneTile(c, panel, top, topLabel, 44, 24, disabled)
							a.snapZoneTile(c, panel, bottom, bottomLabel, 44, 24, disabled)
						})
					})
				})
			}
			ui.Row(c).Gap(8).Children(func() {
				renderSide("左サイドバー", snapLeft, snapLeftTop, snapLeftBottom, "左に固定", "左上に配置", "左下に配置")
				renderSide("右サイドバー", snapRight, snapRightTop, snapRightBottom, "右に固定", "右上に配置", "右下に配置")
			})
			if panel.snap.isSnapped() {
				btn := panelButton(c.Key("unsnap"), "フローティングに戻す", 198, 26, disabled).
					Radius(5).Border(1, t.Border).Background(colors.sidebar).AlignItems(ui.Center).Justify(ui.Center)
				if btn.Hovered() || btn.Focused() {
					btn.BorderColor(t.Accent).Background(colors.strong)
				}
				btn.Children(func() {
					ui.Text(c, "フローティングに戻す").FontSize(11.5).TextColor(t.Text).SingleLine().Role(ui.RoleNone)
				}).OnClick(func() {
					a.snapPanel(panel, snapNone)
				})
			}
		})
	})
}

func (a *application) snapZoneTile(c *ui.Context, panel *panelWindow, zone panelSnapZone, label string, w, h float32, disabled bool) {
	t, colors := c.Theme(), panelTheme(c)
	active := panel.snap == zone
	btn := panelButton(c.Key(zone), label, w, h, disabled).
		Radius(4).Border(1, t.Border).Background(colors.sidebar).AlignItems(ui.Center).Justify(ui.Center)
	if active {
		btn.BorderColor(t.Accent).Background(t.Accent.Alpha(0.18))
	} else if btn.Hovered() || btn.Focused() {
		btn.BorderColor(t.Accent).Background(colors.strong)
	}
	short := "全体"
	switch {
	case zone.isTop():
		short = "上"
	case zone.isBottom():
		short = "下"
	}
	btn.Children(func() {
		ink := colors.secondary
		if active {
			ink = t.Text
		}
		ui.Text(c, short).FontSize(10.5).FontWeight(600).TextColor(ink).SingleLine().Role(ui.RoleNone)
	}).OnClick(func() {
		a.snapPanel(panel, zone)
	})
}
