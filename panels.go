package main

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

type panelStatus uint8

const (
	panelClosed panelStatus = iota
	panelOpen
	panelMinimized
)

const outlinePanelTitle, searchPanelTitle = "ファイル・見出し", "検索"
const scenePanelTitle, propertiesPanelTitle = "この場面", "プロパティ"
const connectionsPanelTitle = "つながり"

type panelWindow struct {
	status       panelStatus
	frame, draft ui.Rect
	dragging     bool
	focusWithin  bool
	restore      bool
	// shown is the frame drawn in the last frame, fitted to the layer.
	shown ui.Rect

	// Snap / dock state for 6-zone pseudo-sidebar layout.
	snap         panelSnapZone
	snapMenuOpen bool
	dragFromSnap bool
	dragOrigSnap panelSnapZone
	dragTornOff  bool
	dragAccumX   float32
	dragAccumY   float32
}

type writingPanels struct {
	outline, search                panelWindow
	scene, connections, properties panelWindow
	ideas, proofread               panelWindow
	// order is Tauri's layout order: the last open panel is in front.
	order        []*panelWindow
	launcher     bool
	showHeadings bool

	leftDock, rightDock dockSideState
	snapPreview         panelSnapZone
	draggingPanel       *panelWindow
	pointerX, pointerY  float32
	hasPointer          bool
}

// raise puts panel in front of the others.
func (p *writingPanels) raise(panel *panelWindow) {
	p.order = append(slices.DeleteFunc(p.order, func(q *panelWindow) bool { return q == panel }), panel)
}

// front is the open panel drawn last, or nil.
func (p *writingPanels) front() *panelWindow {
	for i := len(p.order) - 1; i >= 0; i-- {
		if p.order[i].status == panelOpen {
			return p.order[i]
		}
	}
	return nil
}

// zIndex stacks floating panels in their order, above docked panels (1) and
// dock splitters (2), and under the snap preview (17) and find popover (20).
func (p *writingPanels) zIndex(panel *panelWindow) int {
	return 3 + max(0, slices.Index(p.order, panel))
}

func (a *application) navigationDisabled() bool {
	return a.busy || a.linkChoice.open || a.settingsOpen || a.helpOpen || a.templateDialog.open || a.replacement.detailsOpen || a.home.work.open || a.home.createOpen ||
		a.ideas.quick || a.ideas.noteOpen || a.plugins.managerOpen
}

func (a *application) activeComposing() bool {
	tab := a.currentEditingTab()
	return tab != nil && tab.editor.Composing()
}

func (a *application) openPanel(panel *panelWindow) {
	if a.navigationDisabled() {
		return
	}
	// The plugin runtime presents one registered view at a time (floatingPanelState.ts).
	if a.isPluginPanel(panel) {
		for _, other := range a.plugins.panels {
			if other != panel && other.status == panelOpen {
				other.status = panelMinimized
			}
		}
	}
	a.reconcilePanelSnapOnOpen(panel)
	panel.status, panel.restore = panelOpen, false
	a.panels.raise(panel)
	if panel == &a.panels.search {
		a.search.focus = true
	} else if panel == &a.panels.outline {
		a.outline.focus = a.panels.showHeadings
	} else if panel == &a.panels.ideas {
		a.updateIdeas(true)
	}
}

func (a *application) hidePanel(panel *panelWindow, status panelStatus) {
	if panel.focusWithin {
		a.focusManuscript()
	}
	panel.status, panel.dragging, panel.focusWithin = status, false, false
	panel.restore, panel.snapMenuOpen = false, false
	panel.dragFromSnap, panel.dragTornOff = false, false
	if a.panels.draggingPanel == panel {
		a.panels.draggingPanel = nil
		a.panels.snapPreview = snapNone
	}
	if panel == &a.panels.search {
		a.search.focus = false
	} else if panel == &a.panels.outline {
		a.outline.focus = false
	} else if panel == &a.panels.properties {
		a.closePropertyMenus()
	} else if panel == &a.panels.scene {
		a.scenePane.picker = materialPicker{}
	}
	if status == panelClosed && panel == &a.treeReference.panel {
		a.treeReference = treeReference{}
	}
}

