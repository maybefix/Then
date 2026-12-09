package main

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"thennative/internal/brand"
	"thennative/internal/document"
	"thennative/internal/notation"
)

type ideaBoardPlace struct {
	board document.CanvasBoardInfo
	card  string
}

func (a *application) openIdeaBoard(board document.CanvasBoardInfo, card string) {
	if a.project == nil || a.navigationDisabled() || a.activeComposing() {
		return
	}
	if detached := a.home.detachedBoard; detached != nil && samePath(board.Path, detached.board.home.board.Path) {
		detached.board.home.boardSelected = card
		detached.board.bumpScreen()
		detached.window.Focus()
		return
	}
	latest, err := document.ReadCanvasBoard(board.Root, board.Path)
	if err != nil {
		a.showToast(err.Error())
		return
	}
	if !samePath(board.Root, a.project.Path) {
		project, err := a.readWorkspace(board.Root)
		if err != nil {
			a.showToast(err.Error())
			return
		}
		a.enterProject(project, "", false)
	}
	a.updateIdeas(true)
	a.commitCorkboardEdit()
	a.corkboard.open = false
	a.home.canvas, a.home.board = true, &latest
	a.home.boardSelected = card
	a.home.boardSelection, a.home.boardEdge = nil, ""
	a.home.view.tool, a.home.boardFrom = "", ""
	a.home.boardUndo, a.home.boardRedo = nil, nil
	a.home.view.bumpSelection()
	a.bumpApp()
}

// createIdeaBoard asks for the new board's name, as openCreateModal, with
// "<作品名> ボード" to start from.
func (a *application) createIdeaBoard() {
	if a.project == nil || a.navigationDisabled() {
		return
	}
	v := &a.home.view
	v.modal, v.modalDraft, v.focusEdit, v.boardMenu = "create", a.scopeName()+" ボード", true, false
	a.bumpScreen()
}

func (a *application) applyBoardCard(board document.CanvasBoardInfo, current, next document.CanvasCard) bool {
	return a.applyBoardChanges(board, []document.CanvasCardChange{{Before: current, After: next}}, nil, nil)
}

type boardHistory struct {
	snapshot document.CanvasBoardInfo
	posts    []document.Post
	made     []madeManuscript // manuscripts the step made, trashed if it is undone
	restore  func() error
}

func (a *application) applyBoardChanges(board document.CanvasBoardInfo, cards []document.CanvasCardChange, edge *document.CanvasEdgeChange, posts []document.Post) bool {
	updated, err := board.Change(cards, edge)
	if err != nil {
		a.showToast(err.Error())
		if latest, readErr := document.ReadCanvasBoard(board.Root, board.Path); readErr == nil {
			a.home.board = &latest
			a.home.boardUndo, a.home.boardRedo = nil, nil
			a.bumpScreen()
		}
		return false
	}
	a.commitBoard(board, updated, posts)
	return true
}

func (a *application) commitBoard(before, updated document.CanvasBoardInfo, posts []document.Post) {
	a.home.boardUndo = append(a.home.boardUndo, boardHistory{snapshot: before, posts: posts})
	if len(a.home.boardUndo) > 50 {
		a.home.boardUndo = a.home.boardUndo[1:]
	}
	a.home.boardRedo = nil
	a.home.board = &updated
	a.ideas.boards = nil
	a.bumpScreen()
}

func (a *application) stepBoardHistory(redo bool) {
	from, to := &a.home.boardUndo, &a.home.boardRedo
	if redo {
		from, to = to, from
	}
	if a.home.board == nil || len(*from) == 0 {
		return
	}
	entry := (*from)[len(*from)-1]
	before := *a.home.board
	var rollback func() error
	var err error
	if len(entry.posts) != 0 {
		if redo {
			err = entry.restore()
			rollback = func() error { _, err := a.ideas.store.DeleteMany(entry.posts); return err }
		} else {
			rollback, err = a.ideas.store.DeleteMany(entry.posts)
		}
		if err != nil {
			a.showToast(err.Error())
			return
		}
	}
	updated, err := before.Restore(entry.snapshot)
	if err != nil {
		if rollback != nil {
			err = errors.Join(err, rollback())
		}
		a.showToast(err.Error())
		return
	}
	*from = (*from)[:len(*from)-1]
	*to = append(*to, boardHistory{snapshot: before, posts: entry.posts, restore: rollback, made: entry.made})
	if !redo && len(entry.made) > 0 {
		defer a.trashUnchangedManuscripts(entry.made)
	}
	a.home.board = &updated
	a.home.view.editing, a.home.boardEdge = "", ""
	a.home.boardSelection = nil
	a.home.view.styleOpen = false
	a.updateIdeas(true)
	a.refreshOtherCanvasPosts()
	a.home.view.bumpSelection()
	a.bumpScreen()
}

