package notation

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const FootnoteDefKind = "footnoteDef"

var footnoteDefLine = regexp.MustCompile(`^ {0,3}\[\^([^\s\[\]]+)\]:([ \t]*)(.*)$`)

// FootnoteDefMatch is a parsed [^id]: content definition line.
type FootnoteDefMatch struct {
	ID          string
	PrefixBytes int
	PrefixRunes int
	Content     string
}

// FootnoteRefSpan is one [^id] reference within a single source line.
type FootnoteRefSpan struct {
	ID         string
	Start, End int // line-relative rune offsets of [^id]
	ByteStart  int // line-relative byte offsets of [^id]
	ByteEnd    int
}

// FootnoteRefNode is a resolved [^id] reference in the manuscript AST.
type FootnoteRefNode struct {
	ID         string
	Number     int // 1-based auto-numbered by first body appearance
	Line       int // 0-based source line index
	Start, End int // line-relative rune offsets of [^id]
	Occurrence int // 0-based occurrence index for this ID
}

// FootnoteDefNode is a resolved [^id]: content definition in the manuscript AST.
type FootnoteDefNode struct {
	ID          string
	Number      int // 1-based display number (0 if unreferenced)
	Line        int // 0-based source line index
	PrefixRunes int // rune offset within line where content starts
	Content     string
	Duplicate   bool // true if an earlier definition already claimed ID
}

// FootnoteEntry links an identifier with all its body references and its definition.
type FootnoteEntry struct {
	ID     string
	Number int // 1-based if referenced; 0 if unreferenced definition
	Refs   []FootnoteRefNode
	Def    *FootnoteDefNode // primary (first) definition, or nil if undefined
}

// FootnoteIndex is the resolved document-level footnote AST derived from the manuscript.
type FootnoteIndex struct {
	Refs      []FootnoteRefNode
	Defs      []FootnoteDefNode
	ByID      map[string]*FootnoteEntry
	Ordered   []*FootnoteEntry // numbered entries (1..N) followed by unreferenced defs in line order
	DefByLine map[int]*FootnoteDefNode
}

// HasFootnotes reports whether the document contains any footnote references or definitions.
func (idx *FootnoteIndex) HasFootnotes() bool {
	return idx != nil && (len(idx.Refs) > 0 || len(idx.Defs) > 0)
}

// NumberFor returns the 1-based display number for id, or 0 if unreferenced.
func (idx *FootnoteIndex) NumberFor(id string) int {
	if idx == nil || idx.ByID == nil {
		return 0
	}
	if entry := idx.ByID[id]; entry != nil {
		return entry.Number
	}
	return 0
}

func isFootnoteDefPrefixAt(line string, start, end int) bool {
	if start > 3 || end >= len(line) || line[end] != ':' {
		return false
	}
	for i := 0; i < start; i++ {
		if line[i] != ' ' {
			return false
		}
	}
	return true
}

// ParseFootnoteDef recognizes a Markdown footnote definition line (`[^id]: content`).
// Callers must exclude code blocks and comments using BlockRoles / Roles.
func ParseFootnoteDef(line string) (FootnoteDefMatch, bool) {
	if !strings.Contains(line, "[^") {
		return FootnoteDefMatch{}, false
	}
	m := footnoteDefLine.FindStringSubmatchIndex(line)
	if m == nil {
		return FootnoteDefMatch{}, false
	}
	prefixBytes := m[6]
	return FootnoteDefMatch{
		ID:          line[m[2]:m[3]],
		PrefixBytes: prefixBytes,
		PrefixRunes: utf8.RuneCountInString(line[:prefixBytes]),
		Content:     line[m[6]:m[7]],
	}, true
}

// IsFootnoteDefLine reports whether line matches `[^id]: content`.
func IsFootnoteDefLine(line string) bool {
	_, ok := ParseFootnoteDef(line)
	return ok
}

// FootnoteRefsInLine returns all [^id] references on a single line outside inline code
// and excluding a leading footnote definition marker.
func FootnoteRefsInLine(line string) []FootnoteRefSpan {
	if !strings.Contains(line, "[^") {
		return nil
	}
	cands := inlineCandidates(line)
	var refs []FootnoteRefSpan
	bytePos, runePos := 0, 0
	for _, c := range cands {
		if c.kind != FootnoteRef {
			continue
		}
		runePos += utf8.RuneCountInString(line[bytePos:c.start])
		startRune := runePos
		runePos += utf8.RuneCountInString(line[c.start:c.end])
		bytePos = c.end
		refs = append(refs, FootnoteRefSpan{
			ID:        line[c.content:c.limit],
			Start:     startRune,
			End:       runePos,
			ByteStart: c.start,
			ByteEnd:   c.end,
		})
	}
	return refs
}

