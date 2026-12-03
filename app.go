package main

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
	"thennative/internal/notation"
	"thennative/internal/platform"
	"thennative/internal/plugin"
)

const defaultFontLabel = "標準の和文フォント"

const (
	topbarHeight           = 36
	tabbarHeight           = 35
	tabbarHoverStripHeight = 6
	taskbarHeight          = 24
	statusbarHeight        = 26
)

type writingSettings struct {
	family                              string
	headingFamily                       string
	customHeadingFont                   bool
	size, lineHeight                    float64
	verticalWidth, horizontalWidth      float64
	typewriterPosition                  float64
	horizontal, numbers                 bool
	typewriter, smoothTypewriter, guide bool
	paged, verticalPageFlow             bool
	// Then's display settings (storedStateModel defaults).
	showComments, colorizeQuotes         bool
	highlightLine, breakMarks, lineRules bool
	adjacentLinks                        bool
	// Then's manuscript paper (ManuscriptSettings, same defaults).
	countWhitespace, countCode bool // 文字数の集計 (both on in Then)
	manuscript                 bool
	msChars, msLines, msSize   float64
	msGrid, msBoundaries       bool
	// Then's canvas settings: new cards' writing mode and font.
	canvasVertical, canvasEditorFont bool
}

func defaultWritingSettings() writingSettings {
	return writingSettings{
		family: defaultFontLabel, headingFamily: "Noto Sans JP", size: 15, lineHeight: 1.82,
		verticalWidth: 75, horizontalWidth: 75, typewriterPosition: 46,
		typewriter: true, guide: true, showComments: true, adjacentLinks: true,
		msChars: 20, msLines: 20, msSize: 21, msGrid: true, msBoundaries: true,
		countWhitespace: true, countCode: true,
	}
}

type manuscriptTab struct {
	scope             string
	editor            *editor.Editor
	file              document.File
	settings          writingSettings
	zoom              float64
	saveError         string
	collapsedHeadings map[outlineHeadingKey]bool
	tree              treeTabInfo
	// Restart state (session.go).
	viewport           *viewportState
	fileID, fileIDPath string
	// untitledName names a recovered text that has no file (autosave.go).
	untitledName string
	save         tabSaveState
	count        tabCount
}

// tabCount keeps the status bar's count for one text and its options.
type tabCount struct {
	revision         uint64
	whitespace, code bool
	n                int
	valid            bool
}

// characters is Then's status bar count of the tab's body.
func (tab *manuscriptTab) characters(whitespace, code bool) int {
	c := &tab.count
	if !c.valid || c.revision != tab.editor.Revision() || c.whitespace != whitespace || c.code != code {
		*c = tabCount{tab.editor.Revision(), whitespace, code, notation.CountCharacters(tab.editor.CommittedText().String(), whitespace, code), true}
	}
	return c.n
}

func (tab *manuscriptTab) name() string {
	if tab.file.Path == "" {
		if tab.untitledName != "" {
			return tab.untitledName
		}
		return "名称未設定"
	}
	return filepath.Base(tab.file.Path)
}

func (tab *manuscriptTab) apply(s writingSettings, zoom float64) {
	applyEditorSettings(tab.editor, &tab.settings, &tab.zoom, s, zoom)
}

func applyEditorSettings(ed *editor.Editor, applied *writingSettings, appliedZoom *float64, s writingSettings, zoom float64) {
	if zoom <= 0 {
		zoom = 1
	}
	if *applied == s && *appliedZoom == zoom {
		return
	}
	*applied = s
	*appliedZoom = zoom
	family := s.family
	if family == defaultFontLabel {
		family = platform.DefaultFont()
	}
	measure := s.verticalWidth
	if s.horizontal {
		measure = s.horizontalWidth
	}
	size := s.size
	var manuscript *editor.Manuscript
	if s.manuscript {
		// The paper has its own font size.
		size = s.msSize
		manuscript = &editor.Manuscript{Chars: int(s.msChars), Lines: int(s.msLines), Grid: s.msGrid, Boundaries: s.msBoundaries}
	}
	headingFamily := family
	if s.customHeadingFont {
		headingFamily = cssFamily(s.headingFamily) + ", " + family
	}
	// UI zoom scales chrome via Context.SetZoom; divide editor font size and
	// block inset by zoom so the manuscript stays at its configured px size,
	// matching Then's --ui-font-scale which zooms only non-editor UI.
	ed.SetFonts(family, headingFamily, float32(size/zoom))
	ed.SetViewOptions(editor.ViewOptions{
		Horizontal: s.horizontal, LineNumbers: s.numbers, Typewriter: s.typewriter,
		SmoothTypewriter: s.smoothTypewriter,
		TypewriterGuide:  s.guide, LineHeight: float32(s.lineHeight),
		Measure: float32(measure / 100), TypewriterPosition: float32(s.typewriterPosition / 100),
		BlockInset: float32(48 / zoom), HideComments: !s.showComments, ColorizeQuotes: s.colorizeQuotes,
		HighlightLine: s.highlightLine, LineBreakMarks: s.breakMarks, LineRules: s.lineRules, Manuscript: manuscript,
		Paged: s.paged, VerticalPageFlow: s.verticalPageFlow,
	})
}

