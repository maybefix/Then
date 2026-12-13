package notation

import (
	"strings"
	"unicode/utf8"
)

// CountCharacters is the count Then 6b8766b shows in its status bar
// (documentAst's textLength / visibleTextLength and displayedCharacterCount):
// every code point of the lines, notation included, and the line breaks
// between them; comment lines and their breaks are not counted. Without
// whitespace, spaces of any kind are left out (and so are the breaks).
// Without code, code block lines, their breaks and inline code spans
// (backticks included) are left out.
func CountCharacters(body string, whitespace, code bool) int {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	hints := make([]BlockHint, len(lines))
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
		hints[i] = Hint(lines[i])
	}
	roles := classifyLines(hints)
	counted, withoutCode := 0, 0
	total, codeTotal := 0, 0
	for i, line := range lines {
		switch roles[i] {
		case htmlComment, slashComment:
			continue
		case codeLine:
			counted++
			n := characters(line, whitespace)
			total += n
			codeTotal += n
			continue
		}
		if IsPageBreakLine(line) {
			continue
		}
		counted++
		withoutCode++
		total += characters(line, whitespace)
		for _, span := range codeSpans(line) {
			codeTotal += characters(line[span[0]:span[1]], whitespace)
		}
	}
	if whitespace {
		breaks := max(0, counted-1)
		total += breaks
		codeTotal += breaks - max(0, withoutCode-1)
	}
	if !code {
		total -= codeTotal
	}
	return total
}

// CountSelection is Then's countDisplayCharacters for a selection.
func CountSelection(text string, whitespace bool) int {
	return characters(text, whitespace)
}

func characters(text string, whitespace bool) int {
	if whitespace {
		return utf8.RuneCountInString(text)
	}
	n := 0
	for _, r := range text {
		if !isSpace(r) && r != '\n' {
			n++
		}
	}
	return n
}
