package vertical

import (
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"thennative/internal/notation"
)

// Decoration is allocated only for cells with visible notation.
type Decoration struct {
	Ruby      *Ruby
	RubyIndex int
	Emphasis  string
	TCY       bool
	Bold      bool
	Code      bool // inline code: a code face on a tinted ground
	Note      bool // the text of an Aozora note, coloured
}

// Ruby is shared by the cells of a reading. Decoration.RubyIndex records
// which base cell is drawn, including for readings across columns.
type Ruby struct {
	Reading []string
	Cells   int
}

var removeVariation = strings.NewReplacer("\uFE0E", "", "\uFE0F", "")
var (
	combined = &Decoration{TCY: true}
	bolded   = &Decoration{Bold: true}
	coded    = &Decoration{Code: true}
	noted    = &Decoration{Note: true}
)

func decorate(text string, raw []Cell, runeCount int, horizontal bool) []Cell {
	if strings.HasPrefix(strings.TrimLeft(text, " \t　"), "//") {
		return nil
	}
	marks := notation.Display(text)
	if len(marks) == 0 {
		return nil
	}
	units := make([]int, 1, runeCount+1)
	for _, r := range text {
		units = append(units, units[len(units)-1]+utf16.RuneLen(r))
	}
	var out []Cell
	pos, carry := 0, -1
	for _, mark := range marks {
		first, end, fullOK := cellRange(raw, units, mark.FullRange)
		start, stop, contentOK := cellRange(raw, units, mark.ContentRange)
		if !fullOK || first < pos {
			continue
		}
		// Alignment commands, ［＃地付き］ and empty spans show nothing; their
		// source joins the cell before (or the next one).
		hidden := mark.Kind == notation.Align || mark.Kind == notation.Note && mark.Content == "地付き"
		if hidden || !contentOK || start == stop {
			if !hidden && mark.Kind != notation.Code {
				continue
			}
			out = append(out, raw[pos:first]...)
			if len(out) > 0 {
				out[len(out)-1].End = raw[end-1].End
			} else if end < len(raw) {
				carry = raw[first].Start
			}
			pos = end
			continue
		}
		out = append(out, raw[pos:first]...)
		written := len(out)
		upright := mark.Content
		if mark.Kind == notation.TCY {
			upright = removeVariation.Replace(upright)
		}
		if mark.Kind == notation.TCY && !horizontal && utf8.RuneCountInString(upright) <= 4 {
			out = append(out, Cell{Text: upright, Decoration: combined})
		} else {
			out = append(out, raw[start:stop]...)
			cells := out[written:]
			switch mark.Kind {
			case notation.Ruby:
				setRuby(cells, mark, units)
			case notation.Bold, notation.Code, notation.Note:
				style := map[notation.Kind]*Decoration{notation.Bold: bolded, notation.Code: coded, notation.Note: noted}[mark.Kind]
				for i := range cells {
					cells[i].Decoration = style
				}
			case notation.Emphasis:
				style := &Decoration{Emphasis: mark.Style}
				for i := range cells {
					cells[i].Decoration = style
				}
			}
		}
		// The first and last displayed cells still cover the source syntax.
		out[written].Start = raw[first].Start
		out[len(out)-1].End = raw[end-1].End
		pos = end
	}
	if pos == 0 {
		return nil
	}
	out = append(out, raw[pos:]...)
	if carry >= 0 && len(out) > 0 {
		out[0].Start = carry
	}
	return out
}

func cellRange(cells []Cell, units []int, r notation.Range) (int, int, bool) {
	boundary := func(unit int) (int, bool) {
		index := sort.SearchInts(units, unit)
		if index == len(units)-1 {
			return len(cells), units[index] == unit
		}
		if index >= len(units) || units[index] != unit {
			return 0, false
		}
		i := sort.Search(len(cells), func(i int) bool { return cells[i].Start >= index })
		return i, i < len(cells) && cells[i].Start == index
	}
	a, ok1 := boundary(r.Offset)
	b, ok2 := boundary(r.Offset + r.Length)
	return a, b, ok1 && ok2
}

func setRuby(cells []Cell, mark notation.Mark, units []int) {
	if len(mark.RubyItems) == 0 {
		reading := &Ruby{readingClusters(mark.Reading), len(cells)}
		for i := range cells {
			cells[i].Decoration = &Decoration{Ruby: reading, RubyIndex: i}
		}
		return
	}
	i := 0
	for j := range cells {
		var reading strings.Builder
		for i < len(mark.RubyItems) && mark.RubyItems[i].Range.Offset < units[cells[j].End] {
			reading.WriteString(mark.RubyItems[i].Reading)
			i++
		}
		cells[j].Decoration = &Decoration{Ruby: &Ruby{readingClusters(reading.String()), 1}}
	}
}

func readingClusters(s string) []string {
	var clusters []string
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		clusters = append(clusters, g.Str())
	}
	return clusters
}
