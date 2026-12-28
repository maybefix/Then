package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
	"thennative/internal/platform"
)

const (
	settingsTabAppearance     = iota // 0: 外観
	settingsTabWorkspace             // 1: ワークスペース
	settingsTabTypography            // 2: フォント・書式
	settingsTabBodyDisplay           // 3: 本文表示
	settingsTabWritingSupport        // 4: 執筆サポート
	settingsTabStartupTools          // 5: 起動とツール
	settingsTabAbout                 // 6: Then について
)

type settingsCategorySpec struct {
	index    int
	id       string
	label    string
	group    string
	keywords string
}

func settingsCategorySpecs() []settingsCategorySpec {
	return []settingsCategorySpec{
		{settingsTabAppearance, "appearance", "外観", "アプリ", "テーマ 配色 UIフォント 表示サイズ スタート画面 theme font scale"},
		{settingsTabWorkspace, "workspace", "画面構成", "", "画面構成 ワークスペース タブ 文書タブ パネルバー 集中表示 フルスクリーン ファイルツリー 見出し ガイド線 進捗色 文字数 チェックポイント ステータスバー パス"},
		{settingsTabTypography, "typography", "フォント・書式", "執筆", "本文フォント 見出し 太字 行間 font line height typography"},
		{settingsTabBodyDisplay, "bodyDisplay", "本文表示", "", "編集表示 表示形式 連続表示 ページ表示 原稿用紙 用紙編集 縦書き 横書き 本文方向 文字サイズ 表示幅 ページ送り 用紙 余白 2段組 見開き"},
		{settingsTabWritingSupport, "writingSupport", "執筆サポート", "", "タイプライター 改行記号 行番号 行罫線 現在行 ハイライト 鉤括弧 色分け コメント 側注 脚注 ガター 前後の原稿 文字数 空白 コード 校正"},
		{settingsTabStartupTools, "startupTools", "起動とツール", "その他", "起動 ワークスペース パス キャンバス カード プラグイン Tauri 引き継ぎ 移行"},
		{settingsTabAbout, "about", "Then について", "情報", "バージョン 更新 リリース 情報 version update about"},
	}
}

type settingsSection struct {
	id       string
	category int
	catLabel string
	title    string
	keywords string
	render   func()
}

func (a *application) openSettings() {
	a.openSettingsTab(settingsTabAppearance)
}

func (a *application) openSettingsTab(tab int) {
	specs := settingsCategorySpecs()
	if tab < 0 || tab >= len(specs) {
		tab = 0
	}
	a.settingsTab = tab
	a.settingsQuery = ""
	a.resetScrollStates("settings:")
	a.settingsOpen = true
	a.bumpModals()
}

func (a *application) settingsCard(title, badge string, onBadge func(), body func()) {
	cardRadius := min(float32(12), max(a.palette.def.radiusCard, 6))
	ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		if title != "" || badge != "" {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8), style.Padding(0, 2)).Children(func() {
				if title != "" {
					ui.Text(title).Style(style.FontSize(a.palette.def.previewSize(12, 14)), style.FontWeight(650), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0))
				}
				if badge != "" && onBadge != nil {
					ui.ButtonBase().Role(ui.RoleButton).Label(badge+"へ移動").Tooltip(badge+"カテゴリを開く").
						Style(
							style.Height(22), style.Padding(0, 8), buttonRadius(11),
							style.Background(style.Palette.Accent.Alpha(.12)),
							style.Hover(style.Background(style.Palette.Accent.Alpha(.20))),
							style.Align(style.Center), style.Justify(style.Center),
						).OnClick(onBadge).Children(func() {
						ui.Text(badge).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(style.Palette.Accent)).Role(ui.RoleNone)
					})
				}
			})
		}
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(a.palette.def.previewSize(12, 16), a.palette.def.previewSize(14, 18)),
			style.Gap(a.palette.def.previewSize(10, 16)),
			style.Background(style.Palette.Surface),
			style.BorderWidth(1),
			style.BorderColor(style.Palette.Border),
			style.Radius(cardRadius),
		).Children(body)
	})
}

func (a *application) settingsControlRow(label, desc string, control func()) {
	if !a.settingsRowShown(label) {
		return
	}
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(160), style.Gap(2)).Children(func() {
			ui.Text(label).Style(style.FontSize(a.palette.def.previewSize(13, 14)))
			if desc != "" {
				ui.Text(desc).Style(style.FontSize(11), style.LineHeight(1.45), style.TextColor(style.Palette.TextMuted))
			}
		})
		ui.Row().Style(style.Width(216), style.MaxWidth(style.Fill), style.Align(style.Center), style.Gap(6)).Children(control)
	})
}

func (a *application) settingsToggleRow(sig *ui.Signal[bool], label, desc string, disabled func() bool, onChange func()) {
	if !a.settingsRowShown(label) {
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		var cb ui.Element
		if a.palette.def.winUIPreview {
			cb = ui.Switch(sig, label).Style(style.Width(style.Fill), style.Reverse(true), style.Justify(style.SpaceBetween), style.MinHeight(28))
		} else {
			cb = ui.Checkbox(sig, label)
		}
		if disabled != nil {
			cb.Disabled(disabled)
		}
		if onChange != nil {
			cb.OnChange(onChange)
		}
		if desc != "" {
			ui.Text(desc).Style(style.FontSize(a.palette.def.previewSize(11, 12)), style.LineHeight(1.45), style.TextColor(style.Palette.TextMuted), style.Padding(0, 0, 0, a.palette.def.previewSize(26, 0)))
		}
	})
}

