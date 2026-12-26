package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// Shared 24-unit outlines match the equivalent controls in Then's AppIcon.
)

var writingIcons = map[string]*ui.SVG{
	"menu":                   writingIcon("1.8", `<path d="M4 6h16M4 12h16M4 18h16"/>`),
	"tree-progress-folder":   writingIcon("2", `<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="2.5" fill="black" stroke="none"/>`),
	"tree-progress-todo":     writingIcon("2", `<circle cx="12" cy="12" r="9"/>`),
	"tree-progress-writing":  writingIcon("2", `<path d="m15 4 5 5-11 11H4v-5L15 4zm-2 2 5 5"/>`),
	"tree-progress-revising": writingIcon("2", `<path d="M12 3H5v18h10v-5m2-11 4 4-7 7h-4v-4l7-7z"/>`),
	"tree-progress-done":     writingIcon("2", `<circle cx="12" cy="12" r="9"/><path d="m8 12 3 3 5-6"/>`),
	"tree-progress-archived": writingIcon("2", `<path d="M5 9v11h14V9M3 4h18v5H3zm7 9h4"/>`),
	"vertical":               writingIcon("1.6", `<path d="M7 4v16M12 4v16M17 4v10"/>`),
	"horizontal":             writingIcon("1.6", `<path d="M4 7h16M4 12h16M4 17h10"/>`),
	"theme": writingIcon("1.6", `<circle cx="13.5" cy="6.5" r="2.5"/><circle cx="7.5" cy="10.5" r="2.5"/><circle cx="16.5" cy="14.5" r="2.5"/>
		<path d="M12 22a9 9 0 1 1 8.8-10.9 2.4 2.4 0 0 1-2.35 2.9H17a2 2 0 0 0 0 4h.35A2.4 2.4 0 0 1 19.7 21 9.1 9.1 0 0 1 12 22z"/>`),
	"settings": writingIcon("1.6", `<circle cx="12" cy="12" r="3.5"/>
		<path d="M19.4 15a1.7 1.7 0 0 0 .34 1.88l.04.04a2 2 0 1 1-2.83 2.83l-.04-.04a1.7 1.7 0 0 0-1.88-.34 1.7 1.7 0 0 0-1.03 1.56V21a2 2 0 1 1-4 0v-.06A1.7 1.7 0 0 0 8.97 19.4a1.7 1.7 0 0 0-1.88.34l-.04.04a2 2 0 1 1-2.83-2.83l.04-.04A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-1.56-1.03H3a2 2 0 1 1 0-4h.06A1.7 1.7 0 0 0 4.6 8.97a1.7 1.7 0 0 0-.34-1.88l-.04-.04a2 2 0 1 1 2.83-2.83l.04.04A1.7 1.7 0 0 0 8.97 4.6 1.7 1.7 0 0 0 10 3.06V3a2 2 0 1 1 4 0v.06a1.7 1.7 0 0 0 1.03 1.54 1.7 1.7 0 0 0 1.88-.34l.04-.04a2 2 0 1 1 2.83 2.83l-.04.04a1.7 1.7 0 0 0-.34 1.88A1.7 1.7 0 0 0 20.94 10H21a2 2 0 1 1 0 4h-.06A1.7 1.7 0 0 0 19.4 15z"/>`),
	"book":           writingIcon("1.8", `<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/>`),
	"tabFile":        writingIcon("1.7", `<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>`),
	"tabNote":        writingIcon("1.7", `<path d="M6 3h12a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1z"/><path d="M8.5 8h7M8.5 12h7M8.5 16h4.5"/>`),
	"file":           writingIcon("1.65", `<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7zM14 2v6h6"/>`),
	"folder":         writingIcon("1.65", `<path d="M3 6.5A2.5 2.5 0 0 1 5.5 4H10l2 2h6.5A2.5 2.5 0 0 1 21 8.5v8A2.5 2.5 0 0 1 18.5 19h-13A2.5 2.5 0 0 1 3 16.5z"/>`),
	"plus":           writingIcon("1.8", `<path d="M12 5v14M5 12h14"/>`),
	"idea":           writingIcon("1.65", `<path d="M9 18h6m-5 3h4m-5-6c0-2-3-3-3-7a6 6 0 0 1 12 0c0 4-3 5-3 7z"/>`),
	"idea-reply":     writingIcon("1.9", `<path d="m9 7-5 5 5 5M4 12h10a6 6 0 0 1 6 6v1"/>`),
	"idea-file":      writingIcon("1.9", `<path d="M4 13h5l1.5 3h3L15 13h5M6 5h12l2 8v6H4v-6zM9 9l3 3 3-3"/>`),
	"idea-return":    writingIcon("1.9", `<path d="M4 13h5l1.5 3h3L15 13h5M6 5h12l2 8v6H4v-6zM9 11l3-3 3 3"/>`),
	"idea-more":      writingIcon("1.9", `<circle cx="6" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="18" cy="12" r="1"/>`),
	"fullscreen":     writingIcon("1.6", `<path d="M8 3H3v5M16 3h5v5M21 16v5h-5M8 21H3v-5"/>`),
	"fullscreenExit": writingIcon("1.7", `<path d="M3 9h6V3M21 9h-6V3M15 21v-6h6M9 21v-6H3"/>`),
	"checkpointAdd":  writingIcon("1.65", `<path d="M6.5 3.5h11v17l-5.5-4-5.5 4z"/><path d="M12 7.5v5M9.5 10h5"/>`),
	"checkpoint":     writingIcon("1.65", `<path d="M6.5 3.5h11v17l-5.5-4-5.5 4z"/>`),
	"write":          writingIcon("1.8", `<path d="M6 3h9l4 4v14H6a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z"/><path d="M15 3v5h4"/><path d="M8 12h8M8 16h6"/>`),
	"continuous":     writingIcon("1.8", `<rect x="4" y="3" width="16" height="7.5" rx="1.5"/><rect x="4" y="13.5" width="16" height="7.5" rx="1.5"/><path d="M8 6.8h8M8 17.3h8"/>`),
	"corkboard":      writingIcon("1.8", `<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>`),
	"canvas":         writingIcon("1.8", `<rect x="4" y="5" width="7" height="6" rx="1.5"/><rect x="13" y="13" width="7" height="6" rx="1.5"/><path d="M11 8h3.5A2.5 2.5 0 0 1 17 10.5V13"/><path d="M13 16H9.5A2.5 2.5 0 0 1 7 13.5V11"/>`),
	"history":        writingIcon("1.8", `<path d="M3.5 12a8.5 8.5 0 1 0 2.5-6"/><path d="M3.5 4.5v4h4"/><path d="M12 7v5l3.5 2"/>`),
	"export":         writingIcon("1.8", `<path d="M12 3v12m0-12-4 4m4-4 4 4"/><path d="M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`),
	"chevronDown":    writingIcon("2", `<path d="m6 9 6 6 6-6"/>`),
	"chevronRight":   writingIcon("2", `<path d="m9 6 6 6-6 6"/>`),
	"back":           writingIcon("2", `<path d="m15 18-6-6 6-6"/>`),
	// The auxiliary panels (RightSidebar.tsx) and the properties form's
	// icons (PropertiesForm.tsx TypeIcon, PropertiesPanel.tsx), 6b8766b.
	"scene":        writingIcon("1.65", `<rect x="5" y="3" width="14" height="18" rx="1"/><path d="M5 8h14"/><path d="M9 12h6M9 16h4"/>`),
	"connections":  writingIcon("1.65", `<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`),
	"proof":        writingIcon("1.65", `<path d="M14 3H7a1 1 0 0 0-1 1v16a1 1 0 0 0 1 1h10a1 1 0 0 0 1-1V7Z"/><polyline points="14 3 14 7 18 7"/><polyline points="9 13.5 11 15.5 15 11"/>`),
	"properties":   writingIcon("1.65", `<path d="M4 6h3M4 12h3M4 18h3"/><path d="M10 6h10M10 12h10M10 18h6"/>`),
	"textTemplate": writingIcon("1.65", `<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8Z"/><path d="M14 3v5h5"/><path d="M9 12h6M9 16h4"/>`),
	"insert":       writingIcon("1.8", `<path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4"/><path d="M10 17l5-5-5-5M15 12H3"/>`),
	"snap":         writingIcon("1.65", `<rect x="3" y="3" width="7" height="18" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>`),
	"code":         writingIcon16(`<path d="m5.5 4.5-3 3.5 3 3.5M10.5 4.5l3 3.5-3 3.5"/>`),
	"set":          writingIcon16(`<path d="M2.5 4h7M2.5 8h7M2.5 12h4.5M12 9.5v5M9.5 12h5"/>`),
	"ptext":        writingIcon16(`<path d="M3 4h10M3 8h10M3 12h6"/>`),
	"pnumber":      writingIcon16(`<path d="M6 2.5 4.8 13.5M11.2 2.5 10 13.5M2.5 6h11M2 10h11"/>`),
	"pcheckbox":    writingIcon16(`<rect x="2.5" y="2.5" width="11" height="11" rx="2.5"/><path d="m5.2 8.2 2 2 3.8-4.2"/>`),
	"pdate":        writingIcon16(`<rect x="2.5" y="3.5" width="11" height="10" rx="2"/><path d="M2.5 7h11M5.5 2v3M10.5 2v3"/>`),
	"pdatetime":    writingIcon16(`<circle cx="8" cy="8" r="5.6"/><path d="M8 4.8V8l2.2 1.6"/>`),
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
	def                     themeDefinition
	theme, editor, topbar   *ui.Theme
	statusLine              *ui.Theme
	tabs, status, topbarBg  s.Color
	topbarGrad, sidebarGrad *ui.LinearGradient
	topbarAccentGrad        *ui.LinearGradient
	editorGrad, actionGrad  *ui.LinearGradient
	editorRadial            *themeRadialGrad
	actionText              s.Color
	captionDark, editorDark bool
	floatingCard            bool
	canvasBg                s.Color
	cardBorderWidth         float32
	acrylic                 *themeAcrylicSpec
	// fluent marks the Fluent themes; backdrop is set while the OS draws
	// the theme's material behind the window, with the translucent layer
	// (panels), card (manuscript) and stroke colors (theme_material.go).
	// defaultFolio marks the Default (light) Seamless Folio theme (theme_default.go).
	fluent, backdrop, defaultFolio bool
	layer, card, stroke            s.Color
}

