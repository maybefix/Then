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
	"github.com/egoist/mygo/style"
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
	bodyScroll *ui.ScrollState
	scrollView string
	result     proofread.Result
	scanning   bool
	scanSig    string
	pendingSig string
	pendingAt  time.Time
	scanTimer  func()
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
			a.bumpStatus()
		}
	}
	a.bumpPanels()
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

func (a *application) updateProofreadScan(tab *manuscriptTab, text string) {
	c := ui.Current()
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

	scheduleScan := func(d time.Duration) {
		if p.scanTimer != nil {
			p.scanTimer()
		}
		p.scanTimer = c.After(d, func() {
			p.scanTimer = nil
			a.bumpPanels()
		})
		if a.wake != nil {
			a.wake(d)
		}
	}

	now := c.Now()
	if sig != p.pendingSig {
		p.pendingSig = sig
		p.pendingAt = now.Add(proofreadScanDebounce)
		p.scanning = true
		scheduleScan(proofreadScanDebounce)
		return
	}
	if now.Before(p.pendingAt) {
		p.scanning = true
		scheduleScan(p.pendingAt.Sub(now))
		return
	}

	if p.scanTimer != nil {
		p.scanTimer()
		p.scanTimer = nil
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
	a.bumpApp()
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
	a.bumpApp()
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
				a.bumpStatus()
				a.bumpPanels()
				return
			}
			if path != "" {
				a.proofread.dictNotice = path + " に書き出しました。"
			}
			a.bumpPanels()
			a.bumpStatus()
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
				a.bumpStatus()
				a.bumpPanels()
				return
			}
			if len(paths) > 0 {
				a.importProofreadText(string(data), "ファイルから")
			}
			a.bumpPanels()
			a.bumpStatus()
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

func proofreadSeverityColors(t *ui.Theme, sev proofread.Severity) (bg, fg style.Color) {
	switch sev {
	case proofread.SeverityMust:
		return t.Danger.Alpha(.18), t.Danger
	case proofread.SeverityShould:
		return t.Accent.Alpha(.18), t.Text
	default:
		return t.SurfaceHover, t.TextMuted
	}
}

func (a *application) proofreadPanelView(disabled bool) {
	p := &a.proofread
	hasProject := a.project != nil
	p.ensureInit(hasProject)

	tab := a.propertyTab()
	text := ""
	if tab != nil {
		text = tab.editor.Text().String()
	}
	a.updateProofreadScan(tab, text)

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

	colors := panelTheme()
	pane := ui.Column().Key("proofread").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0)).Label(proofreadPanelTitle).Role(ui.RoleGroup)
	pane.Children(func() {
		// Top row: view switcher + status.
		ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(8, 12), style.Gap(8), style.Align(style.Center), style.BorderColor(style.Palette.
			Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Row().Style(style.Gap(2), style.Padding(2), style.Radius(7), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(colors.strong)).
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
					btnStyle := []style.Attr{
						style.Height(24), style.Padding(0, 8), style.Gap(4), style.Radius(5),
						style.TextColor(style.Palette.TextMuted),
					}
					badgeBg, badgeInk := style.Palette.SurfaceHover, style.Palette.TextMuted
					if active {
						btnStyle = append(btnStyle, style.Background(style.Palette.Background), style.TextColor(style.Palette.Text))
						badgeBg, badgeInk = style.Palette.Accent.Alpha(.20), colors.secondary
					} else {
						btnStyle = append(btnStyle, style.Hover(style.TextColor(style.Palette.Text)))
					}
					btn := ui.ButtonBase().Key("tab-" + item.id).Role(ui.RoleTab).AccessSelected(active).
						Label(item.label).Style(btnStyle...).Disabled(disabled)
					id := item.id
					btn.Children(func() {
						ui.Text(item.label).Style(style.FontSize(12), style.SingleLine(true)).Role(ui.RoleNone)
						ui.Box().Style(style.MinWidth(16), style.Height(15), style.Padding(0, 4), style.Radius(8), style.Background(badgeBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Text(strconv.Itoa(item.count)).Style(style.FontSize(10), style.TextColor(badgeInk), style.SingleLine(true)).Role(ui.RoleNone)
						})
					}).OnClick(func() {
						p.view = id
						a.bumpPanels()
					})
				}
			})
			ui.Box().Style(style.Grow(1))
			statusText := fmt.Sprintf("%d文", p.result.SentenceCount)
			if p.scanning {
				statusText = "校正中…"
			}
			ui.Text(statusText).Style(style.FontSize(11), style.TextColor(colors.faint), style.SingleLine(true), style.NoShrink(true))
		})

		if p.bodyScroll == nil || p.scrollView != p.view {
			p.bodyScroll = ui.NewScrollState()
			p.scrollView = p.view
		}
		savedScrollY := p.bodyScroll.Y()
		sv := ui.ScrollView().Key("body-"+p.view).Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0)).ScrollbarAxes(false, true).TrackScroll(p.bodyScroll)
		if savedScrollY > 0 {
			p.bodyScroll.ScrollTo(0, savedScrollY)
		}
		sv.Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(10, 12, 16, 12), style.Gap(8)).Children(func() {
				switch p.view {
				case "rules":
					a.proofreadRulesView(countByRule, disabled)
				case "dictionary":
					a.proofreadDictionaryView(text, hasProject, disabled)
				default:
					a.proofreadIssuesView(tab, ignoreKey, ignoredKeys, ignoredSet, enabledRules, countByRule, activeCount, hasProject, disabled)
				}
			})
		})
	})
}

