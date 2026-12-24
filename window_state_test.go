package main

import (
	"github.com/egoist/mygo"
	"path/filepath"
	"testing"
)

func TestMainWindowState(t *testing.T) {
	t.Setenv("THEN_NATIVE_STATE_DIR", filepath.Join(t.TempDir(), "profile"))
	store := mainWindowStore(defaultStatePath())
	if got, err := store.LoadWindowStates(); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	for _, maximized := range []bool{false, true} {
		want := mygo.WindowState{X: -1500, Y: 42, Width: 1200, Height: 800, PixelWidth: 1500, PixelHeight: 1000, Maximized: maximized, FullScreen: maximized}
		if err := store.SaveWindowStates(map[string]mygo.WindowState{"main": want}); err != nil {
			t.Fatal(err)
		}
		got, err := mainWindowStore(defaultStatePath()).LoadWindowStates()
		want.FullScreen = false
		if err != nil || got["main"] != want {
			t.Fatal(got, err)
		}
	}
}
