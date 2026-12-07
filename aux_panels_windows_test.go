package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/properties"
)

// The auxiliary panels 「プロパティ」 and 「この場面」 follow Then 6b8766b
// (PropertiesPanel.tsx, PropertiesForm.tsx, propertyModel.ts, ScenePane.tsx,
// App.tsx updateFrontMatter / handleSetFileProgress /
// refreshPortableProjectState).

func (h *portalHarness) auxCapture(state string) {
	h.t.Helper()
	dir := os.Getenv("THEN_AUX_SCREENSHOTS")
	if dir == "" || !map[string]bool{"standard-vertical/properties": true, "standard-vertical/scene": true,
		"narrow-horizontal/properties": true, "narrow-horizontal/yaml": true}[h.mode.name+"/"+state] {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	f, err := os.Create(filepath.Join(dir, "go-aux-"+state+"-"+h.mode.name+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	encodeErr := png.Encode(f, h.view.Image())
	if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
		h.t.Fatalf("capture: %v, close: %v", encodeErr, closeErr)
	}
}

// openAuxPanel opens a panel from the launcher, as a person does.
func (h *portalHarness) openAuxPanel(title string) {
	h.t.Helper()
	h.click("パネル一覧")
	h.view.Frame()
	h.click(title + "を開く")
	h.view.Frame()
}

// panelBox is the panel's frame on the screen.
func (h *portalHarness) panelBox(title string) ui.Rect {
	h.t.Helper()
	item, ok := h.view.AccessByRole(ui.RoleGroup, title+"パネル")
	if !ok {
		h.t.Fatalf("no %s panel\n%q", title, h.view.Texts())
	}
	return item.Bounds
}

// field focuses a text field by its name and types into it.
func (h *portalHarness) typeInto(role ui.AccessRole, name, text string) {
	h.t.Helper()
	h.clickRole(role, name)
	h.view.Frame()
	h.view.Key(ui.Cmd, ui.KeyA)
	h.view.Type(text)
	h.view.Frame()
}

func (h *portalHarness) saveNow(clock *testClock, tab *manuscriptTab) {
	h.t.Helper()
	clock.advance(time.Second)
	h.view.Frame()
	if !tab.save.autosaving {
		h.t.Fatalf("no autosave (dirty %v, error %q)", tab.editor.Dirty(), tab.saveError)
	}
	for tab.save.autosaving {
		h.pump()
	}
}

func TestPropertiesPanel(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, mode, fx)
			root := filepath.Join(fx.base, "recovery")
			clock := enableAutosave(h, root)
			tab := h.app.active
			h.view.Frame()
			h.openAuxPanel("プロパティ")

			// Default frame: Tauri's fifth auxiliary panel, (-1, 120) 340 × 460,
			// fitted into the panel layer.
			box := h.panelBox("プロパティ")
			if box.W != 340 || box.X+box.W != float32(mode.width)-16 {
				t.Fatalf("frame %+v", box)
			}
			h.find("1件")
			h.find("灯台")
			h.find("7")
			h.auxCapture("properties")

			// A body edit first: the property edit must not disturb its undo.
			h.typeAtEnd(tab, "追記")
			h.app.selectTab(tab)
			h.view.Frame()

			// "+" in the header adds a row; Enter takes the name.
			h.clickRole(ui.RoleButton, "プロパティを追加")
			h.view.Frame()
			h.view.Type("status")
			h.view.Key(0, ui.KeyEnter)
			h.view.Frame()
			h.view.Frame()
			// The caret is in the new row's value, as Tauri's setFocusKey.
			if item, ok := h.view.AccessByRole(ui.RoleTextField, "status"); !ok || !item.Focused {
				t.Fatalf("value not focused after adding: %+v", item)
			}
			// Under 420 DIP the value goes below its name, across the name and
			// remove columns: 286 DIP in a 340 DIP panel, as Tauri measured.
			if item, _ := h.view.AccessByRole(ui.RoleTextField, "status"); item.Bounds.W < 284 || item.Bounds.W > 288 {
				t.Fatalf("value width %v", item.Bounds.W)
			}
			metadata, _ := tab.file.Metadata()
			if metadata != "unknown: [灯台, 7]\r\nstatus:" {
				t.Fatalf("after add %q", metadata)
			}
			h.find("2件")
			if !tab.editor.Dirty() {
				t.Fatal("a property edit leaves the tab saved")
			}
			// The recovery record already holds the new front matter.
			h.app.recovery.flush()
			dirs := recoveryDirs(t, root)
			if len(dirs) != 1 {
				t.Fatalf("recovery %v", dirs)
			}
			data, _ := os.ReadFile(filepath.Join(root, dirs[0], "recovery.json"))
			var record recoveryRecord
			_ = json.Unmarshal(data, &record)
			wantText := "\ufeff---\r\nunknown: [灯台, 7]\r\nstatus:\r\n---\r\n# 海辺の記録\r\nHarbor の朝。\r\n追記"
			if record.Content != wantText {
				t.Fatalf("recovery %q", record.Content)
			}

			// The value: a text, written on Enter.
			h.typeInto(ui.RoleTextField, "status", "下書き")
			h.view.Key(0, ui.KeyEnter)
			h.view.Frame()
			if metadata, _ = tab.file.Metadata(); metadata != "unknown: [灯台, 7]\r\nstatus: 下書き" {
				t.Fatalf("after value %q", metadata)
			}
			h.saveNow(clock, tab)
			want := "\ufeff---\r\nunknown: [灯台, 7]\r\nstatus: 下書き\r\n---\r\n# 海辺の記録\r\nHarbor の朝。\r\n追記"
			if got, _ := os.ReadFile(fx.first); string(got) != want || tab.editor.Dirty() {
				t.Fatalf("saved %q (dirty %v)", got, tab.editor.Dirty())
			}

			// Undo in the body takes back the body only.
			tab.editor.Focus()
			h.view.Frame()
			h.view.Key(ui.Cmd, ui.KeyZ)
			h.view.Frame()
			if !strings.HasSuffix(tab.editor.Text().String(), "Harbor の朝。\n") {
				t.Fatalf("body after undo %q", tab.editor.Text().String())
			}
			if metadata, _ = tab.file.Metadata(); metadata != "unknown: [灯台, 7]\r\nstatus: 下書き" || !tab.editor.Dirty() {
				t.Fatalf("front matter after body undo %q (dirty %v)", metadata, tab.editor.Dirty())
			}
			h.view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			h.view.Frame()
			if tab.editor.Dirty() {
				t.Fatal("redo to the saved text stays unsaved")
			}

			// Undo of a property: the front matter goes back, the body stays.
			h.app.undoProperties(tab, false)
			if metadata, _ = tab.file.Metadata(); metadata != "unknown: [灯台, 7]\r\nstatus:" || !strings.HasSuffix(tab.editor.Text().String(), "追記") {
				t.Fatalf("property undo %q", metadata)
			}
			h.app.undoProperties(tab, true)
			if metadata, _ = tab.file.Metadata(); metadata != "unknown: [灯台, 7]\r\nstatus: 下書き" {
				t.Fatalf("property redo %q", metadata)
			}
			h.view.Frame()

			// A list item removed: the list is written in block style.
			h.click("7を削除")
			h.view.Frame()
			if metadata, _ = tab.file.Metadata(); metadata != "unknown:\r\n  - 灯台\r\nstatus: 下書き" {
				t.Fatalf("after chip %q", metadata)
			}

			// Changing a type that would lose the value asks first, and the
			// type is remembered in library.json with its other fields.
			h.clickRole(ui.RoleButton, "テキスト")
			h.view.Frame()
			h.clickRole(ui.RoleMenuItemRadio, "チェックボックス")
			h.view.Frame()
			h.find("値を消してチェックボックスにする")
			h.click("値を消してチェックボックスにする")
			h.view.Frame()
			if metadata, _ = tab.file.Metadata(); metadata != "unknown:\r\n  - 灯台\r\nstatus: false" {
				t.Fatalf("after type %q", metadata)
			}
			library, _ := os.ReadFile(filepath.Join(fx.library, ".then", "library.json"))
			if got := topLevelKeys(t, library); !reflect.DeepEqual(got, []string{"schemaVersion", "id", "name", "projectOrder", "propertyTypes"}) ||
				!strings.Contains(string(library), `"status": "checkbox"`) {
				t.Fatalf("library.json %s", library)
			}

			// The YAML view: an invalid draft is shown and never written.
			h.click("YAMLで編集")
			h.view.Frame()
			h.typeInto(ui.RoleTextField, "プロパティのYAML", "a: [")
			h.find("1行目")
			h.find("字下げか書き方が正しくありません")
			h.auxCapture("yaml")
			if metadata, _ = tab.file.Metadata(); metadata != "unknown:\r\n  - 灯台\r\nstatus: false" {
				t.Fatalf("invalid YAML was written: %q", metadata)
			}
			h.view.Type("x]")
			h.view.Frame()
			if metadata, _ = tab.file.Metadata(); metadata != "a: [x]" {
				t.Fatalf("valid YAML %q", metadata)
			}
			h.click("YAMLで編集")
			h.view.Frame()

			// Clearing every property asks, then leaves the BOM and the body.
			h.click("プロパティをすべて削除")
			h.view.Frame()
			h.find("プロパティをすべて削除しますか？")
			h.clickRole(ui.RoleButton, "削除")
			h.view.Frame()
			h.saveNow(clock, tab)
			if got, _ := os.ReadFile(fx.first); string(got) != "\ufeff# 海辺の記録\r\nHarbor の朝。\r\n追記" {
				t.Fatalf("cleared %q", got)
			}
			h.find("空")

			// Escape gives the focus back to the body; the panel stays.
			h.clickRole(ui.RoleButton, "プロパティを追加")
			h.view.Frame()
			h.view.Key(0, ui.KeyEscape)
			h.view.Frame()
			h.view.Key(0, ui.KeyEscape)
			h.view.Frame()
			if h.app.panels.properties.status != panelOpen {
				t.Fatal("Escape closed the properties panel")
			}
		})
	}
}

