package main

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// boardDrag carries a board in the board menu, to reorder it.
type boardDrag struct{ id string }

// canvasBoardTitle is the board's name, opening the board menu
// (canvasBoardMenu): each board with a grip to drag it, its name to open it,
// and buttons to move it up, down or to the trash.
func (a *application) canvasBoardTitle(c *ui.Context, pal canvasColors, disabled bool) {
	v := &a.home.view
	board := a.home.board
	name := "ボードがありません"
	if board != nil {
		name = board.Name
	}
	title := ui.ButtonBase(c.Key("board title")).Label("ボードを切り替え").Tooltip(name).Grow(1).MinWidth(0).Height(34).
		Padding(0, 10).Justify(ui.Start).Border(1, pal.toolbarBorder).Radius(4).Background(pal.titleBg).
		Disabled(disabled || len(a.home.boards) == 0).Expanded(v.boardMenu)
	title.Children(func() {
		ui.Text(c, name).FontSize(12).TextColor(pal.text).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
	})
	title.OnClick(func() { v.boardMenu = !v.boardMenu })
	if !v.boardMenu {
		return
	}
	boards := a.home.boards
	canTransfer := a.project != nil && len(document.LibraryTransferDestinations(a.project.Path)) > 0
	ui.PopoverBase(c.Key("board menu"), title, &v.boardMenu, func(menu ui.Element) {
		menu.Width(360).MaxHeight(320).Padding(6).Gap(2).Label("ボード一覧").Role(ui.RoleMenu).
			Background(pal.inspectorBg).Border(1, pal.toolbarBorder).Radius(4).Shadow(0, 18, 42, 0, pal.shadow)
		ui.Scroll(c.Key("board list")).MinHeight(0).Shrink(1).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for i, item := range boards {
					a.canvasBoardMenuItem(c, pal, boards, i, item, board != nil && samePath(item.Path, board.Path), canTransfer)
				}
			})
		})
	})
}

func (a *application) canvasBoardMenuItem(c *ui.Context, pal canvasColors, boards []document.CanvasBoardInfo, index int, item document.CanvasBoardInfo, active, canTransfer bool) {
	v := &a.home.view
	row := ui.Row(c.Key("board:" + item.Path)).FillWidth().Height(32).Gap(2).AlignItems(ui.Center).Radius(4)
	if active || row.Hovered() {
		row.Background(pal.controlHover)
	}
	if dropped, ok := ui.Drop[boardDrag](row); ok && dropped.id != item.BoardID() {
		_, y, _ := row.PointerPosition()
		a.reorderBoards(boards, dropped.id, item.BoardID(), y >= 16)
	}
	row.Children(func() {
		grip := ui.Box(c.Key("grip")).Size(22, 32).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Tooltip("ドラッグして並び替え").
			Cursor(ui.CursorGrab).Drag(boardDrag{item.BoardID()})
		grip.Children(func() { ui.Icon(c, canvasGlyphs["grip"]).Size(15, 15).TextColor(pal.textSecondary.Alpha(.8)) })
		ink := pal.textSecondary
		if active || row.Hovered() {
			ink = pal.text
		}
		ui.ButtonBase(c.Key("select")).Role(ui.RoleMenuItem).Label(item.Name).Tooltip(item.Name).Grow(1).MinWidth(0).Height(32).
			Padding(0, 8).Justify(ui.Start).Radius(4).AccessSelected(active).
			OnClick(func() {
				v.boardMenu = false
				a.openIdeaBoard(item, "")
			}).Children(func() {
			ui.Text(c, item.Name).FontSize(12).TextColor(ink).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
		})
		ui.Row(c.Key("actions")).Shrink(0).Padding(0, 3, 0, 0).AlignItems(ui.Center).Children(func() {
			action := func(label, tip, icon string, disabled, danger bool) ui.Element {
				button := ui.ButtonBase(c.Key(label)).Label(label).Tooltip(tip).Size(26, 26).Radius(3).Disabled(disabled)
				ink := pal.textSecondary.Alpha(.8)
				if !disabled && button.Hovered() {
					ink = pal.text
					button.Background(pal.text.Alpha(.09))
					if danger {
						ink = ui.Hex(cmpOr(a.canvasOwner().palette.def.danger, "#b64141"))
						button.Background(ink.Alpha(.16))
					}
				}
				if disabled {
					button.Opacity(.25)
				}
				return button.Children(func() { ui.Icon(c, canvasGlyphs[icon]).Size(15, 15).TextColor(ink) })
			}
			action(fmt.Sprintf("「%s」を上へ移動", item.Name), "上へ移動", "chevronUp", index == 0, false).
				OnClick(func() { a.reorderBoards(boards, item.BoardID(), boards[index-1].BoardID(), false) })
			action(fmt.Sprintf("「%s」を下へ移動", item.Name), "下へ移動", "chevronDown", index == len(boards)-1, false).
				OnClick(func() { a.reorderBoards(boards, item.BoardID(), boards[index+1].BoardID(), true) })
			if canTransfer {
				action(fmt.Sprintf("「%s」を移動・コピー", item.Name), "ライブラリ・作品へ移動・コピー", "send", false, false).
					OnClick(func() { a.openBoardTransfer(item) })
			}
			action(fmt.Sprintf("「%s」をゴミ箱へ移動", item.Name), "ゴミ箱へ移動", "trash", false, true).
				OnClick(func() { v.modal, v.modalBoard, v.boardMenu = "delete", item, false })
		})
	})
}

