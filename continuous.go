package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

type continuousState struct {
	open          bool
	folder        string
	signature     string
	view          *editor.ContinuousView
	sections      []*continuousSection
	activePath    string
	activeHeading int
	quickFind     continuousQuickFindState
}

type continuousSection struct {
	path  string
	name  string
	tab   *manuscriptTab
	owned bool // true when created only for continuous editing (not yet in a.tabs)
}

type continuousMatch struct {
	secIdx int
	match  document.Match
}

type continuousQuickFindState struct {
	query       string
	options     document.SearchOptions
	snapshots   []ui.TextSnapshot
	matches     []continuousMatch
	activeIndex int
}

// currentEditingTab returns the active section's tab when in continuous mode,
// or the active document tab otherwise.
func (a *application) currentEditingTab() *manuscriptTab {
	if a.corkboard.open && a.corkboard.sectionEdit != nil && a.corkboard.sectionEdit.tab != nil {
		return a.corkboard.sectionEdit.tab
	}
	if a.continuous.open {
		if sec := a.continuousActiveSection(); sec != nil {
			return sec.tab
		}
		return nil
	}
	return a.active
}

func (a *application) continuousActiveSection() *continuousSection {
	c := &a.continuous
	if !c.open || len(c.sections) == 0 {
		return nil
	}
	idx := 0
	if c.view != nil {
		idx = c.view.ActiveIndex()
	}
	if idx < 0 || idx >= len(c.sections) {
		idx = 0
	}
	return c.sections[idx]
}

func (a *application) continuousHasTab(tab *manuscriptTab) bool {
	if !a.continuous.open || tab == nil {
		return false
	}
	for _, sec := range a.continuous.sections {
		if sec.tab == tab {
			return true
		}
	}
	return false
}

// allTrackedTabs returns every open tab plus any continuous-only section tab so
// autosave, recovery, and edit tracking cover continuous edits identically.
func (a *application) allTrackedTabs() []*manuscriptTab {
	if !a.continuous.open || len(a.continuous.sections) == 0 {
		return a.tabs
	}
	out := make([]*manuscriptTab, 0, len(a.tabs)+len(a.continuous.sections))
	out = append(out, a.tabs...)
	for _, sec := range a.continuous.sections {
		if sec.owned && sec.tab != nil {
			out = append(out, sec.tab)
		}
	}
	return out
}

// continuousFolderFiles returns all manuscript files under folder (recursively,
// in binder order, excluding material folders and material files).
func (a *application) continuousFolderFiles(folder string) []document.ProjectEntry {
	if a.project == nil || folder == "" {
		return nil
	}
	var rootEntries []document.ProjectEntry
	if samePath(folder, a.project.Path) {
		rootEntries = a.project.Entries
	} else {
		var find func([]document.ProjectEntry) ([]document.ProjectEntry, bool)
		find = func(entries []document.ProjectEntry) ([]document.ProjectEntry, bool) {
			for _, entry := range entries {
				if !entry.Folder {
					continue
				}
				if samePath(entry.Path, folder) {
					return entry.Children, true
				}
				if sub, ok := find(entry.Children); ok {
					return sub, true
				}
			}
			return nil, false
		}
		rootEntries, _ = find(a.project.Entries)
	}
	var out []document.ProjectEntry
	var walk func([]document.ProjectEntry)
	walk = func(entries []document.ProjectEntry) {
		for _, entry := range entries {
			if entry.Folder {
				walk(entry.Children)
				continue
			}
			if a.project.FileRole(entry.Path) == "material" {
				continue
			}
			out = append(out, entry)
		}
	}
	walk(rootEntries)
	return out
}

