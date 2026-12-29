package main

import (
	"fmt"
	"slices"
	"strings"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
	"thennative/internal/notation"
)

const insertTableLabel = "表を挿入"

const maxRecentPaletteCommands = 4

type tablePaletteState struct {
	entered        motionTime
	open, insert   bool
	textTemplates  bool
	hasEditor      bool
	templateTarget textTemplateTarget
	tab            *manuscriptTab
	text           ui.TextSnapshot
	query          string
	selected       int
	columns, rows  string
	listScroll     *ui.ScrollState
}

func (a *application) inEditorSurface() bool {
	return a.currentEditingTab() != nil &&
		a.checkpoints.studio == nil &&
		a.exportStudio == nil &&
		!a.home.canvas &&
		!a.corkboard.open &&
		!a.plugins.screenOpen
}

func (a *application) openTablePalette() {
	if a.portalOpen() {
		return
	}
	tab := a.currentEditingTab()
	if tab != nil && tab.editor.Composing() {
		return
	}
	hasEditor := tab != nil && a.inEditorSurface()
	var text ui.TextSnapshot
	var target textTemplateTarget
	if hasEditor {
		text = tab.editor.Text()
		target = captureTextTemplateTarget(tab)
	}
	a.tablePalette = tablePaletteState{
		entered:        a.motionStart(),
		open:           true,
		hasEditor:      hasEditor,
		tab:            tab,
		text:           text,
		templateTarget: target,
		columns:        "3列",
		rows:           "3行",
		listScroll:     ui.NewScrollState(),
	}
	a.bumpModals()
}

func (a *application) recordRecentCommand(id string) {
	if id == "" {
		return
	}
	next := make([]string, 0, maxRecentPaletteCommands)
	next = append(next, id)
	for _, existing := range a.recentCommands {
		if existing != id && len(next) < maxRecentPaletteCommands {
			next = append(next, existing)
		}
	}
	a.recentCommands = next
}

func (a *application) openPanelFromPalette(panel *panelWindow) {
	if panel.status == panelOpen {
		a.hidePanel(panel, panelClosed)
		return
	}
	if a.focusMode {
		a.focusMode = false
	}
	if a.checkpoints.studio != nil || a.exportStudio != nil || a.plugins.screenOpen {
		a.switchToWriteMode()
	}
	a.openPanel(panel)
}

type paletteCommand struct {
	id, section            string
	label, hint, alignment string
	subtitle, searchText   string
	run                    func(*editor.Editor)
	app                    func()
	stay                   bool // an app command that leaves the body in front
	reason                 string
	searchOnly             bool // shown only when the user enters a query
	searchOnlyWhenDisabled bool // hidden in default list while disabled; shown when searching
}

