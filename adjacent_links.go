package main

import (
	"slices"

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

func (a *application) adjacentLinksOverlay(c *ui.Context, tab *manuscriptTab, ed *editor.Editor) {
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
		a.adjacentLinkPill(c, tab, prev, false, horizontal)
	}
	if showNext {
		a.adjacentLinkPill(c, tab, next, true, horizontal)
	}
}

func (a *application) adjacentLinkPill(c *ui.Context, tab *manuscriptTab, entry document.ProjectEntry, isNext, horizontal bool) {
	t := c.Theme()
	prefix, key, hint := "前の原稿", "adjacent prev", "Alt+PageUp"
	if isNext {
		prefix, key, hint = "次の原稿", "adjacent next", "Alt+PageDown"
	}
	label := prefix + "：" + entry.Name
	btn := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).
		Label(label).Tooltip(prefix+"を開く："+entry.Name+"（"+hint+"）").
		Absolute().ZIndex(3).Height(26).MaxWidth(260).Padding(0, 10).Gap(5).Radius(13).
		AlignItems(ui.Center).Border(1, t.Border.Alpha(.85)).
		FocusRingOffset(-2).Disabled(a.busy)
	if horizontal {
		btn.Right(18)
		if isNext {
			btn.Bottom(12)
		} else {
			btn.Top(10)
		}
	} else {
		btn.Bottom(18)
		if isNext {
			btn.Left(14)
		} else {
			btn.Right(14)
		}
	}
	ink := t.TextMuted
	if btn.Hovered() || btn.Pressed() {
		btn.Background(t.SurfaceHover).Border(1, t.Accent.Alpha(.55))
		ink = t.Text
	} else {
		btn.Background(t.Surface.Alpha(.88))
	}
	btn.Children(func() {
		// Vertical text flows right-to-left: previous is on the right (›), next on the left (‹).
		// Horizontal text flows top-to-bottom: previous leads with ‹, next ends with ›.
		leadingArrow := (!horizontal && isNext) || (horizontal && !isNext)
		if leadingArrow {
			ui.Text(c, "‹").FontSize(13).TextColor(ink).Shrink(0).Role(ui.RoleNone)
		}
		ui.Text(c, prefix).FontSize(10.5).TextColor(t.TextMuted).Shrink(0).Role(ui.RoleNone)
		ui.Text(c, entry.Name).FontSize(11.5).FontWeight(550).TextColor(ink).
			Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").Role(ui.RoleNone)
		if !leadingArrow {
			ui.Text(c, "›").FontSize(13).TextColor(ink).Shrink(0).Role(ui.RoleNone)
		}
	})
	if btn.Clicked() {
		a.openAdjacentManuscript(tab, entry.Path)
	}
}
