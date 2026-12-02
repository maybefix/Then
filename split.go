package main

import (
	"math"
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// The left/right split of the manuscript follows Then 6b8766b's
// documentSplit (App.tsx): one tab strip, the active tab in one pane and
// another tab of the same work beside it. Focusing the other pane makes its
// tab the active one; the split lives only while the app runs and is never
// written to the state file.
type documentSplit struct {
	scope       string
	other       *manuscriptTab
	activeRight bool
}

const (
	paneHeaderHeight = 28
	minPaneWidth     = 25.0
	maxPaneWidth     = 75.0
)

// writingMode is Tauri's appMode === "write" (neither Canvas, Corkboard, nor Plugin screen).
func (a *application) writingMode() bool {
	return !a.home.canvas && !a.corkboard.open && !a.plugins.screenOpen
}

func (a *application) splitScope() string {
	if a.project != nil {
		return projectSearchPath(a.project.Path)
	}
	return ""
}

// besideTab is the tab in the other pane, or nil when there is no split.
func (a *application) besideTab() *manuscriptTab {
	s := a.split
	if s == nil || a.active == nil || s.other == a.active || s.scope != a.splitScope() || a.home.canvas || a.corkboard.open || a.plugins.screenOpen {
		return nil
	}
	if !slices.Contains(a.visibleTabs(), s.other) {
		return nil
	}
	return s.other
}

// dropStaleSplit is Tauri's effect that clears the split once the other tab
// is gone (closed, another work, no active tab).
func (a *application) dropStaleSplit() {
	if a.split != nil && a.besideTab() == nil {
		a.split = nil
	}
}

// followTabSwitch is the split part of syncDocumentTabToEditor: choosing the
// tab of the other pane swaps the panes' roles instead of replacing it.
func (a *application) followTabSwitch(previous, next *manuscriptTab) {
	if s := a.split; s != nil && previous != nil && previous != next && s.other == next {
		s.other, s.activeRight = previous, !s.activeRight
	}
}

func (a *application) blankUntitled(tab *manuscriptTab) bool {
	return tab.file.Path == "" && tab.untitledName == "" && tab.editor.Text().Len() == 0
}

func (a *application) rememberBesidePosition() {
	if a.split != nil && a.split.other != nil {
		a.rememberTabPosition(a.split.other)
	}
}

func (a *application) showTabBeside(tab *manuscriptTab) {
	current := a.active
	if current == nil || a.blankUntitled(current) {
		a.selectTab(tab)
		return
	}
	if current == tab {
		return
	}
	if a.split == nil || a.split.other != tab {
		a.rememberBesidePosition()
	}
	a.home.canvas = false
	a.corkboard.open = false
	right := false
	if a.split != nil && a.split.scope == a.splitScope() {
		right = a.split.activeRight
	}
	a.split = &documentSplit{scope: a.splitScope(), other: tab, activeRight: right}
	current.editor.Focus()
}

func (a *application) swapDocumentPanes() {
	if a.besideTab() == nil {
		return
	}
	a.split.activeRight = !a.split.activeRight
	// Each document keeps its width when the panes trade sides.
	a.leftPaneWidth = 100 - a.paneWidth()
	a.active.editor.Focus()
}

// openTabBeside is the tab menu's 「隣のペインで開く」 and 「左右に分割」.
func (a *application) openTabBeside(tab *manuscriptTab) {
	if tab == a.besideTab() {
		a.selectTab(tab)
		return
	}
	if tab != a.active {
		a.showTabBeside(tab)
		return
	}
	if a.besideTab() != nil {
		a.swapDocumentPanes()
		return
	}
	for _, other := range a.visibleTabs() {
		if other != tab && !a.blankUntitled(other) {
			a.showTabBeside(other)
			return
		}
	}
	scratch := a.newTab("", document.File{})
	a.insertTabAfter(scratch, tab)
	a.showTabBeside(scratch)
}

// openFileBeside is the tree's 「隣のペインで開く」.
func (a *application) openFileBeside(path string) {
	for _, tab := range a.tabs {
		if tab.file.Path != "" && tab.file.MatchesPath(path) {
			a.openTabBeside(tab)
			return
		}
	}
	if a.busy {
		return
	}
	a.busy = true
	go func() {
		text, file, err := document.Read(path)
		a.postFileResult(func() {
			defer a.finishFileAction()
			if err != nil {
				a.status = "開けませんでした • " + err.Error()
				a.showToast("ファイルを開けませんでした")
				return
			}
			for _, tab := range a.tabs {
				if tab.file.Path != "" && tab.file.MatchesPath(file.Path) {
					a.openTabBeside(tab)
					return
				}
			}
			tab := a.newTab(text, file)
			a.insertTabAfter(tab, a.active)
			a.openTabBeside(tab)
		})
	}()
}

func (a *application) closeDocumentSplit() {
	a.rememberBesidePosition()
	a.split = nil
	if a.active != nil {
		a.active.editor.Focus()
	}
}

// canSplit is the tab menu's condition for 「左右に分割」 on the active tab.
func (a *application) canSplit(tab *manuscriptTab) bool {
	if tab == a.active {
		return a.besideTab() == nil && !a.blankUntitled(tab)
	}
	return true
}

func (a *application) paneWidth() float64 {
	if a.leftPaneWidth == 0 {
		return 50
	}
	return a.leftPaneWidth
}

func (a *application) setPaneWidth(percent float64) {
	a.leftPaneWidth = math.Max(minPaneWidth, math.Min(maxPaneWidth, percent))
}

// documentPanes draws the active editor, or both panes of a split.
func (a *application) documentPanes(c *ui.Context, tab *manuscriptTab, width float32) {
	a.activePaneInset, a.activePaneWidth = 0, width
	beside := a.besideTab()
	if beside == nil || a.focusMode {
		tab.editor.SetPassive(false)
		tab.apply(a.settings, a.uiScale())
		a.writingEditor(c, tab)
		return
	}
	left, right := tab, beside
	if a.split.activeRight {
		left, right = beside, tab
	}
	leftWidth := float32(math.Round(float64(width) * a.paneWidth() / 100))
	if tab == left {
		a.activePaneInset, a.activePaneWidth = width-leftWidth, leftWidth
	} else {
		a.activePaneWidth = width - leftWidth
	}
	t := c.Theme()
	ui.Row(c.Key("document panes")).Fill().Children(func() {
		for i, pane := range []*manuscriptTab{left, right} {
			column := ui.Column(c.Key(pane)).FillHeight().MinWidth(0).Clip()
			if i == 0 {
				column.Width(leftWidth).Shrink(0)
			} else {
				column.Grow(1).BorderColor(t.Border).BorderWidth(0, 0, 0, 1)
			}
			column.Children(func() { a.documentPane(c, pane, pane == tab) })
		}
	})
	divider := ui.Box(c.Key("pane divider")).Absolute().Left(leftWidth - 4).Top(0).Width(8).FillHeight().
		ZIndex(2).Role(ui.RoleSplitter).Label("ペインの幅").Value(strconv.Itoa(int(math.Round(a.paneWidth())))).
		Cursor(ui.CursorResizeEW).Focusable().Disabled(a.busy)
	if divider.Hovered() || divider.Focused() || divider.Pressed() {
		divider.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + 3, Y: r.Y, W: 2, H: r.H}, t.Accent, 0)
		})
	}
	if dx, _, pressed := divider.Dragged(); pressed && dx != 0 && width > 0 {
		a.setPaneWidth(a.paneWidth() + float64(dx/width*100))
	}
	if divider.DoubleClicked() {
		a.leftPaneWidth = 50
	}
	divider.OnShortcut(0, ui.KeyLeft, func() { a.setPaneWidth(a.paneWidth() - 5) })
	divider.OnShortcut(0, ui.KeyRight, func() { a.setPaneWidth(a.paneWidth() + 5) })
	// Focusing the other pane makes its tab the active one (Tauri's
	// onFocusCapture on the pane).
	if beside.editor.GainedFocus() && !a.busy {
		a.selectTab(beside)
	}
}