func (a *application) panelTaskbar(c *ui.Context) {
	p := &a.panels
	t, colors := c.Theme(), panelTheme(c)
	width, _ := c.Size()
	disabled := a.navigationDisabled()
	taskbar := ui.Row(c).Height(taskbarHeight).Shrink(0).Padding(0, 5).Gap(4).AlignItems(ui.Stretch).
		Background(colors.sidebar).BorderColor(t.Border).BorderWidth(1, 0, 0, 0)
	if a.palette.backdrop {
		taskbar.Background(ui.Transparent).BorderColor(a.palette.stroke)
	} else if a.palette.acrylicOn() {
		taskbar.Material(a.palette.barMaterial()).BorderColor(a.palette.rimColor())
	}
	taskbar.Children(func() {
		const launcherLabel = "パネル一覧"
		launcher := panelIconButton(c, "launcher", launcherLabel, 28, 23, 0, disabled, p.launcher).
			Expanded(p.launcher)
		launcher.OnClick(func() { p.launcher = !p.launcher })
		ui.PopoverBase(c, launcher, &p.launcher, func(popup ui.Element) {
			popupWidth := min(364, width-10)
			popup.AttachTo(launcher, ui.AnchorTopStart, ui.AnchorBottomStart).Margin(0, 0, 5).
				Width(popupWidth).Padding(8).Background(t.Background).Border(1, colors.border).Radius(8)
			if !t.Dark {
				popup.Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.22))
			}
			ui.Row(c).Gap(5).Wrap().Children(func() {
				for _, item := range a.panelItems() {
					tile := panelButton(c.Key(item.panel), item.title+"を開く", max(0, (popupWidth-28)/3), 57, disabled).
						Column().Gap(5).Radius(5).Border(1, t.Border).Background(colors.sidebar)
					if tile.Hovered() || tile.Focused() {
						tile.BorderColor(t.Accent).Background(colors.strong)
					}
					tile.Children(func() {
						if item.customIcon != nil {
							ui.Icon(c, item.customIcon).Size(18, 18).Shrink(0).TextColor(t.Text)
						} else if item.fallbackInitial != "" {
							ui.Text(c, item.fallbackInitial).FontSize(14).FontWeight(700).TextColor(t.Text).Role(ui.RoleNone)
						} else {
							panelIcon(c, item.icon, 18, t.Text)
						}
						ui.Text(c, item.title).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
					}).OnClick(func() {
						p.launcher = false
						a.openPanel(item.panel)
					})
				}
			})
			// Tauri's launcherCommands: ファイルを追加 and フォルダを追加.
			ui.Row(c).Gap(5).Margin(6, 0, 0).Children(func() {
				for _, command := range []struct {
					label, icon string
					run         func()
				}{
					{"ファイルを追加", "file-plus", a.newDocument},
					{"フォルダを追加", "folder", func() {
						if a.project == nil {
							a.openProject()
						} else {
							a.askCreateFolder(a.newFileFolder())
						}
					}},
				} {
					tile := panelButton(c.Key(command.label), command.label, max(0, (popupWidth-28)/3), 34, disabled).
						Gap(6).Radius(5).Padding(0, 8).Justify(ui.Start)
					if tile.Hovered() || tile.Focused() {
						tile.Background(colors.strong)
					}
					tile.Children(func() {
						panelIcon(c, command.icon, 14, t.Text)
						ui.Text(c, command.label).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
					}).OnClick(func() {
						p.launcher = false
						command.run()
					})
				}
			})
		})
		ui.Row(c).Gap(1).Children(func() {
			for _, item := range a.taskPanelItems() {
				panel := item.panel
				if panel.status == panelClosed {
					continue
				}
				shown := panel.status == panelOpen
				state, line, ink, lineHeight := "（最小化中）", t.TextMuted, colors.secondary, float32(1)
				if shown {
					state, line, ink, lineHeight = "（表示中）", t.Accent, t.Text, 2
				}
				task := panelButton(c.Key(panel), item.title+state, item.taskWidth, 23, disabled).
					Expanded(shown).Gap(5)
				if a.palette.fluent {
					// NavigationView (top): a subtle fill on hover and the accent
					// pill under the selected item.
					task.Radius(4)
					if task.Hovered() {
						task.Background(t.SurfaceHover)
					}
					if shown {
						accent := t.Accent
						task.Draw(func(p *ui.Painter, r ui.Rect) { fluentPill(p, r, accent, true) })
					}
				} else if shown || task.Hovered() {
					task.Background(colors.strong)
				}
				if !a.palette.fluent && (!shown || a.palette.topbarAccentGrad == nil) {
					task.Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - lineHeight, W: r.W, H: lineHeight}, line, 0)
					})
				}
				task.Children(func() {
					if item.customIcon != nil {
						ui.Icon(c, item.customIcon).Size(14, 14).Shrink(0).TextColor(ink)
					} else if item.fallbackInitial != "" {
						ui.Text(c, item.fallbackInitial).FontSize(11).FontWeight(700).TextColor(ink).Role(ui.RoleNone)
					} else {
						panelIcon(c, item.icon, 14, ink)
					}
					ui.Text(c, item.title).FontSize(11).TextColor(ink).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).Role(ui.RoleNone)
					if shown && a.palette.topbarAccentGrad != nil {
						ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(2).LinearGradient(*a.palette.topbarAccentGrad)
					}
				}).OnClick(func() {
					if shown {
						a.hidePanel(panel, panelMinimized)
					} else {
						a.openPanel(panel)
					}
				})
			}
		})
		ui.Box(c).Grow(1)
		items := a.taskPanelItems()
		var anyOpen, canRestore bool
		for _, item := range items {
			anyOpen = anyOpen || item.panel.status == panelOpen
			canRestore = canRestore || item.panel.restore
		}
		label, symbol := "パネルを一括最小化", "collapse"
		if canRestore {
			label, symbol = "パネルを一括復元", "restore"
		}
		panelIconButton(c, symbol, label, 24, 23, 0, disabled || !anyOpen && !canRestore, false).OnClick(func() {
			front := p.front()
			for _, item := range items {
				panel := item.panel
				if canRestore {
					if panel.restore {
						panel.status, panel.restore = panelOpen, false
						p.raise(panel)
					}
				} else if panel.status == panelOpen {
					a.hidePanel(panel, panelMinimized)
					panel.restore = true
				}
			}
			if front != nil && front.status == panelOpen {
				p.raise(front)
			}
		})
	})
}

