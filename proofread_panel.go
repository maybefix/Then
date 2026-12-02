package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/proofread"
)

const (
	proofreadPanelTitle     = "校正"
	proofreadScanDebounce   = 320 * time.Millisecond
	proofreadManyChecks     = 12
	proofreadBulkSampleHint = "橘沙耶\tたちばなさや\t人物\t両方\t橘紗耶/立花沙耶\nエルディア\t\t地名\nサーバ管理課\t\t組織\n魔導\t\t用語\t揃える\t魔道"
)

type proofreadState struct {
	settings     proofread.Settings
	projectTerms []proofread.Term
	globalTerms  []proofread.Term
	projectRoot  string
	ignored      map[string][]string

	view       string // "issues" | "rules" | "dictionary"
	result     proofread.Result
	scanning   bool
	scanSig    string
	pendingSig string
	pendingAt  time.Time
	docKey     string

	selectedKey string
	showIgnored bool
	ruleFilter  string
	termNotice  string

	addingIssueKey string
	addingSurface  string
	addingScope    proofread.TermScope
	addingError    string

	openSources    map[string]bool
	openChecks     map[string]bool
	maxLenInput    string
	maxCommasInput string

	dictScope        proofread.TermScope
	dictMode         string // "bulk" | "list"
	bulkDraft        string
	dictQuery        string
	dictKind         string // "all" | TermKind
	dictOrder        proofread.TermOrder
	dictNotice       string
	dictRejected     []proofread.RejectedTermLine
	editingTermID    string
	editSurface      string
	editReading      string
	editKind         proofread.TermKind
	editPolicy       proofread.TermPolicy
	editVariants     string
	editNote         string
	editError        string
	candidates       []proofread.TermCandidate
	hasCandidates    bool
	pickedCandidates map[string]bool
}

func (p *proofreadState) ensureInit(hasProject bool) {
	if p.settings.MaxSentenceLength == 0 && p.settings.MaxCommasPerSentence == 0 {
		p.settings = proofread.DefaultSettings()
	}
	if p.view == "" {
		p.view = "issues"
	}
	if p.dictMode == "" {
		p.dictMode = "bulk"
	}
	if p.dictKind == "" {
		p.dictKind = "all"
	}
	if p.dictOrder == "" {
		p.dictOrder = proofread.TermOrderSurface
	}
	if p.dictScope == "" {
		if hasProject {
			p.dictScope = proofread.TermScopeProject
		} else {
			p.dictScope = proofread.TermScopeGlobal
		}
	}
	if p.ignored == nil {
		p.ignored = map[string][]string{}
	}
	if p.openSources == nil {
		p.openSources = map[string]bool{}
	}
	if p.openChecks == nil {
		p.openChecks = map[string]bool{}
	}
	if p.maxLenInput == "" {
		p.maxLenInput = strconv.Itoa(p.settings.MaxSentenceLength)
	}
	if p.maxCommasInput == "" {
		p.maxCommasInput = strconv.Itoa(p.settings.MaxCommasPerSentence)
	}
}

func (a *application) loadProofreadProject() {
	p := &a.proofread
	p.ensureInit(a.project != nil)
	if a.project == nil {
		p.projectRoot = ""
		p.projectTerms = nil
		p.ignored = map[string][]string{}
		p.invalidateProofreadScan()
		return
	}
	root := a.project.Path
	terms, errT := document.LoadProjectProofreadTerms(root)
	ignored, errI := document.LoadProjectProofreadIgnored(root)
	p.projectRoot = root
	if errT == nil {
		p.projectTerms = terms
	} else {
		p.projectTerms = nil
	}
	if errI == nil {
		p.ignored = ignored
	} else {
		p.ignored = map[string][]string{}
	}
	p.dictScope = proofread.TermScopeProject
	p.invalidateProofreadScan()
}

func (p *proofreadState) invalidateProofreadScan() {
	p.scanSig = ""
	p.pendingSig = ""
}

func (a *application) proofreadDocumentKey(tab *manuscriptTab) string {
	if tab == nil {
		return ""
	}
	if tab.file.Path != "" {
		return tab.file.Path
	}
	return fmt.Sprintf("tab:%p", tab)
}

func (a *application) proofreadIgnoreKey(tab *manuscriptTab) string {
	if tab == nil {
		return ""
	}
	if tab.file.Path == "" {
		return "scratch:" + a.proofreadDocumentKey(tab)
	}
	if a.project == nil {
		return tab.file.Path
	}
	normRoot := strings.ReplaceAll(a.project.Path, "\\", "/")
	normPath := strings.ReplaceAll(tab.file.Path, "\\", "/")
	prefix := strings.TrimRight(normRoot, "/") + "/"
	if strings.HasPrefix(strings.ToLower(normPath), strings.ToLower(prefix)) {
		return normPath[len(prefix):]
	}
	return normPath
}

func (a *application) retargetProofreadIgnored(from, to string) {
	if a.project == nil || len(a.proofread.ignored) == 0 {
		return
	}
	relOf := func(abs string) (string, bool) {
		rel, err := filepath.Rel(a.project.Path, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", false
		}
		return filepath.ToSlash(rel), true
	}
	oldRel, ok := relOf(from)
	if !ok {
		return
	}
	newRel := ""
	if to != "" {
		newRel, _ = relOf(to)
	}
	next := make(map[string][]string, len(a.proofread.ignored))
	changed := false
	for k, v := range a.proofread.ignored {
		if k == oldRel || strings.HasPrefix(k, oldRel+"/") {
			changed = true
			if newRel != "" {
				next[newRel+k[len(oldRel):]] = v
			}
			continue
		}
		next[k] = v
	}
	if changed {
		a.proofread.ignored = next
	}
}

func (a *application) saveProofreadSettings() {
	a.proofread.settings = proofread.NormalizeSettings(a.proofread.settings)
	a.proofread.maxLenInput = strconv.Itoa(a.proofread.settings.MaxSentenceLength)
	a.proofread.maxCommasInput = strconv.Itoa(a.proofread.settings.MaxCommasPerSentence)
	a.proofread.invalidateProofreadScan()
	a.storeWritingSettings()
	a.saveState()
}

func (a *application) saveGlobalProofreadTerms(terms []proofread.Term) {
	a.proofread.globalTerms = proofread.NormalizeTerms(terms, proofread.TermScopeGlobal)
	a.proofread.invalidateProofreadScan()
	a.storeWritingSettings()
	a.saveState()
}

func (a *application) saveProjectProofreadTerms(terms []proofread.Term) {
	a.proofread.projectTerms = proofread.NormalizeTerms(terms, proofread.TermScopeProject)
	a.proofread.invalidateProofreadScan()
	if a.project != nil {
		if err := document.SaveProjectProofreadTerms(a.project.Path, a.proofread.projectTerms); err != nil {
			a.status = "ワークスペースの校正辞書の保存に失敗しました • " + err.Error()
		}
	}
}

func (a *application) setProofreadIgnoredForKey(ignoreKey string, keys []string) {
	p := &a.proofread
	if p.ignored == nil {
		p.ignored = map[string][]string{}
	}
	if len(keys) == 0 {
		delete(p.ignored, ignoreKey)
	} else {
		p.ignored[ignoreKey] = slices.Clone(keys)
	}
	if a.project != nil {
		if err := document.SaveProjectProofreadIgnored(a.project.Path, p.ignored); err != nil {
			a.status = "無視した指摘の保存に失敗しました • " + err.Error()
		}
	}
}

func (a *application) proofreadSignature(tab *manuscriptTab, text string) string {
	p := &a.proofread
	var b strings.Builder
	b.WriteString(a.proofreadDocumentKey(tab))
	b.WriteByte(0)
	if tab != nil {
		b.WriteString(strconv.FormatUint(tab.editor.Revision(), 10))
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(len(text)))
	}
	b.WriteByte(0)
	fmt.Fprintf(&b, "%d:%d:%v:%v:%v",
		p.settings.MaxSentenceLength,
		p.settings.MaxCommasPerSentence,
		p.settings.SkipDialogue,
		p.settings.DisabledRules,
		p.settings.DisabledChecks,
	)
	b.WriteByte(0)
	for _, t := range p.projectTerms {
		fmt.Fprintf(&b, "p:%s|%s|%s|%v;", t.Surface, t.Reading, t.Policy, t.Variants)
	}
	for _, t := range p.globalTerms {
		fmt.Fprintf(&b, "g:%s|%s|%s|%v;", t.Surface, t.Reading, t.Policy, t.Variants)
	}
	return b.String()
}