func (a *application) openContinuousMode(folder string) {
	if a.project == nil {
		return
	}
	if a.activeComposing() {
		return
	}
	target := a.manuscriptFolderOf(folder)
	if target == "" {
		target = a.manuscriptFolderOf(a.focusedFolder)
	}
	if target == "" && a.active != nil && a.active.file.Path != "" {
		target = a.manuscriptFolderOf(filepath.Dir(a.active.file.Path))
	}
	if target == "" {
		target = a.project.Path
	}
	a.commitCorkboardEdit()
	a.closeDocumentSplit()
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.closePluginScreen()
	a.home.canvas = false
	a.corkboard.open = false
	if a.active != nil && a.continuous.activePath == "" {
		a.continuous.activePath = a.active.file.Path
	}
	a.continuous.open = true
	a.continuous.folder = target
	a.continuous.signature = ""
	if a.continuous.view == nil {
		a.continuous.view = editor.NewContinuousView()
	}
	a.syncContinuousSections()
	if a.continuous.view != nil {
		a.continuous.view.Focus()
	}
	a.bumpApp()
}

func (a *application) closeContinuousMode() {
	c := &a.continuous
	if !c.open {
		return
	}
	if c.view != nil {
		c.view.Detach()
	}
	for _, sec := range c.sections {
		if sec.owned && sec.tab != nil {
			// Preserve any unsaved or in-flight edits by promoting the section
			// to a normal tab so edits are never discarded.
			if sec.tab.editor.Dirty() || sec.tab.save.autosaving || sec.tab.save.conflict {
				a.tabs = append(a.tabs, sec.tab)
			}
		} else if sec.tab != nil {
			sec.tab.editor.SetPassive(false)
		}
	}
	c.open = false
	c.sections = nil
	c.signature = ""
	c.quickFind = continuousQuickFindState{}
	a.bumpApp()
}

func (a *application) openContinuousSectionAsTab(index int) {
	c := &a.continuous
	if !c.open || index < 0 || index >= len(c.sections) {
		return
	}
	sec := c.sections[index]
	tab := sec.tab
	if sec.owned && tab != nil {
		// Promote to a regular tab before closing continuous mode so undo
		// history, caret position, and unsaved edits transfer seamlessly.
		sec.owned = false
		a.insertTabAfter(tab, a.active)
	}
	a.closeContinuousMode()
	if tab != nil {
		a.selectTab(tab)
	}
	a.bumpApp()
}

func (a *application) bumpContinuousSelection() {
	if tab := a.currentEditingTab(); tab != nil {
		a.continuous.activeHeading = a.continuousHeadingLine(tab)
	} else {
		a.continuous.activeHeading = -1
	}
	a.syncPluginHost()
	a.bumpScreen()
	a.bumpTopbar()
	a.bumpPanels()
	a.bumpStatus()
	if a.panels.search.status == panelOpen {
		a.search.bump()
	}
}

func (a *application) continuousHeadingLine(tab *manuscriptTab) int {
	if tab == nil || tab.file.Path == "" {
		return -1
	}
	a.outline.update(tab.editor.CommittedText())
	idx := a.outline.headingAt(tab.editor.CaretLine())
	if idx < 0 || idx >= len(a.outline.headings) {
		return -1
	}
	return a.outline.headings[idx].Line
}

func (a *application) handleContinuousFolderClick(folder string) bool {
	if !a.continuous.open {
		return false
	}
	target := a.manuscriptFolderOf(folder)
	if target == "" {
		return false
	}
	a.focusedFolder = target
	if !samePath(a.continuous.folder, target) {
		a.continuous.folder = target
		a.continuous.signature = ""
		a.syncContinuousSections()
		a.syncContinuousSectionSettings()
		a.bumpContinuousSelection()
	}
	return true
}

func (a *application) handleContinuousFileClick(path string) bool {
	if !a.continuous.open || path == "" {
		return false
	}
	for i, sec := range a.continuous.sections {
		if samePath(sec.path, path) {
			a.continuous.activePath = sec.path
			if a.continuous.view != nil {
				a.continuous.view.JumpToSection(i, true)
			}
			a.bumpContinuousSelection()
			return true
		}
	}
	return false
}

func (a *application) handleContinuousHeadingClick(path string, jump func(*manuscriptTab)) bool {
	if !a.continuous.open || path == "" {
		return false
	}
	for i, sec := range a.continuous.sections {
		if samePath(sec.path, path) {
			a.continuous.activePath = sec.path
			if a.continuous.view != nil {
				a.continuous.view.SetActive(i, false)
			}
			if jump != nil {
				jump(sec.tab)
			}
			if a.continuous.view != nil {
				a.continuous.view.RevealActive(false)
				a.continuous.view.Focus()
			}
			a.bumpContinuousSelection()
			return true
		}
	}
	return false
}

