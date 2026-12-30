package main

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTabAndSettingsInk(t *testing.T) {
	for _, d := range themeCatalog {
		fg, muted, accent := d.settingsNavColors()
		if hexContrast(fg, d.tabs) < 4.5 || hexContrast(muted, d.tabs) < 4.5 || hexContrast(accent, d.tabs) < 3 {
			t.Errorf("%s: navigation colors %s %s %s on %s", d.id, fg, muted, accent, d.tabs)
		}
	}
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	a, v := h.app, h.view
	a.theme = "default"
	a.state.setSettingBool("showDocumentTabIcons", true)
	a.refreshUI()
	v.Resize(1200, 760)
	h.open(fx.second)
	v.MoveTo(ui.Point{X: 600, Y: 500})
	check := func(name string) {
		t.Helper()
		v.Frame()
		img := v.Image()
		saveThemeVerifyPNG(t, v, os.Getenv("THEN_TAB_INK"), name+".png")
		count := 0
		for _, tab := range v.AccessAll() {
			if tab.Role != ui.RoleTab || tab.Bounds.Y > 50 {
				continue
			}
			count++
			b := tab.Bounds
			visible := 0
			for y := int(b.Y+b.H/2) - 9; y < int(b.Y+b.H/2)+9; y++ {
				for x := int(b.X) + 10; x < int(b.X)+26; x++ {
					c := img.RGBAAt(x, y)
					if tab.Selected && c.R < 130 || !tab.Selected && c.R > 100 {
						visible++
					}
				}
			}
			if visible < 6 {
				t.Errorf("%s: low contrast icon on %s, selected=%v, bounds=%v", name, tab.Name, tab.Selected, b)
			}
		}
		if count != 2 {
			t.Fatalf("expected two tabs, got %d", count)
		}
	}
	check("second")
	h.open(fx.first)
	check("first")
	dir := os.Getenv("THEN_TAB_INK")
	if err := v.Hover(a.active.name()); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	h.click(a.active.name() + "のタブメニュー")
	saveThemeVerifyPNG(t, v, dir, "tab-menu.png")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	h.click("ファイルメニュー")
	saveThemeVerifyPNG(t, v, dir, "file-menu.png")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	h.click("設定")
	saveThemeVerifyPNG(t, v, os.Getenv("THEN_TAB_INK"), "settings.png")
	v.Key(0, ui.KeyEscape)
	v.Frame()
	a.theme = "precious-light"
	a.refreshUI()
	v.Frame()
	h.click("ファイルメニュー")
	saveThemeVerifyPNG(t, v, dir, "precious-file.png")
	newFile := h.box("新規ファイル")
	if c := v.Image().RGBAAt(int(newFile.X+newFile.W/2), int(newFile.Y+5)); c.R > 100 || c.B < c.R {
		t.Errorf("expected blue file menu behind white labels, got %v", c)
	}
	v.Key(0, ui.KeyEscape)
	a.theme = "default"
	a.openPanel(&a.panels.ideas)
	a.openPanel(&a.panels.search)
	for i, font := range []string{"BIZ UDゴシック", "Yu Gothic UI"} {
		a.uiFont = font
		a.refreshUI()
		v.Resize(580, 600)
		v.Frame()
		v.Frame()
		if b := h.box(outlinePanelTitle + "（表示中）"); b.W < taskFileMinWidth || a.panels.taskScroll.MaxX() > 0 {
			t.Errorf("%s: expected abbreviated names without overflow, got %v", font, b)
		} else if label, ok := v.Find(outlinePanelTitle); !ok || label.X-b.X < 7+16+4 {
			t.Errorf("%s: insufficient inset before icon, button=%v label=%v", font, b, label)
		}
		saveThemeVerifyPNG(t, v, dir, fmt.Sprintf("taskbar-%d.png", i))
	}
}

func TestTaskbarIconCenters(t *testing.T) {
	h := startSessionWork(t, portalModes[0], newSessionFixture(t))
	a, v := h.app, h.view
	a.theme = "precious-light"
	a.openPanel(&a.panels.ideas)
	a.openPanel(&a.panels.search)
	a.state.setSettingBool("showPanelTaskbarLabels", false)
	v.Resize(640, 480)
	for i, font := range []string{"BIZ UDゴシック", "Yu Gothic UI"} {
		a.uiFont = font
		a.refreshUI()
		h.settle()
		saveThemeVerifyPNG(t, v, os.Getenv("THEN_TAB_INK"), fmt.Sprintf("icons-%d.png", i))
		img := v.Image()
		for _, title := range []string{outlinePanelTitle, searchPanelTitle, ideaPanelTitle} {
			b := h.box(title + "（表示中）")
			// Measure the dark glyph on the light footer, excluding the border and underline.
			left, right := int(b.W), -1
			for y := 4; y < int(b.H)-4; y++ {
				for x := 2; x < int(b.W)-2; x++ {
					if img.RGBAAt(int(b.X)+x, int(b.Y)+y).R < 140 {
						left, right = min(left, x), max(right, x)
					}
				}
			}
			if right < left || abs32(float32(left+right+1)-b.W) > 2 {
				t.Errorf("%s %s: ink %d..%d in %v", font, title, left, right, b)
			}
		}
	}
}

