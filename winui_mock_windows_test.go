package main

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"os"
	"testing"
	"time"
)

func TestWinUIMock(t *testing.T) {
	dir := os.Getenv("THEN_WINUI_PREVIEW")
	if dir == "" {
		t.Skip("preview only")
	}
	fx := newSessionFixture(t)
	if err := os.WriteFile(fx.first, []byte(`# 灯台の鍵
　朝の六時、港にはまだ夜の匂いが残っていた。
　桟橋の端で、父が古いラジオを耳に当てている。天気予報の声が、波の音に混じって途切れた。
「今日、渡れるかな」
　父は答えず、上着のポケットから小さな鍵を取り出した。真鍮の、ずしりと重い鍵だった。
「灯台の裏口だ。まだ使えるはずだよ」
　掌にのせると、鍵は思いのほか温かかった。
　沖の霧がゆっくりとほどけていく。その向こうに、白い塔の先がほんの少しだけ見えた。
　十年ぶりに見る島は、記憶の中のものよりもずっと小さい。`), 0600); err != nil {
		t.Fatal(err)
	}
	for i, d := range themeCatalog {
		if !isFluentTheme(d.id) {
			continue
		}
		func() {
			defer func() { themeCatalog[i] = d }()
			h := startSessionWork(t, portalModes[0], fx)
			a, v := h.app, h.view
			a.theme = d.id
			a.state.setSettingBool("showDocumentTabIcons", true)
			t.Log("icons", fluentIconFont())
			a.settings.horizontal = false
			v.Resize(1360, 840)
			v.SetScale(1)
			tab := h.open(fx.first)
			h.open(fx.second)
			a.selectTab(tab)
			a.openPanel(&a.panels.outline)
			a.snapPanel(&a.panels.outline, snapLeft)
			a.openPanel(&a.panels.search)
			a.snapPanel(&a.panels.search, snapRight)
			a.search.query = "灯台"
			var bounds []ui.Rect
			for n, prefix := range []string{"current-", "preview-"} {
				if n == 1 {
					m := d
					if d.dark {
						m.tabs = "#202124"
						m.sidebarBg = "#2b2b2b"
						m.bg = "#252525"
						m.accent = "#71c6ff"
						m.border = "#404040"
					} else {
						m.tabs = "#eff1f5"
						m.sidebarBg = "#f9f9f9"
						m.bg = "#ffffff"
						m.accent = "#0067b5"
						m.border = "#dedfe2"
					}
					m.status = m.tabs
					m.topbarBg = m.tabs
					m.surface = m.bg
					m.winUIPreview = true
					m.radiusControl = 5
					m.radiusBtn = 5
					themeCatalog[i] = m
					a.theme = "default"
					a.refreshUI()
					v.Frame()
					a.theme = d.id
				}
				a.refreshUI()
				v.Frame()
				v.Frame()
				for j, label := range []string{outlinePanelTitle + "パネル", "検索パネル", "パネル一覧"} {
					r, ok := v.Find(label)
					if !ok {
						t.Fatal(label)
					}
					if n == 0 {
						bounds = append(bounds, r)
					} else if (j < 2 && (bounds[j].X != r.X || bounds[j].W != r.W)) || (j == 2 && r.H < 32) {
						t.Fatalf("%s moved", label)
					}
				}
				saveThemeVerifyPNG(t, v, dir, prefix+d.id+".png")
				if n == 1 {
					for _, width := range []float32{1360, 960} {
						height := float32(840)
						if width == 960 {
							height = 720
							v.Resize(960, 720)
							v.Frame()
							v.Frame()
							saveThemeVerifyPNG(t, v, dir, "compact-"+d.id+".png")
						}
						for _, label := range []string{"ファイルメニュー", "テーマを選択", "設定", "パネル一覧"} {
							r, ok := v.Find(label)
							if !ok || r.X < 0 || r.X+r.W > width || r.H < 32 || r.Y+r.H > height-4 {
								t.Fatalf("%s %v %v", label, r, ok)
							}
						}
					}
					v.Resize(1360, 840)
					v.Frame()
					v.Frame()
					for _, scope := range []string{"作品", "ライブラリ", "文書", "置換を表示", "置換を隠す"} {
						if err := v.Click(scope); err != nil {
							t.Fatal(err)
						}
						v.Frame()
					}
					if a.projectSearch.scope != searchDocument || a.search.showReplace {
						t.Fatal("search controls did not reset")
					}
					a.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
					if err := v.Click("ファイルメニュー"); err != nil {
						t.Fatal(err)
					}
					v.Frame()
					if _, ok := v.Find("新規ファイル"); !ok {
						t.Fatal("file menu missing")
					}
					saveThemeVerifyPNG(t, v, dir, "menu-"+d.id+".png")
					v.Key(0, ui.KeyEscape)
					v.Frame()
					v.SetPreferences(ui.Preferences{})
					r, _ := v.Find("設定")
					pt := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
					frame := 0
					record := func(count int) {
						dest := os.Getenv("THEN_WINUI_FRAMES")
						if dest == "" || d.dark {
							return
						}
						for k := 0; k < count; k++ {
							v.Advance(25 * time.Millisecond)
							v.Frame()
							saveThemeVerifyPNG(t, v, dest, fmt.Sprintf("%03d.png", frame))
							frame++
						}
					}
					record(10)
					v.MoveTo(pt)
					v.Frame()
					record(14)
					v.MoveTo(ui.Point{X: r.X - 6, Y: r.Y + 10})
					v.Frame()
					record(10)
					v.MoveTo(pt)
					v.Frame()
					shot := func(name string, ms int) uint8 {
						v.Advance(time.Duration(ms) * time.Millisecond)
						v.Frame()
						saveThemeVerifyPNG(t, v, dir, name+"-"+d.id+".png")
						return v.Image().RGBAAt(int(r.X+4), int(r.Y+5)).R
					}
					mid := shot("hover-mid", 35)
					hover := shot("hover", 110)
					record(8)
					v.Press(pt, 0)
					v.Frame()
					record(6)
					pressed := shot("pressed", 70)
					if mid == hover || hover == pressed {
						t.Errorf("motion samples %v %v %v", mid, hover, pressed)
					}
					v.Release(pt)
					v.Frame()
					record(20)
					v.Advance(time.Second)
					v.Frame()
					if !a.settingsOpen {
						t.Fatal("settings missing")
					}
					saveThemeVerifyPNG(t, v, dir, "settings-"+d.id+".png")
					if err := v.Click("画面構成"); err != nil {
						t.Fatal(err)
					}
					v.Frame()
					if a.settingsTab != settingsTabWorkspace {
						t.Fatal("navigation failed")
					}
					saveThemeVerifyPNG(t, v, dir, "workspace-"+d.id+".png")
					record(18)
					const toggle = "タブにファイルの種類のアイコンを表示"
					before := a.showDocumentTabIcons()
					if err := v.Click(toggle); err != nil {
						t.Fatal(err)
					}
					v.Frame()
					record(18)
					if before == a.showDocumentTabIcons() {
						t.Fatal("switch did not change")
					}
					if err := v.Click(toggle); err != nil {
						t.Fatal(err)
					}
					v.Frame()
					record(24)
					if before != a.showDocumentTabIcons() {
						t.Fatal("switch did not reset")
					}
					if err := v.Click("設定を閉じる"); err != nil {
						t.Fatal(err)
					}
					v.Frame()
					v.SetPreferences(ui.Preferences{ReduceMotion: true})
					if err := v.Click("パネル一覧"); err != nil {
						t.Fatal(err)
					}
					v.Advance(time.Second)
					v.Frame()
					if _, ok := v.Find(ideaPanelTitle + "を開く"); !ok {
						t.Fatal("launcher missing")
					}
					saveThemeVerifyPNG(t, v, dir, "launcher-"+d.id+".png")
				}
			}
		}()
	}
}
