package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/notation"
)

type headingLocation struct {
	path string
	key  outlineHeadingKey
}

type headingDrag []headingLocation

type headingMoveFile struct {
	file      document.File
	raw, body string
	tab       *manuscriptTab
}

type headingSection struct {
	file       *headingMoveFile
	start, end int
	lines      []string
	trailing   bool
}

func headingLines(body string) ([]string, bool) {
	content, trailing := strings.CutSuffix(body, "\n")
	if content == "" && !trailing {
		return nil, false
	}
	return strings.Split(content, "\n"), trailing
}

func sectionAt(file *headingMoveFile, key outlineHeadingKey) (headingSection, error) {
	lines, trailing := headingLines(file.body)
	headings := notation.Headings(file.body)
	at := slices.IndexFunc(headings, func(h notation.Heading) bool {
		return key == (outlineHeadingKey{h.Line, h.Level, h.Title})
	})
	if at < 0 {
		return headingSection{}, errors.New("見出し位置が更新されています。ファイルツリーを確認して再操作してください")
	}
	end := len(lines)
	for _, heading := range headings[at+1:] {
		if heading.Level <= key.level {
			end = heading.Line
			break
		}
	}
	return headingSection{file, key.line, end, lines[key.line:end], trailing && end == len(lines)}, nil
}

func planHeadingMove(files map[string]*headingMoveFile, drag headingDrag, target headingLocation, after bool) (map[*headingMoveFile]string, error) {
	destination := files[projectSearchPath(target.path)]
	lines, trailing := headingLines(destination.body)
	insert := len(lines)
	targetLine := -1
	if target.key.level != 0 {
		section, err := sectionAt(destination, target.key)
		if err != nil {
			return nil, err
		}
		insert, targetLine = section.start, section.start
		if after {
			insert = section.end
		}
	}
	var picked []headingSection
	byFile := map[*headingMoveFile][]headingSection{}
	for _, source := range drag {
		section, err := sectionAt(files[projectSearchPath(source.path)], source.key)
		if err != nil {
			return nil, err
		}
		previous := byFile[section.file]
		if len(previous) != 0 && section.start < previous[len(previous)-1].end {
			continue
		}
		if section.file == destination && targetLine >= section.start && targetLine < section.end {
			return nil, nil
		}
		picked = append(picked, section)
		byFile[section.file] = append(previous, section)
	}
	if len(picked) == 0 {
		return nil, nil
	}
	if insert == len(lines) && picked[len(picked)-1].trailing {
		trailing = true
	}
	originalInsert := insert
	join := func(lines []string, trailing bool) string {
		if trailing && len(lines) != 0 {
			return strings.Join(lines, "\n") + "\n"
		}
		return strings.Join(lines, "\n")
	}
	changes := map[*headingMoveFile]string{}
	for file, sections := range byFile {
		bodyLines, hadTrailing := headingLines(file.body)
		for i := len(sections) - 1; i >= 0; i-- {
			part := sections[i]
			bodyLines = slices.Delete(bodyLines, part.start, part.end)
			if file == destination && part.end <= originalInsert {
				insert -= part.end - part.start
			}
		}
		if file == destination {
			lines = bodyLines
		} else {
			changes[file] = join(bodyLines, hadTrailing)
		}
	}
	var moved []string
	for _, part := range picked {
		moved = append(moved, part.lines...)
	}
	changes[destination] = join(slices.Insert(lines, insert, moved...), trailing)
	for file, body := range changes {
		if body == file.body {
			delete(changes, file)
		}
	}
	return changes, nil
}

func (a *application) headingDragFor(source headingLocation) headingDrag {
	if !slices.Contains(a.selectedTreeHeadings, source) {
		return headingDrag{source}
	}
	order := map[string]int{}
	for i, path := range a.treeSelect.order {
		order[path] = i
	}
	drag := slices.Clone(a.selectedTreeHeadings)
	slices.SortFunc(drag, func(left, right headingLocation) int {
		return cmp.Or(cmp.Compare(order[left.path], order[right.path]), cmp.Compare(left.path, right.path), cmp.Compare(left.key.line, right.key.line))
	})
	return drag
}

