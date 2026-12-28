//go:build windows

package main

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func saveThemeVerifyPNG(t *testing.T, v *ui.Tester, dir, name string) {
	t.Helper()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, v.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultLightSeamlessFolio(t *testing.T) {
	def := getThemeDefinition("default")
	for _, bg := range []string{def.bg, def.sidebarBg, defaultFolioCanvasBg, def.surfaceHover, defaultFolioSelectedBg} {
		if r := hexContrastRatio(def.text, bg); r < 7.0 {
			t.Fatalf("default text %s on %s contrast = %.2f, want >= 7.00", def.text, bg, r)
		}
		if r := hexContrastRatio(def.textMuted, bg); r < 4.5 {
			t.Fatalf("default textMuted %s on %s contrast = %.2f, want >= 4.50", def.textMuted, bg, r)
		}
	}
	for _, bg := range []string{def.topbarBg, def.tabs, def.status} {
		for _, ink := range []string{def.topbarText, def.topbarTextMuted, def.statusText, def.statusTextMuted, "#8fd0a8", "#eec07a", "#ffaaa4"} {
			if r := hexContrastRatio(ink, bg); r < 4.5 {
				t.Fatalf("default shell ink %s on %s contrast = %.2f, want >= 4.50", ink, bg, r)
			}
		}
	}
	if !def.topbarCaptionDark {
		t.Fatal("caption buttons need light glyphs on the navy title bar")
	}
	if r := hexContrastRatio(def.scrollbar, def.bg); r < 3.0 {
		t.Fatalf("default scrollbar %s on %s contrast = %.2f, want >= 3.00", def.scrollbar, def.bg, r)
	}
	if r := hexContrastRatio(def.accent, def.bg); r < 4.5 {
		t.Fatalf("default accent %s on %s contrast = %.2f, want >= 4.50", def.accent, def.bg, r)
	}

	if r := hexContrastRatio(def.accent, defaultFolioSelectedBg); r < 4.5 {
		t.Fatalf("default accent on selected row contrast = %.2f, want >= 4.50", r)
	}

	// Default dark remains unchanged (non-folio).
	if isDefaultFolioTheme("dark") {
		t.Fatal("dark default theme should not enable light Seamless Folio")
	}
	if _, _, ok := floatingCardThemeSpec("dark"); ok {
		t.Fatal("dark default theme should remain non-floating")
	}

	shotDir := os.Getenv("THEN_DEFAULT_FOLIO_SHOTS")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	a, v := h.app, h.view
	a.theme = "default"
	a.settings.horizontal = false
	a.refreshUI()
	v.Resize(1240, 740)
	v.SetScale(1)
	tab1 := h.open(fx.first)
	h.open(fx.second)
	h.open(fx.third)
	a.selectTab(tab1)
	a.openPanel(&a.panels.outline)
	a.snapPanel(&a.panels.outline, snapLeft)
	a.openPanel(&a.panels.properties)
	a.snapPanel(&a.panels.properties, snapRight)
	a.openPanel(&a.panels.search)
	a.hidePanel(&a.panels.search, panelMinimized)
	v.Frame()
	v.Frame()

	find := func(label string) ui.Rect {
		t.Helper()
		b, ok := v.Find(label)
		if !ok {
			t.Fatalf("%q missing", label)
		}
		return b
	}
	left := find(outlinePanelTitle + "パネル")
	right := find(propertiesPanelTitle + "パネル")
	if left.Y != right.Y || left.H != right.H {
		t.Fatalf("dock bounds differ: left=%+v right=%+v", left, right)
	}

	// The selected tab is on the title row, with the breadcrumb above the docked panels.
	selected, ok := v.AccessByRole(ui.RoleTab, tab1.name())
	if !ok {
		t.Fatal("selected tab missing")
	}
	crumbs := find("パンくず")
	if selected.Bounds.Y+selected.Bounds.H > crumbs.Y || crumbs.Y+crumbs.H > left.Y {
		t.Fatalf("expected tab, breadcrumb and dock in order: tab=%+v breadcrumb=%+v dock=%+v", selected.Bounds, crumbs, left)
	}

	// Docked panel uses sidebarBg (#f8f9fb), distinct from pure white manuscript (#ffffff).
	body := find("縦書き本文")
	img := v.Image()
	seamX, seamY := int(selected.Bounds.X+selected.Bounds.W/2), int(crumbs.Y)
	folio := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if tab, trail := img.RGBAAt(seamX, seamY-1), img.RGBAAt(seamX, seamY); tab != folio || trail != folio {
		t.Errorf("selected tab and breadcrumb should share the folio surface at their seam: tab=%v breadcrumb=%v", tab, trail)
	}
	panelColor := img.At(int(right.X+right.W-12), int(right.Y+right.H-12))
	editorColor := img.At(int(body.X+16), int(body.Y+16))
	if panelColor == editorColor {
		t.Errorf("docked panel background equals manuscript background (%v); want distinct sidebarBg layer", panelColor)
	}

	saveThemeVerifyPNG(t, v, shotDir, "01-default-light-folio.png")
}

// The portal's header stays white, so its caption buttons need dark glyphs,
// while the workspace's navy title bar needs light ones.
func TestDefaultLightNavyShellChrome(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	a, v := h.app, h.view
	var captions []bool
	a.setWindowChrome = func(_, captionDark bool) { captions = append(captions, captionDark) }
	a.windowChromeSynced = false
	a.theme = "default"
	a.refreshUI()
	v.Frame()
	if len(captions) == 0 || !captions[len(captions)-1] {
		t.Fatalf("workspace caption calls = %v, want light glyphs", captions)
	}

	if err := v.Click("パネル一覧"); err != nil {
		t.Fatal(err)
	}
	v.Advance(time.Second)
	v.Frame()
	tile, ok := v.Find(ideaPanelTitle + "を開く")
	if !ok {
		t.Fatal("launcher tile missing")
	}
	if got := v.Image().RGBAAt(int(tile.X+6), int(tile.Y+tile.H/2)); got != (color.RGBA{R: 0xf8, G: 0xf9, B: 0xfb, A: 0xff}) {
		t.Fatalf("launcher tile = %v, want the light panel surface", got)
	}

	a.panels.launcher = false
	a.portal = &startupPortal{}
	a.refreshUI()
	v.Frame()
	if captions[len(captions)-1] {
		t.Fatalf("portal caption calls = %v, want dark glyphs last", captions)
	}
}

func TestFluentTaskbarChipBorders(t *testing.T) {
	shotDir := os.Getenv("THEN_DEFAULT_FOLIO_SHOTS")
	for _, id := range []string{"fluent-light", "fluent-dark"} {
		for _, backdrop := range []bool{true, false} {
			mode := "solid"
			if backdrop {
				mode = "mica"
			}
			t.Run(id+"-"+mode, func(t *testing.T) {
				fx := newSessionFixture(t)
				h := startSessionWork(t, portalModes[0], fx)
				a, v := h.app, h.view
				a.testBackdrop = backdrop
				a.theme = id
				a.settings.horizontal = false
				a.refreshUI()
				v.Resize(1240, 740)
				v.SetScale(1)
				h.open(fx.second)
				a.openPanel(&a.panels.outline)
				a.snapPanel(&a.panels.outline, snapLeft)
				a.openPanel(&a.panels.properties)
				a.snapPanel(&a.panels.properties, snapRight)
				a.openPanel(&a.panels.ideas)
				a.hidePanel(&a.panels.ideas, panelMinimized)
				v.Frame()
				v.Frame()

				img := v.Image()
				for _, label := range []string{
					outlinePanelTitle + "（表示中）",
					propertiesPanelTitle + "（表示中）",
					ideaPanelTitle + "（最小化中）",
				} {
					b, ok := v.Find(label)
					if !ok {
						t.Fatalf("taskbar chip %q missing", label)
					}
					// Top border edge of chip (y = b.Y) must differ from the taskbar background above it (y = b.Y - 1).
					cx := int(b.X + b.W/2)
					topY := int(b.Y + .5)
					if img.At(cx, topY) == img.At(cx, topY-1) {
						t.Errorf("%s (%s): top chip border not visible at (%d,%d): chip=%v outside=%v",
							id, label, cx, topY, img.At(cx, topY), img.At(cx, topY-1))
					}
					// Left border edge of chip (x = b.X) must differ from the gap outside it (x = b.X - 1).
					lx := int(b.X)
					cy := int(b.Y + b.H/2)
					if img.At(lx, cy) == img.At(lx-1, cy) {
						t.Errorf("%s (%s): left chip border not visible at (%d,%d): chip=%v outside=%v",
							id, label, lx, cy, img.At(lx, cy), img.At(lx-1, cy))
					}
				}

				if shotDir != "" {
					if backdrop {
						saveMaterialShot(t, img, id+"-taskbar-mica", true, a.palette.def.dark)
					} else {
						saveThemeVerifyPNG(t, v, shotDir, id+"-taskbar-solid.png")
					}
				}
			})
		}
	}
}

func TestLightThemesPanelEditorContrast(t *testing.T) {
	skip := map[string]bool{
		"blossom-light":       true,
		"modus-light":         true,
		"console-light":       true,
		"mono-press-light":    true,
		"fluent-light":        true,
		"acrylic-glass-light": true,
		"glass-light":         true,
	}
	checked := 0
	for _, def := range themeCatalog {
		if def.dark || skip[def.id] {
			continue
		}
		checked++
		if def.editorBg == "" || def.editorText == "" || def.sidebarBg == "" {
			t.Fatalf("%s missing explicit editorBg/editorText/sidebarBg: %+v", def.id, def)
		}
		surface := hexContrastRatio(def.editorBg, def.sidebarBg)
		if surface < 1.03 || surface > 1.09 {
			t.Errorf("%s editor(%s) vs sidebar(%s) surface ratio = %.3f, want 1.03..1.09", def.id, def.editorBg, def.sidebarBg, surface)
		}
		edText := hexContrastRatio(def.editorText, def.editorBg)
		panelText := hexContrastRatio(def.text, def.sidebarBg)
		panelMuted := hexContrastRatio(def.textMuted, def.sidebarBg)
		if panelText < 7.0 {
			t.Errorf("%s panel text %s on %s = %.2f, want >= 7.00", def.id, def.text, def.sidebarBg, panelText)
		}
		if panelMuted < 4.5 {
			t.Errorf("%s panel textMuted %s on %s = %.2f, want >= 4.50", def.id, def.textMuted, def.sidebarBg, panelMuted)
		}
		if edText <= panelText {
			t.Errorf("%s editor text contrast (%.2f) should exceed panel text contrast (%.2f)", def.id, edText, panelText)
		}
	}
	if checked < 30 {
		t.Fatalf("expected >= 30 standard light themes checked, got %d", checked)
	}

	shotDir := os.Getenv("THEN_LIGHT_CONTRAST_SHOTS")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	a, v := h.app, h.view
	a.settings.horizontal = false
	v.Resize(1280, 740)
	v.SetScale(1)
	tab1 := h.open(fx.first)
	h.open(fx.second)
	a.selectTab(tab1)
	a.openPanel(&a.panels.outline)
	a.snapPanel(&a.panels.outline, snapLeft)
	a.openPanel(&a.panels.ideas)
	a.snapPanel(&a.panels.ideas, snapRight)
	v.Frame()

	for _, id := range []string{"default", "standard", "coral-light", "minimal-light", "workbench-light", "promise-light", "islands-light", "flat-light"} {
		a.theme = id
		a.refreshUI()
		v.Frame()
		v.Frame()

		left, ok := v.Find(outlinePanelTitle + "パネル")
		if !ok {
			t.Fatalf("%s: outline panel missing", id)
		}
		body, ok := v.Find("縦書き本文")
		if !ok {
			t.Fatalf("%s: manuscript body missing", id)
		}
		img := v.Image()
		panelColor := img.At(int(left.X+left.W-12), int(left.Y+left.H-12))
		editorColor := img.At(int(body.X+24), int(body.Y+24))
		if panelColor == editorColor {
			t.Errorf("%s: docked panel color (%v) equals editor background (%v)", id, panelColor, editorColor)
		}
		saveThemeVerifyPNG(t, v, shotDir, id+".png")
	}
}

func TestDarkThemesPanelEditorContrast(t *testing.T) {
	skip := map[string]bool{
		"night-library-dark": true,
		"blossom-dark":       true,
		"fluent-dark":        true,
		"acrylic-glass-dark": true,
		"glass-dark":         true,
		"modus-dark":         true,
		"console-dark":       true,
		"tui-plum-dark":      true,
	}
	editorDarkThemes := map[string]bool{
		"winui-dark":     true,
		"graphite-dark":  true,
		"umber-dark":     true,
		"bronze-dark":    true,
		"moss-dark":      true,
		"violet-dark":    true,
		"rose-dark":      true,
		"aplil-dark":     true,
		"flat-dark":      true,
		"cinematic-dark": true,
		"drive-dark":     true,
	}
	checked := 0
	for _, def := range themeCatalog {
		if !def.dark || skip[def.id] {
			continue
		}
		checked++
		if def.editorBg == "" || def.editorText == "" || def.sidebarBg == "" {
			t.Fatalf("%s missing explicit editorBg/editorText/sidebarBg: %+v", def.id, def)
		}
		surface := hexContrastRatio(def.editorBg, def.sidebarBg)
		if surface < 1.04 || surface > 1.095 {
			t.Errorf("%s editor(%s) vs sidebar(%s) surface ratio = %.3f, want 1.04..1.095", def.id, def.editorBg, def.sidebarBg, surface)
		}
		edBrighter := hexContrastRatio(def.editorBg, "#000000") > hexContrastRatio(def.sidebarBg, "#000000")
		if editorDarkThemes[def.id] && edBrighter {
			t.Errorf("%s expected editor darker than panel, got editor=%s sidebar=%s", def.id, def.editorBg, def.sidebarBg)
		}
		if !editorDarkThemes[def.id] && !edBrighter {
			t.Errorf("%s expected editor brighter than panel, got editor=%s sidebar=%s", def.id, def.editorBg, def.sidebarBg)
		}
		edText := hexContrastRatio(def.editorText, def.editorBg)
		panelText := hexContrastRatio(def.text, def.sidebarBg)
		panelMuted := hexContrastRatio(def.textMuted, def.sidebarBg)
		if edText < 12.5 {
			t.Errorf("%s editor text %s on %s = %.2f, want >= 12.50", def.id, def.editorText, def.editorBg, edText)
		}
		if panelText < 8.5 {
			t.Errorf("%s panel text %s on %s = %.2f, want >= 8.50", def.id, def.text, def.sidebarBg, panelText)
		}
		if panelMuted < 4.5 {
			t.Errorf("%s panel textMuted %s on %s = %.2f, want >= 4.50", def.id, def.textMuted, def.sidebarBg, panelMuted)
		}
		if edText <= panelText+2.0 {
			t.Errorf("%s editor text contrast (%.2f) should clearly exceed panel text contrast (%.2f)", def.id, edText, panelText)
		}
		if def.topbarGrad == nil {
			if def.topbarText != def.text || def.topbarTextMuted != def.textMuted {
				t.Errorf("%s uniform header should keep topbarText==text and topbarTextMuted==textMuted", def.id)
			}
		}
	}
	if checked != 29 {
		t.Fatalf("expected 29 standard dark themes checked, got %d", checked)
	}

	shotDir := os.Getenv("THEN_DARK_CONTRAST_SHOTS")
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	a, v := h.app, h.view
	a.settings.horizontal = false
	v.Resize(1280, 740)
	v.SetScale(1)
	tab1 := h.open(fx.first)
	h.open(fx.second)
	a.selectTab(tab1)
	a.ideas.scope = a.project.Path
	a.ideas.filter = ideaInbox
	a.ideas.posts = []document.Post{
		{ID: "p1", At: "2026-12-16T08:10:00+09:00", Body: "エディタ面とパネル面のコントラスト比を見直し、本文に自然と視線が向かう配色を確認する。"},
		{ID: "p2", At: "2026-12-15T21:45:00+09:00", Body: "アイデアパネルのカードも主張しすぎない明るさに揃える。"},
	}
	a.openPanel(&a.panels.outline)
	a.snapPanel(&a.panels.outline, snapLeft)
	a.openPanel(&a.panels.ideas)
	a.snapPanel(&a.panels.ideas, snapRight)
	v.Frame()

	for _, id := range []string{
		"dark", "minimal-dark", "orchestrating-dark", "paper-dark", "promise-dark",
		"graphite-dark", "bronze-dark", "moss-dark", "aplil-dark", "flat-dark",
	} {
		a.theme = id
		a.refreshUI()
		v.Frame()
		v.Frame()

		left, ok := v.Find(outlinePanelTitle + "パネル")
		if !ok {
			t.Fatalf("%s: outline panel missing", id)
		}
		body, ok := v.Find("縦書き本文")
		if !ok {
			t.Fatalf("%s: manuscript body missing", id)
		}
		img := v.Image()
		panelColor := img.At(int(left.X+left.W-12), int(left.Y+left.H-12))
		editorColor := img.At(int(body.X+24), int(body.Y+24))
		if panelColor == editorColor {
			t.Errorf("%s: docked panel color (%v) equals editor background (%v)", id, panelColor, editorColor)
		}
		saveThemeVerifyPNG(t, v, shotDir, id+".png")
	}
}
