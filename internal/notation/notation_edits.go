package notation

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Then's context menu and palette notations (selectionEdits.ts): ルビ,
// 縦中横, 記法をクリア and 文章方向. Offsets count runes.

// jsSpace is JavaScript's \s, which also takes the ideographic space.
const jsSpace = `[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

var (
	argumentBreaks = regexp.MustCompile(`[\r\n\])]`)
	jsSpaces       = regexp.MustCompile(jsSpace + `+`)
	jsSpacesEnd    = regexp.MustCompile(jsSpace + `+$`)
)

func jsTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return IsJSSpace(r) })
}

// SanitizeArgument is Then's sanitizeNotationArgument: line breaks, "]"
// and ")" become spaces, runs of space one, and the ends are trimmed.
func SanitizeArgument(value string) string {
	return jsTrim(jsSpaces.ReplaceAllString(argumentBreaks.ReplaceAllString(value, " "), " "))
}

var (
	tcyCloser    = regexp.MustCompile(`^\(tcy[^)]*\)\]`)
	tcyWhole     = regexp.MustCompile(`^\[([^\[\]]+)\(tcy[^)]*\)\]$`)
	rubyCloser   = regexp.MustCompile(`^\(rb,([^)]*)\)\]`)
	rubyWhole    = regexp.MustCompile(`^\[([^\[\]]+)\(rb,([^)]*)\)\]$`)
	rubyMark     = regexp.MustCompile(`^《([^《》]+)》`)
	barRubyWhole = regexp.MustCompile(`^｜([^《》｜]+)《([^《》]+)》$`)
	kanjiWhole   = regexp.MustCompile(`^([一-龠々〆ヶ]+)《([^《》]+)》$`)
	rubyBase     = regexp.MustCompile(`^[一-龠々〆ヶ]+$`)
)

// ToggleTcy is Then's toggleTcySelection (縦中横): it adds [本文(tcy)], or
// removes it when the range is its body or the whole notation. false means
// an empty or multi-line range.
func ToggleTcy(text string, from, to int) (Edit, bool) {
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
	if from > 0 && r[from-1] == '[' && !strings.ContainsAny(inner, "[]") {
		if closer := tcyCloser.FindString(string(r[to:])); closer != "" {
			return collapsed(from-1, to+utf8.RuneCountInString(closer), inner, from-1+n), true
		}
	}
	if m := tcyWhole.FindStringSubmatch(inner); m != nil {
		return collapsed(from, to, m[1], from+utf8.RuneCountInString(m[1])), true
	}
	insert := "[" + inner + "(tcy)]"
	return collapsed(from, to, insert, from+utf8.RuneCountInString(insert)), true
}

// RubyForm is how a ruby is written.
type RubyForm string

const (
	RubyThen  RubyForm = "then"  // [本文(rb,読み)]
	RubyBar   RubyForm = "bar"   // ｜本文《読み》
	RubyKanji RubyForm = "kanji" // 漢字《読み》
)

// RubyAt is a ruby already in the text: its whole notation From..To.
type RubyAt struct {
	From, To      int
	Form          RubyForm
	Base, Reading string
}

// FindRuby is Then's findRubyAtSelection: the ruby whose body or whole
// notation the range is.
func FindRuby(text string, from, to int) (RubyAt, bool) {
	r := []rune(text)
	from, to = ordered(r, from, to)
	inner := string(r[from:to])
	before := ""
	if from > 0 {
		before = string(r[from-1])
	}
	after := string(r[to:])
	if m := rubyCloser.FindStringSubmatch(after); before == "[" && m != nil && !strings.ContainsAny(inner, "[]") {
		return RubyAt{from - 1, to + utf8.RuneCountInString(m[0]), RubyThen, inner, m[1]}, true
	}
	if m := rubyWhole.FindStringSubmatch(inner); m != nil {
		return RubyAt{from, to, RubyThen, m[1], m[2]}, true
	}
	// 《《…》》 is 圏点, so only a 《 not followed by another one is a ruby.
	if m := rubyMark.FindStringSubmatch(after); m != nil && !strings.ContainsAny(inner, "《》｜") {
		if before == "｜" {
			return RubyAt{from - 1, to + utf8.RuneCountInString(m[0]), RubyBar, inner, m[1]}, true
		}
		if rubyBase.MatchString(inner) && !rubyBase.MatchString(before) {
			return RubyAt{from, to + utf8.RuneCountInString(m[0]), RubyKanji, inner, m[1]}, true
		}
	}
	if m := barRubyWhole.FindStringSubmatch(inner); m != nil {
		return RubyAt{from, to, RubyBar, m[1], m[2]}, true
	}
	if m := kanjiWhole.FindStringSubmatch(inner); m != nil && !rubyBase.MatchString(before) {
		return RubyAt{from, to, RubyKanji, m[1], m[2]}, true
	}
	return RubyAt{}, false
}

var aozoraReadingMarks = regexp.MustCompile(`[《》]`)

// ApplyRuby is Then's applyRubyToSelection: a ruby already there keeps its
// form and takes the new reading; otherwise the range becomes
// [本文(rb,読み)]. reading is SanitizeArgument's.
func ApplyRuby(text string, from, to int, reading string) Edit {
	r := []rune(text)
	from, to = ordered(r, from, to)
	base := string(r[from:to])
	insert := "[" + base + "(rb," + reading + ")]"
	if found, ok := FindRuby(text, from, to); ok {
		from, to, base = found.From, found.To, found.Base
		insert = "[" + base + "(rb," + reading + ")]"
		if found.Form != RubyThen {
			aozora := jsTrim(jsSpaces.ReplaceAllString(aozoraReadingMarks.ReplaceAllString(reading, " "), " "))
			bar := ""
			if found.Form == RubyBar {
				bar = "｜"
			}
			insert = bar + base + "《" + aozora + "》"
		}
	}
	return collapsed(from, to, insert, from+utf8.RuneCountInString(insert))
}

// lineSpan is the lines a range touches, as Then's line commands take
// them: start..end without the final break, a range ending just after a
// break leaving the next line alone.
func lineSpan(r []rune, from, to int) (int, int) {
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
	return start, end
}

var (
	alignMarker   = regexp.MustCompile(`\[\(al:(?:start|center|end)\)\]`)
	legacyMarker  = regexp.MustCompile(`^(?:［＃地付き］|>>` + jsSpace + `*)`)
	leadingArrows = regexp.MustCompile(`^>>` + jsSpace + `*`)
)

// ApplyDirection is Then's applyDirectionToSelection (文章方向): every line
// the range touches loses its alignment markers and ends in
// [(al:direction)]. direction is start, center or end.
func ApplyDirection(text string, from, to int, direction string) Edit {
	r := []rune(text)
	from, to = ordered(r, from, to)
	start, end := lineSpan(r, from, to)
	lines := strings.Split(string(r[start:end]), "\n")
	for i, line := range lines {
		// Then strips 地付き first, then a leading >>, each once.
		line = alignMarker.ReplaceAllString(line, "")
		line = strings.TrimPrefix(line, "［＃地付き］")
		line = line[len(leadingArrows.FindString(line)):]
		lines[i] = line + "[(al:" + direction + ")]"
	}
	insert := strings.Join(lines, "\n")
	return collapsed(start, end, insert, start+utf8.RuneCountInString(insert))
}

var (
	clearLayout = regexp.MustCompile(`\[([^\[\]\n]*?)` + jsSpace + `*\((rb|em|tcy)(?:,([^)]*))?\)\]`)
	clearBar    = regexp.MustCompile(`｜([^《》｜]+)《([^《》]+)》`)
	clearKanji  = regexp.MustCompile(`([一-龠々〆ヶ]+)《([^《》]+)》`)
	clearEm     = regexp.MustCompile(`《《([^《》]+)》》`)
	clearBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
)

type clearReplacement struct {
	from, to int
	insert   string
}

func clearLine(line string, selFrom, selTo int) (string, bool) {
	var replacements []clearReplacement
	runeAt := func(i int) int { return utf8.RuneCountInString(line[:i]) }
	push := func(from, to int, insert string) {
		if to <= from {
			return
		}
		for _, item := range replacements {
			if from < item.to && to > item.from {
				return
			}
		}
		replacements = append(replacements, clearReplacement{from, to, insert})
	}
	touches := func(from, to int) bool {
		if selFrom == selTo {
			return from <= selFrom && selFrom <= to
		}
		return from < selTo && to > selFrom
	}
	scan := func(re *regexp.Regexp, insert func(m []int) string) {
		for _, m := range re.FindAllStringSubmatchIndex(line, -1) {
			from, to := runeAt(m[0]), runeAt(m[1])
			if touches(from, to) {
				push(from, to, insert(m))
			}
		}
	}
	group1 := func(m []int) string { return line[m[2]:m[3]] }
	scan(clearLayout, func(m []int) string { return jsSpacesEnd.ReplaceAllString(group1(m), "") })
	scan(clearBar, group1)
	scan(clearKanji, group1)
	scan(clearEm, group1)
	scan(clearBold, group1)
	for _, m := range alignMarker.FindAllStringIndex(line, -1) {
		push(runeAt(m[0]), runeAt(m[1]), "")
	}
	// 地付き written the old way (a leading ［＃地付き］ or >>) is a line
	// command too.
	if m := legacyMarker.FindStringIndex(line); m != nil {
		push(0, runeAt(m[1]), "")
	}
	// Notation-like text in inline code is literal.
	units := utf16.Encode([]rune(line))
	runeOfUnit := func(u int) int { return len(utf16.Decode(units[:min(u, len(units))])) }
	var code [][2]int
	for _, mark := range Display(line) {
		if mark.Kind == Code {
			code = append(code, [2]int{runeOfUnit(mark.FullRange.Offset), runeOfUnit(mark.FullRange.Offset + mark.FullRange.Length)})
		}
	}
	replacements = slices.DeleteFunc(replacements, func(item clearReplacement) bool {
		return slices.ContainsFunc(code, func(span [2]int) bool { return item.from < span[1] && span[0] < item.to })
	})
	if len(replacements) == 0 {
		return line, false
	}
	slices.SortFunc(replacements, func(a, b clearReplacement) int { return b.from - a.from })
	r := []rune(line)
	for _, item := range replacements {
		r = slices.Concat(r[:item.from], []rune(item.insert), r[item.to:])
	}
	return string(r), true
}

// ClearNotation is Then's clearNotationFromSelection (記法をクリア): on every
// line the range touches, the ruby, 圏点, 縦中横 and bold it touches lose
// their markup and the line its alignment. Code and comment lines stay.
// false means nothing was there to clear.
func ClearNotation(text string, from, to int) (Edit, bool) {
	r := []rune(text)
	from, to = ordered(r, from, to)
	start, end := lineSpan(r, from, to)
	all := strings.Split(text, "\n")
	hints := make([]BlockHint, len(all))
	for i, line := range all {
		hints[i] = Hint(line)
	}
	roles := Roles(hints)
	first := strings.Count(string(r[:start]), "\n")
	lines := strings.Split(string(r[start:end]), "\n")
	offset, changed := start, false
	for i, line := range lines {
		lineStart := offset
		n := utf8.RuneCountInString(line)
		offset += n + 1
		if roles[first+i] != TextRole {
			continue
		}
		localFrom := max(0, min(n, from-lineStart))
		localTo := localFrom
		if from != to {
			localTo = max(0, min(n, to-lineStart))
		}
		next, ok := clearLine(line, localFrom, localTo)
		lines[i], changed = next, changed || ok
	}
	insert := strings.Join(lines, "\n")
	return collapsed(start, end, insert, min(start+utf8.RuneCountInString(insert), from)), changed
}
