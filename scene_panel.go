package main

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/properties"
)

// 「この場面」(Tauri's ScenePane, BINDER 1-7, 6b8766b): the synopsis and the
// progress of the document shown in the body. A "scene" is the shown
// document, not a span under a heading: the pane follows the active pane's
// tab and not the caret. The synopsis is the front matter's synopsis, written
// into the tab like a property; the progress goes into the work's
// .then/project.json as the binder's progress mark does. The materials list
// uses the same front matter edit path as the synopsis.

type sceneState struct {
	tab     *manuscriptTab
	draft   *string
	focused bool
	picker  materialPicker
}

var sceneProgress = []struct {
	status, label, marker string
	tree                  treeProgress
}{
	{"todo", "未着手", "未", treeTodo}, {"writing", "執筆中", "執", treeWriting}, {"revising", "推敲中", "推", treeRevising},
	{"done", "完了", "完", treeDone}, {"archived", "アーカイブ", "ア", treeArchived},
}

// sceneManuscript is the shown tab's file when it is a manuscript of the
// open work or library: not a material, not outside it, not untitled.
func (a *application) sceneManuscript(tab *manuscriptTab) (string, bool) {
	if tab == nil || a.project == nil || tab.file.Path == "" {
		return "", false
	}
	var walk func([]document.ProjectEntry) bool
	walk = func(entries []document.ProjectEntry) bool {
		return slices.ContainsFunc(entries, func(entry document.ProjectEntry) bool {
			if entry.Folder {
				return walk(entry.Children)
			}
			return samePath(entry.Path, tab.file.Path)
		})
	}
	if !walk(a.project.Entries) {
		return "", false
	}
	rel, err := filepath.Rel(a.project.Path, tab.file.Path)
	if err != nil {
		return "", false
	}
	return strings.ToLower(filepath.ToSlash(rel)), true
}

// fileProgress is the shown manuscript's status ("todo" when unmarked).
func (a *application) fileProgress(rel string) string {
	if a.progress != nil && a.progress.root == a.project.Path {
		if status, ok := a.progress.state.Progress[rel]; ok {
			return status
		}
		return "todo"
	}
	_, status, _ := document.ReadWork(a.project.Path)
	if s, ok := status[rel]; ok {
		return s
	}
	return "todo"
}

