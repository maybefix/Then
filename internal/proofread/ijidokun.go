package proofread

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	ijidokunArgWindow = 8
	ijidokunRunLimit  = 12
)

var (
	ijidokunAuxiliaries = []string{"なかった", "ている", "ていた", "ない", "てる", "だ", "た", "ぬ", "ん"}
	caseParticles       = []string{"から", "が", "を", "に", "と", "へ", "で"}
	godanRows           = map[rune]string{
		'う': "わいうえおっ", 'く': "かきくけこい", 'ぐ': "がぎぐげごい", 'す': "さしすせそ",
		'つ': "たちつてとっ", 'ぬ': "なにぬねのん", 'ぶ': "ばびぶべぼん", 'む': "まみむめもん",
		'る': "らりるれろっ",
	}
	adjectiveEndings   = []string{"かろ", "かっ", "けれ", "い", "く"}
	naAdjectiveEndings = []string{"なら", "だ", "な", "に", "で"}
)

func isWordRune(r rune) bool {
	if r == 'ー' || r == '々' || r == '〆' || (r >= '0' && r <= '9') || (r >= '０' && r <= '９') {
		return true
	}
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r)
}

func isHiraganaRune(r rune) bool {
	return unicode.Is(unicode.Hiragana, r)
}

func isCompoundLeftRune(r rune) bool {
	if r == 'ー' || r == '々' {
		return true
	}
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Katakana, r)
}

func isBreakRune(r rune) bool {
	if isJSSpace(r) || r == MaskChar {
		return true
	}
	switch r {
	case '、', '。', '．', '，', '！', '？', '!', '?', '…', '「', '」', '『', '』', '（', '）', '(', ')':
		return true
	}
	return false
}

func isPrefixKana(r rune) bool {
	return r == 'お' || r == 'ご' || r == 'み'
}

func inflectedForms(head string) []string {
	runes := []rune(head)
	if len(runes) <= 1 {
		return []string{head}
	}
	last := runes[len(runes)-1]
	stem := string(runes[:len(runes)-1])
	if last == 'い' {
		out := make([]string, len(adjectiveEndings))
		for i, e := range adjectiveEndings {
			out[i] = stem + e
		}
		return out
	}
	if last == 'だ' {
		out := make([]string, len(naAdjectiveEndings))
		for i, e := range naAdjectiveEndings {
			out[i] = stem + e
		}
		return out
	}
	row, ok := godanRows[last]
	if !ok {
		return []string{head}
	}
	var forms []string
	for _, r := range row {
		forms = append(forms, stem+string(r))
	}
	if last == 'る' && isHiraganaRune(runes[len(runes)-2]) {
		forms = append(forms, stem)
	}
	return forms
}

type ijidokunFormEntry struct {
	group   *ijidokunGroup
	variant int
	head    string
	form    []rune
}

var (
	ijidokunFormIndex map[rune][]ijidokunFormEntry
	ijidokunCueIndex  map[string]map[string][]ijidokunCue
)

func buildIjidokunRule() Rule {
	ijidokunFormIndex = make(map[rune][]ijidokunFormEntry)
	ijidokunCueIndex = make(map[string]map[string][]ijidokunCue, len(ijidokunItems))
	ijidokunChecks := make([]Check, len(ijidokunItems))

	totalCues := 0
	for i := range ijidokunItems {
		g := &ijidokunItems[i]
		totalCues += len(g.cues)
		for vIdx, v := range g.variants {
			for _, head := range v.heads {
				for _, form := range inflectedForms(head) {
					fr := []rune(form)
					if len(fr) == 0 {
						continue
					}
					ijidokunFormIndex[fr[0]] = append(ijidokunFormIndex[fr[0]], ijidokunFormEntry{
						group:   g,
						variant: vIdx,
						head:    head,
						form:    fr,
					})
				}
			}
		}

		byRole := make(map[string][]ijidokunCue)
		for _, cue := range g.cues {
			byRole[cue.role] = append(byRole[cue.role], cue)
		}
		for role := range byRole {
			list := byRole[role]
			sort.SliceStable(list, func(a, b int) bool {
				return utf8.RuneCountInString(list[a].word) > utf8.RuneCountInString(list[b].word)
			})
			byRole[role] = list
		}
		ijidokunCueIndex[g.no] = byRole

		heads := make([]string, len(g.variants))
		for vIdx, v := range g.variants {
			heads[vIdx] = v.heads[0]
		}
		ijidokunChecks[i] = Check{
			ID:      "ijidokun/" + g.no,
			Name:    fmt.Sprintf("%s（%s）", g.reading, strings.Join(heads, "・")),
			Summary: fmt.Sprintf("報告の%s（本文%dページ）。%d語の手掛かりで確認します。", g.no, g.page, len(g.cues)),
		}
	}
	for first, bucket := range ijidokunFormIndex {
		sort.SliceStable(bucket, func(a, b int) bool {
			return len(bucket[a].form) > len(bucket[b].form)
		})
		ijidokunFormIndex[first] = bucket
	}

	return Rule{
		ID:   "ijidokun",
		Name: "異字同訓の使い分け",
		Summary: fmt.Sprintf(
			"同じ訓を持つ漢字の使い分けを、報告の全%d項目分の手掛かり語（%d語）と照らして確認します。近くの語が別の表記を指すときだけ出します。比喩や意図的な表記はそのまま使えます。",
			len(ijidokunItems), totalCues,
		),
		Severity:         SeverityHint,
		Target:           TargetCommon,
		RespectsDialogue: true,
		WordScoped:       true,
		Sources:          []Source{sourceIjidokun},
		Checks:           ijidokunChecks,
		Scan:             scanIjidokun,
	}
}

