package main

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"thennative/internal/menuui"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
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
	breadcrumbBarHeight    = 28
	workspaceFooterHeight  = 32
	statusbarHeight        = 26
)

type writingSettings struct {
	paperMode                           bool
	paper                               paperSettings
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
	// Sidenote mode displays footnote definitions in an adjacent gutter.
	sidenoteMode                  bool
	sidenoteWidth, sidenoteHeight float64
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
		paper:  defaultPaperSettings(),
		family: defaultFontLabel, headingFamily: "Noto Sans JP", size: 15, lineHeight: 1.82,
		verticalWidth: 75, horizontalWidth: 75, typewriterPosition: 46,
		typewriter: true, guide: true, showComments: true, adjacentLinks: true,
		sidenoteWidth: float64(editor.DefaultSidenoteWidth), sidenoteHeight: float64(editor.DefaultSidenoteHeight),
		msChars: 20, msLines: 20, msSize: 21, msGrid: true, msBoundaries: true,
		countWhitespace: true, countCode: true,
	}
}

type manuscriptTab struct {
	panelOnly         bool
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
	var paper editor.Paper
	if s.paperMode && s.paged {
		paper = s.paper.layout(zoom)
		size = float64(paper.FontSize*paper.Scale) * zoom
	} else if s.manuscript {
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
		Paged: s.paged, Paper: paper, VerticalPageFlow: s.verticalPageFlow || paper.Scale > 0,
		SidenoteMode:   s.sidenoteMode,
		SidenoteWidth:  float32(s.sidenoteWidth / zoom),
		SidenoteHeight: float32(s.sidenoteHeight / zoom),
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
	ui                        appSignals
	window                    *mygo.Window
	postFileResult            func(func())
	showOpenDialog            func(mygo.OpenDialogOptions) ([]string, error)
	showSaveDialog            func(mygo.SaveDialogOptions) (string, error)
	tabs                      []*manuscriptTab
	active, saving, revealTab *manuscriptTab
	middlePressedTab          *manuscriptTab
	// tabScroll is the document tab strip's horizontal scroll; tabWheelTo is
	// where wheel notches on their way take it (Then's DocumentTabs wheel).
	tabScroll                       *ui.ScrollState
	treeScroll                      *ui.ScrollState
	scrollStates                    map[string]*ui.ScrollState
	tabWheelTo                      float32
	scopeActive                     map[string]*manuscriptTab
	closed                          []document.File
	settings                        writingSettings
	search, quickFind               manuscriptSearch
	projectSearch                   projectSearchState
	replacement                     projectReplacement
	outline                         manuscriptOutline
	project                         *document.Project
	libraryDisplayName              string
	collapsedFolders                map[string]bool
	folderMotion                    *folderMotion
	treeData                        *projectTreeData
	treeFilter                      treeProgress
	collapsedFileOutlines           map[string]bool
	treeHeadingCollapsed            map[string]map[outlineHeadingKey]bool
	references                      []*treeReference
	treeSelect                      treeSelection
	selectedTreeHeadings            []headingLocation
	ideas                           ideaPane
	editorImages                    map[string]*editorImage
	focusedFolder                   string
	fileDialog                      fileDialog
	panels                          writingPanels
	fonts                           []string
	theme                           string
	uiFont                          string
	startPageEditorFont             bool
	uiFontScale                     float64
	palette                         writingPalette
	editorTheme                     *ui.Theme
	windowChromeSynced              bool
	lastWindowDark, lastCaptionDark bool
	setWindowChrome                 func(darkApp, captionDark bool)
	// setWindowMaterial stands in for the window's SetVibrancy in tests;
	// testBackdrop has the view draw as though the OS showed the material.
	setWindowMaterial                           func(material string)
	testBackdrop                                bool
	windowMaterialSynced                        bool
	lastWindowMaterial                          string
	themePickerOpen, returnToSettingsAfterTheme bool
	themePickerScroll                           *ui.ScrollState
	gallery                                     themeGallery
	themeFavorites, themeRecent                 []string
	focusMode, focusNativeFullscreen            bool
	nativeFullscreen, restoreMaximized          bool
	setNativeFullscreen                         func(bool)
	quickFindOpen                               bool
	searchOptions                               document.SearchOptions
	settingsOpen, showPath                      bool
	settingsQuery                               string
	settingsHidden                              map[string]bool // rows the settings search leaves out
	updateCheck                                 updateCheck
	settingsTab                                 int
	busy, allowClose                            bool
	status                                      string
	showTitleTabs                               bool
	sheetMotion                                 motionTime
	titleMotion                                 motionTime
	tabMotion                                   *tabMotion
	toastMotion                                 toastMotion
	headingMotion                               *headingMotion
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
	textTemplates        textTemplateState
	tauriMigration       tauriMigrationState
	tauriStatePath       func() string
	tablePalette         tablePaletteState
	recentCommands       []string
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

type appShellKey struct {
	portal           bool
	setup            bool
	focusMode        bool
	exportStudio     bool
	checkpointStudio bool
	pluginScreen     bool
	pluginScreenKey  string
	backdrop         bool
	acrylic          bool
}

type centerStageKey struct {
	mode            uint8 // 0=none, 1=corkboard, 2=continuous, 3=canvas, 4=document, 5=scopeHome
	tab             *manuscriptTab
	beside          *manuscriptTab
	sectionEdit     *corkSectionEditor
	sameFileSplit   bool
	activeRight     bool
	floatingCard    bool
	fluentWorkspace bool
	backdrop        bool
	acrylic         bool
	cardRadius      float32
	cardBorderW     float32
	themeID         string
}

type statusDetailsKey struct {
	hasTab         bool
	showPath       bool
	path           string
	message        string
	msgDanger      bool
	hasCheckpoints bool
	pluginItems    int
}

func (a *application) syncAppearance(c *ui.Context, updatePalette bool) {
	c.SetZoom(float32(a.uiScale()))
	if updatePalette {
		var colors writingPalette
		if a.theme == "" || a.theme == "システム" {
			lightColors := writingColorsForTheme("default", a.uiFontFamily())
			darkColors := writingColorsForTheme("dark", a.uiFontFamily())
			c.SetThemes(lightColors.theme, darkColors.theme)
			if c.Theme().Dark {
				colors = darkColors
			} else {
				colors = lightColors
			}
		} else {
			colors = writingColorsForTheme(a.resolvedThemeID(c.Theme().Dark), a.uiFontFamily())
			c.SetTheme(colors.theme)
		}
		a.syncWindowMaterial(colors.def.material)
		colors.applyBackdrop(c.Vibrancy().Peek() || a.testBackdrop)
		a.palette = colors
		a.editorTheme = colors.editor
		if colors.backdrop {
			c.Root().Style(style.Background(style.Transparent))
		} else {
			c.Root().Style(style.Background(style.Palette.Background))
		}
	}

	if !a.inWriteMode() {
		a.focusMode = false
	}
	a.syncNativeFullscreen()
	captionDark := a.palette.captionDark
	if a.focusMode && !a.nativeFullscreen {
		captionDark = a.palette.editorDark
	}
	if a.portalOpen() {
		// The portal has its own header, light or dark with the app.
		captionDark = a.palette.def.dark
	}
	a.syncWindowChrome(a.palette.def.dark, captionDark)
	if !a.portalOpen() {
		a.applyAllEditorSettings()
		a.trackEdits()
		a.updateLinkIndex()
		a.dropStaleSplit()
		a.syncPluginHost()
		a.runAutosaves()
		a.finishOverwriteToast()
		a.syncSession()
	}
}

func (a *application) showTabsInWriteMode() (showTabs, hoverTabs bool, tabsHeight float32) {
	showTabs = a.showDocumentTabs() && !a.home.canvas && !a.corkboard.open && !a.continuous.open
	hoverTabs = showTabs && a.documentTabsDisplayMode() == tabsDisplayHover
	switch {
	case showTabs && !hoverTabs:
		tabsHeight = a.documentTabsHeight()
	case hoverTabs:
		tabsHeight = tabbarHoverStripHeight
	}
	return showTabs, hoverTabs, tabsHeight
}

func (a *application) stageSizeFor(sz ui.Size) (width, areaHeight float32, dock dockLayout, centerWidth float32) {
	showTabs, hoverTabs, tabsHeight := a.showTabsInWriteMode()
	headerHeight := float32(topbarHeight) + tabsHeight
	if showTabs && !hoverTabs {
		headerHeight = a.pinnedHeight(tabsHeight) + breadcrumbBarHeight
		if a.documentTabsDisplayMode() == tabsDisplayToggle {
			headerHeight = a.pinnedHeight(tabsHeight) + max(breadcrumbBarHeight, tabsHeight)
		}
	}
	width = sz.Width
	areaHeight = max(0, sz.Height-headerHeight-a.footerHeight())
	dock = a.computeDockLayout(width, areaHeight)
	centerWidth = max(0, width-dock.leftPush-dock.rightPush)
	return width, areaHeight, dock, centerWidth
}

func (a *application) currentStageSize() (width, areaHeight float32, dock dockLayout, centerWidth float32) {
	return a.stageSizeFor(a.ui.ctx.Size().Get())
}

func (a *application) peekStageSize() (width, areaHeight float32, dock dockLayout, centerWidth float32) {
	return a.stageSizeFor(a.ui.ctx.Size().Peek())
}

func (a *application) centerStageKey() centerStageKey {
	_ = a.ui.app.Get()
	_ = a.ui.tabs.Get()
	if a.corkboard.open && a.project == nil {
		a.corkboard.open = false
	}
	if a.continuous.open && a.project == nil {
		a.closeContinuousMode()
	}
	tab := a.active
	var beside *manuscriptTab
	sameFile, activeRight := false, false
	if a.split != nil {
		beside = a.besideTab()
		sameFile = a.split.sameFile
		activeRight = a.split.activeRight
	}
	colors := a.palette
	showTabs, hoverTabs, _ := a.showTabsInWriteMode()
	fluentWorkspace := colors.fluent && colors.backdrop && colors.floatingCard && !a.focusMode && tab != nil && showTabs && !hoverTabs
	var mode uint8
	switch {
	case a.corkboard.open:
		mode = 1
	case a.continuous.open:
		mode = 2
	case a.home.canvas:
		mode = 3
	case tab != nil:
		mode = 4
	case a.project != nil:
		mode = 5
	}
	return centerStageKey{
		mode:            mode,
		tab:             tab,
		beside:          beside,
		sectionEdit:     a.corkboard.sectionEdit,
		sameFileSplit:   sameFile,
		activeRight:     activeRight,
		floatingCard:    colors.floatingCard && !a.focusMode,
		fluentWorkspace: fluentWorkspace,
		backdrop:        colors.backdrop,
		acrylic:         colors.acrylicOn(),
		cardRadius:      colors.def.radiusCard,
		cardBorderW:     colors.cardBorderWidth,
		themeID:         colors.def.id,
	}
}

func (a *application) view() {
	a.ensureSignals()
	c := ui.Current()
	a.ui.ctx = c

	type paletteKey struct {
		theme, font string
		vibrancy    bool
		dark        bool
	}
	type appearanceKey struct {
		appRev  uint64
		palette paletteKey
	}
	firstAppearance := true
	ui.Watch(func() appearanceKey {
		return appearanceKey{
			appRev:  a.ui.app.Get(),
			palette: paletteKey{a.theme, a.uiFontFamily(), c.Vibrancy().Get() || a.testBackdrop, c.Theme().Dark},
		}
	}, func(cur, prev appearanceKey) {
		prevID := a.palette.def.id
		a.syncAppearance(c, firstAppearance || cur.palette != prev.palette)
		if firstAppearance {
			firstAppearance = false
			return
		}
		if a.palette.def.id != prevID {
			if cur.appRev == prev.appRev {
				a.bumpApp()
			}
			if !a.themePickerOpen {
				a.bumpModals()
			}
		}
	})

	ui.Watch(c.WindowActive().Get, func(_, _ bool) {
		if !a.portalOpen() {
			a.noticeWindowFocus()
		}
	})

	a.registerShortcuts()
	ui.Dynamic(func() {
		_ = a.ui.app.Get()
		a.registerPluginShortcuts()
	})

	root := ui.Column().Style(
		style.Width(style.Fill),
		style.Height(style.Fill),
		style.Background(func() style.Color {
			_ = a.ui.app.Get()
			_ = c.Vibrancy().Get()
			if a.palette.backdrop {
				return style.Transparent
			}
			return style.Palette.Background
		}),
	)
	a.paintAcrylicWallpaper(root)
	root.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown && ev.Button == 2 {
			a.middlePressedTab = nil
		}
	})

	shellKey := func() appShellKey {
		_ = a.ui.app.Get()
		_ = c.Vibrancy().Get()
		ps := a.plugins.screenOpen && a.activePluginScreen() != nil
		psKey := ""
		if ps {
			psKey = a.plugins.activeScreenKey
		}
		return appShellKey{
			portal:           a.portalOpen(),
			setup:            a.setup != nil,
			focusMode:        a.focusMode && a.checkpoints.studio == nil,
			exportStudio:     a.exportStudio != nil,
			checkpointStudio: a.checkpoints.studio != nil,
			pluginScreen:     ps,
			pluginScreenKey:  psKey,
			backdrop:         a.palette.backdrop,
			acrylic:          a.palette.acrylicOn(),
		}
	}

	root.Children(func() {
		ui.DynamicOn(shellKey, func(sk appShellKey) {
			if sk.portal {
				ui.Dynamic(func() {
					_ = a.ui.screen.Get()
					_ = a.ui.app.Get()
					if a.setup != nil {
						a.setupView()
					} else {
						a.portalView()
					}
				})
				return
			}

			if sk.acrylic {
				a.acrylicBlobs()
			}

			if sk.focusMode {
				ui.Column().Key("writing area").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
					ui.DynamicOn(a.centerStageKey, func(ck centerStageKey) {
						sz := c.Size().Peek()
						switch ck.mode {
						case 2:
							a.continuousView(sz.Width)
						case 4:
							a.documentPanes(ck.tab, 0, true)
						case 5:
							ui.Dynamic(func() {
								_ = a.ui.screen.Get()
								cur := c.Size().Get()
								a.scopeHome(cur.Width, max(0, cur.Height))
							})
						}
					})
				})
				a.focusOverlay(a.palette)
				return
			}

			type headerKey struct {
				pinned, backdrop, acrylic, toggle, expanded bool
				theme, font                                 string
				height                                      float32
				caption                                     ui.TitleBar
			}
			ui.DynamicOn(func() headerKey {
				_ = a.ui.app.Get()
				_ = c.Vibrancy().Get()
				showTabs, hoverTabs, _ := a.showTabsInWriteMode()
				pinned := showTabs && !hoverTabs && !sk.exportStudio && !sk.checkpointStudio && !sk.pluginScreen
				return headerKey{pinned, a.palette.backdrop, a.palette.acrylicOn(), a.documentTabsDisplayMode() == tabsDisplayToggle, a.showTitleTabs, a.palette.def.id, a.uiFontFamily(), a.documentTabsHeight(), c.TitleBar().Get()}
			}, func(k headerKey) {
				a.topbar(k.pinned, k.caption)
				if k.pinned && k.toggle && k.expanded {
					a.shellThemed(func() { a.tabbar(a.palette.tabs, false, false) })
				} else if k.pinned {
					a.workspaceBreadcrumbBar()
				}
			})

			if sk.exportStudio {
				ui.Column().Key("export area").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
					ui.Dynamic(func() {
						_ = a.ui.screen.Get()
						_ = a.ui.app.Get()
						a.exportStudioView(c.Size().Get().Width)
					})
				})
				a.statusbar()
				return
			}

			if sk.checkpointStudio {
				ui.Column().Key("checkpoint area").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
					ui.Dynamic(func() {
						_ = a.ui.screen.Get()
						_ = a.ui.app.Get()
						a.checkpointStudioView(c.Size().Get().Width)
					})
				})
				a.statusbar()
				return
			}

			if sk.pluginScreen {
				ui.Column().Key("plugin screen area").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Overflow(style.Clip)).Children(func() {
					a.pluginScreenView()
				})
				return
			}

			ui.Dynamic(func() {
				_ = a.ui.app.Get()
				_, hoverTabs, _ := a.showTabsInWriteMode()
				if hoverTabs {
					ui.Box().Key("tabbar hover spacer").Style(style.Height(tabbarHoverStripHeight), style.NoShrink(true), style.Width(style.Fill))
				}
			})

			area := ui.Column().Key("writing area").Style(
				style.Grow(1),
				style.MinHeight(0),
				style.Width(style.Fill),
				style.Overflow(style.Clip),
				style.Background(func() style.Color {
					_ = a.ui.app.Get()
					_ = a.ui.tabs.Get()
					colors := a.palette
					showTabs, hoverTabs, _ := a.showTabsInWriteMode()
					fluentWorkspace := colors.fluent && colors.backdrop && colors.floatingCard && !a.focusMode && a.active != nil && showTabs && !hoverTabs
					if fluentWorkspace {
						return colors.card
					}
					if colors.floatingCard && !a.focusMode {
						return colors.canvasBg
					}
					return style.Transparent
				}),
			)
			area.OnPointerMove(func(x, y float32) {
				a.panels.pointerX, a.panels.pointerY, a.panels.hasPointer = x, y, true
			})
			area.OnHover(func(in bool) {
				if !in {
					a.panels.hasPointer = false
				}
			})
			area.Children(func() {
				ui.DynamicOn(func() string {
					_ = a.ui.app.Get()
					if a.palette.def.isGraph() && !a.focusMode {
						return a.palette.def.id
					}
					return ""
				}, func(id string) {
					if id != "" {
						a.palette.graphBackdrop()
					}
				})
				ui.Row().Key("writing stage row").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
					ui.Box().Key("left dock spacer").Style(
						style.NoShrink(true),
						style.Height(style.Fill),
						style.Width(func() style.Length {
							_ = a.ui.dock.Get()
							_ = a.ui.tabs.Get()
							_, _, dock, _ := a.currentStageSize()
							return style.Px(dock.leftPush)
						}),
					)
					ui.Column().Key("writing center stage").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
						ui.DynamicOn(a.centerStageKey, func(ck centerStageKey) {
							colors := a.palette
							renderDocumentOrHome := func(inset float32) {
								if ck.mode == 4 && ck.tab != nil {
									a.documentPanes(ck.tab, inset, false)
								} else if ck.mode == 5 && a.project != nil {
									ui.Dynamic(func() {
										_ = a.ui.screen.Get()
										_, areaH, _, cw := a.currentStageSize()
										a.scopeHome(max(0, cw-inset), max(0, areaH-inset))
									})
								}
							}
							switch ck.mode {
							case 1:
								if ck.sectionEdit != nil {
									a.corkSectionEditView(ck.sectionEdit)
								} else {
									ui.Dynamic(func() {
										_ = a.ui.screen.Get()
										_, _, _, cw := a.currentStageSize()
										a.corkboardView(cw)
									})
								}
							case 2:
								_, _, _, width := a.peekStageSize()
								a.continuousView(width)
							case 3:
								a.canvasView()
							case 4, 5:
								if ck.mode == 4 && colors.def.glass {
									renderDocumentOrHome(0)
								} else if ck.floatingCard {
									cardRadius := colors.def.radiusCard
									cardBg := style.Palette.Surface
									if colors.editor != nil {
										cardBg = colors.editor.Background
									}
									pad, bg := colors.stagePaper()
									stage := ui.Column().Key("workspace stage").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(pad), style.Background(bg))
									stage.Children(func() {
										cardShell := ui.Column().Key("editor card shadow").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Radius(cardRadius))
										switch {
										case ck.fluentWorkspace:
											cardShell.Style(style.BorderWidth(1), style.BorderColor(colors.stroke))
										case colors.fluent && colors.backdrop:
											cardShell.Style(style.Background(colors.card))
										case colors.backdrop:
											cardShell.Style(style.Background(colors.card))
											colors.liquidGlass(cardShell, cardRadius)
										case colors.acrylicOn():
											cardShell.Material(colors.cardMaterial()).Style(style.BorderWidth(1), style.BorderColor(colors.rimColor()))
										default:
											cardShell.Style(style.Background(cardBg))
										}
										if !(colors.fluent && colors.backdrop) {
											applyThemeShadow(cardShell, colors.def.shadowCard)
										}
										if colors.cardBorderWidth > 0 && !colors.backdrop {
											cardShell.Style(style.BorderWidth(colors.cardBorderWidth), style.BorderColor(style.Palette.Border))
										}
										if colors.def.tui && ck.mode == 4 {
											cardShell.Style(style.FocusWithin(style.BorderColor(style.Palette.Accent)))
										}
										tuiTitle := colors.def.tuiFrame && ck.mode == 4
										if tuiTitle {
											cardShell.Group()
										}
										cardShell.Children(func() {
											ui.Column().Key("editor card").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Radius(cardRadius), style.Overflow(style.Clip)).Children(func() {
												renderDocumentOrHome(2 * pad)
											})
											if colors.def.isGraph() && ck.mode == 4 {
												a.sheetEntrance(ck.tab.editor.PageSummary, a.sheetMotion)
											}
											if tuiTitle {
												tuiFocusLine(-3)
											}
										})
									})
								} else {
									renderDocumentOrHome(0)
								}
							}
						})
					})
					ui.Box().Key("right dock spacer").Style(
						style.NoShrink(true),
						style.Height(style.Fill),
						style.Width(func() style.Length {
							_ = a.ui.dock.Get()
							_ = a.ui.tabs.Get()
							_, _, dock, _ := a.currentStageSize()
							return style.Px(dock.rightPush)
						}),
					)
				})
				type panelLayoutKey struct {
					dockRev       uint64
					appRev        uint64
					leftPushed    bool
					rightPushed   bool
					searchCompact bool
				}
				panelLayoutMemo := ui.NewMemo(func() panelLayoutKey {
					dockRev := a.ui.dock.Get()
					appRev := a.ui.app.Get()
					if a.active == nil && a.project == nil {
						return panelLayoutKey{dockRev: dockRev, appRev: appRev}
					}
					w, h, dock, _ := a.currentStageSize()
					searchCompact := false
					if a.panels.search.status == panelOpen {
						if dr, _, _, _, ok := dock.rectFor(&a.panels.search, w, h); ok {
							searchCompact = dr.H < 300
						} else {
							f := a.panels.search.frame
							if f.W == 0 {
								ow := min(360, max(minPanelWidth, (w-48)*.46))
								f = ui.Rect{X: -1, Y: 24, W: min(420, max(minPanelWidth, w-48-ow)), H: min(530, h-29)}
							}
							searchCompact = fitPanel(f, w, h).H < 300
						}
					}
					return panelLayoutKey{
						dockRev:       dockRev,
						appRev:        appRev,
						leftPushed:    dock.left.pushed,
						rightPushed:   dock.right.pushed,
						searchCompact: searchCompact,
					}
				})
				ui.Dynamic(func() {
					_ = panelLayoutMemo.Get()
					if a.active == nil && a.project == nil {
						return
					}
					width, areaHeight, dock, _ := a.peekStageSize()
					a.panelLayer(a.currentEditingTab(), dock, width, areaHeight)
				})
				a.textPanelLayer()
			})

			ui.DynamicOn(func() float32 { _ = a.ui.app.Get(); return a.footerHeight() }, func(float32) { a.workspaceFooter() })
			type hoverTabsKey struct {
				enabled     bool
				height      float32
				theme, font string
			}
			ui.DynamicOn(func() hoverTabsKey {
				_ = a.ui.app.Get()
				_, hoverTabs, _ := a.showTabsInWriteMode()
				return hoverTabsKey{hoverTabs, a.documentTabsHeight(), a.palette.def.id, a.uiFontFamily()}
			}, func(k hoverTabsKey) {
				if k.enabled {
					a.hoverTabbar(a.palette.tabs)
				}
			})
		})
	})

	ui.Dynamic(func() {
		_ = a.ui.modals.Get()
		a.renderModals()
	})
}

