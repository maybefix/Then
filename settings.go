package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
	"thennative/internal/platform"
)

func (a *application) openSettings() {
	a.settingsTab = 0
	a.resetScrollStates("settings:")
	a.settingsOpen = true
	a.bumpModals()
}

func (a *application) settingsView() {
	c := ui.Current()
	if !a.settingsOpen {
		return
	}

	size := c.Size()
	categories := [...]struct {
		label, group string
		view         func()
	}{
		{"外観", "アプリ", a.appearanceSettings},
		{"ファイルと起動", "", a.fileSettings},
		{"本文", "執筆", a.bodySettings},
		{"原稿用紙", "", a.manuscriptSettings},
		{"執筆サポート", "", a.writingSupportSettings},
		{"キャンバス", "ツール", a.canvasSettings},
		{"Then について", "情報", a.aboutSettings},
	}
	openSig := bindDialogOpen(&a.settingsOpen, func() {
		a.focusManuscript()
		a.bumpModals()
	})
	tabSig := bindField(&a.settingsTab)
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Hex("#000000").Alpha(.38)))
		modalRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
		panel.Key("settings dialog").Label("設定").Style(
			style.Width(func() float32 { return min(780, max(0, size.Get().Width-32)) }),
			style.Height(func() float32 { return min(620, max(0, size.Get().Height-32)) }),
			style.Background(style.Palette.Background),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Radius(modalRadius), style.Overflow(style.Clip),
		)
		applyThemeShadow(panel, a.palette.def.shadowModal)
		ui.Row().Style(style.Width(style.Fill), style.Height(54), style.NoShrink(true), style.Align(style.Center), style.Padding(0, 16), style.BorderColor(style.Palette.
			Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("設定").Role(ui.RoleHeading).Style(style.FontSize(18), style.FontWeight(650), style.Grow(1))
			chromeButton("×", "設定を閉じる", 30, 30, false).OnClick(func() {
				openSig.Set(false)
			})
		})
		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
			var nav [len(categories)]ui.Element
			selectTab := func(idx int, moveFocus bool) {
				tabSig.Set(idx)
				if moveFocus {
					nav[idx].Focus()
					nav[idx].ScrollIntoView(ui.ScrollIntoViewOptions{})
				}
			}
			ui.ScrollView().Key("settings navigation").Style(
				style.Width(func() float32 { return min(168, min(780, max(0, size.Get().Width-32))*.32) }),
				style.NoShrink(true), style.Height(style.Fill),
				style.Background(style.Palette.Surface),
				style.BorderColor(style.Palette.Border), style.BorderWidth(0, 1, 0, 0),
			).ScrollbarAxes(false, true).TrackScroll(a.scrollState("settings:nav")).
				Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(10, 8), style.Gap(4)).Role(ui.RoleTabList).Label("設定カテゴリ").Children(func() {
						for i, cat := range categories {
							idx, category := i, cat
							if category.group != "" {
								ui.Text(category.group).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.TextMuted), style.Padding(6, 8, 2, 8))
							}
							button := ui.ButtonBase().Key(category.label).Role(ui.RoleTab).Label(category.label).
								AccessSelected(func() bool { return tabSig.Get() == idx }).
								Style(
									style.Width(style.Fill), style.Height(34), style.NoShrink(true),
									style.Padding(0, 8), style.Align(style.Center), style.Justify(style.Start), style.Radius(5),
									style.Dynamic(func() style.Attr {
										if tabSig.Get() == idx {
											return style.Background(style.Palette.Accent.Alpha(.14))
										}
										return style.Hover(style.Background(style.Palette.SurfaceHover))
									}),
								)
							button.Children(func() {
								ui.Text(category.label).Style(style.FontSize(13), style.SingleLine(true), style.Ellipsis("…"))
							})
							nav[idx] = button
							if a.settingsTab == idx {
								button.AutoFocus()
							}
							button.OnClick(func() {
								selectTab(idx, false)
							})
							button.OnShortcut(0, ui.KeyDown, func() { selectTab((idx+1)%len(categories), true) })
							button.OnShortcut(0, ui.KeyUp, func() { selectTab((idx+len(categories)-1)%len(categories), true) })
							button.OnShortcut(0, ui.KeyHome, func() { selectTab(0, true) })
							button.OnShortcut(0, ui.KeyEnd, func() { selectTab(len(categories)-1, true) })
						}
					})
				})
			ui.Dynamic(func() {
				cat := categories[tabSig.Get()]
				ui.ScrollView().Key(cat.label).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("settings:body:" + cat.label)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(16, 18), style.Gap(12)).Children(func() {
						ui.Text(cat.label).Role(ui.RoleHeading).Style(style.FontSize(20), style.FontWeight(650))
						cat.view()
					})
				})
			})
		})
		ui.Row().Style(style.Height(54), style.Width(style.Fill), style.NoShrink(true), style.Justify(style.End), style.Align(style.Center), style.Padding(0, 16), style.BorderColor(style.Palette.
			Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.Button("閉じる").OnClick(func() {
				openSig.Set(false)
			})
		})
	})
}

