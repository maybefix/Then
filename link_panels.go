package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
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
				a.syncEditorLinks()
				if a.panels.connections.status == panelOpen || a.panels.scene.status == panelOpen {
					a.bumpPanels()
				}
			}
			a.updateLinkIndex()
		})
	}()
}

func (a *application) connectionsPanelView(disabled bool) {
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
	ui.ScrollView().Key("connections").Style(style.Grow(1), style.MinHeight(0)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:connections")).Children(func() {
		ui.Column().Style(style.Padding(4, 10, 12), style.Gap(10)).Children(func() {
			if file.Note {
				var manuscripts, notes []document.Backlink
				for _, row := range cache.rows {
					if row.File.Note {
						notes = append(notes, row)
					} else {
						manuscripts = append(manuscripts, row)
					}
				}
				a.connectionSection("原稿に登場", manuscripts, disabled)
				a.connectionSection("リンク元", notes, disabled)
				a.sourceIdeaPosts(file.Path, disabled)
			} else {
				a.connectionSection("リンク元", cache.rows, disabled)
			}
		})
	})
}

func (a *application) connectionSection(title string, rows []document.Backlink, disabled bool) {
	count := 0
	for _, row := range rows {
		if len(row.Places) > 0 {
			count++
		}
	}
	ui.Column().Key(title).Style(style.Gap(3)).Label(title).Role(ui.RoleGroup).Children(func() {
		linkSectionHeading(title, count, nil)
		for _, row := range rows {
			decided, undecided := connectionSummary(row)
			summary, ink := decided+undecided, panelTheme().secondary
			if len(row.Places) == 0 {
				ink = panelTheme().faint
			}
			button := panelButton(row.File.Name, 0, 43, disabled).Key(row.File.Path).
				Style(style.Width(style.Fill), style.Padding(0, 7), style.Justify(style.Start), style.Gap(7), style.Radius(5), style.Hover(style.Background(panelTheme().strong))).
				Description(summary).Tooltip(row.File.Relative)
			button.Children(func() {
				panelIcon("file", 14, ink)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(row.File.Name).Style(style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.TextColor(ink)).Role(ui.RoleNone)
					if decided != "" && undecided != "" {
						ui.RichText(func() {
							ui.Text(decided).Style(style.TextColor(ink))
							ui.Text(undecided).Style(style.TextColor(panelTheme().faint))
						}).
							Style(style.FontSize(11), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Role(ui.RoleNone)
					} else {
						ui.Text(summary).Style(style.FontSize(11), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.TextColor(ink)).Role(ui.RoleNone)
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

func linkSectionHeading(title string, count int, action func()) {
	ui.Row().Style(style.Gap(5), style.Height(26), style.Align(style.Center)).Children(func() {
		colors := panelTheme()
		ui.Text(title).Style(style.FontSize(11), style.FontWeight(600), style.LetterSpacing(.55), style.TextColor(colors.secondary), style.Padding(0, 2)).Role(ui.RoleHeading)
		ui.Text(fmt.Sprint(count)).Style(style.FontSize(10), style.TextColor(colors.faint), style.NoShrink(true))
		ui.Box().Style(style.Grow(1))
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

func (a *application) sceneMaterialsView(tab *manuscriptTab, disabled bool) {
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
	colors := panelTheme()
	dragOver := ui.NewSignal(false)
	section := ui.Column().Key("materials").Style(style.Gap(3), style.Dynamic(func() style.Attr {
		if dragOver.Get() {
			return style.Of(style.Background(colors.strong), style.Radius(5))
		}
		return style.Of()
	})).Label("素材").Role(ui.RoleGroup)
	if !disabled && len(notes) > 0 {
		section.OnDragOver(func(drag treeDrag, over bool) {
			dragOver.Set(over && a.acceptsMaterialDrop(drag, notes))
		})
		section.OnDrop(func(drag treeDrag, _ ui.Point) {
			dragOver.Set(false)
			if a.acceptsMaterialDrop(drag, notes) {
				paths := drag.paths
				if len(paths) == 0 {
					paths = []string{drag.path}
				}
				a.addSceneMaterials(tab, paths...)
			}
		})
	}
	section.Children(func() {
		linkSectionHeading("素材", len(list.rows), func() {
			if list.writable() {
				panelIconButton("plus", "素材を追加", 23, 23, 4, disabled || len(notes) == 0 && !p.open, p.open).
					Key("add material").Expanded(p.open).KeepFocus().OnClick(func() {
					if p.open {
						*p = materialPicker{}
					} else {
						*p = materialPicker{open: true, focus: true}
					}
					a.bumpPanels()
				})
			}
		})
		if p.open {
			a.materialPickerView(tab, notes, disabled)
		}
		for at, item := range list.rows {
			label := item.text
			if item.link.Target != "" {
				label = item.link.Target
			}
			candidates := index.Candidates(item.link)
			ui.Row().Key(at).Style(style.Gap(4), style.Height(27), style.Align(style.Center)).Children(func() {
				btnStyle := []style.Attr{
					style.Grow(1), style.MinWidth(0), style.Padding(0, 5), style.Gap(6), style.Justify(style.Start), style.Radius(5),
				}
				if len(candidates) > 0 {
					btnStyle = append(btnStyle, style.Hover(style.Background(colors.strong)))
				}
				button := panelButton(label, 0, 27, disabled || len(candidates) == 0).Key("open").Style(btnStyle...)
				ink := style.Palette.Text
				if len(candidates) == 0 {
					ink = colors.secondary
				}
				button.Children(func() {
					if item.link.Target != "" {
						panelIcon("file", 14, ink)
					}
					ui.Text(label).Style(style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.TextColor(ink)).Role(ui.RoleNone)
				}).OnClick(func() {
					a.activateMaterialLink(tab, at, item, list.writable(), candidates)
				})
				if list.writable() {
					panelIconButton("close", "「"+label+"」を素材から外す", 23, 23, 4, disabled, false).Key("remove").
						OnClick(func() { a.editSceneMaterial(tab, at, item.text, "") })
				}
			})
		}
	})
}

func (a *application) materialPickerView(tab *manuscriptTab, notes []document.LinkNote, disabled bool) {
	p := &a.scenePane.picker
	colors := panelTheme()
	activeSig := ui.NewSignal(p.active)
	querySig := bindField(&p.query, func() {
		p.active = 0
		activeSig.Set(0)
	})
	closePicker := func() {
		if !p.open {
			return
		}
		*p = materialPicker{}
		a.bumpPanels()
	}
	choose := func(note document.LinkNote) {
		a.addSceneMaterials(tab, note.Path)
		closePicker()
	}
	box := ui.Column().Key("material picker").
		Style(style.Padding(5), style.Gap(4), style.BorderWidth(1), style.BorderColor(colors.border), style.Radius(5)).
		OnFocusLeave(closePicker)
	box.Children(func() {
		field := ui.TextInputBase(querySig)
		field.Placeholder("ノートの名前")
		field.OnSubmit(func() {
			shown := document.FilterLinkNotes(notes, p.query)
			if len(shown) > 0 {
				idx := min(p.active, len(shown)-1)
				choose(shown[idx])
			}
		})
		field.Key("query").Label("ノートの名前").
			Style(style.Height(27), style.Padding(3, 6), style.FontSize(12), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(colors.border), style.Radius(4)).
			Disabled(disabled).
			OnShortcut(0, ui.KeyEscape, closePicker).
			OnShortcut(0, ui.KeyDown, func() {
				shown := document.FilterLinkNotes(notes, p.query)
				if len(shown) > 0 {
					p.active = min(p.active+1, len(shown)-1)
					activeSig.Set(p.active)
				}
			}).
			OnShortcut(0, ui.KeyUp, func() {
				shown := document.FilterLinkNotes(notes, p.query)
				if len(shown) > 0 {
					p.active = max(p.active-1, 0)
					activeSig.Set(p.active)
				}
			})
		if p.focus {
			p.focus = false
			field.AutoFocus()
		}
		ui.Dynamic(func() {
			q := querySig.Get()
			act := activeSig.Get()
			shown := document.FilterLinkNotes(notes, q)
			if len(shown) == 0 {
				ui.Text("該当するノートがありません").Style(style.FontSize(11), style.TextColor(colors.secondary), style.Padding(5, 3))
				return
			}
			act = min(act, len(shown)-1)
			p.active = act
			ui.ScrollView().Key("notes").Style(style.Height(float32(min(6, len(shown))*25))).ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:material-picker")).Children(func() {
				ui.Column().Children(func() {
					for i, note := range shown {
						btnStyle := []style.Attr{
							style.Width(style.Fill), style.Justify(style.Start), style.Padding(0, 5), style.Gap(5), style.Radius(4),
							style.Hover(style.Background(colors.strong)),
						}
						if i == act {
							btnStyle = append(btnStyle, style.Background(colors.strong))
						}
						button := panelButton(note.Name, 0, 25, disabled).Key(note.Path).Role(ui.RoleOption).AccessSelected(i == act).
							Style(btnStyle...)
						button.Children(func() {
							panelIcon("file", 13, colors.secondary)
							ui.Text(note.Name).Style(style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Role(ui.RoleNone)
						}).OnClick(func() { choose(note) })
					}
				})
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
		a.bumpModals()
	}
}

func (a *application) materialLinkDialog() {
	c := ui.Current()
	d := &a.linkChoice
	if !d.open {
		return
	}
	colors := portalColors()
	closeDialog := func() {
		*d = materialLinkChoice{}
		a.bumpModals()
	}
	openSig := bindDialogOpen(&d.open, closeDialog)
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Hex("#000000").Alpha(.32)))
		panel.Key("material link destination").Label("リンクの行き先").Style(
			style.Width(440),
			style.MaxWidth(func() float32 { return c.Size().Get().Width - 32 }),
			style.MaxHeight(func() float32 { return c.Size().Get().Height - 32 }),
			style.Background(colors.band),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Radius(10), style.Overflow(style.Clip),
		)
		ui.Column().Style(style.Padding(14), style.Gap(10), style.MinHeight(0)).Children(func() {
			ui.Text("リンクの行き先").Style(style.FontSize(15), style.FontWeight(650)).Role(ui.RoleHeading)
			ui.Text("[[" + d.target + "]]").Style(style.FontSize(13))
			ui.ScrollView().Key("choices").Style(style.MinHeight(0), style.Height(float32(min(6, len(d.files))*71))).ScrollbarAxes(false, true).TrackScroll(a.scrollState("modal:link-choices")).Children(func() {
				ui.Column().Style(style.Gap(3)).Children(func() {
					for _, file := range d.files {
						name := a.links.index.ShortestName(file.Path)
						canRepair := d.repair != nil && document.CanWriteNameLink(name) &&
							a.links.index.CandidateCount(document.Link{Target: name}) == 1
						if name == "" {
							name = file.Path
						}
						repair := d.repair
						a.materialDestinationButton("「"+name+"」を開く", file.Relative, func() {
							closeDialog()
							a.openLinkFile(file, nil)
						}).Key("open:" + file.Path)
						if canRepair {
							a.materialDestinationButton("リンクを「"+name+"」に直して開く", "", func() {
								closeDialog()
								repair(file, name)
							}).Key("repair:" + file.Path)
						}
					}
				})
			})
			homeButton("キャンセル", 30, 12, false).OnClick(closeDialog)
		})
	})
}

func (a *application) materialDestinationButton(label, detail string, activate func()) ui.Element {
	colors := panelTheme()
	button := panelButton(label, 0, 32, false).
		Style(style.Width(style.Fill), style.Padding(0, 7), style.Justify(style.Start), style.Radius(5), style.BorderWidth(1), style.BorderColor(colors.border), style.Hover(style.Background(colors.strong))).
		Description(detail)
	button.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Role(ui.RoleNone)
	}).OnClick(activate)
	return button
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
