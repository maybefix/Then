package proofread

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type tauriIssueExpected struct {
	Key         string  `json:"key"`
	RuleID      string  `json:"ruleId"`
	CheckID     string  `json:"checkId"`
	From        int     `json:"from"`
	To          int     `json:"to"`
	Line        int     `json:"line"`
	Column      int     `json:"column"`
	Message     string  `json:"message"`
	Replacement *string `json:"replacement"`
	Detail      string  `json:"detail"`
	Excerpt     struct {
		Before string `json:"before"`
		Match  string `json:"match"`
		After  string `json:"after"`
	} `json:"excerpt"`
}

type tauriCaseExpected struct {
	SentenceCount int                  `json:"sentenceCount"`
	Truncated     bool                 `json:"truncated"`
	Issues        []tauriIssueExpected `json:"issues"`
}

type tauriTermExpected struct {
	Surface  string   `json:"surface"`
	Reading  string   `json:"reading"`
	Kind     string   `json:"kind"`
	Policy   string   `json:"policy"`
	Variants []string `json:"variants"`
	Note     string   `json:"note,omitempty"`
}

type tauriExpectedPayload struct {
	RuleIDs         []string                     `json:"ruleIds"`
	RuleCheckCounts map[string]int               `json:"ruleCheckCounts"`
	Cases           map[string]tauriCaseExpected `json:"cases"`
	Bulk            struct {
		Terms    []tauriTermExpected `json:"terms"`
		Rejected []struct {
			Line   string `json:"line"`
			Reason string `json:"reason"`
		} `json:"rejected"`
		Merged struct {
			Added   int                 `json:"added"`
			Updated int                 `json:"updated"`
			Terms   []tauriTermExpected `json:"terms"`
		} `json:"merged"`
		Exported        string `json:"exported"`
		ValidateDup     string `json:"validateDup"`
		ValidateBracket string `json:"validateBracket"`
		ValidateEmpty   string `json:"validateEmpty"`
	} `json:"bulk"`
	Candidates []struct {
		Surface string `json:"surface"`
		Reading string `json:"reading"`
		Kind    string `json:"kind"`
		Count   int    `json:"count"`
		Source  string `json:"source"`
	} `json:"candidates"`
}