func (a *application) convertBoardPosts(board document.CanvasBoardInfo, cards []document.CanvasCard) {
	var changes []document.CanvasCardChange
	var bodies []string
	for _, card := range cards {
		if card.Type == "text" && strings.TrimSpace(card.Text) != "" {
			bodies = append(bodies, card.Text)
			changes = append(changes, document.CanvasCardChange{Before: card, After: card})
		}
	}
	if len(changes) == 0 {
		return
	}
	store := a.ideas.store
	posts, err := store.CreateMany(bodies, time.Now())
	if !a.finishPost(err) {
		return
	}
	for i, post := range posts {
		next := &changes[i].After
		next.Type, next.Post, next.Text = "post", post.ID, ""
		next.ThreadParent, next.ThreadOrder, next.ThreadCollapsed = "", 0, false
	}
	changes = append(changes, releaseThreadChildren(board.Cards, changes)...)
	if !a.applyBoardChanges(board, changes, nil, posts) {
		if _, err := store.DeleteMany(posts); err != nil {
			a.showToast(err.Error())
		}
		a.updateIdeas(true)
		return
	}
	a.showToast("カードを投稿にしました")
}

func (a *application) selectBoardCard(id string, additive bool) {
	if !additive || a.home.boardSelection == nil {
		a.home.boardSelection = map[string]bool{id: true}
		a.home.boardFirst = id
	} else if a.home.boardSelection[id] {
		delete(a.home.boardSelection, id)
	} else {
		a.home.boardSelection[id] = true
	}
	a.home.boardEdge = ""
	a.home.view.bumpSelection()
}

func canvasHeadingID(line string, level int) string {
	// JavaScript XOR produces a signed 32-bit value before floating-point multiplication.
	a, b := uint32(0x811c9dc5), uint32(0xc2b2ae35)
	multiply := func(value uint32, unit uint16, factor float64) uint32 {
		product := float64(int32(value^uint32(unit))) * factor
		return uint32(int64(math.Mod(product, 1<<32)))
	}
	for _, unit := range utf16.Encode([]rune("L|heading|" + strconv.Itoa(level) + "||" + line)) {
		a = multiply(a, unit, 0x01000193)
		b = multiply(b, unit, 0x85ebca77)
	}
	return fmt.Sprintf("%08x%08x", a, b)
}

func resolveBoardHeading(body string, location document.CanvasHeading) (notation.Heading, string, bool) {
	headings, lines := notation.Headings(body), strings.Split(body, "\n")
	index, byID, byTitle, ids, titles := -1, -1, -1, 0, 0
	for i, heading := range headings {
		if location.BlockID != "" && canvasHeadingID(lines[heading.Line], heading.Level) == location.BlockID {
			if heading.Line+1 == location.Line {
				index = i
				break
			}
			byID, ids = i, ids+1
		}
		if heading.Title == location.Title {
			byTitle, titles = i, titles+1
		}
	}
	if index < 0 {
		switch {
		case ids == 1:
			index = byID
		case titles == 1:
			index = byTitle
		}
	}
	if index < 0 {
		return notation.Heading{}, "", false
	}
	heading := headings[index]
	end := len(lines)
	for _, next := range headings[index+1:] {
		if next.Level <= heading.Level {
			end = next.Line
			break
		}
	}
	return heading, strings.TrimSpace(strings.Join(lines[heading.Line+1:end], "\n")), true
}

func (a *application) canvasOwner() *application {
	if a.home.boardOwner != nil {
		return a.home.boardOwner
	}
	return a
}

func (a *application) refreshOtherCanvasPosts() {
	if a.home.boardOwner != nil {
		a.home.boardOwner.updateIdeas(true)
		a.home.boardOwner.bumpAll()
	} else if detached := a.home.detachedBoard; detached != nil {
		detached.board.updateIdeas(true)
		detached.board.bumpScreen()
	}
}