// BuildFootnoteIndex resolves footnote references and definitions across lineCount
// lines using cached per-line metadata (avoiding re-parsing unchanged lines).
func BuildFootnoteIndex(lineCount int, lineAt func(line int) (def *FootnoteDefMatch, refs []FootnoteRefSpan, ignore bool)) FootnoteIndex {
	var idx FootnoteIndex
	nextNum := 1
	ensure := func(id string) *FootnoteEntry {
		if idx.ByID == nil {
			idx.ByID = make(map[string]*FootnoteEntry)
		}
		entry := idx.ByID[id]
		if entry == nil {
			entry = &FootnoteEntry{ID: id}
			idx.ByID[id] = entry
		}
		return entry
	}
	var unreferenced []*FootnoteEntry

	for line := 0; line < lineCount; line++ {
		def, refs, ignore := lineAt(line)
		if ignore {
			continue
		}
		if def != nil {
			entry := ensure(def.ID)
			node := FootnoteDefNode{
				ID:          def.ID,
				Line:        line,
				PrefixRunes: def.PrefixRunes,
				Content:     def.Content,
			}
			idx.Defs = append(idx.Defs, node)
			_ = entry
			continue
		}
		for _, ref := range refs {
			entry := ensure(ref.ID)
			if entry.Number == 0 {
				entry.Number = nextNum
				nextNum++
				idx.Ordered = append(idx.Ordered, entry)
			}
			node := FootnoteRefNode{
				ID:         ref.ID,
				Number:     entry.Number,
				Line:       line,
				Start:      ref.Start,
				End:        ref.End,
				Occurrence: len(entry.Refs),
			}
			entry.Refs = append(entry.Refs, node)
			idx.Refs = append(idx.Refs, node)
		}
	}

	// Link pointers and propagate resolved numbers after idx.Defs stops growing.
	if len(idx.Defs) > 0 {
		idx.DefByLine = make(map[int]*FootnoteDefNode, len(idx.Defs))
	}
	for i := range idx.Defs {
		d := &idx.Defs[i]
		entry := idx.ByID[d.ID]
		d.Number = entry.Number
		if entry.Def != nil {
			d.Duplicate = true
		} else {
			entry.Def = d
			if entry.Number == 0 {
				unreferenced = append(unreferenced, entry)
			}
		}
		idx.DefByLine[d.Line] = d
	}
	idx.Ordered = append(idx.Ordered, unreferenced...)
	return idx
}

// ParseFootnotes parses a full manuscript string into a resolved FootnoteIndex.
func ParseFootnotes(text string) FootnoteIndex {
	normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(normalized, "\n")
	roles := BlockRoles(lines)
	return BuildFootnoteIndex(len(lines), func(line int) (*FootnoteDefMatch, []FootnoteRefSpan, bool) {
		switch roles[line] {
		case CodeRole, FenceRole, CommentRole, PageBreakRole:
			return nil, nil, true
		case FootnoteDefRole:
			if def, ok := ParseFootnoteDef(lines[line]); ok {
				return &def, nil, false
			}
		}
		return nil, FootnoteRefsInLine(lines[line]), false
	})
}

// NextFootnoteID returns the smallest unused positive integer identifier ("1", "2", ...).
func NextFootnoteID(idx *FootnoteIndex) string {
	for n := 1; ; n++ {
		id := strconv.Itoa(n)
		if idx == nil || idx.ByID == nil || idx.ByID[id] == nil {
			return id
		}
	}
}

// FormatFootnoteRef returns the Markdown reference syntax for id.
func FormatFootnoteRef(id string) string { return "[^" + id + "]" }

// FormatFootnoteDef returns the Markdown definition line syntax for id and content.
func FormatFootnoteDef(id, content string) string { return "[^" + id + "]: " + content }

