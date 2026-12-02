package ticket

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

var (
	trashSVG = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16M9 7V4h6v3M7 7l1 13h8l1-13M10 11v5M14 11v5"/></svg>`))

	statusLabels = []string{"未着手", "進行中", "完了"}
	typeLabels   = []string{"Want", "課題", "シーン", "調査", "その他"}
)

func (p *Plugin) visibleTasksForStatus(status, query string) []Task {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []Task
	for _, task := range p.tasks {
		if task.DeletedAt != nil || task.Status != status {
			continue
		}
		if q != "" {
			hay := strings.ToLower(strings.Join([]string{
				task.Title, task.Details, task.Target, TypeLabel(task.Type),
			}, "\n"))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		out = append(out, task)
	}
	slices.SortStableFunc(out, func(a, b Task) int { return a.Order - b.Order })
	return out
}

func (p *Plugin) deletedTasks() []Task {
	var out []Task
	for _, task := range p.tasks {
		if task.DeletedAt != nil {
			out = append(out, task)
		}
	}
	slices.SortStableFunc(out, func(a, b Task) int {
		if *a.DeletedAt > *b.DeletedAt {
			return -1
		}
		if *a.DeletedAt < *b.DeletedAt {
			return 1
		}
		return 0
	})
	return out
}

func ticketBtn(c *ui.Context, label string, primary, danger, confirming bool) ui.Element {
	t := c.Theme()
	btn := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).
		MinHeight(32).Padding(0, 12).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	ink := t.Text
	switch {
	case primary:
		btn.Background(t.Accent).Border(1, t.Accent)
		ink = t.AccentText
		if btn.Hovered() || btn.Pressed() {
			btn.Opacity(.9)
		}
	case danger:
		ink = t.Danger
		if confirming {
			btn.Background(t.Danger.Alpha(.14)).Border(1, t.Danger)
		} else {
			btn.Border(1, t.Border)
			if btn.Hovered() || btn.Pressed() {
				btn.Background(t.Danger.Alpha(.12)).BorderColor(t.Danger)
			}
		}
	default:
		btn.Border(1, t.Border)
		if btn.Hovered() || btn.Pressed() {
			btn.Background(t.SurfaceHover)
		}
	}
	weight := 500
	if primary {
		weight = 700
	}
	return btn.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(weight).TextColor(ink).SingleLine().Role(ui.RoleNone)
	})
}

