package proofread

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const maxHitsPerRule = 200

type matchInfo struct {
	full      string
	groups    []string
	startRune int
	endRune   int
	runes     []rune
}

type substitution struct {
	pattern *regexp.Regexp
	message string
	checkID string
	accept  func(m matchInfo) bool
	replace func(m matchInfo) (string, bool)
	detail  string
}

func collectMatches(text string, runes []rune, entries []substitution) []Hit {
	if text == "" {
		return nil
	}
	byteToRune := buildByteToRune(text)
	var hits []Hit

	for _, entry := range entries {
		indices := entry.pattern.FindAllStringSubmatchIndex(text, -1)
		for _, idx := range indices {
			if len(hits) >= maxHitsPerRule {
				break
			}
			full := text[idx[0]:idx[1]]
			nGroups := len(idx) / 2
			groups := make([]string, nGroups)
			for g := 0; g < nGroups; g++ {
				if idx[2*g] >= 0 && idx[2*g+1] >= 0 {
					groups[g] = text[idx[2*g]:idx[2*g+1]]
				}
			}
			info := matchInfo{
				full:      full,
				groups:    groups,
				startRune: byteToRune[idx[0]],
				endRune:   byteToRune[idx[1]],
				runes:     runes,
			}
			if entry.accept != nil && !entry.accept(info) {
				continue
			}
			var rep string
			var hasRep bool
			if entry.replace != nil {
				rep, hasRep = entry.replace(info)
				if hasRep && rep == full {
					hasRep = false
					rep = ""
				}
			}
			hits = append(hits, Hit{
				CheckID:        entry.checkID,
				From:           info.startRune,
				To:             info.endRune,
				Message:        entry.message,
				Replacement:    rep,
				HasReplacement: hasRep,
				Detail:         entry.detail,
			})
		}
	}
	return hits
}

func isKanjiRange(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FA5
}

func isKanjiOrRepeat(r rune) bool {
	return isKanjiRange(r) || r == '々'
}

func isJapaneseChar(r rune) bool {
	return (r >= 'ぁ' && r <= 'ん') || (r >= 'ァ' && r <= 'ヴ') || isKanjiRange(r) || r == 'ー'
}

func isJapaneseCharOrPunct(r rune) bool {
	return isJapaneseChar(r) || r == '、' || r == '。'
}

func isASCIIAlnum(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z')
}

func isGenitiveNeighbor(r rune) bool {
	return isKanjiRange(r) || (r >= 'ァ' && r <= 'ヴ') || r == 'ー' || r == '々'
}

func prevRune(m matchInfo) (rune, bool) {
	if m.startRune <= 0 {
		return 0, false
	}
	return m.runes[m.startRune-1], true
}

func nextRune(m matchInfo) (rune, bool) {
	if m.endRune >= len(m.runes) {
		return 0, false
	}
	return m.runes[m.endRune], true
}

// ---------------------------------------------------------------------------
// 1. 話し言葉の混入
// ---------------------------------------------------------------------------

var (
	raNukiStems = []string{
		"見", "観", "出", "来", "着", "寝", "起き", "降り", "借り", "足り",
		"過ぎ", "生き", "落ち", "信じ", "感じ", "覚え", "教え", "答え", "考え", "決め",
		"始め", "続け", "届け", "投げ", "逃げ", "開け", "閉め", "見せ", "混ぜ", "調べ",
		"食べ", "比べ", "並べ", "求め", "集め", "認め", "助け", "分け", "避け",
	}
	raNukiSuffixes = []string{"る", "た", "ます", "まし", "ません", "ない", "なかっ", "なく", "て", "よう"}
	raNukiPattern  = regexp.MustCompile(`(` + strings.Join(raNukiStems, "|") + `)れ(` + strings.Join(raNukiSuffixes, "|") + `)`)
	saIrePattern   = regexp.MustCompile(`(行か|読ま|書か|飲ま|話さ|休ま|使わ|作ら|帰ら|送ら|待た|歌わ|やら|置か|泊ま|伺わ)させて`)
	kuruForms      = map[string]string{
		"る":  "くる",
		"た":  "きた",
		"て":  "きて",
		"ます": "きます",
		"ない": "こない",
	}
)

var colloquialSubs = []substitution{
	{
		pattern: raNukiPattern,
		message: "ら抜き言葉です。可能の意味なら「られる」の形にします。",
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "られ" + m.groups[2], true },
	},
	{
		pattern: regexp.MustCompile(`して(る|た|ます|まし|ない|なかっ)`),
		message: "い抜き言葉です。「〜ている」の「い」を補います。",
		replace: func(m matchInfo) (string, bool) { return "してい" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`って(る|た|ます|まし|ない|なかっ)`),
		message: "い抜き言葉です。「〜ている」の「い」を補います。",
		replace: func(m matchInfo) (string, bool) { return "ってい" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`んで(る|た|ます|まし|ない|なかっ)`),
		message: "い抜き言葉です。「〜ている」の「い」を補います。",
		accept: func(m matchInfo) bool {
			r, ok := prevRune(m)
			return ok && isKanjiRange(r)
		},
		replace: func(m matchInfo) (string, bool) { return "んでい" + m.groups[1], true },
	},
	{
		pattern: saIrePattern,
		message: "さ入れ言葉です。五段動詞には「させて」ではなく「せて」が付きます。",
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "せて", true },
	},
	{
		pattern: regexp.MustCompile(`(^|\n)([ 　]*)なので`),
		message: "文頭の「なので」は話し言葉です。「そのため」「したがって」に置き換えます。",
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + m.groups[2] + "そのため", true },
	},
	{
		pattern: regexp.MustCompile(`みたい(な|に|だ|で)`),
		message: "「みたいな」は話し言葉です。「のような」「のように」を検討します。",
		accept: func(m matchInfo) bool {
			r, ok := prevRune(m)
			return !ok || (r != 'て' && r != 'で')
		},
	},
	{
		pattern: regexp.MustCompile(`じゃな(い|かっ|く)`),
		message: "「じゃない」は話し言葉です。書き言葉では「ではない」を使います。",
		replace: func(m matchInfo) (string, bool) { return "ではな" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`(っ|し|ん)(ちゃ|じゃ)(う|っ|い|お)`),
		message: "「〜ちゃう」「〜じゃう」は話し言葉です。「〜てしまう」に改めます。",
	},
}

