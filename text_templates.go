package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

const (
	textTemplatesTitle       = "文章テンプレート"
	insertTextTemplateLabel  = "文章テンプレートを挿入"
	saveTextTemplateLabel    = "選択範囲を文章テンプレートとして保存"
	textTemplateNeedsLibrary = "文章テンプレートを使うにはライブラリを開いてください"
)

type textTemplateState struct {
	root, folder, selected string
	data                   document.TextTemplates
	err                    error
	dialog                 textTemplateDialog
}

type textTemplateDialog struct {
	open, folderEdit, fromSelection bool
	root, oldFolder                 string
	original, draft                 document.TextTemplate
	folderOrder                     []string
}

type textTemplateTarget struct {
	tab       *manuscriptTab
	editor    *editor.Editor
	text      ui.TextSnapshot
	selection ui.TextInputRange
}

func (a *application) textTemplateLibrary() string {
	if a.project == nil {
		return ""
	}
	return a.project.LibraryRoot
}

func (a *application) loadTextTemplates() {
	root := a.textTemplateLibrary()
	t := &a.textTemplates
	if t.root != root {
		*t = textTemplateState{root: root}
	}
	if root != "" {
		t.data, t.err = document.ReadTextTemplates(root)
	}
}

func (a *application) textTemplateEditor() *manuscriptTab {
	if a.busy || a.home.canvas || a.corkboard.open || a.checkpoints.studio != nil || a.exportStudio != nil || a.plugins.screenOpen {
		return nil
	}
	tab := a.currentEditingTab()
	if tab != nil && tab.editor.Composing() {
		return nil
	}
	return tab
}

func captureTextTemplateTarget(tab *manuscriptTab) textTemplateTarget {
	if tab == nil {
		return textTemplateTarget{}
	}
	return textTemplateTarget{tab: tab, editor: tab.editor, text: tab.editor.Text(), selection: tab.editor.Selection().Range}
}

func (a *application) insertTextTemplate(root string, target textTemplateTarget, entry document.TextTemplate) {
	if target.tab == nil || root == "" || root != a.textTemplateLibrary() || target.tab != a.textTemplateEditor() ||
		target.editor != target.tab.editor || target.text != target.editor.Text() {
		a.showToast("挿入する位置を原稿で選び直してください")
		return
	}
	target.editor.InsertText(target.selection, entry.Body)
	a.focusManuscript()
}

func (a *application) registerSelectedTextTemplate() {
	tab := a.textTemplateEditor()
	if tab == nil || strings.TrimSpace(tab.editor.SelectedText()) == "" {
		a.showToast("登録する文章を選択してください")
		return
	}
	a.openTextTemplateEditor(document.TextTemplate{Body: tab.editor.SelectedText()}, true)
}

func (a *application) openTextTemplateEditor(entry document.TextTemplate, fromSelection bool) {
	a.loadTextTemplates()
	t := &a.textTemplates
	if t.root == "" || t.err != nil {
		a.showToast("文章テンプレートの保存先を開けませんでした")
		return
	}
	draft := entry
	if entry.ID == "" && t.data.HasFolder(t.folder) {
		draft.Folder = t.folder
	}
	t.dialog = textTemplateDialog{open: true, root: t.root, original: entry, draft: draft, fromSelection: fromSelection}
	a.bumpModals()
}

func (a *application) openTextTemplateFolderEditor(name string) {
	t := &a.textTemplates
	t.dialog = textTemplateDialog{open: true, folderEdit: true, root: t.root, oldFolder: name, draft: document.TextTemplate{Title: name}}
	a.bumpModals()
}

func (a *application) openTextTemplateFolderOrder() {
	a.loadTextTemplates()
	t := &a.textTemplates
	if t.err != nil || len(t.data.Folders) == 0 {
		return
	}
	t.dialog = textTemplateDialog{open: true, root: t.root, folderOrder: t.data.OrderedFolders()}
	a.bumpModals()
}

func (a *application) closeTextTemplateDialog() {
	fromSelection := a.textTemplates.dialog.fromSelection
	a.textTemplates.dialog = textTemplateDialog{}
	if fromSelection {
		a.focusManuscript()
	}
	a.bumpModals()
}

func (a *application) editTextTemplates(root string, edit func(*document.TextTemplates) error) error {
	if root == "" || root != a.textTemplateLibrary() {
		return errors.New("ライブラリが切り替わりました")
	}
	data, err := document.UpdateTextTemplates(root, edit)
	if err != nil {
		return err
	}
	a.textTemplates.data, a.textTemplates.err = data, nil
	return nil
}

