package main

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

// projectManuscriptFiles flattens the project's manuscript entries in binder
// order, excluding folders and material files.
func (a *application) projectManuscriptFiles() []document.ProjectEntry {
	if a.project == nil {
		return nil
	}
	var out []document.ProjectEntry
	var walk func([]document.ProjectEntry)
	walk = func(entries []document.ProjectEntry) {
		for _, entry := range entries {
			if entry.Folder {
				walk(entry.Children)
				continue
			}
			if a.project.FileRole(entry.Path) == "material" {
				continue
			}
			out = append(out, entry)
		}
	}
	walk(a.project.Entries)
	return out
}

// adjacentManuscripts returns the previous and next manuscript entries in
// binder order for path.
func (a *application) adjacentManuscripts(path string) (prev, next document.ProjectEntry, hasPrev, hasNext bool) {
	if a.project == nil || path == "" || a.project.FileRole(path) == "material" {
		return prev, next, false, false
	}
	files := a.projectManuscriptFiles()
	idx := slices.IndexFunc(files, func(entry document.ProjectEntry) bool {
		return samePath(entry.Path, path)
	})
	if idx < 0 {
		return prev, next, false, false
	}
	if idx > 0 {
		prev, hasPrev = files[idx-1], true
	}
	if idx+1 < len(files) {
		next, hasNext = files[idx+1], true
	}
	return prev, next, hasPrev, hasNext
}

func (a *application) openAdjacentManuscript(source *manuscriptTab, path string) {
	if a.busy || path == "" || a.activeComposing() {
		return
	}
	if source != nil && source == a.besideTab() {
		a.openFileBeside(path)
		return
	}
	a.openPath(path, nil)
}

func (a *application) openAdjacentManuscriptStep(delta int) {
	if !a.inWriteMode() || a.activeComposing() {
		return
	}
	if a.continuous.open && a.continuous.view != nil {
		idx := a.continuous.view.ActiveIndex() + delta
		if idx >= 0 && idx < len(a.continuous.sections) {
			a.continuous.view.JumpToSection(idx, false)
		}
		return
	}
	if a.active == nil {
		return
	}
	prev, next, hasPrev, hasNext := a.adjacentManuscripts(a.active.file.Path)
	if delta < 0 && hasPrev {
		a.openAdjacentManuscript(a.active, prev.Path)
	} else if delta > 0 && hasNext {
		a.openAdjacentManuscript(a.active, next.Path)
	}
}

func (a *application) adjacentLinksOverlay(tab *manuscriptTab, ed *editor.Editor) {
	ui.Dynamic(func() {
		_ = a.ui.adjLinks.Get()
		if !a.settings.adjacentLinks || tab == nil || ed == nil || a.isNoteTab(tab) {
			return
		}
		prev, next, hasPrev, hasNext := a.adjacentManuscripts(tab.file.Path)
		if !hasPrev && !hasNext {
			return
		}
		atStart, atEnd := ed.EdgeVisibility()
		showPrev := hasPrev && atStart
		showNext := hasNext && atEnd
		if !showPrev && !showNext {
			return
		}
		horizontal := tab.settings.horizontal
		if showPrev {
			a.adjacentLinkPill(tab, prev, false, horizontal)
		}
		if showNext {
			a.adjacentLinkPill(tab, next, true, horizontal)
		}
	})
}

func (a *application) adjacentLinkPill(tab *manuscriptTab, entry document.ProjectEntry, isNext, horizontal bool) {
	prefix, key, hint := "前の原稿", "adjacent prev", "Alt+PageUp"
	if isNext {
		prefix, key, hint = "次の原稿", "adjacent next", "Alt+PageDown"
	}
	label := prefix + "：" + entry.Name
	attrs := []s.Attr{
		s.Position(s.Absolute), s.ZIndex(3), s.Height(26), s.MaxWidth(260),
		s.Padding(0, 10), s.Gap(5), buttonRadius(13), s.Align(s.Center),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.85)),
		s.Background(s.Palette.Surface.Alpha(.88)),
		s.TextColor(s.Palette.TextMuted),
		styleHoverPressed(
			s.Background(s.Palette.SurfaceHover),
			s.BorderColor(s.Palette.Accent.Alpha(.55)),
			s.TextColor(s.Palette.Text),
		),
	}
	if horizontal {
		attrs = append(attrs, s.Right(18))
		if isNext {
			attrs = append(attrs, s.Bottom(12))
		} else {
			attrs = append(attrs, s.Top(10))
		}
	} else {
		attrs = append(attrs, s.Bottom(18))
		if isNext {
			attrs = append(attrs, s.Left(14))
		} else {
			attrs = append(attrs, s.Right(14))
		}
	}
	ui.ButtonBase().Key(key).Role(ui.RoleButton).
		Label(label).Tooltip(prefix + "を開く：" + entry.Name + "（" + hint + "）").
		FocusRingOffset(-2).Disabled(a.busy).
		Style(attrs...).
		Children(func() {
			// Vertical text flows right-to-left: previous is on the right (›), next on the left (‹).
			// Horizontal text flows top-to-bottom: previous leads with ‹, next ends with ›.
			leadingArrow := (!horizontal && isNext) || (horizontal && !isNext)
			if leadingArrow {
				ui.Text("‹").Style(s.FontSize(13), s.NoShrink(true)).Role(ui.RoleNone)
			}
			ui.Text(prefix).Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)).Role(ui.RoleNone)
			ui.Text(entry.Name).Style(s.FontSize(11.5), s.FontWeight(550), s.Shrink(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
			if !leadingArrow {
				ui.Text("›").Style(s.FontSize(13), s.NoShrink(true)).Role(ui.RoleNone)
			}
		}).
		OnClick(func() {
			a.openAdjacentManuscript(tab, entry.Path)
			a.bumpApp()
		})
}
