package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/notation"
)

type treeProgress uint8

// The order of the regular statuses is also the priority of the folder dot.
const (
	treeAll treeProgress = iota
	treeArchived
	treeDone
	treeTodo
	treeRevising
	treeWriting
)

var treeProgressLabels = [...]string{"すべての進捗", "アーカイブ", "完了", "未着手", "推敲中", "執筆中"}
var treeProgressMarkers = [...]string{"", "ア", "完", "未", "推", "執"}

func treeStatus(status string) treeProgress {
	switch status {
	case "archived":
		return treeArchived
	case "done":
		return treeDone
	case "revising":
		return treeRevising
	case "writing":
		return treeWriting
	default:
		return treeTodo
	}
}

type treeFileInfo struct {
	count    int
	visible  int // VisibleTextLength, for the checkpoint status
	headings []notation.Heading
	readable bool
}

func measureTreeFile(body string) treeFileInfo {
	return treeFileInfo{count: homeCharacterCount(body), visible: notation.VisibleTextLength(body), headings: notation.Headings(body), readable: true}
}

type treeTabInfo struct {
	snapshot ui.TextSnapshot
	info     treeFileInfo
}

type projectTreeData struct {
	project *document.Project
	indexed bool
	stale   bool
	gen     uint64
	files   map[string]treeFileInfo
	status  map[string]string
}

func (a *application) invalidateTreeData() {
	if a.treeData != nil {
		a.treeData.stale = true
		a.bumpPanels()
	}
}

func (a *application) updateTreeTab(tab *manuscriptTab) {
	if a.treeData == nil || a.project == nil || tab == nil || tab.file.Path == "" || !within(tab.file.Path, a.project.Path) {
		return
	}
	snapshot := tab.editor.CommittedText()
	if !tab.tree.info.readable || tab.tree.snapshot != snapshot {
		tab.tree = treeTabInfo{snapshot, measureTreeFile(snapshot.String())}
	}
	if a.treeData.files == nil {
		a.treeData.files = make(map[string]treeFileInfo)
	}
	a.treeData.files[projectSearchPath(tab.file.Path)] = tab.tree.info
}

func (a *application) loadTreeData() {
	project := a.project
	if a.treeData != nil && a.treeData.project == project && !a.treeData.stale {
		return
	}
	_, status, _ := document.ReadWork(project.Path)
	var index *projectTreeData
	if a.treeData != nil && samePath(a.treeData.project.Path, project.Path) {
		// Stale-while-revalidate: keep previously indexed files and headings
		// visible while the refreshed project data loads in the background.
		index = a.treeData
		index.project = project
		index.status = status
		index.stale = false
		index.gen++
	} else {
		index = &projectTreeData{project: project, status: status, gen: 1}
		a.treeData = index
	}
	gen := index.gen
	load := func() {
		files := make(map[string]treeFileInfo)
		for _, entry := range project.TextFiles() {
			body, _, err := document.Read(entry.Path)
			if err == nil {
				files[projectSearchPath(entry.Path)] = measureTreeFile(body)
			}
		}
		apply := func() {
			if a.project == project && a.treeData == index && index.gen == gen {
				index.indexed, index.files = true, files
			}
		}
		if a.window == nil {
			apply()
		} else {
			a.postFileResult(apply)
		}
	}
	if a.window == nil {
		load()
	} else {
		go load()
	}
}

func (a *application) treeFileInfo() map[string]treeFileInfo {
	files := make(map[string]treeFileInfo, len(a.tabs))
	for _, tab := range a.tabs {
		if tab.file.Path == "" || !within(tab.file.Path, a.project.Path) {
			continue
		}
		snapshot := tab.editor.CommittedText()
		if !tab.tree.info.readable || tab.tree.snapshot != snapshot {
			tab.tree = treeTabInfo{snapshot, measureTreeFile(snapshot.String())}
		}
		files[projectSearchPath(tab.file.Path)] = tab.tree.info
	}
	return files
}

type treeRow struct {
	document.ProjectEntry
	children  []treeRow
	file      treeFileInfo
	status    treeProgress
	count     int
	reference bool
}

