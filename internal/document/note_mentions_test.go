package document

import (
	"maps"
	"testing"
)

func TestBinderMentionDetection(t *testing.T) {
	const manuscript = "\uFEFF---\r\nsynopsis: 汐見\r\n---\r\n" +
		"# 汐見の朝\r\n汐見は来た。「汐見さん」。\r\n" +
		"　// 汐見\r\n<!-- 汐見 -->\n<!--\n汐見\n-->\n~~~\n汐見\n~~~\n" +
		"\\// 汐見\n`汐見` @[[資料/汐見.md]] [[汐見]]"
	for _, tc := range []struct {
		name, text string
		names      []string
		want       map[string]int
	}{
		{"body", manuscript, []string{"汐見"}, map[string]int{"汐見": 5}},
		{"unclosed", "<!-- 汐見\n```\n汐見", []string{"汐見"}, map[string]int{"汐見": 2}},
		{"separators", "汐@[[資料/別.md]]見 汐`別`見 汐［＃改ページ］見 汐![汐見](a.png)見 汐[(al:end)]見 汐\n見",
			[]string{"汐見"}, nil},
		{"base", "[汐(rb,しお)][見(rb,み)] 汐見《しおみ》 ｜汐見《しおみ》 《《汐見》》 [汐見(em)] **汐見** [AB(tcy)]CD",
			[]string{"汐見", "しおみ", "ABCD"}, map[string]int{"汐見": 6, "abcd": 1}},
		{"priority", "港町灯台守 あいう ああああ 汐見ミナと汐見",
			[]string{"港町", "町灯台守", "いう", "あい", "ああ", "汐見", "汐見ミナ"},
			map[string]int{"町灯台守": 1, "あい": 1, "ああ": 2, "汐見": 1, "汐見ミナ": 1}},
		{"utf16 priority", "あい😀", []string{"あい", "い😀", "😀"}, map[string]int{"い😀": 1}},
		{"word breaks", "Ann Anne ANN ann_x 2Ann 「Ann」 灯台の灯 Ｓｈｉｏ ミナ みな",
			[]string{"灯", "Ann", "ANN", "Shio", "ミナ"}, map[string]int{"ann": 3, "ミナ": 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := countMentions(prepareMentionText(tc.text), mentionNames(tc.names)); !maps.Equal(got, tc.want) {
				t.Fatalf("mentions %v, want %v", got, tc.want)
			}
		})
	}
}