func (a *application) settingsActionButton(key, label string, disabled bool, onClick func()) {
	btnRadius := clampButtonRadius(a.palette.def.radiusBtn, 32)
	btn := ui.ButtonBase().Key(key).Role(ui.RoleButton).Label(label).
		Style(
			style.Height(32), style.Padding(0, 12), style.Radius(btnRadius),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Background),
			style.Align(style.Center), style.Justify(style.Center),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
		).Disabled(disabled)
	if a.palette.def.winUIPreview && !disabled {
		previewFeedback(btn)
	}
	btn.Children(func() {
		ui.Text(label).Style(style.FontSize(12), style.FontWeight(600)).Role(ui.RoleNone)
	})
	btn.OnClick(onClick)
}

func (a *application) settingsSections(selectTab func(int)) []settingsSection {
	return []settingsSection{
		// 0: 外観
		{
			id: "appearance.theme", category: settingsTabAppearance, catLabel: "外観", title: "テーマ",
			keywords: "テーマ 配色 ギャラリー ライト ダーク Glass Fluent theme gallery appearance dark light",
			render:   a.appearanceThemeSection,
		},
		{
			id: "appearance.fonts", category: settingsTabAppearance, catLabel: "外観", title: "UIフォントとサイズ",
			keywords: "UIフォント 作品一覧 スタート画面 フォント UI表示サイズ 拡大 縮小 ズーム font scale zoom",
			render:   a.appearanceFontSection,
		},
		// 1: 画面構成
		{
			id: "workspace.tabs", category: settingsTabWorkspace, catLabel: "画面構成", title: "文書タブ",
			keywords: "ワークスペース 文書タブ タブを表示 アイコン ファイルの種類 タブバー 表示方法 ファイル名で切り替え 常に表示 ホバー 上端 タブの高さ tab",
			render:   a.workspaceTabsSection,
		},
		{
			id: "workspace.bars", category: settingsTabWorkspace, catLabel: "画面構成", title: "パネルバーと集中表示",
			keywords: "ワークスペース パネルバー 名前を表示 アイコンのみ 集中表示 フルスクリーン 全画面 タイトルバー タスクバー fullscreen focus",
			render:   a.workspacePanelsAndFocusSection,
		},
		{
			id: "workspace.tree", category: settingsTabWorkspace, catLabel: "画面構成", title: "ファイルツリーとサイドバー",
			keywords: "ワークスペース ファイルツリー 見出し ガイド線 進捗 色 ファイル名 文字数 操作中 ホバー サイドバー チェックポイント tree outline progress",
			render:   a.workspaceTreeSection,
		},
		{
			id: "workspace.status", category: settingsTabWorkspace, catLabel: "画面構成", title: "画面下部（ステータスバー）",
			keywords: "ワークスペース 画面下部 ステータスバー ファイルパス 最後の保存点 チェックポイント 時間 字数 statusbar path checkpoint",
			render:   a.workspaceStatusSection,
		},
		// 2: フォント・書式
		{
			id: "typography.fonts", category: settingsTabTypography, catLabel: "フォント・書式", title: "本文・見出しのフォント",
			keywords: "本文フォント 見出し 太字 フォント 別フォント 明朝 ゴシック font family heading bold",
			render:   a.typographyFontSection,
		},
		{
			id: "typography.spacing", category: settingsTabTypography, catLabel: "フォント・書式", title: "行間と関連設定",
			keywords: "行間 line height spacing",
			render:   func() { a.typographySpacingSection(selectTab) },
		},
		// 3: 本文表示
		{
			id: "display.mode", category: settingsTabBodyDisplay, catLabel: "本文表示", title: "表示形式とレイアウト",
			keywords: "本文表示 編集表示 表示形式 連続表示 ページ表示 原稿用紙 用紙編集 縦書き 横書き 本文方向 文字サイズ 表示幅 ページ送り 1行の字数 1ページの行数 罫線 ページ境界 用紙サイズ カスタム 用紙幅 用紙高さ 表示倍率 本文サイズ 見開き 2段組 段間 余白 天 地 ノド 小口 A4 A5 B5 B6 A6 文庫 paper manuscript paged",
			render:   a.editingDisplaySettings,
		},
		// 4: 執筆サポート
		{
			id: "support.typewriter", category: settingsTabWritingSupport, catLabel: "執筆サポート", title: "タイプライター",
			keywords: "タイプライター スクロール 滑らか 固定位置 中央線 typewriter scroll guide",
			render:   a.supportTypewriterSection,
		},
		{
			id: "support.visual", category: settingsTabWritingSupport, catLabel: "執筆サポート", title: "表示の補助",
			keywords: "改行記号 行番号 行罫線 現在行 ハイライト 鉤括弧 会話文 色分け コメント 折りたたみ 側注 側注モード 脚注 ガター 幅 高さ 前後の原稿 リンク sidenote comment quotes",
			render:   a.supportVisualSection,
		},
		{
			id: "support.count", category: settingsTabWritingSupport, catLabel: "執筆サポート", title: "文字数の集計",
			keywords: "文字数 集計 空白 コード コードブロック 行内コード count whitespace code",
			render:   a.supportCountSection,
		},
		{
			id: "support.proofread", category: settingsTabWritingSupport, catLabel: "執筆サポート", title: "校正・辞書",
			keywords: "校正 表記揺れ 辞書 ルール proofread dictionary",
			render:   a.supportProofreadLinkSection,
		},
		// 5: 起動とツール
		{
			id: "tools.startup", category: settingsTabStartupTools, catLabel: "起動とツール", title: "起動とプロジェクト",
			keywords: "起動 前回 ワークスペース 直接開く プロジェクト切替 パス startup portal workspace path",
			render:   a.toolsStartupSection,
		},
		{
			id: "tools.canvas", category: settingsTabStartupTools, catLabel: "起動とツール", title: "キャンバス",
			keywords: "キャンバス 新しいカード 既定値 既定方向 既定フォント 縦書き 横書き UIフォント 本文フォント canvas card",
			render:   a.canvasSettings,
		},
		{
			id: "tools.plugins", category: settingsTabStartupTools, catLabel: "起動とツール", title: "プラグイン",
			keywords: "プラグイン ストア 拡張 執筆セッション 伏線管理 チケット plugin store",
			render:   a.toolsPluginLinkSection,
		},
		{
			id: "tools.migration", category: settingsTabStartupTools, catLabel: "起動とツール", title: "Tauri 版 Then からの引き継ぎ",
			keywords: "Tauri 引き継ぎ 移行 app-state 共通辞書 履歴 migration import",
			render:   a.toolsMigrationSection,
		},
		// 6: Then について
		{
			id: "about.version", category: settingsTabAbout, catLabel: "Then について", title: "バージョンと更新",
			keywords: "Then について バージョン 更新 リリース セットアップ ダウンロード Microsoft Store version update release about",
			render:   a.aboutSettings,
		},
	}
}

