package notation

import (
	"strings"
	"unicode/utf8"
)

// Heading identifies an outline entry by its zero-based source line.
type Heading struct {
	Line, Level, Depth int
	Title              string
	SectionCount       int
}

// Headings follows Then's document AST for line roles, titles and ancestry.
// The body is already separated from the front matter and normalized to LF.
func Headings(body string) []Heading {
	lines := strings.Split(body, "\n")
	roles := sourceRoles(lines)
	var headings []Heading
	levels := make([]int, 0, 6)
	for i, line := range lines {
		if roles[i] == htmlComment || roles[i] == slashComment {
			continue
		}
		if roles[i] == ordinaryLine {
			if level, _, title := ParseHeadingLine(line); level != 0 {
				for len(levels) > 0 && levels[len(levels)-1] >= level {
					levels = levels[:len(levels)-1]
				}
				headings = append(headings, Heading{Line: i, Level: level, Depth: len(levels), Title: title})
				levels = append(levels, level)
			}
		}
		if len(headings) != 0 {
			count := utf8.RuneCountInString(line)
			if i+1 < len(lines) {
				count++
			}
			headings[len(headings)-1].SectionCount += count
		}
	}
	return headings
}

// ParseHeadingLine recognizes headings eligible for the outline. The prefix
// length counts source runes, including the whitespace after the hashes.
// Callers must exclude literal blocks before using the result.
func ParseHeadingLine(line string) (level, prefixRunes int, title string) {
	if !strings.HasPrefix(line, "#") {
		return 0, 0, ""
	}
	rest := strings.TrimLeft(line, "#")
	level = len(line) - len(rest)
	body := strings.TrimLeftFunc(rest, isSpace)
	if level > 6 || body == rest {
		return 0, 0, ""
	}
	title = headingTitle(body)
	if title == "" {
		return 0, 0, ""
	}
	return level, utf8.RuneCountInString(line[:len(line)-len(body)]), title
}

func headingTitle(text string) string {
	text = align.ReplaceAllString(text, "")
	text = strings.TrimPrefix(text, "［＃地付き］")
	if body, ok := strings.CutPrefix(text, ">>"); ok {
		text = strings.TrimLeftFunc(body, isSpace)
	}
	text = strings.TrimRightFunc(text, isSpace)
	// A trailing hash run is a closing marker when whitespace precedes it.
	if before := strings.TrimRight(text, "#"); len(before) < len(text) {
		if trimmed := strings.TrimRightFunc(before, isSpace); len(trimmed) < len(before) {
			text = trimmed
		}
	}
	return strings.TrimLeftFunc(text, isSpace)
}