func (a *application) isNoteTab(tab *manuscriptTab) bool {
	return tab != nil && a.project.IsNote(tab.file.Path)
}

func (a *application) effectiveTabSettings(tab *manuscriptTab) writingSettings {
	s := a.settings
	if a.isNoteTab(tab) {
		s.horizontal, s.paged, s.manuscript = true, false, false
		s.typewriter, s.smoothTypewriter, s.guide = false, false, false
		s.adjacentLinks = false
	}
	return s
}

func (a *application) applyTabSettings(tab *manuscriptTab) {
	tab.apply(a.effectiveTabSettings(tab), a.uiScale())
}

type application struct {
	window                                      *mygo.Window
	postFileResult                              func(func())
	showOpenDialog                              func(mygo.OpenDialogOptions) ([]string, error)
	showSaveDialog                              func(mygo.SaveDialogOptions) (string, error)
	tabs                                        []*manuscriptTab
	active, saving, revealTab                   *manuscriptTab
	middlePressedTab                            *manuscriptTab
	scopeActive                                 map[string]*manuscriptTab
	closed                                      []document.File
	settings                                    writingSettings
	search, quickFind                           manuscriptSearch
	projectSearch                               projectSearchState
	replacement                                 projectReplacement
	outline                                     manuscriptOutline
	project                                     *document.Project
	libraryDisplayName                          string
	collapsedFolders                            map[string]bool
	treeData                                    *projectTreeData
	treeFilter                                  treeProgress
	collapsedFileOutlines                       map[string]bool
	treeHeadingCollapsed                        map[string]map[outlineHeadingKey]bool
	treeReference                               treeReference
	treeSelect                                  treeSelection
	selectedTreeHeadings                        []headingLocation
	ideas                                       ideaPane
	editorImages                                map[string]*editorImage
	focusedFolder                               string
	fileDialog                                  fileDialog
	panels                                      writingPanels
	fonts                                       []string
	theme                                       string
	uiFont                                      string
	startPageEditorFont                         bool
	uiFontScale                                 float64
	palette                                     writingPalette
	editorTheme                                 *ui.Theme
	windowChromeSynced                          bool
	lastWindowDark, lastCaptionDark             bool
	setWindowChrome                             func(darkApp, captionDark bool)
	themePickerOpen, returnToSettingsAfterTheme bool
	focusMode, focusNativeFullscreen            bool
	nativeFullscreen, restoreMaximized          bool
	setNativeFullscreen                         func(bool)
	quickFindOpen                               bool
	searchOptions                               document.SearchOptions
	settingsOpen, showPath                      bool
	settingsTab                                 int
	busy, allowClose                            bool
	status                                      string
	breadcrumb                                  breadcrumbState
	home                                        scopeHomeState
	corkboard                                   corkboardState
	continuous                                  continuousState
	session                                     sessionState

	// Split, autosave and recovery (split.go, autosave.go, recovery.go).
	split                            *documentSplit
	leftPaneWidth                    float64
	activePaneInset, activePaneWidth float32
	autosaveDelay                    time.Duration
	wake                             func(time.Duration)
	wakeAt                           time.Time
	recovery                         *recoveryArea
	recoveryItems                    []recoveryItem
	prompt                           choicePrompt
	overwriteToast                   *manuscriptTab

	// Checkpoints (checkpoint.go, checkpoint_view.go).
	checkpoints checkpointState
	toastAction *toastAction

	// Export studio (export_screen.go, export_pdf.go).
	exportStudio    *exportStudioState
	exportPDFRunner func(ctx context.Context, html string, widthMm, heightMm float64) ([]byte, error)
	writeClipboard  func(text string) error

	// Plugin API v1 host (plugins_host.go, plugins_runtime.go, plugins_modal.go).
	plugins pluginHostState

	// The auxiliary panels (properties_panel.go, scene_panel.go, proofread_panel.go),
	// and the work's progress as last read or written.
	propertiesPane propertiesState
	scenePane      sceneState
	proofread      proofreadState
	links          linkPanelState
	linkChoice     materialLinkChoice
	progress       *progressRecord
	// windowActive is the window's state in the last frame, for the reload
	// when it comes back to the front (refreshPortableState).
	windowActive, windowSeen bool

	// Startup portal, library setup and import (portal.go, appstate.go).
	statePath            string
	state                appState
	portal               *startupPortal
	setup                *librarySetup
	setupDismissed       bool
	libraryGate          bool
	choice               importChoice
	importResult         importResult
	helpOpen             bool
	templateDialog       templateDialogState
	tauriMigration       tauriMigrationState
	tauriStatePath       func() string
	tablePalette         tablePaletteState
	notation             notationDialogState
	tidy                 tidyDialogState
	toast                string
	clock                func() time.Time
	readProject          func(string) (*document.Project, error)
	importer             func(source, library string) (document.ImportReport, error)
	libraryCreator       func(parent, name string) (string, error)
	defaultLibraryParent func() string
	revealFolder         func(string)
}