func runBeforeRunes(runes []rune, index int) string {
	start := index
	for start > 0 && index-start < ijidokunRunLimit && isWordRune(runes[start-1]) {
		start--
	}
	return string(runes[start:index])
}

func runAfterRunes(runes []rune, index int) string {
	end := index
	for end < len(runes) && end-index < ijidokunRunLimit && isWordRune(runes[end]) {
		end++
	}
	return string(runes[index:end])
}

func runMatchesCue(run, cue string) bool {
	if run == cue {
		return true
	}
	if !strings.HasSuffix(run, cue) {
		return false
	}
	prefix := run[:len(run)-len(cue)]
	boundary, _ := utf8.DecodeLastRuneInString(prefix)
	return isHiraganaRune(boundary) && !isPrefixKana(boundary)
}

func runStartsWithCue(run, cue string) bool {
	if run == cue {
		return true
	}
	if !strings.HasPrefix(run, cue) {
		return false
	}
	next, _ := utf8.DecodeRuneInString(run[len(cue):])
	return isHiraganaRune(next)
}

func equivalentRoles(role string) []string {
	switch role {
	case "が":
		return []string{"が", "連体"}
	case "連体":
		return []string{"連体", "が"}
	default:
		return []string{role}
	}
}

func okuriganaOf(head string) string {
	runes := []rune(head)
	i := 0
	for i < len(runes) && (unicode.Is(unicode.Han, runes[i]) || runes[i] == '々') {
		i++
	}
	return string(runes[i:])
}

func cueHead(g *ijidokunGroup, cue ijidokunCue) string {
	heads := g.variants[cue.variant].heads
	if cue.headIdx >= 0 && cue.headIdx < len(heads) {
		return heads[cue.headIdx]
	}
	return heads[0]
}

func comparableHead(g *ijidokunGroup, cue ijidokunCue, variant int, head string) bool {
	written := g.variants[variant]
	candidate := g.variants[cue.variant]
	if len(written.heads) == 1 || len(candidate.heads) == 1 {
		return true
	}
	return slices.Index(written.heads, head) == cue.headIdx || okuriganaOf(cueHead(g, cue)) == okuriganaOf(head)
}

type ijidokunArg struct {
	particle string
	run      string
}

func runesHasSuffix(runes []rune, end int, suffix string) (int, bool) {
	sr := []rune(suffix)
	if len(sr) > end {
		return 0, false
	}
	start := end - len(sr)
	for i := range sr {
		if runes[start+i] != sr[i] {
			return 0, false
		}
	}
	return start, true
}

func runesHasPrefix(runes []rune, start int, prefix string) (int, bool) {
	pr := []rune(prefix)
	if start+len(pr) > len(runes) {
		return 0, false
	}
	for i := range pr {
		if runes[start+i] != pr[i] {
			return 0, false
		}
	}
	return start + len(pr), true
}

func findIjidokunArguments(runes []rune, from int) []ijidokunArg {
	limit := max(0, from-ijidokunArgWindow)
	var found []ijidokunArg
	for index := from; index > limit; index-- {
		var particle string
		var pStart int
		for _, cand := range caseParticles {
			if st, ok := runesHasSuffix(runes, index, cand); ok {
				particle = cand
				pStart = st
				break
			}
		}
		if particle == "" {
			continue
		}
		broken := false
		for k := index; k < from; k++ {
			if isBreakRune(runes[k]) {
				broken = true
				break
			}
		}
		if broken {
			break
		}
		found = append(found, ijidokunArg{particle: particle, run: runBeforeRunes(runes, pStart)})
	}
	return found
}

func findIjidokunModifiee(runes []rune, to int) string {
	next := to
	for _, aux := range ijidokunAuxiliaries {
		if end, ok := runesHasPrefix(runes, to, aux); ok {
			next = end
			break
		}
	}
	return runAfterRunes(runes, next)
}

type ijidokunFinding struct {
	cue        ijidokunCue
	suggestion string
	relation   string
}

