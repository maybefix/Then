package editor

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thennative/internal/platform"
	"thennative/internal/vertical"
)

// Then's 見出し・太字フォント: headings (weight 600) and bold spans (700)
// take --editor-heading-font-family, and their narrow letters are measured
// with that face, so wrapping follows the face that is drawn.
func TestHeadingAndBoldFont(t *testing.T) {
	const sample = "# iiii見出し\n本文iiii**iiii**の行\n末尾"
	const heading = "Courier New" // fixed-width Latin without the optional Japanese font pack
	for _, mode := range []struct {
		name       string
		horizontal bool
	}{{"vertical", false}, {"horizontal", true}} {
		t.Run(mode.name, func(t *testing.T) {
			e := New(sample, platform.DefaultFont(), 24)
			e.SetViewOptions(ViewOptions{Horizontal: mode.horizontal})
			e.SetFonts(platform.DefaultFont(), heading+", "+platform.DefaultFont(), 24)
			if e.boldGlyphs.font.Family == e.glyphs.font.Family || e.boldGlyphs.font.Weight != 700 ||
				e.headingGlyphs[0].font.Weight != 600 || e.headingBoldGlyphs[0].font.Weight != 700 ||
				!strings.HasPrefix(e.headingGlyphs[0].font.Family, heading) {
				t.Fatalf("faces body %+v bold %+v heading %+v", e.glyphs.font, e.boldGlyphs.font, e.headingGlyphs[0].font)
			}
			view := newTester(e)
			view.Frame()
			snapshot := e.Text()
			e.doc.Caret, e.doc.Anchor = snapshot.Len(), snapshot.Len()
			e.showSourceLine()
			view.Frame()
			snapshot = e.Text()

			var plain, bold, title []vertical.Cell
			for col := 0; col < e.layout.Columns(); col++ {
				column := e.layout.Column(snapshot, col)
				for _, cell := range column.Cells {
					if cell.Text != "i" {
						continue
					}
					switch {
					case column.Heading != 0:
						title = append(title, cell)
					case cell.Decoration != nil && cell.Decoration.Bold:
						bold = append(bold, cell)
					default:
						plain = append(plain, cell)
					}
				}
			}
			if len(plain) != 4 || len(bold) != 4 || len(title) != 4 {
				t.Fatalf("cells plain %d bold %d heading %d", len(plain), len(bold), len(title))
			}
			if bold[0].Advance() < plain[0].Advance()+.1 || title[0].Advance() < plain[0].Advance()+.1 {
				t.Fatalf("i advances plain %v bold %v heading %v", plain[0].Advance(), bold[0].Advance(), title[0].Advance())
			}

			// Back to the body font: bold letters are as narrow as plain ones.
			e.SetFonts(platform.DefaultFont(), platform.DefaultFont(), 24)
			view.Frame()
			snapshot = e.Text()
			for col := 0; col < e.layout.Columns(); col++ {
				for _, cell := range e.layout.Column(snapshot, col).Cells {
					if cell.Text == "i" && cell.Decoration != nil && cell.Decoration.Bold && cell.Advance() > plain[0].Advance()+.1 {
						t.Fatalf("bold keeps the heading width %v", cell.Advance())
					}
				}
			}

			if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
				e.SetFonts(platform.DefaultFont(), heading+", "+platform.DefaultFont(), 24)
				view.Frame()
				file, err := os.Create(filepath.Join(dir, "go-heading-font-"+mode.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(file, view.Image()); err != nil {
					t.Fatal(err)
				}
				_ = file.Close()
			}
		})
	}
}
