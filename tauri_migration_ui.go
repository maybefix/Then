package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/proofread"
)

type tauriMigrationState struct {
	open             bool
	phase            string // "configure" or "result"
	sourcePath       string
	preview          tauriMigrationPreview
	selection        tauriMigrationSelection
	err              string
	result           *tauriMigrationResult
	returnToSettings bool
	openedFromSetup  bool
}

func (a *application) openTauriMigration(fromSettings bool) {
	if fromSettings {
		a.settingsOpen = false
	}
	path := a.resolveTauriStatePath()
	a.tauriMigration = tauriMigrationState{
		open:             true,
		phase:            "configure",
		sourcePath:       path,
		returnToSettings: fromSettings,
		openedFromSetup:  a.setup != nil,
	}
	a.reloadTauriMigrationPreview(path)
}

func (a *application) reloadTauriMigrationPreview(path string) {
	m := &a.tauriMigration
	m.sourcePath = path
	m.err = ""
	preview, err := inspectTauriState(path, a.fonts)
	if err != nil {
		m.preview = preview
		m.selection = tauriMigrationSelection{}
		m.err = err.Error()
		return
	}
	m.preview = preview
	m.selection = preview.defaultSelection()
}

func (a *application) pickTauriMigrationFile() {
	if a.busy || a.showOpenDialog == nil {
		return
	}
	a.busy = true
	defaultPath := a.tauriMigration.sourcePath
	if defaultPath != "" {
		defaultPath = filepath.Dir(defaultPath)
	}
	go func() {
		paths, err := a.showOpenDialog(mygo.OpenDialogOptions{
			Parent:      a.window,
			Title:       "Tauri 版 Then の app-state.json を選ぶ",
			DefaultPath: defaultPath,
			Filters: []mygo.FileFilter{
				{Name: "JSON ファイル", Extensions: []string{"json"}},
				{Name: "すべてのファイル", Extensions: []string{"*"}},
			},
		})
		a.postFileResult(func() {
			a.busy = false
			if err != nil {
				a.tauriMigration.err = "ファイルを選べませんでした: " + err.Error()
				return
			}
			if len(paths) > 0 && strings.TrimSpace(paths[0]) != "" {
				a.reloadTauriMigrationPreview(paths[0])
			}
		})
	}()
}

func (a *application) executeTauriMigration() {
	m := &a.tauriMigration
	if !m.open || m.phase != "configure" || !m.preview.Exists || !m.selection.anySelected(m.preview) {
		return
	}
	now := a.now()
	backupPath, hadExisting, prevBytes, backupErr := createGoStateBackup(a.statePath, now)
	if backupErr != nil {
		m.err = "取り込み前の設定をバックアップできませんでした: " + backupErr.Error()
		return
	}

	prevTheme := a.theme
	prevUIFont := a.uiFont
	prevStartEditor := a.startPageEditorFont
	prevUIScale := a.uiFontScale
	prevFullscreen := a.focusNativeFullscreen
	prevShowPath := a.showPath
	prevSettings := a.settings
	prevProofread := a.proofread.settings
	prevGlobalTerms := slices.Clone(a.proofread.globalTerms)

	stateDir := ""
	if a.statePath != "" {
		stateDir = filepath.Dir(a.statePath)
	}
	updated, res, err := mergeTauriState(a.state, m.preview, m.selection, stateDir, now)
	if err != nil {
		m.err = err.Error()
		return
	}

	res.BackupPath = backupPath
	res.HadExistingState = hadExisting
	res.PreviousStateBytes = prevBytes
	res.PreviousTheme = prevTheme
	res.PreviousUIFont = prevUIFont
	res.PreviousStartEditor = prevStartEditor
	res.PreviousUIScale = prevUIScale
	res.PreviousFullscreen = prevFullscreen
	res.PreviousShowPath = prevShowPath
	res.PreviousSettings = prevSettings
	res.PreviousProofread = prevProofread
	res.PreviousGlobalTerms = prevGlobalTerms

	a.state = updated
	a.saveState()
	if res.SettingsImported {
		a.applyMigratedSettings()
	} else {
		a.session.signature = ""
	}
	if res.ProofreadImported {
		a.proofread.globalTerms = proofread.NormalizeTerms(a.state.ProofreadTerms, proofread.TermScopeGlobal)
		a.proofread.invalidateProofreadScan()
	}
	if a.portal != nil && res.HistoryImported {
		a.portal.alert = nil
	}

	m.err = ""
	m.result = &res
	m.phase = "result"
}

