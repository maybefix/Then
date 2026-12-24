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
	Event, Half            bool
	Name, Start, End, File string
	Goal, Count            int
	Done, Mark             bool
}
type plan struct {
	Tasks []task
	Rest  [7]bool
}
type planner struct {
	month   string
	more    bool
	pickEnd bool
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
func (t task) summary(today string, rest [7]bool, tasks ...task) string {
	if t.Event {
		if t.Half {
			return "半日休み"
		}
		return "終日休み"
	}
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
	work := capacity(max(today, t.Start), t.End, rest, tasks)
	if work == 0 {
		return "執筆日なし"
	}
	return fmt.Sprintf("%d 字 / 日", (2*left+work-1)/work)
}
func (p *planner) edit(i int, t task) {
	p.month = t.Start[:7] + "-01"
	p.pickEnd = false
	p.index = i
	p.draft = &t
	p.more = false
	p.deleting = false
	p.name = ui.NewSignal(t.Name)
	p.start = ui.NewSignal(t.Start)
	p.end = ui.NewSignal(t.End)
	p.goal = ui.NewSignal(strconv.Itoa(t.Goal))
	if t.Goal == 0 {
		p.goal.Set("")
	}
	p.bump()
}
func (p *planner) fail(msg string) { p.problem = msg; p.bump() }
func (p *planner) form() {
	t := p.draft

	p.details(t)
	actions(func() {
		if p.index >= 0 {
			link("•••", func() { p.more = !p.more; p.deleting = false; p.bump() })
		}
		spacer()
		link("キャンセル", func() { p.draft = nil; p.fail("") })
		button("保存", true, func() {
			v := *t
			v.Name = strings.TrimSpace(p.name.Peek())
			v.Start = p.start.Peek()
			v.End = p.end.Peek()
			if v.Mark {
				v.End = v.Start
			}
			n, e := strconv.Atoi(p.goal.Peek())
			if p.goal.Peek() == "" {
				n = 0
				e = nil
			}
			v.Goal = n
			if v.Event {
				v.Goal = 0
				v.Count = 0
				v.File = ""
				v.Done = false
				e = nil
			}
			if e != nil || !v.valid() {
				switch {
				case v.Name == "":
					p.fail("予定名を入力してください")
				case e != nil || n < 0 || n > 100000000:
					p.fail("目標字数は0〜1億の整数です")
				default:
					p.fail("日付と順序を確認してください")
				}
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
	})
	if p.more {
		actions(func() {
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
