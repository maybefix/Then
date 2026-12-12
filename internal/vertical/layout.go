// Package vertical computes reusable paragraph layout in logical document order.
package vertical

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/rivo/uniseg"
	"thennative/internal/document"
	"thennative/internal/notation"
)

const (
	noStart = "、。，．､｡,.：；！？:;!?）」』】〕〗〙〛》〉｝］｠”’)]}・ー々〻ゝゞヽヾぁぃぅぇぉっゃゅょゎァィゥェォッャュョヮヵヶ…‥"
	noEnd   = "（「『【〔〖〘〚《〈｛［｟“‘([{"
)

type Cell struct {
	Text       string
	Start, End int // Rune positions relative to the paragraph.
	Decoration *Decoration
	// Width is the cell's advance as a share of a full-width cell; zero is
	// one. Narrow clusters (Latin, digits, half-width spaces) take their own
	// width, as Then's text-orientation: mixed sets them.
	Width float32
	// Spacer cells hold source text that takes Width and shows nothing (a
	// table's pipes and cell padding).
	Spacer bool
	// Pad is space after the glyph (negative tightens): a Latin run on
	// manuscript paper ends on a cell boundary (Then's ms-latin-end margin).
	Pad float32
}

// Advance is the cell's share of a full-width cell.
func (c Cell) Advance() float32 {
	return c.Glyph() + c.Pad
}

// Glyph is the share of the cell the glyph is set in, without Pad.
func (c Cell) Glyph() float32 {
	if c.Width > 0 || c.Spacer {
		return c.Width
	}
	return 1
}

// Narrow reports a cluster Then sets sideways at its own width in vertical
// text (text-orientation: mixed): Latin, Greek, Cyrillic, digits, ASCII
// punctuation and the half-width space. Wide and ambiguous characters keep a
// full cell.
func Narrow(cluster string) bool {
	for _, r := range cluster {
		if r >= 0x2000 || r < 0x20 && r != 0x09 {
			return false
		}
	}
	return cluster != ""
}

type span struct{ start, end int }
type lineLayout struct {
	cells               []Cell
	columns             []span
	hiddenHeadingPrefix int
}

type paragraph struct {
	raw           lineLayout
	formatted     *lineLayout
	headingSource *lineLayout
	runes         int
	heading       int
	hint          notation.BlockHint
	literal       bool
	role          notation.Role // code or an HTML comment, after a rescan
	style         lineStyle
	table         *TableRow
	ruleCandidate bool
	pageBreak     bool
	footnoteDef   *notation.FootnoteDefMatch
	footnoteRefs  []notation.FootnoteRefSpan
}

func (p paragraph) hasFootnote() bool {
	return p.footnoteDef != nil || len(p.footnoteRefs) > 0
}

// lineStyle is how Then's editor sets a paragraph within its line
// (VerticalTextEditor's pushLineDecos and the p.list-line, p.align-*,
// p.jitsuki and p.ks-justify rules). Lengths are in full-width cells.
type lineStyle struct {
	align          byte // 's'tart, 'c'enter or 'e'nd (also >> and ［＃地付き］)
	list           bool
	indent, marker float32 // a list's level indent and marker box
	justify        bool    // paragraphs of 8 characters or more
	prefix         int     // runes of a leading >> hidden when formatted
}

