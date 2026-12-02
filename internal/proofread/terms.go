package proofread

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

type TermKind string

const (
	TermKindPerson TermKind = "person"
	TermKindPlace  TermKind = "place"
	TermKindOrg    TermKind = "org"
	TermKindTerm   TermKind = "term"
	TermKindOther  TermKind = "other"
)

var TermKinds = []TermKind{
	TermKindPerson,
	TermKindPlace,
	TermKindOrg,
	TermKindTerm,
	TermKindOther,
}

func TermKindLabel(k TermKind) string {
	switch k {
	case TermKindPerson:
		return "人物"
	case TermKindPlace:
		return "地名"
	case TermKindOrg:
		return "組織"
	case TermKindTerm:
		return "用語"
	default:
		return "その他"
	}
}

type TermPolicy string

const (
	TermPolicyProtect TermPolicy = "protect"
	TermPolicyUnify   TermPolicy = "unify"
	TermPolicyBoth    TermPolicy = "both"
)

var TermPolicies = []TermPolicy{
	TermPolicyProtect,
	TermPolicyUnify,
	TermPolicyBoth,
}

func TermPolicyLabel(p TermPolicy) string {
	switch p {
	case TermPolicyProtect:
		return "守る"
	case TermPolicyUnify:
		return "揃える"
	case TermPolicyBoth:
		return "守る＋揃える"
	default:
		return "守る"
	}
}

type TermScope string

const (
	TermScopeProject TermScope = "project"
	TermScopeGlobal  TermScope = "global"
)

type TermOrder string

const (
	TermOrderSurface TermOrder = "surface"
	TermOrderRecent  TermOrder = "recent"
)

// Term matches Tauri's ProofreadTerm and ProofreadTermConfig JSON schema.
type Term struct {
	ID        string     `json:"id"`
	Surface   string     `json:"surface"`
	Reading   string     `json:"reading"`
	Kind      TermKind   `json:"kind"`
	Variants  []string   `json:"variants"`
	Note      string     `json:"note"`
	Policy    TermPolicy `json:"policy"`
	Scope     TermScope  `json:"scope,omitempty"`
	CreatedAt int64      `json:"createdAt"`
	UpdatedAt int64      `json:"updatedAt"`
}

const maxSurfaceLength = 40

var (
	kindAliases = map[string]TermKind{
		"person": TermKindPerson,
		"人物":     TermKindPerson,
		"人名":     TermKindPerson,
		"キャラクター": TermKindPerson,
		"キャラ":    TermKindPerson,
		"place":  TermKindPlace,
		"地名":     TermKindPlace,
		"場所":     TermKindPlace,
		"org":    TermKindOrg,
		"組織":     TermKindOrg,
		"団体":     TermKindOrg,
		"会社":     TermKindOrg,
		"term":   TermKindTerm,
		"用語":     TermKindTerm,
		"語":      TermKindTerm,
		"other":  TermKindOther,
		"その他":    TermKindOther,
	}
	policyAliases = map[string]TermPolicy{
		"protect": TermPolicyProtect,
		"守る":      TermPolicyProtect,
		"除外":      TermPolicyProtect,
		"unify":   TermPolicyUnify,
		"揃える":     TermPolicyUnify,
		"統一":      TermPolicyUnify,
		"both":    TermPolicyBoth,
		"両方":      TermPolicyBoth,
		"守る＋揃える":  TermPolicyBoth,
	}
	forbiddenSurfaceRe = regexp.MustCompile(`[「」『』\n\r\t]`)
	variantSeparatorRe = regexp.MustCompile(`[/／|｜]`)
	columnSeparatorRe  = regexp.MustCompile(`\t|[,，]|[ 　]{2,}`)
	whitespaceRunRe    = regexp.MustCompile(`\s+`)
)

func normalizeKind(v string) TermKind {
	if k, ok := kindAliases[strings.TrimSpace(v)]; ok {
		return k
	}
	return TermKindOther
}

func normalizePolicy(v string) TermPolicy {
	if p, ok := policyAliases[strings.TrimSpace(v)]; ok {
		return p
	}
	return TermPolicyProtect
}

func IsUsableTermSurface(surface string) bool {
	n := utf8.RuneCountInString(surface)
	return n > 0 && n <= maxSurfaceLength && !forbiddenSurfaceRe.MatchString(surface)
}

