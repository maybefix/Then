package main

import (
	"fmt"

	"github.com/egoist/mygo"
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
		c := ui.Hex(s.color)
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
	return el.Shadow(s.x, s.y, s.blur, s.spread, ui.Hex(s.color).Alpha(s.alpha))
}

func clampButtonRadius(r, height float32) float32 {
	if r <= 0 {
		return 0
	}
	return min(r, height/2)
}

// floatingCardThemeSpec returns the outer canvas surround color and card border
// width for themes that use Then 6b8766b's floating-card workspace layout
// (shared-variants.css, index-card.css, night-library.css).
func floatingCardThemeSpec(themeID string) (canvasBg string, borderWidth float32, ok bool) {
	switch themeID {
	case "standard":
		return "#eeeeee", 0, true
	case "minimal-light":
		return "#ececf0", 0, true
	case "minimal-dark":
		return "#08080a", 0, true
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
	case "mono-press-light":
		return "#f0f0f0", 2, true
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
	case "fluent-light":
		return "#f3f3f3", 1, true
	case "fluent-dark":
		return "#202020", 1, true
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

func writingColorsForTheme(themeID, uiFont string) writingPalette {
	def := getThemeDefinition(themeID)
	t := ui.LightTheme()
	if def.dark {
		t = ui.DarkTheme()
	}
	t.Background, t.Surface = ui.Hex(def.bg), ui.Hex(def.surface)
	t.SurfaceHover = ui.Hex(def.surfaceHover)
	t.Text, t.TextMuted = ui.Hex(def.text), ui.Hex(def.textMuted)
	t.Border, t.Scrollbar = ui.Hex(def.border), ui.Hex(def.scrollbar)
	t.Accent, t.AccentText = ui.Hex(def.accent), ui.Hex(def.onAccent)
	t.AccentHover, t.AccentPressed = t.Accent, t.Accent
	t.Success, t.Warning, t.Danger = ui.Hex(def.success), ui.Hex(def.warning), ui.Hex(def.danger)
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
		e.Background = ui.Hex(def.editorBg)
		e.Surface = e.Background
		if def.editorText != "" {
			e.Text = ui.Hex(def.editorText)
		}
		if def.editorAccent != "" {
			e.Accent = ui.Hex(def.editorAccent)
			e.AccentHover, e.AccentPressed = e.Accent, e.Accent
			e.Selection = e.Accent.Alpha(.26)
			e.Focus = e.Accent
		}
		switch def.id {
		case "night-library-dark":
			e.TextMuted = ui.Hex("#817667")
			e.Border = ui.Hex("#ded2be")
			e.SurfaceHover = ui.Hex("#f7efdf")
			e.Scrollbar = ui.Hex("#c9bdaa")
		case "blossom-dark":
			e.TextMuted = ui.Hex("#776d7a")
			e.Border = ui.Hex("#e5dce1")
			e.SurfaceHover = ui.Hex("#f8edf2")
			e.Scrollbar = ui.Hex("#b9a5b2")
		case "blossom-light":
			e.TextMuted = ui.Hex("#bcb8c5")
			e.Border = ui.Hex("#595966")
			e.SurfaceHover = ui.Hex("#50505e")
			e.Scrollbar = ui.Hex("#7d7889")
		}
		editorTheme = &e
	}

	var topbarTheme *ui.Theme
	topbarBg := ui.Hex(def.topbarBg)
	if def.topbarGrad != nil || def.topbarText != def.text || def.topbarTextMuted != def.textMuted || def.topbarBg != def.bg {
		tb := *t
		tb.Background = topbarBg
		tb.Text = ui.Hex(def.topbarText)
		tb.TextMuted = ui.Hex(def.topbarTextMuted)
		if def.topbarCaptionDark != def.dark || def.topbarGrad != nil {
			tb.SurfaceHover = tb.Text.Alpha(.14)
		}
		topbarTheme = &tb
	}

	canvasBgHex, cardBorderWidth, floatingCard := floatingCardThemeSpec(def.id)
	canvasBg := t.Background
	if floatingCard && canvasBgHex != "" {
		canvasBg = ui.Hex(canvasBgHex)
	}
	sidebarGrad := toLinearGradient(def.sidebarGrad)
	if def.acrylic != nil {
		// The wallpaper shows wherever a surface is not glass.
		canvasBg = ui.Transparent
		sidebarGrad = &acrylicTransparent
	}

	return writingPalette{
		def:              def,
		theme:            t,
		editor:           editorTheme,
		topbar:           topbarTheme,
		tabs:             ui.Hex(def.tabs),
		status:           ui.Hex(def.status),
		topbarBg:         topbarBg,
		topbarGrad:       toLinearGradient(def.topbarGrad),
		topbarAccentGrad: toLinearGradient(def.topbarAccentGrad),
		sidebarGrad:      sidebarGrad,
		editorGrad:       toLinearGradient(def.editorGrad),
		editorRadial:     def.editorRadial,
		actionGrad:       toLinearGradient(def.actionGrad),
		actionText:       ui.Hex(def.actionText),
		captionDark:      def.topbarCaptionDark,
		editorDark:       def.editorDark,
		floatingCard:     floatingCard,
		canvasBg:         canvasBg,
		cardBorderWidth:  cardBorderWidth,
		acrylic:          def.acrylic,
		fluent:           isFluentTheme(def.id),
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
	a.themePickerOpen = true
}

// drawThemeSwatch draws a theme preview swatch using clipped child elements so
// rounded corners clip the left sidebar strip cleanly without poking out, and
// renders true CSS linear gradients on accent bars.
func drawThemeSwatch(c *ui.Context, sw themeSwatch, size float32) {
	sideW := size * 10 / 32
	barX := size * 15 / 32
	bar1Y := size * 9 / 32
	bar2Y := size * 16 / 32
	bar1W := size * 11 / 32
	bar2W := size * 8 / 32
	barH := max(float32(3), size*3/32)
	r := sw.radius
	ui.Box(c).Size(size, size).Shrink(0).Radius(r).Clip().
		Background(ui.Hex(sw.bg)).Children(func() {
		ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(sideW).Background(ui.Hex(sw.side))
		ui.Box(c).Absolute().Left(barX).Top(bar1Y).Size(bar1W, barH).Radius(2).Background(ui.Hex(sw.bar1))
		bar2 := ui.Box(c).Absolute().Left(barX).Top(bar2Y).Size(bar2W, barH).Radius(2)
		if grad := toLinearGradient(sw.bar2Grad); grad != nil {
			bar2.LinearGradient(*grad)
		} else {
			bar2.Background(ui.Hex(sw.bar2))
		}
		// Overlay border inside the rounded clip so the border sits crisply above the sidebar strip.
		ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(r).Border(1, ui.Hex(sw.border))
	})
}

func (a *application) themePickerView(c *ui.Context) {
	if !a.themePickerOpen {
		return
	}
	t := c.Theme()
	pal := a.palette
	selectedID := a.resolvedThemeID(t.Dark)
	width, height := c.Size()
	panelW := min(float32(900), max(280, width-48))
	panelH := min(float32(760), max(260, height-56))
	cols := 3
	if panelW < 720 {
		cols = 2
	}
	if panelW < 420 {
		cols = 1
	}
	modalRadius := min(float32(16), max(pal.def.radiusCard, 0))
	cardRadius := min(float32(16), max(pal.def.radiusCard, 0))

	ui.DialogBase(c.Key("theme picker dialog"), &a.themePickerOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.38))
		panel.Label("テーマを選択").Size(panelW, panelH).Background(t.Background).Border(1, t.Border).Radius(modalRadius).Clip()
		applyThemeShadow(panel, pal.def.shadowModal)

		// Header
		ui.Row(c).FillWidth().MinHeight(64).Shrink(0).AlignItems(ui.Center).Padding(10, 16).Gap(12).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "テーマを選択").Role(ui.RoleHeading).FontSize(18).FontWeight(650)
				ui.Text(c, "選択内容はすぐにプレビューされ、自動的に保存されます。").FontSize(11).TextColor(t.TextMuted)
			})
			if chromeButton(c, "×", "テーマ選択を閉じる", 30, 30, false).Clicked() {
				a.themePickerOpen = false
			}
		})

		// Body
		ui.Scroll(c.Key("theme picker body")).Grow(1).MinHeight(0).FillWidth().ScrollbarAxes(false, true).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(22).Children(func() {
				groups := [...]struct {
					title string
					dark  bool
				}{
					{"ライト", false},
					{"ダーク", true},
				}
				for _, g := range groups {
					var items []themeDefinition
					for _, def := range themeCatalog {
						if def.dark == g.dark {
							items = append(items, def)
						}
					}
					ui.Column(c.Key(g.title)).FillWidth().Gap(9).Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
							ui.Text(c, g.title).Role(ui.RoleHeading).FontSize(13).FontWeight(650)
							ui.Text(c, fmt.Sprintf("%dテーマ", len(items))).FontSize(10).TextColor(t.TextMuted)
						})
						for i := 0; i < len(items); i += cols {
							ui.Row(c).FillWidth().Gap(8).Children(func() {
								for j := 0; j < cols; j++ {
									idx := i + j
									if idx >= len(items) {
										ui.Box(c).Grow(1).MinWidth(0)
										continue
									}
									def := items[idx]
									selected := def.id == selectedID
									cardLabel := def.label
									if def.dark {
										cardLabel = def.label + "（ダーク）"
									}
									card := ui.ButtonBase(c.Key(def.id)).Role(ui.RoleRadio).Label(cardLabel).
										AccessSelected(selected).Tooltip(def.label + " — " + def.description).
										Grow(1).MinWidth(0).Padding(9).Gap(8).AlignItems(ui.Center).Justify(ui.Start).Radius(cardRadius)
									switch {
									case selected:
										card.Background(t.Accent.Alpha(.10)).Border(2, t.Accent)
									case card.Hovered():
										card.Background(t.SurfaceHover).Border(1, t.Border)
									default:
										card.Background(t.Surface).Border(1, t.Border)
									}
									card.Children(func() {
										drawThemeSwatch(c, def.swatch, 32)
										ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
											ui.Text(c, def.label).FontSize(12).FontWeight(650).SingleLine().Ellipsis("…")
											ui.Text(c, def.description).FontSize(10).LineHeight(1.35).TextColor(t.TextMuted)
										})
									})
									if selected {
										card.AutoFocus()
									}
									if card.Clicked() {
										a.theme = def.id
									}
								}
							})
						}
					})
				}
			})
		})

		// Footer
		ui.Row(c).Height(54).FillWidth().Shrink(0).Justify(ui.End).AlignItems(ui.Center).Padding(0, 16).
			BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
			if ui.Button(c, "閉じる").Clicked() {
				a.themePickerOpen = false
			}
		})
	})

	if !a.themePickerOpen {
		if a.returnToSettingsAfterTheme {
			a.returnToSettingsAfterTheme = false
			a.settingsTab = 0
			a.settingsOpen = true
		} else {
			a.focusManuscript()
		}
	}
}