func (p *Plugin) renderBoardScreen(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	compact := width < 620
	deleted := p.deletedTasks()

	root := ui.Box(c.Key("ticket board root")).Fill().Background(t.Background)

	// Complete drag on pointer release anywhere on the board.
	_, pointerDown := root.PressedButton()
	if p.drag.pressed && !pointerDown {
		if p.drag.active && p.drag.taskID != "" && p.drag.hoverStatus != "" {
			if err := p.ReorderTask(p.drag.taskID, p.drag.hoverStatus, p.drag.hoverBefore); err != nil {
				p.boardMessage = err.Error()
			}
		}
		p.drag = dragState{}
	}
	if p.drag.pressed {
		p.drag.hoverStatus = ""
		p.drag.hoverBefore = ""
		if px, py, ok := root.PointerPosition(); ok {
			p.drag.pointerPos = ui.Point{X: px, Y: py}
			if !p.drag.active && math.Hypot(float64(px-p.drag.startPos.X), float64(py-p.drag.startPos.Y)) >= 5 {
				p.drag.active = true
			}
		}
	}

	root.Children(func() {
		padX := float32(14)
		if compact {
			padX = 8
		}
		ui.Column(c.Key("ticket board col")).Fill().Padding(10, padX, 12, padX).Gap(10).Children(func() {
			// Toolbar
			ui.Row(c.Key("ticket board toolbar")).FillWidth().MinHeight(34).Shrink(0).Gap(10).AlignItems(ui.Center).Children(func() {
				searchW := min(float32(320), max(float32(160), width*.42))
				ui.TextInputBase(c.Key("ticket board search"), &p.boardSearch).
					Label("チケットを検索").Placeholder("チケット名・詳細を検索").
					Width(searchW).Height(34).FontSize(13).Padding(0, 10).
					Radius(6).Border(1, t.Border).Background(t.Surface)

				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					if p.boardMessage != "" {
						ui.Text(c, p.boardMessage).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
					}
				})

				// Trash button with badge
				ui.Box(c.Key("ticket trash wrap")).Shrink(0).Children(func() {
					trashBtn := ui.ButtonBase(c.Key("ticket trash btn")).Role(ui.RoleButton).
						Label("ゴミ箱").Tooltip("ゴミ箱").
						Size(34, 34).Radius(6).Border(1, t.Border).
						AlignItems(ui.Center).Justify(ui.Center)
					if trashBtn.Hovered() || trashBtn.Pressed() {
						trashBtn.Background(t.SurfaceHover)
					}
					trashBtn.Children(func() {
						ui.Icon(c, trashSVG).Size(16, 16).TextColor(t.TextMuted)
					}).OnClick(func() {
						p.trashOpen = true
						p.trashConfirmPermanent = ""
					})
					if len(deleted) > 0 {
						ui.Box(c.Key("ticket trash badge")).Absolute().Top(-5).Right(-5).
							MinWidth(17).Height(17).Padding(0, 4).Radius(999).
							Background(t.Danger).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Text(c, strconv.Itoa(len(deleted))).FontSize(10).FontWeight(700).TextColor(ui.Hex("#ffffff")).Role(ui.RoleNone)
						})
					}
				})

				ticketBtn(c.Key("ticket reload btn"), "再読込", false, false, false).OnClick(func() {
					if err := p.Load(); err != nil {
						p.boardMessage = err.Error()
					} else {
						p.boardMessage = "プロジェクトのチケットを再読み込みしました。"
					}
				})
			})

			// Columns area (horizontal scroll for narrow windows)
			ui.Scroll(c.Key("ticket columns scroll")).Grow(1).MinHeight(0).FillWidth().
				ScrollbarAxes(true, false).Children(func() {
				ui.Row(c.Key("ticket columns")).FillHeight().MinHeight(0).Gap(10).AlignItems(ui.Start).Children(func() {
					colW := float32(292)
					if compact {
						colW = min(292, max(220, width-28))
					}
					for _, status := range StatusOrder {
						p.renderBoardColumn(c, status, colW)
					}
				})
			})
		})

		if p.trashOpen {
			p.renderTrashModal(c, deleted)
		}
	})
}

func (p *Plugin) renderBoardColumn(c *ui.Context, status string, colW float32) {
	t := c.Theme()
	tasks := p.visibleTasksForStatus(status, p.boardSearch)

	colBg := t.Surface
	colBorder := t.Border
	col := ui.Column(c.Key("ticket col "+status)).Width(colW).Shrink(0).MaxHeight(10000).FillHeight().
		Radius(8).Border(1, colBorder).Background(colBg).Clip()

	if p.drag.active && col.Hovered() {
		p.drag.hoverStatus = status
		col.BorderColor(t.Accent).Background(t.Accent.Alpha(.10))
	}

	col.Children(func() {
		// Column header
		ui.Row(c.Key("col head "+status)).FillWidth().Height(44).Shrink(0).
			Padding(0, 12).Gap(10).AlignItems(ui.Center).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, StatusLabel(status)).FontSize(14).FontWeight(700).TextColor(t.Text).Grow(1)
			ui.Box(c).MinWidth(24).Height(21).Padding(0, 6).Radius(999).
				Background(t.Background).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, strconv.Itoa(len(tasks))).FontSize(12).TextColor(t.TextMuted)
			})
		})

		// Card list
		ui.Scroll(c.Key("col list "+status)).Grow(1).MinHeight(0).FillWidth().
			ScrollbarAxes(false, true).Children(func() {
			ui.Column(c).FillWidth().Padding(8).Gap(7).Children(func() {
				if len(tasks) == 0 {
					emptyMsg := "カードはありません"
					if strings.TrimSpace(p.boardSearch) != "" {
						emptyMsg = "一致するカードはありません"
					}
					ui.Text(c, emptyMsg).FontSize(12).TextColor(t.TextMuted).
						FillWidth().TextAlign(ui.Center).Padding(14, 8)
					return
				}
				for _, task := range tasks {
					p.renderBoardCard(c, task, status)
				}
			})
		})

		// Column footer ("＋ カードを追加")
		ui.Box(c.Key("col foot "+status)).FillWidth().Padding(0, 8, 8, 8).Shrink(0).Children(func() {
			addBtn := ui.ButtonBase(c.Key("add card "+status)).Role(ui.RoleButton).
				Label(StatusLabel(status)+"にカードを追加").
				FillWidth().Height(30).Padding(0, 10).Radius(6).AlignItems(ui.Center).Justify(ui.Start)
			if addBtn.Hovered() || addBtn.Pressed() {
				addBtn.Background(t.SurfaceHover)
			}
			addBtn.Children(func() {
				ui.Text(c, "＋ カードを追加").FontSize(13).TextColor(t.TextMuted).Role(ui.RoleNone)
			}).OnClick(func() {
				_ = p.OpenEditor(EditorRequest{Status: status})
			})
		})
	})
}

