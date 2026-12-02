package proofread

import "slices"

// Severity is how strongly a proofreading rule flags an issue.
type Severity string

const (
	SeverityMust   Severity = "must"
	SeverityShould Severity = "should"
	SeverityHint   Severity = "hint"
)

func SeverityLabel(s Severity) string {
	switch s {
	case SeverityMust:
		return "基準"
	case SeverityShould:
		return "推奨"
	case SeverityHint:
		return "参考"
	default:
		return string(s)
	}
}

// Target is the manuscript genre a rule targets.
type Target string

const (
	TargetCommon  Target = "common"
	TargetArticle Target = "article"
	TargetNovel   Target = "novel"
)

func TargetLabel(t Target) string {
	switch t {
	case TargetCommon:
		return "共通"
	case TargetArticle:
		return "記事"
	case TargetNovel:
		return "小説"
	default:
		return string(t)
	}
}

// Source describes a reference document a rule is grounded in.
type Source struct {
	Title     string
	Publisher string
	Edition   string
	Year      int
	Locator   string
	Basis     string
}

// Options holds the configurable proofreading parameters.
type Options struct {
	MaxSentenceLength    int      `json:"maxSentenceLength"`
	MaxCommasPerSentence int      `json:"maxCommasPerSentence"`
	SkipDialogue         bool     `json:"skipDialogue"`
	DisabledChecks       []string `json:"disabledChecks"`
}

// Settings is the persisted EditorSettings.proofread object.
type Settings struct {
	MaxSentenceLength    int      `json:"maxSentenceLength"`
	MaxCommasPerSentence int      `json:"maxCommasPerSentence"`
	SkipDialogue         bool     `json:"skipDialogue"`
	DisabledChecks       []string `json:"disabledChecks"`
	DisabledRules        []string `json:"disabledRules"`
}

func DefaultOptions() Options {
	return Options{
		MaxSentenceLength:    80,
		MaxCommasPerSentence: 4,
		SkipDialogue:         true,
		DisabledChecks:       []string{},
	}
}

func DefaultSettings() Settings {
	return Settings{
		MaxSentenceLength:    80,
		MaxCommasPerSentence: 4,
		SkipDialogue:         true,
		DisabledChecks:       []string{},
		DisabledRules:        []string{},
	}
}

func (s Settings) Options() Options {
	return Options{
		MaxSentenceLength:    s.MaxSentenceLength,
		MaxCommasPerSentence: s.MaxCommasPerSentence,
		SkipDialogue:         s.SkipDialogue,
		DisabledChecks:       slices.Clone(s.DisabledChecks),
	}
}

// NormalizeSettings clamps thresholds and drops unknown rule/check IDs, matching
// Tauri's storedStateModel.normalizeProofreadSettings.
func NormalizeSettings(s Settings) Settings {
	out := DefaultSettings()
	if s.MaxSentenceLength > 0 {
		out.MaxSentenceLength = max(20, min(200, s.MaxSentenceLength))
	}
	if s.MaxCommasPerSentence > 0 {
		out.MaxCommasPerSentence = max(1, min(12, s.MaxCommasPerSentence))
	}
	out.SkipDialogue = s.SkipDialogue

	knownRules := make(map[string]bool, len(Rules))
	knownChecks := make(map[string]bool)
	for _, r := range Rules {
		knownRules[r.ID] = true
		for _, c := range r.Checks {
			knownChecks[c.ID] = true
		}
	}

	seenCheck := make(map[string]bool)
	for _, id := range s.DisabledChecks {
		if knownChecks[id] && !seenCheck[id] {
			seenCheck[id] = true
			out.DisabledChecks = append(out.DisabledChecks, id)
		}
	}
	seenRule := make(map[string]bool)
	for _, id := range s.DisabledRules {
		if knownRules[id] && !seenRule[id] {
			seenRule[id] = true
			out.DisabledRules = append(out.DisabledRules, id)
		}
	}
	return out
}

// Sentence is a single sentence span in rune offsets.
type Sentence struct {
	From int
	To   int
	Text string
	Line int // 1-based
}

// Check is a toggleable sub-check inside a Rule.
type Check struct {
	ID      string
	Name    string
	Summary string
}

// Hit is a raw finding returned by a rule. From/To are rune offsets in Text.
type Hit struct {
	CheckID        string
	From           int
	To             int
	Message        string
	Replacement    string
	HasReplacement bool
	Detail         string
}

// Rule is a single proofreading rule.
type Rule struct {
	ID               string
	Name             string
	Summary          string
	Severity         Severity
	Target           Target
	RespectsDialogue bool
	Checks           []Check
	WordScoped       bool
	Sources          []Source
	Scan             func(ctx *Context) []Hit
}

// Excerpt holds surrounding context for an issue.
type Excerpt struct {
	Before string
	Match  string
	After  string
}

// Issue is a finalized finding shown in the UI.
type Issue struct {
	Key            string
	RuleID         string
	CheckID        string
	RuleName       string
	Severity       Severity
	From           int // rune offset in text
	To             int // rune offset in text
	UTF16From      int // UTF-16 offset (matches Tauri key/column)
	UTF16To        int
	Line           int // 1-based
	Column         int // 1-based UTF-16 column
	Message        string
	Replacement    string
	HasReplacement bool
	Detail         string
	Excerpt        Excerpt
}

// Result is the output of Run.
type Result struct {
	Issues        []Issue
	Truncated     bool
	SentenceCount int
}