func (a *application) renderModals() {
	if a.portalOpen() {
		a.libraryDialogs()
		a.helpDialog()
		a.tauriMigrationDialog()
		a.promptDialog()
		return
	}
	a.settingsView()
	a.themePickerView()
	a.projectReplaceDialogs()
	a.ideasDialogs()
	a.libraryDialogs()
	a.helpDialog()
	a.fileDialogs()
	a.templateDialogView()
	a.textTemplateDialogView()
	a.scopeDialogs()
	a.checkpointDetailsDialog()
	a.materialLinkDialog()
	a.tablePaletteView()
	a.notationDialog()
	a.tidyDialog()
	a.pluginModalOverlay()
	a.pluginManagerModal()
	a.tauriMigrationDialog()
	a.promptDialog()
}

func (a *application) shortcutsBlocked() bool {
	if a.portalOpen() {
		return true
	}
	if a.tablePalette.open || a.tablePalette.insert || a.notation.open || a.tidy.open || a.ideas.quick || a.ideas.noteOpen {
		return true
	}
	return a.busy || a.prompt.open || a.linkChoice.open || a.settingsOpen || a.themePickerOpen || a.helpOpen || a.templateDialog.open || a.replacement.detailsOpen || a.choice.open || a.importResult.open || a.fileDialog.open || a.home.work.open || a.home.createOpen || a.checkpoints.edit != nil ||
		a.checkpoints.studio != nil && a.checkpoints.studio.confirm != nil ||
		a.exportStudio != nil && a.exportStudio.busy ||
		a.plugins.managerOpen || a.activePluginModal() != nil || a.tauriMigration.open
}