// reorderBoards puts the board source before or after target, as dropBoard
// and moveBoard do, and saves the order.
func (a *application) reorderBoards(boards []document.CanvasBoardInfo, source, target string, after bool) {
	var ids []string
	for _, board := range boards {
		if board.BoardID() != source {
			ids = append(ids, board.BoardID())
		}
	}
	at := slices.Index(ids, target)
	if at < 0 {
		return
	}
	if after {
		at++
	}
	ids = slices.Insert(ids, at, source)
	if err := document.ReorderCanvasBoards(a.project.Path, ids); err != nil {
		a.home.view.status = err.Error()
	}
	a.home.boards = document.CanvasBoards(a.project.Path)
}

// trashBoard moves a board to the trash; the shown one gives way to the board
// at its place, as trashBoardAndRefresh.
func (a *application) trashBoard(board document.CanvasBoardInfo) {
	v := &a.home.view
	index := slices.IndexFunc(a.home.boards, func(item document.CanvasBoardInfo) bool { return samePath(item.Path, board.Path) })
	if err := document.TrashCanvasBoard(board); err != nil {
		v.status = err.Error()
		return
	}
	a.home.boards = document.CanvasBoards(a.project.Path)
	if current := a.home.board; current == nil || !samePath(current.Path, board.Path) {
		v.status = "ボードをゴミ箱へ移動しました"
		return
	}
	if len(a.home.boards) == 0 {
		a.home.board, a.home.boardSelection, a.home.boardEdge = nil, nil, ""
		a.home.boardUndo, a.home.boardRedo = nil, nil
		v.status = "ボードをゴミ箱へ移動しました"
		return
	}
	a.openIdeaBoard(a.home.boards[min(max(index, 0), len(a.home.boards)-1)], "")
}

