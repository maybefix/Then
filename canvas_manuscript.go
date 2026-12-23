package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/properties"
)

// 「この順で原稿を作る」 follows the fixed Then (canvasToManuscript.ts,
// canvasManuscriptContent.ts, canvasManuscriptActions.ts and
// CanvasToManuscriptDialog.tsx, 6b8766b).

type canvasManuscriptState struct {
	cards    []document.CanvasCard
	order    []string
	excluded map[string]bool
	folder   string
	joining  bool
	name     string
}

// madeManuscript is a manuscript the canvas made, with what it wrote, so
// that undoing the conversion trashes it unless it was written to since.
type madeManuscript struct{ path, text string }

// manuscriptSourceCards is manuscriptSourceCards: the selected text cards
// and those inside selected groups.
func manuscriptSourceCards(board document.CanvasBoardInfo, selection map[string]bool) []document.CanvasCard {
	return canvasStyleTargets(board, selection)
}

// captureCardOrder is captureCardOrder: the order the arrows give, a loop
// cut at the card first from the top, then the left.
func captureCardOrder(cards []document.CanvasCard, edges []document.CanvasEdge) []string {
	sorted := slices.Clone(cards)
	slices.SortStableFunc(sorted, func(a, b document.CanvasCard) int {
		switch {
		case a.Y != b.Y:
			return cmpFloat(a.Y, b.Y)
		case a.X != b.X:
			return cmpFloat(a.X, b.X)
		}
		return strings.Compare(a.ID, b.ID)
	})
	remaining := map[string]bool{}
	incoming, outgoing := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, card := range sorted {
		remaining[card.ID] = true
		incoming[card.ID], outgoing[card.ID] = map[string]bool{}, map[string]bool{}
	}
	for _, edge := range edges {
		if edge.Connector != "" && edge.Connector != "arrow" || edge.FromNode == edge.ToNode || !remaining[edge.FromNode] || !remaining[edge.ToNode] {
			continue
		}
		incoming[edge.ToNode][edge.FromNode] = true
		outgoing[edge.FromNode][edge.ToNode] = true
	}
	var order []string
	for len(remaining) > 0 {
		id := ""
		for _, card := range sorted {
			if remaining[card.ID] && len(incoming[card.ID]) == 0 {
				id = card.ID
				break
			}
		}
		if id == "" {
			for _, card := range sorted {
				if remaining[card.ID] {
					id = card.ID
					break
				}
			}
		}
		order = append(order, id)
		delete(remaining, id)
		for target := range outgoing[id] {
			delete(incoming[target], id)
		}
	}
	return order
}

func cmpFloat(a, b float32) int {
	if a < b {
		return -1
	}
	return 1
}

var (
	manuscriptUnsafe = regexp.MustCompile(`[\\/:*?"<>|]`)
	noteLead         = regexp.MustCompile(`^[#>\-*+・\s]+`)
	leadingDots      = regexp.MustCompile(`^\.+`)
)

// noteNameFromBody is postModel's noteNameFromBody: the first line with
// text, without marks a file name cannot hold or a list or heading starts
// with, 20 characters at most.
func noteNameFromBody(body string) string {
	line := ""
	for _, text := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if text = strings.TrimSpace(text); text != "" {
			line = text
			break
		}
	}
	cleaned := strings.TrimSpace(leadingDots.ReplaceAllString(noteLead.ReplaceAllString(manuscriptUnsafe.ReplaceAllString(line, ""), ""), ""))
	runes := []rune(cleaned)
	return strings.TrimSpace(string(runes[:min(20, len(runes))]))
}

// cardManuscriptName is cardManuscriptName: the card's title, else its
// first line.
func cardManuscriptName(card document.CanvasCard) string {
	if title := strings.TrimSpace(leadingDots.ReplaceAllString(manuscriptUnsafe.ReplaceAllString(card.Title, ""), "")); title != "" {
		return title
	}
	return noteNameFromBody(card.Text)
}

// manuscriptFileName is CanvasToManuscriptDialog's manuscriptFileName.
func manuscriptFileName(name string) string {
	return strings.TrimSpace(leadingDots.ReplaceAllString(manuscriptUnsafe.ReplaceAllString(name, ""), ""))
}

var synopsisBreaks = regexp.MustCompile(`[ \t]*(?:\r?\n[ \t]*)+`)