func TestScenePanel(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, mode, fx)
			clock := enableAutosave(h, "")
			tab := h.app.active
			h.view.Frame()
			h.openAuxPanel("この場面")
			box := h.panelBox("この場面")
			if box.W != 340 || box.X+box.W != float32(mode.width)-16 {
				t.Fatalf("frame %+v", box)
			}
			h.find("概要")
			h.find("進捗")
			if item, ok := h.view.AccessByRole(ui.RoleRadio, "未着手"); !ok || !item.Checked {
				t.Fatalf("未着手 %+v", item)
			}
			h.auxCapture("scene")

			// Progress goes into project.json, other fields kept.
			h.clickRole(ui.RoleRadio, "執筆中")
			h.view.Frame()
			config, _ := os.ReadFile(filepath.Join(fx.work, ".then", "project.json"))
			var project struct {
				Revision     int
				QaUnknown    map[string]bool
				FileProgress map[string]struct {
					Status    string
					UpdatedAt int64
				}
			}
			if err := json.Unmarshal(config, &project); err != nil || project.Revision != 1 || !project.QaUnknown["keep"] ||
				project.FileProgress["海辺の記録.md"].Status != "writing" || project.FileProgress["海辺の記録.md"].UpdatedAt != portalNow.UnixMilli() {
				t.Fatalf("project.json %s", config)
			}
			if item, ok := h.view.AccessByRole(ui.RoleRadio, "執筆中"); !ok || !item.Checked {
				t.Fatalf("執筆中 %+v", item)
			}
			if h.app.treeData != nil && h.app.treeData.status["海辺の記録.md"] != "writing" {
				t.Fatalf("tree status %v", h.app.treeData.status)
			}

			// The synopsis goes into the front matter on Enter.
			h.typeInto(ui.RoleTextField, "概要", "港の朝")
			h.view.Key(0, ui.KeyEnter)
			h.view.Frame()
			if metadata, _ := tab.file.Metadata(); metadata != "unknown: [灯台, 7]\r\nsynopsis: 港の朝" {
				t.Fatalf("synopsis %q", metadata)
			}
			h.saveNow(clock, tab)
			want := "\ufeff---\r\nunknown: [灯台, 7]\r\nsynopsis: 港の朝\r\n---\r\n# 海辺の記録\r\nHarbor の朝。\r\n"
			if got, _ := os.ReadFile(fx.first); string(got) != want {
				t.Fatalf("saved %q", got)
			}

			// In a split, the pane follows the active side.
			second := h.open(fx.third)
			h.view.Frame()
			h.find("未着手")
			if item, ok := h.view.AccessByRole(ui.RoleRadio, "未着手"); !ok || !item.Checked {
				t.Fatalf("second file 未着手 %+v", item)
			}
			_ = second

			// An untitled tab has no progress.
			h.app.addTab("", document.File{})
			h.view.Frame()
			h.missing("進捗")
			h.find("概要")
			h.app.closeTab(h.app.active)
			h.view.Frame()

			// Back in front after another device changed project.json: the
			// progress is read again.
			h.app.selectTab(tab)
			h.view.Frame()
			raw, _ := os.ReadFile(filepath.Join(fx.work, ".then", "project.json"))
			changed := strings.Replace(strings.Replace(string(raw), `"writing"`, `"done"`, 1), `"revision": 1`, `"revision": 2`, 1)
			if err := os.WriteFile(filepath.Join(fx.work, ".then", "project.json"), []byte(changed), 0o644); err != nil {
				t.Fatal(err)
			}
			h.view.SetWindowActive(false)
			h.view.SetWindowActive(true)
			h.view.Frame()
			if h.app.toast != "同期されたプロジェクト状態を再読込しました" {
				t.Fatalf("toast %q", h.app.toast)
			}
			if item, ok := h.view.AccessByRole(ui.RoleRadio, "完了"); !ok || !item.Checked {
				t.Fatalf("完了 %+v", item)
			}
			// Nothing changed: no message.
			h.app.toast = ""
			h.view.SetWindowActive(false)
			h.view.SetWindowActive(true)
			h.view.Frame()
			if h.app.toast != "" {
				t.Fatalf("toast without a change %q", h.app.toast)
			}
			// A sync that went backwards stops the writes.
			rolled := strings.Replace(changed, `"revision": 2`, `"revision": 1`, 1)
			_ = os.WriteFile(filepath.Join(fx.work, ".then", "project.json"), []byte(rolled), 0o644)
			h.view.SetWindowActive(false)
			h.view.SetWindowActive(true)
			h.view.Frame()
			if h.app.toast != "同期されたproject.jsonが、すでに確認した版より古くなっています。同期完了を待って再読込してください。" {
				t.Fatalf("rollback toast %q", h.app.toast)
			}
			h.clickRole(ui.RoleRadio, "推敲中")
			h.view.Frame()
			if h.app.toast != "同期・取得状態を確認して再読込するまで、プロジェクト状態の保存を停止します" {
				t.Fatalf("blocked toast %q", h.app.toast)
			}
			if got, _ := os.ReadFile(filepath.Join(fx.work, ".then", "project.json")); string(got) != rolled {
				t.Fatalf("written while blocked: %s", got)
			}
		})
	}
}