var colloquialRule = Rule{
	ID:               "colloquial",
	Name:             "話し言葉の混入",
	Summary:          "ら抜き言葉・い抜き言葉・さ入れ言葉など、書き言葉では避けたい形を拾う。会話文は既定で対象外。",
	Severity:         SeverityShould,
	Target:           TargetCommon,
	RespectsDialogue: true,
	WordScoped:       true,
	Sources:          []Source{sourceKokugoYoron},
	Scan: func(ctx *Context) []Hit {
		return collectMatches(ctx.NarrationText, ctx.NarrationRunes, colloquialSubs)
	},
}

// ---------------------------------------------------------------------------
// 2. 漢字を開く
// ---------------------------------------------------------------------------

func adverbSub(kanji, kana, trailing string) substitution {
	return substitution{
		pattern: regexp.MustCompile(regexp.QuoteMeta(kanji + trailing)),
		message: fmt.Sprintf("副詞・接続詞の「%s%s」は仮名で書きます。", kanji, trailing),
		accept: func(m matchInfo) bool {
			if r, ok := prevRune(m); ok && isKanjiRange(r) {
				return false
			}
			if r, ok := nextRune(m); ok && isKanjiOrRepeat(r) {
				return false
			}
			return true
		},
		replace: func(matchInfo) (string, bool) { return kana + trailing, true },
	}
}

func isFormalNounPrev(r rune) bool {
	switch r {
	case 'う', 'く', 'す', 'つ', 'ぬ', 'ぶ', 'む', 'る', 'い', 'た', 'な', 'の':
		return true
	}
	return false
}

var kanjiOpeningSubs = []substitution{
	{
		pattern: regexp.MustCompile(`出来(る|た|ず|ない|なかっ|なく|ます|まし|れば|よう)`),
		message: "「出来る」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return "でき" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`([てで])下さい`),
		message: "補助動詞の「ください」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "ください", true },
	},
	{
		pattern: regexp.MustCompile(`て頂(く|き|け|い|こ)`),
		message: "補助動詞の「いただく」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return "ていただ" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`て置(く|き|け|い|こ)`),
		message: "補助動詞の「おく」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return "てお" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`て行(く|き|け|こ|っ)`),
		message: "補助動詞の「いく」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return "てい" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`て来(る|た|て|ます|ない)`),
		message: "補助動詞の「くる」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return "て" + kuruForms[m.groups[1]], true },
	},
	{
		pattern: regexp.MustCompile(`て見(る|た|て|よう|ます|ない)`),
		message: "補助動詞の「みる」は仮名で書きます。",
		accept: func(m matchInfo) bool {
			if m.startRune >= 2 && m.runes[m.startRune-2] == '初' && m.runes[m.startRune-1] == 'め' {
				return false
			}
			return true
		},
		replace: func(m matchInfo) (string, bool) { return "てみ" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`([てで])良(い|かっ|く)`),
		message: "補助形容詞の「よい」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "よ" + m.groups[2], true },
	},
	{
		pattern: regexp.MustCompile(`([はでく])無(い|く|かっ)`),
		message: "補助形容詞の「ない」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "な" + m.groups[2], true },
	},
	{
		pattern: regexp.MustCompile(`有(る|ります|らない)`),
		message: "「ある」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return "あ" + m.groups[1], true },
	},
	{
		pattern: regexp.MustCompile(`事`),
		message: "形式名詞の「こと」は仮名で書きます。",
		accept: func(m matchInfo) bool {
			p, ok := prevRune(m)
			if !ok || !isFormalNounPrev(p) {
				return false
			}
			if n, ok := nextRune(m); ok && isKanjiOrRepeat(n) {
				return false
			}
			return true
		},
		replace: func(matchInfo) (string, bool) { return "こと", true },
	},
	{
		pattern: regexp.MustCompile(`為`),
		message: "形式名詞の「ため」は仮名で書きます。",
		accept: func(m matchInfo) bool {
			p, ok := prevRune(m)
			if !ok || !isFormalNounPrev(p) {
				return false
			}
			if n, ok := nextRune(m); ok && isKanjiOrRepeat(n) {
				return false
			}
			return true
		},
		replace: func(matchInfo) (string, bool) { return "ため", true },
	},
	{
		pattern: regexp.MustCompile(`(という|する|した|の)訳`),
		message: "形式名詞の「わけ」は仮名で書きます。",
		accept: func(m matchInfo) bool {
			n, ok := nextRune(m)
			return !ok || !isKanjiOrRepeat(n)
		},
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "わけ", true },
	},
	{
		pattern: regexp.MustCompile(`(する|した|しない|ある|ない|の)筈`),
		message: "形式名詞の「はず」は仮名で書きます。",
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "はず", true },
	},
	{
		pattern: regexp.MustCompile(`(する|した|という|この|その)様`),
		message: "形式名詞の「よう」は仮名で書きます。",
		accept: func(m matchInfo) bool {
			n, ok := nextRune(m)
			return !ok || !isKanjiOrRepeat(n)
		},
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "よう", true },
	},
	{
		pattern: regexp.MustCompile(`(という|する|した)物`),
		message: "形式名詞の「もの」は仮名で書きます。",
		accept: func(m matchInfo) bool {
			n, ok := nextRune(m)
			return !ok || !isKanjiOrRepeat(n)
		},
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "もの", true },
	},
	adverbSub("更", "さら", "に"),
	adverbSub("既", "すで", "に"),
	adverbSub("全", "すべ", "て"),
	adverbSub("但", "ただ", "し"),
	adverbSub("殆", "ほとん", "ど"),
	adverbSub("丁度", "ちょうど", ""),
	adverbSub("沢山", "たくさん", ""),
	adverbSub("何故", "なぜ", ""),
	adverbSub("予", "あらかじ", "め"),
	adverbSub("或", "ある", "いは"),
	adverbSub("全", "まった", "く"),
	adverbSub("敢", "あ", "えて"),
	adverbSub("様々", "さまざま", ""),
	adverbSub("色々", "いろいろ", ""),
	{
		pattern: regexp.MustCompile(`尚`),
		message: "接続詞の「なお」は仮名で書きます。",
		accept: func(m matchInfo) bool {
			if p, ok := prevRune(m); ok && isKanjiRange(p) {
				return false
			}
			if n, ok := nextRune(m); ok && isKanjiOrRepeat(n) {
				return false
			}
			return true
		},
		replace: func(matchInfo) (string, bool) { return "なお", true },
	},
	{
		pattern: regexp.MustCompile(`又`),
		message: "副詞の「また」は仮名で書きます（接続詞「又は」は除く）。",
		accept: func(m matchInfo) bool {
			if p, ok := prevRune(m); ok && isKanjiRange(p) {
				return false
			}
			if n, ok := nextRune(m); ok && (n == 'は' || isKanjiOrRepeat(n)) {
				return false
			}
			return true
		},
		replace: func(matchInfo) (string, bool) { return "また", true },
	},
	{
		pattern: regexp.MustCompile(`等`),
		message: "「など」は仮名で書きます。",
		accept: func(m matchInfo) bool {
			if p, ok := prevRune(m); ok && isKanjiRange(p) {
				return false
			}
			if n, ok := nextRune(m); ok && (isKanjiOrRepeat(n) || n == 'し' || n == 'く') {
				return false
			}
			return true
		},
		replace: func(matchInfo) (string, bool) { return "など", true },
	},
}

