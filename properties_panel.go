package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/properties"
)

// The properties pane (Tauri's PropertiesPanel and PropertiesForm, 6b8766b):
// the front matter of the shown tab as typed rows, or as YAML. Every edit
// replaces only the tab's front matter; the body, its undo history and the
// file's BOM and line endings stay, and the tab's autosave writes it.

type propertyField struct {
	base, text string
	focused    bool
}

type propertySetChoice struct {
	set     properties.Set
	missing int
}

type propertiesState struct {
	tab        *manuscriptTab
	source     bool // the YAML view
	adding     bool
	addName    string
	addActive  int
	addFocused bool
	pending    struct {
		key string
		to  properties.Type
	}
	typeMenu  string
	typeOpen  bool
	setMenu   bool
	setsOpen  bool
	sets      []propertySetChoice
	fields    map[string]*propertyField
	focusKey  string
	sourceDoc map[*manuscriptTab]string // invalid YAML kept per tab (FM-23)
	draft     string
	draftBase string
	draftTab  *manuscriptTab
	history   properties.History[*manuscriptTab]
	types     properties.Settings
	typeScope string
	typesRead bool
}

func (a *application) closePropertyMenus() {
	p := &a.propertiesPane
	p.typeOpen, p.setsOpen, p.typeMenu = false, false, ""
}

// propertyTab is the tab the auxiliary panes show: the active pane's.
func (a *application) propertyTab() *manuscriptTab {
	if a.checkpoints.studio != nil || a.exportStudio != nil || a.home.canvas {
		return nil
	}
	return a.currentEditingTab()
}

// tabMetadata is the shown tab's front matter.
func tabMetadata(tab *manuscriptTab) (string, bool) {
	if tab == nil {
		return "", false
	}
	return tab.file.Metadata()
}

// setTabMetadata is Tauri's updateFrontMatter: the tab's front matter
// becomes metadata. The edit reaches the autosave and the recovery record as
// any edit of the tab does, without touching the body's undo history.
func (a *application) setTabMetadata(tab *manuscriptTab, metadata string) bool {
	if !a.setTabMetadataQuiet(tab, metadata) {
		return false
	}
	a.bumpPanels()
	return true
}

func (a *application) setTabMetadataQuiet(tab *manuscriptTab, metadata string) bool {
	if tab == nil {
		return false
	}
	body := tab.editor.Text().String()
	next := tab.file.WithMetadata(body, metadata)
	if next.Contents(body) == tab.file.Contents(body) {
		return false
	}
	current, _ := tab.file.Metadata()
	a.propertiesPane.history.Record(tab, current)
	tab.file = next
	tab.editor.Rename()
	a.updateTreeTab(tab)
	a.bumpTabs()
	a.bumpStatus()
	return true
}

// writeMetadata applies a form edit, or shows why it cannot be made.
func (a *application) writeMetadata(tab *manuscriptTab, next string, err error) {
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		a.bumpStatus()
		return
	}
	a.setTabMetadata(tab, next)
}

func (a *application) restoreMetadata(tab *manuscriptTab, target string) {
	if tab == nil {
		return
	}
	body := tab.editor.Text().String()
	next := tab.file.WithMetadata(body, target)
	if next.Contents(body) != tab.file.Contents(body) {
		tab.file = next
		tab.editor.Rename()
		a.bumpPanels()
		a.bumpTabs()
		a.bumpStatus()
	}
}

func (a *application) undoProperties(tab *manuscriptTab, redo bool) {
	current, _ := tabMetadata(tab)
	var target string
	var ok bool
	if redo {
		target, ok = a.propertiesPane.history.Redo(tab, current)
	} else {
		target, ok = a.propertiesPane.history.Undo(tab, current)
	}
	if ok {
		a.restoreMetadata(tab, target)
	}
}

// propertyTypeScope is where the types are saved: the open library or work.
func (a *application) propertyTypeScope() string {
	if a.project == nil {
		return ""
	}
	return a.project.Path
}

// propertyTypes is propertyTypeSettings, read again when the scope changes.
func (a *application) propertyTypes() properties.Settings {
	p := &a.propertiesPane
	scope := a.propertyTypeScope()
	if !p.typesRead || p.typeScope != scope {
		p.types, p.typeScope, p.typesRead = properties.Settings{}, scope, true
		if scope != "" {
			if saved, err := document.LibraryPropertyTypes(scope); err == nil {
				for name, t := range saved {
					p.types[name] = properties.Type(t)
				}
			}
		}
	}
	return p.types
}

// rememberPropertyType is rememberPropertyType: kept for this run, and in the
// library's library.json when there is one.
func (a *application) rememberPropertyType(key string, t properties.Type) {
	types := a.propertyTypes()
	types[key] = t
	if scope := a.propertyTypeScope(); scope != "" {
		if saved, err := document.SaveLibraryPropertyType(scope, key, string(t)); err == nil {
			for name, savedType := range saved {
				types[name] = properties.Type(savedType)
			}
		}
	}
}

