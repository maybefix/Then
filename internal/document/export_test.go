package document

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"thennative/internal/export"
)

func TestExportFrontMatterPersistence(t *testing.T) {
	root := t.TempDir()
	// Pre-populate .then/project.json with an unknown field to ensure preservation.
	thenDir := filepath.Join(root, ".then")
	if err := os.MkdirAll(thenDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(thenDir, "project.json"), []byte(`{"schemaVersion":1,"unknownKey":"keep"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := SaveExportFrontMatterText(root, " 題名 ", "副題", "著者"); err != nil {
		t.Fatalf("SaveExportFrontMatterText: %v", err)
	}
	loaded, err := LoadExportFrontMatter(root)
	if err != nil {
		t.Fatalf("LoadExportFrontMatter: %v", err)
	}
	if loaded.Title != "題名" || loaded.Subtitle != "副題" || loaded.Author != "著者" || loaded.CoverImage != nil {
		t.Fatalf("unexpected loaded front matter: %+v", loaded)
	}

	fmLayout := export.DefaultFrontMatterLayout()
	fmLayout.Cover.Enabled = true
	fmLayout.Cover.Kind = "image"
	fmLayout.Toc.Enabled = true
	fmLayout.Toc.Depth = "2"
	if err := SaveExportFrontMatterLayout(root, fmLayout); err != nil {
		t.Fatalf("SaveExportFrontMatterLayout: %v", err)
	}

	// Verify Tauri-compatible JSON shape (toc.depth is numeric 2, unknownKey preserved).
	rawJSON, err := os.ReadFile(filepath.Join(thenDir, "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(rawJSON, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["unknownKey"] != "keep" {
		t.Fatalf("unknownKey lost: %s", string(rawJSON))
	}
	efm, _ := parsed["exportFrontMatter"].(map[string]any)
	ly, _ := efm["layout"].(map[string]any)
	toc, _ := ly["toc"].(map[string]any)
	if depthNum, ok := toc["depth"].(float64); !ok || depthNum != 2 {
		t.Fatalf("expected numeric toc.depth=2 in project.json, got %#v", toc["depth"])
	}

	// Save cover image (4x6 PNG).
	var pngBuf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 6))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	srcImg := filepath.Join(t.TempDir(), "mycover.png")
	if err := os.WriteFile(srcImg, pngBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	savedImg, err := SaveExportCoverImage(root, srcImg)
	if err != nil {
		t.Fatalf("SaveExportCoverImage: %v", err)
	}
	if savedImg.MIME != "image/png" || savedImg.WidthPx != 4 || savedImg.HeightPx != 6 {
		t.Fatalf("unexpected saved cover: %+v", savedImg)
	}
	if _, err := os.Stat(filepath.Join(root, ".then", "export", "cover.png")); err != nil {
		t.Fatalf("expected .then/export/cover.png: %v", err)
	}

	loaded2, err := LoadExportFrontMatter(root)
	if err != nil {
		t.Fatal(err)
	}
	if loaded2.CoverImage == nil || loaded2.CoverImage.WidthPx != 4 || loaded2.Layout == nil || loaded2.Layout.Toc.Depth != "2" {
		t.Fatalf("unexpected reloaded state: %+v", loaded2)
	}

	if err := ClearExportCoverImage(root); err != nil {
		t.Fatalf("ClearExportCoverImage: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".then", "export", "cover.png")); !os.IsNotExist(err) {
		t.Fatalf("cover.png should be deleted")
	}
}