var termSeq atomic.Uint64

func createTermID(now int64) string {
	seq := termSeq.Add(1)
	return "term-" + strconv.FormatInt(now, 36) + "-" + strconv.FormatUint(seq, 36)
}

func parseVariantColumn(column, surface string) []string {
	if column == "" {
		return []string{}
	}
	seen := make(map[string]bool)
	variants := []string{}
	for _, raw := range variantSeparatorRe.Split(column, -1) {
		v := strings.TrimSpace(raw)
		if v == "" || v == surface || seen[v] {
			continue
		}
		if !IsUsableTermSurface(v) {
			continue
		}
		seen[v] = true
		variants = append(variants, v)
	}
	return variants
}

// ParseVariantInput splits the variant editor field into normalized variants.
func ParseVariantInput(input, surface string) []string {
	return parseVariantColumn(input, surface)
}

// FormatVariants formats variants for the inline editor input.
func FormatVariants(variants []string) string {
	return strings.Join(variants, " / ")
}

type RejectedTermLine struct {
	Line   string
	Reason string
}

type ParsedTermInput struct {
	Terms    []Term
	Rejected []RejectedTermLine
}

// ParseTermInput parses bulk input (1 term per line), matching Tauri's parseProofreadTermInput.
func ParseTermInput(input string, scope TermScope) ParsedTermInput {
	return ParseTermInputAt(input, scope, time.Now().UnixMilli())
}