type panelItem struct {
	panel           *panelWindow
	title, icon     string
	customIcon      *ui.SVG
	fallbackInitial string
	taskWidth       float32
}

// panelItems follows the order of the available Then panels.
func (a *application) panelItems() []panelItem {
	items := []panelItem{{panel: &a.panels.outline, title: outlinePanelTitle, icon: "files", taskWidth: 121}, {panel: &a.panels.search, title: searchPanelTitle, icon: "search", taskWidth: 55},
		{panel: &a.panels.scene, title: scenePanelTitle, icon: "scene", taskWidth: 77}, {panel: &a.panels.connections, title: connectionsPanelTitle, icon: "connections", taskWidth: 77},
		{panel: &a.panels.ideas, title: ideaPanelTitle, icon: "idea", taskWidth: 77}, {panel: &a.panels.proofread, title: proofreadPanelTitle, icon: "proof", taskWidth: 55},
		{panel: &a.panels.properties, title: propertiesPanelTitle, icon: "properties", taskWidth: 87}}
	for _, rv := range a.plugins.views {
		v := rv.view
		pw := a.pluginPanelWindow(pluginPanelID(v.PluginID, v.ID))
		svg := a.pluginIconForManifest(v.PluginID, v.Icon)
		initial := ""
		if svg == nil {
			runes := []rune(v.Title)
			if len(runes) > 0 {
				initial = string(runes[0])
			} else {
				initial = "P"
			}
		}
		items = append(items, panelItem{
			panel:           pw,
			title:           v.Title,
			customIcon:      svg,
			fallbackInitial: initial,
			taskWidth:       96,
		})
	}
	return items
}