func (a *application) registerShortcuts() {
	run := func(fn func()) func() {
		return func() {
			if a.shortcutsBlocked() {
				return
			}
			fn()
		}
	}
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.shortcutsBlocked() {
			return
		}
		if a.focusMode && !a.quickFindOpen {
			a.leaveFocusMode()
		}
	})
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyI, run(a.openQuickIdea))
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyB, run(func() {
		if a.project != nil && !a.activeComposing() {
			a.openCanvas()
		}
	}))
	ui.Shortcut(ui.Cmd, ui.KeyP, run(a.openTablePalette))
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeySlash, run(func() {
		a.settings.showComments = !a.settings.showComments
		a.applyAllEditorSettings()
		a.bumpApp()
	}))
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, run(a.quickCheckpoint))
	ui.Shortcut(ui.Cmd, ui.KeyN, run(a.newDocument))
	ui.Shortcut(ui.Cmd, ui.KeyO, run(a.open))
	ui.Shortcut(ui.Cmd, ui.KeyS, run(func() { a.save(false) }))
	ui.Shortcut(ui.Cmd, ui.KeyW, run(func() { a.closeTab(a.active) }))
	ui.Shortcut(ui.Ctrl, ui.KeyTab, run(func() { a.cycleTabs(1) }))
	ui.Shortcut(ui.Ctrl, ui.KeyPageDown, run(func() { a.cycleTabs(1) }))
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, run(func() { a.cycleTabs(-1) }))
	ui.Shortcut(ui.Ctrl, ui.KeyPageUp, run(func() { a.cycleTabs(-1) }))
	ui.Shortcut(ui.Alt, ui.KeyPageDown, run(func() { a.openAdjacentManuscriptStep(1) }))
	ui.Shortcut(ui.Alt, ui.KeyPageUp, run(func() { a.openAdjacentManuscriptStep(-1) }))
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyT, run(a.reopenTab))
	ui.Shortcut(ui.Cmd, ui.KeyF, run(a.openQuickFind))
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyO, run(a.toggleOutline))
}