// propertySets is loadPropertySets: the article set, then every template of
// the work or the profile that has properties.
func (a *application) propertySets() []properties.Set {
	sets := []properties.Set{properties.ArticleSet}
	root := ""
	if a.project != nil {
		root = a.project.Path
	}
	profile := ""
	if a.statePath != "" {
		profile = filepath.Dir(a.statePath)
	}
	for _, template := range document.ListTemplates(root, profile) {
		body, file, err := document.Read(template.Path)
		_ = body
		if err != nil {
			continue
		}
		if metadata, ok := file.Metadata(); ok && strings.TrimSpace(metadata) != "" {
			sets = append(sets, properties.Set{ID: template.ID, Name: template.Name, Metadata: metadata})
		}
	}
	return sets
}

func (p *propertiesState) field(id, value string) *propertyField {
	if p.fields == nil {
		p.fields = map[string]*propertyField{}
	}
	f := p.fields[id]
	if f == nil {
		f = &propertyField{base: value, text: value}
		p.fields[id] = f
	}
	if f.base != value {
		f.base, f.text = value, value
	}
	return f
}

// wireCommitInput runs commit when the input loses the focus or Enter is
// pressed, never mid-composition, as Tauri's CommitInput.
func wireCommitInput(input *ui.TextInputElement, f *propertyField, commit func(string)) {
	tryCommit := func() {
		if input.Composing() {
			return
		}
		if f.text != f.base {
			commit(f.text)
		}
	}
	input.OnSubmit(tryCommit)
	input.OnFocusLeave(tryCommit)
}

func (a *application) propertiesPanelView(disabled bool) {
	c := ui.Current()
	p := &a.propertiesPane
	tab := a.propertyTab()
	if p.tab != tab {
		// Another document: what was half typed for the previous one goes.
		p.tab, p.fields, p.adding, p.pending.key = tab, nil, false, ""
		a.closePropertyMenus()
	}
	t, colors := c.Theme(), panelTheme()
	metadata, has := tabMetadata(tab)
	analysis := properties.Analysis{}
	if strings.TrimSpace(metadata) != "" {
		analysis = properties.Analyze(metadata)
	}
	count := len(analysis.Keys)
	if len(analysis.Errors) > 0 {
		count = properties.Count(metadata)
	}
	noTab := tab == nil || disabled
	pane := ui.Column().Key("properties").Style(s.Grow(1), s.MinHeight(0)).Label(propertiesPanelTitle).Role(ui.RoleGroup)
	if !disabled && tab != nil {
		pane.OnShortcut(ui.Cmd, ui.KeyZ, func() { a.undoProperties(tab, false) })
		pane.OnShortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { a.undoProperties(tab, true) })
		pane.OnShortcut(ui.Ctrl, ui.KeyY, func() { a.undoProperties(tab, true) })
	}
	pane.Children(func() {
		ui.Row().Style(s.Height(32), s.NoShrink(true), s.Gap(6), s.Align(s.Center), s.Padding(4, 10, 0)).Children(func() {
			label := "空"
			if has && count > 0 {
				label = fmt.Sprintf("%d件", count)
			}
			ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			if len(analysis.Errors) > 0 {
				ui.Textf("エラー %d", len(analysis.Errors)).Style(s.FontSize(11), s.TextColor(dangerInk(t.Dark)), s.SingleLine(true))
			}
			ui.Box().Style(s.Grow(1))
			yaml := propertiesActionButton("code", "YAMLで編集", noTab || !has, p.source)
			yaml.OnClick(func() {
				p.source = !p.source
				a.bumpPanels()
			})
			sets := propertiesActionButton("set", "項目のセットを追加", noTab || len(analysis.Errors) > 0, p.setsOpen).Expanded(p.setsOpen)
			sets.OnClick(func() {
				p.setsOpen = !p.setsOpen
				if p.setsOpen {
					p.sets = nil
					for _, set := range a.propertySets() {
						if n := properties.MissingCount(metadata, set, a.propertyTypes()); n >= 0 {
							p.sets = append(p.sets, propertySetChoice{set, n})
						}
					}
				}
				a.bumpPanels()
			})
			setsOpenSig := bindDialogOpen(&p.setsOpen, a.bumpPanels)
			ui.PopoverBase(sets, setsOpenSig, func(popup ui.Element) {
				popup.Key("sets").Style(
					s.MinWidth(180), s.MaxHeight(280), s.Padding(4),
					s.Background(colors.strong), s.BorderWidth(1), s.BorderColor(colors.border), s.Radius(7),
					s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.Hex("#000000").Alpha(.35)}),
				).Role(ui.RoleMenu)
				for _, choice := range p.sets {
					note := "追加済み"
					if choice.missing > 0 {
						note = fmt.Sprintf("+%d", choice.missing)
					}
					item := ui.ButtonBase().Key("set:"+choice.set.ID).Role(ui.RoleMenuItem).Label(choice.set.Name).
						Style(
							s.Direction(s.Horizontal), s.Gap(12), s.Padding(6, 9), buttonRadius(4), s.Width(s.Fill),
							s.Hover(s.Background(colors.sidebar)), s.Focused(s.Background(colors.sidebar)),
						).Disabled(choice.missing == 0)
					set := choice.set
					item.Children(func() {
						ui.Text(set.Name).Style(s.FontSize(13), s.TextColor(colors.secondary), s.SingleLine(true))
						ui.Box().Style(s.Grow(1))
						ui.Text(note).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}).OnClick(func() {
						p.setsOpen = false
						current, _ := tabMetadata(tab)
						next, added, err := properties.AddMissing(current, set, a.propertyTypes())
						a.writeMetadata(tab, next, err)
						for _, entry := range added {
							if entry.Type != "" {
								a.rememberPropertyType(entry.Key, entry.Type)
							}
						}
						a.bumpPanels()
					})
				}
			}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})

			propertiesTextButton("+", "プロパティを追加", noTab || len(analysis.Errors) > 0).OnClick(func() {
				p.source, p.adding, p.addName, p.addActive = false, true, "", 0
				a.bumpPanels()
			})
			propertiesTextButton("×", "プロパティをすべて削除", noTab || !has).OnClick(func() {
				a.confirmClearProperties(tab)
			})
		})
		if tab == nil || !has && !p.adding {
			return
		}
		ui.ScrollView().Key("properties body").Style(s.Grow(1), s.MinHeight(0)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:properties")).Children(func() {
			ui.Column().Style(s.Padding(2, 10, 12), s.Gap(1)).Children(func() {
				switch {
				case p.source:
					a.propertiesSourceView(tab, metadata, disabled)
				case len(analysis.Errors) > 0:
					propertyErrors(analysis.Errors, a.panels.properties.shown.W-20)
					propertiesLink("ソースで修正", disabled).OnClick(func() {
						p.source = true
						a.bumpPanels()
					})
				default:
					a.propertiesFormView(tab, metadata, disabled)
				}
			})
		})
	})
}

