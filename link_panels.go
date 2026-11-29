package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/properties"
)

type linkPanelState struct {
	index          *document.LinkIndex
	requestProject *document.Project
	loading        bool
	refresh        bool
	includeOpen    bool
	connections    struct {
		index *document.LinkIndex
		file  string
		rows  []document.Backlink
	}
}

// Keep one scan in flight. A completed scan for an old work cannot replace
// the new work's index. Typing is sampled only when a tree or focus refresh
// asks for the current content of open tabs.
func (a *application) updateLinkIndex() {
	s := &a.links
	if s.requestProject != a.project {
		if s.requestProject == nil || a.project == nil || !samePath(s.requestProject.Path, a.project.Path) {
			s.index = nil
			a.linkChoice = materialLinkChoice{}
		}
		s.requestProject, s.refresh, s.includeOpen = a.project, true, true
	}
	if a.project == nil || s.loading || !s.refresh || a.postFileResult == nil {
		return
	}
	project, previous := a.project, s.index
	var open map[string]string
	if s.includeOpen {
		open = make(map[string]string)
		for _, tab := range a.tabs {
			if tab.file.Path != "" && within(tab.file.Path, project.Path) && tab.editor.Dirty() {
				open[tab.file.Path] = tab.file.Contents(tab.editor.Text().String())
			}
		}
	}
	s.loading, s.refresh, s.includeOpen = true, false, false
	go func() {
		index, err := document.ReadLinkIndex(project.Path, previous, open)
		a.postFileResult(func() {
			s.loading = false
			if a.project == project && err == nil && !s.refresh {
				s.index = index
			}
			a.updateLinkIndex()
		})
	}()
}

func (a *application) connectionsPanelView(c *ui.Context, disabled bool) {
	index, tab := a.links.index, a.propertyTab()
	if tab == nil {
		return
	}
	file, ok := index.File(tab.file.Path)
	if !ok || !file.Text {
		return
	}
	cache := &a.links.connections
	if cache.index != index || cache.file != file.Path {
		cache.index, cache.file, cache.rows = index, file.Path, index.Backlinks(file.Path)
	}
	ui.Scroll(c.Key("connections")).Grow(1).MinHeight(0).ScrollbarAxes(false, true).Children(func() {
		ui.Column(c).Padding(4, 10, 12).Gap(10).Children(func() {
			if file.Note {
				var manuscripts, notes []document.Backlink
				for _, row := range cache.rows {
					if row.File.Note {
						notes = append(notes, row)
					} else {
						manuscripts = append(manuscripts, row)
					}
				}
				a.connectionSection(c.Key("manuscripts"), "原稿に登場", manuscripts, disabled)
				a.connectionSection(c.Key("notes"), "リンク元", notes, disabled)
				a.sourceIdeaPosts(c.Key("source posts"), file.Path, disabled)
			} else {
				a.connectionSection(c.Key("sources"), "リンク元", cache.rows, disabled)
			}
		})
	})
}

func (a *application) connectionSection(c *ui.Context, title string, rows []document.Backlink, disabled bool) {
	count := 0
	for _, row := range rows {
		if len(row.Places) > 0 {
			count++
		}
	}
	ui.Column(c).Gap(3).Label(title).Role(ui.RoleGroup).Children(func() {
		linkSectionHeading(c, title, count, nil)
		for _, row := range rows {
			decided, undecided := connectionSummary(row)
			summary, ink := decided+undecided, panelTheme(c).secondary
			if len(row.Places) == 0 {
				ink = panelTheme(c).faint
			}
			button := panelButton(c.Key(row.File.Path), row.File.Name, 0, 43, disabled).
				FillWidth().Padding(0, 7).Justify(ui.Start).Gap(7).Radius(5).Description(summary).Tooltip(row.File.Relative)
			if button.Hovered() {
				button.Background(panelTheme(c).strong)
			}
			button.Children(func() {
				panelIcon(c, "file", 14, ink)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, row.File.Name).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).TextColor(ink).Role(ui.RoleNone)
					if decided != "" && undecided != "" {
						ui.RichText(c, ui.Span{Text: decided, Color: ink},
							ui.Span{Text: undecided, Color: panelTheme(c).faint}).
							FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
					} else {
						ui.Text(c, summary).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).TextColor(ink).Role(ui.RoleNone)
					}
				})
			}).OnClick(func() { a.openLinkFile(row.File, nil) })
		}
	})
}