func (a *application) rollbackTauriMigration() {
	m := &a.tauriMigration
	res := m.result
	if res == nil || res.RolledBack {
		return
	}
	a.state = cloneAppState(res.PreviousState)
	if a.statePath != "" {
		if res.HadExistingState {
			if err := writeReplacing(a.statePath, res.PreviousStateBytes); err != nil {
				m.err = "取り込み前の設定ファイルを戻せませんでした: " + err.Error()
				return
			}
		} else {
			_ = os.Remove(a.statePath)
		}
	}
	for _, tplPath := range res.CopiedTemplatePaths {
		_ = os.Remove(tplPath)
	}

	a.theme = res.PreviousTheme
	a.uiFont = res.PreviousUIFont
	a.startPageEditorFont = res.PreviousStartEditor
	a.uiFontScale = res.PreviousUIScale
	a.focusNativeFullscreen = res.PreviousFullscreen
	a.showPath = res.PreviousShowPath
	a.settings = res.PreviousSettings
	a.proofread.settings = res.PreviousProofread
	a.proofread.globalTerms = slices.Clone(res.PreviousGlobalTerms)
	a.proofread.invalidateProofreadScan()
	a.session.signature = ""

	res.RolledBack = true
	m.err = ""
	a.showToast("取り込み前の状態に戻しました")
}

func (a *application) closeTauriMigration() {
	m := &a.tauriMigration
	returnToSettings := m.returnToSettings
	if m.phase == "result" && m.result != nil && !m.result.RolledBack && m.result.HistoryImported && a.setup != nil && a.hasKnownLibrary() {
		a.setup = nil
		a.setupDismissed = true
	}
	m.open = false
	if returnToSettings && !a.portalOpen() {
		a.settingsOpen = true
		return
	}
	if !a.portalOpen() {
		a.focusManuscript()
	}
}

func (a *application) tauriMigrationDialog(c *ui.Context) {
	m := &a.tauriMigration
	if !m.open {
		return
	}
	t := c.Theme()
	p := portalColors(c)
	width, height := c.Size()
	panelW := min(float32(580), max(float32(300), width-32))
	panelH := min(float32(600), max(float32(300), height-32))

	ui.DialogBase(c.Key("tauri migration dialog"), &m.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.40))
		modalRadius := min(float32(14), max(a.palette.def.radiusCard, 8))
		panel.Label("Tauri 版 Then からの引き継ぎ").Width(panelW).MaxHeight(panelH).
			Background(t.Background).Border(1, t.Border).Radius(modalRadius).Clip()
		applyThemeShadow(panel, a.palette.def.shadowModal)

		// Header
		ui.Row(c).FillWidth().Height(52).Shrink(0).AlignItems(ui.Center).Padding(0, 16).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, "Tauri 版 Then からの引き継ぎ").Role(ui.RoleHeading).FontSize(17).FontWeight(650).Grow(1)
			if chromeButton(c, "×", "引き継ぎ画面を閉じる", 30, 30, false).Clicked() {
				a.closeTauriMigration()
			}
		})

		// Body
		ui.Scroll(c.Key("tauri migration scroll")).Shrink(1).MinHeight(0).FillWidth().ScrollbarAxes(false, true).Children(func() {
			ui.Column(c).FillWidth().Padding(16, 18).Gap(12).Children(func() {
				if m.phase == "result" && m.result != nil {
					a.tauriMigrationResultView(c, p, m.result)
				} else {
					a.tauriMigrationConfigureView(c, p)
				}
			})
		})

		// Footer
		ui.Row(c).Height(54).FillWidth().Shrink(0).Gap(8).Justify(ui.End).AlignItems(ui.Center).Padding(0, 16).
			BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
			if m.phase == "result" && m.result != nil {
				if !m.result.RolledBack {
					if setupButton(c, p, "取り込み前の状態に戻す", a.busy, false).Clicked() {
						a.rollbackTauriMigration()
					}
				}
				if setupButton(c, p, "閉じる", false, true).AutoFocus().Clicked() {
					a.closeTauriMigration()
				}
				return
			}
			if setupButton(c, p, "キャンセル", false, false).Clicked() {
				a.closeTauriMigration()
			}
			canImport := m.preview.Exists && m.err == "" && m.selection.anySelected(m.preview) && !a.busy
			if setupButton(c, p, "選んだ項目を引き継ぐ", !canImport, true).Clicked() {
				a.executeTauriMigration()
			}
		})
	})

	// Closed via Esc or backdrop click.
	if !m.open {
		m.open = true
		a.closeTauriMigration()
	}
}

