package main

import (
	"fmt"
	"path/filepath"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// boardDrag carries a board in the board menu, to reorder it.
type boardDrag struct{ id string }

// canvasBoardTitle is the board's name, opening the board menu
// (canvasBoardMenu): each board with a grip to drag it, its name to open it,
// and buttons to move it up, down or to the trash.
func (a *application) canvasBoardTitle(pal canvasColors, disabled bool) {
	v := &a.home.view
	board := a.home.board
	name := "ボードがありません"
	if board != nil {
		name = board.Name
	}
	title := ui.ButtonBase().Key("board title").Label("ボードを切り替え").Tooltip(name).Style(s.Grow(1), s.MinWidth(0), s.Height(34), s.Padding(0, 10), s.Justify(s.Start), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder), buttonRadius(4), s.Background(pal.titleBg)).
		Disabled(disabled || len(a.home.boards) == 0).Expanded(v.boardMenu)
	title.Children(func() {
		ui.Text(name).Style(s.FontSize(12), s.TextColor(pal.text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
	})
	title.OnClick(func() {
		v.boardMenu = !v.boardMenu
		a.bumpScreen()
	})
	if !v.boardMenu {
		return
	}
	boards := a.home.boards
	canTransfer := a.project != nil && len(document.LibraryTransferDestinations(a.project.Path)) > 0
	openSig := bindDialogOpen(&v.boardMenu, a.bumpScreen)
	ui.PopoverBase(title, openSig, func(menu ui.Element) {
		menu.Key("board menu").Label("ボード一覧").Role(ui.RoleMenu).Style(
			s.Width(360), s.MaxHeight(320), s.Padding(6), s.Gap(2),
			s.Background(pal.inspectorBg), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder),
			s.Radius(4), s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 42, Spread: 0, Color: pal.shadow}),
		)
		ui.ScrollView().Key("board list").Style(s.MinHeight(0), s.Shrink(1)).TrackScroll(a.scrollState("canvas:boards")).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for i, item := range boards {
					a.canvasBoardMenuItem(pal, boards, i, item, board != nil && samePath(item.Path, board.Path), canTransfer)
				}
			})
		})
	})
}

