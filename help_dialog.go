package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type helpSection struct {
	heading    string
	paragraphs []string
}

// Then's HelpModal.tsx (6b8766b): shared by the startup portal and the file menu.
var helpSections = []helpSection{
	{
		heading: "作品と原稿を作る",
		paragraphs: []string{
			"ライブラリは、作品をまとめて置くフォルダーです。「＋ 新しい作品」で作品を作り、開きます。左側の「＋」か、左上のメニューの「新規ファイル」で原稿を作れます。",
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
			"縦書きと横書きは、画面上部の切替ボタンで変えられます。フォントや文字サイズ、行間は、歯車の「設定」→「フォント・書式」「本文表示」で変更します。",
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
		heading: "PDF・Wordにエクスポートする",
		paragraphs: []string{
			"左上のメニューから「エクスポート」を開きます。原稿と出力形式を選び、用紙や文字の設定を確認してエクスポートします。",
		},
	},
}

func (a *application) openHelp() {
	a.resetScrollStates("modal:help")
	a.helpOpen = true
	a.bumpModals()
}

func (a *application) helpDialog() {
	c := ui.Current()
	if !a.helpOpen {
		return
	}
	colors := portalColors()
	size := c.Size()
	openSig := bindDialogOpen(&a.helpOpen, func() {
		if !a.portalOpen() {
			a.focusManuscript()
		}
		a.bumpModals()
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Hex("#000000").Alpha(.32)))
		panel.Key("help dialog").Label("基本の操作").Style(
			s.Width(560),
			s.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
			s.MaxHeight(func() float32 { return max(0, size.Get().Height-32) }),
			s.Background(colors.band),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Radius(10), s.Overflow(s.Clip),
			s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.Hex("#000000").Alpha(.32)}),
		)
		ui.Row().Style(s.Height(46), s.Padding(0, 14, 0, 14), s.Align(s.Center), s.Background(colors.page), s.BorderColor(s.Palette.
			Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text("基本の操作").Style(s.Grow(1), s.FontSize(15), s.FontWeight(650)).Role(ui.RoleHeading)
			closeButton := panelButton("閉じる", 28, 28, false).Style(buttonRadius(6)).AutoFocus()
			closeButton.Children(func() { panelIcon("close", 14, s.Palette.TextMuted) })
			closeButton.OnClick(func() {
				openSig.Set(false)
			})
		})
		ui.ScrollView().Style(s.MinHeight(0), s.Shrink(1)).TrackScroll(a.scrollState("modal:help")).Children(func() {
			ui.Column().Style(s.Padding(18, 22, 18, 22), s.Gap(20)).Children(func() {
				for _, section := range helpSections {
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Text(section.heading).Style(s.FontSize(13), s.FontWeight(650)).Role(ui.RoleHeading)
						for _, paragraph := range section.paragraphs {
							ui.Text(paragraph).Style(s.FontSize(13), s.LineHeight(1.85))
						}
					})
				}
			})
		})
	})
}
