package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestContinuousEditingMode(t *testing.T) {
	saveShot := func(h *portalHarness, name string) {
		dir := os.Getenv("THEN_CONTINUOUS_SHOTS")
		if dir == "" {
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		h.view.Move(0, 0)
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

	runCase := func(t *testing.T, mode portalMode, shotContinuous, shotPaged string) {
		fx := newSessionFixture(t)
		if err := os.WriteFile(filepath.Join(fx.work, ".then", "project.json"),
			[]byte(`{"schemaVersion":1,"materialsFolder":"資料","order":{".":["海辺の記録.md","10-本文","20-空き"]}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		// Use concise multi-file manuscripts so boundaries are visible on screen.
		if err := os.WriteFile(fx.first, []byte("\uFEFF---\r\ntitle: 第一話\r\n---\r\n# 海辺の記録\r\nHarbor の朝は静かだった。\r\n波の音が遠くで響く。\r\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fx.second, []byte("---\r\ntitle: 第二話\r\n---\r\n# 岬の風景\r\nHarbor の風が岬を吹き抜ける。\r\n白い灯台が立っている。\r\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fx.third, []byte("# 港の夕方\nHarbor の夕焼けが海を染める。\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		h := startSessionWork(t, mode, fx)
		h.app.autosaveDelay = autosaveDelay
		h.app.panels.outline.status = panelClosed
		h.view.Frame()

		// Open continuous mode via the topbar screen mode switcher.
		h.click("画面モード：本文")
		if err := h.view.ChooseMenuItem("連続編集"); err != nil {
			t.Fatalf("choose 連続編集: %v", err)
		}
		h.view.Frame()
		h.view.Frame()

		if !h.app.continuous.open {
			t.Fatal("continuous mode did not open")
		}
		// Material folder (資料/メモ.txt) must be excluded; 4 manuscript files remain.
		if got := len(h.app.continuous.sections); got != 4 {
			t.Fatalf("continuous sections = %d, want 4", got)
		}
		for _, sec := range h.app.continuous.sections {
			if strings.Contains(sec.path, "資料") {
				t.Fatalf("material file leaked into continuous mode: %q", sec.path)
			}
		}
		// Document tab bar should be hidden in continuous mode.
		if _, ok := h.view.Access("新しいタブ"); ok {
			t.Fatal("document tab bar should be hidden in continuous mode")
		}

		// Active section starts at first file (海辺の記録.md); verify statusbar shows cur / total.
		if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.first) {
			t.Fatalf("initial active section = %+v, want %q", sec, fx.first)
		}
		curChars := h.app.continuous.sections[0].tab.characters(h.app.settings.countWhitespace, h.app.settings.countCode)
		totChars := h.app.continuousTotalCharacters()
		wantStatus := formatCount(curChars) + " / " + formatCount(totChars) + "文字"
		if _, ok := h.view.Access(wantStatus); !ok {
			t.Fatalf("statusbar missing continuous char count %q", wantStatus)
		}

		// Move caret to end of first file, then cross boundary into second file via arrow key.
		h.view.Key(ui.Cmd, ui.KeyEnd)
		h.view.Frame()
		forwardKey := ui.KeyDown
		backKey := ui.KeyUp
		if mode.horizontal {
			forwardKey = ui.KeyRight
			backKey = ui.KeyLeft
		}
		h.view.Key(0, forwardKey)
		h.view.Frame()
		if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.second) {
			t.Fatalf("after crossing forward boundary, active = %+v, want %q", sec, fx.second)
		}

		// Verify auxiliary panel target (propertyTab) automatically followed to second file.
		if prop := h.app.propertyTab(); prop == nil || !samePath(prop.file.Path, fx.second) {
			t.Fatalf("propertyTab did not follow active section: %+v", prop)
		}

		// Backspace at start of second file must NOT merge or edit first file.
		firstBefore := h.app.continuous.sections[0].tab.editor.Text().String()
		h.view.Key(0, ui.KeyBackspace)
		h.view.Frame()
		if h.app.continuous.sections[0].tab.editor.Text().String() != firstBefore {
			t.Fatal("Backspace at section start modified previous file")
		}

		// Type in second file (owned continuous-only tab), verify per-file edit & Undo/Redo.
		h.view.Type("【連続追記】")
		h.view.Frame()
		if !strings.Contains(h.app.continuous.sections[1].tab.editor.Text().String(), "【連続追記】") {
			t.Fatal("edit not applied to second section")
		}
		if strings.Contains(h.app.continuous.sections[0].tab.editor.Text().String(), "【連続追記】") {
			t.Fatal("edit leaked into first section")
		}
		h.view.Key(ui.Cmd, ui.KeyZ)
		h.view.Frame()
		if strings.Contains(h.app.continuous.sections[1].tab.editor.Text().String(), "【連続追記】") {
			t.Fatal("per-file Undo did not revert second section")
		}
		h.view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
		h.view.Frame()
		if !strings.Contains(h.app.continuous.sections[1].tab.editor.Text().String(), "【連続追記】") {
			t.Fatal("per-file Redo did not restore second section")
		}

		// Autosave writes the continuous-only second file preserving CRLF and frontmatter.
		h.app.clock = func() time.Time { return portalNow.Add(2 * time.Second) }
		h.view.Frame()
		h.waitAutosave(h.app.continuous.sections[1].tab)
		savedRaw, err := os.ReadFile(fx.second)
		if err != nil {
			t.Fatal(err)
		}
		savedStr := string(savedRaw)
		if !strings.HasPrefix(savedStr, "---\r\ntitle: 第二話\r\n---\r\n") || !strings.Contains(savedStr, "【連続追記】") {
			t.Fatalf("autosaved second file lost frontmatter/edit: %q", savedStr)
		}

		// Cross back to first file via backward arrow from start of second file.
		h.view.Key(ui.Cmd, ui.KeyHome)
		h.view.Frame()
		h.view.Key(0, backKey)
		h.view.Frame()
		if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.first) {
			t.Fatalf("after crossing backward boundary, active = %+v, want %q", sec, fx.first)
		}

		// Cross-file quick find (Ctrl+F): "Harbor" appears in 3 files.
		h.view.Key(ui.Cmd, ui.KeyF)
		h.view.Frame()
		h.view.Type("Harbor")
		h.view.Frame()
		if got := len(h.app.continuous.quickFind.matches); got != 3 {
			t.Fatalf("continuous quick find matches for Harbor = %d, want 3", got)
		}
		// Advance to match #2 (in second file).
		h.view.Key(0, ui.KeyEnter)
		h.view.Frame()
		if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.second) {
			t.Fatalf("quick find next did not jump to second file: %+v", sec)
		}
		if mode.horizontal {
			saveShot(h, shotContinuous)
		}
		// Close quick find with Esc.
		h.view.Key(0, ui.KeyEscape)
		h.view.Frame()
		if h.app.quickFindOpen {
			t.Fatal("Esc did not close continuous quick find")
		}
		if !mode.horizontal {
			saveShot(h, shotContinuous)
		}

		// Paged + manuscript paper mode: each file starts on a new page, opening on the active file's page.
		h.app.settings.paged = true
		h.app.settings.manuscript = true
		h.view.Frame()
		h.view.Frame()
		curPage, totalPages := h.app.continuous.view.PageSummary()
		if totalPages < 4 || curPage != 2 {
			t.Fatalf("expected active second file on page 2 of >=4, got %d/%d", curPage, totalPages)
		}
		if shotPaged != "" {
			saveShot(h, shotPaged)
		}
		h.app.settings.paged = false
		h.app.settings.manuscript = false
		h.view.Frame()

		// Open current section as a single tab -> exits continuous mode cleanly.
		h.click("単独タブで開く")
		h.view.Frame()
		if h.app.continuous.open {
			t.Fatal("単独タブで開く should exit continuous mode")
		}
		if h.app.active == nil || !samePath(h.app.active.file.Path, fx.second) {
			t.Fatalf("active tab after exiting continuous mode = %+v, want %q", h.app.active, fx.second)
		}
		if !strings.Contains(h.app.active.editor.Text().String(), "【連続追記】") {
			t.Fatal("promoted tab missing edit made in continuous mode")
		}
	}

	t.Run("vertical_light", func(t *testing.T) {
		runCase(t, portalModes[0], "go-continuous-vertical-light.png", "go-continuous-manuscript-paged.png")
	})
	t.Run("horizontal_dark", func(t *testing.T) {
		mode := portalModes[1]
		mode.theme = "ダーク"
		runCase(t, mode, "go-continuous-horizontal-dark-find.png", "")
	})
}
