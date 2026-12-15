package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestPaperFormats(t *testing.T) {
	text := strings.Repeat("　夕方の駅には、まだ少し夏の暑さが残っていた。次の電車が来るまで、あと十五分。私は鞄から文庫本を取り出した。\n", 110)
	for _, tc := range []struct {
		name string
		w, h float64
	}{{"A4", 210, 297}, {"A5", 148, 210}, {"B5", 182, 257}, {"B6", 128, 182}, {"A6", 105, 148}, {"カスタム", 132, 210}} {
		for _, horizontal := range []bool{false, true} {
			name := tc.name + "-vertical"
			if horizontal {
				name = tc.name + "-horizontal"
			}
			t.Run(name, func(t *testing.T) {
				a := &application{settings: defaultWritingSettings(), fonts: []string{defaultFontLabel}}
				s := &a.settings
				s.horizontal, s.paged, s.paperMode = horizontal, true, true
				s.paper.Format, s.paper.Width, s.paper.Height = tc.name, 132, 210
				s.paper.Zoom = 55
				p := s.paper.layout(1)
				if math.Abs(float64(p.Width)*25.4/96-tc.w) > .001 || math.Abs(float64(p.Height)*25.4/96-tc.h) > .001 {
					t.Fatal(p)
				}
				tab := a.addTab(text, document.File{})
				tab.apply(*s, 1)
				v := ui.NewTester(func() { tab.editor.WritingView(false) }, 1040, 760)
				v.Frame()
				_, pages := tab.editor.PageSummary()
				if pages < 2 {
					t.Fatal("no page break")
				}
				t.Logf("%g × %g mm, %d pages", tc.w, tc.h, pages)
				saveSettingsPNG(t, v, "size-"+name+".png")
				s.paper.Zoom = 150
				tab.apply(*s, 1)
				v.Frame()
				if _, n := tab.editor.PageSummary(); n != pages {
					t.Fatalf("zoom changed count to %d", n)
				}
			})
		}
	}
}

func TestPaperSettings(t *testing.T) {
	a := &application{settings: defaultWritingSettings(), fonts: []string{defaultFontLabel}}
	a.state.settings = map[string]json.RawMessage{}
	a.settings.paged, a.settings.paperMode = true, true
	a.settings.paper.Format = "カスタム"
	a.settings.paper.Width = 132
	a.settings.paper.Spread = true
	a.settings.paper.Zoom = 75
	a.settings.paper.TwoColumns = true
	a.settings.paper.Gap = 6.5
	a.storeWritingSettings()
	want := a.settings.paper
	a.settings = defaultWritingSettings()
	a.loadWritingSettings()
	if !a.settings.paperMode || !a.settings.paged || a.settings.paper != want {
		t.Fatalf("paper settings lost: %+v", a.settings)
	}
	a.addTab("春の海。", document.File{})
	v := ui.NewTester(a.view, 1100, 900)
	for _, label := range []string{"設定", "編集表示"} {
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	for _, label := range []string{"用紙幅", "表示倍率", "見開きで表示", "ノド", "段間"} {
		if _, ok := v.Find(label); !ok {
			t.Fatalf("missing %s", label)
		}
	}
	saveSettingsPNG(t, v, "paper-settings.png")
}
