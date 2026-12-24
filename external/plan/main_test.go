package main

import (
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
			}
		}
		view := ui.NewTester(func() { p.render(size) }, map[int]float32{7: 360, 21: 1000}[size], 550)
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
		if path := os.Getenv("PLAN_SHOT"); path != "" && size == 7 {
			f, err := os.Create(path + ".edit.png")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err = png.Encode(f, view.Image()); err != nil {
				t.Fatal(err)
			}
		}
		p.draft = nil
	}
}
