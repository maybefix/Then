package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/plugin"
)

func (a *application) openPluginManager() {
	a.resetScrollStates("modal:plugins")
	a.plugins.managerOpen = true
	a.bumpModals()
}

func (a *application) pluginManagerModal() {
	c := ui.Current()
	if !a.plugins.managerOpen {
		return
	}

	size := c.Size()
	openSig := bindDialogOpen(&a.plugins.managerOpen, func() {
		a.bumpModals()
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(
			s.Background(s.Hex("#000000").Alpha(.38)),
			s.Justify(s.Center), s.Align(s.Center), s.Padding(24),
		)
		panel.Key("plugin manager modal").Label("プラグイン").Style(
			s.Width(func() float32 { return min(680, max(320, size.Get().Width-32)) }),
			s.MaxHeight(func() float32 { return min(720, max(280, size.Get().Height-48)) }),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Radius(max(8, a.palette.def.radiusCard)), s.Overflow(s.Clip),
		)
		applyThemeShadow(panel, a.palette.def.shadowModal)

		ui.Column().Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			// Header
			ui.Row().Key("pm header").Style(s.Width(s.Fill), s.Padding(14, 16), s.Gap(8), s.Align(s.Center), s.BorderColor(s.Palette.
				Border), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Baseline)).Children(func() {
					ui.Text("プラグイン").Style(s.FontSize(16), s.FontWeight(700), s.TextColor(s.Palette.Text)).Role(ui.RoleHeading)
					ui.Textf("%d個を有効", a.enabledNativePluginCount()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
				closeBtn := ui.ButtonBase().Key("pm close").Role(ui.RoleButton).Label("閉じる").
					Style(
						s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						styleHoverPressed(s.Background(s.Palette.SurfaceHover)),
					)
				closeBtn.Children(func() {
					ui.Text("×").Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
				}).OnClick(func() {
					openSig.Set(false)
				})
			})

			// Toolbar
			ui.Row().Key("pm toolbar").Style(s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Align(s.Center), s.BorderColor(s.Palette.
				Border), s.NoShrink(true), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text("Goネイティブプラグインの有効・無効を管理します（WebView不要）。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
				reloadBtn := ui.ButtonBase().Key("pm reload").Role(ui.RoleButton).Label("再読み込み").
					Style(
						s.Height(32), s.Padding(0, 11), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						s.Align(s.Center), s.NoShrink(true),
						styleHoverPressed(s.Background(s.Palette.SurfaceHover)),
					)
				reloadBtn.Children(func() {
					ui.Text("再読み込み").Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.SingleLine(true)).Role(ui.RoleNone)
				}).OnClick(func() {
					a.reloadNativePlugins()
					a.showToast("プラグインを再読み込みしました")
					a.bumpAll()
				})
			})

			// Body
			ui.ScrollView().Key("pm body").Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(12, 16)).TrackScroll(a.scrollState("modal:plugins")).Children(func() {
				if len(a.plugins.entries) == 0 {
					ui.Column().Key("pm empty").Style(s.Width(s.Fill), s.Padding(32, 16), s.Gap(6), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.
						Border)).Children(func() {
						ui.Text("登録済みのプラグインはありません").Style(s.FontSize(13), s.FontWeight(650), s.TextColor(s.Palette.Text))
					})
					return
				}
				ui.Column().Key("pm list").Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					for _, entry := range a.plugins.entries {
						e := entry
						ui.Column().Key("pm item "+e.manifest.ID).Style(s.Width(s.Fill), s.Padding(13), s.Gap(7), s.Radius(7), s.BorderWidth(1), s.BorderColor(s.Palette.
							Border), s.Background(s.Palette.
							Background)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
								ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(8), s.Align(s.Center)).Children(func() {
									if svg := a.pluginIconSVG(e.manifest.Icon); svg != nil {
										ui.Icon(svg).Style(s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(s.Palette.Text))
									}
									ui.Text(e.manifest.Name).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(s.Palette.Text), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
									ui.Text("v"+e.manifest.Version).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
									stateLabel := "無効"
									stateBg := s.Palette.Surface
									stateInk := s.Palette.TextMuted
									if e.enabled {
										stateLabel = "有効"
										stateBg = s.Palette.Accent.Alpha(.16)
										stateInk = s.Palette.Accent
									}
									ui.Box().Style(s.Padding(2, 7), s.Radius(999), s.Background(stateBg), s.NoShrink(true)).Children(func() {
										ui.Text(stateLabel).Style(s.FontSize(10), s.FontWeight(650), s.TextColor(stateInk))
									})
								})
								toggleLabel := "有効にする"
								accLabel := e.manifest.Name + "を有効にする"
								if e.enabled {
									toggleLabel = "無効にする"
									accLabel = e.manifest.Name + "を無効にする"
								}
								toggleBtn := ui.ButtonBase().Key("pm toggle "+e.manifest.ID).Role(ui.RoleButton).
									Label(accLabel).
									Style(s.Height(30), s.Padding(0, 11), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.NoShrink(true))
								if e.enabled {
									toggleBtn.Style(styleHoverPressed(s.Background(s.Palette.SurfaceHover)))
									toggleBtn.Children(func() {
										ui.Text(toggleLabel).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true)).Role(ui.RoleNone)
									})
								} else {
									toggleBtn.Style(
										s.BorderColor(s.Palette.Accent.Alpha(.65)),
										s.Background(s.Palette.Accent.Alpha(.14)),
										styleHoverPressed(s.Background(s.Palette.Accent.Alpha(.22))),
									)
									toggleBtn.Children(func() {
										ui.Text(toggleLabel).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(s.Palette.Accent), s.SingleLine(true)).Role(ui.RoleNone)
									})
								}
								toggleBtn.OnClick(func() {
									a.setNativePluginEnabled(e.manifest.ID, !e.enabled)
									a.bumpAll()
								})
							})

							desc := strings.TrimSpace(e.manifest.Description)
							if desc == "" {
								desc = "説明はありません。"
							}
							ui.Text(desc).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
							ui.Text(e.manifest.ID).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

							ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
								if len(e.manifest.Permissions) == 0 {
									ui.Box().Style(s.Padding(2, 8), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
										ui.Text("追加権限なし").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
									})
								} else {
									for _, perm := range e.manifest.Permissions {
										ui.Box().Key(string(perm)).Style(s.Padding(2, 8), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.
											Border), s.Background(s.Palette.
											Surface)).Children(func() {
											ui.Text(plugin.PermissionLabel(perm)).Style(s.FontSize(11), s.TextColor(s.Palette.Text))
										})
									}
								}
							})
						})
					}
				})
			})

			// Footer
			ui.Row().Key("pm footer").Style(s.Width(s.Fill), s.Padding(10, 16), s.BorderColor(s.Palette.
				Border), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0)).Children(func() {
				ui.Text("無効にしても、プロジェクトに保存したプラグインデータと永続アンカーは残ります。").
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}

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
						s.Height(20), s.Padding(0, 6), s.Radius(4), s.Align(s.Center), s.Shrink(1), s.MinWidth(0),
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
