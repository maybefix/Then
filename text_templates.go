package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"thennative/internal/menuui"
	"time"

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
	textTemplateDoubleClick  = 450 * time.Millisecond
)

type textTemplateDrag struct {
	isFolder bool
	folder   string
	entryID  string
}

type textTemplateState struct {
	root, folder, selected string
	query                  string
	collapsed              map[string]bool
	lastClickID            string
	lastClickAt            time.Time

	// Inline creation / editing inside the panel (avoids modal round-trips).
	creating        bool
	createFolder    string
	editingID       string
	editingOriginal document.TextTemplate
	creatingFolder  bool
	editingFolder   string
	revealKey       string

	data   document.TextTemplates
	err    error
	dialog textTemplateDialog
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

func (a *application) openTextTemplatePalette() {
	tab := a.textTemplateEditor()
	if tab == nil {
		return
	}
	if a.textTemplateLibrary() == "" {
		a.showToast(textTemplateNeedsLibrary)
		return
	}
	a.loadTextTemplates()
	if a.textTemplates.err != nil {
		a.showToast(a.textTemplates.err.Error())
		return
	}
	target := captureTextTemplateTarget(tab)
	a.tablePalette = tablePaletteState{
		open:           true,
		textTemplates:  true,
		templateTarget: target,
		tab:            target.tab,
		text:           target.text,
	}
	a.bumpModals()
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
	if entry.ID == "" && draft.Folder == "" && t.data.HasFolder(t.folder) {
		draft.Folder = t.folder
	}
	t.dialog = textTemplateDialog{open: true, root: t.root, original: entry, draft: draft, fromSelection: fromSelection}
	a.bumpModals()
}

func (a *application) openTextTemplateFolderEditor(name string) {
	a.loadTextTemplates()
	t := &a.textTemplates
	if t.root == "" || t.err != nil {
		a.showToast("文章テンプレートの保存先を開けませんでした")
		return
	}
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

func (a *application) clearTextTemplateInline() {
	t := &a.textTemplates
	t.creating = false
	t.createFolder = ""
	t.editingID = ""
	t.editingOriginal = document.TextTemplate{}
	t.creatingFolder = false
	t.editingFolder = ""
}

func (a *application) startInlineCreateTemplate(folder string) {
	a.loadTextTemplates()
	t := &a.textTemplates
	if t.root == "" || t.err != nil {
		a.showToast("文章テンプレートの保存先を開けませんでした")
		return
	}
	a.clearTextTemplateInline()
	if !t.data.HasFolder(folder) {
		folder = ""
	}
	t.creating = true
	t.createFolder = folder
	t.selected = ""
	t.revealKey = "inline-create-entry"
	if t.collapsed != nil {
		delete(t.collapsed, folder)
	}
	a.bumpPanels()
}

func (a *application) startInlineEditTemplate(entry document.TextTemplate) {
	a.clearTextTemplateInline()
	t := &a.textTemplates
	t.selected = entry.ID
	t.editingID = entry.ID
	t.editingOriginal = entry
	t.revealKey = "inline-edit:" + entry.ID
	a.bumpPanels()
}

func (a *application) startInlineCreateFolder() {
	a.loadTextTemplates()
	t := &a.textTemplates
	if t.root == "" || t.err != nil {
		a.showToast("文章テンプレートの保存先を開けませんでした")
		return
	}
	a.clearTextTemplateInline()
	t.creatingFolder = true
	a.bumpPanels()
}

func (a *application) startInlineRenameFolder(folder string) {
	if folder == "" {
		return
	}
	a.clearTextTemplateInline()
	a.textTemplates.editingFolder = folder
	a.bumpPanels()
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

func (a *application) commitInlineTemplate(root string, isNew bool, original document.TextTemplate, title, body, folder string) error {
	draft := document.TextTemplate{
		ID:     original.ID,
		Title:  strings.TrimSpace(title),
		Body:   body,
		Folder: folder,
	}
	var savedID string
	err := a.editTextTemplates(root, func(data *document.TextTemplates) error {
		if isNew {
			draft.ID = rand.Text()
			data.Entries = append(data.Entries, draft)
			savedID = draft.ID
			return nil
		}
		i := data.Index(draft.ID)
		if i < 0 || data.Entries[i] != original {
			return errors.New("文章テンプレートが変更されました。開き直してください")
		}
		data.Entries[i] = draft
		savedID = draft.ID
		return nil
	})
	if err != nil {
		return err
	}
	a.clearTextTemplateInline()
	if a.textTemplates.collapsed != nil {
		delete(a.textTemplates.collapsed, draft.Folder)
	}
	a.textTemplates.folder = draft.Folder
	a.textTemplates.selected = savedID
	a.bumpPanels()
	return nil
}

func (a *application) commitInlineFolder(root, oldFolder, rawName string) error {
	name := strings.TrimSpace(rawName)
	if name == "未分類" {
		return errors.New("「未分類」は既定の保存先です。別の名前を入力してください")
	}
	if oldFolder != "" && name == oldFolder {
		a.clearTextTemplateInline()
		a.bumpPanels()
		return nil
	}
	err := a.editTextTemplates(root, func(data *document.TextTemplates) error {
		if oldFolder == "" {
			data.Folders = append(data.Folders, name)
			return nil
		}
		i := slices.Index(data.Folders, oldFolder)
		if i < 0 {
			return errors.New("変更するフォルダーが見つかりません")
		}
		data.Folders[i] = name
		if j := slices.Index(data.FolderOrder, oldFolder); j >= 0 {
			data.FolderOrder[j] = name
		}
		for k := range data.Entries {
			if data.Entries[k].Folder == oldFolder {
				data.Entries[k].Folder = name
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if a.textTemplates.collapsed != nil && oldFolder != "" {
		if a.textTemplates.collapsed[oldFolder] {
			delete(a.textTemplates.collapsed, oldFolder)
			a.textTemplates.collapsed[name] = true
		}
	}
	a.clearTextTemplateInline()
	a.textTemplates.folder = name
	a.bumpPanels()
	return nil
}

func (a *application) moveTextTemplateFolder(root, folder string, delta int) {
	err := a.editTextTemplates(root, func(data *document.TextTemplates) error {
		order := data.OrderedFolders()
		i := slices.Index(order, folder)
		if i < 0 || i+delta < 0 || i+delta >= len(order) {
			return nil
		}
		order[i], order[i+delta] = order[i+delta], order[i]
		data.FolderOrder = order
		return nil
	})
	if err != nil {
		a.showToast(err.Error())
		return
	}
	a.bumpPanels()
}

func (a *application) reorderTextTemplateFolder(root, srcFolder, dstFolder string, after bool) {
	if srcFolder == dstFolder {
		return
	}
	err := a.editTextTemplates(root, func(data *document.TextTemplates) error {
		order := data.OrderedFolders()
		srcIdx := slices.Index(order, srcFolder)
		if srcIdx < 0 {
			return nil
		}
		order = slices.Delete(order, srcIdx, srcIdx+1)
		dstIdx := slices.Index(order, dstFolder)
		if dstIdx < 0 {
			return nil
		}
		if after {
			dstIdx++
		}
		order = slices.Insert(order, dstIdx, srcFolder)
		data.FolderOrder = order
		return nil
	})
	if err != nil {
		a.showToast(err.Error())
		return
	}
	a.bumpPanels()
}

func (a *application) moveTextTemplateEntry(root, entryID, dstFolder, targetEntryID string, after bool) {
	if entryID == "" || entryID == targetEntryID {
		return
	}
	err := a.editTextTemplates(root, func(data *document.TextTemplates) error {
		srcIdx := data.Index(entryID)
		if srcIdx < 0 {
			return nil
		}
		entry := data.Entries[srcIdx]
		entry.Folder = dstFolder
		entries := slices.Delete(slices.Clone(data.Entries), srcIdx, srcIdx+1)
		if targetEntryID == "" {
			// Append to the end of the destination folder (or end of list).
			entries = append(entries, entry)
		} else {
			dstIdx := slices.IndexFunc(entries, func(e document.TextTemplate) bool { return e.ID == targetEntryID })
			if dstIdx < 0 {
				entries = append(entries, entry)
			} else {
				if after {
					dstIdx++
				}
				entries = slices.Insert(entries, dstIdx, entry)
			}
		}
		data.Entries = entries
		return nil
	})
	if err != nil {
		a.showToast(err.Error())
		return
	}
	if a.textTemplates.collapsed != nil {
		delete(a.textTemplates.collapsed, dstFolder)
	}
	a.textTemplates.folder = dstFolder
	a.bumpPanels()
}

func (a *application) duplicateTextTemplate(root string, entry document.TextTemplate) {
	var createdID string
	err := a.editTextTemplates(root, func(data *document.TextTemplates) error {
		dup := entry
		dup.ID = rand.Text()
		dup.Title = strings.TrimSpace(entry.Title) + " のコピー"
		idx := data.Index(entry.ID)
		if idx >= 0 {
			data.Entries = slices.Insert(data.Entries, idx+1, dup)
		} else {
			data.Entries = append(data.Entries, dup)
		}
		createdID = dup.ID
		return nil
	})
	if err != nil {
		a.showToast(err.Error())
		return
	}
	a.textTemplates.selected = createdID
	a.bumpPanels()
}

func (a *application) moveTextTemplateToFolder(root string, entry document.TextTemplate, targetFolder string) {
	if entry.Folder == targetFolder {
		return
	}
	a.moveTextTemplateEntry(root, entry.ID, targetFolder, "", false)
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
			if j := slices.Index(data.FolderOrder, d.oldFolder); j >= 0 {
				data.FolderOrder[j] = draft.Title
			}
			for k := range data.Entries {
				if data.Entries[k].Folder == d.oldFolder {
					data.Entries[k].Folder = draft.Title
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if a.textTemplates.collapsed != nil && d.oldFolder != "" {
			if a.textTemplates.collapsed[d.oldFolder] {
				delete(a.textTemplates.collapsed, d.oldFolder)
				a.textTemplates.collapsed[draft.Title] = true
			}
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
		if a.textTemplates.collapsed != nil {
			delete(a.textTemplates.collapsed, draft.Folder)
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
		primaryLabel: "削除", secondLabel: "キャンセル", danger: true, confirm: func() {
			err := a.editTextTemplates(root, func(data *document.TextTemplates) error {
				if folder != "" {
					i := slices.Index(data.Folders, folder)
					if i < 0 {
						return errors.New("削除するフォルダーが見つかりません")
					}
					data.Folders = slices.Delete(data.Folders, i, i+1)
					for k := range data.Entries {
						if data.Entries[k].Folder == folder {
							data.Entries[k].Folder = ""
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
				if a.textTemplates.folder == folder {
					a.textTemplates.folder = ""
				}
				if a.textTemplates.editingFolder == folder {
					a.textTemplates.editingFolder = ""
				}
				if a.textTemplates.collapsed != nil {
					delete(a.textTemplates.collapsed, folder)
				}
			} else {
				if a.textTemplates.selected == entry.ID {
					a.textTemplates.selected = ""
				}
				if a.textTemplates.editingID == entry.ID {
					a.textTemplates.editingID = ""
				}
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

func textTemplateSnippet(body string) string {
	fields := strings.Fields(body)
	if len(fields) == 0 {
		return ""
	}
	return strings.Join(fields, " ")
}

func textTemplateCharCount(body string) int {
	n := 0
	for _, r := range body {
		if r != '\r' && r != '\n' {
			n++
		}
	}
	return n
}

func textTemplateLineCount(body string) int {
	if body == "" {
		return 0
	}
	norm := strings.ReplaceAll(body, "\r\n", "\n")
	return strings.Count(norm, "\n") + 1
}

func textTemplateMatchesQuery(entry document.TextTemplate, query string) bool {
	if query == "" {
		return true
	}
	q := strings.ToLower(query)
	return strings.Contains(strings.ToLower(entry.Title), q) ||
		strings.Contains(strings.ToLower(entry.Body), q) ||
		strings.Contains(strings.ToLower(textTemplateFolderLabel(entry.Folder)), q)
}

func textTemplateOrderedEntries(data document.TextTemplates) []document.TextTemplate {
	folders := data.OrderedFolders()
	result := make([]document.TextTemplate, 0, len(data.Entries))
	for _, folder := range folders {
		for _, entry := range data.Entries {
			if entry.Folder == folder {
				result = append(result, entry)
			}
		}
	}
	return result
}

func textTemplateAccentText() s.Color {
	onAccent := s.Palette.AccentText
	if onAccent == (s.Color{}) {
		onAccent = s.Palette.Background
	}
	return onAccent
}

func (a *application) textTemplateToggleFolder(folder string) {
	t := &a.textTemplates
	if t.collapsed == nil {
		t.collapsed = map[string]bool{}
	}
	if t.collapsed[folder] {
		delete(t.collapsed, folder)
	} else {
		t.collapsed[folder] = true
	}
	a.bumpPanels()
}

func (a *application) textTemplateFolderDrop(header ui.Element, root, folder string) {
	accent := ui.Current().Theme().Accent
	_, controlRadius, _ := a.textTemplateRadii()
	borderRadius := min(float32(10), controlRadius)
	isAfter := func(at ui.Point) bool {
		_, y, ok := header.WindowToLocal(at.X, at.Y)
		if !ok {
			return false
		}
		return y >= header.LayoutBounds().H/2
	}
	var over, overFolder, after bool
	header.OnDragOver(func(drag textTemplateDrag, in bool) {
		if drag.isFolder && drag.folder == folder {
			over = false
			header.Repaint()
			return
		}
		over = in
		overFolder = drag.isFolder
		header.Repaint()
	}).OnDragMove(func(drag textTemplateDrag, at ui.Point) {
		if drag.isFolder && drag.folder == folder {
			return
		}
		next := isAfter(at)
		if !over || overFolder != drag.isFolder || next != after {
			over, overFolder, after = true, drag.isFolder, next
			header.Repaint()
		}
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !over {
			return
		}
		if !overFolder {
			// Dropping a template onto a folder header moves it into that folder.
			p.Border(ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}, accent, 1.5, borderRadius)
			return
		}
		y := r.Y
		if after {
			y = r.Y + r.H - 2
		}
		p.Fill(ui.Rect{X: r.X + 4, Y: y, W: r.W - 8, H: 2}, accent, 1)
	}).OnDrop(func(drag textTemplateDrag, at ui.Point) {
		over = false
		header.Repaint()
		if drag.isFolder {
			a.reorderTextTemplateFolder(root, drag.folder, folder, isAfter(at))
		} else {
			a.moveTextTemplateEntry(root, drag.entryID, folder, "", false)
		}
	})
}

func (a *application) textTemplateFolderBodyDrop(body ui.Element, root, folder string) {
	accent := ui.Current().Theme().Accent
	cardRadius, _, _ := a.textTemplateRadii()
	var over bool
	body.OnDragOver(func(drag textTemplateDrag, in bool) {
		if drag.isFolder || drag.folder == folder {
			over = false
			body.Repaint()
			return
		}
		over = in
		body.Repaint()
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !over {
			return
		}
		p.Border(ui.Rect{X: r.X + 14, Y: r.Y + 1, W: max(0, r.W-16), H: max(0, r.H-2)}, accent, 1.5, cardRadius)
	}).OnDrop(func(drag textTemplateDrag, _ ui.Point) {
		over = false
		body.Repaint()
		if !drag.isFolder {
			a.moveTextTemplateEntry(root, drag.entryID, folder, "", false)
		}
	})
}

func (a *application) textTemplateEntryDrop(el ui.Element, root string, target document.TextTemplate) {
	accent := ui.Current().Theme().Accent
	isAfter := func(at ui.Point) bool {
		_, y, ok := el.WindowToLocal(at.X, at.Y)
		if !ok {
			return false
		}
		return y >= el.LayoutBounds().H/2
	}
	var over, after bool
	el.OnDragOver(func(drag textTemplateDrag, in bool) {
		if drag.isFolder || drag.entryID == target.ID {
			over = false
			el.Repaint()
			return
		}
		over = in
		el.Repaint()
	}).OnDragMove(func(drag textTemplateDrag, at ui.Point) {
		if drag.isFolder || drag.entryID == target.ID {
			return
		}
		next := isAfter(at)
		if !over || next != after {
			over, after = true, next
			el.Repaint()
		}
	}).DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !over {
			return
		}
		y := r.Y - 1
		if after {
			y = r.Y + r.H - 1
		}
		p.Fill(ui.Rect{X: r.X + 2, Y: y, W: max(0, r.W-4), H: 2}, accent, 1)
	}).OnDrop(func(drag textTemplateDrag, at ui.Point) {
		over = false
		el.Repaint()
		if !drag.isFolder && drag.entryID != target.ID {
			a.moveTextTemplateEntry(root, drag.entryID, target.Folder, target.ID, isAfter(at))
		}
	})
}

func (a *application) textTemplateRadii() (card, control, btn float32) {
	card = max(0, a.palette.def.radiusCard)
	control = max(0, a.palette.def.radiusControl)
	btn = max(0, a.palette.def.radiusBtn)
	return card, control, btn
}

func (a *application) textTemplatePanel(disabled bool) {
	t := &a.textTemplates
	querySig := bindFieldSynced(&t.query, a.ui.panels)
	strongBorder := s.Palette.TextMuted.Alpha(.38)
	faintInk := s.Palette.TextMuted.Alpha(.78)

	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		// Compact single-row toolbar: search box + add + more menu.
		_, _, btnRadius := a.textTemplateRadii()
		_, _, _, captureBg := a.ideaSurfaces()
		ui.Row().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 10), s.Gap(6), s.Align(s.Center),
			s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			searchPadX := float32(7)
			if btnRadius >= 13 {
				searchPadX = 10
			}
			searchBox := ui.Row().Key("text template search").Style(
				s.Grow(1), s.MinWidth(0), s.Height(26), s.Padding(0, searchPadX), s.Gap(5), s.Align(s.Center),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(btnRadius),
				s.Background(captureBg),
				s.FocusWithin(s.BorderColor(strongBorder)),
			)
			searchBox.Children(func() {
				panelIcon("search", 12, faintInk)
				input := ui.TextInputBase(querySig)
				input.Placeholder("テンプレートを検索…")
				input.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape && k.Text() != "" {
						t.query = ""
						querySig.Set("")
						k.SetText("")
						return true
					}
					return false
				})
				input.Label("テンプレートを検索").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.FontSize(12)).Disabled(disabled)
			})

			addBtn := panelButton("新規テンプレート", 26, 26, disabled).Key("text template add").Style(
				s.Radius(btnRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Background(s.Palette.Surface),
				styleHoverPressed(s.Background(s.Palette.SurfaceHover), s.BorderColor(strongBorder)),
			)
			addBtn.Children(func() {
				panelIcon("plus", 13, s.Palette.Text)
			}).OnClick(func() {
				a.startInlineCreateTemplate(t.folder)
			})

			moreBtn := panelButton("テンプレートの操作", 26, 26, disabled).Key("text template more").Style(
				s.Radius(btnRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Background(s.Palette.Surface),
				styleHoverPressed(s.Background(s.Palette.SurfaceHover), s.BorderColor(strongBorder)),
			)
			moreBtn.Children(func() {
				panelIcon("idea-more", 14, s.Palette.TextMuted)
			}).PopoverMenuButton(func(m *ui.Menu) {
				hasLib := a.textTemplateLibrary() != "" && t.err == nil
				m.Item("新規テンプレート…").Disabled(!hasLib).OnClick(func() {
					a.startInlineCreateTemplate(t.folder)
				})
				m.Item("選択範囲から登録…").Disabled(!hasLib).OnClick(a.registerSelectedTextTemplate)
				m.Separator()
				m.Item("フォルダーを作成…").Disabled(!hasLib).OnClick(a.startInlineCreateFolder)
				m.Item("フォルダーを並べ替え…").Disabled(!hasLib || len(t.data.Folders) == 0).OnClick(a.openTextTemplateFolderOrder)
			})
		})

		// Reactive tree list + inline editors + footer.
		ui.Dynamic(func() {
			_ = a.ui.panels.Get()
			q := strings.TrimSpace(querySig.Get())
			faint := s.Palette.TextMuted.Alpha(.72)
			ground, _, _, _ := a.ideaSurfaces()

			if a.textTemplateLibrary() == "" {
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Background(ground), s.Padding(18, 14), s.Gap(6)).Children(func() {
					ui.Text(textTemplateNeedsLibrary).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			if t.err != nil {
				ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Background(ground), s.Padding(14)).Children(func() {
					ui.Text(t.err.Error()).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
				})
				return
			}

			root := t.root
			folders := t.data.OrderedFolders()

			// Inline folder creation bar right beneath the toolbar.
			if t.creatingFolder {
				a.textTemplateInlineFolderBar(root, disabled)
			}

			ui.ScrollView().Key("text template entries").Style(s.Grow(1), s.MinHeight(40), s.Background(ground), s.Padding(8, 10, 12)).
				ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:text-templates:" + root)).Children(func() {
				if q == "" && !t.creating && len(t.data.Entries) == 0 && len(t.data.Folders) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(24, 12), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text("文章テンプレートがありません").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						ui.Row().Style(s.Gap(6), s.Wrap(true), s.Justify(s.Center)).Children(func() {
							a.textTemplatePrimaryButton("新規テンプレート", disabled).OnClick(func() {
								a.startInlineCreateTemplate("")
							})
							a.textTemplateSubtleButton("選択範囲から登録", disabled).OnClick(a.registerSelectedTextTemplate)
						})
					})
					return
				}

				renderedAny := false
				for folderIdx, folder := range folders {
					folder := folder
					folderIdx := folderIdx
					var items []document.TextTemplate
					for _, entry := range t.data.Entries {
						if entry.Folder == folder && textTemplateMatchesQuery(entry, q) {
							items = append(items, entry)
						}
					}
					creatingHere := t.creating && t.createFolder == folder
					if q != "" && len(items) == 0 && !creatingHere {
						continue
					}
					renderedAny = true
					a.textTemplateFolderSection(root, folder, folderIdx, len(folders), folders, items, q != "", creatingHere, disabled)
				}
				if !renderedAny {
					ui.Column().Style(s.Width(s.Fill), s.Padding(24, 12), s.Align(s.Center)).Children(func() {
						ui.Text("一致する文章テンプレートがありません").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				}
			})

			// Slim footer bar with hint and total count (padded on right to clear resize grip).
			ui.Row().Style(
				s.Width(s.Fill), s.Height(26), s.NoShrink(true),
				s.Padding(0, 22, 0, 10), s.Gap(8), s.Align(s.Center),
				s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0),
			).Children(func() {
				ui.Text("ドラッグで並替 · ダブルクリックで挿入").Style(s.FontSize(11), s.TextColor(faint), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
				ui.Textf("%d件", len(t.data.Entries)).Style(s.FontSize(11), s.TextColor(faint), s.SingleLine(true), s.NoShrink(true))
			})
		})
	})
}

func (a *application) textTemplateInlineFolderBar(root string, disabled bool) {
	_, _, btnRadius := a.textTemplateRadii()
	nameSig := ui.NewSignal("")
	errSig := ui.NewSignal("")
	submit := func() {
		if err := a.commitInlineFolder(root, "", nameSig.Peek()); err != nil {
			errSig.Set(err.Error())
		}
	}
	cancel := func() {
		a.clearTextTemplateInline()
		a.bumpPanels()
	}
	ui.Column().Key("inline-create-folder").Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(8, 10), s.Gap(6),
		s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			panelIcon("folder", 14, s.Palette.TextMuted)
			inp := ui.TextInput(nameSig).Placeholder("新しいフォルダー名…").OnSubmit(submit)
			inp.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					cancel()
					return true
				}
				return false
			})
			inp.Label("フォルダー名").AutoFocus().Style(s.Grow(1), s.MinWidth(0), s.Height(26), s.FontSize(12)).Disabled(disabled)
			a.textTemplatePrimaryButton("作成", disabled).Disabled(func() bool {
				return disabled || strings.TrimSpace(nameSig.Get()) == ""
			}).OnClick(submit)
			panelIconButton("close", "作成をキャンセル", 24, 24, btnRadius, disabled, false).OnClick(cancel)
		})
		ui.Show(func() bool { return errSig.Get() != "" }, func() {
			ui.Text(errSig).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
		})
	})
}

