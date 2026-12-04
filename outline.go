package main

import (
	"fmt"
	"sort"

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

func (a *application) outlineView(c *ui.Context, tab *manuscriptTab, closeButton ui.Element, disabled bool) {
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
	t, colors := c.Theme(), panelTheme(c)
	ui.Column(c.Key(tab)).Grow(1).MinHeight(0).Role(ui.RoleNavigation).
		Label("現在の原稿の見出し").Children(func() {
		if len(o.headings) == 0 {
			if focus {
				closeButton.Focus()
			}
			ui.Text(c, "見出しがありません").FontSize(12).TextColor(t.TextMuted).Padding(10, 12)
			return
		}
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(2, 0, 8).FocusGroup(ui.Vertical).Children(func() {
			hiddenDepth := len(chain)
			for i, heading := range o.headings {
				if heading.Depth > hiddenDepth {
					continue
				}
				hiddenDepth = len(chain)
				hasChildren := i+1 < len(o.headings) && o.headings[i+1].Depth > heading.Depth
				key := outlineHeadingKey{heading.Line, heading.Level, heading.Title}
				collapsed := hasChildren && tab.collapsedHeadings[key]
				if collapsed {
					hiddenDepth = heading.Depth
				}
				current := chain[heading.Depth] == i
				indent := 47 + float32(heading.Depth)*16
				rowContext := c.Key(heading.Line)
				ui.Box(rowContext).FillWidth().Height(25).Shrink(0).Children(func() {
					level := fmt.Sprintf("H%d", heading.Level)
					label := fmt.Sprintf("%s %s、%d行目", level, heading.Title, heading.Line+1)
					row := ui.ButtonBase(rowContext).Label(label).Tooltip(heading.Title).
						Fill().Padding(0, 12, 0, indent).Gap(5).AlignItems(ui.Center).
						Justify(ui.Start).FocusRingOffset(-2).Disabled(disabled).AccessSelected(current)
					ink := t.TextMuted
					if current {
						row.Background(ui.Hex("#ffffff").Alpha(.035))
						ink = colors.accentStrong
					} else if row.Hovered() || row.Pressed() {
						row.Background(ui.Hex("#ffffff").Alpha(.035))
						ink = t.Text
					}
					if o.jumpedTab == tab && o.jumpedTo == key {
						row.Background(t.Accent.Alpha(.16).Over(t.Background))
					}
					if focus && (i == max(0, active) || collapsed && current) {
						row.Focus()
					}
					row.Children(func() {
						mark := "#"
						if tab.file.Path == "" {
							mark = level
						}
						ui.Text(c, mark).FontSize(10).TextColor(colors.faint).Width(28).Shrink(0).SingleLine().Role(ui.RoleNone)
						ui.Text(c, heading.Title).FontSize(12).TextColor(ink).MinWidth(0).Grow(1).
							SingleLine().Ellipsis("…").Role(ui.RoleNone)
						count := formatCount(heading.SectionCount)
						ui.Text(c, count).Label(count + "字").FontSize(10).TextColor(colors.faint).Shrink(0).SingleLine()
					}).OnClick(func() {
						if a.currentEditingTab() == tab && tab.editor.Text() == text {
							a.commitCorkboardEdit()
							a.home.canvas = false
							a.corkboard.open = false
							o.jumpedTab, o.jumpedTo = tab, key
							tab.editor.JumpToLine(heading.Line)
							if a.continuous.open && a.continuous.view != nil {
								a.continuous.view.RevealActive(false)
								a.continuous.view.Focus()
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
						}
						icon, label, arrow := "chevron-down", heading.Title+"を折りたたむ", ui.KeyLeft
						if collapsed {
							icon, label, arrow = "chevron-right", heading.Title+"を展開", ui.KeyRight
						}
						row.OnShortcut(0, arrow, toggle)
						disclosure := panelButton(rowContext.Key("disclosure"), label, 34, 25, disabled).
							Absolute().Left(indent - 30).Top(0).ZIndex(1).Radius(4).TabStop(false).Expanded(!collapsed)
						disclosureInk := colors.faint
						if current {
							disclosureInk = colors.accentStrong
						}
						if disclosure.Hovered() {
							disclosure.Background(colors.strong)
						}
						disclosure.Children(func() { panelIcon(c, icon, 14, disclosureInk) }).OnClick(toggle)
					}
				})
			}
		})
	})
}
