package main

import (
	"math"

	"thennative/internal/document"
)

// addBoardEdge stores no sides, as the fixed Then's createCanvasEdge: the
// sides follow the cards as they move (automaticEdgeSides).
func (a *application) addBoardEdge(board document.CanvasBoardInfo, from, to document.CanvasCard) {
	edge := document.CanvasEdge{FromNode: from.ID, ToNode: to.ID, Connector: "arrow"}
	a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{After: edge}, nil)
}

// connectBoardCard is a click on a card with the edge tool: the first picks
// where the edge starts, the second adds it and goes back to selecting.
func (a *application) connectBoardCard(board document.CanvasBoardInfo, card document.CanvasCard) {
	if a.home.boardFrom == "" {
		a.home.boardFrom = card.ID
		a.home.boardSelection, a.home.boardEdge = map[string]bool{card.ID: true}, ""
		a.home.view.status = "接続先のカードをクリック"
		return
	}
	if a.home.boardFrom != card.ID {
		for _, from := range board.Cards {
			if from.ID == a.home.boardFrom && a.applyBoardChanges(board, nil, &document.CanvasEdgeChange{After: document.CanvasEdge{FromNode: from.ID, ToNode: card.ID, Connector: "arrow"}}, nil) {
				a.home.view.status = "接続線を作成しました"
			}
		}
	}
	a.home.boardFrom, a.home.view.tool = "", ""
	a.home.boardSelection, a.home.boardEdge = map[string]bool{card.ID: true}, ""
}

type canvasPoint struct{ x, y float32 }

func canvasCardSize(card document.CanvasCard) (float32, float32) {
	return max(1, card.Width), max(1, card.Height)
}

func canvasEdgeSides(from, to document.CanvasCard) (string, string) {
	fromW, fromH := canvasCardSize(from)
	toW, toH := canvasCardSize(to)
	dx, dy := to.X+toW/2-from.X-fromW/2, to.Y+toH/2-from.Y-fromH/2
	if math.Abs(float64(dx)) >= math.Abs(float64(dy)) {
		if dx >= 0 {
			return "right", "left"
		}
		return "left", "right"
	}
	if dy >= 0 {
		return "bottom", "top"
	}
	return "top", "bottom"
}

func canvasAnchor(card document.CanvasCard, side string) (point, normal canvasPoint) {
	width, height := canvasCardSize(card)
	switch side {
	case "top":
		return canvasPoint{card.X + width/2, card.Y}, canvasPoint{0, -1}
	case "bottom":
		return canvasPoint{card.X + width/2, card.Y + height}, canvasPoint{0, 1}
	case "left":
		return canvasPoint{card.X, card.Y + height/2}, canvasPoint{-1, 0}
	default:
		return canvasPoint{card.X + width, card.Y + height/2}, canvasPoint{1, 0}
	}
}

type canvasCurve struct {
	start, p1, p2, end, mid canvasPoint
}

// canvasEdgeCurve is the fixed Then's edgePath: 6 DIP off the cards, with
// control points 56 to 180 DIP out, 0.42 of the distance; the label and the
// floating bar sit on the midpoint of the chord.
func canvasEdgeCurve(from, to document.CanvasCard, edge document.CanvasEdge) canvasCurve {
	startSide, endSide := canvasEdgeSides(from, to)
	startAnchor, sn := canvasAnchor(from, cmpOr(edge.FromSide, startSide))
	endAnchor, en := canvasAnchor(to, cmpOr(edge.ToSide, endSide))
	start := canvasPoint{startAnchor.x + sn.x*6, startAnchor.y + sn.y*6}
	end := canvasPoint{endAnchor.x + en.x*6, endAnchor.y + en.y*6}
	distance := float32(math.Hypot(float64(end.x-start.x), float64(end.y-start.y)))
	offset := max(56, min(180, distance*.42))
	p1 := canvasPoint{start.x + sn.x*offset, start.y + sn.y*offset}
	p2 := canvasPoint{end.x + en.x*offset, end.y + en.y*offset}
	return canvasCurve{start, p1, p2, end, canvasPoint{(start.x + end.x) / 2, (start.y + end.y) / 2}}
}