func (a *application) boardSource(path string) (string, error) {
	for _, tab := range a.canvasOwner().tabs {
		if samePath(tab.file.Path, path) {
			return tab.editor.Text().String(), nil
		}
	}
	body, _, err := document.Read(path)
	return body, err
}

func (a *application) dropBoardHeadings(board document.CanvasBoardInfo, dropped headingDrag, x, y float32) {
	var changes []document.CanvasCardChange
	for _, item := range dropped {
		relative, err := filepath.Rel(board.Root, item.path)
		if err != nil || !filepath.IsLocal(relative) {
			continue
		}
		body, err := a.boardSource(item.path)
		if err != nil {
			a.showToast(err.Error())
			return
		}
		section, err := sectionAt(&headingMoveFile{body: body}, item.key)
		if err != nil {
			a.showToast(err.Error())
			return
		}
		line := section.lines[0]
		title := item.key.title
		card := document.CanvasCard{
			Type: "file", File: filepath.ToSlash(relative), Subpath: "#" + title,
			Heading: document.CanvasHeading{Line: item.key.line + 1, BlockID: canvasHeadingID(line, item.key.level), Title: title},
			X:       max(0, x-150), Y: max(0, y-120), Width: 300, Height: 240,
		}
		changes = append(changes, document.CanvasCardChange{After: card})
		x, y = x+24, y+24
	}
	if len(changes) != 0 && a.applyBoardChanges(board, changes, nil, nil) {
		a.home.boardSelection = map[string]bool{}
		for _, card := range a.home.board.Cards[len(board.Cards):] {
			a.home.boardSelection[card.ID] = true
		}
		a.home.view.bumpSelection()
	}
}

func (a *application) boardFileBody(board document.CanvasBoardInfo, card document.CanvasCard) (string, string) {
	view := a.boardFileView(board, card)
	if view.missing {
		return "", "原稿が見つかりません"
	}
	return view.path, view.text
}

func (a *application) openBoardFile(path string, card document.CanvasCard) {
	owner := a.canvasOwner()
	owner.home.canvas = false
	open := func() {
		owner.openPath(path, func(tab *manuscriptTab) {
			if tab == nil || card.Heading == (document.CanvasHeading{}) {
				return
			}
			heading, _, ok := resolveBoardHeading(tab.editor.Text().String(), card.Heading)
			if ok {
				tab.editor.JumpToLine(heading.Line)
			}
		})
	}
	if a != owner {
		owner.window.Focus()
	}
	root := a.home.board.Root
	if owner.project == nil || !samePath(root, owner.project.Path) {
		project, err := owner.readWorkspace(root)
		if err != nil {
			a.showToast(err.Error())
			return
		}
		owner.enterProject(project, "", false)
	}
	open()
	owner.bumpApp()
}

type detachedCanvas struct {
	scope  string
	board  *application
	window *mygo.Window
}

func (a *application) dragToDetachedCanvas(element ui.Element) {
	if a.home.detachedBoard != nil {
		// MyGo transfers the typed value via its process-local session. The
		// advertised native representation carries no manuscript or post data.
		element.DragData(transfer.New(transfer.NewItem(transfer.Bytes("application/x-then-native-canvas", []byte{1}))))
	}
}

func (a *application) detachBoard() {
	if a.home.board == nil {
		return
	}
	if a.home.detachedBoard != nil {
		a.home.detachedBoard.window.Focus()
		return
	}
	board := &application{project: a.project, settings: a.settings}
	board.ensureSignals()
	board.home.board, board.home.boardOwner = a.home.board, a
	board.home.boardSelection = a.home.boardSelection
	board.home.boardUndo, board.home.boardRedo = a.home.boardUndo, a.home.boardRedo
	board.updateIdeas(true)
	window := mygo.NewWindow(mygo.WindowOptions{Title: board.home.board.Name + " — キャンバス", Width: 960, Height: 680,
		MinWidth: 520, MinHeight: 320, Content: ui.View(board.detachedBoardView)})
	if runtime.GOOS != "windows" {
		_ = window.SetIcon(brand.AppIconPNG())
	}
	board.window = window
	detached := &detachedCanvas{a.project.Path, board, window}
	a.home.detachedBoard = detached
	a.home.canvas, a.home.board = false, nil
	a.bumpApp()
	window.OnClosed(func() {
		if a.home.detachedBoard == detached {
			a.home.detachedBoard = nil
		}
		a.updateIdeas(true)
		a.bumpAll()
	})
}

