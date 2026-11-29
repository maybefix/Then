package main

import (
	"errors"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

func (a *application) writingEditor(c *ui.Context, tab *manuscriptTab) {
	index := a.links.index
	file, indexed := index.File(tab.file.Path)
	enabled := a.project != nil && tab.file.Path != "" && within(tab.file.Path, a.project.Path) && (index == nil || indexed)
	tab.editor.SetLinks(enabled, file.Note, index, func(link editor.BodyLink) {
		a.activateBodyLink(tab, link)
	})
	tab.editor.SetImages(tab.file.Path, a.editorImage)
	tab.editor.WritingView(c, a.busy)
}

func (a *application) activateBodyLink(tab *manuscriptTab, link editor.BodyLink) {
	if a.navigationDisabled() || a.modalOpen() {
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
			a.treeData = nil
			a.projectSearch.invalidateDisk()
			a.showToast(message)
		})
	}()
}