func (a *application) textTemplateInlineCard(root string, isNew bool, initial document.TextTemplate, disabled bool) {
	cardRadius, _, _ := a.textTemplateRadii()
	_, cardSurface, _, _ := a.ideaSurfaces()
	titleSig := ui.NewSignal(initial.Title)
	bodySig := ui.NewSignal(initial.Body)
	folderSig := ui.NewSignal(textTemplateFolderLabel(initial.Folder))
	errSig := ui.NewSignal("")

	canSave := func() bool {
		return !disabled && strings.TrimSpace(titleSig.Get()) != "" && strings.TrimSpace(bodySig.Get()) != ""
	}
	save := func() {
		if err := a.commitInlineTemplate(root, isNew, initial, titleSig.Peek(), bodySig.Peek(), textTemplateFolderValue(folderSig.Peek())); err != nil {
			errSig.Set(err.Error())
		}
	}
	cancel := func() {
		a.clearTextTemplateInline()
		a.bumpPanels()
	}

	key := "inline-create-entry"
	if !isNew {
		key = "inline-edit:" + initial.ID
	}
	padX := float32(10)
	if cardRadius >= 14 {
		padX = 12
	}

	card := ui.Column().Key(key).Role(ui.RoleGroup).Label("文章テンプレートを編集").Style(
		s.Width(s.Fill), s.NoShrink(true), s.Margin(2, 0),
		s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
		s.Background(cardSurface), s.Padding(10, padX), s.Gap(7), s.Overflow(s.Clip),
	)
	if a.textTemplates.revealKey == key {
		a.textTemplates.revealKey = ""
		card.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
	card.Children(func() {
		titleInput := ui.TextInput(titleSig).Placeholder("タイトル…").OnSubmit(save)
		titleInput.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape {
				cancel()
				return true
			}
			return false
		})
		titleInput.Label("タイトル").AutoFocus().Style(s.Width(s.Fill), s.Height(28), s.FontSize(12)).Disabled(disabled)

		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Select(folderSig, textTemplateFolderLabels(a.textTemplates.data)).Label("保存先フォルダー").
				Style(s.Grow(1), s.MinWidth(0), s.Height(26), s.FontSize(11)).Disabled(disabled)
			ui.Text(func() string {
				v := bodySig.Get()
				return fmt.Sprintf("%d行 · %d字", textTemplateLineCount(v), textTemplateCharCount(v))
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.NoShrink(true)).Role(ui.RoleNone)
		})

		ta := ui.TextArea(bodySig)
		ta.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && (k.Mods&ui.Cmd) != 0 {
				bodySig.Set(k.Text())
				save()
				return true
			}
			if k.Key == ui.KeyEscape {
				cancel()
				return true
			}
			return false
		})
		ta.Label("文章").Style(s.Width(s.Fill), s.Height(108), s.FontSize(12), s.LineHeight(1.55)).Disabled(disabled)

		ui.Show(func() bool { return errSig.Get() != "" }, func() {
			ui.Text(errSig).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("Ctrl+Enterで保存").Style(s.FontSize(10.5), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
			a.textTemplateSubtleButton("キャンセル", disabled).OnClick(cancel)
			a.textTemplatePrimaryButton("保存", false).Disabled(func() bool { return !canSave() }).OnClick(save)
		})
	})
}