func (a *application) detachedBoardView() {
	a.ensureSignals()
	c := ui.Current()
	a.ui.ctx = c
	owner := a.canvasOwner()
	syncTheme := func() {
		c.SetZoom(float32(owner.uiScale()))
		if owner.theme == "" || owner.theme == "システム" {
			light := writingColorsForTheme("default", owner.uiFontFamily()).theme
			dark := writingColorsForTheme("dark", owner.uiFontFamily()).theme
			c.SetThemes(light, dark)
			return
		}
		c.SetTheme(writingColorsForTheme(owner.resolvedThemeID(c.Theme().Dark), owner.uiFontFamily()).theme)
	}
	syncTheme()
	if owner != nil && owner.ui.app != nil {
		ui.Watch(owner.ui.app.Get, func(_, _ uint64) { syncTheme() })
	}
	if a.toast != "" {
		a.home.view.status = a.toast
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Show(func() bool {
			_ = a.ui.screen.Get()
			return a.home.boardOutline
		}, func() {
			a.detachedBoardOutline()
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() { a.boardCanvas(true) })
	})
}

// attachBoard closes the board's window and shows the board in the main
// window again, with its selection and history.
func (a *application) attachBoard() {
	owner := a.canvasOwner()
	board := *a.home.board
	owner.home.detachedBoard = nil
	a.window.Close()
	owner.openIdeaBoard(board, "")
	if owner.home.canvas {
		owner.home.boardSelection = a.home.boardSelection
		owner.home.boardUndo, owner.home.boardRedo = a.home.boardUndo, a.home.boardRedo
		owner.home.view = a.home.view
		owner.home.view.resetSignals()
		owner.bumpApp()
	}
	owner.window.Focus()
}

func (a *application) detachedBoardOutline() {
	ui.ScrollView().Key("board outline").Style(s.Width(200), s.Height(s.Fill), s.NoShrink(true), s.Padding(8)).TrackScroll(a.scrollState("canvas:detached-outline")).Children(func() {
		ui.Dynamic(func() {
			_ = a.ui.screen.Get()
			for _, file := range a.project.TextFiles() {
				open := a.home.boardOutlineFile == file.Path
				row := homeButton(file.Title(), 24, 12, false).Key("outline:" + file.Path).Expanded(open).OnClick(func() {
					a.home.boardOutlineFile = file.Path
					if open {
						a.home.boardOutlineFile = ""
					}
					a.bumpScreen()
				})
				row.Drag(treeDrag{path: file.Path, paths: []string{file.Path}})
				if !open {
					continue
				}
				body, err := a.boardSource(file.Path)
				if err != nil {
					continue
				}
				for _, heading := range notation.Headings(body) {
					key := outlineHeadingKey{heading.Line, heading.Level, heading.Title}
					location := headingLocation{file.Path, key}
					ui.Text(heading.Title).Key(location).Style(s.Width(s.Fill), s.Padding(3, 4, 3, 10+float32(heading.Depth)*12), s.FontSize(12), s.Cursor(s.CursorGrab)).Drag(headingDrag{location})
				}
			}
			for _, ref := range document.ProjectReferenceFiles(a.project.Path) {
				if ref.Kind != "image" && ref.Kind != "pdf" {
					continue
				}
				absPath := filepath.Join(a.project.Path, filepath.FromSlash(ref.SourcePath))
				ui.Text(ref.Name).Key("ref:"+ref.SourcePath).Style(s.Width(s.Fill), s.Padding(3, 4), s.FontSize(12), s.Cursor(s.CursorGrab)).Drag(treeDrag{path: absPath, paths: []string{absPath}, reference: true})
			}
		})
	})
}

func (a *application) sourceIdeaPosts(path string, disabled bool) {
	a.updateIdeas(false)
	var posts []document.Post
	for _, post := range a.ideas.posts {
		if post.Note != nil && samePath(a.ideas.noteTargets[*post.Note][1], path) {
			posts = append(posts, post)
		}
	}
	if len(posts) == 0 {
		return
	}
	ui.Column().Style(s.Gap(3)).Children(func() {
		linkSectionHeading("元の投稿", len(posts), nil)
		for _, post := range posts {
			label, _, _ := strings.Cut(post.Body, "\n")
			ideaAction(label, 200, disabled).Key("source-post:" + post.ID).Tooltip(filepath.Base(path)).
				OnClick(func() { a.revealIdea(post.ID) })
		}
	})
}
