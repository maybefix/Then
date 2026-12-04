package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/notation"
)

type breadcrumbState struct {
	menu, folder, query string
	open                bool
	expanded            map[string]bool
}

func (a *application) scopeEntries() []document.ProjectEntry {
	if a.project.Materials == nil {
		return a.project.Entries
	}
	return append(slices.Clone(a.project.Entries), *a.project.Materials)
}

func entryTrail(entries []document.ProjectEntry, path string) []document.ProjectEntry {
	for _, entry := range entries {
		if samePath(entry.Path, path) {
			return []document.ProjectEntry{entry}
		}
		if entry.Folder && within(path, entry.Path) {
			if children := entryTrail(entry.Children, path); len(children) != 0 {
				return append([]document.ProjectEntry{entry}, children...)
			}
		}
	}
	return nil
}

func (a *application) breadcrumbs(c *ui.Context, captionWidth float32) {
	t, state := c.Theme(), &a.breadcrumb
	width, _ := c.Size()
	available := max(0, width-captionWidth-134)
	if a.libraryGate {
		available = min(available, max(0, width-443))
	}
	compact, minimal := available < 480, available < 240
	scope, title := a.project, "一時ファイル"
	var trail []document.ProjectEntry
	var chain []notation.Heading
	if scope != nil {
		title = a.scopeName()
	}
	tab := a.currentEditingTab()
	if tab != nil {
		if scope != nil && tab.file.Path != "" {
			trail = entryTrail(a.scopeEntries(), tab.file.Path)
		}
		if len(trail) == 0 {
			trail = append(trail, document.ProjectEntry{Path: tab.file.Path, Name: tab.name()})
		}
		if tab.file.Path != "" {
			a.outline.update(tab.editor.CommittedText())
			depth := 6
			for i := max(0, a.outline.headingAt(tab.editor.CaretLine())); i < len(a.outline.headings) && i >= 0 && depth > 0; i-- {
				h := a.outline.headings[i]
				if h.Depth < depth {
					chain, depth = append(chain, h), h.Depth
				}
			}
			slices.Reverse(chain)
		}
	}
	type item struct {
		label, mark string
		choose      func()
	}
	var hidden []item
	if compact {
		for i, entry := range trail {
			if len(chain) == 0 && i == len(trail)-1 {
				continue
			}
			mark, choose := "▤", func() { a.openPath(entry.Path, nil) }
			if entry.Folder {
				mark, choose = "▸", func() { a.focusBreadcrumbFolder(entry.Path) }
			}
			hidden = append(hidden, item{entry.Name, mark, choose})
		}
		for _, h := range chain[:max(0, len(chain)-1)] {
			hidden = append(hidden, item{h.Title, "#", func() { tab.editor.JumpToLine(h.Line) }})
		}
	}
	ui.Row(c.Key("breadcrumbs")).Role(ui.RoleNavigation).Label("パンくず").Grow(1).
		MinWidth(0).FillHeight().Padding(0, 0, 0, 8).AlignItems(ui.Center).Clip().Children(func() {
		gap := func(label string) {
			ui.Text(c, label).FontSize(12).Width(18).Shrink(0).TextAlign(ui.Center).TextColor(t.TextMuted).Role(ui.RoleNone)
		}
		overflow := func() {
			a.breadcrumbPopover(c.Key("overflow"), "…", "省略されたパンくずを表示", "", "overflow", 230, func() {
				if minimal {
					mark := "▸"
					if scope == nil {
						mark = "⌂"
					}
					a.breadcrumbRow(c, title, mark, 0, func() {
						state.open = false
						if scope != nil {
							a.focusBreadcrumbFolder(scope.Path)
						} else {
							a.openProject()
						}
					})
				}
				for i, entry := range hidden {
					a.breadcrumbRow(c.Key(i), entry.label, entry.mark, 0, func() { state.open = false; entry.choose() })
				}
			})
		}
		if minimal {
			overflow()
		}
		if scope != nil && scope.LibraryRoot != "" && !samePath(scope.LibraryRoot, scope.Path) {
			name := cmpOr(a.libraryDisplayName, filepath.Base(scope.LibraryRoot))
			homeButton(c.Key("library"), name, 26, 12, a.busy).Padding(0, 6).MaxWidth(134).
				Tooltip("ライブラリ「" + name + "」へ戻る").OnClick(func() { a.openWorkspace(scope.LibraryRoot) })
			gap("›")
		}
		if !minimal {
			a.breadcrumbPopover(c.Key("workspace"), title, "プロジェクトを切り替え", "book", "workspace", 326, func() { a.workspaceSwitcher(c, title) })
			if len(hidden) > 0 {
				overflow()
			}
		}
		for i, entry := range trail {
			if compact && (len(chain) > 0 || i != len(trail)-1) {
				continue
			}
			gap("›")
			if entry.Folder {
				a.breadcrumbPopover(c.Key(entry.Path), entry.Name, entry.Name+" の項目", "", entry.Path, 326, func() { a.folderBreadcrumb(c, entry.Path) })
			} else {
				ui.Text(c, entry.Name).FontSize(12).FontWeight(600).SingleLine().Ellipsis("…").Tooltip(entry.Name).MinWidth(0).Shrink(1)
			}
		}
		if len(chain) > 0 {
			gap("/")
			for i, h := range chain {
				if compact && i != len(chain)-1 {
					continue
				}
				if !compact && i > 0 {
					gap("›")
				}
				a.breadcrumbPopover(c.Key(h.Line), h.Title, h.Title+" のアウトライン", "", "outline:"+h.Title, min(360, width-240), func() { a.outlineBreadcrumb(c, tab) })
			}
		}
		ui.Box(c).Grow(1).FillHeight().DragWindow()
	})
}