func (a *application) settingsView() {
	c := ui.Current()
	if !a.settingsOpen {
		return
	}

	size := c.Size()
	d := a.palette.def
	base, navBg := style.Palette.Background, style.Palette.Surface
	navInk, navMuted, navAccent := c.Theme().Text, c.Theme().TextMuted, c.Theme().Accent
	if d.winUIPreview {
		base = style.Hex(d.sidebarBg)
		navBg = style.Hex(d.tabs)
		fg, muted, accent := d.settingsNavColors()
		navInk, navMuted, navAccent = style.Hex(fg), style.Hex(muted), style.Hex(accent)
	}
	categories := settingsCategorySpecs()
	if a.settingsTab < 0 || a.settingsTab >= len(categories) {
		a.settingsTab = 0
	}
	openSig := bindDialogOpen(&a.settingsOpen, func() {
		a.settingsQuery = ""
		a.focusManuscript()
		a.bumpModals()
	})
	tabSig := bindField(&a.settingsTab)
	querySig := bindField(&a.settingsQuery)
	var searchInput ui.Element

	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Hex("#000000").Alpha(.38)))
		modalRadius := min(float32(16), max(a.palette.def.radiusCard, 0))
		panel.Key("settings dialog").Label("設定").Style(
			style.Width(func() float32 { return min(d.previewSize(820, 940), max(0, size.Get().Width-32)) }),
			style.Height(func() float32 { return min(d.previewSize(640, 700), max(0, size.Get().Height-32)) }),
			style.Background(base),
			style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Radius(modalRadius), style.Overflow(style.Clip),
		)
		applyThemeShadow(panel, a.palette.def.shadowModal)
		panel.OverlayShortcut(ui.Cmd, ui.KeyF, func() {
			if searchInput.Valid() {
				searchInput.Focus()
			}
		})

		// Header with title, search field, and close button
		ui.Row().Style(
			style.Width(style.Fill), style.Height(d.previewSize(54, 64)), style.NoShrink(true),
			style.Align(style.Center), style.Gap(10), style.Padding(0, 16),
			style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			ui.Text("設定").Role(ui.RoleHeading).Style(style.FontSize(d.previewSize(18, 20)), style.FontWeight(650), style.NoShrink(true))
			ui.Box().Style(style.Grow(1))
			searchBox := ui.Row().Style(
				style.Width(func() float32 {
					w := min(d.previewSize(820, 940), max(0, size.Get().Width-32))
					return min(d.previewSize(240, 300), max(120, w*.34))
				}),
				style.Height(d.previewSize(30, 34)), style.Align(style.Center), style.Padding(0, 6, 0, 10), style.Gap(4),
				style.Background(style.Palette.Surface),
				style.BorderWidth(1), style.BorderColor(style.Palette.Border),
				style.Radius(clampButtonRadius(a.palette.def.radiusControl, 30)),
			)
			searchBox.Children(func() {
				if d.winUIPreview {
					fluentGlyph("search", 16, style.Palette.TextMuted)
				}
				searchInput = ui.TextInputBase(querySig).
					Placeholder("設定を検索…").
					Key("settings search").
					Label("設定を検索").
					Style(style.Grow(1), style.MinWidth(0), style.FontSize(d.previewSize(12, 14)), style.BorderWidth(0), style.Background(style.Transparent), style.Padding(0))
				ui.Show(func() bool { return querySig.Get() != "" }, func() {
					ui.ButtonBase().Key("clear settings search").Role(ui.RoleButton).Label("検索をクリア").Tooltip("検索をクリア").
						Style(style.Width(20), style.Height(20), buttonRadius(4), style.Align(style.Center), style.Justify(style.Center),
							style.TextColor(style.Palette.TextMuted), style.Hover(style.Background(style.Palette.SurfaceHover), style.TextColor(style.Palette.Text))).
						OnClick(func() { querySig.Set("") }).
						Children(func() { ui.Text("×").Style(style.FontSize(13)).Role(ui.RoleNone) })
				})
			})
			chromeButton("×", "設定を閉じる", 30, 30, false).OnClick(func() {
				openSig.Set(false)
			})
		})

		ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
			nav := make([]ui.Element, len(categories))
			selectTab := func(idx int, moveFocus bool) {
				if querySig.Peek() != "" {
					querySig.Set("")
				}
				tabSig.Set(idx)
				if moveFocus && idx >= 0 && idx < len(nav) && nav[idx].Valid() {
					nav[idx].Focus()
					nav[idx].ScrollIntoView(ui.ScrollIntoViewOptions{})
				}
			}
			ui.ScrollView().Key("settings navigation").Style(
				style.Width(func() float32 {
					return min(d.previewSize(176, 222), min(d.previewSize(820, 940), max(0, size.Get().Width-32))*.32)
				}),
				style.NoShrink(true), style.Height(style.Fill),
				style.Background(navBg),
				style.BorderColor(style.Palette.Border), style.BorderWidth(0, 1, 0, 0),
			).ScrollbarAxes(false, true).TrackScroll(a.scrollState("settings:nav")).
				Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(10, 8), style.Gap(3)).Role(ui.RoleTabList).Label("設定カテゴリ").Children(func() {
						for i, cat := range categories {
							idx, category := i, cat
							if category.group != "" {
								topPad := float32(8)
								if i == 0 {
									topPad = 2
								}
								ui.Text(category.group).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(navMuted), style.Padding(topPad, 8, 2, 8))
							}
							button := ui.ButtonBase().Key(category.label).Role(ui.RoleTab).Label(category.label).
								AccessSelected(func() bool { return len(splitSearchTokens(querySig.Get())) == 0 && tabSig.Get() == idx }).
								Style(
									style.Width(style.Fill), style.Height(d.previewSize(34, 40)), style.NoShrink(true),
									style.Padding(0, 10), style.Align(style.Center), style.Justify(style.Start), buttonRadius(6),
									style.Dynamic(func() style.Attr {
										if len(splitSearchTokens(querySig.Get())) == 0 && tabSig.Get() == idx {
											if d.winUIPreview {
												return style.Background(navInk.Alpha(.065))
											}
											return style.Background(style.Palette.Accent.Alpha(.14))
										}
										return style.Hover(style.Background(navInk.Alpha(.045)))
									}),
								)
							if d.winUIPreview {
								button.Style(style.Gap(12), style.Padding(0, 14))
								button.Draw(func(p *ui.Painter, r ui.Rect) {
									if tabSig.Get() == idx && len(splitSearchTokens(querySig.Get())) == 0 {
										fluentPill(p, r, navAccent, false)
									}
								})
							}
							button.Children(func() {
								if d.winUIPreview {
									fluentGlyph(category.id, 16, navInk)
								}
								ui.Text(category.label).Style(style.TextColor(navInk), style.FontSize(d.previewSize(13, 14)), style.SingleLine(true), style.Ellipsis("…"))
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

			sections := a.settingsSections(func(idx int) { selectTab(idx, false) })
			ui.Dynamic(func() {
				tokens := splitSearchTokens(querySig.Get())
				if len(tokens) > 0 {
					matched, hidden, count := searchSettings(sections, tokens)
					a.settingsHidden = hidden
					ui.ScrollView().Key("settings:search:results").Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("settings:body:search")).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Padding(d.previewSize(16, 22), d.previewSize(18, 26)), style.Gap(14)).Children(func() {
							ui.Text(fmt.Sprintf("検索結果（%d件）", count)).Role(ui.RoleHeading).Style(style.FontSize(18), style.FontWeight(650))
							if len(matched) == 0 {
								ui.Text("一致する設定がありません").Role(ui.RoleStatus).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Padding(16, 0))
								return
							}
							for _, sec := range matched {
								sec := sec
								ui.Column().Key("match:" + sec.id).Style(style.Width(style.Fill)).Children(func() {
									a.settingsCard(sec.title, sec.catLabel, func() { selectTab(sec.category, false) }, sec.render)
								})
							}
						})
					})
					return
				}

				a.settingsHidden = nil
				cat := categories[tabSig.Get()]
				ui.ScrollView().Key(cat.label).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("settings:body:" + cat.label)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Padding(16, 18), style.Gap(14)).Children(func() {
						ui.Text(cat.label).Role(ui.RoleHeading).Style(style.FontSize(d.previewSize(20, 26)), style.FontWeight(650))
						for _, sec := range sections {
							if sec.category != cat.index {
								continue
							}
							sec := sec
							ui.Column().Key("sec:" + sec.id).Style(style.Width(style.Fill)).Children(func() {
								a.settingsCard(sec.title, "", nil, sec.render)
							})
						}
					})
				})
			})
		})

		ui.Row().Style(
			style.Height(52), style.Width(style.Fill), style.NoShrink(true),
			style.Justify(style.End), style.Align(style.Center), style.Gap(8), style.Padding(0, 16),
			style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0),
		).Children(func() {
			ui.Text("Ctrl+F で設定を検索 · Ctrl+P でコマンドパレット").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
			ui.Button("閉じる").OnClick(func() {
				openSig.Set(false)
			})
		})
	})
}

