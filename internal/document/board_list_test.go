package document

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCanvasBoardOrderTrashAndRestore(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		".then/boards/old.canvas":   `{"then":{"name":"古い","updatedAt":10},"nodes":[],"edges":[]}`,
		".then/boards/newer.canvas": `{"then":{"name":"新しい","updatedAt":20},"nodes":[{"id":"a","type":"text","text":"x","x":0,"y":0,"width":1,"height":1}],"edges":[]}`,
	})
	ids := func() []string {
		var out []string
		for _, board := range CanvasBoards(root) {
			out = append(out, board.BoardID())
		}
		return out
	}
	if got := ids(); !slices.Equal(got, []string{"newer", "old"}) {
		t.Fatalf("by update: %v", got)
	}
	created, err := CreateCanvasBoard(root, "  場面 の 構想 ")
	if err != nil || created.BoardID() != "場面-の-構想" || created.Name != "場面 の 構想" {
		t.Fatalf("create: %+v %v", created, err)
	}
	again, _ := CreateCanvasBoard(root, "場面 の 構想")
	if again.BoardID() != "場面-の-構想-2" {
		t.Fatalf("unique id: %q", again.BoardID())
	}
	if blank, _ := CreateCanvasBoard(root, " "); blank.Name != "Idea Board" || blank.BoardID() != "idea-board" {
		t.Fatalf("blank: %+v", blank)
	}
	order := []string{"old", "場面-の-構想-2", "newer", "idea-board", "場面-の-構想"}
	if err := ReorderCanvasBoards(root, order); err != nil || !slices.Equal(ids(), order) {
		t.Fatalf("reorder: %v %v", ids(), err)
	}
	if err := ReorderCanvasBoards(root, order[:2]); err == nil {
		t.Fatal("accepted a partial order")
	}
	boards := CanvasBoards(root)
	if err := TrashCanvasBoard(boards[2]); err != nil {
		t.Fatal(err)
	}
	if got := ids(); slices.Contains(got, "newer") || len(got) != 4 {
		t.Fatalf("after trash: %v", got)
	}
	trashed := TrashedCanvasBoards(root)
	if len(trashed) != 1 || trashed[0].BoardID != "newer" || trashed[0].Name != "新しい" || trashed[0].Cards != 1 {
		t.Fatalf("trash: %+v", trashed)
	}
	// A board made under the same ID meanwhile makes the restored one take a new ID.
	writeTree(t, root, map[string]string{".then/boards/newer.canvas": `{"then":{"name":"別"},"nodes":[],"edges":[]}`})
	restored, err := RestoreCanvasBoard(root, trashed[0])
	if err != nil || restored.BoardID() != "新しい" || ids()[len(ids())-1] != "新しい" {
		t.Fatalf("restore: %+v %v %v", restored, ids(), err)
	}
	if err := TrashCanvasBoard(restored); err != nil {
		t.Fatal(err)
	}
	appTrash := filepath.Join(t.TempDir(), "trash")
	if n, err := PurgeTrashedCanvasBoards(TrashedCanvasBoards(root), appTrash); err != nil || n != 1 || len(TrashedCanvasBoards(root)) != 0 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if entries, _ := os.ReadDir(appTrash); len(entries) != 1 {
		t.Fatalf("app trash: %v", entries)
	}
}
