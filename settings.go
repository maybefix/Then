package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

func (a *application) openSettings() {
	a.settingsTab = 0
	a.settingsOpen = true
}

func (a *application) settingsView(c *ui.Context) {
	if !a.settingsOpen {
		return
	}
	t := c.Theme()
	width, height := c.Size()
	width, height = min(780, width-32), min(620, height-32)
	categories := [...]struct {
		label, group string
		view         func(*ui.Context)
	}{
		{"外観", "アプリ", a.appearanceSettings},
		{"ファイルと起動", "", a.fileSettings},
		{"本文", "執筆", a.bodySettings},
		{"原稿用紙", "", a.manuscriptSettings},
		{"執筆サポート", "", a.writingSupportSettings},
		{"キャンバス", "ツール", a.canvasSettings},
		{"Then について", "情報", a.aboutSettings},
	}
	ui.DialogBase(c.Key("settings dialog"), &a.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.38))
		modalRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
		panel.Label("設定").Size(width, height).Background(t.Background).Border(1, t.Border).Radius(modalRadius).Clip()
		applyThemeShadow(panel, a.palette.def.shadowModal)
		ui.Row(c).FillWidth().Height(54).Shrink(0).AlignItems(ui.Center).Padding(0, 16).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, "設定").Role(ui.RoleHeading).FontSize(18).FontWeight(650).Grow(1)
			if chromeButton(c, "×", "設定を閉じる", 30, 30, false).Clicked() {
				a.settingsOpen = false
			}
		})
		ui.Row(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
			var nav [len(categories)]ui.Element
			focusTab := -1
			ui.Scroll(c.Key("settings navigation")).Width(min(168, width*.32)).Shrink(0).FillHeight().ScrollbarAxes(false, true).
				Background(t.Surface).BorderColor(t.Border).BorderWidth(0, 1, 0, 0).
				Children(func() {
					ui.Column(c).FillWidth().Padding(10, 8).Gap(4).Role(ui.RoleTabList).Label("設定カテゴリ").Children(func() {
						for i, cat := range categories {
							if cat.group != "" {
								ui.Text(c, cat.group).FontSize(11).FontWeight(600).TextColor(t.TextMuted).Padding(6, 8, 2, 8)
							}
							selected := a.settingsTab == i
							button := ui.ButtonBase(c.Key(cat.label)).Role(ui.RoleTab).Label(cat.label).AccessSelected(selected).
								FillWidth().Height(34).Shrink(0).Padding(0, 8).AlignItems(ui.Center).Justify(ui.Start).Radius(5)
							if selected {
								button.Background(t.Accent.Alpha(.14))
							} else if button.Hovered() {
								button.Background(t.SurfaceHover)
							}
							button.Children(func() { ui.Text(c, cat.label).FontSize(13).SingleLine().Ellipsis("…") })
							nav[i] = button
							if selected {
								button.AutoFocus()
							}
							if button.Clicked() {
								a.settingsTab = i
							}
							switch {
							case button.Shortcut(0, ui.KeyDown):
								focusTab = (i + 1) % len(categories)
							case button.Shortcut(0, ui.KeyUp):
								focusTab = (i + len(categories) - 1) % len(categories)
							case button.Shortcut(0, ui.KeyHome):
								focusTab = 0
							case button.Shortcut(0, ui.KeyEnd):
								focusTab = len(categories) - 1
							}
						}
					})
				})
			if focusTab >= 0 {
				a.settingsTab = focusTab
				nav[focusTab].Focus().ScrollIntoView()
			}
			cat := categories[a.settingsTab]
			ui.Scroll(c.Key(cat.label)).Grow(1).MinWidth(0).FillHeight().ScrollbarAxes(false, true).Children(func() {
				ui.Column(c).FillWidth().Padding(16, 18).Gap(12).Children(func() {
					ui.Text(c, cat.label).Role(ui.RoleHeading).FontSize(20).FontWeight(650)
					cat.view(c)
				})
			})
		})
		ui.Row(c).Height(54).FillWidth().Shrink(0).Justify(ui.End).AlignItems(ui.Center).Padding(0, 16).
			BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
			if ui.Button(c, "閉じる").Clicked() {
				a.settingsOpen = false
			}
		})
	})
	if !a.settingsOpen {
		a.focusManuscript()
	}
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
func (a *application) appearanceSettings(c *ui.Context) {
	t := c.Theme()
	def := getThemeDefinition(a.resolvedThemeID(t.Dark))

	ui.Text(c, "テーマ").FontWeight(600)
	cardRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
	btnRadius := clampButtonRadius(a.palette.def.radiusBtn, 32)
	ui.Row(c).FillWidth().Padding(10).Gap(10).AlignItems(ui.Center).
		Background(t.Surface).Border(1, t.Border).Radius(cardRadius).Children(func() {
		drawThemeSwatch(c, def.swatch, 40)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "テーマ").FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, def.label).FontSize(13).FontWeight(650).SingleLine().Ellipsis("…")
			ui.Text(c, def.description).FontSize(10).TextColor(t.TextMuted)
		})
		pickerBtn := ui.ButtonBase(c.Key("open theme picker")).Role(ui.RoleButton).Label("テーマを選ぶ").
			Height(32).Padding(0, 12).Radius(btnRadius).AlignItems(ui.Center).Justify(ui.Center)
		ink := t.Accent
		switch {
		case a.palette.actionGrad != nil:
			pickerBtn.LinearGradient(*a.palette.actionGrad)
			ink = a.palette.actionText
		case pickerBtn.Hovered() || pickerBtn.Pressed():
			pickerBtn.Background(t.Accent).Border(1, t.Accent)
			ink = t.AccentText
		default:
			pickerBtn.Background(t.Accent.Alpha(.12)).Border(1, t.Accent.Alpha(.45))
		}
		pickerBtn.Children(func() {
			ui.Text(c, "テーマを選ぶ").FontSize(11).FontWeight(650).TextColor(ink).Role(ui.RoleNone)
		})
		if pickerBtn.Clicked() {
			a.openThemePicker(true)
		}
	})

	ui.Box(c).Height(1).FillWidth().Background(t.Border)
	ui.Text(c, "フォントとサイズ").FontWeight(600)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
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
		ui.Text(c, "UIフォント").Width(204)
		if ui.Select(c, &uiFont, fonts).Grow(1).MinWidth(0).Label("UIフォント").Changed() {
			a.uiFont = uiFont
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		const uiOpt, editorOpt = "UIフォント", "本文フォント"
		source := uiOpt
		if a.startPageEditorFont {
			source = editorOpt
		}
		ui.Text(c, "作品一覧・スタート画面のフォント").Width(204)
		if ui.Select(c, &source, []string{uiOpt, editorOpt}).Grow(1).MinWidth(0).
			Label("作品一覧・スタート画面のフォント").Changed() {
			a.startPageEditorFont = source == editorOpt
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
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
		ui.Text(c, "UI表示サイズ").Width(204)
		if ui.Select(c, &curLabel, labels).Grow(1).MinWidth(0).Label("UI表示サイズ").Changed() {
			if v, ok := scaleByLabel[curLabel]; ok {
				a.uiFontScale = v
			}
		}
	})

	ui.Box(c).Height(1).FillWidth().Background(t.Border)
	ui.Text(c, "画面の表示").FontWeight(600)
	ui.Column(c).Gap(2).Children(func() {
		ui.Checkbox(c, &a.focusNativeFullscreen, "集中表示で完全フルスクリーンを使用")
		ui.Text(c, "タイトルバーとWindowsのタスクバーも隠します").FontSize(11).TextColor(t.TextMuted).Padding(0, 0, 0, 26)
	})
}

