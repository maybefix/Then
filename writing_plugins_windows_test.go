package main

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"thennative/internal/document"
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
	now := time.Now()
	a := &application{settings: defaultWritingSettings(), theme: "default", clock: func() time.Time { return now }}
	a.setProject(project)
	tab := a.addTab("止まった懐中時計。針は三時十五分を指していた。父が息を引き取ったのは、午後三時十五分だった。\n母からの手紙には、赤い傘のことも書いてあった。\n"+body, doc)
	a.initNativePlugins()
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
	shot := func(name string) { writeNativePluginShot(t, "writing-20261214-"+name, view.Image()) }
	a.executePluginCommand(writing.SessionID, "open")
	view.Frame()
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
		click("保存")
	}
	tab.editor.SelectMatch(document.Match{Start: 1249, End: 1257})
	view.Frame()
	a.executePluginCommand(writing.ForeshadowID, "new")
	view.Frame()
	shot("register")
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
	if chip().Active {
		t.Fatal("still running")
	}
	a.reloadNativePlugins()
	view.Frame()
	if _, ok := view.Find("執筆履歴"); !ok {
		t.Fatal("history missing")
	}
}