var uiFontScaleChoices = []float64{0.85, 1, 1.05, 1.1, 1.15, 1.3}

const (
	uiFontScaleMin = 0.7
	uiFontScaleMax = 1.6
)

func (a *application) uiFontFamily() string {
	if a.uiFont == "" || a.uiFont == defaultFontLabel {
		return ""
	}
	return a.uiFont
}

func (a *application) startPageFont() string {
	if !a.startPageEditorFont {
		return a.uiFontFamily()
	}
	if a.settings.family != "" && a.settings.family != defaultFontLabel {
		return a.settings.family
	}
	return platform.DefaultFont()
}

func (a *application) uiScale() float64 {
	if a.uiFontScale == 0 || !finite(a.uiFontScale) {
		return 1
	}
	return min(uiFontScaleMax, max(uiFontScaleMin, a.uiFontScale))
}

func formatScalePercent(scale float64) string {
	return fmt.Sprintf("%d%%", int(math.Round(scale*100)))
}

func (a *application) editorMeasureLimit(horizontal bool) (int, bool) {
	if a.active == nil {
		return 0, false
	}
	raw, ok := a.active.editor.MeasureLimit(horizontal)
	if !ok {
		return 0, false
	}
	z := a.uiScale()
	if horizontal {
		// Undo horizontal margin before scaling back to window DIPs, then subtract 64.
		windowW := float64(raw+64) * z
		return max(0, int(math.Floor(windowW-64))), true
	}
	return max(0, int(math.Floor(float64(raw)*z))), true
}