func matchesAllTokens(text string, tokens []string) bool {
	lower := strings.ToLower(text)
	for _, tok := range tokens {
		if !strings.Contains(lower, tok) {
			return false
		}
	}
	return true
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

// 0. 外観
func (a *application) appearanceThemeSection() {
	c := ui.Current()
	t := c.Theme()
	def := getThemeDefinition(a.resolvedThemeID(t.Dark))
	btnRadius := clampButtonRadius(a.palette.def.radiusBtn, 32)
	ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
		drawThemeSwatch(def.swatch, 40)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text("現在のテーマ").Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
			ui.Text(def.label).Style(style.FontSize(14), style.FontWeight(650), style.SingleLine(true), style.Ellipsis("…"))
			ui.Text(def.description).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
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
}

func (a *application) appearanceFontSection() {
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
	a.settingsControlRow("UIフォント", "メニューやパネルで使うフォント", func() {
		ui.Select(uiFontSig, fonts).Style(style.Grow(1), style.MinWidth(0)).Label("UIフォント").OnChange(func() {
			a.uiFont = uiFontSig.Peek()
			a.applyAllEditorSettings()
			a.bumpApp()
			a.bumpModals()
		})
	})

	const uiOpt, editorOpt = "UIフォント", "本文フォント"
	source := uiOpt
	if a.startPageEditorFont {
		source = editorOpt
	}
	sourceSig := ui.NewSignal(source)
	a.settingsControlRow("作品一覧・スタート画面のフォント", "", func() {
		ui.Select(sourceSig, []string{uiOpt, editorOpt}).Style(style.Grow(1), style.MinWidth(0)).
			Label("作品一覧・スタート画面のフォント").OnChange(func() {
			a.startPageEditorFont = sourceSig.Peek() == editorOpt
			a.applyAllEditorSettings()
			a.bumpApp()
			a.bumpModals()
		})
	})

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
	a.settingsControlRow("UI表示サイズ", "本文以外の操作UIの倍率", func() {
		ui.Select(scaleSig, labels).Style(style.Grow(1), style.MinWidth(0)).Label("UI表示サイズ").OnChange(func() {
			if v, ok := scaleByLabel[scaleSig.Peek()]; ok {
				a.uiFontScale = v
				a.applyAllEditorSettings()
				a.bumpApp()
				a.bumpModals()
			}
		})
	})
}

func (a *application) showPanelTaskbarLabels() bool {
	return a.state.settingBool("showPanelTaskbarLabels", true)
}

const (
	tabsDisplayToggle = "toggle"
	tabsDisplayAlways = "always"
	tabsDisplayHover  = "hover"
)

// 1. ワークスペース
func (a *application) workspaceTabsSection() {
	showTabsSig := ui.NewSignal(a.showDocumentTabs())
	a.settingsToggleRow(showTabsSig, "タブを表示", "開いている文書をタブで切り替えます", nil, func() {
		a.state.setSettingBool("showDocumentTabs", showTabsSig.Peek())
		a.bumpApp()
	})
	tabsDisabled := func() bool { return !showTabsSig.Get() }
	tabIconsSig := ui.NewSignal(a.showDocumentTabIcons())
	a.settingsToggleRow(tabIconsSig, "タブにファイルの種類のアイコンを表示", "", tabsDisabled, func() {
		a.state.setSettingBool("showDocumentTabIcons", tabIconsSig.Peek())
		a.bumpApp()
	})
	const alwaysLabel, hoverLabel = "常に表示", "上端にカーソルを寄せたときだけ表示"
	const toggleLabel = "ファイル名で切り替え"
	displayMode := alwaysLabel
	if a.documentTabsDisplayMode() == tabsDisplayToggle {
		displayMode = toggleLabel
	}
	if a.documentTabsDisplayMode() == tabsDisplayHover {
		displayMode = hoverLabel
	}
	displayModeSig := ui.NewSignal(displayMode)
	a.settingsControlRow("タブバーの表示方法", "", func() {
		ui.Select(displayModeSig, []string{toggleLabel, alwaysLabel, hoverLabel}).Style(style.Grow(1), style.MinWidth(0)).
			Label("タブバーの表示方法").Disabled(tabsDisabled).OnChange(func() {
			value := tabsDisplayAlways
			if displayModeSig.Peek() == toggleLabel {
				value = tabsDisplayToggle
			}
			if displayModeSig.Peek() == hoverLabel {
				value = tabsDisplayHover
			}
			a.state.setSetting("documentTabsDisplayMode", value)
			a.bumpApp()
		})
	})
	tabHSig := ui.NewSignal(float64(a.documentTabsHeight()))
	a.settingsControlRow("タブの高さ", "", func() {
		ui.NumberInput(tabHSig, minTabbarHeight, maxTabbarHeight, 1).Style(style.Width(100)).
			Label("タブの高さ").Disabled(tabsDisabled).OnChange(func() {
			a.state.setSetting("documentTabsHeight", int(math.Round(tabHSig.Peek())))
			a.bumpApp()
		})
		ui.Text("px").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
}

func (a *application) workspacePanelsAndFocusSection() {
	const names, icons = "名前を表示", "アイコンのみ"
	selected := names
	if !a.showPanelTaskbarLabels() {
		selected = icons
	}
	value := ui.NewSignal(selected)
	a.settingsControlRow("パネルバーの表示", "画面下部のパネル切替ボタンの表示形式", func() {
		ui.Select(value, []string{names, icons}).Label("パネルバーの表示").Style(style.Grow(1), style.MinWidth(0)).OnChange(func() {
			a.state.setSettingBool("showPanelTaskbarLabels", value.Peek() == names)
			a.syncSession()
			a.bumpTaskbar()
		})
	})
	a.settingsToggleRow(bindField(&a.focusNativeFullscreen, func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}), "集中表示で完全フルスクリーンを使用", "タイトルバーとWindowsのタスクバーも隠します", nil, nil)
}

func (a *application) workspaceTreeSection() {
	guidesSig := ui.NewSignal(a.showOutlineGuides())
	a.settingsToggleRow(guidesSig, "見出しのガイド線を表示", "", nil, func() {
		a.state.setSettingBool("showOutlineGuides", guidesSig.Peek())
		a.bumpApp()
	})
	treeColorsSig := ui.NewSignal(a.colorizeFileTreeNames())
	a.settingsToggleRow(treeColorsSig, "ファイルツリーのファイル名を進捗の色で表示", "", nil, func() {
		a.state.setSettingBool("colorizeFileTreeNames", treeColorsSig.Peek())
		a.bumpApp()
	})
	treeCountsSig := ui.NewSignal(a.showFileTreeCountsOnInteraction())
	a.settingsToggleRow(treeCountsSig, "ファイルツリーの文字数を操作中のファイルにだけ表示", "ポインターを合わせたとき、選択したとき、キーボードでフォーカスしたときに表示します", nil, func() {
		a.state.setSettingBool("showFileTreeCountsOnInteraction", treeCountsSig.Peek())
		a.bumpApp()
	})
	sectionSig := ui.NewSignal(a.state.settingBool("showCheckpointSection", true))
	a.settingsToggleRow(sectionSig, "サイドバーにチェックポイントを表示", "", nil, func() {
		a.state.setSettingBool("showCheckpointSection", sectionSig.Peek())
		a.bumpApp()
	})
}

func (a *application) workspaceStatusSection() {
	a.settingsToggleRow(bindField(&a.showPath, func() {
		a.bumpApp()
	}), "画面下部にファイルパスを表示", "", nil, nil)
	statusSig := ui.NewSignal(a.state.settingBool("showCheckpointStatus", true))
	a.settingsToggleRow(statusSig, "画面下部に最後の保存点を表示", "保存点を作ってからの時間と、増減した字数を出します", nil, func() {
		a.state.setSettingBool("showCheckpointStatus", statusSig.Peek())
		a.bumpApp()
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

// documentTabsDisplayMode is Then's documentTabsDisplayMode ("toggle", "always" or "hover").
func (a *application) documentTabsDisplayMode() string {
	if _, ok := a.state.settings["documentTabsDisplayMode"]; !ok {
		return tabsDisplayToggle
	}
	var mode string
	if raw, ok := a.state.settings["documentTabsDisplayMode"]; ok && json.Unmarshal(raw, &mode) == nil &&
		(mode == tabsDisplayToggle || mode == tabsDisplayHover || mode == tabsDisplayAlways) {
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
	return a.palette.def.previewSize(tabbarHeight, 46)
}

// 2. フォント・書式
func (a *application) typographyFontSection() {
	s := &a.settings
	applyBody := func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}
	a.settingsControlRow("本文フォント", "", func() {
		ui.Select(bindField(&s.family, applyBody), a.fonts).Style(style.Grow(1), style.MinWidth(0)).Label("本文フォント")
	})
	const bodyOpt, customOpt = "本文フォントを使う", "別フォントを指定"
	headingSource := bodyOpt
	if s.customHeadingFont {
		headingSource = customOpt
	}
	headingSourceSig := ui.NewSignal(headingSource)
	a.settingsControlRow("見出し・太字フォント", "", func() {
		ui.Select(headingSourceSig, []string{bodyOpt, customOpt}).Style(style.Grow(1), style.MinWidth(0)).Label("見出し・太字フォント").OnChange(func() {
			s.customHeadingFont = headingSourceSig.Peek() == customOpt
			applyBody()
		})
	})
	ui.Show(func() bool { return headingSourceSig.Get() == customOpt }, func() {
		fonts := a.fonts
		if len(fonts) > 0 && fonts[0] == defaultFontLabel {
			fonts = fonts[1:]
		}
		if !slices.Contains(fonts, s.headingFamily) {
			fonts = slices.Concat([]string{s.headingFamily}, fonts)
		}
		a.settingsControlRow("見出し・太字の指定フォント", "", func() {
			ui.Select(bindField(&s.headingFamily, applyBody), fonts).Style(style.Grow(1), style.MinWidth(0)).Label("見出し・太字の指定フォント")
		})
	})
}

func (a *application) typographySpacingSection(selectTab func(int)) {
	s := &a.settings
	applyBody := func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}
	a.settingsControlRow("行間", "文字サイズに対する倍率（1.4〜2.4）", func() {
		ui.NumberInput(bindField(&s.lineHeight, applyBody), 1.4, 2.4, .05).Style(style.Width(112)).Label("行間")
	})
	ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text("本文方向・文字サイズ・字詰め・用紙サイズは「本文表示」で調整できます。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(160))
		if selectTab != nil {
			a.settingsActionButton("jump body display", "本文表示を開く", false, func() {
				selectTab(settingsTabBodyDisplay)
			})
		}
	})
}

// 3. 本文表示
func (a *application) editingDisplaySettings() {
	s := &a.settings
	applyBody := func() { a.applyAllEditorSettings(); a.bumpApp() }
	modeSig := ui.NewSignal(s.display().name)

	divider := func() {
		if len(a.settingsHidden) == 0 {
			ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(style.Palette.Border))
		}
	}
	if a.settingsRowShown(settingsRowDisplayMode) {
		a.editingDisplayCards(modeSig)
	}

	divider()
	direction := "縦書き"
	if s.horizontal {
		direction = "横書き"
	}
	dirSig := ui.NewSignal(direction)
	a.settingsControlRow("本文方向", "", func() {
		ui.Select(dirSig, []string{"縦書き", "横書き"}).Style(style.Grow(1), style.MinWidth(0)).Label("本文方向").OnChange(func() {
			s.horizontal = dirSig.Peek() == "横書き"
			applyBody()
		})
	})

	divider()
	ui.DynamicOn(modeSig.Get, func(name string) {
		if !a.settingsRowShown(settingsRowDisplayDetail) {
			return
		}
		switch name {
		case "用紙編集":
			s.paper.controls(applyBody)
		case "原稿用紙（連続）", "原稿用紙（ページ）":
			a.settingsControlRow("原稿用紙の文字サイズ", "", func() {
				ui.NumberInput(bindField(&s.msSize, applyBody), 12, 40, 1).Style(style.Width(112)).Label("原稿用紙の文字サイズ")
				ui.Text("px").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			a.settingsControlRow("1行の字数", "", func() {
				ui.NumberInput(bindField(&s.msChars, applyBody), 5, 80, 1).Style(style.Width(112)).Label("1行の字数")
				ui.Text("字").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			a.settingsControlRow("1ページの行数", "", func() {
				ui.NumberInput(bindField(&s.msLines, applyBody), 5, 80, 1).Style(style.Width(112)).Label("1ページの行数")
				ui.Text("行").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
			a.settingsToggleRow(bindField(&s.msGrid, applyBody), "罫線を表示", "", nil, nil)
			if name == "原稿用紙（連続）" {
				a.settingsToggleRow(bindField(&s.msBoundaries, applyBody), "ページ境界を表示", "", nil, nil)
			}
		default:
			a.settingsControlRow("文字サイズ", "", func() {
				ui.NumberInput(bindField(&s.size, applyBody), 12, 24, 1).Style(style.Width(112)).Label("文字サイズ")
				ui.Text("px").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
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
					}).Style(style.FontSize(13))
					ui.StepSlider(sig, 30, 100, 1).Style(style.Width(style.Fill)).Label(label)
				})
			}
			measureSlider("measure-vertical", "文字表示幅（縦書き）", &s.verticalWidth, false)
			measureSlider("measure-horizontal", "文字表示幅（横書き）", &s.horizontalWidth, true)
		}
	})
	ui.Show(func() bool {
		return modeSig.Get() == "ページ表示" || modeSig.Get() == "原稿用紙（ページ）"
	}, func() {
		direction := "横（右から左）"
		if s.verticalPageFlow {
			direction = "縦（上から下）"
		}
		flowSig := ui.NewSignal(direction)
		a.settingsControlRow("ページ送り", "", func() {
			ui.Select(flowSig, []string{"横（右から左）", "縦（上から下）"}).Style(style.Grow(1), style.MinWidth(0)).Label("ページ送り").OnChange(func() {
				s.verticalPageFlow = flowSig.Peek() == "縦（上から下）"
				applyBody()
			})
		})
	})
	ui.Text("Ctrl+P で「本文表示」を検索すると、原稿から直接切り替えられます。").Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}

// editingDisplayCards is a compact wrap grid of radio cards for the display
// modes, so the details below stay visible without scrolling.
func (a *application) editingDisplayCards(modeSig *ui.Signal[string]) {
	cardRadius := min(float32(8), max(a.palette.def.radiusControl, 5))
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(6)).Role(ui.RoleRadioGroup).Label("表示形式").Children(func() {
		for _, d := range editingDisplays {
			d := d
			selected := func() bool { return modeSig.Get() == d.name }
			card := ui.ButtonBase().Key("mode:"+d.name).Role(ui.RoleRadio).Label(d.name).AccessSelected(selected).Tooltip(d.description).
				Style(
					style.Grow(1), style.MinWidth(168), style.Padding(7, 10), style.Radius(cardRadius),
					style.BorderWidth(1), style.Direction(style.Vertical), style.Align(style.Start), style.Justify(style.Center), style.Gap(2),
					style.Dynamic(func() style.Attr {
						if selected() {
							return style.Of(
								style.Background(style.Palette.Accent.Alpha(.10)),
								style.BorderColor(style.Palette.Accent),
							)
						}
						return style.Of(
							style.Background(style.Palette.Background),
							style.BorderColor(style.Palette.Border),
							style.Hover(style.Background(style.Palette.SurfaceHover)),
						)
					}),
				)
			card.OnClick(func() {
				modeSig.Set(d.name)
				a.switchEditingDisplay(d)
			})
			card.Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
					ui.Text(d.name).Style(style.FontSize(12), style.FontWeight(650), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0)).Role(ui.RoleNone)
					ui.Show(selected, func() {
						ui.Text("使用中").Style(style.FontSize(10), style.FontWeight(650), style.TextColor(style.Palette.Accent), style.NoShrink(true)).Role(ui.RoleNone)
					})
				})
				ui.Text(func() string {
					_ = a.ui.app.Get()
					return d.detail(a.settings)
				}).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
			})
		}
	})
	ui.Text(func() string {
		for _, d := range editingDisplays {
			if d.name == modeSig.Get() {
				return d.description
			}
		}
		return ""
	}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
}