func (a *application) breadcrumbPopover(c *ui.Context, name, label, icon, key string, width float32, content func()) {
	b := &a.breadcrumb
	showing := b.open && b.menu == key
	t := c.Theme()
	button := ui.ButtonBase(c).Label(label).Tooltip(name).Expanded(showing).Disabled(a.navigationDisabled()).
		Height(26).MaxWidth(150).MinWidth(24).Shrink(1).Padding(0, 7).Gap(6).Radius(5)
	if button.Hovered() || showing {
		button.Background(t.SurfaceHover)
	}
	button.Children(func() {
		if icon != "" {
			panelIcon(c, icon, 15, t.TextMuted)
		}
		ui.Text(c, name).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Role(ui.RoleNone)
	}).OnClick(func() {
		b.open, b.menu, b.folder, b.query = !showing, key, key, ""
	})
	if showing {
		_, height := c.Size()
		ui.PopoverBase(c, button, &b.open, func(popup ui.Element) {
			popup.Width(width).MaxHeight(max(0, height-52)).Padding(5).Gap(4).Radius(8).
				Background(t.Background).Border(1, t.Border).Shadow(0, 8, 22, 0, ui.Hex("#000000").Alpha(.22))
			ui.Scroll(c).MinHeight(0).Shrink(1).Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(content)
			})
		})
	}
}

func (a *application) breadcrumbRow(c *ui.Context, label, icon string, indent float32, action func()) {
	t := c.Theme()
	button := ui.ButtonBase(c).Label(label).Role(ui.RoleButton).Height(28).FillWidth().
		Padding(0, 8, 0, 8+indent).Gap(6).Radius(4).Justify(ui.Start)
	if button.Hovered() || button.Focused() {
		button.Background(t.SurfaceHover)
	}
	button.Children(func() {
		switch icon {
		case "▸", "▤", "#", "⌂":
			ui.Text(c, icon).Width(16).Shrink(0).FontSize(11).TextAlign(ui.Center).TextColor(panelTheme(c).faint).Role(ui.RoleNone)
		case "":
		default:
			panelIcon(c, icon, 15, t.TextMuted)
		}
		ui.Text(c, label).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Role(ui.RoleNone)
	}).OnClick(action)
}

func (a *application) workspaceSwitcher(c *ui.Context, title string) {
	t, b := c.Theme(), &a.breadcrumb
	ui.Text(c, title).FontSize(13).FontWeight(650).Padding(4, 8)
	if a.project != nil && a.showWorkspacePaths() {
		ui.Text(c, a.project.Path).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Padding(0, 8)
	}
	ui.TextInput(c, &b.query).Label("プロジェクトを検索").Placeholder("プロジェクトを検索").Height(30).Margin(4, 5)
	if a.project != nil {
		ui.Text(c, "現在のプロジェクト").FontSize(11).TextColor(t.TextMuted).Padding(4, 8)
		a.breadcrumbRow(c.Key("current"), title, "book", 0, func() { a.focusedFolder = a.project.Path })
		a.workspaceRows(c, a.scopeEntries(), 1)
	}
	ui.Text(c, "最近開いたプロジェクト").FontSize(11).TextColor(t.TextMuted).Padding(6, 8, 2)
	query := strings.ToLower(strings.TrimSpace(b.query))
	matched := false
	for _, recent := range a.sortedRecent() {
		if recent.Library != nil && recent.Library.Role == "root" || !strings.Contains(strings.ToLower(recent.Name+" "+recent.Path), query) {
			continue
		}
		matched = true
		a.workspaceRecordRow(c.Key(recent.Path), recent, "folder")
	}
	if !matched {
		ui.Text(c, "一致するプロジェクトがありません").FontSize(12).TextColor(t.TextMuted).Padding(4, 8)
	}
	if libraries := a.knownLibraries(); len(libraries) > 0 {
		ui.Text(c, "ライブラリ").FontSize(11).TextColor(t.TextMuted).Padding(6, 8, 2)
		for _, library := range libraries {
			if strings.Contains(strings.ToLower(library.Name+" "+library.Path), query) {
				a.workspaceRecordRow(c.Key(library.Path), library, "book")
			}
		}
	}
	a.breadcrumbRow(c.Key("pick folder"), "別のフォルダを開く...", "folder", 0, func() { b.open = false; a.openProject() })
}

