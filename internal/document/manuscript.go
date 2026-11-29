package document

import (
	"regexp"
	"strings"
	"unicode"
)

const utf8BOM = "\uFEFF"

// Match the file envelope used by Then. A pair of "---" lines around prose
// alone is a scene break. The first closing delimiter ends a candidate block.
const manuscriptBreak = `(?:\r\n|\n|\r)`

var frontMatter = regexp.MustCompile(`(?s)^---` + manuscriptBreak + `(?:---(?:` + manuscriptBreak +
	`|$)|(.*?)` + manuscriptBreak + `---(?:` + manuscriptBreak + `|$))`)
var yamlSeparator = regexp.MustCompile(`:(?:[\t\v\f\r \x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}\x{FEFF}]|$)`)

type manuscriptFormat struct {
	header         string
	mixedBody      string
	hasFrontMatter bool
	crlf           bool
}

func splitManuscript(raw string) (string, manuscriptFormat) {
	body := strings.TrimPrefix(raw, utf8BOM)
	headerEnd := len(raw) - len(body)
	format := manuscriptFormat{
		crlf: strings.Contains(raw, "\r\n") && strings.Count(raw, "\n") == strings.Count(raw, "\r\n"),
	}
	if block := frontMatter.FindStringSubmatch(body); block != nil && looksLikeFrontMatter(block[1]) {
		headerEnd += len(block[0])
		format.hasFrontMatter = true
	}
	format.header = strings.Clone(raw[:headerEnd])
	body = raw[headerEnd:]
	crlf := strings.Count(body, "\r\n")
	if strings.Count(body, "\r") > crlf || crlf > 0 && strings.Count(body, "\n") > crlf ||
		strings.Contains(body, "\n") && format.crlf != (crlf > 0) {
		format.mixedBody = strings.Clone(body)
	}
	return body, format
}

func looksLikeFrontMatter(metadata string) bool {
	hasProse := false
	for line := range strings.SplitSeq(Normalize(metadata), "\n") {
		trimmed := strings.TrimFunc(line, func(r rune) bool {
			return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
		})
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if yamlSeparator.MatchString(line) {
			return true
		}
		hasProse = true
	}
	return !hasProse
}

func (f manuscriptFormat) withBody(body string) string {
	if f.mixedBody != "" && Normalize(f.mixedBody) == body {
		// A metadata-only edit can write the original body verbatim.
		return f.withFormattedBody(f.mixedBody, newlineOf(f.mixedBody))
	}
	newline := "\n"
	if f.crlf {
		newline = "\r\n"
		body = strings.ReplaceAll(body, "\n", newline)
	}
	return f.withFormattedBody(body, newline)
}

func (f manuscriptFormat) withFormattedBody(body, newline string) string {
	header := f.header
	if text, bom := strings.CutPrefix(body, utf8BOM); bom {
		body = text
		if !strings.HasPrefix(header, utf8BOM) {
			header = utf8BOM + header
		}
	}
	if !f.hasFrontMatter && (body == "---" || strings.HasPrefix(body, "---\n") || strings.HasPrefix(body, "---\r")) {
		header += "---" + newline + "---" + newline
	}
	if f.hasFrontMatter && body != "" && !strings.HasSuffix(header, "\n") && !strings.HasSuffix(header, "\r") {
		// A file may end on its closing delimiter. Separate new body text
		// so that the next open still recognizes the delimiter.
		header += newline
	}
	return header + body
}

// alignLineEndings maps the disk line endings to the normalized search body.
// An unsaved edit keeps the styles of its unchanged prefix and suffix. In the
// edited span, existing styles are reused in order and new lines inherit a
// neighboring style.
func alignLineEndings(raw, draft string) ([]string, string) {
	var styles []string
	for i := 0; i < len(raw); i++ {
		switch raw[i] {
		case '\r':
			style := "\r"
			if i+1 < len(raw) && raw[i+1] == '\n' {
				style = "\r\n"
				i++
			}
			styles = append(styles, style)
		case '\n':
			styles = append(styles, "\n")
		}
	}
	fallback := styles[0]
	source := Normalize(raw)
	if source == draft {
		return styles, fallback
	}
	first, oldEnd, newEnd := 0, len(source), len(draft)
	for first < min(oldEnd, newEnd) && source[first] == draft[first] {
		first++
	}
	for oldEnd > first && newEnd > first && source[oldEnd-1] == draft[newEnd-1] {
		oldEnd--
		newEnd--
	}
	prefix := strings.Count(source[:first], "\n")
	suffix := len(styles) - strings.Count(source[oldEnd:], "\n")
	middle := strings.Count(draft[first:newEnd], "\n")
	aligned := append([]string(nil), styles[:prefix]...)
	inherited := styles[max(0, suffix-1)]
	for i := range middle {
		style := inherited
		if prefix+i < suffix {
			style = styles[prefix+i]
		}
		aligned = append(aligned, style)
	}
	return append(aligned, styles[suffix:]...), fallback
}

func writeLineEndings(out *strings.Builder, text string, styles []string, fallback string) {
	for {
		before, after, found := strings.Cut(text, "\n")
		out.WriteString(before)
		if !found {
			return
		}
		if len(styles) > 0 {
			fallback, styles = styles[0], styles[1:]
		}
		if fallback == "\n" && strings.HasSuffix(out.String(), "\r") {
			// Adjacent CR and LF would otherwise reopen as one line break.
			out.WriteString("\r\n")
		} else {
			out.WriteString(fallback)
		}
		text = after
	}
}