func (a *application) view(c *ui.Context) {
	c.SetZoom(float32(a.uiScale()))
	colors := writingColorsForTheme(a.resolvedThemeID(c.Theme().Dark), a.uiFontFamily())
	a.palette = colors
	a.editorTheme = colors.editor
	c.SetTheme(colors.theme)
	theme := c.Theme()
	if !a.inWriteMode() {
		a.focusMode = false
	}
	a.syncNativeFullscreen()
	captionDark := colors.captionDark
	if a.focusMode && !a.nativeFullscreen {
		captionDark = colors.editorDark
	}
	a.syncWindowChrome(colors.def.dark, captionDark)
	if a.portalOpen() {
		if a.setup != nil {
			a.setupView(c)
		} else {
			a.portalView(c)
		}
		a.libraryDialogs(c)
		a.helpDialog(c)
		a.tauriMigrationDialog(c)
		a.promptDialog(c)
		return
	}
	a.trackEdits()
	a.noticeWindowFocus(c)
	a.updateLinkIndex()
	a.dropStaleSplit()
	a.shortcuts(c)
	root := ui.Column(c).Fill().Background(theme.Background)
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 2 {
			a.middlePressedTab = nil
		}
	})
	root.Children(func() {
		if a.focusMode && a.checkpoints.studio == nil {
			tab := a.active
			width, height := c.Size()
			ui.Column(c.Key("writing area")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() {
				switch {
				case a.continuous.open:
					a.continuousView(c, width)
				case tab != nil:
					a.documentPanes(c, tab, width)
				case a.project != nil:
					a.scopeHome(c, width, max(0, height))
				}
			})
			a.focusOverlay(c, colors)
			return
		}
		a.topbar(c)
		if a.exportStudio != nil {
			width, _ := c.Size()
			ui.Column(c.Key("export area")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() { a.exportStudioView(c, width) })
			a.statusbar(c, colors.status)
			return
		}
		if a.checkpoints.studio != nil {
			width, _ := c.Size()
			ui.Column(c.Key("checkpoint area")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() { a.checkpointStudioView(c, width) })
			a.statusbar(c, colors.status)
			return
		}
		if a.plugins.screenOpen && a.activePluginScreen() != nil {
			ui.Column(c.Key("plugin screen area")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() { a.pluginScreenView(c) })
			return
		}
		// The fixed Then shows the tabs in the write mode alone (App.tsx).
		showTabs := a.showDocumentTabs() && !a.home.canvas && !a.corkboard.open && !a.continuous.open
		hoverTabs := showTabs && a.documentTabsDisplayMode() == tabsDisplayHover
		tabsHeight := float32(0)
		switch {
		case showTabs && !hoverTabs:
			tabsHeight = tabbarHeight
			a.tabbar(c, colors.tabs, false)
			a.dropStaleSplit()
		case hoverTabs:
			tabsHeight = tabbarHoverStripHeight
			ui.Box(c.Key("tabbar hover spacer")).Height(tabbarHoverStripHeight).Shrink(0).FillWidth()
		}
		tab := a.active
		if tab != nil || a.project != nil {
			width, height := c.Size()
			height -= topbarHeight + tabsHeight + taskbarHeight + statusbarHeight
			ui.Column(c.Key("writing area")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() {
				if a.corkboard.open && a.project == nil {
					a.corkboard.open = false
				}
				if a.continuous.open && a.project == nil {
					a.closeContinuousMode()
				}
				switch {
				case a.corkboard.open:
					a.corkboardView(c, width)
				case a.continuous.open:
					a.continuousView(c, width)
				case a.home.canvas:
					a.canvasView(c)
				case colors.floatingCard && (tab != nil || a.project != nil):
					// Floating-card themes (Flat, Promise, Standard, Minimal, etc.):
					// 8px surround in --canvas-bg with the editor card rounded by
					// --radius-card and elevated by --card-float-shadow.
					cardRadius := colors.def.radiusCard
					cardBg := theme.Surface
					if colors.editor != nil {
						cardBg = colors.editor.Background
					}
					ui.Column(c.Key("workspace stage")).Grow(1).MinHeight(0).FillWidth().
						Padding(8).Background(colors.canvasBg).Children(func() {
						cardShell := ui.Column(c.Key("editor card shadow")).Grow(1).MinHeight(0).FillWidth().
							Radius(cardRadius).Background(cardBg)
						applyThemeShadow(cardShell, colors.def.shadowCard)
						if colors.cardBorderWidth > 0 {
							cardShell.Border(colors.cardBorderWidth, theme.Border)
						}
						cardShell.Children(func() {
							ui.Column(c.Key("editor card")).Grow(1).MinHeight(0).FillWidth().
								Radius(cardRadius).Clip().Children(func() {
								if tab != nil {
									a.documentPanes(c, tab, max(0, width-16))
								} else if a.project != nil {
									a.scopeHome(c, max(0, width-16), max(0, height-16))
								}
							})
						})
					})
				case tab != nil:
					a.documentPanes(c, tab, width)
				case a.project != nil:
					a.scopeHome(c, width, max(0, height))
				}
				a.panelLayer(c, a.currentEditingTab(), width, max(0, height))
			})
		}
		a.panelTaskbar(c)
		a.statusbar(c, colors.status)
		if hoverTabs {
			a.hoverTabbar(c, colors.tabs)
		}
	})
	a.settingsView(c)
	a.themePickerView(c)
	a.projectReplaceDialogs(c)
	a.ideasDialogs(c)
	a.libraryDialogs(c)
	a.helpDialog(c)
	a.fileDialogs(c)
	a.templateDialogView(c)
	a.scopeDialogs(c)
	a.checkpointDetailsDialog(c)
	a.materialLinkDialog(c)
	a.tablePaletteView(c)
	a.notationDialog(c)
	a.tidyDialog(c)
	a.pluginModalOverlay(c)
	a.pluginManagerModal(c)
	a.tauriMigrationDialog(c)
	a.promptDialog(c)
	for _, tab := range a.allTrackedTabs() {
		if notice := tab.editor.TakeNotice(); notice != "" {
			a.showToast(notice)
		}
	}
	a.takeNotationRequests()
	a.takeTidyRequests()
	a.trackEdits() // edits made by this frame's dialogs wait too
	a.syncPluginHost()
	a.runAutosaves()
	a.finishOverwriteToast()
	a.syncSession()
}

