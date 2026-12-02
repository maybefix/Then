package vertical

import (
	"regexp"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/notation"
)

// TableRow is a line of a Markdown table as Then 6b8766b's editor sets it
// (markdownTables.ts, pushTableRowDecos and the pm-table-* rules): every row of
// one table shares its column tracks, the pipes and the padding around a
// cell take no visible space, the header is bold on a tinted ground and the
// rule line under it has no height. Lengths are in full-width cells.
type TableRow struct {
	Kind    string    // "header", "rule" or "body"
	Tracks  []float32 // where each column starts, then where the table ends
	bands   [][]tableFragment
	cells   [][2]int // Markdown cell ranges, including padding
	trimmed [][2]int
	rule    int // source line of the rule
}

// A fragment's first and last slots address the start and end of the text on
// this visual line. Padded gaps and continuations of shorter cells are not
// source text. A missing cell has a track and a caret but no source range.
type tableFragment struct {
	first, last int
	missing     bool
}

type tableLine struct {
	row        TableRow
	cells      [][2]int // rune ranges of the cells, without Markdown padding
	alignments []byte   // 's', 'c' or 'e' per column
}

var tableRule = regexp.MustCompile(`^:?-{3,}:?$`)

const (
	tablePadding   = .25 // em on each side of a cell
	tableTrackSlop = .25 // Tauri's extra em per track
	tableMinColumn = 2   // em
	tableMaxColumn = 24  // em
)

// splitTableRow is Tauri's splitTableRow in runes: cells between unescaped
// pipes, without an outer pipe at either end.
func splitTableRow(source []rune) [][2]int {
	var pipes []int
	for i, r := range source {
		if r != '|' {
			continue
		}
		slashes := 0
		for j := i - 1; j >= 0 && source[j] == '\\'; j-- {
			slashes++
		}
		if slashes%2 == 0 {
			pipes = append(pipes, i)
		}
	}
	if len(pipes) == 0 {
		return nil
	}
	from, to := 0, len(source)
	if strings.TrimSpace(string(source[:pipes[0]])) == "" {
		from = pipes[0] + 1
		pipes = pipes[1:]
	}
	if len(pipes) > 0 && strings.TrimSpace(string(source[pipes[len(pipes)-1]+1:])) == "" {
		to = pipes[len(pipes)-1]
		pipes = pipes[:len(pipes)-1]
	}
	var cells [][2]int
	for _, end := range append(pipes, to) {
		cells = append(cells, [2]int{from, end})
		from = end + 1
	}
	return cells
}

func isRuleCandidate(source string) bool {
	if !strings.Contains(source, "|") || !strings.Contains(source, "---") {
		return false
	}
	for _, r := range source {
		if !strings.ContainsRune(" \t|:-", r) {
			return false
		}
	}
	return true
}

func tableExtent(text []rune) float32 {
	extent := float32(0)
	for _, r := range text {
		if r >= ' ' && r <= '~' || r >= '｡' && r <= 'ﾟ' {
			extent += .7
		} else {
			extent++
		}
	}
	return extent
}

func trimCell(source []rune, cell [2]int) [2]int {
	for cell[0] < cell[1] && (source[cell[0]] == ' ' || source[cell[0]] == '\t') {
		cell[0]++
	}
	for cell[1] > cell[0] && (source[cell[1]-1] == ' ' || source[cell[1]-1] == '\t') {
		cell[1]--
	}
	return cell
}