func (a *application) syncContinuousSections() {
	c := &a.continuous
	if !c.open || a.project == nil {
		return
	}
	folder := a.manuscriptFolderOf(c.folder)
	if folder == "" {
		folder = a.project.Path
		c.folder = folder
	}
	entries := a.continuousFolderFiles(folder)
	var sig strings.Builder
	sig.WriteString(folder)
	for _, e := range entries {
		sig.WriteByte('\x00')
		sig.WriteString(e.Path)
	}
	signature := sig.String()
	if signature == c.signature && len(c.sections) == len(entries) {
		return
	}
	c.signature = signature

	// Preserve existing continuous sections by path so edits/undo stay intact.
	prevByPath := make(map[string]*continuousSection, len(c.sections))
	for _, sec := range c.sections {
		prevByPath[projectSearchPath(sec.path)] = sec
	}
	if c.view != nil {
		c.view.Detach()
	}

	nextSections := make([]*continuousSection, 0, len(entries))
	used := make(map[string]bool, len(entries))
	for _, entry := range entries {
		key := projectSearchPath(entry.Path)
		used[key] = true
		// Prefer an already-open tab in a.tabs for real-time sharing.
		var openTab *manuscriptTab
		for _, t := range a.tabs {
			if t.file.Path != "" && samePath(t.file.Path, entry.Path) {
				openTab = t
				break
			}
		}
		if openTab != nil {
			nextSections = append(nextSections, &continuousSection{
				path:  entry.Path,
				name:  entry.Name,
				tab:   openTab,
				owned: false,
			})
			continue
		}
		if prev, ok := prevByPath[key]; ok && prev.owned && prev.tab != nil {
			prev.path = entry.Path
			prev.name = entry.Name
			nextSections = append(nextSections, prev)
			continue
		}
		text, file, err := document.Read(entry.Path)
		if err != nil {
			continue
		}
		tab := a.newTab(text, file)
		nextSections = append(nextSections, &continuousSection{
			path:  entry.Path,
			name:  entry.Name,
			tab:   tab,
			owned: true,
		})
	}
	// Promote any dropped owned section that still has unsaved edits.
	for key, prev := range prevByPath {
		if !used[key] && prev.owned && prev.tab != nil {
			if prev.tab.editor.Dirty() || prev.tab.save.autosaving || prev.tab.save.conflict {
				a.tabs = append(a.tabs, prev.tab)
			}
		}
	}

	c.sections = nextSections
	activeIdx := 0
	for i, sec := range c.sections {
		if c.activePath != "" && samePath(sec.path, c.activePath) {
			activeIdx = i
			break
		}
	}
	if len(c.sections) > 0 {
		c.activePath = c.sections[activeIdx].path
	} else {
		c.activePath = ""
	}

	if c.view == nil {
		c.view = editor.NewContinuousView()
	}
	viewSections := make([]editor.ContinuousSection, len(c.sections))
	for i, sec := range c.sections {
		viewSections[i] = editor.ContinuousSection{
			ID:     sec.path,
			Title:  sec.name,
			Editor: sec.tab.editor,
		}
	}
	c.view.OnActiveChange = func(index int) {
		if index >= 0 && index < len(c.sections) {
			c.activePath = c.sections[index].path
			a.bumpContinuousSelection()
		}
	}
	c.view.OnOpenSingle = func(index int) {
		a.openContinuousSectionAsTab(index)
	}
	c.view.SetSections(viewSections, activeIdx)
	if len(c.sections) > 0 {
		c.activeHeading = a.continuousHeadingLine(c.sections[activeIdx].tab)
	} else {
		c.activeHeading = -1
	}
}

