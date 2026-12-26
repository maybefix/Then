package main

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func glassTheme(dark bool) themeDefinition {
	b := themeDefinition{id: "glass-light", label: "Glass", glass: true, description: "白い原稿と透明な操作パネル", bg: "#ffffff", editorBg: "#ffffff", text: "#1c1c1e", textMuted: "#6e6e73", accent: "#242426", onAccent: "#ffffff", surfaceHover: "#f5f5f7", border: "#e8e8eb", scrollbar: "#b8b8bd", success: "#248a3d", warning: "#9a6700", danger: "#c9342f", radiusControl: 12, radiusCard: 20, radiusBtn: 999, shadowCard: themeShadowSpec{none: true}, shadowPopover: themeShadowSpec{y: 6, blur: 24, color: "#14141c", alpha: .085}, shadowModal: themeShadowSpec{y: 18, blur: 54, color: "#14141c", alpha: .18}}
	if dark {
		b.id = "glass-dark"
		b.description = "チャコールの原稿と透明な操作パネル"
		b.bg = "#242426"
		b.editorBg = "#18181a"
		b.text = "#e9e9ec"
		b.textMuted = "#aaaab0"
		b.accent = "#eeeeef"
		b.onAccent = "#111113"
		b.surfaceHover = "#333336"
		b.border = "#353538"
		b.scrollbar = "#515154"
		b.success = "#32d74b"
		b.warning = "#ffd60a"
		b.danger = "#ff6961"
		b.shadowPopover.alpha = .2
		b.shadowModal.alpha = .36
	}
	b.dark, b.editorDark, b.topbarCaptionDark = dark, dark, dark
	b.surface, b.sidebarBg = b.bg, b.bg
	b.tabs, b.status, b.topbarBg = b.editorBg, b.editorBg, b.editorBg
	b.topbarText, b.editorText, b.topbarTextMuted = b.text, b.text, b.textMuted
	b.editorAccent, b.actionText = b.accent, b.onAccent
	b.swatch = themeSwatch{bg: b.editorBg, side: b.surfaceHover, border: b.border, bar1: b.text, bar2: b.textMuted, radius: 8}
	return b
}
func (a *application) footerHeight() float32 {
	if a.palette.def.glass {
		return 42
	}
	return a.palette.def.previewSize(workspaceFooterHeight, 44)
}
func (a *application) pinnedHeight(h float32) float32 {
	if a.palette.def.glass {
		return max(40, h)
	}
	return max(26, h)
}
func (p writingPalette) glassTone(light, dark string) s.Color {
	if p.def.dark {
		return s.Hex(dark)
	}
	return s.Hex(light)
}
func (p writingPalette) glassDivider() {
	if p.def.glass {
		ui.Box().Style(s.Width(1), s.Height(14), s.Background(p.glassTone("#dedee2", "#515155")))
	}
}
func (p writingPalette) glassSurface(e ui.Element, r float32) {
	e.Style(s.Background(s.Transparent), s.Radius(r), s.Shadow(s.BoxShadow{Y: 1, Blur: 5, Color: s.Hex("#14141c").Alpha(.07)}))
	clarity, tint, lower := float32(.52), s.Hex("#b8b8bf").Alpha(.14), float32(.15)
	if p.def.dark {
		clarity, tint, lower = .44, s.Hex("#242426").Alpha(.25), .055
	}
	e.Material(glass.Glass{Interactive: r < 20, Clarity: clarity, Tint: tint})
	p.liquidGlass(e, r)
	white, edge := s.Hex("#ffffff"), s.Hex("#6c6c76")
	if p.def.dark {
		white, edge = white.Alpha(.22), s.Hex("#bbbbbf")
	}
	e.Style(ui.BorderGradient(ui.ConicGradient{Stops: []ui.GradientStop{
		{Color: white, At: 0}, {Color: edge.Alpha(.09), At: .17}, {Color: white, At: .37}, {Color: edge.Alpha(lower), At: .5}, {Color: edge.Alpha(.07), At: .72}, {Color: white, At: .87}, {Color: white, At: 1},
	}}))
}
func (p writingPalette) glassControls(fn func()) {
	if !p.def.glass {
		fn()
		return
	}
	e := ui.Row().Style(s.Height(30), s.Align(s.Center), s.Gap(5), s.Padding(0, 5), s.NoShrink(true))
	p.glassSurface(e, 15)
	e.Children(fn)
}