// appearanceSettings matches Then 6b8766b's AppearanceSettings.tsx.
func (a *application) appearanceSettings() {
	c := ui.Current()
	t := c.Theme()
	def := getThemeDefinition(a.resolvedThemeID(t.Dark))

	ui.Text("テーマ").Style(style.FontWeight(600))
	cardRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
	btnRadius := clampButtonRadius(a.palette.def.radiusBtn, 32)
	ui.Row().Style(style.Width(style.Fill), style.Padding(10), style.Gap(10), style.Align(style.Center), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border), style.Radius(cardRadius)).Children(func() {
		drawThemeSwatch(def.swatch, 40)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text("テーマ").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
			ui.Text(def.label).Style(style.FontSize(13), style.FontWeight(650), style.SingleLine(true), style.Ellipsis("…"))
			ui.Text(def.description).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		})
		pickerBtn := ui.ButtonBase().Key("open theme picker").Group().Role(ui.RoleButton).Label("テーマを選ぶ").
			Style(style.Height(32), style.Padding(0, 12), style.Radius(btnRadius), style.Align(style.Center), style.Justify(style.Center))
		if a.palette.actionGrad != nil {
			pickerBtn.Style(ui.GradientFill(*a.palette.actionGrad))
			pickerBtn.Children(func() {
				ui.Text("テーマを選ぶ").Style(style.FontSize(11), style.FontWeight(650), style.TextColor(a.palette.actionText)).Role(ui.RoleNone)
			})
		} else {
			pickerBtn.Style(
				style.Background(style.Palette.Accent.Alpha(.12)),
				style.BorderWidth(1), style.BorderColor(style.Palette.Accent.Alpha(.45)),
				styleHoverPressed(style.Background(style.Palette.Accent), style.BorderColor(style.Palette.Accent)),
			)
			pickerBtn.Children(func() {
				ui.Text("テーマを選ぶ").Style(
					style.FontSize(11), style.FontWeight(650), style.TextColor(style.Palette.Accent),
					style.GroupHover(style.TextColor(style.Palette.AccentText)),
					style.GroupPressed(style.TextColor(style.Palette.AccentText)),
				).Role(ui.RoleNone)
			})
		}
		pickerBtn.OnClick(func() {
			a.openThemePicker(true)
		})
	})

	ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
	ui.Text("フォントとサイズ").Style(style.FontWeight(600))
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		uiFont := a.uiFont
		if uiFont == "" {
			uiFont = defaultFontLabel
		}
		fonts := a.fonts
		if len(fonts) == 0 {
			fonts = []string{defaultFontLabel}
		}
		if !slices.Contains(fonts, uiFont) {
			fonts = slices.Concat([]string{uiFont}, fonts)
		}
		uiFontSig := ui.NewSignal(uiFont)
		ui.Text("UIフォント").Style(style.Width(204))
		ui.Select(uiFontSig, fonts).Style(style.Grow(1), style.MinWidth(0)).Label("UIフォント").OnChange(func() {
			a.uiFont = uiFontSig.Peek()
			a.applyAllEditorSettings()
			a.bumpApp()
			a.bumpModals()
		})
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		const uiOpt, editorOpt = "UIフォント", "本文フォント"
		source := uiOpt
		if a.startPageEditorFont {
			source = editorOpt
		}
		sourceSig := ui.NewSignal(source)
		ui.Text("作品一覧・スタート画面のフォント").Style(style.Width(204))
		ui.Select(sourceSig, []string{uiOpt, editorOpt}).Style(style.Grow(1), style.MinWidth(0)).
			Label("作品一覧・スタート画面のフォント").OnChange(func() {
			a.startPageEditorFont = sourceSig.Peek() == editorOpt
			a.applyAllEditorSettings()
			a.bumpApp()
			a.bumpModals()
		})
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		cur := a.uiScale()
		curLabel := formatScalePercent(cur)
		labels := make([]string, 0, len(uiFontScaleChoices)+1)
		scaleByLabel := make(map[string]float64, len(uiFontScaleChoices)+1)
		found := false
		for _, v := range uiFontScaleChoices {
			lbl := formatScalePercent(v)
			labels = append(labels, lbl)
			scaleByLabel[lbl] = v
			if lbl == curLabel {
				found = true
			}
		}
		if !found {
			labels = append([]string{curLabel}, labels...)
			scaleByLabel[curLabel] = cur
		}
		scaleSig := ui.NewSignal(curLabel)
		ui.Text("UI表示サイズ").Style(style.Width(204))
		ui.Select(scaleSig, labels).Style(style.Grow(1), style.MinWidth(0)).Label("UI表示サイズ").OnChange(func() {
			if v, ok := scaleByLabel[scaleSig.Peek()]; ok {
				a.uiFontScale = v
				a.applyAllEditorSettings()
				a.bumpApp()
				a.bumpModals()
			}
		})
	})

	ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
	ui.Text("画面の表示").Style(style.FontWeight(600))
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		const names, icons = "名前を表示", "アイコンのみ"
		selected := names
		if !a.showPanelTaskbarLabels() {
			selected = icons
		}
		value := ui.NewSignal(selected)
		ui.Text("パネルバーの表示").Style(style.Width(204))
		ui.Select(value, []string{names, icons}).Label("パネルバーの表示").Style(style.Grow(1), style.MinWidth(0)).OnChange(func() {
			a.state.setSettingBool("showPanelTaskbarLabels", value.Peek() == names)
			a.syncSession()
			a.bumpTaskbar()
		})
	})
	ui.Column().Style(style.Gap(2)).Children(func() {
		ui.Checkbox(bindField(&a.focusNativeFullscreen, func() {
			a.applyAllEditorSettings()
			a.bumpApp()
		}), "集中表示で完全フルスクリーンを使用")
		ui.Text("タイトルバーとWindowsのタスクバーも隠します").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(0, 0, 0, 26))
	})
}

