package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"sync"
	"time"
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
	"new": 0xe7c3, "open": 0xe8e5, "save": 0xe74e, "saveAs": 0xe792, "template": 0xe8a5, "format": 0xe8d2, "export": 0xe74a, "help": 0xe897, "pin": 0xe718, "history": 0xe81c,
	"appearance": 0xe790, "workspace": 0xe99c, "typography": 0xe8d2, "bodyDisplay": 0xe736, "writingSupport": 0xe70f, "startupTools": 0xe713, "about": 0xe946,
	"menu": 0xe700, "fullscreen": 0xe740, "theme": 0xe790, "settings": 0xe713,
	"plus": 0xe710, "close": 0xe711, "minimize": 0xe921, "snap": 0xe99c, "launcher": 0xf0e2,
	"search": 0xe721, "folder": 0xe8b7, "idea-more": 0xe712, "files": 0xe8fd, "file": 0xe8a5,
	"book": 0xe736, "note": 0xe70b, "collapse": 0xe70d, "restore": 0xe70e,
	"chevron-down": 0xe70d, "chevron-right": 0xe76c, "chevron-left": 0xe76b,
}

func (a *application) previewMenu(m *ui.Menu) {
	if !a.palette.def.winUIPreview {
		return
	}
	m.Style(s.Padding(4), s.Radius(8), s.Background(s.Hex(a.palette.def.sidebarBg)), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Shadow(s.BoxShadow{Y: 6, Blur: 22, Color: s.Hex("#000000").Alpha(.18)}))
	m.ItemStyle(s.Height(36), s.Padding(0, 12), s.Radius(4), s.FontSize(14))
	m.SeparatorStyle(s.Margin(4, 8))
}

func (a *application) fileItem(m *ui.Menu, label, icon string) *ui.MenuItem {
	item := m.Item(label)
	if a.palette.def.winUIPreview {
		item.Content(func(ui.MenuItemContent) {
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				fluentGlyph(icon, 16, s.Color{})
				ui.Text(label).Style(s.FontSize(14), s.SingleLine(true)).Role(ui.RoleNone)
			})
		})
	}
	return item
}

// Draw only a tint. Layout, focus and pointer capture stay on the original button.
func previewFeedback(el ui.Element) {
	c := ui.Current()
	ink := c.Theme().Text
	var from, to, value float32
	var start time.Time
	var duration time.Duration
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		target := float32(0)
		if p.Hovered() {
			target = .065
		}
		if p.Pressed() {
			target = .14
		}
		now := p.Now()
		if target != to {
			from, to, start = value, target, now
			duration = 120 * time.Millisecond
			if target > .1 {
				duration = 55 * time.Millisecond
			}
		}
		value = to
		if !c.Preferences().ReduceMotion && duration > 0 && now.Sub(start) < duration {
			left := 1 - float32(now.Sub(start))/float32(duration)
			value = to + (from-to)*left*left
			p.RepaintNext()
		}
		if value > 0 {
			p.Fill(r, ink.Alpha(value), 4)
		}
	})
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