func (a *application) updateProofreadScan(c *ui.Context, tab *manuscriptTab, text string) {
	p := &a.proofread
	docKey := a.proofreadDocumentKey(tab)
	if docKey != p.docKey {
		p.docKey = docKey
		p.selectedKey = ""
		p.showIgnored = false
		p.addingIssueKey = ""
		p.addingError = ""
		p.candidates = nil
		p.hasCandidates = false
		p.pickedCandidates = nil
	}

	sig := a.proofreadSignature(tab, text)
	if sig == p.scanSig {
		p.scanning = false
		return
	}

	now := c.Now()
	if sig != p.pendingSig {
		p.pendingSig = sig
		p.pendingAt = now.Add(proofreadScanDebounce)
		p.scanning = true
		if a.wake != nil {
			a.wake(proofreadScanDebounce)
		}
		return
	}
	if now.Before(p.pendingAt) {
		p.scanning = true
		if a.wake != nil {
			a.wake(p.pendingAt.Sub(now))
		}
		return
	}

	enabled := proofread.EnabledRules(p.settings.DisabledRules)
	activeTerms := proofread.CombineActiveTerms(p.projectTerms, p.globalTerms)
	p.result = proofread.Run(text, p.settings.Options(), enabled, activeTerms)
	p.scanSig = sig
	p.scanning = false
}

func (a *application) revealProofreadRange(tab *manuscriptTab, from, to int) {
	if tab == nil {
		return
	}
	a.home.canvas = false
	a.corkboard.open = false
	tab.editor.SelectMatch(document.Match{Start: from, End: to})
	tab.editor.Focus()
}

func (a *application) replaceProofreadRange(tab *manuscriptTab, from, to int, insert string) {
	if tab == nil || a.activeComposing() {
		return
	}
	a.home.canvas = false
	a.corkboard.open = false
	tab.editor.ReplaceSearchMatch(document.Match{Start: from, End: to}, insert)
	a.proofread.invalidateProofreadScan()
	if insert != "" {
		a.showToast("「" + insert + "」に置き換えました")
	} else {
		a.showToast("該当箇所を削除しました")
	}
}

func (a *application) addProofreadTermFromIssue(surface string, scope proofread.TermScope) string {
	p := &a.proofread
	if a.project == nil {
		scope = proofread.TermScopeGlobal
	}
	target := p.globalTerms
	if scope == proofread.TermScopeProject {
		target = p.projectTerms
	}
	trimmed := strings.TrimSpace(surface)
	if failure := proofread.ValidateTermSurface(trimmed, target, ""); failure != "" {
		return failure
	}
	parsed := proofread.ParseTermInput(trimmed, scope)
	if len(parsed.Terms) == 0 {
		if len(parsed.Rejected) > 0 {
			return parsed.Rejected[0].Reason
		}
		return "この表記は辞書に登録できません"
	}
	merged := proofread.MergeTerms(target, parsed.Terms)
	if scope == proofread.TermScopeProject {
		a.saveProjectProofreadTerms(merged.Terms)
		p.termNotice = "「" + trimmed + "」をこのプロジェクトの辞書に追加しました。"
	} else {
		a.saveGlobalProofreadTerms(merged.Terms)
		p.termNotice = "「" + trimmed + "」を共通の辞書に追加しました。"
	}
	return ""
}

func (a *application) importProofreadText(text, label string) {
	p := &a.proofread
	scope := p.activeDictScope(a.project != nil)
	parsed := proofread.ParseTermInput(text, scope)
	p.dictRejected = parsed.Rejected
	if len(parsed.Terms) == 0 {
		if len(parsed.Rejected) > 0 {
			p.dictNotice = "取り込める語がありませんでした。"
		} else {
			p.dictNotice = ""
		}
		return
	}
	target := p.dictTerms(a.project != nil)
	merged := proofread.MergeTerms(target, parsed.Terms)
	if scope == proofread.TermScopeProject {
		a.saveProjectProofreadTerms(merged.Terms)
	} else {
		a.saveGlobalProofreadTerms(merged.Terms)
	}
	if merged.Updated > 0 {
		p.dictNotice = fmt.Sprintf("%s%d語を追加し、%d語を更新しました。", label, merged.Added, merged.Updated)
	} else {
		p.dictNotice = fmt.Sprintf("%s%d語を追加しました。", label, merged.Added)
	}
	p.dictMode = "list"
}

func (a *application) exportProofreadDictionary() {
	if a.busy {
		return
	}
	saveFn := a.showSaveDialog
	if saveFn == nil {
		saveFn = mygo.Dialog.Save
	}
	content := proofread.FormatTermsForExport(a.proofread.dictTerms(a.project != nil))
	defaultPath := "proofread-dictionary.txt"
	if a.project != nil {
		defaultPath = filepath.Join(a.project.Path, "proofread-dictionary.txt")
	}
	a.busy = true
	go func() {
		path, err := saveFn(mygo.SaveDialogOptions{
			Parent:      a.window,
			Title:       "校正辞書を保存",
			DefaultPath: defaultPath,
			Filters: []mygo.FileFilter{
				{Name: "Text", Extensions: []string{"txt", "tsv"}},
			},
		})
		if err == nil && path != "" {
			err = os.WriteFile(path, []byte(content), 0o644)
		}
		finish := func() {
			a.busy = false
			if err != nil {
				a.status = err.Error()
				a.showToast("校正辞書の書き出しに失敗しました")
				return
			}
			if path != "" {
				a.proofread.dictNotice = path + " に書き出しました。"
			}
		}
		if a.postFileResult != nil {
			a.postFileResult(finish)
		} else {
			finish()
		}
	}()
}

func (a *application) importProofreadDictionary() {
	if a.busy {
		return
	}
	openFn := a.showOpenDialog
	if openFn == nil {
		openFn = mygo.Dialog.Open
	}
	defaultDir := ""
	if a.project != nil {
		defaultDir = a.project.Path
	}
	a.busy = true
	go func() {
		paths, err := openFn(mygo.OpenDialogOptions{
			Parent:      a.window,
			Title:       "校正辞書を読み込む",
			DefaultPath: defaultDir,
			Filters: []mygo.FileFilter{
				{Name: "Text", Extensions: []string{"txt", "tsv", "csv"}},
			},
		})
		var data []byte
		if err == nil && len(paths) > 0 {
			data, err = os.ReadFile(paths[0])
		}
		finish := func() {
			a.busy = false
			if err != nil {
				a.status = err.Error()
				a.showToast("校正辞書の読み込みに失敗しました")
				return
			}
			if len(paths) > 0 {
				a.importProofreadText(string(data), "ファイルから")
			}
		}
		if a.postFileResult != nil {
			a.postFileResult(finish)
		} else {
			finish()
		}
	}()
}

func (p *proofreadState) activeDictScope(hasProject bool) proofread.TermScope {
	if hasProject && p.dictScope == proofread.TermScopeProject {
		return proofread.TermScopeProject
	}
	return proofread.TermScopeGlobal
}

func (p *proofreadState) dictTerms(hasProject bool) []proofread.Term {
	if p.activeDictScope(hasProject) == proofread.TermScopeProject {
		return p.projectTerms
	}
	return p.globalTerms
}

func proofreadSourceLabel(rule proofread.Rule) string {
	titles := make([]string, len(rule.Sources))
	for i, s := range rule.Sources {
		titles[i] = s.Title
	}
	return strings.Join(titles, " / ")
}

func proofreadSeverityColors(t *ui.Theme, sev proofread.Severity) (bg, fg ui.Color) {
	switch sev {
	case proofread.SeverityMust:
		return t.Danger.Alpha(.18), t.Danger
	case proofread.SeverityShould:
		return t.Accent.Alpha(.18), t.Text
	default:
		return t.SurfaceHover, t.TextMuted
	}
}