func (a *application) showPanelTaskbarLabels() bool {
	return a.state.settingBool("showPanelTaskbarLabels", true)
}

const (
	tabsDisplayAlways = "always"
	tabsDisplayHover  = "hover"
)

// fileSettings is Then's FileSettings.tsx, in its wording.
func (a *application) fileSettings() {
	ui.Text("ファイルとパスの表示").Style(style.FontWeight(600))
	guidesSig := ui.NewSignal(a.showOutlineGuides())
	ui.Checkbox(guidesSig, "見出しのガイド線を表示").OnChange(func() {
		a.state.setSettingBool("showOutlineGuides", guidesSig.Peek())
		a.bumpApp()
	})
	treeColorsSig := ui.NewSignal(a.colorizeFileTreeNames())
	ui.Checkbox(treeColorsSig, "ファイルツリーのファイル名を進捗の色で表示").OnChange(func() {
		a.state.setSettingBool("colorizeFileTreeNames", treeColorsSig.Peek())
		a.bumpApp()
	})
	treeCountsSig := ui.NewSignal(a.showFileTreeCountsOnInteraction())
	ui.Column().Style(style.Gap(2)).Children(func() {
		ui.Checkbox(treeCountsSig, "ファイルツリーの文字数を操作中のファイルにだけ表示").OnChange(func() {
			a.state.setSettingBool("showFileTreeCountsOnInteraction", treeCountsSig.Peek())
			a.bumpApp()
		})
		ui.Text("ポインターを合わせたとき、選択したとき、キーボードでフォーカスしたときに表示します").
			Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(0, 0, 0, 26))
	})
	pathsSig := ui.NewSignal(a.showWorkspacePaths())
	ui.Checkbox(pathsSig, "プロジェクト切替にパスを表示").OnChange(func() {
		a.state.setSettingBool("showWorkspacePaths", pathsSig.Peek())
		a.bumpApp()
	})
	ui.Checkbox(bindField(&a.showPath, func() {
		a.bumpApp()
	}), "画面下部にファイルパスを表示")
	ui.Text("チェックポイント").Style(style.FontWeight(600))
	statusSig := ui.NewSignal(a.state.settingBool("showCheckpointStatus", true))
	ui.Column().Style(style.Gap(2)).Children(func() {
		ui.Checkbox(statusSig, "画面下部に最後の保存点を表示").OnChange(func() {
			a.state.setSettingBool("showCheckpointStatus", statusSig.Peek())
			a.bumpApp()
		})
		ui.Text("保存点を作ってからの時間と、増減した字数を出します").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(0, 0, 0, 26))
	})
	sectionSig := ui.NewSignal(a.state.settingBool("showCheckpointSection", true))
	ui.Checkbox(sectionSig, "サイドバーにチェックポイントを表示").OnChange(func() {
		a.state.setSettingBool("showCheckpointSection", sectionSig.Peek())
		a.bumpApp()
	})
	ui.Text("文書タブ").Style(style.FontWeight(600))
	showTabsSig := ui.NewSignal(a.showDocumentTabs())
	ui.Column().Style(style.Gap(2)).Children(func() {
		ui.Checkbox(showTabsSig, "タブを表示").OnChange(func() {
			a.state.setSettingBool("showDocumentTabs", showTabsSig.Peek())
			a.bumpApp()
		})
		ui.Text("開いている文書をパンくずの下に表示します").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Padding(0, 0, 0, 26))
	})
	tabsDisabled := func() bool { return !showTabsSig.Get() }
	tabIconsSig := ui.NewSignal(a.showDocumentTabIcons())
	ui.Checkbox(tabIconsSig, "タブにファイルの種類のアイコンを表示").Disabled(tabsDisabled).OnChange(func() {
		a.state.setSettingBool("showDocumentTabIcons", tabIconsSig.Peek())
		a.bumpApp()
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		const alwaysLabel, hoverLabel = "常に表示", "上端にカーソルを寄せたときだけ表示"
		displayMode := alwaysLabel
		if a.documentTabsDisplayMode() == tabsDisplayHover {
			displayMode = hoverLabel
		}
		displayModeSig := ui.NewSignal(displayMode)
		ui.Text("タブバーの表示方法").Style(style.Width(136))
		ui.Select(displayModeSig, []string{alwaysLabel, hoverLabel}).Style(style.Grow(1), style.MinWidth(0)).
			Label("タブバーの表示方法").Disabled(tabsDisabled).OnChange(func() {
			value := tabsDisplayAlways
			if displayModeSig.Peek() == hoverLabel {
				value = tabsDisplayHover
			}
			a.state.setSetting("documentTabsDisplayMode", value)
			a.bumpApp()
		})
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		tabHSig := ui.NewSignal(float64(a.documentTabsHeight()))
		ui.Text("タブの高さ").Style(style.Width(136))
		ui.NumberInput(tabHSig, minTabbarHeight, maxTabbarHeight, 1).Style(style.Width(100)).
			Label("タブの高さ").Disabled(tabsDisabled).OnChange(func() {
			a.state.setSetting("documentTabsHeight", int(math.Round(tabHSig.Peek())))
			a.bumpApp()
		})
		ui.Text("px").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
	ui.Text("起動時の動作").Style(style.FontWeight(600))
	ui.Checkbox(bindField(&a.state.SkipStartupPortal, func() {
		a.saveState()
		a.bumpApp()
	}), "起動時に前回のワークスペースを直接開く")
	ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
	ui.Text("Tauri 版 Then からの引き継ぎ").Style(style.FontWeight(600))
	ui.Text("Tauri 版の設定ファイル（app-state.json）から、最近開いた作品・フォントやテーマなどの設定・タブとカーソル位置・共通辞書を選んでコピーできます。Tauri 版のファイルは書き換えません。").
		Style(style.FontSize(11), style.LineHeight(1.55), style.TextColor(style.Palette.TextMuted))
	ui.Row().Style(style.Align(style.Center)).Children(func() {
		btnRadius := clampButtonRadius(a.palette.def.radiusBtn, 32)
		btn := ui.ButtonBase().Key("open tauri migration").Role(ui.RoleButton).Label("Tauri 版から引き継ぐ…").
			Style(
				style.Height(32), style.Padding(0, 12), style.Radius(btnRadius),
				style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Surface),
				style.Align(style.Center), style.Justify(style.Center),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			).Disabled(a.busy)
		btn.Children(func() {
			ui.Text("Tauri 版から引き継ぐ…").Style(style.FontSize(12), style.FontWeight(600)).Role(ui.RoleNone)
		})
		btn.OnClick(func() {
			a.openTauriMigration(true)
		})
	})
}

