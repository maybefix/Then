package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestGlassGallery(t *testing.T) {
	a := &application{settings: defaultWritingSettings(), theme: "minimal-light"}
	a.addTab("# 灯台\n\n朝の港には、まだ誰もいなかった。", document.File{Path: "潮待ち.md"})
	v := ui.NewTester(a.view, 1440, 900)
	v.Frame()
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
		v.Frame()
	}

	click("テーマを選択")
	saveAppearancePNG(t, v, "gallery-vector-light.png")

	// Single-variant families omit redundant sun/moon toggle buttons.
	if _, ok := v.Find("Coralをライトで試す"); ok {
		t.Fatal("single-variant theme should not show light/dark toggle button")
	}
	if _, ok := v.Find("Defaultをライトで試す"); !ok {
		t.Fatal("dual-variant theme missing light toggle button")
	}
	if _, ok := v.Find("元に戻す"); ok {
		t.Fatal("revert button should stay hidden before any change")
	}

	// Clicking a variant applies immediately without a separate Apply button.
	click("ガラス・透明")
	click("Glassのお気に入り")
	click("Glassをダークで試す")
	if a.theme != "glass-dark" || a.palette.def.id != "glass-dark" {
		t.Fatalf("immediate apply failed: theme=%s palette=%s", a.theme, a.palette.def.id)
	}
	saveAppearancePNG(t, v, "gallery-vector-glass-dark.png")

	// Compare on manuscript still works and preserves immediate selection.
	click("原稿で比較")
	saveAppearancePNG(t, v, "gallery-vector-compare.png")
	click("一覧に戻る")

	// Explicit revert restores the initial theme.
	click("元に戻す")
	if a.theme != "minimal-light" || a.palette.def.id != "minimal-light" {
		t.Fatalf("revert failed: theme=%s palette=%s", a.theme, a.palette.def.id)
	}
	click("閉じる")
	if a.themePickerOpen || len(a.themeRecent) != 0 {
		t.Fatalf("reverted close should not record recent: open=%v recent=%v", a.themePickerOpen, a.themeRecent)
	}

	// Selecting and closing with Escape keeps the newly selected theme and records recent.
	click("テーマを選択")
	click("お気に入り")
	click("Glass")
	if a.theme != "glass-light" {
		t.Fatalf("theme = %q, want glass-light", a.theme)
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if a.themePickerOpen || a.theme != "glass-light" || !slices.Equal(a.themeRecent, []string{"Glass"}) {
		t.Fatalf("escape close: open=%v theme=%s recent=%v", a.themePickerOpen, a.theme, a.themeRecent)
	}

	// Search filters and dark switch + close persists favorites and recent.
	click("テーマを選択")
	if err := v.Focus("テーマを検索"); err != nil {
		t.Fatal(err)
	}
	v.Type("glass")
	v.Frame()
	if _, ok := v.Find("Coral"); ok {
		t.Fatal("search did not filter")
	}
	click("Glassをダークで試す")
	click("閉じる")
	if a.theme != "glass-dark" || !slices.Equal(a.themeRecent, []string{"Glass"}) {
		t.Fatalf("dark apply: theme=%s recent=%v", a.theme, a.themeRecent)
	}
	a.storeWritingSettings()
	var restored application
	restored.state = a.state
	restored.loadWritingSettings()
	if restored.theme != "glass-dark" || !slices.Equal(restored.themeFavorites, []string{"Glass"}) || !slices.Equal(restored.themeRecent, []string{"Glass"}) {
		t.Fatalf("restore failed: theme=%s fav=%v recent=%v", restored.theme, restored.themeFavorites, restored.themeRecent)
	}
}

func TestGlassGalleryFamilies(t *testing.T) {
	fams := families()
	if len(fams) != 48 {
		t.Fatalf("families = %d, want 48", len(fams))
	}
	for _, f := range fams {
		covered := false
		for _, g := range galleryGroups[3:] {
			if strings.Contains(" "+g.labels+" ", " "+f.name+" ") {
				covered = true
				break
			}
		}
		if !covered {
			t.Errorf("family %q is not in any style group", f.name)
		}
	}
}
