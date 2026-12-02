package main

import (
	"path/filepath"
	"slices"
	"strings"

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

func (a *application) scenePanelView(c *ui.Context, disabled bool) {
	s := &a.scenePane
	tab := a.propertyTab()
	if s.tab != tab {
		// Another tab: what was typed for the previous one is not written.
		s.tab, s.draft = tab, nil
		s.picker = materialPicker{}
	}
	t := c.Theme()
	pane := ui.Column(c.Key("scene")).Grow(1).MinHeight(0).Label(scenePanelTitle).Role(ui.RoleGroup)
	if tab == nil {
		pane.Children(func() {})
		return
	}
	metadata, _ := tab.file.Metadata()
	kind, shown := properties.Synopsis(metadata)
	editable := kind == properties.SynopsisText || kind == properties.SynopsisNone
	rel, manuscript := a.sceneManuscript(tab)
	pane.Children(func() {
		ui.Scroll(c.Key("scene body")).Grow(1).MinHeight(0).ScrollbarAxes(false, true).Children(func() {
			ui.Column(c).Padding(4, 10, 12).Gap(10).Children(func() {
				label := properties.LabelOf(properties.SynopsisKey)
				ui.Column(c.Key("synopsis")).Children(func() {
					sceneHeading(c, label)
					if s.draft == nil {
						text := shown
						s.draft = &text
					}
					before := *s.draft
					area := ui.TextArea(c.Key("synopsis text"), s.draft).Label(label).Height(101).FontSize(12.5).LineHeight(1.7).
						ReadOnly(!editable).Disabled(disabled)
					colors := panelTheme(c)
					if area.Focused() {
						area.Border(1, colors.border).Background(t.Background)
					} else if area.Hovered() {
						area.Border(1, colors.border)
					}
					if !editable {
						area.TextColor(colors.secondary)
					}
					area.OnShortcut(0, ui.KeyEscape, func() {
						s.draft = nil
						a.focusManuscript()
					})
					focused := area.Focused()
					blurred := s.focused && !focused
					s.focused = focused
					if area.Composing() {
						return
					}
					// Enter commits: a line break typed into the synopsis is
					// not kept, as Tauri's onChange drops it.
					entered := strings.Contains(*s.draft, "\n") && !strings.Contains(before, "\n")
					if entered {
						text := strings.NewReplacer("\r\n", "", "\n", "").Replace(*s.draft)
						s.draft = &text
					}
					if (entered || blurred) && editable && *s.draft != shown {
						next, err := properties.WriteSynopsis(metadata, *s.draft)
						a.writeMetadata(tab, next, err)
						s.draft = nil
					} else if blurred {
						s.draft = nil
					}
				})
				if !manuscript {
					return
				}
				current := a.fileProgress(rel)
				ui.Column(c.Key("progress")).Children(func() {
					sceneHeading(c, "進捗")
					ui.Row(c).Gap(4).Role(ui.RoleRadioGroup).Label("進捗").Children(func() {
						for _, option := range sceneProgress {
							checked := option.status == current
							button := ui.ButtonBase(c.Key(option.status)).Role(ui.RoleRadio).Label(option.label).Tooltip(option.label).
								Checked(checked).Grow(1).Basis(0).MinWidth(0).Height(26).Radius(5).Disabled(disabled).
								Border(1, panelTheme(c).border.Alpha(.6))
							ink, weight := t.TextMuted, 400
							if checked {
								ink, weight = progressInk(t.Dark, option.tree), 600
								button.Border(1, ink).Background(panelTheme(c).strong)
							} else if button.Hovered() {
								ink = t.Text
								button.Background(panelTheme(c).strong)
							}
							status := option.status
							button.Children(func() {
								ui.Text(c, option.marker).FontSize(12).FontWeight(weight).TextColor(ink).Role(ui.RoleNone)
							}).OnClick(func() {
								if status != current {
									a.setSceneProgress(tab, status)
								}
							})
						}
					})
				})
				a.sceneMaterialsView(c.Key("materials"), tab, disabled)
			})
		})
	})
}

func sceneHeading(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(11).FontWeight(600).LetterSpacing(0.55).TextColor(c.Theme().TextMuted).Padding(8, 2, 5).Role(ui.RoleHeading)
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

// setSceneProgress is handleSetFileProgress.
func (a *application) setSceneProgress(tab *manuscriptTab, status string) {
	if a.project == nil || !a.canWriteCheckpoints() {
		return
	}
	root := a.project.Path
	var known *document.ProgressState
	if a.progress != nil && a.progress.root == root {
		known = &a.progress.state
	}
	state, rebased, err := document.SetFileProgress(root, tab.file.Path, status, known, a.now())
	if err != nil {
		message := portableStorageMessage(err.Error())
		if storageConflict.MatchString(err.Error()) {
			a.checkpoints.conflict = message
		}
		a.status = message + " " + err.Error()
		a.showToast(message)
		return
	}
	a.progress = &progressRecord{root, state}
	if a.treeData != nil && a.treeData.project == a.project {
		a.treeData.status = state.Progress
	}
	if rebased {
		a.showToast("同期された最新状態へ進捗変更を再適用しました")
	}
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