func accentBanner(c *ui.Context, accent ui.Color, body func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Radius(6).Background(t.Surface).Border(1, t.Border).Clip().Children(func() {
		ui.Box(c).Width(3).FillHeight().Shrink(0).Background(accent)
		ui.Column(c).Grow(1).MinWidth(0).Padding(10, 12).Gap(4).Children(body)
	})
}

func (a *application) tauriMigrationConfigureView(c *ui.Context, p portalPalette) {
	m := &a.tauriMigration
	t := c.Theme()

	// Read-only guarantee banner
	accentBanner(c, t.Accent, func() {
		ui.Text(c, "Tauri 版のファイルは書き換えません").FontSize(13).FontWeight(650)
		ui.Text(c, "選んだ項目だけをこのアプリの設定へコピーします。取り込み前に現在の設定を自動バックアップするため、あとから元に戻せます。").
			FontSize(12).LineHeight(1.55).TextColor(t.TextMuted)
	})

	// Source file selector
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "読み込み元の設定ファイル").FontSize(12).FontWeight(600).Grow(1)
			badgeText, badgeColor := "未検出", t.Warning
			switch {
			case m.err != "":
				badgeText, badgeColor = "読込エラー", t.Danger
			case m.preview.Exists:
				badgeText, badgeColor = "検出済み", t.Success
			}
			ui.Text(c, badgeText).FontSize(11).FontWeight(600).TextColor(badgeColor).
				Padding(2, 8).Radius(999).Border(1, badgeColor.Alpha(.45)).Shrink(0)
		})
		displayPath := cmpOr(m.sourcePath, "既定の保存先が見つかりません")
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, displayPath).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(displayPath).
				Grow(1).MinWidth(0).Padding(7, 10).Radius(6).Border(1, t.Border).Background(t.Surface).
				Label("読み込み元 " + displayPath)
			if setupButton(c, p, "別のファイル…", a.busy, false).Clicked() {
				a.pickTauriMigrationFile()
			}
			if setupButton(c, p, "再読込", a.busy || m.sourcePath == "", false).Clicked() {
				a.reloadTauriMigrationPreview(m.sourcePath)
			}
		})
	})

	if m.err != "" {
		ui.Text(c, m.err).FontSize(12).LineHeight(1.55).TextColor(t.Danger).Role(ui.RoleAlert)
		return
	}

	if !m.preview.Exists {
		ui.Column(c).FillWidth().Padding(12).Gap(6).Radius(6).Background(t.Surface).Border(1, t.Border).Children(func() {
			ui.Text(c, "Tauri 版 Then の設定ファイルが見つかりませんでした。").FontSize(13).FontWeight(600)
			ui.Text(c, "通常の保存先（Windows は %AppData%\\local.then\\app-state.json）にファイルがない場合は、「別のファイル…」から app-state.json を直接指定してください。").
				FontSize(12).LineHeight(1.55).TextColor(t.TextMuted)
		})
		return
	}

	// Category checkboxes
	ui.Text(c, "引き継ぐ項目を選択").FontSize(13).FontWeight(650)

	categoryCard := func(key string, checked *bool, enabled bool, title, summary, detail string) {
		card := ui.Column(c.Key(key)).FillWidth().Padding(10, 12).Gap(4).Radius(6).
			Background(t.Surface).Border(1, t.Border)
		if !enabled {
			card.Opacity(.55)
		}
		card.Children(func() {
			ui.Checkbox(c, checked, title).Disabled(!enabled)
			ui.Text(c, summary).FontSize(12).FontWeight(600).TextColor(t.Text).Padding(0, 0, 0, 26)
			if detail != "" {
				ui.Text(c, detail).FontSize(11).LineHeight(1.5).TextColor(t.TextMuted).Padding(0, 0, 0, 26)
			}
		})
	}

	// 1. Recent workspaces & last opened
	histSummary := "引き継げる履歴がありません"
	histDetail := "最近開いたライブラリ・作品一覧と、前回開いていた作品をコピーします。"
	if m.preview.hasHistory() {
		parts := []string{fmt.Sprintf("最近開いた作品・ライブラリ %d件", len(m.preview.History.RecentWorkspaces))}
		if m.preview.History.LastWorkspaceName != "" {
			parts = append(parts, "前回: "+m.preview.History.LastWorkspaceName)
		}
		if m.preview.History.MissingCount > 0 {
			parts = append(parts, fmt.Sprintf("未検出 %d件", m.preview.History.MissingCount))
		}
		histSummary = strings.Join(parts, " · ")
	}
	categoryCard("mig history", &m.selection.History, m.preview.hasHistory(),
		"最近開いた作品・ライブラリ", histSummary, histDetail)

	// 2. Settings (theme, fonts, body, manuscript, writing support, file/startup, canvas, proofread rules)
	setSummary := "引き継げる設定がありません"
	setDetail := "テーマ、本文・UIフォント、文字サイズ、行間、縦書き／横書き、原稿用紙、執筆サポート、起動設定、校正ルールをコピーします（対応する項目のみ）。"
	if m.preview.hasSettings() {
		var parts []string
		if m.preview.Settings.ThemeLabel != "" {
			parts = append(parts, "テーマ: "+m.preview.Settings.ThemeLabel)
		}
		if m.preview.Settings.HasWritingMode {
			if m.preview.Settings.WritingMode == writingHorizontal {
				parts = append(parts, "横書き")
			} else {
				parts = append(parts, "縦書き")
			}
		}
		if m.preview.Settings.EditorFont != "" {
			parts = append(parts, m.preview.Settings.EditorFont)
		}
		if m.preview.Settings.HasFontSize {
			parts = append(parts, fmt.Sprintf("%.0fpx", m.preview.Settings.FontSize))
		}
		parts = append(parts, fmt.Sprintf("計 %d項目", m.preview.Settings.ItemCount))
		setSummary = strings.Join(parts, " · ")
	}
	categoryCard("mig settings", &m.selection.Settings, m.preview.hasSettings(),
		"フォント・テーマ・エディタ設定", setSummary, setDetail)

	// 3. Open tabs, cursor positions, tree collapse state
	sesSummary := "引き継げるタブ・カーソル位置がありません"
	sesDetail := "作品ごとのタブ順・スクロール位置、原稿ごとのカーソル位置、ツリーのフォルダー・見出し開閉状態をコピーします。"
	if m.preview.hasSession() {
		var parts []string
		if m.preview.Session.TabCount > 0 {
			parts = append(parts, fmt.Sprintf("タブ %d枚（%d作品）", m.preview.Session.TabCount, m.preview.Session.WorkspaceCount))
		}
		if m.preview.Session.CursorCount > 0 {
			parts = append(parts, fmt.Sprintf("カーソル位置 %d件", m.preview.Session.CursorCount))
		}
		if m.preview.Session.CollapsedCount > 0 {
			parts = append(parts, fmt.Sprintf("ツリー開閉 %d件", m.preview.Session.CollapsedCount))
		}
		sesSummary = strings.Join(parts, " · ")
	}
	categoryCard("mig session", &m.selection.Session, m.preview.hasSession(),
		"前回開いていたタブ・カーソル位置・ツリー開閉", sesSummary, sesDetail)

	// 4. Global proofreading dictionary
	dictSummary := "共通の校正辞書は空です"
	dictDetail := "既存の共通辞書と統合します（同じ表記は上書きせず最新の項目に合わせます）。"
	if m.preview.hasProofreadTerms() {
		dictSummary = fmt.Sprintf("共通辞書 %d件", len(m.preview.ProofreadTerms))
	}
	categoryCard("mig proofread", &m.selection.ProofreadTerms, m.preview.hasProofreadTerms(),
		"共通の校正辞書", dictSummary, dictDetail)

	// 5. Profile templates (only active if sibling templates/ has .txt/.md files)
	tplSummary := "共通テンプレートはありません"
	tplDetail := "同名のテンプレートがすでにある場合は上書きせずスキップします。"
	if m.preview.hasTemplates() {
		tplSummary = fmt.Sprintf("共通テンプレート %d件", len(m.preview.Templates))
	}
	categoryCard("mig templates", &m.selection.Templates, m.preview.hasTemplates(),
		"共通テンプレート", tplSummary, tplDetail)

	// Warnings if any
	if len(m.preview.Warnings) > 0 {
		accentBanner(c, t.Warning, func() {
			ui.Text(c, "確認事項").FontSize(12).FontWeight(650)
			for _, w := range m.preview.Warnings {
				ui.Text(c, "・"+w).FontSize(11).LineHeight(1.5).TextColor(t.TextMuted)
			}
		})
	}

	// Scope note
	ui.Text(c, "※ 浮動パネルの配置は Tauri 版の WebView2 プロファイル内に保存されるため引き継ぎ対象外です。各作品フォルダー内の原稿・チェックポイント・キャンバス・Ticket データ（.then）は両版で共通のため、コピーせずそのまま開けます。").
		FontSize(11).LineHeight(1.55).TextColor(t.TextMuted)
}

