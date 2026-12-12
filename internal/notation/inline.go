// Package notation parses the manuscript syntax used by Then.
package notation

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

type Kind string

const (
	Ruby     Kind = "ruby"
	Emphasis Kind = "emphasis"
	TCY      Kind = "tcy"
	Bold     Kind = "bold"
	// Drawn by Then's editor but outside its AST baseline (Display only).
	Code        Kind = "code"        // `code`: backticks hidden, the text in a code face
	Note        Kind = "note"        // ［＃…］: brackets hidden, the note coloured
	Align       Kind = "align"       // [(al:…)]: hidden
	FootnoteRef Kind = "footnoteRef" // [^id]: drawn as auto-numbered footnote marker
)

// Range is a line-relative UTF-16 range, matching Then's AST.
type Range struct {
	Offset int `json:"offset"`
	Length int `json:"length"`
}

type RubyItem struct {
	Text    string `json:"text"`
	Reading string `json:"reading"`
	Range   Range  `json:"range"`
}

type Mark struct {
	Kind         Kind       `json:"type"`
	Syntax       string     `json:"syntax"`
	FullRange    Range      `json:"fullRange"`
	ContentRange Range      `json:"contentRange"`
	Content      string     `json:"contentText"`
	Reading      string     `json:"rubyText,omitempty"`
	RubyMode     string     `json:"rubyMode,omitempty"`
	RubyItems    []RubyItem `json:"rubyItems,omitempty"`
	Style        string     `json:"emStyle,omitempty"`
}

var (
	layout      = regexp.MustCompile(`\[([^\[\]\n]*?)\((rb|em|tcy)(?:,([^)]*))?\)\]`)
	ruby        = regexp.MustCompile(`｜([^《》｜]+)《([^《》]+)》|([一-龠々〆ヶ]+)《([^《》]+)》`)
	emphasis    = regexp.MustCompile(`《《([^《》]+)》》`)
	align       = regexp.MustCompile(`\[\(al:(start|center|end)\)\]`)
	aozora      = regexp.MustCompile(`［＃[^］]+］`)
	image       = regexp.MustCompile(`!\[[^\[\]\n]*\]\([^()\s]+(?:\s+"[^"\n]*")?\)`)
	bold        = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	backtick    = regexp.MustCompile("`+")
	footnoteRef = regexp.MustCompile(`\[\^([^\s\[\]]+)\]`)
)

type candidate struct {
	start, end     int
	content, limit int
	kind           Kind
	syntax, arg    string
}

func isSpace(r rune) bool {
	return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
}

// Parse applies Then's first-start, longest-match rule. Unsupported
// decorations still participate in precedence; their text remains literal.
func Parse(line string) []Mark {
	if !strings.ContainsAny(line, "[《") {
		return nil
	}
	return parse(line, false)
}

// Display is Parse plus the decorations Then's editor draws but its AST
// baseline leaves out: bold, **text** (VerticalTextEditor's .bold), inline
// code, Aozora notes and alignment commands.
func Display(line string) []Mark {
	if !strings.ContainsAny(line, "[《*`［") {
		return nil
	}
	return parse(line, true)
}

func parse(line string, bold bool) []Mark {
	var marks []Mark
	offset, unit := 0, 0
	for _, c := range inlineCandidates(line) {
		if c.kind == "" || !bold && c.displayOnly() || c.kind == Ruby && c.arg == "" {
			continue
		}
		unit += units(line[offset:c.start])
		offset = c.start
		marks = append(marks, c.mark(line, unit))
	}
	return marks
}

// proseInlineText keeps the base text of inline decorations and puts a line
// break where inline code, an image or a layout command interrupts the prose.
func proseInlineText(line string) string {
	if !strings.ContainsAny(line, "[｜《`*［!") {
		return line
	}
	var out strings.Builder
	at := 0
	for _, c := range inlineCandidates(line) {
		if c.kind == Ruby && c.arg == "" {
			continue
		}
		out.WriteString(line[at:c.start])
		if c.kind == "" || c.kind != Bold && c.displayOnly() {
			out.WriteByte('\n')
		} else {
			out.WriteString(line[c.content:c.limit])
		}
		at = c.end
	}
	if at == 0 {
		return line
	}
	out.WriteString(line[at:])
	return out.String()
}

