package main

import (
	"encoding/json"
	"slices"
	"strings"
)

type themeGallery struct {
	initial, query string
	group, mode    int
	dark, preview  bool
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

func (a *application) selectGalleryTheme(id string) {
	a.theme = id
	a.gallery.dark = getThemeDefinition(id).dark
	if a.gallery.mode != 0 {
		a.gallery.mode = 1
		if a.gallery.dark {
			a.gallery.mode = 2
		}
	}
	if a.portalOpen() {
		a.storeWritingSettings()
		a.saveState()
	}
	a.bumpApp()
}

func (a *application) revertGalleryTheme() {
	if !a.themePickerOpen || a.theme == a.gallery.initial {
		return
	}
	a.theme = a.gallery.initial
	a.gallery.dark = getThemeDefinition(a.resolvedThemeID(a.palette.def.dark)).dark
	if a.gallery.mode != 0 {
		a.gallery.mode = 1
		if a.gallery.dark {
			a.gallery.mode = 2
		}
	}
	if a.portalOpen() {
		a.storeWritingSettings()
		a.saveState()
	}
	a.bumpApp()
}

func (a *application) recordGalleryRecent() {
	if a.theme == a.gallery.initial {
		return
	}
	name := getThemeDefinition(a.resolvedThemeID(a.palette.def.dark)).label
	a.themeRecent = append([]string{name}, slices.DeleteFunc(a.themeRecent, func(x string) bool { return x == name })...)
	a.themeRecent = a.themeRecent[:min(6, len(a.themeRecent))]
	if a.portalOpen() {
		a.storeWritingSettings()
		a.saveState()
	}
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
	{"シンプル", "WinUI Glass Minimal Default Standard Islands Flat"},
	{"モノクロ", "Glass Monochrome Graphite Modus Standard Flat"},
	{"ガラス・透明", "Glass Fluent Acrylic"},
	{"端末風", "Modus Console Plum"},
	{"紙・暖色", "Graph Paper Newsroom Night Library Linen Bronze Umber Coral Rose Blossom Aplil Shuboku Dandelion"},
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
