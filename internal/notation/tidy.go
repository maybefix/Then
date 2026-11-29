package notation

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Then's 原稿を整える (manuscriptTidy.ts): a full-width space at the head of
// prose paragraphs, and after ！ and ？ inside prose. Headings, lists,
// comments, code, tables, front matter and aligned lines keep their
// indent.

// TidyOptions are the dialog's two checkboxes.
type TidyOptions struct {
	IndentParagraphs, SpaceAfterExclamation bool
}

// TidyResult is the tidied text and what changed.
type TidyResult struct {
	Text             string
	Indented, Spaced int
}

const ideographicSpace = '　'

var (
	openingBrackets  = []rune("「『（(〈《【〔［〘〖“‘〝")
	fullExclamations = []rune("！？‼⁇⁈⁉")
	halfExclamations = []rune("!?")
	noSpaceBefore    = []rune("」』）)】〕〉》］]〙〗｝}”’〟、。，．,.")
	exclamationTcy   = regexp.MustCompile(`^[!?！？‼⁇⁈⁉]+$`)
	horizontalRule   = regexp.MustCompile(`^(?:-(?:[ \t]*-){2,}|\*(?:[ \t]*\*){2,}|_(?:[ \t]*_){2,})[ \t]*$`)
	tidyHeading      = regexp.MustCompile(`^#{1,6}(?:` + jsSpace + `+|$)`)
	tidyJitsuki      = regexp.MustCompile(`^>>` + jsSpace + `*`)
	tidyList         = regexp.MustCompile(`^` + jsSpace + `*(?:[-*+]|[0-9]+[.)])` + jsSpace + `+`)
	tidyAlign        = regexp.MustCompile(`\[\(al:(start|center|end)\)\]`)
)

func tidyWhitespace(r rune) bool { return r == ' ' || r == '\t' || r == ideographicSpace }

// tidyMark is an inline notation of a line, in runes of the line.
type tidyMark struct {
	from, to    int
	kind        Kind
	image       bool
	exclamation bool // a 縦中横 of only ！ and ？, which counts as one
}

func tidyMarks(line string, base int) []tidyMark {
	var marks []tidyMark
	for _, c := range inlineCandidates(line) {
		from := base + utf8.RuneCountInString(line[:c.start])
		marks = append(marks, tidyMark{
			from: from, to: from + utf8.RuneCountInString(line[c.start:c.end]),
			kind: c.kind, image: c.kind == "",
			exclamation: c.kind == TCY && exclamationTcy.MatchString(line[c.content:c.limit]),
		})
	}
	return marks
}

// tidyLine is what Then's parseLineNode tells the tidy: whether the line
// is a paragraph, its alignment and its inline notations.
type tidyLine struct {
	paragraph, aligned, jitsuki bool
	marks                       []tidyMark
}

func parseTidyLine(line string) tidyLine {
	node := tidyLine{paragraph: true}
	align := tidyAlign.FindStringSubmatch(line)
	node.aligned = align != nil
	if heading := tidyHeading.FindString(line); heading != "" {
		node.paragraph = false
		node.marks = tidyMarks(line[len(heading):], utf8.RuneCountInString(heading))
	} else if marker := tidyJitsuki.FindString(line); marker != "" {
		node.jitsuki, node.aligned = true, true
		node.marks = tidyMarks(line[len(marker):], utf8.RuneCountInString(marker))
	} else {
		node.paragraph = !tidyList.MatchString(line)
		node.marks = tidyMarks(line, 0)
	}
	if len(node.marks) > 0 && node.marks[0].kind == Note && node.marks[0].from == 0 &&
		strings.HasPrefix(line, "［＃地付き］") {
		node.jitsuki, node.aligned = true, true
	}
	if align != nil && align[1] == "end" {
		node.jitsuki = true
	}
	return node
}

func shouldIndent(line []rune, node tidyLine) bool {
	if !node.paragraph || node.aligned || node.jitsuki || len(line) == 0 {
		return false
	}
	first := line[0]
	if tidyWhitespace(first) || slices.Contains(openingBrackets, first) {
		return false
	}
	if first == '|' || first == '>' || first == '<' || horizontalRule.MatchString(string(line)) {
		return false
	}
	// A line of only an image or a note has no prose.
	rest := slices.Clone(line)
	marks := slices.Clone(node.marks)
	slices.SortFunc(marks, func(a, b tidyMark) int { return b.from - a.from })
	for _, m := range marks {
		if m.image || m.kind == Note || m.kind == Align {
			rest = slices.Delete(rest, m.from, m.to)
		}
	}
	return slices.ContainsFunc(rest, func(r rune) bool { return !IsJSSpace(r) })
}