// showOutlineGuides is Then's showOutlineGuides, on by default: draws vertical
// guide lines alongside expanded headings in the file tree.
func (a *application) showOutlineGuides() bool {
	return a.state.settingBool("showOutlineGuides", true)
}

// colorizeFileTreeNames tints file names in the file tree according to their
// progress status; off by default.
func (a *application) colorizeFileTreeNames() bool {
	return a.state.settingBool("colorizeFileTreeNames", false)
}

// showDocumentTabIcons draws Tauri's note/manuscript icon before each tab's
// name; off by default.
func (a *application) showDocumentTabIcons() bool {
	return a.state.settingBool("showDocumentTabIcons", false)
}

func (a *application) showFileTreeCountsOnInteraction() bool {
	return a.state.settingBool("showFileTreeCountsOnInteraction", false)
}

// showWorkspacePaths is Then's showWorkspacePaths, on by default: the
// project switcher and the palette show where each work is.
func (a *application) showWorkspacePaths() bool {
	return a.state.settingBool("showWorkspacePaths", true)
}

// showDocumentTabs is Then's showDocumentTabs, on by default.
func (a *application) showDocumentTabs() bool {
	return a.state.settingBool("showDocumentTabs", true)
}

// documentTabsDisplayMode is Then's documentTabsDisplayMode ("always" or "hover").
func (a *application) documentTabsDisplayMode() string {
	var mode string
	if raw, ok := a.state.settings["documentTabsDisplayMode"]; ok && json.Unmarshal(raw, &mode) == nil &&
		(mode == tabsDisplayHover || mode == tabsDisplayAlways) {
		return mode
	}
	return tabsDisplayAlways
}

