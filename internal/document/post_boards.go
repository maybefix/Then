package document

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type CanvasBoardInfo struct {
	Root, Path, Name string
	Cards            []CanvasCard
}

type CanvasCard struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Post   string  `json:"post,omitempty"`
	Text   string  `json:"text,omitempty"`
	Label  string  `json:"label,omitempty"`
	File   string  `json:"file,omitempty"`
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
}

func CanvasBoards(root string) []CanvasBoardInfo {
	var boards []CanvasBoardInfo
	dir := filepath.Join(root, ".then", "boards")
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
		Then  struct{ Name string }
	}
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return board, err
	}
	for _, node := range stored.Nodes {
		var card CanvasCard
		if json.Unmarshal(node, &card) == nil && card.ID != "" {
			board.Cards = append(board.Cards, card)
		}
	}
	if name := strings.TrimSpace(stored.Then.Name); name != "" {
		board.Name = name
	}
	return board, nil
}

func CreateIdeaBoard(root string) (CanvasBoardInfo, error) {
	now := time.Now().UnixMilli()
	dir := filepath.Join(root, ".then", "boards")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CanvasBoardInfo{}, err
	}
	path := filepath.Join(dir, "board-"+postRandom(8)+".canvas")
	data, err := json.Marshal(map[string]any{"nodes": []any{}, "edges": []any{},
		"then": map[string]any{"version": 1, "name": "Idea Board", "scope": "project", "createdAt": now, "updatedAt": now}})
	if err != nil {
		return CanvasBoardInfo{}, err
	}
	if err := writeFileReplacing(path, data); err != nil {
		return CanvasBoardInfo{}, err
	}
	return ReadCanvasBoard(root, path)
}

// ChangePostCard edits a single node, keeping unrelated cards, connections
// and unknown fields from the existing JSON Canvas document.
func (b CanvasBoardInfo) ChangePostCard(previous, next CanvasCard) (CanvasBoardInfo, error) {
	raw, file, err := ReadContents(b.Path)
	if err != nil {
		return b, err
	}
	var stored map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &stored); err != nil || stored == nil {
		return b, errors.New("ボードを読み込めませんでした")
	}
	var nodes []json.RawMessage
	if err := json.Unmarshal(stored["nodes"], &nodes); err != nil {
		return b, err
	}
	if previous.ID == "" {
		next.ID = "post-" + postRandom(8)
		node, err := json.Marshal(next)
		if err != nil {
			return b, err
		}
		nodes = append(nodes, node)
	} else {
		index := slices.IndexFunc(nodes, func(node json.RawMessage) bool {
			var card CanvasCard
			return json.Unmarshal(node, &card) == nil && card == previous
		})
		if index < 0 {
			return b, errors.New("カードがほかで変更されました")
		}
		if next.ID == "" {
			nodes = slices.Delete(nodes, index, index+1)
			if _, ok := stored["edges"]; ok {
				var edges []json.RawMessage
				if err := json.Unmarshal(stored["edges"], &edges); err != nil {
					return b, err
				}
				edges = slices.DeleteFunc(edges, func(raw json.RawMessage) bool {
					var edge struct{ FromNode, ToNode string }
					return json.Unmarshal(raw, &edge) == nil && (edge.FromNode == previous.ID || edge.ToNode == previous.ID)
				})
				stored["edges"], err = json.Marshal(edges)
				if err != nil {
					return b, err
				}
			}
		} else {
			fields := map[string]any{"x": next.X, "y": next.Y, "width": next.Width, "height": next.Height}
			if previous.Type != next.Type {
				fields["type"], fields["post"], fields["text"] = next.Type, next.Post, nil
				if next.Type == "text" {
					fields["post"], fields["text"] = nil, next.Text
				}
			}
			node, err := patchPost(string(nodes[index]), fields)
			if err != nil {
				return b, err
			}
			nodes[index] = json.RawMessage(node)
		}
	}
	stored["nodes"], err = json.Marshal(nodes)
	if err != nil {
		return b, err
	}
	if meta := stored["then"]; len(meta) > 0 && string(meta) != "null" {
		updated, err := patchPost(string(meta), map[string]any{"updatedAt": time.Now().UnixMilli()})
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
