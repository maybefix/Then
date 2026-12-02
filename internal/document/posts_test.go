package document

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPostsCompatibleWithThen(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "海辺")
	const original = `{"v":1,"id":"p-old","at":"2026-11-29T13:00:00+09:00","work":{"id":"w-sea","name":"海辺","extra":2},"body":"港","origin":{"node":"n"},"future":true}`
	writeTree(t, root, map[string]string{
		".then/library.json":    `{"schemaVersion":1,"id":"library","name":"ライブラリ"}`,
		"海辺/.then/project.json": `{"schemaVersion":1,"workId":"w-sea"}`,
		"海辺/.then/posts.jsonl":  original + "\r\n",
	})
	store := NewPostStore(work)
	posts, ref, err := store.Load()
	if err != nil || ref.ID != "w-sea" || len(posts) != 1 || posts[0].Hash != HashText(original) {
		t.Fatalf("import: %+v %+v %v", posts, ref, err)
	}
	if old, err := filepath.Glob(filepath.Join(work, ".then", "posts.imported-*.jsonl")); err != nil || len(old) != 1 {
		t.Fatalf("import backup: %v %v", old, err)
	}
	post := posts[0]
	if err := store.Edit(post, "新しい本文", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.Edit(post, "上書きできない", time.Now()); !errors.Is(err, ErrPostChanged) {
		t.Fatalf("stale edit: %v", err)
	}
	shared, err := os.ReadFile(filepath.Join(root, ".then", "posts.jsonl"))
	if err != nil || !strings.Contains(string(shared), `"origin":{"node":"n"}`) ||
		!strings.Contains(string(shared), `"extra":2`) || !strings.Contains(string(shared), `"future":true`) {
		t.Fatalf("unknown fields: %q %v", shared, err)
	}
	posts, _, err = NewPostStore(root).Load()
	if err != nil || len(posts) != 1 || posts[0].Body != "新しい本文" {
		t.Fatalf("shared posts: %+v %v", posts, err)
	}
	restore, err := store.Delete(posts[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	posts, _, err = store.Load()
	if err != nil || len(posts) != 1 || posts[0].Body != "新しい本文" {
		t.Fatalf("restored posts: %+v %v", posts, err)
	}
}

func TestCanvasPostCardPreservesOtherData(t *testing.T) {
	root := t.TempDir()
	const boardFile = ".then/boards/plot.canvas"
	const boardJSON = `{"then":{"name":"構想","future":true},"nodes":[{"id":"foreign","type":"future","data":{"a":2}},{"id":"n1","type":"text","text":"海","x":12,"y":16,"width":280,"height":180}],"edges":[{"id":"edge","fromNode":"foreign","toNode":"n1"}],"unknown":[8]}`
	writeTree(t, root, map[string]string{boardFile: boardJSON})
	path := filepath.Join(root, filepath.FromSlash(boardFile))
	board, err := ReadCanvasBoard(root, path)
	if err != nil || board.Name != "構想" || len(board.Cards) != 2 {
		t.Fatalf("board: %+v %v", board, err)
	}
	original := board.Cards[1]
	card := original
	card.Type, card.Post, card.Text = "post", "p-1", ""
	board, err = board.ChangePostCard(original, card)
	if err != nil || board.Cards[1] != card {
		t.Fatalf("conversion: %+v %v", board, err)
	}
	if _, err := board.ChangePostCard(original, card); err == nil {
		t.Fatal("accepted a stale card")
	}
	raw, err := os.ReadFile(path)
	for _, key := range []string{`"future": true`, `"type": "future"`, `"id": "edge"`, `"unknown"`} {
		if err != nil || !strings.Contains(string(raw), key) {
			t.Fatalf("other board data missing %s: %s (%v)", key, raw, err)
		}
	}
}

func TestCanvasDuplicateKeepsFieldsAndInnerEdges(t *testing.T) {
	root := t.TempDir()
	const boardFile = ".then/boards/plot.canvas"
	const boardJSON = `{"then":{"name":"構想"},"nodes":[{"id":"a","type":"text","text":"海","x":10,"y":20,"width":200,"height":120,"color":"3","future":{"k":1}},{"id":"b","type":"text","text":"岬","x":300,"y":20,"width":200,"height":120,"threadParentId":"a","threadOrder":1},{"id":"c","type":"text","text":"港","x":600,"y":20,"width":200,"height":120,"threadParentId":"z","threadOrder":2},{"id":"g","type":"group","label":"章","x":0,"y":0,"width":900,"height":300}],"edges":[{"id":"e1","fromNode":"a","toNode":"b","label":"順"},{"id":"e2","fromNode":"b","toNode":"g"}]}`
	writeTree(t, root, map[string]string{boardFile: boardJSON})
	path := filepath.Join(root, filepath.FromSlash(boardFile))
	board, err := ReadCanvasBoard(root, path)
	if err != nil {
		t.Fatal(err)
	}
	board, copies, err := board.Duplicate([]string{"c", "a", "b", "g"}, 36, 36)
	if err != nil || len(copies) != 4 || len(board.Cards) != 8 || len(board.Edges) != 4 {
		t.Fatalf("duplicate: %+v %v %v", board, copies, err)
	}
	for i, prefix := range []string{"node-", "node-", "node-", "group-"} {
		card := board.Cards[4+i]
		if card.ID != copies[i] || !strings.HasPrefix(card.ID, prefix) || card.X != board.Cards[i].X+36 || card.Y != board.Cards[i].Y+36 || card.Text != board.Cards[i].Text {
			t.Fatalf("copy %d: %+v of %+v", i, card, board.Cards[i])
		}
	}
	edges := board.Edges[2:]
	if edges[0].FromNode != copies[0] || edges[0].ToNode != copies[1] || edges[0].Label != "順" || edges[0].ID == "e1" ||
		edges[1].FromNode != copies[1] || edges[1].ToNode != copies[3] {
		t.Fatalf("copied edges: %+v (%v)", edges, copies)
	}
	raw, err := os.ReadFile(path)
	text := string(raw)
	if err != nil || strings.Count(text, `"color": "3"`) != 2 || strings.Count(text, `"future"`) != 2 ||
		!strings.Contains(text, `"threadParentId": "`+copies[0]+`"`) || strings.Count(text, `"threadParentId": "z"`) != 1 || strings.Count(text, `"threadOrder"`) != 3 {
		t.Fatalf("stored copies: %s (%v)", raw, err)
	}
	if _, _, err := board.Duplicate([]string{"missing"}, 36, 36); err == nil {
		t.Fatal("duplicated nothing without an error")
	}
}
