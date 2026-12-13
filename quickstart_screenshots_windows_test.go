//go:build windows

package main

import (
	"golang.org/x/image/draw"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func saveQuickstartShot(t *testing.T, v *ui.Tester, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, v.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateQuickstartScreenshots(t *testing.T) {
	shotDir := os.Getenv("THEN_QUICKSTART_SHOTS")
	if shotDir == "" {
		t.Skip("set THEN_QUICKSTART_SHOTS to generate quickstart screenshots")
	}

	base := t.TempDir()
	lib := filepath.Join(base, "わたしの作品集")
	work := filepath.Join(lib, "銀河鉄道の夜")
	work2 := filepath.Join(lib, "注文の多い料理店")
	work3 := filepath.Join(lib, "羅生門")
	statePath := filepath.Join(base, "state", "app-state.json")

	ch1 := `---
title: 一、午後の授業
synopsis: 教室で先生が星座の図を指し示しながら、天の川の正体と銀河の構造について語る。
tags: [教室, 銀河]
---
# 一、午後の授業

「ではみなさんは、そういうふうに川だと云われたり、乳の流れたあとだと云われたりしていたこのぼんやりと白いものがほんとうは何かご承知ですか。」

　先生は、黒板に｜吊《つる》した大きな黒い星座の図の、上から下へ白くけぶった｜銀河帯《ぎんがたい》のようなところを指さしながら、みんなに問いをかけました。

　カムパネルラが手をあげました。それから四五人手をあげました。ジョバンニも手をあげようとして、急いでそのままやめました。たしかにあれがみんな星だと、いつか雑誌で読んだのでしたが、このごろはジョバンニはまるで毎日教室でもねむく、本を読むひまも読む本もないので、なんだかどんなこともよくわからないという気持ちがするのでした。

　けれども先生は早くもそれを見附けたのでした。

「ジョバンニさん。あなたはわかっているのでしょう。」

　ジョバンニは勢いよく立ちあがりましたが、立って見るともうはっきりとそれを答えることができないのでした。ザネリが前の席からふりかえって、ジョバンニを見てくすっとわらいました。ジョバンニはもうどぎまぎしてまっ赤になってしまいました。

## 銀河の模型

　先生はまた云いました。

「ですからもしもこの天の川がほんとうに川だと考えるなら、その一つ一つの小さな星はみんなその川のそこの砂や砂利の粒にもあたるわけです。またこれを｜巨《おお》きな乳の流れと考えるならもっと天の川とよく似ています。つまりその星はみな、乳のなかにまるで細かにうかんでいる｜脂油《しゆ》の球にもあたるのです。そんなら何がその川の水にあたるかと云いますと、それは真空という光をある速さで伝えるもので、太陽や地球もやっぱりそのなかに浮んでいるのです。つまりは私どもも天の川の水のなかに｜棲《す》んでいるわけです。」

　先生は中にたくさん光る砂のつぶの入った大きな両面の｜凸《とつ》レンズを指しました。
`

	ch2 := `---
title: 二、活版所
synopsis: 学校の門を出たジョバンニは、星祭の支度でにぎわう町を抜け、活版所の仕事へ向かう。
tags: [町, 活版所]
---
# 二、活版所

　ジョバンニが学校の門を出るとき、同じ組の七八人は家へ帰らずカムパネルラをまん中にして校庭の隅の桜の木のところに集まっていました。それはこんやの星祭に青いあかりをこしらえて川へ流す｜烏瓜《からすうり》を取りに行く相談らしかったのです。

　けれどもジョバンニは手を大きく振ってどしどし学校の門を出て来ました。すると町の家々ではこんやの銀河の祭りにいちいの葉の玉をつるしたりひのきの枝にあかりをつけたりいろいろ仕度をしているのでした。
`

	ch3 := `---
title: 三、家
synopsis: 仕事を終えたジョバンニが裏町の小さな家へ帰り、病気の母とことばを交わす。
tags: [家, 母]
---
# 三、家

　ジョバンニが勢よく帰って来たのは、ある裏町の小さな家でした。その三つならんだ入口の一番左側には空箱に紫いろのケールやアスパラガスが植えてあって小さな二つの窓には日覆いが下りたままになっていました。

「お母さん。いま帰ったよ。工合悪くなかったの。」ジョバンニは靴をぬぎながら云いました。
`

	noteChar := `---
title: 登場人物メモ
---
# 登場人物

- **ジョバンニ**: 活版所で働きながら病気の母を支える少年。
- **カムパネルラ**: ジョバンニの同級生。静かでやさしい少年。
- **ザネリ**: 同級生。教室でジョバンニを見てくすっと笑う。
`

	canvasJSON := `{
  "then": {"name": "序盤の構成"},
  "nodes": [
    {"id": "n1", "type": "text", "x": 40, "y": 70, "width": 230, "height": 125, "text": "一、午後の授業\n\n黒板の星座の図と凸レンズ。\n天の川の正体をめぐる授業。"},
    {"id": "n2", "type": "text", "x": 340, "y": 70, "width": 230, "height": 125, "text": "二、活版所\n\n星祭の支度でにぎわう町。\nジョバンニは一人仕事へ向かう。"},
    {"id": "n3", "type": "text", "x": 640, "y": 70, "width": 230, "height": 125, "text": "三、家\n\n裏町の小さな家へ帰り、\n病気の母とことばを交わす。"},
    {"id": "n4", "type": "text", "x": 340, "y": 265, "width": 230, "height": 110, "color": "4", "text": "モチーフメモ：\n銀河帯・凸レンズ・烏瓜のあかり\n（星祭の夜へつながる）"},
    {"id": "g1", "type": "group", "x": 20, "y": 24, "width": 875, "height": 195, "label": "序章の流れ"}
  ],
  "edges": [
    {"id": "e1", "fromNode": "n1", "toNode": "n2", "fromSide": "right", "toSide": "left", "label": "放課後"},
    {"id": "e2", "fromNode": "n2", "toNode": "n3", "fromSide": "right", "toSide": "left", "label": "帰宅"},
    {"id": "e3", "fromNode": "n4", "toNode": "n2", "fromSide": "top", "toSide": "bottom", "label": "星祭"}
  ]
}`

	postsJSONL := `{"v":1,"id":"p1","at":"2026-12-06T09:15:00+09:00","work":{"id":"銀河鉄道の夜","name":"銀河鉄道の夜"},"body":"教室の黒い星座の図と、放課後の星祭のあかりを対比させたい。"}
{"v":1,"id":"p2","at":"2026-12-06T09:42:00+09:00","work":{"id":"銀河鉄道の夜","name":"銀河鉄道の夜"},"body":"難読語には青空文庫と同じ形式でルビを振っておく（銀河帯・烏瓜・脂油）。"}
`

	writePortalTree(t, lib, map[string]string{
		".then/library.json": `{"schemaVersion":1,"id":"qs-lib","name":"わたしの作品集","projectOrder":["銀河鉄道の夜","注文の多い料理店","羅生門"]}`,
		".then/posts.jsonl":  postsJSONL,
		"銀河鉄道の夜/.then/project.json": `{
  "schemaVersion": 1,
  "materialsFolder": "素材",
  "order": {
    ".": ["01-午後の授業.md", "02-活版所.md", "03-家.md", "素材"]
  },
  "fileProgress": {
    "01-午後の授業.md": {"status": "writing"},
    "02-活版所.md": {"status": "revising"},
    "03-家.md": {"status": "todo"}
  }
}`,
		"銀河鉄道の夜/01-午後の授業.md":              ch1,
		"銀河鉄道の夜/02-活版所.md":                ch2,
		"銀河鉄道の夜/03-家.md":                  ch3,
		"銀河鉄道の夜/素材/登場人物.md":               noteChar,
		"銀河鉄道の夜/.then/boards/plot.canvas": canvasJSON,
		"注文の多い料理店/.then/project.json":     `{"schemaVersion":1,"order":{".":["01-山奥の紳士.md"]}}`,
		"注文の多い料理店/01-山奥の紳士.md":            "# 注文の多い料理店\n\n　二人の若い紳士が、すっかりイギリスの兵隊のかたちをして、ぴかぴかする鉄砲をかついで、白熊のような犬を二｜疋《ひき》つれて、だいぶ山奥の、木の葉のかさかしたとこを、こんなことを言いながら、あるいておりました。\n",
		"羅生門/.then/project.json":          `{"schemaVersion":1,"order":{".":["01-羅生門.md"]}}`,
		"羅生門/01-羅生門.md":                   "# 羅生門\n\n　ある日の暮方の事である。一人の下人が、羅生門の下で雨やみを待っていた。\n",
	})

	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.Local)
	// Clean display paths for the startup portal screenshot.
	displayLib := `C:\Users\writer\Documents\わたしの作品集`
	state := appState{
		RecentWorkspaces: []workspaceRecord{
			{displayLib + `\銀河鉄道の夜`, "銀河鉄道の夜", now.Add(-15 * time.Minute).UnixMilli(), &recordLibrary{"わたしの作品集", "project"}},
			{displayLib + `\注文の多い料理店`, "注文の多い料理店", now.Add(-26 * time.Hour).UnixMilli(), &recordLibrary{"わたしの作品集", "project"}},
			{displayLib + `\羅生門`, "羅生門", now.Add(-72 * time.Hour).UnixMilli(), &recordLibrary{"わたしの作品集", "project"}},
			{displayLib, "わたしの作品集", now.Add(-96 * time.Hour).UnixMilli(), &recordLibrary{"わたしの作品集", "root"}},
		},
		LastWorkspacePath: displayLib + `\銀河鉄道の夜`,
	}

	updates := make(chan func(), 32)
	app := &application{
		settings:             defaultWritingSettings(),
		theme:                "default",
		statePath:            statePath,
		state:                state,
		libraryGate:          true,
		clock:                func() time.Time { return now },
		defaultLibraryParent: func() string { return base },
		postFileResult:       func(apply func()) { updates <- apply },
		showOpenDialog:       func(mygo.OpenDialogOptions) ([]string, error) { return nil, nil },
	}
	app.settings.horizontal = false
	app.settings.typewriter = false
	app.settings.size = 16
	app.settings.lineHeight = 1.9
	app.settings.colorizeQuotes = true
	app.addTab("", document.File{})
	app.applyStartupState()
	app.startPortal()

	v := ui.NewTester(app.view, 1200, 720)
	v.SetScale(1)
	v.UseScreenReader()
	drain := func() {
		for {
			select {
			case fn := <-updates:
				fn()
			default:
				v.Frame()
				return
			}
		}
	}
	v.Frame()
	v.Frame()

	// 1. Startup Portal
	saveQuickstartShot(t, v, shotDir, "01-portal.png")

	// Switch state records to real paths and enter the work.
	app.state.RecentWorkspaces = []workspaceRecord{
		{work, "銀河鉄道の夜", now.Add(-15 * time.Minute).UnixMilli(), &recordLibrary{"わたしの作品集", "project"}},
		{work2, "注文の多い料理店", now.Add(-26 * time.Hour).UnixMilli(), &recordLibrary{"わたしの作品集", "project"}},
		{work3, "羅生門", now.Add(-72 * time.Hour).UnixMilli(), &recordLibrary{"わたしの作品集", "project"}},
		{lib, "わたしの作品集", now.Add(-96 * time.Hour).UnixMilli(), &recordLibrary{"わたしの作品集", "root"}},
	}
	app.state.LastWorkspacePath = work

	project, err := document.ReadProject(work)
	if err != nil {
		t.Fatal(err)
	}
	ch1Path := filepath.Join(work, "01-午後の授業.md")
	ch2Path := filepath.Join(work, "02-活版所.md")
	ch3Path := filepath.Join(work, "03-家.md")

	app.enterProject(project, "", false)
	drain()
	// Open 3 tabs synchronously so none are pending async reads.
	for _, p := range []string{ch1Path, ch2Path, ch3Path} {
		text, file, err := document.Read(p)
		if err != nil {
			t.Fatal(err)
		}
		app.addTab(text, file)
	}
	// Remove initial blank tab if present, and select ch1.
	for _, tab := range append([]*manuscriptTab(nil), app.tabs...) {
		if tab.file.Path == "" {
			app.closeTab(tab)
		}
	}
	for _, tab := range app.tabs {
		if samePath(tab.file.Path, ch1Path) {
			app.selectTab(tab)
			break
		}
	}
	// Create one checkpoint so the checkpoint status & list look active.
	app.quickCheckpoint()
	drain()
	app.toast = ""
	app.status = ""
	app.refreshUI()

	// Place caret at the end of the first spoken line so '#' heading renders cleanly without '#'.
	bodyText := app.active.editor.Text().String()
	runePos := func(substr string) (int, int) {
		idx := strings.Index(bodyText, substr)
		if idx < 0 {
			return 0, 0
		}
		start := utf8.RuneCountInString(bodyText[:idx])
		return start, start + utf8.RuneCountInString(substr)
	}
	_, endSpoken := runePos("ご承知ですか。」")
	app.active.editor.SelectMatch(document.Match{Start: endSpoken, End: endSpoken})
	app.openPanel(&app.panels.outline)
	app.snapPanel(&app.panels.outline, snapLeft)
	v.Frame()
	v.Frame()

	// Generate the gallery from the same fixture on every platform theme.
	if dir := os.Getenv("THEN_THEME_PREVIEWS"); dir != "" {
		app.panels.leftDock.width = 240
		v.Resize(880, 528)
		v.SetScale(2)
		for _, def := range themeCatalog {
			app.theme = def.id
			app.applyAllEditorSettings()
			app.refreshUI()
			v.Frame()
			v.Frame()
			if app.palette.def.id != def.id {
				t.Fatal(def.id)
			}
			src := v.Image()
			if src.Bounds().Dx() != 1760 {
				t.Fatal(src.Bounds())
			}
			// Resample each crop directly from the 2x native render. Do not enlarge the small preview.
			for _, target := range []struct {
				suffix string
				region image.Rectangle
				w, h   int
			}{
				{"", image.Rect(0, 0, 896, 466), 512, 266},
				{"-full", src.Bounds(), 880, 528},
			} {
				dst := image.NewRGBA(image.Rect(0, 0, target.w, target.h))
				draw.CatmullRom.Scale(dst, dst.Bounds(), src, target.region, draw.Src, nil)
				f, err := os.Create(filepath.Join(dir, def.id+target.suffix+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, dst)
				closeErr := f.Close()
				if err != nil {
					t.Fatal(err)
				}
				if closeErr != nil {
					t.Fatal(closeErr)
				}
			}
		}
		return
	}
	// 2. Main vertical writing screen with left docked outline
	saveQuickstartShot(t, v, shotDir, "02-writing-vertical.png")

	// 3. Command palette open over the writing screen (select a single-line word so inline notation commands are enabled)
	sStart, sEnd := runePos("ぼんやりと白いもの")
	app.active.editor.SelectMatch(document.Match{Start: sStart, End: sEnd})
	v.Frame()
	app.openTablePalette()
	v.Frame()
	v.Frame()
	saveQuickstartShot(t, v, shotDir, "03-command-palette.png")
	app.tablePalette.open = false
	app.bumpModals()
	app.active.editor.SelectMatch(document.Match{Start: endSpoken, End: endSpoken})
	v.Frame()

	// 4. Manuscript paper (原稿用紙) mode
	app.hidePanel(&app.panels.outline, panelMinimized)
	app.settings.manuscript = true
	app.settings.msGrid = true
	app.settings.paged = true
	app.refreshUI()
	v.Frame()
	v.Frame()
	saveQuickstartShot(t, v, shotDir, "04-manuscript-paper.png")

	// Restore continuous writing mode for panel dock screenshot.
	app.settings.manuscript = false
	app.settings.paged = false
	app.refreshUI()
	v.Frame()

	// 5. Docked panels: left split (outline top + properties bottom), right full (ideas)
	app.openPanel(&app.panels.outline)
	app.snapPanel(&app.panels.outline, snapLeftTop)
	app.openPanel(&app.panels.properties)
	app.snapPanel(&app.panels.properties, snapLeftBottom)
	app.openPanel(&app.panels.ideas)
	app.snapPanel(&app.panels.ideas, snapRight)
	app.updateIdeas(true)
	v.Frame()
	v.Frame()
	saveQuickstartShot(t, v, shotDir, "05-docked-panels.png")

	// Close side panels before mode views.
	app.hidePanel(&app.panels.properties, panelClosed)
	app.hidePanel(&app.panels.ideas, panelClosed)
	app.hidePanel(&app.panels.outline, panelMinimized)
	v.Frame()

	// 6. Canvas (Idea Board)
	app.openCanvas()
	v.Frame()
	v.Frame()
	if _, ok := v.AccessNamed("全体を表示"); ok {
		_ = v.Click("全体を表示")
		v.Frame()
		v.Frame()
	}
	saveQuickstartShot(t, v, shotDir, "06-canvas.png")

	// 6b. Corkboard
	app.home.canvas = false
	app.openCorkboard()
	v.Frame()
	v.Frame()
	saveQuickstartShot(t, v, shotDir, "06b-corkboard.png")

	// Back to writing mode for Theme Picker.
	app.corkboard.open = false
	app.openPanel(&app.panels.outline)
	app.refreshUI()
	v.Frame()
	app.openThemePicker(false)
	v.Frame()
	v.Frame()
	saveQuickstartShot(t, v, shotDir, "07-theme-picker.png")
	app.themePickerOpen = false
	app.bumpModals()
	v.Frame()

	// 8. Export studio (submission text view scrolled to the top)
	app.openExportStudio()
	v.Frame()
	v.Frame()
	if app.exportStudio != nil {
		app.exportStudio.purpose = "submission"
		app.recomputeSubmissionPreview()
		app.bumpScreen()
		v.Frame()
		v.Frame()
		// Scroll preview area back to the top so chapter 1 starts cleanly.
		v.ClickAt(ui.Point{X: 540, Y: 360})
		v.Frame()
		v.Key(ui.Cmd, ui.KeyHome)
		v.Frame()
		for range 12 {
			v.Wheel(ui.Point{X: 540, Y: 360}, 0, -240, false, 0)
			v.Frame()
		}
		saveQuickstartShot(t, v, shotDir, "08-export.png")
	}
}