// perCardManuscript is perCardManuscript: a heading of the name, and the
// card's text as the synopsis (概要), its line breaks as ideographic spaces.
func perCardManuscript(name, text string) string {
	base := "# " + strings.TrimSpace(name) + "\n"
	synopsis := synopsisBreaks.ReplaceAllString(strings.TrimSpace(text), "　")
	if synopsis == "" {
		return base
	}
	metadata, err := properties.WriteSynopsis("", synopsis)
	if err != nil {
		return base
	}
	return document.ReplaceFrontMatter(base, metadata)
}

// joinedManuscript is joinedManuscript: the cards one after another, a
// titled card under "## title", and sourceCards listing where they came from.
func joinedManuscript(name string, cards []document.CanvasCard, boardName string) string {
	var parts, sources []string
	for _, card := range cards {
		var pieces []string
		if title := strings.TrimSpace(card.Title); title != "" {
			pieces = append(pieces, "## "+title)
		}
		if text := strings.TrimSpace(card.Text); text != "" {
			pieces = append(pieces, text)
		}
		if len(pieces) > 0 {
			parts = append(parts, strings.Join(pieces, "\n\n"))
		}
		sources = append(sources, boardName+"#"+card.ID)
	}
	body := "# " + strings.TrimSpace(name) + "\n"
	if len(parts) > 0 {
		body += "\n" + strings.Join(parts, "\n\n") + "\n"
	}
	return document.ReplaceFrontMatter(body, properties.Format("sourceCards", properties.List, properties.ListValue(sources), "\n"))
}

type manuscriptFolder struct{ path, label string }

// manuscriptFolders are canvasManuscriptFolders: the work and its folders,
// materials left out, and the one to start from: that of the open file.
func (a *application) manuscriptFolders() ([]manuscriptFolder, string) {
	project := a.project
	folders := []manuscriptFolder{{"", project.Name}}
	var walk func([]document.ProjectEntry)
	walk = func(entries []document.ProjectEntry) {
		for _, entry := range entries {
			if !entry.Folder || project.Materials != nil && samePath(entry.Path, project.Materials.Path) {
				continue
			}
			rel, err := filepath.Rel(project.Path, entry.Path)
			if err != nil {
				continue
			}
			rel = filepath.ToSlash(rel)
			folders = append(folders, manuscriptFolder{rel, project.Name + "/" + rel})
			walk(entry.Children)
		}
	}
	walk(project.Entries)
	current := ""
	if tab := a.canvasOwner().active; tab != nil && tab.file.Path != "" {
		if rel, err := filepath.Rel(project.Path, filepath.Dir(tab.file.Path)); err == nil {
			rel = filepath.ToSlash(rel)
			if slices.ContainsFunc(folders, func(f manuscriptFolder) bool { return f.path == rel || rel == "." && f.path == "" }) {
				current = strings.TrimPrefix(rel, ".")
			}
		}
	}
	return folders, current
}

// openManuscriptDialog is openManuscriptDialog: the cards in their first
// order, the cards without a name excluded from the start.
func (a *application) openManuscriptDialog(board document.CanvasBoardInfo) {
	cards := manuscriptSourceCards(board, a.home.boardSelection)
	if len(cards) == 0 {
		return
	}
	m := canvasManuscriptState{cards: cards, order: captureCardOrder(cards, board.Edges), excluded: map[string]bool{}}
	for _, card := range cards {
		if cardManuscriptName(card) == "" {
			m.excluded[card.ID] = true
		}
	}
	_, m.folder = a.manuscriptFolders()
	a.home.view.manuscript, a.home.view.modal = m, "manuscript"
	a.bumpScreen()
}

func (m canvasManuscriptState) ordered() []document.CanvasCard {
	var cards []document.CanvasCard
	for _, id := range m.order {
		if m.excluded[id] {
			continue
		}
		for _, card := range m.cards {
			if card.ID == id {
				cards = append(cards, card)
			}
		}
	}
	return cards
}

func (a *application) manuscriptFolderPath(folder string) string {
	if folder == "" {
		return a.project.Path
	}
	return filepath.Join(a.project.Path, filepath.FromSlash(folder))
}

