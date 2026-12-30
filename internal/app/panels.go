package app

import (
	"math"
	"path/filepath"
	"slices"
	"thennative/internal/plugin"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func sessionClock(clock plugin.ClockChip, ink s.Color) {
	ui.Box().Style(s.Width(18), s.Height(18), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+9, r.Y+9
		arc := func(radius, width, progress float32, color s.Color) {
			var points [49][2]float32
			n := int(math.Ceil(48 * float64(min(1, max(0, progress)))))
			if n == 0 {
				return
			}
			for i := 0; i <= n; i++ {
				angle := min(float64(i)/48, float64(progress)) * 2 * math.Pi
				points[i] = [2]float32{x + radius*float32(math.Sin(angle)), y - radius*float32(math.Cos(angle))}
			}
			p.StrokePolyline(points[:n+1], width, color)
		}
		arc(8, 1.5, 1, ink.Alpha(.25))
		accent := s.Palette.Accent
		if ink == s.Palette.AccentText {
			accent = ink
		}
		arc(8, 1.8, clock.Progress, accent)
		if clock.Paused {
			for _, d := range []float32{-2, 2} {
				p.Line(x+d, y-3, x+d, y+3, 1.7, ink)
			}
		} else {
			arc(5.4, 1, 1, ink)
			p.Line(x, y-3.6, x, y, 1.3, ink)
			p.Line(x, y, x+2.8, y+1.6, 1.3, ink)
		}
	})
}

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
	motion       panelMotion
	task         ui.Element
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
	outline, search                 panelWindow
	scene, connections, properties  panelWindow
	ideas, proofread, textTemplates panelWindow
	// order is Tauri's layout order: the last open panel is in front.
	order          []*panelWindow
	launcher       bool
	launcherMotion panelMotion
	showHeadings   bool

	leftDock, rightDock dockSideState
	snapPreview         panelSnapZone
	draggingPanel       *panelWindow
	pointerX, pointerY  float32
	hasPointer          bool
	dragRev             *ui.Signal[uint64]
	taskScroll          *ui.ScrollState
}

func (p *writingPanels) ensureDragSig() *ui.Signal[uint64] {
	if p.dragRev == nil {
		p.dragRev = ui.NewSignal(uint64(0))
	}
	return p.dragRev
}

func (p *writingPanels) bumpDrag() {
	bumpSig(p.dragRev)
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
	return a.busy || a.linkChoice.open || a.settingsOpen || a.helpOpen || a.templateDialog.open || a.textTemplates.dialog.open || a.replacement.detailsOpen || a.home.work.open || a.home.createOpen ||
		a.ideas.quick || a.ideas.noteOpen || a.plugins.managerOpen
}

func (a *application) activeComposing() bool {
	if a.corkboard.open && a.corkboard.sectionEdit != nil && a.corkboard.sectionEdit.editor != nil && a.corkboard.sectionEdit.editor.Composing() {
		return true
	}
	tab := a.currentEditingTab()
	return tab != nil && tab.editor.Composing()
}

// Prefer opposite edges to keep the manuscript visible. If space is tight,
// keep the new title bar accessible and minimize overlap with existing panels.
func nextPanelFrame(w, h, width, height float32, occupied []ui.Rect) ui.Rect {
	best := ui.Rect{}
	score := float32(math.MaxFloat32)
	consider := func(x, y float32) {
		r := fitPanel(ui.Rect{X: max(0, x), Y: y, W: width, H: height}, w, h)
		var overlap float32
		for _, o := range occupied {
			dx := max(0, min(r.X+r.W, o.X+o.W)-max(r.X, o.X))
			dy := max(0, min(r.Y+r.H, o.Y+o.H)-max(r.Y, o.Y))
			overlap += dx * dy
		}
		if overlap < score {
			best, score = r, overlap
		}
	}
	for _, x := range []float32{w - width - 16, 16, 0, w - width} {
		consider(x, occupied[0].Y)
	}
	for _, o := range occupied {
		consider(o.X-width-12, o.Y)
		consider(o.X+o.W+12, o.Y)
		consider(o.X, o.Y+o.H+8)
		consider(o.X, o.Y-height-8)
	}
	if score > 0 {
		consider(16, 16)
		consider(w-width-16, 16)
	}
	return best
}

func (a *application) openPanel(panel *panelWindow) {
	if a.navigationDisabled() {
		return
	}
	ref := a.referenceForPanel(panel)
	if panel.status != panelOpen && panel.frame.W == 0 && !panel.snap.isSnapped() && a.ui.ctx != nil && (a.isPluginPanel(panel) || ref != nil) {
		w, h, _, _ := a.peekStageSize()
		var occupied []ui.Rect
		for _, other := range a.panels.order {
			if other != panel && other.status == panelOpen && other.shown.W > 0 && (a.isPluginPanel(other) || ref != nil) {
				occupied = append(occupied, other.shown)
			}
		}
		if len(occupied) > 0 {
			pw, ph := float32(340), float32(460)
			if ref != nil {
				frame := ref.defaultFrame()
				pw, ph = frame.W, frame.H
			}
			panel.frame = nextPanelFrame(w, h, pw, ph, occupied)
		}
	}
	a.panelEntrance(panel)
	a.reconcilePanelSnapOnOpen(panel)
	panel.status, panel.restore = panelOpen, false
	a.panels.raise(panel)
	if panel == &a.panels.search {
		a.search.focus = true
		a.search.bump()
	} else if panel == &a.panels.outline {
		a.outline.focus = a.panels.showHeadings
	} else if panel == &a.panels.ideas {
		a.updateIdeas(true)
	} else if panel == &a.panels.textTemplates {
		a.loadTextTemplates()
	}
	a.bumpDock()
	a.bumpPanels()
}

