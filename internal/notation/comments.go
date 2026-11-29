package notation

import "strings"

// ToggleLineComments changes the touched source lines and expands an HTML
// comment selection to its enclosing groups. The caller owns the line slice.
func ToggleLineComments(lines []string, first, last int) (start, end int, blocked bool) {
	hints := make([]BlockHint, len(lines))
	for i, line := range lines {
		hints[i] = Hint(line)
	}
	roles := classifyBlocks(hints, func(open, close int) {
		if open <= last && close >= first && (open < first || close > last) {
			blocked = true
		}
	})
	if blocked {
		return first, last, true
	}

	allHTML, allSlash, nonblank := true, true, false
	for i := first; i <= last; i++ {
		if roles[i] == htmlComment {
			continue
		}
		allHTML = false
		allSlash = allSlash && hints[i].SlashComment()
		nonblank = nonblank || strings.TrimSpace(lines[i]) != ""
	}
	if allHTML {
		for first > 0 && roles[first-1] == htmlComment && !hints[first-1].closeComment {
			first--
		}
		for last+1 < len(lines) && roles[last+1] == htmlComment && !hints[last].closeComment {
			last++
		}
		for i := first; i <= last; i++ {
			line := lines[i]
			if i == first || hints[i-1].closeComment {
				line = replaceCommentPrefix(line, "<!--", "")
			}
			if hints[i].closeComment {
				body := strings.TrimRight(line, " \t　")
				line = strings.TrimSuffix(strings.TrimSuffix(body, "-->"), " ")
			}
			lines[i] = line
		}
		return first, last, false
	}

	skipBlank := first != last && nonblank
	for i := first; i <= last; i++ {
		switch {
		case roles[i] == htmlComment:
		case allSlash:
			lines[i] = replaceCommentPrefix(lines[i], "//", "")
		case hints[i].SlashComment() || skipBlank && strings.TrimSpace(lines[i]) == "":
		default:
			lines[i] = replaceCommentPrefix(lines[i], "", "// ")
		}
	}
	return first, last, false
}

func replaceCommentPrefix(line, remove, insert string) string {
	body := strings.TrimLeft(line, " \t　")
	indent := line[:len(line)-len(body)]
	if remove != "" {
		body = strings.TrimPrefix(strings.TrimPrefix(body, remove), " ")
	}
	return indent + insert + body
}