func (a *application) scenePanelView(disabled bool) {
	c := ui.Current()
	s := &a.scenePane
	tab := a.propertyTab()
	if s.tab != tab {
		// Another tab: what was typed for the previous one is not written.
		s.tab, s.draft = tab, nil
		s.picker = materialPicker{}
	}
	t := c.Theme()
	pane := ui.Column().Key("scene").Style(style.Grow(1), style.MinHeight(0)).Label(scenePanelTitle).Role(ui.RoleGroup)
	if tab == nil {
		pane.Children(func() {})
		return
	}
	metadata, _ := tab.file.Metadata()
	kind, shown := properties.Synopsis(metadata)
	editable := kind == properties.SynopsisText || kind == properties.SynopsisNone
	rel, manuscript := a.sceneManuscript(tab)
	pane.Children(func() {
		ui.ScrollView().Key("scene body").Style(style.Grow(1), style.MinHeight(0)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:scene")).Children(func() {
			ui.Column().Style(style.Padding(4, 10, 12), style.Gap(10)).Children(func() {
				label := properties.LabelOf(properties.SynopsisKey)
				ui.Column().Key("synopsis").Children(func() {
					sceneHeading(label)
					if s.draft == nil {
						text := shown
						s.draft = &text
					}
					colors := panelTheme()
					var draftSig *ui.Signal[string]
					var area *ui.TextAreaElement
					commitSynopsis := func(raw string, resetIfUnchanged bool) {
						if area != nil && area.Composing() {
							return
						}
						clean := strings.NewReplacer("\r\n", "", "\n", "").Replace(raw)
						if s.draft != nil {
							*s.draft = clean
						}
						if draftSig != nil && draftSig.Peek() != clean {
							draftSig.Set(clean)
						}
						if editable && clean != shown {
							next, err := properties.WriteSynopsis(metadata, clean)
							s.draft = nil
							a.writeMetadata(tab, next, err)
						} else if resetIfUnchanged {
							s.draft = nil
						}
					}
					draftSig = bindField(s.draft, func() {
						// Enter or paste containing a line break commits immediately,
						// dropping line breaks as Tauri's onChange does.
						if s.draft != nil && strings.Contains(*s.draft, "\n") {
							commitSynopsis(*s.draft, false)
						}
					})
					areaStyle := []style.Attr{
						style.Height(101), style.FontSize(12.5), style.LineHeight(1.7),
						style.Hover(style.BorderWidth(1), style.BorderColor(colors.border)),
						style.Focused(style.BorderWidth(1), style.BorderColor(colors.border), style.Background(style.Palette.Background)),
					}
					if !editable {
						areaStyle = append(areaStyle, style.TextColor(colors.secondary))
					}
					area = ui.TextArea(draftSig)
					area.ReadOnly(!editable)
					area.OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter && k.Mods == 0 && editable && !disabled {
							commitSynopsis(k.Text(), false)
							return true
						}
						return false
					})
					area.Key("synopsis text").Label(label).Style(areaStyle...).Disabled(disabled).
						OnShortcut(0, ui.KeyEscape, func() {
							s.draft = nil
							a.focusManuscript()
							a.bumpPanels()
						}).
						OnFocusLeave(func() {
							if s.draft != nil {
								commitSynopsis(*s.draft, true)
							}
						})
				})
				if !manuscript {
					return
				}
				current := a.fileProgress(rel)
				ui.Column().Key("progress").Children(func() {
					sceneHeading("進捗")
					ui.Row().Style(style.Gap(4)).Role(ui.RoleRadioGroup).Label("進捗").Children(func() {
						for _, option := range sceneProgress {
							checked := option.status == current
							btnStyle := []style.Attr{
								style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(26), style.Radius(5),
								style.BorderWidth(1), style.BorderColor(panelTheme().border.Alpha(.6)),
								style.TextColor(style.Palette.TextMuted),
							}
							weight := 400
							if checked {
								ink := progressInk(t.Dark, option.tree)
								weight = 600
								btnStyle = append(btnStyle,
									style.BorderWidth(1), style.BorderColor(ink),
									style.Background(panelTheme().strong),
									style.TextColor(ink),
								)
							} else {
								btnStyle = append(btnStyle, style.Hover(style.Background(panelTheme().strong), style.TextColor(style.Palette.Text)))
							}
							button := ui.ButtonBase().Key(option.status).Role(ui.RoleRadio).Label(option.label).Tooltip(option.label).
								Checked(checked).Style(btnStyle...).Disabled(disabled)
							status := option.status
							button.Children(func() {
								ui.Text(option.marker).Style(style.FontSize(12), style.FontWeight(style.Weight(weight))).Role(ui.RoleNone)
							}).OnClick(func() {
								if status != current {
									a.setFileProgress(tab.file.Path, status)
								}
							})
						}
					})
				})
				a.sceneMaterialsView(tab, disabled)
			})
		})
	})
}

func sceneHeading(text string) {
	ui.Text(text).Style(style.FontSize(11), style.FontWeight(600), style.LetterSpacing(0.55), style.TextColor(style.Palette.TextMuted), style.Padding(8, 2, 5)).Role(ui.RoleHeading)
}

// progressRecord is the version of project.json the progress came from, for
// the sync guard (Tauri's fileProgressStoreVersions).
type progressRecord struct {
	root  string
	state document.ProgressState
}

// loadProgress reads the work's progress when it opens.
func (a *application) loadProgress() {
	a.progress = nil
	if a.project == nil {
		return
	}
	if state, err := document.LoadFileProgress(a.project.Path); err == nil {
		a.progress = &progressRecord{a.project.Path, state}
	}
}

// setFileProgress is handleSetFileProgress.
func (a *application) setFileProgress(path, status string) {
	if a.project == nil || !a.canWriteCheckpoints() {
		return
	}
	root := a.project.Path
	var known *document.ProgressState
	if a.progress != nil && a.progress.root == root {
		known = &a.progress.state
	}
	state, rebased, err := document.SetFileProgress(root, path, status, known, a.now())
	if err != nil {
		message := portableStorageMessage(err.Error())
		if storageConflict.MatchString(err.Error()) {
			a.checkpoints.conflict = message
		}
		a.status = message + " " + err.Error()
		a.showToast(message)
		a.bumpStatus()
		return
	}
	a.progress = &progressRecord{root, state}
	if a.treeData != nil && a.treeData.project == a.project {
		a.treeData.status = state.Progress
	}
	if rebased {
		a.showToast("同期された最新状態へ進捗変更を再適用しました")
	}
	a.bumpPanels()
	a.bumpStatus()
}

// progressChanged is hasWorkspaceFileProgressChanged.
func progressChanged(known, next map[string]string) bool {
	marks := func(m map[string]string) map[string]string {
		out := map[string]string{}
		for path, status := range m {
			if status != "todo" {
				out[path] = status
			}
		}
		return out
	}
	a, b := marks(known), marks(next)
	if len(a) != len(b) {
		return true
	}
	for path, status := range a {
		if b[path] != status {
			return true
		}
	}
	return false
}
