package document

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// TransferDestination is a library root or work a canvas board can be copied
// or moved to, matching library::TransferDestination (src-tauri/src/library.rs).
type TransferDestination struct {
	Path  string
	Label string
}

// LibraryTransferDestinations lists the other places in the same library: for
// a work, the library root first and then the other works in library order;
// for the library root, its works.
func LibraryTransferDestinations(scopeRoot string) []TransferDestination {
	absScope, err := filepath.Abs(scopeRoot)
	if err != nil {
		return nil
	}
	libRoot := libraryRootFor(absScope)
	if libRoot == "" {
		return nil
	}
	libName := filepath.Base(libRoot)
	if data, err := os.ReadFile(filepath.Join(libRoot, ".then", "library.json")); err == nil {
		var config struct{ Name string }
		if json.Unmarshal(data, &config) == nil && strings.TrimSpace(config.Name) != "" {
			libName = strings.TrimSpace(config.Name)
		}
	}
	var destinations []TransferDestination
	if !sameFilePath(absScope, libRoot) {
		destinations = append(destinations, TransferDestination{
			Path:  libRoot,
			Label: fmt.Sprintf("ライブラリ「%s」の直下", libName),
		})
	}
	works, _ := LibraryProjectPaths(libRoot)
	for _, work := range works {
		if sameFilePath(work, absScope) {
			continue
		}
		destinations = append(destinations, TransferDestination{
			Path:  work,
			Label: fmt.Sprintf("作品「%s」", filepath.Base(work)),
		})
	}
	return destinations
}

func uniqueReferencePaths(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		key := NormalizedReferenceKey(p)
		if !seen[key] {
			seen[key] = true
			out = append(out, p)
		}
	}
	return out
}

// BoardReferencePaths matches boardReferencePaths in src/utils/libraryTransfer.ts.
func BoardReferencePaths(board CanvasBoardInfo) []string {
	var paths []string
	for _, card := range board.Cards {
		if card.Type == "reference" {
			paths = append(paths, card.SourcePath)
		}
	}
	return uniqueReferencePaths(paths)
}

// BoardFilePaths matches boardFilePaths in src/utils/libraryTransfer.ts.
func BoardFilePaths(board CanvasBoardInfo) []string {
	var paths []string
	for _, card := range board.Cards {
		if card.Type == "file" {
			paths = append(paths, card.File)
		}
	}
	return uniqueReferencePaths(paths)
}

// TransferredFileText is the title and text shown on a file card when it is
// turned into a text card for a board sent to another work.
type TransferredFileText struct {
	Title string
	Text  string
}

func canvasFileFallbackTitle(filePath string) string {
	base := path.Base(strings.ReplaceAll(filePath, "\\", "/"))
	if base == "." || base == "/" {
		base = filePath
	}
	ext := strings.ToLower(path.Ext(base))
	if ext == ".md" || ext == ".txt" {
		return base[:len(base)-len(ext)]
	}
	return base
}

