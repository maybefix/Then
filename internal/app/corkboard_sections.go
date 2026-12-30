package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
	"thennative/internal/notation"
	"thennative/internal/platform"
)

const sectionSynopsisSchemaVersion = 1

type sectionSynopsisEntry struct {
	Level      int    `json:"level"`
	Title      string `json:"title"`
	Occurrence int    `json:"occurrence,omitempty"`
	Line       int    `json:"line,omitempty"`
	Synopsis   string `json:"synopsis"`
}

type sectionSynopsisDoc struct {
	SchemaVersion int                               `json:"schemaVersion"`
	Files         map[string][]sectionSynopsisEntry `json:"files"`
}

type sectionSynopsisKey struct {
	level      int
	title      string
	occurrence int
}

type sectionSynopsisCache struct {
	root    string
	modTime time.Time
	size    int64
	loaded  bool
	files   map[string][]sectionSynopsisEntry
}

type corkSectionEditTarget struct {
	path string
	key  sectionSynopsisKey
	line int
}

type corkSectionEditor struct {
	path        string
	tab         *manuscriptTab
	level       int
	title       string
	occurrence  int
	headingLine int
	bodyStart   int
	bodyEnd     int
	editor      *editor.Editor
	settings    writingSettings
	zoom        float64
	lastSynced  string

	editingSyn bool
	synDraft   string
	focusSyn   bool

	editingTitle bool
	titleDraft   string
	focusTitle   bool
}

func sectionSynopsisFile(projectRoot string) string {
	return filepath.Join(projectRoot, ".then", "section-synopses.json")
}

func sectionRelPath(projectRoot, path string) string {
	if projectRoot == "" || path == "" {
		return ""
	}
	rel, err := filepath.Rel(projectRoot, path)
	if err != nil {
		return ""
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return ""
	}
	return strings.ToLower(rel)
}

func sectionOccurrences(headings []notation.Heading) []int {
	seen := make(map[struct {
		level int
		title string
	}]int, len(headings))
	occ := make([]int, len(headings))
	for i, h := range headings {
		k := struct {
			level int
			title string
		}{h.Level, h.Title}
		occ[i] = seen[k]
		seen[k]++
	}
	return occ
}

func sectionKeyAt(headings []notation.Heading, index int) sectionSynopsisKey {
	occ := sectionOccurrences(headings)
	h := headings[index]
	return sectionSynopsisKey{level: h.Level, title: h.Title, occurrence: occ[index]}
}

func (a *application) loadSectionSynopses(force bool) map[string][]sectionSynopsisEntry {
	if a.project == nil {
		return map[string][]sectionSynopsisEntry{}
	}
	root := a.project.Path
	file := sectionSynopsisFile(root)
	cache := &a.corkboard.sectionSynopses
	info, statErr := os.Stat(file)
	if !force && cache.loaded && samePath(cache.root, root) {
		if statErr != nil && errors.Is(statErr, os.ErrNotExist) && cache.size == -1 {
			return cache.files
		}
		if statErr == nil && cache.size == info.Size() && cache.modTime.Equal(info.ModTime()) {
			return cache.files
		}
	}
	files := map[string][]sectionSynopsisEntry{}
	if statErr == nil {
		if raw, err := os.ReadFile(file); err == nil {
			var doc sectionSynopsisDoc
			if json.Unmarshal(raw, &doc) == nil && doc.Files != nil {
				for k, entries := range doc.Files {
					norm := strings.ToLower(filepath.ToSlash(k))
					files[norm] = append([]sectionSynopsisEntry(nil), entries...)
				}
			}
		}
		cache.modTime = info.ModTime()
		cache.size = info.Size()
	} else {
		cache.modTime = time.Time{}
		cache.size = -1
	}
	cache.root = root
	cache.loaded = true
	cache.files = files
	return files
}

