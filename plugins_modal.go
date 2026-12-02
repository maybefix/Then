package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/plugin"
)

func (a *application) openPluginManager() {
	a.plugins.managerOpen = true
}

func (a *application) pluginManagerModal(c *ui.Context) {
	if !a.plugins.managerOpen {
		return
	}
	t := c.Theme()
	width, height := c.Size()

	ui.DialogBase(c.Key("plugin manager modal"), &a.plugins.managerOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.38)).Justify(ui.Center).AlignItems(ui.Center).Padding(24)
		panel.Label("プラグイン").Width(min(680, max(320, width-32))).
			MaxHeight(min(720, max(280, height-48))).
			Background(t.Surface).Border(1, t.Border).Radius(max(8, a.palette.def.radiusCard)).Clip()
		applyThemeShadow(panel, a.palette.def.shadowModal)
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			a.plugins.managerOpen = false
			return
		}

		ui.Column(c).FillWidth().MinHeight(0).Children(func() {
			// Header
			ui.Row(c.Key("pm header")).FillWidth().Padding(14, 16).Gap(8).AlignItems(ui.Center).
				BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Shrink(0).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, "プラグイン").FontSize(16).FontWeight(700).TextColor(t.Text).Role(ui.RoleHeading)
					ui.Text(c, fmt.Sprintf("%d個を有効", a.enabledNativePluginCount())).FontSize(11).TextColor(t.TextMuted)
				})
				closeBtn := ui.ButtonBase(c.Key("pm close")).Role(ui.RoleButton).Label("閉じる").
					Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center)
				if closeBtn.Hovered() || closeBtn.Pressed() {
					closeBtn.Background(t.SurfaceHover)
				}
				closeBtn.Children(func() {
					ui.Text(c, "×").FontSize(16).TextColor(t.TextMuted).Role(ui.RoleNone)
				}).OnClick(func() {
					a.plugins.managerOpen = false
				})
			})

			// Toolbar
			ui.Row(c.Key("pm toolbar")).FillWidth().Padding(12, 16).Gap(12).AlignItems(ui.Center).
				BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Shrink(0).Children(func() {
				ui.Text(c, "Goネイティブプラグインの有効・無効を管理します（WebView不要）。").FontSize(12).TextColor(t.TextMuted).
					Grow(1).MinWidth(0)
				reloadBtn := ui.ButtonBase(c.Key("pm reload")).Role(ui.RoleButton).Label("再読み込み").
					Height(32).Padding(0, 11).Radius(6).Border(1, t.Border).AlignItems(ui.Center).Shrink(0)
				if reloadBtn.Hovered() || reloadBtn.Pressed() {
					reloadBtn.Background(t.SurfaceHover)
				}
				reloadBtn.Children(func() {
					ui.Text(c, "再読み込み").FontSize(12).TextColor(t.Text).SingleLine().Role(ui.RoleNone)
				}).OnClick(func() {
					a.reloadNativePlugins()
					a.showToast("プラグインを再読み込みしました")
				})
			})

			// Body
			ui.Scroll(c.Key("pm body")).Shrink(1).MinHeight(0).FillWidth().Padding(12, 16).Children(func() {
				if len(a.plugins.entries) == 0 {
					ui.Column(c.Key("pm empty")).FillWidth().Padding(32, 16).Gap(6).
						AlignItems(ui.Center).Justify(ui.Center).Radius(8).Border(1, t.Border).Children(func() {
						ui.Text(c, "登録済みのプラグインはありません").FontSize(13).FontWeight(650).TextColor(t.Text)
					})
					return
				}
				ui.Column(c.Key("pm list")).FillWidth().Gap(10).Children(func() {
					for _, entry := range a.plugins.entries {
						e := entry
						ui.Column(c.Key("pm item "+e.manifest.ID)).FillWidth().Padding(13).Gap(7).
							Radius(7).Border(1, t.Border).Background(t.Background).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
								ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
									if svg := a.pluginIconSVG(e.manifest.Icon); svg != nil {
										ui.Icon(c, svg).Size(18, 18).Shrink(0).TextColor(t.Text)
									}
									ui.Text(c, e.manifest.Name).FontSize(14).FontWeight(700).TextColor(t.Text).
										SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
									ui.Text(c, "v"+e.manifest.Version).FontSize(11).TextColor(t.TextMuted).Shrink(0)
									stateLabel := "無効"
									stateBg := t.Surface
									stateInk := t.TextMuted
									if e.enabled {
										stateLabel = "有効"
										stateBg = t.Accent.Alpha(.16)
										stateInk = t.Accent
									}
									ui.Box(c).Padding(2, 7).Radius(999).Background(stateBg).Shrink(0).Children(func() {
										ui.Text(c, stateLabel).FontSize(10).FontWeight(650).TextColor(stateInk)
									})
								})
								toggleLabel := "有効にする"
								accLabel := e.manifest.Name + "を有効にする"
								if e.enabled {
									toggleLabel = "無効にする"
									accLabel = e.manifest.Name + "を無効にする"
								}
								toggleBtn := ui.ButtonBase(c.Key("pm toggle "+e.manifest.ID)).Role(ui.RoleButton).
									Label(accLabel).
									Height(30).Padding(0, 11).Radius(6).Border(1, t.Border).
									AlignItems(ui.Center).Shrink(0)
								if e.enabled {
									if toggleBtn.Hovered() || toggleBtn.Pressed() {
										toggleBtn.Background(t.SurfaceHover)
									}
									toggleBtn.Children(func() {
										ui.Text(c, toggleLabel).FontSize(12).TextColor(t.TextMuted).SingleLine().Role(ui.RoleNone)
									})
								} else {
									toggleBtn.BorderColor(t.Accent.Alpha(.65)).Background(t.Accent.Alpha(.14))
									if toggleBtn.Hovered() || toggleBtn.Pressed() {
										toggleBtn.Background(t.Accent.Alpha(.22))
									}
									toggleBtn.Children(func() {
										ui.Text(c, toggleLabel).FontSize(12).FontWeight(600).TextColor(t.Accent).SingleLine().Role(ui.RoleNone)
									})
								}
								toggleBtn.OnClick(func() {
									a.setNativePluginEnabled(e.manifest.ID, !e.enabled)
								})
							})

							desc := strings.TrimSpace(e.manifest.Description)
							if desc == "" {
								desc = "説明はありません。"
							}
							ui.Text(c, desc).FontSize(12).LineHeight(1.5).TextColor(t.TextMuted)
							ui.Text(c, e.manifest.ID).FontSize(11).TextColor(t.TextMuted)

							ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
								if len(e.manifest.Permissions) == 0 {
									ui.Box(c).Padding(2, 8).Radius(999).Border(1, t.Border).Children(func() {
										ui.Text(c, "追加権限なし").FontSize(11).TextColor(t.TextMuted)
									})
								} else {
									for _, perm := range e.manifest.Permissions {
										ui.Box(c.Key(string(perm))).Padding(2, 8).Radius(999).
											Border(1, t.Border).Background(t.Surface).Children(func() {
											ui.Text(c, plugin.PermissionLabel(perm)).FontSize(11).TextColor(t.Text)
										})
									}
								}
							})
						})
					}
				})
			})

			// Footer
			ui.Row(c.Key("pm footer")).FillWidth().Padding(10, 16).
				BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Shrink(0).Children(func() {
				ui.Text(c, "無効にしても、プロジェクトに保存したプラグインデータと永続アンカーは残ります。").
					FontSize(11).TextColor(t.TextMuted)
			})
		})
	})
}

