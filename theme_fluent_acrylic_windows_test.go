package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Go-only Fluent and Acrylic themes: Fluent follows Fluent 2's tokens
// (Mica base, white/gray layers with a stroke, 4/8 DIP corners, Windows
// accent), and Acrylic frosts every surface over a wallpaper of its own.
func TestFluentAndAcrylicThemes(t *testing.T) {
	for _, id := range []string{"fluent-light", "fluent-dark", "acrylic-glass-light", "acrylic-glass-dark"} {
		def := getThemeDefinition(id)
		if def.id != id {
			t.Fatalf("theme %s missing from the catalog", id)
		}
		for _, bg := range []string{def.bg, def.surface, def.topbarBg, def.tabs, def.status, def.sidebarBg} {
			if r := hexContrastRatio(def.text, bg); r < 7 {
				t.Fatalf("%s text on %s = %.2f, want >= 7", id, bg, r)
			}
			if r := hexContrastRatio(def.textMuted, bg); r < 4.5 {
				t.Fatalf("%s textMuted on %s = %.2f, want >= 4.5", id, bg, r)
			}
		}
		if r := hexContrastRatio(def.onAccent, def.accent); r < 4.5 {
			t.Fatalf("%s onAccent on accent = %.2f", id, r)
		}
		p := writingColorsForTheme(id, "")
		if !p.floatingCard {
			t.Fatalf("%s is not a floating-card theme", id)
		}
		if acrylic := def.acrylic != nil; acrylic != (id[:7] == "acrylic") || p.acrylicOn() != acrylic {
			t.Fatalf("%s acrylic = %v", id, acrylic)
		}
		if p.acrylicOn() && (p.canvasBg != s.Transparent || p.sidebarGrad == nil) {
			t.Fatalf("%s: the wallpaper does not show around the glass", id)
		}
	}
	// Tauri's retired acrylic-* IDs keep falling back as before.
	if normalizeAppTheme("acrylic-light") != "workbench-light" || normalizeAppTheme("acrylic-dark") != "dark" {
		t.Fatal("retired acrylic-* aliases changed")
	}
	if def := getThemeDefinition("fluent-light"); def.radiusControl != 4 || def.radiusCard != 8 || def.accent != "#005fb8" {
		t.Fatal("Fluent light does not follow Fluent 2's corners and accent")
	}

	for _, id := range []string{"fluent-light", "fluent-dark", "acrylic-glass-light", "acrylic-glass-dark"} {
		for _, backdrop := range []bool{false, true} {
			name := id
			if backdrop {
				name += "-backdrop"
			}
			t.Run(name, func(t *testing.T) {
				fx := newSessionFixture(t)
				h := startSessionWork(t, portalModes[0], fx)
				var materials []string
				h.app.setWindowMaterial = func(m string) { materials = append(materials, m) }
				h.app.testBackdrop = backdrop
				h.open(fx.second)
				h.open(fx.third)
				h.view.Frame()
				h.app.theme = id
				h.app.refreshUI()
				h.view.Frame()
				h.view.Frame()
				if got := h.app.palette.def.id; got != id {
					t.Fatalf("palette = %s", got)
				}
				// The window is set on the theme's material: Mica for Fluent,
				// Acrylic for Acrylic.
				want := "mica"
				if !isFluentTheme(id) {
					want = "acrylic"
				}
				if len(materials) == 0 || materials[len(materials)-1] != want {
					t.Fatalf("window materials = %q, want ending in %q", materials, want)
				}
				p := h.app.palette
				if p.backdrop != backdrop || p.acrylicOn() != (!backdrop && !isFluentTheme(id)) {
					t.Fatalf("backdrop = %v, acrylic glass = %v", p.backdrop, p.acrylicOn())
				}
				if backdrop && (p.card.A == 0 || p.card.A == 255 || p.layer.A == 255) {
					t.Fatal("the layers over the material are not translucent")
				}
				if isFluentTheme(id) && (h.app.palette.theme.Focus != h.app.palette.theme.Text || h.app.palette.theme.SurfaceHover.A == 255) {
					t.Fatal("Fluent focus visual or subtle fill not applied")
				}
				// The editor and the tabs keep working.
				second := h.tabOf(fx.second)
				node, ok := h.view.AccessByRole(ui.RoleTab, second.name())
				if !ok {
					t.Fatal("no tab")
				}
				h.view.ClickAt(ui.Point{X: node.Bounds.X + node.Bounds.W/2, Y: node.Bounds.Y + node.Bounds.H/2})
				h.view.Frame()
				if h.app.active != second {
					t.Fatal("tab click on the themed bar did not select it")
				}
				// Back to a theme without a material removes it.
				h.app.theme = "default"
				h.app.refreshUI()
				h.view.Frame()
				if materials[len(materials)-1] != "" || h.app.palette.backdrop {
					t.Fatal("the material stayed after leaving the theme")
				}
				h.app.theme = id
				h.app.refreshUI()
				h.view.Frame()
				h.view.Frame()
				saveMaterialShot(t, h.view.Image(), name, backdrop, h.app.palette.def.dark)
			})
		}
	}
}

