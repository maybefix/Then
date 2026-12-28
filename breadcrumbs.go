package main

import (
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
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

func (a *application) breadcrumbSpace(width, captionWidth float32, belowTabs bool) float32 {
	available := max(0, width-captionWidth-134)
	if a.libraryGate {
		available = min(available, max(0, width-443))
	}
	return available
}

func (a *application) reactiveBreadcrumbs(captionWidth float32, belowTabs bool) {
	c := ui.Current()
	breakpoint := ui.NewMemo(func() int {
		available := a.breadcrumbSpace(c.Size().Get().Width, captionWidth, belowTabs)
		switch {
		case available < 240:
			return 3
		case available < 480:
			return 2
		case belowTabs && available < 720:
			return 1
		default:
			return 0
		}
	})
	ui.Dynamic(func() {
		_ = a.ui.topbar.Get()
		_ = breakpoint.Get()
		a.breadcrumbs(captionWidth, belowTabs)
	})
}

func (a *application) workspaceBreadcrumbBar() {
	height := float32(breadcrumbBarHeight)
	if a.documentTabsDisplayMode() == tabsDisplayToggle {
		height = max(height, a.documentTabsHeight())
	}
	bar := ui.Row().Key("workspace breadcrumb bar").Style(s.Height(height), s.NoShrink(true), s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), s.Background(a.palette.canvasBg))
	if a.palette.def.winUISurface() {
		bar.Style(s.Background(s.Palette.Surface), s.BorderWidth(0))
	} else if a.palette.def.glass {
		bar.Style(s.BorderWidth(0))
	} else if a.palette.backdrop && a.palette.fluent && a.palette.floatingCard {
		// The selected tab joins this layer, as in Default (light).
		bar.Style(s.Background(a.palette.layer), s.BorderColor(a.palette.stroke))
	} else if a.palette.backdrop {
		bar.Style(s.Background(s.Transparent), s.BorderColor(a.palette.stroke))
	} else if a.palette.acrylicOn() {
		bar.Material(a.palette.barMaterial()).Style(s.BorderColor(a.palette.rimColor()))
	} else if a.palette.def.id == "standard" {
		bar.Style(s.Background(a.palette.topbarBg))
	} else if !a.palette.floatingCard {
		bar.Style(s.Background(a.palette.tabs))
	}
	if a.documentTabsDisplayMode() == tabsDisplayToggle {
		a.animateTitleRow(bar)
	}
	bar.Children(func() { a.reactiveBreadcrumbs(0, true) })
}