var kanjiOpeningRule = Rule{
	ID:               "kanji-opening",
	Name:             "漢字を開く",
	Summary:          "補助動詞・形式名詞・副詞など、公用文では仮名で書くことになっている語が漢字のまま残っていないかを見る。",
	Severity:         SeverityShould,
	Target:           TargetArticle,
	RespectsDialogue: true,
	WordScoped:       true,
	Sources:          []Source{sourceKanjiShiyo, sourceJoyoKanji},
	Scan: func(ctx *Context) []Hit {
		return collectMatches(ctx.NarrationText, ctx.NarrationRunes, kanjiOpeningSubs)
	},
}

// ---------------------------------------------------------------------------
// 3. 一文の長さと読点
// ---------------------------------------------------------------------------

func findGenitiveChains(sentence string, span int) [][2]int {
	runes := []rune(sentence)
	var positions []int
	for i := 1; i+1 < len(runes); i++ {
		if runes[i] != 'の' {
			continue
		}
		if !isGenitiveNeighbor(runes[i-1]) || !isGenitiveNeighbor(runes[i+1]) {
			continue
		}
		positions = append(positions, i)
	}
	var chains [][2]int
	cursor := 0
	for cursor+2 < len(positions) {
		first, second, third := positions[cursor], positions[cursor+1], positions[cursor+2]
		if second-first <= span && third-second <= span {
			chains = append(chains, [2]int{first, third + 1})
			cursor += 3
			continue
		}
		cursor++
	}
	return chains
}

var sentenceRule = Rule{
	ID:               "sentence-flow",
	Name:             "一文の長さと読点",
	Summary:          "一文が長すぎないか、読点が多すぎないか、助詞の「の」が続いていないかを文ごとに見る。",
	Severity:         SeverityHint,
	Target:           TargetCommon,
	RespectsDialogue: true,
	WordScoped:       false,
	Sources:          []Source{sourceKoyobun},
	Scan: func(ctx *Context) []Hit {
		var hits []Hit
		maxLen := ctx.Options.MaxSentenceLength
		maxCommas := ctx.Options.MaxCommasPerSentence

		for _, s := range ctx.Sentences {
			if len(hits) >= maxHitsPerRule {
				break
			}
			if isRangeMasked(ctx.NarrationRunes, s.From, s.To) {
				continue
			}
			if length := sentenceLength(s.Text); length > maxLen {
				hits = append(hits, Hit{
					From:    s.From,
					To:      s.To,
					Message: fmt.Sprintf("一文が%d字あります（目安は%d字）。", length, maxLen),
					Detail:  "文を分けるか、修飾のかかり先を整理すると読みやすくなります。",
				})
			}
			if commas := strings.Count(s.Text, "、"); commas > maxCommas {
				hits = append(hits, Hit{
					From:    s.From,
					To:      s.To,
					Message: fmt.Sprintf("読点が%d個あります（目安は%d個）。", commas, maxCommas),
					Detail:  "読点で節をつなぎ続けている可能性があります。文を切ることを検討します。",
				})
			}
			for _, ch := range findGenitiveChains(s.Text, 8) {
				hits = append(hits, Hit{
					From:    s.From + ch[0],
					To:      s.From + ch[1],
					Message: "助詞の「の」が3回続いています。",
					Detail:  "名詞を動詞に開くか、語順を変えると係り受けがはっきりします。",
				})
			}
		}
		return hits
	},
}

// ---------------------------------------------------------------------------
// 4. 重複表現・冗長表現
// ---------------------------------------------------------------------------

var duplicatedExpressions = [][2]string{
	{"まず最初に", "まず"},
	{"一番最初", "最初"},
	{"一番最後", "最後"},
	{"今の現状", "現状"},
	{"従来から", "従来"},
	{"古来から", "古来"},
	{"あらかじめ予約", "予約"},
	{"後で後悔", "後悔"},
	{"まだ未定", "未定"},
	{"いまだに未解決", "未解決"},
	{"炎天下の下", "炎天下"},
	{"元旦の朝", "元旦"},
	{"各国ごと", "国ごと"},
	{"過半数を超え", "半数を超え"},
	{"違和感を感じ", "違和感を覚え"},
	{"被害を被", "被害を受け"},
	{"返事を返", "返事をし"},
	{"日本に来日", "来日"},
	{"射程距離", "射程"},
	{"排気ガス", "排ガス"},
	{"約束を確約", "確約"},
	{"思いがけないハプニング", "ハプニング"},
	{"一堂に会して集ま", "一堂に会し"},
	{"頭痛が痛", "頭が痛"},
}

