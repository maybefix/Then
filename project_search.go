package main

import (
	"cmp"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"thennative/internal/document"
	"thennative/internal/properties"
)

const searchResultLimit = 80
const propertyResultLimit = 200

type searchScope uint8

const (
	searchDocument searchScope = iota
	searchProject
	searchLibrary
)

type projectSearchState struct {
	scope        searchScope
	request      projectSearchRequest
	corpus       *projectSearchCorpus
	outcome      projectSearchOutcome
	running      bool
	diskRevision uint64
}

type projectSearchRequest struct {
	project      *document.Project
	scope        searchScope
	query        string
	options      document.SearchOptions
	open         []openSearchText
	diskRevision uint64
}

func (r projectSearchRequest) equals(other projectSearchRequest) bool {
	return r.project == other.project && r.scope == other.scope && r.query == other.query && r.options == other.options &&
		r.diskRevision == other.diskRevision && slices.Equal(r.open, other.open)
}

func (r projectSearchRequest) corpusPath() string {
	if r.project == nil {
		return ""
	}
	if r.scope == searchLibrary {
		return r.project.LibraryRoot
	}
	return r.project.Path
}

func (s *projectSearchState) invalidateDisk() {
	s.corpus = nil
	s.diskRevision++
}

type openSearchText struct {
	file document.File
	text ui.TextSnapshot
}

type projectSearchCorpus struct {
	path       string
	scope      searchScope
	sources    []projectSearchSource
	readErrors int
}

type projectSearchSource struct {
	project *document.Project
	files   []projectSearchFile
}

type projectSearchFile struct {
	entry document.ProjectEntry
	file  document.File
	text  ui.TextSnapshot
	err   error
}

type projectSearchOutcome struct {
	groups                                 []projectSearchGroup
	targets                                []projectReplaceTarget
	total, shown, matchedFiles, readErrors int
	err                                    error
}

type projectSearchGroup struct {
	project             *document.Project
	entry               document.ProjectEntry
	text                ui.TextSnapshot
	matches             []document.Match
	outline             manuscriptOutline
	count, line, column int
	propertyExcerpt     string
}

func (a *application) updateProjectSearch() {
	s := &a.projectSearch
	next := projectSearchRequest{project: a.project, scope: s.scope, query: document.Normalize(a.search.query), options: a.searchOptions,
		diskRevision: s.diskRevision}
	if next.query != "" {
		for _, tab := range a.tabs {
			if tab.file.Path != "" {
				next.open = append(next.open, openSearchText{tab.file, tab.editor.CommittedText()})
			}
		}
	}
	if next.equals(s.request) {
		return
	}
	s.request, s.outcome = next, projectSearchOutcome{}
	if s.corpus != nil && !s.corpus.matches(next) {
		s.corpus = nil
	}
	a.startProjectSearch()
}

// A search uses immutable snapshots of the tabs. Keep one worker in flight
// and publish its results only while its inputs are still current.
func (a *application) startProjectSearch() {
	s := &a.projectSearch
	request, corpus := s.request, s.corpus
	if s.running || request.corpusPath() == "" || request.query == "" || request.diskRevision != s.diskRevision {
		return
	}
	s.running = true
	go func() {
		var outcome projectSearchOutcome
		if probe := document.FindMatches("", request.query, request.options, 1); probe.Err != nil {
			outcome.err = probe.Err
		} else {
			if corpus == nil {
				corpus = readProjectSearchCorpus(request)
			}
			outcome = corpus.search(request)
		}
		a.postFileResult(func() {
			s.running = false
			if request.diskRevision != s.diskRevision {
				a.startProjectSearch()
				return
			}
			if corpus != nil && corpus.matches(s.request) {
				s.corpus = corpus
			}
			if request.equals(s.request) {
				s.outcome = outcome
			} else {
				a.startProjectSearch()
			}
		})
	}()
}

func (c *projectSearchCorpus) matches(request projectSearchRequest) bool {
	return c.scope == request.scope && projectSearchPath(c.path) == projectSearchPath(request.corpusPath())
}

