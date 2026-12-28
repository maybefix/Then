package main

import (
	"fmt"
	"slices"
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/notation"
)

func (a *application) toggleFileOutline(path string) {
	if a.collapsedFileOutlines[path] {
		delete(a.collapsedFileOutlines, path)
	} else {
		if a.collapsedFileOutlines == nil {
			a.collapsedFileOutlines = make(map[string]bool)
		}
		a.collapsedFileOutlines[path] = true
	}
	a.animateHeadings(headingGroup{path: path})
	a.bumpPanels()
}

func (a *application) fileTreeHeadings(data treeRow, depth int, tab *manuscriptTab, current, disabled bool) {
	headings := data.file.headings
	active := -1
	if current {
		line := tab.editor.CaretLine()
		active = sort.Search(len(headings), func(i int) bool { return headings[i].Line > line }) - 1
	}
	var chain [6]int
	for i := range chain {
		chain[i] = -1
	}
	for i, level := active, len(chain); i >= 0 && level > 0; i-- {
		if headings[i].Depth < level {
			level = headings[i].Depth
			chain[level] = i
		}
	}
	path := projectSearchPath(data.Path)
	states := a.treeHeadingCollapsed[path]
	guides := a.showOutlineGuides()
	box := ui.Column().Key("outline:"+path).Style(s.Width(s.Fill), s.Padding(1, 0, 4, 0))
	if guides {
		guideX := float32(35 + depth*14)
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.H > 5 {
				p.Fill(ui.Rect{X: r.X + guideX, Y: r.Y, W: 1, H: r.H - 5}, s.Palette.Border, 0)
			}
		})
	}
	box.Children(func() {
		a.fileTreeHeadingList(data, headings, 0, len(headings), depth, chain, states, guides, disabled)
	})
}

func (a *application) fileTreeHeadingList(data treeRow, headings []notation.Heading, start, end, depth int,
	chain [6]int, states map[outlineHeadingKey]bool, guides, disabled bool) {
	for i := start; i < end; {
		heading := headings[i]
		next := i + 1
		for next < end && headings[next].Depth > heading.Depth {
			next++
		}
		children := next > i+1
		key := outlineHeadingKey{heading.Line, heading.Level, heading.Title}
		collapsed := children && states[key]
		indent := 47 + 14*float32(depth) + 16*float32(heading.Depth)
		a.fileTreeHeading(data.Path, heading, indent, depth, chain[heading.Depth] == i, children, collapsed, disabled)
		if children {
			a.headingContents(headingGroup{path: projectSearchPath(data.Path), key: key}, collapsed, headings[i+1:next], states, func() {
				box := ui.Column().Key(struct {
					outlineHeadingKey
					children bool
				}{key, true}).Style(s.Width(s.Fill))
				if guides {
					guideX := float32(35 + depth*14 + (heading.Depth+1)*16)
					box.Draw(func(p *ui.Painter, r ui.Rect) {
						if r.H > 4 {
							p.Fill(ui.Rect{X: r.X + guideX, Y: r.Y, W: 1, H: r.H - 4}, s.Palette.Border, 0)
						}
					})
				}
				box.Children(func() {
					a.fileTreeHeadingList(data, headings, i+1, next, depth, chain, states, guides, disabled)
				})
			})
		}
		i = next
	}
}