func dangerInk(dark bool) s.Color {
	if dark {
		return s.Hex("#ff8a80")
	}
	return s.Hex("#c62828")
}

func propertiesActionButton(icon, label string, disabled, active bool) ui.Element {
	return panelIconButton(icon, label, 24, 24, 5, disabled, active).Key(label)
}

// propertiesTextButton is a header button whose face is a character, as
// Tauri's "+" and "×".
func propertiesTextButton(face, label string, disabled bool) ui.Element {
	colors := panelTheme()
	btnStyle := []s.Attr{buttonRadius(5)}
	if disabled {
		btnStyle = append(btnStyle, s.TextColor(colors.secondary.Alpha(.35)))
	} else {
		btnStyle = append(btnStyle, s.TextColor(colors.secondary), styleHoverPressed(s.Background(colors.strong), s.TextColor(s.Palette.Text)))
	}
	button := panelButton(label, 24, 24, disabled).Key(label).Style(btnStyle...)
	return button.Children(func() {
		ui.Text(face).Style(s.FontSize(14)).Role(ui.RoleNone)
	})
}

func propertiesLink(label string, disabled bool) ui.Element {
	return ui.ButtonBase().Key(label).Role(ui.RoleButton).Label(label).
		Style(s.Padding(0, 4), buttonRadius(4), s.NoShrink(true), s.Hover(s.Background(panelTheme().strong))).
		Disabled(disabled).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.Accent), s.SingleLine(true)).Role(ui.RoleNone)
	})
}

func propertyErrors(errors []properties.Issue, width float32) {
	c := ui.Current()
	t := c.Theme()
	ui.Column().Style(s.Gap(2), s.Grow(0), s.NoShrink(true), s.Justify(s.Start), s.Margin(6, 0, 0)).Children(func() {
		for _, issue := range errors {
			ui.Row().Key(issue).Style(s.Gap(0), s.Align(s.Start), s.NoShrink(true)).Children(func() {
				ui.Textf("%d行目", issue.Line).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted), s.Width(48), s.NoShrink(true))
				ui.Text(issue.Message).Style(s.FontSize(12), s.TextColor(dangerInk(t.Dark)), s.LineHeight(1.5), s.Width(max(0, width-48)))
			})
		}
	})
}