func (a *application) documentPane(c *ui.Context, pane *manuscriptTab, active bool) {
	t := c.Theme()
	header := ui.Row(c).Height(paneHeaderHeight).Shrink(0).Padding(0, 6).AlignItems(ui.Center).
		Background(portalColors(c).band).BorderColor(t.Border).BorderWidth(0, 0, 1, 0)
	ink := t.TextMuted
	if active {
		ink = t.Text
		header.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, t.Accent, 0)
		})
	}
	header.Children(func() {
		name := pane.name()
		path := pane.file.Path
		if path == "" {
			path = name
		}
		title := ui.ButtonBase(c).Role(ui.RoleButton).Label(name).Tooltip(path).Grow(1).Shrink(1).MinWidth(0).
			Height(22).Padding(0, 8).Radius(4).AlignItems(ui.Center).FocusRingOffset(-2).Disabled(a.busy)
		if title.Hovered() {
			title.Background(t.SurfaceHover)
		}
		title.Children(func() {
			ui.Text(c, name).FontSize(11.5).TextColor(ink).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		})
		if title.Clicked() {
			if pane == a.active {
				pane.editor.Focus()
			} else {
				a.selectTab(pane)
			}
		}
		if active {
			swap := panelButton(c, "左右のペインを入れ替える", 26, 22, a.busy).Radius(4)
			if swap.Hovered() {
				swap.Background(t.SurfaceHover)
			}
			swap.Children(func() { panelIcon(c, "swap", 14, ink) })
			if swap.Clicked() {
				a.swapDocumentPanes()
			}
			closeSplit := panelButton(c, "分割表示を解除", 26, 22, a.busy).Radius(4)
			if closeSplit.Hovered() {
				closeSplit.Background(t.SurfaceHover)
			}
			closeSplit.Children(func() { ui.Text(c, "×").FontSize(13).TextColor(ink) })
			if closeSplit.Clicked() {
				a.closeDocumentSplit()
			}
		}
	})
	pane.editor.SetPassive(!active)
	pane.apply(a.settings, a.uiScale())
	a.writingEditor(c, pane)
}

// paneHeaderOffset keeps the find popover below the pane header of a split.
func paneHeaderOffset(a *application) float32 {
	if a.besideTab() != nil && !a.focusMode {
		return paneHeaderHeight
	}
	return 0
}
