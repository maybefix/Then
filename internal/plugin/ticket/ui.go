package ticket

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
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

func ticketBtn(label string, primary, danger, confirming bool) ui.Element {
	attrs := []s.Attr{
		s.MinHeight(32), s.Padding(0, 12), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	}
	ink := s.Palette.Text
	switch {
	case primary:
		attrs = append(attrs,
			s.Background(s.Palette.Accent), s.BorderWidth(1), s.BorderColor(s.Palette.Accent),
			s.Hover(s.Opacity(.9)), s.Pressed(s.Opacity(.9)),
		)
		ink = s.Palette.AccentText
	case danger:
		ink = s.Palette.Danger
		if confirming {
			attrs = append(attrs, s.Background(s.Palette.Danger.Alpha(.14)), s.BorderWidth(1), s.BorderColor(s.Palette.Danger))
		} else {
			attrs = append(attrs,
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Hover(s.Background(s.Palette.Danger.Alpha(.12)), s.BorderColor(s.Palette.Danger)),
				s.Pressed(s.Background(s.Palette.Danger.Alpha(.12)), s.BorderColor(s.Palette.Danger)),
			)
		}
	default:
		attrs = append(attrs,
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.Background(s.Palette.SurfaceHover)),
			s.Pressed(s.Background(s.Palette.SurfaceHover)),
		)
	}
	weight := s.Weight(500)
	if primary {
		weight = s.Weight(700)
	}
	return ui.ButtonBase().Role(ui.RoleButton).Label(label).
		Style(attrs...).
		Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(ink), s.SingleLine(true)).Role(ui.RoleNone)
		})
}

func (p *Plugin) updateDragHover(pt ui.Point) {
	p.drag.hoverStatus = ""
	p.drag.hoverBefore = ""
	for _, status := range StatusOrder {
		if el, ok := p.colEls[status]; ok && el.Valid() && el.Bounds().Contains(pt) {
			p.drag.hoverStatus = status
			for _, tk := range p.visibleTasksForStatus(status, p.boardSearchSig.Peek()) {
				if tk.ID == p.drag.taskID {
					continue
				}
				if cel, ok := p.cardEls[tk.ID]; ok && cel.Valid() && cel.Bounds().Contains(pt) {
					p.drag.hoverBefore = tk.ID
					break
				}
			}
			break
		}
	}
}