// findTables is Tauri's markdownTableRows: a header line with a pipe right
// above a rule line, then the body lines that still split into cells. Code
// and comment lines and lines indented as code are never tables.
func findTables(lines [][]rune, roles []notation.Role, unit, room float32) map[int]*tableLine {
	tables := make(map[int]*tableLine)
	indented := func(line []rune) bool {
		return strings.HasPrefix(string(line), "    ") || strings.HasPrefix(string(line), "\t")
	}
	for i := 0; i+1 < len(lines); i++ {
		source := lines[i]
		if !strings.ContainsRune(string(source), '|') || !isRuleCandidate(string(lines[i+1])) ||
			roles[i] != 0 || roles[i+1] != 0 || indented(source) {
			continue
		}
		header, rule := splitTableRow(source), splitTableRow(lines[i+1])
		if header == nil || rule == nil || len(header) != len(rule) {
			continue
		}
		valid := true
		alignments := make([]byte, len(rule))
		for c, cell := range rule {
			marker := strings.TrimSpace(string(lines[i+1][cell[0]:cell[1]]))
			if !tableRule.MatchString(marker) {
				valid = false
				break
			}
			alignments[c] = 's'
			if strings.HasSuffix(marker, ":") {
				alignments[c] = 'e'
				if strings.HasPrefix(marker, ":") {
					alignments[c] = 'c'
				}
			}
		}
		if !valid {
			continue
		}
		start := i
		tables[i] = &tableLine{row: TableRow{Kind: "header", rule: start + 1}, cells: header, alignments: alignments}
		i++
		tables[i] = &tableLine{row: TableRow{Kind: "rule", rule: start + 1}, cells: rule, alignments: alignments}
		for i+1 < len(lines) && roles[i+1] == 0 && !indented(lines[i+1]) {
			cells := splitTableRow(lines[i+1])
			if cells == nil {
				break
			}
			i++
			tables[i] = &tableLine{row: TableRow{Kind: "body", rule: start + 1}, cells: cells, alignments: alignments}
		}
		// One set of column extents for the whole table.
		var widths []float32
		for line := start; line <= i; line++ {
			t := tables[line]
			for len(widths) < len(t.cells) {
				widths = append(widths, tableMinColumn)
			}
			if t.row.Kind == "rule" {
				continue
			}
			for c, cell := range t.cells {
				cell = trimCell(lines[line], cell)
				widths[c] = max(widths[c], min(tableMaxColumn, tableExtent(lines[line][cell[0]:cell[1]])))
			}
		}
		tracks := make([]float32, len(widths)+1)
		for c, width := range widths {
			tracks[c+1] = tracks[c] + (width+2*tablePadding+tableTrackSlop)/unit
		}
		// A table wider than the measure shares the measure out instead.
		if extent := tracks[len(tracks)-1]; extent > room && extent > 0 {
			for c := range tracks {
				tracks[c] *= room / extent
			}
		}
		for line := start; line <= i; line++ {
			tables[line].row.Tracks = tracks
			for len(tables[line].alignments) < len(widths) {
				tables[line].alignments = append(tables[line].alignments, 's')
			}
		}
	}
	return tables
}

// layoutTable wraps each track independently and combines the resulting
// fragments by visual line. Each glyph keeps its original paragraph offsets.
func layoutTable(raw lineLayout, t *tableLine, source []rune, unit float32) lineLayout {
	row := &t.row
	row.cells = t.cells
	if t.row.Kind == "rule" {
		return lineLayout{columns: []span{{}}}
	}
	row.trimmed = make([][2]int, len(t.cells))
	type track struct {
		content []Cell
		wraps   []span
		end     int
	}
	tracks := make([]track, len(row.Tracks)-1)
	height := 1
	pad := tablePadding / unit
	for c, cell := range t.cells {
		cell = trimCell(source, cell)
		row.trimmed[c] = cell
		first := sort.Search(len(raw.cells), func(i int) bool { return raw.cells[i].Start >= cell[0] })
		last := sort.Search(len(raw.cells), func(i int) bool { return raw.cells[i].Start >= cell[1] })
		content := raw.cells[first:last]
		room := row.Tracks[c+1] - row.Tracks[c] - 2*pad
		wraps := wrap(content, room, room, false)
		tracks[c] = track{content, wraps, cell[1]}
		height = max(height, len(wraps))
	}
	var layout lineLayout
	row.bands = make([][]tableFragment, height)
	for band := range row.bands {
		first, at := len(layout.cells), float32(0)
		spacer := func(width float32, index int) {
			layout.cells = append(layout.cells, Cell{Start: index, End: index, Width: max(0, width), Spacer: true})
		}
		for c, track := range tracks {
			start, end := row.Tracks[c], row.Tracks[c+1]
			margin := min(pad, (end-start)/4)
			var cells []Cell
			index := track.end
			missing := c >= len(t.cells)
			if missing {
				index = len(source)
			} else if band < len(track.wraps) {
				part := track.wraps[band]
				cells = track.content[part.start:part.end]
				if len(cells) > 0 {
					index = cells[len(cells)-1].End
				}
			}
			width := float32(0)
			for _, cell := range cells {
				width += cell.Advance()
			}
			slack := max(0, end-start-2*margin-width)
			x := start + margin
			if len(cells) > 0 {
				switch t.alignments[c] {
				case 'c':
					x += slack / 2
				case 'e':
					x += slack
				}
			}
			spacer(x-at, index)
			fragment := tableFragment{first: len(layout.cells) - first, missing: missing}
			for _, cell := range cells {
				if row.Kind == "header" {
					cell.Decoration = bolded
				}
				// An indivisible glyph may exceed a very narrow track. Keep
				// the next track's origin stable even in that case.
				cell.Pad = min(cell.Pad, max(0, end-margin-x)-cell.Glyph())
				layout.cells = append(layout.cells, cell)
				x += cell.Advance()
			}
			fragment.last = len(layout.cells) - first
			spacer(0, index)
			row.bands[band] = append(row.bands[band], fragment)
			at = x
		}
		layout.columns = append(layout.columns, span{first, len(layout.cells)})
	}
	return layout
}

func (t *TableRow) sourceColumn(local int) int {
	return min(len(t.cells)-1, sort.Search(len(t.cells), func(i int) bool { return local <= t.cells[i][1] }))
}

