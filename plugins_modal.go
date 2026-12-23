package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *application) pluginScreenView() {
	sc := a.activePluginScreen()
	if sc == nil || sc.render == nil {
		return
	}

	ui.Box().Key("plugin screen pane").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		sc.render()
	})
}

func (a *application) pluginToolPanelBody(view registeredView) {
	if view.render == nil {
		return
	}
	ui.Column().Key("plugin panel body "+view.view.PluginID+":"+view.view.ID).
		Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
		view.render()
	})
}

func (a *application) pluginModalOverlay() {
	c := ui.Current()
	modal := a.activePluginModal()
	if modal == nil || modal.render == nil {
		return
	}

	size := c.Size()
	open := true
	openSig := bindDialogOpen(&open, func() {
		a.plugins.activeModalKey = ""
		a.bumpModals()
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(
			s.Background(s.Hex("#000000").Alpha(.42)),
			s.Justify(s.Center), s.Align(s.Center), s.Padding(20),
		)
		panel.Key("plugin modal overlay "+modal.modal.PluginID+":"+modal.modal.ID).
			Label(modal.modal.Title).
			Style(
				s.Width(func() float32 { return min(760, max(320, size.Get().Width-32)) }),
				s.MaxHeight(func() float32 { return min(740, max(280, size.Get().Height-40)) }),
				s.Background(s.Palette.Surface),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Radius(max(8, a.palette.def.radiusCard)), s.Overflow(s.Clip),
			)
		applyThemeShadow(panel, a.palette.def.shadowModal)
		modal.render()
	})
}

func (a *application) pluginStatusItemsView() {
	if len(a.plugins.statusItems) == 0 {
		return
	}

	ui.Row().Key("plugin status items").Style(s.Gap(8), s.Align(s.Center), s.Shrink(1), s.MinWidth(0)).Children(func() {
		for _, item := range a.plugins.statusItems {
			it := item
			key := "pstat-" + it.PluginID + "-" + it.ID
			tip := it.Tooltip
			if tip == "" {
				tip = it.Text
			}
			if it.CommandID != "" {
				btn := ui.ButtonBase().Key(key).Group().Role(ui.RoleButton).Label(it.Text).Tooltip(tip).
					Style(
						s.Height(20), s.Padding(0, 6), buttonRadius(4), s.Align(s.Center), s.Shrink(1), s.MinWidth(0),
						styleHoverPressed(s.Background(s.Palette.SurfaceHover)),
					)
				btn.Children(func() {
					ui.Text(it.Text).Style(
						s.FontSize(11), s.TextColor(s.Palette.TextMuted),
						s.GroupHover(s.TextColor(s.Palette.Text)),
						s.SingleLine(true), s.Ellipsis("…"),
					).Role(ui.RoleNone)
				}).OnClick(func() {
					a.executePluginCommand(it.PluginID, it.CommandID)
					a.bumpAll()
				})
			} else {
				ui.Text(it.Text).Key(key).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0)).Tooltip(tip)
			}
		}
	})
}