const (
	minTabbarHeight = 24
	maxTabbarHeight = 48
)

// documentTabsHeight returns the configured height of the document tab bar in DIP.
func (a *application) documentTabsHeight() float32 {
	var h float64
	if raw, ok := a.state.settings["documentTabsHeight"]; ok && json.Unmarshal(raw, &h) == nil && !math.IsNaN(h) && !math.IsInf(h, 0) {
		return float32(max(minTabbarHeight, min(int(math.Round(h)), maxTabbarHeight)))
	}
	return tabbarHeight
}

// canvasSettings is the fixed Then's CanvasSettings.tsx.
func (a *application) canvasSettings() {
	s := &a.settings
	ui.Text("新しいカードの既定値").Style(style.FontWeight(600))
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		direction := "横書き"
		if s.canvasVertical {
			direction = "縦書き"
		}
		dirSig := ui.NewSignal(direction)
		ui.Text("カードの既定方向").Style(style.Width(140))
		ui.Select(dirSig, []string{"横書き", "縦書き"}).Style(style.Grow(1), style.MinWidth(0)).Label("カードの既定方向").OnChange(func() {
			s.canvasVertical = dirSig.Peek() == "縦書き"
			a.applyAllEditorSettings()
			a.bumpApp()
		})
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		font := "UIフォント"
		if s.canvasEditorFont {
			font = "本文フォント"
		}
		fontSig := ui.NewSignal(font)
		ui.Text("カードの既定フォント").Style(style.Width(140))
		ui.Select(fontSig, []string{"UIフォント", "本文フォント"}).Style(style.Grow(1), style.MinWidth(0)).Label("カードの既定フォント").OnChange(func() {
			s.canvasEditorFont = fontSig.Peek() == "本文フォント"
			a.applyAllEditorSettings()
			a.bumpApp()
		})
	})
}