func (a *application) shortcuts(c *ui.Context) {
	newTab := c.Shortcut(ui.Cmd, ui.KeyN)
	open := c.Shortcut(ui.Cmd, ui.KeyO)
	save := c.Shortcut(ui.Cmd, ui.KeyS)
	checkpoint := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyS)
	closeTab := c.Shortcut(ui.Cmd, ui.KeyW)
	next := c.Shortcut(ui.Ctrl, ui.KeyTab)
	previous := c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab)
	nextPage := c.Shortcut(ui.Ctrl, ui.KeyPageDown)
	previousPage := c.Shortcut(ui.Ctrl, ui.KeyPageUp)
	nextManuscript := c.Shortcut(ui.Alt, ui.KeyPageDown)
	previousManuscript := c.Shortcut(ui.Alt, ui.KeyPageUp)
	reopen := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyT)
	find := c.Shortcut(ui.Cmd, ui.KeyF)
	outline := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyO)
	comments := c.Shortcut(ui.Cmd|ui.Shift, ui.KeySlash)
	palette := c.Shortcut(ui.Cmd, ui.KeyP)
	quickIdea := c.Shortcut(ui.Cmd|ui.Alt, ui.KeyI)
	ideaBoard := c.Shortcut(ui.Cmd|ui.Alt, ui.KeyB)
	if a.tablePalette.open || a.tablePalette.insert || a.notation.open || a.tidy.open || a.ideas.quick || a.ideas.noteOpen {
		return
	}
	if a.busy || a.prompt.open || a.linkChoice.open || a.settingsOpen || a.themePickerOpen || a.helpOpen || a.templateDialog.open || a.replacement.detailsOpen || a.choice.open || a.importResult.open || a.fileDialog.open || a.home.work.open || a.home.createOpen || a.checkpoints.edit != nil ||
		a.checkpoints.studio != nil && a.checkpoints.studio.confirm != nil ||
		a.exportStudio != nil && a.exportStudio.busy ||
		a.plugins.managerOpen || a.activePluginModal() != nil || a.tauriMigration.open {
		return
	}
	if a.focusMode && !a.quickFindOpen && c.Shortcut(0, ui.KeyEscape) {
		a.leaveFocusMode()
		return
	}
	switch {
	case quickIdea:
		a.openQuickIdea()
	case ideaBoard:
		if a.project != nil && !a.activeComposing() {
			a.openCanvas()
		}
	case palette:
		a.openTablePalette()
	case comments:
		// Ctrl/⌘+Shift+/: show or fold comment lines (Then's showComments).
		a.settings.showComments = !a.settings.showComments
	case checkpoint:
		// Ctrl/⌘+Shift+S: the current state as a checkpoint, from any screen.
		a.quickCheckpoint()
	case newTab:
		a.newDocument()
	case open:
		a.open()
	case save:
		a.save(false)
	case closeTab:
		a.closeTab(a.active)
	case next || nextPage:
		a.cycleTabs(1)
	case previous || previousPage:
		a.cycleTabs(-1)
	case nextManuscript:
		a.openAdjacentManuscriptStep(1)
	case previousManuscript:
		a.openAdjacentManuscriptStep(-1)
	case reopen:
		a.reopenTab()
	case find:
		a.openQuickFind()
	case outline:
		a.toggleOutline()
	default:
		// Built-in shortcuts take priority; unmatched shortcuts dispatch to plugin commands.
		for _, rc := range a.plugins.commands {
			if rc.cmd.Keybinding == "" {
				continue
			}
			if mods, key, ok := plugin.ParseKeybinding(rc.cmd.Keybinding); ok && c.Shortcut(mods, key) {
				a.executePluginCommand(rc.cmd.PluginID, rc.cmd.ID)
				break
			}
		}
	}
}

