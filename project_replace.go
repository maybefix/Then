package main

import (
	"errors"
	"fmt"
	"strings"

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
}

func (a *application) startProjectReplace() {
	r := &a.replacement
	plan := r.plan
	r.confirming, r.plan = false, nil
	a.updateProjectSearch()
	if !plan.request.equals(a.projectSearch.request) {
		a.busy = false
		r.message, r.details, r.failed = "検索結果が変わりました。もう一度確認してください", "", true
		return
	}
	r.writing, r.message, r.details, r.failed = true, "", "", false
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
}

func (a *application) projectReplaceDialogs(c *ui.Context) {
	r := &a.replacement
	t, colors := c.Theme(), panelTheme(c)
	width, _ := c.Size()
	if plan := r.plan; plan != nil {
		const title = "プロジェクト全体を置換"
		ui.DialogBase(c.Key("project replace confirmation"), &r.confirming, func(backdrop, panel ui.Element) {
			backdrop.Background(ui.Hex("#000000").Alpha(.32))
			panel.Label(title).Width(440).MaxWidth(max(0, width-32)).Padding(18).Gap(10).
				Background(colors.strong).Border(1, t.Border).Radius(12).
				Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.32))
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).Grow(1).FontSize(16).FontWeight(600)
				panelButton(c, "確認を閉じる", 26, 26, false).OnClick(func() { r.confirming = false }).
					Children(func() { ui.Text(c, "×").Role(ui.RoleNone) })
			})
			ui.Text(c, fmt.Sprintf("%dファイルの%d件を置換します。", len(plan.targets), plan.total)).FontSize(13)
			replacement := plan.replacement
			if replacement == "" {
				replacement = "空文字"
			}
			values := fmt.Sprintf("検索: %s / 置換: %s", plan.request.query, replacement)
			ui.Text(c, values).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(values).MinWidth(0)
			ui.Text(c, "開いているフォルダ内の本文を保存しながら置換します。").FontSize(12).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				ui.Button(c, "キャンセル").AutoFocus().OnClick(func() { r.confirming = false })
				ui.Button(c, "置換").Background(t.Danger).TextColor(ui.Hex("#ffffff")).OnClick(a.startProjectReplace)
			})
		})
		if !r.confirming && r.plan != nil {
			r.plan, a.busy = nil, false
			c.Invalidate()
		}
	}
	ui.Modal(c.Key("project replace details"), &r.detailsOpen, func() {
		ui.Column(c).Width(460).MaxWidth(max(0, width-48)).Gap(12).Children(func() {
			ui.Text(c, r.message).FontWeight(600)
			ui.Scroll(c).MaxHeight(250).Children(func() { ui.Text(c, r.details).FontSize(12) })
			ui.Button(c, "閉じる").AlignSelf(ui.End).OnClick(func() { r.detailsOpen = false })
		})
	})
}