// makeManuscript makes one manuscript with text: a new file (a taken name
// gets "-2"), written over its heading.
func makeManuscript(folder, name, text string) (string, error) {
	path, err := document.CreateTextFile(folder, name)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

// appendToOrder puts the made files after the folder's entries, as made.
func (a *application) appendToOrder(folder string, made []string) {
	a.refreshProject()
	entries := a.project.Entries
	if !samePath(folder, a.project.Path) {
		var find func([]document.ProjectEntry) []document.ProjectEntry
		find = func(list []document.ProjectEntry) []document.ProjectEntry {
			for _, entry := range list {
				if samePath(entry.Path, folder) {
					return entry.Children
				}
				if found := find(entry.Children); found != nil {
					return found
				}
			}
			return nil
		}
		entries = find(entries)
	}
	var names []string
	for _, entry := range entries {
		if !slices.ContainsFunc(made, func(path string) bool { return samePath(path, entry.Path) }) {
			names = append(names, filepath.Base(entry.Path))
		}
	}
	for _, path := range made {
		names = append(names, filepath.Base(path))
	}
	if err := document.ReorderEntries(a.project.Path, folder, names); err == nil {
		a.refreshProject()
	}
}

// createCardManuscripts is createCardManuscripts: a manuscript for each card,
// and the cards turned into file cards of them, as one step of history.
func (a *application) createCardManuscripts(board document.CanvasBoardInfo) {
	v := &a.home.view
	owner := a.canvasOwner()
	folder := a.manuscriptFolderPath(v.manuscript.folder)
	var made []madeManuscript
	var changes []document.CanvasCardChange
	failed := 0
	for _, card := range v.manuscript.ordered() {
		name := cardManuscriptName(card)
		text := perCardManuscript(name, card.Text)
		path, err := makeManuscript(folder, name, text)
		if err != nil {
			failed++
			continue
		}
		rel, _ := filepath.Rel(a.project.Path, path)
		next := card
		next.Type, next.File, next.Text, next.Title = "file", filepath.ToSlash(rel), "", ""
		changes = append(changes, document.CanvasCardChange{Before: card, After: next})
		made = append(made, madeManuscript{path, text})
	}
	v.modal = ""
	if len(made) == 0 {
		v.status = "原稿を作れませんでした"
		a.bumpScreen()
		return
	}
	var paths []string
	for _, file := range made {
		paths = append(paths, file.path)
	}
	owner.appendToOrder(folder, paths)
	changes = append(changes, releaseThreadChildren(board.Cards, changes)...)
	if a.applyBoardChanges(board, changes, nil, nil) {
		a.home.boardUndo[len(a.home.boardUndo)-1].made = made
		a.home.boardSelection = map[string]bool{}
		for _, change := range changes {
			a.home.boardSelection[change.After.ID] = true
		}
		a.home.view.bumpSelection()
	}
	v.status = fmt.Sprintf("原稿を %d 本作りました", len(made))
	if failed > 0 {
		v.status = fmt.Sprintf("原稿を %d 本作りました（%d 枚は原稿にできませんでした）", len(made), failed)
	}
	a.bumpScreen()
}

// createJoinedManuscript is createJoinedManuscript: one manuscript of the
// cards in order, opened.
func (a *application) createJoinedManuscript(board document.CanvasBoardInfo) {
	v := &a.home.view
	owner := a.canvasOwner()
	name := manuscriptFileName(v.manuscript.name)
	folder := a.manuscriptFolderPath(v.manuscript.folder)
	path, err := makeManuscript(folder, name, joinedManuscript(name, v.manuscript.ordered(), board.Name))
	v.modal = ""
	if err != nil {
		v.status = "原稿を作れませんでした: " + err.Error()
		a.bumpScreen()
		return
	}
	owner.appendToOrder(folder, []string{path})
	label := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	v.status = "原稿「" + label + "」を作りました"
	owner.home.canvas = false
	owner.openPath(path, nil)
	owner.bumpApp()
	a.bumpScreen()
}

// trashUnchangedManuscripts is trashUnchanged: the made manuscripts still as
// written go to the trash; those written to since stay.
func (a *application) trashUnchangedManuscripts(made []madeManuscript) {
	owner := a.canvasOwner()
	trashed, kept := 0, 0
	for _, file := range made {
		data, err := os.ReadFile(file.path)
		if err != nil {
			continue
		}
		dirty := false
		for _, tab := range owner.tabs {
			if samePath(tab.file.Path, file.path) && tab.editor.Dirty() {
				dirty = true
			}
		}
		if dirty || string(data) != file.text {
			kept++
			continue
		}
		if _, err := document.TrashEntry(owner.project.Path, file.path, owner.appTrash()); err == nil {
			trashed++
		}
	}
	owner.refreshProject()
	if kept > 0 {
		a.home.view.status = fmt.Sprintf("カードを元に戻しました（原稿 %d 本は書き足してあるので残しました）", kept)
	} else {
		a.home.view.status = fmt.Sprintf("カードを元に戻し、原稿 %d 本をゴミ箱へ移しました", trashed)
	}
	a.bumpScreen()
}

// canvasManuscriptDialog is CanvasToManuscriptDialog: the order list, where
// to make them, and the two ways to make them.
func (a *application) canvasManuscriptDialog(pal canvasColors, board document.CanvasBoardInfo, button func(string, bool, bool, bool) ui.Element, header func(string, string), footer func(func())) {
	v := &a.home.view
	m := &v.manuscript
	count := len(m.ordered())
	header("この順で原稿を作る", "")
	ui.ScrollView().Key("manuscript order").Style(s.Width(s.Fill), s.MinHeight(96), s.MaxHeight(420)).Label("カード順").TrackScroll(a.scrollState("canvas:manuscript-order")).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 2, 4, 2)).Children(func() {
			if len(m.order) == 0 {
				ui.Text("テキストカードがありません。").Style(s.FontSize(12), s.TextColor(pal.textSecondary))
			}
			for index, id := range m.order {
				a.manuscriptOrderRow(pal, index, id)
			}
		})
	})
	folders, _ := a.manuscriptFolders()
	labels := make([]string, len(folders))
	selected := folders[0].label
	for i, folder := range folders {
		labels[i] = folder.label
		if folder.path == m.folder {
			selected = folder.label
		}
	}
	ui.Column().Key("manuscript folder").Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text("作る先").Style(s.FontSize(12), s.TextColor(pal.textSecondary))
		selectedSig := ui.NewSignal(selected)
		firstSel := true
		ui.Watch(selectedSig.Get, func(val, _ string) {
			if firstSel {
				firstSel = false
				return
			}
			for _, folder := range folders {
				if folder.label == val {
					m.folder = folder.path
					break
				}
			}
		})
		ui.Select(selectedSig, labels).Style(s.Width(s.Fill), s.Height(30)).Label("作る先")
	})
	if !m.joining {
		footer(func() {
			button("キャンセル", false, false, false).OnClick(func() { v.modal = ""; a.bumpScreen() })
			ui.Row().Key("manuscript actions").Style(s.Gap(8)).Children(func() {
				button("1本の原稿につなげる", false, false, count == 0).OnClick(func() {
					m.joining, m.name, v.focusEdit = true, manuscriptFileName(board.Name), true
					a.bumpScreen()
				})
				button("カードごとに原稿を作る", true, false, count == 0).OnClick(func() { a.createCardManuscripts(board) })
			})
		})
		return
	}
	nameSig := bindField(&m.name)
	ui.Column().Key("joined name").Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text("名前").Style(s.FontSize(12), s.TextColor(pal.textSecondary))
		input := ui.TextInput(nameSig).OnSubmit(func() {
			if manuscriptFileName(m.name) != "" {
				a.createJoinedManuscript(board)
			}
		})
		input.Key("joined").Label("名前").Style(s.Width(s.Fill), s.Height(32), s.FontSize(12), s.BorderWidth(1), s.BorderColor(pal.borderSubtle), s.Radius(6), s.Background(pal.toolbarControl))
		if v.focusEdit {
			input.AutoFocus()
			v.focusEdit = false
		}
	})
	footer(func() {
		button("戻る", false, false, false).OnClick(func() { m.joining = false; a.bumpScreen() })
		button("原稿を作る", true, false, false).
			Disabled(func() bool { return manuscriptFileName(nameSig.Get()) == "" }).
			Style(s.Opacity(func() float32 {
				if manuscriptFileName(nameSig.Get()) == "" {
					return .5
				}
				return 1
			})).
			OnClick(func() { a.createJoinedManuscript(board) })
	})
}

