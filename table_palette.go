package main

import (
	"fmt"
	"strings"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
	"thennative/internal/notation"
)

const insertTableLabel = "表を挿入"

type tablePaletteState struct {
	open, insert   bool
	textTemplates  bool
	templateTarget textTemplateTarget
	tab            *manuscriptTab
	text           ui.TextSnapshot
	query          string
	selected       int
	columns, rows  string
}

func (a *application) openTablePalette() {
	tab := a.currentEditingTab()
	if tab == nil || a.checkpoints.studio != nil || a.exportStudio != nil || a.home.canvas || a.corkboard.open || tab.editor.Composing() {
		return
	}
	a.tablePalette = tablePaletteState{open: true, tab: tab, text: tab.editor.Text(), templateTarget: captureTextTemplateTarget(tab), columns: "3列", rows: "3行"}
	a.bumpModals()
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
		if s.tab == a.currentEditingTab() && s.tab.editor.Text() == s.text {
			return true
		}
		a.showToast("本文が変わったため、位置を選び直してください")
		return false
	}
	if s.open {
		openSig := bindDialogOpen(&s.open, func() {
			if !s.insert {
				*s = tablePaletteState{}
				a.focusManuscript()
			}
			a.bumpModals()
		})
		ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
			// Then's commandPalette: near the top, the field over the list.
			backdrop.Style(
				mygostyle.Background(mygostyle.Hex("#000000").Alpha(.32)),
				mygostyle.Justify(mygostyle.Start),
				mygostyle.Align(mygostyle.Center),
				mygostyle.Padding(func() mygostyle.Edges {
					return mygostyle.Edges{Top: size.Get().Height * .12, Right: 16, Left: 16}
				}),
			)
			paletteKey, filterKey := "command palette", "command filter"
			paletteTitle, filterLabel, placeholder, emptyLabel := "コマンドパレット", "コマンド検索", "コマンドを検索…", "一致するコマンドがありません"
			if !s.textTemplates && !a.isNoteTab(s.tab) {
				placeholder = "コマンドを検索…　現在の編集表示：" + a.settings.display().name
			}
			if s.textTemplates {
				paletteKey, filterKey = "text template palette", "text template filter"
				paletteTitle, filterLabel, placeholder, emptyLabel = insertTextTemplateLabel, "文章テンプレートを検索", "タイトル・本文・フォルダーを検索…", "一致する文章テンプレートがありません"
				if len(a.textTemplates.data.Entries) == 0 {
					emptyLabel = "文章テンプレートがありません"
				}
			}
			panel.Key(paletteKey).Label(paletteTitle).Style(
				mygostyle.Width(520),
				mygostyle.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
				mygostyle.MaxHeight(func() float32 { return size.Get().Height * .6 }),
				mygostyle.Background(mygostyle.Palette.Surface),
				mygostyle.BorderWidth(1), mygostyle.BorderColor(mygostyle.Palette.Border),
				mygostyle.Radius(10), mygostyle.Overflow(mygostyle.Clip),
			)
			backdrop.OverlayShortcut(ui.Cmd, ui.KeyP, func() {
				openSig.Set(false)
			})

			// alignment names a table column alignment; run, an editor command;
			// app, a command that does not act on the body.
			type command struct {
				label, hint, alignment string
				subtitle, searchText   string
				id                     string
				run                    func(*editor.Editor)
				app                    func()
				stay                   bool   // an app command that leaves the body in front
				reason                 string // why it is disabled
			}
			var all []command
			if s.textTemplates {
				root, target := a.textTemplates.root, s.templateTarget
				for _, entry := range textTemplateOrderedEntries(a.textTemplates.data) {
					entry := entry
					all = append(all, command{
						id:         entry.ID,
						label:      entry.Title,
						subtitle:   textTemplateSnippet(entry.Body),
						searchText: entry.Body,
						hint:       textTemplateFolderLabel(entry.Folder),
						app: func() {
							a.insertTextTemplate(root, target, entry)
						},
					})
				}
			} else {
				column, inTable := s.tab.editor.TableColumn()
				wrap := ""
				if !s.tab.editor.CanWrapInline() {
					wrap = "単一行の範囲を選択してください"
				}
				table := ""
				if !inTable {
					table = "表のセルにカーソルを置いてください"
				}
				project := ""
				if a.project == nil {
					project = "プロジェクトを開いてください"
				}
				comments := "コメントを表示する"
				if a.settings.showComments {
					comments = "コメントを非表示にする"
				}
				sidenoteLabel := "側注モードを有効にする"
				if a.settings.sidenoteMode {
					sidenoteLabel = "側注モードを無効にする"
				}
				hint := "列の配置"
				if inTable {
					hint = fmt.Sprintf("%d列目", column)
				}
				// Then's paletteCommands.ts, in its order.
				all = []command{
					{label: insertTableLabel + "…", hint: "行数・列数を指定"},
					{label: "表：この列を開始揃え（横書き：左／縦書き：上）", hint: hint, alignment: "start", reason: table},
					{label: "表：この列を中央揃え", hint: hint, alignment: "center", reason: table},
					{label: "表：この列を終了揃え（横書き：右／縦書き：下）", hint: hint, alignment: "end", reason: table},
					{label: "行をコメントにする／戻す", hint: "Ctrl+/", run: (*editor.Editor).ToggleLineComments},
					{label: comments, hint: "Ctrl+Shift+/", app: func() {
						a.settings.showComments = !a.settings.showComments
						a.applyAllEditorSettings()
						a.bumpApp()
					}, stay: true},
					{label: "太字", hint: "Ctrl+B", run: (*editor.Editor).ToggleBold},
					{label: "圏点（傍点）", hint: "Ctrl+I", run: func(e *editor.Editor) { e.ToggleEmphasis(false) }, reason: wrap},
					{label: "今の状態を保存点にする", hint: "Ctrl+Shift+S", app: a.quickCheckpoint, stay: true, reason: project},
					{label: "チェックポイントを開く", hint: "チェックポイント", app: func() { a.openCheckpointStudio("") }, reason: project},
					{label: "ルビ…", hint: "[本文(rb,ルビ)]", run: (*editor.Editor).RequestRuby, reason: wrap},
					{label: "縦中横", hint: "[本文(tcy)]", run: (*editor.Editor).ToggleTcy, reason: wrap},
					{label: "脚注を挿入", hint: "[^1]", searchText: "footnote 脚注", run: (*editor.Editor).InsertFootnote},
					{label: "脚注番号を振り直す", hint: "[^1], [^2]…", searchText: "footnote renumber 脚注 番号 振り直し", run: (*editor.Editor).RenumberFootnotes},
					{label: sidenoteLabel, hint: "側注モード", searchText: "sidenote footnote 側注 脚注", app: func() {
						a.settings.sidenoteMode = !a.settings.sidenoteMode
						a.applyAllEditorSettings()
						a.storeWritingSettings()
						a.bumpApp()
					}, stay: true},
					{label: "改ページを挿入", hint: notation.PageBreakMark, run: (*editor.Editor).InsertPageBreak},
				}
				if fnID, isDef, ok := s.tab.editor.FootnoteAtCaret(); ok {
					id := fnID
					if isDef {
						all = append(all, command{label: "脚注の参照位置へ移動", hint: "[^" + id + "]", run: func(e *editor.Editor) { e.JumpToFootnoteReference(id) }})
					} else {
						all = append(all, command{label: "対応する脚注へ移動", hint: "[^" + id + "]", run: func(e *editor.Editor) { e.JumpToFootnote(id) }})
					}
					all = append(all, command{label: "この脚注を削除", hint: "[^" + id + "]", searchText: "footnote delete 脚注 削除", run: func(e *editor.Editor) { e.DeleteFootnote(id) }})
				}
				for level := 1; level <= 6; level++ {
					lvl := level
					all = append(all, command{label: fmt.Sprintf("見出し%d", lvl), hint: fmt.Sprintf("Ctrl+%d", lvl),
						run: func(e *editor.Editor) { e.SetHeading(lvl) }})
				}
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
				all = append(all,
					command{label: "見出しを解除", hint: "Ctrl+0", run: func(e *editor.Editor) { e.SetHeading(0) }},
					command{label: "文章方向…", hint: "[(al:start|center|end)]", run: (*editor.Editor).RequestDirection},
					command{label: "記法をクリア", run: (*editor.Editor).ClearNotation},
					command{label: "原稿を整える…", hint: "字下げ・！？の後の空き", run: (*editor.Editor).RequestTidy},
					command{label: "前の原稿を開く", hint: prevHint, app: func() { a.openAdjacentManuscript(a.active, prevEntry.Path) }, reason: prevReason},
					command{label: "次の原稿を開く", hint: nextHint, app: func() { a.openAdjacentManuscript(a.active, nextEntry.Path) }, reason: nextReason},
					command{label: "同じファイルを並べて表示", hint: "同一ファイル分割", app: func() { a.openSameFileSplit(a.active) }, stay: true},
					command{label: "連続編集を開く", hint: "フォルダー内の原稿を連続表示", app: func() { a.openContinuousMode("") }, reason: project},
					command{label: "アイデアに投稿…", hint: "Ctrl+Alt+I", app: a.openQuickIdea, reason: project},
					command{label: "Idea Board を開く", hint: "Ctrl+Alt+B", app: a.openCanvas, reason: project},
					command{label: "別のプロジェクトを開く...", hint: "プロジェクト", app: a.openProject})
				if a.splitActive() {
					all = append(all,
						command{label: "左右のペインを入れ替える", hint: "分割表示", app: a.swapDocumentPanes, stay: true},
						command{label: "分割表示を解除", hint: "分割表示", app: a.closeDocumentSplit, stay: true})
				}
				// The works opened lately, without the one open now; a library
				// itself is opened as one.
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
					all = append(all, command{label: kind + "を開く: " + record.Name, hint: recHint, app: func() { a.openWorkspace(path) }})
				}
				all = append(all, command{
					label: "Tauri 版 Then から引き継ぐ…",
					hint:  "設定・履歴",
					app:   func() { a.openTauriMigration(false) },
				})
				// Then's paletteCommands.ts: plugin manager and registered plugin commands.
				all = append(all, command{
					label: "プラグインストア…",
					hint:  fmt.Sprintf("%d個を有効", a.enabledNativePluginCount()),
					app:   a.openPluginManager,
				})
				for _, rc := range a.plugins.commands {
					cmd := rc.cmd
					cmdHint := cmd.Keybinding
					if cmdHint == "" {
						cmdHint = cmd.PluginID
					}
					all = append(all, command{
						label: cmd.Title,
						hint:  cmdHint,
						app: func() {
							a.executePluginCommand(cmd.PluginID, cmd.ID)
						},
					})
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
				all = append(all,
					command{label: insertTextTemplateLabel + "…", reason: libraryReason, app: func() {
						a.loadTextTemplates()
						if a.textTemplates.err != nil {
							a.showToast(a.textTemplates.err.Error())
							a.focusManuscript()
							return
						}
						*s = tablePaletteState{open: true, textTemplates: true, templateTarget: target, tab: target.tab, text: target.text}
					}},
					command{label: saveTextTemplateLabel + "…", reason: selectionReason, app: a.registerSelectedTextTemplate},
					command{label: "文章テンプレートパネルを開く", app: func() { a.openPanel(&a.panels.textTemplates) }, stay: true},
				)
				if !a.isNoteTab(s.tab) {
					current := a.settings.display()
					for _, d := range editingDisplays {
						detail := d.detail(a.settings)
						if current == d {
							detail = "使用中 · " + detail
						}
						all = append(all, command{label: "編集表示：" + d.name, subtitle: d.description, hint: detail, searchText: "表示形式 レイアウト " + d.keywords + " " + d.description, stay: true, app: func() { a.switchEditingDisplay(d) }})
					}
				}
				all = append(all, command{label: "編集表示の設定を開く", subtitle: "本文方向・文字サイズ・字詰め・用紙サイズを調整します。", searchText: "表示形式 レイアウト 本文方向 文字サイズ 字詰め 用紙サイズ 余白 段間 設定", app: func() { a.openSettings(); a.settingsTab = editingDisplayTab }})
			}

			filterCommands := func(raw string) []command {
				var commands []command
				query := strings.ToLower(raw)
				for _, cmd := range all {
					if strings.Contains(strings.ToLower(cmd.label), query) ||
						strings.Contains(strings.ToLower(cmd.hint), query) ||
						(cmd.searchText != "" && strings.Contains(strings.ToLower(cmd.searchText), query)) {
						commands = append(commands, cmd)
					}
				}
				return commands
			}

			run := func(cmd command) {
				if cmd.app != nil {
					*s = tablePaletteState{}
					cmd.app()
					if cmd.stay {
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
			querySig := bindField(&s.query, func() {
				selectedSig.Set(0)
			})

			moveSelection := func(delta int) {
				cmds := filterCommands(querySig.Peek())
				if len(cmds) == 0 {
					return
				}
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
					}
					return false
				})
			filter.Key(filterKey).Label(filterLabel).
				Style(mygostyle.Width(mygostyle.Fill), mygostyle.FontSize(15), mygostyle.Padding(14, 16, 14, 16), mygostyle.BorderColor(mygostyle.Palette.
					Border), mygostyle.BorderWidth(0, 0, 1, 0)).AutoFocus()

			panel.OverlayShortcut(0, ui.KeyUp, func() { moveSelection(-1) })
			panel.OverlayShortcut(0, ui.KeyDown, func() { moveSelection(1) })
			panel.OverlayShortcut(0, ui.KeyEnter, submitCurrent)

			ui.Dynamic(func() {
				commands := filterCommands(querySig.Get())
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
				ui.ScrollView().Key("command list").Style(mygostyle.Shrink(1), mygostyle.MinHeight(0), mygostyle.Padding(6)).Role(ui.RoleList).Label("コマンド").Children(func() {
					for i, cmd := range commands {
						idx, c := i, cmd
						key := c.label
						if c.id != "" {
							key = c.id
						}
						item := ui.ButtonBase().Key(key).Role(ui.RoleButton).Label(c.label).Description(c.reason).
							Tooltip(c.hint).Disabled(c.reason != "").
							Checked(func() bool { return clamped() == idx }).
							Style(
								mygostyle.Width(mygostyle.Fill), mygostyle.Padding(9, 12, 9, 12), mygostyle.Gap(12), mygostyle.Radius(6), mygostyle.Align(mygostyle.Center),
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
							if c.hint != "" {
								ui.Text(c.hint).Style(
									mygostyle.FontSize(12), mygostyle.TextColor(mygostyle.Palette.TextMuted),
									mygostyle.SingleLine(true), mygostyle.Ellipsis("…"),
									mygostyle.MaxWidth(func() float32 { return max(120, min(220, size.Get().Width*.36)) }),
									mygostyle.MinWidth(0), mygostyle.Shrink(1),
								).Role(ui.RoleNone)
							}
						})
						item.OnHover(func(in bool) {
							if in {
								selectedSig.Set(idx)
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
