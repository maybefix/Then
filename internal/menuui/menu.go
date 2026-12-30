// Package menuui keeps context menus consistent across the workspace and editor.
package menuui

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func Style(m *ui.Menu) {
	m.ItemStyle(s.MinHeight(32), s.Padding(4, 10))
}

// Rasterize each template once. MyGo supplies the foreground for each theme.
func icon(path string) *mygo.MenuIcon {
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="black" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
	im, err := mygo.NewMenuIconSVG(svg, true)
	if err != nil {
		panic(err)
	}
	return im
}

var (
	trash    = icon("M3 6H21 M9 6V3H15V6 M5 6L6 21H18L19 6 M10 10V17 M14 10V17")
	edit     = icon("M4 16L17 3L21 7L8 20L3 21Z M14 6L18 10")
	copyIcon = icon("M8 8H21V21H8Z M5 16H3V3H16V5")
	plus     = icon("M4 12H20 M12 4V20")
	split    = icon("M2 4H22V20H2Z M12 4V20")
	undo     = icon("M9 4L3 10L9 16 M3 10H14Q21 10 21 20")
	send     = icon("M3 12H21 M14 5L21 12L14 19")
	icons    = map[string]*mygo.MenuIcon{
		"連続編集で開く":    icon("M3 4H10L12 6L14 4H21V19H14L12 21L10 19H3Z M12 6V21"),
		"素材フォルダーにする": icon("M2 19V5H9L12 8H22V19Z M9 13L12 16L17 11"),
		"開く":         icon("M2 19V5H9L12 8H20V11 M2 19L6 11H23L19 19Z"),
		"パネルで開く":     icon("M3 4H21V20H3Z M3 9H21 M10 9V20"),
		"隣のペインで開く":   split, "左右に分割": split, "同じファイルを並べて表示": split, "分割表示を解除": split,
		"閉じる": icon("M5 5L19 19 M19 5L5 19"), "閉じたタブを開き直す": undo,
		"ファイルを追加": plus, "フォルダーを追加": plus, "素材フォルダーを作成": plus, "このフォルダーに新規作成…": plus,
		"資料を取り込む": icon("M12 2V15 M6 9L12 15L18 9 M3 15V21H21V15"),
		"名前を変更":   edit, "フォルダー名を変更…": edit, "編集": edit, "移動・コピー": send,
		"複製": copyIcon, "選択を複製": copyIcon, "コピー": copyIcon, "投稿にする": send, "この順で原稿を作る": edit,
		"元に戻す": undo, "やり直す": icon("M15 4L21 10L15 16 M21 10H10Q3 10 3 20"),
		"切り取り":  icon("M9 7A3 3 0 1 1 3 7A3 3 0 1 1 9 7 M9 17A3 3 0 1 1 3 17A3 3 0 1 1 9 17 M8 9L20 20 M8 15L20 4"),
		"貼り付け":  icon("M8 5H4V21H20V5H16 M8 3H16V8H8Z M8 13H16 M8 17H14"),
		"すべて選択": icon("M3 8V3H8 M16 3H21V8 M21 16V21H16 M8 21H3V16 M8 8H16V16H8Z"),
		"本文へ挿入": send, "脚注を挿入": plus, "改ページを挿入": plus,
	}
)

func Item(m *ui.Menu, label string) *ui.MenuItem {
	it := m.Item(label)
	switch label {
	case "削除", "削除…", "フォルダーを削除…", "この脚注を削除":
		return it.Icon(trash).Danger()
	}
	if im := icons[label]; im != nil {
		it.Icon(im)
	}
	return it
}