func (a *application) canvasBoardMenuItem(pal canvasColors, boards []document.CanvasBoardInfo, index int, item document.CanvasBoardInfo, active, canTransfer bool) {
	v := &a.home.view
	rowAttrs := []s.Attr{s.Width(s.Fill), s.Height(32), s.Gap(2), s.Align(s.Center), buttonRadius(4)}
	if active {
		rowAttrs = append(rowAttrs, s.Background(pal.controlHover))
	} else {
		rowAttrs = append(rowAttrs, s.Hover(s.Background(pal.controlHover)))
	}
	row := ui.Row().Key("board:" + item.Path).Style(rowAttrs...)
	row.OnDrop(func(dropped boardDrag, at ui.Point) {
		if dropped.id == item.BoardID() {
			return
		}
		y := at.Y - row.LayoutBounds().Y
		a.reorderBoards(boards, dropped.id, item.BoardID(), y >= 16)
	})
	row.Children(func() {
		grip := ui.Box().Key("grip").Style(s.Width(22), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorGrab)).Tooltip("ドラッグして並び替え").
			Drag(boardDrag{item.BoardID()})
		grip.Children(func() {
			ui.Icon(canvasGlyphs["grip"]).Style(s.Width(15), s.Height(15), s.TextColor(pal.textSecondary.Alpha(.8)))
		})
		selectAttrs := []s.Attr{s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(0, 8), s.Justify(s.Start), buttonRadius(4)}
		if active {
			selectAttrs = append(selectAttrs, s.TextColor(pal.text))
		} else {
			selectAttrs = append(selectAttrs, s.TextColor(pal.textSecondary), s.Hover(s.TextColor(pal.text)))
		}
		ui.ButtonBase().Key("select").Role(ui.RoleMenuItem).Label(item.Name).Tooltip(item.Name).Style(selectAttrs...).AccessSelected(active).
			OnClick(func() {
				v.boardMenu = false
				a.openIdeaBoard(item, "")
				a.bumpScreen()
			}).Children(func() {
			ui.Text(item.Name).Style(s.FontSize(12), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
		})
		ui.Row().Key("actions").Style(s.NoShrink(true), s.Padding(0, 3, 0, 0), s.Align(s.Center)).Children(func() {
			action := func(label, tip, icon string, disabled, danger bool) ui.Element {
				attrs := []s.Attr{s.Width(26), s.Height(26), buttonRadius(3), s.TextColor(pal.textSecondary.Alpha(.8))}
				if !disabled {
					if danger {
						dangerInk := s.Hex(cmpOr(a.canvasOwner().palette.def.danger, "#b64141"))
						attrs = append(attrs, s.Hover(s.Background(dangerInk.Alpha(.16)), s.TextColor(dangerInk)))
					} else {
						attrs = append(attrs, s.Hover(s.Background(pal.text.Alpha(.09)), s.TextColor(pal.text)))
					}
				} else {
					attrs = append(attrs, s.Opacity(float32(.25)))
				}
				button := ui.ButtonBase().Key(label).Label(label).Tooltip(tip).Style(attrs...).Disabled(disabled)
				return button.Children(func() {
					ui.Icon(canvasGlyphs[icon]).Style(s.Width(15), s.Height(15))
				})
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
				OnClick(func() {
					v.modal, v.modalBoard, v.boardMenu = "delete", item, false
					a.bumpScreen()
				})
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
	a.bumpScreen()
}

// trashBoard moves a board to the trash; the shown one gives way to the board
// at its place, as trashBoardAndRefresh.
func (a *application) trashBoard(board document.CanvasBoardInfo) {
	v := &a.home.view
	index := slices.IndexFunc(a.home.boards, func(item document.CanvasBoardInfo) bool { return samePath(item.Path, board.Path) })
	if err := document.TrashCanvasBoard(board); err != nil {
		v.status = err.Error()
		a.bumpScreen()
		return
	}
	a.home.boards = document.CanvasBoards(a.project.Path)
	if current := a.home.board; current == nil || !samePath(current.Path, board.Path) {
		v.status = "ボードをゴミ箱へ移動しました"
		a.bumpScreen()
		return
	}
	if len(a.home.boards) == 0 {
		a.home.board, a.home.boardSelection, a.home.boardEdge = nil, nil, ""
		a.home.boardUndo, a.home.boardRedo = nil, nil
		v.status = "ボードをゴミ箱へ移動しました"
		v.bumpSelection()
		a.bumpScreen()
		return
	}
	a.openIdeaBoard(a.home.boards[min(max(index, 0), len(a.home.boards)-1)], "")
}

// canvasModals are the fixed Then's canvasRenameModal family: renaming and
// creating a board, moving one to the trash, the trash, and deleting from it.
func (a *application) canvasModals(pal canvasColors) {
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
	danger := s.Hex(cmpOr(a.canvasOwner().palette.def.danger, "#b64141"))
	button := func(label string, primary, isDanger, disabled bool) ui.Element {
		borderCol := pal.toolbarBorder
		bgCol := pal.toolbarControl
		ink := pal.text
		switch {
		case primary:
			borderCol, bgCol, ink = pal.accent, pal.accent, pal.accentText
		case isDanger && !disabled:
			borderCol = danger.Mix(pal.toolbarBorder, .4)
			bgCol = danger.Mix(pal.toolbarControl, .86)
			ink = danger
		}
		attrs := []s.Attr{
			s.Height(32), s.MinWidth(72), s.Padding(0, 12), buttonRadius(5),
			s.BorderWidth(1), s.BorderColor(borderCol), s.Background(bgCol),
		}
		if disabled {
			attrs = append(attrs, s.Opacity(float32(.5)))
		}
		b := ui.ButtonBase().Key("modal:" + label).Label(label).Style(attrs...).Disabled(disabled)
		return b.Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.TextColor(ink)).Role(ui.RoleNone)
		})
	}
	closeModal := func() {
		v.modal = ""
		a.bumpScreen()
	}
	header := func(title, sub string) {
		ui.Row().Key("modal header").Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Column().Style(s.Gap(3), s.MinWidth(0)).Children(func() {
				ui.Text(title).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(pal.text)).Role(ui.RoleHeading)
				if sub != "" {
					ui.Text(sub).Style(s.FontSize(11), s.TextColor(pal.textSecondary))
				}
			})
			ui.ButtonBase().Key("close").Label("閉じる").Style(s.Width(32), s.Height(32), buttonRadius(5), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder), s.Background(pal.toolbarControl)).OnClick(closeModal).Children(func() {
				ui.Text("×").Style(s.FontSize(18), s.TextColor(pal.text))
			})
		})
	}
	footer := func(body func()) {
		ui.Row().Key("modal footer").Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(body)
	}
	nameField := func(submit func()) {
		ui.Column().Key("name field").Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("名前").Style(s.FontSize(12), s.TextColor(pal.textSecondary))
			input := ui.TextInput(bindField(&v.modalDraft)).OnSubmit(submit)
			input.Key("name").Label("名前").Style(s.Width(s.Fill), s.Height(36), s.FontSize(13), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder), s.Radius(4), s.Background(pal.titleBg))
			if v.focusEdit {
				input.AutoFocus()
				v.focusEdit = false
			}
		})
	}
	openSig := bindDialogOpen(&open, closeModal)
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Hex("#000000").Alpha(.32)))
		panel.Key("canvas modal "+v.modal).Style(
			s.Width(width), s.Padding(14), s.Gap(14),
			s.Background(pal.inspectorBg), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder),
			s.Radius(4), s.Shadow(s.BoxShadow{X: 0, Y: 22, Blur: 60, Spread: 0, Color: pal.shadow}),
		)
		switch v.modal {
		case "rename":
			panel.Label("ボード名を変更")
			rename := func() {
				v.modal = ""
				board := a.home.board
				if board == nil || v.modalDraft == board.Name {
					a.bumpScreen()
					return
				}
				updated, err := board.Rename(v.modalDraft)
				if err != nil {
					v.status = err.Error()
					a.bumpScreen()
					return
				}
				a.commitBoard(*board, updated, nil)
				a.home.boards = document.CanvasBoards(a.project.Path)
				a.bumpScreen()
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
					a.bumpScreen()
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
			ui.Textf("「%s」をゴミ箱へ移動します。あとでゴミ箱から復元できます。", v.modalBoard.Name).
				Style(s.FontSize(12), s.LineHeight(1.7), s.TextColor(pal.textSecondary), s.Width(s.Fill))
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
			ui.ScrollView().Key("trash list").Style(s.Width(s.Fill), s.MaxHeight(320)).TrackScroll(a.scrollState("canvas:trash")).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					if len(trashed) == 0 {
						ui.Text("ゴミ箱は空です。").Style(s.FontSize(12), s.TextColor(pal.textSecondary))
					}
					for _, item := range trashed {
						ui.Row().Key(item.TrashID).Style(s.Width(s.Fill), s.Gap(8), s.Padding(8), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder), s.Radius(4)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
								ui.Text(item.Name).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(pal.text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
								ui.Textf("%d/%d %02d:%02d ・ カード %d件", int(item.DeletedAt.Month()), item.DeletedAt.Day(),
									item.DeletedAt.Hour(), item.DeletedAt.Minute(), item.Cards).Style(s.FontSize(11), s.TextColor(pal.textSecondary))
							})
							button("復元", false, false, false).OnClick(func() {
								restored, err := document.RestoreCanvasBoard(a.project.Path, item)
								if err != nil {
									v.status = err.Error()
									a.bumpScreen()
									return
								}
								a.home.trashedBoards = document.TrashedCanvasBoards(a.project.Path)
								a.home.boards = document.CanvasBoards(a.project.Path)
								if a.home.board == nil {
									a.openIdeaBoard(restored, "")
								}
								v.status = "ボードを復元しました"
								a.bumpScreen()
							})
							button("完全に削除", false, true, false).OnClick(func() {
								v.modal, v.purge, v.purgeName = "purge", []document.TrashedBoard{item}, item.Name
								a.bumpScreen()
							})
						})
					}
				})
			})
			footer(func() {
				button("ゴミ箱を空にする", false, true, len(trashed) == 0).OnClick(func() {
					v.modal, v.purge, v.purgeName = "purge", trashed, ""
					a.bumpScreen()
				})
				button("閉じる", false, false, false).OnClick(closeModal)
			})
		case "manuscript":
			panel.Label("この順で原稿を作る")
			if board := a.home.board; board != nil {
				a.canvasManuscriptDialog(pal, *board, button, header, footer)
			}
		case "transfer":
			panel.Label(fmt.Sprintf("「%s」を移動・コピー", v.modalBoard.Name))
			a.canvasTransferModal(pal, button, header, footer)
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
				button("キャンセル", false, false, false).OnClick(func() { v.modal = "trash"; a.bumpScreen() })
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
					a.bumpScreen()
				})
			})
		}
	})
}