var redundancySubs []substitution

func init() {
	for _, pair := range duplicatedExpressions {
		wrong, right := pair[0], pair[1]
		redundancySubs = append(redundancySubs, substitution{
			pattern: regexp.MustCompile(regexp.QuoteMeta(wrong)),
			message: fmt.Sprintf("「%s」は意味が重なっています。", wrong),
			replace: func(matchInfo) (string, bool) { return right, true },
		})
	}
	redundancySubs = append(redundancySubs,
		substitution{
			pattern: regexp.MustCompile(`することができ(る|た|ない|ます|なかっ)`),
			message: "「することができる」は「できる」に縮められます。",
			replace: func(m matchInfo) (string, bool) { return "でき" + m.groups[1], true },
		},
		substitution{
			pattern: regexp.MustCompile(`することが可能(です|だ|で|な)`),
			message: "「することが可能」は「できる」に言い換えられます。",
		},
		substitution{
			pattern: regexp.MustCompile(`という形で`),
			message: "「という形で」は意味を持たないことが多い表現です。",
		},
		substitution{
			pattern: regexp.MustCompile(`を行(う|い|っ|わ)`),
			message: "「〜を行う」はサ変動詞ひとつで書けることがあります。",
			detail:  "「調査を行う」→「調査する」のように縮められないか確かめます。",
		},
		substitution{
			pattern: regexp.MustCompile(`ない(?:わけ|こと)(?:で)?(?:は|も|が)な(い|かっ|く)`),
			message: "二重否定です。肯定の形で言い切れないか検討します。",
		},
		substitution{
			pattern: regexp.MustCompile(`ずには(いられ|おか)な(い|かっ)`),
			message: "二重否定です。肯定の形で言い切れないか検討します。",
		},
		substitution{
			pattern: regexp.MustCompile(`ないとは(?:(?:言|い)え|限ら)な(い|かっ)`),
			message: "二重否定です。肯定の形で言い切れないか検討します。",
		},
	)
}

var redundancyRule = Rule{
	ID:               "redundancy",
	Name:             "重複表現・冗長表現",
	Summary:          "意味の重なった言い回し、回りくどい言い方、二重否定を拾う。",
	Severity:         SeverityShould,
	Target:           TargetCommon,
	RespectsDialogue: true,
	WordScoped:       true,
	Sources:          []Source{sourceKishaHandbook, sourceKoyobun},
	Scan: func(ctx *Context) []Hit {
		return collectMatches(ctx.NarrationText, ctx.NarrationRunes, redundancySubs)
	},
}

// ---------------------------------------------------------------------------
// 5. 約物の使い方
// ---------------------------------------------------------------------------

func findUnbalancedQuotes(ctx *Context) []Hit {
	var hits []Hit
	runes := ctx.ScanRunes
	lineStart := 0
	for lineStart <= len(runes) {
		lineEnd := lineStart
		for lineEnd < len(runes) && runes[lineEnd] != '\n' {
			lineEnd++
		}
		var openings, strays []int
		hasOpening, hasClosing := false, false
		for i := lineStart; i < lineEnd; i++ {
			r := runes[i]
			if r == '「' || r == '『' {
				hasOpening = true
				openings = append(openings, i)
				continue
			}
			if r != '」' && r != '』' {
				continue
			}
			hasClosing = true
			if len(openings) > 0 {
				openings = openings[:len(openings)-1]
				continue
			}
			strays = append(strays, i)
		}
		if hasOpening && hasClosing {
			for _, idx := range append(openings, strays...) {
				hits = append(hits, Hit{
					From:    idx,
					To:      idx + 1,
					Message: "同じ行の中で括弧の対応が取れていません。",
				})
				if len(hits) >= maxHitsPerRule {
					return hits
				}
			}
		}
		if lineEnd == len(runes) {
			break
		}
		lineStart = lineEnd + 1
	}
	return hits
}

func isAfterExclamAllowed(r rune) bool {
	if isJSSpace(r) {
		return true
	}
	switch r {
	case '！', '？', '」', '』', '）', '】', '〉', '》', '（', '「', '『', '【', '〈', '《':
		return true
	}
	return false
}

var punctuationSubs = []substitution{
	{
		pattern: regexp.MustCompile(`…+`),
		message: "三点リーダーは2つ1組（……）で使います。",
		accept:  func(m matchInfo) bool { return (m.endRune-m.startRune)%2 == 1 },
		replace: func(m matchInfo) (string, bool) { return m.full + "…", true },
	},
	{
		pattern: regexp.MustCompile(`・{2,}|\.{2,}`),
		message: "中黒やピリオドの連続ではなく三点リーダー（……）を使います。",
		replace: func(matchInfo) (string, bool) { return "……", true },
	},
	{
		pattern: regexp.MustCompile(`―+`),
		message: "ダッシュは2つ1組（――）で使います。",
		accept:  func(m matchInfo) bool { return (m.endRune-m.startRune)%2 == 1 },
		replace: func(m matchInfo) (string, bool) { return m.full + "―", true },
	},
	{
		pattern: regexp.MustCompile(`[—–]+`),
		message: "全角ダッシュ（―）ではない記号が使われています。",
		accept: func(m matchInfo) bool {
			if p, ok := prevRune(m); ok && isASCIIAlnum(p) {
				return false
			}
			if n, ok := nextRune(m); ok && isASCIIAlnum(n) {
				return false
			}
			return true
		},
		replace: func(matchInfo) (string, bool) { return "――", true },
	},
	{
		pattern: regexp.MustCompile(`。`),
		message: "閉じ括弧の前の句点は省くのが出版の慣行です。",
		accept: func(m matchInfo) bool {
			n, ok := nextRune(m)
			return ok && (n == '」' || n == '』' || n == '）')
		},
		replace: func(matchInfo) (string, bool) { return "", true },
	},
	{
		pattern: regexp.MustCompile(`([！？])`),
		message: "文末の感嘆符・疑問符の後に別の文が続くときは、直後を1文字分空けます。",
		detail:  "JTFスタイルガイド3.2.1。「おおっ！という声が上がりました。」のように引用の形で文中に使う場合は空けません。",
		accept: func(m matchInfo) bool {
			n, ok := nextRune(m)
			if !ok || n == '\n' {
				return false
			}
			return !isAfterExclamAllowed(n)
		},
		replace: func(m matchInfo) (string, bool) { return m.groups[1] + "　", true },
	},
	{
		pattern: regexp.MustCompile(`[!?]`),
		message: "日本語の文中では全角の「！」「？」を使います。",
		accept: func(m matchInfo) bool {
			p, ok := prevRune(m)
			return ok && isJapaneseChar(p)
		},
		replace: func(m matchInfo) (string, bool) {
			if m.full == "!" {
				return "！", true
			}
			return "？", true
		},
	},
	{
		pattern: regexp.MustCompile(`\([^)\n]*[ぁ-んァ-ヴ一-龥][^)\n]*\)`),
		message: "日本語を囲む括弧は全角（　）を使います。",
		replace: func(m matchInfo) (string, bool) { return "（" + m.full[1:len(m.full)-1] + "）", true },
	},
	{
		pattern: regexp.MustCompile(`~`),
		message: "半角チルダは使いません。範囲を示す波線には全角を使います。",
		replace: func(matchInfo) (string, bool) { return "〜", true },
	},
}

