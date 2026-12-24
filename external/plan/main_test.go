package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"testing"
	sdk "thennative/pluginsdk"
	"time"
)

type fake struct {
	sdk.Host
	value any
}

func (h *fake) Now() time.Time                   { return day("2026-12-24") }
func (h *fake) StorageGet(string) (any, error)   { return h.value, nil }
func (h *fake) StorageSet(_ string, v any) error { h.value = v; return nil }
func TestPlan(t *testing.T) {
	h := &fake{}
	p := &planner{base: base{h: h, rev: ui.NewSignal(0), ready: true}}
	a := task{Name: "第一章　初稿", Start: "2026-12-23", End: "2026-12-28", File: "01.md", Goal: 5000, Count: 1520}
	v := plan{Tasks: []task{a, {Name: "推敲", Start: "2026-12-27", End: "2026-12-30"}, {Name: "入稿", Start: "2026-12-30", End: "2026-12-30", Mark: true}}}
	v.Rest[0] = true
	if a.summary(date(h.Now()), v.Rest) != "870 字 / 日" || a.moved("2026-12-24", "2026-12-29").End != "2027-01-02" || a.moved(a.Start, "2026-12-25").End != a.End {
		t.Fatal(a)
	}
	p.commit(v)
	p.data = plan{}
	p.load(sdk.WorkspaceSnapshot{HasProject: true}, &p.data)
	if len(p.data.Tasks) != 3 || p.data.Tasks[0] != a {
		t.Fatal(p.data)
	}
	for _, size := range []int{7, 21} {
		if size == 21 {
			p.data.Tasks = []task{
				{Name: "構成を決める", Start: "2026-12-19", End: "2026-12-21", Done: true},
				{Name: "取材メモの整理", Start: "2026-12-20", End: "2026-12-23", Done: true},
				a,
				{Name: "第二章　初稿", Start: "2026-12-27", End: "2026-12-31", Goal: 6000},
				{Name: "全体の推敲", Start: "2027-01-01", End: "2027-01-04"},
				{Name: "校正", Start: "2027-01-04", End: "2027-01-06"},
				{Name: "入稿", Start: "2027-01-07", End: "2027-01-07", Mark: true},
				{Name: "帰省", Start: "2026-12-29", End: "2026-12-30", Event: true},
			}
		}
		view := ui.NewTester(func() { p.render(size) }, map[int]float32{7: 360, 21: 1000}[size], 550)
		view.UseScreenReader()
		view.Frame()
		view.Frame()
		if path := os.Getenv("PLAN_SHOT"); path != "" {
			if size == 21 {
				path += ".wide.png"
			}
			f, e := os.Create(path)
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if e = png.Encode(f, view.Image()); e != nil {
				t.Fatal(e)
			}
		}
		view.ClickAt(ui.Point{X: 75, Y: map[int]float32{7: 170, 21: 242}[size]})
		view.Frame()
		if p.draft == nil || p.draft.Name != a.Name {
			t.Fatal("工程名から編集できません")
		}
		if size == 21 {
			view.Resize(1000, 850)
			view.Frame()
			view.Frame()
		}
		if path := os.Getenv("PLAN_SHOT"); path != "" {
			if size == 21 {
				path += ".wide"
			}
			f, err := os.Create(path + ".edit.png")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err = png.Encode(f, view.Image()); err != nil {
				t.Fatal(err)
			}
		}
		if size == 7 {
			view.Drag(ui.Point{X: 275, Y: 162}, ui.Point{X: 302, Y: 162})
			view.Frame()
			if p.end.Peek() != "2026-12-29" || p.data.Tasks[0] != a {
				t.Fatal(p.end.Peek(), p.data.Tasks)
			}
			view.ClickAt(ui.Point{X: 267, Y: 516})
			view.Frame()
			if p.draft != nil || p.data.Tasks[0] != a {
				t.Fatal("cancel")
			}
		} else {
			save, ok := view.AccessByRole(ui.RoleButton, "保存")
			if !ok {
				t.Fatal("missing save")
			}
			view.ClickAt(ui.Point{X: 835, Y: 815})
			view.Frame()
			view.Frame()
			if _, ok := view.AccessByRole(ui.RoleButton, "予定を削除"); !ok {
				t.Fatal("missing delete")
			}
			if after, ok := view.AccessByRole(ui.RoleButton, "保存"); !ok || after.Bounds != save.Bounds {
				t.Fatal("menu moved save")
			}
			if path := os.Getenv("PLAN_SHOT"); path != "" {
				f, err := os.Create(path + ".menu.png")
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err = png.Encode(f, view.Image()); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestPlanReorder(t *testing.T) {
	h := &fake{}
	p := &planner{base: base{h: h, rev: ui.NewSignal(0), ready: true}}
	job := task{Name: "初稿", File: "01.md", Goal: 5000, Count: 1500, Start: "2026-12-23", End: "2026-12-28"}
	mark := task{Name: "入稿", Mark: true, Start: "2026-12-29", End: "2026-12-29"}
	event := task{Name: "取材", Event: true, NoImpact: true, Start: "2026-12-24", End: "2026-12-24"}
	p.data.Tasks = []task{job, mark, event}
	view := ui.NewTester(func() { p.render(21) }, 1000, 350)
	view.Frame()
	view.Frame()
	view.Press(ui.Point{X: 26, Y: 244}, 0)
	view.MoveTo(ui.Point{X: 26, Y: 182})
	view.MoveTo(ui.Point{X: 82, Y: 115})
	view.Frame()
	if path := os.Getenv("PLAN_SHOT"); path != "" {
		f, err := os.Create(path + ".drag.png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, view.Image()); err != nil {
			t.Fatal(err)
		}
	}
	view.Release(ui.Point{X: 82, Y: 115})
	view.Frame()
	if p.data.Tasks[0] != event || p.data.Tasks[1] != job || p.data.Tasks[2] != mark {
		t.Fatal("up", p.data)
	}
	view.Drag(ui.Point{X: 26, Y: 132}, ui.Point{X: 85, Y: 202})
	view.Frame()
	p.data = plan{}
	p.load(sdk.WorkspaceSnapshot{HasProject: true}, &p.data)
	if len(p.data.Tasks) != 3 || p.data.Tasks[0] != job || p.data.Tasks[1] != event || p.data.Tasks[2] != mark {
		t.Fatal("down", p.data)
	}
}

func TestEventCapacity(t *testing.T) {
	a, b := "2026-12-24", "2026-12-27"
	half := task{Start: a, End: b, Event: true, Half: true}
	full := task{Start: "2026-12-25", End: "2026-12-26", Event: true}
	rest := [7]bool{true}
	job := task{Start: a, End: b, Goal: 1200}
	normal := task{Event: true, NoImpact: true, Start: a, End: b}
	if job.summary(a, rest, normal) != "400 字 / 日" || capacity(a, b, rest, []task{normal, half, full}) != 1 {
		t.Fatal("event changed capacity")
	}
	if got := job.summary(a, rest, half, half, full); got != "2400 字 / 日" {
		t.Fatal(got)
	}
	if got := job.summary(a, rest, task{Event: true, Start: a, End: b}); got != "執筆日なし" {
		t.Fatal(got)
	}
}
func TestPlanResize(t *testing.T) {
	p := &planner{base: base{h: &fake{}, rev: ui.NewSignal(0), ready: true}}
	p.data.Tasks = []task{{Name: "初稿", Start: "2026-12-23", End: "2026-12-28", Goal: 5000}}
	view := ui.NewTester(func() { p.render(21) }, 1000, 630)
	view.Frame()
	view.Frame()
	pt := ui.Point{X: 598, Y: 132}
	view.MoveTo(pt)
	view.Frame()
	if view.Cursor() != s.CursorResizeEW {
		t.Fatalf("cursor %d", view.Cursor())
	}
	view.Drag(pt, ui.Point{X: 666, Y: 132})
	view.Frame()
	if p.data.Tasks[0].End != "2026-12-30" {
		t.Fatal(p.data)
	}
	p.edit(-1, task{Event: true, Name: "出張", Start: "2026-12-25", End: "2026-12-26"})
	view.Frame()
	view.Frame()
	if path := os.Getenv("PLAN_SHOT"); path != "" {
		f, e := os.Create(path + ".event.png")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = png.Encode(f, view.Image()); e != nil {
			t.Fatal(e)
		}
	}
	view.ClickAt(ui.Point{X: 485, Y: 596})
	view.Frame()
	view.Frame()
	if path := os.Getenv("PLAN_SHOT"); path != "" {
		f, err := os.Create(path + ".picker.png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, view.Image()); err != nil {
			t.Fatal(err)
		}
	}
	view.ClickAt(ui.Point{X: 603, Y: 497})
	view.Frame()
	view.Frame()
	rows, idx := p.liveTasks()
	if idx != 1 || rows[idx].Start != "2026-12-24" || rows[idx].End != "2026-12-26" || len(p.data.Tasks) != 1 {
		t.Fatal(rows, p.data.Tasks)
	}
	view.ClickAt(ui.Point{X: 952, Y: 595})
	view.Frame()
	view.Frame()
	if len(p.data.Tasks) != 2 || p.data.Tasks[1].Start != "2026-12-24" || p.data.Tasks[1].End != "2026-12-26" || !p.data.Tasks[1].Event {
		t.Fatal(p.data.Tasks)
	}
	p.data = plan{}
	p.load(sdk.WorkspaceSnapshot{HasProject: true}, &p.data)
	if len(p.data.Tasks) != 2 || !p.data.Tasks[1].NoImpact || p.data.Tasks[0].summary("2026-12-24", p.data.Rest, p.data.Tasks...) != "715 字 / 日" {
		t.Fatal(p.data.Tasks)
	}
}