func (p *Plugin) renderBoardCard(c *ui.Context, task Task, status string) {
	t := c.Theme()
	tk := task
	isDragging := p.drag.active && p.drag.taskID == tk.ID

	// Drop target line before this card when dragging another card over it.
	cardWrap := ui.Column(c.Key("ticket card " + tk.ID)).FillWidth().Gap(3)
	if p.drag.active && p.drag.taskID != tk.ID && cardWrap.Hovered() {
		p.drag.hoverStatus = status
		p.drag.hoverBefore = tk.ID
		ui.Box(c.Key("drop line " + tk.ID)).FillWidth().Height(2).Radius(1).Background(t.Accent)
	}

	cardWrap.Children(func() {
		card := ui.Column(c.Key("card box "+tk.ID)).FillWidth().Padding(9, 10).Gap(6).
			Radius(6).Border(1, t.Border).Background(t.Background).Cursor(ui.CursorPointer)
		if isDragging {
			card.Opacity(.45)
		} else if card.Hovered() {
			card.Background(t.SurfaceHover).BorderColor(t.Accent.Alpha(.5))
		}

		// Track pointer press for drag-and-drop; handle click on release if not dragged.
		card.ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
				p.drag = dragState{
					pressed:  true,
					taskID:   tk.ID,
					startPos: ui.Point{X: ev.X, Y: ev.Y},
				}
			}
		})

		actionClicked := false
		card.Children(func() {
			titleRow := fmt.Sprintf("%s %s", tk.Label(), tk.Title)
			ui.Text(c, titleRow).FontSize(14).FontWeight(680).LineHeight(1.45).TextColor(t.Text)
			if strings.TrimSpace(tk.Details) != "" {
				ui.Text(c, tk.Details).FontSize(12.5).LineHeight(1.55).TextColor(t.TextMuted).MaxLines(4).Ellipsis("…")
			}

			var metaParts []string
			metaParts = append(metaParts, TypeLabel(tk.Type))
			if strings.TrimSpace(tk.Target) != "" {
				metaParts = append(metaParts, tk.Target)
			}
			metaParts = append(metaParts, "更新 "+formatDateJP(tk.UpdatedAt))
			ui.Text(c, strings.Join(metaParts, " · ")).FontSize(11).TextColor(t.TextMuted)

			statusIdx := slices.Index(StatusOrder, status)
			ui.Row(c.Key("card actions " + tk.ID)).FillWidth().Gap(5).Wrap().Children(func() {
				if statusIdx > 0 {
					prevStatus := StatusOrder[statusIdx-1]
					prevBtn := ui.ButtonBase(c.Key("prev "+tk.ID)).Role(ui.RoleButton).
						Label(StatusLabel(prevStatus)+"へ移動").Tooltip(StatusLabel(prevStatus)+"へ移動").
						Height(28).Padding(0, 9).Radius(5).Border(1, t.Border).AlignItems(ui.Center)
					if prevBtn.Hovered() || prevBtn.Pressed() {
						prevBtn.Background(t.SurfaceHover)
					}
					prevBtn.Children(func() {
						ui.Text(c, "←").FontSize(12).TextColor(t.TextMuted).Role(ui.RoleNone)
					}).OnClick(func() {
						actionClicked = true
						p.drag = dragState{}
						if err := p.MoveTask(tk.ID, prevStatus); err != nil {
							p.boardMessage = err.Error()
						}
					})
				}
				if statusIdx >= 0 && statusIdx < len(StatusOrder)-1 {
					nextStatus := StatusOrder[statusIdx+1]
					nextLabel := "次へ →"
					if status == StatusDoing {
						nextLabel = "完了"
					}
					nextBtn := ui.ButtonBase(c.Key("next "+tk.ID)).Role(ui.RoleButton).
						Label(tk.Title+"を"+nextLabel).
						Height(28).Padding(0, 9).Radius(5).Border(1, t.Border).AlignItems(ui.Center)
					if nextBtn.Hovered() || nextBtn.Pressed() {
						nextBtn.Background(t.SurfaceHover)
					}
					nextBtn.Children(func() {
						ui.Text(c, nextLabel).FontSize(12).TextColor(t.Text).Role(ui.RoleNone)
					}).OnClick(func() {
						actionClicked = true
						p.drag = dragState{}
						if err := p.MoveTask(tk.ID, nextStatus); err != nil {
							p.boardMessage = err.Error()
						}
					})
				}
			})
		})

		if card.Clicked() && !actionClicked && !p.drag.active {
			p.drag = dragState{}
			_ = p.OpenEditor(EditorRequest{TaskID: tk.ID})
		}
	})
}

