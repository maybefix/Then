//go:build windows

package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writeUIFixShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := filepath.Join(".tmp", "ui-fixes-20261130")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGradientThemesEditorInputScrollAndFloatingCard(t *testing.T) {
	for _, theme := range []string{"flat-light", "flat-dark", "promise-light", "bronze-light"} {
		t.Run(theme, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, portalModes[0], fx)
			// Open the long 160-line file so wheel scrolling actually moves the viewport.
			h.app.openPath(fx.second, nil)
			h.settle()
			if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
				h.click("ファイル・見出しパネルを閉じる")
			}
			h.app.theme = theme
			h.app.settings.typewriter = false
			h.app.refreshUI()
			h.view.Frame()
			h.view.Frame()

			tab := h.app.active
			if tab == nil {
				t.Fatal("no active tab")
			}
			field, ok := h.view.AccessByRole(ui.RoleTextField, "縦書き本文")
			if !ok {
				t.Fatalf("theme %s: vertical editor not found", theme)
			}
			// Floating-card themes must inset the editor card by 8 DIP inside the canvas surround.
			if field.Bounds.X < 7 || field.Bounds.W > 960-14 {
				t.Errorf("theme %s: editor not inset as floating card: bounds=%+v", theme, field.Bounds)
			}

			// Click editor to ensure it receives focus above the radial gradient background.
			h.view.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2})
			h.view.Frame()
			if !tab.editor.HasFocus() {
				t.Fatalf("theme %s: editor did not gain focus on click", theme)
			}

			// Arrow keys must move the caret.
			beforeLine := tab.editor.CaretLine()
			for range 4 {
				h.view.Key(0, ui.KeyLeft)
				h.view.Frame()
			}
			afterLine := tab.editor.CaretLine()
			if afterLine == beforeLine {
				t.Fatalf("theme %s: arrow key did not move caret line (stayed at %d)", theme, beforeLine)
			}

			// Wheel scroll must scroll the manuscript.
			beforeScroll := tab.editor.ScrollUnit()
			h.view.Wheel(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2}, 0, 240, false, 0)
			h.view.Frame()
			afterScroll := tab.editor.ScrollUnit()
			if afterScroll == beforeScroll {
				t.Fatalf("theme %s: wheel scroll did not move viewport (stayed at %v)", theme, beforeScroll)
			}

			if theme == "flat-light" {
				writeUIFixShot(t, "go-flat-light-100", h.view.Image())
				h.view.SetScale(1.25)
				h.view.Frame()
				writeUIFixShot(t, "go-flat-light-125", h.view.Image())
			} else if theme == "flat-dark" {
				writeUIFixShot(t, "go-flat-dark", h.view.Image())
			} else if theme == "promise-light" {
				writeUIFixShot(t, "go-promise-light", h.view.Image())
			}
		})
	}
}

func TestCanvasInitialPositionFitsOffscreenAndSelectedCards(t *testing.T) {
	t.Run("negative-coords-autofit", func(t *testing.T) {
		const negBoard = `{"then":{"name":"負座標ボード"},"nodes":[{"id":"n1","type":"text","x":-260,"y":-200,"width":220,"height":130,"text":"左上にあったカード"}],"edges":[]}`
		h, _ := openCanvasFixture(t, negBoard)
		h.view.Frame()
		port := canvasPort(t, h)
		card, ok := h.view.AccessNamed("左上にあったカード")
		if !ok {
			t.Fatal("card missing")
		}
		if card.Bounds.X < port.X || card.Bounds.Y < port.Y || card.Bounds.X+card.Bounds.W > port.X+port.W || card.Bounds.Y+card.Bounds.H > port.Y+port.H {
			t.Fatalf("negative-coord card clipped offscreen: card=%+v port=%+v pan=%+v", card.Bounds, port, h.app.home.view.pan)
		}
		writeUIFixShot(t, "go-canvas-negative-autofit", h.view.Image())
	})

	t.Run("far-coords-autofit", func(t *testing.T) {
		const farBoard = `{"then":{"name":"遠方ボード"},"nodes":[{"id":"f1","type":"text","x":1600,"y":1200,"width":220,"height":130,"text":"遠くにあったカード"}],"edges":[]}`
		h, _ := openCanvasFixture(t, farBoard)
		h.view.Frame()
		port := canvasPort(t, h)
		card, ok := h.view.AccessNamed("遠くにあったカード")
		if !ok {
			t.Fatal("card missing")
		}
		if card.Bounds.X < port.X || card.Bounds.Y < port.Y || card.Bounds.X+card.Bounds.W > port.X+port.W || card.Bounds.Y+card.Bounds.H > port.Y+port.H {
			t.Fatalf("far-coord card clipped offscreen: card=%+v port=%+v pan=%+v", card.Bounds, port, h.app.home.view.pan)
		}
	})

	t.Run("selected-card-centered-first-frame", func(t *testing.T) {
		fx := newSessionFixture(t)
		h := startSessionWork(t, portalModes[0], fx)
		writePortalTree(t, fx.work, map[string]string{
			".then/boards/outline.canvas": canvasSample,
		})
		h.app.openCanvas()
		h.app.home.boardSelected = "lamp"
		h.app.home.view = canvasViewState{}
		h.view.Frame()
		if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
			h.click("ファイル・見出しパネルを閉じる")
		}
		h.view.Frame()
		port := canvasPort(t, h)
		var card ui.AccessInfo
		found := false
		for _, item := range h.view.AccessAll() {
			if item.Name == "灯台の灯りを" || item.Name == "灯台の灯りを\n最後に描く" || item.Name == "灯台の灯りを 最後に描く" {
				card, found = item, true
				break
			}
		}
		if !found {
			t.Fatal("selected card missing")
		}
		if card.Bounds.X < port.X || card.Bounds.Y < port.Y {
			t.Fatalf("selected card flew off top-left: card=%+v port=%+v pan=%+v", card.Bounds, port, h.app.home.view.pan)
		}
	})
}

