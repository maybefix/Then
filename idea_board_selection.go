package main

import (
	"strings"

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

func boardBarButton(c *ui.Context, label, icon, text string, disabled, active bool) ui.Element {
	t := c.Theme()
	width := float32(32)
	if text != "" {
		width = max(32, float32(len([]rune(text)))*12+8)
	}
	button := ui.ButtonBase(c.Key(label)).Label(label).Tooltip(label).Size(width, 30).Radius(5).Disabled(disabled).AccessSelected(active)
	ink := t.TextMuted
	switch {
	case active:
		button.Background(t.Accent)
		ink = t.AccentText
	case !disabled && (button.Hovered() || button.Focused()):
		button.Background(t.SurfaceHover)
		ink = t.Text
	}
	if disabled {
		button.Opacity(.4)
	}
	return button.Children(func() {
		if text != "" {
			ui.Text(c, text).FontSize(12).TextColor(ink).SingleLine().Role(ui.RoleNone)
		} else {
			ui.Icon(c, canvasGlyphs[icon]).Size(15, 15).TextColor(ink)
		}
	})
}

func boardBarDivider(c *ui.Context, key string) {
	ui.Box(c.Key(key)).Size(1, 18).Margin(0, 3).Shrink(0).Background(c.Theme().Border)
}

func (a *application) boardCardBar(c *ui.Context, board document.CanvasBoardInfo, selected []document.CanvasCard) {
	var changes []document.CanvasCardChange
	var ids []string
	canConvert := false
	for _, card := range selected {
		changes = append(changes, document.CanvasCardChange{Before: card})
		ids = append(ids, card.ID)
		canConvert = canConvert || card.Type == "text" && strings.TrimSpace(card.Text) != ""
	}
	boardBarButton(c, "選択を複製", "copy", "", false, false).OnClick(func() { a.duplicateBoardCards(board, ids) })
	if len(selected) == 1 {
		boardBarButton(c, "このカードから接続線を引く", "edge", "", false, false).OnClick(func() {
			a.home.view.tool, a.home.boardFrom = "edge", selected[0].ID
			a.home.view.status = "接続先のカードをクリック"
		})
	}
	boardBarDivider(c, "divider posts")
	boardBarButton(c, "投稿にする", "send", "", !canConvert, false).OnClick(func() { a.convertBoardPosts(board, selected) })
	boardBarButton(c, "この順で原稿を作る", "manuscript", "", len(manuscriptSourceCards(board, a.home.boardSelection)) == 0, false).
		OnClick(func() { a.openManuscriptDialog(board) })
	boardBarDivider(c, "divider delete")
	remove := func() {
		if a.applyBoardChanges(board, changes, nil, nil) {
			a.home.boardSelection = nil
		}
	}
	boardBarButton(c, "削除", "trash", "", false, false).OnClick(remove)
	if !c.FocusTakesText() {
		c.OnWindowShortcut(0, ui.KeyDelete, remove)
		c.OnWindowShortcut(0, ui.KeyBackspace, remove)
	}
}

func (a *application) boardEdgeBar(c *ui.Context, board document.CanvasBoardInfo, edge document.CanvasEdge) {
	for _, connector := range boardConnectors {
		current := canvasConnector(edge) == connector.value
		boardBarButton(c, connector.title, "", connector.label, false, current).OnClick(func() {
			if !current {
				next := edge
				next.Connector = connector.value
				a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{Before: edge, After: next}, nil)
			}
		})
	}
	t := c.Theme()
	input := ui.TextInput(c.Key("label:"+edge.ID), &a.home.boardEdgeDraft).Size(110, 28).FontSize(11).
		Placeholder("ラベル").Label("接続線のラベル").Border(1, t.Border).Radius(4)
	save := func() {
		if a.home.boardEdgeDraft != edge.Label {
			next := edge
			next.Label = a.home.boardEdgeDraft
			a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{Before: edge, After: next}, nil)
		}
	}
	input.OnSubmit(save)
	if input.FocusLeft() {
		save()
	}
	boardBarDivider(c, "divider delete")
	remove := func() {
		if a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{Before: edge}, nil) {
			a.home.boardEdge = ""
		}
	}
	boardBarButton(c, "接続線を削除", "trash", "", false, false).OnClick(remove)
	if !c.FocusTakesText() {
		c.OnWindowShortcut(0, ui.KeyDelete, remove)
		c.OnWindowShortcut(0, ui.KeyBackspace, remove)
	}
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
		}
		return
	}
	a.commitBoard(board, updated, nil)
	a.home.boardSelection = map[string]bool{}
	for _, id := range copies {
		a.home.boardSelection[id] = true
	}
	a.home.boardEdge = ""
}