func connectionSummary(row document.Backlink) (decided, undecided string) {
	var mention string
	if row.UndecidedMentions > 0 {
		mention = fmt.Sprintf("「%s」%dか所", row.MentionName, row.UndecidedMentions)
	}
	if len(row.Places) == 0 {
		var labels []string
		for _, name := range row.Undecided {
			labels = append(labels, "[["+name+"]]")
		}
		if mention != "" {
			labels = append(labels, mention)
		}
		return "", strings.Join(labels, " ")
	}
	var labels []string
	for _, item := range row.Places {
		label := "本文"
		switch item.Place.Kind {
		case "comment":
			label = "コメント"
		case "property":
			label = labelOrKey(item.Place.Key)
			if label == "" {
				label = "プロパティ"
			}
			if item.Count == 1 {
				labels = append(labels, label)
				continue
			}
		}
		labels = append(labels, fmt.Sprintf("%s %dか所", label, item.Count))
	}
	if mention != "" {
		undecided = " · " + mention
	}
	return strings.Join(labels, " · "), undecided
}

func linkSectionHeading(c *ui.Context, title string, count int, action func()) {
	ui.Row(c).Gap(5).Height(26).AlignItems(ui.Center).Children(func() {
		colors := panelTheme(c)
		ui.Text(c, title).FontSize(11).FontWeight(600).LetterSpacing(.55).TextColor(colors.secondary).Padding(0, 2).Role(ui.RoleHeading)
		ui.Text(c, fmt.Sprint(count)).FontSize(10).TextColor(colors.faint).Shrink(0)
		ui.Box(c).Grow(1)
		if action != nil {
			action()
		}
	})
}

func (a *application) openLinkFile(file document.LinkFile, after func()) {
	if a.navigationDisabled() || a.modalOpen() {
		return
	}
	if file.Text {
		a.openPath(file.Path, func(tab *manuscriptTab) {
			if tab != nil && after != nil {
				after()
			}
		})
	} else {
		a.openTreeReference(file.Path)
		if after != nil {
			after()
		}
	}
}

type materialItem struct {
	text string
	link document.Link
}

type sceneMaterials struct {
	rows  []materialItem
	state string // missing, list, readonly, error
}

func readSceneMaterials(metadata string) sceneMaterials {
	sheet := properties.Read(metadata, nil)
	if len(sheet.Errors) > 0 {
		return sceneMaterials{state: "error"}
	}
	for _, row := range sheet.Rows {
		if row.Key != "materials" {
			continue
		}
		list := sceneMaterials{state: "list"}
		var texts []string
		switch {
		case row.ReadOnly == "" && row.Value.IsNull():
		case row.ReadOnly == "" && row.Value.Kind == properties.Items:
			texts = row.Value.List
		case row.ReadOnly == "" && row.Type == properties.Text:
			texts = []string{row.Value.Text}
		default:
			list.state = "readonly"
			for line := range strings.SplitSeq(row.Raw, "\n") {
				for _, link := range document.LinksInLine(strings.TrimSuffix(line, "\r"), true) {
					if !link.Path {
						list.rows = append(list.rows, materialItem{line[link.FullFrom:link.FullTo], link})
					}
				}
			}
		}
		for _, text := range texts {
			link, _ := document.MaterialLink(text)
			list.rows = append(list.rows, materialItem{text, link})
		}
		return list
	}
	return sceneMaterials{state: "missing"}
}

func (m sceneMaterials) writable() bool { return m.state == "missing" || m.state == "list" }

func (m sceneMaterials) texts() []string {
	texts := make([]string, 0, len(m.rows)+1)
	for _, row := range m.rows {
		texts = append(texts, row.text)
	}
	return texts
}

func (a *application) writeMaterials(tab *manuscriptTab, metadata string, list sceneMaterials, texts []string) {
	var next string
	var err error
	if list.state == "missing" {
		next, err = properties.Add(metadata, "materials", properties.List, properties.ListValue(texts))
	} else {
		next, err = properties.SetValue(metadata, "materials", properties.List, properties.ListValue(texts), nil)
	}
	a.writeMetadata(tab, next, err)
}

