package editor

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/vertical"
)

// BodyLink is an editor link with absolute rune positions.
type BodyLink struct {
	document.Link
	Revision uint64
}

type linkPress struct {
	x, y  float32
	link  BodyLink
	valid bool
}

type linkSuggest struct {
	open       bool
	line, from int
	active     int
	query      string
}

type editorLinks struct {
	enabled, note bool
	index         *document.LinkIndex
	activate      func(BodyLink)
	press         linkPress
	suggest       linkSuggest
}

func (e *Editor) SetLinks(enabled, note bool, index *document.LinkIndex, activate func(BodyLink)) {
	e.links.enabled, e.links.note, e.links.index, e.links.activate = enabled, note, index, activate
	if !enabled {
		e.links.press, e.links.suggest = linkPress{}, linkSuggest{}
	}
}

func (e *Editor) namesCounted(line string) bool { return e.links.note || document.IsLinkComment(line) }

func (e *Editor) linksOnLine(text ui.TextSnapshot, start int) []document.Link {
	if !e.links.enabled {
		return nil
	}
	_, end := text.LineRange(text.LineAt(start))
	line := text.Slice(start, end)
	if !strings.Contains(line, "[[") {
		return nil
	}
	links := document.LinksInLine(line, e.namesCounted(line))
	for i := range links {
		link := &links[i]
		tail := line[link.To:link.FullTo]
		link.From = start + utf8.RuneCountInString(line[:link.From])
		link.To = link.From + utf8.RuneCountInString(link.Target)
		link.FullFrom = start + utf8.RuneCountInString(line[:link.FullFrom])
		link.FullTo = link.To + utf8.RuneCountInString(tail)
	}
	return links
}

func (e *Editor) linkAt(x, y float32) (BodyLink, bool) {
	col, row := e.hit(x, y)
	g := e.geometry
	rect := g.Cell(col, row)
	if g.Horizontal && x < rect.X || !g.Horizontal && y < rect.Y {
		row--
		rect = g.Cell(col, row)
	}
	text := e.Text()
	line := e.layout.Column(text, col)
	if row < 0 || row >= len(line.Cells) || x < rect.X || x >= rect.X+rect.W || y < rect.Y || y >= rect.Y+rect.H {
		return BodyLink{}, false
	}
	cell := line.LineStart + line.Cells[row].Start
	for _, link := range e.linksOnLine(text, line.LineStart) {
		if cell >= link.FullFrom && cell < link.FullTo {
			return BodyLink{link, e.Revision()}, true
		}
	}
	return BodyLink{}, false
}

func (e *Editor) beginLinkPress(ev ui.InputEvent) {
	e.links.press = linkPress{}
	if e.links.index == nil || e.links.activate == nil || ev.Clicks > 1 ||
		e.marked != nil || e.SelectedLength() != 0 || ev.Mods&ui.Shift != 0 {
		return
	}
	link, ok := e.linkAt(ev.X, ev.Y)
	if ok && (e.Text().LineAt(link.FullFrom) != e.CaretLine() || ev.Mods&(ui.Ctrl|ui.Super) != 0) {
		e.links.press = linkPress{ev.X, ev.Y, link, true}
	}
}

func (e *Editor) updateLinkPress(ev ui.InputEvent) {
	for _, press := range []*linkPress{&e.links.press, &e.linePress} {
		if math.Abs(float64(ev.X-press.x)) > 3 || math.Abs(float64(ev.Y-press.y)) > 3 {
			press.valid = false
		}
	}
}

// beginLinePress notes a Ctrl/⌘ press outside a link. Then 6b8766b's editor
// (ProseMirror's selectNodeModifier) selects the whole paragraph, a source
// line, when such a press is released without dragging; a press on a link
// opens it instead.
func (e *Editor) beginLinePress(ev ui.InputEvent) {
	e.linePress = linkPress{}
	if ev.Mods&(ui.Ctrl|ui.Super) == 0 || ev.Mods&ui.Shift != 0 {
		return
	}
	if _, onLink := e.linkAt(ev.X, ev.Y); !onLink {
		e.linePress = linkPress{x: ev.X, y: ev.Y, valid: true}
	}
}

// finishLinePress selects the pressed line, without its line break.
func (e *Editor) finishLinePress(ev ui.InputEvent) {
	press := e.linePress
	e.linePress = linkPress{}
	if !press.valid || ev.Canceled {
		return
	}
	text := e.Text()
	start, end := text.LineRange(text.LineAt(e.positionAt(press.x, press.y).Index))
	e.doc.Anchor = start
	e.move(vertical.Position{Index: end}, true, false)
}

func (e *Editor) finishLinkPress(ev ui.InputEvent) {
	e.updateLinkPress(ev)
	press := e.links.press
	e.links.press = linkPress{}
	if !press.valid || ev.Canceled || ev.Clicks > 1 || e.SelectedLength() != 0 || e.links.activate == nil {
		return
	}
	if link, ok := e.linkAt(ev.X, ev.Y); ok && link == press.link {
		e.links.activate(link)
	}
}