func (a *application) breadcrumbs(captionWidth float32, belowTabs bool) {
	c := ui.Current()
	state := &a.breadcrumb
	width := c.Size().Peek().Width
	available := a.breadcrumbSpace(width, captionWidth, belowTabs)
	compact, minimal := available < 480, available < 240
	medium := belowTabs && available < 720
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
	var hiddenEntries, hiddenHeadings []item
	showEntry := func(i int, entry document.ProjectEntry) bool {
		if compact {
			return len(chain) == 0 && i == len(trail)-1
		}
		return !belowTabs || i >= len(trail)-3 || !entry.Folder
	}
	showHeading := func(i int) bool {
		if compact || medium {
			return i == len(chain)-1
		}
		if belowTabs {
			return i >= len(chain)-2
		}
		return true
	}
	if compact || belowTabs {
		for i, entry := range trail {
			entry := entry
			if showEntry(i, entry) {
				continue
			}
			mark, choose := "▤", func() {
				if a.handleContinuousFileClick(entry.Path) {
					return
				}
				a.openPath(entry.Path, nil)
			}
			if entry.Folder {
				mark, choose = "▸", func() { a.focusBreadcrumbFolder(entry.Path) }
			}
			hiddenEntries = append(hiddenEntries, item{entry.Name, mark, choose})
		}
		for i, h := range chain {
			if showHeading(i) {
				continue
			}
			h := h
			hiddenHeadings = append(hiddenHeadings, item{h.Title, "#", func() {
				tab.editor.JumpToLine(h.Line)
				if a.continuous.open && a.continuous.view != nil {
					a.continuous.view.Focus()
					a.bumpContinuousSelection()
				}
			}})
		}
	}
	ui.Row().Key("breadcrumbs").Role(ui.RoleNavigation).Label("パンくず").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 0, 0, 8), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		gap := func(label string) {
			if a.palette.def.winUIPreview {
				ui.Box().Style(s.Width(18), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					a.workspaceGlyph("chevron-right", 10, s.Palette.TextMuted)
				})
				return
			}
			ui.Text(label).Style(s.FontSize(12), s.Width(18), s.NoShrink(true), s.TextAlign(s.Center), s.TextColor(s.Palette.TextMuted), s.Opacity(.40)).Role(ui.RoleNone)
		}
		overflow := func(key, label string, includeScope bool, items []item) {
			a.breadcrumbPopover("…", label, "", key, 230, func() {
				if includeScope {
					mark := "▸"
					if scope == nil {
						mark = "⌂"
					}
					a.breadcrumbRow(title, mark, 0, func() {
						state.open = false
						a.bumpTopbar()
						if scope != nil {
							a.focusBreadcrumbFolder(scope.Path)
						} else {
							a.openProject()
						}
					}).Key("scope")
				}
				for i, entry := range items {
					entry := entry
					a.breadcrumbRow(entry.label, entry.mark, 0, func() {
						state.open = false
						a.bumpTopbar()
						entry.choose()
					}).Key(i)
				}
			})
		}
		if minimal {
			overflow("overflow", "省略されたパンくずを表示", true, append(slices.Clone(hiddenEntries), hiddenHeadings...))
		}
		if scope != nil && scope.LibraryRoot != "" && !samePath(scope.LibraryRoot, scope.Path) {
			name := cmpOr(a.libraryDisplayName, filepath.Base(scope.LibraryRoot))
			ui.ButtonBase().Key("library").Label(name).Tooltip("ライブラリ「"+name+"」へ戻る").Disabled(a.busy).Style(
				s.Height(26), s.Padding(0, 6), s.Gap(5), s.MaxWidth(a.palette.def.previewSize(152, 220)), s.MinWidth(0), buttonRadius(5),
				s.TextColor(s.Palette.TextMuted), s.Opacity(a.palette.def.previewSize(.68, 1)),
				s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.Opacity(1)),
				s.Focused(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.Opacity(1)),
			).Children(func() {
				ui.Icon(writingIcons["book"]).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				ui.Text(name).Style(s.FontSize(a.palette.def.previewSize(12, 13)), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).Role(ui.RoleNone)
			}).OnClick(func() { a.openWorkspace(scope.LibraryRoot) })
			gap("›")
		}
		if !minimal {
			a.breadcrumbPopover(title, "プロジェクトを切り替え", "", "workspace", 326, func() { a.workspaceSwitcher(title) })
			if compact {
				if combined := append(slices.Clone(hiddenEntries), hiddenHeadings...); len(combined) > 0 {
					gap("›")
					overflow("overflow", "省略されたパンくずを表示", false, combined)
				}
			} else if len(hiddenEntries) > 0 {
				gap("›")
				overflow("overflow", "省略されたパンくずを表示", false, hiddenEntries)
			}
		}
		for i, entry := range trail {
			entry := entry
			if !showEntry(i, entry) {
				continue
			}
			gap("›")
			if entry.Folder {
				a.breadcrumbPopover(entry.Name, entry.Name+" の項目", "", entry.Path, 326, func() { a.folderBreadcrumb(entry.Path) })
			} else {
				file := ui.Text(entry.Name).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).Tooltip(entry.Name)
				if a.palette.def.winUIPreview {
					file.Style(s.FontSize(13), s.TextColor(s.Palette.Text))
					if belowTabs {
						file.Style(s.MaxWidth(220))
					}
				} else if belowTabs {
					file.Style(s.MaxWidth(150), s.FontWeight(400), s.TextColor(s.Palette.TextMuted), s.Opacity(.68))
				}
			}
		}
		if len(chain) > 0 {
			gap("/")
			shownHeading := false
			if !compact && len(hiddenHeadings) > 0 {
				overflow("overflow-headings", "省略された見出しを表示", false, hiddenHeadings)
				shownHeading = true
			}
			for i, h := range chain {
				h := h
				if !showHeading(i) {
					continue
				}
				if shownHeading {
					gap("›")
				}
				shownHeading = true
				a.breadcrumbPopover(h.Title, h.Title+" のアウトライン", "", "outline:"+h.Title, min(360, width-240), func() { a.outlineBreadcrumb(tab) })
			}
		}
		if !belowTabs {
			ui.Box().Style(s.Grow(1), s.Height(s.Fill)).DragWindow()
		}
	})
}