func (a *application) bodySettings() {
	s := &a.settings
	applyBody := func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}

	ui.Text("フォント").Style(style.FontWeight(600))
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text("本文フォント").Style(style.Width(88))
		ui.Select(bindField(&s.family, applyBody), a.fonts).Style(style.Grow(1), style.MinWidth(0)).Label("本文フォント")
	})
	const bodyOpt, customOpt = "本文フォントを使う", "別フォントを指定"
	headingSource := bodyOpt
	if s.customHeadingFont {
		headingSource = customOpt
	}
	headingSourceSig := ui.NewSignal(headingSource)
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text("見出し・太字フォント").Style(style.Width(154))
		ui.Select(headingSourceSig, []string{bodyOpt, customOpt}).Style(style.Grow(1), style.MinWidth(0)).Label("見出し・太字フォント").OnChange(func() {
			s.customHeadingFont = headingSourceSig.Peek() == customOpt
			applyBody()
		})
	})
	ui.Show(func() bool { return headingSourceSig.Get() == customOpt }, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			fonts := a.fonts
			if len(fonts) > 0 && fonts[0] == defaultFontLabel {
				fonts = fonts[1:]
			}
			if !slices.Contains(fonts, s.headingFamily) {
				fonts = slices.Concat([]string{s.headingFamily}, fonts)
			}
			ui.Text("見出し・太字の指定フォント").Style(style.Width(182))
			ui.Select(bindField(&s.headingFamily, applyBody), fonts).Style(style.Grow(1), style.MinWidth(0)).Label("見出し・太字の指定フォント")
		})
	})
	ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
	ui.Text("文字組みとページ").Style(style.FontWeight(600))
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text("本文方向").Style(style.Width(88))
		direction := "縦書き"
		if s.horizontal {
			direction = "横書き"
		}
		dirSig := ui.NewSignal(direction)
		ui.Select(dirSig, []string{"縦書き", "横書き"}).Style(style.Grow(1), style.MinWidth(0)).Label("本文方向").OnChange(func() {
			s.horizontal = dirSig.Peek() == "横書き"
			applyBody()
		})
	})
	mode := "連続表示"
	if s.paged {
		mode = "ページ表示"
		if s.paperMode {
			mode = "用紙編集"
		}
	}
	modeSig := ui.NewSignal(mode)
	normal := func() bool { return modeSig.Get() != "用紙編集" }
	ui.Show(normal, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("文字サイズ").Style(style.Width(88))
			ui.NumberInput(bindField(&s.size, applyBody), 12, 24, 1).Style(style.Width(112)).Label("文字サイズ")
		})
		if s.manuscript {
			ui.Text("原稿用紙では「原稿用紙の文字サイズ」を使用します").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		}
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text("行間").Style(style.Width(88))
		ui.NumberInput(bindField(&s.lineHeight, applyBody), 1.4, 2.4, .05).Style(style.Width(112)).Label("行間")
	})
	measureSlider := func(key, label string, value *float64, horizontal bool) {
		sig := bindField(value, applyBody)
		ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
			ui.Text(func() string {
				v := sig.Get()
				if limit, ok := a.editorMeasureLimit(horizontal); ok {
					px := int(math.Round(float64(limit) * v / 100))
					return fmt.Sprintf("%s %.0f%%（%dpx）", label, v, px)
				}
				return fmt.Sprintf("%s %.0f%%", label, v)
			}).Disabled(s.manuscript)
			ui.StepSlider(sig, 30, 100, 1).Style(style.Width(style.Fill)).Label(label).Disabled(s.manuscript)
		})
	}
	ui.Show(normal, func() {
		measureSlider("measure-vertical", "文字表示幅（縦書き）", &s.verticalWidth, false)
		measureSlider("measure-horizontal", "文字表示幅（横書き）", &s.horizontalWidth, true)
		if s.manuscript {
			ui.Text("原稿用紙では「原稿用紙」の字詰め・行数を使用します").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		} else {
			ui.Text("縦書きは縦幅、横書き（資料ノートを含む）は横幅として個別に適用されます").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		}
	})
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text("編集表示").Style(style.Width(88))
		ui.Select(modeSig, []string{"連続表示", "ページ表示", "用紙編集"}).Style(style.Grow(1), style.MinWidth(0)).Label("編集表示").OnChange(func() {
			s.paged = modeSig.Peek() != "連続表示"
			s.paperMode = modeSig.Peek() == "用紙編集"
			applyBody()
		})
	})
	ui.Show(func() bool { return modeSig.Get() == "用紙編集" }, func() { s.paper.controls(applyBody) })
	ui.Show(func() bool { return modeSig.Get() == "ページ表示" }, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("ページ送り").Style(style.Width(88))
			direction := "横（右から左）"
			if s.verticalPageFlow {
				direction = "縦（上から下）"
			}
			flowSig := ui.NewSignal(direction)
			ui.Select(flowSig, []string{"横（右から左）", "縦（上から下）"}).Style(style.Grow(1), style.MinWidth(0)).Label("ページ送り").OnChange(func() {
				s.verticalPageFlow = flowSig.Peek() == "縦（上から下）"
				applyBody()
			})
		})
	})
}

