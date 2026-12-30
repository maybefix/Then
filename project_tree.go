package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

const fileTreeTitle = "ファイルツリー"
const documentOutlineTitle = "この文書の見出し"
const filePanelScopeLabel = "ファイル・見出しの表示"

func (a *application) filePanelScope(disabled bool) {
	colors := a.workspacePanelColors()
	title, icon := fileTreeTitle, "files"
	if a.panels.showHeadings {
		title, icon = documentOutlineTitle, "write"
	}
	button := ui.ButtonBase().Role(ui.RoleButton).
		Label(filePanelScopeLabel+"："+title).Tooltip(filePanelScopeLabel+"："+title).
		Style(
			s.Height(27), s.MinWidth(0), s.Shrink(1), s.Padding(0, 5), s.Gap(5),
			s.Align(s.Center), s.Justify(s.Start), buttonRadius(4),
			styleHoverPressed(s.Background(colors.strong)),
		).FocusRingOffset(-2).Disabled(disabled).KeepFocus()
	button.Children(func() {
		a.workspaceGlyph(icon, a.palette.def.previewSize(14, 16), s.Palette.TextMuted)
		ui.Text(title).Style(s.FontSize(a.palette.def.previewSize(12, 14)), s.TextColor(colors.secondary), s.FontWeight(650), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).Role(ui.RoleNone)
		panelIcon("chevron-down", 13, s.Palette.TextMuted)
	}).PopoverMenuButton(func(m *ui.Menu) {
		m.Item(fileTreeTitle).Radio(!a.panels.showHeadings).OnClick(func() {
			a.panels.showHeadings, a.outline.focus = false, false
			a.bumpDock()
			a.bumpPanels()
		})
		m.Item(documentOutlineTitle).Radio(a.panels.showHeadings).OnClick(func() {
			a.panels.showHeadings = true
			a.bumpDock()
			a.bumpPanels()
		})
	})
}

func (a *application) fileTreeView(tab *manuscriptTab, disabled bool) {
	colors := a.workspacePanelColors()
	project := a.project
	if project == nil {
		ui.Row().Style(s.Height(30), s.NoShrink(true), s.Padding(0, 9), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text("フォルダー未選択").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
			panelButton("フォルダーを開く", 98, 24, disabled).Style(buttonRadius(4)).Children(func() {
				ui.Text("フォルダーを開く").Style(s.FontSize(11), s.TextColor(colors.secondary), s.SingleLine(true)).Role(ui.RoleNone)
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
	a.fileTreeToolbar(project, libraryRoot, disabled)
	ui.ScrollView().Key(project.Path).Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 0, 8)).
		TrackScroll(a.treeScroll).
		Role(ui.RoleTree).Label("作品内のファイル").FocusGroup(ui.Vertical).Children(func() {
		if libraryRoot {
			a.projectTreeRows(rows, 0, tab, disabled)
			if len(rows) == 0 {
				a.fileTreeEmpty()
			}
			ui.Textf("作品  %d", len(a.home.works)).Style(s.FontSize(12), s.FontWeight(690), s.TextColor(s.Palette.Text), s.Padding(8, 12))
			for _, work := range a.home.works {
				work := work
				ui.ButtonBase().Key(work.path).Label(work.name).Style(s.Width(s.Fill), s.Height(28), s.NoShrink(true), s.Padding(0, 12), s.Gap(7), s.Align(s.Center), s.Justify(s.Start)).Disabled(disabled).Children(func() {
					panelIcon("book", 14, colors.secondary)
					ui.Text(work.name).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1), s.FontSize(12)).Role(ui.RoleNone)
					panelIcon("chevron-right", 12, colors.faint)
				}).OnClick(func() { a.openWorkspace(work.path) })
			}
			a.ideaTreeSection(disabled)
			return
		}
		a.projectTreeSection(project.Path, "原稿", "file", rows, total, tab, disabled)
		if a.treeFilter == treeAll {
			if material := project.Materials; material != nil {
				a.projectTreeSection(material.Path, "素材", "write", materials, materialCount, tab, disabled)
			} else {
				a.projectTreeSection("", "素材", "write", nil, 0, tab, disabled)
			}
		}
		a.ideaTreeSection(disabled)
	})
	// The 原稿 heading already shows a work's total; a library has no such heading.
	if libraryRoot {
		a.fileTreeSummary(total)
	} else {
		a.checkpointSection(disabled)
	}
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
	a.animateFolder(path)
	a.bumpPanels()
}