// 4. 執筆サポート
func (a *application) supportTypewriterSection() {
	s := &a.settings
	applySupport := func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}
	twSig := bindField(&s.typewriter, applySupport)
	twDisabled := func() bool { return !twSig.Get() }
	a.settingsToggleRow(twSig, "タイプライタースクロール", "", nil, nil)
	a.settingsToggleRow(bindField(&s.smoothTypewriter, applySupport), "固定位置への移動を滑らかにする", "", twDisabled, nil)
	twPosSig := bindField(&s.typewriterPosition, applySupport)
	if a.settingsRowShown("固定位置") {
		ui.Column().Style(style.Width(style.Fill), style.Gap(4), style.Padding(0, 0, 0, 26)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("固定位置 %.0f%%", twPosSig.Get())
			}).Style(style.FontSize(13)).Disabled(twDisabled)
			ui.StepSlider(twPosSig, 30, 65, 1).Style(style.Width(style.Fill)).
				Label("固定位置").Disabled(twDisabled)
		})
	}
	a.settingsToggleRow(bindField(&s.guide, applySupport), "タイプライター中央線を表示", "", twDisabled, nil)
}

func (a *application) supportVisualSection() {
	s := &a.settings
	applySupport := func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}
	a.settingsToggleRow(bindField(&s.breakMarks, applySupport), "改行記号を表示", "", nil, nil)
	a.settingsToggleRow(bindField(&s.numbers, applySupport), "行番号を表示", "", nil, nil)
	a.settingsToggleRow(bindField(&s.lineRules, applySupport), "行罫線を表示", "", nil, nil)
	a.settingsToggleRow(bindField(&s.highlightLine, applySupport), "現在行をハイライト", "", nil, nil)
	a.settingsToggleRow(bindField(&s.colorizeQuotes, applySupport), "「」内を色分け", "鉤括弧を含む会話文を落ち着いた色で表示します", nil, nil)
	a.settingsToggleRow(bindField(&s.showComments, applySupport), "コメントを表示", "行頭が // の行と <!-- --> で囲んだ行。オフにすると畳みます（Ctrl+Shift+/）", nil, nil)
	sidenoteSig := bindField(&s.sidenoteMode, applySupport)
	a.settingsToggleRow(sidenoteSig, "側注モード", "脚注の定義を本文の隣のガターに表示・編集します", nil, nil)
	ui.Show(func() bool { return sidenoteSig.Get() }, func() {
		snWidthSig := bindField(&s.sidenoteWidth, applySupport)
		ui.Column().Key("sidenote-width").Style(style.Width(style.Fill), style.Gap(4), style.Padding(0, 0, 0, 26)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("側注ガターの幅（横書き） %.0fpx", snWidthSig.Get())
			}).Style(style.FontSize(12))
			ui.StepSlider(snWidthSig, float64(editor.MinSidenoteWidth), float64(editor.MaxSidenoteWidth), 10).
				Style(style.Width(style.Fill)).Label("側注ガターの幅（横書き）")
		})
		snHeightSig := bindField(&s.sidenoteHeight, applySupport)
		ui.Column().Key("sidenote-height").Style(style.Width(style.Fill), style.Gap(4), style.Padding(0, 0, 0, 26)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("側注ガターの高さ（縦書き） %.0fpx", snHeightSig.Get())
			}).Style(style.FontSize(12))
			ui.StepSlider(snHeightSig, float64(editor.MinSidenoteHeight), float64(editor.MaxSidenoteHeight), 10).
				Style(style.Width(style.Fill)).Label("側注ガターの高さ（縦書き）")
		})
	})
	a.settingsToggleRow(bindField(&s.adjacentLinks, applySupport), "前後の原稿へのリンクを表示", "本文の先頭・末尾に同じ作品の前後ファイルへの移動リンクを表示します", nil, nil)
}