func (p *Plugin) renderTrashModal(c *ui.Context, deleted []Task) {
	t := c.Theme()
	width, height := c.Size()
	backdrop := ui.Box(c.Key("ticket trash backdrop")).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(20).
		Background(ui.Hex("#000000").Alpha(.38)).AlignItems(ui.Center).Justify(ui.Center).Padding(20)
	if backdrop.OverlayShortcut(0, ui.KeyEscape) {
		p.trashOpen = false
		return
	}
	backdrop.Children(func() {
		modal := ui.Column(c.Key("ticket trash modal")).
			Width(min(560, max(300, width-32))).
			MaxHeight(min(680, max(240, height-48))).
			Radius(10).Border(1, t.Border).Background(t.Surface).Clip().
			Role(ui.RoleDialog).Label("削除したチケット")
		modal.Pressed()
		modal.Children(func() {
			ui.Row(c).FillWidth().Height(50).Shrink(0).Padding(0, 16).AlignItems(ui.Center).
				BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
				ui.Text(c, "ゴミ箱").FontSize(15).FontWeight(700).TextColor(t.Text).Grow(1)
				ticketBtn(c.Key("trash close"), "閉じる", false, false, false).OnClick(func() {
					p.trashOpen = false
				})
			})
			ui.Scroll(c.Key("trash scroll")).Shrink(1).MinHeight(0).FillWidth().Padding(14, 16).Children(func() {
				if len(deleted) == 0 {
					ui.Text(c, "削除したチケットはありません。").FontSize(13).TextColor(t.TextMuted).
						FillWidth().TextAlign(ui.Center).Padding(28, 12)
					return
				}
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					for _, task := range deleted {
						tk := task
						ui.Row(c.Key("trash item "+tk.ID)).FillWidth().Padding(10).Gap(10).AlignItems(ui.Center).
							Radius(8).Border(1, t.Border).Background(t.Background).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, fmt.Sprintf("%s %s", tk.Label(), tk.Title)).FontSize(13).FontWeight(650).TextColor(t.Text)
								ui.Text(c, "削除 "+formatDateJP(*tk.DeletedAt)).FontSize(11).TextColor(t.TextMuted)
							})
							ui.Row(c).Gap(6).Shrink(0).Children(func() {
								ticketBtn(c.Key("restore "+tk.ID), "復旧", false, false, false).OnClick(func() {
									if err := p.RestoreTask(tk.ID); err != nil {
										p.boardMessage = err.Error()
									} else {
										p.boardMessage = tk.Label() + "を復旧しました。"
									}
								})
								confirming := p.trashConfirmPermanent == tk.ID
								delLabel := "完全削除"
								if confirming {
									delLabel = "もう一度押す"
								}
								ticketBtn(c.Key("perm "+tk.ID), delLabel, false, true, confirming).OnClick(func() {
									if !confirming {
										p.trashConfirmPermanent = tk.ID
										return
									}
									p.trashConfirmPermanent = ""
									if err := p.PermanentDeleteTask(tk.ID); err != nil {
										p.boardMessage = err.Error()
									} else {
										p.boardMessage = tk.Label() + "を完全に削除しました。"
									}
								})
							})
						})
					}
				})
			})
		})
	})
}

