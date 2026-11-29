package document

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"thennative/internal/notation"
)

func mentionKey(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, text)
}

func canMention(name string) bool {
	return utf8.RuneCountInString(name) >= 2 && !strings.ContainsAny(name, "\r\n")
}

func prepareMentionText(markdown string) string {
	body, _ := splitManuscript(markdown)
	return notation.ProseText(body, func(line string) string {
		links := LinksInLine(line, false)
		if len(links) == 0 {
			return line
		}
		var out strings.Builder
		at := 0
		for _, link := range links {
			out.WriteString(line[at:link.FullFrom])
			out.WriteByte('\n')
			at = link.FullTo
		}
		out.WriteString(line[at:])
		return out.String()
	})
}

type mentionName struct {
	key   string
	units int
}

func mentionNames(names []string) []mentionName {
	var keys []mentionName
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if !canMention(name) {
			continue
		}
		key := mentionKey(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		var units int
		for _, r := range key {
			units += utf16.RuneLen(r)
		}
		keys = append(keys, mentionName{key, units})
	}
	slices.SortFunc(keys, func(a, b mentionName) int {
		if a.units != b.units {
			return cmp.Compare(b.units, a.units)
		}
		return cmp.Compare(a.key, b.key)
	})
	return keys
}

func asciiWord(b byte) bool {
	return 'a' <= b && b <= 'z' || '0' <= b && b <= '9' || b == '_'
}

func countMentions(prepared string, names []mentionName) map[string]int {
	if len(names) == 0 || prepared == "" {
		return nil
	}
	text := mentionKey(prepared)
	taken := make([]bool, len(text))
	counts := make(map[string]int)
	type match struct {
		start int
		key   string
	}
	var found []match
	for len(names) > 0 {
		end := 1
		for end < len(names) && names[end].units == names[0].units {
			end++
		}
		found = found[:0]
		for _, name := range names[:end] {
			key := name.key
			firstWord, lastWord := asciiWord(key[0]), asciiWord(key[len(key)-1])
			for next := 0; next+len(key) <= len(text); {
				at := strings.Index(text[next:], key)
				if at < 0 {
					break
				}
				at += next
				to := at + len(key)
				next = at + 1
				if firstWord && at > 0 && asciiWord(text[at-1]) || lastWord && to < len(text) && asciiWord(text[to]) {
					continue
				}
				found = append(found, match{at, key})
			}
		}
		if end > 1 {
			slices.SortFunc(found, func(a, b match) int { return cmp.Compare(a.start, b.start) })
		}
		for _, m := range found {
			span := taken[m.start : m.start+len(m.key)]
			if slices.Contains(span, true) {
				continue
			}
			for j := range span {
				span[j] = true
			}
			counts[m.key]++
		}
		names = names[end:]
	}
	return counts
}