func inspectIjidokun(g *ijidokunGroup, variant int, head string, runes []rune, from, to int, joined bool) *ijidokunFinding {
	form := string(runes[from:to])
	byRole := ijidokunCueIndex[g.no]

	pick := func(role string, test func(word string) bool) *ijidokunFinding {
		for _, alt := range equivalentRoles(role) {
			list := byRole[alt]
			for _, cand := range list {
				if !test(cand.word) {
					continue
				}
				if cand.variant == variant || !comparableHead(g, cand, variant, head) {
					return nil
				}
				return &ijidokunFinding{cue: cand, suggestion: cueHead(g, cand)}
			}
		}
		return nil
	}

	if joined {
		if g.kind != "noun" {
			return nil
		}
		before := runBeforeRunes(runes, from)
		if f := pick("前接", func(w string) bool { return strings.HasSuffix(before, w) }); f != nil {
			f.relation = "直前の「" + f.cue.word + "」"
			return f
		}
		return nil
	}

	if g.kind == "predicate" {
		for _, arg := range findIjidokunArguments(runes, from) {
			if f := pick(arg.particle, func(w string) bool { return runMatchesCue(arg.run, w) }); f != nil {
				f.relation = "「" + f.cue.word + arg.particle + "」"
				return f
			}
		}
		modifiee := findIjidokunModifiee(runes, to)
		if modifiee == "" {
			return nil
		}
		if f := pick("連体", func(w string) bool { return runStartsWithCue(modifiee, w) }); f != nil {
			f.relation = "修飾先の「" + f.cue.word + "」"
			return f
		}
		return nil
	}

	before := runBeforeRunes(runes, from)
	if f := pick("前接", func(w string) bool { return strings.HasSuffix(before, w) }); f != nil {
		f.relation = "直前の「" + f.cue.word + "」"
		return f
	}
	after := runAfterRunes(runes, to)
	if f := pick("後接", func(w string) bool { return runStartsWithCue(after, w) }); f != nil {
		f.relation = "直後の「" + f.cue.word + "」"
		return f
	}
	if to < len(runes) && runes[to] == 'の' {
		noun := runAfterRunes(runes, to+1)
		if f := pick("の", func(w string) bool { return runStartsWithCue(noun, w) }); f != nil {
			f.relation = "「" + form + "の" + f.cue.word + "」"
			return f
		}
	}
	var particle string
	var restStart int
	for _, cand := range caseParticles {
		if end, ok := runesHasPrefix(runes, to, cand); ok {
			particle = cand
			restStart = end
			break
		}
	}
	if particle == "" {
		return nil
	}
	rest := string(runes[restStart:])
	if f := pick("述語"+particle, func(w string) bool {
		for _, verb := range inflectedForms(w) {
			if strings.HasPrefix(rest, verb) {
				return true
			}
		}
		return false
	}); f != nil {
		f.relation = "「" + form + particle + f.cue.word + "」"
		return f
	}
	return nil
}

func scanIjidokun(ctx *Context) []Hit {
	var hits []Hit
	disabled := make(map[string]bool, len(ctx.Options.DisabledChecks))
	for _, id := range ctx.Options.DisabledChecks {
		disabled[id] = true
	}
	runes := ctx.NarrationRunes
	seen := make(map[string]bool)

	for i := 0; i < len(runes); i++ {
		bucket := ijidokunFormIndex[runes[i]]
		if len(bucket) == 0 {
			continue
		}
		joined := i > 0 && isCompoundLeftRune(runes[i-1])
		for _, entry := range bucket {
			checkID := "ijidokun/" + entry.group.no
			if disabled[checkID] {
				continue
			}
			to := i + len(entry.form)
			if to > len(runes) || !runesEqual(runes[i:to], entry.form) {
				continue
			}
			key := fmt.Sprintf("%s:%d", entry.group.no, i)
			if seen[key] {
				continue
			}
			res := inspectIjidokun(entry.group, entry.variant, entry.head, runes, i, to, joined)
			if res == nil {
				continue
			}
			seen[key] = true
			candidate := entry.group.variants[res.cue.variant]
			written := entry.group.variants[entry.variant]
			hits = append(hits, Hit{
				CheckID: checkID,
				From:    i,
				To:      to,
				Message: fmt.Sprintf("「%s」の意味か確認してください。", res.suggestion),
				Detail: fmt.Sprintf(
					"%sとの組合せによる候補です。%s意味では「%s」、%s意味では「%s」が目安です。出典：報告%s「%s」（本文%dページ）。近接する語だけを見た判断で、意味の正誤を決めるものではありません。比喩・作中の語法は文脈に応じて判断してください。",
					res.relation, candidate.sense, res.suggestion, written.sense, entry.head,
					entry.group.no, entry.group.reading, entry.group.page,
				),
			})
			if len(hits) >= 200 {
				return hits
			}
		}
	}
	return hits
}
