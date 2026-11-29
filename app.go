package main

import (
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
	"thennative/internal/metrics"
	"thennative/internal/notation"
	"thennative/internal/platform"
)

const defaultFontLabel = "標準の和文フォント"

const (
	topbarHeight           = 36
	tabbarHeight           = 35
	tabbarHoverStripHeight = 6
	taskbarHeight          = 24
	statusbarHeight        = 26
	reportHeight           = 22
)

var sampleLabels = []string{"1,000 字", "10,000 字", "100,000 字"}
var sampleLengths = []int{1000, 10000, 100000}

type writingSettings struct {
	family                         string
	headingFamily                  string
	customHeadingFont              bool
	size, lineHeight               float64
	verticalWidth, horizontalWidth float64
	typewriterPosition             float64
	horizontal, numbers            bool
	typewriter, guide              bool
	paged, verticalPageFlow        bool
	// Then's display settings (storedStateModel defaults).
	showComments, colorizeQuotes bool
	highlightLine, breakMarks    bool
	// Then's manuscript paper (ManuscriptSettings, same defaults).
	countWhitespace, countCode bool // 文字数の集計 (both on in Then)
	manuscript                 bool
	msChars, msLines, msSize   float64
	msGrid, msBoundaries       bool
}

func defaultWritingSettings() writingSettings {
	return writingSettings{
		family: defaultFontLabel, headingFamily: "Noto Sans JP", size: 15, lineHeight: 1.82,
		verticalWidth: 75, horizontalWidth: 75, typewriterPosition: 46,
		typewriter: true, guide: true, showComments: true,
		msChars: 20, msLines: 20, msSize: 21, msGrid: true, msBoundaries: true,
		countWhitespace: true, countCode: true,
	}
}

