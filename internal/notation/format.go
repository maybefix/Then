package notation

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Edit replaces the runes From..To with Insert and then selects
// Anchor..Caret. Offsets count runes, as ui.TextSnapshot does.
type Edit struct {
	From, To      int
	Insert        string
	Anchor, Caret int
}

// Removed reports whether the edit took a notation off (its text shrank),
// which Then's toast tells apart from adding one.
func (e Edit) Removed() bool { return utf8.RuneCountInString(e.Insert) < e.To-e.From }

func collapsed(from, to int, insert string, caret int) Edit {
	return Edit{From: from, To: to, Insert: insert, Anchor: caret, Caret: caret}
}

func ordered(text []rune, from, to int) (int, int) {
	a := max(0, min(len(text), min(from, to)))
	return a, max(a, min(len(text), max(from, to)))
}

// CanWrapInline is Then's canWrapInlineSelection: a non-empty range on one
// line.
func CanWrapInline(text string, from, to int) bool {
	r := []rune(text)
	from, to = ordered(r, from, to)
	return from < to && !slices.Contains(r[from:to], '\n')
}

func runesAt(text []rune, from, to int) string {
	if from < 0 || to > len(text) || from > to {
		return ""
	}
	return string(text[from:to])
}

// ToggleBold is Then's toggleBoldSelection (Ctrl+B). An empty range gets
// "****" with the caret between; false means the range spans lines.
func ToggleBold(text string, from, to int) (Edit, bool) {
	r := []rune(text)
	from, to = ordered(r, from, to)
	if from == to {
		return collapsed(from, to, "****", from+2), true
	}
	inner := string(r[from:to])
	n := to - from
	if strings.Contains(inner, "\n") {
		return Edit{}, false
	}
	if runesAt(r, from-2, from) == "**" && runesAt(r, to, to+2) == "**" {
		return collapsed(from-2, to+2, inner, from-2+n), true
	}
	if n >= 4 && strings.HasPrefix(inner, "**") && strings.HasSuffix(inner, "**") {
		stripped := string(r[from+2 : to-2])
		return collapsed(from, to, stripped, from+n-4), true
	}
	return collapsed(from, to, "**"+inner+"**", from+n+4), true
}

var (
	emphasisCloser = regexp.MustCompile(`^\(em[^)]*\)\]`)
	emphasisWhole  = regexp.MustCompile(`^\[(.+)\(em[^)]*\)\]$`)
	aozoraEmphasis = regexp.MustCompile(`^《《([^《》]+)》》$`)
)

// ToggleEmphasis is Then's toggleEmphasisSelection (Ctrl+I, 圏点): it adds
// [本文(em,goma)], or removes that or 《《本文》》 when the range is its
// body or the whole notation. false means an empty or multi-line range.
func ToggleEmphasis(text string, from, to int) (Edit, bool) {
	r := []rune(text)
	from, to = ordered(r, from, to)
	if from >= to {
		return Edit{}, false
	}
	inner := string(r[from:to])
	n := to - from
	if strings.Contains(inner, "\n") {
		return Edit{}, false
	}
	if from > 0 && r[from-1] == '[' {
		if closer := emphasisCloser.FindString(string(r[to:])); closer != "" {
			return collapsed(from-1, to+utf8.RuneCountInString(closer), inner, from-1+n), true
		}
	}
	if m := emphasisWhole.FindStringSubmatch(inner); m != nil {
		return collapsed(from, to, m[1], from+utf8.RuneCountInString(m[1])), true
	}
	if !strings.ContainsAny(inner, "《》") && runesAt(r, from-2, from) == "《《" && runesAt(r, to, to+2) == "》》" {
		return collapsed(from-2, to+2, inner, from-2+n), true
	}
	if m := aozoraEmphasis.FindStringSubmatch(inner); m != nil {
		return collapsed(from, to, m[1], from+utf8.RuneCountInString(m[1])), true
	}
	insert := "[" + inner + "(em,goma)]"
	return collapsed(from, to, insert, from+utf8.RuneCountInString(insert)), true
}