func (a *application) proofreadPanelView(c *ui.Context, disabled bool) {
	p := &a.proofread
	hasProject := a.project != nil
	p.ensureInit(hasProject)

	tab := a.propertyTab()
	text := ""
	if tab != nil {
		text = tab.editor.Text().String()
	}
	a.updateProofreadScan(c, tab, text)

	ignoreKey := a.proofreadIgnoreKey(tab)
	ignoredKeys := p.ignored[ignoreKey]
	ignoredSet := make(map[string]bool, len(ignoredKeys))
	for _, k := range ignoredKeys {
		ignoredSet[k] = true
	}

	enabledRules := proofread.EnabledRules(p.settings.DisabledRules)
	countByRule := make(map[string]int)
	activeCount := 0
	for _, iss := range p.result.Issues {
		if ignoredSet[iss.Key] {
			continue
		}
		activeCount++
		countByRule[iss.RuleID]++
	}

	t, colors := c.Theme(), panelTheme(c)
	pane := ui.Column(c.Key("proofread")).Grow(1).MinWidth(0).MinHeight(0).Label(proofreadPanelTitle).Role(ui.RoleGroup)
	pane.Children(func() {
		// Top row: view switcher + status.
		ui.Row(c).FillWidth().Shrink(0).Padding(8, 12).Gap(8).AlignItems(ui.Center).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Row(c).Gap(2).Padding(2).Radius(7).Border(1, t.Border).Background(colors.strong).
				Role(ui.RoleTabList).Label("校正の表示").Children(func() {
				tabs := []struct {
					id, label string
					count     int
				}{
					{"issues", "指摘", activeCount},
					{"rules", "ルール", len(enabledRules)},
					{"dictionary", "辞書", len(p.projectTerms) + len(p.globalTerms)},
				}
				for _, item := range tabs {
					active := p.view == item.id
					btn := ui.ButtonBase(c.Key("tab-"+item.id)).Role(ui.RoleTab).Selected(active).
						Label(item.label).Height(24).Padding(0, 8).Gap(4).Radius(5).Disabled(disabled)
					ink := t.TextMuted
					badgeBg, badgeInk := t.SurfaceHover, t.TextMuted
					if active {
						btn.Background(t.Background)
						ink = t.Text
						badgeBg, badgeInk = t.Accent.Alpha(.20), colors.secondary
					} else if btn.Hovered() {
						ink = t.Text
					}
					id := item.id
					btn.Children(func() {
						ui.Text(c, item.label).FontSize(12).TextColor(ink).SingleLine().Role(ui.RoleNone)
						ui.Box(c).MinWidth(16).Height(15).Padding(0, 4).Radius(8).Background(badgeBg).
							AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Text(c, strconv.Itoa(item.count)).FontSize(10).TextColor(badgeInk).SingleLine().Role(ui.RoleNone)
						})
					}).OnClick(func() { p.view = id })
				}
			})
			ui.Box(c).Grow(1)
			statusText := fmt.Sprintf("%d文", p.result.SentenceCount)
			if p.scanning {
				statusText = "校正中…"
			}
			ui.Text(c, statusText).FontSize(11).TextColor(colors.faint).SingleLine().Shrink(0)
		})

		ui.Scroll(c.Key("body-"+p.view)).Grow(1).MinWidth(0).MinHeight(0).ScrollbarAxes(false, true).Children(func() {
			ui.Column(c).FillWidth().Padding(10, 12, 16, 12).Gap(8).Children(func() {
				switch p.view {
				case "rules":
					a.proofreadRulesView(c, countByRule, disabled)
				case "dictionary":
					a.proofreadDictionaryView(c, text, hasProject, disabled)
				default:
					a.proofreadIssuesView(c, tab, ignoreKey, ignoredKeys, ignoredSet, enabledRules, countByRule, activeCount, hasProject, disabled)
				}
			})
		})
	})
}

func (a *application) proofreadIssuesView(
	c *ui.Context,
	tab *manuscriptTab,
	ignoreKey string,
	ignoredKeys []string,
	ignoredSet map[string]bool,
	enabledRules []proofread.Rule,
	countByRule map[string]int,
	activeCount int,
	hasProject bool,
	disabled bool,
) {
	p := &a.proofread
	t, colors := c.Theme(), panelTheme(c)

	if len(countByRule) > 0 {
		ui.Row(c).FillWidth().Wrap().Gap(5).Children(func() {
			allActive := p.ruleFilter == ""
			allBtn := proofFilterChip(c.Key("filter-all"), "すべて", 0, allActive, disabled)
			allBtn.OnClick(func() { p.ruleFilter = "" })
			for _, rule := range enabledRules {
				cnt := countByRule[rule.ID]
				if cnt <= 0 {
					continue
				}
				active := p.ruleFilter == rule.ID
				ruleID := rule.ID
				chip := proofFilterChip(c.Key("filter-"+ruleID), rule.Name, cnt, active, disabled).
					Tooltip("出典: " + proofreadSourceLabel(rule))
				chip.OnClick(func() {
					if p.ruleFilter == ruleID {
						p.ruleFilter = ""
					} else {
						p.ruleFilter = ruleID
					}
				})
			}
		})
	}

	if p.termNotice != "" {
		notice := ui.ButtonBase(c.Key("term-notice")).Role(ui.RoleButton).Label(p.termNotice).Tooltip("閉じる").
			FillWidth().Padding(7, 9).Radius(7).Border(1, t.Accent.Alpha(.6)).Background(t.Accent.Alpha(.12)).
			Justify(ui.Start).Disabled(disabled)
		notice.Children(func() {
			ui.Text(c, p.termNotice).FontSize(11).LineHeight(1.5).TextColor(colors.secondary).Role(ui.RoleNone)
		}).OnClick(func() { p.termNotice = "" })
	}

	var visible []proofread.Issue
	for _, iss := range p.result.Issues {
		if ignoredSet[iss.Key] {
			continue
		}
		if p.ruleFilter != "" && iss.RuleID != p.ruleFilter {
			continue
		}
		visible = append(visible, iss)
	}

	if len(visible) == 0 {
		emptyMsg := "この絞り込みに合う指摘はありません。"
		if len(enabledRules) == 0 {
			emptyMsg = "ルールがすべて外れています。「ルール」から選び直してください。"
		} else if activeCount == 0 {
			emptyMsg = "指摘はありません。"
		}
		ui.Column(c).FillWidth().Padding(18, 8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, emptyMsg).FontSize(12).LineHeight(1.6).TextColor(colors.faint)
		})
	} else {
		for _, iss := range visible {
			a.proofreadIssueCard(c.Key("iss-"+iss.Key), tab, iss, ignoreKey, ignoredKeys, hasProject, disabled)
		}
	}

	if p.result.Truncated {
		ui.Text(c, "指摘が多いため途中で打ち切りました。直してから再度確認します。").
			FontSize(11).LineHeight(1.6).TextColor(colors.faint)
	}

	if len(ignoredKeys) > 0 {
		ui.Column(c).FillWidth().Margin(4, 0, 0).Padding(10, 0, 0).Gap(6).
			BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
			toggleLabel := fmt.Sprintf("無視した指摘 %d件", len(ignoredKeys))
			if p.showIgnored {
				toggleLabel = "無視した指摘を閉じる"
			}
			toggle := ui.ButtonBase(c.Key("ignored-toggle")).Role(ui.RoleButton).Label(toggleLabel).
				Expanded(p.showIgnored).Justify(ui.Start).Padding(2, 0).Disabled(disabled)
			toggle.Children(func() {
				ui.Text(c, toggleLabel).FontSize(11).TextColor(colors.faint).Role(ui.RoleNone)
			}).OnClick(func() { p.showIgnored = !p.showIgnored })

			if p.showIgnored {
				byKey := make(map[string]proofread.Issue, len(p.result.Issues))
				for _, iss := range p.result.Issues {
					byKey[iss.Key] = iss
				}
				for _, k := range ignoredKeys {
					key := k
					ui.Row(c.Key("ign-"+key)).FillWidth().Padding(5, 7).Gap(8).AlignItems(ui.Center).
						Radius(7).Border(1, t.Border).Background(t.Surface).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
							if iss, ok := byKey[key]; ok {
								ui.Text(c, iss.RuleName).FontSize(10).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
								ui.Text(c, iss.Excerpt.Match).FontSize(11).TextColor(colors.secondary).SingleLine().Ellipsis("…")
							} else {
								label := key
								if parts := strings.SplitN(key, ":", 3); len(parts) == 3 && parts[2] != "" {
									label = parts[2]
								}
								ui.Text(c, label).FontSize(11).TextColor(colors.secondary).SingleLine().Ellipsis("…")
							}
						})
						proofSmallButton(c.Key("restore-"+key), "戻す", false, disabled).OnClick(func() {
							next := slices.DeleteFunc(slices.Clone(ignoredKeys), func(s string) bool { return s == key })
							a.setProofreadIgnoredForKey(ignoreKey, next)
						})
					})
				}
				ui.Row(c).FillWidth().Margin(2, 0, 0).Children(func() {
					proofSmallButton(c.Key("restore-all"), "すべて戻す", false, disabled).OnClick(func() {
						a.setProofreadIgnoredForKey(ignoreKey, nil)
					})
				})
			}
		})
	}
}

