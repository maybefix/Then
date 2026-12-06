package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

const fileTreeTitle = "ファイルツリー"
const documentOutlineTitle = "この文書の見出し"
const filePanelScopeLabel = "ファイル・見出しの表示"

func (a *application) filePanelScope(c *ui.Context, disabled bool) {
	t, colors := c.Theme(), panelTheme(c)
	title, icon := fileTreeTitle, "files"
	if a.panels.showHeadings {
		title, icon = documentOutlineTitle, "write"
	}
	button := ui.ButtonBase(c).Role(ui.RoleButton).
		Label(filePanelScopeLabel+"："+title).Tooltip(filePanelScopeLabel+"："+title).
		Height(27).MinWidth(0).Shrink(1).FocusRingOffset(-2).Disabled(disabled).KeepFocus().
		Padding(0, 5).Gap(5).AlignItems(ui.Center).Justify(ui.Start).Radius(4)
	if button.Hovered() || button.Pressed() {
		button.Background(colors.strong)
	}
	button.Children(func() {
		panelIcon(c, icon, 14, t.TextMuted)
		ui.Text(c, title).FontSize(12).TextColor(colors.secondary).FontWeight(650).
			SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Role(ui.RoleNone)
		panelIcon(c, "chevron-down", 13, t.TextMuted)
	}).PopoverMenuButton(func(m *ui.Menu) {
		if m.Item(fileTreeTitle).Radio(!a.panels.showHeadings).Chosen() {
			a.panels.showHeadings, a.outline.focus = false, false
		}
		if m.Item(documentOutlineTitle).Radio(a.panels.showHeadings).Chosen() {
			a.panels.showHeadings = true
		}
	})
}

func (a *application) fileTreeView(c *ui.Context, tab *manuscriptTab, disabled bool) {
	t, colors := c.Theme(), panelTheme(c)
	project := a.project
	if project == nil {
		ui.Row(c).Height(30).Shrink(0).Padding(0, 9).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "フォルダ未選択").FontSize(12).TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			panelButton(c, "フォルダを開く", 86, 24, disabled).Radius(4).Children(func() {
				ui.Text(c, "フォルダを開く").FontSize(11).TextColor(colors.secondary).SingleLine().Role(ui.RoleNone)
			}).OnClick(a.openProject)
		})
		return
	}
	a.loadTreeData()
	libraryRoot := samePath(project.Path, project.LibraryRoot)
	live := a.treeFileInfo()
	rows, total, _ := a.treeRows(project.Entries, project.Path, false, live)
	var materials []treeRow
	materialCount := 0
	if material := project.Materials; material != nil && a.treeFilter == treeAll && !libraryRoot {
		materials, materialCount, _ = a.treeRows(material.Children, material.Path, true, live)
	}
	current := ""
	if tab != nil {
		current = tab.file.Path
	}
	if a.treeSelect.project != project.Path {
		a.selectedTreeHeadings = nil
	}
	a.treeSelect.sync(project.Path, current, treeOrder(rows, materials))
	a.fileTreeToolbar(c, project, libraryRoot, disabled)
	ui.Scroll(c.Key(project.Path)).Grow(1).MinHeight(0).Padding(2, 0, 8).
		Role(ui.RoleTree).Label("作品内のファイル").FocusGroup(ui.Vertical).Children(func() {
		if libraryRoot {
			a.projectTreeRows(c, rows, 0, tab, disabled)
			if len(rows) == 0 {
				a.fileTreeEmpty(c)
			}
			ui.Text(c, fmt.Sprintf("作品  %d", len(a.home.works))).FontSize(12).FontWeight(690).TextColor(t.Text).Padding(8, 12)
			for _, work := range a.home.works {
				ui.ButtonBase(c.Key(work.path)).Label(work.name).FillWidth().Height(28).Shrink(0).
					Padding(0, 12).Gap(7).AlignItems(ui.Center).Justify(ui.Start).Disabled(disabled).Children(func() {
					panelIcon(c, "book", 14, colors.secondary)
					ui.Text(c, work.name).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).FontSize(12).Role(ui.RoleNone)
					panelIcon(c, "chevron-right", 12, colors.faint)
				}).OnClick(func() { a.openWorkspace(work.path) })
			}
			a.ideaTreeSection(c, disabled)
			return
		}
		a.projectTreeSection(c, project.Path, "原稿", "file", rows, total, tab, disabled)
		if a.treeFilter == treeAll {
			if material := project.Materials; material != nil {
				a.projectTreeSection(c, material.Path, "素材", "write", materials, materialCount, tab, disabled)
			} else {
				a.projectTreeSection(c, "", "素材", "write", nil, 0, tab, disabled)
			}
		}
		a.ideaTreeSection(c, disabled)
	})
	if !libraryRoot {
		a.checkpointSection(c, disabled)
	}
	a.fileTreeSummary(c, total)
}