func (p *Plugin) renderBoardScreen() {
	p.ensureSignals()
	c := ui.Current()
	winSize := c.Size()

	ui.Box().Key("ticket board root").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Column().Key("ticket board col").Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Gap(10),
			s.Dynamic(func() s.Attr {
				padX := float32(14)
				if winSize.Get().Width < 620 {
					padX = 8
				}
				return s.Padding(10, padX, 12, padX)
			}),
		).Children(func() {
			// Toolbar
			ui.Row().Key("ticket board toolbar").Style(s.Width(s.Fill), s.MinHeight(34), s.NoShrink(true), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.TextInputBase(p.boardSearchSig).
					Placeholder("チケット名・詳細を検索").
					Key("ticket board search").
					Label("チケットを検索").
					Style(
						s.Dynamic(func() s.Attr {
							w := min(float32(320), max(float32(160), winSize.Get().Width*.42))
							return s.Width(w)
						}),
						s.Height(34), s.FontSize(13), s.Padding(0, 10), s.Radius(6),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
					)

				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Dynamic(func() {
						_ = p.uiRev.Get()
						if p.boardMessage != "" {
							ui.Text(p.boardMessage).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
						}
					})
				})

				// Trash button with badge
				ui.Box().Key("ticket trash wrap").Style(s.NoShrink(true)).Children(func() {
					ui.ButtonBase().Key("ticket trash btn").Role(ui.RoleButton).
						Label("ゴミ箱").Tooltip("ゴミ箱").
						Style(
							s.Width(34), s.Height(34), s.Radius(6),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border),
							s.Align(s.Center), s.Justify(s.Center),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
							s.Pressed(s.Background(s.Palette.SurfaceHover)),
						).
						Children(func() {
							ui.Icon(trashSVG).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
						}).
						OnClick(func() {
							p.trashOpen = true
							p.trashConfirmPermanent = ""
							p.bumpUI()
						})
					ui.Dynamic(func() {
						_ = p.uiRev.Get()
						deleted := p.deletedTasks()
						if len(deleted) > 0 {
							ui.Box().Key("ticket trash badge").Style(
								s.Position(s.Absolute), s.Top(-5), s.Right(-5),
								s.MinWidth(17), s.Height(17), s.Padding(0, 4), s.Radius(999),
								s.Background(s.Palette.Danger), s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Text(strconv.Itoa(len(deleted))).Style(s.FontSize(10), s.FontWeight(700), s.TextColor(s.Hex("#ffffff"))).Role(ui.RoleNone)
							})
						}
					})
				})

				ticketBtn("再読込", false, false, false).Key("ticket reload btn").OnClick(func() {
					if err := p.Load(); err != nil {
						p.boardMessage = err.Error()
					} else {
						p.boardMessage = "プロジェクトのチケットを再読み込みしました。"
					}
					p.bumpUI()
				})
			})

			// Columns area (horizontal scroll for narrow windows)
			ui.ScrollView().Key("ticket columns scroll").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Direction(s.Horizontal), s.Overflow(s.ScrollX)).
				ScrollbarAxes(true, false).TrackScroll(p.scrollState("board:columns")).Children(func() {
				ui.Dynamic(func() {
					_ = p.uiRev.Get()
					query := p.boardSearchSig.Get()
					p.boardSearch = query
					width := winSize.Get().Width
					compact := width < 620
					colW := float32(292)
					if compact {
						colW = min(292, max(220, width-28))
					}
					p.colEls = make(map[string]ui.Element, len(StatusOrder))
					p.cardEls = make(map[string]ui.Element, len(p.tasks))
					ui.Row().Key("ticket columns").Style(s.Height(s.Fill), s.MinHeight(0), s.Gap(10), s.Align(s.Start)).Children(func() {
						for _, status := range StatusOrder {
							p.renderBoardColumn(status, colW, query)
						}
					})
				})
			})
		})

		ui.Dynamic(func() {
			_ = p.uiRev.Get()
			if p.trashOpen {
				p.renderTrashModal(p.deletedTasks())
			}
		})
	})
}

func (p *Plugin) renderBoardColumn(status string, colW float32, query string) {
	tasks := p.visibleTasksForStatus(status, query)

	colBg := s.Palette.Surface
	colBorder := s.Palette.Border
	if p.drag.active && p.drag.hoverStatus == status {
		colBorder = s.Palette.Accent
		colBg = s.Palette.Accent.Alpha(.10)
	}
	var colEl ui.Element
	col := ui.Column().Key("ticket col "+status).
		Style(
			s.Width(colW), s.NoShrink(true), s.MaxHeight(10000), s.Height(s.Fill),
			s.Radius(8), s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colBg), s.Overflow(s.Clip),
		).
		Ref(&colEl)
	p.colEls[status] = colEl

	col.Children(func() {
		// Column header
		ui.Row().Key("col head "+status).Style(
			s.Width(s.Fill), s.Height(44), s.NoShrink(true), s.Padding(0, 12), s.Gap(10),
			s.Align(s.Center), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			ui.Text(StatusLabel(status)).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(s.Palette.Text), s.Grow(1))
			ui.Box().Style(
				s.MinWidth(24), s.Height(21), s.Padding(0, 6), s.Radius(999),
				s.Background(s.Palette.Background), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Text(strconv.Itoa(len(tasks))).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})

		// Card list
		ui.ScrollView().Key("col list "+status).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).
			ScrollbarAxes(false, true).TrackScroll(p.scrollState("board:col:" + status)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8), s.Gap(7)).Children(func() {
				if len(tasks) == 0 {
					emptyMsg := "カードはありません"
					if strings.TrimSpace(query) != "" {
						emptyMsg = "一致するカードはありません"
					}
					ui.Text(emptyMsg).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill), s.TextAlign(s.Center), s.Padding(14, 8))
					return
				}
				for _, task := range tasks {
					p.renderBoardCard(task, status)
				}
			})
		})

		// Column footer ("＋ カードを追加")
		ui.Box().Key("col foot "+status).Style(s.Width(s.Fill), s.Padding(0, 8, 8, 8), s.NoShrink(true)).Children(func() {
			ui.ButtonBase().Key("add card "+status).Role(ui.RoleButton).
				Label(StatusLabel(status)+"にカードを追加").
				Style(
					s.Width(s.Fill), s.Height(30), s.Padding(0, 10), s.Radius(6),
					s.Align(s.Center), s.Justify(s.Start),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
					s.Pressed(s.Background(s.Palette.SurfaceHover)),
				).
				Children(func() {
					ui.Text("＋ カードを追加").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
				}).
				OnClick(func() {
					_ = p.OpenEditor(EditorRequest{Status: status})
				})
		})
	})
}

