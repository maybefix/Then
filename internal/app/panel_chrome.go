package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type panelColors struct {
	sidebar, strong, border, secondary, faint, accentStrong s.Color
}

func (a *application) workspacePanelColors() panelColors {
	return panelTheme()
}

func panelTheme() panelColors {
	t := ui.Current().Theme()
	return panelColors{
		sidebar:      t.Surface,
		strong:       t.SurfaceHover,
		border:       t.Border,
		secondary:    t.Text,
		faint:        t.TextMuted,
		accentStrong: t.Accent,
	}
}

func panelButton(label string, width, height float32, disabled bool) ui.Element {
	attrs := []s.Attr{s.NoShrink(true)}
	if width > 0 {
		attrs = append(attrs, s.Width(width))
	}
	if height > 0 {
		attrs = append(attrs, s.Height(height))
	}
	return ui.ButtonBase().Role(ui.RoleButton).Label(label).Tooltip(label).
		Style(attrs...).FocusRingOffset(-2).Disabled(disabled).KeepFocus()
}

func panelIcon(name string, size float32, ink s.Color) {
	if icon := writingIcons[name]; icon != nil {
		ui.Icon(icon).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(ink))
		return
	}
	panelIconDraw(name, size, func() s.Color { return ink })
}

func panelIconDraw(name string, size float32, inkFn func() s.Color) ui.Element {
	return ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		ink := inkFn()
		scale := size / 24
		var path ui.Path
		line := func(x0, y0, x1, y1 float32) {
			path.MoveTo(r.X+x0*scale, r.Y+y0*scale).LineTo(r.X+x1*scale, r.Y+y1*scale)
		}
		rect := func(x, y, w, h, radius float32) {
			p.Border(ui.Rect{X: r.X + x*scale, Y: r.Y + y*scale, W: w * scale, H: h * scale}, ink, 1.65*scale, radius*scale)
		}
		switch name {
		case "launcher":
			rect(4, 4, 6, 6, 1)
			rect(14, 4, 6, 6, 1)
			rect(4, 14, 6, 6, 1)
			rect(14, 14, 6, 6, 1)
		case "files":
			rect(8, 6, 11, 14, 1.5)
			line(5, 16, 5, 3)
			line(5, 3, 15, 3)
			line(11, 11, 16, 11)
			line(11, 15, 16, 15)
		case "write":
			rect(5, 3, 14, 18, 2)
			line(9, 8, 15, 8)
			line(9, 12, 15, 12)
			line(9, 16, 13, 16)
		case "search":
			rect(4, 4, 12, 12, 6)
			line(14.5, 14.5, 20, 20)
		case "minimize":
			line(6, 17, 18, 17)
		case "close":
			line(6, 6, 18, 18)
			line(18, 6, 6, 18)
		case "swap": // Tauri's swapHorizontal
			line(4, 8, 20, 8)
			line(16, 4, 20, 8)
			line(20, 8, 16, 12)
			line(20, 16, 4, 16)
			line(8, 12, 4, 16)
			line(4, 16, 8, 20)
		case "collapse":
			line(5, 3, 12, 10)
			line(12, 10, 19, 3)
			line(5, 9, 12, 16)
			line(12, 16, 19, 9)
			line(4, 21, 20, 21)
		case "restore":
			line(5, 15, 12, 8)
			line(12, 8, 19, 15)
			line(5, 21, 12, 14)
			line(12, 14, 19, 21)
		case "pen":
			line(15, 5, 19, 9)
			line(4, 20, 8.5, 19)
			line(8.5, 19, 18.5, 9)
			line(18.5, 9, 14.5, 5)
			line(14.5, 5, 4.5, 15)
			line(4.5, 15, 4, 20)
		case "file-plus":
			line(14, 2, 6, 2)
			line(6, 2, 4, 4)
			line(4, 4, 4, 20)
			line(4, 20, 6, 22)
			line(6, 22, 18, 22)
			line(18, 22, 20, 20)
			line(20, 20, 20, 8)
			line(20, 8, 14, 2)
			line(14, 2, 14, 8)
			line(14, 8, 20, 8)
			line(12, 12, 12, 18)
			line(9, 15, 15, 15)
		case "arrow":
			line(5, 12, 19, 12)
			line(13, 6, 19, 12)
			line(19, 12, 13, 18)
		case "chevron-right":
			line(9, 5, 16, 12)
			line(16, 12, 9, 19)
		case "chevron-left":
			line(15, 5, 8, 12)
			line(8, 12, 15, 19)
		case "chevron-down":
			line(7, 9.5, 12, 14.5)
			line(12, 14.5, 17, 9.5)
		}
		p.StrokePath(&path, 1.65*scale, ink)
	})
}

func panelIconButton(icon, label string, width, height, radius float32, disabled, active bool) ui.Element {
	return panelIconButtonOn(icon, label, width, height, radius, disabled, active, s.Color{})
}

// panelIconButtonOn is panelIconButton on a filled background: when on is
// set, the icon keeps that colour, hovered or not.
func panelIconButtonOn(icon, label string, width, height, radius float32, disabled, active bool, on s.Color) ui.Element {
	return sizedPanelIconButton(icon, label, width, height, radius, disabled, active, on, 14)
}

func (a *application) workspaceIconButton(icon, label string, width, height, radius float32, disabled, active bool) ui.Element {
	if a.palette.def.winUIPreview {
		return sizedPanelIconButton(icon, label, max(32, width), 32, 4, disabled, active, s.Color{}, 16)
	}
	return panelIconButton(icon, label, width, height, radius, disabled, active)
}

func sizedPanelIconButton(icon, label string, width, height, radius float32, disabled, active bool, on s.Color, size float32) ui.Element {
	ink := s.Palette.TextMuted
	attrs := []s.Attr{buttonRadius(radius)}
	switch {
	case on.IsSet() && !disabled:
		ink = on
		attrs = append(attrs, s.TextColor(ink), styleHoverPressed(s.Background(ink.Alpha(.2)), s.TextColor(ink)))
	case disabled:
		ink = ink.Alpha(.4)
		attrs = append(attrs, s.TextColor(ink))
	case active:
		ink = s.Palette.Text
		attrs = append(attrs, s.TextColor(ink), s.Background(s.Palette.SurfaceHover))
	default:
		attrs = append(attrs, s.TextColor(ink), styleHoverPressed(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	}
	button := panelButton(label, width, height, disabled).Style(attrs...)
	if size == 16 && !disabled && !active {
		button.Style(s.Hover(s.Background(s.Transparent)), s.Pressed(s.Background(s.Transparent)))
		previewFeedback(button)
	}
	if size == 16 && fluentGlyphs[icon] != 0 && fluentIconFont() != "" {
		if icon == "close" || icon == "minimize" || icon == "collapse" || icon == "restore" {
			size = 12
		} else if icon == "snap" {
			size = 14
		}
		return button.Children(func() { fluentGlyph(icon, size, s.Color{}) })
	}
	if svg := writingIcons[icon]; svg != nil {
		return button.Children(func() {
			ui.Icon(svg).Style(s.Width(size), s.Height(size), s.NoShrink(true))
		})
	}
	var hot bool
	var iconEl ui.Element
	if !disabled && !active {
		button.OnHover(func(in bool) {
			hot = in
			if iconEl.Valid() {
				iconEl.Repaint()
			}
		})
	}
	return button.Children(func() {
		iconEl = panelIconDraw(icon, size, func() s.Color {
			if hot && !on.IsSet() {
				return s.Palette.Text
			}
			return ink
		})
	})
}
