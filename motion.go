package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

type motionTime time.Time

func (a *application) motionStart() motionTime {
	if a.ui.ctx == nil || a.ui.ctx.Preferences().ReduceMotion {
		return motionTime{}
	}
	return motionTime(a.ui.ctx.Now())
}

// A rebuilt view resumes the original timeline instead of replaying it.
func (start motionTime) progress(ms int) *ui.Animated {
	if time.Time(start).IsZero() {
		return nil
	}
	d := time.Duration(ms) * time.Millisecond
	left := d - ui.Current().Now().Sub(time.Time(start))
	if left <= 0 || ui.Current().Preferences().ReduceMotion {
		return nil
	}
	f := min(1, float32(left)/float32(d))
	v := ui.NewAnimated(1-f*f*f, ui.Animation{Duration: left, Ease: ui.EaseOut})
	v.Set(1)
	return v
}

type panelMotion struct {
	start   motionTime
	from    ui.Rect
	taskbar bool
}

func (a *application) panelEntrance(p *panelWindow) {
	if p.status != panelOpen {
		p.motion = panelMotion{start: a.motionStart(), taskbar: p.status == panelMinimized}
	}
}
func (m panelMotion) duration() int {
	if m.taskbar {
		return 180
	}
	if m.from.W > 0 {
		return 160
	}
	return 140
}
func (m panelMotion) enter(box ui.Element) {
	if v := m.start.progress(m.duration()); v != nil {
		box.Style(ui.LiveOpacity(v))
		if !m.taskbar && m.from.W == 0 {
			box.Style(s.Scale(func() float32 { return .98 + .02*v.Get() }))
		}
	}
}

// Move a lightweight silhouette. The editor keeps its final layout and IME
// target throughout the transition, even when the dock changes its width.
func (a *application) panelFlights(w, h float32) {
	for _, p := range a.allPanelWindows() {
		m := p.motion
		if !m.taskbar && m.from.W == 0 || p.status == panelClosed {
			continue
		}
		v := m.start.progress(m.duration())
		if v == nil {
			continue
		}
		minimizing := p.status == panelMinimized
		frame := func() ui.Rect {
			from, to := m.from, p.shown
			if m.taskbar {
				chip := p.task.Bounds()
				if chip.W <= 0 {
					chip.X, chip.W = w/2-18, 36
				}
				chip.X = max(0, min(w-chip.W, chip.X))
				chip.H = 18
				chip.Y = h - chip.H
				if minimizing {
					to = chip
				} else {
					from = chip
				}
			}
			f := v.Get()
			return ui.Rect{X: from.X + (to.X-from.X)*f, Y: from.Y + (to.Y-from.Y)*f, W: from.W + (to.W-from.W)*f, H: from.H + (to.H-from.H)*f}
		}
		ui.Box().PassThrough(true).Key(struct{ flight *panelWindow }{p}).Style(s.Position(s.Absolute), s.ZIndex(100),
			s.Left(func() float32 { return frame().X }), s.Top(func() float32 { return frame().Y }),
			s.Width(func() float32 { return frame().W }), s.Height(func() float32 { return frame().H }),
			s.BorderWidth(2), s.BorderColor(s.Palette.Accent.Alpha(.65)), s.Background(s.Palette.Accent.Alpha(.16)), s.Radius(8),
			s.Opacity(func() float32 { return min(1, (1-v.Get())*4) }))
	}
}

type folderMotion struct {
	path  string
	start motionTime
}

func (a *application) animateFolder(path string) {
	m := &folderMotion{path, a.motionStart()}
	a.folderMotion = nil
	if time.Time(m.start).IsZero() {
		return
	}
	a.folderMotion = m
	a.ui.ctx.After(140*time.Millisecond, func() {
		if a.folderMotion == m {
			a.folderMotion = nil
			a.bumpPanels()
		}
	})
}
func (a *application) folderHeight(rows []treeRow) float32 {
	var h float32
	for _, r := range rows {
		h += 28
		if r.Folder {
			h += 4
			if !a.collapsedFolders[r.Path] {
				h += a.folderHeight(r.children)
			}
		} else if !a.collapsedFileOutlines[projectSearchPath(r.Path)] {
			if len(r.file.headings) > 0 {
				h += 5 + visibleHeadingHeight(r.file.headings, a.treeHeadingCollapsed[projectSearchPath(r.Path)])
			}
		}
	}
	return h
}
func (a *application) folderContents(path string, rows []treeRow, body func()) {
	closed := a.collapsedFolders[path]
	if m := a.folderMotion; m != nil && m.path == path && len(rows) > 0 {
		if v := m.start.progress(140); v != nil {
			h := a.folderHeight(rows)
			ui.Column().PassThrough(closed).Key("fold:"+path).Style(s.Width(s.Fill), s.NoShrink(true), s.Overflow(s.Clip),
				s.Height(func() float32 {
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