func availableMaterialNotes(index *document.LinkIndex, list sceneMaterials) []document.LinkNote {
	added := make(map[string]bool)
	for _, item := range list.rows {
		if item.link.Target != "" {
			for _, file := range index.Candidates(item.link) {
				added[file.Path] = true
			}
		}
	}
	var notes []document.LinkNote
	for _, note := range index.NoteNames() {
		if document.CanWriteNameLink(note.Name) && !added[note.Path] {
			notes = append(notes, note)
		}
	}
	return notes
}

// addSceneMaterials adds the notes at paths, in that order, with one write
// (Tauri's addMaterials): a note already in the list, a name a link cannot
// hold and a path that is no note are left out.
func (a *application) addSceneMaterials(tab *manuscriptTab, paths ...string) {
	if tab != a.propertyTab() {
		return
	}
	metadata, _ := tab.file.Metadata()
	list := readSceneMaterials(metadata)
	if !list.writable() {
		return
	}
	notes := availableMaterialNotes(a.links.index, list)
	texts, added := list.texts(), make(map[string]bool)
	for _, path := range paths {
		for _, note := range notes {
			if samePath(note.Path, path) && !added[note.Name] {
				added[note.Name] = true
				texts = append(texts, "[["+note.Name+"]]")
			}
		}
	}
	if len(added) > 0 {
		a.writeMaterials(tab, metadata, list, texts)
	}
}

// acceptsMaterialDrop is Tauri's dragState.notes: every entry dragged is a
// note of this work. Go also wants one of them still missing from the list.
func (a *application) acceptsMaterialDrop(drag treeDrag, notes []document.LinkNote) bool {
	paths := drag.paths
	if len(paths) == 0 {
		paths = []string{drag.path}
	}
	note := func(path string) bool {
		file, ok := a.links.index.File(path)
		return ok && file.Note
	}
	available := func(path string) bool {
		return slices.ContainsFunc(notes, func(note document.LinkNote) bool { return samePath(path, note.Path) })
	}
	return !drag.folder && !slices.ContainsFunc(paths, func(path string) bool { return !note(path) }) &&
		slices.ContainsFunc(paths, available)
}

func (a *application) editSceneMaterial(tab *manuscriptTab, at int, expected, target string) {
	if tab != a.propertyTab() {
		return
	}
	metadata, _ := tab.file.Metadata()
	list := readSceneMaterials(metadata)
	if list.state != "list" || at >= len(list.rows) || list.rows[at].text != expected {
		return
	}
	texts := list.texts()
	if target == "" {
		texts = slices.Delete(texts, at, at+1)
	} else if link := list.rows[at].link; link.Target != "" {
		texts[at] = expected[:link.From] + target + expected[link.To:]
	}
	a.writeMaterials(tab, metadata, list, texts)
}

type materialPicker struct {
	open, focus, within bool
	query               string
	active              int
}

func (a *application) sceneMaterialsView(c *ui.Context, tab *manuscriptTab, disabled bool) {
	metadata, _ := tab.file.Metadata()
	list := readSceneMaterials(metadata)
	p := &a.scenePane.picker
	if list.state == "error" {
		*p = materialPicker{}
		return
	}
	index := a.links.index
	var notes []document.LinkNote
	if list.writable() {
		notes = availableMaterialNotes(index, list)
	} else {
		*p = materialPicker{}
	}
	colors := panelTheme(c)
	section := ui.Column(c).Gap(3).Label("素材").Role(ui.RoleGroup)
	if !disabled && len(notes) > 0 {
		if drag, ok := ui.DragOver[treeDrag](section); ok && a.acceptsMaterialDrop(drag, notes) {
			section.Background(colors.strong).Radius(5)
		}
		if drag, ok := ui.Drop[treeDrag](section); ok && a.acceptsMaterialDrop(drag, notes) {
			paths := drag.paths
			if len(paths) == 0 {
				paths = []string{drag.path}
			}
			a.addSceneMaterials(tab, paths...)
		}
	}
	section.Children(func() {
		linkSectionHeading(c, "素材", len(list.rows), func() {
			if list.writable() {
				panelIconButton(c.Key("add"), "plus", "素材を追加", 23, 23, 4, disabled || len(notes) == 0 && !p.open, p.open).
					Expanded(p.open).KeepFocus().OnClick(func() {
					if p.open {
						*p = materialPicker{}
					} else {
						*p = materialPicker{open: true, focus: true}
					}
				})
			}
		})
		if p.open {
			a.materialPickerView(c.Key(p), tab, notes, disabled)
		}
		for at, item := range list.rows {
			label := item.text
			if item.link.Target != "" {
				label = item.link.Target
			}
			candidates := index.Candidates(item.link)
			row := c.Key(at)
			ui.Row(row).Gap(4).Height(27).AlignItems(ui.Center).Children(func() {
				button := panelButton(row, label, 0, 27, disabled || len(candidates) == 0).
					Grow(1).MinWidth(0).Padding(0, 5).Gap(6).Justify(ui.Start).Radius(5)
				if button.Hovered() && len(candidates) > 0 {
					button.Background(colors.strong)
				}
				ink := c.Theme().Text
				if len(candidates) == 0 {
					ink = colors.secondary
				}
				button.Children(func() {
					if item.link.Target != "" {
						panelIcon(c, "file", 14, ink)
					}
					ui.Text(c, label).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone).TextColor(ink)
				}).OnClick(func() {
					a.activateMaterialLink(tab, at, item, list.writable(), candidates)
				})
				if list.writable() {
					panelIconButton(row.Key("remove"), "close", "「"+label+"」を素材から外す", 23, 23, 4, disabled, false).
						OnClick(func() { a.editSceneMaterial(tab, at, item.text, "") })
				}
			})
		}
	})
}