func (a *application) writingSupportSettings() {
	s := &a.settings
	applySupport := func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}
	ui.Text("タイプライター").Style(style.FontWeight(600))
	twSig := bindField(&s.typewriter, applySupport)
	twDisabled := func() bool { return !twSig.Get() }
	ui.Checkbox(twSig, "タイプライタースクロール")
	ui.Checkbox(bindField(&s.smoothTypewriter, applySupport), "固定位置への移動を滑らかにする").Disabled(twDisabled)
	twPosSig := bindField(&s.typewriterPosition, applySupport)
	ui.Text(func() string {
		return fmt.Sprintf("固定位置 %.0f%%", twPosSig.Get())
	}).Disabled(twDisabled)
	ui.StepSlider(twPosSig, 30, 65, 1).Style(style.Width(style.Fill)).
		Label("固定位置").Disabled(twDisabled)
	ui.Checkbox(bindField(&s.guide, applySupport), "タイプライター中央線を表示").Disabled(twDisabled)
	ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
	ui.Text("表示の補助").Style(style.FontWeight(600))
	// Then's display settings (WritingSettings.tsx), same words.
	ui.Checkbox(bindField(&s.breakMarks, applySupport), "改行記号を表示")
	ui.Checkbox(bindField(&s.numbers, applySupport), "行番号を表示")
	ui.Checkbox(bindField(&s.lineRules, applySupport), "行罫線を表示")
	ui.Checkbox(bindField(&s.highlightLine, applySupport), "現在行をハイライト")
	ui.Checkbox(bindField(&s.colorizeQuotes, applySupport), "「」内を色分け")
	ui.Text("鉤括弧を含む会話文を落ち着いた色で表示します").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	ui.Checkbox(bindField(&s.showComments, applySupport), "コメントを表示")
	ui.Text("行頭が // の行と <!-- --> で囲んだ行。オフにすると畳みます（Ctrl+Shift+/）").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	sidenoteSig := bindField(&s.sidenoteMode, applySupport)
	ui.Checkbox(sidenoteSig, "側注モード")
	ui.Show(func() bool { return sidenoteSig.Get() }, func() {
		snWidthSig := bindField(&s.sidenoteWidth, applySupport)
		ui.Column().Key("sidenote-width").Style(style.Width(style.Fill), style.Gap(4), style.Padding(0, 0, 0, 26)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("側注ガターの幅（横書き） %.0fpx", snWidthSig.Get())
			})
			ui.StepSlider(snWidthSig, float64(editor.MinSidenoteWidth), float64(editor.MaxSidenoteWidth), 10).
				Style(style.Width(style.Fill)).Label("側注ガターの幅（横書き）")
		})
		snHeightSig := bindField(&s.sidenoteHeight, applySupport)
		ui.Column().Key("sidenote-height").Style(style.Width(style.Fill), style.Gap(4), style.Padding(0, 0, 0, 26)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("側注ガターの高さ（縦書き） %.0fpx", snHeightSig.Get())
			})
			ui.StepSlider(snHeightSig, float64(editor.MinSidenoteHeight), float64(editor.MaxSidenoteHeight), 10).
				Style(style.Width(style.Fill)).Label("側注ガターの高さ（縦書き）")
		})
	})
	ui.Checkbox(bindField(&s.adjacentLinks, applySupport), "前後の原稿へのリンクを表示")
	ui.Text("本文の先頭・末尾に同じ作品の前後ファイルへの移動リンクを表示します").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
	ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
	ui.Text("文字数の集計").Style(style.FontWeight(600))
	ui.Checkbox(bindField(&s.countWhitespace, applySupport), "文字数に空白を含める")
	ui.Checkbox(bindField(&s.countCode, applySupport), "文字数にコードを含める")
	ui.Text("``` で囲んだコードブロックと ` で囲んだ行内コード").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}

func (a *application) manuscriptSettings() {
	s := &a.settings
	applyMS := func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}
	// Then's ManuscriptSettings, same words and ranges.
	ui.Text("原稿用紙のレイアウト").Style(style.FontWeight(600))
	mode := "使用しない"
	if s.manuscript {
		mode = "使用する"
	}
	modeSig := ui.NewSignal(mode)
	ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text("原稿用紙").Style(style.Width(88))
		ui.Select(modeSig, []string{"使用しない", "使用する"}).Style(style.Grow(1), style.MinWidth(0)).Label("原稿用紙").OnChange(func() {
			s.manuscript = modeSig.Peek() == "使用する"
			applyMS()
		})
	})
	ui.Show(func() bool { return modeSig.Get() == "使用する" }, func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("原稿用紙の文字サイズ").Style(style.Width(134))
			ui.NumberInput(bindField(&s.msSize, applyMS), 12, 40, 1).Style(style.Width(112)).Label("原稿用紙の文字サイズ")
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("1行の字数").Style(style.Width(134))
			ui.NumberInput(bindField(&s.msChars, applyMS), 5, 80, 1).Style(style.Width(112)).Label("1行の字数")
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text("1ページの行数").Style(style.Width(134))
			ui.NumberInput(bindField(&s.msLines, applyMS), 5, 80, 1).Style(style.Width(112)).Label("1ページの行数")
		})
		ui.Checkbox(bindField(&s.msGrid, applyMS), "罫線を表示")
		ui.Checkbox(bindField(&s.msBoundaries, applyMS), "ページ境界を表示").Disabled(s.paged)
	})
}