func (a *application) topbar(c *ui.Context) {
	t := c.Theme()
	title := c.TitleBar()
	pal := a.palette
	drawRow := func() {
		row := ui.Row(c).Height(topbarHeight).Shrink(0).Padding(0, title.Right+10, 0, title.Left+8).Gap(8).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).AlignItems(ui.Center)
		if pal.topbarGrad != nil {
			row.LinearGradient(*pal.topbarGrad)
		} else {
			row.Background(pal.topbarBg)
		}
		row.Children(func() {
			chromeButton(c, "menu", "ファイルメニュー", 24, 24, a.busy).
				PopoverMenuButton(a.fileMenu)
			a.breadcrumbs(c, title.Left+title.Right)
			direction, label := "vertical", "横書きに切り替え"
			if a.settings.horizontal {
				direction, label = "horizontal", "縦書きに切り替え"
			}
			if a.inWriteMode() {
				focusLabel := "エディタをフルスクリーン表示"
				if a.focusNativeFullscreen {
					focusLabel = "エディタを完全フルスクリーン表示"
				}
				if chromeButton(c, "fullscreen", focusLabel, 24, 24, a.busy).Clicked() {
					a.toggleFocusMode()
				}
			}
			if a.project != nil && a.checkpoints.studio == nil && a.exportStudio == nil {
				chromeButton(c, "checkpointAdd", "今の状態を保存点にする（Ctrl+Shift+S）", 24, 24, a.busy).OnClick(a.quickCheckpoint)
			}
			isNote := a.isNoteTab(a.currentEditingTab())
			if isNote {
				direction, label = "horizontal", "ノートは横書きで表示"
			}
			if chromeButton(c, direction, label, 24, 24, a.busy || isNote).Clicked() {
				a.settings.horizontal = !a.settings.horizontal
				a.focusManuscript()
			}
			if chromeButton(c, "theme", "テーマを選択", 24, 24, a.busy).Clicked() {
				a.openThemePicker(false)
			}
			settings := chromeButton(c, "settings", "設定", 24, 24, a.busy)
			if settings.Clicked() {
				a.openSettings()
			}
			a.topbarModeSwitcher(c)
		})
	}
	if pal.topbar != nil {
		ui.Themed(c, pal.topbar).FillWidth().Shrink(0).Children(drawRow)
		return
	}
	drawRow()
}

func (a *application) fileMenu(m *ui.Menu) {
	if m.Item("新規ファイル").Shortcut(ui.Cmd, ui.KeyN).Chosen() {
		a.newDocument()
	}
	if m.Item("ファイルを開く").Shortcut(ui.Cmd, ui.KeyO).Chosen() {
		a.open()
	}
	if m.Item("フォルダを開く").Chosen() {
		a.openProject()
	}
	m.Separator()
	if m.Item("保存").Shortcut(ui.Cmd, ui.KeyS).Chosen() {
		a.save(false)
	}
	if m.Item("別名で保存").Chosen() {
		a.save(true)
	}
	m.Separator()
	if m.Item("テンプレートに登録").Disabled(!a.canRegisterTemplate()).Chosen() {
		a.openTemplateDialog()
	}
	if m.Item("原稿を整える").Disabled(!a.canTidyManuscript()).Chosen() {
		a.openTidyFromMenu()
	}
	if m.Item("エクスポート").Chosen() {
		a.openExportStudio()
	}
	m.Separator()
	if m.Item("ヘルプ").Chosen() {
		a.openHelp()
	}
	m.Separator()
	// Tauri offers these in the command palette and the mode switcher.
	if m.Item("今の状態を保存点にする").Shortcut(ui.Cmd|ui.Shift, ui.KeyS).Disabled(a.project == nil).Chosen() {
		a.quickCheckpoint()
	}
	if m.Item("チェックポイントを開く").Disabled(a.project == nil).Chosen() {
		a.openCheckpointStudio("")
	}
}