func (a *application) proofreadIssuesView(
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
	colors := panelTheme()

	if len(countByRule) > 0 {
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(5)).Children(func() {
			allActive := p.ruleFilter == ""
			allBtn := proofFilterChip("すべて", 0, allActive, disabled).Key("filter-all")
			allBtn.OnClick(func() {
				p.ruleFilter = ""
				a.bumpPanels()
			})
			for _, rule := range enabledRules {
				cnt := countByRule[rule.ID]
				if cnt <= 0 {
					continue
				}
				active := p.ruleFilter == rule.ID
				ruleID := rule.ID
				chip := proofFilterChip(rule.Name, cnt, active, disabled).Key("filter-" + rule.ID).
					Tooltip("出典: " + proofreadSourceLabel(rule))
				chip.OnClick(func() {
					if p.ruleFilter == ruleID {
						p.ruleFilter = ""
					} else {
						p.ruleFilter = ruleID
					}
					a.bumpPanels()
				})
			}
		})
	}

	if p.termNotice != "" {
		notice := ui.ButtonBase().Key("term-notice").Role(ui.RoleButton).Label(p.termNotice).Tooltip("閉じる").
			Style(style.Width(style.Fill), style.Padding(7, 9), style.Radius(7), style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(.6)), style.Background(style.Palette.Accent.Alpha(.12)), style.Justify(style.Start)).Disabled(disabled)
		notice.Children(func() {
			ui.Text(p.termNotice).Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(colors.secondary)).Role(ui.RoleNone)
		}).OnClick(func() {
			p.termNotice = ""
			a.bumpPanels()
		})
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
		ui.Column().Style(style.Width(style.Fill), style.Padding(18, 8), style.Align(style.Center)).Children(func() {
			ui.Text(emptyMsg).Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(colors.faint))
		})
	} else {
		for _, iss := range visible {
			a.proofreadIssueCard(tab, iss, ignoreKey, ignoredKeys, hasProject, disabled)
		}
	}

	if p.result.Truncated {
		ui.Text("指摘が多いため途中で打ち切りました。直してから再度確認します。").
			Style(style.FontSize(11), style.LineHeight(1.6), style.TextColor(colors.faint))
	}

	if len(ignoredKeys) > 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.BorderColor(style.Palette.
			Border), style.BorderWidth(1, 0, 0, 0), style.Margin(4, 0, 0), style.Padding(10, 0, 0)).
			Children(func() {
				toggleLabel := fmt.Sprintf("無視した指摘 %d件", len(ignoredKeys))
				if p.showIgnored {
					toggleLabel = "無視した指摘を閉じる"
				}
				toggle := ui.ButtonBase().Key("ignored-toggle").Role(ui.RoleButton).Label(toggleLabel).
					Expanded(p.showIgnored).Style(style.Justify(style.Start), style.Padding(2, 0)).Disabled(disabled)
				toggle.Children(func() {
					ui.Text(toggleLabel).Style(style.FontSize(11), style.TextColor(colors.faint)).Role(ui.RoleNone)
				}).OnClick(func() {
					p.showIgnored = !p.showIgnored
					a.bumpPanels()
				})

				if p.showIgnored {
					byKey := make(map[string]proofread.Issue, len(p.result.Issues))
					for _, iss := range p.result.Issues {
						byKey[iss.Key] = iss
					}
					for _, k := range ignoredKeys {
						key := k
						ui.Row().Key("ign-"+key).Style(style.Width(style.Fill), style.Padding(5, 7), style.Gap(8), style.Align(style.Center), style.Radius(7), style.BorderWidth(1), style.BorderColor(style.Palette.
							Border), style.Background(style.Palette.
							Surface)).Children(func() {
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
								if iss, ok := byKey[key]; ok {
									ui.Text(iss.RuleName).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
									ui.Text(iss.Excerpt.Match).Style(style.FontSize(11), style.TextColor(colors.secondary), style.SingleLine(true), style.Ellipsis("…"))
								} else {
									label := key
									if parts := strings.SplitN(key, ":", 3); len(parts) == 3 && parts[2] != "" {
										label = parts[2]
									}
									ui.Text(label).Style(style.FontSize(11), style.TextColor(colors.secondary), style.SingleLine(true), style.Ellipsis("…"))
								}
							})
							proofSmallButton("戻す", false, disabled).Key("restore-" + key).OnClick(func() {
								next := slices.DeleteFunc(slices.Clone(ignoredKeys), func(s string) bool { return s == key })
								a.setProofreadIgnoredForKey(ignoreKey, next)
							})
						})
					}
					ui.Row().Style(style.Width(style.Fill), style.Margin(2, 0, 0)).Children(func() {
						proofSmallButton("すべて戻す", false, disabled).Key("restore-all").OnClick(func() {
							a.setProofreadIgnoredForKey(ignoreKey, nil)
						})
					})
				}
			})
	}
}

