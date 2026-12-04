package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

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
	return true
}

// writeMetadata applies a form edit, or shows why it cannot be made.
func (a *application) writeMetadata(tab *manuscriptTab, next string, err error) {
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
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

// commitInput runs commit when the input loses the focus or Enter is
// pressed, never mid-composition, as Tauri's CommitInput.
func commitInput(input ui.Element, f *propertyField, commit func(string)) {
	focused := input.Focused()
	blurred := f.focused && !focused
	f.focused = focused
	if input.Composing() {
		return
	}
	if (input.Submitted() || blurred) && f.text != f.base {
		commit(f.text)
	}
}

func (a *application) propertiesPanelView(c *ui.Context, disabled bool) {
	p := &a.propertiesPane
	tab := a.propertyTab()
	if p.tab != tab {
		// Another document: what was half typed for the previous one goes.
		p.tab, p.fields, p.adding, p.pending.key = tab, nil, false, ""
		a.closePropertyMenus()
	}
	t, colors := c.Theme(), panelTheme(c)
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
	pane := ui.Column(c.Key("properties")).Grow(1).MinHeight(0).Label(propertiesPanelTitle).Role(ui.RoleGroup)
	if !disabled && tab != nil {
		pane.OnShortcut(ui.Cmd, ui.KeyZ, func() { a.undoProperties(tab, false) })
		pane.OnShortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { a.undoProperties(tab, true) })
		pane.OnShortcut(ui.Ctrl, ui.KeyY, func() { a.undoProperties(tab, true) })
	}
	pane.Children(func() {
		ui.Row(c).Height(32).Shrink(0).Padding(4, 10, 0).Gap(6).AlignItems(ui.Center).Children(func() {
			label := "空"
			if has && count > 0 {
				label = fmt.Sprintf("%d件", count)
			}
			ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine()
			if len(analysis.Errors) > 0 {
				ui.Text(c, fmt.Sprintf("エラー %d", len(analysis.Errors))).FontSize(11).TextColor(dangerInk(t.Dark)).SingleLine()
			}
			ui.Box(c).Grow(1)
			yaml := propertiesActionButton(c, "code", "YAMLで編集", noTab || !has, p.source)
			yaml.OnClick(func() { p.source = !p.source })
			sets := propertiesActionButton(c, "set", "項目のセットを追加", noTab || len(analysis.Errors) > 0, p.setsOpen).Expanded(p.setsOpen)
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
			})
			ui.PopoverBase(c.Key("sets"), sets, &p.setsOpen, func(popup ui.Element) {
				popup.AttachTo(sets, ui.AnchorTopEnd, ui.AnchorBottomEnd).Margin(4, 0, 0).MinWidth(180).MaxHeight(280).
					Padding(4).Background(colors.strong).Border(1, colors.border).Radius(7).
					Shadow(0, 10, 28, 0, ui.Hex("#000000").Alpha(.35)).Role(ui.RoleMenu)
				for _, choice := range p.sets {
					note := "追加済み"
					if choice.missing > 0 {
						note = fmt.Sprintf("+%d", choice.missing)
					}
					item := ui.ButtonBase(c.Key("set:"+choice.set.ID)).Role(ui.RoleMenuItem).Label(choice.set.Name).
						Row().Gap(12).Padding(6, 9).Radius(4).Disabled(choice.missing == 0).FillWidth()
					if item.Hovered() || item.Focused() {
						item.Background(colors.sidebar)
					}
					set := choice.set
					item.Children(func() {
						ui.Text(c, set.Name).FontSize(13).TextColor(colors.secondary).SingleLine()
						ui.Box(c).Grow(1)
						ui.Text(c, note).FontSize(11).TextColor(t.TextMuted).SingleLine()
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
					})
				}
			})
			propertiesTextButton(c, "+", "プロパティを追加", noTab || len(analysis.Errors) > 0).OnClick(func() {
				p.source, p.adding, p.addName, p.addActive = false, true, "", 0
			})
			propertiesTextButton(c, "×", "プロパティをすべて削除", noTab || !has).OnClick(func() {
				a.confirmClearProperties(tab)
			})
		})
		if tab == nil || !has && !p.adding {
			return
		}
		ui.Scroll(c.Key("properties body")).Grow(1).MinHeight(0).ScrollbarAxes(false, true).Children(func() {
			ui.Column(c).Padding(2, 10, 12).Gap(1).Children(func() {
				switch {
				case p.source:
					a.propertiesSourceView(c, tab, metadata, disabled)
				case len(analysis.Errors) > 0:
					propertyErrors(c, analysis.Errors, a.panels.properties.shown.W-20)
					propertiesLink(c, "ソースで修正", disabled).OnClick(func() { p.source = true })
				default:
					a.propertiesFormView(c, tab, metadata, disabled)
				}
			})
		})
	})
}