func (a *application) hoverTabbar(c *ui.Context, background ui.Color) {
	// Then's documentTabsHoverZone: a 6 DIP trigger strip expands into the full
	// 35 DIP tab bar overlaid over the top of the writing area while hovered or
	// focused, staying beneath modals.
	zone := ui.Box(c.Key("tabbar hover zone")).Absolute().Top(topbarHeight).Left(0).Right(0).ZIndex(20)
	blocked := a.navigationDisabled() || a.tablePalette.open || a.tablePalette.insert ||
		a.notation.open || a.tidy.open || a.prompt.open || a.themePickerOpen || a.tauriMigration.open
	open := !blocked && (zone.Hovered() || zone.FocusWithin())
	if !open {
		zone.Height(tabbarHoverStripHeight)
		return
	}
	zone.Height(tabbarHeight).Children(func() {
		a.tabbar(c, background, true)
	})
}

func (a *application) tabbar(c *ui.Context, background ui.Color, overlay bool) {
	t := c.Theme()
	reveal := a.revealTab
	a.revealTab = nil
	var closeTab *manuscriptTab
	row := ui.Row(c).Height(tabbarHeight).FillWidth().Shrink(0).Background(background).
		BorderColor(t.Border).BorderWidth(0, 0, 1, 0).AlignItems(ui.Center)
	if overlay {
		row.Shadow(0, 8, 18, 0, ui.Hex("#000000").Alpha(.18))
	}
	row.Children(func() {
		visible := a.visibleTabs()
		if len(visible) == 0 {
			ui.Text(c, "開いている文書はありません").FontSize(12).TextColor(t.TextMuted).Padding(0, 14)
		}
		ui.ScrollHorizontal(c).Grow(1).MinWidth(0).FillHeight().ScrollbarAxes(false, false).Children(func() {
			ui.Row(c).Height(34).Padding(0, 4).Children(func() {
				for _, tab := range visible {
					active := tab == a.active
					bar := ui.Column(c).Key(tab).Width(210).Height(34).Shrink(0).
						BorderColor(t.Border).BorderWidth(0, 1, 0, 0).Clip()
					ink := t.TextMuted
					switch {
					case active:
						bar.Background(t.Background)
						ink = t.Text
					case bar.Hovered():
						bar.Background(t.SurfaceHover)
					}
					if tab == reveal {
						bar.ScrollIntoView()
					}
					bar.ObserveInput(func(ev ui.InputEvent) {
						if ev.Button != 2 {
							return
						}
						switch ev.Kind {
						case ui.InputPointerDown:
							if !a.busy {
								a.middlePressedTab = tab
							}
						case ui.InputPointerUp:
							pressed := a.middlePressedTab
							a.middlePressedTab = nil
							if pressed == tab && !ev.Canceled {
								a.closeTab(tab)
							}
						}
					})
					bar.Children(func() {
						ui.Row(c).Grow(1).MinHeight(0).Padding(0, 3, 0, 0).AlignItems(ui.Center).Children(func() {
							name := tab.name()
							selectButton := ui.ButtonBase(c).Role(ui.RoleTab).AccessSelected(active).Label(name).
								Grow(1).Shrink(1).MinWidth(0).FillHeight().Padding(0, 3, 0, 10).
								Gap(8).AlignItems(ui.Center).Justify(ui.Start).FocusRingOffset(-2).
								Tooltip(name).Disabled(a.busy).Clip()
							selectButton.Children(func() {
								panelIcon(c, "file", 14, ink)
								ui.Text(c, name).FontSize(12).FontWeight(650).TextColor(ink).
									Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
								if tab.editor.Dirty() || tab.saveError != "" {
									dot := t.Warning
									if tab.saveError != "" {
										dot = t.Danger
									}
									ui.Box(c).Size(6, 6).Shrink(0).Radius(3).Background(dot)
								}
							})
							if selectButton.Clicked() {
								a.selectTab(tab)
							}
							closeButton := chromeButton(c, "×", name+"を閉じる", 22, 22, a.busy)
							if !active && !bar.Hovered() && !closeButton.Focused() {
								closeButton.Opacity(0)
							}
							if closeButton.Clicked() {
								closeTab = tab
							}
						})
					})
					if active {
						accent := t.Accent
						bar.Draw(func(p *ui.Painter, r ui.Rect) {
							p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, accent, 0)
						})
					}
					bar.ContextMenu(func(m *ui.Menu) {
						hasSplitMenu := false
						if a.canSplit(tab) {
							hasSplitMenu = true
							label := "隣のペインで開く"
							if tab == a.active {
								label = "左右に分割"
							}
							if m.Item(label).Disabled(a.busy).Chosen() {
								a.openTabBeside(tab)
							}
						}
						if !a.blankUntitled(tab) {
							hasSplitMenu = true
							if tab == a.active && a.sameFileSplit() {
								if m.Item("分割表示を解除").Disabled(a.busy).Chosen() {
									a.closeDocumentSplit()
								}
							} else if m.Item("同じファイルを並べて表示").Disabled(a.busy).Chosen() {
								a.openSameFileSplit(tab)
							}
						}
						if hasSplitMenu {
							m.Separator()
						}
						if m.Item("閉じる").Shortcut(ui.Cmd, ui.KeyW).Disabled(a.busy).Chosen() {
							closeTab = tab
						}
						if m.Item("閉じたタブを開き直す").Shortcut(ui.Cmd|ui.Shift, ui.KeyT).
							Disabled(a.busy || len(a.closed) == 0).Chosen() {
							a.reopenTab()
						}
					})
				}
			})
		})
		if chromeButton(c, "plus", "新しいタブ", 34, 26, a.busy).Clicked() {
			a.addTab("", document.File{})
		}
	})
	if closeTab != nil {
		a.closeTab(closeTab)
	}
}