func (a *application) breadcrumbPopover(name, label, icon, key string, width float32, content func()) {
	c := ui.Current()
	b := &a.breadcrumb
	showing := b.open && b.menu == key
	openSig := ui.NewSignal(showing)
	first := true
	ui.Watch(openSig.Get, func(v, _ bool) {
		if first {
			first = false
			return
		}
		if !v && b.open && b.menu == key {
			b.open = false
			a.bumpTopbar()
		}
	})
	btnAttrs := []s.Attr{s.Height(26), s.MaxWidth(150), s.MinWidth(24), s.Shrink(1), s.Padding(0, 7), s.Gap(6), buttonRadius(5), s.TextColor(s.Palette.TextMuted)}
	if showing {
		btnAttrs = append(btnAttrs, s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	} else {
		btnAttrs = append(btnAttrs,
			s.Opacity(a.palette.def.previewSize(.68, 1)),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.Opacity(1)),
			s.Focused(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text), s.Opacity(1)),
		)
	}
	if a.palette.def.winUIPreview {
		btnAttrs = append(btnAttrs, s.MaxWidth(220), s.Radius(5), s.Hover(s.Background(c.Theme().Text.Alpha(.075))))
		if strings.HasPrefix(key, "outline:") {
			btnAttrs = append(btnAttrs, s.TextColor(s.Palette.Text), s.FontWeight(600))
		}
	}
	button := ui.ButtonBase().Key(key).Label(label).Tooltip(name).Expanded(showing).Disabled(a.navigationDisabled()).
		Style(btnAttrs...)
	button.Children(func() {
		if icon != "" {
			panelIcon(icon, 15, s.Palette.TextMuted)
		}
		ui.Text(name).Style(s.FontSize(a.palette.def.previewSize(12, 13)), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).Role(ui.RoleNone)
	}).OnClick(func() {
		b.open, b.menu, b.folder, b.query = !showing, key, key, ""
		a.bumpTopbar()
	})
	ui.PopoverBase(button, openSig, func(popup ui.Element) {
		popup.Key("breadcrumb-popup:"+key).Style(
			s.Width(width),
			s.MaxHeight(func() s.Length { return s.Px(max(0, c.Size().Get().Height-52)) }),
			s.Padding(5), s.Gap(4), buttonRadius(8),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: s.Hex("#000000").Alpha(.22)}),
		)
		a.popoverThemed(popup, func() {
			ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).TrackScroll(a.scrollState("breadcrumb:" + key)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(content)
			})
		})
	})
}

func (a *application) breadcrumbRow(label, icon string, indent float32, action func()) ui.Element {
	button := ui.ButtonBase().Label(label).Role(ui.RoleButton).Style(
		s.Height(28), s.Width(s.Fill), s.Padding(0, 8, 0, 8+indent), s.Gap(6), buttonRadius(4), s.Justify(s.Start),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Focused(s.Background(s.Palette.SurfaceHover)),
	)
	return button.Children(func() {
		switch icon {
		case "▸", "▤", "#", "⌂":
			ui.Text(icon).Style(s.Width(16), s.NoShrink(true), s.FontSize(11), s.TextAlign(s.Center), s.TextColor(panelTheme().faint)).Role(ui.RoleNone)
		case "":
		default:
			panelIcon(icon, 15, s.Palette.TextMuted)
		}
		ui.Text(label).Style(s.FontSize(12), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).Role(ui.RoleNone)
	}).OnClick(action)
}

