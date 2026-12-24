package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"log"
	"slices"
	"strconv"
	"strings"
	sdk "thennative/pluginsdk"
	"time"
	"unicode"
)

//go:embed manifest.json
var metadata []byte

type task struct {
	Name, Start, End, File string
	Goal, Count            int
	Done, Mark             bool
}
type plan struct {
	Tasks []task
	Rest  [7]bool
}
type planner struct {
	base
	data                   plan
	offset, index          int
	draft                  *task
	name, start, end, goal *ui.Signal[string]
	deleting               bool
}

func (*planner) Manifest() (m sdk.Manifest) {
	if err := json.Unmarshal(metadata, &m); err != nil {
		panic(err)
	}
	return
}
func (*planner) Deactivate() {}
func main() {
	if err := sdk.Serve(&planner{}); err != nil {
		log.Fatal(err)
	}
}
func (p *planner) Activate(h sdk.Host) error {
	p.base = base{h: h, rev: ui.NewSignal(0)}
	h.OnDidChangeWorkspace(func(w sdk.WorkspaceSnapshot) { p.data = plan{}; p.draft = nil; p.offset = 0; p.load(w, &p.data) })
	h.OnDidChangeTextDocument(func(d sdk.DocumentChange) {
		if !p.ready || d.DocumentPath == nil {
			return
		}
		next := p.copyPlan()
		changed := false
		count := -1
		for i, t := range next.Tasks {
			if t.File != "" && t.File == *d.DocumentPath {
				if count < 0 {
					count = 0
					for _, r := range d.Text {
						if !unicode.IsSpace(r) {
							count++
						}
					}
				}
				if t.Count != count {
					next.Tasks[i].Count = count
					changed = true
				}
			}
		}
		if changed {
			p.commit(next)
		}
	})
	if _, err := h.RegisterToolView(sdk.View{ID: "panel", Title: "執筆計画"}, func() { p.render(7) }); err != nil {
		return err
	}
	if _, err := h.RegisterScreen(sdk.Screen{ID: "chart", Title: "執筆計画"}, func() { p.render(21) }); err != nil {
		return err
	}
	for id, label := range map[string]string{"panel": "執筆計画をパネルで開く", "chart": "執筆計画を画面で開く"} {
		if _, err := h.RegisterCommand(sdk.Command{ID: "open-" + id, Title: label}, func() { h.OpenView(id) }); err != nil {
			return err
		}
	}
	return nil
}
func (p *planner) copyPlan() plan { v := p.data; v.Tasks = slices.Clone(v.Tasks); return v }
func (p *planner) commit(v plan) bool {
	if !p.save(v) {
		return false
	}
	p.data = v
	return true
}
func day(v string) time.Time       { d, _ := time.Parse(time.DateOnly, v); return d }
func date(d time.Time) string      { return d.Format(time.DateOnly) }
func shift(v string, n int) string { return date(day(v).AddDate(0, 0, n)) }
func (t task) valid() bool {
	return t.Name != "" && !day(t.Start).IsZero() && !day(t.End).IsZero() && t.Start <= t.End && t.Goal >= 0 && t.Goal <= 100000000
}
func (t task) summary(today string, rest [7]bool) string {
	if t.Done {
		return "完了"
	}
	if t.End < today {
		return "期限超過"
	}
	if t.Goal == 0 {
		return ""
	}
	if t.Count < 0 && t.File != "" {
		return "字数未取得"
	}
	left := t.Goal - max(0, t.Count)
	if left <= 0 {
		return "目標達成"
	}
	a, b := day(max(today, t.Start)), day(t.End)
	days := (b.Unix()-a.Unix())/86400 + 1
	work := 0
	for i := 0; i < 7; i++ {
		if !rest[a.AddDate(0, 0, i).Weekday()] {
			work += int((days + 6 - int64(i)) / 7)
		}
	}
	if work == 0 {
		return "執筆日なし"
	}
	return fmt.Sprintf("%d 字 / 日", (left+work-1)/work)
}
func (p *planner) edit(i int, t task) {
	p.index = i
	p.draft = &t
	p.deleting = false
	p.name = ui.NewSignal(t.Name)
	p.start = ui.NewSignal(t.Start)
	p.end = ui.NewSignal(t.End)
	p.goal = ui.NewSignal(strconv.Itoa(t.Goal))
	p.bump()
}
func (p *planner) fail(msg string) { p.problem = msg; p.bump() }
func (p *planner) form() {
	t := p.draft
	title("予定の編集")
	field("工程名", p.name)
	note("開始日（年-月-日）")
	field("開始日", p.start)
	if !t.Mark {
		note("終了日（当日を含む）")
		field("終了日", p.end)
	}
	note("目標字数（0 で無効）")
	field("目標字数", p.goal)
	if t.File != "" {
		note(t.File + " ・編集時に空白を除いて集計")
	}
	actions(func() {
		label := "締切にする"
		if t.Mark {
			label = "期間に戻す"
		}
		button(label, false, func() { t.Mark = !t.Mark; p.bump() })
		button("開いている原稿と連携", false, func() {
			sel, e := p.h.GetSelection()
			if e != nil || sel == nil || sel.DocumentPath == nil {
				p.fail("先に作品の原稿を開いてください")
				return
			}
			t.File = *sel.DocumentPath
			t.Count = -1
			p.bump()
		})
		if t.File != "" {
			button("解除", false, func() { t.File = ""; t.Count = 0; p.bump() })
		}
	})
	actions(func() {
		button("保存", true, func() {
			v := *t
			v.Name = strings.TrimSpace(p.name.Peek())
			v.Start = p.start.Peek()
			v.End = p.end.Peek()
			if v.Mark {
				v.End = v.Start
			}
			n, e := strconv.Atoi(p.goal.Peek())
			v.Goal = n
			if e != nil || !v.valid() {
				p.fail("工程名、日付（例 2026-12-24）、順序、目標字数（0〜1億）を確認してください")
				return
			}
			next := p.copyPlan()
			if p.index < 0 {
				next.Tasks = append(next.Tasks, v)
			} else {
				if old := next.Tasks[p.index]; old.File == v.File {
					v.Count = old.Count
				}
				next.Tasks[p.index] = v
			}
			if p.commit(next) {
				p.draft = nil
				p.offset = int((day(v.Start).Unix() - day(date(p.h.Now())).Unix()) / 86400)
			}
		})
		button("取消", false, func() { p.draft = nil; p.fail("") })
		if p.index >= 0 {
			label := "削除"
			if p.deleting {
				label = "削除を確定"
			}
			button(label, false, func() {
				if !p.deleting {
					p.deleting = true
					p.bump()
					return
				}
				v := p.copyPlan()
				v.Tasks = slices.Delete(v.Tasks, p.index, p.index+1)
				if p.commit(v) {
					p.draft = nil
				}
			})
		}
	})
}