func TestProofreadMatchesTauri6b8766b(t *testing.T) {
	expectedPath := filepath.Join("..", "..", ".tmp", "aux", "tauri-proofread-expected.json")
	raw, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Skipf("expected json not present (%v); run node .tmp/aux/tauri-proofread-check.mjs", err)
	}
	var exp tauriExpectedPayload
	if err := json.Unmarshal(raw, &exp); err != nil {
		t.Fatal(err)
	}

	gotRuleIDs := make([]string, len(Rules))
	for i, r := range Rules {
		gotRuleIDs[i] = r.ID
		if len(r.Checks) != exp.RuleCheckCounts[r.ID] {
			t.Errorf("rule %s check count = %d, want %d", r.ID, len(r.Checks), exp.RuleCheckCounts[r.ID])
		}
	}
	if !reflect.DeepEqual(gotRuleIDs, exp.RuleIDs) {
		t.Fatalf("rule IDs = %v, want %v", gotRuleIDs, exp.RuleIDs)
	}

	defOpts := DefaultOptions()
	noSkipOpts := DefaultOptions()
	noSkipOpts.SkipDialogue = false
	sentOpts := DefaultOptions()
	sentOpts.MaxSentenceLength = 40
	sentOpts.MaxCommasPerSentence = 3
	disOpts := DefaultOptions()
	disOpts.DisabledChecks = []string{"notation-variants/width-digits", "notation-variants/width-space"}

	cases := []struct {
		name    string
		text    string
		options Options
		terms   []Term
	}{
		{
			name: "colloquial-and-dialogue",
			text: strings.Join([]string{
				"映画が見れた。食べてれる。走ってる。読んだ。読んでる。休まさせていただく。",
				"なので出発した。猫みたいな声。これじゃない。食べちゃう。",
				"「映画が見れた。なので行かない」と彼女は言った。",
				"初めて見る景色。食べてみたい。切れるナイフ。",
			}, "\n"),
			options: defOpts,
		},
		{
			name:    "colloquial-include-dialogue",
			text:    "「映画が見れた。これじゃない」と言った。",
			options: noSkipOpts,
		},
		{
			name:    "kanji-opening",
			text:    "出来る限り見て下さい。読んで頂く。書いて置く。歩いて行く。持って来る。食べて見る。初めて見る。見て良い。訳は無い。物が有る。行く事にした。書く為。という訳。ある筈。この様だ。という物。更に、既に、全て、但し、殆ど、丁度、沢山、何故、予め、或いは、全く、敢えて、様々、色々、尚、又、又は、等、等しい。",
			options: defOpts,
		},
		{
			name:    "sentence-flow",
			text:    "これは非常に長い文章であり、読点も多く、一、二、三、四、五と続いてしまい、しかも本年の当課の取組の中心はここにあり、八十文字を大きく超えるようにたくさんの言葉を重ねて書き続けている一文である。",
			options: sentOpts,
		},
		{
			name:    "redundancy",
			text:    "まず最初に一番最初を確認した。今の現状で違和感を感じる。実行することができる。参加することが可能だ。という形で調査を行う。行かないわけではない。見ずにはいられない。知らないとは言えない。",
			options: defOpts,
		},
		{
			name: "punctuation",
			text: strings.Join([]string{
				"「こんにちは。」彼女は言った…でも・・・わからない―そう—2020–2024。",
				"すごい！次の文だ。ほんと! テスト(日本語) 1~5。",
				"「閉じていない「入れ子」",
				"「段落をまたぐ台詞",
				"終わりの台詞」",
			}, "\n"),
			options: defOpts,
		},
		{
			name:    "notation-variants",
			text:    "引っ越しと引越しと引越。サーバーとサーバとサーバー。見積書と見積もり。10個と２０個と３０個。ABCとＤＥＦ。日本語 123 テスト。",
			options: defOpts,
		},
		{
			name:    "notation-disabled-checks",
			text:    "10個と２０個と３０個。日本語 123 テスト。引っ越しと引越し。",
			options: disOpts,
		},
		{
			name: "word-misuse-and-keigo",
			text: strings.Join([]string{
				"役不足ですが頑張ります。敷居が高い店。耳ざわりのよい音楽。雪辱を晴らす。明るみになる。",
				"お読みになられました。おっしゃられました。拝見されました。お聞きしてください。お願いしてください。伺ってください。御苦労様。",
				"お召し上がりになる。ご連絡させていただきます。確認させていただく。報告させていただいた。",
			}, "\n"),
			options: defOpts,
		},
		{
			name:    "style-consistency",
			text:    "今日は晴れです。風は穏やかです。街を歩きます。店に入りました。コーヒーを飲んだ。とても静かです。",
			options: defOpts,
		},
		{
			name: "ijidokun-and-homophones-and-topic",
			text: strings.Join([]string{
				"暑いスープを飲む。質問に応える。洗濯物が渇く。病気を直す。ピアノを引く。ギターを引く。",
				"品質保障を確認する。経済生長が続く。責任を追求する。関心する話だ。感心を持つ。",
				"趣味は本を読む。目標は毎日走る。趣味は増えました。趣味は読書です。",
			}, "\n"),
			options: defOpts,
		},
		{
			name:    "dictionary-protect-and-unify",
			text:    "エルディアのサーバ管理課は魔道を使う。｜橘紗耶《たちばなさや》と｜橘沙耶《たちばなさや》と[橘沙耶(rb,さやか)]。",
			options: defOpts,
			terms: []Term{
				{ID: "t1", Surface: "サーバ管理課", Kind: TermKindOrg, Policy: TermPolicyProtect, Scope: TermScopeProject},
				{ID: "t2", Surface: "魔導", Reading: "まどう", Kind: TermKindTerm, Variants: []string{"魔道"}, Policy: TermPolicyUnify, Scope: TermScopeProject},
				{ID: "t3", Surface: "橘沙耶", Reading: "たちばなさや", Kind: TermKindPerson, Variants: []string{"橘紗耶"}, Policy: TermPolicyBoth, Scope: TermScopeProject},
			},
		},
		{
			name: "mask-code-comment-url-heading",
			text: strings.Join([]string{
				"# 見出しで映画が見れた",
				"// コメントで見れた",
				"<!-- HTMLコメントで見れた -->",
				"```",
				"コード内で見れた",
				"```",
				"- 箇条書きで見れた https://example.com/test... `コード...` [リンク](https://example.com) ｜漢字《見れた》",
			}, "\n"),
			options: defOpts,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want, ok := exp.Cases[tc.name]
			if !ok {
				t.Fatalf("missing expected case %q", tc.name)
			}
			got := Run(tc.text, tc.options, Rules, tc.terms)
			if got.SentenceCount != want.SentenceCount {
				t.Errorf("sentenceCount = %d, want %d", got.SentenceCount, want.SentenceCount)
			}
			if got.Truncated != want.Truncated {
				t.Errorf("truncated = %v, want %v", got.Truncated, want.Truncated)
			}
			if len(got.Issues) != len(want.Issues) {
				t.Fatalf("issues len = %d, want %d\ngot=%+v\nwant=%+v", len(got.Issues), len(want.Issues), got.Issues, want.Issues)
			}
			for i, gi := range got.Issues {
				wi := want.Issues[i]
				if gi.Key != wi.Key || gi.RuleID != wi.RuleID || gi.CheckID != wi.CheckID ||
					gi.UTF16From != wi.From || gi.UTF16To != wi.To ||
					gi.Line != wi.Line || gi.Column != wi.Column ||
					gi.Message != wi.Message || gi.Detail != wi.Detail ||
					gi.Excerpt.Before != wi.Excerpt.Before || gi.Excerpt.Match != wi.Excerpt.Match || gi.Excerpt.After != wi.Excerpt.After {
					t.Errorf("issue[%d] mismatch:\ngot:  %+v\nwant: %+v", i, gi, wi)
				}
				if wi.Replacement == nil {
					if gi.HasReplacement {
						t.Errorf("issue[%d] unexpected replacement %q", i, gi.Replacement)
					}
				} else if !gi.HasReplacement || gi.Replacement != *wi.Replacement {
					t.Errorf("issue[%d] replacement = (%v, %q), want (true, %q)", i, gi.HasReplacement, gi.Replacement, *wi.Replacement)
				}
			}
		})
	}

	t.Run("bulk-and-merge-and-export", func(t *testing.T) {
		bulkSample := strings.Join([]string{
			"# コメント行",
			"橘沙耶\tたちばなさや\t人物\t両方\t橘紗耶/立花沙耶",
			"エルディア, , 地名",
			"サーバ管理課  読みなし  組織  守る",
			"魔導\t\t用語\t揃える\t魔道／魔導",
			"「括弧あり」\tだめ",
			"橘沙耶\t重複",
		}, "\n")
		parsed := ParseTermInputAt(bulkSample, TermScopeProject, 1000)
		if len(parsed.Terms) != len(exp.Bulk.Terms) {
			t.Fatalf("parsed terms = %d, want %d", len(parsed.Terms), len(exp.Bulk.Terms))
		}
		for i, gt := range parsed.Terms {
			wt := exp.Bulk.Terms[i]
			if gt.Surface != wt.Surface || gt.Reading != wt.Reading || string(gt.Kind) != wt.Kind || string(gt.Policy) != wt.Policy || !reflect.DeepEqual(gt.Variants, wt.Variants) {
				t.Errorf("parsed[%d] = %+v, want %+v", i, gt, wt)
			}
		}
		if len(parsed.Rejected) != len(exp.Bulk.Rejected) {
			t.Fatalf("rejected = %+v, want %+v", parsed.Rejected, exp.Bulk.Rejected)
		}
		for i, gr := range parsed.Rejected {
			wr := exp.Bulk.Rejected[i]
			if gr.Line != wr.Line || gr.Reason != wr.Reason {
				t.Errorf("rejected[%d] = %+v, want %+v", i, gr, wr)
			}
		}

		merged := MergeTermsAt([]Term{{
			ID: "old1", Surface: "橘沙耶", Reading: "ふるい", Kind: TermKindOther,
			Variants: []string{"旧"}, Note: "メモ保持", Policy: TermPolicyProtect, Scope: TermScopeProject,
			CreatedAt: 100, UpdatedAt: 100,
		}}, parsed.Terms, 2000)
		if merged.Added != exp.Bulk.Merged.Added || merged.Updated != exp.Bulk.Merged.Updated {
			t.Errorf("merged counts = (%d,%d), want (%d,%d)", merged.Added, merged.Updated, exp.Bulk.Merged.Added, exp.Bulk.Merged.Updated)
		}
		if len(merged.Terms) != len(exp.Bulk.Merged.Terms) {
			t.Fatalf("merged terms len = %d, want %d", len(merged.Terms), len(exp.Bulk.Merged.Terms))
		}
		for i, gt := range merged.Terms {
			wt := exp.Bulk.Merged.Terms[i]
			if gt.Surface != wt.Surface || gt.Reading != wt.Reading || string(gt.Kind) != wt.Kind || string(gt.Policy) != wt.Policy || !reflect.DeepEqual(gt.Variants, wt.Variants) || gt.Note != wt.Note {
				t.Errorf("merged[%d] = %+v, want %+v", i, gt, wt)
			}
		}
		if gotExp := FormatTermsForExport(merged.Terms); gotExp != exp.Bulk.Exported {
			t.Errorf("exported mismatch:\ngot:\n%s\nwant:\n%s", gotExp, exp.Bulk.Exported)
		}
		if ValidateTermSurface("橘沙耶", merged.Terms, "") != exp.Bulk.ValidateDup {
			t.Errorf("validateDup mismatch")
		}
		if ValidateTermSurface("「テスト」", merged.Terms, "") != exp.Bulk.ValidateBracket {
			t.Errorf("validateBracket mismatch")
		}
		if ValidateTermSurface("   ", merged.Terms, "") != exp.Bulk.ValidateEmpty {
			t.Errorf("validateEmpty mismatch")
		}
	})

	t.Run("candidates", func(t *testing.T) {
		sample := strings.Join([]string{
			"｜橘沙耶《たちばなさや》は[エルディア(rb,えるでぃあ)]へ行った。",
			"佐藤さんはエルディアでエルディアを見た。",
			"// コメントのカタカナ語 カタカナ語",
			"カタカナ語は一度だけ。アルカナとアルカナ。",
		}, "\n")
		got := CollectTermCandidates(sample, []Term{{ID: "e1", Surface: "佐藤", Kind: TermKindPerson, Policy: TermPolicyProtect, Scope: TermScopeProject}}, 60)
		if len(got) != len(exp.Candidates) {
			t.Fatalf("candidates = %+v, want %+v", got, exp.Candidates)
		}
		for i, gc := range got {
			wc := exp.Candidates[i]
			if gc.Surface != wc.Surface || gc.Reading != wc.Reading || string(gc.Kind) != wc.Kind || gc.Count != wc.Count || string(gc.Source) != wc.Source {
				t.Errorf("candidate[%d] = %+v, want %+v", i, gc, wc)
			}
		}
	})
}