func TestFluentWorkspaceAlignsWithDockedPanels(t *testing.T) {
	for _, id := range []string{"fluent-light", "fluent-dark"} {
		t.Run(id, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, portalModes[0], fx)
			a, v := h.app, h.view
			a.testBackdrop = true
			a.theme = id
			a.settings.horizontal = false
			a.refreshUI()
			v.Resize(1280, 720)
			v.SetScale(1)
			tab := h.open(fx.second)
			a.openPanel(&a.panels.outline)
			a.openIdeas("")
			a.snapPanel(&a.panels.outline, snapLeft)
			a.snapPanel(&a.panels.ideas, snapRight)
			v.Frame()
			v.Frame()

			find := func(label string) ui.Rect {
				t.Helper()
				bounds, ok := v.Find(label)
				if !ok {
					t.Fatalf("%q is missing", label)
				}
				return bounds
			}
			left := find(outlinePanelTitle + "パネル")
			right := find(ideaPanelTitle + "パネル")
			if left.Y != right.Y || left.H != right.H {
				t.Fatalf("dock bounds differ: left %+v, right %+v", left, right)
			}
			body := find("縦書き本文")
			img := v.Image()
			// The body bounds exclude the surrounding border and scrollbar. Check
			// the actual outer stroke against the docks' top and bottom edges.
			x := int(body.X + body.W/2)
			for _, y := range []int{int(left.Y), int(left.Y+left.H) - 1} {
				if img.At(x, y) == img.At(x, y-1) || img.At(x, y) == img.At(x, y+1) {
					t.Errorf("editor stroke missing at dock edge y=%d", y)
				}
			}
			selected, ok := v.AccessByRole(ui.RoleTab, tab.name())
			if !ok {
				t.Fatal("selected tab is missing")
			}
			crumbs := find("パンくず")
			if selected.Bounds.Y+selected.Bounds.H > crumbs.Y || crumbs.Y+crumbs.H > left.Y {
				t.Fatalf("expected tab, breadcrumb and dock in order: tab=%+v breadcrumb=%+v dock=%+v", selected.Bounds, crumbs, left)
			}
			saveMaterialShot(t, img, id+"-workspace-docks", true, a.palette.def.dark)
		})
	}
}

// saveMaterialShot writes the frame; with a backdrop, over a stand-in for
// the material the OS would draw (a soft desktop, blurred).
func saveMaterialShot(t *testing.T, img image.Image, name string, backdrop, dark bool) {
	t.Helper()
	dir := os.Getenv("THEN_THEME_NEW_SHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(img.Bounds())
	if backdrop {
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				fx, fy := float64(x)/float64(b.Dx()), float64(y)/float64(b.Dy())
				r, g, bl := 205+30*fx, 215+10*fy, 238-20*fx
				if dark {
					r, g, bl = 28+40*fx, 30+10*fy, 52+30*fy
				}
				out.Set(x, y, color.RGBA{uint8(r), uint8(g), uint8(bl), 255})
			}
		}
	}
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Over)
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	encodeErr := png.Encode(f, out)
	if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
		t.Fatal(encodeErr, closeErr)
	}
}
