package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"thennative/internal/document"
	"thennative/internal/plugin/ticket"
	"thennative/internal/plugin/writing"
)

func TestOfficialIPC(t *testing.T) {
	root, file, _ := makePluginTestProject(t)
	project, err := document.ReadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	body, doc, err := document.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	a := &application{settings: defaultWritingSettings(), theme: "default"}
	a.setProject(project)
	tab := a.addTab(body, doc)
	a.initNativePlugins()
	defer a.destroyPluginRuntime()
	for _, e := range a.plugins.entries {
		if !e.active {
			t.Fatal(e.manifest.ID, a.status)
		}
	}
	v := ui.NewTester(a.view, 980, 680)
	v.UseScreenReader()
	v.Frame()
	shot := func(name string) { v.Frame(); writeNativePluginShot(t, "ipc-"+name, v.Image()) }
	a.executePluginCommand(writing.SessionID, "open")
	shot("session")
	for _, name := range []string{"coral-light", "rose-dark", "default"} {
		a.theme = name
		a.refreshUI()
		shot("theme-" + name)
	}
	v.ClickAt(ui.Point{X: 760, Y: 370})
	v.Frame()
	tab.editor.InsertText(ui.TextInputRange{}, "雨音")
	shot("running")
	chip := a.pluginViewForPanel(a.pluginPanelWindow(pluginPanelID(writing.SessionID, "session"))).view.Clock()
	if !chip.Active || chip.Label != "+2字" {
		t.Fatalf("%+v", chip)
	}
	tab.editor.SelectMatch(document.Match{Start: 0, End: 2})
	v.Frame()
	a.executePluginCommand(writing.ForeshadowID, "new")
	shot("foreshadow")
	session := a.pluginPanelWindow(pluginPanelID(writing.SessionID, "session"))
	threads := a.pluginPanelWindow(pluginPanelID(writing.ForeshadowID, "threads"))
	if session.status != panelOpen || threads.status != panelOpen || threads.shown.X+threads.shown.W > session.shown.X {
		t.Fatal("panels should coexist", session.shown, threads.shown)
	}
	v.ClickAt(ui.Point{X: threads.shown.X + 66, Y: 350})
	v.Type("足音")
	v.Frame()
	v.ClickAt(ui.Point{X: threads.shown.X + 302, Y: 480})
	shot("multi-saved-20261215")
	if len(a.plugins.anchors) == 0 {
		t.Fatal("missing anchor")
	}
	a.hidePanel(threads, panelMinimized)
	v.Frame()
	if session.status != panelOpen {
		t.Fatal("minimizing a view hid another")
	}
	a.openPanel(threads)
	v.Frame()
	if session.status != panelOpen || threads.status != panelOpen {
		t.Fatal("restore hid another view")
	}
	for _, label := range []string{"パネルを一括最小化", "パネルを一括復元"} {
		n, ok := v.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatal(label)
		}
		v.ClickAt(ui.Point{X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2})
		v.Frame()
	}
	if session.status != panelOpen || threads.status != panelOpen {
		t.Fatal("bulk restore lost a view")
	}
	a.executePluginCommand(ticket.PluginID, "create-ticket")
	shot("ticket")
	v.Type("雨音")
	shot("typed")
	v.ClickAt(ui.Point{X: 820, Y: 520})
	v.Frame()
	if a.plugins.activeModalKey != "" {
		t.Fatal("modal still open")
	}
}