var punctuationRule = Rule{
	ID:               "punctuation",
	Name:             "約物の使い方",
	Summary:          "三点リーダーとダッシュの個数、閉じ括弧の前の句点、感嘆符の後の空き、半角約物の混入を見る。",
	Severity:         SeverityShould,
	Target:           TargetNovel,
	RespectsDialogue: false,
	WordScoped:       true,
	Sources:          []Source{sourceHyokiRulebook, sourceJISX4051, sourceJTFStyle},
	Scan: func(ctx *Context) []Hit {
		hits := findUnbalancedQuotes(ctx)
		hits = append(hits, collectMatches(ctx.ScanText, ctx.ScanRunes, punctuationSubs)...)
		return hits
	},
}

// ---------------------------------------------------------------------------
// 6. 表記のゆれ
// ---------------------------------------------------------------------------

const (
	notationCheckOkurigana = "notation-variants/okurigana"
	notationCheckDigits    = "notation-variants/width-digits"
	notationCheckAlphabet  = "notation-variants/width-alphabet"
	notationCheckSpace     = "notation-variants/width-space"
)

var variantGroups = [][]string{
	{"引っ越し", "引越し", "引越"},
	{"打ち合わせ", "打合せ", "打ち合せ"},
	{"問い合わせ", "問合せ"},
	{"申し込み", "申込み", "申込"},
	{"受け付け", "受付け"},
	{"取り扱い", "取扱い", "取扱"},
	{"差し支え", "差支え"},
	{"手続き", "手続"},
	{"話し合い", "話合い"},
	{"組み立て", "組立て", "組立"},
	{"見積もり", "見積り", "見積"},
	{"子ども", "子供"},
	{"行う", "行なう"},
	{"サーバー", "サーバ"},
	{"ユーザー", "ユーザ"},
	{"コンピューター", "コンピュータ"},
	{"ブラウザー", "ブラウザ"},
	{"プリンター", "プリンタ"},
	{"メモリー", "メモリ"},
	{"ドライバー", "ドライバ"},
	{"メーカー", "メーカ"},
	{"タイマー", "タイマ"},
	{"エレベーター", "エレベータ"},
	{"モーター", "モータ"},
	{"カレンダー", "カレンダ"},
	{"〜", "～"},
}

type compiledVariantGroup struct {
	group   []string
	pattern *regexp.Regexp
}

var compiledVariantGroups []compiledVariantGroup

type widthGroup struct {
	name    string
	checkID string
	half    *regexp.Regexp
	full    *regexp.Regexp
}

var widthGroups = []widthGroup{
	{name: "数字", checkID: notationCheckDigits, half: regexp.MustCompile(`[0-9]+`), full: regexp.MustCompile(`[０-９]+`)},
	{name: "英字", checkID: notationCheckAlphabet, half: regexp.MustCompile(`[A-Za-z]+`), full: regexp.MustCompile(`[Ａ-Ｚａ-ｚ]+`)},
}

func init() {
	for _, group := range variantGroups {
		ordered := make([]string, len(group))
		copy(ordered, group)
		sort.SliceStable(ordered, func(i, j int) bool {
			return utf8.RuneCountInString(ordered[i]) > utf8.RuneCountInString(ordered[j])
		})
		quoted := make([]string, len(ordered))
		for i, v := range ordered {
			quoted[i] = regexp.QuoteMeta(v)
		}
		compiledVariantGroups = append(compiledVariantGroups, compiledVariantGroup{
			group:   group,
			pattern: regexp.MustCompile(strings.Join(quoted, "|")),
		})
	}
}