func TestNormalizeSettingsAndSurrogateOffsets(t *testing.T) {
	s := NormalizeSettings(Settings{
		MaxSentenceLength:    5,
		MaxCommasPerSentence: 99,
		SkipDialogue:         false,
		DisabledRules:        []string{"colloquial", "nonexistent", "colloquial"},
		DisabledChecks:       []string{"notation-variants/width-digits", "bogus"},
	})
	if s.MaxSentenceLength != 20 || s.MaxCommasPerSentence != 12 || s.SkipDialogue {
		t.Fatalf("normalized thresholds = %+v", s)
	}
	if !reflect.DeepEqual(s.DisabledRules, []string{"colloquial"}) {
		t.Fatalf("disabledRules = %v", s.DisabledRules)
	}
	if !reflect.DeepEqual(s.DisabledChecks, []string{"notation-variants/width-digits"}) {
		t.Fatalf("disabledChecks = %v", s.DisabledChecks)
	}

	// Surrogate pair before an issue: rune offset is 1, UTF-16 offset is 2.
	res := Run("😀見れた。", DefaultOptions(), Rules, nil)
	if len(res.Issues) != 1 {
		t.Fatalf("got %d issues", len(res.Issues))
	}
	iss := res.Issues[0]
	if iss.From != 1 || iss.To != 4 {
		t.Errorf("rune range = [%d,%d), want [1,4)", iss.From, iss.To)
	}
	if iss.UTF16From != 2 || iss.UTF16To != 5 || iss.Key != "colloquial:2:見れた" {
		t.Errorf("utf16/key = [%d,%d) %q", iss.UTF16From, iss.UTF16To, iss.Key)
	}
}