func (a *application) fileTreeHeading(path string, heading notation.Heading, indent float32, depth int,
	selected, children, collapsed, disabled bool) {
	c := ui.Current()
	t, colors := c.Theme(), a.workspacePanelColors()
	headingKey := outlineHeadingKey{heading.Line, heading.Level, heading.Title}
	location := headingLocation{path, headingKey}
	chosen := slices.Contains(a.selectedTreeHeadings, location)
	boxAttrs := []s.Attr{s.Width(s.Fill), s.Height(25), s.NoShrink(true)}
	if a.palette.def.winUIPreview {
		boxAttrs = append(boxAttrs, s.Height(34), s.Padding(0, 0, 0, 5))
	}
	if a.palette.defaultFolio {
		boxAttrs = append(boxAttrs, s.Padding(0, 6))
	}
	ui.Box().Key(headingKey).Style(boxAttrs...).Children(func() {
		label := fmt.Sprintf("H%d %s、%d行目", heading.Level, heading.Title, heading.Line+1)
		inverted := (selected || chosen) && a.palette.def.tuiFrame && !a.palette.defaultFolio
		rowAttrs := []s.Attr{
			s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 36, 0, indent), s.Gap(5),
			s.Align(s.Center), s.Justify(s.Start),
		}
		if a.palette.defaultFolio {
			rowAttrs = append(rowAttrs, s.Padding(0, 30, 0, max(0, indent-6)), s.Radius(6))
			if selected || chosen {
				rowAttrs = append(rowAttrs, s.TextColor(colors.accentStrong), s.Background(s.Hex(defaultFolioSelectedBg)))
			} else {
				rowAttrs = append(rowAttrs, s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
			}
		} else if inverted {
			rowAttrs = append(rowAttrs, s.TextColor(t.AccentText), s.Background(t.Accent))
		} else if selected || chosen {
			rowAttrs = append(rowAttrs, s.TextColor(colors.accentStrong), s.Background(t.Accent.Alpha(.09).Over(t.Background)))
		} else {
			rowAttrs = append(rowAttrs, s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
		}
		if a.palette.def.glass {
			rowAttrs = append(rowAttrs, s.Radius(14))
		}
		row := ui.ButtonBase().Role(ui.RoleTreeItem).Level(depth + 2 + heading.Depth).Label(label).Tooltip(heading.Title).
			Style(rowAttrs...).
			FocusRingOffset(-2).Disabled(disabled).AccessSelected(selected || chosen)
		if a.palette.def.winUIPreview && (selected || chosen) {
			fluentSelectedRow(row, t, true)
		} else if a.palette.defaultFolio && (selected || chosen) {
			accent := t.Accent
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				h := min(float32(13), max(0, r.H-10))
				p.Fill(ui.Rect{X: r.X + 2, Y: r.Y + (r.H-h)/2, W: 2.5, H: h}, accent, 1.25)
			})
		}
		if !disabled {
			row.Drag(a.headingDragFor(location))
			row.ContextMenu(func(m *ui.Menu) {
				m.Item("別ファイルへ切り出す…").Disabled(chosen && len(a.selectedTreeHeadings) > 1).OnClick(func() {
					a.askExtractHeading(location)
				})
			})
			a.dragToDetachedCanvas(row)
			a.headingDropZone(row, location)
		}
		row.Children(func() {
			hashInk := colors.faint
			if inverted {
				hashInk = t.AccentText
			}
			ui.Text("#").Style(s.FontSize(a.palette.def.previewSize(10, 12)), s.Width(17), s.NoShrink(true), s.TextColor(hashInk)).Role(ui.RoleNone)
			ui.Text(heading.Title).Style(s.FontSize(a.palette.def.previewSize(11, 13)), s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
			if inverted {
				a.treeCount(heading.SectionCount).Style(s.TextColor(t.AccentText))
			} else {
				a.treeCount(heading.SectionCount)
			}
		}).OnClick(func() {
			if ui.Current().Modifiers()&(ui.Ctrl|ui.Super) != 0 {
				if i := slices.Index(a.selectedTreeHeadings, location); i >= 0 {
					a.selectedTreeHeadings = slices.Delete(a.selectedTreeHeadings, i, i+1)
				} else {
					a.selectedTreeHeadings = append(a.selectedTreeHeadings, location)
				}
				a.bumpPanels()
				return
			}
			a.selectedTreeHeadings = []headingLocation{location}
			a.bumpPanels()
			jump := func(tab *manuscriptTab) {
				if tab != nil {
					if line, ok := treeHeadingLine(tab.editor.Text().String(), heading); ok {
						tab.editor.JumpToLine(line)
					} else {
						a.status = "見出しが見つかりませんでした"
						a.bumpStatus()
					}
				}
			}
			if a.handleContinuousHeadingClick(path, jump) {
				return
			}
			if a.active != nil && samePath(a.active.file.Path, path) {
				jump(a.active)
			} else {
				a.openPath(path, jump)
			}
		})
		if !children {
			return
		}
		icon, action, arrow := "chevron-down", "を折りたたむ", ui.KeyLeft
		if collapsed {
			icon, action, arrow = "chevron-right", "を展開", ui.KeyRight
		}
		toggle := func() {
			if a.treeHeadingCollapsed == nil {
				a.treeHeadingCollapsed = make(map[string]map[outlineHeadingKey]bool)
			}
			p := projectSearchPath(path)
			if a.treeHeadingCollapsed[p] == nil {
				a.treeHeadingCollapsed[p] = make(map[outlineHeadingKey]bool)
			}
			if collapsed {
				delete(a.treeHeadingCollapsed[p], headingKey)
			} else {
				a.treeHeadingCollapsed[p][headingKey] = true
			}
			a.animateHeadings(headingGroup{path: p, key: headingKey})
			a.bumpPanels()
		}
		row.OnShortcut(0, arrow, toggle)
		panelIconButton(icon, heading.Title+action, 19, 25, 4, disabled, false).Key("disclosure").
			Style(s.Position(s.Absolute), s.Left(indent-21), s.Top(0), s.ZIndex(1)).Expanded(!collapsed).OnClick(toggle)
	})
}