func inlineCandidates(line string) []candidate {
	var candidates []candidate
	for _, m := range layout.FindAllStringSubmatchIndex(line, -1) {
		content := strings.TrimRightFunc(line[m[2]:m[3]], isSpace)
		c := candidate{start: m[0], end: m[1], content: m[2], limit: m[2] + len(content), syntax: "layoutsystem_v1"}
		if m[6] >= 0 {
			c.arg = strings.TrimFunc(line[m[6]:m[7]], isSpace)
		}
		switch line[m[4]:m[5]] {
		case "rb":
			c.kind = Ruby
		case "em":
			c.kind = Emphasis
		case "tcy":
			c.kind = TCY
		}
		candidates = append(candidates, c)
	}
	for _, m := range align.FindAllStringIndex(line, -1) {
		candidates = append(candidates, candidate{start: m[0], end: m[1], content: m[1], limit: m[1], kind: Align})
	}
	for _, m := range ruby.FindAllStringSubmatchIndex(line, -1) {
		group := 2
		if m[group] < 0 {
			group = 6
		}
		candidates = append(candidates, candidate{
			start: m[0], end: m[1], content: m[group], limit: m[group+1],
			kind: Ruby, syntax: "legacy", arg: line[m[group+2]:m[group+3]],
		})
	}
	for _, m := range aozora.FindAllStringIndex(line, -1) {
		candidates = append(candidates, candidate{start: m[0], end: m[1], content: m[0] + len("［＃"), limit: m[1] - len("］"), kind: Note})
	}
	for _, m := range emphasis.FindAllStringSubmatchIndex(line, -1) {
		candidates = append(candidates, candidate{
			start: m[0], end: m[1], content: m[2], limit: m[3], kind: Emphasis, syntax: "legacy",
		})
	}
	for _, m := range image.FindAllStringIndex(line, -1) {
		candidates = append(candidates, candidate{start: m[0], end: m[1]})
	}
	for _, m := range bold.FindAllStringSubmatchIndex(line, -1) {
		candidates = append(candidates, candidate{
			start: m[0], end: m[1], content: m[2], limit: m[3], kind: Bold,
		})
	}
	for _, m := range footnoteRef.FindAllStringSubmatchIndex(line, -1) {
		// Skip the leading [^id]: header of a footnote definition line.
		if isFootnoteDefPrefixAt(line, m[0], m[1]) {
			continue
		}
		candidates = append(candidates, candidate{
			start: m[0], end: m[1], content: m[2], limit: m[3], kind: FootnoteRef,
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.start != b.start {
			return a.start < b.start
		}
		return a.end > b.end
	})

	code := codeSpans(line)
	picked := make([]candidate, 0, len(candidates)+len(code))
	end, codeIndex := 0, 0
	for _, c := range candidates {
		for codeIndex < len(code) && code[codeIndex][1] <= c.start {
			picked = append(picked, codeCandidate(line, code[codeIndex]))
			codeIndex++
		}
		if c.start < end || codeIndex < len(code) && code[codeIndex][0] < c.end {
			continue
		}
		end = c.end
		picked = append(picked, c)
	}
	for _, span := range code[codeIndex:] {
		picked = append(picked, codeCandidate(line, span))
	}
	return picked
}

// ImageSpan is an image notation, ![alt](src), in byte offsets of its line.
type ImageSpan struct {
	From, To int
	Src, Alt string
}

var imageParts = regexp.MustCompile(`!\[([^\[\]\n]*)\]\(([^()\s]+)(?:\s+"[^"\n]*")?\)`)

// Images finds a line's image notations outside inline code. Then's editor
// keeps them as typed and shows the picture on hover.
func Images(line string) []ImageSpan {
	if !strings.Contains(line, "![") {
		return nil
	}
	code := codeSpans(line)
	var spans []ImageSpan
	for _, m := range imageParts.FindAllStringSubmatchIndex(line, -1) {
		inside := false
		for _, span := range code {
			if m[0] < span[1] && span[0] < m[1] {
				inside = true
			}
		}
		if !inside {
			spans = append(spans, ImageSpan{m[0], m[1], line[m[4]:m[5]], line[m[2]:m[3]]})
		}
	}
	return spans
}

func (c candidate) displayOnly() bool {
	return c.kind == Bold || c.kind == Code || c.kind == Note || c.kind == Align || c.kind == FootnoteRef
}

// codeCandidate is an inline code span; its text is between the backtick runs.
func codeCandidate(line string, span [2]int) candidate {
	width := 0
	for width < span[1]-span[0] && line[span[0]+width] == '`' {
		width++
	}
	return candidate{start: span[0], end: span[1], content: span[0] + width, limit: span[1] - width, kind: Code}
}

func units(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}

func (c candidate) mark(line string, start int) Mark {
	m := Mark{
		Kind: c.kind, Syntax: c.syntax, Content: line[c.content:c.limit],
		FullRange:    Range{start, units(line[c.start:c.end])},
		ContentRange: Range{start + units(line[c.start:c.content]), units(line[c.content:c.limit])},
	}
	switch c.kind {
	case Ruby:
		m.Reading, m.RubyMode = c.arg, "group"
		if c.syntax == "layoutsystem_v1" {
			readings := strings.FieldsFunc(c.arg, isSpace)
			if len(readings) > 1 && len(readings) == utf8.RuneCountInString(m.Content) {
				m.RubyMode = "mono"
				offset := m.ContentRange.Offset
				for _, r := range m.Content {
					n := utf16.RuneLen(r)
					m.RubyItems = append(m.RubyItems, RubyItem{string(r), readings[len(m.RubyItems)], Range{offset, n}})
					offset += n
				}
			}
		}
	case Emphasis:
		m.Style = "auto"
		if c.arg == "goma" || c.arg == "dot" {
			m.Style = c.arg
		}
	}
	return m
}

func codeSpans(line string) [][2]int {
	runs := backtick.FindAllStringIndex(line, -1)
	if len(runs) < 2 {
		return nil
	}
	next := make([]int, len(runs))
	last := make(map[int]int)
	for i := len(runs) - 1; i >= 0; i-- {
		width := runs[i][1] - runs[i][0]
		next[i] = last[width]
		last[width] = i
	}
	var spans [][2]int
	for i := 0; i < len(runs); i++ {
		if j := next[i]; j > i {
			spans = append(spans, [2]int{runs[i][0], runs[j][1]})
			i = j
		}
	}
	return spans
}