func TestLineRulesUniformAndRoundedScrollbar(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.app.openPath(fx.second, nil)
	h.settle()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}
	h.app.theme = "flat-light"
	h.app.settings.lineRules = true
	h.app.settings.typewriter = false
	h.app.refreshUI()
	h.view.SetScale(1.25)
	h.view.Frame()
	h.view.Frame()

	// Scroll halfway so the scrollbar thumb is clearly visible in the middle/right.
	tab := h.app.active
	field, ok := h.view.AccessByRole(ui.RoleTextField, "縦書き本文")
	if !ok {
		t.Fatal("vertical editor missing")
	}
	h.view.Wheel(ui.Point{X: field.Bounds.X + field.Bounds.W/2, Y: field.Bounds.Y + field.Bounds.H/2}, 0, 120, false, 0)
	h.view.Frame()

	img125 := h.view.Image()
	writeUIFixShot(t, "go-line-rules-flat-125", img125)

	// Verify every rendered vertical line rule is exactly 1 physical pixel wide
	// by scanning a horizontal row near the bottom of the text columns (below glyphs,
	// where only the vertical line rules appear).
	b := img125.Bounds()
	scanY := int((field.Bounds.Y + field.Bounds.H*0.72) * 1.25)
	if scanY >= b.Min.Y && scanY < b.Max.Y {
		// Compare against the neighboring pixel luminance to locate vertical rules.
		var widths []int
		inRule := false
		run := 0
		x0 := int((field.Bounds.X + 40) * 1.25)
		x1 := int((field.Bounds.X + field.Bounds.W - 40) * 1.25)
		luma := func(x int) float64 {
			r, g, bl, _ := img125.At(x, scanY).RGBA()
			return 0.299*float64(r>>8) + 0.587*float64(g>>8) + 0.114*float64(bl>>8)
		}
		for x := max(b.Min.X+2, x0); x < min(b.Max.X-2, x1); x++ {
			bg := (luma(x-2) + luma(x+2)) / 2
			dark := bg-luma(x) > 8
			if dark {
				inRule = true
				run++
			} else if inRule {
				widths = append(widths, run)
				inRule, run = false, 0
			}
		}
		if len(widths) < 10 {
			t.Fatalf("expected >=10 line rules at scanY=%d, found %d (%v)", scanY, len(widths), widths)
		}
		for i, w := range widths {
			if w != 1 {
				t.Errorf("line rule #%d at 125%% has thickness %d px, want 1 px (all widths=%v)", i, w, widths)
				break
			}
		}
	}

	// Verify scrollbar click works with inset applied.
	scrollEl, ok := h.view.AccessByRole(ui.RoleScroll, "本文スクロール")
	if !ok {
		t.Fatal("scrollbar missing")
	}
	before := tab.editor.ScrollUnit()
	h.view.ClickAt(ui.Point{X: scrollEl.Bounds.X + 40, Y: scrollEl.Bounds.Y + scrollEl.Bounds.H/2})
	h.view.Frame()
	if tab.editor.ScrollUnit() == before {
		t.Fatalf("clicking inset scrollbar track did not scroll (stayed at %v)", before)
	}

	// Also capture horizontal writing mode with rounded scrollbar + line rules at 125%.
	h.app.settings.horizontal = true
	h.view.Frame()
	h.view.Frame()
	writeUIFixShot(t, "go-line-rules-flat-horizontal-125", h.view.Image())

	// And 100% scale vertical.
	h.app.settings.horizontal = false
	h.view.SetScale(1)
	h.view.Frame()
	writeUIFixShot(t, "go-line-rules-flat-100", h.view.Image())
}