func readProjectSearchCorpus(request projectSearchRequest) *projectSearchCorpus {
	root := request.corpusPath()
	corpus := &projectSearchCorpus{path: root, scope: request.scope}
	if request.scope == searchProject {
		corpus.sources = []projectSearchSource{readProjectSearchSource(request.project)}
		return corpus
	}
	paths, err := document.LibraryProjectPaths(root)
	if err != nil {
		corpus.readErrors++
	}
	paths = append([]string{root}, paths...)
	current := projectSearchPath(request.project.Path)
	if !slices.ContainsFunc(paths, func(path string) bool { return projectSearchPath(path) == current }) {
		paths = append(paths, request.project.Path)
	}
	for _, path := range paths {
		project := request.project
		if projectSearchPath(path) != current {
			project, err = document.ReadProject(path)
			if err != nil {
				corpus.readErrors++
				continue
			}
		}
		corpus.sources = append(corpus.sources, readProjectSearchSource(project))
	}
	return corpus
}

func readProjectSearchSource(project *document.Project) projectSearchSource {
	entries := project.TextFiles()
	source := projectSearchSource{project: project, files: make([]projectSearchFile, 0, len(entries))}
	for _, entry := range entries {
		body, file, err := document.Read(entry.Path)
		source.files = append(source.files, projectSearchFile{entry, file, ui.NewTextBuffer(body).Snapshot(), err})
	}
	return source
}

