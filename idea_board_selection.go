package main

import (
	"strings"
	"thennative/internal/menuui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

var boardConnectors = []struct{ value, label, title string }{
	{"line", "線", "順序なしの線"},
	{"arrow", "矢印", "元のカードから先のカードへの矢印"},
	{"bidirectional", "双方向", "双方向の矢印"},
	{"dashed", "破線", "補助的なつながり"},
}

// boardMarqueeHits lists the cards the rectangle touches, in board order, as
// the fixed Then's marquee does with every node's box.
func boardMarqueeHits(cards []document.CanvasCard, x, y, width, height float32) []string {
	var hits []string
	for _, card := range cards {
		w, h := canvasCardSize(card)
		if card.X < x+width && card.X+w > x && card.Y < y+height && card.Y+h > y {
			hits = append(hits, card.ID)
		}
	}
	return hits
}

func boardBarButton(label, icon, text string, disabled, active bool) ui.Element {
	width := float32(32)
	if text != "" {
		width = max(32, float32(len([]rune(text)))*12+8)
	}
	attrs := []s.Attr{s.Width(width), s.Height(30), buttonRadius(5)}
	switch {
	case active:
		attrs = append(attrs, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	case !disabled:
		attrs = append(attrs,
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
			s.Focused(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		)
	default:
		attrs = append(attrs, s.TextColor(s.Palette.TextMuted), s.Opacity(float32(.4)))
	}
	button := ui.ButtonBase().Key(label).Label(label).Tooltip(label).Style(attrs...).Disabled(disabled).AccessSelected(active)
	return button.Children(func() {
		if text != "" {
			ui.Text(text).Style(s.FontSize(12), s.SingleLine(true)).Role(ui.RoleNone)
		} else {
			ui.Icon(canvasGlyphs[icon]).Style(s.Width(15), s.Height(15))
		}
	})
}

func boardBarDivider(key string) {
	ui.Box().Key(key).Style(s.Width(1), s.Height(18), s.Margin(0, 3), s.NoShrink(true), s.Background(s.Palette.Border))
}

const boardSendMenuWidth float32 = 62

func (a *application) boardCardBar(board document.CanvasBoardInfo, selected []document.CanvasCard) {
	c := ui.Current()
	actions := a.cardActions(board, selected)
	boardBarButton("選択を複製", "copy", "", false, false).OnClick(actions.duplicate)
	boardBarDivider("divider posts")
	sendDisabled := actions.sendDisabled
	sendOpen := ui.NewSignal(false)
	sendAttrs := []s.Attr{
		s.Width(boardSendMenuWidth), s.Height(30), buttonRadius(5),
		s.Padding(0, 6, 0, 8), s.Gap(3), s.Align(s.Center), s.Justify(s.Center),
	}
	if sendDisabled {
		sendAttrs = append(sendAttrs, s.TextColor(s.Palette.TextMuted), s.Opacity(float32(.4)))
	} else {
		sendAttrs = append(sendAttrs,
			s.TextColor(s.Palette.Text),
			s.Background(func() s.Color {
				if sendOpen.Get() {
					return s.Palette.SurfaceHover
				}
				return s.Transparent
			}),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Focused(s.Background(s.Palette.SurfaceHover)),
		)
	}
	sendBtn := ui.ButtonBase().Key("送る").Label("送る").Tooltip("投稿・原稿へ送る").
		Style(sendAttrs...).Disabled(sendDisabled).
		Children(func() {
			ui.Text("送る").Style(s.FontSize(12), s.SingleLine(true)).Role(ui.RoleNone)
			ui.Icon(canvasGlyphs["chevronDown"]).Style(s.Width(12), s.Height(12), s.NoShrink(true))
		})
	sendBtn.PopoverMenuButton(actions.send, ui.PopoverMenuButtonOptions{Open: sendOpen})
	boardBarDivider("divider delete")
	panelIconButton("idea-more", "カードの操作", 32, 30, 5, false, false).PopoverMenuButton(actions.menu)
	remove := actions.remove
	boardBarButton("削除", "trash", "", false, false).OnClick(remove)
	ui.Shortcut(0, ui.KeyDelete, func() {
		if !c.FocusTakesText() {
			remove()
		}
	})
	ui.Shortcut(0, ui.KeyBackspace, func() {
		if !c.FocusTakesText() {
			remove()
		}
	})
}

func (a *application) boardEdgeBar(board document.CanvasBoardInfo, edge document.CanvasEdge) {
	c := ui.Current()
	for _, connector := range boardConnectors {
		current := canvasConnector(edge) == connector.value
		boardBarButton(connector.title, "", connector.label, false, current).OnClick(func() {
			if !current {
				next := edge
				next.Connector = connector.value
				a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{Before: edge, After: next}, nil)
			}
		})
	}

	save := func() {
		if a.home.boardEdgeDraft != edge.Label {
			next := edge
			next.Label = a.home.boardEdgeDraft
			a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{Before: edge, After: next}, nil)
		}
	}
	input := ui.TextInput(bindField(&a.home.boardEdgeDraft)).
		Placeholder("ラベル").OnSubmit(save).
		Key("label:"+edge.ID).Style(s.Width(110), s.Height(28), s.FontSize(11), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(4)).Label("接続線のラベル")
	input.OnFocusLeave(func() {
		save()
	})
	boardBarDivider("divider delete")
	remove := func() {
		if a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{Before: edge}, nil) {
			a.home.boardEdge = ""
			a.home.view.bumpSelection()
		}
	}
	boardBarButton("接続線を削除", "trash", "", false, false).OnClick(remove)
	ui.Shortcut(0, ui.KeyDelete, func() {
		if !c.FocusTakesText() {
			remove()
		}
	})
	ui.Shortcut(0, ui.KeyBackspace, func() {
		if !c.FocusTakesText() {
			remove()
		}
	})
}