func toFullWidth(s string) string {
	var b strings.Builder
	for _, r := range s {
		if isASCIIAlnum(r) {
			b.WriteRune(r + 0xFEE0)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func toHalfWidth(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= '０' && r <= '９') || (r >= 'Ａ' && r <= 'Ｚ') || (r >= 'ａ' && r <= 'ｚ') {
			b.WriteRune(r - 0xFEE0)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func scanVariantGroups(text string, runes []rune) []Hit {
	byteToRune := buildByteToRune(text)
	var hits []Hit

	type foundVariant struct {
		variant   string
		startRune int
		endRune   int
	}

	for _, vg := range compiledVariantGroups {
		matches := vg.pattern.FindAllStringIndex(text, -1)
		var found []foundVariant
		for _, m := range matches {
			variant := text[m[0]:m[1]]
			sr, er := byteToRune[m[0]], byteToRune[m[1]]
			lastR, _ := utf8.DecodeLastRuneInString(variant)
			isCompound := isKanjiRange(lastR) && er < len(runes) && isKanjiRange(runes[er])
			if !isCompound {
				found = append(found, foundVariant{variant: variant, startRune: sr, endRune: er})
			}
		}
		if len(found) == 0 {
			continue
		}

		counts := make(map[string]int)
		var keyOrder []string
		for _, item := range found {
			if counts[item.variant] == 0 {
				keyOrder = append(keyOrder, item.variant)
			}
			counts[item.variant]++
		}
		if len(counts) < 2 {
			continue
		}

		dominant := vg.group[0]
		dominantCount := -1
		for _, v := range vg.group {
			if c := counts[v]; c > dominantCount {
				dominant = v
				dominantCount = c
			}
		}

		var mixedList []string
		for _, v := range keyOrder {
			if v != dominant {
				mixedList = append(mixedList, v)
			}
		}
		mixed := strings.Join(mixedList, "」「")

		for _, item := range found {
			if item.variant == dominant {
				continue
			}
			if len(hits) >= maxHitsPerRule {
				break
			}
			hits = append(hits, Hit{
				CheckID:        notationCheckOkurigana,
				From:           item.startRune,
				To:             item.endRune,
				Message:        fmt.Sprintf("表記がゆれています（「%s」と「%s」）。", dominant, mixed),
				Replacement:    dominant,
				HasReplacement: true,
				Detail:         fmt.Sprintf("同じ原稿の中で「%s」が%d回使われています。", dominant, dominantCount),
			})
		}
	}

	for _, wg := range widthGroups {
		halfMatches := wg.half.FindAllStringIndex(text, -1)
		fullMatches := wg.full.FindAllStringIndex(text, -1)
		if len(halfMatches) == 0 || len(fullMatches) == 0 {
			continue
		}
		minority := fullMatches
		convert := toHalfWidth
		majorityLabel := "半角"
		if len(halfMatches) < len(fullMatches) {
			minority = halfMatches
			convert = toFullWidth
			majorityLabel = "全角"
		}
		for _, m := range minority {
			if len(hits) >= maxHitsPerRule {
				break
			}
			hits = append(hits, Hit{
				CheckID:        wg.checkID,
				From:           byteToRune[m[0]],
				To:             byteToRune[m[1]],
				Message:        fmt.Sprintf("%sの全角と半角が混ざっています。原稿では%sが多数です。", wg.name, majorityLabel),
				Replacement:    convert(text[m[0]:m[1]]),
				HasReplacement: true,
			})
		}
	}

	return hits
}

var notationSpaceSubs = []substitution{
	{
		checkID: notationCheckSpace,
		pattern: regexp.MustCompile(`[ ]+`),
		message: "全角文字と半角文字の間にはスペースを入れません。",
		accept: func(m matchInfo) bool {
			p, okP := prevRune(m)
			n, okN := nextRune(m)
			if !okP || !okN {
				return false
			}
			return (isJapaneseCharOrPunct(p) && isASCIIAlnum(n)) ||
				(isASCIIAlnum(p) && isJapaneseCharOrPunct(n))
		},
		replace: func(matchInfo) (string, bool) { return "", true },
	},
}

var notationRule = Rule{
	ID:               "notation-variants",
	Name:             "表記のゆれ",
	Summary:          "同じ語の送り仮名・外来語の長音・全角半角が原稿の中で食い違っていないかを、出現数を数えて見る。",
	Severity:         SeverityShould,
	Target:           TargetCommon,
	RespectsDialogue: false,
	WordScoped:       true,
	Checks: []Check{
		{ID: notationCheckOkurigana, Name: "送り仮名・外来語のゆれ", Summary: "同じ語の送り方や長音が原稿の中で食い違っていないか。"},
		{ID: notationCheckDigits, Name: "数字の全角・半角", Summary: "縦組で数字を全角に揃えるなど、意図して使い分けるなら外します。"},
		{ID: notationCheckAlphabet, Name: "英字の全角・半角", Summary: "縦組で英字を全角に揃えるなど、意図して使い分けるなら外します。"},
		{ID: notationCheckSpace, Name: "全角と半角の間の空き", Summary: "半角語の前後を空けて読みやすくする書き方もあります。外せます。"},
	},
	Sources: []Source{sourceOkurigana, sourceGairaigo, sourceJTFStyle, sourceKishaHandbook},
	Scan: func(ctx *Context) []Hit {
		hits := scanVariantGroups(ctx.ScanText, ctx.ScanRunes)
		hits = append(hits, collectMatches(ctx.ScanText, ctx.ScanRunes, notationSpaceSubs)...)
		return hits
	},
}

// ---------------------------------------------------------------------------
// 7. 語句の誤用
// ---------------------------------------------------------------------------

var wordMisuseSubs []substitution

func init() {
	for _, entry := range idiomMeanings {
		quoted := make([]string, len(entry.patterns))
		for i, p := range entry.patterns {
			quoted[i] = regexp.QuoteMeta(p)
		}
		wordMisuseSubs = append(wordMisuseSubs, substitution{
			pattern: regexp.MustCompile(strings.Join(quoted, "|")),
			message: fmt.Sprintf("「%s」の本来の意味は「%s」です。", entry.word, entry.correct),
			detail:  fmt.Sprintf("「%s」の意味で使っていないか確かめます（%s）。取り違えかどうかは文脈によります。", entry.confused, entry.survey),
		})
	}
	for _, entry := range idiomForms {
		right := entry.right
		wordMisuseSubs = append(wordMisuseSubs, substitution{
			pattern: regexp.MustCompile(regexp.QuoteMeta(entry.wrong)),
			message: fmt.Sprintf("「%s」は「%s」が本来の言い方です。", entry.meaning, entry.right),
			detail:  fmt.Sprintf("%sで取り上げられた言い方。", entry.survey),
			replace: func(matchInfo) (string, bool) { return right, true },
		})
	}
	quotedMimi := make([]string, len(mimizawariPatterns))
	for i, p := range mimizawariPatterns {
		quotedMimi[i] = regexp.QuoteMeta(p)
	}
	wordMisuseSubs = append(wordMisuseSubs, substitution{
		pattern: regexp.MustCompile(strings.Join(quotedMimi, "|")),
		message: "「耳ざわり」は「聞いていて耳に障ること」なので、良い意味の修飾とは結び付きません。",
		detail:  "「耳当たりのよい」「聞き心地のよい」などに言い換えます。",
	})
}

var wordMisuseRule = Rule{
	ID:               "word-misuse",
	Name:             "語句の誤用",
	Summary:          "本来の意味と取り違えられやすい語と、言い方そのものが違う語を拾う。会話文も対象にする。",
	Severity:         SeverityShould,
	Target:           TargetCommon,
	RespectsDialogue: false,
	WordScoped:       true,
	Sources:          []Source{sourceKokugoYoron, sourceKotobaShokudo},
	Scan: func(ctx *Context) []Hit {
		return collectMatches(ctx.ScanText, ctx.ScanRunes, wordMisuseSubs)
	},
}

// ---------------------------------------------------------------------------
// 8. 敬語の誤り
// ---------------------------------------------------------------------------

var ossharuForms = map[string]string{
	"れる":   "おっしゃる",
	"れた":   "おっしゃった",
	"れて":   "おっしゃって",
	"れます":  "おっしゃいます",
	"れました": "おっしゃいました",
	"れません": "おっしゃいません",
}

var (
	saseteItadakuPattern = regexp.MustCompile(`さ?せていただ(く|き|け|こ|い)`)
	keigoSubs            = []substitution{
		{
			pattern: regexp.MustCompile(`([おご御])([ぁ-んァ-ヶー一-龥]{1,8}?)になら(れる|れた|れて|れます|れました|れません)`),
			message: "二重敬語です。「お（ご）〜になる」だけで尊敬語になっています。",
			detail:  "「敬語の指針」は、同じ種類の敬語を重ねた二重敬語は一般に適切ではないとしています。",
			replace: func(m matchInfo) (string, bool) {
				return m.groups[1] + m.groups[2] + "にな" + narareruEndings[m.groups[3]], true
			},
		},
		{
			pattern: regexp.MustCompile(`おっしゃら(れる|れた|れて|れます|れました|れません)`),
			message: "二重敬語です。「おっしゃる」だけで尊敬語になっています。",
			replace: func(m matchInfo) (string, bool) {
				rep, ok := ossharuForms[m.groups[1]]
				return rep, ok
			},
		},
		{
			pattern: regexp.MustCompile(`(拝見|拝借|拝読)さ?れ(る|た|て|ます|ました)`),
			message: "謙譲語に尊敬の「れる」が付いています。相手の動作なら「ご覧になる」などを使います。",
		},
		{
			pattern: regexp.MustCompile(`([おご御])([ぁ-んァ-ヶー一-龥]{1,8}?)してください`),
			message: "謙譲語を相手の動作に使っています。「お（ご）〜ください」が尊敬語の形です。",
			detail:  "「敬語の指針」【10】【11】が挙げている、尊敬語と謙譲語Ⅰの混同に当たります。",
			accept:  func(m matchInfo) bool { return m.groups[2] != "願い" },
			replace: func(m matchInfo) (string, bool) { return m.groups[1] + m.groups[2] + "ください", true },
		},
		{
			pattern: regexp.MustCompile(`伺ってください`),
			message: "「伺う」は謙譲語です。相手の動作なら「お聞きください」「お尋ねください」を使います。",
			replace: func(matchInfo) (string, bool) { return "お聞きください", true },
		},
		{
			pattern: regexp.MustCompile(`(ご|御)苦労様`),
			message: "「御苦労様」はねぎらいの言葉で、目上の人には使わない方がよいとされています。",
			detail:  "「敬語の指針」【27】。目上には「お疲れ様でございました」「ありがとうございました」。",
		},
	}
)

const saseteItadakuLimit = 3

func scanKeigo(ctx *Context) []Hit {
	raw := collectMatches(ctx.ScanText, ctx.ScanRunes, keigoSubs)
	var hits []Hit
	for _, h := range raw {
		skip := false
		for _, phrase := range establishedDoubleHonorifics {
			if _, ok := runesHasPrefix(ctx.ScanRunes, h.From, phrase); ok {
				skip = true
				break
			}
		}
		if !skip {
			hits = append(hits, h)
		}
	}

	sasete := saseteItadakuPattern.FindAllStringIndex(ctx.ScanText, -1)
	if len(sasete) >= saseteItadakuLimit {
		byteToRune := buildByteToRune(ctx.ScanText)
		limit := maxHitsPerRule - len(hits)
		for i := 0; i < len(sasete) && i < limit; i++ {
			m := sasete[i]
			hits = append(hits, Hit{
				From:    byteToRune[m[0]],
				To:      byteToRune[m[1]],
				Message: fmt.Sprintf("「させていただく」が%dか所あります。", len(sasete)),
				Detail:  "「敬語の指針」【18】は、相手の許可を受けて行い、そのことで恩恵を受ける場合に使う形だとしています。当てはまらない箇所は「いたします」で足ります。",
			})
		}
	}
	return hits
}

var keigoRule = Rule{
	ID:               "keigo",
	Name:             "敬語の誤り",
	Summary:          "二重敬語、謙譲語と尊敬語の取り違え、「させていただく」の多用を見る。会話文も対象にする。",
	Severity:         SeverityShould,
	Target:           TargetCommon,
	RespectsDialogue: false,
	WordScoped:       true,
	Sources:          []Source{sourceKeigoShishin},
	Scan:             scanKeigo,
}

// ---------------------------------------------------------------------------
// 9. 文体の混在
// ---------------------------------------------------------------------------

var (
	politeEndings = regexp.MustCompile(`(です|ます|ました|ません|ませんでした|でした|でしょう|ましょう|ください|ございます|ございました)$`)
	plainEndings  = regexp.MustCompile(`(である|であった|だった|だ|た|る|ない|う|い|か)$`)
	styleTrailRe  = regexp.MustCompile(`[。．！？…―）」』]+$`)
)

const styleSampleMin = 5

func sentenceStyle(text string) string {
	body := whitespaceRunRe.ReplaceAllString(text, "")
	body = styleTrailRe.ReplaceAllString(body, "")
	if body == "" {
		return ""
	}
	if politeEndings.MatchString(body) {
		return "polite"
	}
	if plainEndings.MatchString(body) {
		return "plain"
	}
	return ""
}

var styleConsistencyRule = Rule{
	ID:               "style-consistency",
	Name:             "文体の混在",
	Summary:          "地の文が敬体（ですます調）と常体（である調）で混ざっていないかを見る。",
	Severity:         SeverityShould,
	Target:           TargetArticle,
	RespectsDialogue: true,
	WordScoped:       false,
	Sources:          []Source{sourceJTFStyle},
	Scan: func(ctx *Context) []Hit {
		type scoredItem struct {
			from  int
			to    int
			style string
		}
		var scored []scoredItem
		for _, s := range ctx.Sentences {
			if isRangeMasked(ctx.NarrationRunes, s.From, s.To) {
				continue
			}
			if st := sentenceStyle(s.Text); st != "" {
				scored = append(scored, scoredItem{from: s.From, to: s.To, style: st})
			}
		}
		if len(scored) < styleSampleMin {
			return nil
		}
		polite := 0
		for _, item := range scored {
			if item.style == "polite" {
				polite++
			}
		}
		plain := len(scored) - polite
		if polite == 0 || plain == 0 {
			return nil
		}
		minority := "plain"
		majorityLabel := "敬体（ですます調）"
		if polite < plain {
			minority = "polite"
			majorityLabel = "常体（である調）"
		}
		var hits []Hit
		for _, item := range scored {
			if item.style != minority {
				continue
			}
			hits = append(hits, Hit{
				From:    item.from,
				To:      item.to,
				Message: fmt.Sprintf("文体が混在しています（敬体%d文・常体%d文）。", polite, plain),
				Detail:  fmt.Sprintf("この文書では%sが多数です。JTFスタイルガイド1.1.1は、敬体と常体を混在させないとしています。", majorityLabel),
			})
			if len(hits) >= maxHitsPerRule {
				break
			}
		}
		return hits
	},
}

// ---------------------------------------------------------------------------
// 10. 辞書の表記ゆれ
// ---------------------------------------------------------------------------

func scanDictionaryUnify(ctx *Context) []Hit {
	var unifyTerms []Term
	for _, t := range ctx.Terms {
		if t.Policy == TermPolicyUnify || t.Policy == TermPolicyBoth {
			unifyTerms = append(unifyTerms, t)
		}
	}
	if len(unifyTerms) == 0 {
		return nil
	}

	var hits []Hit
	surfaces := make([]string, len(unifyTerms))
	for i, t := range unifyTerms {
		surfaces[i] = t.Surface
	}
	variantRunes := maskSurfacesRunes(ctx.ScanRunes, surfaces)

	for _, term := range unifyTerms {
		for _, variant := range term.Variants {
			if variant == "" || variant == term.Surface {
				continue
			}
			vRunes := []rune(variant)
			vLen := len(vRunes)
			for i := 0; i <= len(variantRunes)-vLen && len(hits) < maxHitsPerRule; {
				if runesEqual(variantRunes[i:i+vLen], vRunes) {
					hits = append(hits, Hit{
						From:           i,
						To:             i + vLen,
						Message:        fmt.Sprintf("辞書では「%s」に決めています。", term.Surface),
						Detail:         fmt.Sprintf("「%s」を別表記として登録しています。", variant),
						Replacement:    term.Surface,
						HasReplacement: true,
					})
					i += vLen
				} else {
					i++
				}
			}
		}
	}

	bySurface := make(map[string]Term)
	byReading := make(map[string]Term)
	for _, t := range unifyTerms {
		if t.Reading == "" {
			continue
		}
		bySurface[t.Surface] = t
		byReading[t.Reading] = t
	}

	for _, ruby := range CollectRubyAnnotations(ctx.Text) {
		if len(hits) >= maxHitsPerRule {
			break
		}
		if sameSurface, ok := bySurface[ruby.Base]; ok && sameSurface.Reading != ruby.Reading {
			hits = append(hits, Hit{
				From:    ruby.From,
				To:      ruby.To,
				Message: fmt.Sprintf("「%s」の読みは辞書では「%s」です。", ruby.Base, sameSurface.Reading),
				Detail:  fmt.Sprintf("本文のルビは「%s」になっています。", ruby.Reading),
			})
			continue
		}
		if sameReading, ok := byReading[ruby.Reading]; ok && sameReading.Surface != ruby.Base {
			hits = append(hits, Hit{
				From:           ruby.BaseFrom,
				To:             ruby.BaseTo,
				Message:        fmt.Sprintf("読み「%s」の表記は辞書では「%s」です。", ruby.Reading, sameReading.Surface),
				Detail:         "同じ読みに違う字が当たっています。変換ミスの可能性があります。",
				Replacement:    sameReading.Surface,
				HasReplacement: true,
			})
		}
	}

	return hits
}

var dictionaryUnifyRule = Rule{
	ID:               "dictionary-unify",
	Name:             "辞書の表記ゆれ",
	Summary:          "辞書で「揃える」に指定した語について、別表記の混入とルビの読みの食い違いを見る。登録した語だけが対象。",
	Severity:         SeverityShould,
	Target:           TargetCommon,
	RespectsDialogue: false,
	WordScoped:       true,
	Sources:          []Source{sourceKoyobun, sourceKishaHandbook},
	Scan:             scanDictionaryUnify,
}

// Rules is the full list of built-in proofreading rules in Tauri's order.
var Rules []Rule

// RuleByID indexes Rules by their ID.
var RuleByID map[string]*Rule

func init() {
	Rules = []Rule{
		colloquialRule,
		kanjiOpeningRule,
		sentenceRule,
		redundancyRule,
		punctuationRule,
		notationRule,
		wordMisuseRule,
		keigoRule,
		styleConsistencyRule,
		dictionaryUnifyRule,
		buildIjidokunRule(),
		buildHomophoneRule(),
		topicPredicateRule,
	}
	RuleByID = make(map[string]*Rule, len(Rules))
	for i := range Rules {
		RuleByID[Rules[i].ID] = &Rules[i]
	}
}