func projectSearchPath(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

func (corpus *projectSearchCorpus) search(request projectSearchRequest) projectSearchOutcome {
	open := make(map[string]openSearchText, len(request.open))
	for _, item := range request.open {
		open[projectSearchPath(item.file.Path)] = item
	}
	outcome := projectSearchOutcome{readErrors: corpus.readErrors}
	current := projectSearchPath(request.project.Path)
	// Then shows the current workspace first, followed by the library root and saved project order.
	for _, source := range corpus.sources {
		if projectSearchPath(source.project.Path) == current {
			source.search(request, open, &outcome)
			break
		}
	}
	for _, source := range corpus.sources {
		if projectSearchPath(source.project.Path) != current {
			source.search(request, open, &outcome)
		}
	}
	return outcome
}

func (source projectSearchSource) search(request projectSearchRequest, open map[string]openSearchText, outcome *projectSearchOutcome) {
	query, conditions := properties.ParseSearch(request.query, request.options.Regex)
	propertyOnly := len(conditions) > 0 && query == ""
	remaining := searchResultLimit
	if propertyOnly {
		remaining = propertyResultLimit
	}
	firstGroup := len(outcome.groups)
	for _, file := range source.files {
		text, version := file.text, file.file
		if tab, isOpen := open[projectSearchPath(file.entry.Path)]; isOpen {
			text, version = tab.text, tab.file
		} else {
			if file.err != nil {
				outcome.readErrors++
				continue
			}
		}
		if len(conditions) > 0 {
			metadata, _ := version.Metadata()
			excerpt, matches := properties.MatchSearch(metadata, conditions)
			if !matches {
				continue
			}
			if propertyOnly {
				outcome.total++
				outcome.matchedFiles++
				if remaining > 0 {
					remaining--
					outcome.shown++
					outcome.groups = append(outcome.groups, projectSearchGroup{
						project: source.project, entry: file.entry, text: text, count: 1, column: 1, propertyExcerpt: excerpt,
					})
				}
				continue
			}
		}
		search := document.FindMatches(text.String(), query, request.options, 0)
		matches := search.Matches
		if len(matches) == 0 {
			continue
		}
		outcome.total += len(matches)
		outcome.matchedFiles++
		if request.scope == searchProject && len(conditions) == 0 {
			search.Matches = nil
			outcome.targets = append(outcome.targets, projectReplaceTarget{version, search, len(matches)})
		}
		if remaining > 0 {
			shown := min(remaining, len(matches))
			line, column := searchLocation(text, matches[0])
			var outline manuscriptOutline
			outline.update(text)
			outcome.groups = append(outcome.groups, projectSearchGroup{
				project: source.project, entry: file.entry, text: text, matches: slices.Clone(matches[:shown]),
				count: len(matches), line: line, column: column, outline: outline,
			})
			remaining -= shown
			outcome.shown += shown
		}
	}
	// Then takes the first 80 matches in tree order, then sorts those matches
	// by filename and position. Same-name groups follow their first result.
	order := collate.New(language.Japanese)
	slices.SortStableFunc(outcome.groups[firstGroup:], func(a, b projectSearchGroup) int {
		if n := order.CompareString(a.entry.Name, b.entry.Name); n != 0 {
			return n
		}
		if n := cmp.Compare(a.line, b.line); n != 0 {
			return n
		}
		return cmp.Compare(a.column, b.column)
	})
}

func projectScopeName(p *document.Project) string {
	if p.Path == p.LibraryRoot {
		return "ライブラリ直下"
	}
	return p.Name
}

func (a *application) jumpToProjectMatch(group projectSearchGroup, match document.Match) {
	if a.navigationDisabled() {
		return
	}
	a.openPath(group.entry.Path, func(tab *manuscriptTab) {
		if tab != nil {
			if a.projectSearch.scope == searchLibrary && a.project != group.project {
				a.setProject(group.project)
			}
			text := tab.editor.Text()
			if text == group.text || text.String() == group.text.String() {
				tab.editor.SelectMatch(match)
				return
			}
			a.status = "原稿が変更されたため、検索結果を更新します"
		}
		a.projectSearch.invalidateDisk()
	})
}

func (a *application) projectSearchResults(c *ui.Context, result projectSearchOutcome, scope searchScope, query string, running, disabled bool) {
	if result.err != nil {
		return
	}
	if len(result.groups) == 0 {
		message := "検索語句を入力"
		if query != "" {
			message = "プロジェクト内に一致がありません"
			if running {
				message = "検索中"
			}
		}
		ui.Text(c, message).FontSize(12).TextColor(c.Theme().TextMuted).Padding(10, 14)
		return
	}
	ui.Column(c).Padding(0, 6, 12).Gap(8).Children(func() {
		for _, group := range result.groups {
			key := c.Key(group.entry.Path)
			ui.Column(key).Gap(1).Children(func() {
				name := group.entry.Name
				if scope == searchLibrary {
					name = projectScopeName(group.project) + " › " + name
				}
				searchResultHeader(key, name, group.count, group.entry.Path)
				if group.propertyExcerpt != "" {
					a.propertySearchResultRow(key, group, disabled)
				}
				for i, match := range group.matches {
					searchResultRow(key.Key(i), group.text, match, &group.outline, group.entry.Path, disabled, func() {
						a.jumpToProjectMatch(group, match)
					})
				}
			})
		}
		if result.total > result.shown {
			searchLimitNotice(c, result.shown)
		}
	})
}

func (a *application) propertySearchResultRow(c *ui.Context, group projectSearchGroup, disabled bool) {
	button := panelButton(c.Key("property match"), "1行 1列", 0, 45, disabled).FillWidth().
		Column().AlignItems(ui.Stretch).Justify(ui.Center).Gap(4).Padding(0, 8, 0, 14).Radius(5).
		Description(group.propertyExcerpt).Tooltip(group.entry.Path)
	if button.Hovered() {
		button.Background(panelTheme(c).strong)
	}
	button.Children(func() {
		ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "本文").FontSize(10).TextColor(panelTheme(c).faint).Role(ui.RoleNone)
			ui.Text(c, "1行 1列").FontSize(10).TextColor(panelTheme(c).faint).Role(ui.RoleNone)
		})
		ui.Text(c, group.propertyExcerpt).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
	}).OnClick(func() {
		a.jumpToProjectMatch(group, document.Match{})
	})
}

func (a *application) searchCurrentProperties(tab *manuscriptTab, query string) projectSearchOutcome {
	if tab == nil || tab.file.Path == "" {
		return projectSearchOutcome{}
	}
	source := projectSearchSource{project: a.project, files: []projectSearchFile{{
		entry: document.ProjectEntry{Path: tab.file.Path, Name: tab.name()}, file: tab.file, text: tab.editor.Text(),
	}}}
	var outcome projectSearchOutcome
	source.search(projectSearchRequest{scope: searchDocument, query: query, options: a.searchOptions}, nil, &outcome)
	return outcome
}
