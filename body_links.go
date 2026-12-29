package main

import (
	"errors"
	"math"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

func (a *application) syncEditorLinks() {
	index := a.links.index
	apply := func(tab *manuscriptTab, ed *editor.Editor) {
		if tab == nil || ed == nil {
			return
		}
		file, indexed := index.File(tab.file.Path)
		enabled := a.project != nil && tab.file.Path != "" && within(tab.file.Path, a.project.Path) && (index == nil || indexed)
		ed.SetLinks(enabled, file.Note, index, func(link editor.BodyLink) {
			a.activateBodyLink(tab, link)
		})
	}
	for _, tab := range a.allTrackedTabs() {
		apply(tab, tab.editor)
	}
	for _, r := range a.references {
		if r.view != nil {
			apply(r.tab, r.view)
		}
	}
	if a.sameFileSplit() && a.split != nil && a.split.mirror != nil {
		apply(a.active, a.split.mirror)
	}
}

func (a *application) writingEditor(tab *manuscriptTab) {
	a.writingEditorInstance(tab, tab.editor)
}

func (a *application) configureDocumentLinks(tab *manuscriptTab, ed *editor.Editor) {
	index := a.links.index
	file, indexed := index.File(tab.file.Path)
	enabled := a.project != nil && tab.file.Path != "" && within(tab.file.Path, a.project.Path) && (index == nil || indexed)
	ed.SetLinks(enabled, file.Note, index, func(link editor.BodyLink) {
		a.activateBodyLink(tab, link)
	})
	ed.SetImages(tab.file.Path, a.editorImage)
}

func (a *application) writingEditorInstance(tab *manuscriptTab, ed *editor.Editor) {
	a.configureDocumentLinks(tab, ed)
	ed.OnSidenoteSizeChange = func(horizontal bool, size float32) {
		z := a.uiScale()
		px := math.Round(float64(size) * z)
		if horizontal {
			a.settings.sidenoteWidth = max(float64(editor.MinSidenoteWidth), min(float64(editor.MaxSidenoteWidth), px))
		} else {
			a.settings.sidenoteHeight = max(float64(editor.MinSidenoteHeight), min(float64(editor.MaxSidenoteHeight), px))
		}
		a.applyAllEditorSettings()
		a.storeWritingSettings()
	}
	ed.SetExtraContextMenu(func(m *ui.Menu) {
		a.populateEditorTextTemplateMenu(m, ed)
	})
	if cmds := a.pluginSelectionCommands(); len(cmds) > 0 {
		items := make([]editor.PluginMenuItem, 0, len(cmds))
		for _, cmd := range cmds {
			c := cmd
			items = append(items, editor.PluginMenuItem{
				Label: c.Title,
				Run: func() {
					a.executePluginCommand(c.PluginID, c.ID)
				},
			})
		}
		ed.SetPluginSelectionMenu(items)
	} else {
		ed.SetPluginSelectionMenu(nil)
	}
	if !a.focusMode && a.palette.floatingCard && a.palette.def.radiusCard > 0 {
		ed.SetScrollbarInset(a.palette.def.radiusCard * .85)
	} else {
		ed.SetScrollbarInset(0)
	}
	drawEditor := func() {
		ui.Column().Key("editor surface").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Key("editor main").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ed.WritingViewBound(func() bool {
					_ = a.ui.app.Get()
					return a.busy
				})
				if a.corkboard.sectionEdit == nil || ed != a.corkboard.sectionEdit.editor {
					a.adjacentLinksOverlay(tab, ed)
				}
			})
			ui.Show(func() bool { _ = a.ui.app.Get(); return tab.settings.paged && tab.settings.paperMode }, func() { a.paperToolbar(ed) })
		})
	}
	if a.palette.backdrop {
		// The manuscript card (app.go) is the translucent layer over the
		// window's material; with no card, the editor fills its own area.
		ed.SetTransparentBackground(true)
		attrs := []s.Attr{s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill)}
		if a.focusMode || !a.palette.floatingCard {
			attrs = append(attrs, s.Background(a.palette.card))
		}
		ui.Column().Key(ed).Style(attrs...).Children(drawEditor)
		return
	}
	if a.palette.acrylicOn() {
		// Acrylic: the manuscript card is frosted glass (app.go); in focus
		// mode, with no card, the editor frosts its own area.
		ed.SetTransparentBackground(true)
		box := ui.Column().Key(ed).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill))
		if a.focusMode || !a.palette.floatingCard {
			box.Material(a.palette.cardMaterial())
		}
		box.Children(drawEditor)
		return
	}
	if a.palette.editorGrad != nil {
		// Gradient themes (Promise, Flat, Bronze, Moss, Violet, Rose) paint a
		// diagonal linear gradient + optional radial glow behind the manuscript.
		ed.SetTransparentBackground(true)
		container := ui.Box().Key(ed).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill), ui.GradientFill(*a.palette.editorGrad))
		container.Children(func() {
			if rg := a.palette.editorRadial; rg != nil {
				glow := s.Hex(rg.color).Alpha(rg.alpha)
				ui.Box().Key("editor radial").Style(s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0), s.ZIndex(0), ui.GradientFill(ui.RadialGradient{
					Center: ui.Point{X: rg.cx, Y: rg.cy},
					Stops: []ui.GradientStop{
						{Color: glow, At: 0},
						{Color: s.Transparent, At: rg.radiusFrac},
					},
				}))
			}
			// Keep the manuscript view above the absolute radial layer so clicks,
			// focus, keyboard navigation, and wheel scrolling always hit the editor.
			ui.Column().Key("editor foreground").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill), s.ZIndex(1)).Children(func() {
				if a.editorTheme != nil {
					ui.Themed(a.editorTheme).Key("editor theme").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent)).Children(drawEditor)
				} else {
					drawEditor()
				}
			})
		})
		return
	}
	ed.SetTransparentBackground(false)
	if a.editorTheme != nil {
		ui.Themed(a.editorTheme).Key(ed).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill), s.Background(a.editorTheme.Background)).Children(drawEditor)
		return
	}
	ui.Column().Key(ed).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Height(s.Fill)).Children(drawEditor)
}

