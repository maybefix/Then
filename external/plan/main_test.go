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
	view := ui.NewTester(func() { p.render(7) }, 360, 740)
	view.Frame()
	view.Frame()
	if path := os.Getenv("PLAN_SHOT"); path != "" {
		f, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		if e = png.Encode(f, view.Image()); e != nil {
			t.Fatal(e)
		}
	}
}