const (
	tabsDisplayAlways = "always"
	tabsDisplayHover  = "hover"
)

// fileSettings is Then's FileSettings.tsx, in its wording.
func (a *application) fileSettings(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "ファイルとパスの表示").FontWeight(600)
	guides := a.showOutlineGuides()
	if ui.Checkbox(c, &guides, "見出しのガイド線を表示").Changed() {
		a.state.setSettingBool("showOutlineGuides", guides)
	}
	paths := a.showWorkspacePaths()
	if ui.Checkbox(c, &paths, "プロジェクト切替にパスを表示").Changed() {
		a.state.setSettingBool("showWorkspacePaths", paths)
	}
	ui.Checkbox(c, &a.showPath, "画面下部にファイルパスを表示")
	ui.Text(c, "チェックポイント").FontWeight(600)
	status := a.state.settingBool("showCheckpointStatus", true)
	ui.Column(c).Gap(2).Children(func() {
		if ui.Checkbox(c, &status, "画面下部に最後の保存点を表示").Changed() {
			a.state.setSettingBool("showCheckpointStatus", status)
		}
		ui.Text(c, "保存点を作ってからの時間と、増減した字数を出します").FontSize(11).TextColor(t.TextMuted).Padding(0, 0, 0, 26)
	})
	section := a.state.settingBool("showCheckpointSection", true)
	if ui.Checkbox(c, &section, "サイドバーにチェックポイントを表示").Changed() {
		a.state.setSettingBool("showCheckpointSection", section)
	}
	ui.Text(c, "文書タブ").FontWeight(600)
	showTabs := a.showDocumentTabs()
	ui.Column(c).Gap(2).Children(func() {
		if ui.Checkbox(c, &showTabs, "タブを表示").Changed() {
			a.state.setSettingBool("showDocumentTabs", showTabs)
		}
		ui.Text(c, "開いている文書をパンくずの下に表示します").FontSize(11).TextColor(t.TextMuted).Padding(0, 0, 0, 26)
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		const alwaysLabel, hoverLabel = "常に表示", "上端にカーソルを寄せたときだけ表示"
		displayMode := alwaysLabel
		if a.documentTabsDisplayMode() == tabsDisplayHover {
			displayMode = hoverLabel
		}
		ui.Text(c, "タブバーの表示方法").Width(136)
		if ui.Select(c, &displayMode, []string{alwaysLabel, hoverLabel}).Grow(1).MinWidth(0).
			Label("タブバーの表示方法").Disabled(!showTabs).Changed() {
			value := tabsDisplayAlways
			if displayMode == hoverLabel {
				value = tabsDisplayHover
			}
			a.state.setSetting("documentTabsDisplayMode", value)
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		tabH := float64(a.documentTabsHeight())
		ui.Text(c, "タブの高さ").Width(136)
		if ui.NumberInput(c, &tabH, minTabbarHeight, maxTabbarHeight, 1).Width(100).
			Label("タブの高さ").Disabled(!showTabs).Changed() {
			a.state.setSetting("documentTabsHeight", int(math.Round(tabH)))
		}
		ui.Text(c, "px").FontSize(12).TextColor(t.TextMuted)
	})
	ui.Text(c, "起動時の動作").FontWeight(600)
	if ui.Checkbox(c, &a.state.SkipStartupPortal, "起動時に前回のワークスペースを直接開く").Changed() {
		a.saveState()
	}
	ui.Box(c).Height(1).FillWidth().Background(t.Border)
	ui.Text(c, "Tauri 版 Then からの引き継ぎ").FontWeight(600)
	ui.Text(c, "Tauri 版の設定ファイル（app-state.json）から、最近開いた作品・フォントやテーマなどの設定・タブとカーソル位置・共通辞書を選んでコピーできます。Tauri 版のファイルは書き換えません。").
		FontSize(11).LineHeight(1.55).TextColor(t.TextMuted)
	ui.Row(c).AlignItems(ui.Center).Children(func() {
		btnRadius := clampButtonRadius(a.palette.def.radiusBtn, 32)
		btn := ui.ButtonBase(c.Key("open tauri migration")).Role(ui.RoleButton).Label("Tauri 版から引き継ぐ…").
			Height(32).Padding(0, 12).Radius(btnRadius).Border(1, t.Border).Background(t.Surface).
			AlignItems(ui.Center).Justify(ui.Center).Disabled(a.busy)
		if btn.Hovered() {
			btn.Background(t.SurfaceHover)
		}
		btn.Children(func() {
			ui.Text(c, "Tauri 版から引き継ぐ…").FontSize(12).FontWeight(600).Role(ui.RoleNone)
		})
		if btn.Clicked() {
			a.openTauriMigration(true)
		}
	})
}

