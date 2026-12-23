package main

import (
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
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
	a.bumpModals()
}

func (a *application) closeTemplateDialog() {
	a.templateDialog = templateDialogState{}
	a.focusManuscript()
	a.bumpModals()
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
		a.bumpModals()
		return
	}
	normalized := strings.TrimSpace(stripTextExtension(trimmed))
	if normalized == "" {
		d.err = "テンプレート名を入力してください"
		a.bumpModals()
		return
	}
	root, profile := a.templateDirs()
	for _, tpl := range document.ListTemplates(root, profile) {
		if tpl.Scope == d.scope && tpl.Extension == d.extension &&
			strings.ToUpper(tpl.Name) == strings.ToUpper(normalized) {
			d.confirm = true
			d.existing = tpl.Name
			d.err = ""
			a.bumpModals()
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
	a.bumpModals()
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

func (a *application) templateDialogView() {
	c := ui.Current()
	d := &a.templateDialog
	if !d.open {
		return
	}
	if !a.hasTab(d.tab) {
		a.closeTemplateDialog()
		return
	}
	p := portalColors()
	size := c.Size()
	title := "このファイルをテンプレートとして登録"
	confirmLabel := "登録"
	if d.confirm {
		title = "テンプレートを上書き"
		confirmLabel = "上書き"
	}
	openSig := bindDialogOpen(&d.open, a.closeTemplateDialog)
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Hex("#000000").Alpha(.32)))
		panel.Key("template dialog").Label(title).Style(
			s.Width(440),
			s.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
			s.MaxHeight(func() float32 { return max(0, size.Get().Height-32) }),
			s.Background(p.band),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Radius(10), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.Hex("#000000").Alpha(.32)}),
		)
		ui.Row().Style(s.Padding(10, 14, 10, 14), s.Align(s.Center), s.Background(p.page), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(title).Style(s.Grow(1), s.FontSize(15), s.FontWeight(650)).Role(ui.RoleHeading)
			closeButton := panelButton("閉じる", 28, 28, false).Style(buttonRadius(6))
			closeButton.Children(func() { panelIcon("close", 14, s.Palette.TextMuted) })
			closeButton.OnClick(a.closeTemplateDialog)
		})
		ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).TrackScroll(a.scrollState("modal:templates")).Children(func() {
			ui.Column().Style(s.Padding(14), s.Gap(12)).Children(func() {
				if !d.confirm {
					errSig := bindField(&d.err)
					nameSig := bindField(&d.name, func() {
						if errSig.Peek() != "" {
							errSig.Set("")
						}
					})
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text("テンプレート名").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
						input := ui.TextInput(nameSig).Placeholder("例: 章のひな型").OnSubmit(a.submitTemplateDialog)
						input.Label("テンプレート名").Style(s.Height(34), s.FontSize(14))
						if d.focus {
							d.focus = false
							input.AutoFocus()
							input.SetTextSelection(0, len([]rune(d.name)))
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
					scopeSig := ui.NewSignal(scopeLabel)
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text("保存先").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
						ui.Select(scopeSig, scopeLabels).Label("保存先").Style(s.Height(34), s.Width(s.Fill)).OnChange(func() {
							cur := scopeSig.Peek()
							for i, label := range scopeLabels {
								if label == cur {
									d.scope = scopeValues[i]
									break
								}
							}
							if errSig.Peek() != "" {
								errSig.Set("")
							}
						})
					})
					ui.Show(func() bool { return errSig.Get() != "" }, func() {
						ui.Text(errSig).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
					})
				} else {
					ui.Textf("「%s」はすでに登録されています。", d.existing).Style(s.FontSize(14), s.LineHeight(1.6))
					ui.Text("登録済みの内容を、現在のファイル内容で置き換えます。").Style(s.FontSize(12), s.LineHeight(1.6), s.TextColor(s.Palette.TextMuted))
				}
				ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
					cancel := setupButton(p, "キャンセル", false, false).Style(s.MinWidth(88))
					if d.confirm {
						cancel.AutoFocus()
					}
					cancel.OnClick(a.closeTemplateDialog)
					setupButton(p, confirmLabel, false, true).Style(s.MinWidth(88)).OnClick(func() {
						a.submitTemplateDialog()
					})
				})
			})
		})
	})
}