func (a *application) proofreadIssueCard(
	tab *manuscriptTab,
	iss proofread.Issue,
	ignoreKey string,
	ignoredKeys []string,
	hasProject bool,
	disabled bool,
) {
	c := ui.Current()
	p := &a.proofread
	t, colors := c.Theme(), panelTheme()
	isSelected := p.selectedKey == iss.Key
	rule := proofread.RuleByID[iss.RuleID]
	canAddTerm := rule != nil && rule.WordScoped
	isAdding := p.addingIssueKey == iss.Key

	borderColor := style.Palette.Border
	if isSelected {
		borderColor = style.Palette.Accent
	}
	card := ui.Column().Key("iss-"+iss.Key).Style(style.Width(style.Fill), style.Radius(9), style.BorderWidth(1), style.BorderColor(borderColor), style.Background(style.Palette.Surface), style.Overflow(style.Clip))
	card.Children(func() {
		if isSelected {
			ui.Box().Key("sel-bar").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(3), style.Background(style.Palette.Accent))
		}
		mainBtn := ui.ButtonBase().Key("jump").Role(ui.RoleButton).
			Label(iss.RuleName+" "+iss.Excerpt.Match).
			Style(style.Width(style.Fill), style.Direction(style.Vertical), style.Align(style.Stretch), style.Justify(style.Start), style.Padding(9, 10, 7, 10), style.Gap(4), style.Hover(style.Background(colors.strong))).
			Disabled(disabled)
		mainBtn.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				sevBg, sevFg := proofreadSeverityColors(t, iss.Severity)
				ui.Box().Style(style.Padding(1, 5), style.Radius(4), style.Background(sevBg), style.NoShrink(true)).Children(func() {
					ui.Text(proofread.SeverityLabel(iss.Severity)).Style(style.FontSize(10), style.TextColor(sevFg), style.SingleLine(true)).Role(ui.RoleNone)
				})
				ui.Text(iss.RuleName).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Grow(1)).Role(ui.RoleNone)
			})
			ui.Row().Style(style.Width(style.Fill), style.Gap(1), style.Align(style.Center), style.Overflow(style.Clip)).Children(func() {
				if iss.Excerpt.Before != "" {
					ui.Text(iss.Excerpt.Before).Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
				}
				ui.Box().Style(style.Padding(0, 2), style.Radius(3), style.Background(style.Palette.Accent.Alpha(.26)), style.NoShrink(true)).Children(func() {
					ui.Text(iss.Excerpt.Match).Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(style.Palette.Text), style.SingleLine(true)).Role(ui.RoleNone)
				})
				if iss.Excerpt.After != "" {
					ui.Text(iss.Excerpt.After).Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(colors.faint), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Grow(1)).Role(ui.RoleNone)
				}
			})
			ui.Text(iss.Message).Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(colors.secondary)).Role(ui.RoleNone)
			if iss.Detail != "" {
				ui.Text(iss.Detail).Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(colors.faint)).Role(ui.RoleNone)
			}
		}).OnClick(func() {
			p.selectedKey = iss.Key
			a.revealProofreadRange(tab, iss.From, iss.To)
		})

		ui.Row().Style(style.Width(style.Fill), style.Padding(0, 10, 9, 10), style.Gap(5), style.Justify(style.End), style.Wrap(true)).Children(func() {
			if iss.HasReplacement {
				label := "→ " + iss.Replacement
				tip := "「" + iss.Replacement + "」に置き換える"
				if iss.Replacement == "" {
					label = "削除"
					tip = "この箇所を削除する"
				}
				proofSmallButton(label, true, disabled).Key("replace").Tooltip(tip).OnClick(func() {
					p.selectedKey = iss.Key
					a.replaceProofreadRange(tab, iss.From, iss.To, iss.Replacement)
				})
			}
			if canAddTerm {
				proofSmallButton("辞書", false, disabled).Key("add-term").
					Tooltip("この語を辞書に登録して、以後どのルールも触れないようにする").
					OnClick(func() {
						if p.addingIssueKey == iss.Key {
							p.addingIssueKey = ""
							p.addingError = ""
							a.bumpPanels()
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
						a.bumpPanels()
					})
			}
			proofSmallButton("無視", false, disabled).Key("ignore").OnClick(func() {
				next := append(slices.Clone(ignoredKeys), iss.Key)
				a.setProofreadIgnoredForKey(ignoreKey, next)
			})
		})

		if isAdding {
			ui.Column().Key("add-form").Style(style.Width(style.Fill), style.Padding(8, 10, 9, 10), style.Gap(6), style.Background(colors.strong), style.BorderColor(style.Palette.
				Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
				errSig := ui.NewSignal(p.addingError)
				surfSig := bindField(&p.addingSurface, func() {
					if p.addingError != "" {
						p.addingError = ""
						errSig.Set("")
					}
				})
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
					ui.Text("表記").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(34), style.NoShrink(true))
					ui.TextInput(surfSig).Key("add-surface").Style(style.Grow(1), style.MinWidth(0), style.Height(26), style.FontSize(12)).
						Label("辞書に登録する表記").Disabled(disabled)
				})
				if hasProject {
					ui.Row().Style(style.Gap(2), style.Padding(2), style.Radius(7), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Background)).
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
							btnStyle := []style.Attr{style.Height(22), style.Padding(0, 8), style.Radius(5)}
							ink := style.Palette.TextMuted
							if active {
								btnStyle = append(btnStyle, style.Background(style.Palette.Surface))
								ink = style.Palette.Text
							}
							btn := ui.ButtonBase().Key("add-sc-" + string(scope)).Role(ui.RoleButton).Label(sc.label).
								Style(btnStyle...).Disabled(disabled)
							btn.Children(func() {
								ui.Text(sc.label).Style(style.FontSize(11), style.TextColor(ink), style.SingleLine(true)).Role(ui.RoleNone)
							}).OnClick(func() {
								p.addingScope = scope
								a.bumpPanels()
							})
						}
					})
				}
				ui.Text("指摘された語より広い範囲が名前のこともあります。必要なら書き足してください。").
					Style(style.FontSize(11), style.LineHeight(1.55), style.TextColor(colors.faint))
				ui.Dynamic(func() {
					if msg := errSig.Get(); msg != "" {
						ui.Text(msg).Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Palette.Danger))
					}
				})
				ui.Row().Style(style.Width(style.Fill), style.Gap(5), style.Justify(style.End)).Children(func() {
					proofSmallButton("やめる", false, disabled).Key("add-cancel").OnClick(func() {
						p.addingIssueKey = ""
						p.addingError = ""
						a.bumpPanels()
					})
					proofSmallButton("辞書に追加", true, false).Key("add-submit").
						Disabled(func() bool { return disabled || strings.TrimSpace(surfSig.Get()) == "" }).
						OnClick(func() {
							if failure := a.addProofreadTermFromIssue(p.addingSurface, p.addingScope); failure != "" {
								p.addingError = failure
								errSig.Set(failure)
								return
							}
							p.addingIssueKey = ""
							p.addingError = ""
							a.bumpPanels()
						})
				})
			})
		}
	})
}