func (a *application) projectTreeSection(path, title, icon string, entries []treeRow, count int,
	tab *manuscriptTab, disabled bool) {
	colors := a.workspacePanelColors()
	expanded := !a.collapsedFolders[path]
	header := ui.Row().Key(title).Style(
		s.Width(s.Fill), s.Height(a.palette.def.previewSize(26, 34)), s.NoShrink(true), s.Margin(10, 0, 4),
		s.Padding(0, 36, 0, 12), s.Gap(5), s.Align(s.Center), s.Justify(s.Start),
	)
	if path == "" {
		header.Style(s.Padding(0, 12, 0, 12))
	}
	if !disabled {
		if path != "" {
			header.ContextMenu(func(m *ui.Menu) { a.sectionMenu(m, path) })
			a.treeFolderDrop(header, path)
		} else if title == "素材" {
			header.ContextMenu(a.emptyMaterialsSectionMenu)
		}
	}
	header.Children(func() {
		if path == "" {
			ui.Row().Role(ui.RoleTreeItem).Level(1).Label(title).Style(
				s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(5), s.Align(s.Center), s.Justify(s.Start),
			).Children(func() {
				panelIcon(icon, 14, colors.secondary)
				ui.Text(title).Style(s.FontSize(a.palette.def.previewSize(12, 13)), s.FontWeight(690), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1)).Role(ui.RoleNone)
			})
			if title == "素材" {
				a.workspaceIconButton("idea-more", "素材のメニュー", 24, 24, 4, disabled, false).PopoverMenuButton(a.emptyMaterialsSectionMenu)
				ui.ButtonBase().Key("create materials folder").Role(ui.RoleButton).Label("素材フォルダーを作る").
					Disabled(disabled).FocusRingOffset(-2).
					Style(
						s.Height(a.palette.def.previewSize(20, 28)), s.NoShrink(true), s.Padding(0, 7), buttonRadius(4),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						s.Align(s.Center), s.Justify(s.Center),
						styleHoverPressed(s.Background(colors.strong)),
					).Children(func() {
					ui.Text("素材フォルダーを作る").Style(s.FontSize(a.palette.def.previewSize(11, 12)), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Role(ui.RoleNone)
				}).OnClick(a.askCreateMaterialsFolder)
			}
			return
		}
		ui.ButtonBase().Key("toggle").Role(ui.RoleTreeItem).Level(1).Label(title).Expanded(expanded).
			Disabled(disabled).FocusRingOffset(-2).
			Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(5), s.Align(s.Center), s.Justify(s.Start)).
			OnClick(func() {
				if a.handleCorkboardFolderClick(path) {
					return
				}
				a.toggleFolder(path)
			}).Children(func() {
			panelIcon(icon, 14, colors.secondary)
			ui.Text(title).Style(s.FontSize(a.palette.def.previewSize(12, 13)), s.FontWeight(690), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Grow(1)).Role(ui.RoleNone)
		})
		a.workspaceIconButton("idea-more", title+"のメニュー", 24, 24, 4, disabled, false).PopoverMenuButton(func(m *ui.Menu) { a.sectionMenu(m, path) })
		if a.treeData.indexed {
			a.treeCount(count)
		}
	})
	a.folderContents(path, entries, func() {
		if len(entries) == 0 && title == "原稿" {
			a.fileTreeEmpty()
		}
		a.projectTreeRows(entries, 1, tab, disabled)
	})
}

