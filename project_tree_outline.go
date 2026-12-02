package main

import (
	"fmt"
	"slices"
	"sort"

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
}

func (a *application) fileTreeHeadings(c *ui.Context, data treeRow, depth int, tab *manuscriptTab, current, disabled bool) {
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
	box := ui.Column(c.Key("outline:"+path)).FillWidth().Padding(1, 0, 4, 0)
	if guides {
		t := c.Theme()
		guideX := float32(35 + depth*14)
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.H > 5 {
				p.Fill(ui.Rect{X: r.X + guideX, Y: r.Y, W: 1, H: r.H - 5}, t.Border, 0)
			}
		})
	}
	box.Children(func() {
		a.fileTreeHeadingList(c, data, headings, 0, len(headings), depth, chain, states, guides, disabled)
	})
}

func (a *application) fileTreeHeadingList(c *ui.Context, data treeRow, headings []notation.Heading, start, end, depth int,
	chain [6]int, states map[outlineHeadingKey]bool, guides, disabled bool) {
	t := c.Theme()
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
		a.fileTreeHeading(c.Key(key), data.Path, heading, indent, depth, chain[heading.Depth] == i, children, collapsed, disabled)
		if children && !collapsed {
			box := ui.Column(c.Key(struct {
				outlineHeadingKey
				children bool
			}{key, true})).FillWidth()
			if guides {
				guideX := float32(35 + depth*14 + (heading.Depth+1)*16)
				box.Draw(func(p *ui.Painter, r ui.Rect) {
					if r.H > 4 {
						p.Fill(ui.Rect{X: r.X + guideX, Y: r.Y, W: 1, H: r.H - 4}, t.Border, 0)
					}
				})
			}
			box.Children(func() {
				a.fileTreeHeadingList(c, data, headings, i+1, next, depth, chain, states, guides, disabled)
			})
		}
		i = next
	}
}

func (a *application) fileTreeHeading(c *ui.Context, path string, heading notation.Heading, indent float32, depth int,
	selected, children, collapsed, disabled bool) {
	t, colors := c.Theme(), panelTheme(c)
	location := headingLocation{path, outlineHeadingKey{heading.Line, heading.Level, heading.Title}}
	chosen := slices.Contains(a.selectedTreeHeadings, location)
	ui.Box(c).FillWidth().Height(25).Shrink(0).Children(func() {
		label := fmt.Sprintf("H%d %s、%d行目", heading.Level, heading.Title, heading.Line+1)
		row := ui.ButtonBase(c).Role(ui.RoleTreeItem).Level(depth+2+heading.Depth).Label(label).Tooltip(heading.Title).
			Fill().Padding(0, 59, 0, indent).Gap(5).AlignItems(ui.Center).Justify(ui.Start).
			FocusRingOffset(-2).Disabled(disabled).AccessSelected(selected || chosen)
		if !disabled {
			row.Drag(a.headingDragFor(location))
			a.dragToDetachedCanvas(row)
			a.headingDropZone(row, location)
		}
		ink := t.TextMuted
		if selected || chosen {
			ink = colors.accentStrong
			row.Background(t.Accent.Alpha(.09).Over(t.Background))
		} else if row.Hovered() {
			ink = t.Text
			row.Background(t.SurfaceHover)
		}
		row.Children(func() {
			ui.Text(c, "#").FontSize(10).Width(17).Shrink(0).TextColor(colors.faint).Role(ui.RoleNone)
			ui.Text(c, heading.Title).FontSize(11).TextColor(ink).MinWidth(0).Grow(1).SingleLine().Ellipsis("…").Role(ui.RoleNone)
			treeCount(c, heading.SectionCount)
		}).OnClick(func() {
			if row.ClickModifiers()&(ui.Ctrl|ui.Super) != 0 {
				if i := slices.Index(a.selectedTreeHeadings, location); i >= 0 {
					a.selectedTreeHeadings = slices.Delete(a.selectedTreeHeadings, i, i+1)
				} else {
					a.selectedTreeHeadings = append(a.selectedTreeHeadings, location)
				}
				return
			}
			a.selectedTreeHeadings = []headingLocation{location}
			jump := func(tab *manuscriptTab) {
				if tab != nil {
					if line, ok := treeHeadingLine(tab.editor.Text().String(), heading); ok {
						tab.editor.JumpToLine(line)
					} else {
						a.status = "見出しが見つかりませんでした"
					}
				}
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
			path := projectSearchPath(path)
			if a.treeHeadingCollapsed[path] == nil {
				a.treeHeadingCollapsed[path] = make(map[outlineHeadingKey]bool)
			}
			key := outlineHeadingKey{heading.Line, heading.Level, heading.Title}
			if collapsed {
				delete(a.treeHeadingCollapsed[path], key)
			} else {
				a.treeHeadingCollapsed[path][key] = true
			}
		}
		row.OnShortcut(0, arrow, toggle)
		panelIconButton(c.Key("children"), icon, heading.Title+action, 19, 25, 4, disabled, false).
			Absolute().Left(indent - 21).Top(0).ZIndex(1).Expanded(!collapsed).OnClick(toggle)
	})
}