func (a *application) registerPluginShortcuts() {
	for _, rc := range a.plugins.commands {
		if rc.cmd.Keybinding == "" {
			continue
		}
		pluginID, cmdID := rc.cmd.PluginID, rc.cmd.ID
		if mods, key, ok := plugin.ParseKeybinding(rc.cmd.Keybinding); ok {
			ui.Shortcut(mods, key, func() {
				if a.shortcutsBlocked() {
					return
				}
				a.executePluginCommand(pluginID, cmdID)
			})
		}
	}
}

func (a *application) topbar(pinnedTabs bool, title ui.TitleBar) {
	pal := a.palette
	drawRow := func() {
		col := ui.Column().Style(style.Width(style.Fill), style.NoShrink(true))
		col.Children(func() {
			rowH := float32(topbarHeight)
			bottomBorder := float32(1)
			if pinnedTabs {
				rowH = a.pinnedHeight(a.documentTabsHeight())
				if pal.defaultFolio || pal.fluent || pal.def.glass {
					bottomBorder = 0
				}
			}
			if pal.topbarAccentGrad != nil {
				rowH -= 2
				bottomBorder = 0
			}
			row := ui.Row().Style(
				style.Height(rowH), style.Width(style.Fill), style.NoShrink(true),
				style.Padding(0, title.Right+10, 0, title.Left+8),
				style.Gap(8), style.BorderColor(style.Palette.Border),
				style.Align(style.Center), style.BorderWidth(0, 0, bottomBorder, 0),
			)
			if pinnedTabs {
				row.DragWindow()
			}
			if pal.backdrop {
				// The title bar sits on the window's material.
				row.Style(style.Background(style.Transparent), style.BorderWidth(0))
			} else if pal.acrylicOn() {
				row.Material(pal.barMaterial()).Style(style.BorderColor(pal.rimColor()))
			} else if pal.topbarGrad != nil {
				row.Style(ui.GradientFill(*pal.topbarGrad))
			} else {
				row.Style(style.Background(pal.topbarBg))
			}
			row.Children(func() {
				a.toolbarButton("menu", "ファイルメニュー", a.busy).
					Disabled(func() bool { _ = a.ui.app.Get(); return a.busy }).
					PopoverMenuButton(a.fileMenu)
				if pinnedTabs && a.documentTabsDisplayMode() == tabsDisplayToggle {
					a.documentTitle()
				} else if pinnedTabs {
					a.tabbar(pal.tabs, false, true)
				} else {
					a.reactiveBreadcrumbs(title.Left+title.Right, false)
				}
				ui.Dynamic(func() {
					_ = a.ui.topbar.Get()
					direction, label := "vertical", "横書きに切り替え"
					if a.settings.horizontal {
						direction, label = "horizontal", "縦書きに切り替え"
					}
					pal.glassControls(func() {
						if a.inWriteMode() {
							focusLabel := "エディタをフルスクリーン表示"
							if a.focusNativeFullscreen {
								focusLabel = "エディタを完全フルスクリーン表示"
							}
							a.toolbarButton("fullscreen", focusLabel, a.busy).OnClick(func() {
								a.toggleFocusMode()
							})
						}
						if a.project != nil && a.checkpoints.studio == nil && a.exportStudio == nil {
							a.toolbarButton("checkpointAdd", "今の状態を保存点にする（Ctrl+Shift+S）", a.busy).OnClick(a.quickCheckpoint)
						}
						isNote := a.isNoteTab(a.currentEditingTab())
						if isNote {
							direction, label = "horizontal", "ノートは横書きで表示"
						}
						a.toolbarButton(direction, label, a.busy || isNote).OnClick(func() {
							a.settings.horizontal = !a.settings.horizontal
							a.applyAllEditorSettings()
							a.bumpApp()
							a.focusManuscript()
						})
						pal.glassDivider()
						a.toolbarButton("theme", "テーマを選択", a.busy).OnClick(func() {
							a.openThemePicker(false)
						})
						settings := a.toolbarButton("settings", "設定", a.busy)
						settings.OnClick(func() {
							a.openSettings()
						})
						pal.glassDivider()
						a.topbarModeSwitcher()
					})
				})
			})
			if pal.topbarAccentGrad != nil {
				ui.Box().Style(style.Height(2), style.Width(style.Fill), style.NoShrink(true), ui.GradientFill(*pal.topbarAccentGrad))
			}
		})
	}
	if pal.topbar != nil {
		themed := ui.Themed(pal.topbar).Style(style.Width(style.Fill), style.NoShrink(true))
		if pal.acrylicOn() || pal.backdrop {
			themed.Style(style.Background(style.Transparent))
		}
		themed.Children(drawRow)
		return
	}
	drawRow()
}

func (a *application) fileMenu(m *ui.Menu) {
	a.previewMenu(m)
	a.fileItem(m, "新規ファイル", "new").Shortcut(ui.Cmd, ui.KeyN).OnClick(func() {
		a.newDocument()
	})
	a.fileItem(m, "ファイルを開く", "open").Shortcut(ui.Cmd, ui.KeyO).OnClick(func() {
		a.open()
	})
	a.fileItem(m, "フォルダーを開く", "folder").OnClick(func() {
		a.openProject()
	})
	m.Separator()
	a.fileItem(m, "保存", "save").Shortcut(ui.Cmd, ui.KeyS).OnClick(func() {
		a.save(false)
	})
	a.fileItem(m, "別名で保存", "saveAs").OnClick(func() {
		a.save(true)
	})
	m.Separator()
	a.fileItem(m, "テンプレートに登録", "template").Disabled(!a.canRegisterTemplate()).OnClick(func() {
		a.openTemplateDialog()
	})
	a.fileItem(m, "原稿を整える", "format").Disabled(!a.canTidyManuscript()).OnClick(func() {
		a.openTidyFromMenu()
	})
	a.fileItem(m, "エクスポート", "export").OnClick(func() {
		a.openExportStudio()
	})
	m.Separator()
	a.fileItem(m, "ヘルプ", "help").OnClick(func() {
		a.openHelp()
	})
	m.Separator()
	// Tauri offers these in the command palette and the mode switcher.
	a.fileItem(m, "今の状態を保存点にする", "pin").Shortcut(ui.Cmd|ui.Shift, ui.KeyS).Disabled(a.project == nil).OnClick(func() {
		a.quickCheckpoint()
	})
	a.fileItem(m, "チェックポイントを開く", "history").Disabled(a.project == nil).OnClick(func() {
		a.openCheckpointStudio("")
	})
}

