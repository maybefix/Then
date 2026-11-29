package document

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"thennative/internal/notation"
)

// Match is a half-open range in rune offsets, like TextSnapshot.Slice.
type Match struct{ Start, End int }

type SearchOptions struct {
	MatchCase, Regex, IncludeComments bool
}

type Search struct {
	Matches []Match
	Err     error
	text    string
	pattern *regexp.Regexp
	regex   bool
	skip    []notation.ByteRange
}

// FindMatches searches the raw manuscript body. A positive limit caps the
// number of selectable matches without limiting ReplaceAll.
func FindMatches(text, query string, options SearchOptions, limit int) Search {
	s := Search{text: text, regex: options.Regex}
	if query == "" {
		return s
	}
	expression := query
	if !options.Regex {
		expression = regexp.QuoteMeta(expression)
	}
	flags := "(?m)"
	if !options.MatchCase {
		flags = "(?mi)"
	}
	pattern, err := regexp.Compile(flags + expression)
	if err != nil {
		s.Err = err
		return s
	}
	s.pattern = pattern
	if !options.IncludeComments {
		s.skip = notation.CommentRanges(text)
	}
	comment, lastByte, lastRune := 0, 0, 0
	n := -1
	if len(s.skip) == 0 && limit > 0 {
		n = limit
	}
	for _, m := range pattern.FindAllStringIndex(text, n) {
		if s.excluded(m, &comment) {
			continue
		}
		start := lastRune + utf8.RuneCountInString(text[lastByte:m[0]])
		lastByte, lastRune = m[1], start+utf8.RuneCountInString(text[m[0]:m[1]])
		s.Matches = append(s.Matches, Match{start, lastRune})
		if len(s.Matches) == limit {
			break
		}
	}
	return s
}

func (s Search) excluded(match []int, comment *int) bool {
	for *comment < len(s.skip) && s.skip[*comment].End < match[0] {
		(*comment)++
	}
	return *comment < len(s.skip) && s.skip[*comment].Start <= match[1]
}

// replaceFound visits the exact set counted by an unlimited FindMatches.
// Matching the entire body before excluding comments keeps regex anchors and
// multiline matches consistent with the confirmed counts. As in Then
// 6b8766b, the context tokens $` and $' expand in the whole body, including
// the comment lines that the search skips.
func (s Search) replaceFound(replacement string, appendText func(string), appendEdit func(string, string)) int {
	comment, cursor, count := 0, 0, 0
	for _, m := range s.pattern.FindAllStringSubmatchIndex(s.text, -1) {
		if s.excluded(m, &comment) {
			continue
		}
		first, last := m[0], m[1]
		appendText(s.text[cursor:first])
		value := replacement
		if s.regex {
			var expanded strings.Builder
			writeSubstitution(&expanded, s.text, replacement, m, s.pattern)
			value = expanded.String()
		}
		appendEdit(s.text[first:last], Normalize(value))
		cursor = last
		count++
	}
	appendText(s.text[cursor:])
	return count
}

// ReplaceAll replaces the same matches that an unlimited FindMatches counts.
func (s Search) ReplaceAll(replacement string) (string, int) {
	if s.pattern == nil {
		return s.text, 0
	}
	var output strings.Builder
	write := func(text string) { output.WriteString(text) }
	count := s.replaceFound(replacement, write, func(_, text string) { write(text) })
	if count == 0 {
		return s.text, 0
	}
	return output.String(), count
}

// writeSubstitution uses JavaScript's replacement tokens, including bare
// numbered groups followed by letters and literal unrecognized dollar tokens.
func writeSubstitution(out *strings.Builder, text, replacement string, m []int, pattern *regexp.Regexp) {
	for {
		before, rest, found := strings.Cut(replacement, "$")
		out.WriteString(before)
		if !found {
			return
		}
		replacement = rest
		if rest == "" {
			out.WriteByte('$')
			return
		}
		group, width := -1, 1
		switch rest[0] {
		case '$':
			out.WriteByte('$')
		case '&':
			group = 0
		case '`':
			out.WriteString(text[:m[0]])
		case '\'':
			out.WriteString(text[m[1]:])
		case '<':
			name, _, closed := strings.Cut(rest[1:], ">")
			if closed && slices.ContainsFunc(pattern.SubexpNames(), func(name string) bool { return name != "" }) {
				group, width = pattern.SubexpIndex(name), len(name)+2
			} else {
				width = 0
			}
		default:
			width = 0
			if '0' <= rest[0] && rest[0] <= '9' {
				n := int(rest[0] - '0')
				if n > 0 && n <= pattern.NumSubexp() {
					group, width = n, 1
				}
				if len(rest) > 1 && '0' <= rest[1] && rest[1] <= '9' {
					n = 10*n + int(rest[1]-'0')
					if n > 0 && n <= pattern.NumSubexp() {
						group, width = n, 2
					}
				}
			}
		}
		if width == 0 {
			out.WriteByte('$')
		}
		if group >= 0 && m[2*group] >= 0 {
			out.WriteString(text[m[2*group]:m[2*group+1]])
		}
		replacement = rest[width:]
	}
}
