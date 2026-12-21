package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/notation"
)

// Checkpoints, their screen, the outside-change and recovery checkpoints and
// the breadcrumb drag follow Then 6b8766b (App.tsx, CheckpointStudio.tsx,
// WorkspaceSidebar.tsx, checkpoint_store.rs, projectEntryActions.ts).

func (h *portalHarness) checkpointCapture(state string) {
	h.t.Helper()
	dir := os.Getenv("THEN_CHECKPOINT_SCREENSHOTS")
	if dir == "" || !map[string]bool{"standard-vertical/studio": true, "narrow-horizontal/studio": true,
		"standard-vertical/panel": true}[h.mode.name+"/"+state] {
		return
	}
	h.view.MoveTo(ui.Point{X: 0, Y: 0})
	h.view.Frame()
	f, err := os.Create(filepath.Join(dir, "go-checkpoint-"+state+"-"+h.mode.name+".png"))
	if err != nil {
		h.t.Fatal(err)
	}
	encodeErr := png.Encode(f, h.view.Image())
	if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
		h.t.Fatalf("capture: %v, close: %v", encodeErr, closeErr)
	}
}

func topLevelKeys(t *testing.T, data []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for dec.More() {
		token, _ := dec.Token()
		keys = append(keys, token.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

func storedCheckpointNames(t *testing.T, work string) []string {
	t.Helper()
	entries, _ := os.ReadDir(document.CheckpointDir(work))
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func (h *portalHarness) typeAtEnd(tab *manuscriptTab, text string) {
	h.t.Helper()
	h.app.selectTab(tab)
	h.view.Frame()
	end := tab.editor.Text().Len()
	tab.editor.SelectMatch(document.Match{Start: end, End: end})
	h.view.Frame()
	h.view.Type(text)
	h.view.Frame()
}

// revealStudio scrolls the checkpoint screen until label is in the window.
func (h *portalHarness) revealStudio(label string) {
	h.t.Helper()
	_, height := h.view.Image().Bounds().Dx(), float32(h.mode.height)
	for i := 0; i < 40; i++ {
		r := h.box(label)
		if r.Y >= 60 && r.Y+r.H <= height-40 {
			return
		}
		dy := float32(80)
		if r.Y < 60 {
			dy = -80
		}
		h.view.Scroll(ui.Point{X: float32(h.mode.width) / 2, Y: height / 2}, 0, dy)
		h.view.Frame()
	}
	h.t.Fatalf("%q stays outside the window", label)
}

func TestCheckpointCreateCompareRestore(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, mode, fx)
			clock := &testClock{now: portalNow, app: h.app}
			h.app.clock = clock.get
			original, _ := os.ReadFile(fx.first)
			h.view.Frame()
			h.find("保存点なし")

			// Ctrl/⌘+Shift+S makes a checkpoint named by the date and time.
			h.view.Key(ui.Cmd|ui.Shift, ui.KeyS)
			h.view.Frame()
			if h.app.toast != "保存点「2026/11/28 18:00」を作りました" || h.app.toastAction == nil || h.app.toastAction.label != "見る" {
				t.Fatalf("toast %q %+v", h.app.toast, h.app.toastAction)
			}
			names := storedCheckpointNames(t, fx.work)
			if len(names) != 1 || !strings.HasPrefix(names[0], "snapshot-") || !strings.HasSuffix(names[0], ".json") {
				t.Fatalf("checkpoint files %v", names)
			}
			raw, _ := os.ReadFile(filepath.Join(document.CheckpointDir(fx.work), names[0]))
			wantKeys := []string{"schemaVersion", "revision", "id", "createdAt", "reason", "label", "memo", "parentIds",
				"projectTree", "files", "fileCount", "totalTextLength", "totalVisibleTextLength"}
			if got := topLevelKeys(t, raw); !reflect.DeepEqual(got, wantKeys) || !bytes.HasPrefix(raw, []byte("{\n  \"schemaVersion\": 1,\n  \"revision\": 1,")) ||
				bytes.Contains(raw, []byte(fx.work)) || bytes.Contains(raw, []byte("workspacePath")) || bytes.Contains(raw, []byte("\\u003c")) {
				t.Fatalf("stored checkpoint keys %v:\n%s", got, raw[:min(len(raw), 300)])
			}
			list := h.app.checkpoints.list
			if len(list) != 1 || list[0].Label != "2026/11/28 18:00" || list[0].Reason != "manual" || list[0].TreeName != "海辺の試料作品" ||
				list[0].CreatedAt != portalNow.UnixMilli() || len(list[0].ParentIDs) != 0 {
				t.Fatalf("list %+v", list)
			}
			var paths []string
			for _, f := range list[0].Files {
				paths = append(paths, f.Path)
			}
			if want := []string{"海辺の記録.md", "10-本文/02-岬.md", "10-本文/03-港.md", "20-空き/04-灯台.txt", "資料/メモ.txt"}; !reflect.DeepEqual(paths, want) {
				t.Fatalf("files %q, want %q", paths, want)
			}
			first := list[0].Files[0]
			m := notation.Metrics("# 海辺の記録\nHarbor の朝。\n")
			if first.Text != "# 海辺の記録\nHarbor の朝。\n" || first.TextHash != m.TextHash || first.SemanticHash != m.SemanticHash ||
				first.LineCount != 3 || first.TextLength != m.TextLength || first.VisibleTextLength != m.VisibleTextLength || first.OutlineCount != 1 {
				t.Fatalf("first file %+v (want %+v)", first, m)
			}
			if tree := list[0].Tree; len(tree) < 2 || tree[0].Path != "海辺の記録.md" || tree[1].Path != "10-本文" || tree[1].Kind != "folder" ||
				len(tree[1].Children) != 2 || tree[1].Children[0].Path != "10-本文/02-岬.md" {
				t.Fatalf("tree %+v", list[0].Tree)
			}

			// 「見る」 opens the screen on that checkpoint, compared with the work.
			h.click("見る")
			if h.app.checkpoints.studio == nil {
				t.Fatal("the checkpoint screen did not open")
			}
			h.find("本文へ戻る")
			h.find("変更はありません")
			h.find("比較先と同じ内容です。戻しても何も変わりません。")
			h.find("現在のプロジェクト")
			h.missing("開いている文書はありません")
			h.click("本文へ戻る")
			if h.app.checkpoints.studio != nil {
				t.Fatal("still on the checkpoint screen")
			}

			// An edit: the status bar shows the difference from the last checkpoint.
			tab := h.app.active
			h.typeAtEnd(tab, "追記")
			clock.advance(2 * time.Minute)
			h.view.Frame()
			label, _, _ := h.app.checkpointStatusLabel()
			if label != "保存点 2分前 · +2字" {
				t.Fatalf("status %q", label)
			}
			h.click(label)
			if h.app.checkpoints.studio == nil {
				t.Fatal("the status bar did not open the screen")
			}
			h.find("1ファイルの本文が変わっています")
			h.find("この保存点（11月28日 18:00） → 現在のプロジェクト")
			h.find("海辺の記録.md")
			h.find("このファイルだけ戻す")
			h.checkpointCapture("studio")
			h.revealStudio("左右に並べる")
			h.click("左右に並べる")
			h.find("この保存点（11月28日 18:00）")
			h.revealStudio("変わった所だけ")
			h.click("変わった所だけ")

			// One file back: a shelter first, then the file with its BOM, front matter and CRLF.
			h.revealStudio("このファイルだけ戻す")
			h.click("このファイルだけ戻す")
			if s := h.app.checkpoints.studio; s.confirm == nil || s.confirm.scope != "file" {
				t.Fatalf("no file question: %+v", s.confirm)
			}
			h.find("「海辺の記録.md」だけ戻す")
			h.click("戻す")
			if got, _ := os.ReadFile(fx.first); !bytes.Equal(got, original) {
				t.Fatalf("restored bytes %q, want %q", got, original)
			}
			if tab.editor.Dirty() || tab.editor.Text().String() != "# 海辺の記録\nHarbor の朝。\n" {
				t.Fatalf("tab after restore %q dirty %v", tab.editor.Text().String(), tab.editor.Dirty())
			}
			h.find("「海辺の記録.md」を戻しました。直前の状態は「復元前の退避」として保存してあります。")
			list = h.app.checkpoints.list
			if len(list) != 2 || list[0].Reason != "auto-before-restore" || list[0].Label != "復元前の退避" ||
				!slices.Equal(list[0].ParentIDs, []string{list[1].ID}) || !strings.Contains(list[0].Files[0].Text, "追記") {
				t.Fatalf("after the file restore %+v", list)
			}
			h.find("変更はありません")

			// The folder order: changed in the work, then only the order back.
			h.click("本文へ戻る")
			h.app.moveEntry(treeDrag{path: fx.third}, treeDrop{target: fx.second, position: "before"})
			clock.advance(time.Minute)
			h.app.openCheckpointStudio(list[1].ID)
			h.view.Frame()
			h.find("フォルダーの並び順が変わっています")
			h.find("02-岬.md → 03-港.md")
			h.revealStudio("並び順だけ戻す")
			h.click("並び順だけ戻す")
			h.click("戻す")
			config, _ := os.ReadFile(filepath.Join(fx.work, ".then", "project.json"))
			if !strings.Contains(string(config), `"10-本文":["02-岬.md","03-港.md"]`) && !strings.Contains(string(config), `"10-本文": [`) ||
				!strings.Contains(string(config), "qaUnknown") {
				t.Fatalf("project.json %s", config)
			}
			if got := h.app.project.Entries[1].Children; got[0].Name != "02-岬.md" {
				t.Fatalf("order not restored: %v", got)
			}
			h.find("フォルダーの並び順を戻しました。直前の状態は「復元前の退避」として保存してあります。")

			// The whole work back: a file added since goes to the trash.
			h.click("本文へ戻る")
			added := filepath.Join(fx.work, "10-本文", "05-追加.md")
			if err := os.WriteFile(added, []byte("加えた原稿\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			h.app.refreshProject()
			h.app.openCheckpointStudio(list[1].ID)
			h.view.Frame()
			h.revealStudio("この時点に戻す")
			h.click("この時点に戻す")
			h.find("「2026/11/28 18:00」の時点に戻す")
			h.find("5ファイルの本文と、フォルダーの並び順を 11月28日 18:00 の状態に戻します。保存点のあとで加わった1ファイルはごみ箱へ移します。")
			h.click("戻す")
			if _, err := os.Stat(added); !os.IsNotExist(err) {
				t.Fatal("the added file is still there")
			}
			h.find("「2026/11/28 18:00」の時点に戻しました。直前の状態は「復元前の退避」として保存してあります。")
			if n := len(h.app.checkpoints.list); n != 4 {
				t.Fatalf("checkpoints after three restores: %d", n)
			}
			h.click("本文へ戻る")

			// The files panel's section, the details and the delete.
			h.app.panels.showHeadings = false
			h.app.openPanel(&h.app.panels.outline)
			h.view.Frame()
			h.find("チェックポイント")
			h.find("2026/11/28 18:00")
			h.find("チェックポイント画面で見る")
			h.find("復元前の退避")
			h.checkpointCapture("panel")
			manual := h.app.checkpoints.list[len(h.app.checkpoints.list)-1]
			path := filepath.Join(document.CheckpointDir(fx.work), manual.ID+".json")
			data, _ := os.ReadFile(path)
			// A field this version does not know survives the rename.
			data = bytes.Replace(data, []byte(`"schemaVersion": 1,`), []byte(`"schemaVersion": 1,`+"\n"+`  "qaFuture": {"keep": [1, "二"]},`), 1)
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			// Read again as when the work opens, so the change is not a sync conflict.
			h.app.openCheckpoints()
			h.app.openCheckpointStudio(manual.ID)
			h.view.Frame()
			h.app.askCheckpointDetails(h.app.checkpoints.list[len(h.app.checkpoints.list)-1])
			h.view.Frame()
			h.find("名前とメモを編集")
			h.app.checkpoints.edit.label, h.app.checkpoints.edit.memo = "第一稿", "港の場面の前"
			h.click("変更")
			if h.app.toast != "チェックポイントの名前とメモを変更しました" {
				t.Fatalf("toast %q", h.app.toast)
			}
			data, _ = os.ReadFile(path)
			var stored map[string]any
			_ = json.Unmarshal(data, &stored)
			if stored["label"] != "第一稿" || stored["memo"] != "港の場面の前" || stored["revision"] != float64(2) || stored["qaFuture"] == nil {
				t.Fatalf("renamed %s", data)
			}
			if _, err := os.Stat(path + ".bak"); err != nil {
				t.Fatal("no backup of the previous revision")
			}
			// Changed elsewhere at the same revision: the screen stops writing.
			other := bytes.Replace(data, []byte(`"memo": "港の場面の前"`), []byte(`"memo": "別端末"`), 1)
			if err := os.WriteFile(path, other, 0o600); err != nil {
				t.Fatal(err)
			}
			h.app.openCheckpointStudio(manual.ID)
			if h.app.toast != "チェックポイント「第一稿」に同じrevisionの異なる内容が見つかりました。競合コピーを確認してください。" {
				t.Fatalf("conflict toast %q", h.app.toast)
			}
			h.app.quickCheckpoint()
			if h.app.toast != "同期・取得状態を確認して再読込するまで、プロジェクト状態の保存を停止します" {
				t.Fatalf("write during a conflict: %q", h.app.toast)
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			h.app.openCheckpointStudio(manual.ID)
			if h.app.checkpoints.conflict != "" {
				t.Fatalf("conflict kept: %q", h.app.checkpoints.conflict)
			}
			h.app.askDeleteCheckpoint(h.app.checkpoints.list[len(h.app.checkpoints.list)-1])
			h.view.Frame()
			h.find("「第一稿」を削除しますか？")
			h.find("削除したチェックポイントには戻れません。")
			h.click("削除")
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("the checkpoint is still there")
			}
			if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
				t.Fatal("its backup is still there")
			}
			h.app.askDeleteCheckpoint(h.app.checkpoints.list[0])
			if h.app.toast != "復元前の退避は自動管理のため削除できません" {
				t.Fatalf("shelter delete %q", h.app.toast)
			}
			h.click("本文へ戻る")
		})
	}
}

func TestCheckpointBeforeOutsideChoice(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, mode, fx)
			root := filepath.Join(fx.base, "recovery")
			clock := enableAutosave(h, root)
			tab := h.app.active
			conflict := func(typed, outside string) {
				t.Helper()
				if err := os.WriteFile(fx.first, []byte(sessionDraft+outside), 0o600); err != nil {
					t.Fatal(err)
				}
				h.typeAtEnd(tab, typed)
				clock.advance(time.Second)
				h.view.Frame()
				h.waitAutosave(tab)
				if !h.app.prompt.open || h.app.prompt.title != "ほかのアプリでファイルが変更されました" {
					t.Fatalf("no conflict prompt: %+v", h.app.prompt)
				}
			}
			// Loading the file keeps the edited text in a checkpoint first.
			conflict("編集", "外部\r\n")
			h.click("ファイルの内容を読み込む")
			if h.app.toast != "「海辺の記録.md」を読み込みました" {
				t.Fatalf("toast %q", h.app.toast)
			}
			list, _, _ := document.LoadCheckpoints(fx.work)
			if len(list) != 1 || list[0].Label != "海辺の記録.md 2026/11/28 18:00" || list[0].Files[0].Text != "# 海辺の記録\nHarbor の朝。\n編集" ||
				list[0].Files[0].OutlineCount != 1 {
				t.Fatalf("checkpoint before loading %+v", list)
			}
			// Overwriting keeps the file's text in a checkpoint first.
			clock.advance(time.Minute)
			conflict("上書", "外部二\r\n")
			h.click("この内容で上書きする")
			h.view.Frame()
			h.waitAutosave(tab)
			if got, _ := os.ReadFile(fx.first); !strings.HasSuffix(string(got), "外部\r\n上書") {
				t.Fatalf("overwritten %q", got)
			}
			list, _, _ = document.LoadCheckpoints(fx.work)
			if len(list) != 2 || list[0].Label != "海辺の記録.md 2026/11/28 18:01" || list[0].Files[0].Text != "# 海辺の記録\nHarbor の朝。\n外部二\n" {
				t.Fatalf("checkpoint before overwriting %+v", list)
			}
			// A checkpoint that cannot be written stops the choice.
			clock.advance(time.Minute)
			conflict("止", "外部三\r\n")
			h.app.checkpoints.conflict = "QA の食い違い"
			h.click("ファイルの内容を読み込む")
			if h.app.toast != "チェックポイントに保存できなかったため、読み込みませんでした" || !strings.HasSuffix(tab.editor.Text().String(), "止") {
				t.Fatalf("refused load: %q %q", h.app.toast, tab.editor.Text().String())
			}
			h.app.checkpoints.conflict = ""
			h.app.closeRecovery()
		})
	}
}

