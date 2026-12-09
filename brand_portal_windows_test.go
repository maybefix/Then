package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/brand"
)

func TestBrandPortalLogoAndThenSerif(t *testing.T) {
	if err := brand.RegisterFonts(); err != nil {
		t.Fatalf("RegisterFonts: %v", err)
	}

	// Verify Then Serif renders visibly different glyphs from the default UI italic font.
	renderWordmark := func(font string) []byte {
		view := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff")), s.Padding(12)).Children(func() {
				el := ui.Text("Then").Style(s.FontSize(24), s.FontWeight(400), s.Italic(true), s.LineHeight(1), s.TextColor(s.Hex("#10233e")))
				if font != "" {
					el.Style(s.Font(font))
				}
			})
		}, 140, 56)
		view.Frame()
		var buf bytes.Buffer
		if err := png.Encode(&buf, view.Image()); err != nil {
			t.Fatalf("encode wordmark: %v", err)
		}
		return buf.Bytes()
	}
	thenSerifPNG := renderWordmark(brand.WordmarkFont)
	fallbackPNG := renderWordmark("")
	if bytes.Equal(thenSerifPNG, fallbackPNG) {
		t.Fatal("Then Serif wordmark rendered identically to fallback font")
	}

	// Verify the startup portal renders then-logo.svg (#10233e badge + #fffbee glyph)
	// and preserves Then Serif even when startPageEditorFont is enabled.
	fx := newPortalFixture(t)
	state := appState{
		LastWorkspacePath: fx.inLibrary,
		LastFilePath:      fx.inFile,
		RecentWorkspaces: []workspaceRecord{
			{Path: fx.inLibrary, Name: "海辺の試料作品", LastOpenedAt: portalNow.Add(-3 * 60e9).UnixMilli(), Library: &recordLibrary{Name: "試料ライブラリ", Role: "project"}},
			{Path: fx.outside, Name: "単独の試料作品", LastOpenedAt: portalNow.Add(-2 * 3600e9).UnixMilli()},
			{Path: fx.library, Name: "試料ライブラリ", LastOpenedAt: portalNow.Add(-24 * 3600e9).UnixMilli(), Library: &recordLibrary{Name: "試料ライブラリ", Role: "root"}},
		},
	}

	shotDir := os.Getenv("THEN_BRAND_SCREENSHOTS")
	if shotDir != "" {
		if err := os.MkdirAll(shotDir, 0o755); err != nil {
			t.Fatalf("mkdir shotDir: %v", err)
		}
	}

	cases := []struct {
		name            string
		mode            portalMode
		startEditorFont bool
	}{
		{"portal-light-standard", portalModes[0], false},
		{"portal-light-editor-font", portalModes[0], true},
		{"portal-dark-standard", portalMode{"dark-standard", "ダーク", "縦書き本文", 960, 680, 1, false}, false},
		{"portal-dark-narrow-125", portalModes[2], false},
	}

	var lightStandardHeader *image.RGBA
	for _, tc := range cases {
		h := newPortalHarness(t, tc.mode, fx, state)
		h.app.startPageEditorFont = tc.startEditorFont
		h.view.MoveTo(ui.Point{X: 0, Y: 0})
		h.settle()
		shot := h.view.Image()

		if shotDir != "" {
			outPath := filepath.Join(shotDir, tc.name+".png")
			var buf bytes.Buffer
			if err := png.Encode(&buf, shot); err != nil {
				t.Fatalf("encode %s: %v", tc.name, err)
			}
			if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
				t.Fatalf("write %s: %v", outPath, err)
			}
		}

		// Locate pixels of then-logo.svg (#10233e navy badge and #fffbee warm ivory glyph)
		// in the left intro region.
		navyHits, ivoryHits := 0, 0
		b := shot.Bounds()
		maxX := b.Min.X + int(float32(b.Dx())*0.45)
		minY := b.Min.Y + int(float32(portalHeaderHeight)*tc.mode.scale)
		for y := minY; y < b.Max.Y; y++ {
			for x := b.Min.X; x < maxX; x++ {
				c := color.RGBAModel.Convert(shot.At(x, y)).(color.RGBA)
				if c.R == 0x10 && c.G == 0x23 && c.B == 0x3e && c.A == 0xff {
					navyHits++
				}
				if c.R >= 0xf8 && c.G >= 0xf4 && c.B >= 0xe4 && c.B <= 0xf4 && c.A == 0xff {
					ivoryHits++
				}
			}
		}
		if navyHits < 500 || ivoryHits < 150 {
			t.Fatalf("%s: expected then-logo.svg pixels (#10233e=%d, #fffbee=%d)", tc.name, navyHits, ivoryHits)
		}

		// Compare the header wordmark crop between default UI font and startPageEditorFont:
		// Then Serif must remain invariant regardless of startPageFontSource.
		if tc.name == "portal-light-standard" {
			// Verify both the hamburger icon and "Then" wordmark sit vertically centered
			// in the 43px interior above the 1px header bottom border.
			inkSpan := func(x0, x1 int) (minY, maxY int) {
				minY, maxY = 999, -1
				for y := 0; y < portalHeaderHeight-1; y++ {
					for x := x0; x < x1; x++ {
						c := color.RGBAModel.Convert(shot.At(x, y)).(color.RGBA)
						if c.R < 240 || c.G < 240 || c.B < 240 {
							if y < minY {
								minY = y
							}
							if y > maxY {
								maxY = y
							}
						}
					}
				}
				return minY, maxY
			}
			menuMin, menuMax := inkSpan(12, 42)
			markMin, markMax := inkSpan(46, 120)
			if menuMax < 0 || markMax < 0 {
				t.Fatalf("missing portal header ink: menu=[%d,%d] wordmark=[%d,%d]", menuMin, menuMax, markMin, markMax)
			}
			center := float64(portalHeaderHeight-1) / 2.0
			menuMid := float64(menuMin+menuMax) / 2.0
			markMid := float64(markMin+markMax) / 2.0
			if diff := menuMid - center; diff < -1.5 || diff > 1.5 {
				t.Fatalf("portal header menu icon off-center: y=[%d,%d] mid=%.1f want %.1f±1.5", menuMin, menuMax, menuMid, center)
			}
			if diff := markMid - center; diff < -1.5 || diff > 1.5 {
				t.Fatalf("portal header wordmark off-center: y=[%d,%d] mid=%.1f want %.1f±1.5", markMin, markMax, markMid, center)
			}
			if got, want := appDisplayVersion(), "Then "+appVersion; got != want {
				t.Fatalf("appDisplayVersion() = %q, want %q", got, want)
			}

			crop := image.Rect(48, 4, 150, 40)
			lightStandardHeader = image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
			for y := crop.Min.Y; y < crop.Max.Y; y++ {
				for x := crop.Min.X; x < crop.Max.X; x++ {
					lightStandardHeader.SetRGBA(x-crop.Min.X, y-crop.Min.Y, color.RGBAModel.Convert(shot.At(x, y)).(color.RGBA))
				}
			}
		}
		if tc.name == "portal-light-editor-font" && lightStandardHeader != nil {
			crop := image.Rect(48, 4, 150, 40)
			for y := crop.Min.Y; y < crop.Max.Y; y++ {
				for x := crop.Min.X; x < crop.Max.X; x++ {
					got := color.RGBAModel.Convert(shot.At(x, y)).(color.RGBA)
					want := lightStandardHeader.RGBAAt(x-crop.Min.X, y-crop.Min.Y)
					if got != want {
						t.Fatalf("header wordmark changed when startPageEditorFont=true at (%d,%d): got %v want %v", x, y, got, want)
					}
				}
			}
		}
	}
}
