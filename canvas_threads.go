package main

import (
	"math"
	"slices"

	"thennative/internal/document"
)

// Threads follow the fixed Then's canvasThreads.ts (6b8766b): a text card
// dropped on another's body goes under it, indented, below its thread; a
// collapsed card hides its thread.

const (
	threadDropMargin   = 20 // around a card's body, where a drop joins its thread
	threadDetachMargin = 72 // around a thread, within which a card stays in it
	threadIndent       = 28
	threadGap          = 16
)

func threadDescendants(cards []document.CanvasCard, parent string) map[string]bool {
	descendants := map[string]bool{}
	frontier := []string{parent}
	for len(frontier) > 0 {
		parents := map[string]bool{}
		for _, id := range frontier {
			parents[id] = true
		}
		frontier = nil
		for _, card := range cards {
			if card.Type == "text" && card.ThreadParent != "" && parents[card.ThreadParent] && !descendants[card.ID] {
				descendants[card.ID] = true
				frontier = append(frontier, card.ID)
			}
		}
	}
	return descendants
}

// hiddenThreadCards are the cards under a collapsed card.
func hiddenThreadCards(cards []document.CanvasCard) map[string]bool {
	text := map[string]document.CanvasCard{}
	for _, card := range cards {
		if card.Type == "text" {
			text[card.ID] = card
		}
	}
	hidden := map[string]bool{}
	for _, card := range text {
		visited := map[string]bool{card.ID: true}
		for parentID := card.ThreadParent; parentID != ""; {
			parent, ok := text[parentID]
			if !ok || visited[parent.ID] {
				break
			}
			if parent.ThreadCollapsed {
				hidden[card.ID] = true
				break
			}
			visited[parent.ID] = true
			parentID = parent.ThreadParent
		}
	}
	return hidden
}

// threadCounts are how many cards each card's thread holds, at any depth.
func threadCounts(cards []document.CanvasCard) map[string]int {
	text := map[string]document.CanvasCard{}
	for _, card := range cards {
		if card.Type == "text" {
			text[card.ID] = card
		}
	}
	counts := map[string]int{}
	for _, card := range text {
		visited := map[string]bool{card.ID: true}
		for parentID := card.ThreadParent; parentID != "" && !visited[parentID]; {
			parent, ok := text[parentID]
			if !ok {
				break
			}
			counts[parent.ID]++
			visited[parent.ID] = true
			parentID = parent.ThreadParent
		}
	}
	return counts
}

// findThreadDropTarget is the text card whose body, grown by margin, the
// moving card is dropped on: the one drawn last, then the nearest.
func findThreadDropTarget(cards []document.CanvasCard, moving string, movingIDs map[string]bool, drop canvasPoint, margin float32) string {
	descendants := threadDescendants(cards, moving)
	hidden := hiddenThreadCards(cards)
	best, bestIndex := "", -1
	bestDistance := math.Inf(1)
	for index, card := range cards {
		if card.Type != "text" || movingIDs[card.ID] || descendants[card.ID] || hidden[card.ID] ||
			drop.x < card.X-margin || drop.x > card.X+card.Width+margin || drop.y < card.Y-margin || drop.y > card.Y+card.Height+margin {
			continue
		}
		distance := math.Hypot(float64(card.X+card.Width/2-drop.x), float64(card.Y+card.Height/2-drop.y))
		if index > bestIndex || index == bestIndex && distance < bestDistance {
			best, bestIndex, bestDistance = card.ID, index, distance
		}
	}
	return best
}