func (a *application) textTemplateFolderSection(root, folder string, folderIdx, folderCount int, allFolders []string, items []document.TextTemplate, searching, creatingHere, disabled bool) {
	t := &a.textTemplates
	faint := s.Palette.TextMuted.Alpha(.72)
	label := textTemplateFolderLabel(folder)
	collapsed := !searching && !creatingHere && t.collapsed[folder]
	renamingHere := folder != "" && t.editingFolder == folder
	_, controlRadius, btnRadius := a.textTemplateRadii()
	headerRadius := min(float32(10), controlRadius)

	populateFolderMenu := func(m *ui.Menu) {
		a.contextMenuStyle(m)
		menuui.Item(m, "このフォルダーに新規作成…").OnClick(func() {
			a.startInlineCreateTemplate(folder)
		})
		m.Separator()
		menuui.Item(m, "フォルダー名を変更…").Disabled(folder == "").OnClick(func() {
			a.startInlineRenameFolder(folder)
		})
		menuui.Item(m, "上へ移動").Disabled(folderIdx == 0).OnClick(func() {
			a.moveTextTemplateFolder(root, folder, -1)
		})
		menuui.Item(m, "下へ移動").Disabled(folderIdx >= folderCount-1).OnClick(func() {
			a.moveTextTemplateFolder(root, folder, 1)
		})
		menuui.Item(m, "フォルダーを並べ替え…").Disabled(len(t.data.Folders) == 0).OnClick(a.openTextTemplateFolderOrder)
		m.Separator()
		menuui.Item(m, "フォルダーを削除…").Disabled(folder == "").OnClick(func() {
			a.deleteTextTemplateItem(root, folder, document.TextTemplate{})
		})
	}

	sectionMarginTop := float32(8)
	if folderIdx == 0 {
		sectionMarginTop = 0
	}

	if renamingHere {
		nameSig := ui.NewSignal(folder)
		errSig := ui.NewSignal("")
		submit := func() {
			if err := a.commitInlineFolder(root, folder, nameSig.Peek()); err != nil {
				errSig.Set(err.Error())
			}
		}
		cancel := func() {
			a.clearTextTemplateInline()
			a.bumpPanels()
		}
		ui.Column().Key("folder-rename:"+folder).Style(s.Width(s.Fill), s.Margin(sectionMarginTop, 0, 2, 0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(2, 4), s.Gap(4), s.Align(s.Center)).Children(func() {
				panelIcon("folder", 13, s.Palette.TextMuted)
				inp := ui.TextInput(nameSig).OnSubmit(submit)
				inp.OnTextKey(func(k ui.TextKey) bool {
					if k.Key == ui.KeyEscape {
						cancel()
						return true
					}
					return false
				})
				inp.Label("フォルダー名").AutoFocus().Style(s.Grow(1), s.MinWidth(0), s.Height(24), s.FontSize(12)).Disabled(disabled)
				a.textTemplatePrimaryButton("保存", disabled).Disabled(func() bool {
					return disabled || strings.TrimSpace(nameSig.Get()) == ""
				}).OnClick(submit)
				panelIconButton("close", "キャンセル", 24, 24, btnRadius, disabled, false).OnClick(cancel)
			})
			ui.Show(func() bool { return errSig.Get() != "" }, func() {
				ui.Text(errSig).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.Padding(0, 6)).Role(ui.RoleAlert)
			})
		})
	} else {
		header := ui.Row().Key("folder-header:"+folder).Group().Style(
			s.Width(s.Fill), s.Height(26), s.NoShrink(true),
			s.Margin(sectionMarginTop, 0, 2, 0), s.Padding(0, 4, 0, 4), s.Gap(4),
			s.Align(s.Center), s.Radius(headerRadius),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
		)
		if !disabled {
			header.ContextMenu(populateFolderMenu)
			if !searching {
				a.textTemplateFolderDrop(header, root, folder)
			}
		}
		header.Children(func() {
			toggle := ui.ButtonBase().Role(ui.RoleTreeItem).Level(1).Label(label).Expanded(!collapsed).
				Disabled(disabled).FocusRingOffset(-2).KeepFocus().
				Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(5), s.Align(s.Center), s.Justify(s.Start)).
				OnClick(func() {
					if !searching {
						a.textTemplateToggleFolder(folder)
					}
				})
			if !disabled && !searching {
				toggle.Drag(textTemplateDrag{isFolder: true, folder: folder})
			}
			toggle.Children(func() {
				chev := "chevron-down"
				if collapsed {
					chev = "chevron-right"
				}
				panelIcon(chev, 11, faint)
				panelIcon("folder", 13, faint)
				ui.Text(label).Style(s.FontSize(11), s.FontWeight(700), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1)).Role(ui.RoleNone)
				ui.Textf("%d", len(items)).Style(s.FontSize(11), s.TextColor(faint), s.SingleLine(true), s.NoShrink(true)).Role(ui.RoleNone)
			})

			addHere := panelButton(fmt.Sprintf("「%s」に新規作成", label), 22, 22, disabled).
				Style(
					s.Radius(btnRadius), s.Opacity(0),
					s.GroupHover(s.Opacity(1)), s.Hover(s.Opacity(1), s.Background(s.Palette.Surface)), s.Focused(s.Opacity(1)),
				)
			addHere.Children(func() {
				panelIcon("plus", 12, s.Palette.TextMuted)
			}).OnClick(func() {
				a.startInlineCreateTemplate(folder)
			})

			menuBtn := panelButton(fmt.Sprintf("「%s」の操作", label), 22, 22, disabled).
				Style(
					s.Radius(btnRadius), s.Opacity(0),
					s.GroupHover(s.Opacity(1)), s.Hover(s.Opacity(1), s.Background(s.Palette.Surface)), s.Focused(s.Opacity(1)),
				)
			menuBtn.Children(func() {
				panelIcon("idea-more", 13, s.Palette.TextMuted)
			}).PopoverMenuButton(populateFolderMenu)
		})
	}

	if collapsed {
		return
	}

	body := ui.Column().Key("folder-body:"+folder).Style(s.Width(s.Fill), s.Padding(2, 0, 4, 16), s.Gap(6))
	guideColor := s.Palette.Border
	body.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.H > 12 {
			p.Fill(ui.Rect{X: r.X + 7, Y: r.Y + 4, W: 1.5, H: r.H - 10}, guideColor, 0.75)
		}
	})
	if !disabled && !searching {
		a.textTemplateFolderBodyDrop(body, root, folder)
	}
	body.Children(func() {
		if creatingHere {
			a.textTemplateInlineCard(root, true, document.TextTemplate{Folder: folder}, disabled)
		}
		if len(items) == 0 && !creatingHere {
			ui.Text("テンプレートがありません").Style(s.FontSize(11), s.TextColor(faint), s.Padding(3, 6))
			return
		}
		for _, entry := range items {
			a.textTemplateEntryRow(root, entry, allFolders, searching, disabled)
		}
	})
}