func (a *application) taskPanelItems() []panelItem {
	items := a.panelItems()
	if a.treeReference.panel.status != panelClosed {
		return append(items, panelItem{panel: &a.treeReference.panel, title: "資料", icon: "file", taskWidth: 60})
	}
	return items
}

const minPanelWidth = 240

func fitPanel(frame ui.Rect, width, height float32) ui.Rect {
	frame.W = min(max(minPanelWidth, frame.W), width)
	frame.H = min(max(144, frame.H), height)
	if frame.X < 0 {
		frame.X = width - frame.W - 16
	}
	frame.X = max(0, min(frame.X, width-frame.W))
	frame.Y = max(0, min(frame.Y, height-frame.H))
	return frame
}

func (a *application) panelLayer(c *ui.Context, tab *manuscriptTab, dock dockLayout, width, height float32) {
	p := &a.panels
	disabled := a.navigationDisabled()
	// Keep the reference frames where they fit, and expose both title bars
	// when the window is too narrow to fit them side by side.
	outlineWidth := min(360, max(minPanelWidth, (width-48)*.46))
	searchWidth := min(420, max(minPanelWidth, width-48-outlineWidth))
	if p.outline.status == panelOpen {
		frame := ui.Rect{X: 16, Y: 16, W: outlineWidth, H: min(500, height-48)}
		closeLabel := "ファイル・見出しパネルを閉じる"
		if p.showHeadings {
			closeLabel = "見出し一覧を閉じる"
		}
		a.floatingPanel(c, &p.outline, dock, outlinePanelTitle, closeLabel, frame, width, height, disabled,
			func(close ui.Element, _ float32) {
				if p.showHeadings && tab != nil {
					a.outlineView(c, tab, close, disabled)
				} else {
					a.fileTreeView(c, tab, disabled)
				}
			})
	}
	search := &a.search
	if p.search.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 24, W: searchWidth, H: min(530, height-29)}
		a.floatingPanel(c, &p.search, dock, searchPanelTitle, "検索パネルを閉じる", frame, width, height, disabled, func(_ ui.Element, panelHeight float32) {
			if panelHeight < 300 {
				ui.Scroll(c.Key("search controls")).Grow(1).MinHeight(0).ScrollbarAxes(false, true).Children(func() {
					a.panelSearchView(c, tab, disabled, false)
				})
			} else {
				a.panelSearchView(c, tab, disabled, true)
			}
		})
	}
	if p.scene.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 16, W: 340, H: 460}
		a.floatingPanel(c, &p.scene, dock, scenePanelTitle, "この場面パネルを閉じる", frame, width, height, disabled, func(_ ui.Element, _ float32) {
			a.scenePanelView(c, disabled)
		})
	}
	if p.connections.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 42, W: 340, H: 460}
		a.floatingPanel(c, &p.connections, dock, connectionsPanelTitle, "つながりパネルを閉じる", frame, width, height, disabled, func(_ ui.Element, _ float32) {
			a.connectionsPanelView(c, disabled)
		})
	}
	if p.properties.status == panelOpen {
		// Tauri places the fifth auxiliary panel 26 DIP lower per panel.
		frame := ui.Rect{X: -1, Y: 16 + 4*26, W: 340, H: 460}
		a.floatingPanel(c, &p.properties, dock, propertiesPanelTitle, "プロパティパネルを閉じる", frame, width, height, disabled, func(_ ui.Element, _ float32) {
			a.propertiesPanelView(c, disabled)
		})
	}
	if p.ideas.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 68, W: 340, H: 460}
		a.floatingPanel(c, &p.ideas, dock, ideaPanelTitle, "アイデアパネルを閉じる", frame, width, height, disabled,
			func(_ ui.Element, _ float32) { a.ideaPanel(c, disabled) })
	}
	if p.proofread.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 16 + 3*26, W: 340, H: 460}
		a.floatingPanel(c, &p.proofread, dock, proofreadPanelTitle, "校正パネルを閉じる", frame, width, height, disabled,
			func(_ ui.Element, _ float32) { a.proofreadPanelView(c, disabled) })
	}
	for i, rv := range a.plugins.views {
		v := rv
		pw := a.pluginPanelWindow(pluginPanelID(v.view.PluginID, v.view.ID))
		if pw.status != panelOpen {
			continue
		}
		frame := ui.Rect{X: -1, Y: 16 + float32(5+i)*26, W: 340, H: 460}
		a.floatingPanel(c, pw, dock, v.view.Title, v.view.Title+"パネルを閉じる", frame, width, height, disabled,
			func(_ ui.Element, _ float32) { a.pluginToolPanelBody(c, v) })
	}
	a.treeReferencePanel(c, dock, width, height, disabled)
	a.dockSplitters(c, dock, width, height, disabled)
	a.snapPreviewOverlay(c, width, height)
	if a.quickFindOpen && tab != nil {
		if !p.search.focusWithin || a.quickFind.focus || a.projectSearch.scope != searchDocument {
			search = &a.quickFind
		}
		t := c.Theme()
		centerWidth := max(0, width-dock.leftPush-dock.rightPush)
		popoverWidth, right := min(452, max(0, centerWidth-28)), dock.rightPush+14
		if a.splitActive() {
			// Inside the active pane, as Tauri's .editorFrame[data-split] .editorFindPopover.
			popoverWidth, right = min(452, max(0, a.activePaneWidth-16)), dock.rightPush+a.activePaneInset+8
		}
		popoverRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
		popover := ui.Column(c.Key("quick find")).Absolute().Top(14+paneHeaderOffset(a)).Right(right).Width(popoverWidth).
			ZIndex(20).Label("ファイル内検索・置換").Role(ui.RoleGroup).
			Background(t.Background).Border(1, t.Border).Radius(popoverRadius).Clip().
			Focusable().TabStop(false)
		applyThemeShadow(popover, a.palette.def.shadowPopover)
		popover.Pressed()
		if !disabled {
			popover.OnShortcut(0, ui.KeyEscape, a.closeQuickFind)
		}
		popover.Children(func() {
			if a.continuous.open {
				a.continuousQuickFindView(c, disabled)
			} else {
				a.quickFindView(c, tab, disabled)
			}
		})
	}
	if disabled {
		return
	}
	if a.quickFindOpen || p.search.status == panelOpen {
		if tab != nil && (search == &a.quickFind || a.projectSearch.scope == searchDocument) {
			if a.continuous.open && search == &a.quickFind {
				c.OnWindowShortcut(0, ui.KeyF3, func() { a.moveContinuousQuickFind(1) })
				c.OnWindowShortcut(ui.Shift, ui.KeyF3, func() { a.moveContinuousQuickFind(-1) })
			} else {
				c.OnWindowShortcut(0, ui.KeyF3, func() { search.move(tab, 1, search == &a.quickFind) })
				c.OnWindowShortcut(ui.Shift, ui.KeyF3, func() { search.move(tab, -1, search == &a.quickFind) })
			}
		}
		c.OnWindowShortcut(0, ui.KeyEscape, func() {
			if a.quickFindOpen {
				a.closeQuickFind()
			} else {
				a.hidePanel(&p.search, panelClosed)
			}
		})
	}
}

