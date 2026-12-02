package document

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Boards are kept as the fixed Then keeps them (src-tauri/src/lib.rs,
// 6b8766b): .then/boards/<id>.canvas, their order in .board-order.json, and
// trashed boards in .trash/<deleted ms>--<id>.canvas.

func boardsDir(root string) string { return filepath.Join(root, ".then", "boards") }

// BoardID is the board's ID: its file name without .canvas.
func (b CanvasBoardInfo) BoardID() string {
	return strings.TrimSuffix(filepath.Base(b.Path), ".canvas")
}

// sanitizeBoardID is sanitize_canvas_board_id.
func sanitizeBoardID(value string) string {
	var id strings.Builder
	lastDash := false
	for _, ch := range strings.ToLower(strings.TrimSpace(value)) {
		switch {
		case unicode.IsLetter(ch) || unicode.IsNumber(ch) || ch == '_':
			id.WriteRune(ch)
			lastDash = false
		case unicode.IsSpace(ch) || ch == '-':
			if !lastDash && id.Len() > 0 {
				id.WriteByte('-')
				lastDash = true
			}
		}
	}
	trimmed := strings.Trim(id.String(), "-")
	if trimmed == "" {
		return "idea-board-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	}
	return trimmed
}

// uniqueBoardPath is unique_canvas_board_path: the name's ID, then -2, -3…
func uniqueBoardPath(dir, name string) string {
	base := sanitizeBoardID(name)
	for index := 1; ; index++ {
		id := base
		if index > 1 {
			id = base + "-" + strconv.Itoa(index)
		}
		path := filepath.Join(dir, id+".canvas")
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return path
		}
	}
}

func readBoardOrder(dir string) []string {
	data, err := os.ReadFile(filepath.Join(dir, ".board-order.json"))
	if err != nil {
		return nil
	}
	var order []string
	_ = json.Unmarshal(data, &order)
	return order
}

func writeBoardOrder(dir string, ids []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if ids == nil {
		ids = []string{}
	}
	data, err := json.MarshalIndent(ids, "", "  ")
	if err != nil {
		return err
	}
	return writeFileReplacing(filepath.Join(dir, ".board-order.json"), data)
}

// sortBoards is sort_canvas_board_summaries: the saved order first, then the
// most recently updated.
func sortBoards(boards []CanvasBoardInfo, order []string) {
	position := func(board CanvasBoardInfo) int {
		if i := slices.Index(order, board.BoardID()); i >= 0 {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(boards, func(left, right CanvasBoardInfo) int {
		l, r := position(left), position(right)
		if l != r {
			return l - r
		}
		if l == len(order) && left.UpdatedAt != right.UpdatedAt {
			if left.UpdatedAt > right.UpdatedAt {
				return -1
			}
			return 1
		}
		return 0
	})
}

// CreateCanvasBoard is create_canvas_board: an empty board named name
// ("Idea Board" when blank), in a file named after it.
func CreateCanvasBoard(root, name string) (CanvasBoardInfo, error) {
	label := strings.TrimSpace(name)
	if label == "" {
		label = "Idea Board"
	}
	dir := boardsDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return CanvasBoardInfo{}, err
	}
	now := time.Now().UnixMilli()
	data, err := json.MarshalIndent(map[string]any{"nodes": []any{}, "edges": []any{},
		"then": map[string]any{"version": 1, "name": label, "scope": "project", "createdAt": now, "updatedAt": now}}, "", "  ")
	if err != nil {
		return CanvasBoardInfo{}, err
	}
	path := uniqueBoardPath(dir, label)
	if err := writeFileReplacing(path, append(data, '\n')); err != nil {
		return CanvasBoardInfo{}, err
	}
	return ReadCanvasBoard(root, path)
}

// ReorderCanvasBoards is reorder_canvas_boards: ids must be every board.
func ReorderCanvasBoards(root string, ids []string) error {
	boards := CanvasBoards(root)
	if len(boards) != len(ids) {
		return errors.New("ボードの一覧が変わりました")
	}
	for i, id := range ids {
		if slices.Index(ids[:i], id) >= 0 || !slices.ContainsFunc(boards, func(b CanvasBoardInfo) bool { return b.BoardID() == id }) {
			return errors.New("ボードの一覧が変わりました")
		}
	}
	return writeBoardOrder(boardsDir(root), ids)
}

// TrashCanvasBoard is trash_canvas_board: the board goes to .trash and out of
// the order.
func TrashCanvasBoard(board CanvasBoardInfo) error {
	dir := filepath.Dir(board.Path)
	trash := filepath.Join(dir, ".trash")
	if err := os.MkdirAll(trash, 0o755); err != nil {
		return err
	}
	id := board.BoardID()
	deleted := time.Now().UnixMilli()
	path := ""
	for ; ; deleted++ {
		path = filepath.Join(trash, strconv.FormatInt(deleted, 10)+"--"+id+".canvas")
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			break
		}
	}
	if err := os.Rename(board.Path, path); err != nil {
		return err
	}
	order := slices.DeleteFunc(readBoardOrder(dir), func(item string) bool { return item == id })
	_ = writeBoardOrder(dir, order)
	return nil
}

// TrashedBoard is a board in the trash, as TrashedCanvasBoardSummary.
type TrashedBoard struct {
	TrashID, BoardID, Name string
	DeletedAt              time.Time
	Cards                  int
	path                   string
}

func parseTrashID(id string) (time.Time, string, bool) {
	at, board, ok := strings.Cut(id, "--")
	ms, err := strconv.ParseInt(at, 10, 64)
	if !ok || err != nil || sanitizeBoardID(board) != board {
		return time.Time{}, "", false
	}
	return time.UnixMilli(ms), board, true
}

// TrashedCanvasBoards lists the trash, the most recently trashed first.
func TrashedCanvasBoards(root string) []TrashedBoard {
	trash := filepath.Join(boardsDir(root), ".trash")
	entries, _ := os.ReadDir(trash)
	var boards []TrashedBoard
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(name), ".canvas") {
			continue
		}
		id := strings.TrimSuffix(name, filepath.Ext(name))
		at, boardID, ok := parseTrashID(id)
		if !ok {
			continue
		}
		path := filepath.Join(trash, name)
		info, err := ReadCanvasBoard(root, path)
		if err != nil {
			continue
		}
		label := info.Name
		if label == id {
			label = boardID
		}
		boards = append(boards, TrashedBoard{TrashID: id, BoardID: boardID, Name: label, DeletedAt: at, Cards: len(info.Cards), path: path})
	}
	slices.SortStableFunc(boards, func(a, b TrashedBoard) int { return b.DeletedAt.Compare(a.DeletedAt) })
	return boards
}