func (a *application) workspaceRecordRow(c *ui.Context, record workspaceRecord, icon string) {
	label := record.Name
	current := a.project != nil && samePath(a.project.Path, record.Path)
	if current {
		label += "　現在"
	}
	action := func() {
		a.breadcrumb.open = false
		if !current {
			a.openWorkspace(record.Path)
		}
	}
	if !a.showWorkspacePaths() {
		a.breadcrumbRow(c, label, icon, 0, action)
		return
	}
	// Then's workspaceRecordButton: the name over its path, 現在 at the end.
	t := c.Theme()
	button := ui.ButtonBase(c).Label(label).Description(record.Path).Role(ui.RoleButton).MinHeight(28).FillWidth().
		Padding(4, 8, 4, 8).Gap(6).Radius(4).Justify(ui.Start).AlignItems(ui.Center)
	if button.Hovered() || button.Focused() {
		button.Background(t.SurfaceHover)
	}
	button.Children(func() {
		panelIcon(c, icon, 15, t.TextMuted)
		ui.Column(c).Grow(1).MinWidth(0).Shrink(1).Gap(2).Children(func() {
			ui.Text(c, record.Name).FontSize(12).SingleLine().Ellipsis("…").Role(ui.RoleNone)
			ui.Text(c, record.Path).FontSize(11).TextColor(panelTheme(c).faint).SingleLine().Ellipsis("…").Role(ui.RoleNone)
		})
		if current {
			ui.Text(c, "現在").FontSize(11).TextColor(t.TextMuted).Shrink(0).Role(ui.RoleNone)
		}
	}).OnClick(action)
}

func (a *application) workspaceRows(c *ui.Context, entries []document.ProjectEntry, depth int) {
	for _, entry := range entries {
		row := c.Key(entry.Path)
		if !entry.Folder {
			a.breadcrumbRow(row, entry.Name, "file", float32(depth*14), func() { a.breadcrumb.open = false; a.openPath(entry.Path, nil) })
			continue
		}
		b := &a.breadcrumb
		ui.Row(row).Padding(0, 0, 0, float32(depth*14)).Height(28).Children(func() {
			label, mark := entry.Name+" を展開", "›"
			if b.expanded[entry.Path] {
				label, mark = entry.Name+" を折りたたむ", "⌄"
			}
			chromeButton(c, mark, label, 22, 28, len(entry.Children) == 0).OnClick(func() {
				if b.expanded == nil {
					b.expanded = make(map[string]bool)
				}
				b.expanded[entry.Path] = !b.expanded[entry.Path]
			})
			a.breadcrumbRow(c, entry.Name, "folder", 0, func() {
				if b.expanded == nil {
					b.expanded = make(map[string]bool)
				}
				b.expanded[entry.Path], a.focusedFolder = true, entry.Path
			})
		})
		if b.expanded[entry.Path] {
			a.workspaceRows(row, entry.Children, depth+1)
		}
	}
}

func (a *application) focusBreadcrumbFolder(path string) {
	// Tauri reads the work's files again (handleBreadcrumbFolderSelect).
	a.refreshProject()
	a.focusedFolder = path
	if a.corkboard.open {
		if folder := a.manuscriptFolderOf(path); folder != "" {
			a.commitCorkboardEdit()
			a.corkboard.folder = folder
			a.corkboard.selected = ""
		}
	}
	if a.continuous.open {
		if folder := a.manuscriptFolderOf(path); folder != "" {
			a.continuous.folder = folder
			a.continuous.signature = ""
			a.syncContinuousSections()
		}
	}
	delete(a.collapsedFolders, path)
	a.showToast("「" + filepath.Base(path) + "」へ移動しました")
}