// propertiesSourceView is SourceView: the YAML as text. Valid text is written
// as typed; an invalid draft stays with its tab and is never written.
func (a *application) propertiesSourceView(tab *manuscriptTab, metadata string, disabled bool) {
	p := &a.propertiesPane
	if p.sourceDoc == nil {
		p.sourceDoc = map[*manuscriptTab]string{}
	}
	// Another document, or the front matter changed from elsewhere (the
	// form, undo): follow it unless an invalid draft of this tab is kept.
	if p.draftTab != tab || p.draftBase != metadata {
		p.draft, p.draftTab, p.draftBase = document.Normalize(metadata), tab, metadata
		if kept, ok := p.sourceDoc[tab]; ok {
			p.draft = kept
		}
	}
	analyze := func(text string) []properties.Issue {
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return properties.Analyze(text).Errors
	}
	errorsSig := ui.NewSignalFunc(analyze(p.draft), slices.Equal[[]properties.Issue])
	var area *ui.TextAreaElement
	draftSig := bindField(&p.draft, func() {
		if area != nil && area.Composing() {
			return
		}
		errs := analyze(p.draft)
		errorsSig.Set(errs)
		if properties.Valid(p.draft) {
			delete(p.sourceDoc, tab)
			curMeta, _ := tabMetadata(tab)
			if p.draft != document.Normalize(curMeta) {
				if a.setTabMetadataQuiet(tab, p.draft) {
					nextMeta, _ := tabMetadata(tab)
					p.draftBase = nextMeta
				}
			}
		} else {
			p.sourceDoc[tab] = p.draft
		}
	})
	area = ui.TextArea(draftSig)
	area.Key("source").Label("プロパティのYAML").Style(
		s.Height(func() float32 {
			lines := strings.Count(draftSig.Get(), "\n") + 2
			return float32(max(4, lines))*19.2 + 20
		}),
		s.FontSize(12),
	).Disabled(disabled).Invalid(func() bool { return len(errorsSig.Get()) > 0 }).
		OnFocusLeave(func() { a.bumpPanels() })
	ui.Dynamic(func() {
		if errs := errorsSig.Get(); len(errs) > 0 {
			propertyErrors(errs, a.panels.properties.shown.W-20)
		}
	})
}

func (a *application) confirmClearProperties(tab *manuscriptTab) {
	if _, has := tabMetadata(tab); !has || a.busy {
		return
	}
	a.prompt = choicePrompt{open: true, kind: "confirm", title: "プロパティを削除", message: "プロパティをすべて削除しますか？",
		primaryLabel: "削除", secondLabel: "キャンセル", danger: true, confirm: func() {
			if a.hasTab(tab) {
				a.setTabMetadata(tab, "")
			}
		}}
	a.bumpModals()
}

const propertiesWideWidth = 420

func (a *application) propertiesFormView(tab *manuscriptTab, metadata string, disabled bool) {
	p := &a.propertiesPane
	types := a.propertyTypes()
	sheet := properties.Read(metadata, types)
	existing := map[string]bool{}
	for _, row := range sheet.Rows {
		existing[row.Key] = true
	}
	// The form is a container of its own: under 420 DIP the value goes
	// below its name (properties.css @container properties).
	wide := a.panels.properties.shown.W-20 > propertiesWideWidth
	for _, row := range sheet.Rows {
		a.propertyRowView(tab, metadata, row, existing, types, wide, disabled)
	}
	if p.adding {
		a.propertyAddRow(tab, metadata, existing, types, disabled)
		return
	}

	addHovered := ui.NewSignal(false)
	add := ui.ButtonBase().Key("add property").Role(ui.RoleButton).Label("プロパティを追加").
		Style(s.Direction(s.Horizontal), s.Gap(8), s.Padding(4, 8, 4, 7), buttonRadius(5), s.AlignSelf(s.Start), s.Margin(4, 0, 0), s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(panelTheme().strong), s.TextColor(s.Palette.Text))).
		Disabled(disabled).OnHover(func(in bool) { addHovered.Set(in) })
	add.Children(func() {
		ui.Dynamic(func() {
			ink := s.Palette.TextMuted
			if addHovered.Get() {
				ink = s.Palette.Text
			}
			panelIcon("ptext", 14, ink)
		})
		ui.Text("プロパティを追加").Style(s.FontSize(13), s.SingleLine(true)).Role(ui.RoleNone)
	}).OnClick(func() {
		p.adding, p.addName, p.addActive = true, "", 0
		a.bumpPanels()
	})
}

func typeIcon(t properties.Type) string { return "p" + string(t) }