var (
	listMarker   = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])(\s+)`)
	alignCommand = regexp.MustCompile(`\[\(al:(start|center|end)\)\]`)
	jitsukiMark  = regexp.MustCompile(`^>>\s*`)
)

func styleOf(text string, heading int, unit float32) lineStyle {
	var s lineStyle
	if text == "" {
		return s
	}
	if m := alignCommand.FindStringSubmatch(text); m != nil {
		s.align = m[1][0]
	}
	switch m := jitsukiMark.FindString(text); {
	case heading != 0:
	case m != "":
		s.align, s.prefix = 'e', utf8.RuneCountInString(m)
	case strings.HasPrefix(text, "［＃地付き］"):
		s.align = 'e'
	default:
		if m := listMarker.FindStringSubmatch(text); m != nil {
			level := min(6, len(strings.ReplaceAll(m[1], "\t", "  "))/2)
			s.list = true
			s.indent = (.6 + .9*float32(level)) / unit
			s.marker = float32(utf8.RuneCountInString(m[0])) * .5 / unit
		}
	}
	clean := alignCommand.ReplaceAllString(text, "")
	clean = strings.TrimPrefix(clean, "［＃地付き］")
	s.justify = heading == 0 && !s.list && s.align == 0 && utf8.RuneCountInString(clean) >= 8
	return s
}

type Work struct{ Paragraphs, Runes int }

// Each prefix tracks display lines and the heading share of their block size.
// Hundredths of an em keep the index independent of the font size and line height.
type lineMetrics struct {
	count, headings, headingEmHundredths int
	pageBreaks, pageOmitted              int
}

type Layout struct {
	lineRevision            uint64
	paragraphs              []paragraph
	prefix                  []lineMetrics
	rows                    [7]float32 // Full-width cells per line: body, then H1 through H6.
	sourceFirst, sourceLast int        // One-based, inclusive. Zero formats all lines.
	active                  int        // One-based caret line. Zero means no caret line.
	openComments            [2]int     // Zero-based, half-open.
	hints                   int
	horizontal              bool
	// Measure gives a narrow cluster's width as a share of a full-width
	// cell; nil keeps every cell full-width. MeasureKey names the font it
	// measures with, so a new font lays the text out again.
	// HideComments folds comment lines away except the group at the caret.
	HideComments bool
	// HideFootnotes folds footnote definition lines out of the body flow (sidenote mode).
	HideFootnotes   bool
	footnotes       notation.FootnoteIndex
	footnoteNumbers map[string]int
	footnoteLines   int
	openFootnote    int // One-based source line kept open in body while being typed there.
	Measure         func(cluster string) float32
	// MeasureStyled measures narrow cells in a heading or a bold span.
	MeasureStyled func(cluster string, heading int, bold bool) float32
	hadTables     bool
	// Manuscript sets text on Then's manuscript paper (原稿用紙): one em per
	// character with no letter spacing, headings at body size, no
	// justification, Latin runs on whole cells and hanging punctuation. Set
	// it with MeasureKey, so the text is laid out again.
	Manuscript bool
	MeasureKey string
	measured   string
}

var headingEmHundredths = [...]int{100, 155, 138, 122, 112, 106, 100}

func HeadingScale(level int) float32 {
	return float32(headingEmHundredths[level]) / 100
}

func (l *Layout) Configure(rows int, text ui.TextSnapshot) (Work, bool) {
	return l.configure(float32(rows), false, text)
}

func (l *Layout) ConfigureWriting(g Geometry, text ui.TextSnapshot) (Work, bool) {
	_, length := g.inlineArea()
	return l.configure(length/g.Advance(), g.Horizontal, text)
}

func (l *Layout) configure(capacity float32, horizontal bool, text ui.TextSnapshot) (Work, bool) {
	var rows [7]float32
	for level := range rows {
		rows[level] = max(1, capacity/HeadingScale(level))
		if l.Manuscript {
			rows[level] = max(1, capacity)
		}
		if l.Measure == nil {
			rows[level] = float32(int(rows[level]))
		}
	}
	if l.rows == rows && l.horizontal == horizontal && l.measured == l.MeasureKey && len(l.paragraphs) != 0 {
		return Work{}, false
	}
	l.measured = l.MeasureKey
	l.rows = rows
	l.horizontal = horizontal
	return l.Reset(text), true
}

func (l *Layout) Reset(text ui.TextSnapshot) Work {
	for level := range l.rows {
		l.rows[level] = max(1, l.rows[level])
	}
	l.paragraphs = make([]paragraph, text.LineCount())
	l.hints = 0
	l.footnoteLines = 0
	l.footnotes = notation.FootnoteIndex{}
	l.footnoteNumbers = nil
	l.prefix = make([]lineMetrics, text.LineCount()+1)
	l.sourceFirst = min(l.sourceFirst, len(l.paragraphs))
	l.sourceLast = min(l.sourceLast, len(l.paragraphs))
	l.active = min(l.active, len(l.paragraphs))
	l.openFootnote = min(l.openFootnote, len(l.paragraphs))
	return l.rebuild(text, 0, len(l.paragraphs), false, 0, true)
}

func (l *Layout) Update(text ui.TextSnapshot, change document.Change) Work {
	first, oldEnd, newEnd := change.First, change.First+change.Old, change.First+change.New
	rescan := false
	changedAt := len(l.paragraphs)
	lineCountChanged := change.Old != change.New
	hadFootnotes := l.footnoteLines > 0
	if lineCountChanged {
		changedAt = first
		l.lineRevision++
		old := l.paragraphs
		rescan = l.hints != 0
		for _, p := range old[first:oldEnd] {
			if p.hint.Relevant() {
				l.hints--
			}
			if p.hasFootnote() {
				l.footnoteLines--
			}
		}
		l.paragraphs = make([]paragraph, text.LineCount())
		copy(l.paragraphs[:first], old[:first])
		copy(l.paragraphs[newEnd:], old[oldEnd:])
		prefix := make([]lineMetrics, text.LineCount()+1)
		copy(prefix, l.prefix[:first+1])
		l.prefix = prefix
		moveSource := func(line int) int {
			if line > oldEnd {
				return line + change.New - change.Old
			}
			if line > first {
				return min(line, newEnd)
			}
			return line
		}
		l.sourceFirst, l.sourceLast = moveSource(l.sourceFirst), moveSource(l.sourceLast)
		l.active = moveSource(l.active)
		if l.openFootnote > 0 {
			l.openFootnote = moveSource(l.openFootnote)
		}
	}
	return l.rebuild(text, first, newEnd, rescan, changedAt, lineCountChanged && hadFootnotes)
}

func (l *Layout) rebuild(text ui.TextSnapshot, first, end int, rescan bool, changedAt int, footnotesDirty bool) Work {
	work := Work{Paragraphs: end - first}
	if rescan {
		footnotesDirty = true
	}
	for i := first; i < end; i++ {
		before := l.lineMetrics(i)
		old := l.paragraphs[i]
		p := l.lay(text.Line(i))
		p.literal, p.role = old.literal, old.role
		if old.hint != p.hint {
			rescan = true
			if old.hint.Relevant() {
				l.hints--
			}
			if p.hint.Relevant() {
				l.hints++
			}
		}
		if old.hasFootnote() != p.hasFootnote() {
			if old.hasFootnote() {
				l.footnoteLines--
			}
			if p.hasFootnote() {
				l.footnoteLines++
			}
			footnotesDirty = true
		} else if p.hasFootnote() {
			footnotesDirty = true
		}
		l.paragraphs[i] = p
		if before != l.lineMetrics(i) {
			changedAt = min(changedAt, i)
		}
		work.Runes += p.runes
	}
	if rescan {
		var roles []notation.Role
		if l.hints > 0 {
			hints := make([]notation.BlockHint, len(l.paragraphs))
			for i, p := range l.paragraphs {
				hints[i] = p.hint
			}
			roles = notation.Roles(hints)
		}
		for i := range l.paragraphs {
			p := &l.paragraphs[i]
			before := l.lineMetrics(i)
			p.role = 0
			if roles != nil && (!p.hint.SlashComment() || roles[i] == notation.CodeRole) {
				p.role = roles[i]
			}
			p.literal = p.role != notation.TextRole
			if p.hasFootnote() {
				footnotesDirty = true
			}
			if before != l.lineMetrics(i) {
				changedAt = min(changedAt, i)
			}
		}
	}
	if footnotesDirty {
		changedAt = min(changedAt, l.refreshFootnotes(text, first, end))
	}
	if l.openFootnote > 0 {
		if l.openFootnote > len(l.paragraphs) || !l.isFootnoteDef(l.openFootnote-1) {
			changedAt = min(changedAt, max(0, l.openFootnote-1))
			l.openFootnote = 0
		}
	}
	changedAt = min(changedAt, l.updateCommentGroup())
	if l.applyTables(text) {
		changedAt = 0
	}
	l.updatePrefix(changedAt)
	return work
}

func (l *Layout) refreshFootnotes(text ui.TextSnapshot, touchedFirst, touchedEnd int) int {
	changedAt := len(l.paragraphs)
	if l.footnoteLines <= 0 {
		l.footnotes = notation.FootnoteIndex{}
		l.footnoteNumbers = nil
		return changedAt
	}
	oldNums := l.footnoteNumbers
	l.footnotes = notation.BuildFootnoteIndex(len(l.paragraphs), func(line int) (*notation.FootnoteDefMatch, []notation.FootnoteRefSpan, bool) {
		p := &l.paragraphs[line]
		if p.literal || p.hint.SlashComment() || p.pageBreak {
			return nil, nil, true
		}
		return p.footnoteDef, p.footnoteRefs, false
	})
	var newNums map[string]int
	for _, entry := range l.footnotes.Ordered {
		if entry.Number > 0 {
			if newNums == nil {
				newNums = make(map[string]int)
			}
			newNums[entry.ID] = entry.Number
		}
	}
	l.footnoteNumbers = newNums
	for i := range l.paragraphs {
		p := &l.paragraphs[i]
		if !p.hasFootnote() || p.literal || p.hint.SlashComment() {
			continue
		}
		needsRedecorate := false
		if p.footnoteDef != nil {
			id := p.footnoteDef.ID
			if oldNums[id] != newNums[id] || (i >= touchedFirst && i < touchedEnd && newNums[id] != oldNums[id]) {
				needsRedecorate = true
			}
			// A freshly laid out definition line might have had stale/zero number before BuildFootnoteIndex.
			if i >= touchedFirst && i < touchedEnd && newNums[id] > 0 {
				needsRedecorate = true
			}
		}
		for _, ref := range p.footnoteRefs {
			if oldNums[ref.ID] != newNums[ref.ID] || (i >= touchedFirst && i < touchedEnd && newNums[ref.ID] != oldNums[ref.ID]) {
				needsRedecorate = true
				break
			}
			if i >= touchedFirst && i < touchedEnd && newNums[ref.ID] > 0 {
				needsRedecorate = true
				break
			}
		}
		if needsRedecorate {
			before := l.lineMetrics(i)
			l.redecorate(text.Line(i), i)
			if before != l.lineMetrics(i) {
				changedAt = min(changedAt, i)
			}
		}
	}
	return changedAt
}

func (l *Layout) redecorate(text string, index int) {
	p := &l.paragraphs[index]
	source := p.raw.cells
	if p.headingSource != nil {
		source = p.headingSource.cells
	}
	cells := decorate(text, source, p.runes, l.horizontal, l.footnoteNumbers)
	if l.MeasureStyled != nil {
		for i := range cells {
			cell := &cells[i]
			if cell.Width > 0 && cell.Decoration != nil && cell.Decoration.Bold {
				cell.Width = l.MeasureStyled(cell.Text, l.headingFace(p.heading), true)
			}
		}
	}
	var hiddenPrefix int
	if p.heading != 0 {
		_, prefix, _ := notation.ParseHeadingLine(text)
		cells, hiddenPrefix = hideHeadingPrefix(source, cells, prefix)
	} else if p.style.prefix != 0 {
		cells, hiddenPrefix = hideHeadingPrefix(p.raw.cells, cells, p.style.prefix)
	}
	if cells != nil && l.Manuscript {
		latinCells(cells)
	}
	if cells != nil {
		first, rest := p.style.capacity(l.rows[p.heading])
		p.formatted = &lineLayout{cells, wrap(cells, first, rest, l.Manuscript), hiddenPrefix}
	} else {
		p.formatted = nil
	}
}

func (l *Layout) updatePrefix(first int) {
	if first < len(l.paragraphs) {
		l.lineRevision++
	}
	for i := first; i < len(l.paragraphs); i++ {
		prev, line := l.prefix[i], l.lineMetrics(i)
		l.prefix[i+1] = lineMetrics{
			count:               prev.count + line.count,
			headings:            prev.headings + line.headings,
			headingEmHundredths: prev.headingEmHundredths + line.headingEmHundredths,
			pageBreaks:          prev.pageBreaks + line.pageBreaks,
			pageOmitted:         prev.pageOmitted + line.pageOmitted,
		}
	}
}

// LineRevision changes when the number or sizes of display lines may change.
func (l *Layout) LineRevision() uint64 { return l.lineRevision }

func (l *Layout) lineMetrics(index int) lineMetrics {
	if l.folded(index) {
		return lineMetrics{}
	}
	if t := l.paragraphs[index].table; t != nil && t.Kind == "rule" {
		// The rule under a table's header has no height (pm-table-rule).
		return lineMetrics{count: 1, headings: 1}
	}
	count := len(l.visibleLine(index).columns)
	if l.isPageBreak(index) {
		return lineMetrics{count: count, pageBreaks: 1, pageOmitted: count}
	}
	if index == len(l.paragraphs)-1 && index > 0 && l.paragraphs[index].runes == 0 && l.isPageBreak(index-1) {
		// A terminating newline still has a source caret position.
		return lineMetrics{count: count, pageOmitted: count}
	}
	if level := l.heading(index); level != 0 {
		return lineMetrics{count: count, headings: count, headingEmHundredths: count * headingEmHundredths[level]}
	}
	return lineMetrics{count: count}
}

func (l *Layout) heading(index int) int {
	p := &l.paragraphs[index]
	if p.literal || p.table != nil || l.Manuscript {
		return 0
	}
	return p.heading
}

// title reports a heading, drawn bold even at body size on manuscript paper.
func (l *Layout) title(index int) bool {
	p := &l.paragraphs[index]
	return !p.literal && p.table == nil && p.heading != 0
}

func (l *Layout) visibleLine(index int) lineLayout {
	p := l.paragraphs[index]
	if p.literal {
		return p.raw
	}
	if p.pageBreak {
		return lineLayout{cells: p.raw.cells, columns: []span{{end: len(p.raw.cells)}}}
	}
	if p.table != nil && p.formatted != nil {
		// A table keeps its grid on the caret's line too.
		return *p.formatted
	}
	if p.formatted != nil && (index+1 < l.sourceFirst || index+1 > l.sourceLast) {
		return *p.formatted
	}
	return p.sourceLine()
}

func (l *Layout) isFootnoteDef(index int) bool {
	if index < 0 || index >= len(l.paragraphs) {
		return false
	}
	p := &l.paragraphs[index]
	return p.footnoteDef != nil && !p.literal && !p.hint.SlashComment()
}

// Footnotes returns the resolved document-level footnote AST.
func (l *Layout) Footnotes() *notation.FootnoteIndex { return &l.footnotes }

// HasFootnotes reports whether the document contains any footnote references or definitions.
func (l *Layout) HasFootnotes() bool { return l.footnotes.HasFootnotes() }

// IsFootnoteDefLine reports whether the 0-based source line is a footnote definition.
func (l *Layout) IsFootnoteDefLine(line int) bool { return l.isFootnoteDef(line) }

// OpenFootnoteLine returns the 0-based source line kept unfolded while typed directly in the body, or -1.
func (l *Layout) OpenFootnoteLine() int { return l.openFootnote - 1 }

// SetOpenFootnote keeps one footnote definition line unfolded while the user types it directly in the body.
// Pass -1 to clear.
func (l *Layout) SetOpenFootnote(line int) {
	next := 0
	if line >= 0 && line < len(l.paragraphs) && l.isFootnoteDef(line) {
		next = line + 1
	}
	if l.openFootnote == next {
		return
	}
	first := len(l.paragraphs)
	if l.openFootnote > 0 {
		first = min(first, l.openFootnote-1)
	}
	if next > 0 {
		first = min(first, next-1)
	}
	l.openFootnote = next
	if len(l.paragraphs) != 0 && first < len(l.paragraphs) {
		l.updatePrefix(first)
	}
}

// FootnoteDefGroup returns contiguous folded footnote definition lines around line,
// as a zero-based half-open range.
func (l *Layout) FootnoteDefGroup(line int) (from, to int) {
	if !l.HideFootnotes || line < 0 || line >= len(l.paragraphs) || !l.isFootnoteDef(line) || line+1 == l.openFootnote {
		return 0, 0
	}
	from, to = line, line+1
	for from > 0 && l.isFootnoteDef(from-1) && from != l.openFootnote {
		from--
	}
	for to < len(l.paragraphs) && l.isFootnoteDef(to) && to+1 != l.openFootnote {
		to++
	}
	return from, to
}

// SetHideFootnotes folds or unfolds footnote definitions in the body flow (sidenote mode).
func (l *Layout) SetHideFootnotes(hide bool) {
	if l.HideFootnotes != hide {
		l.HideFootnotes = hide
		if !hide {
			l.openFootnote = 0
		}
		if len(l.paragraphs) != 0 {
			l.updatePrefix(0)
		}
	}
}

func (l *Layout) folded(index int) bool {
	if l.HideComments && l.role(index) == "comment" &&
		(index < l.openComments[0] || index >= l.openComments[1]) {
		return true
	}
	if l.HideFootnotes && l.isFootnoteDef(index) && index+1 != l.openFootnote {
		return true
	}
	return false
}

// CommentGroup returns the contiguous comment lines around line, as a
// zero-based half-open range. An empty range means line is outside a comment.
func (l *Layout) CommentGroup(line int) (from, to int) {
	if line < 0 || line >= len(l.paragraphs) || l.role(line) != "comment" {
		return 0, 0
	}
	from, to = line, line+1
	for from > 0 && l.role(from-1) == "comment" {
		from--
	}
	for to < len(l.paragraphs) && l.role(to) == "comment" {
		to++
	}
	return from, to
}

func (l *Layout) updateCommentGroup() int {
	old := l.openComments
	if l.HideComments {
		l.openComments[0], l.openComments[1] = l.CommentGroup(l.active - 1)
	} else {
		l.openComments = [2]int{}
	}
	first := len(l.paragraphs)
	if old != l.openComments {
		for _, run := range [2][2]int{old, l.openComments} {
			if run[0] < run[1] {
				first = min(first, run[0])
			}
		}
	}
	return first
}

// SetHideComments folds or shows comment lines.
func (l *Layout) SetHideComments(hide bool) {
	if l.HideComments != hide {
		l.HideComments = hide
		l.updateCommentGroup()
		if len(l.paragraphs) != 0 {
			l.updatePrefix(0)
		}
	}
}

// SetSourceLines switches between cached source and formatted columns without
// parsing them. A negative range formats the entire document. The active
// line controls which folded comment group is visible during composition.
func (l *Layout) SetSourceLines(active, from, to int) {
	from, to = max(0, min(from+1, len(l.paragraphs))), max(0, min(to+1, len(l.paragraphs)))
	active = max(0, min(active+1, len(l.paragraphs)))
	if from == l.sourceFirst && to == l.sourceLast && active == l.active {
		return
	}
	first := len(l.paragraphs)
	if active != l.active {
		l.active = active
		first = l.updateCommentGroup()
	}
	for _, r := range [...][2]int{{l.sourceFirst, l.sourceLast}, {from, to}} {
		for line := max(1, r[0]); line <= r[1]; line++ {
			if (line >= from && line <= to) == (line >= l.sourceFirst && line <= l.sourceLast) {
				continue
			}
			p := l.paragraphs[line-1]
			if p.formatted != nil && !p.literal && len(p.formatted.columns) != len(p.sourceLine().columns) {
				first = min(first, line-1)
			}
		}
	}
	l.sourceFirst, l.sourceLast = from, to
	l.updatePrefix(first)
}

func (p paragraph) sourceLine() lineLayout {
	if p.headingSource != nil {
		return *p.headingSource
	}
	return p.raw
}

func (l *Layout) lay(text string) paragraph {
	rows, horizontal, manuscript, measure := l.rows, l.horizontal, l.Manuscript, l.Measure
	p := paragraph{hint: notation.Hint(text), pageBreak: notation.IsPageBreakLine(text)}
	if def, ok := notation.ParseFootnoteDef(text); ok {
		p.footnoteDef = &def
	} else if !p.pageBreak {
		p.footnoteRefs = notation.FootnoteRefsInLine(text)
	}
	var s string
	for rest, state := text, -1; rest != ""; {
		s, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		end := p.runes + utf8.RuneCountInString(s)
		cell := Cell{Text: s, Start: p.runes, End: end}
		if measure != nil && Narrow(s) {
			cell.Width = measure(s)
		}
		p.raw.cells = append(p.raw.cells, cell)
		p.runes = end
	}
	level, prefix, _ := notation.ParseHeadingLine(text)
	p.heading = level
	unit := float32(1.05)
	if horizontal || manuscript {
		unit = 1
	}
	p.style = styleOf(text, level, unit)
	if manuscript {
		p.style.justify = false
		latinCells(p.raw.cells)
	}
	p.ruleCandidate = isRuleCandidate(text)
	if p.style.list {
		// The marker sits in a box of one ch (half an em) per character.
		for i := range p.raw.cells {
			if float32(p.raw.cells[i].End)*.5/unit > p.style.marker+.001 {
				break
			}
			p.raw.cells[i].Width = .5 / unit
		}
	}
	first, rest := p.style.capacity(rows[0])
	p.raw.columns = wrap(p.raw.cells, first, rest, manuscript)
	source := p.raw.cells
	if level != 0 {
		if l.MeasureStyled != nil {
			source = append([]Cell(nil), source...)
			for i := range source {
				if source[i].Width > 0 {
					source[i].Width = l.MeasureStyled(source[i].Text, l.headingFace(level), false)
				}
			}
			if manuscript {
				latinCells(source)
			}
		}
		first, rest := p.style.capacity(rows[level])
		p.headingSource = &lineLayout{cells: source, columns: wrap(source, first, rest, manuscript)}
	}
	cells := decorate(text, source, p.runes, horizontal, l.footnoteNumbers)
	if l.MeasureStyled != nil {
		for i := range cells {
			cell := &cells[i]
			if cell.Width > 0 && cell.Decoration != nil && cell.Decoration.Bold {
				cell.Width = l.MeasureStyled(cell.Text, l.headingFace(level), true)
			}
		}
	}
	var hiddenPrefix int
	if level != 0 {
		cells, hiddenPrefix = hideHeadingPrefix(source, cells, prefix)
	} else if p.style.prefix != 0 {
		cells, hiddenPrefix = hideHeadingPrefix(p.raw.cells, cells, p.style.prefix)
	}
	if cells != nil && manuscript {
		// Runs that lost their markup still take whole cells.
		latinCells(cells)
	}
	if cells != nil {
		first, rest := p.style.capacity(rows[level])
		p.formatted = &lineLayout{cells, wrap(cells, first, rest, manuscript), hiddenPrefix}
	}
	return p
}

func (l *Layout) headingFace(level int) int {
	if l.Manuscript {
		return 0
	}
	return level
}

func hideHeadingPrefix(raw, formatted []Cell, prefix int) ([]Cell, int) {
	cells := formatted
	if cells == nil {
		cells = raw
	}
	first := sort.Search(len(cells), func(i int) bool { return cells[i].Start >= prefix })
	if first == len(cells) || cells[first].Start != prefix {
		// A prefix boundary inside a grapheme cannot be hidden independently.
		return formatted, 0
	}
	cells = append([]Cell(nil), cells[first:]...)
	// The first visible cell covers the hidden syntax for source selections.
	cells[0].Start = 0
	return cells, prefix
}

// capacity is the room of a paragraph's first line and of the lines after.
func (s lineStyle) capacity(rows float32) (first, rest float32) {
	if !s.list {
		return rows, rows
	}
	first = max(1, rows-s.indent)
	return first, max(1, first-s.marker)
}

func wrap(cells []Cell, firstRows, restRows float32, hang bool) []span {
	if len(cells) == 0 {
		return []span{{}}
	}
	var columns []span
	for first := 0; first < len(cells); {
		rows := restRows
		if first == 0 {
			rows = firstRows
		}
		fit, used := first, float32(0)
		for fit < len(cells) && (fit == first || used+cells[fit].Advance() <= rows+.001) {
			used += cells[fit].Advance()
			fit++
		}
		if hang {
			fit = hangingEnd(cells, fit)
		}
		end := fit
		for end < len(cells) && end > first && !allowed(cells[end-1], cells[end]) {
			end--
		}
		if end == first {
			end = fit
		}
		columns = append(columns, span{first, end})
		first = end
	}
	return columns
}

func (l *Layout) ClusterStart(text ui.TextSnapshot, index int) int {
	line := text.LineAt(index)
	a, _ := text.LineRange(line)
	cells := l.paragraphs[line].raw.cells
	cell := sort.Search(len(cells), func(i int) bool { return a+cells[i].End > index })
	if cell == len(cells) {
		return index
	}
	return a + cells[cell].Start
}

func allowed(before, after Cell) bool {
	if after.Decoration != nil && after.Decoration.FootnoteRef != nil {
		return false
	}
	left, _ := utf8.DecodeRuneInString(before.Text)
	right, _ := utf8.DecodeRuneInString(after.Text)
	// A Latin word or a number stays on one line where it fits.
	if before.Width > 0 && after.Width > 0 && wordRune(left) && wordRune(right) {
		return false
	}
	return !strings.ContainsRune(noEnd, left) && !strings.ContainsRune(noStart, right)
}

func wordRune(r rune) bool {
	return r == '_' || r == 0x27 || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Offset is where a display line's cell starts, in full-width cells from
// the line's start, and that cell's width (one past the last cell).
func (l *Layout) Offset(column, row int) (offset, width float32) {
	cells, inset, gap := l.columnCells(column)
	offset = inset + float32(max(0, min(row, len(cells))))*gap
	for i := 0; i < row && i < len(cells); i++ {
		offset += cells[i].Advance()
	}
	if row >= 0 && row < len(cells) {
		return offset, cells[row].Advance()
	}
	return offset, 1
}

// RowAt is the cell boundary nearest to point, in full-width cells from
// the line's start.
func (l *Layout) RowAt(column int, point float32) int {
	cells, at, gap := l.columnCells(column)
	if column >= 0 && column < l.Columns() {
		line := l.paragraphAt(column)
		if table := l.paragraphs[line].table; table != nil && table.Kind != "rule" {
			return table.hit(column-l.prefix[line].count, cells, point)
		}
	}
	for i, cell := range cells {
		if point < at+cell.Advance()/2 {
			return i
		}
		at += cell.Advance() + gap
	}
	return len(cells) + max(0, int(point-at+.5))
}

func (l *Layout) columnCells(column int) (cells []Cell, inset, gap float32) {
	if column < 0 || column >= l.Columns() {
		return nil, 0, 0
	}
	line := l.paragraphAt(column)
	p := l.visibleLine(line)
	i := column - l.prefix[line].count
	which := p.columns[i]
	cells = p.cells[which.start:which.end]
	inset, gap = l.place(line, p, i, cells)
	return cells, inset, gap
}

// place is where a display line starts within the measure and the extra
// space between its cells: a list's indent and hanging marker, alignment to
// the start, centre or end, and inter-character justification of every
// line of a paragraph but the last.
func (l *Layout) place(line int, p lineLayout, i int, cells []Cell) (inset, gap float32) {
	par := &l.paragraphs[line]
	if par.literal || par.hint.SlashComment() || par.table != nil {
		return 0, 0
	}
	s := par.style
	used := float32(0)
	for _, cell := range cells {
		used += cell.Advance()
	}
	room := l.rows[l.heading(line)]
	switch {
	case s.list:
		inset = s.indent
		if i > 0 {
			inset += s.marker
		}
	case s.align == 'e':
		inset = max(0, room-used)
	case s.align == 'c':
		inset = max(0, (room-used)/2)
	case s.justify && i < len(p.columns)-1 && len(cells) > 1:
		gap = max(0, (room-used)/float32(len(cells)-1))
	}
	return inset, gap
}

// role is how a line is drawn: "comment", "code", "fence" or "".
func (l *Layout) role(line int) string {
	p := &l.paragraphs[line]
	switch {
	case p.role == notation.CodeRole && p.hint.Fence():
		return "fence"
	case p.role == notation.CodeRole:
		return "code"
	case p.role == notation.CommentRole || p.hint.SlashComment():
		return "comment"
	}
	return ""
}

// Lines a run of narrow cells up with whole cells, as Then's manuscript paper
// does (latinRunAdjustment): a run takes the cells its width needs, up to a
// tenth of a cell of overhang, and its cells share them out.
func latinCells(cells []Cell) {
	for i := 0; i < len(cells); {
		if cells[i].Width <= 0 {
			i++
			continue
		}
		j, width := i, float32(0)
		for j < len(cells) && cells[j].Width > 0 {
			width += cells[j].Width
			j++
		}
		for k := i; k < j; k++ {
			cells[k].Pad = 0
		}
		whole := max(1, float32(math.Ceil(float64(width-.1))))
		cells[j-1].Pad = whole - width
		i = j
	}
}

const (
	hanging        = "、。，．」』）〕］｝〉》】〙〗〟｣"
	noBreakHanging = "…‥—―"
)

// hangingEnd lets a run of closing punctuation stay at the end of a full
// line, past the measure, as Then's manuscript paper hangs it (MS-30),
// unless a leader or dash follows the run.
func hangingEnd(cells []Cell, fit int) int {
	end := fit
	for end < len(cells) && strings.Contains(hanging, cells[end].Text) && cells[end].Text != "" {
		end++
	}
	if end == fit || end < len(cells) && strings.Contains(noBreakHanging, cells[end].Text) && cells[end].Text != "" {
		return fit
	}
	return end
}

func (l *Layout) Columns() int { return l.prefix[len(l.prefix)-1].count }

func (l *Layout) isPageBreak(line int) bool {
	p := &l.paragraphs[line]
	return p.pageBreak && !p.literal
}

// PageBreakLines visits directive source lines within the inclusive range.
func (l *Layout) PageBreakLines(first, last int, visit func(int)) {
	if l.prefix[last+1].pageBreaks == l.prefix[first].pageBreaks {
		return
	}
	for line := first; line <= last; line++ {
		if l.isPageBreak(line) {
			visit(line)
		}
	}
}

func (l *Layout) IsPageBreakColumn(column int) bool {
	return l.HasPageBreaks() && column >= 0 && column < l.Columns() &&
		l.isPageBreak(l.paragraphAt(column))
}

func (l *Layout) HasPageBreaks() bool { return l.prefix[len(l.prefix)-1].pageBreaks > 0 }

// PageOmitted reports a display column with no block advance on a sheet.
func (l *Layout) PageOmitted(column int) bool {
	if !l.HasPageBreaks() {
		return false
	}
	line := l.paragraphAt(column)
	return l.prefix[line].pageOmitted < l.prefix[line+1].pageOmitted
}

// PageBreaks returns the first display column of each run of directives with
// body text on both sides. A run belongs to the page it introduces.
func (l *Layout) PageBreaks(dst []int) []int {
	if !l.HasPageBreaks() {
		return dst
	}
	for line := 0; line < len(l.paragraphs); {
		if !l.isPageBreak(line) {
			line++
			continue
		}
		first := line
		for line < len(l.paragraphs) && l.isPageBreak(line) {
			line++
		}
		// No new sheet for a trailing run, even with a final newline.
		if l.prefix[first].count > 0 && line < len(l.paragraphs) &&
			(line != len(l.paragraphs)-1 || l.paragraphs[line].runes > 0) {
			dst = append(dst, l.prefix[first].count)
		}
	}
	return dst
}

func (l *Layout) paragraphAt(column int) int {
	return sort.Search(len(l.paragraphs), func(i int) bool { return l.prefix[i+1].count > column })
}

type Column struct {
	Start, End          int // Absolute rune positions.
	LineStart           int
	Cells               []Cell
	Heading             int
	Continues           bool    // Another column in the same paragraph follows.
	Inset, Gap          float32 // Start and extra spacing, in full-width cells.
	Role                string  // "comment", "code", "fence" or "".
	Title               bool    // a heading, also when set at body size
	PageBreak           bool    // a standalone directive, with source cells for editing
	Table               *TableRow
	TableBand           int  // display line within the table row
	Newline             bool // This column is followed by a paragraph break.
	hiddenHeadingPrefix int
}

func (l *Layout) Column(text ui.TextSnapshot, index int) Column {
	line := l.paragraphAt(index)
	p := l.visibleLine(line)
	i := index - l.prefix[line].count
	which := p.columns[i]
	a, z := text.LineRange(line)
	start, end := a, a
	if which.start < which.end {
		start += p.cells[which.start].Start
		end += p.cells[which.end-1].End
	}
	more := i+1 < len(p.columns)
	column := Column{
		Start: start, End: end, LineStart: a, Cells: p.cells[which.start:which.end],
		Heading: l.heading(line), Continues: more, Newline: !more && line+1 < len(l.paragraphs),
	}
	if i == 0 {
		column.hiddenHeadingPrefix = p.hiddenHeadingPrefix
	}
	column.Inset, column.Gap = l.place(line, p, i, column.Cells)
	column.Role = l.role(line)
	column.PageBreak = l.isPageBreak(line)
	column.Table = l.paragraphs[line].table
	if column.Table != nil {
		column.TableBand = i
		column.Start, column.End = z, z
		for _, cell := range column.Cells {
			if !cell.Spacer {
				column.Start = min(column.Start, a+cell.Start)
			}
		}
		if column.Table.Kind == "rule" {
			column.Start = a
		}
	}
	column.Title = l.title(line)
	return column
}

type Position struct {
	Index       int
	Upstream    bool // The end of the preceding column at a wrap.
	TableColumn int  // One-based track for a missing Markdown cell.
}

func (l *Layout) Locate(text ui.TextSnapshot, pos Position) (column, row int) {
	return l.locate(text, pos, true)
}

// LocateStart returns the display cell covering a source range's start,
// including hidden syntax attached to that cell.
func (l *Layout) LocateStart(text ui.TextSnapshot, index int) (column, row int) {
	return l.locate(text, Position{Index: index}, false)
}

func (l *Layout) locate(text ui.TextSnapshot, pos Position, nearest bool) (column, row int) {
	if l.Columns() == 0 {
		return 0, 0
	}
	index := max(0, min(pos.Index, text.Len()))
	line := text.LineAt(index)
	if l.folded(line) {
		for next := line + 1; next < len(l.paragraphs); next++ {
			if !l.folded(next) {
				return l.prefix[next].count, 0
			}
		}
		for prev := line - 1; prev >= 0; prev-- {
			if !l.folded(prev) {
				p := l.visibleLine(prev)
				lastCol := len(p.columns) - 1
				which := p.columns[lastCol]
				return l.prefix[prev].count + lastCol, which.end - which.start
			}
		}
		return 0, 0
	}
	a, _ := text.LineRange(line)
	p := l.visibleLine(line)
	local := index - a
	if table := l.paragraphs[line].table; table != nil {
		track := 0
		if local == l.paragraphs[line].runes {
			track = pos.TableColumn
		}
		band, slot := table.locate(p, local, track, pos.Upstream, nearest)
		return l.prefix[line].count + band, slot
	}
	cell := sort.Search(len(p.cells), func(i int) bool { return p.cells[i].End > local })
	// Native offsets can land inside a cluster. Draw at the closer edge.
	if nearest && cell < len(p.cells) {
		start := max(p.cells[cell].Start, p.hiddenHeadingPrefix)
		if local-start > p.cells[cell].End-local {
			cell++
		}
	}
	col := sort.Search(len(p.columns), func(i int) bool { return p.columns[i].end > cell })
	col = min(col, len(p.columns)-1)
	if pos.Upstream && col > 0 && p.columns[col].start == cell {
		col--
	}
	return l.prefix[line].count + col, cell - p.columns[col].start
}

func (l *Layout) Boundary(text ui.TextSnapshot, index, direction int) int {
	line := text.LineAt(index)
	a, z := text.LineRange(line)
	cells := l.paragraphs[line].raw.cells
	local := index - a
	if direction < 0 {
		i := sort.Search(len(cells), func(i int) bool { return cells[i].End >= local })
		if i < len(cells) && local > 0 {
			return a + cells[i].Start
		}
		if l.HideFootnotes && line > 0 && l.isFootnoteDef(line-1) && line != l.openFootnote {
			prev := line - 1
			for prev >= 0 && l.isFootnoteDef(prev) && prev+1 != l.openFootnote {
				prev--
			}
			if prev < 0 {
				return a
			}
			_, prevEnd := text.LineRange(prev)
			return prevEnd
		}
		return max(0, index-1)
	}
	i := sort.Search(len(cells), func(i int) bool { return cells[i].End > local })
	if index < z && i < len(cells) {
		return a + cells[i].End
	}
	if l.HideFootnotes && line+1 < len(l.paragraphs) && l.isFootnoteDef(line+1) && line+2 != l.openFootnote {
		next := line + 1
		for next < len(l.paragraphs) && l.isFootnoteDef(next) && next+1 != l.openFootnote {
			next++
		}
		if next >= len(l.paragraphs) {
			return z
		}
		nextStart, _ := text.LineRange(next)
		return nextStart
	}
	return min(text.Len(), index+1)
}

func (c Column) Position(row int) Position {
	if table := c.Table; table != nil && table.Kind != "rule" && row < len(c.Cells) {
		for i, fragment := range table.bands[c.TableBand] {
			if row <= fragment.last {
				if fragment.missing {
					return Position{Index: c.End, TableColumn: i + 1}
				}
				slot := max(row, fragment.first)
				return Position{Index: c.LineStart + c.Cells[slot].Start, Upstream: slot == fragment.last}
			}
		}
	}
	if row < len(c.Cells) {
		// Clicks on the first glyph go to the title, past the hidden marker.
		return Position{Index: c.LineStart + max(c.Cells[max(0, row)].Start, c.hiddenHeadingPrefix)}
	}
	return Position{Index: c.End, Upstream: c.Continues}
}