func TestAuxPanelLayoutRestore(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			data, _ := json.Marshal(map[string]any{"lastWorkspacePath": fx.work, "lastFilePath": fx.first,
				"recentWorkspaces": []workspaceRecord{fx.record()}, "settings": map[string]any{"skipStartupPortal": true},
				"floatingPanels": map[string]any{
					"entries": map[string]any{
						"properties":  map[string]any{"status": "open", "frame": map[string]any{"x": 40, "y": 30, "width": 300, "height": 280}},
						"scene":       map[string]any{"status": "minimized"},
						"connections": map[string]any{"status": "open", "frame": map[string]any{"x": -1, "y": 42, "width": 340, "height": 460}},
						"proof":       map[string]any{"status": "minimized"},
					},
					"order": []string{"proof", "connections", "scene", "properties"}, "restore": []string{"proof", "scene"}, "outline": "all"}})
			writeSessionState(t, fx, string(data))
			h := newSessionHarness(t, mode, fx)
			h.view.Frame()
			p := &h.app.panels
			if p.properties.status != panelOpen || p.scene.status != panelMinimized || !p.scene.restore || p.front() != &p.properties {
				t.Fatalf("restored %+v %+v", p.properties, p.scene)
			}
			if box := h.panelBox("プロパティ"); box.X != 40 || box.W != 300 {
				t.Fatalf("frame %+v", box)
			}
			h.find("この場面（最小化中）")
			h.find("つながり（表示中）")
			h.app.syncSession()
			raw := rawState(t, fx.statePath)
			panels := raw["floatingPanels"].(map[string]any)
			entries := panels["entries"].(map[string]any)
			if entries["connections"].(map[string]any)["status"] != "open" ||
				entries["proof"].(map[string]any)["status"] != "minimized" ||
				!reflect.DeepEqual(entries["properties"].(map[string]any)["frame"], map[string]any{"x": float64(40), "y": float64(30), "width": float64(300), "height": float64(280)}) ||
				!reflect.DeepEqual(panels["order"], []any{"proof", "connections", "scene", "properties"}) ||
				!reflect.DeepEqual(panels["restore"], []any{"proof", "scene"}) {
				t.Fatalf("saved panels %v", panels)
			}
		})
	}
}