func (a *application) propertyRowView(tab *manuscriptTab, metadata string, row properties.Row,
	existing map[string]bool, types properties.Settings, wide, disabled bool) {
	c := ui.Current()
	p := &a.propertiesPane
	t, colors := c.Theme(), panelTheme()
	box := ui.Column().Key("prop:"+row.Key).Group().Style(
		s.Padding(1, 0), s.Radius(5), s.Gap(0),
		s.Hover(s.Background(colors.strong)), s.FocusWithin(s.Background(colors.strong)),
	)
	box.Children(func() {
		var valueCell func()
		ui.Row().Style(s.Gap(4), s.Align(s.Start)).Children(func() {
			// Type
			icon := typeIcon(row.Type)
			title := properties.TypeLabel(row.Type)
			if row.ReadOnly == properties.Structure {
				icon, title = "praw", "フォームでは編集できない値"
			}
			menuOpen := p.typeOpen && p.typeMenu == row.Key
			typeButton := panelIconButton(icon, title, 28, 28, 5, disabled || row.ReadOnly == properties.Structure, menuOpen).
				Key("type").Expanded(menuOpen).HasPopup(ui.PopupMenu)
			typeButton.OnClick(func() {
				p.typeMenu, p.typeOpen = row.Key, !menuOpen
				a.bumpPanels()
			})
			if menuOpen {
				typeOpenSig := bindDialogOpen(&p.typeOpen, func() {
					p.typeMenu = ""
					a.bumpPanels()
				})
				ui.PopoverBase(typeButton, typeOpenSig, func(popup ui.Element) {
					popup.Key("type menu").Style(
						s.MinWidth(170), s.Padding(4),
						s.Background(colors.strong), s.BorderWidth(1), s.BorderColor(colors.border), buttonRadius(7),
						s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.Hex("#000000").Alpha(.35)}),
					).Role(ui.RoleMenu)
					for _, entry := range properties.Types {
						to := entry.Type
						item := ui.ButtonBase().Key(to).Role(ui.RoleMenuItemRadio).Label(entry.Label).Checked(to == row.Type).
							Style(
								s.Direction(s.Horizontal), s.Gap(10), s.Padding(6, 9), buttonRadius(4), s.Width(s.Fill),
								s.TextColor(colors.secondary),
								s.Hover(s.Background(colors.sidebar), s.TextColor(s.Palette.Text)),
								s.Focused(s.Background(colors.sidebar), s.TextColor(s.Palette.Text)),
							)
						item.Children(func() {
							panelIcon(typeIcon(to), 15, s.Palette.TextMuted)
							ui.Text(entry.Label).Style(s.FontSize(13), s.SingleLine(true)).Role(ui.RoleNone)
							ui.Box().Style(s.Grow(1))
							if to == row.Type {
								ui.Text("✓").Style(s.FontSize(13), s.TextColor(s.Palette.Accent)).Role(ui.RoleNone)
							}
						}).OnClick(func() {
							p.typeOpen, p.typeMenu = false, ""
							a.changePropertyType(tab, row, to, types)
							a.bumpPanels()
						})
					}
				}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4})
			}
			// Name
			if label := properties.LabelOf(row.Key); label != "" {
				ui.Text(label).Key("label").Style(s.FontSize(13), s.TextColor(colors.secondary), s.SingleLine(true), s.Ellipsis("…"), s.Padding(5, 7), s.MinWidth(0), s.Grow(1)).Tooltip(row.Key).Label("プロパティ名")
			} else {
				f := p.field("key:"+row.Key, row.Key)
				keySig := bindField(&f.text)
				isTaken := func() bool {
					tr := strings.TrimSpace(keySig.Get())
					return tr != row.Key && existing[tr]
				}
				isInvalid := func() bool {
					tr := strings.TrimSpace(keySig.Get())
					return tr == "" || (tr != row.Key && existing[tr])
				}
				keyStyle := []s.Attr{
					s.FontSize(13), s.Height(28), s.Padding(4, 7), s.Radius(5), s.Grow(1), s.MinWidth(0), s.TextColor(colors.secondary),
					s.Hover(s.BorderWidth(1), s.BorderColor(s.Palette.Border)),
					s.Focused(s.BorderWidth(1), s.BorderColor(colors.border), s.Background(s.Palette.Background)),
					s.Invalid(s.BorderWidth(1), s.BorderColor(dangerInk(t.Dark))),
				}
				if wide {
					keyStyle = append(keyStyle, s.Grow(0), s.Width(9.5*13))
				} else {
					keyStyle = append(keyStyle, s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}
				input := ui.TextInputBase(keySig)
				input.Key("key").Label("プロパティ名").Style(keyStyle...).Disabled(disabled).Invalid(isInvalid).
					Tooltip(func() string {
						if isTaken() {
							return "同じ名前のプロパティがあります"
						}
						return ""
					}).
					OnShortcut(0, ui.KeyEscape, func() {
						f.text = row.Key
						keySig.Set(row.Key)
					})
				wireCommitInput(input, f, func(text string) {
					next := strings.TrimSpace(text)
					taken := next != row.Key && existing[next]
					if next == "" || taken || next == row.Key {
						f.text = row.Key
						keySig.Set(row.Key)
						return
					}
					current, _ := tabMetadata(tab)
					renamed, err := properties.Rename(current, row.Key, next)
					p.focusKey = next
					a.writeMetadata(tab, renamed, err)
				})
			}
			if wide {
				ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() { a.propertyValueView(tab, row, types, disabled) })
			} else {
				valueCell = func() { a.propertyValueView(tab, row, types, disabled) }
			}
			remove := panelIconButton("close", (labelOrKey(row.Key))+"を削除", 26, 28, 5, disabled, false).Key("remove").
				Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.Focused(s.Opacity(1)))
			remove.OnClick(func() {
				current, _ := tabMetadata(tab)
				next, err := properties.Remove(current, row.Key)
				a.writeMetadata(tab, next, err)
			})
		})
		if valueCell != nil {
			// The value spans the name and the remove columns (". value value").
			ui.Column().Style(s.Padding(0, 0, 4, 32)).Children(valueCell)
		}
		if p.pending.key == row.Key {
			to := p.pending.to
			ui.Row().Style(s.Gap(6), s.Wrap(true), s.Padding(2, 0, 6, 32)).Children(func() {
				ui.Button("値を消して"+properties.TypeLabel(to)+"にする").Key("clear").Style(s.FontSize(12), s.TextColor(dangerInk(t.Dark)), s.BorderColor(dangerInk(t.Dark))).OnClick(func() {
					p.pending.key = ""
					current, _ := tabMetadata(tab)
					next, err := properties.SetValue(current, row.Key, to, properties.EmptyValue(to), types)
					a.writeMetadata(tab, next, err)
					if err == nil {
						a.rememberPropertyType(row.Key, to)
					}
					a.bumpPanels()
				})
				ui.Button(properties.TypeLabel(row.Type) + "のままにする").Key("keep").Style(s.FontSize(12)).
					OnClick(func() {
						p.pending.key = ""
						a.bumpPanels()
					})
			})
		}
	})
}