func (a *application) proofreadIssueCard(
	c *ui.Context,
	tab *manuscriptTab,
	iss proofread.Issue,
	ignoreKey string,
	ignoredKeys []string,
	hasProject bool,
	disabled bool,
) {
	p := &a.proofread
	t, colors := c.Theme(), panelTheme(c)
	isSelected := p.selectedKey == iss.Key
	rule := proofread.RuleByID[iss.RuleID]
	canAddTerm := rule != nil && rule.WordScoped
	isAdding := p.addingIssueKey == iss.Key

	borderColor := t.Border
	if isSelected {
		borderColor = t.Accent
	}
	card := ui.Column(c).FillWidth().Radius(9).Border(1, borderColor).Background(t.Surface).Clip()
	card.Children(func() {
		if isSelected {
			ui.Box(c.Key("sel-bar")).Absolute().Left(0).Top(0).Bottom(0).Width(3).Background(t.Accent)
		}
		mainBtn := ui.ButtonBase(c.Key("jump")).Role(ui.RoleButton).
			Label(iss.RuleName+" "+iss.Excerpt.Match).
			FillWidth().Column().AlignItems(ui.Stretch).Justify(ui.Start).
			Padding(9, 10, 7, 10).Gap(4).Disabled(disabled)
		if mainBtn.Hovered() {
			mainBtn.Background(colors.strong)
		}
		mainBtn.Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				sevBg, sevFg := proofreadSeverityColors(t, iss.Severity)
				ui.Box(c).Padding(1, 5).Radius(4).Background(sevBg).Shrink(0).Children(func() {
					ui.Text(c, proofread.SeverityLabel(iss.Severity)).FontSize(10).TextColor(sevFg).SingleLine().Role(ui.RoleNone)
				})
				ui.Text(c, iss.RuleName).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Role(ui.RoleNone)
			})
			ui.Row(c).FillWidth().Gap(1).AlignItems(ui.Center).Clip().Children(func() {
				if iss.Excerpt.Before != "" {
					ui.Text(c, iss.Excerpt.Before).FontSize(12).LineHeight(1.5).TextColor(colors.faint).SingleLine().Role(ui.RoleNone)
				}
				ui.Box(c).Padding(0, 2).Radius(3).Background(t.Accent.Alpha(.26)).Shrink(0).Children(func() {
					ui.Text(c, iss.Excerpt.Match).FontSize(12).LineHeight(1.5).TextColor(t.Text).SingleLine().Role(ui.RoleNone)
				})
				if iss.Excerpt.After != "" {
					ui.Text(c, iss.Excerpt.After).FontSize(12).LineHeight(1.5).TextColor(colors.faint).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Role(ui.RoleNone)
				}
			})
			ui.Text(c, iss.Message).FontSize(12).LineHeight(1.5).TextColor(colors.secondary).Role(ui.RoleNone)
			if iss.Detail != "" {
				ui.Text(c, iss.Detail).FontSize(11).LineHeight(1.5).TextColor(colors.faint).Role(ui.RoleNone)
			}
		}).OnClick(func() {
			p.selectedKey = iss.Key
			a.revealProofreadRange(tab, iss.From, iss.To)
		})

		ui.Row(c).FillWidth().Padding(0, 10, 9, 10).Gap(5).Justify(ui.End).Wrap().Children(func() {
			if iss.HasReplacement {
				label := "→ " + iss.Replacement
				tip := "「" + iss.Replacement + "」に置き換える"
				if iss.Replacement == "" {
					label = "削除"
					tip = "この箇所を削除する"
				}
				proofSmallButton(c.Key("replace"), label, true, disabled).Tooltip(tip).OnClick(func() {
					p.selectedKey = iss.Key
					a.replaceProofreadRange(tab, iss.From, iss.To, iss.Replacement)
				})
			}
			if canAddTerm {
				proofSmallButton(c.Key("dict"), "辞書", false, disabled).
					Tooltip("この語を辞書に登録して、以後どのルールも触れないようにする").
					OnClick(func() {
						if p.addingIssueKey == iss.Key {
							p.addingIssueKey = ""
							p.addingError = ""
							return
						}
						p.addingIssueKey = iss.Key
						p.addingSurface = iss.Excerpt.Match
						if hasProject {
							p.addingScope = proofread.TermScopeProject
						} else {
							p.addingScope = proofread.TermScopeGlobal
						}
						p.addingError = ""
					})
			}
			proofSmallButton(c.Key("ignore"), "無視", false, disabled).OnClick(func() {
				next := append(slices.Clone(ignoredKeys), iss.Key)
				a.setProofreadIgnoredForKey(ignoreKey, next)
			})
		})

		if isAdding {
			ui.Column(c.Key("add-form")).FillWidth().Padding(8, 10, 9, 10).Gap(6).
				Background(colors.strong).BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "表記").FontSize(11).TextColor(t.TextMuted).Width(34).Shrink(0)
					if ui.TextInput(c.Key("add-surface"), &p.addingSurface).Grow(1).MinWidth(0).Height(26).FontSize(12).
						Label("辞書に登録する表記").Disabled(disabled).Changed() {
						p.addingError = ""
					}
				})
				if hasProject {
					ui.Row(c).Gap(2).Padding(2).Radius(7).Border(1, t.Border).Background(t.Background).
						Role(ui.RoleGroup).Label("辞書の保存範囲").Children(func() {
						for _, sc := range []struct {
							scope proofread.TermScope
							label string
						}{
							{proofread.TermScopeProject, "プロジェクト"},
							{proofread.TermScopeGlobal, "共通"},
						} {
							active := p.addingScope == sc.scope
							scope := sc.scope
							btn := ui.ButtonBase(c.Key("add-sc-"+string(scope))).Role(ui.RoleButton).Label(sc.label).
								Height(22).Padding(0, 8).Radius(5).Disabled(disabled)
							ink := t.TextMuted
							if active {
								btn.Background(t.Surface)
								ink = t.Text
							}
							btn.Children(func() {
								ui.Text(c, sc.label).FontSize(11).TextColor(ink).SingleLine().Role(ui.RoleNone)
							}).OnClick(func() { p.addingScope = scope })
						}
					})
				}
				ui.Text(c, "指摘された語より広い範囲が名前のこともあります。必要なら書き足してください。").
					FontSize(11).LineHeight(1.55).TextColor(colors.faint)
				if p.addingError != "" {
					ui.Text(c, p.addingError).FontSize(11).LineHeight(1.5).TextColor(t.Danger)
				}
				ui.Row(c).FillWidth().Gap(5).Justify(ui.End).Children(func() {
					proofSmallButton(c.Key("add-cancel"), "やめる", false, disabled).OnClick(func() {
						p.addingIssueKey = ""
						p.addingError = ""
					})
					proofSmallButton(c.Key("add-submit"), "辞書に追加", true, disabled || strings.TrimSpace(p.addingSurface) == "").OnClick(func() {
						if failure := a.addProofreadTermFromIssue(p.addingSurface, p.addingScope); failure != "" {
							p.addingError = failure
							return
						}
						p.addingIssueKey = ""
						p.addingError = ""
					})
				})
			})
		}
	})
}