func (p *Plugin) renderBoardCard(task Task, status string) {
	tk := task
	isDragging := p.drag.active && p.drag.taskID == tk.ID

	var wrapEl ui.Element
	cardWrap := ui.Column().Key("ticket card "+tk.ID).Style(s.Width(s.Fill), s.Gap(3)).Ref(&wrapEl)
	p.cardEls[tk.ID] = wrapEl

	cardWrap.Children(func() {
		if p.drag.active && p.drag.taskID != tk.ID && p.drag.hoverStatus == status && p.drag.hoverBefore == tk.ID {
			ui.Box().Key("drop line "+tk.ID).Style(s.Width(s.Fill), s.Height(2), s.Radius(1), s.Background(s.Palette.Accent))
		}

		cardAttrs := []s.Attr{
			s.Width(s.Fill), s.Padding(9, 10), s.Gap(6), s.Radius(6),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Background(s.Palette.Background), s.Cursor(s.CursorPointer),
		}
		if isDragging {
			cardAttrs = append(cardAttrs, s.Opacity(.45))
		} else {
			cardAttrs = append(cardAttrs, s.Hover(s.Background(s.Palette.SurfaceHover), s.BorderColor(s.Palette.Accent.Alpha(.5))))
		}

		actionClicked := false
		card := ui.Column().Key("card box " + tk.ID).Style(cardAttrs...).
			OnPointer(func(ev ui.PointerEvent) {
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button == 0 {
						p.drag = dragState{
							pressed:  true,
							taskID:   tk.ID,
							startPos: ev.Window,
						}
					}
				case ui.PointerMove:
					if p.drag.pressed && p.drag.taskID == tk.ID {
						p.drag.pointerPos = ev.Window
						wasActive := p.drag.active
						prevStatus, prevBefore := p.drag.hoverStatus, p.drag.hoverBefore
						if !p.drag.active && math.Hypot(float64(ev.Window.X-p.drag.startPos.X), float64(ev.Window.Y-p.drag.startPos.Y)) >= 5 {
							p.drag.active = true
						}
						if p.drag.active {
							p.updateDragHover(ev.Window)
							if !wasActive || p.drag.hoverStatus != prevStatus || p.drag.hoverBefore != prevBefore {
								p.bumpUI()
							}
						}
					}
				case ui.PointerRelease, ui.PointerCancel:
					if p.drag.pressed && p.drag.taskID == tk.ID {
						wasActive := p.drag.active
						hoverStatus := p.drag.hoverStatus
						hoverBefore := p.drag.hoverBefore
						p.drag = dragState{}
						if ev.Kind == ui.PointerRelease && wasActive && hoverStatus != "" {
							if err := p.ReorderTask(tk.ID, hoverStatus, hoverBefore); err != nil {
								p.boardMessage = err.Error()
							}
						}
						if wasActive {
							p.bumpUI()
						}
					}
				}
			}).
			OnClick(func() {
				if actionClicked {
					actionClicked = false
					return
				}
				if !p.drag.active {
					p.drag = dragState{}
					_ = p.OpenEditor(EditorRequest{TaskID: tk.ID})
				}
			})

		card.Children(func() {
			titleRow := fmt.Sprintf("%s %s", tk.Label(), tk.Title)
			ui.Text(titleRow).Style(s.FontSize(14), s.FontWeight(680), s.LineHeight(1.45), s.TextColor(s.Palette.Text))
			if strings.TrimSpace(tk.Details) != "" {
				ui.Text(tk.Details).Style(s.FontSize(12.5), s.LineHeight(1.55), s.TextColor(s.Palette.TextMuted), s.MaxLines(4), s.Ellipsis("…"))
			}

			var metaParts []string
			metaParts = append(metaParts, TypeLabel(tk.Type))
			if strings.TrimSpace(tk.Target) != "" {
				metaParts = append(metaParts, tk.Target)
			}
			metaParts = append(metaParts, "更新 "+formatDateJP(tk.UpdatedAt))
			ui.Text(strings.Join(metaParts, " · ")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))

			statusIdx := slices.Index(StatusOrder, status)
			ui.Row().Key("card actions "+tk.ID).Style(s.Width(s.Fill), s.Gap(5), s.Wrap(true)).Children(func() {
				if statusIdx > 0 {
					prevStatus := StatusOrder[statusIdx-1]
					ui.ButtonBase().Key("prev "+tk.ID).Role(ui.RoleButton).
						Label(StatusLabel(prevStatus)+"へ移動").Tooltip(StatusLabel(prevStatus)+"へ移動").
						Style(
							s.Height(28), s.Padding(0, 9), s.Radius(5),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
							s.Pressed(s.Background(s.Palette.SurfaceHover)),
						).
						Children(func() {
							ui.Text("←").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
						}).
						OnClick(func() {
							actionClicked = true
							p.drag = dragState{}
							if err := p.MoveTask(tk.ID, prevStatus); err != nil {
								p.boardMessage = err.Error()
								p.bumpUI()
							}
						})
				}
				if statusIdx >= 0 && statusIdx < len(StatusOrder)-1 {
					nextStatus := StatusOrder[statusIdx+1]
					nextLabel := "次へ →"
					if status == StatusDoing {
						nextLabel = "完了"
					}
					ui.ButtonBase().Key("next "+tk.ID).Role(ui.RoleButton).
						Label(tk.Title+"を"+nextLabel).
						Style(
							s.Height(28), s.Padding(0, 9), s.Radius(5),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
							s.Pressed(s.Background(s.Palette.SurfaceHover)),
						).
						Children(func() {
							ui.Text(nextLabel).Style(s.FontSize(12), s.TextColor(s.Palette.Text)).Role(ui.RoleNone)
						}).
						OnClick(func() {
							actionClicked = true
							p.drag = dragState{}
							if err := p.MoveTask(tk.ID, nextStatus); err != nil {
								p.boardMessage = err.Error()
								p.bumpUI()
							}
						})
				}
			})
		})
	})
}