func labelOrKey(key string) string {
	if label := properties.LabelOf(key); label != "" {
		return label
	}
	return key
}

func (a *application) changePropertyType(tab *manuscriptTab, row properties.Row, to properties.Type, types properties.Settings) {
	p := &a.propertiesPane
	if to == row.Type {
		return
	}
	value, ok := properties.Convert(row, to)
	if !ok {
		p.pending.key, p.pending.to = row.Key, to
		a.bumpPanels()
		return
	}
	p.pending.key = ""
	current, _ := tabMetadata(tab)
	next, err := properties.SetValue(current, row.Key, to, value, types)
	a.writeMetadata(tab, next, err)
	if err == nil {
		a.rememberPropertyType(row.Key, to)
	}
}

func (a *application) setPropertyValue(tab *manuscriptTab, row properties.Row, value properties.Value, types properties.Settings) {
	current, _ := tabMetadata(tab)
	next, err := properties.SetValue(current, row.Key, row.Type, value, types)
	a.writeMetadata(tab, next, err)
}

func (a *application) propertyValueView(tab *manuscriptTab, row properties.Row, types properties.Settings, disabled bool) {
	p := &a.propertiesPane
	colors := panelTheme()
	if row.ReadOnly != "" {
		ui.Row().Key("raw").Style(s.Gap(8), s.Wrap(true), s.Padding(4, 7), s.Align(s.Start)).Children(func() {
			ui.Text(properties.RawValueText(row)).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted), s.Font("Consolas"), s.Grow(1), s.MinWidth(96))
			propertiesLink("ソースで編集", disabled).OnClick(func() {
				p.source = true
				a.bumpPanels()
			})
		})
		return
	}
	switch row.Type {
	case properties.Checkbox:
		ui.Row().Key("check").Style(s.Height(28), s.Gap(8), s.Padding(0, 7), s.Align(s.Center)).Children(func() {
			checkedSig := ui.NewSignal(row.Value.Kind == properties.Bool && row.Value.Bool)
			box := ui.Checkbox(checkedSig, "").Label(labelOrKey(row.Key)).Disabled(disabled)
			if p.focusKey == row.Key {
				p.focusKey = ""
				box.AutoFocus()
			}
			box.OnChange(func() {
				a.setPropertyValue(tab, row, properties.BoolValue(checkedSig.Peek()), types)
			})
			if row.Value.IsNull() {
				ui.Text("未設定").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}
		})
	case properties.List:
		a.propertyChips(tab, row, types, disabled)
	default:
		f := p.field("value:"+row.Key, row.Value.Text)
		valSig := bindField(&f.text)
		valStyle := []s.Attr{
			s.FontSize(13), s.Height(28), s.Padding(4, 7), s.Radius(5), s.Width(s.Fill), s.MinWidth(0), s.TextColor(s.Palette.Text),
			s.Hover(s.BorderWidth(1), s.BorderColor(s.Palette.Border)),
			s.Focused(s.BorderWidth(1), s.BorderColor(colors.border), s.Background(s.Palette.Background)),
		}
		ph := "空"
		switch row.Type {
		case properties.Number:
			valStyle = append(valStyle, s.MaxWidth(130))
		case properties.Date:
			ph = "YYYY-MM-DD"
		case properties.DateTime:
			ph = "YYYY-MM-DDTHH:MM"
		}
		input := ui.TextInputBase(valSig)
		input.Placeholder(ph)
		input.Key("value").Label(labelOrKey(row.Key)).Style(valStyle...).Disabled(disabled)
		if p.focusKey == row.Key {
			p.focusKey = ""
			input.AutoFocus()
		}
		wireCommitInput(input, f, func(text string) {
			value := properties.TextValue(strings.NewReplacer("\r\n", "", "\n", "").Replace(text))
			if text == "" {
				value = properties.Value{}
			}
			a.setPropertyValue(tab, row, value, types)
		})
	}
}

