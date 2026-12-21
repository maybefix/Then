package main

// settingsRow describes one control of a settings card for the search. label is
// the row's on-screen label; parent names the row it depends on, which is shown
// with it.
type settingsRow struct {
	label, keywords, parent string
}

// Rows of the 本文表示 card that have no single label of their own.
const (
	settingsRowDisplayMode   = "表示形式"
	settingsRowDisplayDetail = "表示形式の詳細"
)

// settingsRows lists the searchable rows of each section. Sections without an
// entry hold a single control and are shown whole.
var settingsRows = map[string][]settingsRow{
	"appearance.fonts": {
		{label: "UIフォント", keywords: "メニュー パネル font"},
		{label: "作品一覧・スタート画面のフォント", keywords: "font portal"},
		{label: "UI表示サイズ", keywords: "拡大 縮小 ズーム 倍率 scale zoom"},
	},
	"workspace.tabs": {
		{label: "タブを表示", keywords: "文書タブ"},
		{label: "タブにファイルの種類のアイコンを表示", parent: "タブを表示"},
		{label: "タブバーの表示方法", keywords: "ファイル名で切り替え 常に表示 ホバー 上端", parent: "タブを表示"},
		{label: "タブの高さ", parent: "タブを表示"},
	},
	"workspace.bars": {
		{label: "パネルバーの表示", keywords: "名前を表示 アイコンのみ"},
		{label: "集中表示で完全フルスクリーンを使用", keywords: "全画面 タイトルバー タスクバー fullscreen focus"},
	},
	"workspace.tree": {
		{label: "見出しのガイド線を表示", keywords: "outline"},
		{label: "ファイルツリーのファイル名を進捗の色で表示", keywords: "progress"},
		{label: "ファイルツリーの文字数を操作中のファイルにだけ表示", keywords: "字数 ホバー"},
		{label: "サイドバーにチェックポイントを表示", keywords: "保存点 checkpoint"},
	},
	"workspace.status": {
		{label: "画面下部にファイルパスを表示", keywords: "path"},
		{label: "画面下部に最後の保存点を表示", keywords: "チェックポイント 時間 字数 checkpoint"},
	},
	"typography.fonts": {
		{label: "本文フォント", keywords: "明朝 ゴシック font family"},
		{label: "見出し・太字フォント", keywords: "別フォント font heading bold"},
		{label: "見出し・太字の指定フォント", keywords: "別フォント", parent: "見出し・太字フォント"},
	},
	"display.mode": {
		{label: settingsRowDisplayMode, keywords: "連続表示 ページ表示 原稿用紙 用紙編集 paper manuscript paged"},
		{label: "本文方向", keywords: "縦書き 横書き"},
		{label: settingsRowDisplayDetail, parent: settingsRowDisplayMode, keywords: "文字サイズ 文字表示幅 縦書き 横書き 1行の字数 1ページの行数 罫線 ページ境界 " +
			"用紙サイズ カスタム 用紙幅 用紙高さ 表示倍率 本文サイズ 見開き 2段組 段間 余白 天 地 ノド 小口 A4 A5 B5 B6 A6 文庫"},
		{label: "ページ送り", parent: settingsRowDisplayMode},
	},
	"support.typewriter": {
		{label: "タイプライタースクロール", keywords: "typewriter scroll"},
		{label: "固定位置への移動を滑らかにする", keywords: "タイプライター", parent: "タイプライタースクロール"},
		{label: "固定位置", keywords: "タイプライター", parent: "タイプライタースクロール"},
		{label: "タイプライター中央線を表示", keywords: "guide", parent: "タイプライタースクロール"},
	},
	"support.visual": {
		{label: "改行記号を表示"},
		{label: "行番号を表示"},
		{label: "行罫線を表示"},
		{label: "現在行をハイライト"},
		{label: "「」内を色分け", keywords: "鉤括弧 会話文 quotes"},
		{label: "コメントを表示", keywords: "折りたたみ comment"},
		{label: "側注モード", keywords: "脚注 ガター 幅 高さ sidenote"},
		{label: "前後の原稿へのリンクを表示"},
	},
	"support.count": {
		{label: "文字数に空白を含める", keywords: "whitespace"},
		{label: "文字数にコードを含める", keywords: "コードブロック 行内コード code"},
	},
	"tools.startup": {
		{label: "起動時に前回のワークスペースを直接開く", keywords: "startup portal"},
		{label: "プロジェクト切替にパスを表示", keywords: "path"},
	},
	"tools.canvas": {
		{label: "カードの既定方向", keywords: "新しいカード 縦書き 横書き"},
		{label: "カードの既定フォント", keywords: "新しいカード UIフォント 本文フォント"},
	},
}

// searchSettings finds the settings matching every token. It returns the
// sections to show, the rows to leave out of them, and how many settings
// matched. Category names count only when nothing matches more directly.
func searchSettings(sections []settingsSection, tokens []string) (found []settingsSection, hidden map[string]bool, count int) {
	hidden = map[string]bool{}
	for _, context := range []bool{false, true} {
		for _, sec := range sections {
			prefix := ""
			if context {
				prefix = sec.catLabel + " "
			}
			rows := settingsRows[sec.id]
			matched := matchingSettingsRows(rows, prefix, tokens)
			if len(matched) == 0 {
				matched = matchingSettingsRows(rows, prefix+sec.title+" ", tokens)
			}
			if len(matched) == 0 {
				if !matchesAllTokens(prefix+sec.title+" "+sec.keywords, tokens) {
					continue
				}
				found, count = append(found, sec), count+max(1, len(rows))
				continue
			}
			found, count = append(found, sec), count+len(matched)
			shown := map[string]bool{}
			for _, row := range matched {
				shown[row.label] = true
				if row.parent != "" {
					shown[row.parent] = true
				}
			}
			for _, row := range rows {
				if !shown[row.label] {
					hidden[row.label] = true
				}
			}
		}
		if len(found) > 0 {
			break
		}
	}
	return found, hidden, count
}

func matchingSettingsRows(rows []settingsRow, prefix string, tokens []string) []settingsRow {
	var matched []settingsRow
	for _, row := range rows {
		if matchesAllTokens(prefix+row.label+" "+row.keywords, tokens) {
			matched = append(matched, row)
		}
	}
	return matched
}

// settingsRowShown reports whether the settings search keeps the row.
func (a *application) settingsRowShown(label string) bool {
	return !a.settingsHidden[label]
}
