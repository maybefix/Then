package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
)

func days(a, b string) int  { return int((day(b).Unix() - day(a).Unix()) / 86400) }
func short(d string) string { return day(d).Format("1/2") }
func (t task) fraction() float32 {
	if t.Done {
		return 1
	}
	if t.Goal <= 0 || t.File == "" || t.Count < 0 {
		return 0
	}
	return min(1, float32(t.Count)/float32(t.Goal))
}
func (t task) color(today string) s.Color {
	switch {
	case t.Event && t.NoImpact:
		return s.Hex("#158899")
	case t.Event:
		return s.Hex("#CD7133")
	case t.Done:
		return s.Hex("#299478")
	case t.Mark || t.End < today:
		return s.Hex("#DE7641")
	case t.Start > today:
		return s.Hex("#8872CF")
	default:
		return s.Hex("#3878DA")
	}
}
func (p *planner) render(width int) {
	ui.Dynamic(func() {
		p.rev.Get()
		if !p.ready {
			p.panel(func() {})
			return
		}
		compact := width == 7
		n := width
		if !compact && p.zoom {
			n = 14
		}
		today := date(p.h.Now())
		first := shift(today, p.offset-n/4)
		last := shift(first, n-1)
		done := 0
		for _, t := range p.data.Tasks {
			if t.Done {
				done++
			}
		}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
			period := func() {
				ui.Text(day(first).Format("2006年1月2日")+" – "+short(last)).Style(s.FontSize(15), s.FontWeight(700))
			}
			add := func() {
				if p.draft != nil {
					return
				}
				button("＋ イベント", false, func() { d := shift(today, p.offset); p.edit(-1, task{Start: d, End: d, Event: true}) })
				button("＋ 予定", true, func() { start := shift(today, p.offset); p.edit(-1, task{Start: start, End: shift(start, 2)}) })
			}
			if compact {
				actions(func() { period(); ui.Box().Style(s.Grow(1)); add() })
			}
			actions(func() {
				button("‹", false, func() { p.offset -= 7; p.bump() })
				button("今日", false, func() { p.offset = 0; p.bump() })
				button("›", false, func() { p.offset += 7; p.bump() })
				if !compact {
					ui.Box().Style(s.Width(8))
					period()
				}
				ui.Box().Style(s.Grow(1))
				if !compact {
					button(map[bool]string{true: "3週間に変更", false: "2週間に変更"}[p.zoom], false, func() { p.zoom = !p.zoom; p.bump() })
				}
				if p.draft == nil {
					button("日程調整", p.options, func() { p.options = !p.options; p.bump() })
				}
				if compact {
					button("広げる", false, func() { p.h.OpenView("chart") })
				} else {
					button("パネル", false, func() { p.h.OpenView("panel") })
					add()
				}
			})
			if p.problem != "" {
				note(p.problem)
			}
			if p.options {
				note("休みの曜日")
				actions(func() {
					for _, n := range []int{-1, 1} {
						button(fmt.Sprintf("未完了を%+d日", n), false, func() {
							v := p.copyPlan()
							for i, t := range v.Tasks {
								if !t.Done && !t.Mark && !t.Event {
									v.Tasks[i].Start = shift(t.Start, n)
									v.Tasks[i].End = shift(t.End, n)
								}
							}
							p.commit(v)
						})
					}
				})
			}
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Height(0), s.MinHeight(0), s.Background(s.Palette.Surface), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Dynamic(func() {
					tasks, selected := p.liveTasks()
					p.line(-1, task{}, first, today, n, done, tasks, selected)
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).ScrollbarAxes(false, true).Children(func() {
						ui.Column().Style(s.Width(s.Fill)).Children(func() {
							for i, t := range tasks {
								p.line(i, t, first, today, n, done, tasks, selected)
							}
							if len(tasks) == 0 {
								ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(12), s.Align(s.Center)).Children(func() {
									ui.Text("最初の工程を決めましょう").Style(s.FontSize(15), s.FontWeight(650))
									actions(func() {
										for _, name := range []string{"初稿", "推敲", "入稿"} {
											button("＋ "+name, false, func() {
												d := shift(today, p.offset)
												p.edit(-1, task{Name: name, Start: d, End: shift(d, 2), Mark: name == "入稿"})
											})
										}
									})
								})
							}
						})
					})
				})
			})
			if p.draft != nil {
				p.editor()
			}
		})
	})
}
func (p *planner) liveTasks() ([]task, int) {
	if p.draft == nil {
		return p.data.Tasks, -2
	}
	t := *p.draft
	t.Name = p.name.Get()
	if t.Name == "" {
		t.Name = "新しい予定"
	}
	a, b := p.start.Get(), p.end.Get()
	if t.Mark {
		b = a
	}
	if !day(a).IsZero() && !day(b).IsZero() && a <= b {
		t.Start = a
		t.End = b
	}
	t.Goal, _ = strconv.Atoi(p.goal.Get())
	if t.Event {
		t.Goal = 0
		t.Done = false
		t.File = ""
	}
	v := p.copyPlan()
	if p.index < 0 {
		return append(v.Tasks, t), len(v.Tasks)
	}
	v.Tasks[p.index] = t
	return v.Tasks, p.index
}
func (p *planner) line(i int, t task, first, today string, n, done int, tasks []task, selected int) {
	preview := ui.NewSignal(t)
	dragCursor := ui.NewSignal(s.CursorShape(0))
	compact := n == 7
	left := float32(265)
	if compact {
		left = 132
	}
	height := float32(56)
	if i < 0 {
		height = 52
	}
	muted := s.Palette.TextMuted
	row := ui.Row().Style(s.Width(s.Fill), s.Height(height), s.Align(s.Center), s.Hover(s.Background(s.Palette.Text.Alpha(.025))))
	sortable := i >= 0 && p.draft == nil && len(tasks) > 1
	indicator := ui.NewSignal(0)
	if sortable {
		position := func(at ui.Point) int {
			r := row.LayoutBounds()
			if at.Y < r.Y+r.H/2 {
				return i
			}
			return i + 1
		}
		row.OnDragOver(func(_ rowDrag, over bool) {
			if !over {
				indicator.Set(0)
			}
		}).OnDragMove(func(src rowDrag, at ui.Point) {
			slot := position(at)
			switch {
			case slot == src.Index || slot == src.Index+1:
				indicator.Set(0)
			case slot == i:
				indicator.Set(-1)
			default:
				indicator.Set(1)
			}
		}).OnDrop(func(src rowDrag, at ui.Point) {
			indicator.Set(0)
			p.moveRow(src.Index, position(at))
		})
	}
	if i == selected {
		row.Style(s.Background(s.Palette.Accent.Alpha(.11)), s.Hover(s.Background(s.Palette.Accent.Alpha(.11))))
		ui.Effect(func() { row.ScrollIntoView(ui.ScrollIntoViewOptions{}) })
	}
	row.Draw(func(c *ui.Painter, r ui.Rect) {
		c.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, s.Palette.Text.Alpha(.09), 0)
		if side := indicator.Get(); side != 0 {
			y := r.Y
			if side > 0 {
				y += r.H - 3
			}
			c.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 3}, s.Palette.Accent, 1)
		}
	}).Children(func() {
		ui.Row().Style(s.Width(left), s.Height(s.Fill), s.Padding(0, 4), s.Gap(4), s.Align(s.Center)).Children(func() {
			if i < 0 {
				ui.Column().Style(s.Gap(3)).Children(func() {
					ui.Text("工程").Style(s.FontSize(12), s.FontWeight(650))
					total := 0
					for _, item := range tasks {
						if !item.Event {
							total++
						}
					}
					ui.Text(fmt.Sprintf("%d / %d 完了", done, total)).Style(s.FontSize(11), s.TextColor(muted))
				})
				return
			}
			if sortable {
				ui.Box().Label("並べ替え "+t.Name).Tooltip("上下にドラッグして並べ替え").Style(s.Width(18), s.Height(34), s.Radius(4), s.Cursor(s.CursorMove), s.Hover(s.Background(s.Palette.Accent.Alpha(.12)))).Drag(rowDrag{i}).Draw(func(c *ui.Painter, r ui.Rect) {
					for x := 0; x < 2; x++ {
						for y := 0; y < 3; y++ {
							c.Fill(ui.Rect{X: r.X + 5 + float32(x)*5, Y: r.Y + 10 + float32(y)*5, W: 3, H: 3}, muted, 1.5)
						}
					}
				})
			}
			color := t.color(today)
			check := ""
			if t.Done {
				check = "✓"
			}
			if t.Event {
				mark := "休"
				if t.NoImpact {
					mark = "●"
				}
				ui.Text(mark).Style(s.FontSize(13), s.TextColor(color), s.Width(17))
			} else if p.draft != nil {
				ui.Text(check).Style(s.Width(17), s.TextColor(color))
			} else {
				ui.ButtonBase().Label("完了切替 "+t.Name).Style(s.Width(17), s.Height(17), s.BorderWidth(1.5), s.BorderColor(color), s.Background(color.Alpha(.09)), s.Radius(9), s.Align(s.Center), s.Justify(s.Center)).OnClick(func() { v := p.copyPlan(); v.Tasks[i].Done = !t.Done; p.commit(v) }).Children(func() { ui.Text(check).Style(s.FontSize(11), s.TextColor(color)) })
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).OnClick(func() {
				if p.draft == nil {
					p.edit(i, t)
				}
			}).Children(func() {
				label := t.Name
				if t.Mark {
					label = "◆ " + label
				}
				ui.Text(label).Style(s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(13), s.FontWeight(600))
				sub := short(t.Start)
				if !t.Mark {
					sub += " – " + short(t.End)
				}
				info := t.summary(today, p.data.Rest, tasks...)
				if compact && info != "" {
					sub = info
				} else if info != "" {
					sub += "   " + info
				}
				ui.Text(func() string {
					v := preview.Get()
					if v != t {
						return short(v.Start) + " → " + short(v.End)
					}
					return sub
				}).Style(s.Width(s.Fill), s.SingleLine(true), s.Ellipsis("…"), s.FontSize(10.5), s.TextColor(muted))
			})
			if !compact && t.Goal > 0 && t.File != "" && t.Count >= 0 {
				ui.Text(fmt.Sprintf("%.0f%%", 100*t.fraction())).Style(s.FontSize(12), s.TextColor(color))
			}
		})
		start, end := days(first, t.Start), days(first, t.End)+1
		now := days(first, today)
		ui.Row().Style(s.Grow(1), s.Width(0), s.Height(s.Fill)).Draw(func(c *ui.Painter, r ui.Rect) {
			v := preview.Get()
			start, end := days(first, v.Start), days(first, v.End)+1
			unit := r.W / float32(n)
			x := func(j int) float32 { return r.X + float32(j)*unit }
			for j := 0; j < n; j++ {
				w := day(first).AddDate(0, 0, j).Weekday()
				if units := available(shift(first, j), tasks); units < 2 {
					c.Fill(ui.Rect{X: x(j), Y: r.Y, W: unit, H: r.H}, s.Hex("#ec8c36").Alpha(.09*float32(2-units)), 0)
				} else if p.data.Rest[w] || w == 0 || w == 6 {
					c.Fill(ui.Rect{X: x(j), Y: r.Y, W: unit, H: r.H}, s.Palette.Text.Alpha(.035), 0)
				}
				c.Fill(ui.Rect{X: x(j), Y: r.Y, W: 1, H: r.H}, s.Palette.Text.Alpha(.065), 0)
			}
			if now >= 0 && now < n {
				c.Fill(ui.Rect{X: x(now), Y: r.Y, W: unit, H: r.H}, s.Palette.Accent.Alpha(.07), 0)
			}
			if i >= 0 && end > 0 && start < n && !t.Mark {
				color := t.color(today)
				bar := ui.Rect{X: x(max(0, start)) + 2, Y: r.Y + r.H/2 - 9, W: max(1, x(min(n, end))-x(max(0, start))-4), H: 18}
				c.Fill(bar, color.Alpha(.35), 5)
				progress := x(start) + float32(end-start)*unit*t.fraction()
				if progress > bar.X {
					bar.W = min(bar.W, progress-bar.X)
					c.Fill(bar, color, 5)
				}
			}
			if i >= 0 && now >= 0 && now < n {
				c.Fill(ui.Rect{X: x(now) + unit/2, Y: r.Y, W: 1.5, H: r.H}, s.Palette.Accent.Alpha(.8), 0)
			}
		}).Children(func() {
			for j := 0; j < n; j++ {
				d := shift(first, j)
				w := day(d).Weekday()
				b := ui.Box().Style(s.Width(0), s.Grow(1), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(s.Palette.Accent.Alpha(.08))))
				if i < 0 {
					b.OnClick(func() {
						if p.draft != nil {
							p.chooseDate(d)
						} else if p.options {
							v := p.copyPlan()
							v.Rest[w] = !v.Rest[w]
							p.commit(v)
						} else {
							p.edit(-1, task{Start: d, End: shift(d, 2)})
						}
					})
					b.Children(func() {
						label := string([]rune("日月火水木金土")[w])
						if p.data.Rest[w] {
							label = "休"
						}
						ui.Text(label).Style(s.FontSize(10), s.TextColor(muted))
						ink, bg := s.Palette.Text, s.Palette.Text.Alpha(0)
						if d == today {
							ink, bg = s.Palette.AccentText, s.Palette.Accent
						}
						ui.Box().Style(s.Width(22), s.Height(22), s.Background(bg), s.Radius(11), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text(strconv.Itoa(day(d).Day())).Style(s.FontSize(12), s.FontWeight(650), s.TextColor(ink)) })
					})
					continue
				}
				cursor := s.CursorShape(0)
				if j >= start && j < end && (p.draft == nil || i == selected) {
					cursor = s.CursorMove
					if start+1 < end && (j == start || j == end-1) {
						cursor = s.CursorResizeEW
					}
					b.Drag(drag{i, d}).OnDragging(func(active bool) {
						if active {
							dragCursor.Set(cursor)
						} else {
							dragCursor.Set(0)
							preview.Set(t)
						}
					})
				}
				b.Style(s.Cursor(func() s.CursorShape {
					if v := dragCursor.Get(); v != 0 {
						return v
					}
					return cursor
				}))
				b.OnDragMove(func(src drag, _ ui.Point) {
					if src.Index == i {
						preview.Set(t.moved(src.Day, d))
					}
				}).OnDrop(func(src drag, _ ui.Point) {
					if src.Index == i {
						if p.draft != nil {
							m := t.moved(src.Day, d)
							p.start.Set(m.Start)
							p.end.Set(m.End)
							p.month = m.Start[:7] + "-01"
							p.bump()
							return
						}
						v := p.copyPlan()
						v.Tasks[i] = t.moved(src.Day, d)
						p.commit(v)
					}
				})
				if t.Mark && j == start {
					b.Children(func() { ui.Text("◆").Style(s.TextColor(t.color(today)), s.FontSize(18)) })
				} else if start+1 < end && (j == start || j == end-1) && (p.draft == nil || selected == i) {
					b.Children(func() {
						ui.Text(func() string {
							if preview.Get() != t {
								return ""
							}
							return "↔"
						}).Style(s.FontSize(14), s.FontWeight(700), s.TextColor(s.Palette.Text)).PassThrough(true)
					})
				} else if (end <= 0 && j == 0) || (start >= n && j == n-1) {
					b.OnClick(func() { p.offset = days(today, t.Start); p.bump() }).Children(func() {
						ui.Text(map[bool]string{true: "‹", false: "›"}[end <= 0]).Style(s.FontSize(20), s.TextColor(muted))
					})
				} else {
					b.Children(func() {})
				}
			}
		})
	})
}