func (a *application) proofreadRulesView(c *ui.Context, countByRule map[string]int, disabled bool) {
	p := &a.proofread
	t, colors := c.Theme(), panelTheme(c)

	ui.Column(c).FillWidth().Padding(0, 0, 12, 0).Gap(7).
		BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "一文の目安").FontSize(12).TextColor(colors.secondary).Grow(1)
			lenInput := ui.TextInput(c.Key("max-sentence-len"), &p.maxLenInput).Width(62).Height(26).FontSize(12).
				Label("一文の目安").Disabled(disabled)
			if lenInput.Changed() {
				if v, err := strconv.Atoi(strings.TrimSpace(p.maxLenInput)); err == nil {
					clamped := max(20, min(200, v))
					if clamped != p.settings.MaxSentenceLength {
						p.settings.MaxSentenceLength = clamped
						a.proofread.invalidateProofreadScan()
						a.storeWritingSettings()
						a.saveState()
					}
				}
			}
			if lenInput.Submitted() {
				v, err := strconv.Atoi(strings.TrimSpace(p.maxLenInput))
				if err != nil {
					v = 80
				}
				p.settings.MaxSentenceLength = max(20, min(200, v))
				a.saveProofreadSettings()
			}
			ui.Text(c, "字").FontSize(11).TextColor(colors.faint)
		})

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "一文の読点").FontSize(12).TextColor(colors.secondary).Grow(1)
			commaInput := ui.TextInput(c.Key("max-commas"), &p.maxCommasInput).Width(62).Height(26).FontSize(12).
				Label("一文の読点").Disabled(disabled)
			if commaInput.Changed() {
				if v, err := strconv.Atoi(strings.TrimSpace(p.maxCommasInput)); err == nil {
					clamped := max(1, min(12, v))
					if clamped != p.settings.MaxCommasPerSentence {
						p.settings.MaxCommasPerSentence = clamped
						a.proofread.invalidateProofreadScan()
						a.storeWritingSettings()
						a.saveState()
					}
				}
			}
			if commaInput.Submitted() {
				v, err := strconv.Atoi(strings.TrimSpace(p.maxCommasInput))
				if err != nil {
					v = 4
				}
				p.settings.MaxCommasPerSentence = max(1, min(12, v))
				a.saveProofreadSettings()
			}
			ui.Text(c, "個").FontSize(11).TextColor(colors.faint)
		})

		skip := p.settings.SkipDialogue
		if ui.Checkbox(c.Key("skip-dialogue"), &skip, "会話文（「」）を対象から外す").Disabled(disabled).Changed() {
			p.settings.SkipDialogue = skip
			a.saveProofreadSettings()
		}
		ui.Text(c, "語句の誤用・敬語・約物のルールは、この設定にかかわらず会話文も見ます。").
			FontSize(10).LineHeight(1.6).TextColor(colors.faint)
	})

	disabledRules := make(map[string]bool, len(p.settings.DisabledRules))
	for _, id := range p.settings.DisabledRules {
		disabledRules[id] = true
	}
	disabledChecks := make(map[string]bool, len(p.settings.DisabledChecks))
	for _, id := range p.settings.DisabledChecks {
		disabledChecks[id] = true
	}

	for _, rule := range proofread.Rules {
		r := rule
		enabled := !disabledRules[r.ID]
		count := countByRule[r.ID]
		card := ui.Column(c.Key("rule-"+r.ID)).FillWidth().Padding(10).Gap(5).
			Radius(9).Border(1, t.Border).Background(t.Surface)
		if !enabled {
			card.Opacity(0.55)
		}
		card.Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				checked := enabled
				if ui.Checkbox(c.Key("en-"+r.ID), &checked, r.Name).Grow(1).MinWidth(0).Disabled(disabled).Changed() {
					if checked {
						p.settings.DisabledRules = slices.DeleteFunc(slices.Clone(p.settings.DisabledRules), func(id string) bool { return id == r.ID })
					} else if !slices.Contains(p.settings.DisabledRules, r.ID) {
						p.settings.DisabledRules = append(slices.Clone(p.settings.DisabledRules), r.ID)
					}
					a.saveProofreadSettings()
				}
				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					ui.Box(c).Padding(1, 5).Radius(4).Border(1, t.Border).Children(func() {
						ui.Text(c, proofread.TargetLabel(r.Target)).FontSize(10).TextColor(colors.faint).SingleLine().Role(ui.RoleNone)
					})
					sevBg, sevFg := proofreadSeverityColors(t, r.Severity)
					ui.Box(c).Padding(1, 5).Radius(4).Background(sevBg).Children(func() {
						ui.Text(c, proofread.SeverityLabel(r.Severity)).FontSize(10).TextColor(sevFg).SingleLine().Role(ui.RoleNone)
					})
					ui.Text(c, strconv.Itoa(count)).FontSize(11).TextColor(t.TextMuted).MinWidth(16).SingleLine()
				})
			})

			ui.Text(c, r.Summary).FontSize(11).LineHeight(1.6).TextColor(t.TextMuted)
			scopeText := "会話文（「」）も対象"
			if r.RespectsDialogue && p.settings.SkipDialogue {
				scopeText = "会話文（「」）は対象外"
			}
			ui.Text(c, scopeText).FontSize(10).LineHeight(1.5).TextColor(colors.faint)

			if len(r.Checks) > 0 {
				stopped := 0
				for _, ch := range r.Checks {
					if disabledChecks[ch.ID] {
						stopped++
					}
				}
				renderChecks := func(scrollMax float32) {
					renderRows := func() {
						ui.Column(c).FillWidth().Gap(4).Children(func() {
							for _, ch := range r.Checks {
								chk := ch
								on := !disabledChecks[chk.ID]
								ui.Column(c.Key("chk-" + chk.ID)).FillWidth().Gap(1).Children(func() {
									if ui.Checkbox(c.Key("cb-"+chk.ID), &on, chk.Name).Disabled(disabled || !enabled).Changed() {
										if on {
											p.settings.DisabledChecks = slices.DeleteFunc(slices.Clone(p.settings.DisabledChecks), func(id string) bool { return id == chk.ID })
										} else if !slices.Contains(p.settings.DisabledChecks, chk.ID) {
											p.settings.DisabledChecks = append(slices.Clone(p.settings.DisabledChecks), chk.ID)
										}
										a.saveProofreadSettings()
									}
									ui.Text(c, chk.Summary).FontSize(10).LineHeight(1.5).TextColor(colors.faint).Padding(0, 0, 0, 22)
								})
							}
						})
					}
					if scrollMax > 0 {
						ui.Scroll(c.Key("chk-scroll-"+r.ID)).FillWidth().MaxHeight(scrollMax).ScrollbarAxes(false, true).Children(renderRows)
					} else {
						ui.Column(c).FillWidth().Padding(2, 0, 0, 16).Children(renderRows)
					}
				}

				if len(r.Checks) <= proofreadManyChecks {
					renderChecks(0)
				} else {
					open := p.openChecks[r.ID]
					summary := fmt.Sprintf("検出項目 %d件", len(r.Checks))
					if stopped > 0 {
						summary += fmt.Sprintf("（%d件を停止中）", stopped)
					}
					prefix := "▸ "
					if open {
						prefix = "▾ "
					}
					btn := ui.ButtonBase(c.Key("chk-grp-"+r.ID)).Role(ui.RoleButton).Label(summary).Expanded(open).
						Justify(ui.Start).Padding(2, 0, 2, 16).Disabled(disabled)
					btn.Children(func() {
						ui.Text(c, prefix+summary).FontSize(11).TextColor(colors.secondary).Role(ui.RoleNone)
					}).OnClick(func() { p.openChecks[r.ID] = !open })
					if open {
						ui.Column(c).FillWidth().Padding(4, 0, 0, 16).Children(func() {
							renderChecks(320)
						})
					}
				}
			}

			srcOpen := p.openSources[r.ID]
			srcLabel := "出典: " + proofreadSourceLabel(r)
			if srcOpen {
				srcLabel = "出典を閉じる"
			}
			srcBtn := ui.ButtonBase(c.Key("src-"+r.ID)).Role(ui.RoleButton).Label(srcLabel).Expanded(srcOpen).
				Justify(ui.Start).Padding(2, 0).Disabled(disabled)
			srcBtn.Children(func() {
				ui.Text(c, srcLabel).FontSize(11).TextColor(colors.faint).SingleLine().Ellipsis("…").Role(ui.RoleNone)
			}).OnClick(func() { p.openSources[r.ID] = !srcOpen })

			if srcOpen {
				ui.Column(c).FillWidth().Gap(6).Margin(2, 0, 0).Children(func() {
					for _, src := range r.Sources {
						s := src
						box := ui.Column(c.Key("s-"+s.Title)).FillWidth().Padding(8, 9, 8, 11).Gap(3).
							Background(colors.strong).Radius(4).Clip()
						box.Children(func() {
							ui.Box(c.Key("src-bar")).Absolute().Left(0).Top(0).Bottom(0).Width(2).Background(t.Accent)
							ui.Text(c, s.Title).FontSize(11).LineHeight(1.5).TextColor(t.Text)
							var meta []string
							if s.Publisher != "" {
								meta = append(meta, s.Publisher)
							}
							if s.Edition != "" {
								meta = append(meta, s.Edition)
							}
							if s.Year > 0 {
								meta = append(meta, fmt.Sprintf("%d年", s.Year))
							}
							if len(meta) > 0 {
								ui.Text(c, strings.Join(meta, " / ")).FontSize(10).LineHeight(1.5).TextColor(colors.faint)
							}
							ui.Text(c, s.Basis).FontSize(11).LineHeight(1.6).TextColor(colors.secondary)
							ui.Text(c, "参照先: "+s.Locator).FontSize(10).LineHeight(1.5).TextColor(colors.faint)
						})
					}
				})
			}
		})
	}

	ui.Text(c, "出典は各ルールが拠りどころにした資料です。どの語をどう拾うかはThenの実装で、資料そのものが定めた検査手順ではありません。指摘を採るかどうかは原稿ごとに判断してください。").
		FontSize(11).LineHeight(1.6).TextColor(colors.faint).Margin(4, 0, 0)
}