func (p *Plugin) renderToolView(c *ui.Context, status string, allowCreate bool) {
	t := c.Theme()
	all := p.visibleTasksForStatus(status, "")
	visible := all
	if len(visible) > 20 {
		visible = visible[:20]
	}

	ui.Scroll(c.Key("ticket tool scroll "+status)).Grow(1).MinHeight(0).FillWidth().
		ScrollbarAxes(false, true).Children(func() {
		ui.Column(c.Key("ticket tool "+status)).FillWidth().Padding(10, 12, 12, 12).Gap(10).Children(func() {
			// Header
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, StatusLabel(status)).FontSize(14).FontWeight(700).TextColor(t.Text).Grow(1)
				ui.Box(c).MinWidth(28).Padding(2, 7).Radius(999).
					Border(1, t.Border).Background(t.Surface).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, strconv.Itoa(len(all))).FontSize(12).TextColor(t.TextMuted)
				})
			})

			if allowCreate {
				ui.Box(c.Key("ticket quick create box")).FillWidth().Padding(10).
					Radius(8).Border(1, t.Border).Background(t.Surface).Children(func() {
					ticketBtn(c.Key("ticket quick create btn"), "チケットを作成", true, false, false).FillWidth().OnClick(func() {
						_ = p.OpenEditor(EditorRequest{Status: status})
					})
				})
			}

			if msg := p.toolMessage[status]; msg != "" {
				ui.Text(c, msg).FontSize(12).TextColor(t.TextMuted)
			}

			if len(visible) == 0 {
				ui.Box(c).FillWidth().Padding(24, 10).Radius(8).Border(1, t.Border).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, StatusLabel(status)+"のチケットはありません。").FontSize(12).TextColor(t.TextMuted)
				})
				return
			}

			ui.Column(c).FillWidth().Gap(7).Children(func() {
				for _, task := range visible {
					tk := task
					item := ui.Column(c.Key("quick item "+tk.ID)).FillWidth().Padding(9).Gap(6).
						Radius(8).Border(1, t.Border).Background(t.Surface)
					if item.Hovered() {
						item.Background(t.SurfaceHover)
					}
					selectInteracted := false
					item.Children(func() {
						openBtn := ui.ButtonBase(c.Key("quick open " + tk.ID)).Role(ui.RoleButton).
							Label(fmt.Sprintf("%s %s", tk.Label(), tk.Title)).
							FillWidth().Column().Gap(4).AlignItems(ui.Start)
						openBtn.Children(func() {
							ui.Text(c, fmt.Sprintf("%s %s", tk.Label(), tk.Title)).
								FontSize(14).FontWeight(650).LineHeight(1.45).TextColor(t.Text).Role(ui.RoleNone)
							if strings.TrimSpace(tk.Details) != "" {
								ui.Text(c, tk.Details).FontSize(12.5).LineHeight(1.5).TextColor(t.TextMuted).MaxLines(3).Ellipsis("…").Role(ui.RoleNone)
							}
							ui.Text(c, "更新 "+formatDateJP(tk.UpdatedAt)).FontSize(11).TextColor(t.TextMuted).Role(ui.RoleNone)
						}).OnClick(func() {
							if !selectInteracted {
								_ = p.OpenEditor(EditorRequest{TaskID: tk.ID})
							}
						})

						curLabel := StatusLabel(tk.Status)
						sel := ui.Select(c.Key("quick status "+tk.ID), &curLabel, statusLabels).
							Label(tk.Title + "の状態").FillWidth()
						if sel.Changed() {
							selectInteracted = true
							nextStatus := StatusFromLabel(curLabel)
							if err := p.MoveTask(tk.ID, nextStatus); err != nil {
								p.toolMessage[status] = err.Error()
							} else {
								p.toolMessage[status] = fmt.Sprintf("「%s」の状態を変更しました。", tk.Title)
							}
						}
					})
				}
			})
		})
	})
}