func (a *application) saveTextTemplateDialog(d textTemplateDialog) error {
	draft := d.draft
	draft.Title = strings.TrimSpace(draft.Title)
	if d.folderEdit {
		if draft.Title == "未分類" {
			return errors.New("「未分類」は既定の保存先です。別の名前を入力してください")
		}
		err := a.editTextTemplates(d.root, func(data *document.TextTemplates) error {
			if d.oldFolder == "" {
				data.Folders = append(data.Folders, draft.Title)
				return nil
			}
			i := slices.Index(data.Folders, d.oldFolder)
			if i < 0 {
				return errors.New("変更するフォルダーが見つかりません")
			}
			data.Folders[i] = draft.Title
			if i := slices.Index(data.FolderOrder, d.oldFolder); i >= 0 {
				data.FolderOrder[i] = draft.Title
			}
			for i := range data.Entries {
				if data.Entries[i].Folder == d.oldFolder {
					data.Entries[i].Folder = draft.Title
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		a.textTemplates.folder = draft.Title
	} else {
		err := a.editTextTemplates(d.root, func(data *document.TextTemplates) error {
			if draft.ID == "" {
				draft.ID = rand.Text()
				data.Entries = append(data.Entries, draft)
				return nil
			}
			i := data.Index(draft.ID)
			if i < 0 || data.Entries[i] != d.original {
				return errors.New("文章テンプレートが変更されました。開き直してください")
			}
			data.Entries[i] = draft
			return nil
		})
		if err != nil {
			return err
		}
		a.textTemplates.folder, a.textTemplates.selected = draft.Folder, draft.ID
	}
	a.closeTextTemplateDialog()
	a.bumpPanels()
	return nil
}

func (a *application) deleteTextTemplateItem(root, folder string, entry document.TextTemplate) {
	name, title, detail := entry.Title, "文章テンプレートを削除", ""
	if folder != "" {
		name, title, detail = folder, "フォルダーを削除", "フォルダー内の文章テンプレートは「未分類」に移動します。"
	}
	a.prompt = choicePrompt{open: true, kind: "confirm", title: title, message: "「" + name + "」を削除しますか？", detail: detail,
		primaryLabel: "削除", danger: true, confirm: func() {
			err := a.editTextTemplates(root, func(data *document.TextTemplates) error {
				if folder != "" {
					i := slices.Index(data.Folders, folder)
					if i < 0 {
						return errors.New("削除するフォルダーが見つかりません")
					}
					data.Folders = slices.Delete(data.Folders, i, i+1)
					for i := range data.Entries {
						if data.Entries[i].Folder == folder {
							data.Entries[i].Folder = ""
						}
					}
					return nil
				}
				i := data.Index(entry.ID)
				if i < 0 || data.Entries[i] != entry {
					return errors.New("文章テンプレートが変更されました。開き直してください")
				}
				data.Entries = slices.Delete(data.Entries, i, i+1)
				return nil
			})
			if err != nil {
				a.showToast(err.Error())
				return
			}
			if folder != "" {
				a.textTemplates.folder = ""
			}
			a.bumpPanels()
		}}
	a.bumpModals()
}

func textTemplateFolderLabel(folder string) string {
	if folder == "" {
		return "未分類"
	}
	return folder
}

func textTemplateFolderLabels(data document.TextTemplates) []string {
	labels := data.OrderedFolders()
	for i, folder := range labels {
		labels[i] = textTemplateFolderLabel(folder)
	}
	return labels
}

func textTemplateFolderValue(label string) string {
	if label == textTemplateFolderLabel("") {
		return ""
	}
	return label
}

func (a *application) textTemplatePanel(disabled bool) {
	t := &a.textTemplates
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(10), s.Gap(8)).Children(func() {
		if a.textTemplateLibrary() == "" {
			ui.Text(textTemplateNeedsLibrary).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			return
		}
		if t.err != nil {
			ui.Text(t.err.Error()).Style(s.FontSize(13), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
			return
		}
		root, folder := t.root, t.folder
		if !t.data.HasFolder(folder) {
			folder = ""
		}
		folderSig := ui.NewSignal(textTemplateFolderLabel(folder))
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Select(folderSig, textTemplateFolderLabels(t.data)).Label("テンプレートフォルダー").
				Style(s.Grow(1), s.MinWidth(0)).Disabled(disabled).OnChange(func() {
				t.folder = textTemplateFolderValue(folderSig.Peek())
				t.selected = ""
				a.bumpPanels()
			})
			options := chromeButton("…", "フォルダーの操作", 28, 28, disabled)
			options.PopoverMenuButton(func(m *ui.Menu) {
				m.Item("フォルダーを作成…").OnClick(func() { a.openTextTemplateFolderEditor("") })
				m.Item("フォルダー名を変更…").Disabled(folder == "").OnClick(func() { a.openTextTemplateFolderEditor(folder) })
				m.Item("フォルダーを並べ替え…").Disabled(len(t.data.Folders) == 0).OnClick(a.openTextTemplateFolderOrder)
				m.Item("フォルダーを削除…").Disabled(folder == "").OnClick(func() { a.deleteTextTemplateItem(root, folder, document.TextTemplate{}) })
			})
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			textTemplateButton("新規テンプレート", disabled).OnClick(func() { a.openTextTemplateEditor(document.TextTemplate{}, false) })
			textTemplateButton("選択範囲から登録", disabled).OnClick(a.registerSelectedTextTemplate)
		})
		var selected document.TextTemplate
		if i := t.data.Index(t.selected); i >= 0 && t.data.Entries[i].Folder == folder {
			selected = t.data.Entries[i]
		}
		selectEntry := func(id string) {
			if t.selected == id {
				id = ""
			}
			t.selected = id
			a.bumpPanels()
		}
		ui.ScrollView().Key("text template entries").Style(s.Grow(1), s.MinHeight(40)).ScrollbarAxes(false, true).
			TrackScroll(a.scrollState("panel:text-templates:" + root + ":" + folder)).Children(func() {
			found := false
			for _, entry := range t.data.Entries {
				if entry.Folder != folder {
					continue
				}
				found = true
				button := ui.ButtonBase().Key(entry.ID).Label(entry.Title).Role(ui.RoleButton).Checked(func() bool { return entry.ID == selected.ID }).
					Disabled(disabled).Style(s.Width(s.Fill), s.Justify(s.Start), s.Padding(6, 8), s.Radius(5), s.Hover(s.Background(s.Palette.SurfaceHover)))
				if entry.ID == t.selected {
					button.Style(s.Background(s.Palette.Accent.Alpha(.14)))
				}
				button.Children(func() {
					ui.Text(entry.Title).Style(s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
				}).OnClick(func() {
					selectEntry(entry.ID)
				})
			}
			if !found {
				ui.Text("文章テンプレートがありません").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Padding(6, 2))
			}
		})
		if selected.ID == "" {
			return
		}
		ui.ScrollView().Key(selected.ID).Role(ui.RoleGroup).Label("文章テンプレートのプレビュー").Style(s.MaxHeight(96), s.MinHeight(36), s.Shrink(1), s.Padding(8),
			s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(5)).ScrollbarAxes(false, true).Children(func() {
			ui.Text(selected.Body).Style(s.FontSize(13), s.LineHeight(1.5), s.Width(s.Fill))
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			textTemplateButton("挿入", disabled).OnClick(func() {
				a.insertTextTemplate(root, captureTextTemplateTarget(a.textTemplateEditor()), selected)
			})
			textTemplateButton("編集", disabled).OnClick(func() { a.openTextTemplateEditor(selected, false) })
			textTemplateButton("削除", disabled).OnClick(func() { a.deleteTextTemplateItem(root, "", selected) })
			textTemplateButton("選択解除", disabled).OnClick(func() { selectEntry("") })
		})
	})
}

func textTemplateButton(label string, disabled bool) ui.Element {
	return panelButton(label, 0, 28, disabled).Style(s.Padding(0, 9), s.Radius(5), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(.5))).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.SingleLine(true)).Role(ui.RoleNone)
	})
}

