package main

import "github.com/egoist/mygo/ui"

type helpSection struct {
	heading    string
	paragraphs []string
}

// Then's HelpModal.tsx (6b8766b): shared by the startup portal and the file menu.
var helpSections = []helpSection{
	{
		heading: "作品と原稿を作る",
		paragraphs: []string{
			"ライブラリは、作品をまとめて置くフォルダです。「＋ 新しい作品」で作品を作り、開きます。左側の「＋」か、左上のメニューの「新規ファイル」で原稿を作れます。",
			"手元の原稿を開くときは、左上のメニューから「ファイルを開く」を選びます。",
		},
	},
	{
		heading: "保存する",
		paragraphs: []string{
			"本文は自動保存されます。保存先がまだない原稿は、左上のメニューで「保存」を選び、名前と保存先を決めます。保存状態は画面下部に表示されます。",
		},
	},
	{
		heading: "縦書き・文字の大きさを変える",
		paragraphs: []string{
			"縦書きと横書きは、画面上部の切替ボタンで変えられます。フォントや文字サイズ、行間は、歯車の「設定」→「本文」で変更します。",
		},
	},
	{
		heading: "ルビを振る",
		paragraphs: []string{
			"文字を選択して Ctrl + P を押し、「ルビ」を検索して選びます。読みを入力すると、選択した文字にルビが付きます。",
		},
	},
	{
		heading: "本文を検索する・操作を探す",
		paragraphs: []string{
			"Ctrl + F で、開いている原稿の中を検索します。操作を名前で探すときは Ctrl + P を使います。",
		},
	},
	{
		heading: "PDF・Wordに書き出す",
		paragraphs: []string{
			"左上のメニューから「エクスポート」を開きます。書き出す原稿と出力形式を選び、用紙や文字の設定を確認して書き出します。",
		},
	},
}

func (a *application) openHelp() {
	a.helpOpen = true
}

func (a *application) helpDialog(c *ui.Context) {
	if !a.helpOpen {
		return
	}
	t, colors := c.Theme(), portalColors(c)
	width, height := c.Size()
	open := true
	ui.DialogBase(c.Key("help dialog"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label("基本の操作").Width(560).MaxWidth(max(0, width-32)).MaxHeight(max(0, height-32)).
			Background(colors.band).Border(1, t.Border).Radius(10).Clip().
			Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.32))
		ui.Row(c).Height(46).Padding(0, 14, 0, 14).AlignItems(ui.Center).
			Background(colors.page).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, "基本の操作").Grow(1).FontSize(15).FontWeight(650).Role(ui.RoleHeading)
			closeButton := panelButton(c, "閉じる", 28, 28, false).Radius(6).AutoFocus()
			closeButton.Children(func() { panelIcon(c, "close", 14, t.TextMuted) })
			if closeButton.Clicked() {
				open = false
			}
		})
		ui.Scroll(c).MinHeight(0).Shrink(1).Children(func() {
			ui.Column(c).Padding(18, 22, 18, 22).Gap(20).Children(func() {
				for _, section := range helpSections {
					ui.Column(c).Gap(6).Children(func() {
						ui.Text(c, section.heading).FontSize(13).FontWeight(650).Role(ui.RoleHeading)
						for _, paragraph := range section.paragraphs {
							ui.Text(c, paragraph).FontSize(13).LineHeight(1.85)
						}
					})
				}
			})
		})
	})
	if !open {
		a.helpOpen = false
		if !a.portalOpen() {
			a.focusManuscript()
		}
	}
}