func (a *application) activateBodyLink(tab *manuscriptTab, link editor.BodyLink) {
	if a.navigationDisabled() || a.modalOpen() || tab.editor.Composing() {
		return
	}
	files := a.links.index.Candidates(link.Link)
	a.chooseLinkDestination(link.Target, files, func(file document.LinkFile, name string) {
		a.repairBodyLink(tab, link, file, name)
	})
}

func (a *application) repairBodyLink(tab *manuscriptTab, link editor.BodyLink, file document.LinkFile, name string) {
	if !a.hasTab(tab) || tab.editor.Revision() != link.Revision || tab.editor.Composing() ||
		tab.editor.Text().Slice(link.From, link.To) != link.Target {
		a.showToast("リンクを書き換えませんでした（そのファイルが変わっています）")
		return
	}
	path := tab.file.Path
	match := document.Match{Start: link.From, End: link.To}
	body := tab.editor.Text().String()
	before := tab.file.PreserveBodyLineEndings(body).Contents(body)
	tab.editor.ReplaceSearchMatch(match, name)
	body = tab.editor.Text().String()
	after := tab.file.PreserveBodyLineEndings(body).Contents(body)
	match.End = match.Start + utf8.RuneCountInString(name)
	a.saveLinkEdit(tab, true, func() {
		a.busy = false
		if tab.save.conflict || tab.save.failed || tab.editor.Dirty() {
			a.showToast("リンクの修正を保存できませんでした")
			return
		}
		a.openLinkFile(file, func() {
			a.showToastAction("リンクを「"+name+"」に直しました", "元に戻す", func() {
				a.undoBodyLink(path, before, after, link.Target, match)
			})
		})
	})
}

func (a *application) undoBodyLink(path, before, after, target string, match document.Match) {
	if a.busy {
		return
	}
	for _, tab := range a.tabs {
		if !samePath(tab.file.Path, path) {
			continue
		}
		if tab.editor.Composing() || tab.save.conflict || tab.file.Contents(tab.editor.Text().String()) != after {
			a.showToast(linkUndoChanged)
			return
		}
		tab.editor.ReplaceSearchMatch(match, target)
		a.saveLinkEdit(tab, true, func() {
			a.busy = false
			if tab.save.conflict || tab.save.failed || tab.editor.Dirty() {
				a.showToast(linkUndoUnsaved)
				return
			}
			a.showToast("リンクを「" + target + "」に戻しました")
		})
		return
	}
	a.undoLinkOnDisk(path, before, after, target)
}

const (
	linkUndoChanged = "リンクを戻しませんでした（そのファイルが変わっています）"
	linkUndoUnsaved = "戻したリンクを保存できませんでした"
)

// undoLinkOnDisk restores a fixed link in a file no tab shows: only while the
// file still holds the fixed text, and written against the hash it was read
// with, as Tauri's undoFix does for a closed tab. A file changed meanwhile
// is left; a write that fails says so (Tauri reports it restored).
func (a *application) undoLinkOnDisk(path, before, after, target string) {
	a.busy = true
	go func() {
		current, file, err := document.ReadContents(path)
		message := linkUndoChanged
		if err == nil && current == after {
			switch err = file.SaveContents(before); {
			case err == nil:
				message = "リンクを「" + target + "」に戻しました"
			case !errors.Is(err, document.ErrFileChanged):
				message = linkUndoUnsaved
			}
		}
		a.postFileResult(func() {
			a.busy = false
			a.links.refresh = true
			a.updateLinkIndex()
			a.invalidateTreeData()
			a.projectSearch.invalidateDisk()
			a.showToast(message)
		})
	}()
}