// propertyChips is ListEditor: chips, removed with ×, and a field that adds
// on Enter or when it loses the focus; Backspace in the empty field removes
// the last chip.
func (a *application) propertyChips(tab *manuscriptTab, row properties.Row, types properties.Settings, disabled bool) {
	p := &a.propertiesPane
	colors := panelTheme()
	items := row.Value.List
	chips := ui.Row().Key("chips").Style(
		s.Wrap(true), s.Gap(4), s.Padding(2, 3), s.MinHeight(28), s.Align(s.Center), s.Radius(5),
		s.Hover(s.BorderWidth(1), s.BorderColor(s.Palette.Border)),
		s.FocusWithin(s.BorderWidth(1), s.BorderColor(colors.border), s.Background(s.Palette.Background)),
	)
	chips.Children(func() {
		for i, item := range items {
			ui.Row().Key(fmt.Sprint(i, item)).Style(s.Gap(2), s.Padding(1, 3, 1, 8), s.Radius(4), s.Background(colors.sidebar), s.Align(s.Center), s.MaxWidth(s.Percent(100))).Children(func() {
				chip := ui.ButtonBase().Key("search").Role(ui.RoleButton).Label(item).Tooltip(properties.SearchQuery(row.Key, item)).
					Style(s.MinWidth(0), buttonRadius(3)).Disabled(disabled)
				chip.Children(func() {
					ui.Text(item).Style(s.FontSize(12.5), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
				}).OnClick(func() {
					a.search.query = properties.SearchQuery(row.Key, item)
					a.searchOptions.Regex = false
					if a.project != nil && a.projectSearch.scope == searchDocument {
						a.projectSearch.scope = searchProject
					}
					a.openPanel(&a.panels.search)
					a.bumpDock()
					a.bumpPanels()
				})
				remove := ui.ButtonBase().Key("remove").Role(ui.RoleButton).Label(item+"を削除").
					Style(s.Padding(0, 3), buttonRadius(3), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text))).Disabled(disabled)
				remove.Children(func() {
					ui.Text("×").Style(s.FontSize(12.5)).Role(ui.RoleNone)
				}).OnClick(func() {
					next := append(append([]string{}, items[:i]...), items[i+1:]...)
					a.setPropertyValue(tab, row, properties.ListValue(next), types)
				})
			})
		}
		f := p.field("chip:"+row.Key, "")
		placeholder := ""
		if len(items) == 0 {
			placeholder = "空"
		}
		chipSig := bindField(&f.text)
		input := ui.TextInputBase(chipSig)
		input.Placeholder(placeholder)
		add := func() {
			if input.Composing() {
				return
			}
			text := strings.TrimSpace(f.text)
			f.text = ""
			chipSig.Set("")
			if text != "" {
				a.setPropertyValue(tab, row, properties.ListValue(append(append([]string{}, items...), text)), types)
			}
		}
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyBackspace && k.Mods == 0 && !disabled && len(items) > 0 && k.Text() == "" {
				a.setPropertyValue(tab, row, properties.ListValue(items[:len(items)-1]), types)
				return true
			}
			return false
		})
		input.OnSubmit(add)
		input.Key("chip input").Label("項目を追加").Style(s.FontSize(13), s.Height(24), s.Padding(3, 4), s.Grow(1), s.MinWidth(39)).Disabled(disabled).
			OnFocusLeave(add)
		if p.focusKey == row.Key {
			p.focusKey = ""
			input.AutoFocus()
		}
	})
}