func (e *Editor) linkQuery() (line, from int, query string, ok bool) {
	if !e.links.enabled || e.marked != nil || e.SelectedLength() != 0 {
		return 0, 0, "", false
	}
	text := e.Text()
	start, end := text.LineRange(e.CaretLine())
	source := text.Slice(start, end)
	if !e.namesCounted(source) {
		return 0, 0, "", false
	}
	before := text.Slice(start, e.doc.Caret)
	open := strings.LastIndex(before, "[[")
	if open < 0 || open > 0 && before[open-1] == '@' {
		return 0, 0, "", false
	}
	query = before[open+2:]
	return start, start + utf8.RuneCountInString(before[:open+2]), query, !strings.ContainsAny(query, "[]|#")
}

func (e *Editor) armLinkSuggest(insert string) {
	if !strings.HasSuffix(insert, "[") {
		return
	}
	if line, from, query, ok := e.linkQuery(); ok && query == "" {
		e.links.suggest = linkSuggest{open: true, line: line, from: from}
	}
}

func (e *Editor) suggestions() []document.LinkNote {
	s := &e.links.suggest
	if !s.open || e.marked != nil {
		return nil
	}
	line, from, query, ok := e.linkQuery()
	if !ok || line != s.line || from != s.from {
		*s = linkSuggest{}
		return nil
	}
	if s.query != query {
		s.query, s.active = query, 0
	}
	notes := document.FilterLinkNotes(e.links.index.NoteNames(), query)
	s.active = min(s.active, max(0, len(notes)-1))
	return notes
}

func (e *Editor) chooseLinkNote(note document.LinkNote) {
	s := e.links.suggest
	if !s.open || e.marked != nil {
		return
	}
	e.links.suggest = linkSuggest{}
	caret := e.doc.Caret
	after := e.Text().Slice(caret, min(caret+2, e.Text().Len()))
	value := note.Name
	if after != "]]" {
		value += "]]"
	}
	e.replaceSearch(document.Match{Start: s.from, End: caret}, value, s.from+utf8.RuneCountInString(note.Name)+2)
	e.Focus()
}

func (e *Editor) linkKey(ev ui.InputEvent) bool {
	if ev.Mods == ui.Cmd && ev.Key == ui.KeyL && e.links.enabled {
		if line, from, _, ok := e.linkQuery(); ok {
			e.links.suggest = linkSuggest{open: true, line: line, from: from}
		} else {
			start, end := e.Text().LineRange(e.CaretLine())
			if !e.namesCounted(e.Text().Slice(start, end)) {
				return false
			}
			a, b := e.doc.Range()
			e.replaceSearch(document.Match{Start: a, End: b}, "[[]]", a+2)
			e.armLinkSuggest("[")
		}
		return true
	}
	if ev.Mods != 0 || !e.links.suggest.open {
		return false
	}
	notes := e.suggestions()
	s := &e.links.suggest
	if ev.Key == ui.KeyEscape && s.open {
		*s = linkSuggest{}
		return true
	}
	if len(notes) == 0 {
		return false
	}
	switch ev.Key {
	case ui.KeyUp:
		s.active = (s.active + len(notes) - 1) % len(notes)
	case ui.KeyDown:
		s.active = (s.active + 1) % len(notes)
	case ui.KeyEnter, ui.KeyTab:
		e.chooseLinkNote(notes[s.active])
	default:
		return false
	}
	return true
}

func (e *Editor) linkSuggestions(c *ui.Context, canvas ui.Rect) {
	notes := e.suggestions()
	if len(notes) == 0 {
		return
	}
	const rowHeight, gap = 26, 6
	w, h := c.Size()
	width := min(float32(240), w-2*gap)
	// Keep the keyboard-selected option in view with a bounded list.
	rows := min(len(notes), 6, int((h-2*gap-2)/rowHeight))
	if width <= 0 || rows <= 0 {
		return
	}
	height := float32(rows*rowHeight + 2)
	col, row := e.caret()
	anchor := e.geometry.Caret(col, row)
	anchor.X, anchor.Y = anchor.X+canvas.X, anchor.Y+canvas.Y
	x, y := anchor.X, anchor.Y+anchor.H+gap
	if e.geometry.Horizontal {
		if y+height > h-gap && anchor.Y > h-y {
			y = anchor.Y - height - gap
		}
	} else {
		y = anchor.Y
		x = anchor.X + anchor.W + gap
		if anchor.X > w-x {
			x = anchor.X - width - gap
		}
	}
	x, y = max(gap, min(x, w-width-gap)), max(gap, min(y, h-height-gap))
	t := c.Theme()
	active := e.links.suggest.active
	first := max(0, active-rows+1)
	ui.Overlay(c.Key("link suggestions"), func() {
		ui.Column(c).Absolute().Top(y).Left(x).Size(width, height).
			Label("ノートの名前").Role(ui.RoleListBox).Background(t.Surface).
			Radius(5).Border(1, t.Border).Shadow(0, 4, 12, 0, ui.Hex("#000000").Alpha(.24)).
			Children(func() {
				for i := first; i < first+rows; i++ {
					note := notes[i]
					option := ui.Row(c.Key(note.Path)).FillWidth().Height(rowHeight).Shrink(0).
						Padding(0, 7).AlignItems(ui.Center).Label(note.Name).Role(ui.RoleOption)
					if i == active || option.Hovered() {
						option.Background(t.SurfaceHover)
					}
					option.Children(func() {
						ui.Text(c, note.Name).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
					}).OnClick(func() { e.chooseLinkNote(note) })
				}
			})
	})
}