func (p *Plugin) renderTrashModal(deleted []Task) {
	c := ui.Current()
	sz := c.Size().Get()
	width, height := sz.Width, sz.Height
	backdrop := ui.Box().Key("ticket trash backdrop").
		Style(
			s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.Left(0),
			s.ZIndex(20), s.Background(s.Hex("#000000").Alpha(.38)),
			s.Align(s.Center), s.Justify(s.Center), s.Padding(20),
		).
		OverlayShortcut(0, ui.KeyEscape, func() {
			p.trashOpen = false
			p.bumpUI()
		})
	backdrop.Children(func() {
		ui.Column().Key("ticket trash modal").
			Role(ui.RoleDialog).Label("削除したチケット").
			Style(
				s.Width(min(560, max(300, width-32))),
				s.MaxHeight(min(680, max(240, height-48))),
				s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.Background(s.Palette.Surface), s.Overflow(s.Clip),
			).
			Children(func() {
				ui.Row().Style(
					s.Width(s.Fill), s.Height(50), s.NoShrink(true), s.Padding(0, 16),
					s.Align(s.Center), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
				).Children(func() {
					ui.Text("ゴミ箱").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(s.Palette.Text), s.Grow(1))
					ticketBtn("閉じる", false, false, false).Key("trash close").OnClick(func() {
						p.trashOpen = false
						p.bumpUI()
					})
				})
				ui.ScrollView().Key("trash scroll").Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(14, 16)).TrackScroll(p.scrollState("modal:trash")).Children(func() {
					if len(deleted) == 0 {
						ui.Text("削除したチケットはありません。").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill), s.TextAlign(s.Center), s.Padding(28, 12))
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						for _, task := range deleted {
							tk := task
							ui.Row().Key("trash item "+tk.ID).Style(
								s.Width(s.Fill), s.Padding(10), s.Gap(10), s.Align(s.Center),
								s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background),
							).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
									ui.Textf("%s %s", tk.Label(), tk.Title).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(s.Palette.Text))
									ui.Text("削除 "+formatDateJP(*tk.DeletedAt)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
								})
								ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
									ticketBtn("復旧", false, false, false).Key("restore " + tk.ID).OnClick(func() {
										if err := p.RestoreTask(tk.ID); err != nil {
											p.boardMessage = err.Error()
										} else {
											p.boardMessage = tk.Label() + "を復旧しました。"
										}
										p.bumpUI()
									})
									confirming := p.trashConfirmPermanent == tk.ID
									delLabel := "完全削除"
									if confirming {
										delLabel = "もう一度押す"
									}
									ticketBtn(delLabel, false, true, confirming).Key("perm delete " + tk.ID).OnClick(func() {
										if !confirming {
											p.trashConfirmPermanent = tk.ID
											p.bumpUI()
											return
										}
										p.trashConfirmPermanent = ""
										if err := p.PermanentDeleteTask(tk.ID); err != nil {
											p.boardMessage = err.Error()
										} else {
											p.boardMessage = tk.Label() + "を完全に削除しました。"
										}
										p.bumpUI()
									})
								})
							})
						}
					})
				})
			})
	})
}