func (a *application) materialPickerView(c *ui.Context, tab *manuscriptTab, notes []document.LinkNote, disabled bool) {
	p := &a.scenePane.picker
	t, colors := c.Theme(), panelTheme(c)
	box := ui.Column(c).Padding(5).Gap(4).Border(1, colors.border).Radius(5)
	focused := box.FocusWithin()
	if !p.focus && p.within && !focused {
		*p = materialPicker{}
		return
	}
	p.within = p.within || focused
	box.Children(func() {
		before := p.query
		field := ui.TextInputBase(c.Key("query"), &p.query).Label("ノートの名前").Placeholder("ノートの名前").
			Height(27).Padding(3, 6).FontSize(12).Background(t.Background).Border(1, colors.border).Radius(4).Disabled(disabled)
		if p.focus {
			p.focus = false
			field.Focus()
		}
		if before != p.query {
			p.active = 0
		}
		shown := document.FilterLinkNotes(notes, p.query)
		closePicker := func() { *p = materialPicker{} }
		field.OnShortcut(0, ui.KeyEscape, closePicker)
		if len(shown) == 0 {
			ui.Text(c, "該当するノートがありません").FontSize(11).TextColor(colors.secondary).Padding(5, 3)
			return
		}
		p.active = min(p.active, len(shown)-1)
		field.OnShortcut(0, ui.KeyDown, func() { p.active = min(p.active+1, len(shown)-1) })
		field.OnShortcut(0, ui.KeyUp, func() { p.active = max(p.active-1, 0) })
		choose := func(note document.LinkNote) {
			a.addSceneMaterials(tab, note.Path)
			closePicker()
		}
		if field.Submitted() {
			choose(shown[p.active])
			return
		}
		ui.Scroll(c.Key("notes")).Height(float32(min(6, len(shown))*25)).ScrollbarAxes(false, true).Children(func() {
			ui.Column(c).Children(func() {
				for i, note := range shown {
					button := panelButton(c.Key(note.Path), note.Name, 0, 25, disabled).Role(ui.RoleOption).Selected(i == p.active).
						FillWidth().Justify(ui.Start).Padding(0, 5).Gap(5).Radius(4)
					if button.Hovered() || i == p.active {
						button.Background(colors.strong)
					}
					button.Children(func() {
						panelIcon(c, "file", 13, colors.secondary)
						ui.Text(c, note.Name).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
					}).OnClick(func() { choose(note) })
				}
			})
		})
	})
}

type materialLinkChoice struct {
	open   bool
	target string
	files  []document.LinkFile
	repair func(document.LinkFile, string)
}

func (a *application) activateMaterialLink(tab *manuscriptTab, at int, item materialItem, writable bool, files []document.LinkFile) {
	var repair func(document.LinkFile, string)
	if writable {
		repair = func(file document.LinkFile, name string) { a.repairMaterialLink(tab, at, item, file, name) }
	}
	a.chooseLinkDestination(item.link.Target, files, repair)
}

func (a *application) chooseLinkDestination(target string, files []document.LinkFile, repair func(document.LinkFile, string)) {
	switch len(files) {
	case 0:
	case 1:
		a.openLinkFile(files[0], nil)
	default:
		a.linkChoice = materialLinkChoice{true, target, files, repair}
	}
}