func canvasPortCenter(card document.CanvasCard, side string) canvasPoint {
	anchor, normal := canvasAnchor(card, side)
	return canvasPoint{anchor.x + normal.x*4, anchor.y + normal.y*4}
}

func canvasDraftEdgeCurve(from document.CanvasCard, fromSide string, end canvasPoint) canvasCurve {
	startAnchor, sn := canvasAnchor(from, fromSide)
	start := canvasPoint{startAnchor.x + sn.x*6, startAnchor.y + sn.y*6}
	distance := float32(math.Hypot(float64(end.x-start.x), float64(end.y-start.y)))
	offset := max(36, min(140, distance*.4))
	p1 := canvasPoint{start.x + sn.x*offset, start.y + sn.y*offset}
	p2 := canvasPoint{end.x - (end.x-start.x)*.25, end.y - (end.y-start.y)*.25}
	return canvasCurve{start, p1, p2, end, canvasPoint{(start.x + end.x) / 2, (start.y + end.y) / 2}}
}

// findConnectTarget resolves which card (and side) a dragged connection
// endpoint snaps to: first checking nearby edge ports, then any card body
// under the pointer.
func findConnectTarget(cards []document.CanvasCard, hidden map[string]bool, fromID string, wp canvasPoint, portRadius float32) (toID, toSide string) {
	sides := []string{"top", "right", "bottom", "left"}
	bestDist := portRadius
	for _, card := range cards {
		if card.ID == fromID || hidden[card.ID] {
			continue
		}
		for _, side := range sides {
			c := canvasPortCenter(card, side)
			d := float32(math.Hypot(float64(wp.x-c.x), float64(wp.y-c.y)))
			if d <= bestDist {
				bestDist = d
				toID, toSide = card.ID, side
			}
		}
	}
	if toID != "" {
		return toID, toSide
	}
	const margin = float32(8)
	// Prefer non-group cards over background groups, topmost (later in slice) first.
	for pass := 0; pass < 2; pass++ {
		wantGroup := pass == 1
		for i := len(cards) - 1; i >= 0; i-- {
			card := cards[i]
			if card.ID == fromID || hidden[card.ID] || (card.Type == "group") != wantGroup {
				continue
			}
			w, h := canvasCardSize(card)
			if wp.x < card.X-margin || wp.x > card.X+w+margin || wp.y < card.Y-margin || wp.y > card.Y+h+margin {
				continue
			}
			bestSide := "left"
			best := float32(math.Inf(1))
			for _, side := range sides {
				anchor, _ := canvasAnchor(card, side)
				d := float32(math.Hypot(float64(wp.x-anchor.x), float64(wp.y-anchor.y)))
				if d < best {
					best = d
					bestSide = side
				}
			}
			return card.ID, bestSide
		}
	}
	return "", ""
}

// at returns the curve's point at t.
func (k canvasCurve) at(t float32) canvasPoint {
	u := 1 - t
	a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
	return canvasPoint{a*k.start.x + b*k.p1.x + c*k.p2.x + d*k.end.x, a*k.start.y + b*k.p1.y + c*k.p2.y + d*k.end.y}
}

// distance is how far p is from the curve, measured on 32 chords.
func (k canvasCurve) distance(p canvasPoint) float32 {
	best := float32(math.Inf(1))
	prev := k.start
	for i := 1; i <= 32; i++ {
		next := k.at(float32(i) / 32)
		dx, dy := next.x-prev.x, next.y-prev.y
		t := float32(0)
		if l := dx*dx + dy*dy; l > 0 {
			t = max(0, min(1, ((p.x-prev.x)*dx+(p.y-prev.y)*dy)/l))
		}
		qx, qy := prev.x+t*dx-p.x, prev.y+t*dy-p.y
		best = min(best, float32(math.Hypot(float64(qx), float64(qy))))
		prev = next
	}
	return best
}

func canvasConnector(edge document.CanvasEdge) string {
	if edge.Connector != "" {
		return edge.Connector
	}
	if edge.FromEnd == "arrow" && edge.ToEnd == "arrow" {
		return "bidirectional"
	}
	if edge.ToEnd == "none" && edge.FromEnd != "arrow" {
		return "line"
	}
	return "arrow"
}
