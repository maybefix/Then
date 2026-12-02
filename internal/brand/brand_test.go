package brand

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLogoSVGAndAppIcon(t *testing.T) {
	svg := LogoSVG()
	if svg == nil {
		t.Fatal("LogoSVG returned nil")
	}
	if w, h := svg.Size(); w != 1024 || h != 1024 {
		t.Fatalf("LogoSVG size = %vx%v, want 1024x1024", w, h)
	}
	if unsupported := svg.Unsupported(); len(unsupported) != 0 {
		t.Fatalf("LogoSVG has unsupported features: %v", unsupported)
	}
	rendered := svg.Image(64, 64, nil)
	if b := rendered.Bounds(); b.Dx() != 64 || b.Dy() != 64 {
		t.Fatalf("rendered bounds = %v, want 64x64", b)
	}
	// Corners of the rounded square are transparent; inner background is navy (#10233e).
	if rendered.RGBAAt(0, 0).A != 0 {
		t.Fatalf("expected transparent rounded corner, got %v", rendered.RGBAAt(0, 0))
	}
	if bg := rendered.RGBAAt(32, 4); bg.R != 0x10 || bg.G != 0x23 || bg.B != 0x3e || bg.A != 0xff {
		t.Fatalf("expected navy #10233e background, got %+v", bg)
	}

	cfg, err := png.DecodeConfig(bytes.NewReader(AppIconPNG()))
	if err != nil {
		t.Fatalf("AppIconPNG decode: %v", err)
	}
	if cfg.Width != 256 || cfg.Height != 256 {
		t.Fatalf("AppIconPNG size = %dx%d, want 256x256", cfg.Width, cfg.Height)
	}
}

func TestWordmarkTTFAndRegisterFont(t *testing.T) {
	ttf, err := WordmarkTTF()
	if err != nil {
		t.Fatalf("WordmarkTTF: %v", err)
	}
	if len(ttf) < 12 {
		t.Fatalf("TTF too small: %d", len(ttf))
	}
	be := binary.BigEndian
	if flavor := be.Uint32(ttf[0:4]); flavor != 0x00010000 {
		t.Fatalf("SFNT flavor = 0x%08x, want 0x00010000", flavor)
	}
	if numTables := be.Uint16(ttf[4:6]); numTables != 12 {
		t.Fatalf("numTables = %d, want 12", numTables)
	}
	if err := RegisterFonts(); err != nil {
		t.Fatalf("RegisterFonts: %v", err)
	}
	found := false
	for _, f := range ui.FontFamilies() {
		if f.Name == WordmarkFont && f.Registered {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("registered font %q not found in ui.FontFamilies()", WordmarkFont)
	}
	if !IsInternalFont(WordmarkFont) || !IsInternalFont(" then serif ") || IsInternalFont("Yu Mincho") {
		t.Fatal("IsInternalFont mismatch")
	}
}
