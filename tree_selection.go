package main

import "github.com/egoist/mygo/ui"

// treeSelection is the file tree's set of chosen files, Then 6b8766b's
// selectedFilePaths (WorkspaceSidebar). It starts as the shown file, Ctrl/⌘
// with a click adds or takes away a file without opening it, a plain click
// chooses that file alone, and a folder click empties it. A drag from a
// chosen row carries every chosen file, in the order the tree shows them
// (BINDER 3-3's drop of several notes on 「素材」).
type treeSelection struct {
	project, current string
	paths            map[string]string // projectSearchPath → path
	order            []string          // every file row, files before references
}

func (s *treeSelection) replace(paths ...string) {
	s.paths = make(map[string]string, len(paths))
	for _, path := range paths {
		if path != "" {
			s.paths[projectSearchPath(path)] = path
		}
	}
}

func (s *treeSelection) has(path string) bool {
	_, ok := s.paths[projectSearchPath(path)]
	return ok
}

func (s *treeSelection) toggle(path string) {
	key := projectSearchPath(path)
	if _, ok := s.paths[key]; ok {
		delete(s.paths, key)
		return
	}
	if s.paths == nil {
		s.paths = make(map[string]string)
	}
	s.paths[key] = path
}

// sync follows the work and the shown file: another work starts again from
// the shown file, as does a shown file that is not chosen.
func (s *treeSelection) sync(project, current string, order []string) {
	s.order = order
	if !samePath(s.project, project) {
		s.project, s.current = project, current
		s.replace(current)
		return
	}
	if samePath(s.current, current) {
		return
	}
	s.current = current
	if current == "" || !s.has(current) {
		s.replace(current)
	}
}

// inOrder is the chosen files plus extra, in the tree's order.
func (s *treeSelection) inOrder(extra string) []string {
	var paths []string
	for _, path := range s.order {
		if s.has(path) || samePath(path, extra) {
			paths = append(paths, path)
		}
	}
	return paths
}

// dragPaths is what a drag pressed on path carries: the chosen files when it
// is one of them or Ctrl/⌘ is held (which adds it), else path alone.
func (s *treeSelection) dragPaths(path string, folder bool, mods ui.Modifiers) []string {
	if folder || !s.has(path) && mods&(ui.Ctrl|ui.Super) == 0 {
		return []string{path}
	}
	if paths := s.inOrder(path); len(paths) > 0 {
		return paths
	}
	return []string{path}
}

// treeOrder lists the file rows of rows (and their folders), files first and
// then references, as Tauri's collectFilePathsInDisplayOrder and
// materialReferences.
func treeOrder(sections ...[]treeRow) []string {
	var files, references []string
	var walk func([]treeRow)
	walk = func(rows []treeRow) {
		for _, row := range rows {
			switch {
			case row.Folder:
				walk(row.children)
			case row.reference:
				references = append(references, row.Path)
			default:
				files = append(files, row.Path)
			}
		}
	}
	for _, rows := range sections {
		walk(rows)
	}
	return append(files, references...)
}
