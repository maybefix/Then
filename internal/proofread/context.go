package proofread

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"thennative/internal/notation"
)

// MaskChar replaces excluded ranges while preserving rune lengths and line breaks.
const MaskChar = '\uFFFD'

type runeRange struct {
	from int
	to   int
}

var (
	headingPattern       = regexp.MustCompile(`^\s{0,3}#{1,6}(?:\s|$)`)
	headingMarkerPattern = regexp.MustCompile(`^\s{0,3}#{1,6}\s*`)
	lineMarkerPattern    = regexp.MustCompile(`^(\s*(?:(?:[-*+]|\d+[.)]|>)\s+)+)`)
	inlineCodePattern    = regexp.MustCompile("`[^`\\n]+`")
	urlPattern           = regexp.MustCompile(`https?://[^\s)）」』】>]+`)
	linkTargetPattern    = regexp.MustCompile(`\]\([^)\n]*\)`)
	htmlCommentPattern   = regexp.MustCompile(`<!--[\s\S]*?-->`)
	aozoraRubyPattern    = regexp.MustCompile(`《[^》\n]*》`)
	notationPattern      = regexp.MustCompile(`\((?:rb|em|tcy|al)(?:[,:][^)\n]*)?\)`)
)

// Context is the pre-analyzed manuscript passed to each proofreading rule.
type Context struct {
	Terms          []Term
	Text           string
	TextRunes      []rune
	ScanText       string
	ScanRunes      []rune
	NarrationText  string
	NarrationRunes []rune
	Sentences      []Sentence
	Options        Options

	lineStarts  []int // rune index of each line start
	runeToUTF16 []int // UTF-16 offset for each rune index (len = len(TextRunes)+1)
}

func (c *Context) LineAt(runeOffset int) int {
	target := max(0, min(len(c.TextRunes), runeOffset))
	low, high := 0, len(c.lineStarts)-1
	for low < high {
		mid := (low + high + 1) / 2
		if c.lineStarts[mid] <= target {
			low = mid
		} else {
			high = mid - 1
		}
	}
	return low + 1
}

func (c *Context) LineStart(line int) int {
	idx := max(0, min(len(c.lineStarts)-1, line-1))
	return c.lineStarts[idx]
}

func (c *Context) UTF16Offset(runeOffset int) int {
	idx := max(0, min(len(c.TextRunes), runeOffset))
	return c.runeToUTF16[idx]
}

