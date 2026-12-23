package main

import (
	"math"
	"slices"
	"strconv"

	"github.com/egoist/mygo/style"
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
	scope           string
	other           *manuscriptTab
	sameFile        bool
	mirror          *editor.Editor
	mirrorSettings  writingSettings
	mirrorZoom      float64
	activeRight     bool
	draggingDivider bool
	dragStartX      float32
	dragStartPct    float64
	dividerFocused  bool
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
	tab.panelOnly = false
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
	a.bumpApp()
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
	a.bumpApp()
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
	a.wireEditor(tab)
	a.bumpApp()
}

func (a *application) swapDocumentPanes() {
	if !a.splitActive() {
		return
	}
	a.split.activeRight = !a.split.activeRight
	// Each document keeps its width when the panes trade sides.
	a.leftPaneWidth = 100 - a.paneWidth()
	a.active.editor.Focus()
	a.bumpApp()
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
	a.bumpApp()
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
	next := math.Max(minPaneWidth, math.Min(maxPaneWidth, percent))
	if a.leftPaneWidth != next {
		a.leftPaneWidth = next
		a.bumpSplit()
	}
}

func (a *application) splitPaneMetrics(width float32) (leftWidth, activeInset, activeWidth float32) {
	leftWidth = float32(math.Round(float64(width) * a.paneWidth() / 100))
	if a.split != nil && a.split.activeRight {
		return leftWidth, 0, width - leftWidth
	}
	return leftWidth, width - leftWidth, leftWidth
}

type splitPaneView struct {
	tab      *manuscriptTab
	ed       *editor.Editor
	active   bool
	sameFile bool
}

type splitPaneKey struct{ ed *editor.Editor }

// documentPanes draws the active editor, or both panes of a split.
func (a *application) documentPanes(tab *manuscriptTab, inset float32, fullWindow bool) {
	c := ui.Current()
	liveStageWidth := func() float32 {
		if fullWindow {
			return max(0, c.Size().Get().Width-inset)
		}
		_ = a.ui.dock.Get()
		_ = a.ui.tabs.Get()
		_, _, _, cw := a.currentStageSize()
		return max(0, cw-inset)
	}
	peekStageWidth := func() float32 {
		if fullWindow {
			return max(0, c.Size().Peek().Width-inset)
		}
		_, _, _, cw := a.peekStageSize()
		return max(0, cw-inset)
	}
	width := peekStageWidth()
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
		a.writingEditor(tab)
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
	_, a.activePaneInset, a.activePaneWidth = a.splitPaneMetrics(width)
	liveLeftWidth := func() float32 {
		_ = a.ui.split.Get()
		w := liveStageWidth()
		lw, ai, aw := a.splitPaneMetrics(w)
		a.activePaneInset, a.activePaneWidth = ai, aw
		return lw
	}

	ui.Row().Key("document panes").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		for i, pane := range []splitPaneView{left, right} {
			attrs := []style.Attr{style.Height(style.Fill), style.MinWidth(0), style.Overflow(style.Clip)}
			if i == 0 {
				attrs = append(attrs, style.Width(func() style.Length { return style.Px(liveLeftWidth()) }), style.NoShrink(true))
			} else {
				attrs = append(attrs, style.Grow(1), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 0, 1))
			}
			ui.Column().Key(splitPaneKey{pane.ed}).Style(attrs...).Children(func() { a.documentPane(pane) })
		}
	})
	var dividerEl ui.Element
	divider := ui.Box().Key("pane divider").
		Role(ui.RoleSplitter).Label("ペインの幅").
		Value(func() string {
			_ = a.ui.split.Get()
			return strconv.Itoa(int(math.Round(a.paneWidth())))
		}).
		Focusable().Disabled(a.busy).
		Style(
			style.Position(style.Absolute),
			style.Left(func() style.Length { return style.Px(liveLeftWidth() - 4) }),
			style.Top(0),
			style.Width(8), style.Height(style.Fill), style.ZIndex(2), style.Cursor(style.CursorResizeEW),
		).
		Ref(&dividerEl).
		OnFocus(func(f bool) {
			if a.split != nil {
				a.split.dividerFocused = f
			}
			if dividerEl.Valid() {
				dividerEl.Repaint()
			}
		}).
		OnPointer(func(ev ui.PointerEvent) {
			if a.split == nil {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				if ev.Clicks == 2 {
					a.setPaneWidth(50)
					return
				}
				a.split.draggingDivider = true
				a.split.dragStartX = ev.Window.X
				a.split.dragStartPct = a.paneWidth()
			case ui.PointerMove:
				if a.split.draggingDivider {
					if curW := peekStageWidth(); curW > 0 {
						dx := ev.Window.X - a.split.dragStartX
						a.setPaneWidth(a.split.dragStartPct + float64(dx/curW*100))
					}
				}
			case ui.PointerRelease, ui.PointerCancel:
				a.split.draggingDivider = false
			}
		}).
		Draw(func(p *ui.Painter, r ui.Rect) {
			focused := a.split != nil && a.split.dividerFocused
			if p.Hovered() || p.Pressed() || focused {
				p.Fill(ui.Rect{X: r.X + 3, Y: r.Y, W: 2, H: r.H}, style.Palette.Accent, 0)
			}
		})
	divider.OnShortcut(0, ui.KeyLeft, func() { a.setPaneWidth(a.paneWidth() - 5) })
	divider.OnShortcut(0, ui.KeyRight, func() { a.setPaneWidth(a.paneWidth() + 5) })
	// Focusing the other pane makes it the active one (Tauri's onFocusCapture on the pane).
	if a.sameFileSplit() && a.split.mirror != nil {
		a.split.mirror.OnFocusChange = func(focused bool) {
			if focused && !a.busy && a.sameFileSplit() {
				a.swapSameFileFocus()
				a.bumpApp()
			}
		}
	} else if beside != nil && beside.editor != nil {
		bTab := beside
		bTab.editor.OnFocusChange = func(focused bool) {
			if focused && !a.busy && a.besideTab() == bTab {
				a.selectTab(bTab)
				a.bumpApp()
			}
		}
	}
}