func TestCheckpointPanelCountsSpaces(t *testing.T) {
	mode := portalModes[0]
	for _, countWhitespace := range []bool{true, false} {
		fx := newSessionFixture(t)
		h := startSessionWork(t, mode, fx)
		h.app.settings.countWhitespace = countWhitespace
		h.view.Frame()
		h.view.Key(ui.Cmd|ui.Shift, ui.KeyS)
		h.view.Frame()
		cp := h.app.checkpoints.list[0]
		if cp.TotalTextLength == cp.TotalVisibleTextLength {
			t.Fatal("the sample has no spaces")
		}
		want := cp.TotalVisibleTextLength
		if countWhitespace {
			want = cp.TotalTextLength
		}
		h.click(cp.Label + "のメニュー")
		h.view.Frame()
		wantRow := fmt.Sprintf("規模　%d 原稿 / %s字", cp.FileCount, formatCount(want))
		if !h.view.HasText(wantRow) {
			t.Fatalf("countWhitespace %v: missing %q in %q", countWhitespace, wantRow, h.view.Texts())
		}
	}
}

func TestPropertiesWithAutosaveAndRecovery(t *testing.T) {
	for _, mode := range portalModes[:1] {
		fx := newSessionFixture(t)
		h := startSessionWork(t, mode, fx)
		clock := enableAutosave(h, filepath.Join(fx.base, "recovery"))
		tab := h.app.active
		h.typeAtEnd(tab, "一")
		clock.advance(time.Second)
		h.view.Frame()
		if !tab.save.autosaving {
			t.Fatal("no autosave")
		}
		// The front matter changes while the body is being written.
		h.app.setTabMetadata(tab, "unknown: [灯台, 7]\r\nx: 1")
		h.pump()
		if metadata, _ := tab.file.Metadata(); metadata != "unknown: [灯台, 7]\r\nx: 1" || !tab.editor.Dirty() {
			t.Fatalf("after the save %q (dirty %v)", metadata, tab.editor.Dirty())
		}
		if got, _ := os.ReadFile(fx.first); !strings.Contains(string(got), "unknown: [灯台, 7]\r\n---") {
			t.Fatalf("first save %q", got)
		}
		h.saveNow(clock, tab)
		if got, _ := os.ReadFile(fx.first); !strings.Contains(string(got), "unknown: [灯台, 7]\r\nx: 1\r\n---") || tab.editor.Dirty() {
			t.Fatalf("second save %q", got)
		}

		// A recovered text brings its front matter back with the body.
		disk, _ := os.ReadFile(fx.first)
		recovered := strings.Replace(string(disk), "x: 1", "x: 2", 1) + "二"
		if !h.app.restoreRecovered(recoveryItem{path: fx.first, content: recovered, state: "completed"}) {
			t.Fatal("not restored")
		}
		h.view.Frame()
		if got := tab.file.Contents(tab.editor.Text().String()); got != recovered || !tab.editor.Dirty() {
			t.Fatalf("restored %q (dirty %v)", got, tab.editor.Dirty())
		}
		// The tab has unsaved edits: the text opens in a tab of its own,
		// front matter included.
		other := strings.Replace(string(disk), "x: 1", "x: 3", 1)
		h.app.restoreRecovered(recoveryItem{path: fx.first, content: other, state: "completed"})
		h.view.Frame()
		if metadata, _ := h.app.active.file.Metadata(); h.app.active == tab || metadata != "unknown: [灯台, 7]\r\nx: 3" {
			t.Fatalf("separate tab %q", metadata)
		}
	}
}

