package document

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type CanvasBoardInfo struct {
	Root, Path, Name string
	UpdatedAt        int64
	Cards            []CanvasCard
	Edges            []CanvasEdge
	raw              string
}

type CanvasHeading struct {
	Line    int    `json:"line"`
	BlockID string `json:"blockId"`
	Title   string `json:"title"`
}

type CanvasEdge struct {
	ID        string `json:"id"`
	FromNode  string `json:"fromNode"`
	FromSide  string `json:"fromSide,omitempty"`
	ToNode    string `json:"toNode"`
	ToSide    string `json:"toSide,omitempty"`
	Connector string `json:"connector,omitempty"`
	Label     string `json:"label,omitempty"`
	FromEnd   string `json:"fromEnd,omitempty"`
	ToEnd     string `json:"toEnd,omitempty"`
}

type CanvasCard struct {
	ID      string        `json:"id"`
	Type    string        `json:"type"`
	Post    string        `json:"post,omitempty"`
	Text    string        `json:"text,omitempty"`
	Label   string        `json:"label,omitempty"`
	File    string        `json:"file,omitempty"`
	Subpath string        `json:"subpath,omitempty"`
	Heading CanvasHeading `json:"thenHeading,omitzero"`
	// Title, Color, WritingMode and FontSource are a text card's display
	// settings, as the fixed Then's CanvasTextNode stores them.
	Title       string `json:"title,omitempty"`
	Color       string `json:"color,omitempty"`
	WritingMode string `json:"writingMode,omitempty"`
	FontSource  string `json:"fontSource,omitempty"`
	// ThreadParent, ThreadOrder and ThreadCollapsed put a text card in
	// another's thread (canvasThreads.ts).
	ThreadParent    string  `json:"threadParentId,omitempty"`
	ThreadOrder     float64 `json:"threadOrder,omitempty"`
	ThreadCollapsed bool    `json:"threadCollapsed,omitempty"`
	// Scope, SourcePath, Name, Kind, Size and Imported describe a reference
	// card (CanvasReferenceNode in canvasTypes.ts).
	Scope      string  `json:"scope,omitempty"`
	SourcePath string  `json:"sourcePath,omitempty"`
	Name       string  `json:"name,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Size       int64   `json:"size,omitempty"`
	Imported   bool    `json:"imported,omitempty"`
	X          float32 `json:"x"`
	Y          float32 `json:"y"`
	Width      float32 `json:"width"`
	Height     float32 `json:"height"`
}

func CanvasBoards(root string) []CanvasBoardInfo {
	var boards []CanvasBoardInfo
	dir := boardsDir(root)
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".canvas" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if board, err := ReadCanvasBoard(root, path); err == nil {
			boards = append(boards, board)
		}
	}
	sortBoards(boards, readBoardOrder(dir))
	return boards
}

func (s PostStore) PostBoards() []CanvasBoardInfo {
	boards := CanvasBoards(s.root)
	if isLibraryRoot(s.root) {
		works, _ := LibraryProjectPaths(s.root)
		for _, work := range works {
			boards = append(boards, CanvasBoards(work)...)
		}
	}
	return boards
}

func ReadCanvasBoard(root, path string) (CanvasBoardInfo, error) {
	board := CanvasBoardInfo{Root: root, Path: path, Name: strings.TrimSuffix(filepath.Base(path), ".canvas")}
	raw, _, err := ReadContents(path)
	if err != nil {
		return board, err
	}
	var stored struct {
		Nodes []json.RawMessage
		Edges []json.RawMessage
		Then  struct {
			Name      string
			UpdatedAt float64
		}
	}
	board.raw = raw
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return board, err
	}
	for _, node := range stored.Nodes {
		var card CanvasCard
		if json.Unmarshal(node, &card) == nil && card.ID != "" {
			board.Cards = append(board.Cards, card)
		}
	}
	for _, value := range stored.Edges {
		var edge CanvasEdge
		if json.Unmarshal(value, &edge) == nil && edge.ID != "" {
			board.Edges = append(board.Edges, edge)
		}
	}
	board.UpdatedAt = int64(stored.Then.UpdatedAt)
	if name := strings.TrimSpace(stored.Then.Name); name != "" {
		board.Name = name
	}
	return board, nil
}

// CreateIdeaBoard makes a board named "Idea Board".
func CreateIdeaBoard(root string) (CanvasBoardInfo, error) { return CreateCanvasBoard(root, "") }

type CanvasCardChange struct{ Before, After CanvasCard }
type CanvasEdgeChange struct{ Before, After CanvasEdge }

var canvasWrites sync.Mutex

func (b CanvasBoardInfo) ChangePostCard(previous, next CanvasCard) (CanvasBoardInfo, error) {
	return b.Change([]CanvasCardChange{{previous, next}}, nil)
}

// Restore uses a complete snapshot so history also restores unknown fields and
// the original positions of cards and edges in the JSON arrays.
func (b CanvasBoardInfo) Restore(snapshot CanvasBoardInfo) (CanvasBoardInfo, error) {
	canvasWrites.Lock()
	defer canvasWrites.Unlock()
	if b.Path != snapshot.Path {
		return b, errors.New("別のボードの履歴です")
	}
	file, err := b.currentFile()
	if err != nil {
		return b, err
	}
	if err := file.SaveContents(snapshot.raw); err != nil {
		return b, err
	}
	return snapshot, nil
}

func (b CanvasBoardInfo) currentFile() (File, error) {
	raw, file, err := ReadContents(b.Path)
	if err != nil {
		return File{}, err
	}
	if raw != b.raw {
		return File{}, errors.New("ボードがほかで変更されました")
	}
	return file, nil
}

// Change commits all card and edge edits together, keeping unknown JSON fields.
func (b CanvasBoardInfo) Change(cards []CanvasCardChange, change *CanvasEdgeChange) (CanvasBoardInfo, error) {
	return b.edit(func(nodes, edges []json.RawMessage) ([]json.RawMessage, []json.RawMessage, error) {
		var err error
		for _, card := range cards {
			nodes, edges, err = changeCanvasCard(nodes, edges, card.Before, card.After)
			if err != nil {
				return nil, nil, err
			}
		}
		if change != nil {
			edges, err = changeCanvasEdge(nodes, edges, *change)
		}
		return nodes, edges, err
	})
}

// Duplicate copies the cards with every stored field, offset by (dx, dy), and
// the edges whose ends are both copied, as the fixed Then's duplicateSelection.
// It returns the board and the copies' IDs in board order.
func (b CanvasBoardInfo) Duplicate(ids []string, dx, dy float32) (CanvasBoardInfo, []string, error) {
	var copies []string
	updated, err := b.edit(func(nodes, edges []json.RawMessage) ([]json.RawMessage, []json.RawMessage, error) {
		picked := map[string]string{}
		var sources []map[string]json.RawMessage
		for _, raw := range nodes {
			var card CanvasCard
			var fields map[string]json.RawMessage
			if json.Unmarshal(raw, &card) != nil || json.Unmarshal(raw, &fields) != nil || !slices.Contains(ids, card.ID) || picked[card.ID] != "" {
				continue
			}
			prefix := "node"
			if card.Type == "group" || card.Type == "reference" {
				prefix = card.Type
			}
			picked[card.ID] = prefix + "-" + postRandom(8)
			sources = append(sources, fields)
		}
		if len(sources) == 0 {
			return nil, nil, errors.New("複製するカードがありません")
		}
		for _, fields := range sources {
			var card CanvasCard
			raw, _ := json.Marshal(fields)
			_ = json.Unmarshal(raw, &card)
			patch := map[string]any{"id": picked[card.ID], "x": card.X + dx, "y": card.Y + dy}
			var parent string
			if json.Unmarshal(fields["threadParentId"], &parent) == nil && parent != "" {
				if copied := picked[parent]; copied != "" {
					patch["threadParentId"] = copied
				} else {
					patch["threadParentId"], patch["threadOrder"] = nil, nil
				}
			}
			node, err := patchPost(string(raw), patch)
			if err != nil {
				return nil, nil, err
			}
			nodes = append(nodes, json.RawMessage(node))
			copies = append(copies, picked[card.ID])
		}
		for _, raw := range slices.Clone(edges) {
			var edge CanvasEdge
			if json.Unmarshal(raw, &edge) != nil || picked[edge.FromNode] == "" || picked[edge.ToNode] == "" {
				continue
			}
			copied, err := patchPost(string(raw), map[string]any{"id": "edge-" + postRandom(8), "fromNode": picked[edge.FromNode], "toNode": picked[edge.ToNode]})
			if err != nil {
				return nil, nil, err
			}
			edges = append(edges, json.RawMessage(copied))
		}
		return nodes, edges, nil
	})
	if err != nil {
		return b, nil, err
	}
	return updated, copies, nil
}

// Rename sets the board's name, as the fixed Then's rename modal does, keeping
// its cards, edges and unknown fields.
func (b CanvasBoardInfo) Rename(name string) (CanvasBoardInfo, error) {
	if name = strings.TrimSpace(name); name == "" {
		name = "Idea Board"
	}
	return b.editMeta(map[string]any{"name": name}, func(nodes, edges []json.RawMessage) ([]json.RawMessage, []json.RawMessage, error) {
		return nodes, edges, nil
	})
}

func (b CanvasBoardInfo) edit(change func(nodes, edges []json.RawMessage) ([]json.RawMessage, []json.RawMessage, error)) (CanvasBoardInfo, error) {
	return b.editMeta(nil, change)
}

func (b CanvasBoardInfo) editMeta(meta map[string]any, change func(nodes, edges []json.RawMessage) ([]json.RawMessage, []json.RawMessage, error)) (CanvasBoardInfo, error) {
	canvasWrites.Lock()
	defer canvasWrites.Unlock()
	file, err := b.currentFile()
	if err != nil {
		return b, err
	}
	var stored map[string]json.RawMessage
	if err := json.Unmarshal([]byte(b.raw), &stored); err != nil || stored == nil {
		return b, errors.New("ボードを読み込めませんでした")
	}
	var nodes []json.RawMessage
	if err := json.Unmarshal(stored["nodes"], &nodes); err != nil {
		return b, err
	}
	var edges []json.RawMessage
	if raw := stored["edges"]; len(raw) != 0 {
		if err := json.Unmarshal(raw, &edges); err != nil {
			return b, err
		}
	}
	nodes, edges, err = change(nodes, edges)
	if err != nil {
		return b, err
	}
	stored["nodes"], err = json.Marshal(nodes)
	if err != nil {
		return b, err
	}
	if edges == nil {
		edges = []json.RawMessage{}
	}
	stored["edges"], err = json.Marshal(edges)
	if err != nil {
		return b, err
	}
	if info := stored["then"]; len(info) > 0 && string(info) != "null" || meta != nil {
		if len(info) == 0 || string(info) == "null" {
			info = json.RawMessage("{}")
		}
		fields := map[string]any{"updatedAt": time.Now().UnixMilli()}
		for key, value := range meta {
			fields[key] = value
		}
		updated, err := patchPost(string(info), fields)
		if err != nil {
			return b, err
		}
		stored["then"] = json.RawMessage(updated)
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return b, err
	}
	if err := file.SaveContents(string(data) + "\n"); err != nil {
		return b, err
	}
	return ReadCanvasBoard(b.Root, b.Path)
}

func changeCanvasCard(nodes, edges []json.RawMessage, previous, next CanvasCard) ([]json.RawMessage, []json.RawMessage, error) {
	if previous.ID == "" {
		next.ID = next.Type + "-" + postRandom(8)
		node, err := json.Marshal(next)
		if err != nil {
			return nil, nil, err
		}
		return append(nodes, node), edges, nil
	}
	index := slices.IndexFunc(nodes, func(node json.RawMessage) bool {
		var card CanvasCard
		return json.Unmarshal(node, &card) == nil && card == previous
	})
	if index < 0 {
		return nil, nil, errors.New("カードがほかで変更されました")
	}
	if next.ID == "" {
		for i, raw := range nodes {
			var child CanvasCard
			if json.Unmarshal(raw, &child) == nil && child.ThreadParent == previous.ID {
				if patched, err := patchPost(string(raw), map[string]any{"threadParentId": nil, "threadOrder": nil}); err == nil {
					nodes[i] = json.RawMessage(patched)
				}
			}
		}
		edges = slices.DeleteFunc(edges, func(raw json.RawMessage) bool {
			var edge CanvasEdge
			return json.Unmarshal(raw, &edge) == nil && (edge.FromNode == previous.ID || edge.ToNode == previous.ID)
		})
		return slices.Delete(nodes, index, index+1), edges, nil
	}
	if next.Type == "file" && previous.Type != "file" {
		// convertCardsToFiles: the card becomes a file card with its ID,
		// place, size and color, and nothing else of the text card.
		node := map[string]any{"id": next.ID, "type": "file", "x": next.X, "y": next.Y, "width": next.Width, "height": next.Height, "file": next.File}
		if next.Color != "" {
			node["color"] = next.Color
		}
		raw, err := json.Marshal(node)
		if err != nil {
			return nil, nil, err
		}
		nodes[index] = raw
		return nodes, edges, nil
	}
	fields := map[string]any{"x": next.X, "y": next.Y, "width": next.Width, "height": next.Height}
	if previous.Type != next.Type {
		fields["type"], fields["post"], fields["text"] = next.Type, next.Post, nil
		if next.Type == "text" {
			fields["post"], fields["text"] = nil, next.Text
		}
	} else if next.Text != previous.Text {
		fields["text"] = next.Text
	}
	if next.Label != previous.Label {
		fields["label"] = next.Label
	}
	for key, values := range map[string][2]string{
		"title": {previous.Title, next.Title}, "color": {previous.Color, next.Color},
		"writingMode": {previous.WritingMode, next.WritingMode}, "fontSource": {previous.FontSource, next.FontSource},
	} {
		if values[0] != values[1] {
			fields[key] = values[1]
			if values[1] == "" {
				fields[key] = nil
			}
		}
	}
	if next.ThreadParent != previous.ThreadParent {
		fields["threadParentId"] = next.ThreadParent
		if next.ThreadParent == "" {
			fields["threadParentId"] = nil
		}
	}
	if next.ThreadOrder != previous.ThreadOrder {
		fields["threadOrder"] = next.ThreadOrder
		if next.ThreadOrder == 0 {
			fields["threadOrder"] = nil
		}
	}
	if next.ThreadCollapsed != previous.ThreadCollapsed {
		fields["threadCollapsed"] = next.ThreadCollapsed
		if !next.ThreadCollapsed {
			fields["threadCollapsed"] = nil
		}
	}
	node, err := patchPost(string(nodes[index]), fields)
	if err != nil {
		return nil, nil, err
	}
	nodes[index] = json.RawMessage(node)
	return nodes, edges, nil
}

func changeCanvasEdge(nodes, edges []json.RawMessage, change CanvasEdgeChange) ([]json.RawMessage, error) {
	before, after := change.Before, change.After
	if before.ID == "" {
		nodeExists := func(id string) bool {
			return slices.ContainsFunc(nodes, func(raw json.RawMessage) bool {
				var card CanvasCard
				return json.Unmarshal(raw, &card) == nil && card.ID == id
			})
		}
		if after.FromNode == after.ToNode || !nodeExists(after.FromNode) || !nodeExists(after.ToNode) {
			return nil, errors.New("接続するカードが見つかりません")
		}
		after.ID = "edge-" + postRandom(8)
		raw, err := json.Marshal(after)
		return append(edges, raw), err
	}
	index := slices.IndexFunc(edges, func(raw json.RawMessage) bool {
		var edge CanvasEdge
		return json.Unmarshal(raw, &edge) == nil && edge == before
	})
	if index < 0 {
		return nil, errors.New("接続線がほかで変更されました")
	}
	if after.ID == "" {
		return slices.Delete(edges, index, index+1), nil
	}
	value, err := patchPost(string(edges[index]), map[string]any{"connector": after.Connector, "label": after.Label, "fromEnd": nil, "toEnd": nil})
	edges[index] = json.RawMessage(value)
	return edges, err
}