func TestBreadcrumbDragReorders(t *testing.T) {
	for _, mode := range portalModes {
		t.Run(mode.name, func(t *testing.T) {
			fx := newSessionFixture(t)
			h := startSessionWork(t, mode, fx)
			h.open(fx.third)
			h.view.Frame()
			crumb, ok := h.view.AccessByRole(ui.RoleButton, "10-本文 の項目")
			if strings.HasPrefix(mode.name, "narrow") {
				// Below 480 DIPs both versions fold the folder crumbs into 「…」.
				if ok && crumb.Bounds.W > 0 {
					t.Fatal("the folder crumb is shown in the narrow window")
				}
				return
			}
			if !ok {
				t.Fatal("no folder crumb")
			}
			h.view.ClickAt(ui.Point{X: crumb.Bounds.X + crumb.Bounds.W/2, Y: crumb.Bounds.Y + crumb.Bounds.H/2})
			h.view.Frame()
			row := func(name string) ui.Rect {
				t.Helper()
				path := filepath.Join(fx.work, "10-本文", name)
				for _, item := range h.view.AccessAll() {
					if item.Name == name && item.Description == path && item.Role != ui.RoleTreeItem {
						return item.Bounds
					}
				}
				t.Fatalf("no row %q", name)
				return ui.Rect{}
			}
			drag := func(from, to string, part float32) {
				a, b := row(from), row(to)
				x0, y0 := a.X+a.W/4, a.Y+a.H/2
				x1, y1 := b.X+b.W/4, b.Y+b.H*part
				h.view.Press(ui.Point{X: x0, Y: y0}, 0)
				if from == to {
					// Away and back, so the press is a drag and not a click.
					h.view.MoveTo(ui.Point{X: x0, Y: y0 + 30})
					h.view.Frame()
				}
				for i := 1; i <= 8; i++ {
					h.view.MoveTo(ui.Point{X: x0 + (x1-x0)*float32(i)/8, Y: y0 + (y1-y0)*float32(i)/8})
					h.view.Frame()
				}
				h.view.Release(ui.Point{X: x1, Y: y1})
				h.view.Frame()
			}
			// Onto its own row: nothing.
			drag("03-港.md", "03-港.md", .5)
			if h.app.toast != "" {
				t.Fatalf("toast %q", h.app.toast)
			}
			drag("03-港.md", "02-岬.md", .25)
			if h.app.toast != "並び順を保存しました" {
				t.Fatalf("toast %q", h.app.toast)
			}
			names := func() []string {
				var out []string
				for _, e := range h.app.project.Entries[1].Children {
					out = append(out, e.Name)
				}
				return out
			}
			if got := names(); !reflect.DeepEqual(got, []string{"03-港.md", "02-岬.md"}) {
				t.Fatalf("order %v", got)
			}
			if !h.app.breadcrumb.open {
				t.Fatal("the list closed after the drop")
			}
			drag("03-港.md", "02-岬.md", .75)
			if got := names(); !reflect.DeepEqual(got, []string{"02-岬.md", "03-港.md"}) {
				t.Fatalf("order after the second drag %v", got)
			}
			config, _ := os.ReadFile(filepath.Join(fx.work, ".then", "project.json"))
			if !strings.Contains(string(config), "qaUnknown") {
				t.Fatalf("project.json lost a key: %s", config)
			}
		})
	}
}

