package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAdjacentManuscriptLinks(t *testing.T) {
	saveShot := func(h *portalHarness, name string) {
		dir := os.Getenv("THEN_ADJACENT_SHOTS")
		if dir == "" {
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		h.view.MoveTo(ui.Point{X: 0, Y: 0})
		h.view.Frame()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		encodeErr := png.Encode(f, h.view.Image())
		if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
			t.Fatalf("save %s: %v %v", name, encodeErr, closeErr)
		}
	}

	runCase := func(t *testing.T, mode portalMode, shotShort, shotLong string) {
		fx := newSessionFixture(t)
		if err := os.WriteFile(filepath.Join(fx.work, ".then", "project.json"),
			[]byte(`{"schemaVersion":1,"materialsFolder":"資料","order":{".":["海辺の記録.md","10-本文","20-空き"]}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		h := startSessionWork(t, mode, fx)
		h.app.panels.outline.status = panelClosed
		h.view.Frame()

		firstBase := filepath.Base(fx.first)
		secondBase := filepath.Base(fx.second)
		thirdBase := filepath.Base(fx.third)
		noteFile := filepath.Join(fx.work, "資料", "メモ.txt")

		// First manuscript (海辺の記録.md): only "次の原稿" is visible.
		if _, ok := h.view.AccessNamed("前の原稿：" + firstBase); ok {
			t.Fatal("first manuscript should not have a previous link")
		}
		nextBtn, ok := h.view.AccessNamed("次の原稿：" + secondBase)
		if !ok {
			t.Fatalf("missing next link for %s", secondBase)
		}
		h.view.ClickAt(ui.Point{X: nextBtn.Bounds.X + nextBtn.Bounds.W/2, Y: nextBtn.Bounds.Y + nextBtn.Bounds.H/2})
		h.settle()
		if !samePath(h.app.active.file.Path, fx.second) {
			t.Fatalf("active path = %q, want %q", h.app.active.file.Path, fx.second)
		}

		// Long manuscript (02-岬.md): at line 0, "前の原稿" is visible and "次の原稿" is hidden.
		if _, ok := h.view.AccessNamed("前の原稿：" + firstBase); !ok {
			t.Fatalf("missing prev link %s at start of long manuscript", firstBase)
		}
		if _, ok := h.view.AccessNamed("次の原稿：" + thirdBase); ok {
			t.Fatal("next link should be hidden at start of long manuscript")
		}

		// Middle of long manuscript: both links hidden.
		h.app.active.editor.JumpToLine(80)
		h.view.Frame()
		h.view.Frame()
		if _, ok := h.view.AccessNamed("前の原稿：" + firstBase); ok {
			t.Fatal("prev link should be hidden in the middle of a long manuscript")
		}
		if _, ok := h.view.AccessNamed("次の原稿：" + thirdBase); ok {
			t.Fatal("next link should be hidden in the middle of a long manuscript")
		}

		// End of long manuscript: "次の原稿" appears.
		h.app.active.editor.JumpToLine(160)
		h.view.Frame()
		h.view.Frame()
		nextBtn, ok = h.view.AccessNamed("次の原稿：" + thirdBase)
		if !ok {
			t.Fatalf("next link %s should appear at the end of a long manuscript", thirdBase)
		}
		saveShot(h, shotLong)

		// Click next -> third manuscript (short, 03-港.md): both previous (02-岬.md) and next (04-灯台.txt) visible.
		h.view.ClickAt(ui.Point{X: nextBtn.Bounds.X + nextBtn.Bounds.W/2, Y: nextBtn.Bounds.Y + nextBtn.Bounds.H/2})
		h.settle()
		if !samePath(h.app.active.file.Path, fx.third) {
			t.Fatalf("active path = %q, want %q", h.app.active.file.Path, fx.third)
		}
		if _, ok := h.view.AccessNamed("前の原稿：" + secondBase); !ok {
			t.Fatalf("missing prev link %s on short manuscript", secondBase)
		}
		if _, ok := h.view.AccessNamed("次の原稿：04-灯台.txt"); !ok {
			t.Fatal("missing next link 04-灯台.txt on short manuscript")
		}
		saveShot(h, shotShort)

		// Alt+PageUp returns to the second manuscript.
		h.view.Key(ui.Alt, ui.KeyPageUp)
		h.settle()
		if !samePath(h.app.active.file.Path, fx.second) {
			t.Fatalf("Alt+PageUp active path = %q, want %q", h.app.active.file.Path, fx.second)
		}

		// Alt+PageDown goes back to the third manuscript.
		h.view.Key(ui.Alt, ui.KeyPageDown)
		h.settle()
		if !samePath(h.app.active.file.Path, fx.third) {
			t.Fatalf("Alt+PageDown active path = %q, want %q", h.app.active.file.Path, fx.third)
		}

		// Toggle setting off -> links disappear immediately.
		h.app.settings.adjacentLinks = false
		h.app.refreshUI()
		h.view.Frame()
		if _, ok := h.view.AccessNamed("前の原稿：" + secondBase); ok {
			t.Fatal("prev link should hide when adjacentLinks setting is off")
		}
		h.app.settings.adjacentLinks = true
		h.app.refreshUI()
		h.view.Frame()
		if _, ok := h.view.AccessNamed("前の原稿：" + secondBase); !ok {
			t.Fatal("prev link should return when adjacentLinks setting is on")
		}

		// Material notes never show adjacent manuscript links.
		h.open(noteFile)
		if !samePath(h.app.active.file.Path, noteFile) {
			t.Fatalf("expected material note open, got %q", h.app.active.file.Path)
		}
		for _, n := range h.view.AccessAll() {
			if strings.HasPrefix(n.Name, "前の原稿：") || strings.HasPrefix(n.Name, "次の原稿：") {
				t.Fatalf("material note showed adjacent link: %q", n.Name)
			}
		}
	}

	t.Run("vertical_light", func(t *testing.T) {
		runCase(t, portalModes[0], "go-adjacent-vertical-short.png", "go-adjacent-vertical-end.png")
	})
	t.Run("horizontal_dark", func(t *testing.T) {
		mode := portalModes[1]
		mode.theme = "ダーク"
		runCase(t, mode, "go-adjacent-horizontal-short.png", "go-adjacent-horizontal-end.png")
	})
}