func (a *application) documentPane(pane splitPaneView) {
	header := ui.Row().Style(
		style.Height(paneHeaderHeight), style.NoShrink(true), style.Padding(0, 6), style.Align(style.Center),
		style.Background(portalColors().band), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0),
	)
	ink := style.Palette.TextMuted
	if pane.active {
		ink = style.Palette.Text
		header.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, style.Palette.Accent, 0)
		})
	}
	header.Children(func() {
		name := pane.tab.name()
		path := pane.tab.file.Path
		if path == "" {
			path = name
		}
		ui.ButtonBase().Role(ui.RoleButton).Label(name).Tooltip(path).
			FocusRingOffset(-2).Disabled(a.busy).
			Style(
				style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(22),
				style.Padding(0, 8), style.Gap(6), style.Align(style.Center),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			).
			Children(func() {
				ui.Text(name).Style(style.FontSize(11.5), style.TextColor(ink), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				if pane.sameFile {
					ui.Text("同一ファイル").Style(style.FontSize(10), style.Padding(1, 5), style.Radius(4), style.Background(style.Palette.SurfaceHover), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
				}
			}).
			OnClick(func() {
				if pane.active {
					pane.ed.Focus()
				} else if pane.sameFile {
					a.swapSameFileFocus()
					a.active.editor.Focus()
					a.bumpApp()
				} else {
					a.selectTab(pane.tab)
					a.bumpApp()
				}
			})
		if pane.active {
			panelButton("左右のペインを入れ替える", 26, 22, a.busy).
				Style(buttonRadius(4), style.Hover(style.Background(style.Palette.SurfaceHover))).
				Children(func() { panelIcon("swap", 14, ink) }).
				OnClick(func() {
					a.swapDocumentPanes()
					a.bumpApp()
				})
			panelButton("分割表示を解除", 26, 22, a.busy).
				Style(buttonRadius(4), style.Hover(style.Background(style.Palette.SurfaceHover))).
				Children(func() { ui.Text("×").Style(style.FontSize(13), style.TextColor(ink)) }).
				OnClick(func() {
					a.closeDocumentSplit()
					a.bumpApp()
				})
		}
	})
	pane.ed.SetPassive(!pane.active)
	if pane.sameFile && !pane.active {
		a.applyMirrorSettings(pane.tab)
	} else {
		a.applyTabSettings(pane.tab)
	}
	a.writingEditorInstance(pane.tab, pane.ed)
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