// TestQACheckpointRoundTrip is the Go side of the Tauri trial
// (.tmp/checkpoint/probe-checkpoint.mjs). It runs only with
// THEN_CHECKPOINT_QA_WORK set to a work in a sample copy:
// THEN_CHECKPOINT_QA_STEP=make creates a checkpoint the way the app does;
// =rename renames the newest checkpoint Tauri made and writes the list it read
// to THEN_CHECKPOINT_QA_OUT.
func TestQACheckpointRoundTrip(t *testing.T) {
	work := os.Getenv("THEN_CHECKPOINT_QA_WORK")
	if work == "" {
		t.Skip("QA helper")
	}
	project, err := document.ReadProject(work)
	if err != nil {
		t.Fatal(err)
	}
	app := &application{settings: defaultWritingSettings(), clock: time.Now}
	app.setProject(project)
	switch os.Getenv("THEN_CHECKPOINT_QA_STEP") {
	case "make":
		if id := app.createCheckpoint("Go で作成", "Go のメモ"); id == "" {
			t.Fatalf("not created: %s", app.status)
		}
	case "rename":
		var tauri *document.Checkpoint
		for i, cp := range app.checkpoints.list {
			if strings.HasPrefix(cp.ID, "snapshot-") && cp.Label != "Go で作成" {
				tauri = &app.checkpoints.list[i]
				break
			}
		}
		if tauri == nil {
			t.Fatal("no checkpoint from Tauri")
		}
		data, _ := json.MarshalIndent(app.checkpoints.list, "", " ")
		if err := os.WriteFile(os.Getenv("THEN_CHECKPOINT_QA_OUT"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		app.askCheckpointDetails(*tauri)
		app.checkpoints.edit.label, app.checkpoints.edit.memo = tauri.Label+"（Go で改名）", "Go で書いたメモ"
		app.saveCheckpointDetails()
		if app.toast != "チェックポイントの名前とメモを変更しました" {
			t.Fatalf("rename: %q %q", app.toast, app.status)
		}
	}
}

func TestCheckpointDockHeaderAndNoMeasurementMenus(t *testing.T) {
	fx := newSessionFixture(t)
	h := startSessionWork(t, portalModes[0], fx)
	h.app.quickCheckpoint()
	h.app.state.setSettingBool("showCheckpointSection", true)
	h.app.state.setSettingBool("checkpointSectionCollapsed", false)
	h.app.panels.showHeadings = false
	h.app.openPanel(&h.app.panels.outline)
	h.view.Frame()
	h.view.Frame()

	pngDir := filepath.Join(".tmp", "checkpoint-dock-fix-20261201")
	_ = os.MkdirAll(pngDir, 0o755)
	savePNG := func(name string) {
		h.view.MoveTo(ui.Point{X: 0, Y: 0})
		h.view.Frame()
		f, err := os.Create(filepath.Join(pngDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, h.view.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}

	// Capture expanded checkpoint dock.
	savePNG("checkpoint-dock-expanded.png")

	// Collapse checkpoint dock and capture.
	h.click("チェックポイント")
	h.view.Frame()
	savePNG("checkpoint-dock-collapsed.png")

	// Open file menu and verify measurement-only items are removed.
	h.click("ファイルメニュー")
	h.view.Frame()
	if _, ok := h.view.Find("性能試料を開く"); ok {
		t.Fatal("性能試料を開く should be removed from file menu")
	}
	if _, ok := h.view.Find("計測"); ok {
		t.Fatal("計測 should be removed from file menu")
	}
	savePNG("file-menu-no-measure.png")
}