func (a *application) proofreadDictionaryView(c *ui.Context, text string, hasProject, disabled bool) {
	p := &a.proofread
	t, colors := c.Theme(), panelTheme(c)
	activeScope := p.activeDictScope(hasProject)
	terms := p.dictTerms(hasProject)

	applyTerms := func(next []proofread.Term) {
		if activeScope == proofread.TermScopeProject {
			a.saveProjectProofreadTerms(next)
		} else {
			a.saveGlobalProofreadTerms(next)
		}
	}

	switchScope := func(next proofread.TermScope) {
		if p.dictScope == next {
			return
		}
		p.dictScope = next
		p.editingTermID = ""
		p.editError = ""
		p.candidates = nil
		p.hasCandidates = false
		p.pickedCandidates = nil
	}

	ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Row(c).Gap(2).Padding(2).Radius(7).Border(1, t.Border).Background(colors.strong).
			Role(ui.RoleGroup).Label("辞書の保存範囲").Children(func() {
			projTip := "このワークスペースの .then/project.json に保存します"
			if !hasProject {
				projTip = "フォルダを開くとプロジェクト辞書を使えます"
			}
			for _, sc := range []struct {
				scope proofread.TermScope
				label string
				count int
				off   bool
				tip   string
			}{
				{proofread.TermScopeProject, "プロジェクト", len(p.projectTerms), !hasProject, projTip},
				{proofread.TermScopeGlobal, "共通", len(p.globalTerms), false, "すべてのワークスペースで使う辞書"},
			} {
				active := activeScope == sc.scope
				scope := sc.scope
				btn := ui.ButtonBase(c.Key("sc-"+string(scope))).Role(ui.RoleButton).Label(sc.label).Tooltip(sc.tip).
					Height(24).Padding(0, 8).Gap(5).Radius(5).Disabled(disabled || sc.off)
				ink := t.TextMuted
				if active {
					btn.Background(t.Background)
					ink = t.Text
				}
				if sc.off {
					btn.Opacity(0.45)
				}
				btn.Children(func() {
					ui.Text(c, sc.label).FontSize(11).TextColor(ink).SingleLine().Role(ui.RoleNone)
					ui.Text(c, strconv.Itoa(sc.count)).FontSize(10).TextColor(colors.faint).SingleLine().Role(ui.RoleNone)
				}).OnClick(func() { switchScope(scope) })
			}
		})

		ui.Row(c).Gap(4).Shrink(0).Children(func() {
			proofSmallButton(c.Key("mode-bulk"), "一括入力", p.dictMode == "bulk", disabled).OnClick(func() { p.dictMode = "bulk" })
			proofSmallButton(c.Key("mode-list"), "一覧", p.dictMode == "list", disabled).OnClick(func() { p.dictMode = "list" })
		})
	})

	if p.dictMode == "bulk" {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, "1行に1語。タブ・カンマ・2つ以上の空白で区切ると、表記 / 読み / 種別 / 扱い / 別表記まで指定できます。種別は人物・地名・組織・用語、扱いは「守る」「揃える」「両方」。別表記は誤りやすい形を「/」で並べます。省いた欄は種別「その他」、扱い「守る」になります。").
				FontSize(11).LineHeight(1.6).TextColor(colors.faint)

			ui.TextArea(c.Key("bulk-input"), &p.bulkDraft).FillWidth().Height(190).
				Placeholder(proofreadBulkSampleHint).Label("辞書の一括入力").
				FontSize(12).LineHeight(1.6).Disabled(disabled)

			ui.Row(c).FillWidth().Wrap().Justify(ui.End).Gap(6).Children(func() {
				proofSmallButton(c.Key("collect-cand"), "原稿から候補を出す", false, disabled || strings.TrimSpace(text) == "").
					Tooltip("ルビ・敬称・繰り返し出てくる片仮名語を手がかりに、原稿から候補を拾います").
					OnClick(func() {
						allExisting := append(slices.Clone(p.projectTerms), p.globalTerms...)
						found := proofread.CollectTermCandidates(text, allExisting, 60)
						p.candidates = found
						p.hasCandidates = true
						p.pickedCandidates = make(map[string]bool)
						for _, cand := range found {
							if cand.Source == proofread.CandidateSourceRuby {
								p.pickedCandidates[cand.Surface] = true
							}
						}
						p.dictRejected = nil
						if len(found) > 0 {
							p.dictNotice = fmt.Sprintf("%d件の候補が見つかりました。登録するものを選んでください。", len(found))
						} else {
							p.dictNotice = "候補は見つかりませんでした。ルビ・敬称・繰り返し出てくる片仮名語を手がかりにしています。"
						}
					})
				proofSmallButton(c.Key("export-draft"), "現在の辞書を書き出す", false, disabled || len(terms) == 0).OnClick(func() {
					p.bulkDraft = proofread.FormatTermsForExport(terms)
					p.dictRejected = nil
					p.dictNotice = "一括入力欄に書き出しました。コピーして保管できます。"
					p.dictMode = "bulk"
				})
				proofSmallButton(c.Key("import-draft"), "取り込む", true, disabled || strings.TrimSpace(p.bulkDraft) == "").OnClick(func() {
					draft := p.bulkDraft
					p.bulkDraft = ""
					a.importProofreadText(draft, "")
				})
			})

			if p.hasCandidates && len(p.candidates) > 0 {
				pickedCount := 0
				for _, cand := range p.candidates {
					if p.pickedCandidates[cand.Surface] {
						pickedCount++
					}
				}
				ui.Column(c.Key("candidates-box")).FillWidth().Padding(9, 10).Gap(7).
					Radius(8).Border(1, t.Border).Background(t.Surface).Children(func() {
					ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
						ui.Text(c, fmt.Sprintf("候補 %d件", len(p.candidates))).FontSize(11).TextColor(t.TextMuted)
						ui.Row(c).Gap(4).Children(func() {
							allPicked := pickedCount == len(p.candidates)
							toggleText := "すべて選ぶ"
							if allPicked {
								toggleText = "すべて解除"
							}
							proofSmallButton(c.Key("cand-toggle-all"), toggleText, false, disabled).OnClick(func() {
								p.pickedCandidates = make(map[string]bool)
								if !allPicked {
									for _, cand := range p.candidates {
										p.pickedCandidates[cand.Surface] = true
									}
								}
							})
							proofSmallButton(c.Key("cand-import"), fmt.Sprintf("選んだ%d語を登録", pickedCount), true, disabled || pickedCount == 0).OnClick(func() {
								var lines []string
								for _, cand := range p.candidates {
									if p.pickedCandidates[cand.Surface] {
										lines = append(lines, strings.Join([]string{
											cand.Surface,
											cand.Reading,
											proofread.TermKindLabel(cand.Kind),
											"守る",
										}, "\t"))
									}
								}
								if len(lines) > 0 {
									a.importProofreadText(strings.Join(lines, "\n"), "候補から")
									p.candidates = nil
									p.hasCandidates = false
									p.pickedCandidates = nil
								}
							})
						})
					})

					ui.Scroll(c.Key("cand-list")).FillWidth().MaxHeight(260).ScrollbarAxes(false, true).Children(func() {
						ui.Column(c).FillWidth().Gap(3).Children(func() {
							for _, cand := range p.candidates {
								cd := cand
								checked := p.pickedCandidates[cd.Surface]
								ui.Row(c.Key("cand-"+cd.Surface)).FillWidth().Padding(2, 4).Gap(6).AlignItems(ui.Center).Children(func() {
									if ui.Checkbox(c.Key("cand-cb-"+cd.Surface), &checked, cd.Surface).Grow(1).MinWidth(0).Disabled(disabled).Changed() {
										if p.pickedCandidates == nil {
											p.pickedCandidates = map[string]bool{}
										}
										if checked {
											p.pickedCandidates[cd.Surface] = true
										} else {
											delete(p.pickedCandidates, cd.Surface)
										}
									}
									if cd.Reading != "" {
										ui.Text(c, cd.Reading).FontSize(10).TextColor(colors.faint).SingleLine()
									}
									ui.Box(c).Padding(1, 5).Radius(4).Border(1, t.Border).Shrink(0).Children(func() {
										ui.Text(c, proofread.TermCandidateSourceLabel(cd.Source)).FontSize(10).TextColor(colors.faint).SingleLine().Role(ui.RoleNone)
									})
									ui.Text(c, fmt.Sprintf("%d回", cd.Count)).FontSize(10).TextColor(colors.faint).SingleLine().Shrink(0)
								})
							}
						})
					})

					ui.Text(c, "登録すると扱いは「守る」になります。表記を揃えたい語は、登録したあとに一覧で「揃える」に変えて別表記を足してください。").
						FontSize(11).LineHeight(1.55).TextColor(colors.faint)
				})
			}

			ui.Row(c).FillWidth().Wrap().Justify(ui.End).Gap(6).Children(func() {
				proofSmallButton(c.Key("import-file"), "ファイルから読み込む", false, disabled).OnClick(a.importProofreadDictionary)
				proofSmallButton(c.Key("export-file"), "ファイルへ保存", false, disabled || len(terms) == 0).OnClick(a.exportProofreadDictionary)
			})
		})
	} else {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.TextInput(c.Key("dict-search"), &p.dictQuery).FillWidth().Height(28).FontSize(12).
				Placeholder("表記・読み・覚書から検索").Label("辞書を検索").Disabled(disabled)

			ui.Row(c).FillWidth().Gap(6).Children(func() {
				kindLabels := []string{"すべての種別"}
				kindValues := []string{"all"}
				for _, k := range proofread.TermKinds {
					kindLabels = append(kindLabels, proofread.TermKindLabel(k))
					kindValues = append(kindValues, string(k))
				}
				curKindLabel := kindLabels[0]
				for i, v := range kindValues {
					if v == p.dictKind {
						curKindLabel = kindLabels[i]
						break
					}
				}
				if ui.Select(c.Key("dict-kind-filter"), &curKindLabel, kindLabels).Grow(1).Basis(0).MinWidth(0).
					Label("種別で絞り込む").Disabled(disabled).Changed() {
					for i, lbl := range kindLabels {
						if lbl == curKindLabel {
							p.dictKind = kindValues[i]
							break
						}
					}
				}

				orderLabels := []string{"表記順", "更新が新しい順"}
				curOrderLabel := orderLabels[0]
				if p.dictOrder == proofread.TermOrderRecent {
					curOrderLabel = orderLabels[1]
				}
				if ui.Select(c.Key("dict-order"), &curOrderLabel, orderLabels).Grow(1).Basis(0).MinWidth(0).
					Label("並び順").Disabled(disabled).Changed() {
					if curOrderLabel == orderLabels[1] {
						p.dictOrder = proofread.TermOrderRecent
					} else {
						p.dictOrder = proofread.TermOrderSurface
					}
				}
			})

			needle := strings.TrimSpace(p.dictQuery)
			var filtered []proofread.Term
			for _, term := range terms {
				if p.dictKind != "all" && string(term.Kind) != p.dictKind {
					continue
				}
				if needle != "" &&
					!strings.Contains(term.Surface, needle) &&
					!strings.Contains(term.Reading, needle) &&
					!strings.Contains(term.Note, needle) {
					continue
				}
				filtered = append(filtered, term)
			}
			visibleTerms := proofread.SortTerms(filtered, p.dictOrder)

			if len(visibleTerms) == 0 {
				msg := "まだ語が登録されていません。「一括入力」から並べて登録できます。"
				if len(terms) > 0 {
					msg = "この絞り込みに合う語はありません。"
				}
				ui.Column(c).FillWidth().Padding(18, 8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, msg).FontSize(12).LineHeight(1.6).TextColor(colors.faint)
				})
			} else {
				for _, term := range visibleTerms {
					tm := term
					isEditing := p.editingTermID == tm.ID
					borderCol := t.Border
					if isEditing {
						borderCol = t.Accent
					}
					ui.Column(c.Key("term-"+tm.ID)).FillWidth().Radius(8).Border(1, borderCol).Background(t.Surface).Clip().Children(func() {
						row := ui.ButtonBase(c.Key("row-"+tm.ID)).Role(ui.RoleButton).Label(tm.Surface).Expanded(isEditing).
							FillWidth().Padding(7, 9).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Disabled(disabled)
						if row.Hovered() {
							row.Background(colors.strong)
						}
						row.Children(func() {
							ui.Row(c).Grow(1).MinWidth(0).Gap(7).AlignItems(ui.Center).Children(func() {
								ui.Text(c, tm.Surface).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
								if tm.Reading != "" {
									ui.Text(c, tm.Reading).FontSize(10).TextColor(colors.faint).SingleLine().Role(ui.RoleNone)
								}
							})
							ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
								ui.Box(c).Padding(1, 5).Radius(4).Border(1, t.Border).Children(func() {
									ui.Text(c, proofread.TermKindLabel(tm.Kind)).FontSize(10).TextColor(colors.faint).SingleLine().Role(ui.RoleNone)
								})
								if len(tm.Variants) > 0 {
									ui.Box(c).Padding(1, 5).Radius(4).Background(t.SurfaceHover).Children(func() {
										ui.Text(c, fmt.Sprintf("別表記%d", len(tm.Variants))).FontSize(10).TextColor(t.TextMuted).SingleLine().Role(ui.RoleNone)
									})
								}
								ui.Box(c).Padding(1, 5).Radius(4).Background(t.SurfaceHover).Children(func() {
									ui.Text(c, proofread.TermPolicyLabel(tm.Policy)).FontSize(10).TextColor(t.TextMuted).SingleLine().Role(ui.RoleNone)
								})
							})
						}).OnClick(func() {
							if p.editingTermID == tm.ID {
								p.editingTermID = ""
								p.editError = ""
								return
							}
							p.editingTermID = tm.ID
							p.editSurface = tm.Surface
							p.editReading = tm.Reading
							p.editKind = tm.Kind
							p.editPolicy = tm.Policy
							p.editVariants = proofread.FormatVariants(tm.Variants)
							p.editNote = tm.Note
							p.editError = ""
						})

						if isEditing {
							ui.Column(c.Key("edit-"+tm.ID)).FillWidth().Padding(6, 9, 9, 9).Gap(6).
								BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
								proofTermFieldRow(c, "表記", func() {
									ui.TextInput(c.Key("ed-surf"), &p.editSurface).Grow(1).MinWidth(0).Height(26).FontSize(12).Label("表記").Disabled(disabled)
								})
								proofTermFieldRow(c, "読み", func() {
									ui.TextInput(c.Key("ed-read"), &p.editReading).Grow(1).MinWidth(0).Height(26).FontSize(12).Label("読み").Disabled(disabled)
								})
								proofTermFieldRow(c, "種別", func() {
									labels := make([]string, len(proofread.TermKinds))
									for i, k := range proofread.TermKinds {
										labels[i] = proofread.TermKindLabel(k)
									}
									cur := proofread.TermKindLabel(p.editKind)
									if ui.Select(c.Key("ed-kind"), &cur, labels).Grow(1).MinWidth(0).Label("種別").Disabled(disabled).Changed() {
										for i, lbl := range labels {
											if lbl == cur {
												p.editKind = proofread.TermKinds[i]
												break
											}
										}
									}
								})
								proofTermFieldRow(c, "扱い", func() {
									labels := make([]string, len(proofread.TermPolicies))
									for i, pol := range proofread.TermPolicies {
										labels[i] = proofread.TermPolicyLabel(pol)
									}
									cur := proofread.TermPolicyLabel(p.editPolicy)
									if ui.Select(c.Key("ed-pol"), &cur, labels).Grow(1).MinWidth(0).Label("扱い").Disabled(disabled).Changed() {
										for i, lbl := range labels {
											if lbl == cur {
												p.editPolicy = proofread.TermPolicies[i]
												break
											}
										}
									}
								})
								proofTermFieldRow(c, "別表記", func() {
									ui.TextInput(c.Key("ed-var"), &p.editVariants).Grow(1).MinWidth(0).Height(26).FontSize(12).
										Placeholder("誤りやすい表記を / で区切る").Label("別表記").Disabled(disabled)
								})
								proofTermFieldRow(c, "覚書", func() {
									ui.TextInput(c.Key("ed-note"), &p.editNote).Grow(1).MinWidth(0).Height(26).FontSize(12).
										Placeholder("設定や由来のメモ").Label("覚書").Disabled(disabled)
								})

								if p.editError != "" {
									ui.Text(c, p.editError).FontSize(11).LineHeight(1.5).TextColor(t.Danger)
								}

								ui.Row(c).FillWidth().Wrap().Justify(ui.End).Gap(5).Padding(2, 0, 0).Children(func() {
									moveLabel := "プロジェクトへ移す"
									if activeScope == proofread.TermScopeProject {
										moveLabel = "共通へ移す"
									}
									moveBtn := proofSmallButton(c.Key("ed-move"), moveLabel, false, disabled || !hasProject)
									if !hasProject {
										moveBtn.Tooltip("フォルダを開くとプロジェクト辞書へ移せます")
									}
									moveBtn.OnClick(func() {
										targetScope := proofread.TermScopeProject
										targetList := p.projectTerms
										if activeScope == proofread.TermScopeProject {
											targetScope = proofread.TermScopeGlobal
											targetList = p.globalTerms
										}
										if slices.ContainsFunc(targetList, func(e proofread.Term) bool { return e.Surface == tm.Surface }) {
											p.editError = "移動先の辞書に同じ表記があります"
											return
										}
										remaining := slices.DeleteFunc(slices.Clone(terms), func(e proofread.Term) bool { return e.ID == tm.ID })
										moved := append(slices.Clone(targetList), proofread.RetargetTerm(tm, targetScope))
										applyTerms(remaining)
										if targetScope == proofread.TermScopeProject {
											a.saveProjectProofreadTerms(moved)
											p.dictNotice = "「" + tm.Surface + "」をこのプロジェクトへ移しました。"
										} else {
											a.saveGlobalProofreadTerms(moved)
											p.dictNotice = "「" + tm.Surface + "」を共通へ移しました。"
										}
										p.editingTermID = ""
										p.editError = ""
									})
									proofSmallButton(c.Key("ed-del"), "削除", false, disabled).OnClick(func() {
										next := slices.DeleteFunc(slices.Clone(terms), func(e proofread.Term) bool { return e.ID == tm.ID })
										applyTerms(next)
										p.editingTermID = ""
										p.editError = ""
										p.dictNotice = ""
									})
									proofSmallButton(c.Key("ed-save"), "保存", true, disabled).OnClick(func() {
										if errMsg := proofread.ValidateTermSurface(p.editSurface, terms, tm.ID); errMsg != "" {
											p.editError = errMsg
											return
										}
										trimmed := strings.TrimSpace(p.editSurface)
										next := proofread.UpdateTerm(terms, tm.ID, proofread.TermPatch{
											Surface:  trimmed,
											Reading:  p.editReading,
											Kind:     p.editKind,
											Policy:   p.editPolicy,
											Variants: proofread.ParseVariantInput(p.editVariants, trimmed),
											Note:     p.editNote,
										})
										applyTerms(next)
										p.editingTermID = ""
										p.editError = ""
										p.dictNotice = "「" + trimmed + "」を更新しました。"
									})
								})
							})
						}
					})
				}
			}
		})
	}

	if p.dictNotice != "" {
		ui.Text(c, p.dictNotice).FontSize(11).LineHeight(1.6).TextColor(colors.secondary)
	}
	if len(p.dictRejected) > 0 {
		ui.Column(c).FillWidth().Gap(3).Padding(0, 0, 0, 8).Children(func() {
			for i, rej := range p.dictRejected {
				ui.Text(c.Key(fmt.Sprintf("rej-%d", i)), rej.Line+" — "+rej.Reason).
					FontSize(11).LineHeight(1.5).TextColor(t.Danger)
			}
		})
	}

	scopeNote := "この辞書はどのワークスペースでも使われます。"
	if activeScope == proofread.TermScopeProject {
		scopeNote = "この辞書はワークスペースの .then/project.json に保存されます。"
	}
	ui.Text(c, "「守る」に指定した語は、どのルールも触れません。「揃える」に指定した語は、別表記の混入とルビの読みの食い違いを「辞書の表記ゆれ」ルールが見ます。"+scopeNote).
		FontSize(11).LineHeight(1.6).TextColor(colors.faint).Margin(2, 0, 0)
}