func (a *application) textTemplateEntryRow(root string, entry document.TextTemplate, allFolders []string, searching, disabled bool) {
	c := ui.Current()
	theme := c.Theme()
	t := &a.textTemplates
	faint := s.Palette.TextMuted.Alpha(.72)

	if t.editingID == entry.ID {
		a.textTemplateInlineCard(root, false, t.editingOriginal, disabled)
		return
	}

	expanded := t.selected == entry.ID
	cardRadius, controlRadius, btnRadius := a.textTemplateRadii()
	_, cardSurface, cardHovered, captureBg := a.ideaSurfaces()
	strongBorder := s.Palette.TextMuted.Alpha(.38)
	dragPayload := textTemplateDrag{isFolder: false, folder: entry.Folder, entryID: entry.ID}

	insertNow := func() {
		a.insertTextTemplate(root, captureTextTemplateTarget(a.textTemplateEditor()), entry)
	}

	handleRowClick := func() {
		now := c.Now()
		if t.lastClickID == entry.ID && !t.lastClickAt.IsZero() && now.Sub(t.lastClickAt) <= textTemplateDoubleClick {
			t.lastClickID = ""
			t.lastClickAt = time.Time{}
			insertNow()
			return
		}
		t.lastClickID = entry.ID
		t.lastClickAt = now
		if t.selected == entry.ID {
			t.selected = ""
		} else {
			t.selected = entry.ID
			t.revealKey = "card:" + entry.ID
		}
		a.bumpPanels()
	}

	populateEntryMenu := func(m *ui.Menu) {
		a.contextMenuStyle(m)
		menuui.Item(m, "本文へ挿入").OnClick(insertNow)
		menuui.Item(m, "編集").OnClick(func() { a.startInlineEditTemplate(entry) })
		menuui.Item(m, "複製").OnClick(func() { a.duplicateTextTemplate(root, entry) })
		if len(allFolders) > 1 {
			m.Submenu("フォルダーへ移動", func(sub *ui.Menu) {
				a.contextMenuStyle(sub)
				for _, dest := range allFolders {
					dest := dest
					sub.Item(textTemplateFolderLabel(dest)).Radio(entry.Folder == dest).OnClick(func() {
						a.moveTextTemplateToFolder(root, entry, dest)
					})
				}
			})
		}
		m.Separator()
		menuui.Item(m, "削除…").OnClick(func() { a.deleteTextTemplateItem(root, "", entry) })
	}

	if !expanded {
		padX := float32(10)
		if cardRadius >= 14 {
			padX = 12
		}
		row := ui.Row().Key("row:"+entry.ID).Group().Style(
			s.Width(s.Fill), s.NoShrink(true), s.Padding(8, padX), s.Gap(6),
			s.Align(s.Center), s.Radius(cardRadius), s.Overflow(s.Clip),
			s.Background(cardSurface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(cardHovered), s.BorderColor(strongBorder)),
		)
		if !disabled {
			// Use MyGo's directional submenu tracking for both card states,
			// matching the editor and the expanded card's menu button.
			row.PopoverMenu(populateEntryMenu)
			if !searching {
				a.textTemplateEntryDrop(row, root, entry)
			}
		}
		row.Children(func() {
			mainBtn := ui.ButtonBase().Role(ui.RoleButton).Label(entry.Title).Checked(false).
				Disabled(disabled).FocusRingOffset(-2).KeepFocus().
				Style(s.Grow(1), s.MinWidth(0), s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Center), s.Gap(3)).
				OnClick(handleRowClick)
			if !disabled && !searching {
				mainBtn.Drag(dragPayload)
			}
			mainBtn.Children(func() {
				ui.Text(entry.Title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
				if snippet := textTemplateSnippet(entry.Body); snippet != "" {
					ui.Text(snippet).Style(s.FontSize(11), s.TextColor(faint), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
				}
			})

			quickPad := float32(8)
			if btnRadius >= 13 {
				quickPad = 10
			}
			quickFill, quickInk := a.textTemplateActionFill()
			quickInsert := panelButton(fmt.Sprintf("「%s」を挿入", entry.Title), 0, 22, disabled).
				Style(
					s.Padding(0, quickPad), s.Radius(btnRadius), quickFill,
					s.Opacity(0), s.GroupHover(s.Opacity(1)), s.Hover(s.Opacity(1)), s.Focused(s.Opacity(1)),
				)
			quickInsert.Children(func() {
				ui.Text("挿入").Style(s.FontSize(11), s.FontWeight(650), s.TextColor(quickInk), s.SingleLine(true)).Role(ui.RoleNone)
			}).OnClick(insertNow)
		})
		return
	}

	// Expanded inline accordion card — matches the theme's card & control & button radii cleanly.
	padX := float32(10)
	if cardRadius >= 14 {
		padX = 12
	}
	previewRadius := min(controlRadius, max(0, cardRadius-4))
	card := ui.Column().Key("card:"+entry.ID).Style(
		s.Width(s.Fill), s.NoShrink(true), s.Margin(2, 0),
		s.Radius(cardRadius), s.BorderWidth(1), s.BorderColor(strongBorder),
		s.Background(cardSurface), s.Padding(9, padX, 10, padX), s.Gap(7), s.Overflow(s.Clip),
	)
	if a.textTemplates.revealKey == "card:"+entry.ID {
		a.textTemplates.revealKey = ""
		card.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
	if !disabled {
		card.PopoverMenu(populateEntryMenu)
		if !searching {
			a.textTemplateEntryDrop(card, root, entry)
		}
	}
	card.Children(func() {
		// Card header with accent icon, title, char count, and close button.
		head := ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6))
		head.Children(func() {
			titleBtn := ui.ButtonBase().Role(ui.RoleButton).Label(entry.Title).Checked(true).
				Disabled(disabled).FocusRingOffset(-2).KeepFocus().
				Style(s.Grow(1), s.MinWidth(0), s.Padding(2, 0), s.Gap(6), s.Align(s.Center), s.Justify(s.Start)).
				OnClick(handleRowClick)
			if !disabled && !searching {
				titleBtn.Drag(dragPayload)
			}
			titleBtn.Children(func() {
				panelIcon("textTemplate", 13, theme.Accent)
				ui.Text(entry.Title).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).Role(ui.RoleNone)
				ui.Textf("%d字", textTemplateCharCount(entry.Body)).Style(s.FontSize(11), s.TextColor(faint), s.SingleLine(true), s.NoShrink(true)).Role(ui.RoleNone)
			})
			closePreview := panelIconButton("close", "プレビューを閉じる", 22, 22, btnRadius, disabled, false)
			closePreview.OnClick(func() {
				t.selected = ""
				a.bumpPanels()
			})
		})

		// Scrollable body preview (compact 4-5 lines, concentric inner radius).
		ui.ScrollView().Key("preview:"+entry.ID).Role(ui.RoleGroup).Label("文章テンプレートのプレビュー").
			Style(
				s.Width(s.Fill), s.MaxHeight(104), s.MinHeight(36), s.Shrink(1),
				s.Padding(7, 10), s.Background(captureBg),
				s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(previewRadius),
			).ScrollbarAxes(false, true).Children(func() {
			ui.Text(entry.Body).Style(s.FontSize(12), s.LineHeight(1.55), s.Width(s.Fill), s.TextColor(s.Palette.Text))
		})

		// Action row: Edit (inline!) & More on left, Primary Insert on right (unified radiusBtn).
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			a.textTemplateSubtleButton("編集", disabled).OnClick(func() {
				a.startInlineEditTemplate(entry)
			})
			moreBtn := panelButton(fmt.Sprintf("「%s」のその他の操作", entry.Title), 26, 26, disabled).Style(
				s.Radius(btnRadius),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Background(cardSurface),
				styleHoverPressed(s.Background(s.Palette.SurfaceHover), s.BorderColor(strongBorder)),
			)
			moreBtn.Children(func() {
				panelIcon("idea-more", 13, s.Palette.TextMuted)
			}).PopoverMenuButton(populateEntryMenu)
			ui.Box().Style(s.Grow(1))
			a.textTemplatePrimaryButton("挿入", disabled).OnClick(insertNow)
		})
	})
}