func (a *application) documentTitle() {
	ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Center), style.Align(style.Center)).DragWindow().Children(func() {
		ui.Dynamic(func() {
			_ = a.ui.tabs.Get()
			label, chevron := "タブを表示", writingIcons["chevronDown"]
			if a.showTitleTabs {
				label, chevron = "パンくずを表示", canvasGlyphs["chevronUp"]
			}
			name := "Then"
			if a.active != nil {
				name = a.active.name()
			}
			ui.ButtonBase().Role(ui.RoleButton).Label(label).Tooltip(name+" — "+label).Style(style.MaxWidth(320), style.MinWidth(0), style.Shrink(1), style.Height(26), style.Align(style.Center), style.Padding(0, 8), style.Gap(7), buttonRadius(5), style.Hover(style.Background(style.Palette.SurfaceHover))).OnClick(func() {
				a.titleMotion = a.motionStart()
				a.showTitleTabs = !a.showTitleTabs
				if a.showTitleTabs {
					a.revealTab = a.active
				}
				a.bumpApp()
			}).Children(func() {
				ui.Text(name).Style(style.FontSize(12), style.MinWidth(0), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…"), style.TextColor(style.Palette.Text))
				if n := len(a.visibleTabs()) - 1; n > 0 {
					ui.Text(fmt.Sprintf("+%d", n)).Style(style.NoShrink(true), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				}
				ui.Icon(chevron).Style(style.Width(13), style.Height(13), style.NoShrink(true), style.TextColor(style.Palette.TextMuted))
			})
		})
	})
	a.toolbarButton("plus", "新しいタブ", a.busy).Disabled(func() bool { _ = a.ui.tabs.Get(); return a.busy }).OnClick(func() {
		a.showTitleTabs = true
		a.addTab("", document.File{})
		a.bumpApp()
	})
}
func (a *application) hoverTabbar(background style.Color) {
	// A 6 DIP trigger strip expands into the full tab bar over the writing area while hovered or
	// focused, staying beneath modals.
	hovered := ui.NewSignal(false)
	focused := ui.NewSignal(false)
	isOpen := func() bool {
		_ = a.ui.modals.Get()
		_ = a.ui.app.Get()
		blocked := a.navigationDisabled() || a.tablePalette.open || a.tablePalette.insert ||
			a.notation.open || a.tidy.open || a.prompt.open || a.themePickerOpen || a.tauriMigration.open
		return !blocked && (hovered.Get() || focused.Get())
	}
	zone := ui.Box().Key("tabbar hover zone").Style(
		style.Position(style.Absolute), style.Top(topbarHeight), style.Left(0), style.Right(0), style.ZIndex(20),
		style.Height(func() style.Length {
			if isOpen() {
				return style.Px(a.documentTabsHeight())
			}
			return style.Px(tabbarHoverStripHeight)
		}),
	)
	zone.OnHover(func(in bool) { hovered.Set(in) })
	zone.OnFocus(func(in bool) { focused.Set(in) })
	zone.Children(func() {
		ui.Show(isOpen, func() {
			a.shellThemed(func() { a.tabbar(background, true, false) })
		})
	})
}

// shellThemed draws a tab strip outside the title bar in its colors, for
// Default (light) whose strip shares the navy shell.
func (a *application) shellThemed(children func()) {
	if !a.palette.defaultFolio || a.palette.topbar == nil {
		children()
		return
	}
	ui.Themed(a.palette.topbar).Style(style.Width(style.Fill), style.NoShrink(true), style.Background(style.Transparent)).Children(children)
}

func (a *application) tabbar(background style.Color, overlay, inHeader bool) {
	barH := a.documentTabsHeight()
	if !overlay && !inHeader {
		barH = max(breadcrumbBarHeight, barH)
	}
	pal := a.palette
	roundedTabs := a.palette.floatingCard && !a.focusMode && !overlay
	// Both pinned layouts join the selected tab to the surface below.
	connectedTabs := roundedTabs && (a.palette.defaultFolio || a.palette.fluent)
	coloredHeader := inHeader && !pal.defaultFolio && (pal.topbarGrad != nil || pal.def.topbarText != pal.def.text || pal.def.topbarCaptionDark != pal.def.dark)
	topPad := float32(5)
	if barH <= 28 {
		topPad = 3
	}
	rowBg := background
	if roundedTabs {
		if connectedTabs && pal.backdrop {
			rowBg = style.Transparent
		} else if connectedTabs {
			rowBg = pal.topbarBg
		} else {
			rowBg = a.palette.canvasBg
		}
	}
	row := ui.Row().Style(style.Height(barH), style.Width(style.Fill), style.NoShrink(true), style.Background(rowBg), style.Align(style.Center))
	if inHeader {
		row.Style(style.Grow(1), style.Width(style.Auto), style.MinWidth(0), style.Height(style.Fill), style.Background(style.Transparent), style.Gap(4))
	} else if !roundedTabs {
		row.Style(style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0))
	} else {
		row.Style(style.Padding(topPad, 8, 0, 8), style.Gap(4))
	}
	if overlay {
		row.Style(style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 18, Spread: 0, Color: style.Hex("#000000").Alpha(.18)}))
	}
	innerH := max(20, barH-1)
	if connectedTabs {
		innerH = max(26, barH) - topPad
	} else if inHeader {
		innerH = barH - 6
		if pal.def.glass {
			innerH = 30
		}
	} else if roundedTabs {
		innerH = max(20, barH-topPad)
	}
	tabRadius := min(float32(10), min(max(a.palette.def.radiusControl, 6), innerH/2))
	if a.palette.def.tui {
		tabRadius = a.palette.def.radiusControl
	}
	if a.palette.def.squareControls() {
		tabRadius = 0
	}
	tabFontSize := a.palette.def.previewSize(12, 14)
	if innerH < 26 {
		tabFontSize = 11
	}
	closeSize := min(pal.def.previewSize(22, 28), max(16, innerH-8))
	row.Children(func() {
		scroller := ui.ScrollView().Key("tab strip scroller").Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).ScrollbarAxes(false, false).
			TrackScroll(a.tabScroll).OnScroll(a.tabStripWheel)
		if !overlay && !inHeader {
			a.animateTitleRow(scroller)
		}
		if inHeader {
			scroller.Style(style.Height(innerH))
		}
		if connectedTabs {
			scroller.Style(style.AlignSelf(style.End))
		}
		viewport := scroller.Size()
		visible := func() []*manuscriptTab { _ = a.ui.tabs.Get(); return a.visibleTabs() }
		count := ui.NewMemo(func() int { return len(visible()) })
		slots := ui.AnimateTo(func() float32 { return float32(count.Get()) }, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})
		width := func() float32 { return viewport.Get().Width }
		type tabReveal struct {
			tab          *manuscriptTab
			width        float32
			index, count int
			revision     uint64
		}
		ui.Watch(func() tabReveal {
			tabs := visible()
			return tabReveal{a.revealTab, width(), slices.Index(tabs, a.revealTab), len(tabs), a.ui.tabs.Get()}
		}, func(reveal, _ tabReveal) {
			if reveal.width <= 0 || reveal.index < 0 || a.revealTab != reveal.tab {
				return
			}
			a.revealTab = nil
			tabWidth := tabStripItemWidth(reveal.width, reveal.count, roundedTabs)
			gap, lead := float32(0), float32(4)
			if roundedTabs {
				gap, lead = 4, 0
			}
			left := lead + float32(reveal.index)*(tabWidth+gap)
			cur := a.tabScroll.X()
			if next := min(left, max(cur, left+tabWidth-reveal.width)); next != cur {
				a.tabScroll.ScrollTo(next, 0)
			}
		})
		scroller.Children(func() {
			strip := ui.Row().Style(style.Height(innerH), style.Align(style.Center))
			if roundedTabs {
				strip.Style(style.Gap(4))
			} else {
				strip.Style(style.Padding(0, 4))
			}
			strip.Children(func() {
				ui.Show(func() bool { return count.Get() == 0 }, func() {
					ui.Text("開いている文書はありません").Style(style.FontSize(tabFontSize), style.TextColor(style.Palette.TextMuted), style.Padding(0, 14))
				})
				ui.For(func() []stripItem { return a.stripItems(visible()) }, func(item stripItem) stripItem { return item }, func(item stripItem) {
					if item.closing != nil {
						item.closing.drawClosingTab(innerH, width, roundedTabs)
						return
					}
					tab := item.tab
					var opening *ui.Animated
					if m := a.tabMotion; m != nil && m.opening == tab {
						opening = m.start.progress(150)
					}
					active := ui.NewMemo(func() bool { _ = a.ui.tabs.Get(); return tab == a.active })
					tabMenu := func(m *ui.Menu) {
						a.contextMenuStyle(m)
						hasSplitMenu := false
						if a.canSplit(tab) {
							hasSplitMenu = true
							label := "隣のペインで開く"
							if tab == a.active {
								label = "左右に分割"
							}
							menuui.Item(m, label).Disabled(a.busy).OnClick(func() {
								a.openTabBeside(tab)
							})
						}
						if !a.blankUntitled(tab) {
							hasSplitMenu = true
							if tab == a.active && a.sameFileSplit() {
								menuui.Item(m, "分割表示を解除").Disabled(a.busy).OnClick(func() {
									a.closeDocumentSplit()
								})
							} else {
								menuui.Item(m, "同じファイルを並べて表示").Disabled(a.busy).OnClick(func() {
									a.openSameFileSplit(tab)
								})
							}
						}
						if hasSplitMenu {
							m.Separator()
						}
						menuui.Item(m, "閉じる").Shortcut(ui.Cmd, ui.KeyW).Disabled(a.busy).OnClick(func() {
							a.closeTab(tab)
						})
						menuui.Item(m, "閉じたタブを開き直す").Shortcut(ui.Cmd|ui.Shift, ui.KeyT).
							Disabled(a.busy || len(a.closed) == 0).OnClick(func() {
							a.reopenTab()
						})
					}
					barHovered := ui.NewSignal(false)
					closeFocused := ui.NewSignal(false)
					bar := ui.Column().Key(tab).Style(
						style.Width(func() style.Length {
							w := width()
							if w <= 0 && a.ui.ctx != nil {
								w = max(0, a.ui.ctx.Size().Get().Width-34)
							}
							size := tabStripItemWidth(w, count.Get(), roundedTabs)
							if opening == nil || opening.Get() == 1 {
								n := slots.Get()
								lo := int(n)
								if lo > 0 {
									from, to := tabStripItemWidth(w, lo, roundedTabs), tabStripItemWidth(w, lo+1, roundedTabs)
									size = from + (to-from)*(n-float32(lo))
								}
							}
							if opening != nil {
								size *= opening.Get()
							}
							return style.Px(size)
						}),
						style.Height(innerH),
						style.NoShrink(true),
						style.Overflow(style.Clip),
					)
					if opening != nil {
						bar.Style(ui.LiveOpacity(opening))
					}
					bar.OnHover(func(in bool) { barHovered.Set(in) })
					base := pal.theme
					activeStyle := style.Background(base.Background)
					if roundedTabs {
						bar.Style(style.Radius(tabRadius))
						activeStyle = style.Of(style.Background(base.Surface), style.BorderWidth(1), style.BorderColor(base.Border))
					} else {
						bar.Style(style.BorderColor(style.Palette.Border), style.BorderWidth(0, 1, 0, 0))
					}
					switch {
					case pal.def.glass:
						bar.Style(style.Radius(innerH / 2))
						activeStyle = style.Of(style.Background(pal.glassTone("#ededf0", "#323235")), style.BorderWidth(0))
					case connectedTabs:
						bar.Style(style.Radius(8, 8, 0, 0))
						fill, edge := pal.canvasBg, base.Border
						if pal.def.winUISurface() {
							fill = base.Surface
							edge = style.Transparent
						}
						if pal.fluent && pal.backdrop {
							fill, edge = pal.layer, pal.stroke
						}
						activeStyle = style.Of(style.Background(fill), style.BorderWidth(1, 1, 0, 1), style.BorderColor(edge))
					case coloredHeader || (roundedTabs && pal.def.tui):
						activeStyle = style.Of(style.Background(base.Surface), style.BorderWidth(1), style.BorderColor(base.Accent))
					}
					if pal.def.tuiFrame {
						activeStyle = style.Of(style.Background(base.Accent), style.BorderWidth(1), style.BorderColor(base.Accent))
					}
					bar.Style(style.Dynamic(func() style.Attr {
						if active.Get() {
							return activeStyle
						}
						return style.Hover(style.Background(style.Palette.SurfaceHover))
					}))
					ink := func() style.Color {
						if active.Get() && pal.def.tuiFrame {
							return base.AccentText
						}
						if active.Get() {
							return base.Text
						}
						return style.Palette.TextMuted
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
						ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Padding(0, 3, 0, 0), style.Align(style.Center)).Children(func() {
							name := ui.NewMemo(func() string { _ = a.ui.tabs.Get(); return tab.name() })
							selectButton := ui.ButtonBase().Role(ui.RoleTab).AccessSelected(active.Get).Label(name.Get).
								Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Height(style.Fill), style.Padding(0, 3, 0, 10), style.Gap(8), style.Align(style.Center), style.Justify(style.Start), style.Overflow(style.Clip)).FocusRingOffset(-2).
								Tooltip(name.Get).Disabled(func() bool { _ = a.ui.tabs.Get(); return a.busy })
							selectButton.Style(style.TextColor(ink)).Children(func() {
								// Tauri's documentTabKind: a note's ruled sheet, a manuscript's
								// folded one, at 0.6 opacity (0.85 on the active tab). Off by default.
								ui.Show(func() bool { _ = a.ui.app.Get(); return a.showDocumentTabIcons() }, func() {
									if pal.def.winUIPreview {
										kind := "file"
										if a.isNoteTab(tab) {
											kind = "note"
										}
										if fluentGlyph(kind, 16, style.Color{}) {
											return
										}
									}
									icon := writingIcons["tabFile"]
									if a.isNoteTab(tab) {
										icon = writingIcons["tabNote"]
									}
									ui.Icon(icon).Style(style.Width(14), style.Height(14), style.NoShrink(true), style.TextColor(ink),
										style.Opacity(func() float32 {
											if active.Get() {
												return .85
											}
											return .6
										}))
								})
								ui.Text(name.Get).Style(style.FontSize(tabFontSize), style.FontWeight(style.Weight(pal.def.previewSize(650, 500))), style.TextColor(ink), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
								ui.Show(func() bool { _ = a.ui.tabs.Get(); return tab.editor.Dirty() || tab.saveError != "" }, func() {
									ui.Box().Style(style.Width(6), style.Height(6), style.NoShrink(true), style.Radius(3), style.Background(func() style.Color {
										_ = a.ui.tabs.Get()
										if tab.saveError != "" {
											return base.Danger
										}
										return base.Warning
									}))
								})
							})
							selectButton.OnClick(func() {
								a.selectTab(tab)
							})
							menuOpen := ui.NewSignal(false)
							more := panelIconButton("idea-more", name.Peek()+"のタブメニュー", closeSize, closeSize, 4, a.busy, false)
							more.Style(style.Dynamic(func() style.Attr {
								color := ink()
								return style.Of(style.TextColor(color), style.Hover(style.TextColor(color), style.Background(color.Alpha(.12))))
							}))
							more.Label(func() string { return name.Get() + "のタブメニュー" }).Tooltip("タブの操作 (Shift+F10)").Disabled(func() bool { _ = a.ui.tabs.Get(); return a.busy }).
								Hidden(func() bool { return !barHovered.Get() && !bar.FocusWithin() && !menuOpen.Get() }).
								PopoverMenuButton(tabMenu, ui.PopoverMenuButtonOptions{Open: menuOpen})
							closeLabel := func() string { return name.Get() + "を閉じる" }
							closeButton := chromeButton("×", name.Peek()+"を閉じる", closeSize, closeSize, a.busy)
							closeButton.Label(closeLabel).Tooltip(closeLabel).Disabled(func() bool { _ = a.ui.tabs.Get(); return a.busy })
							closeButton.Style(style.Dynamic(func() style.Attr {
								if !active.Get() {
									return style.TextColor(style.Palette.TextMuted)
								}
								if pal.def.tuiFrame {
									return style.Of(style.TextColor(base.AccentText), style.Hover(style.Background(base.AccentText.Alpha(.2)), style.TextColor(base.AccentText)),
										style.Pressed(style.Background(base.AccentText.Alpha(.3)), style.TextColor(base.AccentText)))
								}
								return style.Of(style.TextColor(base.Text), style.Hover(style.Background(base.SurfaceHover), style.TextColor(base.Text)),
									style.Pressed(style.Background(base.SurfaceHover), style.TextColor(base.Text)))
							}))
							closeButton.OnFocus(func(in bool) { closeFocused.Set(in) })
							closeButton.Style(style.Opacity(func() float32 {
								if active.Get() || barHovered.Get() || closeFocused.Get() {
									return 1
								}
								return 0
							}))
							closeButton.OnClick(func() {
								a.closeTab(tab)
							})
						})
					})
					if coloredHeader || !roundedTabs || pal.topbarAccentGrad != nil {
						indicator := style.Background(base.Accent)
						if pal.topbarAccentGrad != nil && !coloredHeader {
							indicator = ui.GradientFill(*pal.topbarAccentGrad)
						}
						// Overlaying the indicator keeps all tab labels at the same height.
						bar.Children(func() {
							ui.Box().Style(style.Position(style.Absolute), style.Left(1), style.Right(1), style.Bottom(0), style.Height(2), indicator,
								style.Opacity(func() float32 {
									if active.Get() {
										return 1
									}
									return 0
								}))
						})
					}
					bar.ContextMenu(tabMenu)
				})
			})
		})
		if !overlay && !inHeader {
			return
		}
		plusH := min(float32(26), max(18, innerH-4))
		plusBtn := sizedChromeButton("plus", "新しいタブ", 34, plusH, a.busy, 16, pal.def.winUIPreview).Disabled(func() bool { _ = a.ui.tabs.Get(); return a.busy })
		if roundedTabs {
			plusBtn.Style(style.Radius(tabRadius))
		}
		plusBtn.OnClick(func() {
			a.addTab("", document.File{})
		})
	})
}