// TestQAPropertiesRoundTrip is the Go side of the Tauri trial
// (.tmp/aux/probe-aux.mjs): "write" adds a property to a manuscript as the
// pane does; "read" reports what Go reads from the file Tauri wrote.
func TestQAPropertiesRoundTrip(t *testing.T) {
	path, step, out := os.Getenv("THEN_AUX_QA_FILE"), os.Getenv("THEN_AUX_QA_STEP"), os.Getenv("THEN_AUX_QA_OUT")
	if path == "" {
		t.Skip("set THEN_AUX_QA_FILE")
	}
	body, file, err := document.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	metadata, _ := file.Metadata()
	switch step {
	case "write":
		next, err := properties.Add(metadata, "goKey", properties.Text, properties.TextValue("Goで追加"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.WithMetadata(body, next).SaveBody(path, body); err != nil {
			t.Fatal(err)
		}
	case "read":
		sheet := properties.Read(metadata, nil)
		kind, synopsis := properties.Synopsis(metadata)
		data, _ := json.Marshal(map[string]any{"metadata": metadata, "rows": sheet.Rows, "errors": sheet.Errors,
			"synopsisKind": kind, "synopsis": synopsis})
		if err := os.WriteFile(out, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSceneProgressRebaseAndLibraryJSON(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()
	h.openAuxPanel("この場面")
	// project.json moved on since the work opened (another device, or another
	// save): the mark goes on the newer version, with Tauri's notice.
	config := filepath.Join(fx.work, ".then", "project.json")
	raw, _ := os.ReadFile(config)
	_ = os.WriteFile(config, []byte(strings.Replace(string(raw), `"schemaVersion":1,`, `"schemaVersion":1,"revision":4,`, 1)), 0o644)
	h.clickRole(ui.RoleRadio, "推敲中")
	h.view.Frame()
	if h.app.toast != "同期された最新状態へ進捗変更を再適用しました" {
		t.Fatalf("toast %q", h.app.toast)
	}
	var project struct{ Revision int }
	data, _ := os.ReadFile(config)
	if json.Unmarshal(data, &project) != nil || project.Revision != 5 {
		t.Fatalf("project.json %s", data)
	}

	// library.json as Tauri writes it (serde_json::to_string_pretty).
	if _, err := document.SaveLibraryPropertyType(fx.work, "status", "checkbox"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(fx.library, ".then", "library.json"))
	want := "{\n  \"schemaVersion\": 1,\n  \"id\": \"session-qa\",\n  \"name\": \"試料ライブラリ\",\n  \"projectOrder\": [\n    \"海辺の試料作品\"\n  ],\n  \"propertyTypes\": {\n    \"status\": \"checkbox\"\n  }\n}"
	if string(got) != want {
		t.Fatalf("library.json %q", got)
	}
	if types, _ := document.LibraryPropertyTypes(fx.library); types["status"] != "checkbox" {
		t.Fatalf("types %v", types)
	}
	if _, err := document.SaveLibraryPropertyType(fx.work, "x", "rating"); err == nil {
		t.Fatal("an unknown type was saved")
	}
}
