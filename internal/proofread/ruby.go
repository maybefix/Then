package proofread

import (
	"regexp"
	"sort"
	"unicode/utf8"
)

// RubyAnnotation is a single ruby markup span in rune offsets.
type RubyAnnotation struct {
	From     int
	To       int
	BaseFrom int
	BaseTo   int
	Base     string
	Reading  string
}

var (
	aozoraDelimitedRe = regexp.MustCompile(`｜([^《｜\n]+)《([^》\n]+)》`)
	aozoraBareRe      = regexp.MustCompile(`([一-龥々ヶヵ]+)《([^》\n]+)》`)
	thenNotationRe    = regexp.MustCompile(`\[([^\[\]\n(]+)\(rb,([^)\n]+)\)\]`)
)

type rubyCapture struct {
	pattern    *regexp.Regexp
	baseOffset int // rune offset from match start to base start
}

var rubyCaptures = []rubyCapture{
	{pattern: aozoraDelimitedRe, baseOffset: 1},
	{pattern: aozoraBareRe, baseOffset: 0},
	{pattern: thenNotationRe, baseOffset: 1},
}

// CollectRubyAnnotations extracts ruby spans in document order, matching Tauri's
// collectRubyAnnotations (earlier start wins, longer span breaks ties, overlaps dropped).
func CollectRubyAnnotations(text string) []RubyAnnotation {
	if text == "" {
		return nil
	}
	byteToRune := buildByteToRune(text)
	var found []RubyAnnotation

	for _, cap := range rubyCaptures {
		matches := cap.pattern.FindAllStringSubmatchIndex(text, -1)
		for _, m := range matches {
			base := text[m[2]:m[3]]
			reading := text[m[4]:m[5]]
			if base == "" || reading == "" {
				continue
			}
			from := byteToRune[m[0]]
			to := byteToRune[m[1]]
			baseFrom := from + cap.baseOffset
			baseTo := baseFrom + utf8.RuneCountInString(base)
			found = append(found, RubyAnnotation{
				From:     from,
				To:       to,
				BaseFrom: baseFrom,
				BaseTo:   baseTo,
				Base:     base,
				Reading:  reading,
			})
		}
	}

	sort.Slice(found, func(i, j int) bool {
		if found[i].From != found[j].From {
			return found[i].From < found[j].From
		}
		return found[i].To > found[j].To
	})

	var annotations []RubyAnnotation
	consumedTo := -1
	for _, a := range found {
		if a.From < consumedTo {
			continue
		}
		annotations = append(annotations, a)
		consumedTo = a.To
	}
	return annotations
}

func buildByteToRune(s string) []int {
	b2r := make([]int, len(s)+1)
	rIdx := 0
	for i := range s {
		b2r[i] = rIdx
		rIdx++
	}
	b2r[len(s)] = rIdx
	return b2r
}