func (a *application) buildPaletteCommands(s *tablePaletteState) []paletteCommand {
	if s.textTemplates {
		root, target := a.textTemplates.root, s.templateTarget
		entries := textTemplateOrderedEntries(a.textTemplates.data)
		all := make([]paletteCommand, 0, len(entries))
		for _, entry := range entries {
			entry := entry
			all = append(all, paletteCommand{
				id:         "template:" + entry.ID,
				section:    "文章テンプレート",
				label:      entry.Title,
				subtitle:   textTemplateSnippet(entry.Body),
				searchText: entry.Body + " " + textTemplateFolderLabel(entry.Folder),
				hint:       textTemplateFolderLabel(entry.Folder),
				app: func() {
					a.insertTextTemplate(root, target, entry)
				},
			})
		}
		return all
	}

	var all []paletteCommand
	add := func(cmd paletteCommand) {
		all = append(all, cmd)
	}

	projectReason := ""
	if a.project == nil {
		projectReason = "プロジェクトを開いてください"
	}

	hasEditor := s.hasEditor && s.tab != nil
	isNote := hasEditor && a.isNoteTab(s.tab)

	// 1. Context-specific commands at caret (table alignment / footnote actions)
	var tableAlignCommands []paletteCommand
	if hasEditor {
		column, inTable := s.tab.editor.TableColumn()
		tableReason := ""
		tableHint := "列の配置"
		if !inTable {
			tableReason = "表のセルにカーソルを置いてください"
		} else {
			tableHint = fmt.Sprintf("%d列目", column)
		}
		sec := "書式・挿入"
		if inTable {
			sec = "この位置の操作"
		}
		tableAlignCommands = []paletteCommand{
			{id: "table.align.start", section: sec, label: "表：この列を開始揃え（横書き：左／縦書き：上）", hint: tableHint, alignment: "start", reason: tableReason, searchText: "table align left top 表 揃え 左 上", searchOnlyWhenDisabled: true},
			{id: "table.align.center", section: sec, label: "表：この列を中央揃え", hint: tableHint, alignment: "center", reason: tableReason, searchText: "table align center 表 中央 揃え", searchOnlyWhenDisabled: true},
			{id: "table.align.end", section: sec, label: "表：この列を終了揃え（横書き：右／縦書き：下）", hint: tableHint, alignment: "end", reason: tableReason, searchText: "table align right bottom 表 揃え 右 下", searchOnlyWhenDisabled: true},
		}
		if inTable {
			for _, cmd := range tableAlignCommands {
				add(cmd)
			}
		}
		if fnID, isDef, ok := s.tab.editor.FootnoteAtCaret(); ok {
			id := fnID
			if isDef {
				add(paletteCommand{id: "footnote.jump.ref", section: "この位置の操作", label: "脚注の参照位置へ移動", hint: "[^" + id + "]", searchText: "footnote jump 脚注 移動", run: func(e *editor.Editor) { e.JumpToFootnoteReference(id) }})
			} else {
				add(paletteCommand{id: "footnote.jump.def", section: "この位置の操作", label: "対応する脚注へ移動", hint: "[^" + id + "]", searchText: "footnote jump 脚注 移動", run: func(e *editor.Editor) { e.JumpToFootnote(id) }})
			}
			add(paletteCommand{id: "footnote.delete", section: "この位置の操作", label: "この脚注を削除", hint: "[^" + id + "]", searchText: "footnote delete 脚注 削除", run: func(e *editor.Editor) { e.DeleteFootnote(id) }})
		}
	}

	// 2. Screen mode switcher (available from every screen)
	isWriteScreen := a.checkpoints.studio == nil && a.exportStudio == nil && !a.home.canvas && !a.corkboard.open && !a.continuous.open && !a.plugins.screenOpen
	modeHint := func(active bool, fallback string) string {
		if active {
			if fallback != "" {
				return "表示中 · " + fallback
			}
			return "表示中"
		}
		return fallback
	}
	add(paletteCommand{
		id: "screen.write", section: "画面を切り替え",
		label:      "本文を開く",
		hint:       modeHint(isWriteScreen, "画面モード"),
		searchText: "write editor manuscript 本文 執筆 画面 切替 切り替え 戻る",
		app:        a.switchToWriteMode,
	})
	add(paletteCommand{
		id: "screen.continuous", section: "画面を切り替え",
		label:      "連続編集を開く",
		hint:       modeHint(a.continuous.open, "フォルダー内の原稿を連続表示"),
		searchText: "continuous 連続編集 画面 切替 切り替え",
		app:        a.switchToContinuousMode,
		reason:     projectReason,
	})
	add(paletteCommand{
		id: "screen.corkboard", section: "画面を切り替え",
		label:      "コルクボードを開く",
		hint:       modeHint(a.corkboard.open && a.corkboard.headingPath == "", "カード一覧"),
		searchText: "corkboard コルクボード カード 構成 画面 切替 切り替え",
		app: func() {
			a.corkboard.headingPath = ""
			a.switchToCorkboardMode()
		},
		reason: projectReason,
	})
	sectionReason := projectReason
	if sectionReason == "" {
		if _, p := a.sectionBoardTarget(); p == "" {
			sectionReason = "フォルダー内に原稿がありません"
		}
	}
	add(paletteCommand{
		id: "screen.sections", section: "画面を切り替え",
		label:      "セクションボードを開く",
		hint:       modeHint(a.corkboard.open && a.corkboard.headingPath != "", "見出しごとのカード一覧"),
		searchText: "section board corkboard heading outline セクションボード コルクボード 見出し カード 構成 画面 切替 切り替え",
		app:        a.switchToSectionBoardMode,
		reason:     sectionReason,
	})
	add(paletteCommand{
		id: "screen.canvas", section: "画面を切り替え",
		label:      "キャンバスを開く",
		hint:       modeHint(a.home.canvas, "Ctrl+Alt+B"),
		searchText: "canvas idea board キャンバス アイデアボード 画面 切替 切り替え",
		app:        a.switchToCanvasMode,
		reason:     projectReason,
	})
	add(paletteCommand{
		id: "screen.export", section: "画面を切り替え",
		label:      "エクスポートを開く",
		hint:       modeHint(a.exportStudio != nil, "PDF・Word・テキスト"),
		searchText: "export pdf docx vivliostyle エクスポート 書き出し 出力 画面 切替 切り替え",
		app:        a.switchToExportMode,
	})
	add(paletteCommand{
		id: "screen.checkpoint", section: "画面を切り替え",
		label:      "チェックポイントを開く",
		hint:       modeHint(a.checkpoints.studio != nil, "履歴・比較"),
		searchText: "checkpoint history チェックポイント 履歴 保存点 画面 切替 切り替え",
		app:        a.switchToCheckpointMode,
		reason:     projectReason,
	})
	for _, rs := range a.plugins.screens {
		screen := rs.screen
		if a.pluginIconForManifest(screen.PluginID, screen.Icon) == nil {
			continue
		}
		screenKey := screen.PluginID + ":" + screen.ID
		active := a.plugins.screenOpen && a.plugins.activeScreenKey == screenKey
		add(paletteCommand{
			id: "screen.plugin." + screenKey, section: "画面を切り替え",
			label:      screen.Title + "を開く",
			hint:       modeHint(active, "プラグイン画面"),
			searchText: "plugin screen プラグイン 画面 切替 切り替え " + screen.Title + " " + screen.PluginID,
			app:        func() { a.switchToPluginScreenMode(screenKey) },
		})
	}

	// 3. Panels (open / close + collapse / restore all)
	panelAliases := map[*panelWindow]struct {
		id, hint, keywords string
	}{
		&a.panels.outline:       {"panel.outline", "Ctrl+Shift+O", "outline tree files ファイル ツリー 見出し アウトライン パネル"},
		&a.panels.search:        {"panel.search", "作品検索・置換", "search find replace 検索 置換 パネル"},
		&a.panels.scene:         {"panel.scene", "場面メモ", "scene この場面 場面 シーン パネル"},
		&a.panels.connections:   {"panel.connections", "リンク・参照", "connections links backlinks つながり リンク パネル"},
		&a.panels.ideas:         {"panel.ideas", "アイデアメモ", "ideas memo アイデア メモ パネル"},
		&a.panels.proofread:     {"panel.proofread", "表記揺れ・辞書", "proofread lint 校正 辞書 チェック パネル"},
		&a.panels.properties:    {"panel.properties", "メタデータ", "properties metadata プロパティ メタデータ パネル"},
		&a.panels.textTemplates: {"panel.textTemplates", "定型文", "template snippet 文章テンプレート 定型文 パネル"},
	}
	for _, item := range a.panelItems() {
		panel := item.panel
		meta, known := panelAliases[panel]
		id := meta.id
		hint := meta.hint
		keywords := meta.keywords
		if !known {
			id = "panel.custom." + item.title
			hint = "プラグインパネル"
			keywords = "plugin panel プラグイン パネル " + item.title
		}
		label := item.title + "パネルを開く"
		if panel.status == panelOpen {
			label = item.title + "パネルを閉じる"
			if hint != "" {
				hint = "表示中 · " + hint
			} else {
				hint = "表示中"
			}
		} else if panel.status == panelMinimized {
			if hint != "" {
				hint = "最小化中 · " + hint
			} else {
				hint = "最小化中"
			}
		}
		add(paletteCommand{
			id:         id,
			section:    "パネル",
			label:      label,
			hint:       hint,
			searchText: keywords + " " + item.title + " 開く 閉じる 切替",
			app:        func() { a.openPanelFromPalette(panel) },
			stay:       true,
		})
	}
	if anyOpen, canRestore := a.panelToggleAllState(); anyOpen || canRestore {
		label := "パネルを一括最小化"
		if canRestore {
			label = "パネルを一括復元"
		}
		add(paletteCommand{
			id:         "panel.toggleAll",
			section:    "パネル",
			label:      label,
			hint:       "パネル表示",
			searchText: "panel minimize restore collapse パネル 一括 最小化 復元 隠す",
			app:        a.toggleAllPanels,
			stay:       true,
		})
	}

	// 4. Display & Settings (bidirectional integration with Settings UI)
	if !isNote {
		dirLabel := "横書きに切り替え"
		dirHint := "現在：縦書き"
		if a.settings.horizontal {
			dirLabel = "縦書きに切り替え"
			dirHint = "現在：横書き"
		}
		add(paletteCommand{
			id: "display.direction", section: "表示・設定",
			label:      dirLabel,
			hint:       dirHint,
			searchText: "vertical horizontal writing mode 縦書き 横書き 本文方向 書字方向 切替",
			app: func() {
				a.settings.horizontal = !a.settings.horizontal
				a.applyAllEditorSettings()
				a.storeWritingSettings()
				a.bumpApp()
			},
			stay: true,
		})
	}
	if a.inWriteMode() {
		focusLabel := "集中表示にする"
		focusHint := "フルスクリーン"
		if a.focusMode {
			focusLabel = "集中表示を終了する"
			focusHint = "Esc"
		}
		add(paletteCommand{
			id: "display.focus", section: "表示・設定",
			label:      focusLabel,
			hint:       focusHint,
			searchText: "focus fullscreen zen 集中表示 フルスクリーン 全画面",
			app:        a.toggleFocusMode,
		})
	}
	if !isNote {
		current := a.settings.display()
		for _, d := range editingDisplays {
			d := d
			detail := d.detail(a.settings)
			if current == d {
				detail = "使用中 · " + detail
			}
			add(paletteCommand{
				id:         "display.mode." + d.name,
				section:    "表示・設定",
				label:      "本文表示：" + d.name,
				subtitle:   d.description,
				hint:       detail,
				searchText: "本文表示 編集表示 表示形式 レイアウト " + d.keywords + " " + d.description,
				stay:       true,
				app:        func() { a.switchEditingDisplay(d) },
			})
		}
	}

	toggleSetting := func(id, onLabel, offLabel, hint, keywords string, current bool, apply func()) {
		label := onLabel
		if current {
			label = offLabel
		}
		add(paletteCommand{
			id:         id,
			section:    "表示・設定",
			label:      label,
			hint:       hint,
			searchText: keywords + " " + onLabel + " " + offLabel + " 設定 切替 トグル",
			stay:       true,
			app:        apply,
		})
	}
	toggleSetting("toggle.comments", "コメントを表示する", "コメントを非表示にする", "Ctrl+Shift+/", "comment コメント 折りたたみ", a.settings.showComments, func() {
		a.settings.showComments = !a.settings.showComments
		a.applyAllEditorSettings()
		a.storeWritingSettings()
		a.bumpApp()
	})
	toggleSetting("toggle.sidenote", "側注モードを有効にする", "側注モードを無効にする", "執筆サポート", "sidenote footnote 側注 脚注 ガター", a.settings.sidenoteMode, func() {
		a.settings.sidenoteMode = !a.settings.sidenoteMode
		a.applyAllEditorSettings()
		a.storeWritingSettings()
		a.bumpApp()
	})
	toggleSetting("toggle.typewriter", "タイプライタースクロールを有効にする", "タイプライタースクロールを無効にする", "執筆サポート", "typewriter scroll タイプライター スクロール 中央固定", a.settings.typewriter, func() {
		a.settings.typewriter = !a.settings.typewriter
		a.applyAllEditorSettings()
		a.storeWritingSettings()
		a.bumpApp()
	})
	toggleSetting("toggle.lineNumbers", "行番号を表示する", "行番号を非表示にする", "執筆サポート", "line numbers 行番号", a.settings.numbers, func() {
		a.settings.numbers = !a.settings.numbers
		a.applyAllEditorSettings()
		a.storeWritingSettings()
		a.bumpApp()
	})
	toggleSetting("toggle.breakMarks", "改行記号を表示する", "改行記号を非表示にする", "執筆サポート", "line break marks 改行記号 段落", a.settings.breakMarks, func() {
		a.settings.breakMarks = !a.settings.breakMarks
		a.applyAllEditorSettings()
		a.storeWritingSettings()
		a.bumpApp()
	})
	toggleSetting("toggle.lineRules", "行罫線を表示する", "行罫線を非表示にする", "執筆サポート", "line rules 行罫線 罫線", a.settings.lineRules, func() {
		a.settings.lineRules = !a.settings.lineRules
		a.applyAllEditorSettings()
		a.storeWritingSettings()
		a.bumpApp()
	})
	toggleSetting("toggle.quotes", "「」内を色分けする", "「」内の色分けを解除する", "執筆サポート", "quotes dialogue 会話文 鉤括弧 色分け", a.settings.colorizeQuotes, func() {
		a.settings.colorizeQuotes = !a.settings.colorizeQuotes
		a.applyAllEditorSettings()
		a.storeWritingSettings()
		a.bumpApp()
	})

	add(paletteCommand{
		id: "app.theme", section: "表示・設定",
		label:      "テーマを選ぶ…",
		hint:       "テーマギャラリー",
		searchText: "theme gallery appearance dark light テーマ 外観 配色 ギャラリー",
		app:        func() { a.openThemePicker(false) },
	})
	add(paletteCommand{
		id: "app.settings", section: "表示・設定",
		label:      "設定を開く",
		hint:       "アプリ・執筆設定",
		searchText: "settings preferences options 設定 環境設定",
		app:        a.openSettings,
	})
	add(paletteCommand{
		id: "settings.bodyDisplay", section: "表示・設定",
		label:      "本文表示の設定を開く",
		subtitle:   "本文方向・文字サイズ・字詰め・用紙サイズを調整します。",
		hint:       "設定：本文表示",
		searchText: "本文表示 編集表示 表示形式 レイアウト 本文方向 文字サイズ 字詰め 用紙サイズ 余白 段間 原稿用紙 設定",
		app:        func() { a.openSettingsTab(settingsTabBodyDisplay) },
	})
	for _, cat := range settingsCategorySpecs() {
		if cat.index == settingsTabBodyDisplay {
			continue
		}
		cat := cat
		add(paletteCommand{
			id:         "settings." + cat.id,
			section:    "表示・設定",
			label:      "設定：" + cat.label + "を開く",
			hint:       cat.group,
			searchText: "settings 設定 " + cat.label + " " + cat.keywords,
			app:        func() { a.openSettingsTab(cat.index) },
			searchOnly: true,
		})
	}

	// 5. Formatting & Insertion (editor surface only)
	if hasEditor {
		wrapReason := ""
		if !s.tab.editor.CanWrapInline() {
			wrapReason = "単一行の範囲を選択してください"
		}
		libraryReason := ""
		if a.textTemplateLibrary() == "" {
			libraryReason = textTemplateNeedsLibrary
		}
		selectionReason := libraryReason
		if selectionReason == "" && strings.TrimSpace(s.tab.editor.SelectedText()) == "" {
			selectionReason = "登録する文章を選択してください"
		}
		target := s.templateTarget

		add(paletteCommand{id: "fmt.bold", section: "書式・挿入", label: "太字", hint: "Ctrl+B", searchText: "bold strong 太字 書式", run: (*editor.Editor).ToggleBold})
		add(paletteCommand{id: "fmt.ruby", section: "書式・挿入", label: "ルビ…", hint: "[本文(rb,ルビ)]", searchText: "ruby furigana ルビ ふりがな 振り仮名", run: (*editor.Editor).RequestRuby, reason: wrapReason})
		add(paletteCommand{id: "fmt.emphasis", section: "書式・挿入", label: "圏点（傍点）", hint: "Ctrl+I", searchText: "emphasis bouten kenten 圏点 傍点", run: func(e *editor.Editor) { e.ToggleEmphasis(false) }, reason: wrapReason})
		add(paletteCommand{id: "fmt.tcy", section: "書式・挿入", label: "縦中横", hint: "[本文(tcy)]", searchText: "tcy 縦中横", run: (*editor.Editor).ToggleTcy, reason: wrapReason})
		add(paletteCommand{id: "fmt.comment", section: "書式・挿入", label: "行をコメントにする／戻す", hint: "Ctrl+/", searchText: "comment コメント", run: (*editor.Editor).ToggleLineComments})
		add(paletteCommand{id: "ins.footnote", section: "書式・挿入", label: "脚注を挿入", hint: "[^1]", searchText: "footnote 脚注 挿入", run: (*editor.Editor).InsertFootnote})
		add(paletteCommand{id: "fmt.renumberFootnotes", section: "書式・挿入", label: "脚注番号を振り直す", hint: "[^1], [^2]…", searchText: "footnote renumber 脚注 番号 振り直し", run: (*editor.Editor).RenumberFootnotes})
		add(paletteCommand{id: "ins.pageBreak", section: "書式・挿入", label: "改ページを挿入", hint: notation.PageBreakMark, searchText: "pagebreak 改ページ 挿入", run: (*editor.Editor).InsertPageBreak})
		add(paletteCommand{id: "ins.table", section: "書式・挿入", label: insertTableLabel + "…", hint: "行数・列数を指定", searchText: "table 表 挿入"})
		if len(tableAlignCommands) > 0 && tableAlignCommands[0].reason != "" {
			for _, cmd := range tableAlignCommands {
				add(cmd)
			}
		}
		add(paletteCommand{
			id: "ins.textTemplate", section: "書式・挿入",
			label:      insertTextTemplateLabel + "…",
			hint:       "定型文",
			searchText: "text template snippet 文章テンプレート 挿入 定型文",
			reason:     libraryReason,
			app: func() {
				a.loadTextTemplates()
				if a.textTemplates.err != nil {
					a.showToast(a.textTemplates.err.Error())
					a.focusManuscript()
					return
				}
				*s = tablePaletteState{open: true, textTemplates: true, hasEditor: true, templateTarget: target, tab: target.tab, text: target.text, listScroll: ui.NewScrollState()}
			},
		})
		add(paletteCommand{
			id: "fmt.saveTextTemplate", section: "書式・挿入",
			label:      saveTextTemplateLabel + "…",
			hint:       "定型文",
			searchText: "text template save 文章テンプレート 登録",
			reason:     selectionReason,
			app:        a.registerSelectedTextTemplate,
		})
		add(paletteCommand{id: "fmt.direction", section: "書式・挿入", label: "文章方向…", hint: "[(al:start|center|end)]", searchText: "align direction 文章方向 揃え 中央揃え 地付き", run: (*editor.Editor).RequestDirection})
		add(paletteCommand{id: "fmt.clearNotation", section: "書式・挿入", label: "記法をクリア", searchText: "clear notation 記法 クリア 解除", run: (*editor.Editor).ClearNotation})
		add(paletteCommand{id: "fmt.tidy", section: "書式・挿入", label: "原稿を整える…", hint: "字下げ・！？の後の空き", searchText: "tidy format 原稿を整える 整形 字下げ", run: (*editor.Editor).RequestTidy})
		for level := 1; level <= 6; level++ {
			lvl := level
			add(paletteCommand{
				id:         fmt.Sprintf("fmt.heading.%d", lvl),
				section:    "書式・挿入",
				label:      fmt.Sprintf("見出し%d", lvl),
				hint:       fmt.Sprintf("Ctrl+%d", lvl),
				searchText: fmt.Sprintf("heading h%d 見出し", lvl),
				run:        func(e *editor.Editor) { e.SetHeading(lvl) },
			})
		}
		add(paletteCommand{
			id:         "fmt.heading.0",
			section:    "書式・挿入",
			label:      "見出しを解除",
			hint:       "Ctrl+0",
			searchText: "heading clear 見出し 解除",
			run:        func(e *editor.Editor) { e.SetHeading(0) },
		})
	}

	// 6. Manuscript, File, Split & Project
	add(paletteCommand{
		id: "work.quickCheckpoint", section: "原稿・作品",
		label:      "今の状態を保存点にする",
		hint:       "Ctrl+Shift+S",
		searchText: "checkpoint savepoint 保存点 スナップショット",
		app:        a.quickCheckpoint,
		stay:       true,
		reason:     projectReason,
	})
	add(paletteCommand{
		id: "work.quickIdea", section: "原稿・作品",
		label:      "アイデアに投稿…",
		hint:       "Ctrl+Alt+I",
		searchText: "idea post memo アイデア 投稿 メモ",
		app:        a.openQuickIdea,
		reason:     projectReason,
	})
	if hasEditor {
		prevEntry, nextEntry, hasPrev, hasNext := a.adjacentManuscripts(s.tab.file.Path)
		prevReason, prevHint := "", "Alt+PageUp"
		if !hasPrev {
			prevReason = "前の原稿はありません"
		} else {
			prevHint = prevEntry.Name + " · Alt+PageUp"
		}
		nextReason, nextHint := "", "Alt+PageDown"
		if !hasNext {
			nextReason = "次の原稿はありません"
		} else {
			nextHint = nextEntry.Name + " · Alt+PageDown"
		}
		add(paletteCommand{id: "doc.find", section: "原稿・作品", label: "ファイル内を検索・置換", hint: "Ctrl+F", searchText: "find search replace ファイル内 検索 置換", app: a.openQuickFind})
		add(paletteCommand{id: "doc.prev", section: "原稿・作品", label: "前の原稿を開く", hint: prevHint, searchText: "previous manuscript 前 原稿", app: func() { a.openAdjacentManuscript(a.active, prevEntry.Path) }, reason: prevReason})
		add(paletteCommand{id: "doc.next", section: "原稿・作品", label: "次の原稿を開く", hint: nextHint, searchText: "next manuscript 次 原稿", app: func() { a.openAdjacentManuscript(a.active, nextEntry.Path) }, reason: nextReason})
		add(paletteCommand{id: "doc.sameSplit", section: "原稿・作品", label: "同じファイルを並べて表示", hint: "同一ファイル分割", searchText: "split pane 分割 並べて表示", app: func() { a.openSameFileSplit(a.active) }, stay: true})
		if a.splitActive() {
			add(paletteCommand{id: "doc.swapSplit", section: "原稿・作品", label: "左右のペインを入れ替える", hint: "分割表示", searchText: "split swap 分割 ペイン 入れ替え", app: a.swapDocumentPanes, stay: true})
			add(paletteCommand{id: "doc.closeSplit", section: "原稿・作品", label: "分割表示を解除", hint: "分割表示", searchText: "split close 分割 解除", app: a.closeDocumentSplit, stay: true})
		}
	}
	add(paletteCommand{id: "file.new", section: "原稿・作品", label: "新規ファイル", hint: "Ctrl+N", searchText: "new file document 新規 ファイル 作成", app: a.newDocument})
	add(paletteCommand{id: "file.open", section: "原稿・作品", label: "ファイルを開く…", hint: "Ctrl+O", searchText: "open file ファイル 開く", app: a.open})
	add(paletteCommand{id: "file.save", section: "原稿・作品", label: "保存", hint: "Ctrl+S", searchText: "save 保存", app: func() { a.save(false) }, stay: true})
	add(paletteCommand{id: "file.saveAs", section: "原稿・作品", label: "別名で保存…", searchText: "save as 別名 保存", app: func() { a.save(true) }})
	add(paletteCommand{id: "work.openProject", section: "原稿・作品", label: "別のプロジェクトを開く…", hint: "プロジェクト", searchText: "open project folder workspace 別のプロジェクト フォルダー 開く", app: a.openProject})
	for _, record := range a.state.RecentWorkspaces {
		if a.project != nil && samePath(record.Path, a.project.Path) {
			continue
		}
		kind := "プロジェクト"
		if record.Library != nil && record.Library.Role == "root" {
			kind = "ライブラリ"
		}
		path, recHint := record.Path, kind
		if a.showWorkspacePaths() {
			recHint = path
		}
		add(paletteCommand{
			id:         "work.recent." + path,
			section:    "原稿・作品",
			label:      kind + "を開く: " + record.Name,
			hint:       recHint,
			searchText: "workspace project library 作品 プロジェクト ライブラリ 開く " + record.Name + " " + path,
			app:        func() { a.openWorkspace(path) },
		})
	}
	add(paletteCommand{
		id: "app.help", section: "原稿・作品",
		label:      "基本の操作（ヘルプ）を開く",
		hint:       "ヘルプ",
		searchText: "help guide ヘルプ 基本の操作 使い方",
		app:        a.openHelp,
	})
	add(paletteCommand{
		id: "app.tauriMigration", section: "原稿・作品",
		label:      "Tauri 版 Then から引き継ぐ…",
		hint:       "設定・履歴",
		searchText: "tauri migration import 引き継ぎ 移行",
		app:        func() { a.openTauriMigration(false) },
	})

	// 7. Plugins
	add(paletteCommand{
		id: "plugin.store", section: "プラグイン",
		label:      "プラグインストア…",
		hint:       fmt.Sprintf("%d個を有効", a.enabledNativePluginCount()),
		searchText: "plugin store extension プラグイン ストア 拡張",
		app:        a.openPluginManager,
	})
	for _, rc := range a.plugins.commands {
		cmd := rc.cmd
		cmdHint := cmd.Keybinding
		if cmdHint == "" {
			cmdHint = cmd.PluginID
		}
		add(paletteCommand{
			id:         "plugin.cmd." + cmd.PluginID + ":" + cmd.ID,
			section:    "プラグイン",
			label:      cmd.Title,
			hint:       cmdHint,
			searchText: "plugin プラグイン " + cmd.PluginID + " " + cmd.ID,
			app: func() {
				a.executePluginCommand(cmd.PluginID, cmd.ID)
			},
		})
	}

	return all
}