// showOutlineGuides is Then's showOutlineGuides, on by default: draws vertical
// guide lines alongside expanded headings in the file tree.
func (a *application) showOutlineGuides() bool {
	return a.state.settingBool("showOutlineGuides", true)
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
func (a *application) canvasSettings(c *ui.Context) {
	s := &a.settings
	ui.Text(c, "新しいカードの既定値").FontWeight(600)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		direction := "横書き"
		if s.canvasVertical {
			direction = "縦書き"
		}
		ui.Text(c, "カードの既定方向").Width(140)
		if ui.Select(c, &direction, []string{"横書き", "縦書き"}).Grow(1).MinWidth(0).Label("カードの既定方向").Changed() {
			s.canvasVertical = direction == "縦書き"
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		font := "UIフォント"
		if s.canvasEditorFont {
			font = "本文フォント"
		}
		ui.Text(c, "カードの既定フォント").Width(140)
		if ui.Select(c, &font, []string{"UIフォント", "本文フォント"}).Grow(1).MinWidth(0).Label("カードの既定フォント").Changed() {
			s.canvasEditorFont = font == "本文フォント"
		}
	})
}

func (a *application) bodySettings(c *ui.Context) {
	s := &a.settings
	t := c.Theme()
	ui.Text(c, "フォント").FontWeight(600)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "本文フォント").Width(88)
		ui.Select(c, &s.family, a.fonts).Grow(1).MinWidth(0).Label("本文フォント")
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		const body, custom = "本文フォントを使う", "別フォントを指定"
		source := body
		if s.customHeadingFont {
			source = custom
		}
		ui.Text(c, "見出し・太字フォント").Width(154)
		if ui.Select(c, &source, []string{body, custom}).Grow(1).MinWidth(0).Label("見出し・太字フォント").Changed() {
			s.customHeadingFont = source == custom
		}
	})
	if s.customHeadingFont {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			fonts := a.fonts
			if len(fonts) > 0 && fonts[0] == defaultFontLabel {
				fonts = fonts[1:]
			}
			if !slices.Contains(fonts, s.headingFamily) {
				fonts = slices.Concat([]string{s.headingFamily}, fonts)
			}
			ui.Text(c, "見出し・太字の指定フォント").Width(182)
			ui.Select(c, &s.headingFamily, fonts).Grow(1).MinWidth(0).Label("見出し・太字の指定フォント")
		})
	}
	ui.Box(c).Height(1).FillWidth().Background(t.Border)
	ui.Text(c, "文字組みとページ").FontWeight(600)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "本文方向").Width(88)
		direction := "縦書き"
		if s.horizontal {
			direction = "横書き"
		}
		if ui.Select(c, &direction, []string{"縦書き", "横書き"}).Grow(1).MinWidth(0).Label("本文方向").Changed() {
			s.horizontal = direction == "横書き"
		}
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "文字サイズ").Width(88)
		ui.NumberInput(c, &s.size, 12, 24, 1).Width(112).Label("文字サイズ")
	})
	if s.manuscript {
		ui.Text(c, "原稿用紙では「原稿用紙の文字サイズ」を使用します").FontSize(11).TextColor(t.TextMuted)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "行間").Width(88)
		ui.NumberInput(c, &s.lineHeight, 1.4, 2.4, .05).Width(112).Label("行間")
	})
	measureSlider := func(key, label string, value *float64, horizontal bool) {
		text := fmt.Sprintf("%s %.0f%%", label, *value)
		if limit, ok := a.editorMeasureLimit(horizontal); ok {
			px := int(math.Round(float64(limit) * (*value) / 100))
			text = fmt.Sprintf("%s %.0f%%（%dpx）", label, *value, px)
		}
		ui.Column(c.Key(key)).FillWidth().Gap(4).Children(func() {
			ui.Text(c, text).Disabled(s.manuscript)
			ui.Slider(c, value, 30, 100).Step(1).FillWidth().Label(label).Disabled(s.manuscript)
		})
	}
	measureSlider("measure-vertical", "文字表示幅（縦書き）", &s.verticalWidth, false)
	measureSlider("measure-horizontal", "文字表示幅（横書き）", &s.horizontalWidth, true)
	if s.manuscript {
		ui.Text(c, "原稿用紙では「原稿用紙」の字詰め・行数を使用します").FontSize(11).TextColor(t.TextMuted)
	} else {
		ui.Text(c, "縦書きは縦幅、横書き（資料ノートを含む）は横幅として個別に適用されます").FontSize(11).TextColor(t.TextMuted)
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "編集表示").Width(88)
		mode := "連続表示"
		if s.paged {
			mode = "ページ表示"
		}
		if ui.Select(c, &mode, []string{"連続表示", "ページ表示"}).Grow(1).MinWidth(0).Label("編集表示").Changed() {
			s.paged = mode == "ページ表示"
		}
	})
	if s.paged {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "ページ送り").Width(88)
			direction := "横（右から左）"
			if s.verticalPageFlow {
				direction = "縦（上から下）"
			}
			if ui.Select(c, &direction, []string{"横（右から左）", "縦（上から下）"}).Grow(1).MinWidth(0).Label("ページ送り").Changed() {
				s.verticalPageFlow = direction == "縦（上から下）"
			}
		})
	}
}

