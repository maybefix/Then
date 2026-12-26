package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"sync"
)

// Use the installed Windows font only. Unmapped commands retain Then's icons.
var fluentIconFont = sync.OnceValue(func() string {
	for _, f := range ui.FontFamilies() {
		if f.Name == "Segoe Fluent Icons" {
			return f.Name
		}
	}
	return ""
})

var fluentGlyphs = map[string]rune{
	"menu": 0xe700, "fullscreen": 0xe740, "theme": 0xe790, "settings": 0xe713,
	"plus": 0xe710, "close": 0xe711, "minimize": 0xe921, "snap": 0xe99c, "launcher": 0xf0e2,
	"search": 0xe721, "folder": 0xe8b7, "idea-more": 0xe712, "files": 0xe8fd, "file": 0xe8a5,
	"book": 0xe736, "note": 0xe70b, "collapse": 0xe70d, "restore": 0xe70e,
	"chevron-down": 0xe70d, "chevron-right": 0xe76c, "chevron-left": 0xe76b,
}

func fluentGlyph(name string, size float32, ink s.Color) bool {
	glyph := fluentGlyphs[name]
	if glyph == 0 || fluentIconFont() == "" {
		return false
	}
	text := ui.Text(string(glyph)).Role(ui.RoleNone).Style(s.Font(fluentIconFont()), s.FontSize(size), s.FontWeight(400), s.LineHeight(1), s.NoShrink(true), s.SingleLine(true))
	if ink.IsSet() {
		text.Style(s.TextColor(ink))
	}
	return true
}

func (a *application) workspaceGlyph(name string, size float32, ink s.Color) {
	if a.palette.def.winUIPreview && fluentGlyph(name, size, ink) {
		return
	}
	panelIcon(name, size, ink)
}
