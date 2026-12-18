package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func saveVerticalShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := filepath.Join(".tmp", "canvas-vertical-placeholder-20261216")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

// darkestLuma returns the minimum luminance (0..255) found inside r in img.
func darkestLuma(img image.Image, r ui.Rect) int {
	b := img.Bounds()
	minX := max(b.Min.X, int(r.X))
	minY := max(b.Min.Y, int(r.Y))
	maxX := min(b.Max.X, int(r.X+r.W))
	maxY := min(b.Max.Y, int(r.Y+r.H))
	darkest := 255
	for y := minY; y < maxY; y++ {
		for x := minX; x < maxX; x++ {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			luma := int((299*(cr>>8) + 587*(cg>>8) + 114*(cb>>8)) / 1000)
			if luma < darkest {
				darkest = luma
			}
		}
	}
	return darkest
}

func TestCanvasVerticalEmptyCardPlaceholder(t *testing.T) {
	h, _ := openCanvasFixture(t, `{"then":{"name":"縦書き検証"},"nodes":[],"edges":[]}`)
	a := h.app
	port := canvasPort(t, h)

	// 1. Create an empty card on canvas space.
	h.view.Advance(time.Second)
	createPt := ui.Point{X: port.X + 360, Y: port.Y + 200}
	h.view.ClickAt(createPt)
	h.view.ClickAt(createPt)
	h.view.Frame()
	h.view.Frame()
	created := a.home.board.Cards[len(a.home.board.Cards)-1]
	if created.Text != "" || created.WritingMode != "horizontal-tb" {
		t.Fatalf("unexpected created card: %+v", created)
	}

	// 2. Exit edit mode and switch writing direction to vertical.
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	h.click("表示設定")
	h.click("縦書き")
	// Close the style popover so the card is clearly visible.
	h.click("表示設定")
	h.view.Frame()
	h.view.Frame()

	card := func() (idx int) {
		for i, c := range a.home.board.Cards {
			if c.ID == created.ID {
				return i
			}
		}
		t.Fatalf("card %s missing", created.ID)
		return -1
	}
	cur := a.home.board.Cards[card()]
	ce := a.home.view.cardEditors[cur.ID]
	if ce == nil {
		t.Fatal("missing vertical card editor")
	}
	if cur.WritingMode != "vertical-rl" || cur.Text != "" {
		t.Fatalf("after vertical: %+v", cur)
	}
	if got := ce.editor.Text().String(); got != "" {
		t.Fatalf("placeholder leaked into editor text: %q", got)
	}
	if ce.editor.HasFocus() {
		t.Fatal("vertical card editor should not have focus outside edit mode")
	}
	saveVerticalShot(t, "01-empty-vertical-idle.png", h.view.Image())

	// Measure the placeholder's ink inside the text area (inset past border).
	cardTLX, cardTLY := canvasAt(t, h, canvasPoint{cur.X + 14, cur.Y + 14})
	textAreaRect := ui.Rect{X: cardTLX, Y: cardTLY, W: cur.Width - 28, H: cur.Height - 28}
	placeholderLuma := darkestLuma(h.view.Image(), textAreaRect)
	if placeholderLuma >= 245 {
		t.Fatalf("expected placeholder glyphs to be visible, darkest luma=%d", placeholderLuma)
	}

	// 3. Single-clicking the vertical card must select it, NOT focus or allow typing into the placeholder.
	h.view.Advance(time.Second)
	cx, cy := canvasAt(t, h, canvasPoint{cur.X + cur.Width/2, cur.Y + cur.Height/2})
	h.view.ClickAt(ui.Point{X: cx, Y: cy})
	h.view.Frame()
	h.view.Type("無視されるべき")
	h.view.Frame()
	if a.home.view.editing != "" {
		t.Fatalf("single click entered editing: %q", a.home.view.editing)
	}
	if ce.editor.HasFocus() {
		t.Fatal("single click focused non-editing vertical card")
	}
	if got := ce.editor.Text().String(); got != "" {
		t.Fatalf("typing on non-editing vertical card modified editor text: %q", got)
	}
	if got := a.home.board.Cards[card()].Text; got != "" {
		t.Fatalf("typing on non-editing vertical card modified card text: %q", got)
	}

	// Dragging the vertical card by its text area must move it.
	h.view.Advance(time.Second)
	beforeX, beforeY := cur.X, cur.Y
	dragCanvas(h, cx, cy, cx+40, cy+20)
	cur = a.home.board.Cards[card()]
	if cur.X != beforeX+40 || cur.Y != beforeY+20 {
		t.Fatalf("dragging vertical card failed: (%v,%v) -> (%v,%v)", beforeX, beforeY, cur.X, cur.Y)
	}

	// 4. Double-clicking the vertical card enters edit mode with empty text (not placeholder text).
	h.view.Advance(time.Second)
	cx, cy = canvasAt(t, h, canvasPoint{cur.X + cur.Width/2, cur.Y + cur.Height/2})
	h.view.ClickAt(ui.Point{X: cx, Y: cy})
	h.view.ClickAt(ui.Point{X: cx, Y: cy})
	h.view.Frame()
	h.view.Frame()
	if a.home.view.editing != cur.ID {
		t.Fatalf("double click did not start editing: editing=%q", a.home.view.editing)
	}
	if !ce.editor.HasFocus() {
		t.Fatal("vertical card editor did not gain focus on edit")
	}
	if got := ce.editor.Text().String(); got != "" {
		t.Fatalf("entering edit mode left text in editor: %q", got)
	}
	saveVerticalShot(t, "02-empty-vertical-editing.png", h.view.Image())

	// 5. Typing replaces the visual placeholder and renders normal text color (not gray).
	h.view.Type("海辺の記憶")
	h.view.Frame()
	if got := ce.editor.Text().String(); got != "海辺の記憶" {
		t.Fatalf("typed text: got %q, want %q", got, "海辺の記憶")
	}
	if got := a.home.view.draft; got != "海辺の記憶" {
		t.Fatalf("draft: got %q, want %q", got, "海辺の記憶")
	}
	saveVerticalShot(t, "03-typed-vertical-editing.png", h.view.Image())

	// 6. Finishing edit commits the text and keeps normal ink color (darker than muted placeholder).
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	h.view.Frame()
	cur = a.home.board.Cards[card()]
	if a.home.view.editing != "" {
		t.Fatalf("Esc did not finish editing: %q", a.home.view.editing)
	}
	if cur.Text != "海辺の記憶" {
		t.Fatalf("committed text: got %q, want %q", cur.Text, "海辺の記憶")
	}
	if ce.editor.HasFocus() {
		t.Fatal("vertical card editor kept focus after Esc")
	}
	saveVerticalShot(t, "04-typed-vertical-idle.png", h.view.Image())

	cardTLX, cardTLY = canvasAt(t, h, canvasPoint{cur.X + 14, cur.Y + 14})
	textAreaRect = ui.Rect{X: cardTLX, Y: cardTLY, W: cur.Width - 28, H: cur.Height - 28}
	typedLuma := darkestLuma(h.view.Image(), textAreaRect)
	t.Logf("luma: placeholder=%d typed=%d", placeholderLuma, typedLuma)
	if typedLuma >= placeholderLuma-20 {
		t.Fatalf("typed text is not significantly darker than muted placeholder: placeholder=%d typed=%d", placeholderLuma, typedLuma)
	}

	// 7. Clearing the text back to empty restores placeholder cleanly without leaking text.
	h.view.Advance(time.Second)
	cx, cy = canvasAt(t, h, canvasPoint{cur.X + cur.Width/2, cur.Y + cur.Height/2})
	h.view.ClickAt(ui.Point{X: cx, Y: cy})
	h.view.ClickAt(ui.Point{X: cx, Y: cy})
	h.view.Frame()
	h.view.Frame()
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Key(0, ui.KeyBackspace)
	h.view.Frame()
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	h.view.Frame()
	cur = a.home.board.Cards[card()]
	if cur.Text != "" || ce.editor.Text().String() != "" {
		t.Fatalf("clearing text failed: card=%q editor=%q", cur.Text, ce.editor.Text().String())
	}

	// 8. IME composition on an empty vertical card hides placeholder and commits cleanly.
	h.view.Advance(time.Second)
	cx, cy = canvasAt(t, h, canvasPoint{cur.X + cur.Width/2, cur.Y + cur.Height/2})
	h.view.ClickAt(ui.Point{X: cx, Y: cy})
	h.view.ClickAt(ui.Point{X: cx, Y: cy})
	h.view.Frame()
	h.view.Frame()
	h.view.Compose("うみ", 2)
	h.view.Frame()
	if !ce.editor.Composing() {
		t.Fatal("expected IME composition to be active on vertical card")
	}
	h.view.Type("海")
	h.view.Frame()
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	h.view.Frame()
	cur = a.home.board.Cards[card()]
	if cur.Text != "海" || ce.editor.Text().String() != "海" {
		t.Fatalf("IME commit on vertical card failed: card=%q editor=%q", cur.Text, ce.editor.Text().String())
	}
}
