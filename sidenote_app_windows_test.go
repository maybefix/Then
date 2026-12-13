package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidenoteSettingsPersistenceThemesAndSplit(t *testing.T) {
	dir := os.Getenv("THEN_SIDENOTE_SHOTS")
	saveShot := func(h *portalHarness, name string) {
		if dir == "" {
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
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

	const manuscript = "# 駅前の記憶\n" +
		"彼は駅前の[喫茶店(rb,きっさてん)][^cafe]に入った[^opening]。\n" +
		"窓の外には[40(tcy)]年変わらぬ駅[^station]の時計塔が見える。\n" +
		"[^cafe]: 昭和[40(tcy)]年に創業した[純喫茶(rb,じゅんきっさ)]。\n" +
		"[^opening]: 物語の冒頭を示す注記。\n" +
		"[^station]: 明治末期に建てられた赤煉瓦の駅舎。"

	fx := newSessionFixture(t)
	if err := os.WriteFile(fx.first, []byte("\uFEFF"+strings.ReplaceAll(manuscript, "\n", "\r\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	h.app.panels.outline.status = panelClosed
	h.view.Frame()

	// Toggle sidenote mode ON and OFF via the Command Palette (Ctrl/Cmd+P).
	h.app.settings.sidenoteMode = false
	h.app.applyAllEditorSettings()
	h.app.bumpApp()
	h.view.Frame()

	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Frame()
	h.view.Type("側注")
	h.view.Frame()
	saveShot(h, "08-app-palette-sidenote.png")
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if !h.app.settings.sidenoteMode {
		t.Fatal("command palette did not turn sidenote mode ON")
	}

	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Frame()
	h.view.Type("側注モードを無効")
	h.view.Frame()
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	if h.app.settings.sidenoteMode {
		t.Fatal("command palette did not turn sidenote mode OFF")
	}
	if h.app.active.editor.Text().String() != manuscript {
		t.Fatalf("command palette toggle mutated manuscript text")
	}

	// Enable sidenote mode via settings state & verify persistence round-trip.
	h.app.settings.sidenoteMode = true
	h.app.settings.sidenoteWidth = 260
	h.app.settings.sidenoteHeight = 170
	h.app.storeWritingSettings()
	h.app.applyAllEditorSettings()
	h.view.Frame()

	// Reload settings into a fresh application struct to confirm JSON persistence.
	reloaded := &application{settings: defaultWritingSettings()}
	reloaded.state = h.app.state
	reloaded.loadWritingSettings()
	if !reloaded.settings.sidenoteMode || reloaded.settings.sidenoteWidth != 260 || reloaded.settings.sidenoteHeight != 170 {
		t.Fatalf("settings round-trip failed: mode=%v w=%v h=%v", reloaded.settings.sidenoteMode, reloaded.settings.sidenoteWidth, reloaded.settings.sidenoteHeight)
	}

	// Verify dark theme (Plum) in vertical sidenote mode.
	h.app.theme = "tui-plum-dark"
	h.app.settings.horizontal = false
	h.app.applyAllEditorSettings()
	h.app.bumpApp()
	h.app.active.editor.JumpToFootnote("cafe")
	h.view.Frame()
	saveShot(h, "05-app-plum-dark-vertical.png")

	// Verify light theme (Ivory) + horizontal same-file split with sidenote mode ON.
	h.app.theme = "mono-press-light"
	h.app.settings.horizontal = true
	h.app.applyAllEditorSettings()
	h.app.openSameFileSplit(h.app.active)
	h.app.bumpApp()
	h.view.Frame()
	if !h.app.sameFileSplit() {
		t.Fatal("expected same-file split active")
	}
	saveShot(h, "06-app-ivory-horizontal-split.png")

	// Verify Settings modal -> 執筆サポート shows 側注モード controls.
	h.app.closeDocumentSplit()
	h.app.openSettings()
	h.app.settingsTab = 4 // 執筆サポート
	h.app.bumpModals()
	h.view.Frame()
	if sc := h.app.scrollState("settings:body:執筆サポート"); sc != nil {
		sc.ScrollTo(0, 320)
	}
	h.view.Frame()
	foundCheckbox := false
	for _, info := range h.view.AccessAll() {
		if info.Name == "側注モード" {
			foundCheckbox = true
			break
		}
	}
	if !foundCheckbox {
		t.Fatal("settings modal missing 側注モード checkbox")
	}
	saveShot(h, "07-app-settings-sidenote.png")
	_ = ui.KeyEscape
}

func TestSidenoteCommandPaletteInsertFocusAndScroll(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("長い原稿の段落が続いて画面の外まで伸びている本文テキスト。")
	}
	manuscript := b.String()

	fx := newSessionFixture(t)
	if err := os.WriteFile(fx.first, []byte("\uFEFF"+strings.ReplaceAll(manuscript, "\n", "\r\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	h := startSessionWork(t, portalModes[0], fx)
	h.app.panels.outline.status = panelClosed
	h.app.settings.sidenoteMode = true
	h.app.settings.horizontal = false
	h.app.applyAllEditorSettings()
	h.app.bumpApp()
	h.view.Frame()

	ed := h.app.active.editor
	ed.JumpToLine(1)
	h.view.Frame()

	// 1. Insert FIRST footnote via Command Palette (0 -> 1 footnote, gutter mounts).
	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Frame()
	h.view.Type("脚注を挿入")
	h.view.Frame()
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	h.view.Frame()

	if !ed.SidenoteFocused() {
		t.Fatalf("expected sidenote gutter focused after Command Palette 0->1 InsertFootnote (hasFocus=%v focusActive=%v activeID=%q count=%d paletteOpen=%v hasRef=%v caretLine=%d)",
			ed.HasFocus(), ed.SidenoteFocusActive(), ed.ActiveSidenoteID(), ed.SidenoteCount(), h.app.tablePalette.open, strings.Contains(ed.Text().String(), "[^1]"), ed.CaretLine())
	}
	if ed.CaretLine() != 1 {
		t.Fatalf("expected body caret to stay on line 1, got line %d", ed.CaretLine())
	}
	h.view.Type("パレット一回目")
	h.view.Frame()
	if !strings.HasSuffix(ed.Text().String(), "\n\n[^1]: パレット一回目") {
		t.Fatalf("typing after Command Palette 0->1 InsertFootnote did not go to sidenote: %q", ed.Text().String()[len(ed.Text().String())-40:])
	}

	// 2. Escape back to body, move to line 2, insert SECOND footnote via Command Palette (1 -> 2, gutter already mounted).
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	ed.JumpToLine(2)
	h.view.Frame()

	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Frame()
	h.view.Type("脚注を挿入")
	h.view.Frame()
	h.view.Key(0, ui.KeyEnter)
	h.view.Frame()
	h.view.Frame()

	if !ed.SidenoteFocused() || ed.ActiveSidenoteID() != "2" {
		t.Fatalf("expected sidenote 2 focused after Command Palette 1->2 InsertFootnote: focused=%v id=%q", ed.SidenoteFocused(), ed.ActiveSidenoteID())
	}
	if ed.CaretLine() != 2 {
		t.Fatalf("expected body caret to stay on line 2, got line %d", ed.CaretLine())
	}
	h.view.Type("パレット二回目")
	h.view.Frame()
	if !strings.HasSuffix(ed.Text().String(), "\n[^2]: パレット二回目") {
		t.Fatalf("typing after Command Palette 1->2 InsertFootnote did not go to sidenote: %q", ed.Text().String()[len(ed.Text().String())-40:])
	}
}