func (p *Plugin) scrollState(key string) *ui.ScrollState {
	if p.scrollStates == nil {
		p.scrollStates = make(map[string]*ui.ScrollState)
	}
	st := p.scrollStates[key]
	if st == nil {
		st = ui.NewScrollState()
		p.scrollStates[key] = st
	}
	return st
}

func (p *Plugin) renderToolView(status string, allowCreate bool) {
	p.ensureSignals()
	ui.ScrollView().Key("ticket tool scroll "+status).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).
		ScrollbarAxes(false, true).TrackScroll(p.scrollState("tool:" + status)).Children(func() {
		ui.Dynamic(func() {
			_ = p.uiRev.Get()
			all := p.visibleTasksForStatus(status, "")
			visible := all
			if len(visible) > 20 {
				visible = visible[:20]
			}
			ui.Column().Key("ticket tool "+status).Style(s.Width(s.Fill), s.Padding(10, 12, 12, 12), s.Gap(10)).Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(StatusLabel(status)).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(s.Palette.Text), s.Grow(1))
					ui.Box().Style(
						s.MinWidth(28), s.Padding(2, 7), s.Radius(999),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						s.Background(s.Palette.Surface), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text(strconv.Itoa(len(all))).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				})

				if allowCreate {
					ui.Box().Key("ticket quick create box").Style(
						s.Width(s.Fill), s.Padding(10), s.Radius(8),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
					).Children(func() {
						ticketBtn("チケットを作成", true, false, false).Key("quick create").Style(s.Width(s.Fill)).OnClick(func() {
							_ = p.OpenEditor(EditorRequest{Status: status})
						})
					})
				}

				if msg := p.toolMessage[status]; msg != "" {
					ui.Text(msg).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				}

				if len(visible) == 0 {
					ui.Box().Style(
						s.Width(s.Fill), s.Padding(24, 10), s.Radius(8),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Text(StatusLabel(status)+"のチケットはありません。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					return
				}

				ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
					for _, task := range visible {
						tk := task
						item := ui.Column().Key("quick item "+tk.ID).Style(
							s.Width(s.Fill), s.Padding(9), s.Gap(6), s.Radius(8),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface),
							s.Hover(s.Background(s.Palette.SurfaceHover)),
						)
						item.Children(func() {
							ui.ButtonBase().Key("quick open "+tk.ID).Role(ui.RoleButton).
								Label(fmt.Sprintf("%s %s", tk.Label(), tk.Title)).
								Style(s.Width(s.Fill), s.Direction(s.Vertical), s.Gap(4), s.Align(s.Start)).
								Children(func() {
									ui.Textf("%s %s", tk.Label(), tk.Title).
										Style(s.FontSize(14), s.FontWeight(650), s.LineHeight(1.45), s.TextColor(s.Palette.Text)).Role(ui.RoleNone)
									if strings.TrimSpace(tk.Details) != "" {
										ui.Text(tk.Details).Style(s.FontSize(12.5), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted), s.MaxLines(3), s.Ellipsis("…")).Role(ui.RoleNone)
									}
									ui.Text("更新 "+formatDateJP(tk.UpdatedAt)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).Role(ui.RoleNone)
								}).
								OnClick(func() {
									_ = p.OpenEditor(EditorRequest{TaskID: tk.ID})
								})

							curSig := ui.NewSignal(StatusLabel(tk.Status))
							ui.Select(curSig, statusLabels).Key("quick status " + tk.ID).
								Label(tk.Title + "の状態").Style(s.Width(s.Fill)).
								OnChange(func() {
									nextStatus := StatusFromLabel(curSig.Peek())
									if err := p.MoveTask(tk.ID, nextStatus); err != nil {
										p.toolMessage[status] = err.Error()
									} else {
										p.toolMessage[status] = fmt.Sprintf("「%s」の状態を変更しました。", tk.Title)
									}
									p.bumpUI()
								})
						})
					}
				})
			})
		})
	})
}