func (a *application) proofreadRulesView(countByRule map[string]int, disabled bool) {
	c := ui.Current()
	p := &a.proofread
	t, colors := c.Theme(), panelTheme()

	ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, 12, 0), style.Gap(7), style.BorderColor(style.Palette.
		Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("一文の目安").Style(style.FontSize(12), style.TextColor(colors.secondary), style.Grow(1))
			lenSig := bindField(&p.maxLenInput, func() {
				if v, err := strconv.Atoi(strings.TrimSpace(p.maxLenInput)); err == nil {
					clamped := max(20, min(200, v))
					if clamped != p.settings.MaxSentenceLength {
						p.settings.MaxSentenceLength = clamped
						a.proofread.invalidateProofreadScan()
						a.storeWritingSettings()
						a.saveState()
					}
				}
			})
			commitMaxLen := func() {
				v, err := strconv.Atoi(strings.TrimSpace(p.maxLenInput))
				if err != nil {
					v = 80
				}
				p.settings.MaxSentenceLength = max(20, min(200, v))
				a.saveProofreadSettings()
				lenSig.Set(p.maxLenInput)
				a.bumpPanels()
			}
			lenInput := ui.TextInput(lenSig)
			lenInput.OnSubmit(commitMaxLen)
			lenInput.Key("max-sentence-len").Style(style.Width(62), style.Height(26), style.FontSize(12)).
				Label("一文の目安").Disabled(disabled).
				OnFocusLeave(func() {
					v, err := strconv.Atoi(strings.TrimSpace(p.maxLenInput))
					if err != nil {
						v = p.settings.MaxSentenceLength
					}
					clamped := max(20, min(200, v))
					if clamped != p.settings.MaxSentenceLength || p.maxLenInput != strconv.Itoa(clamped) {
						p.settings.MaxSentenceLength = clamped
						a.saveProofreadSettings()
						lenSig.Set(p.maxLenInput)
						a.bumpPanels()
					}
				})
			ui.Text("字").Style(style.FontSize(11), style.TextColor(colors.faint))
		})

		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("一文の読点").Style(style.FontSize(12), style.TextColor(colors.secondary), style.Grow(1))
			commaSig := bindField(&p.maxCommasInput, func() {
				if v, err := strconv.Atoi(strings.TrimSpace(p.maxCommasInput)); err == nil {
					clamped := max(1, min(12, v))
					if clamped != p.settings.MaxCommasPerSentence {
						p.settings.MaxCommasPerSentence = clamped
						a.proofread.invalidateProofreadScan()
						a.storeWritingSettings()
						a.saveState()
					}
				}
			})
			commitMaxCommas := func() {
				v, err := strconv.Atoi(strings.TrimSpace(p.maxCommasInput))
				if err != nil {
					v = 4
				}
				p.settings.MaxCommasPerSentence = max(1, min(12, v))
				a.saveProofreadSettings()
				commaSig.Set(p.maxCommasInput)
				a.bumpPanels()
			}
			commaInput := ui.TextInput(commaSig)
			commaInput.OnSubmit(commitMaxCommas)
			commaInput.Key("max-commas").Style(style.Width(62), style.Height(26), style.FontSize(12)).
				Label("一文の読点").Disabled(disabled).
				OnFocusLeave(func() {
					v, err := strconv.Atoi(strings.TrimSpace(p.maxCommasInput))
					if err != nil {
						v = p.settings.MaxCommasPerSentence
					}
					clamped := max(1, min(12, v))
					if clamped != p.settings.MaxCommasPerSentence || p.maxCommasInput != strconv.Itoa(clamped) {
						p.settings.MaxCommasPerSentence = clamped
						a.saveProofreadSettings()
						commaSig.Set(p.maxCommasInput)
						a.bumpPanels()
					}
				})
			ui.Text("個").Style(style.FontSize(11), style.TextColor(colors.faint))
		})

		skipSig := ui.NewSignal(p.settings.SkipDialogue)
		ui.Checkbox(skipSig, "会話文（「」）を対象から外す").Key("skip-dialogue").Disabled(disabled).OnChange(func() {
			p.settings.SkipDialogue = skipSig.Peek()
			a.saveProofreadSettings()
			a.bumpPanels()
		})
		ui.Text("語句の誤用・敬語・約物のルールは、この設定にかかわらず会話文も見ます。").
			Style(style.FontSize(10), style.LineHeight(1.6), style.TextColor(colors.faint))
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
		cardStyle := []style.Attr{
			style.Width(style.Fill), style.Padding(10), style.Gap(5), style.Radius(9),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Surface),
		}
		if !enabled {
			cardStyle = append(cardStyle, style.Opacity(0.55))
		}
		card := ui.Column().Key("rule-" + r.ID).Style(cardStyle...)
		card.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				checkedSig := ui.NewSignal(enabled)
				ui.Checkbox(checkedSig, r.Name).Key("en-"+r.ID).Style(style.Grow(1), style.MinWidth(0)).Disabled(disabled).OnChange(func() {
					if checkedSig.Peek() {
						p.settings.DisabledRules = slices.DeleteFunc(slices.Clone(p.settings.DisabledRules), func(id string) bool { return id == r.ID })
					} else if !slices.Contains(p.settings.DisabledRules, r.ID) {
						p.settings.DisabledRules = append(slices.Clone(p.settings.DisabledRules), r.ID)
					}
					a.saveProofreadSettings()
					a.bumpPanels()
				})
				ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					ui.Box().Style(style.Padding(1, 5), style.Radius(4), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
						ui.Text(proofread.TargetLabel(r.Target)).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
					})
					sevBg, sevFg := proofreadSeverityColors(t, r.Severity)
					ui.Box().Style(style.Padding(1, 5), style.Radius(4), style.Background(sevBg)).Children(func() {
						ui.Text(proofread.SeverityLabel(r.Severity)).Style(style.FontSize(10), style.TextColor(sevFg), style.SingleLine(true)).Role(ui.RoleNone)
					})
					ui.Text(strconv.Itoa(count)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.MinWidth(16), style.SingleLine(true))
				})
			})

			ui.Text(r.Summary).Style(style.FontSize(11), style.LineHeight(1.6), style.TextColor(style.Palette.TextMuted))
			scopeText := "会話文（「」）も対象"
			if r.RespectsDialogue && p.settings.SkipDialogue {
				scopeText = "会話文（「」）は対象外"
			}
			ui.Text(scopeText).Style(style.FontSize(10), style.LineHeight(1.5), style.TextColor(colors.faint))

			if len(r.Checks) > 0 {
				stopped := 0
				for _, ch := range r.Checks {
					if disabledChecks[ch.ID] {
						stopped++
					}
				}
				renderChecks := func(scrollMax float32) {
					renderRows := func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
							for _, ch := range r.Checks {
								chk := ch
								on := !disabledChecks[chk.ID]
								ui.Column().Key("chk-"+chk.ID).Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
									onSig := ui.NewSignal(on)
									ui.Checkbox(onSig, chk.Name).Key("cb-" + chk.ID).Disabled(disabled || !enabled).OnChange(func() {
										if onSig.Peek() {
											p.settings.DisabledChecks = slices.DeleteFunc(slices.Clone(p.settings.DisabledChecks), func(id string) bool { return id == chk.ID })
										} else if !slices.Contains(p.settings.DisabledChecks, chk.ID) {
											p.settings.DisabledChecks = append(slices.Clone(p.settings.DisabledChecks), chk.ID)
										}
										a.saveProofreadSettings()
										a.bumpPanels()
									})
									ui.Text(chk.Summary).Style(style.FontSize(10), style.LineHeight(1.5), style.TextColor(colors.faint), style.Padding(0, 0, 0, 22))
								})
							}
						})
					}
					if scrollMax > 0 {
						ui.ScrollView().Key("chk-scroll-"+r.ID).Style(style.Width(style.Fill), style.MaxHeight(scrollMax)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:proofread:chk:" + r.ID)).Children(renderRows)
					} else {
						ui.Column().Style(style.Width(style.Fill), style.Padding(2, 0, 0, 16)).Children(renderRows)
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
					btn := ui.ButtonBase().Key("chk-grp-"+r.ID).Role(ui.RoleButton).Label(summary).Expanded(open).
						Style(style.Justify(style.Start), style.Padding(2, 0, 2, 16)).Disabled(disabled)
					btn.Children(func() {
						ui.Text(prefix+summary).Style(style.FontSize(11), style.TextColor(colors.secondary)).Role(ui.RoleNone)
					}).OnClick(func() {
						p.openChecks[r.ID] = !open
						a.bumpPanels()
					})
					if open {
						ui.Column().Style(style.Width(style.Fill), style.Padding(4, 0, 0, 16)).Children(func() {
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
			srcBtn := ui.ButtonBase().Key("src-"+r.ID).Role(ui.RoleButton).Label(srcLabel).Expanded(srcOpen).
				Style(style.Justify(style.Start), style.Padding(2, 0)).Disabled(disabled)
			srcBtn.Children(func() {
				ui.Text(srcLabel).Style(style.FontSize(11), style.TextColor(colors.faint), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
			}).OnClick(func() {
				p.openSources[r.ID] = !srcOpen
				a.bumpPanels()
			})

			if srcOpen {
				ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.Margin(2, 0, 0)).Children(func() {
					for _, src := range r.Sources {
						s := src
						box := ui.Column().Key("s-"+s.Title).Style(style.Width(style.Fill), style.Padding(8, 9, 8, 11), style.Gap(3), style.Background(colors.strong), style.Radius(4), style.Overflow(style.Clip))
						box.Children(func() {
							ui.Box().Key("src-bar").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(2), style.Background(style.Palette.Accent))
							ui.Text(s.Title).Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Palette.Text))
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
								ui.Text(strings.Join(meta, " / ")).Style(style.FontSize(10), style.LineHeight(1.5), style.TextColor(colors.faint))
							}
							ui.Text(s.Basis).Style(style.FontSize(11), style.LineHeight(1.6), style.TextColor(colors.secondary))
							ui.Text("参照先: "+s.Locator).Style(style.FontSize(10), style.LineHeight(1.5), style.TextColor(colors.faint))
						})
					}
				})
			}
		})
	}

	ui.Text("出典は各ルールが拠りどころにした資料です。どの語をどう拾うかはThenの実装で、資料そのものが定めた検査手順ではありません。指摘を採るかどうかは原稿ごとに判断してください。").
		Style(style.FontSize(11), style.LineHeight(1.6), style.TextColor(colors.faint), style.Margin(4, 0, 0))
}

