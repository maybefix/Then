package main

import "github.com/egoist/mygo/ui"

// Shared 24-unit outlines match the equivalent controls in Then's AppIcon.
var writingIcons = map[string]*ui.SVG{
	"menu":       writingIcon("1.8", `<path d="M4 6h16M4 12h16M4 18h16"/>`),
	"vertical":   writingIcon("1.6", `<path d="M7 4v16M12 4v16M17 4v10"/>`),
	"horizontal": writingIcon("1.6", `<path d="M4 7h16M4 12h16M4 17h10"/>`),
	"theme": writingIcon("1.6", `<circle cx="13.5" cy="6.5" r="2.5"/><circle cx="7.5" cy="10.5" r="2.5"/><circle cx="16.5" cy="14.5" r="2.5"/>
		<path d="M12 22a9 9 0 1 1 8.8-10.9 2.4 2.4 0 0 1-2.35 2.9H17a2 2 0 0 0 0 4h.35A2.4 2.4 0 0 1 19.7 21 9.1 9.1 0 0 1 12 22z"/>`),
	"settings": writingIcon("1.6", `<circle cx="12" cy="12" r="3.5"/>
		<path d="M19.4 15a1.7 1.7 0 0 0 .34 1.88l.04.04a2 2 0 1 1-2.83 2.83l-.04-.04a1.7 1.7 0 0 0-1.88-.34 1.7 1.7 0 0 0-1.03 1.56V21a2 2 0 1 1-4 0v-.06A1.7 1.7 0 0 0 8.97 19.4a1.7 1.7 0 0 0-1.88.34l-.04.04a2 2 0 1 1-2.83-2.83l.04-.04A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-1.56-1.03H3a2 2 0 1 1 0-4h.06A1.7 1.7 0 0 0 4.6 8.97a1.7 1.7 0 0 0-.34-1.88l-.04-.04a2 2 0 1 1 2.83-2.83l.04.04A1.7 1.7 0 0 0 8.97 4.6 1.7 1.7 0 0 0 10 3.06V3a2 2 0 1 1 4 0v.06a1.7 1.7 0 0 0 1.03 1.54 1.7 1.7 0 0 0 1.88-.34l.04-.04a2 2 0 1 1 2.83 2.83l-.04.04a1.7 1.7 0 0 0-.34 1.88A1.7 1.7 0 0 0 20.94 10H21a2 2 0 1 1 0 4h-.06A1.7 1.7 0 0 0 19.4 15z"/>`),
	"book":          writingIcon("1.8", `<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/>`),
	"file":          writingIcon("1.65", `<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7zM14 2v6h6"/>`),
	"folder":        writingIcon("1.65", `<path d="M3 6.5A2.5 2.5 0 0 1 5.5 4H10l2 2h6.5A2.5 2.5 0 0 1 21 8.5v8A2.5 2.5 0 0 1 18.5 19h-13A2.5 2.5 0 0 1 3 16.5z"/>`),
	"plus":          writingIcon("1.8", `<path d="M12 5v14M5 12h14"/>`),
	"checkpointAdd": writingIcon("1.65", `<path d="M6.5 3.5h11v17l-5.5-4-5.5 4z"/><path d="M12 7.5v5M9.5 10h5"/>`),
	// The auxiliary panels (RightSidebar.tsx) and the properties form's
	// icons (PropertiesForm.tsx TypeIcon, PropertiesPanel.tsx), 6b8766b.
	"scene":       writingIcon("1.65", `<rect x="5" y="3" width="14" height="18" rx="1"/><path d="M5 8h14"/><path d="M9 12h6M9 16h4"/>`),
	"connections": writingIcon("1.65", `<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`),
	"properties":  writingIcon("1.65", `<path d="M4 6h3M4 12h3M4 18h3"/><path d="M10 6h10M10 12h10M10 18h6"/>`),
	"code":        writingIcon16(`<path d="m5.5 4.5-3 3.5 3 3.5M10.5 4.5l3 3.5-3 3.5"/>`),
	"set":         writingIcon16(`<path d="M2.5 4h7M2.5 8h7M2.5 12h4.5M12 9.5v5M9.5 12h5"/>`),
	"ptext":       writingIcon16(`<path d="M3 4h10M3 8h10M3 12h6"/>`),
	"pnumber":     writingIcon16(`<path d="M6 2.5 4.8 13.5M11.2 2.5 10 13.5M2.5 6h11M2 10h11"/>`),
	"pcheckbox":   writingIcon16(`<rect x="2.5" y="2.5" width="11" height="11" rx="2.5"/><path d="m5.2 8.2 2 2 3.8-4.2"/>`),
	"pdate":       writingIcon16(`<rect x="2.5" y="3.5" width="11" height="10" rx="2"/><path d="M2.5 7h11M5.5 2v3M10.5 2v3"/>`),
	"pdatetime":   writingIcon16(`<circle cx="8" cy="8" r="5.6"/><path d="M8 4.8V8l2.2 1.6"/>`),
	"plist": writingIcon16(`<path d="M6 4h7.5M6 8h7.5M6 12h7.5"/><circle cx="3" cy="4" r=".7" fill="black"/>` +
		`<circle cx="3" cy="8" r=".7" fill="black"/><circle cx="3" cy="12" r=".7" fill="black"/>`),
	"praw": writingIcon16(`<path d="m5.5 4.5-3 3.5 3 3.5M10.5 4.5l3 3.5-3 3.5"/>`),
}

