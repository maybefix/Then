package main

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/notation"
)

func (a *application) animateTitleRow(row ui.Element) {
	if v := a.titleMotion.progress(140); v != nil {
		offset := float32(-5)
		if !a.showTitleTabs {
			offset = 5
		}
		row.Style(ui.LiveOpacity(v), s.Margin(func() s.Edges {
			y := offset * (1 - v.Get())
			return s.Edges{Top: y, Bottom: -y}
		}))
	}
}

// Only the visual strip retains a closing label. The document, selection,
// keyboard shortcuts and session all see the new tab list immediately.
type tabMotion struct {
	start        motionTime
	opening      *manuscriptTab
	label        string
	index, count int
}
type stripItem struct {
	tab     *manuscriptTab
	closing *tabMotion
}

func (a *application) startTabMotion(m tabMotion) {
	a.tabMotion = nil
	m.start = a.motionStart()
	if time.Time(m.start).IsZero() || !a.showDocumentTabs() {
		return
	}
	a.tabMotion = &m
	a.ui.ctx.After(150*time.Millisecond, func() {
		if a.tabMotion == &m {
			a.tabMotion = nil
			a.revealTab = a.active
			a.bumpTabs()
		}
	})
}
func (a *application) stripItems(tabs []*manuscriptTab) []stripItem {
	out := make([]stripItem, 0, len(tabs)+1)
	for _, tab := range tabs {
		out = append(out, stripItem{tab: tab})
	}
	if m := a.tabMotion; m != nil && m.opening == nil && len(tabs) == m.count-1 {
		out = slices.Insert(out, m.index, stripItem{closing: m})
	}
	return out
}
func (m *tabMotion) drawClosingTab(h float32, width func() float32, rounded bool) {
	v := m.start.progress(150)
	if v == nil {
		return
	}
	ui.Row().PassThrough(true).Role(ui.RoleNone).Style(s.Height(h), s.NoShrink(true), s.Overflow(s.Clip), s.Align(s.Center), s.Background(s.Palette.Surface), s.Width(func() float32 { return tabStripItemWidth(width(), m.count, rounded) * (1 - v.Get()) }), s.Opacity(func() float32 { return 1 - v.Get() })).Children(func() {
		ui.Text(m.label).Role(ui.RoleNone).Style(s.FontSize(12), s.Margin(0, 10), s.SingleLine(true), s.NoShrink(true))
	})
}

type toastMotion struct {
	start   motionTime
	leaving bool
}

func (a *application) animateToast(row ui.Element) {
	m := a.toastMotion
	v := m.start.progress(180)
	if v == nil {
		row.Style(s.Bottom(42))
		return
	}
	opacity := func() float32 {
		if m.leaving {
			return 1 - v.Get()
		}
		return v.Get()
	}
	row.Style(s.Opacity(opacity), s.Bottom(func() float32 { return 34 + 8*opacity() }))
}
func (a *application) dismissToast() {
	if a.toastMotion.leaving {
		return
	}
	m := toastMotion{start: a.motionStart(), leaving: true}
	a.toastMotion = m
	clear := func() {
		if a.toastMotion == m {
			a.toastMotion = toastMotion{}
			a.toast, a.toastAction = "", nil
			a.bumpModals()
			a.bumpStatus()
		}
	}
	if time.Time(m.start).IsZero() {
		clear()
		return
	}
	a.bumpModals()
	a.ui.ctx.After(180*time.Millisecond, clear)
}

type headingGroup struct {
	path string
	tab  *manuscriptTab
	key  outlineHeadingKey
}
type headingMotion struct {
	group headingGroup
	start motionTime
}

func (a *application) animateHeadings(group headingGroup) {
	m := &headingMotion{group, a.motionStart()}
	a.headingMotion = nil
	if time.Time(m.start).IsZero() {
		return
	}
	a.headingMotion = m
	a.ui.ctx.After(140*time.Millisecond, func() {
		if a.headingMotion == m {
			a.headingMotion = nil
			a.bumpPanels()
		}
	})
}
func visibleHeadingHeight(headings []notation.Heading, states map[outlineHeadingKey]bool) float32 {
	var height float32
	for i := 0; i < len(headings); {
		h := headings[i]
		height += 25
		i++
		if states[outlineHeadingKey{h.Line, h.Level, h.Title}] {
			for i < len(headings) && headings[i].Depth > h.Depth {
				i++
			}
		}
	}
	return height
}
func (a *application) headingContents(group headingGroup, closed bool, headings []notation.Heading, states map[outlineHeadingKey]bool, body func()) {
	if m := a.headingMotion; m != nil && m.group == group {
		if v := m.start.progress(140); v != nil {
			h := visibleHeadingHeight(headings, states)
			if group.key.level == 0 {
				h += 5
			}
			ui.Column().Key(group).PassThrough(closed).Style(s.Width(s.Fill), s.NoShrink(true), s.Overflow(s.Clip), s.Height(func() float32 {
				if closed {
					return h * (1 - v.Get())
				}
				return h * v.Get()
			})).Children(body)
			return
		}
	}
	if !closed {
		body()
	}
}