func (a *application) proofreadDictionaryView(text string, hasProject, disabled bool) {
	p := &a.proofread
	colors := panelTheme()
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
		a.bumpPanels()
	}

	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(6), style.Align(style.Center), style.Justify(style.SpaceBetween)).Children(func() {
		ui.Row().Style(style.Gap(2), style.Padding(2), style.Radius(7), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(colors.strong)).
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
				btnStyle := []style.Attr{style.Height(24), style.Padding(0, 8), style.Gap(5), style.Radius(5)}
				ink := style.Palette.TextMuted
				if active {
					btnStyle = append(btnStyle, style.Background(style.Palette.Background))
					ink = style.Palette.Text
				}
				if sc.off {
					btnStyle = append(btnStyle, style.Opacity(0.45))
				}
				btn := ui.ButtonBase().Key("sc-" + string(scope)).Role(ui.RoleButton).Label(sc.label).Tooltip(sc.tip).
					Style(btnStyle...).Disabled(disabled || sc.off)
				btn.Children(func() {
					ui.Text(sc.label).Style(style.FontSize(11), style.TextColor(ink), style.SingleLine(true)).Role(ui.RoleNone)
					ui.Text(strconv.Itoa(sc.count)).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
				}).OnClick(func() { switchScope(scope) })
			}
		})

		ui.Row().Style(style.Gap(4), style.NoShrink(true)).Children(func() {
			proofSmallButton("一括入力", p.dictMode == "bulk", disabled).Key("mode-bulk").OnClick(func() {
				p.dictMode = "bulk"
				a.bumpPanels()
			})
			proofSmallButton("一覧", p.dictMode == "list", disabled).Key("mode-list").OnClick(func() {
				p.dictMode = "list"
				a.bumpPanels()
			})
		})
	})

	if p.dictMode == "bulk" {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			ui.Text("1行に1語。タブ・カンマ・2つ以上の空白で区切ると、表記 / 読み / 種別 / 扱い / 別表記まで指定できます。種別は人物・地名・組織・用語、扱いは「守る」「揃える」「両方」。別表記は誤りやすい形を「/」で並べます。省いた欄は種別「その他」、扱い「守る」になります。").
				Style(style.FontSize(11), style.LineHeight(1.6), style.TextColor(colors.faint))

			bulkSig := bindField(&p.bulkDraft)
			bulkInput := ui.TextArea(bulkSig)
			bulkInput.Placeholder(proofreadBulkSampleHint)
			bulkInput.Key("bulk-input").Style(style.Width(style.Fill), style.Height(190), style.FontSize(12), style.LineHeight(1.6)).Label("辞書の一括入力").
				Disabled(disabled)

			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Justify(style.End), style.Gap(6)).Children(func() {
				proofSmallButton("原稿から候補を出す", false, disabled || strings.TrimSpace(text) == "").Key("collect-candidates").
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
						a.bumpPanels()
					})
				proofSmallButton("現在の辞書を書き出す", false, disabled || len(terms) == 0).Key("export-to-bulk").OnClick(func() {
					p.bulkDraft = proofread.FormatTermsForExport(terms)
					bulkSig.Set(p.bulkDraft)
					p.dictRejected = nil
					p.dictNotice = "一括入力欄に書き出しました。コピーして保管できます。"
					p.dictMode = "bulk"
					a.bumpPanels()
				})
				proofSmallButton("取り込む", true, false).Key("import-bulk").
					Disabled(func() bool { return disabled || strings.TrimSpace(bulkSig.Get()) == "" }).
					OnClick(func() {
						draft := p.bulkDraft
						p.bulkDraft = ""
						bulkSig.Set("")
						a.importProofreadText(draft, "")
						a.bumpPanels()
					})
			})

			if p.hasCandidates && len(p.candidates) > 0 {
				pickedCount := 0
				for _, cand := range p.candidates {
					if p.pickedCandidates[cand.Surface] {
						pickedCount++
					}
				}
				ui.Column().Key("candidates-box").Style(style.Width(style.Fill), style.Padding(9, 10), style.Gap(7), style.Radius(8), style.BorderWidth(1), style.BorderColor(style.Palette.
					Border), style.Background(style.Palette.
					Surface)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Gap(6)).Children(func() {
						ui.Textf("候補 %d件", len(p.candidates)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
						ui.Row().Style(style.Gap(4)).Children(func() {
							allPicked := pickedCount == len(p.candidates)
							toggleText := "すべて選ぶ"
							if allPicked {
								toggleText = "すべて解除"
							}
							proofSmallButton(toggleText, false, disabled).Key("cand-toggle-all").OnClick(func() {
								p.pickedCandidates = make(map[string]bool)
								if !allPicked {
									for _, cand := range p.candidates {
										p.pickedCandidates[cand.Surface] = true
									}
								}
								a.bumpPanels()
							})
							proofSmallButton(fmt.Sprintf("選んだ%d語を登録", pickedCount), true, disabled || pickedCount == 0).Key("cand-register").OnClick(func() {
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
									a.bumpPanels()
								}
							})
						})
					})

					ui.ScrollView().Key("cand-list").Style(style.Width(style.Fill), style.MaxHeight(260)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:proofread:cand")).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
							for _, cand := range p.candidates {
								cd := cand
								checked := p.pickedCandidates[cd.Surface]
								ui.Row().Key("cand-"+cd.Surface).Style(style.Width(style.Fill), style.Padding(2, 4), style.Gap(6), style.Align(style.Center)).Children(func() {
									candSig := ui.NewSignal(checked)
									ui.Checkbox(candSig, cd.Surface).Key("cand-cb-"+cd.Surface).Style(style.Grow(1), style.MinWidth(0)).Disabled(disabled).OnChange(func() {
										if p.pickedCandidates == nil {
											p.pickedCandidates = map[string]bool{}
										}
										if candSig.Peek() {
											p.pickedCandidates[cd.Surface] = true
										} else {
											delete(p.pickedCandidates, cd.Surface)
										}
										a.bumpPanels()
									})
									if cd.Reading != "" {
										ui.Text(cd.Reading).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true))
									}
									ui.Box().Style(style.Padding(1, 5), style.Radius(4), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.NoShrink(true)).Children(func() {
										ui.Text(proofread.TermCandidateSourceLabel(cd.Source)).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
									})
									ui.Textf("%d回", cd.Count).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true), style.NoShrink(true))
								})
							}
						})
					})

					ui.Text("登録すると扱いは「守る」になります。表記を揃えたい語は、登録したあとに一覧で「揃える」に変えて別表記を足してください。").
						Style(style.FontSize(11), style.LineHeight(1.55), style.TextColor(colors.faint))
				})
			}

			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Justify(style.End), style.Gap(6)).Children(func() {
				proofSmallButton("ファイルから読み込む", false, disabled).Key("import-file").OnClick(a.importProofreadDictionary)
				proofSmallButton("ファイルへ保存", false, disabled || len(terms) == 0).Key("export-file").OnClick(a.exportProofreadDictionary)
			})
		})
	} else {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			querySig := bindField(&p.dictQuery)
			searchInput := ui.TextInput(querySig)
			searchInput.Placeholder("表記・読み・覚書から検索")
			searchInput.Key("dict-search").Style(style.Width(style.Fill), style.Height(28), style.FontSize(12)).
				Label("辞書を検索").Disabled(disabled)

			ui.Row().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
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
				kindSig := ui.NewSignal(curKindLabel)
				ui.Select(kindSig, kindLabels).Key("dict-kind-filter").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).
					Label("種別で絞り込む").Disabled(disabled).OnChange(func() {
					chosen := kindSig.Peek()
					for i, lbl := range kindLabels {
						if lbl == chosen {
							p.dictKind = kindValues[i]
							break
						}
					}
					a.bumpPanels()
				})

				orderLabels := []string{"表記順", "更新が新しい順"}
				curOrderLabel := orderLabels[0]
				if p.dictOrder == proofread.TermOrderRecent {
					curOrderLabel = orderLabels[1]
				}
				orderSig := ui.NewSignal(curOrderLabel)
				ui.Select(orderSig, orderLabels).Key("dict-order").Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).
					Label("並び順").Disabled(disabled).OnChange(func() {
					if orderSig.Peek() == orderLabels[1] {
						p.dictOrder = proofread.TermOrderRecent
					} else {
						p.dictOrder = proofread.TermOrderSurface
					}
					a.bumpPanels()
				})
			})

			ui.Dynamic(func() {
				needle := strings.TrimSpace(querySig.Get())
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
					ui.Column().Style(style.Width(style.Fill), style.Padding(18, 8), style.Align(style.Center)).Children(func() {
						ui.Text(msg).Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(colors.faint))
					})
					return
				}
				for _, term := range visibleTerms {
					tm := term
					isEditing := p.editingTermID == tm.ID
					borderCol := style.Palette.Border
					if isEditing {
						borderCol = style.Palette.Accent
					}
					ui.Column().Key("term-"+tm.ID).Style(style.Width(style.Fill), style.Radius(8), style.BorderWidth(1), style.BorderColor(borderCol), style.Background(style.Palette.Surface), style.Overflow(style.Clip)).Children(func() {
						row := ui.ButtonBase().Key("row-"+tm.ID).Role(ui.RoleButton).Label(tm.Surface).Expanded(isEditing).
							Style(style.Width(style.Fill), style.Padding(7, 9), style.Gap(8), style.Align(style.Center), style.Justify(style.SpaceBetween), style.Hover(style.Background(colors.strong))).
							Disabled(disabled)
						row.Children(func() {
							ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(7), style.Align(style.Center)).Children(func() {
								ui.Text(tm.Surface).Style(style.FontSize(12), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Role(ui.RoleNone)
								if tm.Reading != "" {
									ui.Text(tm.Reading).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
								}
							})
							ui.Row().Style(style.Gap(4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
								ui.Box().Style(style.Padding(1, 5), style.Radius(4), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
									ui.Text(proofread.TermKindLabel(tm.Kind)).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
								})
								if len(tm.Variants) > 0 {
									ui.Box().Style(style.Padding(1, 5), style.Radius(4), style.Background(style.Palette.SurfaceHover)).Children(func() {
										ui.Textf("別表記%d", len(tm.Variants)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Role(ui.RoleNone)
									})
								}
								ui.Box().Style(style.Padding(1, 5), style.Radius(4), style.Background(style.Palette.SurfaceHover)).Children(func() {
									ui.Text(proofread.TermPolicyLabel(tm.Policy)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Role(ui.RoleNone)
								})
							})
						}).OnClick(func() {
							if p.editingTermID == tm.ID {
								p.editingTermID = ""
								p.editError = ""
								a.bumpPanels()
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
							a.bumpPanels()
						})

						if isEditing {
							ui.Column().Key("edit-"+tm.ID).Style(style.Width(style.Fill), style.Padding(6, 9, 9, 9), style.Gap(6), style.BorderColor(style.Palette.
								Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
								editErrSig := ui.NewSignal(p.editError)
								surfSig := bindField(&p.editSurface)
								readSig := bindField(&p.editReading)
								varSig := bindField(&p.editVariants)
								noteSig := bindField(&p.editNote)
								proofTermFieldRow("表記", func() {
									ui.TextInput(surfSig).Key("ed-surf").Style(style.Grow(1), style.MinWidth(0), style.Height(26), style.FontSize(12)).Label("表記").Disabled(disabled)
								})
								proofTermFieldRow("読み", func() {
									ui.TextInput(readSig).Key("ed-read").Style(style.Grow(1), style.MinWidth(0), style.Height(26), style.FontSize(12)).Label("読み").Disabled(disabled)
								})
								proofTermFieldRow("種別", func() {
									labels := make([]string, len(proofread.TermKinds))
									for i, k := range proofread.TermKinds {
										labels[i] = proofread.TermKindLabel(k)
									}
									kindEditSig := ui.NewSignal(proofread.TermKindLabel(p.editKind))
									ui.Select(kindEditSig, labels).Key("ed-kind").Style(style.Grow(1), style.MinWidth(0)).Label("種別").Disabled(disabled).OnChange(func() {
										cur := kindEditSig.Peek()
										for i, lbl := range labels {
											if lbl == cur {
												p.editKind = proofread.TermKinds[i]
												break
											}
										}
									})
								})
								proofTermFieldRow("扱い", func() {
									labels := make([]string, len(proofread.TermPolicies))
									for i, pol := range proofread.TermPolicies {
										labels[i] = proofread.TermPolicyLabel(pol)
									}
									polEditSig := ui.NewSignal(proofread.TermPolicyLabel(p.editPolicy))
									ui.Select(polEditSig, labels).Key("ed-pol").Style(style.Grow(1), style.MinWidth(0)).Label("扱い").Disabled(disabled).OnChange(func() {
										cur := polEditSig.Peek()
										for i, lbl := range labels {
											if lbl == cur {
												p.editPolicy = proofread.TermPolicies[i]
												break
											}
										}
									})
								})
								proofTermFieldRow("別表記", func() {
									varInput := ui.TextInput(varSig)
									varInput.Placeholder("誤りやすい表記を / で区切る")
									varInput.Key("ed-var").Style(style.Grow(1), style.MinWidth(0), style.Height(26), style.FontSize(12)).
										Label("別表記").Disabled(disabled)
								})
								proofTermFieldRow("覚書", func() {
									noteInput := ui.TextInput(noteSig)
									noteInput.Placeholder("設定や由来のメモ")
									noteInput.Key("ed-note").Style(style.Grow(1), style.MinWidth(0), style.Height(26), style.FontSize(12)).
										Label("覚書").Disabled(disabled)
								})

								ui.Dynamic(func() {
									if msg := editErrSig.Get(); msg != "" {
										ui.Text(msg).Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Palette.Danger))
									}
								})

								ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Justify(style.End), style.Gap(5), style.Padding(2, 0, 0)).Children(func() {
									moveLabel := "プロジェクトへ移す"
									if activeScope == proofread.TermScopeProject {
										moveLabel = "共通へ移す"
									}
									moveBtn := proofSmallButton(moveLabel, false, disabled || !hasProject).Key("term-move")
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
											editErrSig.Set(p.editError)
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
										a.bumpPanels()
									})
									proofSmallButton("削除", false, disabled).Key("term-delete").OnClick(func() {
										next := slices.DeleteFunc(slices.Clone(terms), func(e proofread.Term) bool { return e.ID == tm.ID })
										applyTerms(next)
										p.editingTermID = ""
										p.editError = ""
										p.dictNotice = ""
										a.bumpPanels()
									})
									proofSmallButton("保存", true, disabled).Key("term-save").OnClick(func() {
										if errMsg := proofread.ValidateTermSurface(p.editSurface, terms, tm.ID); errMsg != "" {
											p.editError = errMsg
											editErrSig.Set(errMsg)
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
										a.bumpPanels()
									})
								})
							})
						}
					})
				}
			})
		})
	}

	if p.dictNotice != "" {
		ui.Text(p.dictNotice).Style(style.FontSize(11), style.LineHeight(1.6), style.TextColor(colors.secondary))
	}
	if len(p.dictRejected) > 0 {
		ui.Column().Style(style.Width(style.Fill), style.Gap(3), style.Padding(0, 0, 0, 8)).Children(func() {
			for i, rej := range p.dictRejected {
				ui.Text(rej.Line+" — "+rej.Reason).Key(fmt.Sprintf("rej-%d", i)).
					Style(style.FontSize(11), style.LineHeight(1.5), style.TextColor(style.Palette.Danger))
			}
		})
	}

	scopeNote := "この辞書はどのワークスペースでも使われます。"
	if activeScope == proofread.TermScopeProject {
		scopeNote = "この辞書はワークスペースの .then/project.json に保存されます。"
	}
	ui.Text("「守る」に指定した語は、どのルールも触れません。「揃える」に指定した語は、別表記の混入とルビの読みの食い違いを「辞書の表記ゆれ」ルールが見ます。"+scopeNote).
		Style(style.FontSize(11), style.LineHeight(1.6), style.TextColor(colors.faint), style.Margin(2, 0, 0))
}

