package document

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCanvasTransferMatchesTauri(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tauri_canvas_transfer.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		SampleBoard struct {
			Nodes []CanvasCard `json:"nodes"`
			Edges []CanvasEdge `json:"edges"`
		} `json:"sampleBoard"`
		RefPaths            []string        `json:"refPaths"`
		FilePaths           []string        `json:"filePaths"`
		TextConverted       json.RawMessage `json:"textConverted"`
		RewrittenMixed      json.RawMessage `json:"rewrittenMixed"`
		RewrittenAllDropped json.RawMessage `json:"rewrittenAllDropped"`
		Retargeted          json.RawMessage `json:"retargeted"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	board := CanvasBoardInfo{Cards: fixture.SampleBoard.Nodes, Edges: fixture.SampleBoard.Edges}
	if got := BoardReferencePaths(board); !slices.Equal(got, fixture.RefPaths) {
		t.Fatalf("BoardReferencePaths: got %v, want %v", got, fixture.RefPaths)
	}
	if got := BoardFilePaths(board); !slices.Equal(got, fixture.FilePaths) {
		t.Fatalf("BoardFilePaths: got %v, want %v", got, fixture.FilePaths)
	}

	rawBytes, _ := json.Marshal(fixture.SampleBoard)
	shown := map[string]TransferredFileText{
		NormalizedReferenceKey("素材/登場人物.md"):     {Title: "登場人物", Text: "主人公は灯台守。"},
		NormalizedReferenceKey("10-本文/01-港.txt"): {Title: "01-港", Text: "霧の朝の出発。"},
	}
	compareBoardJSON := func(label string, gotRaw string, wantRaw json.RawMessage) {
		t.Helper()
		var got, want struct {
			Nodes []CanvasCard `json:"nodes"`
			Edges []CanvasEdge `json:"edges"`
		}
		if err := json.Unmarshal([]byte(gotRaw), &got); err != nil {
			t.Fatalf("%s decode got: %v", label, err)
		}
		if err := json.Unmarshal(wantRaw, &want); err != nil {
			t.Fatalf("%s decode want: %v", label, err)
		}
		if !slices.Equal(got.Nodes, want.Nodes) {
			t.Fatalf("%s nodes mismatch:\ngot:  %+v\nwant: %+v", label, got.Nodes, want.Nodes)
		}
		if !slices.Equal(got.Edges, want.Edges) {
			t.Fatalf("%s edges mismatch:\ngot:  %+v\nwant: %+v", label, got.Edges, want.Edges)
		}
	}

	// 1. fileCardsToTextCards alone (no refs copied or dropped)
	converted, err := RewriteBoardForTransfer(string(rawBytes), shown, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	compareBoardJSON("textConverted", converted, fixture.TextConverted)

	// 2. mixed copy + drop (missing reference dropped along with attached edges)
	copied := map[string]CanvasReferenceFile{
		NormalizedReferenceKey("素材/資料/地図.png"): {
			Scope: "project", SourcePath: "素材/資料/地図-2.png", Name: "地図-2.png", Kind: "image", Size: 1200, Imported: true,
		},
	}
	dropped := map[string]bool{NormalizedReferenceKey("素材/資料/年表.pdf"): true}
	mixed, err := RewriteBoardForTransfer(string(rawBytes), shown, copied, dropped)
	if err != nil {
		t.Fatal(err)
	}
	compareBoardJSON("rewrittenMixed", mixed, fixture.RewrittenMixed)

	// 3. all references dropped
	allDropped := map[string]bool{}
	for _, p := range fixture.RefPaths {
		allDropped[NormalizedReferenceKey(p)] = true
	}
	droppedRes, err := RewriteBoardForTransfer(string(rawBytes), shown, nil, allDropped)
	if err != nil {
		t.Fatal(err)
	}
	compareBoardJSON("rewrittenAllDropped", droppedRes, fixture.RewrittenAllDropped)

	// 4. RetargetCanvasBoards matches retargetCanvasReferenceNodes
	root := t.TempDir()
	boardPath := filepath.Join(root, ".then", "boards", "b1.canvas")
	if err := os.MkdirAll(filepath.Dir(boardPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(boardPath, rawBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	err = RetargetCanvasBoards(root, [][2]string{
		{filepath.Join(root, "素材", "登場人物.md"), filepath.Join(root, "素材", "人物", "主人公.md")},
		{filepath.Join(root, "素材", "資料"), filepath.Join(root, "素材", "参考資料")},
	})
	if err != nil {
		t.Fatal(err)
	}
	afterRetarget, err := os.ReadFile(boardPath)
	if err != nil {
		t.Fatal(err)
	}
	compareBoardJSON("retargeted", string(afterRetarget), fixture.Retargeted)
}

func TestCanvasTransferBetweenWorksAndLibrary(t *testing.T) {
	root := t.TempDir()
	lib := filepath.Join(root, "作品集")
	workA := filepath.Join(lib, "港の物語")
	workB := filepath.Join(lib, "岬の記録")
	otherLib := filepath.Join(root, "別の作品集", "他作品")

	writeTree(t, root, map[string]string{
		"作品集/.then/library.json":       `{"schemaVersion":1,"id":"lib-1","name":"わたしの作品集","projectOrder":["港の物語","岬の記録"]}`,
		"作品集/.then/project.json":       `{"schemaVersion":1}`,
		"作品集/港の物語/.then/project.json":  `{"schemaVersion":1,"materialsFolder":"素材"}`,
		"作品集/港の物語/素材/登場人物.md":          "---\ntags: [主人公]\n---\n灯台守のメモ",
		"作品集/港の物語/素材/資料/地図.png":        "PNGDATA",
		"作品集/港の物語/10-本文/01-港.txt":      "---\nsynopsis: 霧の朝の出発\n---\n本文",
		"作品集/岬の記録/.then/project.json":  `{"schemaVersion":1}`,
		"別の作品集/.then/library.json":     `{"schemaVersion":1,"id":"lib-2","name":"別","projectOrder":["他作品"]}`,
		"別の作品集/他作品/.then/project.json": `{"schemaVersion":1}`,
	})

	// Destinations from workA: library root first, then workB.
	destsA := LibraryTransferDestinations(workA)
	if len(destsA) != 2 || destsA[0].Label != "ライブラリ「わたしの作品集」の直下" || destsA[1].Label != "作品「岬の記録」" {
		t.Fatalf("destinations from workA: %+v", destsA)
	}
	// Destinations from library root: both works in order.
	destsLib := LibraryTransferDestinations(lib)
	if len(destsLib) != 2 || destsLib[0].Label != "作品「港の物語」" || destsLib[1].Label != "作品「岬の記録」" {
		t.Fatalf("destinations from lib: %+v", destsLib)
	}

	// Project.FileRole and ProjectReferenceFiles
	projA, err := ReadProject(workA)
	if err != nil {
		t.Fatal(err)
	}
	if role := projA.FileRole(filepath.Join(workA, "素材", "登場人物.md")); role != "note" {
		t.Fatalf("note role: %q", role)
	}
	if role := projA.FileRole(filepath.Join(workA, "10-本文", "01-港.txt")); role != "manuscript" {
		t.Fatalf("manuscript role: %q", role)
	}
	if role := projA.FileRole(filepath.Join(workA, "存在しない.md")); role != "" {
		t.Fatalf("missing role: %q", role)
	}
	refs := ProjectReferenceFiles(workA)
	if len(refs) != 2 {
		t.Fatalf("refs: %+v", refs)
	}
	if _, err := ResolveReferencePath(workA, "../escape.png"); err == nil {
		t.Fatal("accepted path outside root")
	}
	if _, err := ResolveReferencePath(workA, "素材/資料/missing.png"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing ref error: %v", err)
	}

	// Create a board in workA with file cards, a valid reference, a missing reference, and unknown fields.
	boardJSON := `{"then":{"version":1,"name":"構想ボード","scope":"project","updatedAt":10},"nodes":[` +
		`{"id":"f1","type":"file","x":10,"y":20,"width":300,"height":240,"file":"素材/登場人物.md","color":"4"},` +
		`{"id":"f2","type":"file","x":340,"y":20,"width":300,"height":240,"file":"10-本文/01-港.txt"},` +
		`{"id":"r1","type":"reference","x":10,"y":300,"width":380,"height":260,"scope":"project","sourcePath":"素材/資料/地図.png","name":"地図.png","kind":"image","size":7,"imported":true},` +
		`{"id":"r2","type":"reference","x":420,"y":300,"width":380,"height":260,"scope":"project","sourcePath":"素材/資料/消えた.pdf","name":"消えた.pdf","kind":"pdf","size":10,"imported":true},` +
		`{"id":"x1","type":"link","x":0,"y":0,"width":100,"height":100,"url":"https://example.com"}` +
		`],"edges":[{"id":"e1","fromNode":"f1","toNode":"r1"},{"id":"e2","fromNode":"r1","toNode":"r2"}]}`
	boardPath := filepath.Join(workA, ".then", "boards", "plan.canvas")
	writeTree(t, workA, map[string]string{".then/boards/plan.canvas": boardJSON})
	source, err := ReadCanvasBoard(workA, boardPath)
	if err != nil {
		t.Fatal(err)
	}

	shown := map[string]TransferredFileText{
		NormalizedReferenceKey("素材/登場人物.md"):     {Title: "登場人物", Text: "灯台守のメモ"},
		NormalizedReferenceKey("10-本文/01-港.txt"): {Title: "01-港", Text: "霧の朝の出発"},
	}

	// Reject cross-library transfer.
	if _, err := TransferCanvasBoard(source, otherLib, true, shown); err == nil {
		t.Fatal("accepted cross-library transfer")
	}

	// Transfer to workB copying references (workB has no materialsFolder yet -> creates 素材/資料/地図.png).
	copiedBoard, err := TransferCanvasBoard(source, workB, true, shown)
	if err != nil {
		t.Fatal(err)
	}
	if copiedBoard.Name != "構想ボード" {
		t.Fatalf("copied name: %q", copiedBoard.Name)
	}
	// Missing ref r2 and edge e2 must be dropped; foreign node x1 stays.
	if len(copiedBoard.Cards) != 4 || len(copiedBoard.Edges) != 1 {
		t.Fatalf("transferred cards=%+v edges=%+v", copiedBoard.Cards, copiedBoard.Edges)
	}
	if copiedBoard.Cards[0].Type != "text" || copiedBoard.Cards[0].Title != "登場人物" || copiedBoard.Cards[0].Text != "灯台守のメモ" || copiedBoard.Cards[0].Color != "4" {
		t.Fatalf("note file card not converted: %+v", copiedBoard.Cards[0])
	}
	if copiedBoard.Cards[1].Type != "text" || copiedBoard.Cards[1].Title != "01-港" || copiedBoard.Cards[1].Text != "霧の朝の出発" {
		t.Fatalf("manuscript file card not converted: %+v", copiedBoard.Cards[1])
	}
	if copiedBoard.Cards[2].Type != "reference" || copiedBoard.Cards[2].SourcePath != "素材/資料/地図.png" {
		t.Fatalf("copied ref card: %+v", copiedBoard.Cards[2])
	}
	if data, err := os.ReadFile(filepath.Join(workB, "素材", "資料", "地図.png")); err != nil || string(data) != "PNGDATA" {
		t.Fatalf("copied ref file: %q %v", data, err)
	}
	// Transferring again to workB assigns a unique reference file name (-2).
	copiedAgain, err := TransferCanvasBoard(source, workB, true, shown)
	if err != nil {
		t.Fatal(err)
	}
	if copiedAgain.Cards[2].SourcePath != "素材/資料/地図-2.png" {
		t.Fatalf("second copy ref path: %+v", copiedAgain.Cards[2])
	}

	// Transfer to library root dropping all references.
	libBoard, err := TransferCanvasBoard(source, lib, false, shown)
	if err != nil {
		t.Fatal(err)
	}
	if len(libBoard.Cards) != 3 || len(libBoard.Edges) != 0 {
		t.Fatalf("dropped refs board: cards=%+v edges=%+v", libBoard.Cards, libBoard.Edges)
	}
}
