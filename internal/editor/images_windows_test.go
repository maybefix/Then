package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func TestImageNotationPreview(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		for y := 0; y < 20; y++ {
			picture.Set(x, y, color.RGBA{200, 80, 40, 255})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	document := filepath.Join(dir, "原稿.md")
	for _, horizontal := range []bool{false, true} {
		e := New("前の行\n図は ![灯台の写真](images/灯台.png) です。\n後の行", platform.DefaultFont(), 22)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal})
		var asked string
		e.SetImages(document, func(path string) (*ui.Bitmap, bool) {
			asked = path
			bitmap, err := ui.DecodeBitmapScaled(encoded.Bytes(), 1600)
			return bitmap, err != nil
		})
		view := newTester(e)
		view.Frame()
		snapshot := e.Text()
		e.doc.Caret, e.doc.Anchor = snapshot.Len(), snapshot.Len()
		e.showSourceLine()
		view.Frame()
		spans := e.imagesOnLine(snapshot, 4)
		if len(spans) != 1 || spans[0].Src != "images/灯台.png" || spans[0].Alt != "灯台の写真" {
			t.Fatalf("spans %+v", spans)
		}
		col, row := e.layout.LocateStart(snapshot, spans[0].From+3)
		cell := e.geometry.Cell(col, row)
		if _, ok := e.imageAt(cell.X+cell.W/2, cell.Y+cell.H/2); !ok {
			t.Fatalf("imageAt misses %v", cell)
		}
		view.MoveTo(ui.Point{X: cell.X + cell.W/2, Y: cell.Y + cell.H/2})
		view.Frame()
		if _, ok := view.AccessByRole(ui.RoleTooltip, "画像のプレビュー"); ok {
			t.Fatal("preview shown before the delay")
		}
		view.Advance(300 * time.Millisecond)
		view.Frame()
		view.Frame()
		if _, ok := view.AccessByRole(ui.RoleTooltip, "画像のプレビュー"); !ok {
			t.Fatalf("no preview (horizontal %v)", horizontal)
		}
		if want := filepath.Join(dir, "images", "灯台.png"); asked != want {
			t.Fatalf("resolved %q, want %q", asked, want)
		}
		if shots := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); shots != "" {
			name := "vertical"
			if horizontal {
				name = "horizontal"
			}
			file, err := os.Create(filepath.Join(shots, "go-typesetting-image-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			_ = png.Encode(file, view.Image())
			_ = file.Close()
		}
		// Typing hides it.
		view.Type("あ")
		view.Frame()
		if _, ok := view.AccessByRole(ui.RoleTooltip, "画像のプレビュー"); ok {
			t.Fatal("preview stays while typing")
		}
	}
	for src, want := range map[string]string{
		"https://example.com/a.png": "https://example.com/a.png",
		"/root.png":                 "",
		"file:///c/a.png":           "",
		`C:\pics\a.png`:             `C:\pics\a.png`,
		"%E7%81%AF.png":             filepath.Join(dir, "灯.png"),
	} {
		if got, _ := resolveImage(src, document); got != want {
			t.Errorf("resolveImage(%q) = %q, want %q", src, got, want)
		}
	}
}