// manuscriptDrag carries a card in the order list.
type manuscriptDrag struct{ id string }

// manuscriptOrderRow is a ManuscriptOrderList row: grip, number, name and
// excerpt, exclusion and moving up or down.
func (a *application) manuscriptOrderRow(pal canvasColors, index int, id string) {
	m := &a.home.view.manuscript
	var card document.CanvasCard
	for _, item := range m.cards {
		if item.ID == id {
			card = item
		}
	}
	excluded := m.excluded[id]
	move := func(target string) {
		from, to := slices.Index(m.order, id), slices.Index(m.order, target)
		if from < 0 || to < 0 || from == to {
			return
		}
		m.order = slices.Insert(slices.Delete(m.order, from, from+1), to, id)
		a.bumpScreen()
	}
	rowBg := pal.titleBg
	if excluded {
		rowBg = s.Transparent
	}
	row := ui.Row().Key("order:"+id).Style(s.Width(s.Fill), s.Gap(6), s.Padding(10, 7), s.Margin(0, 0, 9, 0), s.Align(s.Center), s.BorderWidth(.5), s.BorderColor(pal.borderSubtle), s.Radius(10), s.Background(rowBg))
	row.OnDrop(func(dropped manuscriptDrag, _ ui.Point) {
		if dropped.id == id {
			return
		}
		from, to := slices.Index(m.order, dropped.id), slices.Index(m.order, id)
		if from >= 0 && to >= 0 {
			m.order = slices.Insert(slices.Delete(m.order, from, from+1), to, dropped.id)
			a.bumpScreen()
		}
	})
	ink, faint := pal.text, pal.textSecondary
	if excluded {
		ink, faint = pal.textSecondary.Alpha(.55), pal.textSecondary.Alpha(.55)
	}
	icon := func(label string, size float32, draw func(p *ui.Painter, r ui.Rect, ink s.Color)) ui.Element {
		b := ui.ButtonBase().Key(label).Label(label).Style(s.Width(size), s.Height(size), s.NoShrink(true), buttonRadius(4))
		hovered := false
		b.OnHover(func(in bool) {
			hovered = in
			b.Repaint()
		})
		return b.Draw(func(p *ui.Painter, r ui.Rect) {
			color := pal.textSecondary
			if hovered {
				color = pal.text
			}
			draw(p, r, color)
		})
	}
	row.Children(func() {
		grip := ui.Box().Key("grip").Style(s.Width(22), s.Height(28), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorGrab)).Label(fmt.Sprintf("カード%dをドラッグで移動", index+1)).Drag(manuscriptDrag{id})
		grip.Children(func() {
			ui.Icon(canvasGlyphs["grip"]).Style(s.Width(15), s.Height(15), s.TextColor(pal.textSecondary.Alpha(.7)))
		})
		ui.Text(fmt.Sprint(index+1)).Style(s.FontSize(11), s.TextColor(faint), s.MinWidth(14), s.NoShrink(true))
		excerpt := strings.Join(strings.Fields(card.Text), " ")
		if excerpt == "" {
			excerpt = "空のカード"
		}
		excerpt = string([]rune(excerpt)[:min(160, len([]rune(excerpt)))])
		ui.Column().Key("excerpt").Style(s.Grow(1), s.MinWidth(0), s.Padding(1, 2)).Children(func() {
			if name := cardManuscriptName(card); name != "" {
				ui.Text(name).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(ink), s.LineHeight(1.65))
			}
			ui.Text(excerpt).Style(s.FontSize(12), s.TextColor(ink), s.LineHeight(1.65), s.MaxLines(3), s.Width(s.Fill))
		})
		action := "原稿から除外"
		if excluded {
			action = "原稿に戻す"
		}
		icon(fmt.Sprintf("カード%dを%s", index+1, action), 24, func(p *ui.Painter, r ui.Rect, color s.Color) {
			if excluded {
				color = pal.accentStrong
			}
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			var circle ui.Path
			circle.Circle(cx, cy, 5.25*15/16)
			p.StrokePath(&circle, 1.3, color)
			p.Line(cx-2.5, cy, cx+2.5, cy, 1.3, color)
			if excluded {
				p.Line(cx, cy-2.5, cx, cy+2.5, 1.3, color)
			}
		}).Tooltip(action).OnClick(func() { m.excluded[id] = !m.excluded[id]; a.bumpScreen() })
		ui.Column().Key("move").Style(s.Gap(2), s.NoShrink(true)).Children(func() {
			chevron := func(label, glyph string, disabled bool, target func() string) {
				attrs := []s.Attr{s.Width(22), s.Height(22), buttonRadius(4), s.TextColor(pal.textSecondary)}
				if !disabled {
					attrs = append(attrs, s.Hover(s.TextColor(pal.text)))
				} else {
					attrs = append(attrs, s.Opacity(float32(.38)))
				}
				b := ui.ButtonBase().Key(label).Label(label).Style(attrs...).Disabled(disabled)
				b.OnClick(func() { move(target()) }).Children(func() {
					ui.Icon(canvasGlyphs[glyph]).Style(s.Width(13), s.Height(13))
				})
			}
			chevron(fmt.Sprintf("カード%dを上へ", index+1), "chevronUp", index == 0, func() string { return m.order[index-1] })
			chevron(fmt.Sprintf("カード%dを下へ", index+1), "chevronDown", index == len(m.order)-1, func() string { return m.order[index+1] })
		})
	})
}