// Tabs shrink to share the strip before it scrolls. A narrow title bar
// needs shorter tabs because the window and app controls share its width.
const (
	tabItemWidth    = 210
	tabItemMinWidth = 116
)

func tabStripItemWidth(view float32, n int, rounded bool) float32 {
	if n <= 0 || view <= 0 {
		return tabItemWidth
	}
	room := view - 8
	if rounded {
		room = view - float32(n-1)*4
	}
	minimum := min(float32(tabItemMinWidth), max(64, float32(math.Floor(float64(room/3)))))
	return min(float32(tabItemWidth), max(minimum, float32(math.Floor(float64(room/float32(n))))))
}

// tabStripWheel is Then's DocumentTabs wheel handler: a vertical wheel turn
// scrolls overflowing tabs sideways (no scrollbar is shown). Ctrl+wheel and
// Shift+wheel keep their usual meaning. It takes only the wheel, so the
// tabs' buttons still get their presses.
func (a *application) tabStripWheel(ev ui.ScrollEvent) bool {
	if ev.Mods&(ui.Ctrl|ui.Shift) != 0 {
		return false
	}
	s := a.tabScroll
	if s == nil {
		return false
	}
	maxX := s.MaxX()
	if maxX <= 0 || abs32(ev.DX) >= abs32(ev.DY) {
		return false
	}
	if ev.Precise || !s.Scrolling() {
		a.tabWheelTo = s.X()
	}
	a.tabWheelTo = min(maxX, max(0, a.tabWheelTo+ev.DY))
	if ev.Precise {
		s.ScrollTo(a.tabWheelTo, s.Y())
	} else {
		s.ScrollTo(a.tabWheelTo, s.Y(), ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut})
	}
	return true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (a *application) screenModeLabel() string {
	switch {
	case a.exportStudio != nil:
		return "エクスポート"
	case a.checkpoints.studio != nil:
		return "チェックポイント"
	case a.plugins.screenOpen:
		if sc := a.activePluginScreen(); sc != nil {
			return sc.screen.Title
		}
		return "本文"
	case a.continuous.open:
		return "連続編集"
	case a.corkboard.open && a.corkboard.headingPath != "":
		return "セクションボード"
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

func (a *application) switchToWriteMode() {
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.closeContinuousMode()
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.closePluginScreen()
	a.home.canvas = false
	a.corkboard.open = false
	a.bumpApp()
	a.focusManuscript()
}

func (a *application) switchToContinuousMode() {
	if a.project == nil {
		return
	}
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.closePluginScreen()
	a.home.canvas = false
	a.corkboard.open = false
	a.openContinuousMode("")
}

func (a *application) switchToCorkboardMode() {
	if a.project == nil {
		return
	}
	a.closeSectionEdit()
	a.closeContinuousMode()
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.closePluginScreen()
	a.home.canvas = false
	a.openCorkboard()
}

func (a *application) switchToCanvasMode() {
	if a.project == nil {
		return
	}
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.closeContinuousMode()
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.closePluginScreen()
	a.corkboard.open = false
	a.openCanvas()
}

func (a *application) switchToExportMode() {
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.closeContinuousMode()
	a.checkpoints.studio = nil
	a.closePluginScreen()
	a.home.canvas = false
	a.corkboard.open = false
	a.openExportStudio()
}

func (a *application) switchToCheckpointMode() {
	if a.project == nil {
		return
	}
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.closeContinuousMode()
	a.closeExportStudio()
	a.closePluginScreen()
	a.home.canvas = false
	a.corkboard.open = false
	a.openCheckpointStudio("")
}

func (a *application) switchToPluginScreenMode(screenKey string) {
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.closeContinuousMode()
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.home.canvas = false
	a.corkboard.open = false
	a.openPluginScreen(screenKey)
}

func (a *application) modeMenu(m *ui.Menu) {
	a.previewMenu(m)
	isWrite := a.checkpoints.studio == nil && a.exportStudio == nil && !a.home.canvas && !a.corkboard.open && !a.continuous.open && !a.plugins.screenOpen
	m.Item("本文").Radio(isWrite).OnClick(a.switchToWriteMode)
	if a.project != nil {
		m.Item("連続編集").Radio(a.continuous.open).OnClick(a.switchToContinuousMode)
		m.Item("コルクボード").Radio(a.corkboard.open && a.corkboard.headingPath == "").OnClick(func() {
			a.corkboard.headingPath = ""
			a.switchToCorkboardMode()
		})
		if a.active != nil {
			path := a.active.file.Path
			folder := a.manuscriptFolderOf(filepath.Dir(path))
			for _, file := range a.corkboardFiles(folder) {
				if samePath(file.Path, path) {
					m.Item("セクションボード").Radio(a.corkboard.open && a.corkboard.headingPath != "").OnClick(func() {
						a.switchToCorkboardMode()
						a.corkboard.folder = folder
						a.showCorkHeadings(path)
					})
					break
				}
			}
		}
	}
	m.Item("キャンバス").Radio(a.home.canvas).Disabled(a.project == nil).OnClick(a.switchToCanvasMode)
	m.Item("エクスポート").Radio(a.exportStudio != nil).OnClick(a.switchToExportMode)
	m.Item("チェックポイント").Radio(a.checkpoints.studio != nil).Disabled(a.project == nil).OnClick(a.switchToCheckpointMode)
	for _, rs := range a.plugins.screens {
		screen := rs.screen
		if a.pluginIconForManifest(screen.PluginID, screen.Icon) == nil {
			continue
		}
		screenKey := screen.PluginID + ":" + screen.ID
		m.Item(screen.Title).Radio(a.plugins.screenOpen && a.plugins.activeScreenKey == screenKey).OnClick(func() {
			a.switchToPluginScreenMode(screenKey)
		})
	}
}

func (a *application) topbarModeSwitcher() {
	// Matches Then 6b8766b's .modeMenuButton in workspaceModes.css.
	c := ui.Current()
	base := a.palette.theme
	if base == nil {
		base = c.Theme()
	}
	modeLabel := a.screenModeLabel()
	// Terminal-style themes square the button off and drop the translucent fill.
	radius, fill := float32(6), base.Surface.Alpha(.72)
	if a.palette.def.tui {
		radius = float32(a.palette.def.radiusBtn)
	}
	if a.palette.def.tuiFrame {
		fill = base.Surface
	}
	if a.palette.defaultFolio && a.palette.topbar != nil {
		base = a.palette.topbar
		fill = base.Text.Alpha(.12)
	}
	btn := ui.ButtonBase().Key("topbar mode switcher").Role(ui.RoleButton).
		Label("画面モード："+modeLabel).Tooltip("画面モードを切り替え").
		Style(
			style.Height(a.palette.def.previewSize(26, 32)), style.MaxWidth(180), style.NoShrink(true),
			style.Padding(0, 6, 0, 8), style.Gap(6), buttonRadius(radius),
			style.BorderColor(base.Border), style.BorderWidth(1),
			style.Align(style.Center),
			style.Background(fill),
			style.Hover(style.Background(base.SurfaceHover)),
			style.Pressed(style.Background(base.SurfaceHover)),
		).FocusRingOffset(-2).Disabled(a.busy)
	if a.palette.def.glass {
		btn.Style(buttonRadius(13), style.BorderWidth(0), style.Background(style.Transparent), style.Padding(0, 5))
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
			ui.Icon(icon).Style(style.Width(15), style.Height(15), style.NoShrink(true), style.TextColor(ink))
		}
		ui.Text(modeLabel).Style(style.FontSize(a.palette.def.previewSize(12, 14)), style.TextColor(ink), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
		if chevron := writingIcons["chevronDown"]; chevron != nil {
			ui.Icon(chevron).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(ink))
		}
	})
	btn.PopoverMenuButton(a.modeMenu)
}