func TestWinUIReadingChrome(t *testing.T) {
	for _, d := range themeCatalog {
		id := d.id
		p := writingColorsForTheme(id, "")
		if !p.def.winUIPreview || p.def.previewSize(11, 13) != 13 || p.def.material != d.material || p.def.editorBg != d.editorBg {
			t.Fatalf("%s: expected WinUI controls and original manuscript and material", id)
		}
		if os.Getenv("THEN_WINUI_READING") == "" && id != "winui-light" && id != "winui-dark" && id != themeCatalog[0].id {
			continue
		}
		t.Run(id, func(t *testing.T) {
			fx := newSessionFixture(t)
			path := filepath.Join(filepath.Dir(fx.second), "港町の記録と灯台のある風景.md")
			const heading = "灯台の鍵と古いラジオの話"
			if err := os.WriteFile(path, []byte("# "+heading+"\n　港にはまだ夜の匂いが残っていた。\n## 海辺の町に残された最後の渡し舟\n　朝の六時、船が着いた。"), 0600); err != nil {
				t.Fatal(err)
			}
			h := startSessionWork(t, portalModes[0], fx)
			a, v := h.app, h.view
			a.theme = id
			a.refreshUI()
			v.Resize(1200, 760)
			h.open(path)
			a.openPanel(&a.panels.outline)
			a.snapPanel(&a.panels.outline, snapLeft)
			v.Frame()
			v.Frame()
			h.treeRow(path)
			if err := v.Hover("10-本文 の項目"); err != nil {
				t.Fatal(err)
			}
			v.Frame()
			dir := os.Getenv("THEN_WINUI_READING")
			saveThemeVerifyPNG(t, v, dir, "tree-"+id+".png")
			switchFilePanel(t, v, fileTreeTitle, documentOutlineTitle)
			v.Frame()
			if _, ok := v.Find("現在の原稿の見出し"); !ok {
				t.Fatal("outline missing")
			}
			saveThemeVerifyPNG(t, v, dir, "outline-"+id+".png")
		})
	}
}

func TestWinUIContextMenus(t *testing.T) {
	for _, id := range []string{"winui-light", "winui-dark"} {
		t.Run(id, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, portalModes[0], fx)
			a, v := h.app, h.view
			a.ui.ctx.SetMenuPresentation(ui.PopoverMenus)
			a.testBackdrop = true
			v.Resize(1280, 800)
			h.open(fx.first)
			h.click("テーマを選択")
			h.click("シンプル")
			variant := "ライト"
			if id == "winui-dark" {
				variant = "ダーク"
			}
			h.click("WinUIを" + variant + "で試す")
			h.click("閉じる")
			if a.theme != id || a.palette.def.id != id {
				t.Fatalf("theme = %q, palette = %q", a.theme, a.palette.def.id)
			}
			a.openPanel(&a.panels.outline)
			a.snapPanel(&a.panels.outline, snapLeft)
			v.Frame()
			v.Frame()
			if !a.palette.def.winUIPreview || a.palette.backdrop || a.palette.def.material != "" {
				t.Fatal("expected opaque WinUI")
			}
			check := func(name, item string) {
				v.Frame()
				row, ok := v.Find(item)
				if !ok || row.H < 36 {
					t.Fatalf("%s row %q: %+v", name, item, row)
				}
				saveThemeVerifyPNG(t, v, os.Getenv("THEN_WINUI_CONTEXT"), name+"-"+id+".png")
				v.Key(0, ui.KeyEscape)
				v.Frame()
			}
			r := h.treeRow(filepath.Dir(fx.second)).Bounds
			v.RightClickAt(ui.Point{X: r.X + 70, Y: r.Y + r.H/2})
			check("tree", "名前を変更")
			v.RightClickAt(ui.Point{X: 760, Y: 320})
			check("editor", "独自記法")
			if err := v.RightClick(a.active.name()); err != nil {
				t.Fatal(err)
			}
			check("tab", "閉じたタブを開き直す")
		})
	}
}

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
	for _, d := range themeCatalog {
		if d.id != "fluent-light" && d.id != "fluent-dark" {
			continue
		}
		func() {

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
					a.theme = "winui-light"
					if d.dark {
						a.theme = "winui-dark"
					}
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