func (a *application) screenModeLabel() string {
	switch {
	case a.exportStudio != nil:
		return "書き出し"
	case a.checkpoints.studio != nil:
		return "チェックポイント"
	case a.plugins.screenOpen:
		if sc := a.activePluginScreen(); sc != nil {
			return sc.screen.Title
		}
		return "本文"
	case a.continuous.open:
		return "連続編集"
	case a.corkboard.open:
		return "コルクボード"
	case a.home.canvas:
		return "キャンバス"
	default:
		return "本文"
	}
}

func (a *application) screenModeIcon() string {
	switch {
	case a.exportStudio != nil:
		return "export"
	case a.checkpoints.studio != nil:
		return "history"
	case a.continuous.open:
		return "continuous"
	case a.corkboard.open:
		return "corkboard"
	case a.home.canvas:
		return "canvas"
	default:
		return "write"
	}
}

func (a *application) modeMenu(m *ui.Menu) {
	isWrite := a.checkpoints.studio == nil && a.exportStudio == nil && !a.home.canvas && !a.corkboard.open && !a.continuous.open && !a.plugins.screenOpen
	if m.Item("本文").Radio(isWrite).Chosen() {
		a.commitCorkboardEdit()
		a.closeContinuousMode()
		a.checkpoints.studio = nil
		a.closeExportStudio()
		a.closePluginScreen()
		a.home.canvas = false
		a.corkboard.open = false
		a.focusManuscript()
	}
	if a.project != nil {
		if m.Item("連続編集").Radio(a.continuous.open).Chosen() {
			a.openContinuousMode("")
		}
		if m.Item("コルクボード").Radio(a.corkboard.open).Chosen() {
			a.closeContinuousMode()
			a.closePluginScreen()
			a.openCorkboard()
		}
	}
	if m.Item("キャンバス").Radio(a.home.canvas).Disabled(a.project == nil).Chosen() {
		a.commitCorkboardEdit()
		a.closeContinuousMode()
		a.checkpoints.studio = nil
		a.closeExportStudio()
		a.closePluginScreen()
		a.corkboard.open = false
		a.openCanvas()
	}
	if m.Item("書き出し").Radio(a.exportStudio != nil).Chosen() {
		a.closeContinuousMode()
		a.openExportStudio()
	}
	if m.Item("チェックポイント").Radio(a.checkpoints.studio != nil).Disabled(a.project == nil).Chosen() {
		a.commitCorkboardEdit()
		a.closeContinuousMode()
		a.closePluginScreen()
		a.home.canvas = false
		a.corkboard.open = false
		a.openCheckpointStudio("")
	}
	for _, rs := range a.plugins.screens {
		screen := rs.screen
		if a.pluginIconForManifest(screen.PluginID, screen.Icon) == nil {
			continue
		}
		screenKey := screen.PluginID + ":" + screen.ID
		if m.Item(screen.Title).Radio(a.plugins.screenOpen && a.plugins.activeScreenKey == screenKey).Chosen() {
			a.closeContinuousMode()
			a.openPluginScreen(screenKey)
		}
	}
}

