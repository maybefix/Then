package main

import (
	"embed"
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
)

// The fixture in TestGenerateQuickstartScreenshots generates these, never a user's manuscript.
//
//go:embed assets/theme-previews/*.png
var galleryImages embed.FS

type themeGallery struct {
	selected, query      string
	group, mode          int
	dark, large, preview bool
	images               map[string]*ui.Bitmap
}

func (a *application) displayTheme() string {
	if a.themePickerOpen && a.gallery.selected != "" {
		return a.gallery.selected
	}
	return a.theme
}
func (st *appState) readGalleryLists(a *application) {
	read := func(key string) []string {
		var names, out []string
		if json.Unmarshal(st.settings[key], &names) != nil {
			return nil
		}
		for _, name := range names {
			if !slices.Contains(out, name) && slices.ContainsFunc(themeCatalog, func(d themeDefinition) bool { return d.label == name }) {
				out = append(out, name)
			}
		}
		return out
	}
	a.themeFavorites = read("themeFavorites")
	a.themeRecent = read("themeRecent")
}
func (a *application) applyGallery() {
	if !a.themePickerOpen {
		return
	}
	a.theme = a.gallery.selected
	name := getThemeDefinition(a.theme).label
	a.themeRecent = append([]string{name}, slices.DeleteFunc(a.themeRecent, func(x string) bool { return x == name })...)
	a.themeRecent = a.themeRecent[:min(6, len(a.themeRecent))]
	if a.portalOpen() {
		a.storeWritingSettings()
		a.saveState()
	}
	a.closeThemePicker()
}
func (a *application) toggleFavorite(name string) {
	if i := slices.Index(a.themeFavorites, name); i >= 0 {
		a.themeFavorites = slices.Delete(a.themeFavorites, i, i+1)
	} else {
		a.themeFavorites = append(a.themeFavorites, name)
	}
	if a.portalOpen() {
		a.storeWritingSettings()
		a.saveState()
	}
}

var galleryGroups = []struct{ title, labels string }{
	{"すべて", ""}, {"お気に入り", ""}, {"最近使用", ""},
	{"シンプル", "Glass Minimal Default Standard Islands Flat"},
	{"モノクロ", "Glass Monochrome Graphite Modus Standard Flat"},
	{"ガラス・透明", "Glass Fluent Acrylic"},
	{"端末風", "Modus Console Plum"},
	{"紙・暖色", "Paper Newsroom Night Library Linen Bronze Umber Coral Rose Blossom Aplil Shuboku Dandelion"},
	{"寒色", "Nagoya BlueSky Drive Resonance Air Water Slate Tech Workbench Worker Education Violet Cinematic"},
	{"鮮やか", "Promise Passion Red Express Hands Moss Orchestrating Shaping Precious Index"},
}
var galleryModes = []string{"両方", "ライト", "ダーク"}

type galleryFamily struct {
	name        string
	light, dark string
	keywords    string
}

func families() []galleryFamily {
	var out []galleryFamily
	idx := map[string]int{}
	for _, d := range themeCatalog {
		i, ok := idx[d.label]
		if !ok {
			i = len(out)
			idx[d.label] = i
			out = append(out, galleryFamily{name: d.label})
		}
		f := &out[i]
		if d.dark {
			f.dark = d.id
		} else {
			f.light = d.id
		}
		f.keywords += " " + d.description + " " + d.id
	}
	return out
}
func (f galleryFamily) variant(dark bool) string {
	if f.light == "" || dark && f.dark != "" {
		return f.dark
	}
	return f.light
}
func (a *application) galleryItems(group int, query string) []galleryFamily {
	var out []galleryFamily
	var order []string
	switch group {
	case 1:
		order = a.themeFavorites
	case 2:
		order = a.themeRecent
	}
	q := strings.ToLower(strings.TrimSpace(query))
	for _, f := range families() {
		if a.gallery.mode == 1 && f.light == "" || a.gallery.mode == 2 && f.dark == "" {
			continue
		}
		if group == 1 || group == 2 {
			if !slices.Contains(order, f.name) {
				continue
			}
		} else if group > 2 && !strings.Contains(" "+galleryGroups[group].labels+" ", " "+f.name+" ") {
			continue
		}
		if strings.Contains(strings.ToLower(f.name+f.keywords), q) {
			out = append(out, f)
		}
	}
	if order != nil {
		slices.SortStableFunc(out, func(x, y galleryFamily) int { return slices.Index(order, x.name) - slices.Index(order, y.name) })
	}
	return out
}
func (g *themeGallery) image(id string) *ui.Bitmap {
	if g.images == nil {
		g.images = make(map[string]*ui.Bitmap)
	}
	if b := g.images[id]; b != nil {
		return b
	}
	data, err := galleryImages.ReadFile("assets/theme-previews/" + id + ".png")
	if err != nil {
		return nil
	}
	b, _ := ui.DecodeBitmap(data)
	g.images[id] = b
	return b
}