func (a *application) syncContinuousSectionSettings() {
	cv := a.continuous.view
	if cv == nil || len(a.continuous.sections) == 0 {
		return
	}
	scale := a.uiScale()
	cmds := a.pluginSelectionCommands()
	var pluginItems []editor.PluginMenuItem
	if len(cmds) > 0 {
		pluginItems = make([]editor.PluginMenuItem, 0, len(cmds))
		for _, cmd := range cmds {
			cmdCopy := cmd
			pluginItems = append(pluginItems, editor.PluginMenuItem{
				Label: cmdCopy.Title,
				Run:   func() { a.executePluginCommand(cmdCopy.PluginID, cmdCopy.ID) },
			})
		}
	}
	index := a.links.index
	for _, sec := range a.continuous.sections {
		tab := sec.tab
		tab.apply(a.settings, scale)
		file, indexed := index.File(tab.file.Path)
		enabled := a.project != nil && tab.file.Path != "" && within(tab.file.Path, a.project.Path) && (index == nil || indexed)
		tabRef := tab
		tab.editor.SetLinks(enabled, file.Note, index, func(link editor.BodyLink) {
			a.activateBodyLink(tabRef, link)
		})
		tab.editor.SetImages(tab.file.Path, a.editorImage)
		tab.editor.SetExtraContextMenu(func(m *ui.Menu) {
			a.populateEditorTextTemplateMenu(m, tabRef.editor)
		})
		tab.editor.SetPluginSelectionMenu(pluginItems)
	}
	if !a.focusMode && a.palette.floatingCard && a.palette.def.radiusCard > 0 {
		cv.SetScrollbarInset(a.palette.def.radiusCard * .85)
	} else {
		cv.SetScrollbarInset(0)
	}
}

func (a *application) continuousTotalCharacters() int {
	s := a.settings
	total := 0
	for _, sec := range a.continuous.sections {
		if sec.tab != nil {
			total += sec.tab.characters(s.countWhitespace, s.countCode)
		}
	}
	return total
}