var headingMarkerRE = regexp.MustCompile(`^#{1,6}[ \t]*`)

// ApplyHeading is Then's applyHeadingToSelection (Ctrl+0…6): every line the
// range touches becomes a heading of level, or loses its marker at 0. A
// range ending just after a line break leaves the next line alone.
func ApplyHeading(text string, from, to, level int) Edit {
	r := []rune(text)
	from, to = ordered(r, from, to)
	start := from
	for start > 0 && r[start-1] != '\n' {
		start--
	}
	end := to
	if to > from && r[to-1] == '\n' {
		end--
	}
	for end < len(r) && r[end] != '\n' {
		end++
	}
	lines := strings.Split(string(r[start:end]), "\n")
	for i, line := range lines {
		body := line[len(headingMarkerRE.FindString(line)):]
		if level > 0 {
			body = strings.Repeat("#", min(6, level)) + " " + body
		}
		lines[i] = body
	}
	insert := strings.Join(lines, "\n")
	return collapsed(start, end, insert, start+utf8.RuneCountInString(insert))
}

// LineCommentResult says what ToggleLineCommentsAt did.
type LineCommentResult uint8

const (
	LineCommentsChanged LineCommentResult = iota
	LineCommentsUnchanged
	// LineCommentsBlocked: the range covers only part of a code block,
	// where "//" is code rather than a Then comment.
	LineCommentsBlocked
)

// ToggleLineCommentsAt is Then's toggleLineComments (Ctrl+/) on a rune
// range: "//" on or off for each touched line, HTML comments unwrapped.
// A collapsed caret stays on the same character of its line; a range
// selects the rewritten lines.
func ToggleLineCommentsAt(text string, from, to int) (Edit, LineCommentResult) {
	r := []rune(text)
	from, to = ordered(r, from, to)
	lines := strings.Split(text, "\n")
	starts := make([]int, len(lines))
	for i, offset := 0, 0; i < len(lines); i++ {
		starts[i] = offset
		offset += utf8.RuneCountInString(lines[i]) + 1
	}
	lineAt := func(offset int) int {
		i, found := slices.BinarySearch(starts, offset)
		if !found {
			i--
		}
		return max(0, i)
	}
	lastOffset := to
	if to > from && r[to-1] == '\n' {
		lastOffset = to - 1
	}
	replaced := slices.Clone(lines)
	first, last, blocked := ToggleLineComments(replaced, lineAt(from), lineAt(lastOffset))
	if blocked {
		return Edit{}, LineCommentsBlocked
	}
	rangeFrom := starts[first]
	rangeTo := starts[last] + utf8.RuneCountInString(lines[last])
	insert := strings.Join(replaced[first:last+1], "\n")
	if insert == strings.Join(lines[first:last+1], "\n") {
		return Edit{}, LineCommentsUnchanged
	}
	if from != to {
		return Edit{From: rangeFrom, To: rangeTo, Insert: insert, Anchor: rangeFrom, Caret: rangeFrom + utf8.RuneCountInString(insert)}, LineCommentsChanged
	}
	line := lineAt(from)
	before, after := lines[line], replaced[line]
	beforeLen, afterLen := utf8.RuneCountInString(before), utf8.RuneCountInString(after)
	column := from - starts[line]
	indent := utf8.RuneCountInString(before) - utf8.RuneCountInString(strings.TrimLeft(before, " \t　"))
	delta := 0
	if column >= indent {
		delta = afterLen - beforeLen
	}
	lineStart := rangeFrom
	for _, l := range replaced[first:line] {
		lineStart += utf8.RuneCountInString(l) + 1
	}
	caret := max(lineStart, min(lineStart+afterLen, lineStart+column+delta))
	return collapsed(rangeFrom, rangeTo, insert, caret), LineCommentsChanged
}