// propertyAddRow is AddRow: a name with suggestions from the saved types.
func (a *application) propertyAddRow(tab *manuscriptTab, metadata string, existing map[string]bool,
	types properties.Settings, disabled bool) {
	c := ui.Current()
	p := &a.propertiesPane
	t, colors := c.Theme(), panelTheme()
	typeOf := func(key string) properties.Type {
		if saved, ok := types[key]; ok {
			return saved
		}
		if entry, ok := properties.Labels[key]; ok {
			return entry.Type
		}
		return properties.Text
	}
	suggestionsFor := func(raw string) []string {
		trimmed := strings.TrimSpace(raw)
		var out []string
		for key := range types {
			if existing[key] {
				continue
			}
			label := properties.LabelOf(key)
			if strings.Contains(strings.ToLower(key), strings.ToLower(trimmed)) || label != "" && strings.Contains(label, trimmed) {
				out = append(out, key)
			}
		}
		// Tauri lists them in library.json's order, which is by name.
		sort.Strings(out)
		if len(out) > 8 {
			out = out[:8]
		}
		return out
	}
	typedKey := func(raw string) string {
		trimmed := strings.TrimSpace(raw)
		if key := properties.KeyOfLabel(trimmed); key != "" {
			return key
		}
		return trimmed
	}
	activeSig := ui.NewSignal(p.addActive)
	nameSig := bindField(&p.addName, func() {
		p.addActive = 0
		activeSig.Set(0)
	})
	isDuplicate := func() bool {
		return existing[typedKey(nameSig.Get())]
	}
	finish := func(name string) {
		next := strings.TrimSpace(name)
		if key := properties.KeyOfLabel(next); key != "" {
			next = key
		}
		if next == "" {
			p.adding = false
			a.bumpPanels()
			return
		}
		if existing[next] {
			return
		}
		p.adding = false
		current, _ := tabMetadata(tab)
		kind := typeOf(next)
		added, err := properties.Add(current, next, kind, properties.EmptyValue(kind))
		// After adding, the caret goes into the new row's value.
		p.focusKey = next
		a.writeMetadata(tab, added, err)
	}
	ui.Row().Key("adding").Style(s.Gap(4), s.Padding(1, 0), s.Radius(5), s.Background(colors.strong), s.Align(s.Start)).Children(func() {
		ui.Box().Style(s.Width(28), s.Height(28), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Padding(6.5)).Children(func() {
				ui.Dynamic(func() {
					panelIcon(typeIcon(typeOf(typedKey(nameSig.Get()))), 15, s.Palette.TextMuted)
				})
			})
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			input := ui.TextInputBase(nameSig)
			input.Placeholder("名前")
			input.OnSubmit(func() {
				if input.Composing() {
					return
				}
				trimmed := strings.TrimSpace(p.addName)
				suggestions := suggestionsFor(p.addName)
				name := p.addName
				if len(suggestions) > 0 && p.addActive < len(suggestions) {
					picked := suggestions[p.addActive]
					if _, saved := types[trimmed]; !saved && trimmed != picked {
						name = picked
					}
				}
				finish(name)
			})
			input.Key("name").Label("新しいプロパティ名").Style(
				s.FontSize(13), s.Height(28), s.Padding(4, 7), s.Radius(5), s.Width(s.Fill),
				s.BorderWidth(1), s.BorderColor(colors.border), s.Background(s.Palette.Background),
				s.Invalid(s.BorderWidth(1), s.BorderColor(dangerInk(t.Dark))),
			).AutoFocus().Disabled(disabled).Invalid(isDuplicate).
				Expanded(func() bool { return len(suggestionsFor(nameSig.Get())) > 0 }).
				Tooltip(func() string {
					if isDuplicate() {
						return "同じ名前のプロパティがあります"
					}
					return ""
				}).
				OnShortcut(0, ui.KeyDown, func() {
					suggestions := suggestionsFor(p.addName)
					if len(suggestions) > 0 {
						p.addActive = (p.addActive + 1) % len(suggestions)
						activeSig.Set(p.addActive)
					}
				}).
				OnShortcut(0, ui.KeyUp, func() {
					suggestions := suggestionsFor(p.addName)
					if len(suggestions) > 0 {
						p.addActive = (p.addActive - 1 + len(suggestions)) % len(suggestions)
						activeSig.Set(p.addActive)
					}
				}).
				OnShortcut(0, ui.KeyEscape, func() {
					p.adding = false
					a.bumpPanels()
				}).
				OnFocusLeave(func() {
					if !p.adding {
						return
					}
					trimmed := strings.TrimSpace(p.addName)
					if trimmed == "" {
						p.adding = false
						a.bumpPanels()
					} else if !existing[typedKey(p.addName)] {
						finish(p.addName)
					}
				})
			ui.Dynamic(func() {
				suggestions := suggestionsFor(nameSig.Get())
				if len(suggestions) == 0 {
					return
				}
				act := activeSig.Get()
				ui.Column().Key("suggestions").Style(s.Padding(4), s.Background(colors.strong), s.BorderWidth(1), s.BorderColor(colors.border), s.Radius(7), s.Margin(4, 0, 0)).
					Role(ui.RoleListBox).Children(func() {
					for i, key := range suggestions {
						optStyle := []s.Attr{
							s.Direction(s.Horizontal), s.Gap(10), s.Padding(6, 9), s.Radius(4), s.Width(s.Fill),
							s.Hover(s.Background(colors.sidebar)),
						}
						if i == act {
							optStyle = append(optStyle, s.Background(colors.sidebar))
						}
						option := ui.ButtonBase().Key(key).Role(ui.RoleOption).AccessSelected(i == act).Label(labelOrKey(key)).
							Style(optStyle...).TabStop(false).KeepFocus()
						suggested := types[key]
						option.Children(func() {
							panelIcon(typeIcon(suggested), 15, s.Palette.TextMuted)
							ui.Text(labelOrKey(key)).Style(s.FontSize(13), s.TextColor(colors.secondary), s.SingleLine(true)).Role(ui.RoleNone)
							ui.Box().Style(s.Grow(1))
							ui.Text(properties.TypeLabel(suggested)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
						}).OnClick(func() { finish(key) })
					}
				})
			})
		})
		ui.Box().Style(s.Width(26), s.Height(28), s.NoShrink(true))
	})
}