func (a *application) continuousView(width float32) {
	a.syncContinuousSections()
	a.syncContinuousSectionSettings()

	type continuousSyncRev struct {
		app, screen uint64
	}
	ui.Watch(func() continuousSyncRev {
		return continuousSyncRev{app: a.ui.app.Get(), screen: a.ui.screen.Get()}
	}, func(_, _ continuousSyncRev) {
		if a.continuous.open {
			a.syncContinuousSections()
			a.syncContinuousSectionSettings()
		}
	})

	ui.DynamicOn(func() bool {
		_ = a.ui.screen.Get()
		return len(a.continuous.sections) == 0 || a.continuous.view == nil
	}, func(empty bool) {
		if empty {
			emptyBody := func() {
				ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Children(func() {
					ui.Text("このフォルダーに原稿がありません").Style(style.FontSize(14), style.FontWeight(600), style.TextColor(style.Palette.Text))
					ui.Text("ファイル・見出しパネルから別のフォルダーを選ぶか、本文モードで原稿を作成してください。").
						Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				})
			}
			if !a.focusMode && a.palette.floatingCard {
				cardRadius := a.palette.def.radiusCard
				ui.Column().Key("continuous empty stage").Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8), style.Background(a.palette.stageBackground())).Children(func() {
					cardShell := ui.Column().Key("continuous empty card shadow").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Radius(cardRadius), style.Background(style.Palette.
						Surface))
					applyThemeShadow(cardShell, a.palette.def.shadowCard)
					if a.palette.cardBorderWidth > 0 {
						cardShell.Style(style.BorderWidth(a.palette.cardBorderWidth), style.BorderColor(style.Palette.Border))
					}
					cardShell.Children(func() {
						ui.Column().Key("continuous empty card").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Radius(cardRadius), style.Overflow(style.Clip)).Children(func() {
							a.continuousHeaderBar(true)
							emptyBody()
						})
					})
				})
				return
			}
			ui.Column().Key("continuous empty").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
				if !a.focusMode {
					a.continuousHeaderBar(false)
				}
				emptyBody()
			})
			return
		}

		cv := a.continuous.view
		a.syncContinuousSectionSettings()
		busyFn := func() bool {
			_ = a.ui.app.Get()
			return a.busy
		}

		drawCanvas := func() {
			if a.palette.editorGrad != nil {
				cv.SetTransparentBackground(true)
				container := ui.Box().Key("continuous grad").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill), ui.GradientFill(*a.palette.editorGrad))
				container.Children(func() {
					if rg := a.palette.editorRadial; rg != nil {
						glow := style.Hex(rg.color).Alpha(rg.alpha)
						ui.Box().Key("continuous radial").Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.ZIndex(0), ui.GradientFill(ui.RadialGradient{
							Center: ui.Point{X: rg.cx, Y: rg.cy},
							Stops: []ui.GradientStop{
								{Color: glow, At: 0},
								{Color: style.Transparent, At: rg.radiusFrac},
							},
						}))
					}
					ui.Column().Key("continuous fg").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill), style.ZIndex(1)).Children(func() {
						if a.editorTheme != nil {
							ui.Themed(a.editorTheme).Key("continuous theme").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Transparent)).Children(func() {
								cv.WritingViewBound(busyFn)
							})
						} else {
							cv.WritingViewBound(busyFn)
						}
					})
				})
				return
			}
			cv.SetTransparentBackground(false)
			if a.editorTheme != nil {
				ui.Themed(a.editorTheme).Key("continuous theme").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(a.editorTheme.Background)).Children(func() {
					cv.WritingViewBound(busyFn)
				})
				return
			}
			ui.Column().Key("continuous editor").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				cv.WritingViewBound(busyFn)
			})
		}

		ui.Column().Key("continuous mode").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			if !a.focusMode && a.palette.floatingCard {
				cardRadius := a.palette.def.radiusCard
				cardBg := style.Palette.Surface
				if a.palette.editor != nil {
					cardBg = a.palette.editor.Background
				}
				ui.Column().Key("continuous stage").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(8), style.Background(a.palette.stageBackground())).Children(func() {
					cardShell := ui.Column().Key("continuous card shadow").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Radius(cardRadius), style.Background(cardBg))
					applyThemeShadow(cardShell, a.palette.def.shadowCard)
					if a.palette.cardBorderWidth > 0 {
						cardShell.Style(style.BorderWidth(a.palette.cardBorderWidth), style.BorderColor(style.Palette.Border))
					}
					if a.palette.def.tui {
						cardShell.Style(style.FocusWithin(style.BorderColor(style.Palette.Accent)))
					}
					cardShell.Children(func() {
						ui.Column().Key("continuous card").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Radius(cardRadius), style.Overflow(style.Clip)).Children(func() {
							if a.editorTheme != nil {
								ui.Themed(a.editorTheme).Key("continuous header theme").Style(style.Width(style.Fill), style.NoShrink(true)).Children(func() {
									a.continuousHeaderBar(true)
								})
							} else {
								a.continuousHeaderBar(true)
							}
							drawCanvas()
						})
						if a.palette.def.isGraph() {
							a.sheetEntrance(cv.PageSummary, motionTime{})
						}
					})
				})
			} else {
				if !a.focusMode {
					a.continuousHeaderBar(false)
				}
				ui.Column().Key("continuous body").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Overflow(style.Clip)).Children(drawCanvas)
			}
		})
	})
}