func computeLineStarts(runes []rune) []int {
	starts := []int{0}
	for i, r := range runes {
		if r == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func collectMaskRanges(text string, runes []rune, lineStarts []int, byteToRune []int) []runeRange {
	var ranges []runeRange
	push := func(from, to int) {
		if to > from {
			ranges = append(ranges, runeRange{from: from, to: to})
		}
	}

	lineEnd := func(line int) int {
		if line+1 < len(lineStarts) {
			return lineStarts[line+1] - 1
		}
		return len(runes)
	}

	hints := make([]notation.BlockHint, len(lineStarts))
	lineBodies := make([]string, len(lineStarts))
	for i, start := range lineStarts {
		end := lineEnd(i)
		body := string(runes[start:end])
		lineBodies[i] = body
		hints[i] = notation.Hint(strings.TrimSuffix(body, "\r"))
	}
	roles := notation.Roles(hints)

	for i, start := range lineStarts {
		end := lineEnd(i)
		if roles[i] != notation.TextRole {
			push(start, end)
			continue
		}
		body := lineBodies[i]
		if headingPattern.MatchString(body) {
			if m := headingMarkerPattern.FindStringIndex(body); m != nil {
				push(start, start+utf8.RuneCountInString(body[:m[1]]))
			}
			continue
		}
		if m := lineMarkerPattern.FindStringSubmatchIndex(body); m != nil {
			push(start, start+utf8.RuneCountInString(body[:m[3]]))
		}
	}

	for _, pat := range []*regexp.Regexp{
		inlineCodePattern,
		urlPattern,
		linkTargetPattern,
		htmlCommentPattern,
		aozoraRubyPattern,
		notationPattern,
	} {
		for _, m := range pat.FindAllStringIndex(text, -1) {
			push(byteToRune[m[0]], byteToRune[m[1]])
		}
	}

	return ranges
}

func applyMask(runes []rune, ranges []runeRange) []rune {
	if len(ranges) == 0 {
		out := make([]rune, len(runes))
		copy(out, runes)
		return out
	}
	out := make([]rune, len(runes))
	copy(out, runes)
	for _, rg := range ranges {
		from := max(0, rg.from)
		to := min(len(out), rg.to)
		for i := from; i < to; i++ {
			if out[i] == '\n' || out[i] == '\r' {
				continue
			}
			out[i] = MaskChar
		}
	}
	return out
}

func collectTermRanges(runes []rune, surfaces []string) []runeRange {
	var ranges []runeRange
	taken := make([]bool, len(runes))

	for _, surface := range surfaces {
		needle := []rune(surface)
		nLen := len(needle)
		if nLen == 0 || nLen > len(runes) {
			continue
		}
		for i := 0; i <= len(runes)-nLen; {
			if runesEqual(runes[i:i+nLen], needle) {
				overlaps := false
				for c := i; c < i+nLen; c++ {
					if taken[c] {
						overlaps = true
						break
					}
				}
				if !overlaps {
					for c := i; c < i+nLen; c++ {
						taken[c] = true
					}
					ranges = append(ranges, runeRange{from: i, to: i + nLen})
				}
				i += nLen
			} else {
				i++
			}
		}
	}
	return ranges
}

func runesEqual(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func collectDialogueRanges(runes []rune, lineStarts []int) []runeRange {
	var ranges []runeRange
	for i, start := range lineStarts {
		end := len(runes)
		if i+1 < len(lineStarts) {
			end = lineStarts[i+1] - 1
		}
		var openings []int
		for j := start; j < end; j++ {
			switch runes[j] {
			case '「':
				openings = append(openings, j)
			case '」':
				if len(openings) == 0 {
					continue
				}
				from := openings[len(openings)-1]
				openings = openings[:len(openings)-1]
				if len(openings) == 0 {
					ranges = append(ranges, runeRange{from: from, to: j + 1})
				}
			}
		}
	}
	return ranges
}

func isSentenceTerminator(r rune) bool {
	switch r {
	case '。', '．', '！', '？', '!', '?':
		return true
	}
	return false
}

func isSentenceCloser(r rune) bool {
	switch r {
	case '」', '』', '）', ')', '］', ']', '〕', '｝', '”', '’', '…':
		return true
	}
	return false
}

func isBlankSentence(runes []rune) bool {
	for _, r := range runes {
		if r != MaskChar && !isJSSpace(r) {
			return false
		}
	}
	return true
}

func isJSSpace(r rune) bool {
	return unicode.IsSpace(r) || r == '\uFEFF'
}

func collectSentences(textRunes, scanRunes []rune, lineStarts []int) []Sentence {
	var sentences []Sentence
	for i, lineFrom := range lineStarts {
		lineTo := len(textRunes)
		if i+1 < len(lineStarts) {
			lineTo = lineStarts[i+1] - 1
		}
		if lineTo <= lineFrom {
			continue
		}
		start := lineFrom
		idx := lineFrom
		for idx < lineTo {
			if !isSentenceTerminator(scanRunes[idx]) {
				idx++
				continue
			}
			end := idx + 1
			for end < lineTo && (isSentenceTerminator(scanRunes[end]) || isSentenceCloser(scanRunes[end])) {
				end++
			}
			body := textRunes[start:end]
			if !isBlankSentence(body) {
				sentences = append(sentences, Sentence{
					From: start,
					To:   end,
					Text: string(body),
					Line: i + 1,
				})
			}
			start = end
			idx = end
		}
		if start < lineTo {
			body := textRunes[start:lineTo]
			if !isBlankSentence(body) {
				sentences = append(sentences, Sentence{
					From: start,
					To:   lineTo,
					Text: string(body),
					Line: i + 1,
				})
			}
		}
	}
	return sentences
}

func maskSurfacesRunes(runes []rune, surfaces []string) []rune {
	if len(surfaces) == 0 {
		return runes
	}
	sorted := make([]string, len(surfaces))
	copy(sorted, surfaces)
	sort.SliceStable(sorted, func(i, j int) bool {
		return utf8.RuneCountInString(sorted[i]) > utf8.RuneCountInString(sorted[j])
	})
	return applyMask(runes, collectTermRanges(runes, sorted))
}

// CreateContext builds a proofreading context from text, options, and active terms.
func CreateContext(text string, options Options, terms []Term) *Context {
	textRunes := []rune(text)
	byteToRune := buildByteToRune(text)

	runeToUTF16 := make([]int, len(textRunes)+1)
	u16 := 0
	for i, r := range textRunes {
		runeToUTF16[i] = u16
		u16 += utf16.RuneLen(r)
	}
	runeToUTF16[len(textRunes)] = u16

	lineStarts := computeLineStarts(textRunes)
	structuralRunes := applyMask(textRunes, collectMaskRanges(text, textRunes, lineStarts, byteToRune))

	protected := CollectProtectedSurfaces(terms)
	scanRunes := structuralRunes
	if len(protected) > 0 {
		scanRunes = applyMask(structuralRunes, collectTermRanges(structuralRunes, protected))
	}
	narrationRunes := scanRunes
	if options.SkipDialogue {
		narrationRunes = applyMask(scanRunes, collectDialogueRanges(textRunes, lineStarts))
	}

	return &Context{
		Terms:          terms,
		Text:           text,
		TextRunes:      textRunes,
		ScanText:       string(scanRunes),
		ScanRunes:      scanRunes,
		NarrationText:  string(narrationRunes),
		NarrationRunes: narrationRunes,
		Sentences:      collectSentences(textRunes, structuralRunes, lineStarts),
		Options:        options,
		lineStarts:     lineStarts,
		runeToUTF16:    runeToUTF16,
	}
}

func isRangeMasked(masked []rune, from, to int) bool {
	start := max(0, from)
	end := min(len(masked), to)
	for i := start; i < end; i++ {
		r := masked[i]
		if r != MaskChar && !isJSSpace(r) {
			return false
		}
	}
	return true
}

func sentenceLength(text string) int {
	n := 0
	for _, r := range text {
		if r != MaskChar && !isJSSpace(r) {
			n++
		}
	}
	return n
}