func (p *Plugin) renderDetailModal(c *ui.Context) {
	t := c.Theme()
	width, _ := c.Size()
	narrow := width < 640
	f := &p.form

	closeModal := func() {
		f.editingID = ""
		f.message = ""
		f.confirmDelete = false
		if p.host != nil {
			p.host.CloseModal("ticket-detail")
		}
	}

	ui.Column(c.Key("ticket detail modal")).FillWidth().MinHeight(0).Children(func() {
		// Header
		ui.Row(c.Key("td head")).FillWidth().Height(52).Shrink(0).Padding(0, 20).Gap(12).AlignItems(ui.Center).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, "チケット詳細").FontSize(15).FontWeight(700).TextColor(t.Text).Grow(1).Role(ui.RoleHeading)
			ui.Text(c, f.numberLabel).FontSize(13).FontWeight(700).TextColor(t.Accent)
		})

		// Body
		ui.Scroll(c.Key("td body")).Shrink(1).MinHeight(0).FillWidth().
			ScrollbarAxes(false, true).Children(func() {
			ui.Column(c).FillWidth().Padding(16, 20).Gap(14).Children(func() {
				// Title
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, "タイトル").FontSize(12).FontWeight(650).TextColor(t.TextMuted)
					titleInput := ui.TextInputBase(c.Key("td title"), &f.title).
						Label("タイトル").FillWidth().Height(38).FontSize(13).Padding(0, 11).
						Radius(6).Border(1, t.Border).Background(t.Background)
					if f.focusTitle {
						titleInput.AutoFocus()
						f.focusTitle = false
					}
				})

				// Type / Status / Target
				renderMetaFields := func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, "種別").FontSize(12).FontWeight(650).TextColor(t.TextMuted)
						ui.Select(c.Key("td type"), &f.typeLabel, typeLabels).Label("種別").FillWidth()
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, "状態").FontSize(12).FontWeight(650).TextColor(t.TextMuted)
						ui.Select(c.Key("td status"), &f.statusLabel, statusLabels).Label("状態").FillWidth()
					})
					targetCol := ui.Column(c).MinWidth(0).Gap(6)
					if narrow {
						targetCol.FillWidth()
					} else {
						targetCol.Grow(1.5)
					}
					targetCol.Children(func() {
						ui.Text(c, "対象").FontSize(12).FontWeight(650).TextColor(t.TextMuted)
						ui.TextInputBase(c.Key("td target"), &f.target).
							Label("対象").Placeholder("章・人物・テーマなど").
							FillWidth().Height(36).FontSize(13).Padding(0, 10).
							Radius(6).Border(1, t.Border).Background(t.Background)
					})
				}
				if narrow {
					ui.Column(c).FillWidth().Gap(10).Children(renderMetaFields)
				} else {
					ui.Row(c).FillWidth().Gap(12).Children(renderMetaFields)
				}

				// Details
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					ui.Text(c, "詳細").FontSize(12).FontWeight(650).TextColor(t.TextMuted)
					ui.TextArea(c.Key("td details"), &f.details).
						Label("詳細").Placeholder("Want、課題、検討内容、選択した本文など").
						FillWidth().Height(180).FontSize(13).LineHeight(1.6)
				})

				// Current ticket checkbox
				ui.Checkbox(c.Key("td current"), &f.makeCurrent, "このチケットを「現在のチケット」にする")

				if f.message != "" {
					ui.Text(c, f.message).FontSize(12).TextColor(t.Danger)
				}
			})
		})

		// Footer
		ui.Row(c.Key("td foot")).FillWidth().Padding(12, 20).Gap(8).AlignItems(ui.Center).
			BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Shrink(0).Children(func() {
			if f.editingID != "" {
				delLabel := "削除"
				if f.confirmDelete {
					delLabel = "もう一度押して削除"
				}
				ticketBtn(c.Key("td delete"), delLabel, false, true, f.confirmDelete).OnClick(func() {
					if !f.confirmDelete {
						f.confirmDelete = true
						return
					}
					if err := p.SoftDeleteTask(f.editingID); err != nil {
						f.message = err.Error()
						return
					}
					p.boardMessage = "チケットをゴミ箱へ移動しました。"
					closeModal()
				})
			}
			ui.Box(c).Grow(1)
			ticketBtn(c.Key("td cancel"), "キャンセル", false, false, false).OnClick(closeModal)
			ticketBtn(c.Key("td save"), "保存", true, false, false).OnClick(func() {
				title := strings.TrimSpace(f.title)
				if title == "" {
					f.message = "タイトルを入力してください。"
					f.focusTitle = true
					return
				}
				typ := TypeFromLabel(f.typeLabel)
				st := StatusFromLabel(f.statusLabel)
				var saved Task
				var err error
				if f.editingID != "" {
					saved, err = p.UpdateTask(f.editingID, title, typ, st, f.target, f.details)
				} else {
					saved, err = p.CreateTask(title, typ, st, f.target, f.details)
				}
				if err != nil {
					f.message = err.Error()
					return
				}
				if f.makeCurrent {
					_ = p.SetCurrentTicket(saved.ID)
				} else if p.currentTicketID == saved.ID {
					_ = p.SetCurrentTicket("")
				}
				p.boardMessage = saved.Label() + "を保存しました。"
				closeModal()
			})
		})
	})
}