func proofFilterChip(label string, count int, active, disabled bool) ui.Element {
	colors := panelTheme()
	btnStyle := []style.Attr{
		style.Height(24), style.Padding(0, 8), style.Gap(5), style.Radius(12),
		style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.TextColor(style.Palette.TextMuted),
	}
	if active {
		btnStyle = append(btnStyle,
			style.BorderColor(style.Palette.Accent),
			style.Background(style.Palette.Accent.Alpha(.14)),
			style.TextColor(style.Palette.Text),
		)
	} else {
		btnStyle = append(btnStyle, style.Hover(style.BorderColor(colors.border), style.TextColor(style.Palette.Text)))
	}
	btn := ui.ButtonBase().Role(ui.RoleButton).Label(label).Style(btnStyle...).Disabled(disabled)
	return btn.Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.SingleLine(true)).Role(ui.RoleNone)
		if count > 0 {
			ui.Text(strconv.Itoa(count)).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
		}
	})
}

func proofSmallButton(label string, primary, disabled bool) ui.Element {
	colors := panelTheme()
	btnStyle := []style.Attr{
		style.Height(24), style.Padding(0, 9), style.Radius(5),
		style.BorderWidth(1), style.BorderColor(style.Palette.Border),
		style.TextColor(style.Palette.TextMuted),
		style.Hover(style.BorderColor(colors.border), style.Background(style.Palette.Surface), style.TextColor(style.Palette.Text)),
		style.Disabled(style.Opacity(0.5)),
	}
	if primary {
		btnStyle = append(btnStyle, style.BorderColor(style.Palette.Accent), style.TextColor(style.Palette.Text))
	}
	btn := ui.ButtonBase().Role(ui.RoleButton).Label(label).Style(btnStyle...).Disabled(disabled)
	return btn.Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.SingleLine(true)).Role(ui.RoleNone)
	})
}

func proofTermFieldRow(label string, field func()) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(38), style.NoShrink(true))
		field()
	})
}