// IsNumericFootnoteID reports whether id is a canonical positive decimal integer ("1", "2", ...).
func IsNumericFootnoteID(id string) bool {
	if id == "" || id[0] == '0' {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(id)
	return err == nil && n > 0
}

// RenumberFootnotes aligns numeric footnote identifiers ([^1], [^2], ...) with their
// display numbers in body appearance order, and sorts contiguous footnote definitions
// at the end of the manuscript to match display order. Named identifiers (e.g. [^cafe])
// and definitions placed in the middle of the manuscript keep their names and positions.
//
// When force is false (automatic mode), renumbering is skipped if any numeric footnote
// is unpaired (an orphaned numeric definition, an undefined numeric reference, or a
// duplicate numeric definition) so in-progress hand typing or cut-and-paste never
// corrupts footnote bindings.
func RenumberFootnotes(text string, force bool) (result string, mapping map[string]string, changed bool) {
	if !strings.Contains(text, "[^") {
		return text, nil, false
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(normalized, "\n")
	roles := BlockRoles(lines)
	idx := BuildFootnoteIndex(len(lines), func(line int) (*FootnoteDefMatch, []FootnoteRefSpan, bool) {
		switch roles[line] {
		case CodeRole, FenceRole, CommentRole, PageBreakRole:
			return nil, nil, true
		case FootnoteDefRole:
			if def, ok := ParseFootnoteDef(lines[line]); ok {
				return &def, nil, false
			}
		}
		return nil, FootnoteRefsInLine(lines[line]), false
	})
	if !idx.HasFootnotes() {
		return text, nil, false
	}

	if !force {
		for _, def := range idx.Defs {
			if def.Duplicate && IsNumericFootnoteID(def.ID) {
				return text, nil, false
			}
		}
		for _, entry := range idx.Ordered {
			if !IsNumericFootnoteID(entry.ID) {
				continue
			}
			if len(entry.Refs) == 0 || entry.Def == nil {
				return text, nil, false
			}
		}
	}

	// Compute oldID -> newID mapping for numeric IDs.
	maxDisplay := 0
	for _, entry := range idx.Ordered {
		if entry.Number > maxDisplay {
			maxDisplay = entry.Number
		}
	}
	nextOrphan := maxDisplay + 1
	mapping = make(map[string]string)
	newOrder := make(map[string]int, len(idx.Ordered))
	for _, entry := range idx.Ordered {
		newID := entry.ID
		order := entry.Number
		if IsNumericFootnoteID(entry.ID) {
			if entry.Number > 0 {
				newID = strconv.Itoa(entry.Number)
			} else {
				newID = strconv.Itoa(nextOrphan)
				order = nextOrphan
				nextOrphan++
			}
		} else if order == 0 {
			order = nextOrphan
			nextOrphan++
		}
		if newID != entry.ID {
			mapping[entry.ID] = newID
		}
		if _, exists := newOrder[newID]; !exists {
			newOrder[newID] = order
		}
	}

	// Rewrite numeric IDs in body references and definition headers.
	if len(mapping) > 0 {
		for i, line := range lines {
			switch roles[i] {
			case CodeRole, FenceRole, CommentRole, PageBreakRole:
				continue
			case FootnoteDefRole:
				def, ok := ParseFootnoteDef(line)
				if !ok {
					continue
				}
				if newID, ok := mapping[def.ID]; ok {
					pos := strings.Index(line, "[^")
					if pos >= 0 {
						lines[i] = line[:pos+2] + newID + line[pos+2+len(def.ID):]
						changed = true
					}
				}
			default:
				refs := FootnoteRefsInLine(line)
				if len(refs) == 0 {
					continue
				}
				updated := line
				lineChanged := false
				for j := len(refs) - 1; j >= 0; j-- {
					ref := refs[j]
					if newID, ok := mapping[ref.ID]; ok {
						updated = updated[:ref.ByteStart] + "[^" + newID + "]" + updated[ref.ByteEnd:]
						lineChanged = true
					}
				}
				if lineChanged {
					lines[i] = updated
					changed = true
				}
			}
		}
	}

	// Sort contiguous footnote definitions at the end of the manuscript by display order.
	lastNonBlank := len(lines) - 1
	for lastNonBlank >= 0 && strings.TrimSpace(lines[lastNonBlank]) == "" {
		lastNonBlank--
	}
	if lastNonBlank >= 0 && roles[lastNonBlank] == FootnoteDefRole {
		tailFirst := lastNonBlank
		for tailFirst > 0 && roles[tailFirst-1] == FootnoteDefRole {
			tailFirst--
		}
		if tailFirst < lastNonBlank {
			type defLine struct {
				text  string
				order int
				orig  int
			}
			tail := make([]defLine, 0, lastNonBlank-tailFirst+1)
			for i := tailFirst; i <= lastNonBlank; i++ {
				ord := nextOrphan + i
				if def, ok := ParseFootnoteDef(lines[i]); ok {
					if o, exists := newOrder[def.ID]; exists {
						ord = o
					}
				}
				tail = append(tail, defLine{text: lines[i], order: ord, orig: i})
			}
			// Stable insertion sort keeps relative order for equal keys.
			for i := 1; i < len(tail); i++ {
				cur := tail[i]
				j := i - 1
				for j >= 0 && tail[j].order > cur.order {
					tail[j+1] = tail[j]
					j--
				}
				tail[j+1] = cur
			}
			for i, dl := range tail {
				if lines[tailFirst+i] != dl.text {
					lines[tailFirst+i] = dl.text
					changed = true
				}
			}
		}
	}

	if !changed {
		return text, nil, false
	}
	if len(mapping) == 0 {
		mapping = nil
	}
	return strings.Join(lines, "\n"), mapping, true
}