func (a *application) toggleFolder(path string) {
	if a.collapsedFolders[path] {
		delete(a.collapsedFolders, path)
	} else {
		if a.collapsedFolders == nil {
			a.collapsedFolders = make(map[string]bool)
		}
		a.collapsedFolders[path] = true
	}
}

func (a *application) projectTreeSection(c *ui.Context, path, title, icon string, entries []treeRow, count int,
	tab *manuscriptTab, disabled bool) {
	t, colors := c.Theme(), panelTheme(c)
	expanded := !a.collapsedFolders[path]
	var header ui.Element
	if path == "" {
		header = ui.Row(c.Key(title))
	} else {
		header = ui.ButtonBase(c.Key(title)).Role(ui.RoleTreeItem).Level(1).Label(title).Expanded(expanded).
			Disabled(disabled).FocusRingOffset(-2).OnClick(func() {
			if a.handleCorkboardFolderClick(path) {
				return
			}
			a.toggleFolder(path)
		})
	}
	header.FillWidth().Height(26).Shrink(0).Margin(10, 0, 4).Padding(0, 12, 0, 12).
		Gap(5).AlignItems(ui.Center).Justify(ui.Start).Children(func() {
		panelIcon(c, icon, 14, colors.secondary)
		ui.Text(c, title).FontSize(12).FontWeight(690).TextColor(t.Text).SingleLine().Grow(1).Role(ui.RoleNone)
		if path != "" && a.treeData.indexed {
			treeCount(c, count)
		}
	})
	if path != "" && !disabled {
		header.ContextMenu(func(m *ui.Menu) { a.sectionMenu(m, path) })
		a.treeFolderDrop(header, path)
	}
	if !expanded {
		return
	}
	if len(entries) == 0 && title == "原稿" {
		a.fileTreeEmpty(c)
	}
	a.projectTreeRows(c, entries, 1, tab, disabled)
}

func (a *application) fileTreeToolbar(c *ui.Context, project *document.Project, libraryRoot, disabled bool) {
	t, colors := c.Theme(), panelTheme(c)
	ui.Row(c).Height(30).Shrink(0).Padding(0, 9).Gap(6).AlignItems(ui.Center).Children(func() {
		if project.LibraryRoot != "" && !libraryRoot {
			label := "ライブラリ「" + a.libraryDisplayName + "」へ戻る"
			ui.ButtonBase(c).Label(label).Tooltip(label).Grow(1).MinWidth(0).Height(24).Radius(4).
				Gap(4).Padding(0, 4).AlignItems(ui.Center).Justify(ui.Start).Disabled(disabled).
				Children(func() {
					panelIcon(c, "chevron-left", 12, colors.faint)
					ui.Text(c, a.libraryDisplayName).FontSize(11).TextColor(colors.secondary).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
				}).OnClick(func() { a.openWorkspace(project.LibraryRoot) })
		} else {
			ui.Text(c, project.Name).FontSize(11).TextColor(t.TextMuted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
		}
		panelIconButton(c, "folder", "フォルダを開く", 24, 24, 4, disabled, false).OnClick(a.openProject)
		label := treeProgressLabels[a.treeFilter]
		panelButton(c, "進捗で絞り込む："+label, 106, 24, disabled).Radius(4).Gap(4).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(colors.secondary).SingleLine().Role(ui.RoleNone)
			panelIcon(c, "chevron-down", 12, t.TextMuted)
		}).PopoverMenuButton(func(m *ui.Menu) {
			for _, status := range []treeProgress{treeAll, treeTodo, treeWriting, treeRevising, treeDone, treeArchived} {
				if m.Item(treeProgressLabels[status]).Radio(a.treeFilter == status).Chosen() {
					a.treeFilter = status
				}
			}
		})
	})
}

func progressInk(dark bool, status treeProgress) ui.Color {
	if dark {
		return ui.Hex([...]string{"#000000", "#90989e", "#69c792", "#9aa4ad", "#e4ae55", "#75b0ff"}[status])
	}
	return ui.Hex([...]string{"#000000", "#787f87", "#45ab78", "#9aa4ad", "#d8a13a", "#4a90d9"}[status])
}

func treeCount(c *ui.Context, count int) {
	label := formatCount(count)
	ui.Text(c, label).Label(label + "字").FontSize(10).TextColor(panelTheme(c).faint).SingleLine().Shrink(0)
}

