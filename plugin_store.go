package main

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/plugin"
	"thennative/internal/plugin/ticket"
	"thennative/internal/plugin/writing"
)

type pluginStoreState struct {
	transfer              *transferState
	query, filter, detail *ui.Signal[string]
	revision              *ui.Signal[int]
}
type storeListing struct {
	category, description, usage, keywords string
}

func listing(m plugin.Manifest) storeListing {
	if m.Main == plugin.NativeMain {
		return storeListing{"外部", m.Description, "パネル一覧またはコマンドパレットから利用できます。", "Go MyGo 外部"}
	}
	switch m.ID {
	case writing.SessionID:
		return storeListing{"執筆支援", "時間と文字数を記録し、毎日の執筆を草で振り返ります。", "目標文字数とタイマーを選び「執筆を開始」を押します。計測中はパネルを閉じても、下端の時計で進み具合を確認できます。終了すると作品ごとの履歴に残ります。", "草 タイマー 集中 進捗"}
	case writing.ForeshadowID:
		return storeListing{"物語構成", "布石と回収をつなぎ、引用から原稿の該当箇所に戻れます。", "原稿を選択して右クリックし「新しい伏線を登録」で名前を付けます。別の箇所で「伏線を回収」を選び、対象の伏線を指定します。構想はパネルの＋から登録できます。", "プロット 未回収 補強"}
	case ticket.PluginID:
		return storeListing{"作業管理", "推敲や調べものをチケットにして、ボードで進み具合を整理します。", "原稿を選択してチケットを作り、ボード上でカードをドラッグして状態を変更します。現在のチケットはステータスバーにも表示されます。", "チケット カンバン タスク"}
	}
	return storeListing{category: "その他", description: m.Description}
}
func (a *application) openPluginManager() {

	a.plugins.store = pluginStoreState{query: ui.NewSignal(""), filter: ui.NewSignal("すべて"), detail: ui.NewSignal(""), revision: ui.NewSignal(0)}
	a.plugins.managerOpen = true
	a.bumpModals()
}
func storeOrigin(m plugin.Manifest, l storeListing) string {
	if m.Main == plugin.NativeMain {
		return "外部 Go  ·  " + m.ID
	}
	return l.category + "   ·   Then 公式"
}
func storeButton(label, caption string, primary bool, run func()) {
	ink, bg, border := s.Palette.Text, s.Palette.Surface, s.Palette.Border
	if primary {
		ink, bg, border = s.Palette.AccentText, s.Palette.Accent, s.Palette.Accent
	}
	ui.ButtonBase().Key(label).Role(ui.RoleButton).Label(label).Style(s.Height(30), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 11), s.Background(bg), s.BorderColor(border), s.BorderWidth(1), buttonRadius(7), s.Hover(s.BorderColor(s.Palette.TextMuted))).OnClick(run).Children(func() {
		ui.Text(caption).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(ink), s.SingleLine(true)).Role(ui.RoleNone)
	})
}
func (a *application) pluginManagerModal() {
	if !a.plugins.managerOpen {
		return
	}
	st := &a.plugins.store
	size := ui.Current().Size()
	open := bindDialogOpen(&a.plugins.managerOpen, a.bumpModals)
	width := func() float32 { return min(860, max(260, size.Get().Width-40)) }
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Hex("#000000").Alpha(.38)), s.Align(s.Center), s.Justify(s.Center))
		panel.Key("plugin manager modal").Label("プラグインストア").Style(s.Width(width), s.Height(func() float32 { return min(520, max(240, size.Get().Height-40)) }), s.Background(s.Palette.Background), s.Radius(max(8, a.palette.def.radiusCard)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip))
		applyThemeShadow(panel, a.palette.def.shadowModal)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Padding(15, 20), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				ui.Text("プラグインストア").Role(ui.RoleHeading).Style(s.FontSize(18), s.FontWeight(700), s.Grow(1))
				ui.ButtonBase().Role(ui.RoleButton).Label("閉じる").Style(s.Width(28), s.Height(28), s.Align(s.Center), s.Justify(s.Center), buttonRadius(6), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(func() { open.Set(false) }).Children(func() { ui.Text("×").Style(s.FontSize(18)).Role(ui.RoleNone) })
			})
			ui.Dynamic(func() {
				st.revision.Get()
				id := st.detail.Get()
				if id == ":add" {
					ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Padding(0, 20, 20), s.Gap(12)).Children(func() {
							ui.Row().Children(func() { storeButton("一覧に戻る", "一覧に戻る", false, func() { st.detail.Set("") }) })
							a.transferView(nil)
						})
					})
					return
				}
				for _, e := range a.plugins.entries {
					if e.manifest.ID == id {
						a.storeDetail(e)
						return
					}
				}
				ui.Row().Key("store controls").Style(s.Width(s.Fill), s.Padding(0, 20, 14), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
					ui.TextInputBase(st.query).Placeholder("名前や機能で検索").Key("store search").Label("プラグインを検索").Style(s.MinWidth(162), s.Grow(1), s.Height(34), s.FontSize(13), s.Padding(0, 10), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Background(s.Palette.Surface), s.Radius(7))
					for _, f := range []string{"すべて", "有効", "追加できる"} {
						storeButton(f, f, st.filter.Get() == f, func() { st.filter.Set(f) })
					}
				})
				ui.ScrollView().Key("store catalog").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).ScrollbarAxes(false, true).Children(func() {
					ui.Dynamic(func() {
						q := strings.ToLower(strings.TrimSpace(st.query.Get()))
						filter := st.filter.Get()
						cols := max(1, min(3, int((width()-28)/246)))
						cardW := (width() - 46 - float32(cols-1)*14) / float32(cols)
						ui.Row().Style(s.Wrap(true), s.Width(s.Fill), s.Gap(14), s.Padding(4, 20, 16)).Children(func() {
							count := 0
							for _, e := range a.plugins.entries {
								m := e.manifest
								l := listing(m)
								if filter == "有効" && !e.enabled || filter == "追加できる" && e.enabled {
									continue
								}
								if !strings.Contains(strings.ToLower(strings.Join([]string{m.Name, m.ID, l.description, l.category, l.keywords}, " ")), q) {
									continue
								}
								count++
								a.storeCard(e, cardW)
							}
							if count == 0 {
								msg := "一致するプラグインがありません"
								if q == "" && filter == "追加できる" {
									msg = "すべて有効です。外部プラグインは「外部から追加」で導入できます。"
								}
								ui.Text(msg).Style(s.Padding(24, 0), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
							}
						})
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Padding(12, 20), s.Wrap(true), s.Gap(10), s.Align(s.Center), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Text(fmt.Sprintf("全%d件  ·  有効 %d件", len(a.plugins.entries), a.enabledNativePluginCount())).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MinWidth(0))
					storeButton("外部から追加", "外部から追加", true, func() { st.transfer = &transferState{url: ui.NewSignal("")}; st.detail.Set(":add") })
					storeButton("再読み込み", "再読み込み", false, func() { a.reloadNativePlugins(); st.revision.Update(func(i int) int { return i + 1 }); a.bumpAll() })
				})
			})
		})
	})
}
func (a *application) storeActions(e nativePluginEntry) {
	m := e.manifest
	ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
		if e.enabled {
			storeButton(m.Name+"を無効にする", "無効にする", false, func() { a.storeToggle(e) })
			ui.Box().Style(s.Grow(1))
			screen := slices.IndexFunc(a.plugins.screens, func(s registeredScreen) bool { return s.screen.PluginID == m.ID })
			if e.active && (screen >= 0 || slices.ContainsFunc(a.plugins.views, func(v registeredView) bool { return v.view.PluginID == m.ID })) {
				storeButton(m.Name+"を開く", "開く", true, func() {
					a.plugins.managerOpen = false
					a.bumpModals()
					if screen >= 0 {
						a.openPluginScreen(m.ID + ":" + a.plugins.screens[screen].screen.ID)
						return
					}
					for _, v := range a.plugins.views {
						if v.view.PluginID == m.ID {
							a.closePluginScreen()
							a.openPanel(a.pluginPanelWindow(pluginPanelID(m.ID, v.view.ID)))
							a.bumpApp()
							return
						}
					}
				})
			}
		} else {
			storeButton(m.Name+"を有効にする", "＋ 追加", true, func() { a.storeToggle(e) })
		}
	})
}
func (a *application) storeToggle(e nativePluginEntry) {
	a.setNativePluginEnabled(e.manifest.ID, !e.enabled)
	a.plugins.store.revision.Update(func(i int) int { return i + 1 })
	a.bumpAll()
}
func (a *application) storeName(e nativePluginEntry) {
	m := e.manifest
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
		if icon := a.pluginIconSVG(m.Icon); icon != nil {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Text))
		}
		ui.Text(m.Name).Style(s.FontSize(15), s.FontWeight(700), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…")).Role(ui.RoleNone)
		if e.enabled {
			state := "有効"
			if !e.active {
				state = "起動失敗"
			}
			ui.Text(state).Style(s.FontSize(11), s.TextColor(s.Palette.Accent), s.FontWeight(600)).Role(ui.RoleNone)
		}
	})
}
func (a *application) storeCard(e nativePluginEntry, w float32) {
	m := e.manifest
	l := listing(m)
	ui.Column().Key(m.ID).Style(s.Width(w), s.NoShrink(true), s.Radius(10), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), s.Hover(s.BorderColor(s.Palette.Accent))).Children(func() {
		ui.ButtonBase().Role(ui.RoleButton).Label(m.Name+"の詳細").Tooltip("使い方と権限を見る").Style(s.Width(s.Fill), s.Direction(s.Vertical)).OnClick(func() {
			a.plugins.store.transfer = &transferState{url: ui.NewSignal("")}
			a.plugins.store.detail.Set(m.ID)
		}).Children(func() {
			if m.Main == plugin.NativeMain {
				ui.Box().Style(s.Width(s.Fill), s.Height(132), s.Background(s.Palette.Accent.Alpha(.09)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					label := "Go  /  MyGo"
					ui.Text(label).Style(s.FontWeight(700), s.FontSize(18), s.TextColor(s.Palette.Accent))
				})
			} else {
				storePreview(m.ID)
			}
			ui.Column().Style(s.Padding(14, 14, 0), s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text(storeOrigin(m, l)).Style(s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
				a.storeName(e)
				ui.Text(l.description).Style(s.Width(s.Fill), s.Height(60), s.MaxLines(3), s.Ellipsis("…"), s.FontSize(13), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
			})
		})
		ui.Column().Style(s.Padding(10, 14, 14), s.Width(s.Fill)).Children(func() { a.storeActions(e) })
	})
}
func (a *application) storeDetail(e nativePluginEntry) {
	m := e.manifest
	l := listing(m)
	ui.ScrollView().Key("store details "+m.ID).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 20, 18), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
				storeButton("一覧に戻る", "一覧に戻る", false, func() { a.plugins.store.detail.Set("") })
				ui.Text(storeOrigin(m, l)+"   ·   v"+m.Version).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			if ext, ok := e.impl.(*externalPlugin); ok {
				a.transferView(ext)
				if t := a.plugins.store.transfer; t.pending != nil || t.busy || t.removing {
					return
				}
			} else {
				storePreview(m.ID)
			}
			a.storeName(e)
			ui.Text("使い方").Style(s.FontSize(13), s.FontWeight(650))
			ui.Text(l.usage).Style(s.Width(s.Fill), s.FontSize(13), s.LineHeight(1.55))
			ui.Text("使用する権限").Style(s.FontSize(13), s.FontWeight(650))
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
				for _, perm := range m.Permissions {
					ui.Box().Key(string(perm)).Style(s.Padding(4, 8), s.Radius(5), s.Background(s.Palette.Text.Alpha(.07))).Children(func() { ui.Text(plugin.PermissionLabel(perm)).Style(s.FontSize(11)) })
				}
			})
			ui.Text("無効にしても作品のデータと原稿へのリンクは残ります。").Style(s.Width(s.Fill), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			a.storeActions(e)
		})
	})
}
