package main

import (
	"math"
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

// The left/right split of the manuscript follows Then 6b8766b's
// documentSplit (App.tsx): one tab strip, the active tab in one pane and
// another tab of the same work beside it, or a temporary mirror editor of the
// same file (sameFile: true) so distant sections can be viewed and edited side
// by side. Focusing the other pane makes it the active one; the split lives
// only while the app runs and is never written to the state file.
type documentSplit struct {
	scope          string
	other          *manuscriptTab
	sameFile       bool
	mirror         *editor.Editor
	mirrorSettings writingSettings
	mirrorZoom     float64
	activeRight    bool
}

const (
	paneHeaderHeight = 28
	minPaneWidth     = 25.0
	maxPaneWidth     = 75.0
)

// writingMode is Tauri's appMode === "write" (neither Canvas, Corkboard, Continuous, nor Plugin screen).
func (a *application) writingMode() bool {
	return !a.home.canvas && !a.corkboard.open && !a.continuous.open && !a.plugins.screenOpen
}

func (a *application) splitScope() string {
	if a.project != nil {
		return projectSearchPath(a.project.Path)
	}
	return ""
}

// besideTab is the tab in the other pane, or nil when there is no two-tab split.
func (a *application) besideTab() *manuscriptTab {
	s := a.split
	if s == nil || s.sameFile || a.active == nil || s.other == a.active || s.scope != a.splitScope() || !a.writingMode() {
		return nil
	}
	if !slices.Contains(a.visibleTabs(), s.other) {
		return nil
	}
	return s.other
}

// sameFileSplit reports whether the active tab is temporarily split into two
// panes editing the same underlying document.
func (a *application) sameFileSplit() bool {
	s := a.split
	return s != nil && s.sameFile && s.mirror != nil && a.active != nil && s.other == a.active &&
		s.scope == a.splitScope() && a.writingMode()
}

func (a *application) splitActive() bool {
	return a.besideTab() != nil || a.sameFileSplit()
}

func (a *application) detachSplitMirror() {
	if a.split != nil && a.split.sameFile && a.split.mirror != nil {
		a.split.mirror.DetachMirror()
		a.split.mirror = nil
	}
}

// dropStaleSplit is Tauri's effect that clears the split once the other tab
// is gone (closed, another work, no active tab) or when leaving a same-file split.
func (a *application) dropStaleSplit() {
	if a.split != nil && !a.splitActive() {
		a.detachSplitMirror()
		a.split = nil
	}
}

// followTabSwitch is the split part of syncDocumentTabToEditor: choosing the
// tab of the other pane swaps the panes' roles instead of replacing it.
func (a *application) followTabSwitch(previous, next *manuscriptTab) {
	if s := a.split; s != nil && !s.sameFile && previous != nil && previous != next && s.other == next {
		s.other, s.activeRight = previous, !s.activeRight
	}
}

func (a *application) blankUntitled(tab *manuscriptTab) bool {
	return tab.file.Path == "" && tab.untitledName == "" && tab.editor.Text().Len() == 0
}

func (a *application) rememberBesidePosition() {
	if a.split != nil && !a.split.sameFile && a.split.other != nil {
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
	a.detachSplitMirror()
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

func (a *application) applyMirrorSettings(tab *manuscriptTab) {
	if a.sameFileSplit() {
		applyEditorSettings(a.split.mirror, &a.split.mirrorSettings, &a.split.mirrorZoom, a.effectiveTabSettings(tab), a.uiScale())
	}
}

// openSameFileSplit opens a temporary side-by-side split view of the same
// manuscript so distant sections can be read and edited simultaneously.
func (a *application) openSameFileSplit(tab *manuscriptTab) {
	if tab == nil {
		return
	}
	if tab != a.active {
		a.selectTab(tab)
	}
	if a.active == nil {
		return
	}
	if a.sameFileSplit() {
		a.swapDocumentPanes()
		return
	}
	a.detachSplitMirror()
	a.rememberBesidePosition()
	a.home.canvas = false
	a.corkboard.open = false
	a.plugins.screenOpen = false
	a.checkpoints.studio = nil
	a.exportStudio = nil
	mirror := tab.editor.NewMirror()
	a.split = &documentSplit{
		scope:       a.splitScope(),
		other:       tab,
		sameFile:    true,
		mirror:      mirror,
		activeRight: false,
	}
	a.applyMirrorSettings(tab)
	tab.editor.Focus()
}

// swapSameFileFocus promotes the passive mirror pane of a same-file split to
// tab.editor so search, outline, shortcuts, IME, and autosave act on whichever
// pane is focused.
func (a *application) swapSameFileFocus() {
	if !a.sameFileSplit() {
		return
	}
	tab := a.active
	a.split.mirror.ActivateShared()
	tab.editor, a.split.mirror = a.split.mirror, tab.editor
	tab.settings, a.split.mirrorSettings = a.split.mirrorSettings, tab.settings
	tab.zoom, a.split.mirrorZoom = a.split.mirrorZoom, tab.zoom
	a.split.activeRight = !a.split.activeRight
	tab.editor.SetPassive(false)
	a.split.mirror.SetPassive(true)
}

func (a *application) swapDocumentPanes() {
	if !a.splitActive() {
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
	if a.splitActive() {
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
	a.detachSplitMirror()
	a.rememberBesidePosition()
	a.split = nil
	if a.active != nil {
		a.active.editor.Focus()
	}
}

// canSplit is the tab menu's condition for 「左右に分割」 on the active tab.
func (a *application) canSplit(tab *manuscriptTab) bool {
	if tab == a.active {
		return !a.splitActive() && !a.blankUntitled(tab)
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

type splitPaneView struct {
	tab      *manuscriptTab
	ed       *editor.Editor
	active   bool
	sameFile bool
}

type splitPaneKey struct{ ed *editor.Editor }

// documentPanes draws the active editor, or both panes of a split.
func (a *application) documentPanes(c *ui.Context, tab *manuscriptTab, width float32) {
	a.activePaneInset, a.activePaneWidth = 0, width
	if a.active != nil {
		tab = a.active
	}
	beside := a.besideTab()
	if beside == tab {
		beside = nil
	}
	sameFile := a.sameFileSplit()
	if (beside == nil && !sameFile) || a.focusMode {
		tab.editor.SetPassive(false)
		a.applyTabSettings(tab)
		a.writingEditor(c, tab)
		return
	}
	activePane := splitPaneView{tab: tab, ed: tab.editor, active: true, sameFile: sameFile}
	var passivePane splitPaneView
	if sameFile {
		passivePane = splitPaneView{tab: tab, ed: a.split.mirror, active: false, sameFile: true}
	} else {
		passivePane = splitPaneView{tab: beside, ed: beside.editor, active: false, sameFile: false}
	}
	left, right := activePane, passivePane
	if a.split.activeRight {
		left, right = passivePane, activePane
	}
	leftWidth := float32(math.Round(float64(width) * a.paneWidth() / 100))
	if activePane.ed == left.ed {
		a.activePaneInset, a.activePaneWidth = width-leftWidth, leftWidth
	} else {
		a.activePaneWidth = width - leftWidth
	}
	t := c.Theme()
	ui.Row(c.Key("document panes")).Fill().Children(func() {
		for i, pane := range []splitPaneView{left, right} {
			column := ui.Column(c.Key(splitPaneKey{pane.ed})).FillHeight().MinWidth(0).Clip()
			if i == 0 {
				column.Width(leftWidth).Shrink(0)
			} else {
				column.Grow(1).BorderColor(t.Border).BorderWidth(0, 0, 0, 1)
			}
			column.Children(func() { a.documentPane(c, pane) })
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
	// Focusing the other pane makes it the active one (Tauri's onFocusCapture on the pane).
	if a.sameFileSplit() {
		if a.split.mirror.GainedFocus() && !a.busy {
			a.swapSameFileFocus()
		}
	} else if beside != nil && a.besideTab() == beside && beside.editor.GainedFocus() && !a.busy {
		a.selectTab(beside)
	}
}

func (a *application) documentPane(c *ui.Context, pane splitPaneView) {
	t := c.Theme()
	header := ui.Row(c).Height(paneHeaderHeight).Shrink(0).Padding(0, 6).AlignItems(ui.Center).
		Background(portalColors(c).band).BorderColor(t.Border).BorderWidth(0, 0, 1, 0)
	ink := t.TextMuted
	if pane.active {
		ink = t.Text
		header.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, t.Accent, 0)
		})
	}
	header.Children(func() {
		name := pane.tab.name()
		path := pane.tab.file.Path
		if path == "" {
			path = name
		}
		title := ui.ButtonBase(c).Role(ui.RoleButton).Label(name).Tooltip(path).Grow(1).Shrink(1).MinWidth(0).
			Height(22).Padding(0, 8).Gap(6).AlignItems(ui.Center).FocusRingOffset(-2).Disabled(a.busy)
		if title.Hovered() {
			title.Background(t.SurfaceHover)
		}
		title.Children(func() {
			ui.Text(c, name).FontSize(11.5).TextColor(ink).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			if pane.sameFile {
				ui.Text(c, "同一ファイル").FontSize(10).Padding(1, 5).Radius(4).Background(t.SurfaceHover).TextColor(t.TextMuted).Shrink(0)
			}
		})
		if title.Clicked() {
			if pane.active {
				pane.ed.Focus()
			} else if pane.sameFile {
				a.swapSameFileFocus()
				a.active.editor.Focus()
			} else {
				a.selectTab(pane.tab)
			}
		}
		if pane.active {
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
	pane.ed.SetPassive(!pane.active)
	if pane.sameFile && !pane.active {
		a.applyMirrorSettings(pane.tab)
	} else {
		a.applyTabSettings(pane.tab)
	}
	a.writingEditorInstance(c, pane.tab, pane.ed)
}

// paneHeaderOffset keeps the find popover below the pane header of a split or continuous mode.
func paneHeaderOffset(a *application) float32 {
	if a.continuous.open && !a.focusMode {
		return 32
	}
	if a.splitActive() && !a.focusMode {
		return paneHeaderHeight
	}
	return 0
}