func (a *application) hidePanel(panel *panelWindow, status panelStatus) {
	if status == panelClosed {
		if v := a.pluginViewForPanel(panel); v != nil && v.view.Clock != nil && v.view.Clock().Active {
			status = panelMinimized
		}
	}
	panel.motion = panelMotion{}
	if status == panelMinimized && panel.status == panelOpen {
		panel.motion = panelMotion{a.motionStart(), panel.shown, true}
	}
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
	if status == panelClosed {
		a.releaseReference(panel)
	}
	a.bumpDock()
	a.bumpPanels()
}

// File names on the panel taskbar shorten between these widths, so that one
// long name does not turn the other panels' names into icons.
const taskFileMaxWidth, taskFileMinWidth = float32(160), float32(72)

// taskFileCap is the widest limit for file name chips that fits them beside
// the rest of the strip; fits is false when even the narrowest does not.
func taskFileCap(names []float32, rest, available float32) (limit float32, fits bool) {
	for limit = taskFileMaxWidth; ; limit-- {
		total := rest
		for _, w := range names {
			total += min(w, limit)
		}
		if total <= available {
			return limit, true
		}
		if limit <= taskFileMinWidth {
			return taskFileMinWidth, false
		}
	}
}

func (a *application) panelTaskbar() {
	const iconWidth, taskGap = float32(30), float32(4)
	padding := float32(4)
	launcherW, buttonH := float32(28), float32(23)
	if a.palette.def.glass {
		padding = 8
		launcherW = 26
		buttonH = 22
	}
	glyphWidth, glyphGap, labelSize := float32(14), float32(5), float32(11)
	if a.palette.def.winUIPreview {
		padding, launcherW, buttonH = 9, 34, 32
		glyphWidth, glyphGap, labelSize = 16, 7, 13
	}
	c := ui.Current()
	p := &a.panels
	t, colors := c.Theme(), a.workspacePanelColors()
	disabled := a.navigationDisabled()
	if p.taskScroll == nil {
		p.taskScroll = ui.NewScrollState()
	}
	items := slices.DeleteFunc(a.taskPanelItems(), func(item panelItem) bool { return item.panel.status == panelClosed })
	widthAvailable := func() float32 { return c.Size().Get().Width * .43 }
	labelWidths := make([]float32, len(items))
	gaps := float32(max(0, len(items)-1)) * taskGap
	labelRest := gaps // the strip without its file names
	var fileWidths []float32
	compactWidth := gaps + float32(len(items))*iconWidth
	clocks := make([]plugin.ClockChip, len(items))
	compactWidths := make([]float32, len(items))
	labelStyle := s.Of(s.Font(t.Font), s.FontSize(labelSize))
	for i, item := range items {
		textWidth := float32(math.Ceil(float64(ui.ShapeText(item.title, labelStyle, 0).Width)))
		labelWidths[i] = max(iconWidth, textWidth+glyphWidth+glyphGap+2*padding+3)
		compactWidths[i] = iconWidth
		if v := a.pluginViewForPanel(item.panel); v != nil && v.view.Clock != nil {
			clock := v.view.Clock()
			if clock.Active {
				clocks[i] = clock
				measure := func(text string) float32 {
					if text == "" {
						return iconWidth
					}
					return 18 + glyphGap + 2*padding + 5 + float32(math.Ceil(float64(ui.ShapeText(text, labelStyle, 0).Width)))
				}
				labelWidths[i] = measure(clock.Label)
				compactWidths[i] = measure(clock.Compact)
				compactWidth += compactWidths[i] - iconWidth
			}
		}
		if item.reference {
			fileWidths = append(fileWidths, labelWidths[i])
		} else {
			labelRest += labelWidths[i]
		}
	}
	showLabels := a.showPanelTaskbarLabels()
	// Shorten labels without changing the icon inset or the gap.
	type taskLayout struct {
		tight        bool
		limit, total float32
	}
	tightWidths := make([]float32, len(items))
	for i, w := range labelWidths {
		tightWidths[i] = max(taskFileMinWidth, w)
	}
	layout := ui.NewMemo(func() taskLayout {
		available := widthAvailable()
		limit, fits := taskFileCap(fileWidths, labelRest, available)
		if fits {
			total := labelRest
			for _, w := range fileWidths {
				total += min(w, limit)
			}
			return taskLayout{false, limit, total}
		}
		limit, _ = taskFileCap(tightWidths, gaps, available)
		total := gaps
		for _, w := range tightWidths {
			total += min(w, limit)
		}
		return taskLayout{true, limit, total}
	})
	compact := ui.NewMemo(func() bool { return !a.showPanelTaskbarLabels() && compactWidth <= widthAvailable() })
	taskbar := ui.Row().Key("panel switches").Style(s.MinWidth(0), s.Height(s.Fill), s.Gap(4), s.Align(s.Center))
	taskbar.Children(func() {
		const launcherLabel = "パネル一覧"
		launcherOpen := bindField(&p.launcher)
		launcher := a.workspaceIconButton("launcher", launcherLabel, launcherW, buttonH, 0, disabled, p.launcher).
			Expanded(launcherOpen.Get)
		launcher.OnClick(func() {
			open := !launcherOpen.Peek()
			if open {
				p.launcherMotion = panelMotion{start: a.motionStart()}
			}
			launcherOpen.Set(open)
		})
		ui.PopoverBase(launcher, launcherOpen, func(popup ui.Element) {
			colors := colors
			if base := a.palette.theme; a.palette.defaultFolio && base != nil {
				// Tiles sit on the light popover, not on the navy footer.
				colors.sidebar, colors.strong, colors.border = base.Surface, base.SurfaceHover, base.Border
			}
			popupWidth := func() float32 { return min(a.palette.def.previewSize(364, 408), c.Size().Get().Width-10) }
			popupAttrs := []s.Attr{
				s.Width(popupWidth), s.Padding(8), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(colors.border), s.Radius(8),
			}
			if !t.Dark {
				shadow := s.BoxShadow{Y: 12, Blur: 32, Color: s.Hex("#000000").Alpha(.22)}
				if a.palette.def.glass {
					shadow = s.BoxShadow{Y: 6, Blur: 24, Color: s.Hex("#14141c").Alpha(.085)}
				}
				popupAttrs = append(popupAttrs, s.Shadow(shadow))
			}
			popup.Key("panel launcher").Style(popupAttrs...)
			p.launcherMotion.enter(popup)
			a.popoverThemed(popup, func() {
				ui.Row().Style(s.Gap(5), s.Wrap(true)).Children(func() {
					for _, item := range a.panelItems() {
						item := item
						tile := panelButton(item.title+"を開く", 0, 57, disabled).Key(item.panel).
							Style(
								s.Width(func() float32 { return max(0, (popupWidth()-28)/3) }),
								s.Direction(s.Vertical), s.Gap(5), buttonRadius(5), s.BorderWidth(1),
								s.BorderColor(s.Palette.Border), s.Background(colors.sidebar),
								s.Hover(s.BorderColor(s.Palette.Accent), s.Background(colors.strong)),
								s.Focused(s.BorderColor(s.Palette.Accent), s.Background(colors.strong)),
							)
						if a.palette.def.winUIPreview {
							tile.Style(s.BorderWidth(0), s.Background(s.Transparent), s.Hover(s.Background(t.SurfaceHover)), s.Focused(s.Background(t.SurfaceHover)))
							if item.panel.status == panelOpen {
								tile.Style(s.Background(t.Accent.Alpha(.09)), s.TextColor(t.Accent))
							}
						}
						tile.Children(func() {
							if item.customIcon != nil {
								ui.Icon(item.customIcon).Style(s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(s.Palette.Text))
							} else if item.fallbackInitial != "" {
								ui.Text(item.fallbackInitial).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(s.Palette.Text)).Role(ui.RoleNone)
							} else {
								a.workspaceGlyph(item.icon, a.palette.def.previewSize(18, 20), s.Palette.Text)
							}
							ui.Text(item.title).Style(s.FontSize(a.palette.def.previewSize(11, 13)), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
						}).OnClick(func() {
							launcherOpen.Set(false)
							p.launcher = false
							a.openPanel(item.panel)
						})
					}
				})
				// Tauri's launcherCommands: ファイルを追加 and フォルダを追加.
				ui.Row().Style(s.Gap(5), s.Margin(6, 0, 0)).Children(func() {
					for _, command := range []struct {
						label, icon string
						run         func()
					}{
						{"ファイルを追加", "file-plus", a.newDocument},
						{"フォルダーを追加", "folder", func() {
							if a.project == nil {
								a.openProject()
							} else {
								a.askCreateFolder(a.newFileFolder())
							}
						}},
						{"プラグイン", "launcher", a.openPluginManager},
					} {
						command := command
						tile := panelButton(command.label, 0, 34, disabled).Key(command.label).
							Style(
								s.Width(func() float32 { return max(0, (popupWidth()-28)/3) }),
								s.Gap(6), buttonRadius(5), s.Padding(0, 8), s.Justify(s.Start),
								s.Hover(s.Background(colors.strong)),
								s.Focused(s.Background(colors.strong)),
							)
						tile.Children(func() {
							panelIcon(command.icon, 14, s.Palette.Text)
							ui.Text(command.label).Style(s.FontSize(11), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
						}).OnClick(func() {
							launcherOpen.Set(false)
							p.launcher = false
							command.run()
						})
					}
				})
			})
		}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 5})
		scroller := ui.ScrollView().Key("panel switch scroller").Style(s.Direction(s.Horizontal), s.Width(func() s.Length {
			if showLabels {
				return s.Px(layout.Get().total)
			}
			if compact.Get() {
				return s.Px(compactWidth)
			}
			return s.Px(float32(len(items))*iconWidth + gaps)
		}), s.MaxWidth(func() s.Length { return s.Px(widthAvailable()) }), s.Height(s.Fill), s.Overflow(s.ScrollX)).
			ScrollbarAxes(false, false).TrackScroll(p.taskScroll)
		scroller.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.Mods&(ui.Ctrl|ui.Shift) != 0 || abs32(ev.DX) >= abs32(ev.DY) || p.taskScroll.MaxX() == 0 {
				return false
			}
			p.taskScroll.ScrollTo(p.taskScroll.X()+ev.DY, 0)
			return true
		})
		scroller.Children(func() {
			ui.Row().Style(s.Height(s.Fill), s.Gap(taskGap), s.Align(s.Center)).Children(func() {
				for i, item := range items {
					panel := item.panel
					shown := panel.status == panelOpen
					state, ink := "（最小化中）", s.Palette.TextMuted
					if shown {
						state, ink = "（表示中）", s.Palette.Text
					}
					var taskAttrs []s.Attr
					switch {
					case a.palette.def.glass:
						taskAttrs = append(taskAttrs, s.Radius(11), s.BorderWidth(0))
						if shown {
							taskAttrs = append(taskAttrs, s.Background(s.Transparent))
						}
					case a.palette.def.tuiFrame:
						taskAttrs = append(taskAttrs, s.Radius(0), s.BorderWidth(0))
						if shown {
							taskAttrs = append(taskAttrs, s.Background(s.Palette.Accent))
							ink = s.Palette.AccentText
						} else {
							taskAttrs = append(taskAttrs, s.Hover(s.Background(s.Palette.SurfaceHover)))
						}
					case a.palette.defaultFolio:
						taskAttrs = append(taskAttrs, buttonRadius(5), s.BorderWidth(1))
						if shown {
							taskAttrs = append(taskAttrs, s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Border))
						} else {
							taskAttrs = append(taskAttrs, s.BorderColor(s.Palette.Border.Alpha(.7)), s.Hover(s.Background(s.Palette.SurfaceHover)))
						}
					case a.palette.def.winUISurface():
						taskAttrs = append(taskAttrs, s.Radius(5), s.BorderWidth(0), s.Hover(s.Background(t.SurfaceHover)))
						if shown {
							taskAttrs = append(taskAttrs, s.Background(t.Text.Alpha(.06)))
						}
					case a.palette.fluent:
						taskAttrs = append(taskAttrs, fluentTaskbarChipStyle(shown, a.palette)...)
					case shown:
						taskAttrs = append(taskAttrs, s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
					default:
						taskAttrs = append(taskAttrs, s.Hover(s.Background(s.Palette.SurfaceHover)))
					}
					taskH := buttonH
					if a.palette.defaultFolio || a.palette.fluent {
						taskH = a.palette.def.previewSize(21, 32)
					}
					clock := clocks[i]
					label := item.title
					if clock.Active {
						label = clock.Tip
					}
					task := panelButton(label+state, 0, taskH, disabled).Key(panel).Tooltip(label).
						Expanded(shown).Style(taskAttrs...)
					panel.task = task
					task.Style(s.Dynamic(func() s.Attr {
						// The label padding leaves less room than the glyph in a 30 DIP button.
						if !showLabels && (!clock.Active || clock.Compact == "" || !compact.Get()) {
							return s.Of(s.Padding(0), s.Gap(0), s.Justify(s.Center))
						}
						// Keep the icon at the measured inset even when the label is truncated.
						return s.Of(s.Padding(0, padding), s.Gap(glyphGap), s.Justify(s.Start))
					}))
					task.Style(s.Width(func() s.Length {
						if showLabels {
							l := layout.Get()
							if l.tight {
								return s.Px(min(l.limit, tightWidths[i]))
							}
							if item.reference {
								return s.Px(min(labelWidths[i], l.limit))
							}
							return s.Px(labelWidths[i])
						}
						if compact.Get() {
							return s.Px(compactWidths[i])
						}
						return s.Px(iconWidth)
					}))
					if a.palette.defaultFolio && shown {
						accent := s.Palette.Accent
						task.Draw(func(p *ui.Painter, r ui.Rect) { defaultFolioPill(p, r, accent, true) })
					} else if a.palette.fluent && shown {
						accent := s.Palette.Accent
						task.Draw(func(p *ui.Painter, r ui.Rect) { fluentPill(p, r, accent, true) })
					}
					if shown && a.palette.def.glass {
						task.Draw(func(p *ui.Painter, r ui.Rect) {
							p.Fill(ui.Rect{X: r.X + r.W/2 - 5, Y: r.Y + r.H - 1, W: 10, H: 2}, t.Text.Alpha(.8), 1)
						})
					}
					if shown && !a.palette.def.glass && !a.palette.defaultFolio && !a.palette.fluent && !a.palette.def.tuiFrame && a.palette.topbarAccentGrad == nil {
						task.Draw(func(p *ui.Painter, r ui.Rect) {
							p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + r.H - 1, W: r.W - 2, H: 1}, s.Palette.Accent, 0)
						})
					}
					task.Children(func() {
						if clock.Active {
							sessionClock(clock, ink)
							ui.Dynamic(func() {
								text := ""
								if showLabels {
									text = clock.Label
								} else if compact.Get() {
									text = clock.Compact
								}
								if text != "" {
									ui.Text(text).Style(s.FontSize(labelSize), s.TextColor(ink), s.SingleLine(true), s.MinWidth(0), s.Ellipsis("…")).Role(ui.RoleNone)
								}
							})
							return
						}
						if item.customIcon != nil {
							ui.Icon(item.customIcon).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(ink))
						} else if item.fallbackInitial != "" {
							ui.Text(item.fallbackInitial).Style(s.FontSize(11), s.FontWeight(700), s.TextColor(ink)).Role(ui.RoleNone)
						} else {
							a.workspaceGlyph(item.icon, glyphWidth, ink)
						}
						if showLabels {
							ui.Text(item.title).Style(s.FontSize(labelSize), s.TextColor(ink), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.Ellipsis("…")).Role(ui.RoleNone)
						}
						if shown && a.palette.topbarAccentGrad != nil {
							ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(2), ui.GradientFill(*a.palette.topbarAccentGrad))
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
		})
	})
}

