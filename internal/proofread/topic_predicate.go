package proofread

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	topicWords       = []string{"趣味", "楽しみ", "目標", "目的"}
	topicNominalized = regexp.MustCompile(`(こと|事|もの|物|ため|為|の|点|方)(だ|です|である|でした|だった|でしょう|だろう|になる|にある)?$`)
	topicVerbEnding  = regexp.MustCompile(`(?:[\p{Han}\p{Hiragana}\p{Katakana}ー々][うくぐすつぬぶむる]|ます|ました|ません|ている|ていた|ていました)$`)
	topicCopula      = regexp.MustCompile(`(だ|です|でした|である|であった|だった|だろう|でしょう|ではない|ません)$`)
	topicHasObject   = regexp.MustCompile(`[をにへ]`)
	topicClauseBreak = regexp.MustCompile(`(が、|けれど|けど|ので|のに|から、|し、|ため、|とき|時に)`)
	topicTrailPunct  = regexp.MustCompile(`[。．.！？!?\s]+$`)
)

var topicPredicateRule = Rule{
	ID:   "topic-predicate",
	Name: "主述の対応",
	Summary: "「趣味は」「楽しみは」「目標は」「目的は」で始まる文が動詞で終わっているとき、" +
		"「〜することだ」のような結びが適切か確認します。省略や語り口を誤りとは断定しません。",
	Severity:         SeverityHint,
	Target:           TargetCommon,
	RespectsDialogue: true,
	WordScoped:       false,
	Sources:          []Source{sourceKoyobun},
	Scan: func(ctx *Context) []Hit {
		var hits []Hit
		for _, s := range ctx.Sentences {
			scanned := string(ctx.NarrationRunes[s.From:s.To])
			if scanned != s.Text {
				continue
			}
			var topic string
			idx := -1
			for _, w := range topicWords {
				if pos := strings.Index(scanned, w+"は"); pos >= 0 {
					topic = w
					idx = pos
					break
				}
			}
			if topic == "" {
				continue
			}
			fromRune := s.From + utf8.RuneCountInString(scanned[:idx])
			body := topicTrailPunct.ReplaceAllString(scanned, "")
			predStartByte := idx + len(topic+"は")
			if predStartByte >= len(body) {
				continue
			}
			predicate := body[predStartByte:]
			if predicate == "" || topicClauseBreak.MatchString(predicate) || !topicHasObject.MatchString(predicate) {
				continue
			}
			if topicNominalized.MatchString(body) || topicCopula.MatchString(body) || !topicVerbEnding.MatchString(body) {
				continue
			}
			hits = append(hits, Hit{
				From:    fromRune,
				To:      s.To,
				Message: "「" + topic + "は」と文末の対応を確認してください。",
				Detail: "「〜することだ」のような結びが適切か確認します。主語と述語の形だけを見た候補で、" +
					"省略・語り口を誤りとは断定しません。出典：公用文作成の考え方「文の書き方」。",
			})
			if len(hits) >= 100 {
				return hits
			}
		}
		return hits
	},
}