func (a *application) workspaceSwitcher(title string) {
	b := &a.breadcrumb
	querySig := bindField(&b.query)
	expandRev := ui.NewSignal(uint64(0))
	bumpExpand := func() { bumpSig(expandRev) }
	ui.Text(title).Style(s.FontSize(13), s.FontWeight(650), s.Padding(4, 8))
	if a.project != nil && a.showWorkspacePaths() {
		ui.Text(a.project.Path).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Padding(0, 8))
	}
	ui.TextInput(querySig).Placeholder("プロジェクトを検索").Label("プロジェクトを検索").Style(s.Height(30), s.Margin(4, 5))
	if a.project != nil {
		ui.Text("現在のプロジェクト").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(4, 8))
		a.breadcrumbRow(title, "book", 0, func() {
			a.focusedFolder = a.project.Path
			a.bumpPanels()
		}).Key("current-project")
		ui.Dynamic(func() {
			_ = expandRev.Get()
			a.workspaceRows(a.scopeEntries(), 1, bumpExpand)
		})
	}
	ui.Text("最近開いたプロジェクト").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(6, 8, 2))
	ui.Dynamic(func() {
		query := strings.ToLower(strings.TrimSpace(querySig.Get()))
		matched := false
		for _, recent := range a.sortedRecent() {
			if recent.Library != nil && recent.Library.Role == "root" || !strings.Contains(strings.ToLower(recent.Name+" "+recent.Path), query) {
				continue
			}
			matched = true
			a.workspaceRecordRow(recent, "folder")
		}
		if !matched {
			ui.Text("一致するプロジェクトがありません").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(4, 8))
		}
		if libraries := a.knownLibraries(); len(libraries) > 0 {
			ui.Text("ライブラリ").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(6, 8, 2))
			for _, library := range libraries {
				if strings.Contains(strings.ToLower(library.Name+" "+library.Path), query) {
					a.workspaceRecordRow(library, "book")
				}
			}
		}
	})
	a.breadcrumbRow("別のフォルダーを開く...", "folder", 0, func() {
		b.open = false
		a.bumpTopbar()
		a.openProject()
	}).Key("open-another-folder")
}

func (a *application) workspaceRecordRow(record workspaceRecord, icon string) {
	label := record.Name
	current := a.project != nil && samePath(a.project.Path, record.Path)
	if current {
		label += "　現在"
	}
	action := func() {
		a.breadcrumb.open = false
		a.bumpTopbar()
		if !current {
			a.openWorkspace(record.Path)
		}
	}
	if !a.showWorkspacePaths() {
		a.breadcrumbRow(label, icon, 0, action).Key(record.Path)
		return
	}
	// Then's workspaceRecordButton: the name over its path, 現在 at the end.
	button := ui.ButtonBase().Key(record.Path).Label(label).Description(record.Path).Role(ui.RoleButton).Style(
		s.MinHeight(28), s.Width(s.Fill), s.Padding(4, 8, 4, 8), s.Gap(6), buttonRadius(4),
		s.Justify(s.Start), s.Align(s.Center),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Focused(s.Background(s.Palette.SurfaceHover)),
	)
	button.Children(func() {
		panelIcon(icon, 15, s.Palette.TextMuted)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Shrink(1), s.Gap(2)).Children(func() {
			ui.Text(record.Name).Style(s.FontSize(12), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
			ui.Text(record.Path).Style(s.FontSize(11), s.TextColor(panelTheme().faint), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
		})
		if current {
			ui.Text("現在").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)).Role(ui.RoleNone)
		}
	}).OnClick(action)
}