func proofFilterChip(c *ui.Context, label string, count int, active, disabled bool) ui.Element {
	t, colors := c.Theme(), panelTheme(c)
	btn := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).
		Height(24).Padding(0, 8).Gap(5).Radius(12).Border(1, t.Border).Disabled(disabled)
	ink := t.TextMuted
	if active {
		btn.BorderColor(t.Accent).Background(t.Accent.Alpha(.14))
		ink = t.Text
	} else if btn.Hovered() {
		btn.BorderColor(colors.border)
		ink = t.Text
	}
	return btn.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(ink).SingleLine().Role(ui.RoleNone)
		if count > 0 {
			ui.Text(c, strconv.Itoa(count)).FontSize(10).TextColor(colors.faint).SingleLine().Role(ui.RoleNone)
		}
	})
}

func proofSmallButton(c *ui.Context, label string, primary, disabled bool) ui.Element {
	t, colors := c.Theme(), panelTheme(c)
	btn := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).
		Height(24).Padding(0, 9).Radius(5).Border(1, t.Border).Disabled(disabled)
	ink := t.TextMuted
	if primary {
		btn.BorderColor(t.Accent)
		ink = t.Text
	}
	if btn.Hovered() && !disabled {
		btn.BorderColor(colors.border).Background(t.Surface)
		ink = t.Text
	}
	if disabled {
		btn.Opacity(0.5)
	}
	return btn.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(ink).SingleLine().Role(ui.RoleNone)
	})
}

func proofTermFieldRow(c *ui.Context, label string, field func()) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted).Width(38).Shrink(0)
		field()
	})
}