func (a *application) saveStatusInfo() (state, icon string, color style.Color) {
	tab := a.currentEditingTab()
	if tab == nil {
		return "", "", style.Palette.TextMuted
	}
	switch {
	case a.saving == tab:
		return "保存中", "↻", style.Palette.Warning
	case tab.save.autosaving:
		return "自動保存中", "↻", style.Palette.Warning
	case tab.saveError != "":
		return "保存失敗", "!", style.Palette.Danger
	case tab.editor.Dirty() || tab.file.Path == "":
		return "未保存", "↻", style.Palette.Warning
	default:
		return "保存済み", "✓", style.Palette.Success
	}
}

func (a *application) statusCharacterCountText() string {
	tab := a.currentEditingTab()
	if tab == nil {
		return "0文字"
	}
	s := a.settings
	curCount := tab.characters(s.countWhitespace, s.countCode)
	length := strconv.Itoa(curCount)
	if a.continuous.open {
		totalCount := a.continuousTotalCharacters()
		length = formatCount(curCount) + " / " + formatCount(totalCount)
	}
	if tab.editor.SelectedLength() > 0 {
		length = strconv.Itoa(tab.editor.SelectedCharacterCount(s.countWhitespace)) + " / " + length
	}
	return length + "文字"
}

// tuiFocusLine draws the inner line that turns a frame into a double line
// (╔═╗) while the focus is inside its group, as terminal windows mark the
// active one. inset is its distance from the group's edge; a negative one
// sits outside a frame whose own border is the group's.
func tuiFocusLine(inset float32) {
	ui.Box().Key("tui focus line").Style(style.Position(style.Absolute),
		style.Left(-inset), style.Right(-inset), style.Top(-inset), style.Bottom(-inset),
		style.BorderWidth(1), style.BorderColor(style.Transparent),
		style.GroupFocusWithin(style.BorderColor(style.Palette.Accent))).Role(ui.RoleNone).
		// The line only draws; the manuscript under it keeps the wheel and clicks.
		PassThrough(true)
}