func (a *application) textTemplateActionFill() (s.Attr, s.Color) {
	if a.palette.actionGrad != nil {
		ink := a.palette.actionText
		if ink == (s.Color{}) {
			ink = textTemplateAccentText()
		}
		return ui.GradientFill(*a.palette.actionGrad), ink
	}
	return s.Background(s.Palette.Accent), textTemplateAccentText()
}

func (a *application) textTemplatePrimaryButton(label string, disabled bool) ui.Element {
	_, _, btnRadius := a.textTemplateRadii()
	fillAttr, onAccent := a.textTemplateActionFill()
	padX := float32(10)
	if btnRadius >= 13 {
		padX = 12
	}
	return panelButton(label, 0, 26, disabled).Style(
		s.Padding(0, padX), s.Gap(5), s.Radius(btnRadius), fillAttr,
		s.Disabled(s.Opacity(.5)),
	).Children(func() {
		if label == "挿入" {
			panelIcon("insert", 12, onAccent)
		}
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(onAccent), s.SingleLine(true)).Role(ui.RoleNone)
	})
}

func (a *application) textTemplateSubtleButton(label string, disabled bool) ui.Element {
	_, _, btnRadius := a.textTemplateRadii()
	_, cardSurface, _, _ := a.ideaSurfaces()
	strongBorder := s.Palette.TextMuted.Alpha(.38)
	padX := float32(9)
	if btnRadius >= 13 {
		padX = 11
	}
	return panelButton(label, 0, 26, disabled).Style(
		s.Padding(0, padX), s.Radius(btnRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(cardSurface),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(strongBorder)), s.Disabled(s.Opacity(.5)),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.SingleLine(true)).Role(ui.RoleNone)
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
		dialogWidth := float32(500)
		if d.folderEdit || d.folderOrder != nil {
			dialogWidth = 440
		}
		cardRadius, controlRadius, btnRadius := a.textTemplateRadii()
		dialogRadius := min(float32(16), cardRadius)
		panel.Key("text template editor").Label(title).Style(
			s.Width(dialogWidth),
			s.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
			s.MaxHeight(func() float32 { return max(0, size.Get().Height-32) }),
			s.Background(p.band), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Radius(dialogRadius), s.Overflow(s.Clip),
		)
		applyThemeShadow(panel, a.palette.def.shadowModal)
		if d.folderOrder != nil {
			a.textTemplateFolderOrderView(p, title, *d)
			return
		}
		errText := ui.NewSignal("")
		name := ui.NewSignal(d.draft.Title)
		body := ui.NewSignal(d.draft.Body)
		folder := ui.NewSignal(textTemplateFolderLabel(d.draft.Folder))
		folderRev := ui.NewSignal(uint64(0))
		addingFolder := ui.NewSignal(false)
		newFolderName := ui.NewSignal("")

		canSave := func() bool {
			if strings.TrimSpace(name.Get()) == "" {
				return false
			}
			if !d.folderEdit && strings.TrimSpace(body.Get()) == "" {
				return false
			}
			return true
		}
		save := func() {
			draft := *d
			draft.draft.Title = name.Peek()
			draft.draft.Body = body.Peek()
			draft.draft.Folder = textTemplateFolderValue(folder.Peek())
			if err := a.saveTextTemplateDialog(draft); err != nil {
				errText.Set(err.Error())
			}
		}
		addInlineFolder := func() {
			fn := strings.TrimSpace(newFolderName.Peek())
			if fn == "" {
				errText.Set("フォルダー名を入力してください")
				return
			}
			if fn == "未分類" {
				errText.Set("「未分類」は既定の保存先です。別の名前を入力してください")
				return
			}
			if err := a.editTextTemplates(d.root, func(data *document.TextTemplates) error {
				data.Folders = append(data.Folders, fn)
				return nil
			}); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			folderRev.Update(func(n uint64) uint64 { return n + 1 })
			folder.Set(fn)
			newFolderName.Set("")
			addingFolder.Set(false)
			a.bumpPanels()
		}

		// Dialog header
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(12, 14, 12, 16), s.Align(s.Center), s.Gap(8),
			s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(650), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleHeading)
			panelIconButton("close", "閉じる", 26, 26, btnRadius, false, false).OnClick(a.closeTextTemplateDialog)
		})

		// Dialog body
		ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Column().Style(s.Padding(14, 16), s.Gap(12)).Children(func() {
				if d.folderEdit {
					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						ui.Text("フォルダー名").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
						input := ui.TextInput(name).Placeholder("例：シリーズA").OnSubmit(save)
						input.Label("フォルダー名").AutoFocus().Style(s.Height(32), s.Width(s.Fill), s.FontSize(13))
					})
				} else {
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.End)).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
							ui.Text("タイトル").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
							input := ui.TextInput(name).Placeholder("例：章末の案内").OnSubmit(save)
							input.Label("タイトル").AutoFocus().Style(s.Height(32), s.Width(s.Fill), s.FontSize(13))
						})
						ui.Column().Style(s.Width(188), s.NoShrink(true), s.Gap(5)).Children(func() {
							ui.Text("保存先フォルダー").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
							ui.Row().Style(s.Width(s.Fill), s.Gap(4), s.Align(s.Center)).Children(func() {
								ui.Dynamic(func() {
									_ = folderRev.Get()
									opts := textTemplateFolderLabels(a.textTemplates.data)
									ui.Select(folder, opts).Label("保存先フォルダー").Style(s.Height(32), s.Grow(1), s.MinWidth(0), s.FontSize(12))
								})
								addFolderBtn := panelButton("新しいフォルダーを追加", 32, 32, false).Style(
									s.Radius(btnRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
									s.Background(s.Palette.Surface),
									styleHoverPressed(s.Background(s.Palette.SurfaceHover)),
								)
								addFolderBtn.Children(func() {
									panelIcon("plus", 14, s.Palette.Text)
								}).OnClick(func() {
									addingFolder.Set(!addingFolder.Peek())
								})
							})
						})
					})

					ui.Show(addingFolder.Get, func() {
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(8), s.Gap(6), s.Align(s.Center),
							s.Radius(controlRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
						).Children(func() {
							nfInput := ui.TextInput(newFolderName).Placeholder("新しいフォルダー名…").OnSubmit(addInlineFolder)
							nfInput.Label("新しいフォルダー名").AutoFocus().Style(s.Height(28), s.Grow(1), s.MinWidth(0), s.FontSize(12))
							a.textTemplatePrimaryButton("追加", false).OnClick(addInlineFolder)
							a.textTemplateSubtleButton("閉じる", false).OnClick(func() {
								addingFolder.Set(false)
								newFolderName.Set("")
							})
						})
					})

					ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text("文章").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.TextMuted), s.Grow(1)).Role(ui.RoleNone)
							ui.Text(func() string {
								v := body.Get()
								return fmt.Sprintf("%d行 · %d文字", textTemplateLineCount(v), textTemplateCharCount(v))
							}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
						})
						ta := ui.TextArea(body)
						ta.OnTextKey(func(k ui.TextKey) bool {
							if k.Key == ui.KeyEnter && (k.Mods&ui.Cmd) != 0 {
								body.Set(k.Text())
								save()
								return true
							}
							return false
						})
						ta.Label("文章").Style(s.Height(180), s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.55))
					})
				}
				ui.Show(func() bool { return errText.Get() != "" }, func() {
					ui.Text(errText).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
				})
			})
		})

		// Dialog footer
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.Align(s.Center),
			s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0), s.Background(s.Palette.Surface),
		).Children(func() {
			if !d.folderEdit {
				ui.Text("Ctrl+Enter で保存").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1)).Role(ui.RoleNone)
			} else {
				ui.Box().Style(s.Grow(1))
			}
			setupButton(p, "キャンセル", false, false).OnClick(a.closeTextTemplateDialog)
			setupButton(p, "保存", false, true).Disabled(func() bool { return !canSave() }).OnClick(save)
		})
	})
}

