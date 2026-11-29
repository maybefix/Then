package main

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

type ideaBoardPlace struct {
	board document.CanvasBoardInfo
	card  string
}

func (a *application) openIdeaBoard(board document.CanvasBoardInfo, card string) {
	if a.project == nil || a.navigationDisabled() || a.activeComposing() {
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
	a.home.canvas, a.home.board = true, &latest
	a.home.boardSelected, a.home.boardEdit = card, ""
}

func (a *application) createIdeaBoard() {
	if a.project == nil || a.navigationDisabled() {
		return
	}
	board, err := document.CreateIdeaBoard(a.project.Path)
	if err != nil {
		a.showToast(err.Error())
		return
	}
	a.openIdeaBoard(board, "")
}

func (a *application) applyBoardCard(board document.CanvasBoardInfo, current, next document.CanvasCard) bool {
	updated, err := board.ChangePostCard(current, next)
	if err != nil {
		a.showToast(err.Error())
		if latest, readErr := document.ReadCanvasBoard(board.Root, board.Path); readErr == nil {
			a.home.board = &latest
		}
		return false
	}
	a.home.board = &updated
	a.ideas.boards = nil
	return true
}

func (a *application) ideaBoardView(c *ui.Context) {
	board := *a.home.board
	posts := map[string]document.Post{}
	for _, post := range a.ideas.posts {
		posts[post.ID] = post
	}
	t := c.Theme()
	width, height := c.Size()
	minX, minY := float32(0), float32(0)
	for _, card := range board.Cards {
		minX, minY = min(minX, card.X-12), min(minY, card.Y-12)
		width = max(width, card.X-minX+max(card.Width, 140)+80)
		height = max(height, card.Y-minY+max(card.Height, 84)+80)
	}
	disabled := a.navigationDisabled()
	ui.Scroll(c.Key(board.Path)).Grow(1).MinHeight(0).FillWidth().ScrollbarAxes(true, true).Children(func() {
		plane := ui.Box(c).Size(width, height).Shrink(0).Background(t.Surface).Label(board.Name)
		if !disabled {
			if _, ok := ui.DragOver[editor.PostTextDrop](plane); ok {
				plane.Border(1, t.Accent)
			}
			if dropped, ok := ui.Drop[editor.PostTextDrop](plane); ok {
				x, y, _ := plane.PointerPosition()
				if dropped.Card != "" {
					for _, card := range board.Cards {
						if card.ID == dropped.Card {
							next := card
							next.X, next.Y = x+minX-18, y+minY-12
							a.applyBoardCard(board, card, next)
							break
						}
					}
				} else if posts[dropped.ID].ID != "" {
					card := document.CanvasCard{Type: "post", Post: dropped.ID, X: x + minX, Y: y + minY, Width: 280, Height: 180}
					a.applyBoardCard(board, document.CanvasCard{}, card)
				}
			}
		}
		plane.Children(func() {
			for _, card := range board.Cards {
				a.ideaBoardCard(c.Key(card.ID), board, card, posts[card.Post], card.X-minX, card.Y-minY, disabled)
			}
		})
	})
}

func (a *application) ideaBoardCard(c *ui.Context, board document.CanvasBoardInfo, card document.CanvasCard, post document.Post, x, y float32, disabled bool) {
	t := c.Theme()
	body := cmpOr(card.Text, card.Label, card.File, card.Type)
	if card.Type == "post" {
		body = cmpOr(post.Body, "元の投稿が見つかりません")
	}
	if card.Type == "group" {
		ui.Box(c).Absolute().Left(x).Top(y).Size(max(1, card.Width), max(1, card.Height)).Border(1, t.Border).
			Children(func() { ui.Text(c, body).FontSize(11).Padding(4) })
		return
	}
	box := ui.Column(c).Absolute().Left(x).Top(y).Size(max(140, card.Width), max(84, card.Height)).
		Background(t.Background).Border(1, t.Border).Radius(7).Clip()
	if a.home.boardSelected == card.ID {
		box.Border(2, t.Accent).ScrollIntoView()
		a.home.boardSelected = ""
	}
	box.Children(func() {
		ui.Row(c).Padding(0, 4).Height(26).Shrink(0).Gap(4).AlignItems(ui.Center).Background(panelTheme(c).strong).Children(func() {
			label := "カード"
			if card.Type == "post" {
				label = "投稿カード"
			}
			handle := ui.Text(c, label).FontSize(11).Padding(0, 4).Grow(1)
			if !disabled {
				handle.Cursor(ui.CursorGrab).Drag(editor.PostTextDrop{ID: post.ID, Card: card.ID})
			}
			if card.Type == "text" || card.Type == "post" {
				ideaAction(c.Key("card action"), "…", 24, disabled).Label("カードのその他の操作").
					PopoverMenuButton(func(m *ui.Menu) {
						if card.Type == "post" {
							a.postCardMenu(m, board, card, post)
						} else if m.Item("投稿にする").Disabled(strings.TrimSpace(card.Text) == "").Chosen() {
							a.convertBoardPost(board, card)
						}
					})
			}
		})
		if a.home.boardEdit == card.ID && post.ID != "" {
			focus := a.home.boardEditFocus
			a.home.boardEditFocus = false
			ideaComposer(c.Key("card edit"), "変更を保存", &a.home.boardDraft, max(32, min(80, card.Height-80)), focus, disabled, func() {
				if strings.TrimSpace(a.home.boardDraft) != "" && a.finishPost(a.ideas.store.Edit(a.home.boardEditBase, a.home.boardDraft, time.Now())) {
					a.home.boardEdit = ""
				}
			})
			return
		}
		ui.Scroll(c).Grow(1).MinHeight(0).Padding(6).Children(func() {
			ui.Text(c, body).FontSize(13).FillWidth().MinWidth(0).LineHeight(1.5)
		})
	})
}

func (a *application) postCardMenu(m *ui.Menu, board document.CanvasBoardInfo, card document.CanvasCard, post document.Post) {
	if m.Item("元の投稿を開く").Disabled(post.ID == "").Chosen() {
		a.revealIdea(post.ID)
	}
	if m.Item("投稿を編集").Disabled(post.ID == "").Chosen() {
		a.home.boardEdit, a.home.boardDraft = card.ID, post.Body
		a.home.boardEditBase = post
		a.home.boardEditFocus = true
	}
	if post.Note != nil {
		target := a.ideas.noteTargets[*post.Note]
		if m.Item("ノートを開く").Disabled(target[1] == "").Chosen() {
			a.openIdeaNote(target[0], target[1])
		}
	}
	if m.Item("カードを削除").Chosen() {
		a.applyBoardCard(board, card, document.CanvasCard{})
	}
}

func (a *application) convertBoardPost(board document.CanvasBoardInfo, card document.CanvasCard) {
	store := a.ideas.store
	post, err := store.Create(card.Text, "", time.Now())
	if !a.finishPost(err) {
		return
	}
	next := card
	next.Type, next.Post, next.Text = "post", post.ID, ""
	if !a.applyBoardCard(board, card, next) {
		_, err := store.Delete(post)
		a.finishPost(err)
		return
	}
	a.showToastAction("カードを投稿にしました", "元に戻す", func() {
		if a.home.board == nil || !samePath(a.home.board.Path, board.Path) {
			a.showToast("同じボードを開いてから操作してください")
			return
		}
		index := slices.IndexFunc(a.home.board.Cards, func(item document.CanvasCard) bool {
			return item.ID == card.ID && item.Type == "post" && item.Post == post.ID
		})
		if index < 0 {
			return
		}
		current := a.home.board.Cards[index]
		original := card
		original.X, original.Y, original.Width, original.Height = current.X, current.Y, current.Width, current.Height
		if a.applyBoardCard(*a.home.board, current, original) {
			_, err := store.Delete(post)
			a.updateIdeas(true)
			if err != nil {
				a.showToast("カードを元に戻しました。変更された投稿は残しました")
			}
		}
	})
}

func (a *application) sourceIdeaPosts(c *ui.Context, path string, disabled bool) {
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
	ui.Column(c).Gap(3).Children(func() {
		linkSectionHeading(c, "元の投稿", len(posts), nil)
		for _, post := range posts {
			label, _, _ := strings.Cut(post.Body, "\n")
			ideaAction(c.Key(post.ID), label, 200, disabled).Tooltip(filepath.Base(path)).
				OnClick(func() { a.revealIdea(post.ID) })
		}
	})
}