func (a *application) statusbar() {
	a.statusbarRow(statusbarHeight).Style(style.Padding(0, 14)).Children(func() {
		a.statusLineThemed(func() { a.statusbarContent(false) })
	})
}

func (a *application) workspaceFooter() {
	a.statusbarRow(a.footerHeight()).Key("workspace footer").Children(func() {
		a.statusLineThemed(func() {
			ui.Dynamic(func() {
				_ = a.ui.taskbar.Get()
				_ = a.ui.app.Get()
				a.palette.glassControls(func() { a.panelTaskbar() })
			})
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
				a.statusbarContent(true)
			})
		})
	})
}

// statusLineThemed draws the footer in the theme's inverted status-line
// colors, the way terminal multiplexers and editors mark their bottom row.
func (a *application) statusLineThemed(children func()) {
	ui.Dynamic(func() {
		_ = a.ui.app.Get()
		if a.palette.statusLine == nil {
			children()
			return
		}
		ui.Themed(a.palette.statusLine).Key("status line").Style(
			style.Grow(1), style.MinWidth(0), style.Height(style.Fill),
			style.Background(style.Transparent),
		).Children(func() {
			ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.Gap(8), style.Align(style.Center)).Children(children)
		})
	})
}

func (a *application) statusbarRow(height float32) ui.Element {
	bar := ui.Row().Style(
		style.Height(height), style.NoShrink(true),
		style.Padding(0, 8), style.Gap(8),
		style.Align(style.Center), style.BorderWidth(1, 0, 0, 0),
		style.Background(func() style.Color {
			_ = a.ui.app.Get()
			if a.palette.backdrop || a.palette.acrylicOn() {
				return style.Transparent
			}
			return a.palette.status
		}),
		style.BorderColor(func() style.Color {
			_ = a.ui.app.Get()
			if a.palette.def.glass {
				return style.Transparent
			}
			if a.palette.backdrop {
				return a.palette.stroke
			}
			if a.palette.acrylicOn() {
				return a.palette.rimColor()
			}
			return style.Palette.Border
		}),
	)
	if a.palette.acrylicOn() {
		bar.Material(a.palette.barMaterial())
	}

	return bar
}

func (a *application) statusbarContent(joined bool) {
	saveState := func() {
		ui.Show(func() bool {
			_ = a.ui.status.Get()
			return a.currentEditingTab() != nil
		}, func() {
			group := ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).
				Role(ui.RoleGroup).Label("原稿ファイルの保存状態").Tooltip("原稿ファイルへの自動保存・手動保存の状態")
			group.Children(func() {
				ui.Text(func() string {
					_ = a.ui.status.Get()
					_, icon, _ := a.saveStatusInfo()
					return icon
				}).Style(
					style.FontSize(12),
					style.TextColor(func() style.Color {
						_ = a.ui.status.Get()
						_, _, color := a.saveStatusInfo()
						return color
					}),
					style.Width(12),
					style.NoShrink(true),
				).Role(ui.RoleNone)
				ui.Text(func() string {
					_ = a.ui.status.Get()
					state, _, _ := a.saveStatusInfo()
					return state
				}).Style(style.FontSize(a.palette.def.previewSize(11, 13)), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			})
		})
	}
	if !joined {
		saveState()
	}

	ui.Row().Key("status details").Style(style.MinWidth(0), style.Shrink(1), style.Gap(6), style.Align(style.Center), style.Overflow(style.Clip)).Children(func() {
		detailsKey := func() statusDetailsKey {
			_ = a.ui.status.Get()
			tab := a.currentEditingTab()
			k := statusDetailsKey{
				hasTab:         tab != nil,
				showPath:       a.showPath,
				hasCheckpoints: a.project != nil || a.toast != "" || a.toastAction != nil || a.overwriteToast != nil,
				pluginItems:    len(a.plugins.statusItems),
			}
			if tab != nil {
				k.path = tab.file.Path
				k.message = a.status
				if tab.saveError != "" {
					k.message = tab.saveError
					k.msgDanger = true
				}
			} else {
				k.message = a.status
			}
			return k
		}
		ui.DynamicOn(detailsKey, func(k statusDetailsKey) {
			if !k.hasTab {
				if k.message != "" {
					ui.Text(k.message).Style(style.FontSize(a.palette.def.previewSize(11, 13)), style.TextColor(style.Palette.TextMuted), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				}
				if !joined {
					a.checkpointStatus(false)
				}
				return
			}
			if k.showPath {
				path := k.path
				if path == "" {
					path = "保存先未指定"
				}
				ui.Text(path).Style(style.FontSize(a.palette.def.previewSize(11, 13)), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(250), style.MinWidth(0), style.Shrink(1)).Tooltip(path)
			}
			if k.message != "" {
				ink := style.Palette.TextMuted
				if k.msgDanger {
					ink = style.Palette.Danger
				}
				ui.Text(k.message).Style(style.FontSize(a.palette.def.previewSize(11, 13)), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Tooltip(k.message)
			}
			if !joined {
				a.checkpointStatus(false)
			}
		})
	})

	ui.Box().Style(style.Grow(1))

	ui.DynamicOn(func() int {
		_ = a.ui.status.Get()
		return len(a.plugins.statusItems)
	}, func(n int) {
		if n > 0 {
			a.pluginStatusItemsView()
			ui.Box().Style(style.Grow(1))
		}
	})
	ui.Show(func() bool {
		_ = a.ui.status.Get()
		tab := a.currentEditingTab()
		return a.continuous.open && a.settings.paged && a.continuous.view != nil || !a.continuous.open && tab != nil && tab.settings.paged && tab.settings.paperMode
	}, func() {
		ui.Text(func() string {
			_ = a.ui.status.Get()
			if !a.continuous.open {
				if tab := a.currentEditingTab(); tab != nil {
					cur, total := tab.editor.PageSummary()
					return fmt.Sprintf("%d / %dページ", cur, total)
				}
				return ""
			}
			if a.continuous.view == nil {
				return ""
			}
			curPage, totalPages := a.continuous.view.PageSummary()
			return fmt.Sprintf("%d / %dページ", curPage, totalPages)
		}).Style(style.FontSize(a.palette.def.previewSize(11, 13)), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
	})

	ui.Show(func() bool {
		_ = a.ui.status.Get()
		tab := a.currentEditingTab()
		return tab != nil && !tab.settings.paperMode && tab.settings.manuscript && tab.settings.msLines > 0
	}, func() {
		ui.Text(func() string {
			_ = a.ui.status.Get()
			tab := a.currentEditingTab()
			if tab == nil || !tab.settings.manuscript || tab.settings.msLines <= 0 {
				return ""
			}
			lines, per := tab.editor.Lines(), int(tab.settings.msLines)
			full, used := lines/per, lines%per
			sheets := math.Floor((float64(full)+float64(used)/float64(per))*10) / 10
			return fmt.Sprintf("原稿用紙 %.1f枚", sheets)
		}).Style(style.FontSize(a.palette.def.previewSize(11, 13)), style.TextColor(style.Palette.TextMuted), style.NoShrink(true)).Tooltip(func() string {
			_ = a.ui.status.Get()
			tab := a.currentEditingTab()
			if tab == nil || !tab.settings.manuscript || tab.settings.msLines <= 0 {
				return ""
			}
			lines, per := tab.editor.Lines(), int(tab.settings.msLines)
			full, used := lines/per, lines%per
			return fmt.Sprintf("%d枚と%d行（1枚%d行）", full, used, per)
		})
	})

	if joined {
		saveState()
	}
	ui.Text(func() string {
		_ = a.ui.status.Get()
		return a.statusCharacterCountText()
	}).Style(style.FontSize(a.palette.def.previewSize(11, 13)), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
	if joined {
		ui.Show(func() bool {
			_ = a.ui.status.Get()
			return a.showCheckpointStatus()
		}, func() {
			ui.Box().Style(style.Width(1), style.Height(12), style.NoShrink(true), style.Background(style.Palette.Border))
			a.checkpointStatus(true)
		})
		ui.Dynamic(func() {
			_ = a.ui.taskbar.Get()
			a.panelToggleAll()
		})
	}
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
