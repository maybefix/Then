package main

import (
	_ "embed"
	"encoding/json"
	"fmt"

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
	data                    plan
	offset, index           int
	draft                   *task
	name, start, end, goal  *ui.Signal[string]
	deleting, options, zoom bool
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
	if p.index < 0 {
		title("新しい予定")
	} else {
		title("予定の編集")
	}
	actions(func() {
		button("期間", !t.Mark, func() { t.Mark = false; p.bump() })
		button("◆ 締切", t.Mark, func() { t.Mark = true; p.bump() })
	})
	note("工程名")
	field("工程名", p.name)
	if t.Mark {
		dateInput("締切日", p.start)
	} else {
		dateInput("開始日", p.start)
	}
	if !t.Mark {
		dateInput("終了日", p.end)
	}
	note("目標字数（0 で無効）")
	field("目標字数", p.goal)
	if t.File != "" {
		status := "編集時に空白を除いて集計"
		if t.Count >= 0 {
			status = fmt.Sprintf("%d 字", t.Count)
		}
		note(t.File + " ・" + status)
	}
	actions(func() {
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
				p.offset = days(date(p.h.Now()), v.Start)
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