func (a *application) floatingPanel(c *ui.Context, panel *panelWindow, dock dockLayout, title, closeLabel string, initial ui.Rect,
	width, height float32, disabled bool, content func(ui.Element, float32)) {
	c = c.Key(panel)
	t, colors := c.Theme(), panelTheme(c)
	dockRect, dockZone, dockSplit, dockPushed, isDocked := dock.rectFor(panel, width, height)
	if panel.dragging && panel.dragTornOff {
		isDocked = false
	}
	var actual ui.Rect
	if isDocked {
		actual = dockRect
	} else {
		frame := panel.frame
		if frame.W == 0 {
			frame = initial
		}
		if panel.dragging {
			frame = panel.draft
		}
		actual = fitPanel(frame, width, height)
	}
	panel.shown = actual
	panelRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
	dockCard := isDocked && dock.floatingCard
	dockRadius := max(a.palette.def.radiusCard, 0)
	box := ui.Column(c).Absolute().Left(actual.X).Top(actual.Y).Size(actual.W, actual.H).
		Role(ui.RoleGroup).Label(title + "パネル").Clip().
		Focusable().TabStop(false)
	if dockCard {
		box.Radius(dockRadius)
		if a.palette.cardBorderWidth > 0 {
			box.Border(a.palette.cardBorderWidth, t.Border)
		}
	} else if isDocked {
		var topB, rightB, bottomB, leftB float32
		if dockZone.isLeft() {
			rightB = 1
		} else {
			leftB = 1
		}
		if dockSplit && dockZone.isTop() {
			bottomB = 1
		}
		box.BorderColor(t.Border).BorderWidth(topB, rightB, bottomB, leftB).Radius(0)
	} else {
		box.Border(1, colors.border).Radius(panelRadius)
	}
	switch {
	case a.palette.backdrop && isDocked && dockPushed:
		// A docked sidebar beside the manuscript is a layer on the material.
		box.Background(a.palette.layer).BorderColor(a.palette.stroke)
		if !a.palette.fluent && dockCard {
			a.palette.liquidGlass(box, a.palette.def.radiusCard)
		}
	case a.palette.backdrop:
		// Over the manuscript, a panel is solid (in-app surface), so the text
		// under it never shows through.
		box.Background(ui.Hex(a.palette.def.sidebarBg))
	case a.palette.acrylicOn():
		box.Material(a.palette.barMaterial())
		if dockCard || !isDocked {
			box.BorderColor(a.palette.rimColor())
		}
	case a.palette.sidebarGrad != nil:
		box.LinearGradient(*a.palette.sidebarGrad)
	default:
		box.Background(t.Background)
	}
	if dockCard {
		if !dockPushed {
			applyThemeShadow(box, a.palette.def.shadowPopover)
		} else {
			applyThemeShadow(box, a.palette.def.shadowCard)
		}
	} else if isDocked {
		if !dockPushed {
			applyThemeShadow(box, a.palette.def.shadowPopover)
		}
	} else if !a.palette.def.shadowCard.none {
		applyThemeShadow(box, a.palette.def.shadowCard)
	} else {
		applyThemeShadow(box, a.palette.def.shadowPopover)
	}
	focused := box.FocusWithin()
	if focused && !panel.focusWithin {
		a.panels.raise(panel)
		c.Invalidate()
	}
	panel.focusWithin = focused
	switch {
	case panel.dragging && (!panel.dragFromSnap || panel.dragTornOff):
		box.ZIndex(18)
	case isDocked && dockPushed:
		box.ZIndex(1)
	case isDocked:
		box.ZIndex(2)
	default:
		box.ZIndex(a.panels.zIndex(panel))
	}
	box.Pressed()
	box.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			a.panels.raise(panel)
		}
	})
	if !disabled {
		if panel == &a.panels.scene || panel == &a.panels.connections || panel == &a.panels.properties || panel == &a.panels.proofread {
			// Tauri's auxiliary panes give the focus back to the body.
			box.OnShortcut(0, ui.KeyEscape, a.focusManuscript)
		} else {
			box.OnShortcut(0, ui.KeyEscape, func() { a.hidePanel(panel, panelClosed) })
		}
	}
	box.Children(func() {
		var closeButton ui.Element
		headerHeight, headerBackground, separator := float32(32), colors.sidebar, float32(1)
		if a.palette.def.sidebarBg != "" {
			headerBackground = ui.Hex(a.palette.def.sidebarBg)
		} else if t.Dark {
			headerBackground = t.Surface
		}
		icon, heading, ink := "search", title, t.Text
		switch panel {
		case &a.treeReference.panel:
			icon = "file"
		case &a.panels.scene:
			icon = "scene"
		case &a.panels.connections:
			icon = "connections"
		case &a.panels.properties:
			icon = "properties"
		case &a.panels.ideas:
			icon = "idea"
		case &a.panels.proofread:
			icon = "proof"
		}
		if panel == &a.panels.outline {
			headerHeight, headerBackground, separator = 35, t.Background, 0
		}
		if a.palette.sidebarGrad != nil && (dockCard || panel == &a.panels.outline) {
			headerBackground = ui.Transparent
		}
		headerRightPad, headerLeftPad := float32(3), float32(0)
		if dockCard && dockRadius >= 12 {
			headerRightPad, headerLeftPad = 8, 4
		}
		ui.Row(c).Height(headerHeight).Shrink(0).Padding(0, headerRightPad, 0, headerLeftPad).Gap(2).AlignItems(ui.Center).
			Background(headerBackground).BorderColor(t.Border).BorderWidth(0, 0, separator, 0).Children(func() {
			grip := ui.Row(c).Grow(1).MinWidth(0).FillHeight().Padding(0, 3, 0, 9).Gap(7).AlignItems(ui.Center).
				Label(title + "パネルを移動").Cursor(ui.CursorGrab).KeepFocus().Disabled(disabled)
			grip.ContextMenu(func(m *ui.Menu) { a.populateSnapMenu(m, panel) })
			grip.Children(func() {
				if panel == &a.panels.outline {
					a.filePanelScope(c, disabled)
					return
				}
				if pv := a.pluginViewForPanel(panel); pv != nil {
					if svg := a.pluginIconForManifest(pv.view.PluginID, pv.view.Icon); svg != nil {
						ui.Icon(c, svg).Size(14, 14).Shrink(0).TextColor(ink)
					} else {
						runes := []rune(pv.view.Title)
						ch := "P"
						if len(runes) > 0 {
							ch = string(runes[0])
						}
						ui.Text(c, ch).FontSize(12).FontWeight(700).TextColor(ink).Role(ui.RoleNone)
					}
				} else {
					panelIcon(c, icon, 14, ink)
				}
				ui.Text(c, heading).FontSize(12).TextColor(ink).FontWeight(650).SingleLine().Ellipsis("…").MinWidth(0)
			})
			a.panelGesture(panel, grip, actual, initial, width, height, false, isDocked)
			if panel == &a.panels.ideas {
				panelIconButton(c, "canvas", "Idea Board を開く", 25, 25, 4, disabled || a.project == nil, false).
					OnClick(a.openCanvas)
			}
			snapBtn := panelIconButton(c, "snap", title+"パネルを配置", 22, 25, 4, disabled, panel.snapMenuOpen).
				Expanded(panel.snapMenuOpen)
			snapBtn.OnClick(func() { panel.snapMenuOpen = !panel.snapMenuOpen })
			a.panelSnapPopover(c, panel, snapBtn, disabled)
			panelIconButton(c, "minimize", title+"パネルを最小化", 25, 25, 4, disabled, false).
				OnClick(func() { a.hidePanel(panel, panelMinimized) })
			closeButton = panelIconButton(c, "close", closeLabel, 25, 25, 4, disabled, false).
				OnClick(func() { a.hidePanel(panel, panelClosed) })
		})
		content(closeButton, actual.H)
		if !isDocked {
			handle := ui.Box(c.Key("resize")).Absolute().Right(0).Bottom(0).Size(18, 18).ZIndex(1).
				Label(title + "パネルをリサイズ").Cursor(ui.CursorResizeNWSE).KeepFocus().Disabled(disabled).
				Draw(func(p *ui.Painter, r ui.Rect) {
					x, y := r.X+r.W-3, r.Y+r.H-3
					var grip ui.Path
					grip.MoveTo(x-8, y).LineTo(x, y-8).MoveTo(x-4, y).LineTo(x, y-4)
					p.StrokePath(&grip, 1, t.TextMuted)
				})
			a.panelGesture(panel, handle, actual, initial, width, height, true, false)
		}
	})
}

