package main

import (
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func isAppThemeID(id string) bool {
	if _, ok := legacyThemeAliases[id]; ok {
		return true
	}
	for _, item := range themeCatalog {
		if item.id == id {
			return true
		}
	}
	return false
}

// normalizeAppTheme matches Then 6b8766b's normalizeAppTheme (src/themes.ts).
func normalizeAppTheme(theme string) string {
	if mapped, ok := legacyThemeAliases[theme]; ok {
		return mapped
	}
	for _, item := range themeCatalog {
		if item.id == theme {
			return theme
		}
	}
	return "dark"
}

// getThemeDefinition matches Then 6b8766b's getThemeDefinition (src/themes.ts).
func getThemeDefinition(id string) themeDefinition {
	for _, item := range themeCatalog {
		if item.id == id {
			return item
		}
	}
	return themeCatalog[0]
}

// resolvedThemeID maps Go's legacy labels ("システム", "ライト", "ダーク") and
// saved Tauri theme IDs to one of themeCatalog's entries.
func (a *application) resolvedThemeID(systemDark bool) string {
	switch a.theme {
	case "", "システム":
		if systemDark {
			return "dark"
		}
		return "default"
	case "ライト":
		return "default"
	case "ダーク":
		return "dark"
	default:
		return normalizeAppTheme(a.theme)
	}
}

func toLinearGradient(g *themeLinearGrad) *ui.LinearGradient {
	if g == nil || len(g.stops) < 2 {
		return nil
	}
	stops := make([]ui.GradientStop, len(g.stops))
	for i, s := range g.stops {
		c := style.Hex(s.color)
		if s.alpha < 1 {
			c = c.Alpha(s.alpha)
		}
		stops[i] = ui.GradientStop{Color: c, At: s.at}
	}
	return &ui.LinearGradient{Angle: g.angle, Stops: stops}
}

func applyThemeShadow(el ui.Element, s themeShadowSpec) ui.Element {
	if s.none || s.alpha <= 0 || s.blur <= 0 && s.spread <= 0 {
		return el
	}
	return el.Style(style.Shadow(style.BoxShadow{
		X: s.x, Y: s.y, Blur: s.blur, Spread: s.spread, Color: style.Hex(s.color).Alpha(s.alpha),
	}))
}

func clampButtonRadius(r, height float32) float32 {
	if r <= 0 {
		return 0
	}
	return min(r, height/2)
}

// The settings navigation uses the tab strip's background, which can have
// the opposite brightness from the rest of the dialog.
func (d themeDefinition) settingsNavColors() (text, muted, accent string) {
	pick := func(minimum float64, choices ...string) string {
		for _, color := range choices {
			if len(color) == 7 && hexContrast(color, d.tabs) >= minimum {
				return color
			}
		}
		if hexContrast("#ffffff", d.tabs) > hexContrast("#000000", d.tabs) {
			return "#ffffff"
		}
		return "#000000"
	}
	text = pick(4.5, d.text, d.topbarText)
	muted = pick(4.5, d.textMuted, d.topbarTextMuted, text)
	accent = pick(3, d.accent, text)
	return
}

func (d themeDefinition) winUISurface() bool {
	return d.id == "winui-light" || d.id == "winui-dark"
}

func (d themeDefinition) previewSize(normal, winUI float32) float32 {
	if d.winUIPreview {
		return winUI
	}
	return normal
}

// floatingCardThemeSpec returns the outer canvas surround color and card border
// width for themes that use Then 6b8766b's floating-card workspace layout
// (shared-variants.css, index-card.css, night-library.css).
func floatingCardThemeSpec(themeID string) (canvasBg string, borderWidth float32, ok bool) {
	switch themeID {
	case "default":
		return defaultFolioCanvasBg, 1, true
	case "standard":
		return "#eeeeee", 0, true
	case "glass-light":
		return "#ffffff", 0, true
	case "glass-dark":
		return "#18181a", 0, true
	case "minimal-light":
		return "#ececf0", 0, true
	case "minimal-dark":
		return "#08080a", 0, true
	case "graph-dark":
		return "#181718", 1, true
	case "graph-light":
		return "#fcfcfb", 1, true
	case "index-light":
		return "#eae5d8", 1, true
	case "resonance-light":
		return "#eee8f2", 0, true
	case "resonance-dark":
		return "#100a14", 0, true
	case "night-library-dark":
		return "#0d1017", 1, true
	case "blue-sky-light":
		return "#e7eaf3", 0, true
	case "blue-sky-dark":
		return "#040b1e", 0, true
	case "orchestrating-light":
		return "#e9edf5", 0, true
	case "orchestrating-dark":
		return "#090d17", 1, true
	case "shaping-light":
		return "#efefef", 0, true
	case "shaping-dark":
		return "#0d141a", 0, true
	case "express-light":
		return "#e4eee3", 0, true
	case "express-dark":
		return "#09120b", 0, true
	case "promise-light":
		return "#e4ebe7", 0, true
	case "promise-dark":
		return "#05100b", 0, true
	case "flat-light":
		return "#e3e5e8", 0, true
	case "flat-dark":
		return "#0a0e12", 0, true
	case "signal-red-light":
		return "#eeeeee", 0, true
	case "bronze-light":
		return "#f7f5f2", 0, true
	case "bronze-dark":
		return "#1c1a17", 0, true
	case "moss-light":
		return "#f4f6f4", 0, true
	case "moss-dark":
		return "#171b18", 0, true
	case "violet-light":
		return "#f5f4f8", 0, true
	case "violet-dark":
		return "#1a1920", 0, true
	case "rose-light":
		return "#f7f4f5", 0, true
	case "rose-dark":
		return "#1c181a", 0, true
	// Fluent's tertiary solid fill: one step above the tab strip, as the
	// selected tab and the work area below it.
	case "fluent-light":
		return "#f9f9f9", 1, true
	case "fluent-dark":
		return "#282828", 1, true
	case "acrylic-glass-light", "acrylic-glass-dark":
		return "", 0, true
	case "aplil-light", "blossom-light":
		return "#f5eeef", 0, true
	case "aplil-dark", "blossom-dark":
		return "#35353f", 0, true
	default:
		return "", 0, false
	}
}

func (d themeDefinition) squareControls() bool { return d.radiusCard <= 2 }

// Use the current theme even for buttons with a local radius override.
func buttonRadius(normal float32) style.Attr {
	if ui.Current().Theme().Radius == 0 {
		return style.Radius(0)
	}
	return style.Radius(normal)
}

func writingColorsForTheme(themeID, uiFont string) writingPalette {
	def := getThemeDefinition(themeID)
	if def.squareControls() {
		def.radiusControl, def.radiusBtn = 0, 0
	}
	t := ui.LightTheme()
	if def.dark {
		t = ui.DarkTheme()
	}
	t.Background, t.Surface = style.Hex(def.bg), style.Hex(def.surface)
	t.SurfaceHover = style.Hex(def.surfaceHover)
	t.Text, t.TextMuted = style.Hex(def.text), style.Hex(def.textMuted)
	t.Border, t.Scrollbar = style.Hex(def.border), style.Hex(def.scrollbar)
	t.Accent, t.AccentText = style.Hex(def.accent), style.Hex(def.onAccent)
	t.AccentHover, t.AccentPressed = t.Accent, t.Accent
	if def.accentPressed != "" {
		t.AccentPressed = style.Hex(def.accentPressed)
	}
	t.Success, t.Warning, t.Danger = style.Hex(def.success), style.Hex(def.warning), style.Hex(def.danger)
	t.Selection, t.Focus = t.Accent.Alpha(.26), t.Accent
	t.Radius = def.radiusControl
	if uiFont != "" {
		t.Font = uiFont
	}
	if isFluentTheme(def.id) {
		applyFluentTokens(t, def.dark)
	}

	var editorTheme *ui.Theme
	if def.editorBg != "" {
		e := *t
		if def.editorDark != def.dark {
			base := ui.LightTheme()
			if def.editorDark {
				base = ui.DarkTheme()
			}
			e = *base
			e.Font = t.Font
			e.Radius = t.Radius
		}
		e.Dark = def.editorDark
		e.Background = style.Hex(def.editorBg)
		e.Surface = e.Background
		if def.editorText != "" {
			e.Text = style.Hex(def.editorText)
		}
		if def.editorAccent != "" {
			e.Accent = style.Hex(def.editorAccent)
			e.AccentHover, e.AccentPressed = e.Accent, e.Accent
			e.Selection = e.Accent.Alpha(.26)
			e.Focus = e.Accent
		}
		switch def.id {
		case "night-library-dark":
			e.TextMuted = style.Hex("#817667")
			e.Border = style.Hex("#ded2be")
			e.SurfaceHover = style.Hex("#f7efdf")
			e.Scrollbar = style.Hex("#c9bdaa")
		case "blossom-dark":
			e.TextMuted = style.Hex("#776d7a")
			e.Border = style.Hex("#e5dce1")
			e.SurfaceHover = style.Hex("#f8edf2")
			e.Scrollbar = style.Hex("#b9a5b2")
		case "blossom-light":
			e.TextMuted = style.Hex("#bcb8c5")
			e.Border = style.Hex("#595966")
			e.SurfaceHover = style.Hex("#50505e")
			e.Scrollbar = style.Hex("#7d7889")
		}
		editorTheme = &e
	}

	var topbarTheme *ui.Theme
	topbarBg := style.Hex(def.topbarBg)
	if def.topbarGrad != nil || def.topbarText != def.text || def.topbarTextMuted != def.textMuted || def.topbarBg != def.bg {
		tb := *t
		tb.Background = topbarBg
		tb.Text = style.Hex(def.topbarText)
		tb.TextMuted = style.Hex(def.topbarTextMuted)
		if def.topbarCaptionDark != def.dark || def.topbarGrad != nil {
			tb.SurfaceHover = tb.Text.Alpha(.14)
		}
		if isDefaultFolioTheme(def.id) {
			applyDefaultFolioShell(&tb)
		}
		topbarTheme = &tb
	}

	var statusLine *ui.Theme
	if def.statusText != "" {
		st := *t
		st.Background = style.Hex(def.status)
		st.Surface = st.Background
		st.Text = style.Hex(def.statusText)
		st.TextMuted = style.Hex(def.statusTextMuted)
		st.Border = st.Text.Alpha(.45)
		st.SurfaceHover = st.Text.Alpha(.16)
		// Selected chips keep the theme's accent where it stands out from the
		// status line; otherwise they invert the line, as tmux does.
		st.Accent, st.AccentText = st.Text, st.Background
		if hexContrast(def.accent, def.status) >= 2 {
			st.Accent, st.AccentText = t.Accent, t.AccentText
		}
		if isDefaultFolioTheme(def.id) {
			applyDefaultFolioShell(&st)
		}
		statusLine = &st
	}

	canvasBgHex, cardBorderWidth, floatingCard := floatingCardThemeSpec(def.id)
	if def.winUISurface() {
		canvasBgHex, cardBorderWidth, floatingCard = def.tabs, 1, true
	}
	if def.tui {
		canvasBgHex, cardBorderWidth, floatingCard = def.topbarBg, 1, true
	}
	canvasBg := t.Background
	if floatingCard && canvasBgHex != "" {
		canvasBg = style.Hex(canvasBgHex)
	}
	sidebarGrad := toLinearGradient(def.sidebarGrad)
	if def.acrylic != nil {
		// The wallpaper shows wherever a surface is not glass.
		canvasBg = style.Transparent
		sidebarGrad = &acrylicTransparent
	}

	// Share WinUI controls after resolving the theme's own canvas and materials.
	def.winUIPreview = true
	return writingPalette{
		def:              def,
		theme:            t,
		editor:           editorTheme,
		topbar:           topbarTheme,
		statusLine:       statusLine,
		tabs:             style.Hex(def.tabs),
		status:           style.Hex(def.status),
		topbarBg:         topbarBg,
		topbarGrad:       toLinearGradient(def.topbarGrad),
		topbarAccentGrad: toLinearGradient(def.topbarAccentGrad),
		sidebarGrad:      sidebarGrad,
		editorGrad:       toLinearGradient(def.editorGrad),
		editorRadial:     def.editorRadial,
		actionGrad:       toLinearGradient(def.actionGrad),
		actionText:       style.Hex(def.actionText),
		captionDark:      def.topbarCaptionDark,
		editorDark:       def.editorDark,
		floatingCard:     floatingCard,
		canvasBg:         canvasBg,
		cardBorderWidth:  cardBorderWidth,
		acrylic:          def.acrylic,
		fluent:           isFluentTheme(def.id),
		defaultFolio:     isDefaultFolioTheme(def.id),
	}
}

// syncWindowChrome keeps Windows hidden-titlebar caption buttons (minimize,
// maximize, close) and native context menus legible against the active theme.
func (a *application) syncWindowChrome(darkApp, captionDark bool) {
	if a.windowChromeSynced && a.lastWindowDark == darkApp && a.lastCaptionDark == captionDark {
		return
	}
	a.windowChromeSynced = true
	a.lastWindowDark = darkApp
	a.lastCaptionDark = captionDark
	if a.setWindowChrome != nil {
		a.setWindowChrome(darkApp, captionDark)
		return
	}
	if a.window == nil {
		return
	}
	if a.theme == "" || a.theme == "システム" {
		mygo.Theme.SetSource(mygo.ThemeSystem)
	} else if darkApp {
		mygo.Theme.SetSource(mygo.ThemeDark)
	} else {
		mygo.Theme.SetSource(mygo.ThemeLight)
	}
	if captionDark {
		a.window.SetWindowButtonsTheme(mygo.ThemeDark)
	} else {
		a.window.SetWindowButtonsTheme(mygo.ThemeLight)
	}
}

func (a *application) openThemePicker(returnToSettings bool) {
	if returnToSettings {
		a.settingsOpen = false
	}
	a.returnToSettingsAfterTheme = returnToSettings
	a.themePickerScroll = nil
	a.gallery = themeGallery{initial: a.theme, dark: a.palette.def.dark}
	a.themePickerOpen = true
	a.bumpModals()
}

func (a *application) closeThemePicker() {
	if !a.themePickerOpen {
		return
	}
	a.themePickerOpen = false
	a.finishGallery()
}
func (a *application) finishGallery() {
	a.recordGalleryRecent()
	a.gallery = themeGallery{}
	a.bumpApp()
	a.themePickerScroll = nil
	if a.returnToSettingsAfterTheme {
		a.returnToSettingsAfterTheme = false
		a.settingsTab = 0
		a.settingsOpen = true
	} else {
		a.focusManuscript()
	}
	a.bumpModals()
}

// drawThemeSwatch draws a theme preview swatch using clipped child elements so
// rounded corners clip the left sidebar strip cleanly without poking out, and
// renders true CSS linear gradients on accent bars.
func drawThemeSwatch(sw themeSwatch, size float32) {
	sideW := size * 10 / 32
	barX := size * 15 / 32
	bar1Y := size * 9 / 32
	bar2Y := size * 16 / 32
	bar1W := size * 11 / 32
	bar2W := size * 8 / 32
	barH := max(float32(3), size*3/32)
	r := sw.radius
	ui.Box().Style(style.Width(size), style.Height(size), style.NoShrink(true), style.Radius(r), style.Overflow(style.Clip), style.Background(style.Hex(sw.bg))).Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Bottom(0), style.Width(sideW), style.Background(style.Hex(sw.side)))
		ui.Box().Style(style.Position(style.Absolute), style.Left(barX), style.Top(bar1Y), style.Width(bar1W), style.Height(barH), style.Radius(2), style.Background(style.Hex(sw.bar1)))
		bar2 := ui.Box().Style(style.Position(style.Absolute), style.Left(barX), style.Top(bar2Y), style.Width(bar2W), style.Height(barH), style.Radius(2))
		if grad := toLinearGradient(sw.bar2Grad); grad != nil {
			bar2.Style(ui.GradientFill(*grad))
		} else {
			bar2.Style(style.Background(style.Hex(sw.bar2)))
		}
		// Overlay border inside the rounded clip so the border sits crisply above the sidebar strip.
		ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Right(0), style.Bottom(0), style.Left(0), style.Radius(r), style.BorderWidth(1), style.BorderColor(style.Hex(sw.border)))
	})
}

// hexContrast is the WCAG contrast ratio between two #rrggbb colours.
func hexContrast(a, b string) float64 {
	lum := func(h string) float64 {
		var rgb [3]float64
		for i := range rgb {
			v, err := strconv.ParseUint(strings.TrimPrefix(h, "#")[i*2:i*2+2], 16, 8)
			if err != nil {
				return 0
			}
			c := float64(v) / 255
			if c <= 0.03928 {
				rgb[i] = c / 12.92
			} else {
				rgb[i] = math.Pow((c+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}