func (a *application) supportCountSection() {
	s := &a.settings
	applySupport := func() {
		a.applyAllEditorSettings()
		a.bumpApp()
	}
	a.settingsToggleRow(bindField(&s.countWhitespace, applySupport), "文字数に空白を含める", "", nil, nil)
	a.settingsToggleRow(bindField(&s.countCode, applySupport), "文字数にコードを含める", "``` で囲んだコードブロックと ` で囲んだ行内コード", nil, nil)
}

func (a *application) supportProofreadLinkSection() {
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text("校正のルールや共通辞書・作品辞書は、校正パネル内で設定できます。").
			Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(160))
		a.settingsActionButton("open proofread from settings", "校正パネルを開く", a.busy, func() {
			a.settingsOpen = false
			a.settingsQuery = ""
			a.bumpModals()
			a.openPanelFromPalette(&a.panels.proofread)
		})
	})
}

// 5. 起動とツール
func (a *application) toolsStartupSection() {
	a.settingsToggleRow(bindField(&a.state.SkipStartupPortal, func() {
		a.saveState()
		a.bumpApp()
	}), "起動時に前回のワークスペースを直接開く", "", nil, nil)
	pathsSig := ui.NewSignal(a.showWorkspacePaths())
	a.settingsToggleRow(pathsSig, "プロジェクト切替にパスを表示", "", nil, func() {
		a.state.setSettingBool("showWorkspacePaths", pathsSig.Peek())
		a.bumpApp()
	})
}