type manuscriptTab struct {
	scope             string
	editor            *editor.Editor
	file              document.File
	settings          writingSettings
	saveError         string
	report            *metrics.Sample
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
		*c = tabCount{tab.editor.Revision(), whitespace, code, notation.CountCharacters(tab.editor.Text().String(), whitespace, code), true}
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

func (tab *manuscriptTab) apply(s writingSettings) {
	if tab.settings == s {
		return
	}
	tab.settings = s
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
	tab.editor.SetFonts(family, headingFamily, float32(size))
	tab.editor.SetViewOptions(editor.ViewOptions{
		Horizontal: s.horizontal, LineNumbers: s.numbers, Typewriter: s.typewriter,
		TypewriterGuide: s.guide, LineHeight: float32(s.lineHeight),
		Measure: float32(measure / 100), TypewriterPosition: float32(s.typewriterPosition / 100),
		BlockInset: 48, HideComments: !s.showComments, ColorizeQuotes: s.colorizeQuotes,
		HighlightLine: s.highlightLine, LineBreakMarks: s.breakMarks, Manuscript: manuscript,
		Paged: s.paged, VerticalPageFlow: s.verticalPageFlow,
	})
}

type application struct {
	window                    *mygo.Window
	postFileResult            func(func())
	showOpenDialog            func(mygo.OpenDialogOptions) ([]string, error)
	tabs                      []*manuscriptTab
	active, saving, revealTab *manuscriptTab
	scopeActive               map[string]*manuscriptTab
	closed                    []document.File
	settings                  writingSettings
	search, quickFind         manuscriptSearch
	projectSearch             projectSearchState
	replacement               projectReplacement
	outline                   manuscriptOutline
	project                   *document.Project
	libraryDisplayName        string
	collapsedFolders          map[string]bool
	treeData                  *projectTreeData
	treeFilter                treeProgress
	collapsedFileOutlines     map[string]bool
	treeHeadingCollapsed      map[string]map[outlineHeadingKey]bool
	treeReference             treeReference
	treeSelect                treeSelection
	editorImages              map[string]*editorImage
	focusedFolder             string
	fileDialog                fileDialog
	panels                    writingPanels
	fonts                     []string
	theme                     string
	quickFindOpen             bool
	searchOptions             document.SearchOptions
	settingsOpen, showPath    bool
	settingsTab               int
	busy, allowClose          bool
	status                    string
	breadcrumb                breadcrumbState
	home                      scopeHomeState
	session                   sessionState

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

	// The auxiliary panels (properties_panel.go, scene_panel.go), and the
	// work's progress as last read or written.
	propertiesPane propertiesState
	scenePane      sceneState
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
	colors := writingColors(c.Theme().Dark && a.theme == "システム" || a.theme == "ダーク")
	c.SetTheme(colors.theme)
	theme := c.Theme()
	if a.portalOpen() {
		if a.setup != nil {
			a.setupView(c)
		} else {
			a.portalView(c)
		}
		a.libraryDialogs(c)
		a.promptDialog(c)
		return
	}
	a.trackEdits()
	a.noticeWindowFocus(c)
	a.updateLinkIndex()
	a.dropStaleSplit()
	a.shortcuts(c)
	ui.Column(c).Fill().Background(theme.Background).Children(func() {
		a.topbar(c)
		tab := a.active
		if a.checkpoints.studio != nil {
			width, _ := c.Size()
			ui.Column(c.Key("checkpoint area")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() { a.checkpointStudioView(c, width) })
			a.statusbar(c, colors.status)
			return
		}
		showTabs := a.showDocumentTabs()
		hoverTabs := showTabs && a.documentTabsDisplayMode() == tabsDisplayHover
		tabsHeight := float32(0)
		switch {
		case showTabs && !hoverTabs:
			tabsHeight = tabbarHeight
			a.tabbar(c, colors.tabs, false)
		case hoverTabs:
			tabsHeight = tabbarHoverStripHeight
			ui.Box(c.Key("tabbar hover spacer")).Height(tabbarHoverStripHeight).Shrink(0).FillWidth()
		}
		if tab != nil || a.project != nil {
			width, height := c.Size()
			height -= topbarHeight + tabsHeight + taskbarHeight + statusbarHeight
			if tab != nil && tab.report != nil {
				height -= reportHeight
			}
			ui.Column(c.Key("writing area")).Grow(1).MinHeight(0).FillWidth().Clip().Children(func() {
				switch {
				case a.home.canvas:
					a.canvasView(c)
				case tab != nil:
					a.documentPanes(c, tab, width)
				case a.project != nil:
					a.scopeHome(c, width, max(0, height))
				}
				a.panelLayer(c, tab, width, max(0, height))
			})
		}
		a.panelTaskbar(c)
		a.statusbar(c, colors.status)
		if hoverTabs {
			a.hoverTabbar(c, colors.tabs)
		}
	})
	a.settingsView(c)
	a.projectReplaceDialogs(c)
	a.libraryDialogs(c)
	a.fileDialogs(c)
	a.scopeDialogs(c)
	a.checkpointDetailsDialog(c)
	a.materialLinkDialog(c)
	a.tablePaletteView(c)
	a.notationDialog(c)
	a.tidyDialog(c)
	a.promptDialog(c)
	for _, tab := range a.tabs {
		if notice := tab.editor.TakeNotice(); notice != "" {
			a.showToast(notice)
		}
	}
	a.takeNotationRequests()
	a.takeTidyRequests()
	a.trackEdits() // edits made by this frame's dialogs wait too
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
	reopen := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyT)
	measure := c.Shortcut(0, ui.KeyF8)
	find := c.Shortcut(ui.Cmd, ui.KeyF)
	outline := c.Shortcut(ui.Cmd|ui.Shift, ui.KeyO)
	comments := c.Shortcut(ui.Cmd|ui.Shift, ui.KeySlash)
	palette := c.Shortcut(ui.Cmd, ui.KeyP)
	if a.tablePalette.open || a.tablePalette.insert || a.notation.open || a.tidy.open {
		return
	}
	if a.busy || a.prompt.open || a.linkChoice.open || a.settingsOpen || a.replacement.detailsOpen || a.choice.open || a.importResult.open || a.fileDialog.open || a.home.work.open || a.home.createOpen || a.checkpoints.edit != nil ||
		a.checkpoints.studio != nil && a.checkpoints.studio.confirm != nil {
		return
	}
	switch {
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
	case reopen:
		a.reopenTab()
	case measure:
		a.measure()
	case find:
		a.openQuickFind()
	case outline:
		a.toggleOutline()
	}
}