func (a *application) treeRows(entries []document.ProjectEntry, parent string, material bool, live map[string]treeFileInfo) ([]treeRow, int, treeProgress) {
	rows := make([]treeRow, 0, len(entries)+len(a.project.References[parent]))
	count, priority := 0, treeAll
	for _, entry := range entries {
		row := treeRow{ProjectEntry: entry}
		if entry.Folder {
			row.children, row.count, row.status = a.treeRows(entry.Children, entry.Path, material, live)
		} else {
			key := projectSearchPath(entry.Path)
			row.file = live[key]
			if !row.file.readable {
				row.file = a.treeData.files[key]
			}
			row.count = row.file.count
			if !material {
				relative, _ := filepath.Rel(a.project.Path, entry.Path)
				row.status = treeStatus(a.treeData.status[strings.ToLower(filepath.ToSlash(relative))])
			}
		}
		count += row.count
		if row.status != treeArchived {
			priority = max(priority, row.status)
		}
		if entry.Folder {
			if a.treeFilter != treeAll && len(row.children) == 0 {
				continue
			}
		} else if !material && (a.treeFilter == treeAll && row.status == treeArchived || a.treeFilter != treeAll && row.status != a.treeFilter) {
			continue
		}
		rows = append(rows, row)
	}
	if a.treeFilter == treeAll {
		for _, ref := range a.project.References[parent] {
			rows = append(rows, treeRow{ProjectEntry: ref, reference: true})
		}
	}
	return rows, count, priority
}

func (a *application) retargetTreePaths(from, to string) {
	a.collapsedFolders = retargetTreeMap(a.collapsedFolders, from, to)
	a.collapsedFileOutlines = retargetTreeMap(a.collapsedFileOutlines, projectSearchPath(from), treePathKey(to))
	a.treeHeadingCollapsed = retargetTreeMap(a.treeHeadingCollapsed, projectSearchPath(from), treePathKey(to))
	for i := len(a.references) - 1; i >= 0; i-- {
		r := a.references[i]
		if !sameOrInside(r.path, from) {
			continue
		}
		if to == "" {
			a.hidePanel(&r.panel, panelClosed)
		} else if next, ok := retargetPath(r.path, from, to); ok {
			r.path = next
			if r.job != nil {
				a.loadTreeReference(r, r.page)
			}
			a.bumpTaskbar()
			a.bumpPanels()
		}
	}
	if len(a.state.ReferencePanels) > 0 {
		changed := false
		for key, refs := range a.state.ReferencePanels {
			var nextRefs []persistedReferencePanel
			updated := false
			for _, ref := range refs {
				if !sameOrInside(ref.Path, from) {
					nextRefs = append(nextRefs, ref)
					continue
				}
				updated = true
				if to != "" {
					if next, ok := retargetPath(ref.Path, from, to); ok {
						ref.Path = next
						nextRefs = append(nextRefs, ref)
					}
				}
			}
			if !updated {
				continue
			}
			changed = true
			if len(nextRefs) == 0 {
				delete(a.state.ReferencePanels, key)
			} else {
				a.state.ReferencePanels[key] = nextRefs
			}
		}
		if changed {
			a.session.signature = ""
		}
	}
}

func treePathKey(path string) string {
	if path == "" {
		return ""
	}
	return projectSearchPath(path)
}

func retargetTreeMap[V any](old map[string]V, from, to string) map[string]V {
	if len(old) == 0 {
		return old
	}
	updated := make(map[string]V, len(old))
	for path, value := range old {
		if next, ok := retargetPath(path, from, to); !ok {
			updated[path] = value
		} else if to != "" {
			updated[next] = value
		}
	}
	return updated
}

func treeHeadingLine(body string, heading notation.Heading) (int, bool) {
	var nearest notation.Heading
	distance := -1
	for _, candidate := range notation.Headings(body) {
		if candidate.Title != heading.Title || candidate.Level != heading.Level {
			continue
		}
		delta := max(candidate.Line-heading.Line, heading.Line-candidate.Line)
		if distance < 0 || delta < distance {
			nearest, distance = candidate, delta
		}
	}
	return nearest.Line, distance >= 0
}
