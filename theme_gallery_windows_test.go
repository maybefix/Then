package main

import (
	"slices"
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
	saveAppearancePNG(t, v, "gallery.png")
	click("ガラス・透明")
	click("大きく表示")
	click("Glassのお気に入り")
	click("Glassをダークで試す")
	if a.palette.def.id != "glass-dark" || a.theme != "minimal-light" {
		t.Fatalf("preview %s saved %s", a.palette.def.id, a.theme)
	}
	a.storeWritingSettings()
	var restored application
	restored.state = a.state
	restored.loadWritingSettings()
	if restored.theme != "minimal-light" || !slices.Equal(restored.themeFavorites, []string{"Glass"}) {
		t.Fatalf("saved %s, favorites %v", restored.theme, restored.themeFavorites)
	}
	saveAppearancePNG(t, v, "gallery-large.png")
	click("原稿で比較")
	saveAppearancePNG(t, v, "gallery-try.png")
	click("一覧に戻る")
	click("キャンセル")
	if a.themePickerOpen || a.palette.def.id != "minimal-light" {
		t.Fatal("cancel did not restore Minimal")
	}
	click("テーマを選択")
	click("お気に入り")
	click("Glass")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if a.themePickerOpen || a.palette.def.id != "minimal-light" {
		t.Fatal("Escape did not restore Minimal")
	}
	click("テーマを選択")
	if err := v.Focus("テーマを検索"); err != nil {
		t.Fatal(err)
	}
	v.Type("glass")
	v.Frame()
	if _, ok := v.Find("Coral"); ok {
		t.Fatal("search did not filter")
	}
	click("Glass")
	click("適用")
	if a.theme != "glass-light" || !slices.Equal(a.themeRecent, []string{"Glass"}) {
		t.Fatalf("apply %s %v", a.theme, a.themeRecent)
	}
	click("テーマを選択")
	click("最近使用")
	click("Glassをダークで試す")
	click("適用")
	if a.theme != "glass-dark" || len(a.themeRecent) != 1 {
		t.Fatal("dark apply")
	}
	a.storeWritingSettings()
	restored.state = a.state
	restored.loadWritingSettings()
	if restored.theme != "glass-dark" || len(restored.themeRecent) != 1 {
		t.Fatal("restore")
	}
}
func TestGlassGalleryAssets(t *testing.T) {
	if len(families()) != 48 {
		t.Fatal(len(families()))
	}
	for _, d := range themeCatalog {
		for _, k := range []string{d.id, d.id + "-full"} {
			var g themeGallery
			b := g.image(k)
			if b == nil {
				t.Fatal(k)
			}
			w, _ := b.Size()
			if w < 512 {
				t.Fatal(k, w)
			}
		}
	}
}
