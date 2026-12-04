package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"thennative/internal/editor"
)

const insertTableLabel = "表を挿入"

type tablePaletteState struct {
	open, insert  bool
	tab           *manuscriptTab
	text          ui.TextSnapshot
	query         string
	selected      int
	columns, rows string
}

func (a *application) openTablePalette() {
	tab := a.currentEditingTab()
	if tab == nil || a.checkpoints.studio != nil || a.exportStudio != nil || a.home.canvas || a.corkboard.open || tab.editor.Composing() {
		return
	}
	a.tablePalette = tablePaletteState{open: true, tab: tab, text: tab.editor.Text(), columns: "3列", rows: "3行"}
}

func (a *application) tablePaletteView(c *ui.Context) {
	s := &a.tablePalette
	if !s.open && !s.insert {
		return
	}
	t := c.Theme()
	width, _ := c.Size()
	style := func(backdrop, panel ui.Element, title string) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label(title).Width(540).MaxWidth(max(0, width-32)).Padding(14).Gap(8).
			Background(t.Surface).Border(1, t.Border).Radius(10)
	}
	valid := func() bool {
		if s.tab == a.currentEditingTab() && s.tab.editor.Text() == s.text {
			return true
		}
		a.showToast("本文が変わったため、位置を選び直してください")
		return false
	}
	if s.open {
		ui.DialogBase(c.Key("command palette"), &s.open, func(backdrop, panel ui.Element) {
			// Then's commandPalette: near the top, the field over the list.
			_, height := c.Size()
			backdrop.Background(ui.Hex("#000000").Alpha(.32)).Justify(ui.Start).AlignItems(ui.Center).Padding(height*.12, 16, 0, 16)
			panel.Label("コマンドパレット").Width(520).MaxWidth(max(0, width-32)).MaxHeight(height*.6).
				Background(t.Surface).Border(1, t.Border).Radius(10).Clip()
			if backdrop.OverlayShortcut(ui.Cmd, ui.KeyP) {
				s.open = false
				return
			}
			filter := ui.TextInputBase(c.Key("command filter"), &s.query).Label("コマンド検索").
				Placeholder("コマンドを検索…").FillWidth().FontSize(15).Padding(14, 16, 14, 16).
				BorderColor(t.Border).BorderWidth(0, 0, 1, 0).AutoFocus()
			if filter.Changed() {
				s.selected = 0
			}
			// alignment names a table column alignment; run, an editor command;
			// app, a command that does not act on the body.
			type command struct {
				label, hint, alignment string
				run                    func(*editor.Editor)
				app                    func()
				stay                   bool   // an app command that leaves the body in front
				reason                 string // why it is disabled
			}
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
			hint := "列の配置"
			if inTable {
				hint = fmt.Sprintf("%d列目", column)
			}
			// Then's paletteCommands.ts, in its order.
			all := []command{
				{label: insertTableLabel + "…", hint: "行数・列数を指定"},
				{label: "表：この列を開始揃え（横書き：左／縦書き：上）", hint: hint, alignment: "start", reason: table},
				{label: "表：この列を中央揃え", hint: hint, alignment: "center", reason: table},
				{label: "表：この列を終了揃え（横書き：右／縦書き：下）", hint: hint, alignment: "end", reason: table},
				{label: "行をコメントにする／戻す", hint: "Ctrl+/", run: (*editor.Editor).ToggleLineComments},
				{label: comments, hint: "Ctrl+Shift+/", app: func() { a.settings.showComments = !a.settings.showComments }, stay: true},
				{label: "太字", hint: "Ctrl+B", run: (*editor.Editor).ToggleBold},
				{label: "圏点（傍点）", hint: "Ctrl+I", run: func(e *editor.Editor) { e.ToggleEmphasis(false) }, reason: wrap},
				{label: "今の状態を保存点にする", hint: "Ctrl+Shift+S", app: a.quickCheckpoint, stay: true, reason: project},
				{label: "チェックポイントを開く", hint: "チェックポイント", app: func() { a.openCheckpointStudio("") }, reason: project},
				{label: "ルビ…", hint: "[本文(rb,ルビ)]", run: (*editor.Editor).RequestRuby, reason: wrap},
				{label: "縦中横", hint: "[本文(tcy)]", run: (*editor.Editor).ToggleTcy, reason: wrap},
			}
			for level := 1; level <= 6; level++ {
				all = append(all, command{label: fmt.Sprintf("見出し%d", level), hint: fmt.Sprintf("Ctrl+%d", level),
					run: func(e *editor.Editor) { e.SetHeading(level) }})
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
				path, hint := record.Path, kind
				if a.showWorkspacePaths() {
					hint = path
				}
				all = append(all, command{label: kind + "を開く: " + record.Name, hint: hint, app: func() { a.openWorkspace(path) }})
			}
			all = append(all, command{
				label: "Tauri 版 Then から引き継ぐ…",
				hint:  "設定・履歴",
				app:   func() { a.openTauriMigration(false) },
			})
			// Then's paletteCommands.ts: plugin manager and registered plugin commands.
			all = append(all, command{
				label: "プラグインを管理…",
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
			var commands []command
			query := strings.ToLower(s.query)
			for _, cmd := range all {
				if strings.Contains(strings.ToLower(cmd.label), query) || strings.Contains(strings.ToLower(cmd.hint), query) {
					commands = append(commands, cmd)
				}
			}
			if len(commands) == 0 {
				ui.Text(c, "一致するコマンドがありません").FontSize(13).TextColor(t.TextMuted).
					FillWidth().TextAlign(ui.Center).Padding(18, 16, 18, 16).Role(ui.RoleStatus)
				return
			}
			run := func(cmd command) {
				s.open = false
				if cmd.app != nil {
					cmd.app()
					if cmd.stay {
						a.focusManuscript()
					}
					return
				}
				if !valid() {
					return
				}
				if cmd.run != nil {
					// A click runs between frames, after the palette last drew, so
					// the body takes focus back here, as Then's editor.focus().
					cmd.run(s.tab.editor)
					s.tab.editor.Focus()
				} else if cmd.alignment == "" {
					s.insert = true
				} else {
					s.tab.editor.AlignTableColumn(cmd.alignment)
				}
			}
			moved := false
			if panel.OverlayShortcut(0, ui.KeyUp) {
				s.selected, moved = max(0, s.selected-1), true
			}
			if panel.OverlayShortcut(0, ui.KeyDown) {
				s.selected, moved = min(len(commands)-1, s.selected+1), true
			}
			s.selected = min(s.selected, len(commands)-1)
			if (filter.Submitted() || panel.OverlayShortcut(0, ui.KeyEnter)) && commands[s.selected].reason == "" {
				run(commands[s.selected])
			}
			ui.Scroll(c.Key("command list")).Shrink(1).MinHeight(0).Padding(6).Role(ui.RoleList).Label("コマンド").Children(func() {
				for i, cmd := range commands {
					item := ui.ButtonBase(c.Key(cmd.label)).Role(ui.RoleButton).Label(cmd.label).Description(cmd.reason).
						Tooltip(cmd.hint).Disabled(cmd.reason != "").Checked(i == s.selected).
						FillWidth().Padding(9, 12, 9, 12).Gap(12).Radius(6).AlignItems(ui.Center)
					if i == s.selected {
						item.Background(t.Accent.Alpha(.14))
						if moved {
							item.ScrollIntoView()
						}
					}
					ink := t.Text
					if cmd.reason != "" {
						ink = t.TextMuted
					}
					item.Children(func() {
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, cmd.label).FontSize(14).TextColor(ink).SingleLine().Ellipsis("…").Role(ui.RoleNone)
							if cmd.reason != "" {
								ui.Text(c, cmd.reason).FontSize(12).TextColor(ink).Role(ui.RoleNone)
							}
						})
						if cmd.hint != "" {
							ui.Text(c, cmd.hint).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MaxWidth(max(120, min(220, width*.36))).MinWidth(0).Shrink(1).Role(ui.RoleNone)
						}
					})
					if item.Hovered() && !moved {
						s.selected = i
					}
					item.OnClick(func() { run(cmd) })
				}
			})
		})
	}
	if s.insert {
		ui.DialogBase(c.Key("insert table"), &s.insert, func(backdrop, panel ui.Element) {
			style(backdrop, panel, insertTableLabel)
			ui.Text(c, insertTableLabel).FontWeight(650).Role(ui.RoleHeading)
			counts := func(limit int, suffix string) []string {
				options := make([]string, limit)
				for i := range options {
					options[i] = fmt.Sprint(i+1) + suffix
				}
				return options
			}
			columns, rows := counts(10, "列"), counts(20, "行")
			ui.Text(c, "列数")
			ui.Select(c.Key("table columns"), &s.columns, columns).FillWidth().Label("列数").AutoFocus()
			ui.Text(c, "データ行数（見出しを除く）")
			ui.Select(c.Key("table rows"), &s.rows, rows).FillWidth().Label("データ行数（見出しを除く）")
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				ui.Button(c, "キャンセル").OnClick(func() { s.insert = false })
				ui.Button(c, "挿入").OnClick(func() {
					s.insert = false
					if valid() {
						s.tab.editor.InsertTable(indexOfOption(columns, s.columns), indexOfOption(rows, s.rows))
					}
				})
			})
		})
	}
	if !s.open && !s.insert {
		a.focusManuscript()
		*s = tablePaletteState{}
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