func (a *application) treeStatusMark(c *ui.Context, data treeRow, disabled bool) {
	status := data.status
	if status == treeAll {
		ui.Box(c).Width(24).FillHeight().Shrink(0)
		return
	}
	ink := progressInk(c.Theme().Dark, status)
	if data.Folder {
		label := treeProgressLabels[status] + "を含む"
		ui.Box(c).Width(24).FillHeight().Shrink(0).Label(label).Role(ui.RoleText).Tooltip(label).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + (r.W-6)/2, Y: r.Y + (r.H-6)/2, W: 6, H: 6}, ink, 3)
		})
		return
	}
	label := "進捗: " + treeProgressLabels[status]
	mark := ui.ButtonBase(c).Width(24).FillHeight().Shrink(0).Radius(4).FocusRingOffset(-2).
		Disabled(disabled).Label(label).Tooltip(treeProgressLabels[status]).AlignItems(ui.Center).Justify(ui.Center)
	if mark.Hovered() && !disabled {
		mark.Background(c.Theme().SurfaceHover)
	}
	mark.Children(func() {
		ui.Text(c, treeProgressMarkers[status]).FontSize(11).FontWeight(690).TextColor(ink).SingleLine().Role(ui.RoleNone)
	}).PopoverMenuButton(func(m *ui.Menu) {
		for _, option := range sceneProgress {
			if m.Item(option.label).Radio(option.tree == status).Chosen() && option.tree != status {
				a.setFileProgress(data.Path, option.status)
			}
		}
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorTopStart, Self: ui.AnchorTopEnd})
}

func (a *application) fileTreeSummary(c *ui.Context, total int) {
	t := c.Theme()
	ui.Row(c).Height(26).Shrink(0).Padding(0, 8).Gap(5).AlignItems(ui.Center).BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(5).Clip().AlignItems(ui.Center).Label("状態記号の凡例").Children(func() {
			for _, status := range []treeProgress{treeWriting, treeRevising, treeDone, treeTodo} {
				ui.Row(c.Key(status)).Shrink(0).Gap(2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, treeProgressMarkers[status]).FontSize(10).TextColor(progressInk(t.Dark, status)).Role(ui.RoleNone)
					ui.Text(c, treeProgressLabels[status]).FontSize(10).TextColor(t.TextMuted).SingleLine()
				})
			}
		})
		label := "合計 —"
		if a.treeData.indexed {
			label = "合計 " + formatCount(total) + "字"
		}
		ui.Text(c, label).FontSize(11).FontWeight(650).TextColor(t.Text).SingleLine().Shrink(0)
	})
}

func (a *application) fileTreeEmpty(c *ui.Context) {
	label := "空のフォルダ"
	if a.treeFilter != treeAll {
		label = treeProgressLabels[a.treeFilter] + "のファイルはありません"
	}
	ui.Text(c, label).FontSize(12).TextColor(c.Theme().TextMuted).Padding(8, 12)
}