func (a *application) headingDropZone(row ui.Element, target headingLocation) {
	isAfter := func(at ui.Point) bool {
		_, y, ok := row.WindowToLocal(at.X, at.Y)
		if !ok {
			return false
		}
		return y >= row.LayoutBounds().H/2
	}
	var over, after bool
	row.OnDragOver(func(_ headingDrag, in bool) {
		over = in
		row.Repaint()
	}).OnDragMove(func(_ headingDrag, at ui.Point) {
		next := isAfter(at)
		if !over || next != after {
			over, after = true, next
			row.Repaint()
		}
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !over {
			return
		}
		accent := s.Hex("#2f6feb")
		if target.key.level == 0 {
			p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, accent, 1.5, 4)
			return
		}
		if after {
			r.Y += r.H - 2
		}
		p.Fill(ui.Rect{X: r.X + 8, Y: r.Y, W: r.W - 16, H: 2}, accent, 1)
	}).OnDrop(func(drag headingDrag, at ui.Point) {
		over = false
		row.Repaint()
		a.selectedTreeHeadings = nil
		a.moveTreeHeadings(drag, target, isAfter(at))
	})
}

func (a *application) moveTreeHeadings(drag headingDrag, target headingLocation, after bool) {
	a.writeTreeHeadings(drag, target, after, "", false)
}

func (a *application) headingExtractMenu(row ui.Element, h headingLocation, multiple bool) {
	row.ContextMenu(func(m *ui.Menu) {
		m.Item("別ファイルへ切り出す…").Disabled(multiple).OnClick(func() {
			a.askExtractHeading(h)
		})
	})
}

func (a *application) askExtractHeading(h headingLocation) {
	title := strings.Map(func(r rune) rune {
		if strings.ContainsRune("\\/:*?\"<>|", r) {
			return ' '
		}
		return r
	}, h.key.title)
	title = strings.TrimRight(strings.Join(strings.Fields(title), " "), ". ")
	if title == "" {
		title = "切り出した見出し"
	}
	a.fileDialog = fileDialog{open: true, kind: "extract", heading: h, includeChildren: true, value: title + filepath.Ext(h.path), focus: true}
	a.bumpModals()
}

func extractSection(src *headingMoveFile, key outlineHeadingKey, path string, children bool) (string, error) {
	part, err := sectionAt(src, key)
	if err != nil {
		return "", err
	}
	lines, trailing := headingLines(src.body)
	if !children {
		for _, h := range notation.Headings(src.body) {
			if h.Line > part.start && h.Line < part.end {
				part.end = h.Line
				break
			}
		}
	}
	out := strings.Join(lines[part.start:part.end], "\n")
	if trailing || part.end < len(lines) {
		out += "\n"
	}
	lines = slices.Delete(lines, part.start, part.end)
	body := strings.Join(lines, "\n")
	if trailing && len(lines) > 0 {
		body += "\n"
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(out)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", errors.Join(err, os.Remove(path))
	}
	return body, nil
}

