package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestProjectReplaceComparison(t *testing.T) {
	for _, mode := range []struct {
		name, theme, body string
		width, height     int
		scale             float32
		horizontal        bool
	}{
		{"standard-vertical", "ライト", "縦書き本文", 960, 680, 1, false},
		{"standard-horizontal", "ライト", "横書き本文", 960, 680, 1, true},
		{"narrow-vertical", "ダーク", "縦書き本文", 540, 520, 1.25, false},
		{"narrow-horizontal", "ダーク", "横書き本文", 540, 520, 1.25, true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			root, originalBytes, nestedBytes := searchComparisonProject(t)
			primary := filepath.Join(root, "海辺の記録.md")
			nested := filepath.Join(root, "10-本文", "01-前半", "海辺の記録.md")
			chapter := filepath.Join(root, "10-本文", "02-岬.md")
			intro := filepath.Join(root, "00-序章.txt")
			material := filepath.Join(root, "資料", "取材.txt")
			body, file, err := document.Read(primary)
			if err != nil {
				t.Fatal(err)
			}
			updates := make(chan func(), 4)
			app := &application{settings: defaultWritingSettings(), theme: mode.theme,
				postFileResult: func(apply func()) { updates <- apply },
				showOpenDialog: func(mygo.OpenDialogOptions) ([]string, error) { return []string{root}, nil }}
			app.settings.family, app.settings.horizontal, app.settings.typewriter = "MS Mincho", mode.horizontal, false
			original := app.addTab(body, file)
			view := ui.NewTester(app.view, float32(mode.width), float32(mode.height))
			view.SetScale(mode.scale)
			view.UseScreenReader()
			click := func(label string) {
				t.Helper()
				if err := view.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			settle := func() {
				t.Helper()
				for app.projectSearch.running || app.busy && !app.replacement.confirming {
					select {
					case apply := <-updates:
						apply()
						view.Frame()
					case <-time.After(5 * time.Second):
						t.Fatal("no background update")
					}
				}
			}
			fill := func(label, value string) {
				t.Helper()
				click(label)
				view.Key(ui.Cmd, ui.KeyA)
				if value == "" {
					view.Key(0, ui.KeyBackspace)
				} else {
					view.Type(value)
				}
				settle()
			}
			check := func(label string, disabled bool) ui.AccessInfo {
				t.Helper()
				for _, item := range view.AccessAll() {
					if item.Name == label {
						if item.Disabled != disabled {
							t.Fatalf("%q disabled = %v, want %v", label, item.Disabled, disabled)
						}
						return item
					}
				}
				t.Fatalf("%q is missing", label)
				return ui.AccessInfo{}
			}
			checkDisk := func(path, want string) {
				t.Helper()
				data, err := os.ReadFile(path)
				if err != nil || string(data) != want {
					t.Fatalf("unexpected disk data for %s: %v\ngot %.330q\nwant %.330q", path, err, data, want)
				}
			}
			capture := func(state string) {
				t.Helper()
				if dir := os.Getenv("THEN_PROJECT_REPLACE_SCREENSHOTS"); dir != "" {
					view.MoveTo(ui.Point{X: 0, Y: 0})
					f, err := os.Create(filepath.Join(dir, "go-project-replace-"+mode.name+"-"+state+".png"))
					if err != nil {
						t.Fatal(err)
					}
					encodeErr := png.Encode(f, view.Image())
					if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
						t.Fatalf("capture: %v, close: %v", encodeErr, closeErr)
					}
				}
			}
			confirm := func(button, prompt string) {
				t.Helper()
				click(button)
				check("プロジェクト全体を置換", false)
				check(prompt, false)
			}
			launchPanel(t, view, outlinePanelTitle)
			click("フォルダーを開く")
			settle()
			launchPanel(t, view, searchPanelTitle)
			check("作品内のファイル", false)
			fill("検索語", "Harbor")
			click("作品")
			settle()
			click("置換を表示")
			fill("置換先", "Beacon")
			check("この作品 · 8件・5ファイル", false)
			field := check("置換先", false)
			action := check("5ファイル・8件を置換", false)
			capture("ready")
			confirm("5ファイル・8件を置換", "5ファイルの8件を置換します。")
			dialog := check("プロジェクト全体を置換", false)
			t.Logf("replacement field %v, action %v, dialog %v (DIP)", field.Bounds, action.Bounds, dialog.Bounds)
			capture("confirm")
			checkDisk(primary, originalBytes)
			click("キャンセル")
			if app.busy || app.replacement.plan != nil {
				t.Fatal("cancel left the replacement open")
			}
			checkDisk(primary, originalBytes)
			checkDisk(nested, nestedBytes)
			check("この作品 · 8件・5ファイル", false)
			confirm("5ファイル・8件を置換", "5ファイルの8件を置換します。")
			view.Key(0, ui.KeyEscape)
			if app.busy || app.replacement.plan != nil {
				t.Fatal("Escape left the replacement open")
			}
			checkDisk(primary, originalBytes)

			click("正規表現を使用")
			fill("検索語", "[")
			if app.projectSearch.outcome.err == nil {
				t.Fatal("invalid regex was accepted")
			}
			check("0ファイル・0件を置換", true)
			fill("検索語", "見つからない")
			check("プロジェクト内に一致がありません", false)
			check("0ファイル・0件を置換", true)

			click("大文字と小文字を区別")
			click("コメントを含む")
			fill("検索語", "(Har)(bor)")
			check("5ファイル・7件を置換", false)
			// Both tabs have edits which only the tab buffers contain.
			app.openPath(nested, nil)
			settle()
			second := app.active
			view.Key(ui.Cmd, ui.KeyEnd)
			view.Type("未保存Harbor")
			view.Key(ui.Ctrl, ui.KeyTab)
			view.Key(ui.Cmd, ui.KeyEnd)
			view.Type("現在Harbor")
			settle()
			if app.active != original || !original.editor.Dirty() || !second.editor.Dirty() {
				t.Fatal("the two draft buffers did not stay open and dirty")
			}
			before := body + "現在Harbor"
			fill("置換先", "$2$1")
			confirm("5ファイル・9件を置換", "5ファイルの9件を置換します。")
			checkDisk(primary, originalBytes)
			checkDisk(nested, nestedBytes)

			switch mode.name {
			case "narrow-vertical":
				// The open draft's file changed on disk, and a different
				// unopened manuscript was removed after the confirmation.
				const outside = "# 外部で保存\nHarbor\n"
				if err := os.WriteFile(nested, []byte(outside), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(material); err != nil {
					t.Fatal(err)
				}
				click("置換")
				settle()
				check("6件をプロジェクト全体で置換しました（3ファイル）。外部変更・削除で2ファイルをスキップ", false)
				click("作品置換の詳細")
				check("外部変更または削除でスキップ\n"+nested+"\n\n外部変更または削除でスキップ\n"+material, false)
				click("閉じる")
				checkDisk(nested, outside)
				if _, err := os.Stat(material); !os.IsNotExist(err) {
					t.Fatalf("deleted manuscript was recreated: %v", err)
				}
				if second.editor.Text().String() != nestedBytes+"未保存Harbor" || !second.editor.Dirty() || second.saveError == "" {
					t.Fatal("conflicting tab lost its unsaved draft or conflict state")
				}
				check("この作品 · 2件・1ファイル", false)
			case "narrow-horizontal":
				// Deny replacement of the second manuscript while still
				// allowing reads, so the first save really reaches the disk.
				name, err := syscall.UTF16PtrFromString(chapter)
				if err != nil {
					t.Fatal(err)
				}
				handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
					nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = syscall.CloseHandle(handle) })
				click("置換")
				settle()
				check("置換の途中で失敗しました（1ファイル・4件は置換済み）", false)
				click("作品置換の詳細")
				if !strings.Contains(app.replacement.details, chapter) || !strings.Contains(app.replacement.details, "残り3ファイルは未処理") {
					t.Fatalf("missing partial failure details: %q", app.replacement.details)
				}
				click("閉じる")
				checkDisk(nested, nestedBytes)
				checkDisk(intro, "# 序章\nHarbor から出発する。\n")
				check("この作品 · 5件・4ファイル", false)
			default:
				click("置換")
				settle()
				check("9件をプロジェクト全体で置換しました（5ファイル）", false)
				check("この作品 · 0件・0ファイル", false)
				checkDisk(nested, strings.ReplaceAll(nestedBytes, "Harbor", "borHar")+"未保存borHar")
				checkDisk(intro, "# 序章\nborHar から出発する。\n")
				checkDisk(chapter, "# 岬\n🚢 harbor HARBOR\n// borHar memo\n")
				checkDisk(material, "# 取材\nborHar の資料。\n")
				if second.editor.Text().String() != strings.ReplaceAll(nestedBytes, "Harbor", "borHar")+"未保存borHar" ||
					second.editor.Dirty() || second.saveError != "" {
					t.Fatal("saved inactive draft was not applied")
				}
			}
			wantBody := strings.ReplaceAll(before, "Harbor", "borHar")
			header := strings.TrimSuffix(originalBytes, strings.ReplaceAll(body, "\n", "\r\n"))
			checkDisk(primary, header+strings.ReplaceAll(wantBody, "\n", "\r\n"))
			if app.active != original || len(app.tabs) != 2 || original.editor.Text().String() != wantBody ||
				original.editor.Dirty() || original.saveError != "" {
				t.Fatal("saved active manuscript or tab selection differed from the disk")
			}
			check("保存済み", false)
			checkDisk(filepath.Join(root, ".brew", "hidden.txt"), "対象外 Harbor")
			if mode.name != "standard-vertical" {
				return
			}
			click("文書")
			view.Key(ui.Cmd, ui.KeyF)
			check("ファイル内検索・置換", false)
			if !view.Focused("検索語") {
				t.Fatal("Ctrl+F did not focus the quick search")
			}
			view.Key(0, ui.KeyEscape)
			view.Key(ui.Cmd, ui.KeyZ)
			if original.editor.Text().String() != before || !original.editor.Dirty() {
				t.Fatal("Undo did not restore the unsaved active draft")
			}
			view.Key(ui.Cmd|ui.Shift, ui.KeyZ)
			if original.editor.Text().String() != wantBody || original.editor.Dirty() {
				t.Fatal("Redo did not restore the saved version")
			}
			click("作品")
			fill("検索語", "(bor)(Har)")
			fill("置換先", "")
			confirm("5ファイル・9件を置換", "5ファイルの9件を置換します。")
			check("検索: (bor)(Har) / 置換: 空文字", false)
			click("置換")
			settle()
			check("この作品 · 0件・0ファイル", false)
			checkDisk(primary, header+strings.ReplaceAll(strings.ReplaceAll(wantBody, "borHar", ""), "\n", "\r\n"))
		})
	}
}
