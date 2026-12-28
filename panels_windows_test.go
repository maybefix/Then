package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

const panelSample = "# 海辺の記録\n遠くの岬に灯台が見える。波が引くたび、砂浜に細い光の筋が残った。\n\n" +
	"## 朝の港\n桟橋の先では船がゆっくり揺れていた。潮の匂いを含んだ風が、開けた窓から入ってくる。\n\n" +
	"### 潮の満ち引き\n雲の切れ間から陽が差した。海面の光をたどるように、白い鳥が沖へ飛んでいく。\n\n" +
	"## 灯台への道\n松林を抜けると岬の先が見えてきた。坂の途中で立ち止まり、港を振り返った。\n\n" +
	"### 夕暮れ\n灯台に光がともった。坂を下りながら、波の音が聞こえなくなるのを待った。\n"

func TestFloatingPanels(t *testing.T) {
	for _, mode := range []struct {
		name, theme, bodyLabel, screenshot string
		width, height                      int
		scale                              float32
		horizontal                         bool
	}{
		{"standard-vertical", "ライト", "縦書き本文", "vertical.png", 960, 680, 1, false},
		{"standard-horizontal", "ライト", "横書き本文", "", 960, 680, 1, true},
		{"narrow-vertical", "ダーク", "縦書き本文", "", 540, 520, 1.25, false},
		{"narrow-horizontal", "ダーク", "横書き本文", "horizontal.png", 540, 520, 1.25, true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			app := &application{settings: defaultWritingSettings(), theme: mode.theme}
			app.settings.horizontal, app.settings.typewriter = mode.horizontal, false
			original := panelSample + strings.Repeat("浜辺を歩く。波音が聞こえる。\n", 80)
			tab := app.addTab(original, document.File{Path: "海辺の記録.md"})
			v := ui.NewTester(app.view, float32(mode.width), float32(mode.height))
			// Compare settled geometry with the reference layout.
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			v.SetScale(mode.scale)
			const outline, search = "ファイル・見出しパネル", "検索パネル"
			find := func(label string) ui.Rect {
				t.Helper()
				r, ok := v.Find(label)
				if !ok {
					t.Fatalf("%q is missing", label)
				}
				return r
			}
			click := func(label string) {
				t.Helper()
				if err := v.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			absent := func(label string) {
				t.Helper()
				if _, ok := v.Find(label); ok {
					t.Fatalf("%q is still visible", label)
				}
			}
			drag := func(r ui.Rect, dx, dy float32) {
				x, y := r.X+r.W-9, r.Y+r.H/2
				if r.H > 30 {
					y = r.Y + 3 // Above the file panel's scope button, even on a narrow grip.
				}
				v.Press(ui.Point{X: x, Y: y}, 0)
				v.MoveTo(ui.Point{X: x + dx/2, Y: y + dy/2})
				v.MoveTo(ui.Point{X: x + dx, Y: y + dy})
				v.Release(ui.Point{X: x + dx, Y: y + dy})
			}

			// Start with a selection, scroll offset, and an undoable edit.
			v.Key(ui.Cmd, ui.KeyEnd)
			v.Type("追")
			v.Key(ui.Cmd, ui.KeyHome)
			v.Key(ui.Shift, ui.KeyDown)
			tab.editor.SetScrollUnit(.57)
			v.Frame()
			body, selection, scroll := find(mode.bodyLabel), tab.editor.Selection(), tab.editor.ScrollUnit()
			verifyBody := func() {
				t.Helper()
				if got := find(mode.bodyLabel); got != body || tab.editor.Selection() != selection || tab.editor.ScrollUnit() != scroll {
					t.Fatalf("panel action changed the body: bounds %+v, selection %+v, scroll %v",
						got, tab.editor.Selection(), tab.editor.ScrollUnit())
				}
			}
			absent("検索・置換")
			absent("見出しアウトライン")
			launcher := find("パネル一覧")
			if launcher.X > 8 || launcher.Y < body.Y+body.H {
				t.Fatalf("panel launcher is outside the lower-left operation strip: %+v", launcher)
			}
			click("パネル一覧")
			for _, title := range []string{outlinePanelTitle, searchPanelTitle} {
				if tile := find(title + "を開く"); tile.Y+tile.H > launcher.Y {
					t.Fatalf("launcher item %q is not above the operation strip: %+v", title, tile)
				}
			}
			click("ファイル・見出しを開く")
			left := find(outline)
			stageTop := 2 * app.documentTabsHeight() // Title and switchable navigation rows.
			drag(find(outline+"を移動"), -8, -8)
			if edge := find(outline); edge.X != 0 || edge.Y != stageTop {
				t.Fatalf("outline did not snap to the workspace edge: %+v", edge)
			}
			drag(find(outline+"を移動"), left.X, left.Y-stageTop)
			launchPanel(t, v, searchPanelTitle)
			right := find(search)
			if mode.width == 960 {
				wantOutline := ui.Rect{X: 16, Y: stageTop + 16, W: 360, H: min(500, float32(mode.height)-stageTop-app.footerHeight()-48)}
				wantSearch := ui.Rect{X: 524, Y: stageTop + 24, W: 420, H: min(530, float32(mode.height)-stageTop-app.footerHeight()-29)}
				if left != wantOutline || right != wantSearch {
					t.Fatalf("reference frames: outline %+v, search %+v", left, right)
				}
			}
			verifyBody()

			// A partly covered panel can be raised from any exposed part of its title bar.
			drag(find(outline+"を移動"), right.X-left.X-55, right.Y-left.Y+10)
			moved := find(outline)
			if moved.X != right.X-55 || moved.Y != right.Y+10 || app.panels.front() != &app.panels.outline {
				t.Fatalf("moving the outline: %+v (search %+v)", moved, right)
			}
			grip := find(search + "を移動")
			x, y := grip.X+grip.W/2, grip.Y+5
			v.Press(ui.Point{X: x, Y: y}, 0)
			v.Release(ui.Point{X: x, Y: y})
			if app.panels.front() != &app.panels.search {
				t.Fatal("pressing the search title did not raise the search panel")
			}
			// Press where the search is above the outline's title bar.
			x, y = right.X+12, moved.Y+12
			v.Press(ui.Point{X: x, Y: y}, 0)
			v.Release(ui.Point{X: x, Y: y})
			if app.panels.front() != &app.panels.search {
				t.Fatal("a pointer press went through the front panel")
			}
			grip = find(outline + "を移動")
			x, y = grip.X+2, grip.Y+grip.H/2
			v.Press(ui.Point{X: x, Y: y}, 0)
			v.Release(ui.Point{X: x, Y: y})
			if app.panels.front() != &app.panels.outline {
				t.Fatal("pressing the exposed outline did not raise it")
			}
			drag(find(outline+"をリサイズ"), 18, -32)
			resized := find(outline)
			if resized.X != moved.X || resized.Y != moved.Y || resized.W != moved.W+18 || resized.H != moved.H-32 {
				t.Fatalf("resizing the outline: %+v, started at %+v", resized, moved)
			}
			drag(find(outline+"を移動"), left.X-resized.X, left.Y-resized.Y)
			drag(find(search+"をリサイズ"), -28, -48)
			resizedSearch := find(search)
			if resizedSearch.X != right.X || resizedSearch.Y != right.Y ||
				resizedSearch.W != max(float32(minPanelWidth), right.W-28) || resizedSearch.H != right.H-48 {
				t.Fatalf("resizing the search panel: %+v, started at %+v", resizedSearch, right)
			}
			searchGrip := find(search + "を移動")
			v.Press(ui.Point{X: searchGrip.X + 20, Y: searchGrip.Y + 10}, 0)
			v.MoveTo(ui.Point{X: searchGrip.X - 10, Y: searchGrip.Y + 36})
			v.CancelPress()
			if find(search) != resizedSearch {
				t.Fatal("canceling a drag did not restore the panel position")
			}
			drag(find(search+"を移動"), -8, 24)
			movedSearch := find(search)
			if movedSearch.X != resizedSearch.X-8 || movedSearch.Y != resizedSearch.Y+24 {
				t.Fatalf("moving the search panel: %+v, started at %+v", movedSearch, resizedSearch)
			}
			drag(find(search+"を移動"), 8, -24)
			verifyBody()

			click(outline + "を最小化")
			absent(outline)
			find("ファイル・見出し（最小化中）")
			click("ファイル・見出し（最小化中）")
			find(outline)
			click("検索（表示中）")
			absent(search)
			click("検索（最小化中）")
			if find(search) != resizedSearch {
				t.Fatal("restoring the search did not preserve its frame")
			}
			click("パネルを一括最小化")
			absent(outline)
			absent(search)
			click("パネルを一括復元")
			find(outline)
			find(search)
			verifyBody()

			v.Resize(480, 420)
			for _, label := range []string{outline, search} {
				r := find(label)
				if r.X < 0 || r.Y < stageTop || r.X+r.W > 480.1 || r.Y+r.H > 420-app.footerHeight()+.1 {
					t.Fatalf("%s outside the writing area after shrinking: %+v", label, r)
				}
				find(label + "を移動")
				find(label + "をリサイズ")
			}
			click("検索パネルを閉じる")
			absent(search)
			click("ファイル・見出しパネルを閉じる")
			absent(outline)
			absent("ファイル・見出し（最小化中）")
			v.Key(ui.Cmd, ui.KeyZ)
			if tab.editor.Text().String() != original {
				t.Fatal("Undo after closing the panels did not restore the original manuscript")
			}
			v.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			if tab.editor.Text().String() != original+"追" {
				t.Fatal("Redo after closing the panels did not restore the edit")
			}
			v.Key(ui.Cmd, ui.KeyZ)
			v.Resize(float32(mode.width), float32(mode.height))
			launchPanel(t, v, outlinePanelTitle)
			switchFilePanel(t, v, fileTreeTitle, documentOutlineTitle)
			launchPanel(t, v, searchPanelTitle)
			if find(search) != resizedSearch {
				t.Fatal("growing the window did not restore the search panel's preferred frame")
			}
			v.Type("灯台")
			find("現在の本文 · 3件")
			click("2行 6列")
			v.Key(0, ui.KeyF3)
			if tab.editor.CaretLine() != 9 {
				t.Fatal("F3 did not select the second result")
			}
			v.Key(ui.Shift, ui.KeyF3)
			if tab.editor.CaretLine() != 1 {
				t.Fatal("Shift+F3 did not select the first result")
			}
			click("10行 4列")
			if !v.Focused(mode.bodyLabel) || tab.editor.CaretLine() != 9 {
				t.Fatal("selecting a search result did not focus the matching line")
			}
			v.Key(ui.Shift, ui.KeyF3)
			if tab.editor.CaretLine() != 1 {
				t.Fatal("Shift+F3 did not go back from the clicked result")
			}

			v.Key(ui.Cmd, ui.KeyF)
			popup := find("ファイル内検索・置換")
			if popup.X != float32(mode.width)-466 || popup.Y != stageTop+14 || popup.W != 452 || popup.H != 70 {
				t.Fatalf("file find popup frame: %+v", popup)
			}
			absent("置換先")
			find("1/3")
			v.Type("波音")
			find("1/80")
			v.Key(0, ui.KeyF3)
			find("2/80")
			v.Key(ui.Shift, ui.KeyF3)
			find("1/80")
			v.Key(0, ui.KeyEscape)
			absent("ファイル内検索・置換")
			find(outline)
			find(search)
			if !v.Focused(mode.bodyLabel) {
				t.Fatal("closing quick find did not restore editor focus")
			}
			selection, scroll = tab.editor.Selection(), tab.editor.ScrollUnit()
			v.Key(ui.Cmd|ui.Shift, ui.KeyO)
			absent(outline)
			v.Key(ui.Cmd|ui.Shift, ui.KeyO)
			find(outline)
			v.Key(0, ui.KeyEscape)
			absent(outline)
			find(search)
			v.Key(ui.Cmd|ui.Shift, ui.KeyO)
			find(outline)
			click("検索（表示中）")
			click("検索（最小化中）")
			verifyBody()
			v.Key(0, ui.KeyEscape)
			absent(search)
			find(outline)
			if !v.Focused(mode.bodyLabel) {
				t.Fatal("closing the search panel did not restore editor focus")
			}

			click("H2 朝の港、4行目")
			if tab.editor.CaretLine() != 3 || !v.Focused(mode.bodyLabel) {
				t.Fatal("outline jump did not restore focus at the heading")
			}
			launchPanel(t, v, searchPanelTitle)
			v.Key(0, ui.KeyF3)
			if tab.editor.CaretLine() != 9 {
				t.Fatal("F3 did not find the first result after the heading")
			}
			if dir := os.Getenv("THEN_PANEL_SCREENSHOTS"); dir != "" && mode.screenshot != "" {
				app.panels.outline.frame, app.panels.search.frame = ui.Rect{}, ui.Rect{}
				v.Frame()
				if !mode.horizontal {
					click("パネル一覧")
				}
				f, err := os.Create(filepath.Join(dir, mode.screenshot))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, v.Image())
				if closeErr := f.Close(); err != nil || closeErr != nil {
					t.Fatalf("capture: %v, close: %v", err, closeErr)
				}
			}
		})
	}
}

