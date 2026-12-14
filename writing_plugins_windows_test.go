package main

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"thennative/internal/document"
	"thennative/internal/plugin"
	"thennative/internal/plugin/writing"
	"time"
)

func TestWritingPlugins(t *testing.T) {
	root, file, _ := makePluginTestProject(t)
	project, err := document.ReadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	body, doc, err := document.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 14, 15, 30, 0, 0, time.Local)
	var records []map[string]any
	for i := 1; i <= 175; i++ {
		v := (i*73 + i*i*11) % 101
		if v < 28 {
			continue
		}
		records = append(records, map[string]any{"Start": now.AddDate(0, 0, -i), "Seconds": (v - 27) * 60, "Net": v*25 - 900, "Goal": 2000})
	}
	if err := plugin.SaveProjectData(root, writing.SessionID, map[string]any{"records.v1": map[string]any{"History": records}}); err != nil {
		t.Fatal(err)
	}
	a := &application{settings: defaultWritingSettings(), theme: "default", clock: func() time.Time { return now }}
	a.setProject(project)
	tab := a.addTab("止まった懐中時計。針は三時十五分を指していた。父が息を引き取ったのは、午後三時十五分だった。\n母からの手紙には、赤い傘のことも書いてあった。\n"+body, doc)
	initLocalViewTests(a)
	defer a.destroyPluginRuntime()
	view := ui.NewTester(a.view, 980, 680)
	view.UseScreenReader()
	view.Frame()
	click := func(label string) {
		t.Helper()
		n, ok := view.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		view.ClickAt(ui.Point{X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2})
		view.Frame()
	}
	shot := func(name string) { writeNativePluginShot(t, "grass-20261214-"+name, view.Image()) }
	a.executePluginCommand(writing.SessionID, "open")
	view.Frame()
	shot("start")
	view.MoveTo(ui.Point{X: 944, Y: 462})
	view.Frame()
	shot("inspect")
	if _, ok := view.Find("12/13   57分   +1,200字   1回"); !ok {
		t.Fatal("day details missing")
	}
	view.MoveTo(ui.Point{X: 0, Y: 0})
	view.Frame()
	panel := a.pluginPanelWindow(pluginPanelID(writing.SessionID, "session"))
	old := panel.frame
	panel.frame = ui.Rect{X: 50, Y: 10, W: 235, H: 460}
	a.refreshUI()
	view.Frame()
	shot("narrow")
	panel.frame = old
	a.refreshUI()
	view.Frame()
	click("タイマー（分）25")
	click("執筆を開始")
	tab.editor.InsertText(ui.TextInputRange{}, strings.Repeat("雨のやんだ駅前で、彼は静かに空を見上げた。", 56)+strings.Repeat("雨", 1248-56*len([]rune("雨のやんだ駅前で、彼は静かに空を見上げた。"))))
	now = now.Add(61 * time.Second)
	view.Advance(time.Second)
	view.Frame()
	chip := a.pluginViewForPanel(a.pluginPanelWindow(pluginPanelID(writing.SessionID, "session"))).view.Clock
	shot("session")
	if c := chip(); c.Label != "+1,248字" || c.Progress < .62 || c.Paused {
		t.Fatalf("clock %+v", c)
	}
	a.hidePanel(a.pluginPanelWindow(pluginPanelID(writing.SessionID, "session")), panelClosed)
	view.Frame()
	if a.pluginPanelWindow(pluginPanelID(writing.SessionID, "session")).status != panelMinimized {
		t.Fatal("running chip disappeared")
	}
	a.executePluginCommand(writing.SessionID, "open")
	view.Frame()
	click("一時停止")
	tab.editor.InsertText(ui.TextInputRange{}, "外")
	view.Frame()
	if chip().Label != "+1,248字" {
		t.Fatal("paused edit counted")
	}
	click("再開")
	tab.editor.InsertText(ui.TextInputRange{Start: 0, End: 1}, "")
	view.Frame()
	if chip().Label != "+1,247字" {
		t.Fatal("deletion not counted", chip())
	}
	tab.editor.InsertText(ui.TextInputRange{}, "外")
	view.Frame()
	a.state.setSettingBool("showPanelTaskbarLabels", false)
	a.refreshUI()
	view.Frame()
	for _, name := range []string{"母からの手紙", "赤い傘"} {
		text := tab.editor.Text().String()
		start := len([]rune(strings.Split(text, name)[0]))
		tab.editor.SelectMatch(document.Match{Start: start, End: start + len([]rune(name))})
		view.Frame()
		a.executePluginCommand(writing.ForeshadowID, "new")
		view.Frame()
		view.Type(name)
		view.Frame()
		click("保存")
	}
	tab.editor.SelectMatch(document.Match{Start: 1249, End: 1257})
	view.Frame()
	a.executePluginCommand(writing.ForeshadowID, "new")
	view.Frame()
	shot("blank-title")
	click("保存")
	if len(a.plugins.anchors) != 2 {
		t.Fatal("empty name must not create an anchor")
	}
	view.Type("時計の秘密")
	view.Frame()
	click("保存")
	if len(a.plugins.anchors) != 3 {
		t.Fatalf("anchors %v", a.plugins.anchors)
	}
	tab.editor.SelectMatch(document.Match{Start: 1272, End: 1295})
	view.Frame()
	a.executePluginCommand(writing.ForeshadowID, "resolve")
	view.Frame()
	shot("choose")
	click("ここに回収を登録")
	shot("resolved")
	a.theme = "dark"
	a.refreshUI()
	view.Frame()
	shot("dark")
	a.theme = "default"
	a.refreshUI()
	view.Frame()
	if len(a.plugins.anchors) != 4 {
		t.Fatal("missing payoff")
	}
	click("布石へ移動")
	if tab.editor.Selection().Range.Start != 1249 {
		t.Fatal("jump failed")
	}
	a.executePluginCommand(writing.SessionID, "open")
	view.Frame()
	click("終了して記録")
	shot("result")
	click("完了")
	click("表示設定")
	click("純増文字数")
	click("設定を保存")
	shot("words")
	if _, ok := view.Find("純増文字数"); !ok {
		t.Fatal("metric not applied")
	}
	click("執筆を開始")
	now = now.Add(26 * time.Minute)
	view.Advance(time.Second)
	view.Frame()
	if !chip().Paused {
		t.Fatal("timer did not pause")
	}
	click("終了して記録")
	click("記録を取り消す")
	if chip().Active {
		t.Fatal("still running")
	}
	a.reloadNativePlugins()
	view.Frame()
	if _, ok := view.Find("執筆履歴"); !ok {
		t.Fatal("history missing")
	}
}
