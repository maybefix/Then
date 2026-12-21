package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

type projectReplaceTarget struct {
	file   document.File
	search document.Search
	count  int
}

type projectReplacePlan struct {
	request     projectSearchRequest
	targets     []projectReplaceTarget
	replacement string
	total       int
}

type projectReplacement struct {
	plan        *projectReplacePlan
	confirming  bool
	writing     bool
	detailsOpen bool
	message     string
	details     string
	failed      bool
}

type projectReplaceWrite struct {
	file  document.File
	body  string
	count int
	err   error
}

func (p projectReplacePlan) write() []projectReplaceWrite {
	writes := make([]projectReplaceWrite, 0, len(p.targets))
	for _, target := range p.targets {
		body, file, err := target.file.SaveReplacement(target.search, p.replacement)
		if err != nil {
			file = target.file
		}
		writes = append(writes, projectReplaceWrite{file, body, target.count, err})
		if err != nil && !errors.Is(err, document.ErrFileChanged) {
			break
		}
	}
	return writes
}

func (a *application) confirmProjectReplace() {
	if a.navigationDisabled() || a.activeComposing() || a.projectSearch.scope != searchProject {
		return
	}
	a.updateProjectSearch()
	s := &a.projectSearch
	if s.running || len(s.outcome.targets) == 0 {
		return
	}
	a.replacement.plan = &projectReplacePlan{s.request, s.outcome.targets, a.search.replacement, s.outcome.total}
	a.replacement.confirming, a.busy = true, true
	a.bumpApp()
	a.bumpModals()
}

func (a *application) startProjectReplace() {
	r := &a.replacement
	plan := r.plan
	r.confirming, r.plan = false, nil
	a.updateProjectSearch()
	if !plan.request.equals(a.projectSearch.request) {
		a.busy = false
		r.message, r.details, r.failed = "検索結果が変わりました。もう一度確認してください", "", true
		a.bumpApp()
		a.bumpModals()
		a.search.bump()
		return
	}
	r.writing, r.message, r.details, r.failed = true, "", "", false
	a.bumpModals()
	a.search.bump()
	go func() {
		writes := plan.write()
		a.postFileResult(func() { a.finishProjectReplace(len(plan.targets), writes) })
	}()
}

func (a *application) finishProjectReplace(requested int, writes []projectReplaceWrite) {
	r := &a.replacement
	tabs := make(map[string]*manuscriptTab, len(a.tabs))
	for _, tab := range a.tabs {
		tabs[projectSearchPath(tab.file.Path)] = tab
	}
	savedFiles, savedMatches, conflicts := 0, 0, 0
	var failedPath string
	var details []string
	for _, write := range writes {
		tab := tabs[projectSearchPath(write.file.Path)]
		if write.err == nil {
			savedFiles++
			savedMatches += write.count
			if tab != nil {
				tab.editor.ReplaceSearchBody(write.body)
				tab.editor.MarkSaved()
				tab.file, tab.saveError = write.file, ""
			}
			continue
		}
		if tab != nil {
			tab.saveError = write.err.Error()
		}
		if errors.Is(write.err, document.ErrFileChanged) {
			conflicts++
			details = append(details, "外部変更または削除でスキップ\n"+write.file.Path)
			continue
		}
		failedPath = write.file.Path
		details = append(details, "書き込み失敗\n"+failedPath+"\n"+write.err.Error())
	}
	remaining := requested - len(writes)
	if remaining > 0 {
		details = append(details, fmt.Sprintf("残り%dファイルは未処理です。", remaining))
	}
	if failedPath != "" {
		r.message = fmt.Sprintf("置換の途中で失敗しました（%dファイル・%d件は置換済み）", savedFiles, savedMatches)
		if savedFiles == 0 {
			r.message = "置換に失敗しました（0ファイル・0件）"
		}
	} else {
		r.message = fmt.Sprintf("%d件をプロジェクト全体で置換しました（%dファイル）", savedMatches, savedFiles)
	}
	if conflicts > 0 {
		r.message += fmt.Sprintf("。外部変更・削除で%dファイルをスキップ", conflicts)
	}
	r.details = strings.Join(details, "\n\n")
	r.failed = len(details) > 0
	r.writing, a.busy = false, false
	a.invalidateTreeData()
	a.projectSearch.invalidateDisk()
	a.links.refresh = true
	a.bumpAll()
	a.search.bump()
}

func (a *application) projectReplaceDialogs() {
	c := ui.Current()
	r := &a.replacement
	colors := panelTheme()
	width := c.Size().Get().Width
	if plan := r.plan; plan != nil && r.confirming {
		const title = "プロジェクト全体を置換"
		openSig := bindDialogOpen(&r.confirming, func() {
			if !r.confirming && r.plan != nil {
				r.plan, a.busy = nil, false
				a.bumpApp()
				a.bumpModals()
			}
		})
		ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
			backdrop.Style(style.Background(style.Hex("#000000").Alpha(.32)))
			panel.Key("project replace confirmation").Label(title).Style(
				style.Width(440), style.MaxWidth(max(0, width-32)), style.Padding(18), style.Gap(10),
				style.Background(colors.strong), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
				style.Radius(12), style.Shadow(style.BoxShadow{Y: 12, Blur: 32, Color: style.Hex("#000000").Alpha(.32)}),
			)
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Text(title).Style(style.Grow(1), style.FontSize(16), style.FontWeight(600))
				panelButton("確認を閉じる", 26, 26, false).OnClick(func() { openSig.Set(false) }).
					Children(func() { ui.Text("×").Role(ui.RoleNone) })
			})
			ui.Textf("%dファイルの%d件を置換します。", len(plan.targets), plan.total).Style(style.FontSize(13))
			replacement := plan.replacement
			if replacement == "" {
				replacement = "空文字"
			}
			values := fmt.Sprintf("検索: %s / 置換: %s", plan.request.query, replacement)
			ui.Text(values).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Tooltip(values)
			ui.Text("開いているフォルダー内の本文を保存しながら置換します。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				ui.Button("キャンセル").AutoFocus().OnClick(func() { openSig.Set(false) })
				ui.Button("置換").Style(style.Background(style.Palette.Danger), style.TextColor(style.Hex("#ffffff"))).OnClick(a.startProjectReplace)
			})
		})
	}
	if r.detailsOpen {
		detailsOpen := bindDialogOpen(&r.detailsOpen, a.bumpModals)
		ui.Dialog(detailsOpen, func(panel ui.Element) {
			panel.Key("project replace details")
			ui.Column().Style(style.Width(460), style.MaxWidth(max(0, width-48)), style.Gap(12)).Children(func() {
				ui.Text(r.message).Style(style.FontWeight(600))
				ui.ScrollView().Style(style.MaxHeight(250)).TrackScroll(a.scrollState("modal:replace-details")).Children(func() { ui.Text(r.details).Style(style.FontSize(12)) })
				ui.Button("閉じる").Style(style.AlignSelf(style.End)).OnClick(func() { detailsOpen.Set(false) })
			})
		})
	}
}