func (a *application) continuousHeaderBar(inCard bool) {
	height, padX := float32(32), float32(12)
	bg := portalColors().band
	if inCard {
		height = 34
		if a.palette.def.radiusCard >= 12 {
			padX = 16
		}
		if a.palette.editorGrad != nil {
			bg = style.Transparent
		} else if a.palette.editor != nil {
			bg = a.palette.editor.Background
		} else {
			bg = style.Palette.Surface
		}
	}
	ui.Row().Key("continuous header").Style(style.Height(height), style.Width(style.Fill), style.NoShrink(true), style.Padding(0, padX), style.Gap(8), style.Align(style.Center), style.Background(bg), style.BorderColor(style.Palette.
		Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Dynamic(func() {
			_ = a.ui.screen.Get()
			_ = a.ui.app.Get()
			folderName := a.corkboardFolderName(a.continuous.folder)
			active := a.continuousActiveSection()
			ui.Text("連続編集").Style(style.FontSize(11), style.FontWeight(650), style.TextColor(style.Palette.Accent), style.NoShrink(true))
			ui.Textf("%s（%dファイル）", folderName, len(a.continuous.sections)).
				Style(style.FontSize(12), style.FontWeight(600), style.TextColor(style.Palette.Text), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			if active != nil {
				ui.Text("編集中："+active.name).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(1, 7), style.Radius(4), style.Background(style.Palette.
					Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
					Border), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			}
			ui.Box().Style(style.Grow(1))
			if active != nil {
				ui.ButtonBase().Key("continuous open single").Role(ui.RoleButton).
					Label("単独タブで開く").Tooltip("現在編集中のファイルを本文モードの単独タブで開く").
					Disabled(a.busy).
					Style(
						style.Height(22), style.Padding(0, 8), buttonRadius(4),
						style.BorderWidth(1), style.BorderColor(style.Palette.Border),
						style.Background(style.Palette.Surface), style.Align(style.Center),
						style.Hover(style.Background(style.Palette.SurfaceHover)),
					).
					Children(func() {
						ui.Text("単独タブで開く").Style(style.FontSize(11), style.TextColor(style.Palette.Text), style.SingleLine(true)).Role(ui.RoleNone)
					}).
					OnClick(func() {
						if a.continuous.view != nil {
							a.openContinuousSectionAsTab(a.continuous.view.ActiveIndex())
						}
					})
			}
		})
	})
}

// --- Cross-file quick find (Ctrl/⌘+F) in continuous mode ------------------

func (a *application) updateContinuousQuickFind(options document.SearchOptions, limit int) {
	qf := &a.continuous.quickFind
	query := document.Normalize(a.quickFind.query)
	sections := a.continuous.sections
	same := qf.query == query && qf.options == options && len(qf.snapshots) == len(sections)
	if same {
		for i, sec := range sections {
			if qf.snapshots[i] != sec.tab.editor.CommittedText() {
				same = false
				break
			}
		}
	}
	if same {
		return
	}
	if qf.query != query {
		qf.activeIndex = 0
	}
	qf.query, qf.options = query, options
	qf.snapshots = make([]ui.TextSnapshot, len(sections))
	qf.matches = qf.matches[:0]
	for i, sec := range sections {
		snap := sec.tab.editor.CommittedText()
		qf.snapshots[i] = snap
		if query == "" {
			continue
		}
		remaining := 0
		if limit > 0 {
			remaining = limit - len(qf.matches)
			if remaining <= 0 {
				continue
			}
		}
		res := document.FindMatches(snap.String(), query, options, remaining)
		for _, m := range res.Matches {
			qf.matches = append(qf.matches, continuousMatch{secIdx: i, match: m})
		}
	}
	qf.activeIndex = min(qf.activeIndex, max(0, len(qf.matches)-1))
}

func (a *application) moveContinuousQuickFind(delta int) {
	qf := &a.continuous.quickFind
	n := len(qf.matches)
	if n == 0 || a.continuous.view == nil {
		return
	}
	qf.activeIndex = (qf.activeIndex + delta + n) % n
	m := qf.matches[qf.activeIndex]
	if m.secIdx >= 0 && m.secIdx < len(a.continuous.sections) {
		a.continuous.view.SelectSectionMatch(m.secIdx, m.match)
	}
}

func (a *application) replaceContinuousQuickFind(all bool) {
	qf := &a.continuous.quickFind
	n := len(qf.matches)
	if n == 0 || a.navigationDisabled() || a.activeComposing() || a.continuous.view == nil {
		return
	}
	replacement := a.quickFind.replacement
	if all {
		options := document.SearchOptions{IncludeComments: a.searchOptions.IncludeComments}
		totalCount := 0
		for _, sec := range a.continuous.sections {
			snap := sec.tab.editor.CommittedText()
			res := document.FindMatches(snap.String(), qf.query, options, 0)
			if len(res.Matches) == 0 {
				continue
			}
			value, count := res.ReplaceAll(replacement)
			if count > 0 {
				sec.tab.editor.ReplaceSearchBody(value)
				totalCount += count
			}
		}
		qf.activeIndex = 0
		if totalCount > 0 {
			a.status = fmt.Sprintf("%d件を置換しました", totalCount)
		} else {
			a.status = "置換できる一致がありません"
		}
		a.continuous.view.Focus()
		return
	}
	m := qf.matches[qf.activeIndex]
	if m.secIdx >= 0 && m.secIdx < len(a.continuous.sections) {
		sec := a.continuous.sections[m.secIdx]
		a.continuous.view.SetActive(m.secIdx, false)
		sec.tab.editor.ReplaceSearchMatch(m.match, replacement)
		qf.activeIndex = min(qf.activeIndex, max(0, n-2))
		a.continuous.view.RevealActive(false)
		a.continuous.view.Focus()
	}
}

func (a *application) continuousQuickFindView(disabled bool) {
	s := &a.quickFind
	ui.Row().Style(style.Height(34), style.Align(style.Center)).Children(func() {
		s.field("連続表示内を検索", disabled, a.bumpModals).
			OnSubmit(func() { a.moveContinuousQuickFind(1); a.bumpModals() }).
			Style(style.Height(34), style.Padding(0, 14), style.FontSize(14)).
			OnShortcut(ui.Shift, ui.KeyEnter, func() { a.moveContinuousQuickFind(-1); a.bumpModals() })
		ui.Dynamic(func() {
			_ = a.ui.modals.Get()
			a.updateContinuousQuickFind(document.SearchOptions{IncludeComments: a.searchOptions.IncludeComments}, 1000)
			qf := &a.continuous.quickFind
			n := len(qf.matches)
			unavailable := disabled || n == 0
			ui.Row().Style(style.Width(54), style.NoShrink(true), style.Justify(style.Center)).Children(func() {
				if s.query != "" {
					count := "0/0"
					if n > 0 {
						count = fmt.Sprintf("%d/%d", qf.activeIndex+1, n)
					}
					ui.Text(count).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
				}
			})
			findButton("↑", "前の一致", 34, 34, 16, unavailable, true, false).
				OnClick(func() { a.moveContinuousQuickFind(-1); a.bumpModals() })
			findButton("↓", "次の一致", 34, 34, 16, unavailable, true, false).
				OnClick(func() { a.moveContinuousQuickFind(1); a.bumpModals() })
			findButton("//", "コメントを含む", 34, 34, 16, disabled, true, a.searchOptions.IncludeComments).
				Checked(a.searchOptions.IncludeComments).OnClick(func() { a.searchOptions.IncludeComments = !a.searchOptions.IncludeComments; a.bumpModals() })
			label := "置換を表示"
			if s.showReplace {
				label = "置換を隠す"
			}
			findButton("≡", label, 34, 34, 16, disabled, true, s.showReplace).Expanded(s.showReplace).
				OnClick(func() { s.showReplace = !s.showReplace; a.bumpModals() })
		})
	})
	ui.Row().Style(style.Height(34)).Children(func() {
		findButton("×", "検索を閉じる", 34, 34, 16, disabled, true, false).OnClick(func() { a.closeQuickFind(); a.bumpModals() })
	})
	ui.DynamicOn(func() bool {
		_ = a.ui.modals.Get()
		return s.showReplace
	}, func(show bool) {
		if !show {
			return
		}
		ui.Row().Style(style.Height(46), style.Align(style.Center), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.TextInputBase(bindFieldSynced(&s.replacement, a.ui.modals)).Placeholder("置換").Label("置換先").
				FocusRing(false).Disabled(disabled).
				Style(style.FontSize(14), style.Height(34), style.Padding(0, 14), style.Grow(1), style.MinWidth(0))
			ui.Dynamic(func() {
				_ = a.ui.modals.Get()
				unavailable := disabled || len(a.continuous.quickFind.matches) == 0
				findButton("置換", "一件置換", 72, 34, 12, unavailable, true, false).
					OnClick(func() { a.replaceContinuousQuickFind(false); a.bumpModals(); a.bumpStatus() })
				findButton("すべて", "すべて置換", 72, 34, 12, unavailable, true, false).
					OnClick(func() { a.replaceContinuousQuickFind(true); a.bumpModals(); a.bumpStatus() })
			})
		})
	})
}