func (a *application) writingSupportSettings(c *ui.Context) {
	s, t := &a.settings, c.Theme()
	ui.Text(c, "タイプライター").FontWeight(600)
	ui.Checkbox(c, &s.typewriter, "タイプライタースクロール")
	ui.Checkbox(c, &s.smoothTypewriter, "固定位置への移動を滑らかにする").Disabled(!s.typewriter)
	ui.Text(c, fmt.Sprintf("固定位置 %.0f%%", s.typewriterPosition)).Disabled(!s.typewriter)
	ui.Slider(c, &s.typewriterPosition, 30, 65).Step(1).FillWidth().
		Label("固定位置").Disabled(!s.typewriter)
	ui.Checkbox(c, &s.guide, "タイプライター中央線を表示").Disabled(!s.typewriter)
	ui.Box(c).Height(1).FillWidth().Background(t.Border)
	ui.Text(c, "表示の補助").FontWeight(600)
	// Then's display settings (WritingSettings.tsx), same words.
	ui.Checkbox(c, &s.breakMarks, "改行記号を表示")
	ui.Checkbox(c, &s.numbers, "行番号を表示")
	ui.Checkbox(c, &s.lineRules, "行罫線を表示")
	ui.Checkbox(c, &s.highlightLine, "現在行をハイライト")
	ui.Checkbox(c, &s.colorizeQuotes, "「」内を色分け")
	ui.Text(c, "鉤括弧を含む会話文を落ち着いた色で表示します").FontSize(11).TextColor(t.TextMuted)
	ui.Checkbox(c, &s.showComments, "コメントを表示")
	ui.Text(c, "行頭が // の行と <!-- --> で囲んだ行。オフにすると畳みます（Ctrl+Shift+/）").FontSize(11).TextColor(t.TextMuted)
	ui.Checkbox(c, &s.adjacentLinks, "前後の原稿へのリンクを表示")
	ui.Text(c, "本文の先頭・末尾に同じ作品の前後ファイルへの移動リンクを表示します").FontSize(11).TextColor(t.TextMuted)
	ui.Box(c).Height(1).FillWidth().Background(t.Border)
	ui.Text(c, "文字数の集計").FontWeight(600)
	ui.Checkbox(c, &s.countWhitespace, "文字数に空白を含める")
	ui.Checkbox(c, &s.countCode, "文字数にコードを含める")
	ui.Text(c, "``` で囲んだコードブロックと ` で囲んだ行内コード").FontSize(11).TextColor(t.TextMuted)
}

func (a *application) manuscriptSettings(c *ui.Context) {
	s := &a.settings
	// Then's ManuscriptSettings, same words and ranges.
	ui.Text(c, "原稿用紙のレイアウト").FontWeight(600)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "原稿用紙").Width(88)
		mode := "使用しない"
		if s.manuscript {
			mode = "使用する"
		}
		if ui.Select(c, &mode, []string{"使用しない", "使用する"}).Grow(1).MinWidth(0).Label("原稿用紙").Changed() {
			s.manuscript = mode == "使用する"
		}
	})
	if s.manuscript {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "原稿用紙の文字サイズ").Width(134)
			ui.NumberInput(c, &s.msSize, 12, 40, 1).Width(112).Label("原稿用紙の文字サイズ")
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "1行の字数").Width(134)
			ui.NumberInput(c, &s.msChars, 5, 80, 1).Width(112).Label("1行の字数")
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "1ページの行数").Width(134)
			ui.NumberInput(c, &s.msLines, 5, 80, 1).Width(112).Label("1ページの行数")
		})
		ui.Checkbox(c, &s.msGrid, "罫線を表示")
		ui.Checkbox(c, &s.msBoundaries, "ページ境界を表示").Disabled(s.paged)
	}
}