func (a *application) panelGesture(panel *panelWindow, handle ui.Element, actual, initial ui.Rect, width, height float32, resize, isDocked bool) {
	clearDrag := func() {
		panel.dragging = false
		panel.dragFromSnap = false
		panel.dragTornOff = false
		panel.dragAccumX, panel.dragAccumY = 0, 0
		if a.panels.draggingPanel == panel {
			a.panels.draggingPanel = nil
			a.panels.snapPreview = snapNone
		}
	}
	if dx, dy, pressed := handle.Dragged(); pressed && (dx != 0 || dy != 0) {
		if !panel.dragging {
			panel.dragging = true
			panel.draft = actual
			panel.dragFromSnap = isDocked
			panel.dragOrigSnap = panel.snap
			panel.dragTornOff = false
			panel.dragAccumX, panel.dragAccumY = 0, 0
			if !resize {
				a.panels.draggingPanel = panel
			}
		}
		if resize {
			draft := &panel.draft
			draft.W = max(min(minPanelWidth, width-draft.X), min(draft.W+dx, width-draft.X))
			draft.H = max(min(144, height-draft.Y), min(draft.H+dy, height-draft.Y))
		} else {
			if panel.dragFromSnap && !panel.dragTornOff {
				panel.dragAccumX += dx
				panel.dragAccumY += dy
				if float32(math.Hypot(float64(panel.dragAccumX), float64(panel.dragAccumY))) >= snapTearOffThreshold {
					panel.dragTornOff = true
					restore := panel.frame
					if restore.W <= 0 || restore.H <= 0 {
						restore = initial
					}
					restore = fitPanel(restore, width, height)
					px := actual.X + actual.W*0.5 + panel.dragAccumX
					py := actual.Y + 16 + panel.dragAccumY
					if a.panels.hasPointer {
						px, py = a.panels.pointerX, a.panels.pointerY
					}
					restore.X = max(0, min(px-restore.W*0.5, width-restore.W))
					restore.Y = max(0, min(py-16, height-restore.H))
					panel.draft = restore
				}
			} else {
				draft := &panel.draft
				draft.X = max(0, min(draft.X+dx, width-draft.W))
				draft.Y = max(0, min(draft.Y+dy, height-draft.H))
			}
			if !panel.dragFromSnap || panel.dragTornOff {
				if a.panels.hasPointer {
					a.panels.snapPreview = a.detectSnapZone(panel, a.panels.pointerX, a.panels.pointerY, width, height)
				} else {
					a.panels.snapPreview = snapNone
				}
			}
		}
	}
	if _, _, ended := handle.DragEnded(); ended && panel.dragging {
		if resize {
			panel.frame = fitPanel(panel.draft, width, height)
			clearDrag()
			return
		}
		if panel.dragFromSnap && !panel.dragTornOff {
			clearDrag()
			return
		}
		target := a.panels.snapPreview
		if a.panels.hasPointer {
			target = a.detectSnapZone(panel, a.panels.pointerX, a.panels.pointerY, width, height)
		}
		if target.isSnapped() {
			clearDrag()
			a.snapPanel(panel, target)
			return
		}
		frame := fitPanel(panel.draft, width, height)
		frame.X = snapPanelEdge(frame.X, width-frame.W)
		frame.Y = snapPanelEdge(frame.Y, height-frame.H)
		panel.snap = snapNone
		panel.frame = frame
		clearDrag()
	}
	if handle.PressCanceled() {
		if panel.dragging && panel.dragFromSnap {
			panel.snap = panel.dragOrigSnap
		}
		clearDrag()
	}
}

func snapPanelEdge(value, limit float32) float32 {
	const snapDistance = 12
	if value <= snapDistance {
		return 0
	}
	if value >= limit-snapDistance {
		return limit
	}
	return value
}