func (a *application) panelToggleAllState() (anyOpen, canRestore bool) {
	for _, item := range a.taskPanelItems() {
		anyOpen = anyOpen || item.panel.status == panelOpen
		canRestore = canRestore || item.panel.restore
	}
	return anyOpen, canRestore
}

func (a *application) toggleAllPanels() {
	items := a.taskPanelItems()
	p := &a.panels
	_, canRestore := a.panelToggleAllState()
	front := p.front()
	for _, item := range items {
		panel := item.panel
		if canRestore {
			if panel.restore {
				a.panelEntrance(panel)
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
	a.bumpDock()
	a.bumpPanels()
}

func (a *application) panelToggleAll() {
	disabled := a.navigationDisabled()
	anyOpen, canRestore := a.panelToggleAllState()
	label, symbol := "パネルを一括最小化", "collapse"
	if canRestore {
		label, symbol = "パネルを一括復元", "restore"
	}
	a.workspaceIconButton(symbol, label, 24, 23, 0, disabled || !anyOpen && !canRestore, false).OnClick(a.toggleAllPanels)
}

type panelItem struct {
	reference       bool
	panel           *panelWindow
	title, icon     string
	customIcon      *ui.SVG
	fallbackInitial string
}

// panelItems follows the order of the available Then panels.
func (a *application) panelItems() []panelItem {
	items := []panelItem{{panel: &a.panels.outline, title: outlinePanelTitle, icon: "files"}, {panel: &a.panels.search, title: searchPanelTitle, icon: "search"},
		{panel: &a.panels.scene, title: scenePanelTitle, icon: "scene"}, {panel: &a.panels.connections, title: connectionsPanelTitle, icon: "connections"},
		{panel: &a.panels.ideas, title: ideaPanelTitle, icon: "idea"}, {panel: &a.panels.proofread, title: proofreadPanelTitle, icon: "proof"},
		{panel: &a.panels.properties, title: propertiesPanelTitle, icon: "properties"},
		{panel: &a.panels.textTemplates, title: textTemplatesTitle, icon: "textTemplate"}}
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
		})
	}
	return items
}