func (a *application) folderBreadcrumb(c *ui.Context, anchor string) {
	b := &a.breadcrumb
	path := b.folder
	entries := a.scopeEntries()
	if !samePath(a.project.Path, path) {
		trail := entryTrail(entries, path)
		if len(trail) == 0 {
			return
		}
		entries = trail[len(trail)-1].Children
	}
	if !samePath(path, anchor) {
		ui.Row(c).Height(28).Gap(5).AlignItems(ui.Center).Children(func() {
			parent := filepath.Dir(path)
			chromeButton(c, "‹", filepath.Base(parent)+" に戻る", 25, 26, false).OnClick(func() { b.folder = parent })
			ui.Text(c, filepath.Base(path)).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0)
		})
	}
	for i, entry := range entries {
		row := ui.Row(c.Key(entry.Path)).Height(28).AlignItems(ui.Center).Radius(3).Role(ui.RoleGroup).Label(entry.Name).Description(entry.Path)
		a.breadcrumbRowDrag(row, path, entry)
		row.Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				icon := "file"
				if entry.Folder {
					icon = "folder"
				}
				a.breadcrumbRow(c, entry.Name, icon, 0, func() {
					if entry.Folder {
						b.folder = entry.Path
						a.focusBreadcrumbFolder(entry.Path)
					} else {
						b.open = false
						a.openPath(entry.Path, nil)
					}
				})
			})
			for _, move := range []struct {
				mark, label, position string
				n                     int
			}{{"↑", "上", "before", i - 1}, {"↓", "下", "after", i + 1}} {
				chromeButton(c.Key(move.mark), move.mark, entry.Name+" を"+move.label+"へ移動", 23, 24,
					move.n < 0 || move.n >= len(entries)).OnClick(func() {
					a.moveEntry(treeDrag{path: entry.Path, folder: entry.Folder}, treeDrop{target: entries[move.n].Path, position: move.position})
				})
			}
			chromeButton(c, "✎", entry.Name+" をリネーム", 23, 24, false).OnClick(func() { b.open = false; a.askRename(entry) })
			chromeButton(c, "×", entry.Name+" を削除", 23, 24, false).OnClick(func() { b.open = false; a.askDelete(entry) })
		})
	}
	if len(entries) == 0 {
		ui.Text(c, "テキストファイルまたはフォルダがありません").FontSize(12).TextColor(c.Theme().TextMuted).Padding(5, 8)
	}
	a.breadcrumbRow(c.Key("new file"), "新規ファイルを作成", "", 0, func() { b.open = false; a.askCreateFile(path) })
	a.breadcrumbRow(c.Key("new folder"), "新規フォルダを作成", "", 0, func() { b.open = false; a.askCreateFolder(path) })
}

// breadcrumbDrag is a row of a folder crumb's list being dragged.
type breadcrumbDrag struct {
	folder, path string
	isFolder     bool
}

// breadcrumbRowDrag is Tauri's handleBreadcrumbEntryDrag*: a row of a folder
// crumb's list can be dragged before or after another row of the same list,
// which saves the folder's order. Rows of other lists and the tree do not
// take it.
func (a *application) breadcrumbRowDrag(row ui.Element, folder string, entry document.ProjectEntry) {
	if a.navigationDisabled() {
		return
	}
	row.Drag(breadcrumbDrag{folder: folder, path: entry.Path, isFolder: entry.Folder})
	if row.Dragging() {
		row.Opacity(.45)
	}
	position := func() string {
		_, y, _ := row.PointerPosition()
		if h := row.LayoutBounds().H; h > 0 && y < h/2 || h <= 0 && y < 14 {
			return "before"
		}
		return "after"
	}
	if drag, ok := ui.DragOver[breadcrumbDrag](row); ok && samePath(drag.folder, folder) {
		before := position() == "before"
		accent := ui.Hex("#2f6feb")
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + r.H - 1
			if before {
				y = r.Y - 1
			}
			p.Fill(ui.Rect{X: r.X + 7, Y: y, W: r.W - 14, H: 2}, accent, 2)
		})
	}
	if drag, ok := ui.Drop[breadcrumbDrag](row); ok && samePath(drag.folder, folder) && !samePath(drag.path, entry.Path) {
		a.moveEntry(treeDrag{path: drag.path, folder: drag.isFolder}, treeDrop{target: entry.Path, position: position()})
	}
}

func (a *application) outlineBreadcrumb(c *ui.Context, tab *manuscriptTab) {
	b := &a.breadcrumb
	ui.TextInput(c, &b.query).Label("見出しを検索").Placeholder("見出しを検索").Height(30).Margin(4, 5)
	for _, h := range a.outline.headings {
		if strings.Contains(strings.ToLower(h.Title), strings.ToLower(b.query)) {
			a.breadcrumbRow(c.Key(h.Line), h.Title, "", float32(h.Level-1)*18, func() { b.open = false; tab.editor.JumpToLine(h.Line) })
		}
	}
}