func (a *application) topbar(c *ui.Context) {
	t := c.Theme()
	title := c.TitleBar()
	ui.Row(c).Height(topbarHeight).Shrink(0).Padding(0, title.Right+10, 0, title.Left+8).Gap(8).
		Background(t.Background).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).
		AlignItems(ui.Center).Children(func() {
		chromeButton(c, "menu", "ファイルメニュー", 24, 24, a.busy).
			PopoverMenuButton(a.fileMenu)
		a.breadcrumbs(c, title.Left+title.Right)
		direction, label := "vertical", "横書きに切り替え"
		if a.settings.horizontal {
			direction, label = "horizontal", "縦書きに切り替え"
		}
		if a.project != nil && a.checkpoints.studio == nil {
			chromeButton(c, "checkpointAdd", "今の状態を保存点にする（Ctrl+Shift+S）", 24, 24, a.busy).OnClick(a.quickCheckpoint)
		}
		if chromeButton(c, direction, label, 24, 24, a.busy).Clicked() {
			a.settings.horizontal = !a.settings.horizontal
			a.focusManuscript()
		}
		chromeButton(c, "theme", "テーマを選択", 24, 24, a.busy).PopoverMenuButton(func(m *ui.Menu) {
			for _, name := range []string{"システム", "ライト", "ダーク"} {
				if m.Item(name).Radio(a.theme == name).Chosen() {
					a.theme = name
					a.focusManuscript()
				}
			}
		})
		settings := chromeButton(c, "settings", "設定", 24, 24, a.busy)
		if settings.Clicked() {
			a.openSettings()
		}
	})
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
	// Tauri offers these in the command palette and the mode switcher.
	if m.Item("今の状態を保存点にする").Shortcut(ui.Cmd|ui.Shift, ui.KeyS).Disabled(a.project == nil).Chosen() {
		a.quickCheckpoint()
	}
	if m.Item("チェックポイントを開く").Disabled(a.project == nil).Chosen() {
		a.openCheckpointStudio("")
	}
	m.Separator()
	m.Submenu("性能試料を開く", func(samples *ui.Menu) {
		for i, label := range sampleLabels {
			if samples.Item(label).Chosen() {
				a.openSample(i)
			}
		}
	})
	if m.Item("計測").Shortcut(0, ui.KeyF8).Chosen() {
		a.measure()
	}
}

func (a *application) hoverTabbar(c *ui.Context, background ui.Color) {
	// Then's documentTabsHoverZone: a 6 DIP trigger strip expands into the full
	// 35 DIP tab bar overlaid over the top of the writing area while hovered or
	// focused, staying beneath modals.
	zone := ui.Box(c.Key("tabbar hover zone")).Absolute().Top(topbarHeight).Left(0).Right(0).ZIndex(20)
	blocked := a.navigationDisabled() || a.tablePalette.open || a.tablePalette.insert ||
		a.notation.open || a.tidy.open || a.prompt.open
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
						if active {
							ui.Box(c).Height(2).Shrink(0).FillWidth().Background(t.Accent)
						}
					})
					bar.ContextMenu(func(m *ui.Menu) {
						if a.canSplit(tab) {
							label := "隣のペインで開く"
							if tab == a.active {
								label = "左右に分割"
							}
							if m.Item(label).Disabled(a.busy).Chosen() {
								a.openTabBeside(tab)
							}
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

func (a *application) statusbar(c *ui.Context, background ui.Color) {
	tab := a.active
	t := c.Theme()
	ui.Row(c).Height(statusbarHeight).Shrink(0).Padding(0, 14).Gap(8).Background(background).
		BorderColor(t.Border).BorderWidth(1, 0, 0, 0).AlignItems(ui.Center).Children(func() {
		if tab == nil {
			ui.Text(c, a.status).FontSize(11).TextColor(t.TextMuted).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
			a.checkpointStatus(c)
			ui.Box(c).Grow(1)
			ui.Text(c, "0文字").FontSize(11).TextColor(t.TextMuted)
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
		s := a.settings
		length := strconv.Itoa(tab.characters(s.countWhitespace, s.countCode))
		if tab.editor.SelectedLength() > 0 {
			length = strconv.Itoa(notation.CountSelection(tab.editor.SelectedText(), s.countWhitespace)) + " / " + length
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
	if tab != nil && tab.report != nil {
		ui.Text(c, reportText(*tab.report)).FontSize(11).TextColor(t.TextMuted).
			Height(reportHeight).Shrink(0).Padding(2, 12, 5).SingleLine().Ellipsis("…")
	}
}

func (a *application) measure() {
	if a.active == nil {
		return
	}
	a.status = ""
	sample := a.active.editor.Sample()
	a.active.report = &sample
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

func reportText(s metrics.Sample) string {
	duration := func(d time.Duration, ok bool) string {
		if !ok {
			return "未計測"
		}
		if d <= 0 {
			return "分解能未満"
		}
		return d.String()
	}
	layout := duration(s.Layout, s.LayoutOK)
	if s.LayoutOK {
		layout += fmt.Sprintf(" (%s 段落 / %s 字)", formatCount(s.Paragraphs), formatCount(s.Runes))
	}
	draw := duration(s.Draw, s.DrawOK)
	if s.DrawOK {
		draw += fmt.Sprintf(" (%s セル)", formatCount(s.DrawCells))
	}
	heap := "未計測"
	if s.HeapOK {
		heap = fmt.Sprintf("%.2f MiB", float64(s.HeapBytes)/(1024*1024))
	}
	return fmt.Sprintf("編集 %s　　組版 %s　　描画CPU %s　　Go ヒープ %s",
		duration(s.Edit, s.EditOK), layout, draw, heap)
}
