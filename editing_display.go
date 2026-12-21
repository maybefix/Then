package main

import "fmt"

const editingDisplayTab = settingsTabBodyDisplay

// The stored flags remain compatible with Tauri's independent page and grid settings.
type editingDisplay struct {
	name, description, keywords string
	paged, manuscript, paper    bool
}

var editingDisplays = []editingDisplay{
	{name: "連続表示", description: "画面の幅や高さに合わせて折り返し、スクロールして書きます。", keywords: "スクロール continuous"},
	{name: "ページ表示", description: "画面に収まる大きさで、1ページずつ送ります。", keywords: "ページ送り paged", paged: true},
	{name: "原稿用紙（連続）", description: "字数と行数を固定し、ページの境界を越えてスクロールできます。", keywords: "字詰め 升目 マス目 罫線 manuscript", manuscript: true},
	{name: "原稿用紙（ページ）", description: "字数と行数を固定し、原稿用紙を1枚ずつ送ります。", keywords: "字詰め 升目 マス目 罫線 ページ送り manuscript", manuscript: true, paged: true},
	{name: "用紙編集", description: "用紙と余白で改行を決め、拡大しても同じ位置で改ページします。", keywords: "用紙サイズ 見開き 2段組 段間 余白 倍率 A4 A5 B5 文庫 paper", paper: true, paged: true},
}

func (s writingSettings) display() editingDisplay {
	for _, d := range editingDisplays {
		if d.paged == s.paged && d.paper == s.paperMode && (d.paper || d.manuscript == s.manuscript) {
			return d
		}
	}
	return editingDisplays[0]
}

func (d editingDisplay) detail(s writingSettings) string {
	switch {
	case d.paper:
		p := s.paper
		format := p.Format
		if format == "カスタム" {
			format = fmt.Sprintf("%g×%g mm", p.Width, p.Height)
		}
		if p.TwoColumns {
			format += "・2段組"
		}
		if p.Spread {
			format += "・見開き"
		}
		return fmt.Sprintf("%s・%g%%", format, p.Zoom)
	case d.manuscript:
		return fmt.Sprintf("%g字 × %g行", s.msChars, s.msLines)
	default:
		if s.horizontal {
			return fmt.Sprintf("横書き・幅 %g%%", s.horizontalWidth)
		}
		return fmt.Sprintf("縦書き・幅 %g%%", s.verticalWidth)
	}
}

func (a *application) switchEditingDisplay(d editingDisplay) {
	s := &a.settings
	s.paged, s.manuscript, s.paperMode = d.paged, d.manuscript, d.paper
	a.applyAllEditorSettings()
	a.storeWritingSettings()
	a.bumpApp()
}