func writingColors(dark bool) writingPalette {
	if dark {
		return writingColorsForTheme("dark", "")
	}
	return writingColorsForTheme("default", "")
}

func (a *application) toolbarButton(symbol, label string, disabled bool) ui.Element {
	if a.palette.def.winUIPreview {
		return sizedChromeButton(symbol, label, 34, 32, disabled, 16, true)
	}
	return chromeButton(symbol, label, 24, 24, disabled)
}

func chromeButton(symbol, label string, width, height float32, disabled bool) ui.Element {
	return sizedChromeButton(symbol, label, width, height, disabled, 16, false)
}

func sizedChromeButton(symbol, label string, width, height float32, disabled bool, size float32, winUI bool) ui.Element {
	button := ui.ButtonBase().Role(ui.RoleButton).Label(label).Tooltip(label).
		FocusRingOffset(-2).Disabled(disabled).
		Style(
			s.Width(width), s.Height(height), buttonRadius(4),
			s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		)
	if winUI && !disabled {
		button.Style(s.Hover(s.Background(s.Transparent)), s.Pressed(s.Background(s.Transparent)))
		previewFeedback(button)
	}
	return button.Children(func() {
		if winUI && fluentGlyph(symbol, size, s.Color{}) {
			return
		}
		if icon := writingIcons[symbol]; icon != nil {
			if symbol == "plus" {
				size = 20
			}
			ui.Icon(icon).Style(s.Width(size), s.Height(size))
		} else {
			ui.Text(symbol).Style(s.FontSize(15)).Role(ui.RoleNone)
		}
	})
}
