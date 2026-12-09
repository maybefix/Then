package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"thennative/internal/document"
)

// Let in-flight saves finish before taking the snapshot or moving a path.
// Busy also keeps another save from starting while the operation waits.
func (a *application) afterProjectAutosaves(resume func()) bool {
	for _, tab := range a.tabs {
		if !tab.save.autosaving || !sameOrInside(tab.file.Path, a.project.Path) {
			continue
		}
		a.busy = true
		tab.save.afterAutosave = func() {
			a.busy = false
			resume()
		}
		return true
	}
	return false
}

func (a *application) linkIndexBeforeMove() (*document.LinkIndex, error) {
	open := make(map[string]string)
	for _, tab := range a.tabs {
		if sameOrInside(tab.file.Path, a.project.Path) && tab.editor.Dirty() {
			tab.editor.UnmarkText()
			body := tab.editor.Text().String()
			open[tab.file.Path] = tab.file.PreserveBodyLineEndings(body).Contents(body)
		}
	}
	return document.ReadLinkIndex(a.project.Path, a.links.index, open)
}

type linkMoveResult struct {
	updated, conflicts, unresolved, pending int
	failures                                []string
}

func (a *application) followMovedLinks(before *document.LinkIndex, err error, from, to, message string) {
	a.status = ""
	after, afterErr := document.ReadLinkIndex(a.project.Path, before, nil)
	if err = errors.Join(err, afterErr); err != nil {
		a.status = err.Error()
		a.showToast(message + "（リンク索引を確認できませんでした）")
		return
	}
	plan := document.NewLinkRewrite(before, after, func(source string) (string, bool) {
		return retargetPath(source, from, to)
	})
	result := &linkMoveResult{pending: 1}
	finish := func() {
		a.busy = false
		a.links.refresh = true
		a.updateLinkIndex()
		a.projectSearch.invalidateDisk()
		if result.updated > 0 {
			message = strings.TrimSuffix(message, "しました") + fmt.Sprintf("し、%dファイルのリンクを書き換えました", result.updated)
		}
		if result.conflicts > 0 {
			message += fmt.Sprintf("（外部変更・削除で%dファイルをスキップ）", result.conflicts)
		}
		if result.unresolved > 0 {
			message += fmt.Sprintf("（新しい行き先を一意に書けないリンクが%d件あります）", result.unresolved)
		}
		if len(result.failures) > 0 {
			message += fmt.Sprintf("（リンクを保存できなかったファイルが%d件あります）", len(result.failures))
			a.status = strings.Join(result.failures, "\n")
		}
		a.showToast(message)
	}
	for _, source := range plan.Sources() {
		path := source
		if moved, ok := retargetPath(source, from, to); ok {
			path = moved
		}
		var open *manuscriptTab
		for _, tab := range a.tabs {
			if samePath(tab.file.Path, path) {
				open = tab
				break
			}
		}
		if open != nil {
			a.rewriteOpenLinks(plan, source, open, result, finish)
			continue
		}
		raw, file, err := document.ReadContents(path)
		if errors.Is(err, os.ErrNotExist) {
			err = document.ErrFileMissing
		}
		if err == nil {
			next, changed, unresolved := plan.Rewrite(source, raw)
			result.unresolved += unresolved
			if !changed {
				continue
			}
			err = file.SaveContents(next)
		}
		result.record(path, err)
	}
	result.pending--
	if result.pending == 0 {
		finish()
	}
}

func (r *linkMoveResult) record(path string, err error) {
	switch {
	case err == nil:
		r.updated++
	case errors.Is(err, document.ErrFileChanged):
		r.conflicts++
	default:
		r.failures = append(r.failures, path+" • "+err.Error())
	}
}

func (a *application) rewriteOpenLinks(plan document.LinkRewrite, source string, tab *manuscriptTab, result *linkMoveResult, finish func()) {
	body := tab.editor.Text().String()
	next, changed, unresolved := plan.Rewrite(source, tab.file.PreserveBodyLineEndings(body).Contents(body))
	result.unresolved += unresolved
	if !changed {
		return
	}
	if tab.save.conflict {
		result.conflicts++
		return
	}
	_, disk, err := document.ReadContents(tab.file.Path)
	if errors.Is(err, os.ErrNotExist) || err == nil && disk.Hash() != tab.file.Hash() {
		result.conflicts++
		return
	}
	if err != nil {
		result.record(tab.file.Path, err)
		return
	}
	if file := tab.file.WithHeaderOfText(next); !file.SameHeader(tab.file) {
		tab.file = file
		tab.editor.Rename()
	}
	tab.editor.ReplaceSearchBody(document.SplitContents(next))
	// Starting the normal autosave here includes both the pre-existing
	// draft and the link edit in the recovery record and the guarded write.
	result.pending++
	a.saveLinkEdit(tab, true, func() {
		var err error
		switch {
		case tab.save.conflict:
			err = document.ErrFileChanged
		case tab.save.failed || tab.editor.Dirty():
			err = errors.New(tab.saveError)
		}
		result.record(tab.file.Path, err)
		result.pending--
		if result.pending == 0 {
			finish()
		}
	})
}
