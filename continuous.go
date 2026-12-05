package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

type continuousState struct {
	open       bool
	folder     string
	signature  string
	view       *editor.ContinuousView
	sections   []*continuousSection
	activePath string
	quickFind  continuousQuickFindState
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
		}
	}
	c.view.OnOpenSingle = func(index int) {
		a.openContinuousSectionAsTab(index)
	}
	c.view.SetSections(viewSections, activeIdx)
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

func (a *application) continuousView(c *ui.Context, width float32) {
	a.syncContinuousSections()
	t := c.Theme()
	cv := a.continuous.view
	if len(a.continuous.sections) == 0 || cv == nil {
		folderName := a.corkboardFolderName(a.continuous.folder)
		emptyBody := func() {
			ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Padding(24).Children(func() {
				ui.Text(c, "このフォルダに原稿がありません").FontSize(14).FontWeight(600).TextColor(t.Text)
				ui.Text(c, "ファイル・見出しパネルから別のフォルダを選ぶか、本文モードで原稿を作成してください。").
					FontSize(12).TextColor(t.TextMuted)
			})
		}
		if !a.focusMode && a.palette.floatingCard {
			cardRadius := a.palette.def.radiusCard
			ui.Column(c.Key("continuous empty stage")).Fill().Padding(8).Background(a.palette.canvasBg).Children(func() {
				cardShell := ui.Column(c.Key("continuous empty card shadow")).Grow(1).MinHeight(0).FillWidth().
					Radius(cardRadius).Background(t.Surface)
				applyThemeShadow(cardShell, a.palette.def.shadowCard)
				if a.palette.cardBorderWidth > 0 {
					cardShell.Border(a.palette.cardBorderWidth, t.Border)
				}
				cardShell.Children(func() {
					ui.Column(c.Key("continuous empty card")).Grow(1).MinHeight(0).FillWidth().
						Radius(cardRadius).Clip().Children(func() {
						a.continuousHeaderBar(c, folderName, nil, true)
						emptyBody()
					})
				})
			})
			return
		}
		ui.Column(c.Key("continuous empty")).Fill().Background(t.Background).Children(func() {
			if !a.focusMode {
				a.continuousHeaderBar(c, folderName, nil, false)
			}
			emptyBody()
		})
		return
	}

	// Apply writing settings, links, images, and plugin selection commands to every section.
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
		tab.editor.SetPluginSelectionMenu(pluginItems)
	}
	if !a.focusMode && a.palette.floatingCard && a.palette.def.radiusCard > 0 {
		cv.SetScrollbarInset(a.palette.def.radiusCard * .85)
	} else {
		cv.SetScrollbarInset(0)
	}

	activeSec := a.continuousActiveSection()
	folderName := a.corkboardFolderName(a.continuous.folder)

	drawCanvas := func() {
		if a.palette.editorGrad != nil {
			cv.SetTransparentBackground(true)
			container := ui.Box(c.Key("continuous grad")).Grow(1).MinWidth(0).MinHeight(0).Fill().LinearGradient(*a.palette.editorGrad)
			container.Children(func() {
				if rg := a.palette.editorRadial; rg != nil {
					glow := ui.Hex(rg.color).Alpha(rg.alpha)
					ui.Box(c.Key("continuous radial")).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(0).RadialGradient(ui.RadialGradient{
						Center: ui.Point{X: rg.cx, Y: rg.cy},
						Stops: []ui.GradientStop{
							{Color: glow, At: 0},
							{Color: ui.Transparent, At: rg.radiusFrac},
						},
					})
				}
				ui.Column(c.Key("continuous fg")).Grow(1).MinWidth(0).MinHeight(0).Fill().ZIndex(1).Children(func() {
					if a.editorTheme != nil {
						ui.Themed(c.Key("continuous theme"), a.editorTheme).Grow(1).MinWidth(0).MinHeight(0).Fill().Background(ui.Transparent).Children(func() {
							cv.WritingView(c, a.busy)
						})
					} else {
						cv.WritingView(c, a.busy)
					}
				})
			})
			return
		}
		cv.SetTransparentBackground(false)
		if a.editorTheme != nil {
			ui.Themed(c.Key("continuous theme"), a.editorTheme).Grow(1).MinWidth(0).MinHeight(0).Fill().Background(a.editorTheme.Background).Children(func() {
				cv.WritingView(c, a.busy)
			})
			return
		}
		ui.Column(c.Key("continuous editor")).Grow(1).MinWidth(0).MinHeight(0).Fill().Children(func() {
			cv.WritingView(c, a.busy)
		})
	}

	ui.Column(c.Key("continuous mode")).Fill().Children(func() {
		if !a.focusMode && a.palette.floatingCard {
			cardRadius := a.palette.def.radiusCard
			cardBg := t.Surface
			if a.palette.editor != nil {
				cardBg = a.palette.editor.Background
			}
			ui.Column(c.Key("continuous stage")).Grow(1).MinHeight(0).FillWidth().
				Padding(8).Background(a.palette.canvasBg).Children(func() {
				cardShell := ui.Column(c.Key("continuous card shadow")).Grow(1).MinHeight(0).FillWidth().
					Radius(cardRadius).Background(cardBg)
				applyThemeShadow(cardShell, a.palette.def.shadowCard)
				if a.palette.cardBorderWidth > 0 {
					cardShell.Border(a.palette.cardBorderWidth, t.Border)
				}
				cardShell.Children(func() {
					ui.Column(c.Key("continuous card")).Grow(1).MinHeight(0).FillWidth().
						Radius(cardRadius).Clip().Children(func() {
						if a.editorTheme != nil {
							ui.Themed(c.Key("continuous header theme"), a.editorTheme).FillWidth().Shrink(0).Children(func() {
								a.continuousHeaderBar(c, folderName, activeSec, true)
							})
						} else {
							a.continuousHeaderBar(c, folderName, activeSec, true)
						}
						drawCanvas()
					})
				})
			})
		} else {
			if !a.focusMode {
				a.continuousHeaderBar(c, folderName, activeSec, false)
			}
			ui.Column(c.Key("continuous body")).Grow(1).MinHeight(0).FillWidth().Clip().Children(drawCanvas)
		}
	})
}