func (a *application) taskPanelItems() []panelItem {
	items := a.panelItems()
	for _, r := range a.references {
		items = append(items, panelItem{reference: true, panel: &r.panel, title: filepath.Base(r.path), icon: "file"})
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

func (a *application) panelLayer(tab *manuscriptTab, dock dockLayout, width, height float32) {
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
		a.floatingPanel(&p.outline, dock, outlinePanelTitle, closeLabel, frame, width, height, disabled,
			func(close ui.Element, _ float32) {
				ui.Dynamic(func() {
					_ = a.ui.panels.Get()
					curTab := a.currentEditingTab()
					if p.showHeadings && curTab != nil {
						a.outlineView(curTab, close, disabled)
					} else {
						a.fileTreeView(curTab, disabled)
					}
				})
			})
	}
	if p.search.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 24, W: searchWidth, H: min(530, height-29)}
		a.floatingPanel(&p.search, dock, searchPanelTitle, "検索パネルを閉じる", frame, width, height, disabled, func(_ ui.Element, panelHeight float32) {
			if panelHeight < 300 {
				ui.ScrollView().Key("search controls").Style(s.Grow(1), s.MinHeight(0)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:search:controls")).Children(func() {
					a.panelSearchView(tab, disabled, false)
				})
			} else {
				a.panelSearchView(tab, disabled, true)
			}
		})
	}
	if p.scene.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 16, W: 340, H: 460}
		a.floatingPanel(&p.scene, dock, scenePanelTitle, "この場面パネルを閉じる", frame, width, height, disabled, func(_ ui.Element, _ float32) {
			ui.Dynamic(func() {
				_ = a.ui.panels.Get()
				a.scenePanelView(disabled)
			})
		})
	}
	if p.connections.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 42, W: 340, H: 460}
		a.floatingPanel(&p.connections, dock, connectionsPanelTitle, "つながりパネルを閉じる", frame, width, height, disabled, func(_ ui.Element, _ float32) {
			ui.Dynamic(func() {
				_ = a.ui.panels.Get()
				a.connectionsPanelView(disabled)
			})
		})
	}
	if p.properties.status == panelOpen {
		// Tauri places the fifth auxiliary panel 26 DIP lower per panel.
		frame := ui.Rect{X: -1, Y: 16 + 4*26, W: 340, H: 460}
		a.floatingPanel(&p.properties, dock, propertiesPanelTitle, "プロパティパネルを閉じる", frame, width, height, disabled, func(_ ui.Element, _ float32) {
			ui.Dynamic(func() {
				_ = a.ui.panels.Get()
				a.propertiesPanelView(disabled)
			})
		})
	}
	if p.ideas.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 68, W: 340, H: 460}
		a.floatingPanel(&p.ideas, dock, ideaPanelTitle, "アイデアパネルを閉じる", frame, width, height, disabled,
			func(_ ui.Element, _ float32) {
				a.ideaPanel(disabled)
			})
	}
	if p.proofread.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 16 + 3*26, W: 340, H: 460}
		a.floatingPanel(&p.proofread, dock, proofreadPanelTitle, "校正パネルを閉じる", frame, width, height, disabled,
			func(_ ui.Element, _ float32) {
				ui.Dynamic(func() {
					_ = a.ui.panels.Get()
					a.proofreadPanelView(disabled)
				})
			})
	}
	if p.textTemplates.status == panelOpen {
		frame := ui.Rect{X: -1, Y: 94, W: 340, H: 460}
		a.floatingPanel(&p.textTemplates, dock, textTemplatesTitle, "文章テンプレートパネルを閉じる", frame, width, height, disabled,
			func(_ ui.Element, _ float32) {
				a.textTemplatePanel(disabled)
			})
	}
	for i, rv := range a.plugins.views {
		v := rv
		pw := a.pluginPanelWindow(pluginPanelID(v.view.PluginID, v.view.ID))
		if pw.status != panelOpen {
			continue
		}
		frame := ui.Rect{X: -1, Y: 16 + float32(5+i)*26, W: 340, H: 460}
		a.floatingPanel(pw, dock, v.view.Title, v.view.Title+"パネルを閉じる", frame, width, height, disabled,
			func(_ ui.Element, _ float32) { a.pluginToolPanelBody(v) })
	}
	for _, r := range a.references {
		if r.view == nil {
			a.treeReferencePanel(r, dock, width, height, disabled)
		}
	}
	a.panelFlights(width, height)
	a.dockSplitters(dock, width, height, disabled)
	ui.Dynamic(func() {
		_ = p.ensureDragSig().Get()
		w, h, _, _ := a.currentStageSize()
		a.snapPreviewOverlay(w, h)
	})
	ui.Show(func() bool {
		_ = a.ui.modals.Get()
		return a.quickFindOpen && tab != nil
	}, func() {
		liveQuickFind := func() (popoverWidth, right float32) {
			_ = a.ui.split.Get()
			_, _, ld, cw := a.currentStageSize()
			popoverWidth, right = min(452, max(0, cw-28)), ld.rightPush+14
			if a.splitActive() {
				inset := float32(0)
				if a.palette.floatingCard && !a.focusMode && !a.palette.def.glass {
					inset = 16
				}
				_, activeInset, activeWidth := a.splitPaneMetrics(max(0, cw-inset))
				// Inside the active pane, as Tauri's .editorFrame[data-split] .editorFindPopover.
				popoverWidth, right = min(452, max(0, activeWidth-16)), ld.rightPush+activeInset+8
			}
			return popoverWidth, right
		}
		popoverRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
		popover := ui.Column().Key("quick find").Style(
			s.Position(s.Absolute), s.Top(14+paneHeaderOffset(a)),
			s.Right(func() s.Length { _, right := liveQuickFind(); return s.Px(right) }),
			s.Width(func() s.Length { pw, _ := liveQuickFind(); return s.Px(pw) }),
			s.ZIndex(20), s.Background(s.Palette.Background),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(popoverRadius), s.Overflow(s.Clip),
		).Label("ファイル内検索・置換").Role(ui.RoleGroup).Focusable().TabStop(false)
		applyThemeShadow(popover, a.palette.def.shadowPopover)
		popover.OnPointer(func(ui.PointerEvent) {})
		if !disabled {
			popover.OnShortcut(0, ui.KeyEscape, a.closeQuickFind)
		}
		popover.Children(func() {
			if a.continuous.open {
				a.continuousQuickFindView(disabled)
			} else {
				a.quickFindView(tab, disabled)
			}
		})
	})
	ui.Show(func() bool {
		_ = a.ui.modals.Get()
		return !disabled && (a.quickFindOpen || p.search.status == panelOpen)
	}, func() {
		moveFind := func(delta int) {
			if tab == nil || a.navigationDisabled() {
				return
			}
			search := &a.search
			if a.quickFindOpen && (!p.search.focusWithin || a.quickFind.focus || a.projectSearch.scope != searchDocument) {
				search = &a.quickFind
			}
			if search != &a.quickFind && a.projectSearch.scope != searchDocument {
				return
			}
			if a.continuous.open && search == &a.quickFind {
				a.moveContinuousQuickFind(delta)
				a.bumpModals()
			} else {
				search.move(tab, delta, search == &a.quickFind)
				if search == &a.quickFind {
					a.bumpModals()
				} else {
					search.bump()
				}
			}
		}
		ui.Shortcut(0, ui.KeyF3, func() { moveFind(1) })
		ui.Shortcut(ui.Shift, ui.KeyF3, func() { moveFind(-1) })
		ui.Shortcut(0, ui.KeyEscape, func() {
			if a.navigationDisabled() {
				return
			}
			if a.quickFindOpen {
				a.closeQuickFind()
			} else {
				a.hidePanel(&p.search, panelClosed)
			}
		})
	})
}

