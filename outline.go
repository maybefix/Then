package main

import (
	"fmt"
	"sort"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/notation"
)

type manuscriptOutline struct {
	focus     bool
	snapshot  ui.TextSnapshot
	headings  []notation.Heading
	jumpedTab *manuscriptTab
	jumpedTo  outlineHeadingKey
}

type outlineHeadingKey struct {
	line, level int
	title       string
}

func (o *manuscriptOutline) update(text ui.TextSnapshot) {
	if o.snapshot != text {
		o.snapshot = text
		o.headings = notation.Headings(text.String())
	}
}

func (o *manuscriptOutline) headingAt(line int) int {
	return sort.Search(len(o.headings), func(i int) bool { return o.headings[i].Line > line }) - 1
}

func (a *application) toggleOutline() {
	if a.currentEditingTab() == nil || a.navigationDisabled() || a.activeComposing() {
		return
	}
	panel := &a.panels.outline
	if panel.status == panelOpen && a.panels.showHeadings {
		a.hidePanel(panel, panelClosed)
	} else {
		a.panels.showHeadings = true
		a.openPanel(panel)
	}
}

func (a *application) outlineView(tab *manuscriptTab, closeButton ui.Element, disabled bool) {
	c := ui.Current()
	o := &a.outline
	text := tab.editor.CommittedText()
	o.update(text)
	active := o.headingAt(tab.editor.CaretLine())
	if o.jumpedTab != nil {
		if o.jumpedTab != tab || active < 0 {
			o.jumpedTab = nil
		} else {
			h := o.headings[active]
			if o.jumpedTo != (outlineHeadingKey{h.Line, h.Level, h.Title}) {
				o.jumpedTab = nil
			}
		}
	}
	var chain [6]int
	for i := range chain {
		chain[i] = -1
	}
	for i, depth := active, len(chain); i >= 0 && depth > 0; i-- {
		if o.headings[i].Depth < depth {
			depth = o.headings[i].Depth
			chain[depth] = i
		}
	}
	focus := o.focus && !disabled
	if focus {
		o.focus = false
	}
	t, colors := c.Theme(), panelTheme()
	ui.Column().Key(tab).Style(s.Grow(1), s.MinHeight(0)).Role(ui.RoleNavigation).
		Label("現在の原稿の見出し").Children(func() {
		if len(o.headings) == 0 {
			if focus {
				closeButton.Focus()
			}
			ui.Text("見出しがありません").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(10, 12))
			return
		}
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 0, 8)).TrackScroll(a.scrollState(fmt.Sprintf("panel:outline:%p", tab))).FocusGroup(ui.Vertical).Children(func() {
			var list func(int, int)
			list = func(start, end int) {
				for i := start; i < end; {
					heading := o.headings[i]
					next := i + 1
					for next < end && o.headings[next].Depth > heading.Depth {
						next++
					}
					hasChildren := next > i+1
					key := outlineHeadingKey{heading.Line, heading.Level, heading.Title}
					group := headingGroup{tab: tab, key: key}
					collapsed := hasChildren && tab.collapsedHeadings[key]
					current := chain[heading.Depth] == i
					indent := 47 + float32(heading.Depth)*16
					ui.Box().Key(heading.Line).Style(s.Width(s.Fill), s.Height(25), s.NoShrink(true)).Children(func() {
						level := fmt.Sprintf("H%d", heading.Level)
						label := fmt.Sprintf("%s %s、%d行目", level, heading.Title, heading.Line+1)
						rowAttrs := []s.Attr{
							s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 12, 0, indent), s.Gap(5),
							s.Align(s.Center), s.Justify(s.Start),
						}
						if current {
							rowAttrs = append(rowAttrs, s.TextColor(colors.accentStrong), s.Background(s.Hex("#ffffff").Alpha(.035)))
						} else {
							rowAttrs = append(rowAttrs, s.TextColor(s.Palette.TextMuted), styleHoverPressed(s.Background(s.Hex("#ffffff").Alpha(.035)), s.TextColor(s.Palette.Text)))
						}
						if o.jumpedTab == tab && o.jumpedTo == key {
							rowAttrs = append(rowAttrs, s.Background(t.Accent.Alpha(.16).Over(t.Background)))
						}
						row := ui.ButtonBase().Label(label).Tooltip(heading.Title).
							Style(rowAttrs...).FocusRingOffset(-2).Disabled(disabled).AccessSelected(current)
						if !disabled && tab.file.Path != "" {
							a.headingExtractMenu(row, headingLocation{tab.file.Path, key}, false)
						}
						if focus && (i == max(0, active) || collapsed && current) {
							row.AutoFocus()
						}
						row.Children(func() {
							mark := "#"
							if tab.file.Path == "" {
								mark = level
							}
							ui.Text(mark).Style(s.FontSize(10), s.TextColor(colors.faint), s.Width(28), s.NoShrink(true), s.SingleLine(true)).Role(ui.RoleNone)
							ui.Text(heading.Title).Style(s.FontSize(a.palette.def.previewSize(12, 13)), s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
							count := formatCount(heading.SectionCount)
							ui.Text(count).Label(count+"字").Style(s.FontSize(a.palette.def.previewSize(10, 11)), s.TextColor(colors.faint), s.NoShrink(true), s.SingleLine(true))
						}).OnClick(func() {
							if a.currentEditingTab() == tab && tab.editor.Text() == text {
								leaveAlt := a.home.canvas || a.corkboard.open
								a.commitCorkboardEdit()
								a.home.canvas = false
								a.corkboard.open = false
								o.jumpedTab, o.jumpedTo = tab, key
								tab.editor.JumpToLine(heading.Line)
								if a.continuous.open && a.continuous.view != nil {
									a.continuous.view.RevealActive(false)
									a.continuous.view.Focus()
								}
								if leaveAlt {
									a.bumpApp()
								} else {
									a.bumpPanels()
								}
							}
						})
						if hasChildren {
							toggle := func() {
								if tab.collapsedHeadings == nil {
									tab.collapsedHeadings = make(map[outlineHeadingKey]bool)
								}
								if collapsed {
									delete(tab.collapsedHeadings, key)
								} else {
									tab.collapsedHeadings[key] = true
								}
								a.animateHeadings(group)
								a.bumpPanels()
							}
							icon, label, arrow := "chevron-down", heading.Title+"を折りたたむ", ui.KeyLeft
							if collapsed {
								icon, label, arrow = "chevron-right", heading.Title+"を展開", ui.KeyRight
							}
							row.OnShortcut(0, arrow, toggle)
							disclosureInk := colors.faint
							if current {
								disclosureInk = colors.accentStrong
							}
							disclosure := panelButton(label, 34, 25, disabled).Key("disclosure").
								Style(s.Position(s.Absolute), s.Left(indent-30), s.Top(0), s.ZIndex(1), buttonRadius(4), s.Hover(s.Background(colors.strong))).
								TabStop(false).Expanded(!collapsed)
							disclosure.Children(func() { panelIcon(icon, 14, disclosureInk) }).OnClick(toggle)
						}
					})
					if hasChildren {
						a.headingContents(group, collapsed, o.headings[i+1:next], tab.collapsedHeadings, func() { list(i+1, next) })
					}
					i = next
				}
			}
			list(0, len(o.headings))
		})
	})
}