func (a *application) saveSectionSynopses(files map[string][]sectionSynopsisEntry) error {
	if a.project == nil {
		return nil
	}
	root := a.project.Path
	cleaned := make(map[string][]sectionSynopsisEntry, len(files))
	for rel, entries := range files {
		var kept []sectionSynopsisEntry
		for _, e := range entries {
			if strings.TrimSpace(e.Synopsis) == "" {
				continue
			}
			kept = append(kept, e)
		}
		if len(kept) > 0 {
			cleaned[strings.ToLower(filepath.ToSlash(rel))] = kept
		}
	}
	metaDir := filepath.Join(root, ".then")
	if err := os.MkdirAll(metaDir, 0o755); err != nil {
		return err
	}
	doc := sectionSynopsisDoc{
		SchemaVersion: sectionSynopsisSchemaVersion,
		Files:         cleaned,
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	target := sectionSynopsisFile(root)
	tmp, err := os.CreateTemp(metaDir, ".section-synopses-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	cache := &a.corkboard.sectionSynopses
	cache.root = root
	cache.loaded = true
	cache.files = cleaned
	if info, err := os.Stat(target); err == nil {
		cache.modTime = info.ModTime()
		cache.size = info.Size()
	}
	return nil
}

func (a *application) sectionSynopsisOf(path string, key sectionSynopsisKey) string {
	if a.project == nil {
		return ""
	}
	rel := sectionRelPath(a.project.Path, path)
	if rel == "" {
		return ""
	}
	files := a.loadSectionSynopses(false)
	for _, entry := range files[rel] {
		if entry.Level == key.level && entry.Title == key.title && entry.Occurrence == key.occurrence {
			return entry.Synopsis
		}
	}
	return ""
}

func (a *application) saveSectionSynopsis(path string, key sectionSynopsisKey, line int, text string) {
	if a.project == nil {
		return
	}
	rel := sectionRelPath(a.project.Path, path)
	if rel == "" {
		return
	}
	value := corkboardLineBreaks.Replace(text)
	files := a.loadSectionSynopses(true)
	entries := append([]sectionSynopsisEntry(nil), files[rel]...)
	idx := slices.IndexFunc(entries, func(e sectionSynopsisEntry) bool {
		return e.Level == key.level && e.Title == key.title && e.Occurrence == key.occurrence
	})
	if strings.TrimSpace(value) == "" {
		if idx < 0 {
			return
		}
		entries = slices.Delete(entries, idx, idx+1)
	} else if idx >= 0 {
		if entries[idx].Synopsis == value && entries[idx].Line == line {
			return
		}
		entries[idx].Synopsis = value
		entries[idx].Line = line
	} else {
		entries = append(entries, sectionSynopsisEntry{
			Level:      key.level,
			Title:      key.title,
			Occurrence: key.occurrence,
			Line:       line,
			Synopsis:   value,
		})
	}
	if len(entries) == 0 {
		delete(files, rel)
	} else {
		files[rel] = entries
	}
	if err := a.saveSectionSynopses(files); err != nil {
		a.status = err.Error()
		a.showToast("見出しの概要を保存できませんでした")
		a.bumpStatus()
	}
}

func (a *application) renameSectionSynopsis(path string, oldKey, newKey sectionSynopsisKey, newLine int) {
	if a.project == nil || oldKey == newKey {
		return
	}
	rel := sectionRelPath(a.project.Path, path)
	if rel == "" {
		return
	}
	files := a.loadSectionSynopses(true)
	entries := append([]sectionSynopsisEntry(nil), files[rel]...)
	oldIdx := slices.IndexFunc(entries, func(e sectionSynopsisEntry) bool {
		return e.Level == oldKey.level && e.Title == oldKey.title && e.Occurrence == oldKey.occurrence
	})
	if oldIdx < 0 {
		return
	}
	moved := entries[oldIdx]
	moved.Level = newKey.level
	moved.Title = newKey.title
	moved.Occurrence = newKey.occurrence
	moved.Line = newLine
	entries = slices.Delete(entries, oldIdx, oldIdx+1)
	if dup := slices.IndexFunc(entries, func(e sectionSynopsisEntry) bool {
		return e.Level == newKey.level && e.Title == newKey.title && e.Occurrence == newKey.occurrence
	}); dup >= 0 {
		entries[dup] = moved
	} else {
		entries = append(entries, moved)
	}
	files[rel] = entries
	_ = a.saveSectionSynopses(files)
}

// remapSectionSynopses preserves per-section synopses across heading reorders
// and extractions by matching (level, title, body) first and falling back to
// document order per (level, title).
func (a *application) remapSectionSynopses(beforeBodies, afterBodies map[string]string) {
	if a.project == nil || len(afterBodies) == 0 {
		return
	}
	files := a.loadSectionSynopses(true)
	if len(files) == 0 {
		return
	}
	type oldSection struct {
		level    int
		title    string
		body     string
		synopsis string
		used     bool
	}
	var oldList []oldSection
	anyTouched := false
	beforePaths := make([]string, 0, len(beforeBodies))
	for p := range beforeBodies {
		beforePaths = append(beforePaths, p)
	}
	slices.Sort(beforePaths)
	for _, path := range beforePaths {
		rel := sectionRelPath(a.project.Path, path)
		if rel == "" {
			continue
		}
		entries := files[rel]
		if len(entries) == 0 {
			continue
		}
		anyTouched = true
		body := beforeBodies[path]
		headings := notation.Headings(body)
		occ := sectionOccurrences(headings)
		used := make([]bool, len(entries))
		for i, h := range headings {
			syn := ""
			for j, e := range entries {
				if !used[j] && e.Level == h.Level && e.Title == h.Title && e.Occurrence == occ[i] {
					syn = e.Synopsis
					used[j] = true
					break
				}
			}
			secBody, _, _ := sectionBodyText(body, headings, i)
			oldList = append(oldList, oldSection{level: h.Level, title: h.Title, body: secBody, synopsis: syn})
		}
	}
	if !anyTouched {
		return
	}
	afterPaths := make([]string, 0, len(afterBodies))
	for p := range afterBodies {
		afterPaths = append(afterPaths, p)
	}
	slices.Sort(afterPaths)
	for _, path := range afterPaths {
		rel := sectionRelPath(a.project.Path, path)
		if rel == "" {
			continue
		}
		body := afterBodies[path]
		headings := notation.Headings(body)
		occ := sectionOccurrences(headings)
		matched := make([]string, len(headings))
		hasMatch := make([]bool, len(headings))
		// Pass 1: exact (level, title, body) match.
		for i, h := range headings {
			secBody, _, _ := sectionBodyText(body, headings, i)
			for j := range oldList {
				if !oldList[j].used && oldList[j].level == h.Level && oldList[j].title == h.Title && oldList[j].body == secBody {
					oldList[j].used = true
					matched[i] = oldList[j].synopsis
					hasMatch[i] = true
					break
				}
			}
		}
		// Pass 2: fallback by (level, title) in order.
		for i, h := range headings {
			if hasMatch[i] {
				continue
			}
			for j := range oldList {
				if !oldList[j].used && oldList[j].level == h.Level && oldList[j].title == h.Title {
					oldList[j].used = true
					matched[i] = oldList[j].synopsis
					hasMatch[i] = true
					break
				}
			}
		}
		var next []sectionSynopsisEntry
		for i, h := range headings {
			if strings.TrimSpace(matched[i]) == "" {
				continue
			}
			next = append(next, sectionSynopsisEntry{
				Level:      h.Level,
				Title:      h.Title,
				Occurrence: occ[i],
				Line:       h.Line,
				Synopsis:   matched[i],
			})
		}
		if len(next) == 0 {
			delete(files, rel)
		} else {
			files[rel] = next
		}
	}
	_ = a.saveSectionSynopses(files)
}

// sectionBodyBounds returns the 0-based line range [bodyStart, bodyEnd) of the
// body lines belonging directly to headings[index] (up to the next heading).
func sectionBodyBounds(lines []string, headings []notation.Heading, index int) (bodyStart, bodyEnd int) {
	bodyStart = headings[index].Line + 1
	bodyEnd = len(lines)
	if index+1 < len(headings) {
		bodyEnd = headings[index+1].Line
	}
	if bodyStart > bodyEnd {
		bodyStart = bodyEnd
	}
	return bodyStart, bodyEnd
}

func sectionBodyText(body string, headings []notation.Heading, index int) (string, int, int) {
	lines, _ := headingLines(body)
	start, end := sectionBodyBounds(lines, headings, index)
	if start >= end {
		return "", start, end
	}
	return strings.Join(lines[start:end], "\n"), start, end
}

func replaceSectionBodyInDocument(full string, start, end int, sectionBody string) (nextFull string, nextEnd int) {
	lines, trailing := headingLines(full)
	if start < 0 {
		start = 0
	}
	if start > len(lines) {
		start = len(lines)
	}
	if end < start {
		end = start
	}
	if end > len(lines) {
		end = len(lines)
	}
	var replacement []string
	if sectionBody != "" {
		replacement = strings.Split(sectionBody, "\n")
	}
	out := make([]string, 0, len(lines)-(end-start)+len(replacement))
	out = append(out, lines[:start]...)
	out = append(out, replacement...)
	out = append(out, lines[end:]...)
	nextEnd = start + len(replacement)
	res := strings.Join(out, "\n")
	if trailing && len(out) > 0 {
		res += "\n"
	}
	return res, nextEnd
}

func replaceHeadingTitleInLine(line, newTitle string) string {
	trimmed := strings.TrimSpace(newTitle)
	if trimmed == "" {
		return line
	}
	level, prefixRunes, _ := notation.ParseHeadingLine(line)
	if level == 0 {
		return line
	}
	runes := []rune(line)
	if prefixRunes > len(runes) {
		prefixRunes = len(runes)
	}
	return string(runes[:prefixRunes]) + trimmed
}

func sectionChildHeadingCount(body string, heading notation.Heading) int {
	headings := notation.Headings(body)
	at := slices.IndexFunc(headings, func(h notation.Heading) bool {
		return h.Line == heading.Line && h.Level == heading.Level && h.Title == heading.Title
	})
	if at < 0 {
		return 0
	}
	count := 0
	for _, h := range headings[at+1:] {
		if h.Level <= heading.Level {
			break
		}
		count++
	}
	return count
}

func deleteSectionInDocument(body string, heading notation.Heading, includeChildren bool) (string, bool) {
	lines, trailing := headingLines(body)
	headings := notation.Headings(body)
	at := slices.IndexFunc(headings, func(h notation.Heading) bool {
		return h.Line == heading.Line && h.Level == heading.Level && h.Title == heading.Title
	})
	if at < 0 || heading.Line < 0 || heading.Line >= len(lines) {
		return body, false
	}
	end := len(lines)
	if includeChildren {
		for _, h := range headings[at+1:] {
			if h.Level <= heading.Level {
				end = h.Line
				break
			}
		}
	} else if at+1 < len(headings) {
		end = headings[at+1].Line
	}
	lines = slices.Delete(lines, heading.Line, end)
	next := strings.Join(lines, "\n")
	if trailing && len(lines) > 0 {
		next += "\n"
	}
	return next, true
}

func (a *application) askDeleteCorkSection(path string, h notation.Heading) {
	if a.navigationDisabled() || a.activeComposing() {
		return
	}
	var body string
	if tab := a.openTabForPath(path); tab != nil {
		body = tab.editor.Text().String()
	} else if src := a.corkboardDiskRead(path, false); src.ok {
		body = src.body
	}
	childCount := sectionChildHeadingCount(body, h)
	if childCount > 0 {
		a.prompt = choicePrompt{
			open:         true,
			kind:         "choice",
			title:        "セクションを削除",
			message:      fmt.Sprintf("「%s」には配下の見出しが %d 件あります。", h.Title, childCount),
			detail:       "配下の見出しもあわせて削除するか、この見出しの本文だけを削除するか選んでください。削除後も取り消し（Ctrl+Z）で戻せます。",
			primaryLabel: "配下の見出しも含めて削除",
			secondLabel:  "この見出しの本文だけ削除",
			danger:       true,
			confirm:      func() { a.deleteCorkSection(path, h, true) },
			secondary:    func() { a.deleteCorkSection(path, h, false) },
		}
	} else {
		a.prompt = choicePrompt{
			open:         true,
			kind:         "confirm",
			title:        "セクションを削除",
			message:      "「" + h.Title + "」を削除しますか？",
			detail:       "この見出しと本文を原稿から削除します。削除後も取り消し（Ctrl+Z）で戻せます。",
			primaryLabel: "削除",
			secondLabel:  "キャンセル",
			danger:       true,
			confirm:      func() { a.deleteCorkSection(path, h, false) },
		}
	}
	a.bumpModals()
}

func (a *application) deleteCorkSection(path string, h notation.Heading, includeChildren bool) {
	a.commitCorkboardEdit()
	a.commitSectionSynopsisEdit()
	a.commitSectionTitleEdit()
	a.ensureCorkboardTab(path, func(tab *manuscriptTab) {
		if tab == nil {
			a.showToast("原稿を開けませんでした")
			return
		}
		if tab.editor.Composing() {
			a.showToast("日本語の変換を確定してから削除してください")
			return
		}
		before := tab.editor.Text().String()
		next, ok := deleteSectionInDocument(before, h, includeChildren)
		if !ok {
			a.showToast("見出しが見つかりませんでした")
			a.bumpScreen()
			return
		}
		tab.editor.ReplaceSearchBody(next)
		a.remapSectionSynopses(map[string]string{path: before}, map[string]string{path: next})
		a.updateTreeTab(tab)
		a.trackEdits()
		a.runAutosaves()
		a.noteRecovery(tab)
		a.corkboard.selectedSection = nil
		a.showToast("「" + h.Title + "」を削除しました")
		a.bumpTabs()
		a.bumpStatus()
		a.bumpPanels()
		a.bumpScreen()
	})
}

func sectionBodyPreview(lines []string, start, end int) string {
	if start >= end {
		return ""
	}
	parts := make([]string, 0, min(6, end-start))
	for _, line := range lines[start:end] {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		parts = append(parts, t)
		if len(parts) >= 4 {
			break
		}
	}
	preview := strings.Join(parts, " ")
	runes := []rune(preview)
	if len(runes) > 120 {
		preview = string(runes[:120]) + "…"
	}
	return preview
}

func (a *application) startSectionSynopsisEdit(path string, key sectionSynopsisKey, line int, initial string) {
	cb := &a.corkboard
	if cb.editing != "" {
		a.commitCorkboardEdit()
	}
	if cb.sectionTitleEdit != nil {
		a.commitSectionTitleEdit()
	}
	if cb.sectionSynEdit != nil && (cb.sectionSynEdit.path != path || cb.sectionSynEdit.key != key) {
		a.commitSectionSynopsisEdit()
	}
	cb.selectedSection = &corkSectionEditTarget{path: path, key: key, line: line}
	cb.sectionSynEdit = &corkSectionEditTarget{path: path, key: key, line: line}
	cb.sectionSynDraft = initial
	cb.sectionSynFocus = true
	a.bumpScreen()
}

func (a *application) cancelSectionSynopsisEdit() {
	cb := &a.corkboard
	cb.sectionSynEdit = nil
	cb.sectionSynDraft = ""
	cb.sectionSynFocus = false
	a.bumpScreen()
}

func (a *application) commitSectionSynopsisEdit() {
	cb := &a.corkboard
	target := cb.sectionSynEdit
	if target == nil {
		return
	}
	text := corkboardLineBreaks.Replace(cb.sectionSynDraft)
	cb.sectionSynEdit = nil
	cb.sectionSynDraft = ""
	cb.sectionSynFocus = false
	a.saveSectionSynopsis(target.path, target.key, target.line, text)
	a.bumpScreen()
}

func (a *application) startSectionTitleEdit(path string, key sectionSynopsisKey, line int) {
	cb := &a.corkboard
	if cb.editing != "" {
		a.commitCorkboardEdit()
	}
	if cb.sectionSynEdit != nil {
		a.commitSectionSynopsisEdit()
	}
	if cb.sectionTitleEdit != nil && (cb.sectionTitleEdit.path != path || cb.sectionTitleEdit.key != key) {
		a.commitSectionTitleEdit()
	}
	cb.selectedSection = &corkSectionEditTarget{path: path, key: key, line: line}
	cb.sectionTitleEdit = &corkSectionEditTarget{path: path, key: key, line: line}
	cb.sectionTitleDraft = key.title
	cb.sectionTitleFocus = true
	a.bumpScreen()
}

func (a *application) cancelSectionTitleEdit() {
	cb := &a.corkboard
	cb.sectionTitleEdit = nil
	cb.sectionTitleDraft = ""
	cb.sectionTitleFocus = false
	a.bumpScreen()
}

func (a *application) commitSectionTitleEdit() {
	cb := &a.corkboard
	target := cb.sectionTitleEdit
	if target == nil {
		return
	}
	nextTitle := strings.TrimSpace(corkboardLineBreaks.Replace(cb.sectionTitleDraft))
	cb.sectionTitleEdit = nil
	cb.sectionTitleDraft = ""
	cb.sectionTitleFocus = false
	if nextTitle == "" || nextTitle == target.key.title {
		a.bumpScreen()
		return
	}
	a.ensureCorkboardTab(target.path, func(tab *manuscriptTab) {
		if tab == nil {
			a.showToast("原稿を開けませんでした")
			return
		}
		if tab.editor.Composing() {
			a.showToast("日本語の変換を確定してから変更してください")
			return
		}
		full := tab.editor.Text().String()
		lines, trailing := headingLines(full)
		headings := notation.Headings(full)
		occs := sectionOccurrences(headings)
		lineIdx := -1
		for i, h := range headings {
			if h.Line == target.line && h.Level == target.key.level && h.Title == target.key.title {
				lineIdx = h.Line
				break
			}
			if lineIdx < 0 && h.Level == target.key.level && h.Title == target.key.title && occs[i] == target.key.occurrence {
				lineIdx = h.Line
			}
		}
		if lineIdx < 0 || lineIdx >= len(lines) {
			a.showToast("見出しが見つかりませんでした")
			a.bumpScreen()
			return
		}
		lines[lineIdx] = replaceHeadingTitleInLine(lines[lineIdx], nextTitle)
		nextFull := strings.Join(lines, "\n")
		if trailing && len(lines) > 0 {
			nextFull += "\n"
		}
		tab.editor.ReplaceSearchBody(nextFull)
		a.updateTreeTab(tab)
		a.trackEdits()
		a.runAutosaves()
		a.noteRecovery(tab)
		nextHeadings := notation.Headings(nextFull)
		nextOccs := sectionOccurrences(nextHeadings)
		for i, h := range nextHeadings {
			if h.Line == lineIdx {
				newKey := sectionSynopsisKey{level: h.Level, title: h.Title, occurrence: nextOccs[i]}
				a.renameSectionSynopsis(target.path, target.key, newKey, h.Line)
				a.corkboard.selectedSection = &corkSectionEditTarget{path: target.path, key: newKey, line: h.Line}
				break
			}
		}
		a.bumpTabs()
		a.bumpStatus()
		a.bumpPanels()
		a.bumpScreen()
	})
}

func (a *application) ensureCorkboardTab(path string, ready func(*manuscriptTab)) {
	if tab := a.openTabForPath(path); tab != nil {
		ready(tab)
		return
	}
	if a.busy {
		return
	}
	a.busy = true
	a.bumpApp()
	go func() {
		text, file, err := document.Read(path)
		a.postFileResult(func() {
			a.busy = false
			if err != nil {
				a.status = "開けませんでした • " + err.Error()
				a.bumpAll()
				return
			}
			tab := a.openTabForPath(path)
			if tab == nil {
				tab = a.newTab(text, file)
				a.insertTabAfter(tab, a.active)
			}
			ready(tab)
			a.bumpAll()
		})
	}()
}

func (a *application) openCorkSectionEditor(path string, heading notation.Heading, occ int) {
	a.commitCorkboardEdit()
	a.commitSectionSynopsisEdit()
	a.commitSectionTitleEdit()
	a.ensureCorkboardTab(path, func(tab *manuscriptTab) {
		if tab == nil {
			return
		}
		if tab.editor.Composing() {
			a.showToast("日本語の変換を確定してから開いてください")
			return
		}
		full := tab.editor.Text().String()
		headings := notation.Headings(full)
		occs := sectionOccurrences(headings)
		idx := -1
		for i, h := range headings {
			if h.Line == heading.Line && h.Level == heading.Level && h.Title == heading.Title {
				idx = i
				break
			}
		}
		if idx < 0 {
			for i, h := range headings {
				if h.Level == heading.Level && h.Title == heading.Title && occs[i] == occ {
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			a.showToast("見出しが見つかりませんでした")
			a.bumpScreen()
			return
		}
		h := headings[idx]
		body, start, end := sectionBodyText(full, headings, idx)
		ed := editor.New(body, platform.DefaultFont(), float32(a.settings.size))
		ed.SetMenuStyle(a.contextMenuStyle)
		se := &corkSectionEditor{
			path:        path,
			tab:         tab,
			level:       h.Level,
			title:       h.Title,
			occurrence:  occs[idx],
			headingLine: h.Line,
			bodyStart:   start,
			bodyEnd:     end,
			editor:      ed,
			lastSynced:  body,
		}
		ed.OnChange = func() {
			if a.corkboard.sectionEdit != se {
				return
			}
			a.syncSectionEditToTab(se, false)
			a.bumpScreen()
		}
		ed.OnCursorChange = func() {
			if a.corkboard.sectionEdit != se {
				return
			}
			a.bumpStatus()
		}
		a.corkboard.open = true
		a.corkboard.headingPath = path
		a.corkboard.selectedSection = &corkSectionEditTarget{
			path: path,
			key:  sectionSynopsisKey{level: h.Level, title: h.Title, occurrence: occs[idx]},
			line: h.Line,
		}
		a.corkboard.sectionEdit = se
		a.applySectionEditorSettings()
		a.bumpApp()
		ed.Focus()
	})
}

func (a *application) syncSectionEditToTab(se *corkSectionEditor, force bool) {
	if se == nil || se.tab == nil || se.editor == nil {
		return
	}
	if !force && se.editor.Composing() {
		return
	}
	current := se.editor.Text().String()
	if current == se.lastSynced {
		return
	}
	full := se.tab.editor.Text().String()
	nextFull, nextEnd := replaceSectionBodyInDocument(full, se.bodyStart, se.bodyEnd, current)
	se.bodyEnd = nextEnd
	se.lastSynced = current
	if nextFull != full {
		se.tab.editor.ReplaceSearchBody(nextFull)
		a.updateTreeTab(se.tab)
		a.trackEdits()
		a.runAutosaves()
		a.noteRecovery(se.tab)
		a.bumpStatus()
		a.bumpTabs()
	}
}

func (a *application) flushSectionEdit(unmark bool) {
	a.commitSectionSynopsisEdit()
	se := a.corkboard.sectionEdit
	if se == nil {
		return
	}
	if se.editingSyn {
		a.commitSectionBarSynopsis(se)
	}
	if se.editingTitle {
		a.commitSectionBarTitle(se)
	}
	if unmark && se.editor != nil {
		se.editor.UnmarkText()
	}
	a.syncSectionEditToTab(se, true)
}

func (a *application) closeSectionEdit() {
	if a.corkboard.sectionEdit == nil {
		return
	}
	a.flushSectionEdit(true)
	a.corkboard.sectionEdit = nil
	a.bumpApp()
}

func (a *application) applySectionEditorSettings() {
	se := a.corkboard.sectionEdit
	if se == nil || se.editor == nil || se.tab == nil {
		return
	}
	settings := a.effectiveTabSettings(se.tab)
	applyEditorSettings(se.editor, &se.settings, &se.zoom, settings, a.uiScale())
}

func (a *application) commitSectionBarSynopsis(se *corkSectionEditor) {
	if se == nil || !se.editingSyn {
		return
	}
	text := corkboardLineBreaks.Replace(se.synDraft)
	se.editingSyn = false
	se.synDraft = ""
	se.focusSyn = false
	key := sectionSynopsisKey{level: se.level, title: se.title, occurrence: se.occurrence}
	a.saveSectionSynopsis(se.path, key, se.headingLine, text)
	a.bumpScreen()
}

func (a *application) cancelSectionBarSynopsis(se *corkSectionEditor) {
	if se == nil {
		return
	}
	se.editingSyn = false
	se.synDraft = ""
	se.focusSyn = false
	a.bumpScreen()
}

func (a *application) commitSectionBarTitle(se *corkSectionEditor) {
	if se == nil || !se.editingTitle {
		return
	}
	nextTitle := strings.TrimSpace(corkboardLineBreaks.Replace(se.titleDraft))
	se.editingTitle = false
	se.titleDraft = ""
	se.focusTitle = false
	if nextTitle == "" || nextTitle == se.title || se.tab == nil {
		a.bumpScreen()
		return
	}
	a.syncSectionEditToTab(se, true)
	full := se.tab.editor.Text().String()
	lines, trailing := headingLines(full)
	if se.headingLine < 0 || se.headingLine >= len(lines) {
		a.bumpScreen()
		return
	}
	oldKey := sectionSynopsisKey{level: se.level, title: se.title, occurrence: se.occurrence}
	lines[se.headingLine] = replaceHeadingTitleInLine(lines[se.headingLine], nextTitle)
	nextFull := strings.Join(lines, "\n")
	if trailing && len(lines) > 0 {
		nextFull += "\n"
	}
	se.tab.editor.ReplaceSearchBody(nextFull)
	a.updateTreeTab(se.tab)
	a.trackEdits()
	a.runAutosaves()
	a.noteRecovery(se.tab)
	headings := notation.Headings(nextFull)
	occs := sectionOccurrences(headings)
	for i, h := range headings {
		if h.Line == se.headingLine {
			newKey := sectionSynopsisKey{level: h.Level, title: h.Title, occurrence: occs[i]}
			a.renameSectionSynopsis(se.path, oldKey, newKey, h.Line)
			se.level = h.Level
			se.title = h.Title
			se.occurrence = occs[i]
			a.corkboard.selectedSection = &corkSectionEditTarget{path: se.path, key: newKey, line: h.Line}
			break
		}
	}
	a.bumpTabs()
	a.bumpStatus()
	a.bumpScreen()
}

func (a *application) cancelSectionBarTitle(se *corkSectionEditor) {
	if se == nil {
		return
	}
	se.editingTitle = false
	se.titleDraft = ""
	se.focusTitle = false
	a.bumpScreen()
}

func (a *application) switchSectionEditByOffset(delta int) {
	se := a.corkboard.sectionEdit
	if se == nil || se.tab == nil {
		return
	}
	a.flushSectionEdit(true)
	full := se.tab.editor.Text().String()
	headings := notation.Headings(full)
	occs := sectionOccurrences(headings)
	cur := -1
	for i, h := range headings {
		if h.Line == se.headingLine {
			cur = i
			break
		}
	}
	if cur < 0 {
		return
	}
	next := cur + delta
	if next < 0 || next >= len(headings) {
		return
	}
	a.openCorkSectionEditor(se.path, headings[next], occs[next])
}

func (a *application) openHeadingInFullDocument(path string, heading notation.Heading) {
	a.flushSectionEdit(true)
	a.corkboard.sectionEdit = nil
	a.commitCorkboardEdit()
	a.commitSectionSynopsisEdit()
	a.commitSectionTitleEdit()
	a.openPath(path, func(tab *manuscriptTab) {
		if tab == nil {
			return
		}
		line, found := treeHeadingLine(tab.editor.Text().String(), heading)
		if !found {
			a.showToast("見出しが変更されました")
			a.bumpScreen()
			return
		}
		a.corkboard.open = false
		tab.editor.JumpToLine(line)
		tab.editor.Focus()
		a.bumpApp()
	})
}

func (a *application) corkSectionEditView(se *corkSectionEditor) {
	if se == nil || se.tab == nil || se.editor == nil {
		return
	}
	a.applySectionEditorSettings()
	colors := a.palette
	pColors := panelTheme()

	ui.Column().Key("section-edit-stage").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
		// Top bar and synopsis bar refresh independently so the editor below keeps its IME client mounted.
		ui.Dynamic(func() {
			_ = a.ui.screen.Get()
			_ = a.ui.status.Get()
			if a.corkboard.sectionEdit != se {
				return
			}
			full := se.tab.editor.Text().String()
			headings := notation.Headings(full)
			curIdx := -1
			for i, h := range headings {
				if h.Line == se.headingLine {
					curIdx = i
					break
				}
			}
			hasPrev := curIdx > 0
			hasNext := curIdx >= 0 && curIdx+1 < len(headings)
			secChars := notation.CountCharacters(se.editor.Text().String(), a.settings.countWhitespace, a.settings.countCode)
			synKey := sectionSynopsisKey{level: se.level, title: se.title, occurrence: se.occurrence}
			synText := a.sectionSynopsisOf(se.path, synKey)
			fileEntry := document.ProjectEntry{Path: se.path, Name: filepath.Base(se.path)}
			_, btnRadius, _, _, inputRadius, _ := a.corkRadii()
			smallRadius := min(float32(4), inputRadius)
			smallBtnRadius := min(float32(4), btnRadius)

			// Header bar
			ui.Row().Key("section-edit-header").Style(
				style.Width(style.Fill), style.NoShrink(true),
				style.Padding(8, 16), style.Gap(8), style.Align(style.Center),
				style.Background(style.Palette.Surface),
				style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0),
			).Children(func() {
				exportSmallButton("← ボードへ戻る", a.busy, func() {
					a.closeSectionEdit()
				}).Tooltip("セクションボードへ戻る")

				ui.Text(fileEntry.Title()).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true), style.SingleLine(true))
				ui.Text("›").Style(style.FontSize(12), style.TextColor(pColors.faint), style.NoShrink(true))

				ui.Box().Style(
					style.Padding(2, 6), style.Radius(smallRadius), style.NoShrink(true),
					style.Background(style.Palette.Background),
					style.BorderColor(style.Palette.Border), style.BorderWidth(1),
				).Children(func() {
					ui.Text(fmt.Sprintf("H%d", se.level)).Style(style.FontSize(10.5), style.FontWeight(600), style.TextColor(style.Palette.TextMuted))
				})

				if se.editingTitle {
					titleSig := bindFieldSynced(&se.titleDraft, a.ui.screen)
					var input *ui.TextAreaElement
					input = ui.TextAreaBase(titleSig).Lines(1, 1).
						OnTextKey(func(k ui.TextKey) bool {
							if k.Mods != 0 {
								return false
							}
							switch k.Key {
							case ui.KeyEnter:
								a.commitSectionBarTitle(se)
								return true
							case ui.KeyEscape:
								a.cancelSectionBarTitle(se)
								return true
							}
							return false
						}).
						OnChange(func() {
							cur := titleSig.Peek()
							if input.Composing() {
								return
							}
							if strings.ContainsAny(cur, "\r\n") {
								se.titleDraft = corkboardLineBreaks.Replace(cur)
								a.commitSectionBarTitle(se)
								return
							}
							se.titleDraft = cur
						})
					input.Key("section-edit-title-input").Label("見出しタイトル").
						Style(
							style.Grow(1), style.MinWidth(100), style.FontSize(13.5), style.FontWeight(600),
							style.Padding(3, 8), style.Radius(smallRadius),
							style.Background(style.Palette.Background),
							style.BorderColor(style.Palette.Accent), style.BorderWidth(1),
							style.TextColor(style.Palette.Text),
						).
						OnFocusLeave(func() {
							if !input.Composing() && se.editingTitle {
								a.commitSectionBarTitle(se)
							}
						})
					if se.focusTitle {
						n := len([]rune(se.titleDraft))
						input.AutoFocus()
						input.SetTextSelection(n, n)
						se.focusTitle = false
					}
				} else {
					titleBtn := ui.ButtonBase().Key("section-edit-title").Role(ui.RoleButton).Label("見出しタイトル："+se.title).Tooltip("クリックして見出し名を変更").
						Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Padding(3, 6), style.Radius(smallBtnRadius), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorText)).
						Disabled(a.busy)
					titleBtn.Children(func() {
						ui.Text(se.title).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1)).Role(ui.RoleNone)
					})
					titleBtn.OnClick(func() {
						se.editingTitle = true
						se.titleDraft = se.title
						se.focusTitle = true
						a.bumpScreen()
					})
				}

				ui.Text(formatCount(secChars)+"字").Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.NoShrink(true), style.SingleLine(true))

				ui.Row().Style(style.Gap(2), style.NoShrink(true)).Children(func() {
					exportSmallButton("‹ 前", a.busy || !hasPrev, func() {
						a.switchSectionEditByOffset(-1)
					}).Tooltip("前のセクションへ")
					exportSmallButton("次 ›", a.busy || !hasNext, func() {
						a.switchSectionEditByOffset(1)
					}).Tooltip("次のセクションへ")
				})

				exportSmallButton("全文で開く", a.busy, func() {
					a.openHeadingInFullDocument(se.path, notation.Heading{Line: se.headingLine, Level: se.level, Title: se.title})
				}).Tooltip("この見出しを原稿全体エディタで開く")
			})

			// Synopsis bar
			ui.Row().Key("section-edit-synopsis-bar").Style(
				style.Width(style.Fill), style.NoShrink(true),
				style.Padding(6, 16), style.Gap(10), style.Align(style.Center),
				style.Background(style.Palette.Background),
				style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0),
			).Children(func() {
				ui.Text("概要").Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
				if se.editingSyn {
					prev := se.synDraft
					synSig := bindFieldSynced(&se.synDraft, a.ui.screen)
					var area *ui.TextAreaElement
					area = ui.TextAreaBase(synSig).Lines(1, 2).
						OnTextKey(func(k ui.TextKey) bool {
							if k.Mods != 0 {
								return false
							}
							switch k.Key {
							case ui.KeyEnter:
								a.commitSectionBarSynopsis(se)
								return true
							case ui.KeyEscape:
								a.cancelSectionBarSynopsis(se)
								return true
							}
							return false
						}).
						OnChange(func() {
							cur := synSig.Peek()
							if area.Composing() {
								prev = cur
								return
							}
							if strings.ContainsAny(cur, "\r\n") {
								entered := strings.Contains(cur, "\n") && !strings.Contains(prev, "\n")
								cleaned := corkboardLineBreaks.Replace(cur)
								se.synDraft = cleaned
								prev = cleaned
								if cleaned != cur {
									synSig.Set(cleaned)
								}
								if entered {
									a.commitSectionBarSynopsis(se)
								}
								return
							}
							se.synDraft = cur
							prev = cur
						})
					area.Key("section-edit-synopsis-input").Label("セクション概要").
						Style(
							style.Grow(1), style.MinWidth(0), style.FontSize(12.5), style.LineHeight(1.5),
							style.Padding(4, 8), style.Radius(smallRadius),
							style.Background(style.Palette.Surface),
							style.BorderColor(style.Palette.Accent), style.BorderWidth(1),
							style.TextColor(pColors.secondary),
						).
						OnFocusLeave(func() {
							if !area.Composing() && se.editingSyn {
								a.commitSectionBarSynopsis(se)
							}
						})
					if se.focusSyn {
						n := len([]rune(se.synDraft))
						area.AutoFocus()
						area.SetTextSelection(n, n)
						se.focusSyn = false
					}
				} else {
					synBtn := ui.ButtonBase().Key("section-edit-synopsis").Role(ui.RoleButton).Label("セクション概要").Tooltip("クリックしてこのセクションの概要を編集").
						Style(style.Grow(1), style.MinWidth(0), style.Padding(4, 8), style.Radius(smallBtnRadius), style.Align(style.Center), style.Justify(style.Start), style.Cursor(style.CursorText)).
						Disabled(a.busy)
					synBtn.Children(func() {
						if synText != "" {
							ui.Text(synText).Style(style.FontSize(12.5), style.LineHeight(1.5), style.TextColor(pColors.secondary), style.MaxLines(2), style.Ellipsis("…"), style.Width(style.Fill), style.MinWidth(0)).Role(ui.RoleNone)
						} else {
							ui.Text("このセクションの概要を追加…").Style(style.FontSize(12), style.TextColor(pColors.faint), style.SingleLine(true)).Role(ui.RoleNone)
						}
					})
					synBtn.OnClick(func() {
						se.editingSyn = true
						se.synDraft = synText
						se.focusSyn = true
						a.bumpScreen()
					})
				}
			})
		})

		// Main editor surface (mounted stably across screen updates to preserve IME).
		if colors.floatingCard && !a.focusMode {
			cardRadius := colors.def.radiusCard
			cardBg := style.Palette.Surface
			if colors.editor != nil {
				cardBg = colors.editor.Background
			}
			pad, bg := colors.stagePaper()
			ui.Column().Key("section-edit-stage-paper").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Padding(pad), style.Background(bg)).Children(func() {
				shell := ui.Column().Key("section-edit-card").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Radius(cardRadius), style.Background(cardBg), style.Overflow(style.Clip))
				if colors.cardBorderWidth > 0 && !colors.backdrop {
					shell.Style(style.BorderWidth(colors.cardBorderWidth), style.BorderColor(style.Palette.Border))
				}
				shell.Children(func() {
					a.writingEditorInstance(se.tab, se.editor)
				})
			})
		} else {
			ui.Column().Key("section-edit-body").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
				a.writingEditorInstance(se.tab, se.editor)
			})
		}
	})
}