func (a *application) textTemplateFolderOrderView(p portalPalette, title string, d textTemplateDialog) {
	_, controlRadius, btnRadius := a.textTemplateRadii()
	order := slices.Clone(d.folderOrder)
	revision := ui.NewSignal(uint64(0))
	errText := ui.NewSignal("")
	counts := map[string]int{}
	for _, entry := range a.textTemplates.data.Entries {
		counts[entry.Folder]++
	}
	move := func(folder string, delta int) {
		i := slices.Index(order, folder)
		if i >= 0 && i+delta >= 0 && i+delta < len(order) {
			order[i], order[i+delta] = order[i+delta], order[i]
			revision.Update(func(n uint64) uint64 { return n + 1 })
		}
	}
	ui.Column().Style(s.Width(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
		// Header
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(12, 14, 12, 16), s.Align(s.Center), s.Gap(8),
			s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(650), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleHeading)
				ui.Text("パネルと候補に表示するフォルダーの順番を変更します").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
			})
			panelIconButton("close", "閉じる", 26, 26, btnRadius, false, false).OnClick(a.closeTextTemplateDialog)
		})

		// List body
		ui.Column().Style(s.Padding(12, 16), s.Gap(8), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0), s.MaxHeight(340),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(controlRadius), s.Background(s.Palette.Surface)).
				ScrollbarAxes(false, true).TrackScroll(a.scrollState("modal:text-template-folder-order")).Children(func() {
				ui.Dynamic(func() {
					_ = revision.Get()
					for i, folder := range order {
						folder := folder
						label := textTemplateFolderLabel(folder)
						borderB := float32(1)
						if i == len(order)-1 {
							borderB = 0
						}
						ui.Row().Key("folder:"+folder).Style(
							s.Width(s.Fill), s.Height(38), s.Padding(0, 10), s.Align(s.Center), s.Gap(6),
							s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, borderB, 0),
						).Children(func() {
							panelIcon("folder", 14, s.Palette.TextMuted)
							ui.Text(label).Style(s.FontSize(12), s.FontWeight(500), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
							ui.Textf("%d件", counts[folder]).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true)).Role(ui.RoleNone)
							upBtn := panelButton(fmt.Sprintf("「%s」を上へ移動", label), 0, 24, i == 0).Style(
								s.Padding(0, 8), s.Radius(btnRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
								s.Background(s.Palette.Background),
								s.Hover(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(.35)),
							)
							upBtn.Children(func() {
								ui.Text("上へ").Style(s.FontSize(11), s.SingleLine(true)).Role(ui.RoleNone)
							}).OnClick(func() { move(folder, -1) })
							downBtn := panelButton(fmt.Sprintf("「%s」を下へ移動", label), 0, 24, i == len(order)-1).Style(
								s.Padding(0, 8), s.Radius(btnRadius), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
								s.Background(s.Palette.Background),
								s.Hover(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(.35)),
							)
							downBtn.Children(func() {
								ui.Text("下へ").Style(s.FontSize(11), s.SingleLine(true)).Role(ui.RoleNone)
							}).OnClick(func() { move(folder, 1) })
						})
					}
				})
			})
			ui.Show(func() bool { return errText.Get() != "" }, func() {
				ui.Text(errText).Style(s.FontSize(12), s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert)
			})
		})

		// Footer
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(10, 16), s.Gap(8), s.Justify(s.End),
			s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0), s.Background(s.Palette.Surface),
		).Children(func() {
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

func (a *application) populateEditorTextTemplateMenu(m *ui.Menu, ed *editor.Editor) {
	if a.textTemplateLibrary() == "" {
		return
	}
	hasSelection := ed != nil && strings.TrimSpace(ed.SelectedText()) != ""
	m.Submenu(textTemplatesTitle, func(sub *ui.Menu) {
		sub.Item(insertTextTemplateLabel + "…").OnClick(a.openTextTemplatePalette)
		sub.Item(saveTextTemplateLabel + "…").Disabled(!hasSelection).OnClick(a.registerSelectedTextTemplate)
		sub.Separator()
		sub.Item("文章テンプレートパネルを開く").OnClick(func() {
			a.openPanel(&a.panels.textTemplates)
		})
	})
}