// RestoreCanvasBoard is restore_canvas_board: the board comes back under its
// ID, or a new one from its name if that is taken, last in the order.
func RestoreCanvasBoard(root string, trashed TrashedBoard) (CanvasBoardInfo, error) {
	dir := boardsDir(root)
	current := CanvasBoards(root)
	path := filepath.Join(dir, trashed.BoardID+".canvas")
	if _, err := os.Lstat(path); err == nil {
		path = uniqueBoardPath(dir, trashed.Name)
	}
	if err := os.Rename(trashed.path, path); err != nil {
		return CanvasBoardInfo{}, err
	}
	var order []string
	for _, board := range current {
		order = append(order, board.BoardID())
	}
	_ = writeBoardOrder(dir, append(order, strings.TrimSuffix(filepath.Base(path), ".canvas")))
	return ReadCanvasBoard(root, path)
}

// PurgeTrashedCanvasBoards is delete_trashed_canvas_boards: the boards go to
// the system's recycle bin, or appTrash when there is none.
func PurgeTrashedCanvasBoards(boards []TrashedBoard, appTrash string) (int, error) {
	deleted := 0
	for _, board := range boards {
		if _, err := os.Stat(board.path); err != nil {
			continue
		}
		if _, err := moveToTrash(board.path, appTrash); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}