func (a *application) workspaceRows(entries []document.ProjectEntry, depth int, onToggle func()) {
	for _, entry := range entries {
		entry := entry
		if !entry.Folder {
			a.breadcrumbRow(entry.Name, "file", float32(depth*14), func() {
				a.breadcrumb.open = false
				a.bumpTopbar()
				if a.handleContinuousFileClick(entry.Path) {
					return
				}
				a.openPath(entry.Path, nil)
			}).Key(entry.Path)
			continue
		}
		b := &a.breadcrumb
		ui.Row().Key(entry.Path).Style(s.Padding(0, 0, 0, float32(depth*14)), s.Height(28), s.Align(s.Center)).Children(func() {
			label, icon := entry.Name+" を展開", "chevronRight"
			if b.expanded[entry.Path] {
				label, icon = entry.Name+" を折りたたむ", "chevronDown"
			}
			toggle := panelButton(label, 22, 28, len(entry.Children) == 0).
				Expanded(b.expanded[entry.Path]).
				Style(
					buttonRadius(4), s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
					s.Pressed(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
					s.Disabled(s.Opacity(.35)),
				)
			toggle.Children(func() {
				ui.Icon(writingIcons[icon]).Style(s.Width(12), s.Height(12), s.NoShrink(true))
			}).OnClick(func() {
				if b.expanded == nil {
					b.expanded = make(map[string]bool)
				}
				b.expanded[entry.Path] = !b.expanded[entry.Path]
				onToggle()
			})
			a.breadcrumbRow(entry.Name, "folder", 0, func() {
				if b.expanded == nil {
					b.expanded = make(map[string]bool)
				}
				b.expanded[entry.Path], a.focusedFolder = true, entry.Path
				onToggle()
				a.bumpPanels()
			})
		})
		if b.expanded[entry.Path] {
			a.workspaceRows(entry.Children, depth+1, onToggle)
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
	a.bumpApp()
}

func (a *application) folderBreadcrumb(anchor string) {
	b := &a.breadcrumb
	navRev := ui.NewSignal(uint64(0))
	bumpNav := func() { bumpSig(navRev) }
	ui.Dynamic(func() {
		_ = navRev.Get()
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
			ui.Row().Style(s.Height(28), s.Gap(5), s.Align(s.Center)).Children(func() {
				parent := filepath.Dir(path)
				backBtn := panelButton(filepath.Base(parent)+" に戻る", 25, 26, false).Style(
					buttonRadius(4), s.TextColor(s.Palette.TextMuted),
					s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
					s.Pressed(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
				)
				backBtn.Children(func() {
					ui.Icon(writingIcons["back"]).Style(s.Width(13), s.Height(13), s.NoShrink(true))
				}).OnClick(func() {
					b.folder = parent
					bumpNav()
				})
				ui.Text(filepath.Base(path)).Style(s.FontSize(12), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			})
		}
		for i, entry := range entries {
			entry := entry
			row := ui.Row().Key(entry.Path).Style(s.Height(28), s.Align(s.Center), s.Radius(3)).Role(ui.RoleGroup).Label(entry.Name).Description(entry.Path)
			a.breadcrumbRowDrag(row, path, entry, bumpNav)
			row.Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					icon := "file"
					if entry.Folder {
						icon = "folder"
					}
					a.breadcrumbRow(entry.Name, icon, 0, func() {
						if entry.Folder {
							b.folder = entry.Path
							bumpNav()
							a.focusBreadcrumbFolder(entry.Path)
						} else {
							b.open = false
							a.bumpTopbar()
							if a.handleContinuousFileClick(entry.Path) {
								return
							}
							a.openPath(entry.Path, nil)
						}
					})
				})
				for _, move := range []struct {
					mark, label, position string
					n                     int
				}{{"↑", "上", "before", i - 1}, {"↓", "下", "after", i + 1}} {
					move := move
					chromeButton(move.mark, entry.Name+" を"+move.label+"へ移動", 23, 24,
						move.n < 0 || move.n >= len(entries)).Key(move.position).OnClick(func() {
						a.moveEntry(treeDrag{path: entry.Path, folder: entry.Folder}, treeDrop{target: entries[move.n].Path, position: move.position})
						bumpNav()
					})
				}
				chromeButton("✎", entry.Name+" の名前を変更", 23, 24, false).OnClick(func() { b.open = false; a.bumpTopbar(); a.askRename(entry) })
				chromeButton("×", entry.Name+" を削除", 23, 24, false).OnClick(func() { b.open = false; a.bumpTopbar(); a.askDelete(entry) })
			})
		}
		if len(entries) == 0 {
			ui.Text("テキストファイルまたはフォルダーがありません").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(5, 8))
		}
		a.breadcrumbRow("新規ファイルを作成", "", 0, func() { b.open = false; a.bumpTopbar(); a.askCreateFile(path) }).Key("new-file")
		a.breadcrumbRow("新規フォルダーを作成", "", 0, func() { b.open = false; a.bumpTopbar(); a.askCreateFolder(path) }).Key("new-folder")
	})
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
func (a *application) breadcrumbRowDrag(row ui.Element, folder string, entry document.ProjectEntry, onMoved func()) {
	if a.navigationDisabled() {
		return
	}
	dragging := ui.NewSignal(false)
	row.Drag(breadcrumbDrag{folder: folder, path: entry.Path, isFolder: entry.Folder}).
		OnDragging(func(d bool) { dragging.Set(d) }).
		Style(s.Opacity(func() float32 {
			if dragging.Get() {
				return .45
			}
			return 1
		}))
	isBefore := func(at ui.Point) bool {
		_, y, ok := row.WindowToLocal(at.X, at.Y)
		if !ok {
			return false
		}
		if h := row.LayoutBounds().H; h > 0 && y < h/2 || h <= 0 && y < 14 {
			return true
		}
		return false
	}
	var over, before bool
	row.OnDragOver(func(drag breadcrumbDrag, in bool) {
		over = in && samePath(drag.folder, folder)
		row.Repaint()
	}).OnDragMove(func(drag breadcrumbDrag, at ui.Point) {
		if !samePath(drag.folder, folder) {
			return
		}
		next := isBefore(at)
		if !over || next != before {
			over, before = true, next
			row.Repaint()
		}
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !over {
			return
		}
		accent := s.Hex("#2f6feb")
		y := r.Y + r.H - 1
		if before {
			y = r.Y - 1
		}
		p.Fill(ui.Rect{X: r.X + 7, Y: y, W: r.W - 14, H: 2}, accent, 2)
	}).OnDrop(func(drag breadcrumbDrag, at ui.Point) {
		over = false
		row.Repaint()
		if samePath(drag.folder, folder) && !samePath(drag.path, entry.Path) {
			position := "after"
			if isBefore(at) {
				position = "before"
			}
			a.moveEntry(treeDrag{path: drag.path, folder: drag.isFolder}, treeDrop{target: entry.Path, position: position})
			if onMoved != nil {
				onMoved()
			}
		}
	})
}

func (a *application) outlineBreadcrumb(tab *manuscriptTab) {
	b := &a.breadcrumb
	querySig := bindField(&b.query)
	ui.TextInput(querySig).Placeholder("見出しを検索").Label("見出しを検索").Style(s.Height(30), s.Margin(4, 5))
	ui.Dynamic(func() {
		q := strings.ToLower(querySig.Get())
		for _, h := range a.outline.headings {
			h := h
			if strings.Contains(strings.ToLower(h.Title), q) {
				a.breadcrumbRow(h.Title, "", float32(h.Level-1)*18, func() {
					b.open = false
					a.bumpTopbar()
					tab.editor.JumpToLine(h.Line)
					if a.continuous.open && a.continuous.view != nil {
						a.continuous.view.Focus()
						a.bumpContinuousSelection()
					}
				}).Key(h.Line)
			}
		}
	})
}