// RewriteBoardForTransfer applies fileCardsToTextCards and rewriteBoard
// (src/utils/libraryTransfer.ts, 6b8766b) to a board JSON string, keeping
// unknown node/edge fields and dropping edges attached to removed reference cards.
func RewriteBoardForTransfer(raw string, shown map[string]TransferredFileText, copied map[string]CanvasReferenceFile, dropped map[string]bool) (string, error) {
	var stored map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &stored); err != nil || stored == nil {
		return "", errors.New("ボードを読み込めませんでした")
	}
	var nodes []json.RawMessage
	if err := json.Unmarshal(stored["nodes"], &nodes); err != nil {
		return "", err
	}
	var edges []json.RawMessage
	if len(stored["edges"]) > 0 && string(stored["edges"]) != "null" {
		if err := json.Unmarshal(stored["edges"], &edges); err != nil {
			return "", err
		}
	}
	removed := map[string]bool{}
	nextNodes := make([]json.RawMessage, 0, len(nodes))
	for _, nodeRaw := range nodes {
		var card CanvasCard
		if json.Unmarshal(nodeRaw, &card) != nil {
			nextNodes = append(nextNodes, nodeRaw)
			continue
		}
		switch card.Type {
		case "file":
			key := NormalizedReferenceKey(card.File)
			entry, hasEntry := shown[key]
			title := canvasFileFallbackTitle(card.File)
			text := ""
			if hasEntry {
				if entry.Title != "" {
					title = entry.Title
				}
				text = entry.Text
			}
			replacement := map[string]any{
				"id":     card.ID,
				"type":   "text",
				"x":      card.X,
				"y":      card.Y,
				"width":  card.Width,
				"height": card.Height,
				"title":  title,
				"text":   text,
			}
			if card.Color != "" {
				replacement["color"] = card.Color
			}
			encoded, err := json.Marshal(replacement)
			if err != nil {
				return "", err
			}
			nextNodes = append(nextNodes, encoded)
		case "reference":
			key := NormalizedReferenceKey(card.SourcePath)
			if copyInfo, ok := copied[key]; ok {
				patched, err := patchPost(string(nodeRaw), map[string]any{
					"scope":      "project",
					"sourcePath": copyInfo.SourcePath,
					"name":       copyInfo.Name,
					"kind":       copyInfo.Kind,
					"size":       copyInfo.Size,
					"imported":   copyInfo.Imported,
				})
				if err != nil {
					return "", err
				}
				nextNodes = append(nextNodes, json.RawMessage(patched))
			} else if dropped[key] {
				removed[card.ID] = true
			} else {
				nextNodes = append(nextNodes, nodeRaw)
			}
		default:
			nextNodes = append(nextNodes, nodeRaw)
		}
	}
	nextEdges := make([]json.RawMessage, 0, len(edges))
	for _, edgeRaw := range edges {
		var edge CanvasEdge
		if json.Unmarshal(edgeRaw, &edge) == nil && (removed[edge.FromNode] || removed[edge.ToNode]) {
			continue
		}
		nextEdges = append(nextEdges, edgeRaw)
	}
	var err error
	if stored["nodes"], err = json.Marshal(nextNodes); err != nil {
		return "", err
	}
	if stored["edges"], err = json.Marshal(nextEdges); err != nil {
		return "", err
	}
	info := stored["then"]
	if len(info) == 0 || string(info) == "null" {
		info = json.RawMessage("{}")
	}
	if updated, err := patchPost(string(info), map[string]any{"updatedAt": time.Now().UnixMilli()}); err == nil {
		stored["then"] = json.RawMessage(updated)
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

// TransferCanvasBoard copies a board (and optionally its referenced files) to
// targetRoot inside the same library, converting file cards into text cards
// with shown content, as submitTransfer in CanvasWindowApp.tsx does.
func TransferCanvasBoard(source CanvasBoardInfo, targetRoot string, copyReferences bool, shown map[string]TransferredFileText) (CanvasBoardInfo, error) {
	if !sameLibrary(source.Root, targetRoot) {
		return CanvasBoardInfo{}, errors.New("同じライブラリ内の作品へだけ送れます")
	}
	latest, err := ReadCanvasBoard(source.Root, source.Path)
	if err != nil {
		return CanvasBoardInfo{}, err
	}
	referenced := BoardReferencePaths(latest)
	copied := map[string]CanvasReferenceFile{}
	dropped := map[string]bool{}
	if len(referenced) > 0 && copyReferences {
		copied, err = TransferReferenceFiles(source.Root, targetRoot, referenced)
		if err != nil {
			return CanvasBoardInfo{}, err
		}
		// Missing source references are dropped rather than left dangling (K8).
		for _, p := range referenced {
			key := NormalizedReferenceKey(p)
			if _, ok := copied[key]; !ok {
				dropped[key] = true
			}
		}
	} else {
		for _, p := range referenced {
			dropped[NormalizedReferenceKey(p)] = true
		}
	}
	rewritten, err := RewriteBoardForTransfer(latest.raw, shown, copied, dropped)
	if err != nil {
		return CanvasBoardInfo{}, err
	}
	created, err := CreateCanvasBoard(targetRoot, latest.Name)
	if err != nil {
		return CanvasBoardInfo{}, err
	}
	_, file, err := ReadContents(created.Path)
	if err != nil {
		return CanvasBoardInfo{}, err
	}
	if err := file.SaveContents(rewritten); err != nil {
		return CanvasBoardInfo{}, err
	}
	return ReadCanvasBoard(targetRoot, created.Path)
}