func (a *application) floatingPanel(panel *panelWindow, dock dockLayout, title, closeLabel string, initial ui.Rect,
	width, height float32, disabled bool, content func(ui.Element, float32)) {
	c := ui.Current()
	t, colors := c.Theme(), a.workspacePanelColors()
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
	liveFrame := func() ui.Rect {
		_ = a.ui.dock.Get()
		_ = a.panels.ensureDragSig().Get()
		w, h, liveDock, _ := a.currentStageSize()
		if isDocked && !(panel.dragging && panel.dragTornOff) {
			if dr, _, _, _, ok := liveDock.rectFor(panel, w, h); ok {
				panel.shown = dr
				return dr
			}
		}
		frame := panel.frame
		if frame.W == 0 {
			frame = initial
		}
		if panel.dragging {
			frame = panel.draft
		}
		r := fitPanel(frame, w, h)
		panel.shown = r
		return r
	}
	liveZ := func() int {
		_ = a.ui.dock.Get()
		_ = a.panels.ensureDragSig().Get()
		switch {
		case panel.dragging && (!panel.dragFromSnap || panel.dragTornOff):
			return 18
		case isDocked && dockPushed:
			return 1
		case isDocked:
			return 2
		default:
			return a.panels.zIndex(panel)
		}
	}
	panelRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
	dockCard := isDocked && dock.floatingCard
	dockRadius := max(a.palette.def.radiusCard, 0)
	boxAttrs := []s.Attr{
		s.Position(s.Absolute),
		s.Left(func() s.Length { return s.Px(liveFrame().X) }),
		s.Top(func() s.Length { return s.Px(liveFrame().Y) }),
		s.Width(func() s.Length { return s.Px(liveFrame().W) }),
		s.Height(func() s.Length { return s.Px(liveFrame().H) }),
		s.ZIndex(liveZ),
		s.Overflow(s.Clip),
	}
	if dockCard {
		boxAttrs = append(boxAttrs, s.Radius(dockRadius))
		if a.palette.cardBorderWidth > 0 {
			boxAttrs = append(boxAttrs, s.BorderWidth(a.palette.cardBorderWidth), s.BorderColor(s.Palette.Border))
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
		boxAttrs = append(boxAttrs, s.BorderColor(s.Palette.Border), s.BorderWidth(topB, rightB, bottomB, leftB), s.Radius(0))
	} else {
		boxAttrs = append(boxAttrs, s.BorderWidth(1), s.BorderColor(colors.border), s.Radius(panelRadius))
	}
	if a.palette.def.tui {
		boxAttrs = append(boxAttrs, s.BorderColor(s.Palette.Border), s.FocusWithin(s.BorderColor(s.Palette.Accent)))
	}
	tuiFrame := a.palette.def.tuiFrame
	if tuiFrame {
		// The frame is drawn inside, so the title can sit on its top line.
		boxAttrs = append(boxAttrs, s.BorderWidth(0), s.Padding(0, 1, 1, 1))
	}
	var applyAcrylic, applyLiquidGlass bool
	switch {
	case a.palette.backdrop && isDocked && dockPushed:
		// A docked sidebar beside the manuscript is a layer on the material.
		boxAttrs = append(boxAttrs, s.Background(a.palette.layer), s.BorderColor(a.palette.stroke))
		if !a.palette.fluent && dockCard {
			applyLiquidGlass = true
		}
	case a.palette.backdrop:
		// Over the manuscript, a panel is solid (in-app surface), so the text
		// under it never shows through.
		boxAttrs = append(boxAttrs, s.Background(s.Hex(a.palette.def.sidebarBg)))
	case a.palette.acrylicOn():
		applyAcrylic = true
		if dockCard || !isDocked {
			boxAttrs = append(boxAttrs, s.BorderColor(a.palette.rimColor()))
		}
	case a.palette.sidebarGrad != nil:
		boxAttrs = append(boxAttrs, ui.GradientFill(*a.palette.sidebarGrad))
	case a.palette.def.sidebarBg != "":
		boxAttrs = append(boxAttrs, s.Background(s.Hex(a.palette.def.sidebarBg)))
	default:
		boxAttrs = append(boxAttrs, s.Background(s.Palette.Background))
	}
	if a.palette.def.winUISurface() && panel == &a.panels.outline && dockCard && dockPushed {
		boxAttrs = append(boxAttrs, s.Background(s.Transparent), s.BorderColor(s.Transparent))
	}
	box := ui.Column().Key(panel).Style(boxAttrs...).
		Role(ui.RoleGroup).Label(title + "パネル").
		Focusable().TabStop(false)
	panel.motion.enter(box)
	if tuiFrame {
		box.Group()
	}
	if applyAcrylic {
		box.Material(a.palette.barMaterial())
	}
	if a.palette.def.glass {
		a.palette.glassSurface(box, 20)
	}
	if applyLiquidGlass {
		a.palette.liquidGlass(box, a.palette.def.radiusCard)
	}
	if a.palette.def.glass {
		shadow := s.BoxShadow{Y: 6, Blur: 24, Color: s.Hex("#14141c").Alpha(.085)}
		if a.palette.def.dark {
			shadow.Color = s.Hex("#000000").Alpha(.2)
		}
		if isDocked && dockPushed {
			shadow = s.BoxShadow{Y: 2, Blur: 12, Color: s.Hex("#14141c").Alpha(.065)}
		}
		box.Style(s.Shadow(shadow))
	} else if dockCard {
		if !dockPushed {
			applyThemeShadow(box, a.palette.def.shadowPopover)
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
	ui.Watch(box.FocusWithin, func(focused, _ bool) {
		if focused && !panel.focusWithin {
			a.panels.raise(panel)
			a.panels.bumpDrag()
		}
		panel.focusWithin = focused
	})
	if ref := a.referenceForPanel(panel); ref != nil && ref.isPDF() {
		// Keep an input target over the editor while page contents change.
		box.OnScroll(func(ui.ScrollEvent) bool { return true })
	}
	box.OnPointer(func(ui.PointerEvent) {})
	box.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			if a.panels.front() != panel {
				a.panels.raise(panel)
				a.panels.bumpDrag()
			}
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
			headerBackground = s.Hex(a.palette.def.sidebarBg)
		} else if t.Dark {
			headerBackground = s.Palette.Surface
		}
		if a.palette.def.winUIPreview {
			headerHeight, headerBackground, separator = 42, s.Transparent, 0
		}
		icon, heading, ink := "search", title, s.Palette.Text
		switch panel {
		default:
			if a.referenceForPanel(panel) != nil {
				icon = "file"
			}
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
		case &a.panels.textTemplates:
			icon = "textTemplate"
		}
		if panel == &a.panels.outline {
			headerHeight, headerBackground, separator = 35, s.Transparent, 0
		}
		if a.palette.defaultFolio && isDocked {
			headerBackground = s.Transparent
			if panel != &a.panels.outline {
				separator = 1
			}
		}
		if a.palette.sidebarGrad != nil && (dockCard || panel == &a.panels.outline) {
			headerBackground = s.Transparent
		}
		headerRightPad, headerLeftPad := float32(3), float32(0)
		if dockCard && dockRadius >= 12 {
			headerRightPad, headerLeftPad = 8, 4
		}
		chipBg := s.Hex(a.palette.def.sidebarBg)
		if tuiFrame {
			headerHeight, headerBackground, separator = 26, s.Transparent, 0
			ui.Box().Key("tui frame").Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(headerHeight/2), s.Bottom(0),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.GroupFocusWithin(s.BorderColor(s.Palette.Accent))).Role(ui.RoleNone).PassThrough(true)
			ui.Box().Key("tui focus line").Style(s.Position(s.Absolute), s.Left(3), s.Right(3), s.Top(headerHeight/2+3), s.Bottom(3),
				s.BorderWidth(1), s.BorderColor(s.Transparent), s.GroupFocusWithin(s.BorderColor(s.Palette.Accent))).Role(ui.RoleNone).PassThrough(true)
		}
		ui.Row().Style(s.Height(headerHeight), s.NoShrink(true), s.Padding(0, headerRightPad, 0, headerLeftPad), s.Gap(2), s.Align(s.Center), s.Background(headerBackground), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, separator, 0)).Children(func() {
			grip := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 3, 0, 9), s.Gap(7), s.Align(s.Center), s.Cursor(s.CursorGrab)).Label(title + "パネルを移動").KeepFocus().Disabled(disabled)
			grip.Focusable().ContextMenu(func(m *ui.Menu) { a.populateSnapMenu(m, panel) })
			grip.Children(func() {
				if tuiFrame {
					chip := ui.Row().Style(s.Height(20), s.Padding(0, 6), s.Gap(4), s.Align(s.Center), s.MinWidth(0), s.Shrink(1), s.Background(chipBg))
					if panel != &a.panels.outline {
						chip.Style(s.GroupFocusWithin(s.Background(s.Palette.Accent)))
					}
					chip.Children(func() {
						if panel == &a.panels.outline {
							a.filePanelScope(disabled)
							return
						}
						ui.Text(heading).Style(s.FontSize(a.palette.def.previewSize(12, 14)), s.TextColor(ink), s.GroupFocusWithin(s.TextColor(s.Palette.AccentText)), s.FontWeight(700), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
					})
					return
				}
				if panel == &a.panels.outline {
					a.filePanelScope(disabled)
					return
				}
				if pv := a.pluginViewForPanel(panel); pv != nil {
					if svg := a.pluginIconForManifest(pv.view.PluginID, pv.view.Icon); svg != nil {
						ui.Icon(svg).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(ink))
					} else {
						runes := []rune(pv.view.Title)
						ch := "P"
						if len(runes) > 0 {
							ch = string(runes[0])
						}
						ui.Text(ch).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(ink)).Role(ui.RoleNone)
					}
				} else {
					a.workspaceGlyph(icon, a.palette.def.previewSize(14, 16), ink)
				}
				ui.Text(heading).Style(s.FontSize(a.palette.def.previewSize(12, 14)), s.TextColor(ink), s.FontWeight(650), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			})
			a.panelGesture(panel, box, grip, initial, width, height, false, isDocked)
			buttons := ui.Row().Style(s.Height(s.Fill), s.Gap(2), s.Align(s.Center), s.NoShrink(true))
			if tuiFrame {
				buttons.Style(s.Height(22), s.Padding(0, 3), s.Background(chipBg))
			}
			buttons.Children(func() {
				if panel == &a.panels.ideas {
					a.workspaceIconButton("canvas", "Idea Board を開く", 25, 25, 4, disabled || a.project == nil, false).
						OnClick(a.openCanvas)
				}
				snapOpen := bindField(&panel.snapMenuOpen)
				snapBtn := a.workspaceIconButton("snap", title+"パネルを配置", 22, 25, 4, disabled, panel.snapMenuOpen).
					Expanded(snapOpen.Get)
				snapBtn.OnClick(func() { snapOpen.Set(!snapOpen.Peek()) })
				a.panelSnapPopover(panel, snapBtn, snapOpen, disabled)
				a.workspaceIconButton("minimize", title+"パネルを最小化", 25, 25, 4, disabled, false).
					OnClick(func() { a.hidePanel(panel, panelMinimized) })
				closeButton = a.workspaceIconButton("close", closeLabel, 25, 25, 4, disabled, false).
					OnClick(func() { a.hidePanel(panel, panelClosed) })
			})
		})
		content(closeButton, actual.H)
		if !isDocked {
			handle := ui.Box().Key("resize").Style(s.Position(s.Absolute), s.Right(0), s.Bottom(0), s.Width(18), s.Height(18), s.ZIndex(1), s.Cursor(s.CursorResizeNWSE)).
				Label(title + "パネルをリサイズ").KeepFocus().Disabled(disabled).
				Draw(func(p *ui.Painter, r ui.Rect) {
					x, y := r.X+r.W-3, r.Y+r.H-3
					var grip ui.Path
					grip.MoveTo(x-8, y).LineTo(x, y-8).MoveTo(x-4, y).LineTo(x, y-4)
					p.StrokePath(&grip, 1, s.Palette.TextMuted)
				})
			a.panelGesture(panel, box, handle, initial, width, height, true, false)
		}
	})
}

