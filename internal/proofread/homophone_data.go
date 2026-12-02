// Code generated from .tmp/tauri-6b8766b-read/src/proofread/homophoneData.ts; DO NOT EDIT.
package proofread

type homophoneVariant struct {
	word  string
	sense string
}

type homophoneCue struct {
	role    string
	word    string
	variant int
}

type homophoneGroup struct {
	id       string
	reading  string
	variants []homophoneVariant
	cues     []homophoneCue
}

var homophoneGroups = []homophoneGroup{
	{
		id: "hoshou", reading: "ほしょう",
		variants: []homophoneVariant{
			{word: "保証", sense: "間違いないと請け合う"},
			{word: "保障", sense: "危険や不利から守る"},
			{word: "補償", sense: "与えた損失を償う"},
		},
		cues: []homophoneCue{
			{role: "前", word: "品質", variant: 0},
			{role: "前", word: "身元", variant: 0},
			{role: "前", word: "動作", variant: 0},
			{role: "前", word: "元本", variant: 0},
			{role: "前", word: "無", variant: 0},
			{role: "後", word: "人", variant: 0},
			{role: "後", word: "書", variant: 0},
			{role: "後", word: "期間", variant: 0},
			{role: "前", word: "安全", variant: 1},
			{role: "前", word: "社会", variant: 1},
			{role: "前", word: "人権", variant: 1},
			{role: "前", word: "生活", variant: 1},
			{role: "前", word: "最低限", variant: 1},
			{role: "前", word: "損害", variant: 2},
			{role: "前", word: "災害", variant: 2},
			{role: "前", word: "被害", variant: 2},
			{role: "前", word: "休業", variant: 2},
			{role: "前", word: "労災", variant: 2},
			{role: "前", word: "遺族", variant: 2},
			{role: "後", word: "金", variant: 2},
		},
	},
	{
		id: "taishou", reading: "たいしょう",
		variants: []homophoneVariant{
			{word: "対象", sense: "働きかけの相手や目標"},
			{word: "対照", sense: "照らし合わせる。違いが際立つ"},
			{word: "対称", sense: "互いにつり合う"},
		},
		cues: []homophoneCue{
			{role: "前", word: "調査", variant: 0},
			{role: "前", word: "課税", variant: 0},
			{role: "前", word: "研究", variant: 0},
			{role: "前", word: "支援", variant: 0},
			{role: "前", word: "販売", variant: 0},
			{role: "前", word: "適用", variant: 0},
			{role: "後", word: "外", variant: 0},
			{role: "後", word: "者", variant: 0},
			{role: "後", word: "年齢", variant: 0},
			{role: "前", word: "好", variant: 1},
			{role: "後", word: "的", variant: 1},
			{role: "後", word: "表", variant: 1},
			{role: "前", word: "左右", variant: 2},
			{role: "前", word: "線", variant: 2},
			{role: "前", word: "点", variant: 2},
		},
	},
	{
		id: "tsuikyuu", reading: "ついきゅう",
		variants: []homophoneVariant{
			{word: "追求", sense: "手に入れようと追い求める"},
			{word: "追究", sense: "どこまでも明らかにしようとする"},
			{word: "追及", sense: "どこまでも問いつめる"},
		},
		cues: []homophoneCue{
			{role: "前", word: "利益", variant: 0},
			{role: "前", word: "利潤", variant: 0},
			{role: "前", word: "幸福", variant: 0},
			{role: "前", word: "理想", variant: 0},
			{role: "前", word: "快適さ", variant: 0},
			{role: "前", word: "真理", variant: 1},
			{role: "前", word: "本質", variant: 1},
			{role: "前", word: "原因", variant: 1},
			{role: "前", word: "学問", variant: 1},
			{role: "前", word: "責任", variant: 2},
			{role: "前", word: "余罪", variant: 2},
			{role: "前", word: "不正", variant: 2},
			{role: "前", word: "疑惑", variant: 2},
		},
	},
	{
		id: "kaihou", reading: "かいほう",
		variants: []homophoneVariant{
			{word: "開放", sense: "開け放つ。制限をなくす"},
			{word: "解放", sense: "縛られていたものを自由にする"},
		},
		cues: []homophoneCue{
			{role: "前", word: "門戸", variant: 0},
			{role: "前", word: "市場", variant: 0},
			{role: "前", word: "校庭", variant: 0},
			{role: "前", word: "全面", variant: 0},
			{role: "前", word: "一般", variant: 0},
			{role: "前", word: "人質", variant: 1},
			{role: "前", word: "束縛", variant: 1},
			{role: "前", word: "奴隷", variant: 1},
			{role: "前", word: "苦痛", variant: 1},
			{role: "前", word: "農奴", variant: 1},
		},
	},
	{
		id: "kanshin", reading: "かんしん",
		variants: []homophoneVariant{
			{word: "関心", sense: "心がひかれて気にかかる"},
			{word: "感心", sense: "立派だと深く思う"},
			{word: "歓心", sense: "うれしいと思う気持ち"},
		},
		cues: []homophoneCue{
			{role: "前", word: "無", variant: 0},
			{role: "後", word: "事", variant: 0},
			{role: "述", word: "持つ", variant: 0},
			{role: "述", word: "寄せる", variant: 0},
			{role: "述", word: "高まる", variant: 0},
			{role: "述", word: "ある", variant: 0},
			{role: "述", word: "薄い", variant: 0},
			{role: "述", word: "する", variant: 1},
			{role: "述", word: "買う", variant: 2},
		},
	},
	{
		id: "kessai", reading: "けっさい",
		variants: []homophoneVariant{
			{word: "決裁", sense: "権限のある人が可否を決める"},
			{word: "決済", sense: "代金の受け渡しを済ませる"},
		},
		cues: []homophoneCue{
			{role: "前", word: "社長", variant: 0},
			{role: "前", word: "上司", variant: 0},
			{role: "前", word: "部長", variant: 0},
			{role: "前", word: "大臣", variant: 0},
			{role: "後", word: "権", variant: 0},
			{role: "前", word: "代金", variant: 1},
			{role: "前", word: "現金", variant: 1},
			{role: "前", word: "カード", variant: 1},
			{role: "前", word: "電子", variant: 1},
			{role: "前", word: "口座", variant: 1},
			{role: "前", word: "即時", variant: 1},
		},
	},
	{
		id: "shuushuu", reading: "しゅうしゅう",
		variants: []homophoneVariant{
			{word: "収拾", sense: "混乱をおさめて片づける"},
			{word: "収集", sense: "集めて取りまとめる"},
		},
		cues: []homophoneCue{
			{role: "前", word: "事態", variant: 0},
			{role: "前", word: "混乱", variant: 0},
			{role: "後", word: "策", variant: 0},
			{role: "前", word: "情報", variant: 1},
			{role: "前", word: "資料", variant: 1},
			{role: "前", word: "切手", variant: 1},
			{role: "前", word: "データ", variant: 1},
			{role: "前", word: "ごみ", variant: 1},
			{role: "前", word: "家庭", variant: 1},
			{role: "後", word: "家", variant: 1},
			{role: "後", word: "癖", variant: 1},
		},
	},
	{
		id: "shoukai", reading: "しょうかい",
		variants: []homophoneVariant{
			{word: "紹介", sense: "間に立って引き合わせる"},
			{word: "照会", sense: "問い合わせて確かめる"},
		},
		cues: []homophoneCue{
			{role: "前", word: "自己", variant: 0},
			{role: "前", word: "友人", variant: 0},
			{role: "前", word: "会社", variant: 0},
			{role: "後", word: "状", variant: 0},
			{role: "前", word: "残高", variant: 1},
			{role: "前", word: "在庫", variant: 1},
			{role: "前", word: "身元", variant: 1},
			{role: "前", word: "信用", variant: 1},
			{role: "後", word: "先", variant: 1},
		},
	},
	{
		id: "shinnyuu", reading: "しんにゅう",
		variants: []homophoneVariant{
			{word: "侵入", sense: "無理に入り込む"},
			{word: "進入", sense: "進んで入っていく"},
		},
		cues: []homophoneCue{
			{role: "前", word: "不法", variant: 0},
			{role: "前", word: "家宅", variant: 0},
			{role: "前", word: "敵", variant: 0},
			{role: "後", word: "者", variant: 0},
			{role: "後", word: "罪", variant: 0},
			{role: "後", word: "経路", variant: 0},
			{role: "前", word: "車両", variant: 1},
			{role: "前", word: "滑走路", variant: 1},
			{role: "後", word: "禁止", variant: 1},
			{role: "後", word: "路", variant: 1},
			{role: "後", word: "灯", variant: 1},
		},
	},
	{
		id: "seisan", reading: "せいさん",
		variants: []homophoneVariant{
			{word: "精算", sense: "金額を細かく計算し直す"},
			{word: "清算", sense: "貸し借りや関係をきれいに始末する"},
		},
		cues: []homophoneCue{
			{role: "前", word: "運賃", variant: 0},
			{role: "前", word: "費用", variant: 0},
			{role: "前", word: "経費", variant: 0},
			{role: "前", word: "交通費", variant: 0},
			{role: "前", word: "旅費", variant: 0},
			{role: "後", word: "機", variant: 0},
			{role: "前", word: "借金", variant: 1},
			{role: "前", word: "過去", variant: 1},
			{role: "前", word: "負債", variant: 1},
			{role: "前", word: "会社", variant: 1},
			{role: "後", word: "人", variant: 1},
		},
	},
	{
		id: "tekisei", reading: "てきせい",
		variants: []homophoneVariant{
			{word: "適正", sense: "適切で正しい"},
			{word: "適性", sense: "そのことに向いた性質"},
		},
		cues: []homophoneCue{
			{role: "後", word: "価格", variant: 0},
			{role: "後", word: "化", variant: 0},
			{role: "後", word: "利潤", variant: 0},
			{role: "後", word: "規模", variant: 0},
			{role: "前", word: "職業", variant: 1},
			{role: "後", word: "検査", variant: 1},
			{role: "後", word: "試験", variant: 1},
		},
	},
	{
		id: "tokuchou", reading: "とくちょう",
		variants: []homophoneVariant{
			{word: "特徴", sense: "ほかと比べて目立つ点"},
			{word: "特長", sense: "ほかより優れている点"},
		},
		cues: []homophoneCue{
			{role: "前", word: "外見", variant: 0},
			{role: "前", word: "身体", variant: 0},
			{role: "前", word: "身体的", variant: 0},
			{role: "後", word: "的", variant: 0},
			{role: "述", word: "生かす", variant: 1},
		},
	},
	{
		id: "youken", reading: "ようけん",
		variants: []homophoneVariant{
			{word: "用件", sense: "伝えるべき用事"},
			{word: "要件", sense: "欠かせない条件"},
		},
		cues: []homophoneCue{
			{role: "述", word: "伝える", variant: 0},
			{role: "述", word: "済ます", variant: 0},
			{role: "述", word: "承る", variant: 0},
			{role: "前", word: "必要", variant: 1},
			{role: "前", word: "成立", variant: 1},
			{role: "前", word: "構成", variant: 1},
			{role: "述", word: "満たす", variant: 1},
			{role: "述", word: "欠く", variant: 1},
			{role: "述", word: "備える", variant: 1},
		},
	},
	{
		id: "hosoku", reading: "ほそく",
		variants: []homophoneVariant{
			{word: "補足", sense: "足りないところを補う"},
			{word: "捕捉", sense: "捕らえる。とらえて把握する"},
		},
		cues: []homophoneCue{
			{role: "後", word: "説明", variant: 0},
			{role: "後", word: "資料", variant: 0},
			{role: "前", word: "レーダー", variant: 1},
			{role: "前", word: "敵機", variant: 1},
			{role: "前", word: "目標", variant: 1},
		},
	},
	{
		id: "katei", reading: "かてい",
		variants: []homophoneVariant{
			{word: "過程", sense: "進んでいく道筋"},
			{word: "課程", sense: "割り当てられた学習の範囲"},
		},
		cues: []homophoneCue{
			{role: "前", word: "成長", variant: 0},
			{role: "前", word: "製造", variant: 0},
			{role: "前", word: "発達", variant: 0},
			{role: "前", word: "思考", variant: 0},
			{role: "前", word: "生産", variant: 0},
			{role: "前", word: "教育", variant: 1},
			{role: "前", word: "修士", variant: 1},
			{role: "前", word: "博士", variant: 1},
			{role: "前", word: "教職", variant: 1},
			{role: "前", word: "専門", variant: 1},
			{role: "後", word: "修了", variant: 1},
		},
	},
	{
		id: "kyousou", reading: "きょうそう",
		variants: []homophoneVariant{
			{word: "競争", sense: "互いに勝とうと争う"},
			{word: "競走", sense: "走って速さを争う"},
		},
		cues: []homophoneCue{
			{role: "前", word: "自由", variant: 0},
			{role: "前", word: "過当", variant: 0},
			{role: "前", word: "価格", variant: 0},
			{role: "前", word: "生存", variant: 0},
			{role: "前", word: "受験", variant: 0},
			{role: "後", word: "力", variant: 0},
			{role: "後", word: "相手", variant: 0},
			{role: "後", word: "率", variant: 0},
			{role: "後", word: "社会", variant: 0},
			{role: "前", word: "障害", variant: 1},
			{role: "前", word: "徒", variant: 1},
		},
	},
	{
		id: "saigo", reading: "さいご",
		variants: []homophoneVariant{
			{word: "最後", sense: "いちばんあと"},
			{word: "最期", sense: "命の終わるとき"},
		},
		cues: []homophoneCue{
			{role: "述", word: "遂げる", variant: 1},
			{role: "述", word: "看取る", variant: 1},
		},
	},
	{
		id: "jittai", reading: "じったい",
		variants: []homophoneVariant{
			{word: "実体", sense: "そのものの本当の中身"},
			{word: "実態", sense: "ありのままの状態"},
		},
		cues: []homophoneCue{
			{role: "後", word: "験", variant: 0},
			{role: "後", word: "調査", variant: 1},
		},
	},
	{
		id: "shoyou", reading: "しょよう",
		variants: []homophoneVariant{
			{word: "所用", sense: "用事"},
			{word: "所要", sense: "必要とすること"},
		},
		cues: []homophoneCue{
			{role: "後", word: "時間", variant: 1},
			{role: "後", word: "日数", variant: 1},
			{role: "後", word: "経費", variant: 1},
		},
	},
	{
		id: "hoken", reading: "ほけん",
		variants: []homophoneVariant{
			{word: "保険", sense: "万一に備える契約"},
			{word: "保健", sense: "健康を保つ"},
		},
		cues: []homophoneCue{
			{role: "前", word: "生命", variant: 0},
			{role: "前", word: "損害", variant: 0},
			{role: "前", word: "自動車", variant: 0},
			{role: "前", word: "火災", variant: 0},
			{role: "前", word: "医療", variant: 0},
			{role: "前", word: "傷害", variant: 0},
			{role: "後", word: "料", variant: 0},
			{role: "後", word: "証", variant: 0},
			{role: "後", word: "会社", variant: 0},
			{role: "後", word: "金", variant: 0},
			{role: "後", word: "契約", variant: 0},
			{role: "後", word: "所", variant: 1},
			{role: "後", word: "室", variant: 1},
			{role: "後", word: "体育", variant: 1},
			{role: "後", word: "師", variant: 1},
			{role: "後", word: "衛生", variant: 1},
		},
	},
	{
		id: "fuyou", reading: "ふよう",
		variants: []homophoneVariant{
			{word: "不用", sense: "使わない"},
			{word: "不要", sense: "必要がない"},
		},
		cues: []homophoneCue{
			{role: "後", word: "品", variant: 0},
			{role: "後", word: "不急", variant: 1},
		},
	},
	{
		id: "henkan", reading: "へんかん",
		variants: []homophoneVariant{
			{word: "変換", sense: "別のものに変える"},
			{word: "返還", sense: "元の持ち主に返す"},
		},
		cues: []homophoneCue{
			{role: "前", word: "漢字", variant: 0},
			{role: "前", word: "かな", variant: 0},
			{role: "前", word: "データ", variant: 0},
			{role: "前", word: "熱", variant: 0},
			{role: "前", word: "電力", variant: 0},
			{role: "前", word: "領土", variant: 1},
			{role: "前", word: "土地", variant: 1},
			{role: "前", word: "敷金", variant: 1},
			{role: "前", word: "保証金", variant: 1},
			{role: "前", word: "沖縄", variant: 1},
			{role: "前", word: "施設", variant: 1},
			{role: "後", word: "請求", variant: 1},
			{role: "後", word: "訴訟", variant: 1},
		},
	},
	{
		id: "kanshou", reading: "かんしょう",
		variants: []homophoneVariant{
			{word: "干渉", sense: "立ち入って口を出す"},
			{word: "鑑賞", sense: "芸術作品を味わう"},
			{word: "観賞", sense: "見て楽しむ"},
		},
		cues: []homophoneCue{
			{role: "前", word: "内政", variant: 0},
			{role: "前", word: "他人", variant: 0},
			{role: "前", word: "音楽", variant: 1},
			{role: "前", word: "映画", variant: 1},
			{role: "前", word: "美術", variant: 1},
			{role: "前", word: "絵画", variant: 1},
			{role: "前", word: "文学", variant: 1},
			{role: "後", word: "眼", variant: 1},
			{role: "後", word: "用", variant: 2},
			{role: "後", word: "魚", variant: 2},
		},
	},
	{
		id: "seichou", reading: "せいちょう",
		variants: []homophoneVariant{
			{word: "成長", sense: "育って大きくなる。規模が増す"},
			{word: "生長", sense: "植物が伸びる"},
		},
		cues: []homophoneCue{
			{role: "前", word: "経済", variant: 0},
			{role: "前", word: "高度", variant: 0},
			{role: "前", word: "急", variant: 0},
			{role: "後", word: "率", variant: 0},
			{role: "後", word: "産業", variant: 0},
			{role: "後", word: "戦略", variant: 0},
		},
	},
	{
		id: "souzou", reading: "そうぞう",
		variants: []homophoneVariant{
			{word: "創造", sense: "新しく作り出す"},
			{word: "想像", sense: "頭の中に思い描く"},
		},
		cues: []homophoneCue{
			{role: "後", word: "性", variant: 0},
			{role: "後", word: "主", variant: 0},
			{role: "後", word: "上", variant: 1},
			{role: "後", word: "図", variant: 1},
		},
	},
	{
		id: "idou", reading: "いどう",
		variants: []homophoneVariant{
			{word: "移動", sense: "位置を変える"},
			{word: "異動", sense: "地位や勤務が変わる"},
		},
		cues: []homophoneCue{
			{role: "後", word: "距離", variant: 0},
			{role: "後", word: "手段", variant: 0},
			{role: "後", word: "販売", variant: 0},
			{role: "後", word: "時間", variant: 0},
			{role: "前", word: "人事", variant: 1},
			{role: "前", word: "定期", variant: 1},
		},
	},
	{
		id: "kaitou", reading: "かいとう",
		variants: []homophoneVariant{
			{word: "回答", sense: "問い合わせに返事をする"},
			{word: "解答", sense: "問題を解いて答えを出す"},
		},
		cues: []homophoneCue{
			{role: "後", word: "書", variant: 0},
			{role: "後", word: "率", variant: 0},
			{role: "前", word: "模範", variant: 1},
			{role: "前", word: "正", variant: 1},
			{role: "後", word: "用紙", variant: 1},
			{role: "後", word: "欄", variant: 1},
		},
	},
	{
		id: "shuuryou", reading: "しゅうりょう",
		variants: []homophoneVariant{
			{word: "修了", sense: "決められた課程を終える"},
			{word: "終了", sense: "物事が終わる"},
		},
		cues: []homophoneCue{
			{role: "後", word: "証書", variant: 0},
			{role: "後", word: "生", variant: 0},
			{role: "前", word: "試合", variant: 1},
			{role: "前", word: "業務", variant: 1},
			{role: "前", word: "受付", variant: 1},
			{role: "前", word: "取引", variant: 1},
		},
	},
	{
		id: "seisaku", reading: "せいさく",
		variants: []homophoneVariant{
			{word: "制作", sense: "作品を作る"},
			{word: "製作", sense: "道具や品物を作る"},
		},
		cues: []homophoneCue{
			{role: "前", word: "番組", variant: 0},
			{role: "前", word: "映像", variant: 0},
			{role: "前", word: "美術", variant: 0},
			{role: "前", word: "作品", variant: 0},
			{role: "前", word: "機械", variant: 1},
			{role: "前", word: "部品", variant: 1},
			{role: "前", word: "金型", variant: 1},
			{role: "前", word: "工業", variant: 1},
		},
	},
	{
		id: "shiji", reading: "しじ",
		variants: []homophoneVariant{
			{word: "指示", sense: "こうせよとさし示す"},
			{word: "支持", sense: "賛成して後押しする"},
		},
		cues: []homophoneCue{
			{role: "後", word: "書", variant: 0},
			{role: "後", word: "通り", variant: 0},
			{role: "後", word: "待ち", variant: 0},
			{role: "後", word: "率", variant: 1},
			{role: "後", word: "母体", variant: 1},
			{role: "後", word: "政党", variant: 1},
		},
	},
	{
		id: "taisei", reading: "たいせい",
		variants: []homophoneVariant{
			{word: "体制", sense: "組織や社会の仕組み"},
			{word: "態勢", sense: "物事に対する身構え"},
			{word: "体勢", sense: "体の構え"},
			{word: "大勢", sense: "おおよその形勢"},
		},
		cues: []homophoneCue{
			{role: "前", word: "政治", variant: 0},
			{role: "前", word: "支配", variant: 0},
			{role: "前", word: "独裁", variant: 0},
			{role: "前", word: "資本主義", variant: 0},
			{role: "前", word: "官僚", variant: 0},
			{role: "前", word: "迎撃", variant: 1},
			{role: "前", word: "厳戒", variant: 1},
			{role: "述", word: "崩す", variant: 2},
			{role: "述", word: "整える", variant: 2},
			{role: "述", word: "決する", variant: 3},
		},
	},
	{
		id: "kousei", reading: "こうせい",
		variants: []homophoneVariant{
			{word: "構成", sense: "組み立てて全体をつくる"},
			{word: "校正", sense: "文字の誤りを正す"},
			{word: "更生", sense: "立ち直る"},
			{word: "厚生", sense: "暮らしを豊かにする"},
		},
		cues: []homophoneCue{
			{role: "後", word: "員", variant: 0},
			{role: "後", word: "要素", variant: 0},
			{role: "後", word: "比", variant: 0},
			{role: "後", word: "刷", variant: 1},
			{role: "後", word: "記号", variant: 1},
			{role: "前", word: "自力", variant: 2},
			{role: "後", word: "保護", variant: 2},
			{role: "後", word: "施設", variant: 2},
			{role: "前", word: "福利", variant: 3},
			{role: "後", word: "労働省", variant: 3},
			{role: "後", word: "年金", variant: 3},
		},
	},
	{
		id: "shuuchi", reading: "しゅうち",
		variants: []homophoneVariant{
			{word: "周知", sense: "広く知れ渡らせる"},
			{word: "衆知", sense: "多くの人の知恵"},
		},
		cues: []homophoneCue{
			{role: "後", word: "徹底", variant: 0},
			{role: "後", word: "事実", variant: 0},
			{role: "述", word: "集める", variant: 1},
		},
	},
	{
		id: "ishi", reading: "いし",
		variants: []homophoneVariant{
			{word: "意思", sense: "何かをしようとする考え"},
			{word: "意志", sense: "やり遂げようとする気持ち"},
		},
		cues: []homophoneCue{
			{role: "後", word: "表示", variant: 0},
			{role: "後", word: "疎通", variant: 0},
			{role: "後", word: "決定", variant: 0},
			{role: "後", word: "能力", variant: 0},
			{role: "後", word: "薄弱", variant: 1},
		},
	},
}