func (a *application) fileTreeToolbar(project *document.Project, libraryRoot, disabled bool) {
	dark := ui.Current().Theme().Dark
	colors := a.workspacePanelColors()
	ui.Row().Style(s.Height(a.palette.def.previewSize(30, 36)), s.NoShrink(true), s.Padding(0, 9), s.Gap(6), s.Align(s.Center)).Children(func() {
		if project.LibraryRoot != "" && !libraryRoot {
			label := "ライブラリ「" + a.libraryDisplayName + "」へ戻る"
			ui.ButtonBase().Label(label).Tooltip(label).Style(s.Grow(1), s.MinWidth(0), s.Height(24), buttonRadius(4), s.Gap(4), s.Padding(0, 4), s.Align(s.Center), s.Justify(s.Start)).Disabled(disabled).
				Children(func() {
					panelIcon("chevron-left", 12, colors.faint)
					ui.Text(a.libraryDisplayName).Style(s.FontSize(a.palette.def.previewSize(11, 13)), s.TextColor(colors.secondary), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
				}).OnClick(func() { a.openWorkspace(project.LibraryRoot) })
		} else {
			ui.Text(project.Name).Style(s.FontSize(a.palette.def.previewSize(11, 13)), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		}
		a.workspaceIconButton("folder", "フォルダーを開く", 24, 24, 4, disabled, false).OnClick(a.openProject)
		label := treeProgressLabels[a.treeFilter]
		panelButton("進捗で絞り込む："+label, 106, 24, disabled).Style(buttonRadius(4), s.Gap(4)).Children(func() {
			ui.Text(label).Style(s.FontSize(11), s.TextColor(colors.secondary), s.SingleLine(true)).Role(ui.RoleNone)
			panelIcon("chevron-down", 12, s.Palette.TextMuted)
		}).PopoverMenuButton(func(m *ui.Menu) {
			for _, status := range []treeProgress{treeAll, treeTodo, treeWriting, treeRevising, treeDone, treeArchived} {
				status := status
				item := m.Item(treeProgressLabels[status]).Radio(a.treeFilter == status).OnClick(func() {
					a.treeFilter = status
					a.bumpPanels()
				})
				if status != treeAll {
					item.Content(func(ui.MenuItemContent) {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							panelIcon(treeProgressIcons[status], 12, progressInk(dark, status))
							ui.Text(treeProgressLabels[status]).Role(ui.RoleNone)
						})
					})
				}
			}
		})
	})
}

func progressInk(dark bool, status treeProgress) s.Color {
	if dark {
		return s.Hex([...]string{"#000000", "#90989e", "#69c792", "#9aa4ad", "#e4ae55", "#75b0ff"}[status])
	}
	return s.Hex([...]string{"#000000", "#787f87", "#45ab78", "#9aa4ad", "#d8a13a", "#4a90d9"}[status])
}

func (a *application) treeCount(count int) ui.Element {
	label := formatCount(count)
	return ui.Text(label).Label(label+"字").Style(s.FontSize(a.palette.def.previewSize(10, 11)), s.FontFeatures("tnum"), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true))
}

var treeProgressIcons = [...]string{"", "tree-progress-archived", "tree-progress-done", "tree-progress-todo", "tree-progress-revising", "tree-progress-writing"}