func (a *application) textTemplateDialogView() {
	d := &a.textTemplates.dialog
	if !d.open {
		return
	}
	title := "新規文章テンプレート"
	switch {
	case d.folderOrder != nil:
		title = "テンプレートフォルダーを並べ替え"
	case d.folderEdit && d.oldFolder == "":
		title = "テンプレートフォルダーを作成"
	case d.folderEdit:
		title = "テンプレートフォルダー名を変更"
	case d.original.ID != "":
		title = "文章テンプレートを編集"
	case d.fromSelection:
		title = "選択範囲から文章テンプレートを登録"
	}
	c := ui.Current()
	size := c.Size()
	p := portalColors()
	open := bindDialogOpen(&d.open, a.closeTextTemplateDialog)
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Hex("#000000").Alpha(.32)))
		panel.Key("text template editor").Label(title).Style(s.Width(480), s.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
			s.MaxHeight(func() float32 { return max(0, size.Get().Height-32) }), s.Background(p.band), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(10))
		if d.folderOrder != nil {
			a.textTemplateFolderOrderView(p, title, *d)
			return
		}
		ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Padding(14), s.Gap(10)).Children(func() {
				ui.Text(title).Style(s.FontSize(16), s.FontWeight(650)).Role(ui.RoleHeading)
				errText := ui.NewSignal("")
				name := ui.NewSignal(d.draft.Title)
				body := ui.NewSignal(d.draft.Body)
				folder := ui.NewSignal(textTemplateFolderLabel(d.draft.Folder))
				save := func() {
					draft := *d
					draft.draft.Title, draft.draft.Body, draft.draft.Folder = name.Peek(), body.Peek(), textTemplateFolderValue(folder.Peek())
					if err := a.saveTextTemplateDialog(draft); err != nil {
						errText.Set(err.Error())
					}
				}
				nameLabel := "タイトル"
				if d.folderEdit {
					nameLabel = "フォルダー名"
				}
				ui.Text(nameLabel).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
				input := ui.TextInput(name).OnSubmit(save)
				input.Label(nameLabel).AutoFocus().Style(s.Height(34), s.Width(s.Fill))
				if !d.folderEdit {
					ui.Text("保存先フォルダー").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
					ui.Select(folder, textTemplateFolderLabels(a.textTemplates.data)).Label("保存先フォルダー").Style(s.Height(34), s.Width(s.Fill))
					ui.Text("文章").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
					ui.TextArea(body).Label("文章").Style(s.Height(160), s.Width(s.Fill), s.FontSize(14))
				}
				ui.Show(func() bool { return errText.Get() != "" }, func() {
					ui.Text(errText).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
				})
				ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
					setupButton(p, "キャンセル", false, false).OnClick(a.closeTextTemplateDialog)
					setupButton(p, "保存", false, true).OnClick(save)
				})
			})
		})
	})
}