func dangerInk(dark bool) ui.Color {
	if dark {
		return ui.Hex("#ff8a80")
	}
	return ui.Hex("#c62828")
}

func propertiesActionButton(c *ui.Context, icon, label string, disabled, active bool) ui.Element {
	return panelIconButton(c.Key(label), icon, label, 24, 24, 5, disabled, active)
}

// propertiesTextButton is a header button whose face is a character, as
// Tauri's "+" and "×".
func propertiesTextButton(c *ui.Context, face, label string, disabled bool) ui.Element {
	t, colors := c.Theme(), panelTheme(c)
	button := panelButton(c.Key(label), label, 24, 24, disabled).Radius(5)
	ink := colors.secondary
	switch {
	case disabled:
		ink = ink.Alpha(.35)
	case button.Hovered() || button.Pressed():
		ink = t.Text
		button.Background(colors.strong)
	}
	return button.Children(func() { ui.Text(c, face).FontSize(14).TextColor(ink).Role(ui.RoleNone) })
}

func propertiesLink(c *ui.Context, label string, disabled bool) ui.Element {
	t := c.Theme()
	link := ui.ButtonBase(c.Key(label)).Role(ui.RoleButton).Label(label).Padding(0, 4).Radius(4).Disabled(disabled).Shrink(0)
	if link.Hovered() {
		link.Background(panelTheme(c).strong)
	}
	return link.Children(func() { ui.Text(c, label).FontSize(12).TextColor(t.Accent).SingleLine().Role(ui.RoleNone) })
}

func propertyErrors(c *ui.Context, errors []properties.Issue, width float32) {
	t := c.Theme()
	ui.Column(c).Gap(2).Margin(6, 0, 0).Grow(0).Shrink(0).Justify(ui.Start).Children(func() {
		for _, issue := range errors {
			ui.Row(c.Key(issue)).Gap(0).AlignItems(ui.Start).Shrink(0).Children(func() {
				ui.Text(c, fmt.Sprintf("%d行目", issue.Line)).FontSize(12).LineHeight(1.5).TextColor(t.TextMuted).Width(48).Shrink(0)
				ui.Text(c, issue.Message).FontSize(12).TextColor(dangerInk(t.Dark)).LineHeight(1.5).Width(max(0, width-48))
			})
		}
	})
}

// propertiesSourceView is SourceView: the YAML as text. Valid text is written
// as typed; an invalid draft stays with its tab and is never written.
func (a *application) propertiesSourceView(c *ui.Context, tab *manuscriptTab, metadata string, disabled bool) {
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
	before := p.draft
	lines := strings.Count(p.draft, "\n") + 2
	area := ui.TextArea(c.Key("source"), &p.draft).Label("プロパティのYAML").Height(float32(max(4, lines))*19.2 + 20).
		FontSize(12).Disabled(disabled)
	errors := []properties.Issue(nil)
	if strings.TrimSpace(p.draft) != "" {
		errors = properties.Analyze(p.draft).Errors
	}
	area.Invalid(len(errors) > 0)
	if p.draft != before && !area.Composing() {
		if properties.Valid(p.draft) {
			delete(p.sourceDoc, tab)
			if p.draft != document.Normalize(metadata) {
				a.setTabMetadata(tab, p.draft)
			}
		} else {
			p.sourceDoc[tab] = p.draft
		}
	}
	if len(errors) > 0 {
		propertyErrors(c, errors, a.panels.properties.shown.W-20)
	}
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
}

const propertiesWideWidth = 420

