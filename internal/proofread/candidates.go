package proofread

import (
	"regexp"
	"sort"
	"strings"

	"thennative/internal/notation"
)

type TermCandidateSource string

const (
	CandidateSourceRuby      TermCandidateSource = "ruby"
	CandidateSourceHonorific TermCandidateSource = "honorific"
	CandidateSourceKatakana  TermCandidateSource = "katakana"
)

func TermCandidateSourceLabel(s TermCandidateSource) string {
	switch s {
	case CandidateSourceRuby:
		return "ルビあり"
	case CandidateSourceHonorific:
		return "敬称つき"
	case CandidateSourceKatakana:
		return "片仮名語"
	default:
		return string(s)
	}
}

type TermCandidate struct {
	Surface string
	Reading string
	Kind    TermKind
	Count   int
	Source  TermCandidateSource
}

var candidateSourceRank = map[TermCandidateSource]int{
	CandidateSourceRuby:      0,
	CandidateSourceHonorific: 1,
	CandidateSourceKatakana:  2,
}

var (
	honorificPattern = regexp.MustCompile(`([一-龥々ァ-ヴー]{2,8})(さん|様|君|ちゃん|氏|先生)`)
	katakanaPattern  = regexp.MustCompile(`[ァ-ヴ][ァ-ヴー]{2,}`)
	stripRubyRe      = regexp.MustCompile(`《[^》\n]*》`)
)

const katakanaMinCount = 2

func stripNonBodyForCandidates(text string) string {
	lines := strings.Split(text, "\n")
	hints := make([]notation.BlockHint, len(lines))
	for i, line := range lines {
		hints[i] = notation.Hint(strings.TrimSuffix(line, "\r"))
	}
	roles := notation.Roles(hints)
	kept := make([]string, len(lines))
	for i, line := range lines {
		if roles[i] == notation.TextRole {
			kept[i] = line
		}
	}
	return stripRubyRe.ReplaceAllString(strings.Join(kept, "\n"), "")
}

func countNonOverlapping(text, needle string) int {
	if needle == "" {
		return 0
	}
	return strings.Count(text, needle)
}

// CollectTermCandidates extracts candidate proper nouns/terms from text,
// matching Tauri's collectTermCandidates.
func CollectTermCandidates(text string, existing []Term, limit int) []TermCandidate {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if limit <= 0 {
		limit = 60
	}

	body := stripNonBodyForCandidates(text)
	known := make(map[string]bool, len(existing)*2)
	for _, t := range existing {
		known[t.Surface] = true
		for _, v := range t.Variants {
			known[v] = true
		}
	}

	found := make(map[string]*TermCandidate)
	remember := func(c TermCandidate) {
		if !IsUsableTermSurface(c.Surface) || known[c.Surface] {
			return
		}
		if cur, ok := found[c.Surface]; ok && candidateSourceRank[cur.Source] <= candidateSourceRank[c.Source] {
			if cur.Reading == "" && c.Reading != "" {
				cur.Reading = c.Reading
			}
			return
		}
		copied := c
		found[c.Surface] = &copied
	}

	for _, ruby := range CollectRubyAnnotations(text) {
		remember(TermCandidate{
			Surface: ruby.Base,
			Reading: ruby.Reading,
			Kind:    TermKindOther,
			Count:   countNonOverlapping(body, ruby.Base),
			Source:  CandidateSourceRuby,
		})
	}

	for _, m := range honorificPattern.FindAllStringSubmatch(body, -1) {
		surface := m[1]
		remember(TermCandidate{
			Surface: surface,
			Reading: "",
			Kind:    TermKindPerson,
			Count:   countNonOverlapping(body, surface),
			Source:  CandidateSourceHonorific,
		})
	}

	for _, surface := range katakanaPattern.FindAllString(body, -1) {
		count := countNonOverlapping(body, surface)
		if count < katakanaMinCount {
			continue
		}
		remember(TermCandidate{
			Surface: surface,
			Reading: "",
			Kind:    TermKindOther,
			Count:   count,
			Source:  CandidateSourceKatakana,
		})
	}

	list := make([]TermCandidate, 0, len(found))
	for _, c := range found {
		list = append(list, *c)
	}
	sort.Slice(list, func(i, j int) bool {
		ri, rj := candidateSourceRank[list[i].Source], candidateSourceRank[list[j].Source]
		if ri != rj {
			return ri < rj
		}
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return compareJa(list[i].Surface, list[j].Surface) < 0
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list
}
