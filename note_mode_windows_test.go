package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMaterialNoteView(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.WriteFile(filepath.Join(fx.work, ".then", "project.json"), []byte(`{"schemaVersion":1,"materialsFolder":"資料"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	s := &h.app.settings
	s.horizontal, s.paged, s.manuscript = false, true, true
	s.typewriter, s.smoothTypewriter, s.guide = true, true, true
	manuscriptSettings := *s
	h.app.openPath(fx.second, nil)
	h.settle()
	draft := h.app.active
	h.app.openFileBeside(filepath.Join(fx.work, "資料", "メモ.txt"))
	h.settle()
	note := h.app.besideTab()
	if note == nil || !h.app.isNoteTab(note) {
		t.Fatal("material note did not open in the other pane")
	}
	if settings := note.settings; !settings.horizontal || settings.paged || settings.manuscript || settings.typewriter || settings.smoothTypewriter || settings.guide {
		t.Fatalf("note display settings = %+v", settings)
	}
	if draft.settings != manuscriptSettings || *s != manuscriptSettings {
		t.Fatal("opening a note changed the manuscript settings")
	}
	for _, label := range []string{"縦書き本文", "横書き本文"} {
		if _, ok := h.view.AccessByRole(ui.RoleTextField, label); !ok {
			t.Fatalf("no visible field labeled %q", label)
		}
	}
	saveNoteTypewriterPNG(t, h.view, "note-beside-manuscript.png")
	h.app.selectTab(note)
	h.view.Frame()
	if button, ok := h.view.AccessNamed("ノートは横書きで表示"); !ok || !button.Disabled {
		t.Fatalf("note direction button is available: %+v (found %v)", button, ok)
	}
	h.app.closeDocumentSplit()
	h.app.selectTab(draft)
	h.view.Frame()
	if draft.settings != manuscriptSettings {
		t.Fatal("switching back changed the manuscript display")
	}
}

func TestSmoothTypewriterSetting(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.app.openPath(fx.second, nil)
	h.settle()
	h.click("設定")
	h.click("執筆サポート")
	const label = "固定位置への移動を滑らかにする"
	if option, ok := h.view.AccessNamed(label); !ok || !option.Disabled {
		t.Fatalf("smooth follow should be disabled with typewriter off: %+v (found %v)", option, ok)
	}
	h.click("タイプライタースクロール")
	h.click(label)
	saveNoteTypewriterPNG(t, h.view, "smooth-typewriter-settings.png")
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	state, err := loadAppState(fx.statePath)
	if err != nil {
		t.Fatal(err)
	}
	reloaded := &application{settings: defaultWritingSettings(), state: state}
	reloaded.loadWritingSettings()
	if !reloaded.settings.smoothTypewriter {
		t.Fatal("smooth typewriter setting was not restored")
	}

	ed := h.app.active.editor
	ed.JumpToLine(8)
	h.view.Frame()
	intermediate := ed.ScrollUnit()
	saveNoteTypewriterPNG(t, h.view, "smooth-typewriter-moving.png")
	h.view.Advance(300 * time.Millisecond)
	if ed.ScrollUnit() == intermediate {
		t.Fatal("typewriter scroll did not move after the first frame")
	}
	saveNoteTypewriterPNG(t, h.view, "smooth-typewriter-settled.png")
}

func saveNoteTypewriterPNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	dir := filepath.Join(".tmp", "note-typewriter-20261203")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	shot, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(shot, view.Image())
	closeErr := shot.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("PNG: encode=%v close=%v", err, closeErr)
	}
}