type tidySegment struct {
	start, end int
	kind       byte // 'f' full-width, 'h' half-width, 'o' other
}

func segmentLine(line []rune, marks []tidyMark) []tidySegment {
	var protected []tidyMark
	for _, m := range marks {
		if m.kind != Bold {
			protected = append(protected, m)
		}
	}
	slices.SortStableFunc(protected, func(a, b tidyMark) int { return a.from - b.from })
	var segments []tidySegment
	for index, p := 0, 0; index < len(line); {
		for p < len(protected) && protected[p].to <= index {
			p++
		}
		if p < len(protected) && protected[p].from <= index {
			kind := byte('o')
			if protected[p].exclamation {
				kind = 'f'
			}
			segments = append(segments, tidySegment{index, protected[p].to, kind})
			index = protected[p].to
			continue
		}
		kind := byte('o')
		if slices.Contains(fullExclamations, line[index]) {
			kind = 'f'
		} else if slices.Contains(halfExclamations, line[index]) {
			kind = 'h'
		}
		segments = append(segments, tidySegment{index, index + 1, kind})
		index++
	}
	return segments
}

type tidyEdit struct{ at, remove int }

func exclamationSpaceEdits(line []rune, marks []tidyMark) []tidyEdit {
	segments := segmentLine(line, marks)
	at := func(i int) (rune, bool) {
		if i < 0 || i >= len(line) {
			return 0, false
		}
		return line[i], true
	}
	ascii := func(r rune) bool { return r < 0x80 }
	var edits []tidyEdit
	for index := 0; index < len(segments); {
		if segments[index].kind == 'o' {
			index++
			continue
		}
		runStart, halfOnly := segments[index].start, true
		for index < len(segments) && segments[index].kind != 'o' {
			if segments[index].kind == 'f' {
				halfOnly = false
			}
			index++
		}
		runEnd := len(line)
		if index < len(segments) {
			runEnd = segments[index].start
		}
		next, ok := at(runEnd)
		if !ok || next == ideographicSpace || next == '\t' || slices.Contains(noSpaceBefore, next) {
			continue
		}
		// A half-width !? counts only between Japanese text.
		if halfOnly {
			if previous, ok := at(runStart - 1); !ok || ascii(previous) {
				continue
			}
		}
		if next == ' ' {
			if after, ok := at(runEnd + 1); ok && !tidyWhitespace(after) && !ascii(after) && !slices.Contains(noSpaceBefore, after) {
				edits = append(edits, tidyEdit{runEnd, 1})
			}
			continue
		}
		if halfOnly && ascii(next) {
			continue
		}
		edits = append(edits, tidyEdit{runEnd, 0})
	}
	return edits
}

// Tidy is Then's tidyManuscript on the lines first..last (0-based, both
// included; last < 0 for the whole text). bodyLine is the first line after
// the front matter, which the tidy never touches.
func Tidy(text string, options TidyOptions, bodyLine, first, last int) TidyResult {
	lines := strings.Split(text, "\n")
	hints := make([]BlockHint, len(lines))
	for i, line := range lines {
		hints[i] = Hint(line)
	}
	roles := Roles(hints)
	if last < 0 {
		last = len(lines) - 1
	}
	result := TidyResult{}
	for index := max(bodyLine, first); index <= min(len(lines)-1, last); index++ {
		original := lines[index]
		if roles[index] != TextRole || original == "" || strings.HasPrefix(strings.TrimLeftFunc(original, IsJSSpace), "|") {
			continue
		}
		node := parseTidyLine(original)
		line := []rune(original)
		if options.SpaceAfterExclamation {
			if edits := exclamationSpaceEdits(line, node.marks); len(edits) > 0 {
				for i := len(edits) - 1; i >= 0; i-- {
					line = slices.Concat(line[:edits[i].at], []rune{ideographicSpace}, line[edits[i].at+edits[i].remove:])
				}
				result.Spaced += len(edits)
			}
		}
		if options.IndentParagraphs && shouldIndent([]rune(original), node) {
			line = slices.Insert(line, 0, ideographicSpace)
			result.Indented++
		}
		lines[index] = string(line)
	}
	result.Text = strings.Join(lines, "\n")
	return result
}