func (a *application) corkSectionCardView(
	path string,
	h notation.Heading,
	occ int,
	bodyLines []string,
	bodyStart, bodyEnd int,
	disabled bool,
	colors panelColors,
) {
	c := ui.Current()
	cb := &a.corkboard
	key := sectionSynopsisKey{level: h.Level, title: h.Title, occurrence: occ}
	synopsis := a.sectionSynopsisOf(path, key)
	preview := sectionBodyPreview(bodyLines, bodyStart, bodyEnd)
	selected := cb.selectedSection != nil && samePath(cb.selectedSection.path, path) && cb.selectedSection.key == key
	editing := cb.sectionSynEdit != nil && samePath(cb.sectionSynEdit.path, path) && cb.sectionSynEdit.key == key
	editingTitle := cb.sectionTitleEdit != nil && samePath(cb.sectionTitleEdit.path, path) && cb.sectionTitleEdit.key == key
	hasSynopsis := strings.TrimSpace(synopsis) != ""
	showBodyOnly := cb.sectionPreviewBody && !editing

	borderColor := style.Palette.Border
	if selected || editing || editingTitle {
		borderColor = style.Palette.Accent
	}

	label := fmt.Sprintf("H%d %s、%d行目", h.Level, h.Title, h.Line+1)
	cardRadius, btnRadius, _, _, inputRadius, ribbonRadius := a.corkRadii()
	footBtnRadius := clampButtonRadius(btnRadius, 24)
	dragging := ui.NewSignal(false)
	card := ui.Column().Key(fmt.Sprintf("section:%d:%d", h.Line, occ)).Group().Role(ui.RoleGroup).Label(label).Description(fmt.Sprintf("%s#%d", path, h.Line+1)).
		Style(
			style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(180), style.Overflow(style.Clip),
			style.Background(style.Palette.Surface),
			style.BorderWidth(1), style.BorderColor(borderColor), style.Radius(cardRadius),
			style.Hover(style.BorderColor(style.Palette.Accent)),
			style.Opacity(func() float32 {
				if dragging.Get() {
					return 0.5
				}
				return 1
			}),
		)

	loc := headingLocation{path, outlineHeadingKey{h.Line, h.Level, h.Title}}
	if !editing && !editingTitle && !disabled {
		card.Drag(corkSectionDrag{loc}).OnDragging(dragging.Set)
	}
	corkDrop(card, func(d corkSectionDrag) bool { return d.loc.path == path && d.loc != loc }, func(d corkSectionDrag, pos string) {
		a.moveTreeHeadings(headingDrag{d.loc}, loc, pos == "after")
	})
	card.ContextMenu(func(m *ui.Menu) {
		a.previewMenu(m)
		m.Item("ここだけ書く").OnClick(func() { a.openCorkSectionEditor(path, h, occ) })
		m.Item("原稿全体で開く").OnClick(func() { a.openHeadingInFullDocument(path, h) })
		m.Item("セクション名を変更").OnClick(func() {
			a.startSectionTitleEdit(path, key, h.Line)
		})
		m.Item("概要を編集").OnClick(func() {
			cb.sectionPreviewBody = false
			a.startSectionSynopsisEdit(path, key, h.Line, synopsis)
		})
		m.Separator()
		m.Item("別ファイルへ切り出す…").OnClick(func() { a.askExtractHeading(loc) })
		m.Item("このセクションを削除…").OnClick(func() { a.askDeleteCorkSection(path, h) })
	})

	clickID := fmt.Sprintf("%s:%d:%s:%d", path, h.Level, h.Title, occ)
	handleSelectOrEdit := func() {
		now := c.Now()
		if cb.lastClickPath == clickID && !cb.lastClickAt.IsZero() && now.Sub(cb.lastClickAt) <= corkboardDoubleClick {
			cb.lastClickPath = ""
			cb.lastClickAt = time.Time{}
			a.openCorkSectionEditor(path, h, occ)
			return
		}
		cb.lastClickPath = clickID
		cb.lastClickAt = now
		if editing {
			a.commitSectionSynopsisEdit()
		}
		if editingTitle {
			a.commitSectionTitleEdit()
		}
		cb.selectedSection = &corkSectionEditTarget{path: path, key: key, line: h.Line}
		a.bumpScreen()
	}

	levelColor := colors.faint
	if h.Level == 1 {
		levelColor = style.Palette.Accent
	}

	card.Children(func() {
		// Clean header: subtle level tag + title (or inline title editor) + rename button + character count
		ui.Row().Key(fmt.Sprintf("section-head-row:%d", h.Line)).Style(
			style.Width(style.Fill), style.NoShrink(true),
			style.Padding(10, 12, 6, 12), style.Gap(6), style.Align(style.Center),
		).Children(func() {
			ui.Text(fmt.Sprintf("H%d", h.Level)).Style(
				style.FontSize(10.5), style.FontWeight(600), style.TextColor(levelColor), style.NoShrink(true),
			)
			if editingTitle {
				titleSig := bindFieldSynced(&cb.sectionTitleDraft, a.ui.screen)
				var input *ui.TextAreaElement
				input = ui.TextAreaBase(titleSig).Lines(1, 1).
					OnTextKey(func(k ui.TextKey) bool {
						if k.Mods != 0 {
							return false
						}
						switch k.Key {
						case ui.KeyEnter:
							a.commitSectionTitleEdit()
							return true
						case ui.KeyEscape:
							a.cancelSectionTitleEdit()
							return true
						}
						return false
					}).
					OnChange(func() {
						cur := titleSig.Peek()
						if input.Composing() {
							return
						}
						if strings.ContainsAny(cur, "\r\n") {
							cb.sectionTitleDraft = corkboardLineBreaks.Replace(cur)
							a.commitSectionTitleEdit()
							return
						}
						cb.sectionTitleDraft = cur
					})
				input.Key(fmt.Sprintf("section-title-edit:%d", h.Line)).
					Label("セクション名").
					Style(
						style.Grow(1), style.Shrink(1), style.MinWidth(0),
						style.FontSize(13), style.FontWeight(600),
						style.Padding(2, 6), style.Radius(min(float32(4), inputRadius)),
						style.Background(style.Palette.Background),
						style.BorderColor(style.Palette.Accent), style.BorderWidth(1),
						style.TextColor(style.Palette.Text),
					).
					Disabled(disabled).
					OnFocusLeave(func() {
						if !input.Composing() && cb.sectionTitleEdit != nil && cb.sectionTitleEdit.key == key && samePath(cb.sectionTitleEdit.path, path) {
							a.commitSectionTitleEdit()
						}
					})
				if cb.sectionTitleFocus {
					n := len([]rune(cb.sectionTitleDraft))
					input.AutoFocus()
					input.SetTextSelection(n, n)
					cb.sectionTitleFocus = false
				}
			} else {
				head := ui.ButtonBase().Key(fmt.Sprintf("section-head:%d", h.Line)).Role(ui.RoleButton).Label(label).Tooltip(label+"（ダブルクリックでここだけ書く／F2で名前変更）").
					Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Start)).
					FocusRingOffset(-2).Disabled(disabled)
				head.Children(func() {
					ui.Text(h.Title).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(style.Palette.Text), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
				})
				head.OnClick(handleSelectOrEdit)
				head.OnShortcut(0, ui.KeyEnter, func() {
					a.openCorkSectionEditor(path, h, occ)
				})
				head.OnShortcut(0, ui.KeyF2, func() {
					a.startSectionTitleEdit(path, key, h.Line)
				})
			}
			ui.Text(formatCount(h.SectionCount)+"字").Style(style.FontSize(11), style.TextColor(colors.faint), style.NoShrink(true), style.SingleLine(true))
		})

		// Main card face: synopsis is the star; empty synopsis gracefully falls back to body prose preview.
		if editing {
			ui.Box().Key(fmt.Sprintf("section-syn-edit-wrap:%d", h.Line)).Style(
				style.Grow(1), style.Basis(0), style.MinHeight(0), style.Width(style.Fill),
				style.Padding(2, 10, 4, 10),
			).Children(func() {
				prevDraft := cb.sectionSynDraft
				draftSig := bindFieldSynced(&cb.sectionSynDraft, a.ui.screen)
				var area *ui.TextAreaElement
				area = ui.TextAreaBase(draftSig).
					Lines(3, 4).
					OnTextKey(func(k ui.TextKey) bool {
						if k.Mods != 0 {
							return false
						}
						switch k.Key {
						case ui.KeyEnter:
							a.commitSectionSynopsisEdit()
							return true
						case ui.KeyEscape:
							a.cancelSectionSynopsisEdit()
							return true
						}
						return false
					}).
					OnChange(func() {
						cur := draftSig.Peek()
						if area.Composing() {
							prevDraft = cur
							return
						}
						if strings.Contains(cur, "\n") || strings.Contains(cur, "\r") {
							entered := strings.Contains(cur, "\n") && !strings.Contains(prevDraft, "\n")
							cleaned := corkboardLineBreaks.Replace(cur)
							cb.sectionSynDraft = cleaned
							prevDraft = cleaned
							if cleaned != cur {
								draftSig.Set(cleaned)
							}
							if entered {
								a.commitSectionSynopsisEdit()
							}
							return
						}
						cb.sectionSynDraft = cur
						prevDraft = cur
					})
				area.Key(fmt.Sprintf("section-syn-edit:%d", h.Line)).
					Label("見出し概要").
					Style(
						style.FontSize(12.5), style.LineHeight(1.6),
						style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0),
						style.Padding(6, 8), style.Radius(inputRadius),
						style.TextColor(colors.secondary),
						style.Background(style.Palette.Background),
						style.BorderWidth(1), style.BorderColor(style.Palette.Accent),
					).
					Disabled(disabled).
					OnFocusLeave(func() {
						if !area.Composing() && cb.sectionSynEdit != nil && cb.sectionSynEdit.key == key && samePath(cb.sectionSynEdit.path, path) {
							a.commitSectionSynopsisEdit()
						}
					})
				if cb.sectionSynFocus {
					n := len([]rune(cb.sectionSynDraft))
					area.AutoFocus()
					area.SetTextSelection(n, n)
					cb.sectionSynFocus = false
				}
			})
		} else if showBodyOnly {
			bodyBtn := ui.ButtonBase().Key(fmt.Sprintf("section-body:%d", h.Line)).Role(ui.RoleButton).Label("本文抜粋").Tooltip("ダブルクリックでここだけ書く").
				Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Basis(0), style.Overflow(style.Clip), style.Padding(4, 12, 4, 12), style.Align(style.Start), style.Justify(style.Start)).
				FocusRingOffset(-1).Disabled(disabled)
			bodyBtn.Children(func() {
				if preview != "" {
					ui.Text(preview).Style(style.MaxLines(4), style.Ellipsis("…"), style.FontSize(12), style.LineHeight(1.6), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill), style.MinWidth(0)).Role(ui.RoleNone)
				} else {
					ui.Text("（本文はまだありません）").Style(style.FontSize(11.5), style.LineHeight(1.5), style.TextColor(colors.faint), style.Width(style.Fill), style.MinWidth(0)).Role(ui.RoleNone)
				}
			})
			bodyBtn.OnClick(handleSelectOrEdit)
		} else {
			synTooltip := "クリックして概要を入力（本文冒頭を表示中）"
			if hasSynopsis {
				synTooltip = "クリックして概要を編集"
			}
			syn := ui.ButtonBase().Key(fmt.Sprintf("section-syn:%d", h.Line)).Role(ui.RoleButton).Label("見出し概要").Tooltip(synTooltip).
				Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Basis(0), style.Overflow(style.Clip), style.Padding(4, 12, 4, 12), style.Align(style.Start), style.Justify(style.Start), style.Cursor(style.CursorText)).
				FocusRingOffset(-1).Disabled(disabled)
			syn.Children(func() {
				if hasSynopsis {
					// Accent-ribboned synopsis block distinguishes user-authored synopsis at a glance.
					ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Stretch)).Children(func() {
						ui.Box().Style(style.Width(2.5), style.Radius(ribbonRadius), style.NoShrink(true), style.Background(style.Palette.Accent))
						ui.Text(synopsis).Style(style.MaxLines(4), style.Ellipsis("…"), style.FontSize(12.5), style.LineHeight(1.6), style.TextColor(colors.secondary), style.Grow(1), style.MinWidth(0)).Role(ui.RoleNone)
					})
				} else if preview != "" {
					// Auto-generated fallback from section prose (Scrivener-style).
					ui.Text(preview).Style(style.MaxLines(4), style.Ellipsis("…"), style.FontSize(12), style.LineHeight(1.6), style.TextColor(style.Palette.TextMuted), style.Width(style.Fill), style.MinWidth(0)).Role(ui.RoleNone)
				} else {
					ui.Text("概要を入力…").Style(style.FontSize(12), style.LineHeight(1.55), style.TextColor(colors.faint), style.Width(style.Fill), style.MinWidth(0)).Role(ui.RoleNone)
				}
			})
			syn.OnClick(func() {
				a.startSectionSynopsisEdit(path, key, h.Line, synopsis)
			})
			syn.OnShortcut(0, ui.KeyEnter, func() {
				a.startSectionSynopsisEdit(path, key, h.Line, synopsis)
			})
		}

		// Quiet footer: ghost actions appear cleanly on hover or selection.
		footAttrs := []style.Attr{
			style.Width(style.Fill), style.NoShrink(true), style.Height(30),
			style.Padding(0, 8, 6, 8), style.Gap(4), style.Align(style.Center),
		}
		if !selected {
			footAttrs = append(footAttrs, style.Opacity(0), style.GroupHover(style.Opacity(1)), style.GroupFocusWithin(style.Opacity(1)), style.FocusWithin(style.Opacity(1)))
		}
		ui.Row().Key(fmt.Sprintf("section-foot:%d", h.Line)).Style(footAttrs...).Children(func() {
			writeBtn := ui.ButtonBase().Key(fmt.Sprintf("section-write:%d", h.Line)).Role(ui.RoleButton).Label("ここだけ書く").Tooltip("このセクションだけを集中編集で開く").
				Style(
					style.Height(24), style.Padding(0, 8), style.Radius(footBtnRadius), style.NoShrink(true),
					style.Align(style.Center), style.Gap(5),
					style.Background(style.Transparent),
					style.Hover(style.Background(style.Palette.SurfaceHover)),
				).Disabled(disabled || editing || editingTitle)
			writeBtn.Children(func() {
				panelIcon("pen", 12, style.Palette.Accent)
				ui.Text("ここだけ書く").Style(style.FontSize(11), style.FontWeight(500), style.TextColor(style.Palette.Text), style.SingleLine(true)).Role(ui.RoleNone)
			})
			writeBtn.OnClick(func() {
				a.openCorkSectionEditor(path, h, occ)
			})

			ui.Box().Style(style.Grow(1))

			renameBtn := ui.ButtonBase().Key(fmt.Sprintf("section-rename:%d", h.Line)).Role(ui.RoleButton).Label("セクション名を変更").Tooltip("セクション名を変更（F2）").
				Style(
					style.Height(24), style.Padding(0, 6), style.Radius(footBtnRadius), style.NoShrink(true),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(style.Transparent),
					style.Hover(style.Background(style.Palette.SurfaceHover)),
				).Disabled(disabled || editing || editingTitle)
			renameBtn.Children(func() {
				ui.Text("名前").Style(style.FontSize(10.5), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
			})
			renameBtn.OnClick(func() {
				a.startSectionTitleEdit(path, key, h.Line)
			})

			fullBtn := ui.ButtonBase().Key(fmt.Sprintf("section-full:%d", h.Line)).Role(ui.RoleButton).Label("原稿全体で開く").Tooltip("原稿全体のこの見出しへ移動（"+fmt.Sprintf("%d行目", h.Line+1)+"）").
				Style(
					style.Width(24), style.Height(24), style.Radius(footBtnRadius), style.NoShrink(true),
					style.Align(style.Center), style.Justify(style.Center),
					style.Background(style.Transparent),
					style.Hover(style.Background(style.Palette.SurfaceHover)),
				).Disabled(disabled || editing || editingTitle)
			fullBtn.Children(func() {
				panelIcon("write", 13, colors.faint)
			})
			fullBtn.OnClick(func() {
				a.openHeadingInFullDocument(path, h)
			})
		})
	})
}