// duplicateBoardCards copies the selection 36 DIP right and down, with the
// edges between the copied cards, and selects the copies.
func (a *application) duplicateBoardCards(board document.CanvasBoardInfo, ids []string) {
	updated, copies, err := board.Duplicate(ids, 36, 36)
	if err != nil {
		a.showToast(err.Error())
		if latest, readErr := document.ReadCanvasBoard(board.Root, board.Path); readErr == nil {
			a.home.board = &latest
			a.home.boardUndo, a.home.boardRedo = nil, nil
			a.bumpScreen()
		}
		return
	}
	a.commitBoard(board, updated, nil)
	a.home.boardSelection = map[string]bool{}
	for _, id := range copies {
		a.home.boardSelection[id] = true
	}
	a.home.boardEdge = ""
	a.home.view.bumpSelection()
}

type cardMenuActions struct {
	duplicate, remove func()
	send              func(*ui.Menu)
	sendDisabled      bool
}

func (a *application) cardActions(board document.CanvasBoardInfo, selected []document.CanvasCard) cardMenuActions {
	var changes []document.CanvasCardChange
	var ids []string
	canConvert := false
	for _, card := range selected {
		changes = append(changes, document.CanvasCardChange{Before: card})
		ids = append(ids, card.ID)
		canConvert = canConvert || card.Type == "text" && strings.TrimSpace(card.Text) != ""
	}
	canManuscript := len(manuscriptSourceCards(board, a.home.boardSelection)) > 0
	remove := func() {
		if a.applyBoardChanges(board, changes, nil, nil) {
			a.home.boardSelection = nil
			a.home.view.styleOpen = false
			a.home.view.bumpSelection()
		}
	}
	send := func(m *ui.Menu) {
		a.contextMenuStyle(m)
		menuui.Item(m, "投稿にする").Disabled(!canConvert).OnClick(func() {
			a.convertBoardPosts(board, selected)
		})
		menuui.Item(m, "この順で原稿を作る").Disabled(!canManuscript).OnClick(func() {
			a.openManuscriptDialog(board)
		})
	}
	return cardMenuActions{duplicate: func() { a.duplicateBoardCards(board, ids) }, remove: remove, send: send, sendDisabled: !canConvert && !canManuscript}
}
func (actions cardMenuActions) menu(m *ui.Menu) {
	menuui.Item(m, "選択を複製").OnClick(actions.duplicate)
	m.Separator()
	actions.send(m)
	m.Separator()
	menuui.Item(m, "削除").Shortcut(0, ui.KeyDelete).OnClick(actions.remove)
}
func (a *application) cardMenu(m *ui.Menu, id string) {
	if a.home.board == nil || a.navigationDisabled() {
		return
	}
	board := *a.home.board
	if !a.home.boardSelection[id] {
		a.selectBoardCard(id, false)
	}
	var cards []document.CanvasCard
	for _, card := range board.Cards {
		if a.home.boardSelection[card.ID] {
			cards = append(cards, card)
		}
	}
	a.cardActions(board, cards).menu(m)
}