func (a *application) panelGesture(panel *panelWindow, box, handle ui.Element, initial ui.Rect, width, height float32, resize, isDocked bool) {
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
	var pressing bool
	var lastWin ui.Point
	var areaOriginX, areaOriginY float32
	handle.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			pressing = true
			lastWin = ev.Window
			bx, by := box.LocalToWindow(0, 0)
			areaOriginX = bx - panel.shown.X
			areaOriginY = by - panel.shown.Y
			a.panels.pointerX = ev.Window.X - areaOriginX
			a.panels.pointerY = ev.Window.Y - areaOriginY
			a.panels.hasPointer = true
		case ui.PointerMove:
			if !pressing {
				return
			}
			dx := ev.Window.X - lastWin.X
			dy := ev.Window.Y - lastWin.Y
			lastWin = ev.Window
			a.panels.pointerX = ev.Window.X - areaOriginX
			a.panels.pointerY = ev.Window.Y - areaOriginY
			a.panels.hasPointer = true
			if dx == 0 && dy == 0 {
				return
			}
			if !panel.dragging {
				panel.dragging = true
				panel.draft = panel.shown
				panel.dragFromSnap = isDocked
				panel.dragOrigSnap = panel.snap
				panel.dragTornOff = false
				panel.dragAccumX, panel.dragAccumY = 0, 0
				if !resize {
					a.panels.draggingPanel = panel
				}
			}
			stageW, stageH, _, _ := a.peekStageSize()
			if resize {
				draft := &panel.draft
				draft.W = max(min(minPanelWidth, stageW-draft.X), min(draft.W+dx, stageW-draft.X))
				draft.H = max(min(144, stageH-draft.Y), min(draft.H+dy, stageH-draft.Y))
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
						restore = fitPanel(restore, stageW, stageH)
						px := panel.shown.X + panel.shown.W*0.5 + panel.dragAccumX
						py := panel.shown.Y + 16 + panel.dragAccumY
						if a.panels.hasPointer {
							px, py = a.panels.pointerX, a.panels.pointerY
						}
						restore.X = max(0, min(px-restore.W*0.5, stageW-restore.W))
						restore.Y = max(0, min(py-16, stageH-restore.H))
						panel.draft = restore
					}
				} else {
					draft := &panel.draft
					draft.X = max(0, min(draft.X+dx, stageW-draft.W))
					draft.Y = max(0, min(draft.Y+dy, stageH-draft.H))
				}
				if !panel.dragFromSnap || panel.dragTornOff {
					if a.panels.hasPointer {
						a.panels.snapPreview = a.detectSnapZone(panel, a.panels.pointerX, a.panels.pointerY, stageW, stageH)
					} else {
						a.panels.snapPreview = snapNone
					}
				}
			}
			a.panels.bumpDrag()
		case ui.PointerRelease:
			if !pressing {
				return
			}
			pressing = false
			if !panel.dragging {
				return
			}
			stageW, stageH, _, _ := a.peekStageSize()
			if resize {
				panel.frame = fitPanel(panel.draft, stageW, stageH)
				clearDrag()
				a.bumpDock()
				return
			}
			if panel.dragFromSnap && !panel.dragTornOff {
				clearDrag()
				a.bumpDock()
				return
			}
			target := a.panels.snapPreview
			if a.panels.hasPointer {
				target = a.detectSnapZone(panel, a.panels.pointerX, a.panels.pointerY, stageW, stageH)
			}
			if target.isSnapped() {
				clearDrag()
				a.snapPanel(panel, target)
				return
			}
			frame := fitPanel(panel.draft, stageW, stageH)
			frame.X = snapPanelEdge(frame.X, stageW-frame.W)
			frame.Y = snapPanelEdge(frame.Y, stageH-frame.H)
			panel.snap = snapNone
			panel.frame = frame
			clearDrag()
			a.bumpDock()
		case ui.PointerCancel:
			if !pressing {
				return
			}
			pressing = false
			if panel.dragging && panel.dragFromSnap {
				panel.snap = panel.dragOrigSnap
			}
			clearDrag()
			a.bumpDock()
		}
	})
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