func (a *application) materialLinkDialog(c *ui.Context) {
	d := &a.linkChoice
	if !d.open {
		return
	}
	width, height := c.Size()
	t, colors := c.Theme(), portalColors(c)
	open := true
	ui.DialogBase(c.Key("material link destination"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label("リンクの行き先").Width(440).MaxWidth(width-32).MaxHeight(height-32).
			Background(colors.band).Border(1, t.Border).Radius(10).Clip()
		ui.Column(c).Padding(14).Gap(10).MinHeight(0).Children(func() {
			ui.Text(c, "リンクの行き先").FontSize(15).FontWeight(650).Role(ui.RoleHeading)
			ui.Text(c, "[["+d.target+"]]").FontSize(13)
			ui.Scroll(c.Key("choices")).MinHeight(0).Height(float32(min(6, len(d.files))*71)).ScrollbarAxes(false, true).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					for _, file := range d.files {
						name := a.links.index.ShortestName(file.Path)
						canRepair := d.repair != nil && document.CanWriteNameLink(name) &&
							a.links.index.CandidateCount(document.Link{Target: name}) == 1
						if name == "" {
							name = file.Path
						}
						key := c.Key(file.Path)
						a.materialDestinationButton(key, "「"+name+"」を開く", file.Relative, func() {
							d.open = false
							a.openLinkFile(file, nil)
						})
						if canRepair {
							a.materialDestinationButton(c.Key([2]string{file.Path, "fix"}), "リンクを「"+name+"」に直して開く", "", func() {
								d.open = false
								d.repair(file, name)
							})
						}
					}
				})
			})
			homeButton(c, "キャンセル", 30, 12, false).OnClick(func() { d.open = false })
		})
	})
	if !open {
		*d = materialLinkChoice{}
	}
}

func (a *application) materialDestinationButton(c *ui.Context, label, detail string, activate func()) {
	colors := panelTheme(c)
	button := panelButton(c, label, 0, 32, false).FillWidth().Padding(0, 7).Justify(ui.Start).
		Radius(5).Border(1, colors.border).Description(detail)
	if button.Hovered() {
		button.Background(colors.strong)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
	}).OnClick(activate)
}

func (a *application) repairMaterialLink(tab *manuscriptTab, at int, item materialItem, file document.LinkFile, name string) {
	metadata, _ := tab.file.Metadata()
	path := tab.file.Path
	before := tab.file.Contents(tab.editor.Text().String())
	a.editSceneMaterial(tab, at, item.text, name)
	if next, _ := tab.file.Metadata(); next == metadata {
		a.openLinkFile(file, nil)
		return
	}
	a.saveLinkEdit(tab, false, func() {
		a.busy = false
		after := tab.file.Contents(tab.editor.Text().String())
		a.openLinkFile(file, func() {
			a.showToastAction("リンクを「"+name+"」に直しました", "元に戻す", func() {
				a.undoMaterialLink(path, metadata, before, after, item.link.Target)
			})
		})
	})
}

// undoMaterialLink is Tauri's undoFix for a material item: an open tab of the
// file gets its front matter back while it still reads as fixed; a closed one
// is written back from disk with the hash read (undoLinkOnDisk).
func (a *application) undoMaterialLink(path, metadata, before, after, target string) {
	if a.busy {
		return
	}
	for _, tab := range a.tabs {
		if !samePath(tab.file.Path, path) {
			continue
		}
		if tab.save.conflict || tab.file.Contents(tab.editor.Text().String()) != after {
			a.showToast(linkUndoChanged)
			return
		}
		a.setTabMetadata(tab, metadata)
		a.showToast("リンクを「" + target + "」に戻しました")
		return
	}
	a.undoLinkOnDisk(path, before, after, target)
}

func (a *application) saveLinkEdit(tab *manuscriptTab, preserveLineEndings bool, done func()) {
	a.busy = true
	save := func() {
		if tab.save.conflict || !tab.editor.Dirty() || a.postFileResult == nil {
			done()
			return
		}
		if preserveLineEndings {
			tab.file = tab.file.PreserveBodyLineEndings(tab.editor.Text().String())
		}
		tab.save.afterAutosave = done
		a.autosave(tab)
	}
	if tab.save.autosaving {
		tab.save.afterAutosave = save
	} else {
		save()
	}
}