func (a *application) tauriMigrationResultView(c *ui.Context, p portalPalette, res *tauriMigrationResult) {
	t := c.Theme()

	if res.RolledBack {
		accentBanner(c, t.Accent, func() {
			ui.Text(c, "取り込み前の状態に戻しました").FontSize(14).FontWeight(650).Role(ui.RoleStatus)
			ui.Text(c, "設定とテンプレートは引き継ぎ前の状態に復元されています。Tauri 版のファイルも変更されていません。").
				FontSize(12).LineHeight(1.55).TextColor(t.TextMuted)
		})
		return
	}

	accentBanner(c, t.Success, func() {
		ui.Text(c, "Tauri 版からの引き継ぎが完了しました").FontSize(14).FontWeight(650).Role(ui.RoleStatus)
		ui.Text(c, "Tauri 版のファイルは書き換えていません。引き継いだ設定はすでに反映されています。").
			FontSize(12).LineHeight(1.55).TextColor(t.TextMuted)
	})

	// Itemized summary
	ui.Column(c).FillWidth().Padding(12).Gap(8).Radius(6).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, "引き継ぎ結果").FontSize(13).FontWeight(650)
		addRow := func(label, value string) {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(600).Width(168).Shrink(0)
				ui.Text(c, value).FontSize(12).LineHeight(1.45).TextColor(t.TextMuted).Grow(1).MinWidth(0)
			})
		}
		if res.HistoryImported {
			msg := fmt.Sprintf("%d件を追加・%d件を更新（合計 %d件）", res.WorkspacesAdded, res.WorkspacesUpdated, res.TotalWorkspaces)
			if res.LastWorkspaceSet != "" {
				msg += "／前回の作品: " + res.LastWorkspaceSet
			}
			addRow("最近開いた作品・ライブラリ", msg)
		}
		if res.SettingsImported {
			msg := fmt.Sprintf("%d項目を反映しました", res.SettingsCopied)
			if res.AppliedThemeLabel != "" {
				msg += "（テーマ: " + res.AppliedThemeLabel + "）"
			}
			addRow("フォント・テーマ・設定", msg)
		}
		if res.SessionImported {
			addRow("タブ・カーソル・ツリー開閉",
				fmt.Sprintf("タブ %d枚（%d作品）、カーソル位置 %d件、ツリー開閉 %d件を反映",
					res.TabsImported, res.TabWorkspacesImported, res.CursorsImported, res.CollapsedImported))
		}
		if res.ProofreadImported {
			addRow("共通の校正辞書",
				fmt.Sprintf("%d件を追加、%d件を更新（重複スキップ %d件）",
					res.TermsAdded, res.TermsUpdated, res.TermsSkipped))
		}
		if res.TemplatesImported {
			addRow("共通テンプレート",
				fmt.Sprintf("%d件をコピー（既存と同名のためスキップ %d件）",
					res.TemplatesCopied, res.TemplatesSkipped))
		}
	})

	if len(res.Warnings) > 0 {
		accentBanner(c, t.Warning, func() {
			ui.Text(c, "注意事項").FontSize(12).FontWeight(650)
			for _, w := range res.Warnings {
				ui.Text(c, "・"+w).FontSize(11).LineHeight(1.5).TextColor(t.TextMuted)
			}
		})
	}

	if a.tauriMigration.err != "" {
		ui.Text(c, a.tauriMigration.err).FontSize(12).TextColor(t.Danger).Role(ui.RoleAlert)
	}

	// Backup / recovery guidance
	ui.Column(c).FillWidth().Padding(10, 12).Gap(4).Radius(6).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Text(c, "復旧経路（バックアップ）").FontSize(12).FontWeight(650)
		if res.BackupPath != "" {
			ui.Text(c, "取り込み前の設定を自動保存しました。戻したい場合は下の「取り込み前の状態に戻す」を押すか、次のファイルを app-state.json に戻してください。").
				FontSize(11).LineHeight(1.5).TextColor(t.TextMuted)
			ui.Text(c, res.BackupPath).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(res.BackupPath)
		} else {
			ui.Text(c, "初回起動のため取り込み前の設定ファイルはありませんでした。やり直したい場合は下の「取り込み前の状態に戻す」を押してください。").
				FontSize(11).LineHeight(1.5).TextColor(t.TextMuted)
		}
		if res.SessionImported {
			ui.Text(c, "※ 引き継いだタブとカーソル位置は、各作品を次に開いたときに復元されます。").
				FontSize(11).LineHeight(1.5).TextColor(t.TextMuted)
		}
	})
}