func (a *application) projectTreeRows(c *ui.Context, entries []treeRow, depth int, tab *manuscriptTab, disabled bool) {
	t := c.Theme()
	for _, data := range entries {
		entry := data.ProjectEntry
		indent := 10 + 14*float32(depth)
		rowContext := c.Key(entry.Path)
		key := projectSearchPath(entry.Path)
		line := ui.Row(rowContext).FillWidth().Height(28).Shrink(0).AlignItems(ui.Center)
		current := tab != nil && samePath(tab.file.Path, entry.Path)
		outline := data.file.headings
		showOutline := len(outline) != 0 && !a.collapsedFileOutlines[key]
		currentHeading := current && showOutline && tab.editor.CaretLine() >= outline[0].Line
		// Tauri's selectedTreeEntry: a chosen row, unless it is only the shown file.
		chosen := !entry.Folder && a.treeSelect.has(entry.Path) && !(current && len(a.treeSelect.paths) == 1)
		if entry.Folder {
			line.Margin(4, 0, 0)
		}
		if a.palette.fluent && (current && !currentHeading || chosen || line.Hovered()) {
			fluentSelectedRow(line, t, current && !currentHeading || chosen)
		} else if current && !currentHeading {
			line.Background(t.Accent.Alpha(.1).Over(t.Background)).
				Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 2, H: r.H}, t.Accent, 0) })
		} else if chosen {
			line.Background(t.Accent.Alpha(.06).Over(t.Background))
		} else if line.Hovered() {
			line.Background(t.SurfaceHover)
		}
		var row ui.Element
		line.Children(func() {
			if !entry.Folder && len(outline) > 0 {
				icon, label := "chevron-right", entry.Name+"の見出しを展開"
				if showOutline {
					icon, label = "chevron-down", entry.Name+"の見出しを折りたたむ"
				}
				panelIconButton(rowContext.Key("disclosure"), icon, label, 16, 28, 4, disabled, false).
					Margin(0, 5, 0, indent).Expanded(showOutline).OnClick(func() { a.toggleFileOutline(key) })
			}
			row = ui.ButtonBase(c).Role(ui.RoleTreeItem).Level(depth + 1).
				Label(entry.Title()).Tooltip(entry.Path).
				Grow(1).MinWidth(0).FillHeight().Disabled(disabled).FocusRingOffset(-2).
				AlignItems(ui.Center).Justify(ui.Start)
			a.treeRowBody(c, row, data, indent, current, currentHeading)
			if chosen {
				row.AccessSelected(true)
			}
			a.treeStatusMark(rowContext.Key("progress"), data, disabled)
			if data.reference {
				ui.Box(c).Width(30).Shrink(0)
				return
			}
			menu := panelButton(c, entry.Name+fileTreeRowMenu, 24, 24, disabled).Radius(4).Margin(0, 6, 0, 0).Tooltip("その他の操作")
			if !line.Hovered() && !menu.Focused() {
				menu.Opacity(0)
			}
			menu.Children(func() { panelIcon(c, "menu", 13, t.TextMuted) }).
				PopoverMenuButton(func(m *ui.Menu) { a.entryMenu(m, entry) })
		})
		if !disabled {
			if data.reference {
				row.Drag(treeDrag{path: entry.Path, paths: []string{entry.Path}, reference: true})
				a.dragToDetachedCanvas(row)
			} else {
				row.ContextMenu(func(m *ui.Menu) { a.entryMenu(m, entry) })
				a.treeRowDrag(row, entry, c.Modifiers(), false)
				if !entry.Folder {
					a.dragToDetachedCanvas(row)
					a.headingDropZone(line, headingLocation{path: entry.Path})
				}
			}
		}
		if entry.Folder && !a.collapsedFolders[entry.Path] {
			a.projectTreeRows(c, data.children, depth+1, tab, disabled)
		}
		if showOutline {
			a.fileTreeHeadings(rowContext, data, depth, tab, current, disabled)
		}
	}
}

func (a *application) treeRowBody(c *ui.Context, row ui.Element, data treeRow, indent float32, current, currentHeading bool) {
	t, colors := c.Theme(), panelTheme(c)
	entry := data.ProjectEntry
	left, size, weight, ink := indent+21, float32(11.3), 400, t.TextMuted
	icon := ""
	if entry.Folder {
		left, size, weight, ink = indent, 12, 690, colors.secondary
		if len(data.children) > 0 {
			expanded := !a.collapsedFolders[entry.Path]
			icon = "chevron-right"
			if expanded {
				icon = "chevron-down"
			}
			row.Expanded(expanded)
		}
	} else {
		if len(data.file.headings) > 0 {
			left = 0
		}
		if data.status != treeAll && data.status != treeTodo {
			ink = progressInk(t.Dark, data.status)
		}
		if current && !currentHeading {
			weight = 580
		}
	}
	row.AccessSelected(current).Padding(0, 5, 0, left).Gap(7).Children(func() {
		if entry.Folder {
			panelIcon(c, icon, 14, colors.faint)
		}
		ui.Text(c, entry.Title()).FontSize(size).FontWeight(weight).TextColor(ink).
			SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Role(ui.RoleNone)
		if !data.reference && (data.file.readable || entry.Folder && a.treeData.indexed) {
			treeCount(c, data.count)
		}
	}).OnClick(func() {
		a.selectedTreeHeadings = nil
		switch {
		case entry.Folder:
			a.treeSelect.replace()
			if a.handleCorkboardFolderClick(entry.Path) {
				return
			}
			if a.handleContinuousFolderClick(entry.Path) {
				return
			}
			a.focusedFolder = entry.Path
			if len(data.children) > 0 {
				a.toggleFolder(entry.Path)
			}
		case row.ClickModifiers()&(ui.Ctrl|ui.Super) != 0:
			a.treeSelect.toggle(entry.Path)
		case data.reference:
			a.treeSelect.replace(entry.Path)
			a.openTreeReference(entry.Path)
		default:
			a.treeSelect.replace(entry.Path)
			if a.handleContinuousFileClick(entry.Path) {
				return
			}
			a.openPath(entry.Path, nil)
		}
	})
}
