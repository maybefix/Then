package proofread

import (
	"fmt"
	"sort"
	"strings"
)

const (
	excerptMargin     = 14
	MaxProofreadIssue = 600
)

func flattenExcerpt(s string) string {
	return whitespaceRunRe.ReplaceAllString(s, " ")
}

// EnabledRules filters Rules by disabledRuleIDs.
func EnabledRules(disabledRuleIDs []string) []Rule {
	if len(disabledRuleIDs) == 0 {
		return Rules
	}
	disabled := make(map[string]bool, len(disabledRuleIDs))
	for _, id := range disabledRuleIDs {
		disabled[id] = true
	}
	out := make([]Rule, 0, len(Rules))
	for _, r := range Rules {
		if !disabled[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

// Run executes proofreading rules against text, matching Tauri's runProofread.
func Run(text string, options Options, rules []Rule, terms []Term) Result {
	if rules == nil {
		rules = Rules
	}
	ctx := CreateContext(text, options, terms)
	var issues []Issue
	keyCounts := make(map[string]int)
	truncated := false

	disabledChecks := make(map[string]bool, len(options.DisabledChecks))
	for _, id := range options.DisabledChecks {
		disabledChecks[id] = true
	}

	textLen := len(ctx.TextRunes)
	for _, rule := range rules {
		for _, hit := range rule.Scan(ctx) {
			if hit.CheckID != "" && disabledChecks[hit.CheckID] {
				continue
			}
			from := max(0, min(textLen, hit.From))
			to := max(from, min(textLen, hit.To))
			if to == from {
				continue
			}
			if rule.RespectsDialogue && options.SkipDialogue && isRangeMasked(ctx.NarrationRunes, from, to) {
				continue
			}
			if len(issues) >= MaxProofreadIssue {
				truncated = true
				break
			}

			line := ctx.LineAt(from)
			utf16From := ctx.UTF16Offset(from)
			utf16To := ctx.UTF16Offset(to)
			lineStartUTF16 := ctx.UTF16Offset(ctx.LineStart(line))
			match := string(ctx.TextRunes[from:to])

			keySeed := fmt.Sprintf("%s:%d:%s", rule.ID, utf16From, match)
			keyCounts[keySeed]++
			key := keySeed
			if keyCounts[keySeed] > 1 {
				key = fmt.Sprintf("%s#%d", keySeed, keyCounts[keySeed])
			}

			before := string(ctx.TextRunes[max(0, from-excerptMargin):from])
			after := string(ctx.TextRunes[to:min(textLen, to+excerptMargin)])

			issues = append(issues, Issue{
				Key:            key,
				RuleID:         rule.ID,
				CheckID:        hit.CheckID,
				RuleName:       rule.Name,
				Severity:       rule.Severity,
				From:           from,
				To:             to,
				UTF16From:      utf16From,
				UTF16To:        utf16To,
				Line:           line,
				Column:         utf16From - lineStartUTF16 + 1,
				Message:        hit.Message,
				Replacement:    hit.Replacement,
				HasReplacement: hit.HasReplacement,
				Detail:         hit.Detail,
				Excerpt: Excerpt{
					Before: flattenExcerpt(before),
					Match:  flattenExcerpt(match),
					After:  flattenExcerpt(after),
				},
			})
		}
		if truncated {
			break
		}
	}

	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].UTF16From != issues[j].UTF16From {
			return issues[i].UTF16From < issues[j].UTF16From
		}
		return strings.Compare(issues[i].RuleID, issues[j].RuleID) < 0
	})

	return Result{
		Issues:        issues,
		Truncated:     truncated,
		SentenceCount: len(ctx.Sentences),
	}
}