const panelComparisonSample = panelSample + "Harbor harbor HARBOR\n// Harbor\n<!--\nHarbor\n-->\n"

func TestWritingPanelDocumentComparison(t *testing.T) {
	for _, mode := range []struct {
		name, theme, body   string
		width, height       int
		scale               float32
		horizontal, capture bool
	}{
		{"standard-vertical", "ライト", "縦書き本文", 960, 680, 1, false, true},
		{"standard-horizontal", "ライト", "横書き本文", 960, 680, 1, true, false},
		{"narrow-vertical", "ダーク", "縦書き本文", 540, 520, 1.25, false, false},
		{"narrow-horizontal", "ダーク", "横書き本文", 540, 520, 1.25, true, true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			const header = "\ufeff---\r\nunknown: [灯台, 7]\r\n---\r\n"
			onDisk := func(body string) string { return header + strings.ReplaceAll(body, "\n", "\r\n") }
			path := filepath.Join(t.TempDir(), "海辺の記録.md")
			if err := os.WriteFile(path, []byte(onDisk(panelComparisonSample)), 0600); err != nil {
				t.Fatal(err)
			}
			text, file, err := document.Read(path)
			if err != nil {
				t.Fatal(err)
			}
			app := &application{settings: defaultWritingSettings(), theme: mode.theme}
			app.settings.horizontal, app.settings.typewriter = mode.horizontal, false
			tab := app.addTab(text, file)
			v := ui.NewTester(app.view, float32(mode.width), float32(mode.height))
			// Compare settled geometry with the reference layout.
			v.SetPreferences(ui.Preferences{ReduceMotion: true})
			v.SetScale(mode.scale)
			v.UseScreenReader()

			find := func(label string) ui.Rect {
				t.Helper()
				rect, ok := v.Find(label)
				if !ok {
					t.Fatalf("missing %q", label)
				}
				return rect
			}
			click := func(label string) {
				t.Helper()
				if err := v.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			absent := func(label string) {
				t.Helper()
				if _, ok := v.Find(label); ok {
					t.Fatalf("%q is still visible", label)
				}
			}
			capture := func(state string) {
				t.Helper()
				dir := os.Getenv("THEN_DOCUMENT_PANEL_SCREENSHOTS")
				if dir == "" || !mode.capture {
					return
				}
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("go-%s-%s.png", mode.name, state)))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, v.Image())
				if closeErr := f.Close(); err != nil || closeErr != nil {
					t.Fatalf("capture: %v, close: %v", err, closeErr)
				}
			}
			query := func(value string) {
				click("検索語")
				v.Key(ui.Cmd, ui.KeyA)
				v.Type(value)
			}
			launchPanel(t, v, outlinePanelTitle)
			switchFilePanel(t, v, fileTreeTitle, documentOutlineTitle)
			launchPanel(t, v, searchPanelTitle)
			for _, count := range []string{"42字", "50字", "47字", "65字"} {
				find(count)
			}
			parent, child := find("H2 朝の港、4行目"), find("H3 潮の満ち引き、7行目")
			if parent.H != 25 || child.Y-parent.Y != 25 {
				t.Fatalf("heading row bounds = %+v, %+v", parent, child)
			}
			body, selection, scroll := find(mode.body), tab.editor.Selection(), tab.editor.ScrollUnit()
			assertUnchanged := func() {
				t.Helper()
				if find(mode.body) != body || tab.editor.Selection() != selection || tab.editor.ScrollUnit() != scroll || tab.editor.Dirty() {
					t.Fatal("panel controls changed the writing area, document, selection or scroll")
				}
			}
			click("朝の港を折りたたむ")
			absent("H3 潮の満ち引き、7行目")
			assertUnchanged()
			click("朝の港を展開")
			click("H3 潮の満ち引き、7行目")
			if tab.editor.CaretLine() != 6 || !v.Focused(mode.body) {
				t.Fatal("heading jump did not focus the body")
			}
			click("H1 海辺の記録、1行目")
			selection, scroll = tab.editor.Selection(), tab.editor.ScrollUnit()

			query("Harbor")
			find("現在の本文 · 3件")
			click("大文字と小文字を区別")
			find("現在の本文 · 1件")
			click("コメントを含む")
			find("現在の本文 · 3件")
			click("正規表現を使用")
			query("(Har)(bor)")
			find("15行 1列")
			find("16行 4列")
			find("18行 1列")
			click("置換を表示")
			click("置換先")
			v.Type("$2$1")
			find("3件を置換")
			assertUnchanged()
			capture("panels")

			v.Key(ui.Cmd, ui.KeyF)
			popup := find("ファイル内検索・置換")
			checkButton := func(label string, x, y float32) {
				t.Helper()
				r := find(label)
				if r.X != popup.X+x || r.Y != popup.Y+y || r.W != 34 || r.H != 34 {
					t.Fatalf("%s at %+v, popup %+v", label, r, popup)
				}
			}
			checkButton("前の一致", 315, 1)
			checkButton("次の一致", 349, 1)
			checkButton("検索を閉じる", 1, 35)
			if app.quickFind.query != "" || popup.H != 70 || !v.Focused("検索語") {
				t.Fatalf("quick find initial state: query %q, bounds %+v", app.quickFind.query, popup)
			}
			assertUnchanged()
			v.Key(0, ui.KeyEscape)
			click("3件を置換")
			replaced := strings.ReplaceAll(panelComparisonSample, "Harbor", "borHar")
			if got := tab.editor.Text().String(); got != replaced {
				t.Fatalf("captured replacement produced %q", got)
			}
			v.Key(ui.Cmd, ui.KeyZ)
			assertUnchanged()
			if tab.editor.Text().String() != panelComparisonSample {
				t.Fatal("Undo did not restore the manuscript")
			}
			v.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			if tab.editor.Text().String() != replaced {
				t.Fatal("Redo did not restore the replacement")
			}
			saved, err := tab.file.Save(path, tab.editor.Text())
			if err != nil {
				t.Fatal(err)
			}
			tab.file = saved
			tab.editor.MarkSaved()
			data, err := os.ReadFile(path)
			if err != nil || string(data) != onDisk(replaced) {
				t.Fatalf("replacement altered the file format: %v", err)
			}

			query("灯台")
			click("2行 6列")
			selection, scroll = tab.editor.Selection(), tab.editor.ScrollUnit()
			v.Key(ui.Cmd, ui.KeyF)
			find("1/3")
			if app.quickFind.query != "灯台" || !v.Focused("検索語") ||
				tab.editor.Selection() != selection || tab.editor.ScrollUnit() != scroll {
				t.Fatal("opening with a single-line selection did not preserve the body and fill the query")
			}
			v.ClickAt(ui.Point{X: popup.X + 400, Y: popup.Y + 18})
			if app.searchOptions.IncludeComments {
				t.Fatal("the quick-find comment toggle did not update the floating search")
			}
			v.ClickAt(ui.Point{X: popup.X + 400, Y: popup.Y + 18})
			v.ClickAt(ui.Point{X: popup.X + 434, Y: popup.Y + 18})
			if got := find("ファイル内検索・置換"); got.H != 116 {
				t.Fatalf("expanded quick find height = %v", got.H)
			}
			capture("quick")
			v.ClickAt(ui.Point{X: popup.X + 434, Y: popup.Y + 18})
			if got := find("ファイル内検索・置換"); got != popup {
				t.Fatalf("collapsing quick find left bounds %+v", got)
			}
			click("検索を閉じる")
			if !v.Focused(mode.body) || tab.editor.Selection() != selection || tab.editor.ScrollUnit() != scroll {
				t.Fatal("closing quick find changed the body selection or scroll")
			}
			query("(?<=bor)Har")
			if app.search.results.Err == nil || len(v.Alerts()) == 0 {
				t.Fatal("unsupported lookbehind did not show a regex error")
			}
			find("0件を置換")
			if tab.editor.Text().String() != replaced {
				t.Fatal("an invalid regex modified the manuscript")
			}
		})
	}
}