func (a *application) propertiesFormView(c *ui.Context, tab *manuscriptTab, metadata string, disabled bool) {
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
		a.propertyRowView(c.Key("row:"+row.Key), tab, metadata, row, existing, types, wide, disabled)
	}
	if p.adding {
		a.propertyAddRow(c, tab, metadata, existing, types, disabled)
		return
	}
	t := c.Theme()
	add := ui.ButtonBase(c.Key("add property")).Role(ui.RoleButton).Label("プロパティを追加").Row().Gap(8).
		Padding(4, 8, 4, 7).Margin(4, 0, 0).Radius(5).AlignSelf(ui.Start).Disabled(disabled)
	ink := t.TextMuted
	if add.Hovered() {
		add.Background(panelTheme(c).strong)
		ink = t.Text
	}
	add.Children(func() {
		panelIcon(c, "ptext", 14, ink)
		ui.Text(c, "プロパティを追加").FontSize(13).TextColor(ink).SingleLine().Role(ui.RoleNone)
	}).OnClick(func() { p.adding, p.addName, p.addActive = true, "", 0 })
}

func typeIcon(t properties.Type) string { return "p" + string(t) }

func (a *application) propertyRowView(c *ui.Context, tab *manuscriptTab, metadata string, row properties.Row,
	existing map[string]bool, types properties.Settings, wide, disabled bool) {
	p := &a.propertiesPane
	t, colors := c.Theme(), panelTheme(c)
	box := ui.Column(c).Padding(1, 0).Radius(5).Gap(0)
	hovered := box.Hovered() || box.FocusWithin()
	if hovered {
		box.Background(colors.strong)
	}
	box.Children(func() {
		var valueCell func()
		ui.Row(c).Gap(4).AlignItems(ui.Start).Children(func() {
			// Type
			icon := typeIcon(row.Type)
			title := properties.TypeLabel(row.Type)
			if row.ReadOnly == properties.Structure {
				icon, title = "praw", "フォームでは編集できない値"
			}
			menuOpen := p.typeOpen && p.typeMenu == row.Key
			typeButton := panelIconButton(c.Key("type"), icon, title, 28, 28, 5, disabled || row.ReadOnly == properties.Structure, menuOpen).
				Expanded(menuOpen).HasPopup(ui.PopupMenu)
			typeButton.OnClick(func() {
				p.typeMenu, p.typeOpen = row.Key, !menuOpen
			})
			if menuOpen {
				ui.PopoverBase(c.Key("type menu"), typeButton, &p.typeOpen, func(popup ui.Element) {
					popup.AttachTo(typeButton, ui.AnchorTopStart, ui.AnchorBottomStart).Margin(4, 0, 0).MinWidth(170).
						Padding(4).Background(colors.strong).Border(1, colors.border).Radius(7).
						Shadow(0, 10, 28, 0, ui.Hex("#000000").Alpha(.35)).Role(ui.RoleMenu)
					for _, entry := range properties.Types {
						to := entry.Type
						item := ui.ButtonBase(c.Key(to)).Role(ui.RoleMenuItemRadio).Label(entry.Label).Checked(to == row.Type).
							Row().Gap(10).Padding(6, 9).Radius(4).FillWidth()
						ink := colors.secondary
						if item.Hovered() || item.Focused() {
							item.Background(colors.sidebar)
							ink = t.Text
						}
						item.Children(func() {
							panelIcon(c, typeIcon(to), 15, t.TextMuted)
							ui.Text(c, entry.Label).FontSize(13).TextColor(ink).SingleLine().Role(ui.RoleNone)
							ui.Box(c).Grow(1)
							if to == row.Type {
								ui.Text(c, "✓").FontSize(13).TextColor(t.Accent).Role(ui.RoleNone)
							}
						}).OnClick(func() {
							p.typeOpen = false
							a.changePropertyType(tab, row, to, types)
						})
					}
				})
			}
			// Name
			if label := properties.LabelOf(row.Key); label != "" {
				ui.Text(c.Key("label"), label).FontSize(13).TextColor(colors.secondary).SingleLine().Ellipsis("…").
					Padding(5, 7).MinWidth(0).Grow(1).Tooltip(row.Key).Label("プロパティ名")
			} else {
				f := p.field("key:"+row.Key, row.Key)
				trimmed := strings.TrimSpace(f.text)
				taken := trimmed != row.Key && existing[trimmed]
				input := ui.TextInputBase(c.Key("key"), &f.text).Label("プロパティ名").FontSize(13).Height(28).Padding(4, 7).
					Radius(5).Grow(1).MinWidth(0).TextColor(colors.secondary).Disabled(disabled).Invalid(trimmed == "" || taken)
				if wide {
					input.Grow(0).Width(9.5 * 13)
				} else {
					input.FontSize(12).TextColor(t.TextMuted)
				}
				if trimmed == "" || taken {
					input.Border(1, dangerInk(t.Dark))
				} else if input.Focused() {
					input.Border(1, colors.border).Background(t.Background)
				} else if input.Hovered() {
					input.Border(1, t.Border)
				}
				if taken {
					input.Tooltip("同じ名前のプロパティがあります")
				}
				input.OnShortcut(0, ui.KeyEscape, func() { f.text = row.Key })
				commitInput(input, f, func(text string) {
					next := strings.TrimSpace(text)
					if next == "" || taken || next == row.Key {
						f.text = row.Key
						return
					}
					current, _ := tabMetadata(tab)
					renamed, err := properties.Rename(current, row.Key, next)
					a.writeMetadata(tab, renamed, err)
					p.focusKey = next
				})
			}
			if wide {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() { a.propertyValueView(c, tab, row, types, disabled) })
			} else {
				valueCell = func() { a.propertyValueView(c, tab, row, types, disabled) }
			}
			remove := panelIconButton(c.Key("remove"), "close", (labelOrKey(row.Key))+"を削除", 26, 28, 5, disabled, false)
			if !hovered && !remove.Focused() {
				remove.Opacity(0)
			}
			remove.OnClick(func() {
				current, _ := tabMetadata(tab)
				next, err := properties.Remove(current, row.Key)
				a.writeMetadata(tab, next, err)
			})
		})
		if valueCell != nil {
			// The value spans the name and the remove columns (". value value").
			ui.Column(c).Padding(0, 0, 4, 32).Children(valueCell)
		}
		if p.pending.key == row.Key {
			to := p.pending.to
			ui.Row(c).Gap(6).Wrap().Padding(2, 0, 6, 32).Children(func() {
				ui.Button(c.Key("clear"), "値を消して"+properties.TypeLabel(to)+"にする").FontSize(12).
					TextColor(dangerInk(t.Dark)).BorderColor(dangerInk(t.Dark)).OnClick(func() {
					p.pending.key = ""
					current, _ := tabMetadata(tab)
					next, err := properties.SetValue(current, row.Key, to, properties.EmptyValue(to), types)
					a.writeMetadata(tab, next, err)
					if err == nil {
						a.rememberPropertyType(row.Key, to)
					}
				})
				ui.Button(c.Key("keep"), properties.TypeLabel(row.Type)+"のままにする").FontSize(12).
					OnClick(func() { p.pending.key = "" })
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

func (a *application) propertyValueView(c *ui.Context, tab *manuscriptTab, row properties.Row, types properties.Settings, disabled bool) {
	p := &a.propertiesPane
	t, colors := c.Theme(), panelTheme(c)
	if row.ReadOnly != "" {
		ui.Row(c.Key("raw")).Gap(8).Wrap().Padding(4, 7).AlignItems(ui.Start).Children(func() {
			ui.Text(c, properties.RawValueText(row)).FontSize(12).LineHeight(1.5).TextColor(t.TextMuted).
				Font("Consolas").Grow(1).MinWidth(96)
			propertiesLink(c, "ソースで編集", disabled).OnClick(func() { p.source = true })
		})
		return
	}
	switch row.Type {
	case properties.Checkbox:
		ui.Row(c.Key("check")).Height(28).Gap(8).Padding(0, 7).AlignItems(ui.Center).Children(func() {
			checked := row.Value.Kind == properties.Bool && row.Value.Bool
			was := checked
			box := ui.Checkbox(c, &checked, "").Label(labelOrKey(row.Key)).Disabled(disabled)
			if p.focusKey == row.Key {
				p.focusKey = ""
				box.Focus()
			}
			if checked != was || box.Changed() {
				a.setPropertyValue(tab, row, properties.BoolValue(checked), types)
			}
			if row.Value.IsNull() {
				ui.Text(c, "未設定").FontSize(12).TextColor(t.TextMuted)
			}
		})
	case properties.List:
		a.propertyChips(c, tab, row, types, disabled)
	default:
		f := p.field("value:"+row.Key, row.Value.Text)
		input := ui.TextInputBase(c.Key("value"), &f.text).Label(labelOrKey(row.Key)).Placeholder("空").FontSize(13).
			Height(28).Padding(4, 7).Radius(5).FillWidth().MinWidth(0).TextColor(t.Text).Disabled(disabled)
		switch row.Type {
		case properties.Number:
			input.Width(130).FillWidth()
		case properties.Date:
			input.Placeholder("YYYY-MM-DD")
		case properties.DateTime:
			input.Placeholder("YYYY-MM-DDTHH:MM")
		}
		if p.focusKey == row.Key {
			p.focusKey = ""
			input.Focus()
		}
		if input.Focused() {
			input.Border(1, colors.border).Background(t.Background)
		} else if input.Hovered() {
			input.Border(1, t.Border)
		}
		commitInput(input, f, func(text string) {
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
func (a *application) propertyChips(c *ui.Context, tab *manuscriptTab, row properties.Row, types properties.Settings, disabled bool) {
	p := &a.propertiesPane
	t, colors := c.Theme(), panelTheme(c)
	items := row.Value.List
	chips := ui.Row(c.Key("chips")).Wrap().Gap(4).Padding(2, 3).MinHeight(28).AlignItems(ui.Center).Radius(5)
	if chips.FocusWithin() {
		chips.Border(1, colors.border).Background(t.Background)
	} else if chips.Hovered() {
		chips.Border(1, t.Border)
	}
	chips.Children(func() {
		for i, item := range items {
			ui.Row(c.Key(fmt.Sprint(i, item))).Gap(2).Padding(1, 3, 1, 8).Radius(4).Background(colors.sidebar).AlignItems(ui.Center).
				MaxWidthPercent(100).Children(func() {
				chip := ui.ButtonBase(c.Key("search")).Role(ui.RoleButton).Label(item).Tooltip(properties.SearchQuery(row.Key, item)).
					MinWidth(0).Radius(3).Disabled(disabled)
				chip.Children(func() {
					ui.Text(c, item).FontSize(12.5).TextColor(t.Text).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
				}).OnClick(func() {
					a.search.query = properties.SearchQuery(row.Key, item)
					a.searchOptions.Regex = false
					if a.project != nil && a.projectSearch.scope == searchDocument {
						a.projectSearch.scope = searchProject
					}
					a.openPanel(&a.panels.search)
				})
				remove := ui.ButtonBase(c.Key("remove")).Role(ui.RoleButton).Label(item+"を削除").Padding(0, 3).Radius(3).Disabled(disabled)
				remove.Children(func() {
					ink := t.TextMuted
					if remove.Hovered() {
						ink = t.Text
					}
					ui.Text(c, "×").FontSize(12.5).TextColor(ink).Role(ui.RoleNone)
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
		input := ui.TextInputBase(c.Key("chip input"), &f.text).Label("項目を追加").Placeholder(placeholder).FontSize(13).
			Height(24).Padding(3, 4).Grow(1).MinWidth(39).Disabled(disabled)
		if p.focusKey == row.Key {
			p.focusKey = ""
			input.Focus()
		}
		add := func() {
			text := strings.TrimSpace(f.text)
			f.text = ""
			if text != "" {
				a.setPropertyValue(tab, row, properties.ListValue(append(append([]string{}, items...), text)), types)
			}
		}
		if !disabled && len(items) > 0 && f.text == "" {
			input.OnShortcut(0, ui.KeyBackspace, func() {
				a.setPropertyValue(tab, row, properties.ListValue(items[:len(items)-1]), types)
			})
		}
		focused := input.Focused()
		blurred := f.focused && !focused
		f.focused = focused
		if !input.Composing() && (input.Submitted() || blurred) {
			add()
		}
	})
}

// propertyAddRow is AddRow: a name with suggestions from the saved types.
func (a *application) propertyAddRow(c *ui.Context, tab *manuscriptTab, metadata string, existing map[string]bool,
	types properties.Settings, disabled bool) {
	p := &a.propertiesPane
	t, colors := c.Theme(), panelTheme(c)
	trimmed := strings.TrimSpace(p.addName)
	var suggestions []string
	for key := range types {
		if existing[key] {
			continue
		}
		label := properties.LabelOf(key)
		if strings.Contains(strings.ToLower(key), strings.ToLower(trimmed)) || label != "" && strings.Contains(label, trimmed) {
			suggestions = append(suggestions, key)
		}
	}
	// Tauri lists them in library.json's order, which is by name.
	sort.Strings(suggestions)
	if len(suggestions) > 8 {
		suggestions = suggestions[:8]
	}
	typed := trimmed
	if key := properties.KeyOfLabel(trimmed); key != "" {
		typed = key
	}
	duplicate := existing[typed]
	typeOf := func(key string) properties.Type {
		if saved, ok := types[key]; ok {
			return saved
		}
		if entry, ok := properties.Labels[key]; ok {
			return entry.Type
		}
		return properties.Text
	}
	finish := func(name string) {
		next := strings.TrimSpace(name)
		if key := properties.KeyOfLabel(next); key != "" {
			next = key
		}
		if next == "" {
			p.adding = false
			return
		}
		if existing[next] {
			return
		}
		p.adding = false
		current, _ := tabMetadata(tab)
		kind := typeOf(next)
		added, err := properties.Add(current, next, kind, properties.EmptyValue(kind))
		a.writeMetadata(tab, added, err)
		// After adding, the caret goes into the new row's value.
		p.focusKey = next
	}
	ui.Row(c.Key("adding")).Gap(4).Padding(1, 0).Radius(5).Background(colors.strong).AlignItems(ui.Start).Children(func() {
		ui.Box(c).Size(28, 28).Shrink(0).Children(func() {
			ui.Box(c).Padding(6.5).Children(func() { panelIcon(c, typeIcon(typeOf(typed)), 15, t.TextMuted) })
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			input := ui.TextInputBase(c.Key("name"), &p.addName).Label("新しいプロパティ名").Placeholder("名前").FontSize(13).
				Height(28).Padding(4, 7).Radius(5).FillWidth().Border(1, colors.border).Background(t.Background).
				AutoFocus().Disabled(disabled).Invalid(duplicate).Expanded(len(suggestions) > 0)
			if duplicate {
				input.Border(1, dangerInk(t.Dark)).Tooltip("同じ名前のプロパティがあります")
			}
			if input.Changed() {
				p.addActive = 0
			}
			if len(suggestions) > 0 {
				input.OnShortcut(0, ui.KeyDown, func() { p.addActive = (p.addActive + 1) % len(suggestions) })
				input.OnShortcut(0, ui.KeyUp, func() { p.addActive = (p.addActive - 1 + len(suggestions)) % len(suggestions) })
			}
			input.OnShortcut(0, ui.KeyEscape, func() { p.adding = false })
			if !input.Composing() && input.Submitted() {
				name := p.addName
				if len(suggestions) > 0 && p.addActive < len(suggestions) {
					picked := suggestions[p.addActive]
					if _, saved := types[trimmed]; !saved && trimmed != picked {
						name = picked
					}
				}
				finish(name)
			}
			focused := input.Focused()
			blurred := p.addFocused && !focused
			p.addFocused = focused
			if blurred && p.adding {
				if trimmed == "" {
					p.adding = false
				} else if !duplicate {
					finish(p.addName)
				}
			}
			if len(suggestions) > 0 {
				ui.Column(c.Key("suggestions")).Padding(4).Margin(4, 0, 0).Background(colors.strong).Border(1, colors.border).
					Radius(7).Role(ui.RoleListBox).Children(func() {
					for i, key := range suggestions {
						option := ui.ButtonBase(c.Key(key)).Role(ui.RoleOption).Selected(i == p.addActive).Label(labelOrKey(key)).
							Row().Gap(10).Padding(6, 9).Radius(4).FillWidth().TabStop(false).KeepFocus()
						if i == p.addActive || option.Hovered() {
							option.Background(colors.sidebar)
						}
						suggested := types[key]
						option.Children(func() {
							panelIcon(c, typeIcon(suggested), 15, t.TextMuted)
							ui.Text(c, labelOrKey(key)).FontSize(13).TextColor(colors.secondary).SingleLine().Role(ui.RoleNone)
							ui.Box(c).Grow(1)
							ui.Text(c, properties.TypeLabel(suggested)).FontSize(11).TextColor(t.TextMuted).Role(ui.RoleNone)
						}).OnClick(func() { finish(key) })
					}
				})
			}
		})
		ui.Box(c).Size(26, 28).Shrink(0)
	})
}