func (a *application) topbarModeSwitcher(c *ui.Context) {
	// Matches Then 6b8766b's .modeMenuButton in workspaceModes.css.
	base := a.palette.theme
	if base == nil {
		base = c.Theme()
	}
	modeLabel := a.screenModeLabel()
	btn := ui.ButtonBase(c.Key("topbar mode switcher")).Role(ui.RoleButton).
		Label("画面モード："+modeLabel).Tooltip("画面モードを切り替え").
		Height(26).MaxWidth(180).Shrink(0).Padding(0, 6, 0, 8).Gap(6).
		Radius(6).BorderColor(base.Border).BorderWidth(1).
		AlignItems(ui.Center).FocusRingOffset(-2).Disabled(a.busy)
	if btn.Hovered() || btn.Pressed() {
		btn.Background(base.SurfaceHover)
	} else {
		btn.Background(base.Surface.Alpha(.72))
	}
	ink := base.Text
	btn.Children(func() {
		var icon *ui.SVG
		if a.plugins.screenOpen {
			if sc := a.activePluginScreen(); sc != nil {
				icon = a.pluginIconForManifest(sc.screen.PluginID, sc.screen.Icon)
			}
		}
		if icon == nil {
			icon = writingIcons[a.screenModeIcon()]
		}
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15).Shrink(0).TextColor(ink)
		}
		ui.Text(c, modeLabel).FontSize(12).TextColor(ink).
			Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").Role(ui.RoleNone)
		if chevron := writingIcons["chevronDown"]; chevron != nil {
			ui.Icon(c, chevron).Size(12, 12).Shrink(0).TextColor(ink)
		}
	})
	btn.PopoverMenuButton(a.modeMenu)
}

func (a *application) statusbar(c *ui.Context, background ui.Color) {
	tab := a.currentEditingTab()
	t := c.Theme()
	ui.Row(c).Height(statusbarHeight).Shrink(0).Padding(0, 14).Gap(8).Background(background).
		BorderColor(t.Border).BorderWidth(1, 0, 0, 0).AlignItems(ui.Center).Children(func() {
		if tab == nil {
			ui.Text(c, a.status).FontSize(11).TextColor(t.TextMuted).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
			a.checkpointStatus(c)
			ui.Box(c).Grow(1)
			if len(a.plugins.statusItems) > 0 {
				a.pluginStatusItemsView(c)
				ui.Box(c).Grow(1)
			}
			ui.Text(c, "0文字").FontSize(11).TextColor(t.TextMuted).Shrink(0)
			return
		}
		state, icon, color := "保存済み", "✓", t.Success
		switch {
		case a.saving == tab || tab.save.autosaving:
			state, icon, color = "保存中", "↻", t.Warning
		case tab.saveError != "":
			state, icon, color = "保存失敗", "!", t.Danger
		case tab.editor.Dirty() || tab.file.Path == "":
			state, icon, color = "未保存", "↻", t.Warning
		}
		ui.Text(c, icon).FontSize(12).TextColor(color).Width(12).Shrink(0).Role(ui.RoleNone)
		ui.Text(c, state).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		if a.showPath {
			path := tab.file.Path
			if path == "" {
				path = "保存先未指定"
			}
			ui.Text(c, path).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").
				Tooltip(path).MaxWidth(250).MinWidth(0).Shrink(1)
		}
		message := a.status
		if tab.saveError != "" {
			message = tab.saveError
		}
		if message != "" {
			ink := t.TextMuted
			if tab.saveError != "" {
				ink = t.Danger
			}
			ui.Text(c, message).FontSize(11).TextColor(ink).SingleLine().
				Ellipsis("…").Tooltip(message).Shrink(1).MinWidth(0)
		}
		a.checkpointStatus(c)
		ui.Box(c).Grow(1)
		if len(a.plugins.statusItems) > 0 {
			a.pluginStatusItemsView(c)
			ui.Box(c).Grow(1)
		}
		s := a.settings
		curCount := tab.characters(s.countWhitespace, s.countCode)
		length := strconv.Itoa(curCount)
		if a.continuous.open {
			totalCount := a.continuousTotalCharacters()
			length = formatCount(curCount) + " / " + formatCount(totalCount)
		}
		if tab.editor.SelectedLength() > 0 {
			length = strconv.Itoa(notation.CountSelection(tab.editor.SelectedText(), s.countWhitespace)) + " / " + length
		}
		if a.continuous.open && a.settings.paged && a.continuous.view != nil {
			curPage, totalPages := a.continuous.view.PageSummary()
			ui.Text(c, fmt.Sprintf("%d / %dページ", curPage, totalPages)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		}
		if s := tab.settings; s.manuscript && s.msLines > 0 {
			// Then's ManuscriptStatus: sheets from the laid-out lines, one
			// decimal truncated.
			lines, per := tab.editor.Lines(), int(s.msLines)
			full, used := lines/per, lines%per
			sheets := math.Floor((float64(full)+float64(used)/float64(per))*10) / 10
			ui.Text(c, fmt.Sprintf("原稿用紙 %.1f枚", sheets)).FontSize(11).TextColor(t.TextMuted).Shrink(0).
				Tooltip(fmt.Sprintf("%d枚と%d行（1枚%d行）", full, used, per))
		}
		ui.Text(c, length+"文字").FontSize(11).TextColor(t.TextMuted).Shrink(0)
	})
}

func (a *application) cycleTabs(delta int) {
	tabs := a.visibleTabs()
	if len(tabs) > 1 {
		index := max(0, slices.Index(tabs, a.active))
		a.selectTab(tabs[(index+delta+len(tabs))%len(tabs)])
	}
}

func formatCount(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
