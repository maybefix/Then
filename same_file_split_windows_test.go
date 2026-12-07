package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSameFileSplitEditing(t *testing.T) {
	saveShot := func(h *portalHarness, name string) {
		dir := os.Getenv("THEN_PORTAL_SPLIT_SHOTS")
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

	var longBody strings.Builder
	longBody.WriteString("\uFEFF---\r\ntitle: 長編原稿\r\n---\r\n# 第一章 港の朝\r\n")
	for i := 1; i <= 55; i++ {
		longBody.WriteString(fmt.Sprintf("第一章の本文第%02d行。潮風が防波堤を吹き抜けていく。\r\n", i))
	}
	longBody.WriteString("# 第十章 夜の灯台\r\n")
	for i := 1; i <= 30; i++ {
		longBody.WriteString(fmt.Sprintf("第十章の本文第%02d行。白い光が沖の波頭を照らし出す。\r\n", i))
	}

	runCase := func(t *testing.T, mode portalMode, shotName string) {
		fx := newSessionFixture(t)
		if err := os.WriteFile(fx.first, []byte(longBody.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		h := startSessionWork(t, mode, fx)
		h.app.autosaveDelay = autosaveDelay
		// Close floating outline/tree panel so both split panes are unobstructed.
		h.app.panels.outline.status = panelClosed
		h.view.Frame()
		tab := h.app.active

		// Open same-file split via the tab context menu.
		items := h.tabMenu(tab.name())
		found := false
		for _, item := range items {
			if item == "同じファイルを並べて表示" {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("tab menu missing 同じファイルを並べて表示: %v", items)
		}
		if err := h.view.ChooseMenuItem("同じファイルを並べて表示"); err != nil {
			t.Fatalf("choose same-file split: %v", err)
		}
		h.view.Frame()

		if !h.app.sameFileSplit() || h.app.besideTab() != nil {
			t.Fatalf("expected same-file split active, split=%+v", h.app.split)
		}
		editors := h.editors()
		if len(editors) != 2 {
			t.Fatalf("expected 2 editors in same-file split, got %d", len(editors))
		}

		// Left pane (active) stays near line 0 (# 第一章). Activate right pane and jump to line 56 (# 第十章).
		h.app.active.editor.JumpToLine(0)
		h.view.Frame()
		rightBox := editors[1].Bounds
		h.view.ClickAt(ui.Point{X: rightBox.X + rightBox.W/2, Y: rightBox.Y + rightBox.H/2})
		h.view.Frame()
		if !h.app.split.activeRight {
			t.Fatal("clicking right pane should make activeRight true")
		}
		h.app.active.editor.JumpToLine(56)
		h.view.Frame()
		h.view.Frame()

		if h.app.active.editor.CaretLine() != 56 {
			t.Fatalf("active (right) pane caret line = %d, want 56", h.app.active.editor.CaretLine())
		}
		if h.app.split.mirror.CaretLine() != 0 {
			t.Fatalf("passive (left) pane caret line = %d, want 0", h.app.split.mirror.CaretLine())
		}

		// Edit in right pane (# 第十章) and confirm left pane stays at line 0 while sharing text.
		h.view.Type("【十章追記】")
		h.view.Frame()
		if !strings.Contains(h.app.active.editor.Text().String(), "【十章追記】") {
			t.Fatal("right pane edit not present in active editor")
		}
		if !strings.Contains(h.app.split.mirror.Text().String(), "【十章追記】") {
			t.Fatal("right pane edit not reflected in mirror editor")
		}
		if h.app.split.mirror.CaretLine() != 0 {
			t.Fatalf("left pane caret moved after editing distant line: %d", h.app.split.mirror.CaretLine())
		}

		saveShot(h, shotName)

		// Regression check: scrolled-off manuscript text must stay clipped to the
		// editor bounds and never bleed upward into the split pane header.
		if mode.horizontal {
			img := h.view.Image()
			headerY := int(rightBox.Y) - 6
			bleedStartX := int(rightBox.X) + 120
			bleedEndX := int(rightBox.X+rightBox.W) - 160
			if headerY > 0 && bleedEndX > bleedStartX {
				bg := img.At(bleedStartX, headerY)
				for x := bleedStartX; x < bleedEndX; x++ {
					if img.At(x, headerY) != bg {
						t.Fatalf("horizontal split text bled into pane header at (%d,%d)", x, headerY)
					}
				}
			}
		}

		// Click left pane header or editor to switch focus back to left pane (# 第一章) and edit there.
		leftBox := h.editors()[0].Bounds
		h.view.ClickAt(ui.Point{X: leftBox.X + leftBox.W/2, Y: leftBox.Y + leftBox.H/2})
		h.view.Frame()
		if h.app.split.activeRight {
			t.Fatal("clicking left pane should make activeRight false")
		}
		h.app.active.editor.JumpToLine(1)
		h.view.Frame()
		h.view.Type("【一章追記】")
		h.view.Frame()
		if !strings.Contains(h.app.active.editor.Text().String(), "【一章追記】") ||
			!strings.Contains(h.app.active.editor.Text().String(), "【十章追記】") {
			t.Fatal("both edits should coexist in the shared document")
		}
		if h.app.split.mirror.CaretLine() != 56 {
			t.Fatalf("right pane caret shifted unexpectedly: got %d, want 56", h.app.split.mirror.CaretLine())
		}

		// Quick-find (Ctrl+F) opens inside the active pane.
		h.view.Key(ui.Cmd, ui.KeyF)
		h.view.Frame()
		if !h.app.quickFindOpen {
			t.Fatal("Ctrl+F did not open quick find in same-file split")
		}
		h.app.closeQuickFind()
		h.view.Frame()

		// Swap panes and verify activeRight flips.
		beforeRight := h.app.split.activeRight
		h.click("左右のペインを入れ替える")
		if h.app.split.activeRight == beforeRight {
			t.Fatal("swap did not flip activeRight in same-file split")
		}

		// Undo removes the most recent edit (【一章追記】) across both panes, then Redo restores it.
		h.view.Key(ui.Cmd, ui.KeyZ)
		h.view.Frame()
		if strings.Contains(h.app.active.editor.Text().String(), "【一章追記】") {
			t.Fatal("Undo did not remove 【一章追記】")
		}
		h.view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
		h.view.Frame()
		if !strings.Contains(h.app.active.editor.Text().String(), "【一章追記】") {
			t.Fatal("Redo did not restore 【一章追記】")
		}

		// Close split via header button and verify autosave preserves BOM/CRLF/frontmatter.
		h.click("分割表示を解除")
		if h.app.split != nil || len(h.editors()) != 1 {
			t.Fatalf("split did not close cleanly: split=%+v editors=%d", h.app.split, len(h.editors()))
		}

		// Trigger autosave after 700ms and check saved bytes on disk.
		h.app.clock = func() time.Time { return portalNow.Add(2 * time.Second) }
		h.app.onWake()
		h.view.Frame()
		h.waitAutosave(tab)
		raw, err := os.ReadFile(fx.first)
		if err != nil {
			t.Fatal(err)
		}
		saved := string(raw)
		if !strings.HasPrefix(saved, "\uFEFF---\r\ntitle: 長編原稿\r\n---\r\n") {
			t.Fatalf("saved file lost BOM/CRLF/frontmatter: %q", saved[:min(len(saved), 60)])
		}
		if !strings.Contains(saved, "【一章追記】") || !strings.Contains(saved, "【十章追記】") {
			t.Fatal("saved file missing edits from both panes")
		}

		// Also verify command palette entry point opens same-file split.
		h.view.Key(ui.Cmd, ui.KeyP)
		h.view.Frame()
		h.view.Type("同じファイルを並べて表示")
		h.view.Frame()
		h.view.Key(0, ui.KeyEnter)
		h.view.Frame()
		if !h.app.sameFileSplit() {
			t.Fatal("command palette did not open same-file split")
		}
	}

	t.Run("vertical-light", func(t *testing.T) {
		runCase(t, portalModes[0], "go-same-file-split-vertical.png")
	})
	t.Run("horizontal-dark", func(t *testing.T) {
		mode := portalModes[1]
		mode.theme = "ダーク"
		runCase(t, mode, "go-same-file-split-horizontal-dark.png")
	})
}
