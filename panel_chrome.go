package main

import "github.com/egoist/mygo/ui"

type panelColors struct {
	sidebar, strong, border, secondary, faint, accentStrong ui.Color
}

func panelTheme(c *ui.Context) panelColors {
	if c.Theme().Dark {
		return panelColors{ui.Hex("#252c31"), ui.Hex("#2a3136"), ui.Hex("#566168"),
			ui.Hex("#d9dee1"), ui.Hex("#7f898f"), ui.Hex("#fcfcfc")}
	}
	return panelColors{ui.Hex("#f5f7fa"), ui.Hex("#f4f6f9"), ui.Hex("#bcc5d1"),
		ui.Hex("#3d4b61"), ui.Hex("#929dad"), ui.Hex("#0f2c46")}
}

func panelButton(c *ui.Context, label string, width, height float32, disabled bool) ui.Element {
	return ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Tooltip(label).
		Size(width, height).Shrink(0).FocusRingOffset(-2).Disabled(disabled).KeepFocus()
}

func panelIcon(c *ui.Context, name string, size float32, ink ui.Color) {
	if icon := writingIcons[name]; icon != nil {
		ui.Icon(c, icon).Size(size, size).Shrink(0).TextColor(ink)
		return
	}
	ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		scale := size / 24
		var path ui.Path
		line := func(x0, y0, x1, y1 float32) {
			path.MoveTo(r.X+x0*scale, r.Y+y0*scale).LineTo(r.X+x1*scale, r.Y+y1*scale)
		}
		rect := func(x, y, w, h, radius float32) {
			p.Stroke(ui.Rect{X: r.X + x*scale, Y: r.Y + y*scale, W: w * scale, H: h * scale}, ink, radius*scale, 1.65*scale)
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
			line(7, 10, 12, 15)
			line(12, 15, 17, 10)
		}
		p.StrokePath(&path, 1.65*scale, ink)
	})
}

func panelIconButton(c *ui.Context, icon, label string, width, height, radius float32, disabled, active bool) ui.Element {
	t, colors := c.Theme(), panelTheme(c)
	button := panelButton(c, label, width, height, disabled).Radius(radius)
	ink := colors.secondary
	switch {
	case disabled:
		ink = ink.Alpha(.4)
	case active || button.Hovered() || button.Pressed():
		ink = t.Text
		button.Background(colors.strong)
	}
	return button.Children(func() { panelIcon(c, icon, 14, ink) })
}