func (a *application) continuousHeaderBar(c *ui.Context, folderName string, active *continuousSection, inCard bool) {
	t := c.Theme()
	height, padX := float32(32), float32(12)
	bg := portalColors(c).band
	if inCard {
		height = 34
		if a.palette.def.radiusCard >= 12 {
			padX = 16
		}
		if a.palette.editorGrad != nil {
			bg = ui.Transparent
		} else if a.palette.editor != nil {
			bg = a.palette.editor.Background
		} else {
			bg = t.Surface
		}
	}
	ui.Row(c.Key("continuous header")).Height(height).FillWidth().Shrink(0).Padding(0, padX).Gap(8).
		AlignItems(ui.Center).Background(bg).
		BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
		ui.Text(c, "連続編集").FontSize(11).FontWeight(650).TextColor(t.Accent).Shrink(0)
		ui.Text(c, fmt.Sprintf("%s（%dファイル）", folderName, len(a.continuous.sections))).
			FontSize(12).FontWeight(600).TextColor(t.Text).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
		if active != nil {
			ui.Text(c, "編集中："+active.name).FontSize(11).TextColor(t.TextMuted).
				Padding(1, 7).Radius(4).Background(t.Surface).Border(1, t.Border).
				Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
		}
		ui.Box(c).Grow(1)
		if active != nil {
			singleBtn := ui.ButtonBase(c.Key("continuous open single")).Role(ui.RoleButton).
				Label("単独タブで開く").Tooltip("現在編集中のファイルを本文モードの単独タブで開く").
				Height(22).Padding(0, 8).Radius(4).Border(1, t.Border).Background(t.Surface).
				AlignItems(ui.Center).Disabled(a.busy)
			if singleBtn.Hovered() {
				singleBtn.Background(t.SurfaceHover)
			}
			singleBtn.Children(func() {
				ui.Text(c, "単独タブで開く").FontSize(11).TextColor(t.Text).SingleLine().Role(ui.RoleNone)
			})
			if singleBtn.Clicked() && a.continuous.view != nil {
				a.openContinuousSectionAsTab(a.continuous.view.ActiveIndex())
			}
		}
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

func (a *application) continuousQuickFindView(c *ui.Context, disabled bool) {
	s := &a.quickFind
	a.updateContinuousQuickFind(document.SearchOptions{IncludeComments: a.searchOptions.IncludeComments}, 1000)
	qf := &a.continuous.quickFind
	t := c.Theme()
	n := len(qf.matches)
	unavailable := disabled || n == 0
	ui.Row(c).Height(34).AlignItems(ui.Center).Children(func() {
		s.field(c, "連続表示内を検索", disabled).Height(34).Padding(0, 14).FontSize(14).
			OnSubmit(func() { a.moveContinuousQuickFind(1) }).
			OnShortcut(ui.Shift, ui.KeyEnter, func() { a.moveContinuousQuickFind(-1) })
		ui.Row(c).Width(54).Shrink(0).Justify(ui.Center).Children(func() {
			if s.query != "" {
				count := "0/0"
				if n > 0 {
					count = fmt.Sprintf("%d/%d", qf.activeIndex+1, n)
				}
				ui.Text(c, count).FontSize(12).TextColor(t.TextMuted).SingleLine()
			}
		})
		findButton(c, "↑", "前の一致", 34, 34, 16, unavailable, true, false).
			OnClick(func() { a.moveContinuousQuickFind(-1) })
		findButton(c, "↓", "次の一致", 34, 34, 16, unavailable, true, false).
			OnClick(func() { a.moveContinuousQuickFind(1) })
		findButton(c, "//", "コメントを含む", 34, 34, 16, disabled, true, a.searchOptions.IncludeComments).
			Checked(a.searchOptions.IncludeComments).OnClick(func() { a.searchOptions.IncludeComments = !a.searchOptions.IncludeComments })
		label := "置換を表示"
		if s.showReplace {
			label = "置換を隠す"
		}
		findButton(c, "≡", label, 34, 34, 16, disabled, true, s.showReplace).Expanded(s.showReplace).
			OnClick(func() { s.showReplace = !s.showReplace })
	})
	ui.Row(c).Height(34).Children(func() {
		findButton(c, "×", "検索を閉じる", 34, 34, 16, disabled, true, false).OnClick(a.closeQuickFind)
	})
	if s.showReplace {
		ui.Row(c).Height(46).AlignItems(ui.Center).BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
			ui.TextInputBase(c, &s.replacement).Label("置換先").Placeholder("置換").FontSize(14).
				Height(34).Padding(0, 14).Grow(1).MinWidth(0).FocusRing(false).Disabled(disabled)
			findButton(c, "置換", "一件置換", 72, 34, 12, unavailable, true, false).
				OnClick(func() { a.replaceContinuousQuickFind(false) })
			findButton(c, "すべて", "すべて置換", 72, 34, 12, unavailable, true, false).
				OnClick(func() { a.replaceContinuousQuickFind(true) })
		})
	}
}