func ParseTermInputAt(input string, scope TermScope, now int64) ParsedTermInput {
	var out ParsedTermInput
	seen := make(map[string]bool)

	for _, rawLine := range strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := columnSeparatorRe.Split(line, -1)
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		col := func(i int) string {
			if i < len(parts) {
				return parts[i]
			}
			return ""
		}
		surface := col(0)
		if !IsUsableTermSurface(surface) {
			reason := fmt.Sprintf("表記が空か、%d文字を超えています", maxSurfaceLength)
			if forbiddenSurfaceRe.MatchString(surface) {
				reason = "鉤括弧や制御文字は表記に使えません"
			}
			out.Rejected = append(out.Rejected, RejectedTermLine{Line: line, Reason: reason})
			continue
		}
		if seen[surface] {
			out.Rejected = append(out.Rejected, RejectedTermLine{Line: line, Reason: "同じ表記が入力の中で重複しています"})
			continue
		}
		seen[surface] = true
		out.Terms = append(out.Terms, Term{
			ID:        createTermID(now),
			Surface:   surface,
			Reading:   col(1),
			Kind:      normalizeKind(col(2)),
			Variants:  parseVariantColumn(col(4), surface),
			Note:      "",
			Policy:    normalizePolicy(col(3)),
			Scope:     scope,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	return out
}

// NormalizeTerms sanitizes stored terms, matching Tauri's normalizeProofreadTerms.
func NormalizeTerms(terms []Term, scope TermScope) []Term {
	if len(terms) == 0 {
		return []Term{}
	}
	now := time.Now().UnixMilli()
	out := make([]Term, 0, len(terms))
	seen := make(map[string]bool, len(terms))

	for _, entry := range terms {
		surface := strings.TrimSpace(entry.Surface)
		if !IsUsableTermSurface(surface) || seen[surface] {
			continue
		}
		seen[surface] = true
		id := entry.ID
		if id == "" {
			id = createTermID(now)
		}
		variants := []string{}
		for _, v := range entry.Variants {
			if IsUsableTermSurface(strings.TrimSpace(v)) {
				variants = append(variants, v)
			}
		}
		createdAt := entry.CreatedAt
		if createdAt == 0 {
			createdAt = now
		}
		updatedAt := entry.UpdatedAt
		if updatedAt == 0 {
			updatedAt = now
		}
		out = append(out, Term{
			ID:        id,
			Surface:   surface,
			Reading:   entry.Reading,
			Kind:      normalizeKind(string(entry.Kind)),
			Variants:  variants,
			Note:      entry.Note,
			Policy:    normalizePolicy(string(entry.Policy)),
			Scope:     scope,
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		})
	}
	return out
}

type TermMergeResult struct {
	Terms   []Term
	Added   int
	Updated int
}

// MergeTerms merges incoming terms into existing terms, preserving existing
// order and filling non-empty incoming fields.
func MergeTerms(existing, incoming []Term) TermMergeResult {
	return MergeTermsAt(existing, incoming, time.Now().UnixMilli())
}

func MergeTermsAt(existing, incoming []Term, now int64) TermMergeResult {
	order := make([]string, 0, len(existing)+len(incoming))
	bySurface := make(map[string]Term, len(existing)+len(incoming))
	for _, t := range existing {
		if _, ok := bySurface[t.Surface]; !ok {
			order = append(order, t.Surface)
		}
		bySurface[t.Surface] = t
	}
	var added, updated int
	for _, term := range incoming {
		current, ok := bySurface[term.Surface]
		if !ok {
			order = append(order, term.Surface)
			bySurface[term.Surface] = term
			added++
			continue
		}
		merged := current
		if term.Reading != "" {
			merged.Reading = term.Reading
		}
		if term.Kind != TermKindOther {
			merged.Kind = term.Kind
		}
		if len(term.Variants) > 0 {
			merged.Variants = slices.Clone(term.Variants)
		}
		merged.Policy = term.Policy
		merged.UpdatedAt = now
		bySurface[term.Surface] = merged
		if merged.Reading != current.Reading ||
			merged.Kind != current.Kind ||
			merged.Policy != current.Policy ||
			strings.Join(merged.Variants, "/") != strings.Join(current.Variants, "/") {
			updated++
		}
	}
	terms := make([]Term, 0, len(order))
	for _, surface := range order {
		terms = append(terms, bySurface[surface])
	}
	return TermMergeResult{Terms: terms, Added: added, Updated: updated}
}

// kanaBase maps hiragana/katakana (including small/voiced/semi-voiced forms)
// to a base hiragana code point in gojuon order for Japanese sorting.
func kanaBase(r rune) (rune, bool) {
	if r >= 'ァ' && r <= 'ヶ' {
		r -= 0x60
	}
	if r < 'ぁ' || r > 'ゖ' {
		return r, false
	}
	switch r {
	case 'ぁ':
		return 'あ', true
	case 'ぃ':
		return 'い', true
	case 'ぅ', 'ゔ':
		return 'う', true
	case 'ぇ':
		return 'え', true
	case 'ぉ':
		return 'お', true
	case 'が', 'ゕ':
		return 'か', true
	case 'ぎ':
		return 'き', true
	case 'ぐ':
		return 'く', true
	case 'げ', 'ゖ':
		return 'け', true
	case 'ご':
		return 'こ', true
	case 'ざ':
		return 'さ', true
	case 'じ':
		return 'し', true
	case 'ず':
		return 'す', true
	case 'ぜ':
		return 'せ', true
	case 'ぞ':
		return 'そ', true
	case 'だ':
		return 'た', true
	case 'ぢ':
		return 'ち', true
	case 'っ', 'づ':
		return 'つ', true
	case 'で':
		return 'て', true
	case 'ど':
		return 'と', true
	case 'ば', 'ぱ':
		return 'は', true
	case 'び', 'ぴ':
		return 'ひ', true
	case 'ぶ', 'ぷ':
		return 'ふ', true
	case 'べ', 'ぺ':
		return 'へ', true
	case 'ぼ', 'ぽ':
		return 'ほ', true
	case 'ゃ':
		return 'や', true
	case 'ゅ':
		return 'ゆ', true
	case 'ょ':
		return 'よ', true
	case 'ゎ':
		return 'わ', true
	}
	return r, true
}

func sortKeyRune(r rune) rune {
	if base, ok := kanaBase(r); ok {
		return base
	}
	return unicode.ToLower(r)
}

func compareJa(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	n := min(len(ra), len(rb))
	for i := 0; i < n; i++ {
		ka, kb := sortKeyRune(ra[i]), sortKeyRune(rb[i])
		if ka != kb {
			if ka < kb {
				return -1
			}
			return 1
		}
	}
	if len(ra) != len(rb) {
		if len(ra) < len(rb) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

func SortTerms(terms []Term, order TermOrder) []Term {
	sorted := slices.Clone(terms)
	if order == TermOrderRecent {
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].UpdatedAt > sorted[j].UpdatedAt
		})
	} else {
		sort.SliceStable(sorted, func(i, j int) bool {
			return compareJa(sorted[i].Surface, sorted[j].Surface) < 0
		})
	}
	return sorted
}

// ValidateTermSurface checks whether surface can be added/edited in terms.
// Returns an empty string if valid, or a Japanese reason string.
func ValidateTermSurface(surface string, terms []Term, exceptID string) string {
	trimmed := strings.TrimSpace(surface)
	if trimmed == "" {
		return "表記を入力してください"
	}
	if forbiddenSurfaceRe.MatchString(trimmed) {
		return "鉤括弧や制御文字は表記に使えません"
	}
	if utf8.RuneCountInString(trimmed) > maxSurfaceLength {
		return fmt.Sprintf("表記は%d文字までです", maxSurfaceLength)
	}
	for _, term := range terms {
		if term.ID != exceptID && term.Surface == trimmed {
			return "同じ表記がこの辞書にすでにあります"
		}
	}
	return ""
}

// TermPatch holds fields updated by UpdateTerm.
type TermPatch struct {
	Surface  string
	Reading  string
	Kind     TermKind
	Policy   TermPolicy
	Variants []string
	Note     string
}

func UpdateTerm(terms []Term, id string, patch TermPatch) []Term {
	now := time.Now().UnixMilli()
	out := make([]Term, len(terms))
	for i, term := range terms {
		if term.ID != id {
			out[i] = term
			continue
		}
		updated := term
		updated.Surface = strings.TrimSpace(patch.Surface)
		updated.Reading = strings.TrimSpace(patch.Reading)
		updated.Kind = patch.Kind
		updated.Policy = patch.Policy
		updated.Variants = slices.Clone(patch.Variants)
		if updated.Variants == nil {
			updated.Variants = []string{}
		}
		updated.Note = strings.TrimSpace(patch.Note)
		updated.UpdatedAt = now
		out[i] = updated
	}
	return out
}

func RetargetTerm(term Term, scope TermScope) Term {
	term.Scope = scope
	term.UpdatedAt = time.Now().UnixMilli()
	return term
}

// CollectProtectedSurfaces returns surfaces whose policy is protect or both,
// sorted longest first (in UTF-16/rune length descending).
func CollectProtectedSurfaces(terms []Term) []string {
	var surfaces []string
	for _, t := range terms {
		if t.Policy == TermPolicyProtect || t.Policy == TermPolicyBoth {
			surfaces = append(surfaces, t.Surface)
		}
	}
	sort.SliceStable(surfaces, func(i, j int) bool {
		return utf8.RuneCountInString(surfaces[i]) > utf8.RuneCountInString(surfaces[j])
	})
	return surfaces
}

// CombineActiveTerms puts project terms before global terms and deduplicates by
// surface, matching ProofreadPane.tsx.
func CombineActiveTerms(projectTerms, globalTerms []Term) []Term {
	seen := make(map[string]bool, len(projectTerms)+len(globalTerms))
	out := make([]Term, 0, len(projectTerms)+len(globalTerms))
	for _, list := range [][]Term{projectTerms, globalTerms} {
		for _, t := range list {
			if !seen[t.Surface] {
				seen[t.Surface] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// FormatTermsForExport formats terms as TSV suitable for bulk re-import.
func FormatTermsForExport(terms []Term) string {
	sorted := SortTerms(terms, TermOrderSurface)
	lines := make([]string, len(sorted))
	for i, term := range sorted {
		cols := strings.Join([]string{
			term.Surface,
			term.Reading,
			TermKindLabel(term.Kind),
			TermPolicyLabel(term.Policy),
			strings.Join(term.Variants, "/"),
		}, "\t")
		if term.Note != "" {
			lines[i] = cols + "\t# " + whitespaceRunRe.ReplaceAllString(term.Note, " ")
		} else {
			lines[i] = cols
		}
	}
	return strings.Join(lines, "\n")
}

// NormalizeIgnored sanitizes project.json proofreadIgnored.
func NormalizeIgnored(raw map[string][]string) map[string][]string {
	out := make(map[string][]string)
	for path, keys := range raw {
		if path == "" || len(keys) == 0 {
			continue
		}
		seen := make(map[string]bool, len(keys))
		kept := make([]string, 0, len(keys))
		for _, k := range keys {
			if k != "" && !seen[k] {
				seen[k] = true
				kept = append(kept, k)
			}
		}
		if len(kept) > 0 {
			out[path] = kept
		}
	}
	return out
}