// shouldDetachFromThread reports whether a card let go at release left its
// thread: the area of the thread's other cards, grown by margin, and by the
// card's height and a gap below.
func shouldDetachFromThread(cards []document.CanvasCard, id string, release canvasPoint, margin float32) bool {
	var card, parent document.CanvasCard
	for _, item := range cards {
		if item.ID == id && item.Type == "text" {
			card = item
		}
	}
	if card.ThreadParent == "" {
		return false
	}
	for _, item := range cards {
		if item.ID == card.ThreadParent && item.Type == "text" {
			parent = item
		}
	}
	if parent.ID == "" {
		return true
	}
	moving := threadDescendants(cards, card.ID)
	moving[card.ID] = true
	thread := threadDescendants(cards, parent.ID)
	thread[parent.ID] = true
	left, top := float32(math.Inf(1)), float32(math.Inf(1))
	right, bottom := float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, item := range cards {
		if thread[item.ID] && !moving[item.ID] {
			left, top = min(left, item.X), min(top, item.Y)
			right, bottom = max(right, item.X+item.Width), max(bottom, item.Y+item.Height)
		}
	}
	return !(release.x >= left-margin && release.x <= right+margin &&
		release.y >= top-margin && release.y <= bottom+card.Height+threadGap+margin)
}

// attachToThread puts the card, and its own thread, below parent's thread,
// indented, last in it, opening parent if it was collapsed.
func attachToThread(cards []document.CanvasCard, id, parentID string) []document.CanvasCard {
	ci := slices.IndexFunc(cards, func(c document.CanvasCard) bool { return c.ID == id && c.Type == "text" })
	pi := slices.IndexFunc(cards, func(c document.CanvasCard) bool { return c.ID == parentID && c.Type == "text" })
	if ci < 0 || pi < 0 || id == parentID || threadDescendants(cards, id)[parentID] {
		return cards
	}
	card, parent := cards[ci], cards[pi]
	descendants := threadDescendants(cards, id)
	moving := map[string]bool{id: true}
	for key := range descendants {
		moving[key] = true
	}
	bottom := parent.Y + parent.Height
	for key := range threadDescendants(cards, parent.ID) {
		for _, item := range cards {
			if item.ID == key && !moving[key] {
				bottom = max(bottom, item.Y+item.Height)
			}
		}
	}
	x, y := parent.X+threadIndent, bottom+threadGap
	dx, dy := x-card.X, y-card.Y
	order := float64(0)
	for _, item := range cards {
		if item.Type == "text" && item.ThreadParent == parent.ID && item.ID != id {
			order = max(order, item.ThreadOrder)
		}
	}
	next := slices.Clone(cards)
	for i, item := range next {
		switch {
		case item.ID == id:
			next[i].X, next[i].Y, next[i].ThreadParent, next[i].ThreadOrder = x, y, parent.ID, order+1
		case item.ID == parent.ID && item.ThreadCollapsed:
			next[i].ThreadCollapsed = false
		case descendants[item.ID]:
			next[i].X, next[i].Y = item.X+dx, item.Y+dy
		}
	}
	return next
}

func detachFromThread(cards []document.CanvasCard, id string) []document.CanvasCard {
	next := slices.Clone(cards)
	for i, item := range next {
		if item.ID == id && item.Type == "text" {
			next[i].ThreadParent, next[i].ThreadOrder = "", 0
		}
	}
	return next
}

// releaseThreadChildren takes the children of converted cards out of their
// threads, where they stay (convertCards).
func releaseThreadChildren(cards []document.CanvasCard, converted []document.CanvasCardChange) []document.CanvasCardChange {
	ids := map[string]bool{}
	for _, change := range converted {
		ids[change.Before.ID] = true
	}
	var changes []document.CanvasCardChange
	for _, card := range cards {
		if card.Type == "text" && ids[card.ThreadParent] && !ids[card.ID] {
			next := card
			next.ThreadParent, next.ThreadOrder = "", 0
			changes = append(changes, document.CanvasCardChange{Before: card, After: next})
		}
	}
	return changes
}

// threadChanges are the cards that differ between before and after.
func threadChanges(before, after []document.CanvasCard) []document.CanvasCardChange {
	var changes []document.CanvasCardChange
	for i := range before {
		if before[i] != after[i] {
			changes = append(changes, document.CanvasCardChange{Before: before[i], After: after[i]})
		}
	}
	return changes
}