func (t *TableRow) hit(band int, cells []Cell, point float32) int {
	track := sort.Search(len(t.Tracks)-1, func(i int) bool { return point < t.Tracks[i+1] })
	fragment := t.bands[band][min(track, len(t.Tracks)-2)]
	at := float32(0)
	for _, cell := range cells[:fragment.first] {
		at += cell.Advance()
	}
	for i := fragment.first; i < fragment.last; i++ {
		width := cells[i].Advance()
		if point < at+width/2 {
			return i
		}
		at += width
	}
	return fragment.last
}

func (t *TableRow) locate(p lineLayout, local, missing int, upstream, nearest bool) (band, slot int) {
	if t.Kind == "rule" {
		return 0, 0
	}
	if missing > len(t.cells) && missing < len(t.Tracks) {
		return 0, t.bands[0][missing-1].first
	}
	c := t.sourceColumn(local)
	cell := t.trimmed[c]
	local = max(cell[0], min(local, cell[1]))
	for i, fragments := range t.bands {
		f := fragments[c]
		cells := p.cells[p.columns[i].start:p.columns[i].end]
		end := cells[f.last].Start
		if local > end || local == end && !upstream && end < cell[1] {
			continue
		}
		slot := f.first + sort.Search(f.last-f.first, func(j int) bool { return cells[f.first+j].End > local })
		if nearest && slot < f.last && local-cells[slot].Start > cells[slot].End-local {
			slot++
		}
		return i, slot
	}
	// A grapheme may straddle a pipe or the Markdown padding.
	return 0, t.bands[0][c].last
}

// EmptyTableEdit describes the source range and any Markdown delimiters
// needed for the first input into an empty table cell.
func (l *Layout) EmptyTableEdit(text ui.TextSnapshot, pos Position) (from, to int, prefix, suffix string) {
	line := text.LineAt(pos.Index)
	t := l.paragraphs[line].table
	if t != nil && t.Kind != "rule" {
		a, z := text.LineRange(line)
		if pos.TableColumn > len(t.cells) && pos.TableColumn < len(t.Tracks) && pos.Index == z {
			n := pos.TableColumn - 1 - len(t.cells)
			if t.cells[len(t.cells)-1][1] == z-a {
				n++
			}
			return z, z, strings.Repeat("|", n), "|"
		}
		c := t.sourceColumn(pos.Index - a)
		if cell := t.trimmed[c]; cell[0] == cell[1] && a+cell[0] == pos.Index {
			return a + t.cells[c][0], a + t.cells[c][1], "", ""
		}
	}
	return pos.Index, pos.Index, "", ""
}

// TableColumnAt returns the source column and the range of its alignment
// marker, if the current table column has a corresponding rule cell.
func (l *Layout) TableColumnAt(text ui.TextSnapshot, pos Position) (column, from, to int, ok bool) {
	line := text.LineAt(pos.Index)
	t := l.paragraphs[line].table
	if t == nil {
		return 0, 0, 0, false
	}
	start, _ := text.LineRange(line)
	column = t.sourceColumn(pos.Index - start)
	if pos.TableColumn > len(t.cells) && pos.TableColumn < len(t.Tracks) {
		column = pos.TableColumn - 1
	}
	rule := l.paragraphs[t.rule].table
	if column >= len(rule.cells) {
		return column, 0, 0, false
	}
	start, _ = text.LineRange(t.rule)
	cell := trimCell([]rune(text.Line(t.rule)), rule.cells[column])
	return column, start + cell[0], start + cell[1], true
}

// applyTables marks the table rows of the document. It runs only while a
// line could be a table rule, or a table was found before.
func (l *Layout) applyTables(text ui.TextSnapshot) bool {
	candidates := false
	for i := range l.paragraphs {
		if l.paragraphs[i].ruleCandidate {
			candidates = true
			break
		}
	}
	if !candidates && !l.hadTables {
		return false
	}
	unit := float32(1.05)
	if l.horizontal || l.Manuscript {
		unit = 1
	}
	var tables map[int]*tableLine
	lines := make([][]rune, len(l.paragraphs))
	if candidates {
		roles := make([]notation.Role, len(l.paragraphs))
		for i, p := range l.paragraphs {
			roles[i] = p.role
			if p.hint.SlashComment() {
				roles[i] = notation.CommentRole
			}
		}
		for i := range lines {
			lines[i] = []rune(text.Line(i))
		}
		tables = findTables(lines, roles, unit, l.rows[0])
	}
	l.hadTables = len(tables) > 0
	changed := false
	for i := range l.paragraphs {
		p := &l.paragraphs[i]
		t := tables[i]
		if t == nil {
			if p.table != nil {
				p.table = nil
				l.rebuildLine(text, i)
				changed = true
			}
			continue
		}
		formatted := layoutTable(p.raw, t, lines[i], unit)
		p.formatted = &formatted
		row := t.row
		p.table = &row
		changed = true
	}
	return changed
}

func (l *Layout) rebuildLine(text ui.TextSnapshot, i int) {
	old := l.paragraphs[i]
	p := l.lay(text.Line(i))
	p.literal, p.role = old.literal, old.role
	l.paragraphs[i] = p
}
