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
		h.clickRole(ui.RoleMenuItemRadio, "連続編集")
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
		sec := h.app.continuous.sections[1]
		if sec.owned {
			h.app.openTextPanel(sec.path)
			ref := h.app.references[0]
			if ref.tab != sec.tab || sec.owned {
				t.Fatal("panel duplicated continuous section")
			}
			h.app.hidePanel(&ref.panel, panelClosed)
			if !sec.owned || h.app.openTabForPath(sec.path) != nil {
				t.Fatal("panel left duplicate tab")
			}
		}
		// Document tab bar should be hidden in continuous mode.
		if _, ok := h.view.AccessNamed("新しいタブ"); ok {
			t.Fatal("document tab bar should be hidden in continuous mode")
		}

		// Active section starts at first file (海辺の記録.md); verify statusbar shows cur / total.
		if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.first) {
			t.Fatalf("initial active section = %+v, want %q", sec, fx.first)
		}
		curChars := h.app.continuous.sections[0].tab.characters(h.app.settings.countWhitespace, h.app.settings.countCode)
		totChars := h.app.continuousTotalCharacters()
		wantStatus := formatCount(curChars) + " / " + formatCount(totChars) + "文字"
		if _, ok := h.view.AccessNamed(wantStatus); !ok {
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
		h.app.onWake()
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
		h.app.refreshUI()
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
		h.app.refreshUI()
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

func TestContinuousTypewriterAndLineNumbers(t *testing.T) {
	saveShot := func(h *portalHarness, name string) {
		dir := os.Getenv("THEN_CONTINUOUS_SHOTS")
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

	checkCentered := func(t *testing.T, h *portalHarness, horizontal bool, pos float64, label string) {
		t.Helper()
		cv := h.app.continuous.view
		// Query a 1-unit range so BoundsForRange returns the actual cell rect
		// (collapsed caret ranges return the Windows IME anchor point).
		sel := cv.Selection().Range
		start := sel.Start
		end := start + 1
		if start > 0 {
			if _, _, ok := cv.BoundsForRange(ui.TextInputRange{Start: start, End: end}); !ok {
				start--
				end--
			}
		}
		r, _, ok := cv.BoundsForRange(ui.TextInputRange{Start: start, End: end})
		if !ok {
			t.Fatalf("%s: caret bounds not visible", label)
		}
		fieldLabel := "縦書き連続本文"
		if horizontal {
			fieldLabel = "横書き連続本文"
		}
		box, ok := h.view.AccessByRole(ui.RoleTextField, fieldLabel)
		if !ok {
			t.Fatalf("%s: missing %s", label, fieldLabel)
		}
		var caretCenter, expected float32
		if horizontal {
			caretCenter = r.Y + r.H/2
			expected = box.Bounds.H * float32(pos/100)
		} else {
			caretCenter = r.X + r.W/2
			expected = box.Bounds.W * float32(pos/100)
		}
		diff := caretCenter - expected
		if diff < 0 {
			diff = -diff
		}
		if diff > 4 {
			t.Fatalf("%s: typewriter caret center = %.1f, expected %.1f (diff %.1f, rect=%+v, box=%+v)",
				label, caretCenter, expected, diff, r, box.Bounds)
		}
	}

	for _, tc := range []struct {
		name       string
		horizontal bool
		shot       string
	}{
		{"vertical", false, "go-continuous-tw-linenum-vertical.png"},
		{"horizontal", true, "go-continuous-tw-linenum-horizontal.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			if err := os.WriteFile(filepath.Join(fx.work, ".then", "project.json"),
				[]byte(`{"schemaVersion":1,"materialsFolder":"資料","order":{".":["海辺の記録.md","10-本文","20-空き"]}}`), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fx.first, []byte("# 海辺の記録\n第一行の本文です。\n第二行の本文です。\n第三行の本文です。\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fx.second, []byte("# 岬の風景\n次のファイルの第一行です。\n次のファイルの第二行です。\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			mode := portalModes[0]
			if tc.horizontal {
				mode = portalModes[1]
			}
			h := startSessionWork(t, mode, fx)
			h.app.panels.outline.status = panelClosed
			h.app.settings.typewriter = true
			h.app.settings.guide = true
			h.app.settings.numbers = true
			h.app.settings.typewriterPosition = 46
			h.view.Frame()

			h.app.openContinuousMode("")
			h.view.Frame()
			h.view.Frame()

			// 1) Initial open centers caret at 46%.
			checkCentered(t, h, tc.horizontal, 46, "initial open")

			// 2) Arrow navigation into second file keeps caret centered.
			h.view.Key(ui.Cmd, ui.KeyEnd)
			h.view.Frame()
			fwd := ui.KeyDown
			if tc.horizontal {
				fwd = ui.KeyRight
			}
			h.view.Key(0, fwd)
			h.view.Frame()
			h.view.Frame()
			if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.second) {
				t.Fatalf("did not move to second file: %+v", sec)
			}
			checkCentered(t, h, tc.horizontal, 46, "after crossing into second file")
			saveShot(h, tc.shot)

			// 3) Clicking another line/section scrolls it back to typewriter center.
			fieldLabel := "縦書き連続本文"
			if tc.horizontal {
				fieldLabel = "横書き連続本文"
			}
			box, _ := h.view.AccessByRole(ui.RoleTextField, fieldLabel)
			if tc.horizontal {
				h.view.ClickAt(ui.Point{X: box.Bounds.X + box.Bounds.W/2, Y: box.Bounds.Y + box.Bounds.H*0.25})
			} else {
				h.view.ClickAt(ui.Point{X: box.Bounds.X + box.Bounds.W*0.75, Y: box.Bounds.Y + box.Bounds.H/2})
			}
			h.view.Frame()
			h.view.Frame()
			checkCentered(t, h, tc.horizontal, 46, "after clicking another line")

			// 4) Changing typewriter position immediately re-centers.
			h.app.settings.typewriterPosition = 35
			h.app.refreshUI()
			h.view.Frame()
			h.view.Frame()
			checkCentered(t, h, tc.horizontal, 35, "after changing typewriter position to 35%")

			// 5) Smooth typewriter follow converges to target over time.
			h.app.settings.smoothTypewriter = true
			h.app.refreshUI()
			h.view.Frame()
			h.view.Key(ui.Cmd, ui.KeyEnd)
			h.view.Frame()
			h.view.Advance(350 * time.Millisecond)
			h.view.Frame()
			checkCentered(t, h, tc.horizontal, 35, "after smooth typewriter follow")
		})
	}
}

func TestContinuousBreadcrumbsAndTreeSync(t *testing.T) {
	saveShot := func(h *portalHarness, name string) {
		dir := os.Getenv("THEN_CONTINUOUS_SYNC_SHOTS")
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

	breadcrumbTexts := func(h *portalHarness) []string {
		nav, ok := h.view.AccessByRole(ui.RoleNavigation, "パンくず")
		if !ok {
			return nil
		}
		var out []string
		for _, a := range h.view.AccessAll() {
			if a.Bounds.X >= nav.Bounds.X && a.Bounds.X+a.Bounds.W <= nav.Bounds.X+nav.Bounds.W+1 &&
				a.Bounds.Y >= nav.Bounds.Y && a.Bounds.Y+a.Bounds.H <= nav.Bounds.Y+nav.Bounds.H+1 {
				if a.Name != "" {
					out = append(out, a.Name)
				}
				if a.Description != "" && a.Description != a.Name {
					out = append(out, a.Description)
				}
			}
		}
		return out
	}

	breadcrumbContains := func(h *portalHarness, want string) bool {
		for _, text := range breadcrumbTexts(h) {
			if text == want || strings.Contains(text, want) {
				return true
			}
		}
		return false
	}

	clickRect := func(h *portalHarness, r ui.Rect) {
		h.view.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	}

	fx := newSessionFixture(t)
	if err := os.WriteFile(filepath.Join(fx.work, ".then", "project.json"),
		[]byte(`{"schemaVersion":1,"materialsFolder":"資料","order":{".":["海辺の記録.md","10-本文","20-空き"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fx.first, []byte("# 海辺の記録\n朝の海は静かだった。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fx.second, []byte("# 岬の風景\n風が吹き抜ける。\n## 夜の灯台\n光が海を照らす。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fx.third, []byte("# 港の夕方\n夕焼けが海を染める。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	h := startSessionWork(t, portalModes[0], fx)
	h.app.panels.outline.status = panelOpen
	h.app.panels.showHeadings = false
	h.app.refreshUI()
	h.view.Frame()
	h.view.Frame()

	// Remember the normal tab active file (fx.first).
	if h.app.active == nil || !samePath(h.app.active.file.Path, fx.first) {
		t.Fatalf("initial normal tab = %+v, want %q", h.app.active, fx.first)
	}

	firstName := filepath.Base(fx.first)
	secondName := filepath.Base(fx.second)
	thirdName := filepath.Base(fx.third)

	// Open continuous editing mode.
	h.click("画面モード：本文")
	h.clickRole(ui.RoleMenuItemRadio, "連続編集")
	h.view.Frame()
	h.view.Frame()

	if !breadcrumbContains(h, firstName) {
		t.Fatalf("initial continuous breadcrumbs should show first file %q; got %v", firstName, breadcrumbTexts(h))
	}
	if !h.treeRowSelected(fx.first) || h.treeRowSelected(fx.second) {
		t.Fatalf("initial continuous tree selection wrong: first=%v second=%v",
			h.treeRowSelected(fx.first), h.treeRowSelected(fx.second))
	}

	// Cross forward into second file (10-本文/02-岬.md) via keyboard navigation.
	h.view.Key(ui.Cmd, ui.KeyEnd)
	h.view.Frame()
	h.view.Key(0, ui.KeyDown)
	h.view.Frame()
	h.view.Frame()

	if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.second) {
		t.Fatalf("active continuous section = %+v, want %q", sec, fx.second)
	}
	if !breadcrumbContains(h, secondName) || !breadcrumbContains(h, "10-本文") || breadcrumbContains(h, firstName) {
		t.Fatalf("breadcrumbs did not update to second file after moving in continuous mode; got %v", breadcrumbTexts(h))
	}
	if !h.treeRowSelected(fx.second) || h.treeRowSelected(fx.first) {
		t.Fatalf("file tree selection did not follow to second file: first=%v second=%v",
			h.treeRowSelected(fx.first), h.treeRowSelected(fx.second))
	}
	// Underlying normal tab must remain untouched.
	if h.app.active == nil || !samePath(h.app.active.file.Path, fx.first) {
		t.Fatalf("normal active tab was unexpectedly changed to %+v", h.app.active)
	}

	// Move to the second heading (## 夜の灯台) within the same file; breadcrumbs should follow.
	h.view.Key(ui.Cmd, ui.KeyEnd)
	h.view.Frame()
	h.view.Frame()
	if !breadcrumbContains(h, "夜の灯台") {
		t.Fatalf("breadcrumbs heading did not follow caret to 夜の灯台 in continuous mode; got %v", breadcrumbTexts(h))
	}
	saveShot(h, "go-continuous-sync-second-file.png")

	// Click a heading in the third file from the file tree; should stay in continuous mode and update sync.
	row, ok := h.view.AccessByRole(ui.RoleTreeItem, "H1 港の夕方、1行目")
	if !ok {
		t.Fatal("missing third file heading row in file tree")
	}
	clickRect(h, row.Bounds)
	h.view.Frame()
	h.view.Frame()
	if !h.app.continuous.open {
		t.Fatal("clicking file tree heading exited continuous mode")
	}
	if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.third) {
		t.Fatalf("active continuous section after heading click = %+v, want %q", sec, fx.third)
	}
	if !breadcrumbContains(h, thirdName) || !h.treeRowSelected(fx.third) {
		t.Fatalf("breadcrumbs/tree did not follow file tree heading click in continuous mode; got %v", breadcrumbTexts(h))
	}

	// Click second file via folder breadcrumb popover; should stay in continuous mode.
	h.click("10-本文 の項目")
	h.view.Frame()
	btn, ok := h.view.AccessByRole(ui.RoleButton, secondName)
	if !ok {
		t.Fatalf("missing %q button in folder breadcrumb popover", secondName)
	}
	clickRect(h, btn.Bounds)
	h.view.Frame()
	h.view.Frame()
	if !h.app.continuous.open {
		t.Fatal("clicking file in breadcrumb popover exited continuous mode")
	}
	if sec := h.app.continuousActiveSection(); sec == nil || !samePath(sec.path, fx.second) {
		t.Fatalf("active continuous section after breadcrumb click = %+v, want %q", sec, fx.second)
	}
	if !breadcrumbContains(h, secondName) || !h.treeRowSelected(fx.second) {
		t.Fatalf("breadcrumbs/tree did not follow breadcrumb file click in continuous mode; got %v", breadcrumbTexts(h))
	}

	// Return to normal writing mode: original normal tab (fx.first) must remain intact.
	h.click("画面モード：連続編集")
	h.clickRole(ui.RoleMenuItemRadio, "本文")
	h.view.Frame()
	h.view.Frame()
	if h.app.continuous.open {
		t.Fatal("expected continuous mode to close")
	}
	if h.app.active == nil || !samePath(h.app.active.file.Path, fx.first) {
		t.Fatalf("normal active tab changed after leaving continuous mode: %+v", h.app.active)
	}
	if !breadcrumbContains(h, firstName) || !h.treeRowSelected(fx.first) || h.treeRowSelected(fx.second) {
		t.Fatalf("normal tab mode breadcrumbs/tree did not reflect original active tab; got %v", breadcrumbTexts(h))
	}
}