func splitSearchTokens(raw string) []string {
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(raw)), "\u3000", " ")
	if normalized == "" {
		return nil
	}
	return strings.Fields(normalized)
}

// currentScreen reports a screen command for the screen already shown. The
// unfiltered list leaves it out; searching still finds it.
func (c paletteCommand) currentScreen() bool {
	return strings.HasPrefix(c.id, "screen.") && strings.HasPrefix(c.hint, "表示中")
}

// filterPaletteCommands ranks matches for a query. Without one it lists every
// command once: recently used ones first, the rest in their sections.
func (a *application) filterPaletteCommands(all []paletteCommand, raw string, includeRecent bool) []paletteCommand {
	tokens := splitSearchTokens(raw)
	if len(tokens) == 0 {
		visible := make([]paletteCommand, 0, len(all)+maxRecentPaletteCommands)
		listed := make(map[string]bool, len(a.recentCommands))
		if includeRecent && len(a.recentCommands) > 0 {
			byID := make(map[string]paletteCommand, len(all))
			for _, cmd := range all {
				if cmd.id != "" && cmd.reason == "" && !cmd.currentScreen() {
					byID[cmd.id] = cmd
				}
			}
			for _, rid := range a.recentCommands {
				if cmd, ok := byID[rid]; ok {
					copyCmd := cmd
					copyCmd.section = "最近使ったコマンド"
					listed[rid] = true
					visible = append(visible, copyCmd)
				}
			}
		}
		for _, cmd := range all {
			if cmd.searchOnly || listed[cmd.id] || cmd.currentScreen() {
				continue
			}
			if cmd.searchOnlyWhenDisabled && cmd.reason != "" {
				continue
			}
			visible = append(visible, cmd)
		}
		return visible
	}

	type scored struct {
		cmd   paletteCommand
		score int
	}
	matches := make([]scored, 0, len(all))
	for _, cmd := range all {
		labelL := strings.ToLower(cmd.label)
		hintL := strings.ToLower(cmd.hint)
		subL := strings.ToLower(cmd.subtitle)
		secL := strings.ToLower(cmd.section)
		extraL := strings.ToLower(cmd.searchText)
		score := 0
		matched := true
		for _, tok := range tokens {
			switch {
			case strings.HasPrefix(labelL, tok):
				score += 120
			case strings.Contains(labelL, tok):
				score += 80
			case strings.Contains(hintL, tok):
				score += 40
			case strings.Contains(subL, tok):
				score += 32
			case strings.Contains(secL, tok):
				score += 24
			case strings.Contains(extraL, tok):
				score += 20
			default:
				matched = false
			}
			if !matched {
				break
			}
		}
		if !matched {
			continue
		}
		if cmd.reason == "" {
			score += 15
		}
		matches = append(matches, scored{cmd: cmd, score: score})
	}
	slices.SortStableFunc(matches, func(x, y scored) int {
		if x.score != y.score {
			return y.score - x.score
		}
		return 0
	})
	out := make([]paletteCommand, len(matches))
	for i, m := range matches {
		out[i] = m.cmd
	}
	return out
}

