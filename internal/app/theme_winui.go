package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"sync"
	"thennative/internal/menuui"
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
	// Match the inherited menu text, icons and shortcut colors, including on colored bars.
	m.Style(s.Padding(4), s.Radius(8), s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Shadow(s.BoxShadow{Y: 6, Blur: 22, Color: s.Hex("#000000").Alpha(.18)}))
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

// fluentGlyphTopMargin compensates for Segoe Fluent Icons glyphs whose ink sits
// above the vertical midpoint of their em-box. In flexbox Align(Center), a top
// margin of m shifts the glyph down by m/2 DIP.
var fluentGlyphTopMargin = map[string]float32{
	"files":    2,
	"snap":     2,
	"minimize": 2,
	"close":    2,
}

func fluentGlyph(name string, size float32, ink s.Color) bool {
	glyph := fluentGlyphs[name]
	if glyph == 0 || fluentIconFont() == "" {
		return false
	}
	text := ui.Text(string(glyph)).Role(ui.RoleNone).Style(s.Font(fluentIconFont()), s.FontSize(size), s.FontWeight(400), s.LineHeight(1), s.NoShrink(true), s.SingleLine(true))
	if top := fluentGlyphTopMargin[name]; top != 0 {
		text.Style(s.Margin(top, 0, 0, 0))
	}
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

func init() {
	for _, id := range []string{"fluent-light", "fluent-dark"} {
		d := getThemeDefinition(id)
		m := d
		if d.dark {
			m.tabs = "#202020"
			m.shadowCard = themeShadowSpec{y: 2, blur: 8, color: "#000000", alpha: .20}
			m.sidebarBg = "#2b2b2b"
			m.bg = "#252525"
			m.accent = "#71c6ff"
			m.border = "#404040"
		} else {
			m.tabs = "#f3f3f3"
			m.shadowCard = themeShadowSpec{y: 2, blur: 8, color: "#000000", alpha: .075}
			m.sidebarBg = "#f9f9f9"
			m.bg = "#ffffff"
			m.accent = "#0067b5"
			m.border = "#e2e2e2"
		}
		m.status = m.tabs
		m.topbarBg = m.tabs
		m.surface = m.bg
		m.editorBg, m.editorText, m.editorDark = m.bg, m.text, m.dark
		if m.dark {
			m.text, m.topbarText = "#eaeaea", "#eaeaea"
		}
		m.radiusControl = 5
		m.radiusBtn = 5

		m.id = "winui-light"
		if m.dark {
			m.id = "winui-dark"
		}
		m.label = "WinUI"
		m.description = "Windows 11 風の不透明なパネルとメニュー"
		m.material = ""
		m.swatch.bg, m.swatch.side, m.swatch.border, m.swatch.bar1, m.swatch.bar2 = m.bg, m.tabs, m.border, m.text, m.accent
		themeCatalog = append(themeCatalog, m)
	}
}

func (a *application) contextMenuStyle(m *ui.Menu) {
	if a.palette.def.winUIPreview {
		a.previewMenu(m)
		return
	}
	menuui.Style(m)
}