// canvasSettings is the fixed Then's CanvasSettings.tsx.
func (a *application) canvasSettings() {
	s := &a.settings
	direction := "横書き"
	if s.canvasVertical {
		direction = "縦書き"
	}
	dirSig := ui.NewSignal(direction)
	a.settingsControlRow("カードの既定方向", "新しいカードを作成するときの書字方向", func() {
		ui.Select(dirSig, []string{"横書き", "縦書き"}).Style(style.Grow(1), style.MinWidth(0)).Label("カードの既定方向").OnChange(func() {
			s.canvasVertical = dirSig.Peek() == "縦書き"
			a.applyAllEditorSettings()
			a.bumpApp()
		})
	})
	font := "UIフォント"
	if s.canvasEditorFont {
		font = "本文フォント"
	}
	fontSig := ui.NewSignal(font)
	a.settingsControlRow("カードの既定フォント", "", func() {
		ui.Select(fontSig, []string{"UIフォント", "本文フォント"}).Style(style.Grow(1), style.MinWidth(0)).Label("カードの既定フォント").OnChange(func() {
			s.canvasEditorFont = fontSig.Peek() == "本文フォント"
			a.applyAllEditorSettings()
			a.bumpApp()
		})
	})
}

func (a *application) toolsPluginLinkSection() {
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Text(fmt.Sprintf("現在 %d 個のプラグインが有効です。追加や有効・無効の切り替えはプラグインストアで行います。", a.enabledNativePluginCount())).
			Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.MinWidth(160))
		a.settingsActionButton("open plugin store from settings", "プラグインストアを開く", a.busy, func() {
			a.settingsOpen = false
			a.settingsQuery = ""
			a.openPluginManager()
		})
	})
}

func (a *application) toolsMigrationSection() {
	ui.Text("Tauri 版の設定ファイル（app-state.json）から、最近開いた作品・フォントやテーマなどの設定・タブとカーソル位置・共通辞書を選んでコピーできます。Tauri 版のファイルは書き換えません。").
		Style(style.FontSize(11), style.LineHeight(1.55), style.TextColor(style.Palette.TextMuted))
	ui.Row().Style(style.Align(style.Center)).Children(func() {
		a.settingsActionButton("open tauri migration", "Tauri 版から引き継ぐ…", a.busy, func() {
			a.openTauriMigration(true)
		})
	})
}