func (a *application) tablePaletteView() {
	c := ui.Current()
	s := &a.tablePalette
	if !s.open && !s.insert {
		return
	}

	size := c.Size()
	styleDialog := func(backdrop, panel ui.Element, key, title string) {
		backdrop.Style(mygostyle.Background(mygostyle.Hex("#000000").Alpha(.32)))
		panel.Key(key).Label(title).Style(
			mygostyle.Width(540),
			mygostyle.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
			mygostyle.Padding(14), mygostyle.Gap(8),
			mygostyle.Background(mygostyle.Palette.Surface),
			mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Border),
			mygostyle.Radius(10),
		)
	}
	valid := func() bool {
		if s.hasEditor && s.tab != nil && s.tab == a.currentEditingTab() && s.tab.editor.Text() == s.text {
			return true
		}
		a.showToast("本文が変わったため、位置を選び直してください")
		return false
	}
	if s.open {
		if s.listScroll == nil {
			s.listScroll = ui.NewScrollState()
		}
		openSig := bindDialogOpen(&s.open, func() {
			hadEditor := s.hasEditor
			if !s.insert {
				*s = tablePaletteState{}
				if hadEditor {
					a.focusManuscript()
				}
			}
			a.bumpModals()
		})
		ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
			backdrop.Style(
				mygostyle.Background(mygostyle.Hex("#000000").Alpha(.32)),
				mygostyle.Justify(mygostyle.Start),
				mygostyle.Align(mygostyle.Center),
				mygostyle.Padding(func() mygostyle.Edges {
					return mygostyle.Edges{Top: size.Get().Height * .10, Right: 16, Left: 16}
				}),
			)
			if progress := s.entered.progress(120); progress != nil {
				panel.Style(ui.LiveOpacity(progress), mygostyle.Margin(func() mygostyle.Edges { return mygostyle.Edges{Top: -6 * (1 - progress.Get())} }))
			}
			paletteKey, filterKey := "command palette", "command filter"
			paletteTitle, filterLabel, placeholder, emptyLabel := "コマンドパレット", "コマンド検索", "コマンドを検索…", "一致するコマンドがありません"
			if s.textTemplates {
				paletteKey, filterKey = "text template palette", "text template filter"
				paletteTitle, filterLabel, placeholder, emptyLabel = insertTextTemplateLabel, "文章テンプレートを検索", "タイトル・本文・フォルダーを検索…", "一致する文章テンプレートがありません"
				if len(a.textTemplates.data.Entries) == 0 {
					emptyLabel = "文章テンプレートがありません"
				}
			} else if s.hasEditor && !a.isNoteTab(s.tab) {
				placeholder = "コマンドを検索…　現在の本文表示：" + a.settings.display().name
			} else if !s.hasEditor {
				placeholder = "コマンドを検索…　現在の画面：" + a.screenModeLabel()
			}
			modalRadius := min(float32(14), max(a.palette.def.radiusCard, 6))
			panel.Key(paletteKey).Label(paletteTitle).Style(
				mygostyle.Width(548),
				mygostyle.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
				mygostyle.MaxHeight(func() float32 { return size.Get().Height * .66 }),
				mygostyle.Background(mygostyle.Palette.Surface),
				mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Border),
				mygostyle.Radius(modalRadius), mygostyle.Overflow(mygostyle.Clip),
			)
			applyThemeShadow(panel, a.palette.def.shadowModal)
			backdrop.OverlayShortcut(ui.Cmd, ui.KeyP, func() {
				openSig.Set(false)
			})

			all := a.buildPaletteCommands(s)
			filterCommands := func(raw string) []paletteCommand {
				return a.filterPaletteCommands(all, raw, !s.textTemplates)
			}

			run := func(cmd paletteCommand) {
				if cmd.reason != "" {
					return
				}
				if !s.textTemplates && cmd.id != "" && cmd.id != "ins.textTemplate" {
					a.recordRecentCommand(cmd.id)
				}
				if cmd.app != nil {
					hadEditor := s.hasEditor
					*s = tablePaletteState{}
					cmd.app()
					if cmd.stay && hadEditor && a.inEditorSurface() {
						a.focusManuscript()
					}
					a.bumpModals()
					return
				}
				if !valid() {
					*s = tablePaletteState{}
					a.focusManuscript()
					a.bumpModals()
					return
				}
				if cmd.run != nil {
					// A click runs between frames, after the palette last drew, so
					// the body takes focus back here, as Then's editor.focus().
					tab := s.tab
					*s = tablePaletteState{}
					cmd.run(tab.editor)
					if tab.editor.SidenoteFocusActive() {
						tab.editor.RequestSidenoteFocus()
					} else if !a.notation.open && !a.tidy.open {
						tab.editor.Focus()
					}
					a.bumpModals()
				} else if cmd.alignment == "" {
					s.open = false
					s.insert = true
					a.bumpModals()
				} else {
					tab := s.tab
					*s = tablePaletteState{}
					tab.editor.AlignTableColumn(cmd.alignment)
					tab.editor.Focus()
					a.bumpModals()
				}
			}

			selectedSig := bindField(&s.selected)
			movedSig := ui.NewSignal(uint64(0))
			// Lock pointer-hover selection while navigating with arrow keys so
			// ScrollIntoView sliding a new item beneath a stationary cursor
			// never pulls the highlight back up.
			pointerLocked := true
			hasPointer := false
			var lastPtrX, lastPtrY float32

			querySig := bindField(&s.query, func() {
				pointerLocked = true
				selectedSig.Set(0)
				if s.listScroll != nil {
					s.listScroll.ScrollTo(0, 0)
				}
			})

			moveSelection := func(delta int) {
				cmds := filterCommands(querySig.Peek())
				if len(cmds) == 0 {
					return
				}
				pointerLocked = true
				next := min(max(0, selectedSig.Peek()+delta), len(cmds)-1)
				selectedSig.Set(next)
				movedSig.Update(func(n uint64) uint64 { return n + 1 })
			}
			submitCurrent := func() {
				cmds := filterCommands(querySig.Peek())
				if len(cmds) == 0 {
					return
				}
				idx := min(max(0, selectedSig.Peek()), len(cmds)-1)
				if cmds[idx].reason == "" {
					run(cmds[idx])
				}
			}

			filter := ui.TextInputBase(querySig).
				Placeholder(placeholder).
				OnSubmit(submitCurrent).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Mods != 0 {
						return false
					}
					switch k.Key {
					case ui.KeyUp:
						moveSelection(-1)
						return true
					case ui.KeyDown:
						moveSelection(1)
						return true
					case ui.KeyPageUp:
						moveSelection(-8)
						return true
					case ui.KeyPageDown:
						moveSelection(8)
						return true
					}
					return false
				}).Key(filterKey).Label(filterLabel).
				Style(mygostyle.Width(mygostyle.Fill), mygostyle.FontSize(15), mygostyle.Padding(14, 16, 14, 16), mygostyle.BorderColor(mygostyle.Palette.
					Border), mygostyle.BorderWidth(0, 0, 1, 0)).AutoFocus()

			panel.OverlayShortcut(0, ui.KeyUp, func() {
				if !filter.Valid() || !filter.Focused() {
					moveSelection(-1)
				}
			})
			panel.OverlayShortcut(0, ui.KeyDown, func() {
				if !filter.Valid() || !filter.Focused() {
					moveSelection(1)
				}
			})
			panel.OverlayShortcut(0, ui.KeyPageUp, func() {
				if !filter.Valid() || !filter.Focused() {
					moveSelection(-8)
				}
			})
			panel.OverlayShortcut(0, ui.KeyPageDown, func() {
				if !filter.Valid() || !filter.Focused() {
					moveSelection(8)
				}
			})
			panel.OverlayShortcut(0, ui.KeyEnter, func() {
				if !filter.Valid() || !filter.Focused() {
					submitCurrent()
				}
			})

			ui.Dynamic(func() {
				rawQuery := querySig.Get()
				searching := len(splitSearchTokens(rawQuery)) > 0
				commands := filterCommands(rawQuery)
				if len(commands) == 0 {
					ui.Text(emptyLabel).Style(mygostyle.FontSize(13), mygostyle.TextColor(mygostyle.Palette.TextMuted), mygostyle.Width(mygostyle.Fill), mygostyle.TextAlign(mygostyle.Center), mygostyle.Padding(18, 16, 18, 16)).Role(ui.RoleStatus)
					return
				}
				clamped := func() int {
					sel := selectedSig.Get()
					if sel >= len(commands) {
						return len(commands) - 1
					}
					if sel < 0 {
						return 0
					}
					return sel
				}
				hoveredIdx := -1
				list := ui.ScrollView().Key("command list").Style(mygostyle.Shrink(1), mygostyle.MinHeight(0), mygostyle.Padding(6)).
					ScrollbarAxes(false, true).TrackScroll(s.listScroll).Role(ui.RoleList).Label("コマンド")
				list.OnPointerMove(func(x, y float32) {
					if !hasPointer {
						lastPtrX, lastPtrY, hasPointer = x, y, true
						return
					}
					if abs32(x-lastPtrX) > 1.5 || abs32(y-lastPtrY) > 1.5 {
						lastPtrX, lastPtrY = x, y
						pointerLocked = false
						if hoveredIdx >= 0 && hoveredIdx < len(commands) {
							selectedSig.Set(hoveredIdx)
						}
					}
				})
				list.Children(func() {
					lastSection := ""
					for i, cmd := range commands {
						idx, c := i, cmd
						if !searching && c.section != "" && c.section != lastSection {
							topPad := float32(10)
							if lastSection == "" {
								topPad = 4
							}
							lastSection = c.section
							ui.Text(c.section).Key("sec:"+c.section).
								Style(mygostyle.FontSize(11), mygostyle.FontWeight(650), mygostyle.TextColor(mygostyle.Palette.TextMuted), mygostyle.Padding(topPad, 12, 4, 12)).
								Role(ui.RoleHeading)
						}
						key := c.label
						if c.id != "" {
							key = c.id
						}
						hint := c.hint
						if searching && c.section != "" {
							if hint == "" {
								hint = c.section
							} else {
								hint = c.section + " · " + hint
							}
						}
						item := ui.ButtonBase().Key(key).Role(ui.RoleButton).Label(c.label).Description(c.reason).
							Tooltip(hint).Disabled(c.reason != "").
							Checked(func() bool { return clamped() == idx }).
							Style(
								mygostyle.Width(mygostyle.Fill), mygostyle.Padding(8, 12, 8, 12), mygostyle.Gap(12), buttonRadius(6), mygostyle.Align(mygostyle.Center),
								mygostyle.Dynamic(func() mygostyle.Attr {
									if clamped() == idx {
										return mygostyle.Background(mygostyle.Palette.Accent.Alpha(.14))
									}
									return mygostyle.Attr{}
								}),
							)
						ui.Effect(func() {
							if movedSig.Get() > 0 && clamped() == idx {
								item.ScrollIntoView(ui.ScrollIntoViewOptions{})
							}
						})
						ink := mygostyle.Palette.Text
						if c.reason != "" {
							ink = mygostyle.Palette.TextMuted
						}
						item.Children(func() {
							ui.Column().Style(mygostyle.Grow(1), mygostyle.Shrink(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
								ui.Text(c.label).Style(mygostyle.FontSize(14), mygostyle.TextColor(ink), mygostyle.SingleLine(true), mygostyle.Ellipsis("…")).Role(ui.RoleNone)
								if c.reason != "" {
									ui.Text(c.reason).Style(mygostyle.FontSize(12), mygostyle.TextColor(ink)).Role(ui.RoleNone)
								} else if c.subtitle != "" {
									ui.Text(c.subtitle).Style(mygostyle.FontSize(12), mygostyle.TextColor(mygostyle.Palette.TextMuted), mygostyle.SingleLine(true), mygostyle.Ellipsis("…")).Role(ui.RoleNone)
								}
							})
							if hint != "" {
								ui.Text(hint).Style(
									mygostyle.FontSize(12), mygostyle.TextColor(mygostyle.Palette.TextMuted),
									mygostyle.SingleLine(true), mygostyle.Ellipsis("…"),
									mygostyle.MaxWidth(func() float32 { return max(120, min(240, size.Get().Width*.38)) }),
									mygostyle.MinWidth(0), mygostyle.Shrink(1),
								).Role(ui.RoleNone)
							}
						})
						item.OnHover(func(in bool) {
							if in {
								hoveredIdx = idx
								if !pointerLocked {
									selectedSig.Set(idx)
								}
							} else if hoveredIdx == idx {
								hoveredIdx = -1
							}
						})
						item.OnClick(func() { run(c) })
					}
				})
			})
		})
	}
	if s.insert {
		insertSig := bindDialogOpen(&s.insert, func() {
			*s = tablePaletteState{}
			a.focusManuscript()
			a.bumpModals()
		})
		ui.DialogBase(insertSig, func(backdrop, panel ui.Element) {
			styleDialog(backdrop, panel, "insert table", insertTableLabel)
			ui.Text(insertTableLabel).Style(mygostyle.FontWeight(650)).Role(ui.RoleHeading)
			counts := func(limit int, suffix string) []string {
				options := make([]string, limit)
				for i := range options {
					options[i] = fmt.Sprint(i+1) + suffix
				}
				return options
			}
			columns, rows := counts(10, "列"), counts(20, "行")
			colSig := bindField(&s.columns)
			rowSig := bindField(&s.rows)
			ui.Text("列数")
			ui.Select(colSig, columns).Key("table columns").Style(mygostyle.Width(mygostyle.Fill)).Label("列数").AutoFocus()
			ui.Text("データ行数（見出しを除く）")
			ui.Select(rowSig, rows).Key("table rows").Style(mygostyle.Width(mygostyle.Fill)).Label("データ行数（見出しを除く）")
			ui.Row().Style(mygostyle.Gap(8), mygostyle.Justify(mygostyle.End)).Children(func() {
				ui.Button("キャンセル").OnClick(func() { insertSig.Set(false) })
				ui.Button("挿入").OnClick(func() {
					tab, validNow, colsVal, rowsVal := s.tab, valid(), s.columns, s.rows
					*s = tablePaletteState{}
					if validNow {
						tab.editor.InsertTable(indexOfOption(columns, colsVal), indexOfOption(rows, rowsVal))
					}
					a.focusManuscript()
					a.bumpModals()
				})
			})
		})
	}
}

func indexOfOption(options []string, selected string) int {
	for i, option := range options {
		if option == selected {
			return i + 1
		}
	}
	return 0
}