type drag struct {
	Index int
	Day   string
}

func (t task) moved(from, to string) task {
	switch {
	case t.Start != t.End && from == t.Start:
		t.Start = min(to, t.End)
	case t.Start != t.End && from == t.End:
		t.End = max(to, t.Start)
	default:
		n := int((day(to).Unix() - day(from).Unix()) / 86400)
		t.Start = shift(t.Start, n)
		t.End = shift(t.End, n)
	}
	return t
}
func (p *planner) render(width int) {
	p.panel(func() {
		if p.draft != nil {
			p.form()
			return
		}
		today := date(p.h.Now())
		first := shift(today, p.offset)
		actions(func() {
			button("＋ 予定", true, func() { p.edit(-1, task{Start: first, End: shift(first, 2)}) })
			button("前週", false, func() { p.offset -= 7; p.bump() })
			button("今日", false, func() { p.offset = 0; p.bump() })
			button("翌週", false, func() { p.offset += 7; p.bump() })
			if width == 7 {
				button("広げる", false, func() { p.h.OpenView("chart") })
			} else {
				button("パネル", false, func() { p.h.OpenView("panel") })
			}
		})
		title(first + "  〜  " + shift(first, width-1))
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 11)).Children(func() { p.row(-1, task{}, first, today, width) })
		if len(p.data.Tasks) == 0 {
			note("「＋ 予定」で初稿や推敲の期間を登録できます。")
		}
		for i, t := range p.data.Tasks {
			card(strconv.Itoa(i), func() {
				name := t.Name
				if t.Mark {
					name = "◆ " + name
				}
				title(name)
				line := t.Start
				if !t.Mark {
					line += " 〜 " + t.End
				}
				note(line)
				p.row(i, t, first, today, width)
				actions(func() {
					label := "完了にする"
					if t.Done {
						label = "再開"
					}
					button(label, false, func() { v := p.copyPlan(); v.Tasks[i].Done = !t.Done; p.commit(v) })
					button("編集", false, func() { p.edit(i, t) })
					button("開始日へ", false, func() { p.offset = int((day(t.Start).Unix() - day(today).Unix()) / 86400); p.bump() })
				})
				info := t.summary(today, p.data.Rest)
				if t.Goal > 0 {
					if t.File != "" && t.Count >= 0 {
						info += fmt.Sprintf("   %d / %d 字", t.Count, t.Goal)
					} else {
						info += fmt.Sprintf("   目標 %d 字", t.Goal)
					}
				}
				if info != "" {
					note(info)
				}
			})
		}
		note("曜日を押すと毎週休み。バーの端をドラッグして期間を変更し、中央で移動します。")
		actions(func() {
			for _, n := range []int{-1, 1} {
				button(fmt.Sprintf("未完了を%+d日", n), false, func() {
					v := p.copyPlan()
					for i, t := range v.Tasks {
						if !t.Done && !t.Mark {
							v.Tasks[i].Start = shift(t.Start, n)
							v.Tasks[i].End = shift(t.End, n)
						}
					}
					p.commit(v)
				})
			}
		})
	})
}
func (p *planner) row(i int, t task, first, today string, width int) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
		for j := 0; j < width; j++ {
			d := shift(first, j)
			w := day(d).Weekday()
			bg, ink := s.Palette.Background, s.Palette.Text
			label := ""
			active := i >= 0 && d >= t.Start && d <= t.End
			if p.data.Rest[w] {
				bg = s.Palette.Border
			}
			if i < 0 {
				label = string([]rune("日月火水木金土")[w]) + "\n" + d[8:]
				if p.data.Rest[w] {
					label = "休\n" + d[8:]
				}
			}
			if active {
				bg = s.Palette.Accent
				ink = s.Palette.AccentText
				if t.Done {
					bg = s.Palette.TextMuted
					label = "✓"
				} else if t.Mark {
					label = "◆"
				} else if d == t.Start || d == t.End {
					label = "│"
				}
			}
			b := ui.Box().Style(s.Width(0), s.Grow(1), s.Height(24), s.Background(bg), s.Align(s.Center), s.Justify(s.Center))
			if d == today {
				b.Style(s.BorderWidth(2), s.BorderColor(s.Palette.Text))
			}
			if i < 0 {
				b.Style(s.Height(42)).OnClick(func() { v := p.copyPlan(); v.Rest[w] = !v.Rest[w]; p.commit(v) })
			} else {
				if active {
					b.Drag(drag{i, d})
				}
				b.OnDrop(func(src drag, _ ui.Point) {
					if src.Index == i {
						v := p.copyPlan()
						v.Tasks[i] = t.moved(src.Day, d)
						p.commit(v)
					}
				})
			}
			b.Children(func() {
				if label != "" {
					ui.Text(label).Style(s.FontSize(11), s.TextColor(ink))
				}
			})
		}
	})
}