func (p *Plugin) renderDetailModal() {
	p.ensureSignals()
	c := ui.Current()
	winSize := c.Size()
	f := &p.form

	closeModal := func() {
		f.editingID = ""
		f.message = ""
		f.confirmDelete = false
		p.bumpForm()
		if p.host != nil {
			p.host.CloseModal("ticket-detail")
		}
	}

	ui.Column().Key("ticket detail modal").Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		// Header
		ui.Row().Key("td head").Style(
			s.Width(s.Fill), s.Height(52), s.NoShrink(true), s.Padding(0, 20), s.Gap(12),
			s.Align(s.Center), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			ui.Text("チケット詳細").Style(s.FontSize(15), s.FontWeight(700), s.TextColor(s.Palette.Text), s.Grow(1)).Role(ui.RoleHeading)
			ui.Text(func() string {
				_ = p.formRev.Get()
				return f.numberLabel
			}).Style(s.FontSize(13), s.FontWeight(700), s.TextColor(s.Palette.Accent))
		})

		// Body
		ui.ScrollView().Key("td body").Style(s.Shrink(1), s.MinHeight(0), s.Width(s.Fill)).
			ScrollbarAxes(false, true).TrackScroll(p.scrollState("modal:detail")).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20), s.Gap(14)).Children(func() {
				// Title
				var titleEl ui.Element
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text("タイトル").Style(s.FontSize(12), s.FontWeight(650), s.TextColor(s.Palette.TextMuted))
					ui.TextInputBase(p.titleSig).
						Key("td title").Label("タイトル").
						Style(
							s.Width(s.Fill), s.Height(38), s.FontSize(13), s.Padding(0, 11), s.Radius(6),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background),
						).
						AutoFocus().
						Ref(&titleEl)
				})

				// Type / Status / Target
				ui.DynamicOn(func() bool { return winSize.Get().Width < 640 }, func(narrow bool) {
					renderMetaFields := func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
							ui.Text("種別").Style(s.FontSize(12), s.FontWeight(650), s.TextColor(s.Palette.TextMuted))
							ui.Select(p.typeSig, typeLabels).Key("td type").Label("種別").Style(s.Width(s.Fill))
						})
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
							ui.Text("状態").Style(s.FontSize(12), s.FontWeight(650), s.TextColor(s.Palette.TextMuted))
							ui.Select(p.statusSig, statusLabels).Key("td status").Label("状態").Style(s.Width(s.Fill))
						})
						targetAttrs := []s.Attr{s.MinWidth(0), s.Gap(6)}
						if narrow {
							targetAttrs = append(targetAttrs, s.Width(s.Fill))
						} else {
							targetAttrs = append(targetAttrs, s.Grow(1.5))
						}
						ui.Column().Style(targetAttrs...).Children(func() {
							ui.Text("対象").Style(s.FontSize(12), s.FontWeight(650), s.TextColor(s.Palette.TextMuted))
							ui.TextInputBase(p.targetSig).
								Placeholder("章・人物・テーマなど").
								Key("td target").Label("対象").
								Style(
									s.Width(s.Fill), s.Height(36), s.FontSize(13), s.Padding(0, 10), s.Radius(6),
									s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Background),
								)
						})
					}
					if narrow {
						ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(renderMetaFields)
					} else {
						ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(renderMetaFields)
					}
				})

				// Details
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text("詳細").Style(s.FontSize(12), s.FontWeight(650), s.TextColor(s.Palette.TextMuted))
					ui.TextArea(p.detailsSig).
						Placeholder("Want、課題、検討内容、選択した本文など").
						Key("td details").Label("詳細").
						Style(s.Width(s.Fill), s.Height(180), s.FontSize(13), s.LineHeight(1.6))
				})

				// Current ticket checkbox
				ui.Checkbox(p.makeCurrentSig, "このチケットを「現在のチケット」にする").Key("td current")

				ui.Dynamic(func() {
					_ = p.formRev.Get()
					if f.message != "" {
						ui.Text(f.message).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
					}
				})

				// Footer inside same scope so titleEl is accessible for validation focus
				ui.Dynamic(func() {
					_ = p.formRev.Get()
					if f.focusTitle && titleEl.Valid() {
						f.focusTitle = false
						c.Post(func() {
							if titleEl.Valid() {
								titleEl.Focus()
							}
						})
					}
				})
			})
		})

		// Footer
		ui.Row().Key("td foot").Style(
			s.Width(s.Fill), s.Padding(12, 20), s.Gap(8), s.Align(s.Center),
			s.BorderColor(s.Palette.Border), s.NoShrink(true), s.BorderWidth(1, 0, 0, 0),
		).Children(func() {
			ui.Dynamic(func() {
				_ = p.formRev.Get()
				if f.editingID != "" {
					delLabel := "削除"
					if f.confirmDelete {
						delLabel = "もう一度押して削除"
					}
					ticketBtn(delLabel, false, true, f.confirmDelete).Key("td delete").OnClick(func() {
						if !f.confirmDelete {
							f.confirmDelete = true
							p.bumpForm()
							return
						}
						if err := p.SoftDeleteTask(f.editingID); err != nil {
							f.message = err.Error()
							p.bumpForm()
							return
						}
						p.boardMessage = "チケットをゴミ箱へ移動しました。"
						p.bumpUI()
						closeModal()
					})
				}
			})
			ui.Box().Style(s.Grow(1))
			ticketBtn("キャンセル", false, false, false).Key("td cancel").OnClick(closeModal)
			ticketBtn("保存", true, false, false).Key("td save").OnClick(func() {
				title := strings.TrimSpace(p.titleSig.Peek())
				if title == "" {
					f.message = "タイトルを入力してください。"
					f.focusTitle = true
					p.bumpForm()
					return
				}
				f.title = title
				f.typeLabel = p.typeSig.Peek()
				f.statusLabel = p.statusSig.Peek()
				f.target = p.targetSig.Peek()
				f.details = p.detailsSig.Peek()
				f.makeCurrent = p.makeCurrentSig.Peek()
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
					p.bumpForm()
					return
				}
				if f.makeCurrent {
					_ = p.SetCurrentTicket(saved.ID)
				} else if p.currentTicketID == saved.ID {
					_ = p.SetCurrentTicket("")
				}
				p.boardMessage = saved.Label() + "を保存しました。"
				p.bumpUI()
				closeModal()
			})
		})
	})
}