func (a *application) treeStatusMark(data treeRow, disabled, inverted bool) {
	c := ui.Current()
	status := data.status
	if status == treeAll {
		ui.Box().Key("progress").Style(s.Width(24), s.Height(s.Fill), s.NoShrink(true))
		return
	}
	ink := progressInk(c.Theme().Dark, status)
	if inverted {
		ink = c.Theme().AccentText
	}
	if data.Folder {
		label := treeProgressLabels[status] + "を含む"
		ui.Box().Key("progress").Style(s.Width(24), s.Height(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).
			Label(label).Role(ui.RoleText).Tooltip(label).Children(func() {
			if status != treeTodo {
				panelIcon("tree-progress-folder", 12, ink)
			}
		})
		return
	}
	label := "進捗: " + treeProgressLabels[status]
	attrs := []s.Attr{s.Width(24), s.Height(s.Fill), s.NoShrink(true), buttonRadius(4), s.Align(s.Center), s.Justify(s.Center)}
	if !disabled {
		attrs = append(attrs, s.Hover(s.Background(s.Palette.SurfaceHover)))
	}
	mark := ui.ButtonBase().Key("progress").Style(attrs...).FocusRingOffset(-2).
		Disabled(disabled).Label(label).Tooltip(treeProgressLabels[status])
	mark.Children(func() {
		if status == treeTodo {
			ui.Box().Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1))).Children(func() {
				panelIcon(treeProgressIcons[status], 12, ink)
			})
		} else {
			panelIcon(treeProgressIcons[status], 12, ink)
		}
	}).PopoverMenuButton(func(m *ui.Menu) {
		a.fileProgressMenu(m, data.Path, status)
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideLeft, Align: s.Start}})
}

func (a *application) fileProgressMenu(m *ui.Menu, path string, status treeProgress) {
	for _, option := range sceneProgress {
		option := option
		m.Item(option.label).Radio(option.tree == status).OnClick(func() {
			if option.tree != status {
				a.setFileProgress(path, option.status)
				if a.corkboard.open {
					a.bumpScreen()
				}
			}
		})
	}
}

func (a *application) fileTreeSummary(total int) {
	ui.Row().Style(s.Height(26), s.NoShrink(true), s.Padding(0, 8), s.Align(s.Center), s.Justify(s.End), s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		label := "合計 —"
		if a.treeData.indexed {
			label = "合計 " + formatCount(total) + "字"
		}
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(s.Palette.Text), s.SingleLine(true), s.NoShrink(true))
	})
}

func (a *application) fileTreeEmpty() {
	label := "空のフォルダー"
	if a.treeFilter != treeAll {
		label = treeProgressLabels[a.treeFilter] + "のファイルはありません"
	}
	ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(8, 12))
}