// canvasModals are the fixed Then's canvasRenameModal family: renaming and
// creating a board, moving one to the trash, the trash, and deleting from it.
func (a *application) canvasModals(c *ui.Context, pal canvasColors) {
	v := &a.home.view
	if v.modal == "" {
		return
	}
	open := true
	width := float32(420)
	switch v.modal {
	case "trash":
		width = 520
	case "manuscript":
		width = 560
	}
	danger := ui.Hex(cmpOr(a.canvasOwner().palette.def.danger, "#b64141"))
	button := func(label string, primary, isDanger, disabled bool) ui.Element {
		b := ui.ButtonBase(c.Key("modal:"+label)).Label(label).Height(32).MinWidth(72).Padding(0, 12).Radius(5).Disabled(disabled).
			Border(1, pal.toolbarBorder).Background(pal.toolbarControl)
		ink := pal.text
		switch {
		case primary:
			b.Border(1, pal.accent).Background(pal.accent)
			ink = pal.accentText
		case isDanger && !disabled:
			b.Border(1, danger.Mix(pal.toolbarBorder, .4)).Background(danger.Mix(pal.toolbarControl, .86))
			ink = danger
		}
		if disabled {
			b.Opacity(.5)
		}
		return b.Children(func() { ui.Text(c, label).FontSize(13).TextColor(ink).Role(ui.RoleNone) })
	}
	closeModal := func() { v.modal = "" }
	header := func(title, sub string) {
		ui.Row(c.Key("modal header")).FillWidth().Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Column(c).Gap(3).MinWidth(0).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(700).TextColor(pal.text).Role(ui.RoleHeading)
				if sub != "" {
					ui.Text(c, sub).FontSize(11).TextColor(pal.textSecondary)
				}
			})
			ui.ButtonBase(c.Key("close")).Label("閉じる").Size(32, 32).Radius(5).Border(1, pal.toolbarBorder).
				Background(pal.toolbarControl).OnClick(closeModal).Children(func() { ui.Text(c, "×").FontSize(18).TextColor(pal.text) })
		})
	}
	footer := func(body func()) {
		ui.Row(c.Key("modal footer")).FillWidth().Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(body)
	}
	nameField := func(submit func()) {
		ui.Column(c.Key("name field")).FillWidth().Gap(6).Children(func() {
			ui.Text(c, "名前").FontSize(12).TextColor(pal.textSecondary)
			input := ui.TextInput(c.Key("name"), &v.modalDraft).Label("名前").FillWidth().Height(36).FontSize(13).
				Border(1, pal.toolbarBorder).Radius(4).Background(pal.titleBg)
			if v.focusEdit {
				input.Focus()
				v.focusEdit = false
			}
			input.OnSubmit(submit)
		})
	}
	ui.DialogBase(c.Key("canvas modal "+v.modal), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Width(width).Padding(14).Gap(14).Background(pal.inspectorBg).Border(1, pal.toolbarBorder).Radius(4).
			Shadow(0, 22, 60, 0, pal.shadow)
		switch v.modal {
		case "rename":
			panel.Label("ボード名を変更")
			rename := func() {
				v.modal = ""
				board := a.home.board
				if board == nil || v.modalDraft == board.Name {
					return
				}
				updated, err := board.Rename(v.modalDraft)
				if err != nil {
					v.status = err.Error()
					return
				}
				a.commitBoard(*board, updated, nil)
				a.home.boards = document.CanvasBoards(a.project.Path)
			}
			header("ボード名を変更", "")
			nameField(rename)
			footer(func() {
				button("キャンセル", false, false, false).OnClick(closeModal)
				button("変更", true, false, false).OnClick(rename)
			})
		case "create":
			panel.Label("ボードを作成")
			create := func() {
				v.modal = ""
				board, err := document.CreateCanvasBoard(a.project.Path, v.modalDraft)
				if err != nil {
					v.status = err.Error()
					return
				}
				a.home.boards = document.CanvasBoards(a.project.Path)
				a.openIdeaBoard(board, "")
			}
			header("ボードを作成", "")
			nameField(create)
			footer(func() {
				button("キャンセル", false, false, false).OnClick(closeModal)
				button("作成", true, false, false).OnClick(create)
			})
		case "delete":
			panel.Label("ボードをゴミ箱へ移動").Role(ui.RoleAlertDialog)
			header("ボードをゴミ箱へ移動", "")
			ui.Text(c, fmt.Sprintf("「%s」をゴミ箱へ移動します。あとでゴミ箱から復元できます。", v.modalBoard.Name)).
				FontSize(12).LineHeight(1.7).TextColor(pal.textSecondary).FillWidth()
			footer(func() {
				button("キャンセル", false, false, false).OnClick(closeModal)
				button("ゴミ箱へ移動", false, true, false).OnClick(func() {
					v.modal = ""
					a.trashBoard(v.modalBoard)
				})
			})
		case "trash":
			panel.Label("ゴミ箱")
			sub := "作品ボード"
			if samePath(a.project.Path, a.project.LibraryRoot) {
				sub = "ライブラリ直下のボード"
			}
			header("ゴミ箱", sub)
			trashed := a.home.trashedBoards
			ui.Scroll(c.Key("trash list")).FillWidth().MaxHeight(320).Children(func() {
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					if len(trashed) == 0 {
						ui.Text(c, "ゴミ箱は空です。").FontSize(12).TextColor(pal.textSecondary)
					}
					for _, item := range trashed {
						ui.Row(c.Key(item.TrashID)).FillWidth().Gap(8).Padding(8).AlignItems(ui.Center).
							Border(1, pal.toolbarBorder).Radius(4).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, item.Name).FontSize(13).FontWeight(650).TextColor(pal.text).SingleLine().Ellipsis("…").MinWidth(0)
								ui.Text(c, fmt.Sprintf("%d/%d %02d:%02d ・ カード %d件", int(item.DeletedAt.Month()), item.DeletedAt.Day(),
									item.DeletedAt.Hour(), item.DeletedAt.Minute(), item.Cards)).FontSize(11).TextColor(pal.textSecondary)
							})
							button("復元", false, false, false).OnClick(func() {
								restored, err := document.RestoreCanvasBoard(a.project.Path, item)
								if err != nil {
									v.status = err.Error()
									return
								}
								a.home.trashedBoards = document.TrashedCanvasBoards(a.project.Path)
								a.home.boards = document.CanvasBoards(a.project.Path)
								if a.home.board == nil {
									a.openIdeaBoard(restored, "")
								}
								v.status = "ボードを復元しました"
							})
							button("完全に削除", false, true, false).OnClick(func() {
								v.modal, v.purge, v.purgeName = "purge", []document.TrashedBoard{item}, item.Name
							})
						})
					}
				})
			})
			footer(func() {
				button("ゴミ箱を空にする", false, true, len(trashed) == 0).OnClick(func() {
					v.modal, v.purge, v.purgeName = "purge", trashed, ""
				})
				button("閉じる", false, false, false).OnClick(closeModal)
			})
		case "manuscript":
			panel.Label("この順で原稿を作る")
			if board := a.home.board; board != nil {
				a.canvasManuscriptDialog(c, pal, *board, button, header, footer)
			}
		case "transfer":
			panel.Label(fmt.Sprintf("「%s」を移動・コピー", v.modalBoard.Name))
			a.canvasTransferModal(c, pal, button, header, footer)
		case "purge":
			title := "ゴミ箱を空にする"
			if v.purgeName != "" {
				title = fmt.Sprintf("「%s」を完全に削除", v.purgeName)
			}
			panel.Label(title).Role(ui.RoleAlertDialog)
			header(title, "")
			label := "完全に削除"
			if len(v.purge) > 1 {
				label = fmt.Sprintf("%d枚を完全に削除", len(v.purge))
			}
			footer(func() {
				button("キャンセル", false, false, false).OnClick(func() { v.modal = "trash" })
				button(label, false, true, false).OnClick(func() {
					appTrash := ""
					if a.canvasOwner().statePath != "" {
						appTrash = document.TrashFolderFor(filepath.Dir(a.canvasOwner().statePath), a.project.Path)
					}
					deleted, err := document.PurgeTrashedCanvasBoards(v.purge, appTrash)
					a.home.trashedBoards = document.TrashedCanvasBoards(a.project.Path)
					v.modal, v.purge = "trash", nil
					switch {
					case err != nil:
						v.status = err.Error()
					case deleted == 1:
						v.status = "ボードを完全に削除しました"
					default:
						v.status = fmt.Sprintf("%d枚のボードを完全に削除しました", deleted)
					}
				})
			})
		}
	})
	if !open {
		v.modal = ""
	}
}