func (a *application) textTemplateFolderOrderView(p portalPalette, title string, d textTemplateDialog) {
	order := slices.Clone(d.folderOrder)
	revision := ui.NewSignal(uint64(0))
	errText := ui.NewSignal("")
	move := func(folder string, delta int) {
		i := slices.Index(order, folder)
		if i >= 0 && i+delta >= 0 && i+delta < len(order) {
			order[i], order[i+delta] = order[i+delta], order[i]
			revision.Update(func(n uint64) uint64 { return n + 1 })
		}
	}
	ui.Column().Style(s.Padding(14), s.Gap(10), s.MinHeight(0), s.Shrink(1)).Children(func() {
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(650)).Role(ui.RoleHeading)
		ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.MaxHeight(350)).ScrollbarAxes(false, true).
			TrackScroll(a.scrollState("modal:text-template-folder-order")).Children(func() {
			ui.Dynamic(func() {
				_ = revision.Get()
				for i, folder := range order {
					label := textTemplateFolderLabel(folder)
					ui.Row().Key("folder:"+folder).Style(s.Width(s.Fill), s.Height(36), s.Padding(0, 8), s.Align(s.Center), s.Gap(4),
						s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
						ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
						chromeButton("↑", fmt.Sprintf("「%s」を上へ移動", label), 32, 28, i == 0).OnClick(func() { move(folder, -1) })
						chromeButton("↓", fmt.Sprintf("「%s」を下へ移動", label), 32, 28, i == len(order)-1).OnClick(func() { move(folder, 1) })
					})
				}
			})
		})
		ui.Show(func() bool { return errText.Get() != "" }, func() {
			ui.Text(errText).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			setupButton(p, "キャンセル", false, false).OnClick(a.closeTextTemplateDialog)
			setupButton(p, "保存", false, true).OnClick(func() {
				if err := a.editTextTemplates(d.root, func(data *document.TextTemplates) error {
					if !slices.Equal(data.OrderedFolders(), d.folderOrder) {
						return errors.New("フォルダー一覧が変更されました。開き直してください")
					}
					data.FolderOrder = order
					return nil
				}); err != nil {
					errText.Set(err.Error())
					return
				}
				a.closeTextTemplateDialog()
				a.bumpPanels()
			})
		})
	})
}