func (a *application) projectTreeRows(entries []treeRow, depth int, tab *manuscriptTab, disabled bool) {
	c := ui.Current()
	t := c.Theme()
	countsOnInteraction := a.showFileTreeCountsOnInteraction()
	for _, data := range entries {
		data := data
		entry := data.ProjectEntry
		indent := 10 + 12*float32(depth)
		key := projectSearchPath(entry.Path)
		current := tab != nil && samePath(tab.file.Path, entry.Path)
		outline := data.file.headings
		showOutline := len(outline) != 0 && !a.collapsedFileOutlines[key]
		currentHeading := current && showOutline && tab.editor.CaretLine() >= outline[0].Line
		// Tauri's selectedTreeEntry: a chosen row, unless it is only the shown file.
		chosen := !entry.Folder && a.treeSelect.has(entry.Path) && !(current && len(a.treeSelect.paths) == 1)

		buildLine := func(keyed bool, rowIndent float32) {
			lineAttrs := []s.Attr{s.Width(s.Fill), s.Height(28), s.NoShrink(true), s.Align(s.Center)}
			if a.palette.def.winUIPreview {
				lineAttrs = append(lineAttrs, s.Height(36))
			}
			if keyed && entry.Folder {
				lineAttrs = append(lineAttrs, s.Margin(4, 0, 0))
			}
			if keyed {
				lineAttrs = append(lineAttrs, s.Padding(0, 6, 0, 0))
			}
			line := ui.Row().Group().Style(lineAttrs...)
			if keyed {
				line.Key(entry.Path)
			}
			switch {
			case a.palette.defaultFolio:
				if current && !currentHeading {
					defaultFolioSelectedRow(line, t, s.Hex(a.palette.def.sidebarBg), true)
				} else if chosen {
					defaultFolioSelectedRow(line, t, s.Hex(a.palette.def.sidebarBg), false)
				} else {
					line.Style(s.Radius(6), s.Hover(s.Background(t.SurfaceHover)))
				}
			case a.palette.fluent:
				if current && !currentHeading || chosen {
					fluentSelectedRow(line, t, true)
				} else {
					line.Style(s.Radius(4), s.Hover(s.Background(t.SurfaceHover)))
				}
			case a.palette.def.glass && (current && !currentHeading || chosen):
				line.Style(s.Background(t.Text.Alpha(.09)), s.Radius(14))
			case a.palette.def.tuiFrame && (current && !currentHeading || chosen):
				line.Style(s.Background(t.Accent), s.TextColor(t.AccentText))
			case current && !currentHeading:
				line.Style(s.Background(t.Accent.Alpha(.1).Over(t.Background))).
					Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 2, H: r.H}, s.Palette.Accent, 0) })
			case chosen:
				line.Style(s.Background(t.Accent.Alpha(.06).Over(t.Background)))
			default:
				line.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
			}
			hovered, menuOpen := ui.NewSignal(false), ui.NewSignal(false)
			line.OnHover(hovered.Set)
			buildMenu := func(m *ui.Menu) {
				if data.reference {
					a.referenceMenu(m, entry)
				} else {
					a.entryMenu(m, entry)
				}
			}
			rowEngaged := func() bool { return current || chosen || hovered.Get() || line.FocusWithin() }
			var row ui.Element
			line.Children(func() {
				// Terminal-style themes invert the selected row, so everything on it
				// takes the accent's text colour.
				inverted := a.palette.def.tuiFrame && (current && !currentHeading || chosen)
				onRow := s.Palette.TextMuted
				if inverted {
					onRow = t.AccentText
				}
				if !entry.Folder && len(outline) > 0 {
					icon, label := "chevron-right", entry.Name+"の見出しを展開"
					if showOutline {
						icon, label = "chevron-down", entry.Name+"の見出しを折りたたむ"
					}
					var on s.Color
					if inverted {
						on = onRow
					}
					panelIconButtonOn(icon, label, 16, 28, 4, disabled, false, on).Key("disclosure").
						Style(s.Margin(0, 5, 0, rowIndent)).Expanded(showOutline).OnClick(func() { a.toggleFileOutline(key) })
				}
				row = ui.ButtonBase().Role(ui.RoleTreeItem).Level(depth+1).
					Label(entry.Title()).Tooltip(entry.Path).
					Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Start)).
					Disabled(disabled).FocusRingOffset(-2)

				a.treeRowBody(row, data, rowIndent, current, currentHeading, inverted)
				row.OnClick(func() { a.activateTreeRow(data) })
				if chosen {
					row.AccessSelected(true)
				}
				{
					menu := panelButton(entry.Name+fileTreeRowMenu, 24, 24, disabled).
						Style(buttonRadius(4), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(func() s.Color {
							if inverted {
								return onRow.Alpha(.2)
							}
							return s.Palette.SurfaceHover
						}()))).
						Hidden(func() bool { return !menuOpen.Get() && !rowEngaged() }).
						Tooltip("その他の操作")
					menu.Children(func() { panelIcon("idea-more", 13, onRow) }).
						PopoverMenuButton(buildMenu, ui.PopoverMenuButtonOptions{Open: menuOpen})
				}
				if !data.reference && (data.file.readable || entry.Folder && a.treeData.indexed) {
					count := a.treeCount(data.count).Style(s.Margin(0, 5, 0, 0))
					if inverted {
						count.Style(s.TextColor(onRow))
					}
					if countsOnInteraction && !entry.Folder && !current && !chosen {
						count.Hidden(func() bool { return !rowEngaged() })
					}
					if !disabled {
						count.OnClick(func() { a.activateTreeRow(data) }).
							ContextMenu(buildMenu)
					}
				}
				a.treeStatusMark(data, disabled, inverted)
			})
			if !disabled {
				row.ContextMenu(buildMenu).OnShortcut(0, ui.KeyF2, func() {
					if data.reference {
						a.askRenameReference(entry)
					} else {
						a.askRename(entry)
					}
				})
				if !a.isMaterialsFolder(entry.Path) {
					row.OnShortcut(0, ui.KeyDelete, func() { a.askDelete(entry) })
				}
				if data.reference {
					row.Drag(treeDrag{path: entry.Path, paths: []string{entry.Path}, reference: true})
					a.dragToDetachedCanvas(row)
				} else {
					a.treeRowDrag(row, entry, 0, false)
					if !entry.Folder {
						a.dragToDetachedCanvas(row)
						a.headingDropZone(line, headingLocation{path: entry.Path})
					}
				}
			}
		}
		if a.palette.defaultFolio {
			wrapAttrs := []s.Attr{s.Width(s.Fill), s.Padding(0, 6), s.NoShrink(true)}
			if entry.Folder {
				wrapAttrs = append(wrapAttrs, s.Margin(4, 0, 0))
			}
			ui.Box().Key(entry.Path).Style(wrapAttrs...).Children(func() {
				buildLine(false, max(4, indent-6))
			})
		} else {
			buildLine(true, indent)
		}
		if entry.Folder {
			a.folderContents(entry.Path, data.children, func() { a.projectTreeRows(data.children, depth+1, tab, disabled) })
		}
		if len(outline) > 0 {
			a.headingContents(headingGroup{path: key}, !showOutline, outline, a.treeHeadingCollapsed[key], func() { a.fileTreeHeadings(data, depth, tab, current, disabled) })
		}
	}
}

