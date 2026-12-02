package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// Then's templateActions.ts (6b8766b): registering the active manuscript as a
// workspace or profile template, with overwrite confirmation when a same-scope,
// same-extension template already exists.
type templateDialogState struct {
	open      bool
	confirm   bool
	tab       *manuscriptTab
	name      string
	scope     string // "workspace" or "profile"
	extension string // "txt" or "md"
	existing  string
	err       string
	focus     bool
}

func (a *application) templateDirs() (root, profile string) {
	if a.project != nil {
		root = a.project.Path
	}
	if a.statePath != "" {
		profile = filepath.Dir(a.statePath)
	}
	return root, profile
}

func stripTextExtension(name string) string {
	ext := filepath.Ext(name)
	if strings.EqualFold(ext, ".txt") || strings.EqualFold(ext, ".md") {
		return name[:len(name)-len(ext)]
	}
	return name
}

func (a *application) canRegisterTemplate() bool {
	return a.active != nil && !a.home.canvas && !a.corkboard.open && a.checkpoints.studio == nil
}

func (a *application) canTidyManuscript() bool {
	return a.active != nil && !a.home.canvas && !a.corkboard.open && a.checkpoints.studio == nil
}

func (a *application) openTidyFromMenu() {
	if !a.canTidyManuscript() {
		return
	}
	a.active.editor.RequestTidy()
	a.takeTidyRequests()
}

func (a *application) openTemplateDialog() {
	if a.busy || !a.canRegisterTemplate() {
		return
	}
	tab := a.active
	fileName := tab.name()
	ext := "txt"
	if strings.HasSuffix(strings.ToLower(fileName), ".md") {
		ext = "md"
	}
	initialName := stripTextExtension(fileName)
	if initialName == "" {
		initialName = "新規テンプレート"
	}
	scope := "profile"
	if a.project != nil {
		scope = "workspace"
	}
	a.templateDialog = templateDialogState{
		open:      true,
		tab:       tab,
		name:      initialName,
		scope:     scope,
		extension: ext,
		focus:     true,
	}
}

func (a *application) closeTemplateDialog() {
	a.templateDialog = templateDialogState{}
	a.focusManuscript()
}

func (a *application) submitTemplateDialog() {
	d := &a.templateDialog
	if !d.open {
		return
	}
	if d.confirm {
		normalized := strings.TrimSpace(stripTextExtension(strings.TrimSpace(d.name)))
		a.commitTemplateRegistration(normalized, true)
		return
	}
	trimmed := strings.TrimSpace(d.name)
	if trimmed == "" {
		d.err = "テンプレート名を入力してください"
		return
	}
	normalized := strings.TrimSpace(stripTextExtension(trimmed))
	if normalized == "" {
		d.err = "テンプレート名を入力してください"
		return
	}
	root, profile := a.templateDirs()
	for _, tpl := range document.ListTemplates(root, profile) {
		if tpl.Scope == d.scope && tpl.Extension == d.extension &&
			strings.ToUpper(tpl.Name) == strings.ToUpper(normalized) {
			d.confirm = true
			d.existing = tpl.Name
			d.err = ""
			return
		}
	}
	a.commitTemplateRegistration(normalized, false)
}

func (a *application) commitTemplateRegistration(normalized string, overwrite bool) {
	d := &a.templateDialog
	tab := d.tab
	scope := d.scope
	ext := d.extension
	a.templateDialog = templateDialogState{}
	a.focusManuscript()
	if !a.hasTab(tab) {
		return
	}
	root, profile := a.templateDirs()
	content := tab.file.Contents(tab.editor.Text().String())
	registered, err := document.RegisterTemplate(root, profile, scope, normalized, ext, content, overwrite)
	if err != nil {
		a.status = err.Error()
		a.showToast("テンプレートを登録できませんでした")
		return
	}
	a.showToast("テンプレート「" + registered.Name + "」を登録しました")
}

func (a *application) templateDialogView(c *ui.Context) {
	d := &a.templateDialog
	if !d.open {
		return
	}
	if !a.hasTab(d.tab) {
		a.closeTemplateDialog()
		return
	}
	t, p := c.Theme(), portalColors(c)
	width, height := c.Size()
	title := "このファイルをテンプレートとして登録"
	confirmLabel := "登録"
	if d.confirm {
		title = "テンプレートを上書き"
		confirmLabel = "上書き"
	}
	open := true
	ui.DialogBase(c.Key("template dialog"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label(title).Width(440).MaxWidth(max(0, width-32)).MaxHeight(max(0, height-32)).
			Background(p.band).Border(1, t.Border).Radius(10).Clip().
			Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.32))
		ui.Row(c).Padding(10, 14, 10, 14).AlignItems(ui.Center).
			Background(p.page).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, title).Grow(1).FontSize(15).FontWeight(650).Role(ui.RoleHeading)
			closeButton := panelButton(c, "閉じる", 28, 28, false).Radius(6)
			closeButton.Children(func() { panelIcon(c, "close", 14, t.TextMuted) })
			if closeButton.Clicked() {
				open = false
			}
		})
		ui.Scroll(c).MinHeight(0).Shrink(1).Children(func() {
			ui.Column(c).Padding(14).Gap(12).Children(func() {
				if !d.confirm {
					ui.Column(c).Gap(6).Children(func() {
						ui.Text(c, "テンプレート名").FontSize(12).TextColor(t.TextMuted).Role(ui.RoleNone)
						before := d.name
						input := ui.TextInput(c, &d.name).Label("テンプレート名").Placeholder("例: 章のひな型").Height(34).FontSize(14)
						input.OnShortcut(0, ui.KeyEnter, a.submitTemplateDialog)
						if d.name != before {
							d.err = ""
						}
						if d.focus {
							d.focus = false
							input.Focus().SetTextSelection(0, len([]rune(d.name)))
						}
					})
					scopeValues := []string{"profile"}
					scopeLabels := []string{"すべてのワークスペースで共通"}
					if a.project != nil {
						scopeValues = []string{"workspace", "profile"}
						scopeLabels = []string{"このワークスペース", "すべてのワークスペースで共通"}
					}
					scopeLabel := scopeLabels[0]
					for i, v := range scopeValues {
						if v == d.scope {
							scopeLabel = scopeLabels[i]
							break
						}
					}
					ui.Column(c).Gap(6).Children(func() {
						ui.Text(c, "保存先").FontSize(12).TextColor(t.TextMuted).Role(ui.RoleNone)
						if ui.Select(c, &scopeLabel, scopeLabels).Label("保存先").Height(34).FillWidth().Changed() {
							for i, label := range scopeLabels {
								if label == scopeLabel {
									d.scope = scopeValues[i]
									break
								}
							}
							d.err = ""
						}
					})
					if d.err != "" {
						ui.Text(c, d.err).FontSize(12).TextColor(t.Danger).Role(ui.RoleAlert)
					}
				} else {
					ui.Text(c, fmt.Sprintf("「%s」はすでに登録されています。", d.existing)).FontSize(14).LineHeight(1.6)
					ui.Text(c, "登録済みの内容を、現在のファイル内容で置き換えます。").FontSize(12).LineHeight(1.6).TextColor(t.TextMuted)
				}
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					cancel := setupButton(c, p, "キャンセル", false, false).MinWidth(88)
					if d.confirm {
						cancel.AutoFocus()
					}
					if cancel.Clicked() {
						open = false
					}
					if setupButton(c, p, confirmLabel, false, true).MinWidth(88).Clicked() {
						a.submitTemplateDialog()
					}
				})
			})
		})
	})
	if !open {
		a.closeTemplateDialog()
	}
}
