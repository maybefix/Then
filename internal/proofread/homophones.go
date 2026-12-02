package proofread

import (
	"fmt"
	"strings"
)

var homophoneLinkers = []string{"には", "から", "の", "を", "が", "に", "へ", "と", "は", "も"}

func predicateForms(head string) []string {
	if !strings.HasSuffix(head, "する") {
		return inflectedForms(head)
	}
	stem := strings.TrimSuffix(head, "する")
	return []string{stem + "する", stem + "し", stem + "さ", stem + "せ", stem + "すれ"}
}

type homophoneIndexEntry struct {
	group   *homophoneGroup
	variant int
	word    []rune
}

var (
	homophoneWordIndex map[rune][]homophoneIndexEntry
)

func buildHomophoneRule() Rule {
	homophoneWordIndex = make(map[rune][]homophoneIndexEntry)
	homophoneChecks := make([]Check, len(homophoneGroups))
	for i := range homophoneGroups {
		g := &homophoneGroups[i]
		words := make([]string, len(g.variants))
		for vIdx, v := range g.variants {
			words[vIdx] = v.word
			wr := []rune(v.word)
			if len(wr) == 0 {
				continue
			}
			homophoneWordIndex[wr[0]] = append(homophoneWordIndex[wr[0]], homophoneIndexEntry{
				group:   g,
				variant: vIdx,
				word:    wr,
			})
		}
		homophoneChecks[i] = Check{
			ID:      "homophone/" + g.id,
			Name:    fmt.Sprintf("%s（%s）", g.reading, strings.Join(words, "・")),
			Summary: fmt.Sprintf("%d語の手掛かりで確認します。", len(g.cues)),
		}
	}
	return Rule{
		ID:   "homophone",
		Name: "同音異義語の使い分け",
		Summary: fmt.Sprintf(
			"同じ音読みで意味の違う漢語を、接する語との組合せから確認します（%d組）。「品質保障→保証」「経済生長→成長」のように、その表記でしか使わない語が近くにあるときだけ出します。変換の取り違えかどうかは書き手が判断してください。",
			len(homophoneGroups),
		),
		Severity:         SeverityHint,
		Target:           TargetCommon,
		RespectsDialogue: true,
		WordScoped:       true,
		Sources:          []Source{sourceKishaHandbook},
		Checks:           homophoneChecks,
		Scan:             scanHomophone,
	}
}

func modifierBeforeRunes(runes []rune, from int) string {
	run := runBeforeRunes(runes, from)
	for _, linker := range homophoneLinkers {
		if strings.HasSuffix(run, linker) && len(run) > len(linker) {
			return run[:len(run)-len(linker)]
		}
	}
	return run
}

type homophoneFinding struct {
	cue      homophoneCue
	relation string
}

func inspectHomophone(g *homophoneGroup, variant int, runes []rune, from, to int) *homophoneFinding {
	pick := func(role string, test func(word string) bool) (homophoneCue, bool) {
		for _, cue := range g.cues {
			if cue.role == role && cue.variant != variant && test(cue.word) {
				return cue, true
			}
		}
		return homophoneCue{}, false
	}

	if before := modifierBeforeRunes(runes, from); before != "" {
		if cue, ok := pick("前", func(w string) bool { return runMatchesCue(before, w) }); ok {
			return &homophoneFinding{cue: cue, relation: "直前の「" + cue.word + "」"}
		}
	}
	if after := runAfterRunes(runes, to); after != "" {
		if cue, ok := pick("後", func(w string) bool { return runStartsWithCue(after, w) }); ok {
			return &homophoneFinding{cue: cue, relation: "直後の「" + cue.word + "」"}
		}
	}

	particle := ""
	restStart := to
	for _, cand := range caseParticles {
		if end, ok := runesHasPrefix(runes, to, cand); ok {
			particle = cand
			restStart = end
			break
		}
	}
	rest := string(runes[restStart:])
	if cue, ok := pick("述", func(w string) bool {
		for _, form := range predicateForms(w) {
			if strings.HasPrefix(rest, form) {
				return true
			}
		}
		return false
	}); ok {
		return &homophoneFinding{cue: cue, relation: "直後の「" + particle + cue.word + "」"}
	}
	return nil
}

func scanHomophone(ctx *Context) []Hit {
	var hits []Hit
	disabled := make(map[string]bool, len(ctx.Options.DisabledChecks))
	for _, id := range ctx.Options.DisabledChecks {
		disabled[id] = true
	}
	runes := ctx.NarrationRunes
	for i := 0; i < len(runes); i++ {
		if runes[i] == MaskChar {
			continue
		}
		bucket := homophoneWordIndex[runes[i]]
		if len(bucket) == 0 {
			continue
		}
		for _, entry := range bucket {
			checkID := "homophone/" + entry.group.id
			if disabled[checkID] {
				continue
			}
			to := i + len(entry.word)
			if to > len(runes) || !runesEqual(runes[i:to], entry.word) {
				continue
			}
			res := inspectHomophone(entry.group, entry.variant, runes, i, to)
			if res == nil {
				continue
			}
			candidate := entry.group.variants[res.cue.variant]
			written := entry.group.variants[entry.variant]
			hits = append(hits, Hit{
				CheckID: checkID,
				From:    i,
				To:      to,
				Message: fmt.Sprintf("「%s」の意味か確認してください。", candidate.word),
				Detail: fmt.Sprintf(
					"%sとの組合せによる候補です。%s意味では「%s」、%s意味では「%s」を使います。出典：記者ハンドブック（同音異義語の使い分け）。語義に沿ってThenが編んだ一覧で、告示や報告が定めた区別ではありません。",
					res.relation, candidate.sense, candidate.word, written.sense, written.word,
				),
			})
			if len(hits) >= 200 {
				return hits
			}
			break
		}
	}
	return hits
}
