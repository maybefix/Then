package main

import (
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWorkspaceMotion(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	a, v := h.app, h.view
	v.SetPreferences(ui.Preferences{})
	v.Frame()
	p := &a.panels.outline
	shot := func(name string) {
		v.Frame()
		v.Advance(42 * time.Millisecond)
		v.Frame()
		savePanelDockPNG(t, v, os.Getenv("THEN_MOTION_DIR"), name)
		v.Advance(200 * time.Millisecond)
		v.Frame()
	}
	a.hidePanel(p, panelClosed)
	v.Frame()
	a.openPanel(p)
	shot("open.png")
	if p.shown.W == 0 || time.Time(p.motion.start).IsZero() {
		t.Fatal("missing panel entrance")
	}
	from := p.shown
	a.snapPanel(p, snapLeft)
	shot("dock.png")
	if p.motion.from != from || p.shown == from {
		t.Fatal("missing dock transition")
	}
	a.hidePanel(p, panelMinimized)
	shot("minimize.png")
	if !p.motion.taskbar || p.motion.from != p.shown {
		t.Fatal("missing minimize origin")
	}
	a.openPanel(p)
	shot("restore.png")
	if !p.motion.taskbar || p.status != panelOpen {
		t.Fatal("missing restore")
	}
	path := filepath.Dir(fx.second)
	a.toggleFolder(path)
	shot("collapse.png")
	if a.folderMotion != nil {
		t.Fatal("folder still in transition")
	}
	a.toggleFolder(path)
	shot("expand.png")
	a.openTablePalette()
	shot("palette.png")
	if time.Time(a.tablePalette.entered).IsZero() {
		t.Fatal("missing palette entrance")
	}
	v.SetPreferences(ui.Preferences{ReduceMotion: true})
	v.Frame()
	if !time.Time(a.motionStart()).IsZero() {
		t.Fatal("reduced motion ignored")
	}
}