func (a *application) pluginScreenView(c *ui.Context) {
	sc := a.activePluginScreen()
	if sc == nil || sc.render == nil {
		return
	}
	t := c.Theme()
	ui.Box(c.Key("plugin screen pane")).Fill().Background(t.Background).Children(func() {
		sc.render(c)
	})
}

func (a *application) pluginToolPanelBody(c *ui.Context, view registeredView) {
	if view.render == nil {
		return
	}
	ui.Column(c.Key("plugin panel body " + view.view.PluginID + ":" + view.view.ID)).
		Grow(1).MinHeight(0).FillWidth().Children(func() {
		view.render(c)
	})
}

func (a *application) pluginModalOverlay(c *ui.Context) {
	modal := a.activePluginModal()
	if modal == nil || modal.render == nil {
		return
	}
	t := c.Theme()
	width, height := c.Size()
	open := true
	ui.DialogBase(c.Key("plugin modal overlay "+modal.modal.PluginID+":"+modal.modal.ID), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.42)).Justify(ui.Center).AlignItems(ui.Center).Padding(20)
		panel.Label(modal.modal.Title).
			Width(min(760, max(320, width-32))).
			MaxHeight(min(740, max(280, height-40))).
			Background(t.Surface).Border(1, t.Border).Radius(max(8, a.palette.def.radiusCard)).Clip()
		applyThemeShadow(panel, a.palette.def.shadowModal)
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			open = false
			return
		}
		modal.render(c)
	})
	if !open {
		a.plugins.activeModalKey = ""
	}
}

func (a *application) pluginStatusItemsView(c *ui.Context) {
	if len(a.plugins.statusItems) == 0 {
		return
	}
	t := c.Theme()
	ui.Row(c.Key("plugin status items")).Gap(8).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
		for _, item := range a.plugins.statusItems {
			it := item
			key := "pstat-" + it.PluginID + "-" + it.ID
			tip := it.Tooltip
			if tip == "" {
				tip = it.Text
			}
			if it.CommandID != "" {
				btn := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(it.Text).Tooltip(tip).
					Height(20).Padding(0, 6).Radius(4).AlignItems(ui.Center).Shrink(1).MinWidth(0)
				if btn.Hovered() || btn.Pressed() {
					btn.Background(t.SurfaceHover)
				}
				ink := t.TextMuted
				if btn.Hovered() {
					ink = t.Text
				}
				btn.Children(func() {
					ui.Text(c, it.Text).FontSize(11).TextColor(ink).SingleLine().Ellipsis("…").Role(ui.RoleNone)
				}).OnClick(func() {
					a.executePluginCommand(it.PluginID, it.CommandID)
				})
			} else {
				ui.Text(c.Key(key), it.Text).FontSize(11).TextColor(t.TextMuted).
					SingleLine().Ellipsis("…").Tooltip(tip).Shrink(1).MinWidth(0)
			}
		}
	})
}