func (a *application) writeTreeHeadings(drag headingDrag, target headingLocation, after bool, extractName string, children bool) {
	if a.navigationDisabled() || a.activeComposing() {
		return
	}
	files := map[string]*headingMoveFile{}
	var order []*headingMoveFile
	for _, ref := range append([]headingLocation{target}, drag...) {
		key := projectSearchPath(ref.path)
		if files[key] != nil {
			continue
		}
		if a.project == nil || !within(ref.path, a.project.Path) {
			// A standalone document can only extract from the current saved tab.
			tab := a.currentEditingTab()
			if extractName == "" || tab == nil || ref.path == "" || !samePath(tab.file.Path, ref.path) {
				return
			}
		}
		file := &headingMoveFile{file: document.File{Path: ref.path}}
		for _, tab := range a.tabs {
			if samePath(tab.file.Path, ref.path) {
				if tab.save.autosaving || a.saving == tab || tab.editor.Composing() {
					a.status = "保存や入力の完了後に見出しを移動してください"
					a.bumpStatus()
					return
				}
				file.tab, file.file = tab, tab.file
				file.body = tab.editor.Text().String()
				break
			}
		}
		files[key] = file
		order = append(order, file)
	}
	a.busy = true
	a.bumpAll()
	go func() {
		var err error
		for _, f := range order {
			path := f.file.Path
			info, statErr := os.Lstat(path)
			if statErr != nil || !info.Mode().IsRegular() {
				err = document.ErrFileChanged
				break
			}
			raw, disk, readErr := document.ReadContents(path)
			if readErr != nil {
				err = readErr
				break
			}
			if f.tab == nil {
				f.file, f.body = disk, document.SplitContents(raw)
			} else if f.file.Hash() != disk.Hash() {
				err = document.ErrFileChanged
				break
			}
			f.raw = raw
		}
		var changes map[*headingMoveFile]string
		newPath := ""
		if err == nil && extractName != "" {
			newPath = filepath.Join(filepath.Dir(target.path), extractName)
			var body string
			body, err = extractSection(order[0], target.key, newPath, children)
			if err == nil {
				changes = map[*headingMoveFile]string{order[0]: body}
			}
		} else if err == nil {
			changes, err = planHeadingMove(files, drag, target, after)
		}
		saved := map[*headingMoveFile]document.File{}
		for _, f := range order {
			body, changed := changes[f]
			if err != nil || !changed {
				continue
			}
			next, writeErr := f.file.PreserveBodyLineEndings(body).SaveBody(f.file.Path, body)
			if writeErr != nil {
				err = writeErr
				if newPath != "" {
					err = errors.Join(err, os.Remove(newPath))
				}
				for i := len(order) - 1; i >= 0; i-- {
					written := order[i]
					if previous, ok := saved[written]; ok {
						if restoreErr := previous.SaveContents(written.raw); restoreErr != nil {
							err = errors.Join(err, fmt.Errorf("%s の復元に失敗: %w", written.file.Path, restoreErr))
						} else {
							delete(saved, written)
						}
					}
				}
				break
			}
			saved[f] = next
		}
		a.postFileResult(func() {
			a.busy = false
			if err == nil && len(saved) > 0 {
				beforeBodies := make(map[string]string, len(saved))
				afterBodies := make(map[string]string, len(saved)+1)
				for f := range saved {
					beforeBodies[f.file.Path] = f.body
					afterBodies[f.file.Path] = changes[f]
				}
				if newPath != "" {
					if rawNew, readErr := os.ReadFile(newPath); readErr == nil {
						afterBodies[newPath] = document.SplitContents(string(rawNew))
					}
				}
				a.remapSectionSynopses(beforeBodies, afterBodies)
			}
			for f, next := range saved {
				delete(a.corkboard.sources, projectSearchPath(f.file.Path))
				if tab := f.tab; tab != nil {
					tab.editor.ReplaceSearchBody(changes[f])
					tab.editor.MarkSaved()
					tab.file, tab.saveError, tab.save.conflict, tab.save.failed = next, "", false, false
					a.updateTreeTab(tab)
					a.noteRecovery(tab)
				}
			}
			a.invalidateTreeData()
			a.projectSearch.invalidateDisk()
			a.links.refresh = true
			a.updateLinkIndex()
			switch {
			case extractName != "" && err != nil:
				a.fileOpFailed("見出しを切り出せませんでした", err)
			case extractName != "":
				a.selectedTreeHeadings = nil
				a.refreshProject()
				a.showToast("「" + extractName + "」へ切り出しました")
			case err != nil:
				a.status = "見出しを移動できませんでした • " + err.Error()
			case len(saved) == 0:
				a.status = "見出しの移動先が同じため変更はありません"
			default:
				a.status = "見出しを移動しました"
			}
			a.bumpAll()
		})
	}()
}
