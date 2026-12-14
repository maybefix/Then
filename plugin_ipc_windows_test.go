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
	v.ClickAt(ui.Point{X: 690, Y: 350})
	v.Type("足音")
	v.Frame()
	v.ClickAt(ui.Point{X: 926, Y: 480})
	shot("saved")
	if len(a.plugins.anchors) == 0 {
		t.Fatal("missing anchor")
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