func (a *application) treeRowBody(row ui.Element, data treeRow, indent float32, current, currentHeading, inverted bool) {
	c := ui.Current()
	t, colors := c.Theme(), a.workspacePanelColors()
	entry := data.ProjectEntry
	left, size, weight, ink := indent+21, float32(11.3), 400, s.Palette.Text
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
		if a.colorizeFileTreeNames() {
			if data.status == treeTodo {
				ink = s.Palette.TextMuted
			} else if data.status != treeAll {
				ink = progressInk(t.Dark, data.status)
			}
		}
		if current && !currentHeading {
			weight = 580
		}
	}
	size = a.palette.def.previewSize(size, 13)
	folderInk := colors.faint
	if inverted {
		ink, folderInk = t.AccentText, t.AccentText
	}
	row.AccessSelected(current).Style(s.Padding(0, 5, 0, left), s.Gap(7)).Children(func() {
		if entry.Folder {
			a.workspaceGlyph(icon, 14, folderInk)
			if a.palette.def.winUIPreview {
				fluentGlyph("folder", 16, folderInk)
			}
		} else if a.palette.def.winUIPreview {
			fluentGlyph("file", 16, folderInk)
		}
		ui.Text(entry.Title()).Style(s.FontSize(size), s.FontWeight(s.Weight(weight)), s.TextColor(ink), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1)).Role(ui.RoleNone)
	})
}

func (a *application) activateTreeRow(data treeRow) {
	entry := data.ProjectEntry
	a.selectedTreeHeadings = nil
	switch {
	case entry.Folder:
		a.treeSelect.replace()
		if a.handleCorkboardFolderClick(entry.Path) || a.handleContinuousFolderClick(entry.Path) {
			return
		}
		a.focusedFolder = entry.Path
		if len(data.children) > 0 {
			a.toggleFolder(entry.Path)
		} else {
			a.bumpPanels()
		}
	case ui.Current().Modifiers()&(ui.Ctrl|ui.Super) != 0:
		a.treeSelect.toggle(entry.Path)
		a.bumpPanels()
	case data.reference:
		a.treeSelect.replace(entry.Path)
		a.openTreeReference(entry.Path)
	default:
		a.treeSelect.replace(entry.Path)
		if a.handleContinuousFileClick(entry.Path) {
			a.bumpPanels()
			return
		}
		a.openPath(entry.Path, nil)
	}
}
