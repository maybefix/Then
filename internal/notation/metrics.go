package notation

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Hash16 is Then's hash16 (editor/ast/documentAst.ts) over UTF-16 code
// units. JavaScript multiplies the 32-bit values as doubles before >>> 0, so
// the products are rounded the same way here.
func Hash16(s string) string {
	h1, h2 := uint32(0x811c9dc5), uint32(0xc2b2ae35)
	for _, unit := range utf16.Encode([]rune(s)) {
		h1 = jsUint32(float64(int32(h1)^int32(unit)) * 0x01000193)
		h2 = jsUint32(float64(int32(h2)^int32(unit)) * 0x85ebca77)
	}
	return fmt.Sprintf("%08x%08x", h1, h2)
}

func jsUint32(x float64) uint32 {
	m := math.Mod(math.Trunc(x), 4294967296)
	if m < 0 {
		m += 4294967296
	}
	return uint32(m)
}

// DocumentMetrics are the fields Then 6b8766b's createDocumentAst gives a
// checkpoint file (ManuscriptSnapshotFile) for a body already split from its
// front matter and normalized to LF.
type DocumentMetrics struct {
	TextHash, SemanticHash string
	LineCount              int
	// TextLength counts the source characters of the lines that are not
	// comments, and the line breaks between them. VisibleTextLength leaves out
	// whitespace.
	TextLength, VisibleTextLength int
	OutlineCount                  int
}

// isJSSpace is JavaScript's \s.
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

func visibleRunes(s string) int {
	n := 0
	for _, r := range s {
		if !isJSSpace(r) {
			n++
		}
	}
	return n
}

var (
	layoutAlign   = regexp.MustCompile(`\[\(al:(start|center|end)\)\]`)
	layoutAligns  = regexp.MustCompile(`\[\(al:(?:start|center|end)\)\]`)
	unorderedList = regexp.MustCompile(`^([\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*)([-*+])[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)
	orderedList   = regexp.MustCompile(`^([\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*)(\d+[.)])[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)
	jitsukiMark   = regexp.MustCompile(`^>>[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*`)
	jitsukiPrefix = regexp.MustCompile(`^>>[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*`)
)

// cleanLine is cleanLineTextForAst.
func cleanLine(text string) string {
	text = layoutAligns.ReplaceAllString(text, "")
	text = strings.TrimPrefix(text, "［＃地付き］")
	return jitsukiPrefix.ReplaceAllString(text, "")
}

// headingMarker is /^(#{1,6})(\s+|$)/.
func headingMarker(text string) (level int, marker string) {
	n := 0
	for n < len(text) && text[n] == '#' {
		n++
	}
	if n == 0 || n > 6 {
		// "#######" fails the {1,6} prefix only when followed by more '#'
		// characters; seven hashes never match.
		return 0, ""
	}
	rest := text[n:]
	if rest == "" {
		return n, text
	}
	end := 0
	for end < len(rest) {
		r, size := utf8.DecodeRuneInString(rest[end:])
		if !isJSSpace(r) {
			break
		}
		end += size
	}
	if end == 0 {
		return 0, ""
	}
	return n, text[:n+end]
}

// lineSemantic is the kind, level, align and clean text parseLineNode hashes.
func lineSemantic(text string, role lineRole) string {
	kind, level, align, clean := "paragraph", 0, "", text
	switch {
	case role == htmlComment || role == slashComment:
		return "S|comment|0||"
	case role == codeLine:
		return "S|code|0||" + text
	case text == "":
		return "S|blank|0||"
	}
	if m := layoutAlign.FindStringSubmatch(text); m != nil {
		align = m[1]
	}
	if n, marker := headingMarker(text); n != 0 {
		kind, level, clean = "heading", n, cleanLine(text[len(marker):])
	} else if marker := jitsukiMark.FindString(text); marker != "" {
		align, clean = "end", cleanLine(text[len(marker):])
	} else if m := unorderedList.FindStringSubmatch(text); m != nil {
		kind, level, clean = "list", listLevel(m[1]), cleanLine(text)
	} else if m := orderedList.FindStringSubmatch(text); m != nil {
		kind, level, clean = "list", listLevel(m[1]), cleanLine(text)
	} else {
		lead := len(text) - len(strings.TrimLeft(text, " \t　"))
		if strings.HasPrefix(text[lead:], `\//`) {
			clean = cleanLine(text[:lead] + text[lead+1:])
		} else {
			clean = cleanLine(text)
		}
		if strings.HasPrefix(text, "［＃地付き］") {
			align = "end"
		}
	}
	if kind == "list" && strings.HasPrefix(text, "［＃地付き］") {
		align = "end"
	}
	return fmt.Sprintf("S|%s|%d|%s|%s", kind, level, align, clean)
}

func listLevel(indent string) int {
	return min(6, utf16Len(strings.ReplaceAll(indent, "\t", "  "))/2)
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// Metrics returns the checkpoint fields of body (LF, without front matter).
func Metrics(body string) DocumentMetrics {
	lines := strings.Split(body, "\n")
	roles := sourceRoles(lines)
	m := DocumentMetrics{TextHash: Hash16(body), LineCount: len(lines)}
	parts := make([]string, len(lines))
	counted := 0
	for i, line := range lines {
		parts[i] = Hash16(lineSemantic(line, roles[i]))
		if roles[i] == htmlComment || roles[i] == slashComment {
			continue
		}
		counted++
		m.TextLength += utf8.RuneCountInString(line)
		m.VisibleTextLength += visibleRunes(line)
	}
	m.TextLength += max(0, counted-1)
	m.SemanticHash = Hash16(strings.Join(parts, "|"))
	m.OutlineCount = len(Headings(body))
	return m
}

// VisibleLength is the diff view's character count: no whitespace.
func VisibleLength(s string) int { return visibleRunes(s) }

// IsJSSpace reports whether r is in JavaScript's \s.
func IsJSSpace(r rune) bool { return isJSSpace(r) }

// VisibleTextLength is DocumentMetrics.VisibleTextLength without the hashes.
func VisibleTextLength(body string) int {
	lines := strings.Split(body, "\n")
	n := 0
	for i, role := range sourceRoles(lines) {
		if role != htmlComment && role != slashComment {
			n += visibleRunes(lines[i])
		}
	}
	return n
}