// writingIcon16 is an icon of the properties form (16 DIP view, 1.4 stroke).
func writingIcon16(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="black" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

func writingIcon(width, shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="` + width + `" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

type writingPalette struct {
	theme        *ui.Theme
	tabs, status ui.Color
}

func writingColors(dark bool) writingPalette {
	// The default and dark themes in Then 0.7.0.
	t := ui.LightTheme()
	t.Background, t.Surface = ui.Hex("#ffffff"), ui.Hex("#ffffff")
	t.Text, t.TextMuted = ui.Hex("#172033"), ui.Hex("#6d798c")
	t.Border, t.Scrollbar = ui.Hex("#dce1e8"), ui.Hex("#bcc5d1")
	t.Accent, t.SurfaceHover = ui.Hex("#193a5a"), ui.Hex("#edf0f4")
	t.Success, t.Warning, t.Danger = ui.Hex("#2f7d4a"), ui.Hex("#9b6519"), ui.Hex("#b64141")
	tabs, status := ui.Hex("#f5f7fa"), ui.Hex("#f3f5f8")
	if dark {
		t = ui.DarkTheme()
		t.Background, t.Surface = ui.Hex("#1f2529"), ui.Hex("#1d2226")
		t.Text, t.TextMuted = ui.Hex("#fcfcfc"), ui.Hex("#a9b1b6")
		t.Border, t.Scrollbar = ui.Hex("#394248"), ui.Hex("#566168")
		t.Accent, t.SurfaceHover = ui.Hex("#e6e9ed"), ui.Hex("#373f44")
		t.Success, t.Warning, t.Danger = ui.Hex("#79a88b"), ui.Hex("#c9aa70"), ui.Hex("#d47d72")
		tabs, status = ui.Hex("#252c31"), t.Surface
	}
	t.AccentHover, t.AccentPressed = t.Accent, t.Accent
	t.Selection, t.Focus = t.Accent.Alpha(.26), t.Accent
	return writingPalette{theme: t, tabs: tabs, status: status}
}

func chromeButton(c *ui.Context, symbol, label string, width, height float32, disabled bool) ui.Element {
	t := c.Theme()
	button := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Tooltip(label).
		Size(width, height).Radius(4).FocusRingOffset(-2).Disabled(disabled)
	ink := t.TextMuted
	if button.Hovered() || button.Pressed() {
		button.Background(t.SurfaceHover)
		ink = t.Text
	}
	return button.Children(func() {
		if icon := writingIcons[symbol]; icon != nil {
			size := float32(16)
			if symbol == "plus" {
				size = 20
			}
			ui.Icon(c, icon).Size(size, size).TextColor(ink)
		} else {
			ui.Text(c, symbol).FontSize(15).TextColor(ink).Role(ui.RoleNone)
		}
	})
}
