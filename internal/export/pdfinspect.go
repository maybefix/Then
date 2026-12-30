package export

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
)

// PDFPageInfo holds physical page dimensions and blank detection metadata for a
// single page in a generated PDF.
type PDFPageInfo struct {
	Number           int     `json:"number"` // 1-based physical page index
	WidthPt          float64 `json:"widthPt"`
	HeightPt         float64 `json:"heightPt"`
	WidthMm          float64 `json:"widthMm"`
	HeightMm         float64 `json:"heightMm"`
	IsBlankCandidate bool    `json:"isBlankCandidate,omitempty"`
}

// PDFDimensionMismatch records a page whose physical MediaBox differs from the
// expected or majority page size beyond tolerance.
type PDFDimensionMismatch struct {
	Page     int     `json:"page"` // 1-based
	WidthMm  float64 `json:"widthMm"`
	HeightMm float64 `json:"heightMm"`
}

// PDFFontInfo describes one font referenced in the PDF.
type PDFFontInfo struct {
	BaseFont    string `json:"baseFont"`
	DisplayName string `json:"displayName"`
	Subtype     string `json:"subtype"`
	Embedded    bool   `json:"embedded"`
	Subset      bool   `json:"subset"`
	Pages       []int  `json:"pages,omitempty"`
}

// PDFInspection summarizes preflight inspection of a generated PDF byte stream.
type PDFInspection struct {
	PageCount           int                    `json:"pageCount"`
	Pages               []PDFPageInfo          `json:"pages"`
	ExpectedWidthMm     float64                `json:"expectedWidthMm,omitempty"`
	ExpectedHeightMm    float64                `json:"expectedHeightMm,omitempty"`
	DimensionMismatches []PDFDimensionMismatch `json:"dimensionMismatches,omitempty"`
	Fonts               []PDFFontInfo          `json:"fonts,omitempty"`
	UnembeddedFonts     []string               `json:"unembeddedFonts,omitempty"`
	BlankCandidatePages []int                  `json:"blankCandidatePages,omitempty"`
	UncheckedItems      []string               `json:"uncheckedItems,omitempty"`
}

// InspectPDF parses pdfBytes and inspects its physical page count, page
// dimensions, font embedding (including subset embedding), and blank page
// candidates. When expectedWidthMm and expectedHeightMm are positive, page
// dimensions are compared against them (otherwise against page 1).
func InspectPDF(pdfBytes []byte, expectedWidthMm, expectedHeightMm float64) (PDFInspection, error) {
	var res PDFInspection
	res.ExpectedWidthMm = expectedWidthMm
	res.ExpectedHeightMm = expectedHeightMm

	if len(pdfBytes) < 8 || !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		return res, errors.New("PDFヘッダーが見つかりません")
	}

	p := &pdfParser{
		data:      pdfBytes,
		xref:      map[int]pdfXRefEntry{},
		objCache:  map[int]pdfObj{},
		objStm:    map[int]map[int][]byte{},
		unchecked: map[string]bool{},
	}

	if err := p.loadXRef(); err != nil {
		// Fallback to direct object scanning so minor xref damage can still be diagnosed.
		p.addUnchecked("相互参照表の読み取りに問題がありました: " + err.Error())
		p.scanObjectsFallback()
		if p.rootRef == 0 {
			return res, fmt.Errorf("PDFの構造を読み取れませんでした: %w", err)
		}
	}

	if p.encrypted {
		p.addUnchecked("PDFが暗号化されているため、一部項目（フォント・内容ストリーム等）を完全に検査できません")
	}

	rootObj, err := p.resolveRef(p.rootRef)
	if err != nil {
		return res, fmt.Errorf("PDFのルート辞書を読み取れませんでした: %w", err)
	}
	rootDict, ok := rootObj.(pdfDict)
	if !ok {
		return res, errors.New("PDFのルートオブジェクトが辞書ではありません")
	}
	pagesRef, ok := rootDict["Pages"].(pdfRef)
	if !ok {
		return res, errors.New("PDFのページツリー(/Pages)が見つかりません")
	}

	var pageNodes []pdfResolvedPage
	visited := map[int]bool{}
	if err := p.collectPages(pagesRef.num, nil, nil, 0, visited, &pageNodes); err != nil {
		return res, fmt.Errorf("ページ一覧を取得できませんでした: %w", err)
	}
	if len(pageNodes) == 0 {
		return res, errors.New("PDFにページが含まれていません")
	}

	res.PageCount = len(pageNodes)
	res.Pages = make([]PDFPageInfo, 0, len(pageNodes))

	fontMap := map[string]*PDFFontInfo{}
	fontOrder := []string{}

	for idx, pn := range pageNodes {
		pageNum := idx + 1
		wPt, hPt, okDim := p.resolvePageDimsPt(pn.dict, pn.inheritedMediaBox, pn.inheritedRotate)
		if !okDim {
			p.addUnchecked(fmt.Sprintf("%dページ目の用紙寸法(/MediaBox)を取得できませんでした", pageNum))
		}
		wMm := wPt * 25.4 / 72.0
		hMm := hPt * 25.4 / 72.0

		isBlank := p.isPageBlankCandidate(pn.dict, pageNum)
		if isBlank {
			res.BlankCandidatePages = append(res.BlankCandidatePages, pageNum)
		}
		res.Pages = append(res.Pages, PDFPageInfo{
			Number:           pageNum,
			WidthPt:          wPt,
			HeightPt:         hPt,
			WidthMm:          math.Round(wMm*100) / 100,
			HeightMm:         math.Round(hMm*100) / 100,
			IsBlankCandidate: isBlank,
		})

		resDict := pn.inheritedResources
		if rawRes, exists := pn.dict["Resources"]; exists {
			if resolved, err := p.resolveObj(rawRes); err == nil {
				if d, ok := resolved.(pdfDict); ok {
					resDict = d
				}
			} else {
				p.addUnchecked(fmt.Sprintf("%dページ目のリソース辞書を読み取れませんでした", pageNum))
			}
		}
		if resDict != nil {
			seenRes := map[int]bool{}
			p.collectFontsFromResources(resDict, pageNum, seenRes, fontMap, &fontOrder)
		}
	}

	// Check page dimensions against expected or page 1 baseline.
	refW, refH := expectedWidthMm, expectedHeightMm
	if refW <= 0 || refH <= 0 {
		for _, pg := range res.Pages {
			if pg.WidthMm > 0 && pg.HeightMm > 0 {
				refW, refH = pg.WidthMm, pg.HeightMm
				break
			}
		}
	}
	if refW > 0 && refH > 0 {
		const tolMm = 0.6
		for _, pg := range res.Pages {
			if pg.WidthMm <= 0 || pg.HeightMm <= 0 {
				continue
			}
			if math.Abs(pg.WidthMm-refW) > tolMm || math.Abs(pg.HeightMm-refH) > tolMm {
				res.DimensionMismatches = append(res.DimensionMismatches, PDFDimensionMismatch{
					Page:     pg.Number,
					WidthMm:  pg.WidthMm,
					HeightMm: pg.HeightMm,
				})
			}
		}
	}

	for _, key := range fontOrder {
		fi := fontMap[key]
		sort.Ints(fi.Pages)
		res.Fonts = append(res.Fonts, *fi)
		if !fi.Embedded {
			res.UnembeddedFonts = append(res.UnembeddedFonts, fi.DisplayName)
		}
	}
	if len(p.unchecked) > 0 {
		for msg := range p.unchecked {
			res.UncheckedItems = append(res.UncheckedItems, msg)
		}
		sort.Strings(res.UncheckedItems)
	}

	return res, nil
}

// DetectFontSubstitution reports whether requestedFont appears to have been
// substituted by other fonts in the inspected PDF.
func DetectFontSubstitution(requestedFont string, fonts []PDFFontInfo) (substituted bool, actualNames []string) {
	req := strings.TrimSpace(requestedFont)
	if req == "" || len(fonts) == 0 {
		return false, nil
	}
	reqKeys := normalizedFontAliases(req)
	seen := map[string]bool{}
	for _, f := range fonts {
		name := strings.TrimSpace(f.DisplayName)
		if name == "" {
			name = strings.TrimSpace(f.BaseFont)
		}
		if name == "" {
			continue
		}
		if !seen[name] {
			seen[name] = true
			actualNames = append(actualNames, name)
		}
		for fk := range normalizedFontAliases(name) {
			if reqKeys[fk] {
				return false, actualNames
			}
		}
	}
	if len(actualNames) == 0 {
		return false, nil
	}
	return true, actualNames
}

var fontAliasGroups = [][]string{
	{"notoserifcjkjp", "源ノ明朝", "sourcehanserifjp", "sourcehanserif"},
	{"notosanscjkjp", "源ノ角ゴシック", "sourcehansansjp", "sourcehansans"},
	{"yumincho", "游明朝", "yumin"},
	{"yugothic", "游ゴシック", "yugoth", "yugothicui"},
	{"bizudmincho", "bizud明朝"},
	{"bizudpmincho", "bizudp明朝"},
	{"bizudgothic", "bizudゴシック"},
	{"bizudpgothic", "bizudpゴシック"},
	{"hiraginominchopron", "hiraginominchopro", "ヒラギノ明朝pron", "ヒラギノ明朝pro", "hiraminpron", "hiraminpro"},
	{"hiraginosans", "hiraginokakugothicpron", "hiraginokakugothicpro", "ヒラギノ角ゴシック", "ヒラギノ角ゴpron", "hirakakupron"},
	{"msmincho", "ms明朝", "ｍｓ明朝"},
	{"mspmincho", "msp明朝", "ｍｓｐ明朝"},
	{"msgothic", "msゴシック", "ｍｓゴシック"},
	{"mspgothic", "mspゴシック", "ｍｓｐゴシック"},
	{"meiryo", "メイリオ", "meiryoui"},
	{"ipaexmincho", "ipaex明朝"},
	{"ipaexgothic", "ipaexゴシック"},
	{"ipamincho", "ipa明朝"},
	{"ipagothic", "ipaゴシック"},
	{"shipporimincho", "しっぽり明朝"},
	{"kleeone", "クレーone"},
	{"zenoldmincho", "zenオールド明朝"},
	{"genryumin", "源流明朝"},
	{"genjyuumgothic", "源柔ゴシック"},
}

func normalizeFontToken(name string) string {
	s := strings.TrimSpace(name)
	// Strip subset tag if still present.
	if len(s) > 7 && s[6] == '+' && isSubsetTag(s[:6]) {
		s = s[7:]
	}
	// Strip comma-separated style suffixes like ",Bold" or "-Regular".
	if idx := strings.IndexByte(s, ','); idx > 0 {
		s = s[:idx]
	}
	s = strings.ToLower(s)
	// Normalize fullwidth ASCII letters/digits to halfwidth.
	var b strings.Builder
	for _, r := range s {
		if r >= 'Ａ' && r <= 'Ｚ' {
			r = r - 'Ａ' + 'a'
		} else if r >= 'ａ' && r <= 'ｚ' {
			r = r - 'ａ' + 'a'
		} else if r >= '０' && r <= '９' {
			r = r - '０' + '0'
		}
		if r == ' ' || r == '\t' || r == '-' || r == '_' || r == '　' {
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	for _, suffix := range []string{
		"regular", "medium", "demibold", "semibold", "extrabold", "ultrabold",
		"bold", "light", "extralight", "ultralight", "thin", "heavy", "black",
		"italic", "oblique", "normal", "roman", "mt", "std", "stdn",
		"w0", "w1", "w2", "w3", "w4", "w5", "w6", "w7", "w8", "w9",
	} {
		if len(out) > len(suffix)+2 && strings.HasSuffix(out, suffix) {
			out = strings.TrimSuffix(out, suffix)
		}
	}
	return out
}

func normalizedFontAliases(name string) map[string]bool {
	tok := normalizeFontToken(name)
	out := map[string]bool{}
	if tok == "" {
		return out
	}
	out[tok] = true
	for _, grp := range fontAliasGroups {
		matched := false
		for _, item := range grp {
			nt := normalizeFontToken(item)
			if nt == tok || (len(nt) >= 4 && strings.HasPrefix(tok, nt)) || (len(tok) >= 4 && strings.HasPrefix(nt, tok)) {
				matched = true
				break
			}
		}
		if matched {
			for _, item := range grp {
				if nt := normalizeFontToken(item); nt != "" {
					out[nt] = true
				}
			}
		}
	}
	return out
}

func isSubsetTag(s string) bool {
	if len(s) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		if s[i] < 'A' || s[i] > 'Z' {
			return false
		}
	}
	return true
}

func splitSubsetFontName(baseFont string) (display string, subset bool) {
	s := strings.TrimPrefix(strings.TrimSpace(baseFont), "/")
	if len(s) > 7 && s[6] == '+' && isSubsetTag(s[:6]) {
		return s[7:], true
	}
	return s, false
}

// --- Minimal Pure-Go PDF Object & XRef Parser ---

type pdfObj any

type pdfName string
type pdfRef struct {
	num int
	gen int
}
type pdfDict map[string]pdfObj
type pdfArray []pdfObj
type pdfStream struct {
	dict pdfDict
	raw  []byte
}

type pdfXRefEntry struct {
	kind   int   // 1 = uncompressed offset, 2 = object stream
	offset int64 // file offset (kind 1) or objstm num (kind 2)
	index  int   // gen (kind 1) or index in objstm (kind 2)
}

type pdfResolvedPage struct {
	objNum             int
	dict               pdfDict
	inheritedMediaBox  pdfArray
	inheritedResources pdfDict
	inheritedRotate    int
}

type pdfParser struct {
	data      []byte
	xref      map[int]pdfXRefEntry
	objCache  map[int]pdfObj
	objStm    map[int]map[int][]byte
	rootRef   int
	encrypted bool
	unchecked map[string]bool
}

func (p *pdfParser) addUnchecked(msg string) {
	if msg != "" {
		p.unchecked[msg] = true
	}
}

func (p *pdfParser) loadXRef() error {
	tailStart := len(p.data) - 4096
	if tailStart < 0 {
		tailStart = 0
	}
	tail := p.data[tailStart:]
	idx := bytes.LastIndex(tail, []byte("startxref"))
	if idx < 0 {
		return errors.New("startxrefが見つかりません")
	}
	pos := tailStart + idx + len("startxref")
	pos = skipPDFWS(p.data, pos)
	offsetStr, _ := readPDFToken(p.data, pos)
	offset, err := strconv.ParseInt(offsetStr, 10, 64)
	if err != nil || offset < 0 || offset >= int64(len(p.data)) {
		return fmt.Errorf("startxrefオフセットが不正です (%q)", offsetStr)
	}

	seenOffsets := map[int64]bool{}
	cur := offset
	for cur > 0 && !seenOffsets[cur] {
		seenOffsets[cur] = true
		prev, err := p.parseXRefAt(int(cur))
		if err != nil {
			return err
		}
		cur = prev
	}
	if p.rootRef == 0 {
		return errors.New("トレーラーに/Rootが見つかりません")
	}
	return nil
}

func (p *pdfParser) parseXRefAt(pos int) (int64, error) {
	pos = skipPDFWS(p.data, pos)
	if pos >= len(p.data) {
		return 0, errors.New("xref位置がファイル末尾を超えています")
	}
	if bytes.HasPrefix(p.data[pos:], []byte("xref")) && (pos+4 >= len(p.data) || isPDFDelimOrWS(p.data[pos+4])) {
		return p.parseXRefTable(pos + 4)
	}
	// PDF 1.5+ cross-reference stream object.
	return p.parseXRefStream(pos)
}

func (p *pdfParser) parseXRefTable(pos int) (int64, error) {
	for {
		pos = skipPDFWS(p.data, pos)
		if pos >= len(p.data) {
			return 0, errors.New("xrefテーブルの途中でファイルが終了しました")
		}
		tok, next := readPDFToken(p.data, pos)
		if tok == "trailer" {
			pos = next
			break
		}
		startNum, err1 := strconv.Atoi(tok)
		countTok, next2 := readPDFToken(p.data, next)
		count, err2 := strconv.Atoi(countTok)
		if err1 != nil || err2 != nil || count < 0 {
			return 0, fmt.Errorf("xrefサブセクションが不正です (%q %q)", tok, countTok)
		}
		pos = next2
		for i := 0; i < count; i++ {
			offTok, p1 := readPDFToken(p.data, pos)
			genTok, p2 := readPDFToken(p.data, p1)
			flagTok, p3 := readPDFToken(p.data, p2)
			pos = p3
			if flagTok == "n" {
				objNum := startNum + i
				if _, exists := p.xref[objNum]; !exists {
					off, errOff := strconv.ParseInt(offTok, 10, 64)
					gen, _ := strconv.Atoi(genTok)
					if errOff == nil && off > 0 {
						p.xref[objNum] = pdfXRefEntry{kind: 1, offset: off, index: gen}
					}
				}
			}
		}
	}

	obj, _, err := parsePDFValue(p.data, pos)
	if err != nil {
		return 0, fmt.Errorf("trailer辞書の解析に失敗しました: %w", err)
	}
	trailer, ok := obj.(pdfDict)
	if !ok {
		return 0, errors.New("trailerが辞書ではありません")
	}
	p.captureTrailerMeta(trailer)

	if xrefStm, ok := pdfInt(trailer["XRefStm"]); ok && xrefStm > 0 {
		_, _ = p.parseXRefStream(int(xrefStm))
	}
	if prev, ok := pdfInt(trailer["Prev"]); ok && prev > 0 {
		return prev, nil
	}
	return 0, nil
}

func (p *pdfParser) parseXRefStream(pos int) (int64, error) {
	_, _, val, _, err := parsePDFIndirectObj(p.data, pos)
	if err != nil {
		return 0, fmt.Errorf("XRefストリームの解析に失敗しました: %w", err)
	}
	stm, ok := val.(pdfStream)
	if !ok {
		return 0, errors.New("XRefオブジェクトがストリームではありません")
	}
	p.captureTrailerMeta(stm.dict)

	decoded, err := decodePDFStream(stm)
	if err != nil {
		return 0, fmt.Errorf("XRefストリームの展開に失敗しました: %w", err)
	}

	wArr, ok := stm.dict["W"].(pdfArray)
	if !ok || len(wArr) != 3 {
		return 0, errors.New("XRefストリームの/Wが不正です")
	}
	w0, _ := pdfInt(wArr[0])
	w1, _ := pdfInt(wArr[1])
	w2, _ := pdfInt(wArr[2])
	entrySize := int(w0 + w1 + w2)
	if entrySize <= 0 {
		return 0, errors.New("XRefストリームのエントリ幅が0です")
	}

	var ranges [][2]int
	if idxArr, ok := stm.dict["Index"].(pdfArray); ok && len(idxArr) >= 2 {
		for i := 0; i+1 < len(idxArr); i += 2 {
			s, _ := pdfInt(idxArr[i])
			c, _ := pdfInt(idxArr[i+1])
			ranges = append(ranges, [2]int{int(s), int(c)})
		}
	} else {
		sz, _ := pdfInt(stm.dict["Size"])
		ranges = append(ranges, [2]int{0, int(sz)})
	}

	off := 0
	for _, r := range ranges {
		for i := 0; i < r[1]; i++ {
			if off+entrySize > len(decoded) {
				break
			}
			f0 := int64(1)
			if w0 > 0 {
				f0 = readBigEndianInt(decoded[off : off+int(w0)])
			}
			f1 := readBigEndianInt(decoded[off+int(w0) : off+int(w0+w1)])
			f2 := readBigEndianInt(decoded[off+int(w0+w1) : off+entrySize])
			off += entrySize

			objNum := r[0] + i
			if _, exists := p.xref[objNum]; exists {
				continue
			}
			switch f0 {
			case 1:
				if f1 > 0 {
					p.xref[objNum] = pdfXRefEntry{kind: 1, offset: f1, index: int(f2)}
				}
			case 2:
				p.xref[objNum] = pdfXRefEntry{kind: 2, offset: f1, index: int(f2)}
			}
		}
	}

	if prev, ok := pdfInt(stm.dict["Prev"]); ok && prev > 0 {
		return prev, nil
	}
	return 0, nil
}

func (p *pdfParser) captureTrailerMeta(d pdfDict) {
	if p.rootRef == 0 {
		if r, ok := d["Root"].(pdfRef); ok {
			p.rootRef = r.num
		}
	}
	if _, hasEnc := d["Encrypt"]; hasEnc {
		p.encrypted = true
	}
}

func (p *pdfParser) scanObjectsFallback() {
	// Scan for "N G obj" definitions and catalog/trailer dictionaries.
	data := p.data
	for i := 0; i < len(data); i++ {
		if i > 0 && !isPDFWS(data[i-1]) {
			continue
		}
		if data[i] < '0' || data[i] > '9' {
			continue
		}
		num, _, val, next, err := parsePDFIndirectObj(data, i)
		if err != nil {
			continue
		}
		p.xref[num] = pdfXRefEntry{kind: 1, offset: int64(i)}
		p.objCache[num] = val
		if d, ok := val.(pdfDict); ok {
			if nm, ok := d["Type"].(pdfName); ok && nm == "Catalog" && p.rootRef == 0 {
				p.rootRef = num
			}
		}
		if next > i {
			i = next - 1
		}
	}
}

func (p *pdfParser) resolveObj(obj pdfObj) (pdfObj, error) {
	seen := map[int]bool{}
	for {
		ref, ok := obj.(pdfRef)
		if !ok {
			return obj, nil
		}
		if seen[ref.num] {
			return nil, fmt.Errorf("循環参照 (%d 0 R)", ref.num)
		}
		seen[ref.num] = true
		next, err := p.resolveRef(ref.num)
		if err != nil {
			return nil, err
		}
		obj = next
	}
}

func (p *pdfParser) resolveRef(num int) (pdfObj, error) {
	if cached, ok := p.objCache[num]; ok {
		return cached, nil
	}
	entry, ok := p.xref[num]
	if !ok {
		return nil, fmt.Errorf("オブジェクト %d が見つかりません", num)
	}
	var val pdfObj
	var err error
	switch entry.kind {
	case 1:
		_, _, val, _, err = parsePDFIndirectObj(p.data, int(entry.offset))
	case 2:
		val, err = p.resolveFromObjStm(int(entry.offset), num)
	default:
		return nil, fmt.Errorf("未対応のxrefエントリ種別 %d", entry.kind)
	}
	if err != nil {
		return nil, err
	}
	p.objCache[num] = val
	return val, nil
}

func (p *pdfParser) resolveFromObjStm(stmNum, targetNum int) (pdfObj, error) {
	objs, ok := p.objStm[stmNum]
	if !ok {
		rawObj, err := p.resolveRef(stmNum)
		if err != nil {
			return nil, err
		}
		stm, ok := rawObj.(pdfStream)
		if !ok {
			return nil, fmt.Errorf("ObjStm %d がストリームではありません", stmNum)
		}
		decoded, err := decodePDFStream(stm)
		if err != nil {
			return nil, err
		}
		n, _ := pdfInt(stm.dict["N"])
		first, _ := pdfInt(stm.dict["First"])
		if n < 0 || first < 0 || int(first) > len(decoded) {
			return nil, fmt.Errorf("ObjStm %d のヘッダーが不正です", stmNum)
		}
		type pair struct {
			num int
			off int
		}
		pairs := make([]pair, 0, n)
		pos := 0
		for i := 0; i < int(n); i++ {
			t1, p1 := readPDFToken(decoded, pos)
			t2, p2 := readPDFToken(decoded, p1)
			pos = p2
			onum, e1 := strconv.Atoi(t1)
			ooff, e2 := strconv.Atoi(t2)
			if e1 != nil || e2 != nil {
				break
			}
			pairs = append(pairs, pair{num: onum, off: ooff})
		}
		objs = map[int][]byte{}
		for i, pr := range pairs {
			start := int(first) + pr.off
			end := len(decoded)
			if i+1 < len(pairs) {
				nextStart := int(first) + pairs[i+1].off
				if nextStart > start && nextStart <= len(decoded) {
					end = nextStart
				}
			}
			if start >= 0 && start <= end && end <= len(decoded) {
				objs[pr.num] = decoded[start:end]
			}
		}
		p.objStm[stmNum] = objs
	}
	rawSlice, ok := objs[targetNum]
	if !ok {
		return nil, fmt.Errorf("ObjStm %d 内にオブジェクト %d が見つかりません", stmNum, targetNum)
	}
	val, _, err := parsePDFValue(rawSlice, 0)
	return val, err
}

func (p *pdfParser) collectPages(objNum int, inhMediaBox pdfArray, inhResources pdfDict, inhRotate int, visited map[int]bool, out *[]pdfResolvedPage) error {
	if visited[objNum] {
		return nil
	}
	visited[objNum] = true

	raw, err := p.resolveRef(objNum)
	if err != nil {
		return err
	}
	dict, ok := raw.(pdfDict)
	if !ok {
		return fmt.Errorf("ページノード %d が辞書ではありません", objNum)
	}

	mediaBox := inhMediaBox
	if mbRaw, ok := dict["MediaBox"]; ok {
		if mbObj, err := p.resolveObj(mbRaw); err == nil {
			if arr, ok := mbObj.(pdfArray); ok && len(arr) >= 4 {
				mediaBox = arr
			}
		}
	}
	resources := inhResources
	if resRaw, ok := dict["Resources"]; ok {
		if resObj, err := p.resolveObj(resRaw); err == nil {
			if d, ok := resObj.(pdfDict); ok {
				resources = d
			}
		}
	}
	rotate := inhRotate
	if rotRaw, ok := dict["Rotate"]; ok {
		if rot, ok := pdfInt(rotRaw); ok {
			rotate = int(rot)
		}
	}

	typ, _ := dict["Type"].(pdfName)
	if typ == "Pages" || dict["Kids"] != nil {
		kidsObj, err := p.resolveObj(dict["Kids"])
		if err != nil {
			return err
		}
		kids, ok := kidsObj.(pdfArray)
		if !ok {
			return fmt.Errorf("/Pages %d の/Kidsが配列ではありません", objNum)
		}
		for _, k := range kids {
			ref, ok := k.(pdfRef)
			if !ok {
				continue
			}
			if err := p.collectPages(ref.num, mediaBox, resources, rotate, visited, out); err != nil {
				return err
			}
		}
		return nil
	}

	*out = append(*out, pdfResolvedPage{
		objNum:             objNum,
		dict:               dict,
		inheritedMediaBox:  mediaBox,
		inheritedResources: resources,
		inheritedRotate:    rotate,
	})
	return nil
}

func (p *pdfParser) resolvePageDimsPt(dict pdfDict, inhMediaBox pdfArray, inhRotate int) (float64, float64, bool) {
	mb := inhMediaBox
	if raw, ok := dict["MediaBox"]; ok {
		if resolved, err := p.resolveObj(raw); err == nil {
			if arr, ok := resolved.(pdfArray); ok && len(arr) >= 4 {
				mb = arr
			}
		}
	}
	if len(mb) < 4 {
		return 0, 0, false
	}
	x0, ok0 := pdfFloat(mb[0])
	y0, ok1 := pdfFloat(mb[1])
	x1, ok2 := pdfFloat(mb[2])
	y1, ok3 := pdfFloat(mb[3])
	if !ok0 || !ok1 || !ok2 || !ok3 {
		return 0, 0, false
	}
	unit := 1.0
	if uu, ok := dict["UserUnit"]; ok {
		if v, ok := pdfFloat(uu); ok && v > 0 {
			unit = v
		}
	}
	w := math.Abs(x1-x0) * unit
	h := math.Abs(y1-y0) * unit
	rot := inhRotate
	if rawRot, ok := dict["Rotate"]; ok {
		if r, ok := pdfInt(rawRot); ok {
			rot = int(r)
		}
	}
	rot = ((rot % 360) + 360) % 360
	if rot == 90 || rot == 270 {
		w, h = h, w
	}
	return w, h, true
}

func (p *pdfParser) isPageBlankCandidate(dict pdfDict, pageNum int) bool {
	raw, exists := dict["Contents"]
	if !exists {
		return true
	}
	resolved, err := p.resolveObj(raw)
	if err != nil {
		p.addUnchecked(fmt.Sprintf("%dページ目の内容ストリームを読み取れませんでした", pageNum))
		return false
	}
	var streams []pdfStream
	switch v := resolved.(type) {
	case pdfStream:
		streams = append(streams, v)
	case pdfArray:
		for _, item := range v {
			if so, err := p.resolveObj(item); err == nil {
				if stm, ok := so.(pdfStream); ok {
					streams = append(streams, stm)
				}
			}
		}
	default:
		return false
	}
	if len(streams) == 0 {
		return true
	}
	hasVisibleContent := false
	for _, stm := range streams {
		data, err := decodePDFStream(stm)
		if err != nil {
			p.addUnchecked(fmt.Sprintf("%dページ目の内容ストリームを展開できませんでした", pageNum))
			return false
		}
		if contentStreamHasMarks(data) {
			hasVisibleContent = true
			break
		}
	}
	return !hasVisibleContent
}

// contentStreamHasMarks checks whether a PDF page content stream executes text,
// XObject, shading, or non-trivial path painting operations (ignoring simple
// full-page white background fills emitted by Chromium/Skia).
func contentStreamHasMarks(data []byte) bool {
	s := string(data)
	// Fast path: text or image/form XObject or shading operators.
	pos := 0
	for pos < len(data) {
		pos = skipPDFWS(data, pos)
		if pos >= len(data) {
			break
		}
		b := data[pos]
		if b == '(' {
			pos = skipPDFLiteralString(data, pos)
			continue
		}
		if b == '<' {
			if pos+1 < len(data) && data[pos+1] == '<' {
				pos += 2
				continue
			}
			pos = skipPDFHexString(data, pos)
			continue
		}
		if b == '[' || b == ']' || b == '>' {
			pos++
			continue
		}
		if b == '/' {
			_, pos = readPDFName(data, pos)
			continue
		}
		tok, next := readPDFToken(data, pos)
		pos = next
		switch tok {
		case "Tj", "TJ", "'", `"`, "Do", "sh", "EI":
			return true
		case "S", "s", "B", "B*", "b", "b*":
			return true
		}
	}
	// If only fills exist (f / f* / F), treat pure white background fill as blank.
	if strings.Contains(s, " f\n") || strings.Contains(s, " f*") {
		// If there is any non-white color operator (e.g. non-1 gray or non-(1,1,1) rgb),
		// conservatively consider it marked.
		if hasNonWhiteColor(data) {
			return true
		}
	}
	return false
}

func hasNonWhiteColor(data []byte) bool {
	// Tokenize operators with up to 4 preceding numeric args.
	var nums []float64
	pos := 0
	for pos < len(data) {
		pos = skipPDFWS(data, pos)
		if pos >= len(data) {
			break
		}
		b := data[pos]
		if b == '(' {
			pos = skipPDFLiteralString(data, pos)
			nums = nums[:0]
			continue
		}
		if b == '<' {
			if pos+1 < len(data) && data[pos+1] == '<' {
				pos += 2
				continue
			}
			pos = skipPDFHexString(data, pos)
			nums = nums[:0]
			continue
		}
		if b == '[' || b == ']' || b == '>' {
			pos++
			continue
		}
		if b == '/' {
			_, pos = readPDFName(data, pos)
			nums = nums[:0]
			continue
		}
		tok, next := readPDFToken(data, pos)
		pos = next
		if v, err := strconv.ParseFloat(tok, 64); err == nil {
			nums = append(nums, v)
			if len(nums) > 4 {
				nums = nums[len(nums)-4:]
			}
			continue
		}
		switch tok {
		case "g", "G":
			if len(nums) >= 1 && nums[len(nums)-1] < 0.99 {
				return true
			}
		case "rg", "RG":
			if len(nums) >= 3 {
				n := len(nums)
				if nums[n-3] < 0.99 || nums[n-2] < 0.99 || nums[n-1] < 0.99 {
					return true
				}
			}
		case "k", "K":
			if len(nums) >= 4 {
				n := len(nums)
				if nums[n-4] > 0.01 || nums[n-3] > 0.01 || nums[n-2] > 0.01 || nums[n-1] > 0.01 {
					return true
				}
			}
		}
		nums = nums[:0]
	}
	return false
}

func (p *pdfParser) collectFontsFromResources(resDict pdfDict, pageNum int, seenObj map[int]bool, fontMap map[string]*PDFFontInfo, fontOrder *[]string) {
	if rawFonts, ok := resDict["Font"]; ok {
		resolved, err := p.resolveObj(rawFonts)
		if err != nil {
			p.addUnchecked(fmt.Sprintf("%dページ目のフォント辞書を読み取れませんでした", pageNum))
		} else if fDict, ok := resolved.(pdfDict); ok {
			// Deterministic iteration order.
			keys := make([]string, 0, len(fDict))
			for k := range fDict {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				p.inspectFontObject(fDict[k], pageNum, fontMap, fontOrder)
			}
		}
	}

	// Recurse into Form XObjects.
	if rawXObj, ok := resDict["XObject"]; ok {
		resolved, err := p.resolveObj(rawXObj)
		if err == nil {
			if xDict, ok := resolved.(pdfDict); ok {
				for _, v := range xDict {
					if ref, ok := v.(pdfRef); ok {
						if seenObj[ref.num] {
							continue
						}
						seenObj[ref.num] = true
					}
					xobj, err := p.resolveObj(v)
					if err != nil {
						continue
					}
					stm, ok := xobj.(pdfStream)
					if !ok {
						continue
					}
					if st, _ := stm.dict["Subtype"].(pdfName); st != "Form" {
						continue
					}
					if subResRaw, ok := stm.dict["Resources"]; ok {
						if subResObj, err := p.resolveObj(subResRaw); err == nil {
							if subResDict, ok := subResObj.(pdfDict); ok {
								p.collectFontsFromResources(subResDict, pageNum, seenObj, fontMap, fontOrder)
							}
						}
					}
				}
			}
		}
	}
}

func (p *pdfParser) inspectFontObject(raw pdfObj, pageNum int, fontMap map[string]*PDFFontInfo, fontOrder *[]string) {
	resolved, err := p.resolveObj(raw)
	if err != nil {
		p.addUnchecked(fmt.Sprintf("%dページ目のフォント定義を読み取れませんでした", pageNum))
		return
	}
	fDict, ok := resolved.(pdfDict)
	if !ok {
		return
	}
	subtype := string(pdfNameVal(fDict["Subtype"]))
	baseFont := string(pdfNameVal(fDict["BaseFont"]))
	embedded := false

	if subtype == "Type3" {
		embedded = true
		if baseFont == "" {
			baseFont = "Type3"
		}
	} else if subtype == "Type0" {
		// Inspect descendant CIDFont.
		descObj, err := p.resolveObj(fDict["DescendantFonts"])
		if err != nil {
			p.addUnchecked(fmt.Sprintf("%dページ目の複合フォント(%s)の子フォントを読み取れませんでした", pageNum, baseFont))
		} else if arr, ok := descObj.(pdfArray); ok && len(arr) > 0 {
			cidObj, err := p.resolveObj(arr[0])
			if err != nil {
				p.addUnchecked(fmt.Sprintf("%dページ目のCIDフォント(%s)を読み取れませんでした", pageNum, baseFont))
			} else if cidDict, ok := cidObj.(pdfDict); ok {
				if cidBase := string(pdfNameVal(cidDict["BaseFont"])); cidBase != "" {
					baseFont = cidBase
				}
				embedded = p.fontDescriptorHasStream(cidDict["FontDescriptor"], baseFont, pageNum)
			}
		}
	} else {
		embedded = p.fontDescriptorHasStream(fDict["FontDescriptor"], baseFont, pageNum)
	}

	if baseFont == "" {
		baseFont = "(無名フォント)"
	}
	display, subset := splitSubsetFontName(baseFont)
	key := baseFont + "|" + subtype + "|" + strconv.FormatBool(embedded)
	fi, exists := fontMap[key]
	if !exists {
		fi = &PDFFontInfo{
			BaseFont:    baseFont,
			DisplayName: display,
			Subtype:     subtype,
			Embedded:    embedded,
			Subset:      subset,
		}
		fontMap[key] = fi
		*fontOrder = append(*fontOrder, key)
	}
	if len(fi.Pages) == 0 || fi.Pages[len(fi.Pages)-1] != pageNum {
		found := false
		for _, pn := range fi.Pages {
			if pn == pageNum {
				found = true
				break
			}
		}
		if !found {
			fi.Pages = append(fi.Pages, pageNum)
		}
	}
}

func (p *pdfParser) fontDescriptorHasStream(rawDesc pdfObj, baseFont string, pageNum int) bool {
	if rawDesc == nil {
		return false
	}
	resolved, err := p.resolveObj(rawDesc)
	if err != nil {
		p.addUnchecked(fmt.Sprintf("%dページ目のフォント記述子(%s)を読み取れませんでした", pageNum, baseFont))
		return false
	}
	desc, ok := resolved.(pdfDict)
	if !ok {
		return false
	}
	for _, key := range []string{"FontFile", "FontFile2", "FontFile3"} {
		if ref, exists := desc[key]; exists && ref != nil {
			return true
		}
	}
	return false
}

// --- Low-level PDF lexing & stream decoding ---

func isPDFWS(b byte) bool {
	return b == 0 || b == '\t' || b == '\n' || b == '\f' || b == '\r' || b == ' '
}

func isPDFDelim(b byte) bool {
	switch b {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func isPDFDelimOrWS(b byte) bool {
	return isPDFWS(b) || isPDFDelim(b)
}

func skipPDFWS(data []byte, pos int) int {
	for pos < len(data) {
		if isPDFWS(data[pos]) {
			pos++
			continue
		}
		if data[pos] == '%' {
			for pos < len(data) && data[pos] != '\n' && data[pos] != '\r' {
				pos++
			}
			continue
		}
		break
	}
	return pos
}

func readPDFToken(data []byte, pos int) (string, int) {
	pos = skipPDFWS(data, pos)
	start := pos
	for pos < len(data) && !isPDFDelimOrWS(data[pos]) {
		pos++
	}
	return string(data[start:pos]), pos
}

func readPDFName(data []byte, pos int) (pdfName, int) {
	if pos < len(data) && data[pos] == '/' {
		pos++
	}
	var out strings.Builder
	for pos < len(data) && !isPDFDelimOrWS(data[pos]) {
		if data[pos] == '#' && pos+2 < len(data) {
			if v, err := strconv.ParseUint(string(data[pos+1:pos+3]), 16, 8); err == nil {
				out.WriteByte(byte(v))
				pos += 3
				continue
			}
		}
		out.WriteByte(data[pos])
		pos++
	}
	return pdfName(out.String()), pos
}

func skipPDFLiteralString(data []byte, pos int) int {
	if pos >= len(data) || data[pos] != '(' {
		return pos
	}
	pos++
	depth := 1
	for pos < len(data) && depth > 0 {
		switch data[pos] {
		case '\\':
			pos += 2
			continue
		case '(':
			depth++
		case ')':
			depth--
		}
		pos++
	}
	return pos
}

func skipPDFHexString(data []byte, pos int) int {
	if pos >= len(data) || data[pos] != '<' {
		return pos
	}
	pos++
	for pos < len(data) && data[pos] != '>' {
		pos++
	}
	if pos < len(data) {
		pos++
	}
	return pos
}

func parsePDFIndirectObj(data []byte, pos int) (int, int, pdfObj, int, error) {
	t1, p1 := readPDFToken(data, pos)
	t2, p2 := readPDFToken(data, p1)
	t3, p3 := readPDFToken(data, p2)
	num, e1 := strconv.Atoi(t1)
	gen, e2 := strconv.Atoi(t2)
	if e1 != nil || e2 != nil || t3 != "obj" {
		return 0, 0, nil, pos, errors.New("indirect object header mismatch")
	}
	val, p4, err := parsePDFValue(data, p3)
	if err != nil {
		return 0, 0, nil, pos, err
	}
	p5 := skipPDFWS(data, p4)
	if d, ok := val.(pdfDict); ok && bytes.HasPrefix(data[p5:], []byte("stream")) && (p5+6 >= len(data) || data[p5+6] == '\r' || data[p5+6] == '\n') {
		sStart := p5 + 6
		if sStart < len(data) && data[sStart] == '\r' {
			sStart++
		}
		if sStart < len(data) && data[sStart] == '\n' {
			sStart++
		}
		var sEnd int
		if l, ok := pdfInt(d["Length"]); ok && l >= 0 && sStart+int(l) <= len(data) {
			sEnd = sStart + int(l)
			// Sanity check: endstream should follow shortly after sEnd.
			after := skipPDFWS(data, sEnd)
			if !bytes.HasPrefix(data[after:], []byte("endstream")) {
				if idx := bytes.Index(data[sStart:], []byte("endstream")); idx >= 0 {
					sEnd = sStart + idx
				}
			}
		} else {
			idx := bytes.Index(data[sStart:], []byte("endstream"))
			if idx < 0 {
				return 0, 0, nil, pos, errors.New("endstreamが見つかりません")
			}
			sEnd = sStart + idx
		}
		raw := bytes.TrimRight(data[sStart:sEnd], "\r\n")
		if l, ok := pdfInt(d["Length"]); ok && int(l) == sEnd-sStart {
			raw = data[sStart:sEnd]
		}
		val = pdfStream{dict: d, raw: raw}
		if idx := bytes.Index(data[sEnd:], []byte("endobj")); idx >= 0 {
			p4 = sEnd + idx + len("endobj")
		} else {
			p4 = sEnd
		}
	} else if bytes.HasPrefix(data[p5:], []byte("endobj")) {
		p4 = p5 + len("endobj")
	}
	return num, gen, val, p4, nil
}

func parsePDFValue(data []byte, pos int) (pdfObj, int, error) {
	pos = skipPDFWS(data, pos)
	if pos >= len(data) {
		return nil, pos, io.ErrUnexpectedEOF
	}
	b := data[pos]
	switch {
	case b == '/':
		nm, next := readPDFName(data, pos)
		return nm, next, nil
	case b == '<' && pos+1 < len(data) && data[pos+1] == '<':
		return parsePDFDict(data, pos+2)
	case b == '<':
		next := skipPDFHexString(data, pos)
		return string(data[pos:next]), next, nil
	case b == '(':
		next := skipPDFLiteralString(data, pos)
		return string(data[pos:next]), next, nil
	case b == '[':
		return parsePDFArray(data, pos+1)
	default:
		tok, next := readPDFToken(data, pos)
		if tok == "" {
			return nil, pos, fmt.Errorf("unexpected byte %q at %d", b, pos)
		}
		switch tok {
		case "true":
			return true, next, nil
		case "false":
			return false, next, nil
		case "null":
			return nil, next, nil
		}
		if iVal, err := strconv.Atoi(tok); err == nil {
			// Check for indirect reference: N G R
			t2, p2 := readPDFToken(data, next)
			if gVal, err2 := strconv.Atoi(t2); err2 == nil {
				t3, p3 := readPDFToken(data, p2)
				if t3 == "R" {
					return pdfRef{num: iVal, gen: gVal}, p3, nil
				}
			}
			return int64(iVal), next, nil
		}
		if fVal, err := strconv.ParseFloat(tok, 64); err == nil {
			return fVal, next, nil
		}
		return tok, next, nil
	}
}

func parsePDFDict(data []byte, pos int) (pdfDict, int, error) {
	d := pdfDict{}
	for {
		pos = skipPDFWS(data, pos)
		if pos+1 < len(data) && data[pos] == '>' && data[pos+1] == '>' {
			return d, pos + 2, nil
		}
		if pos >= len(data) {
			return d, pos, io.ErrUnexpectedEOF
		}
		if data[pos] != '/' {
			return d, pos, fmt.Errorf("expected dictionary key '/' at %d", pos)
		}
		key, p1 := readPDFName(data, pos)
		val, p2, err := parsePDFValue(data, p1)
		if err != nil {
			return d, p2, err
		}
		d[string(key)] = val
		pos = p2
	}
}

func parsePDFArray(data []byte, pos int) (pdfArray, int, error) {
	var arr pdfArray
	for {
		pos = skipPDFWS(data, pos)
		if pos >= len(data) {
			return arr, pos, io.ErrUnexpectedEOF
		}
		if data[pos] == ']' {
			return arr, pos + 1, nil
		}
		val, next, err := parsePDFValue(data, pos)
		if err != nil {
			return arr, next, err
		}
		arr = append(arr, val)
		pos = next
	}
}

func decodePDFStream(stm pdfStream) ([]byte, error) {
	filterObj := stm.dict["Filter"]
	if filterObj == nil {
		return stm.raw, nil
	}
	var filters []string
	switch f := filterObj.(type) {
	case pdfName:
		filters = []string{string(f)}
	case pdfArray:
		for _, it := range f {
			if nm, ok := it.(pdfName); ok {
				filters = append(filters, string(nm))
			}
		}
	default:
		return nil, errors.New("未対応のフィルタ形式です")
	}

	out := stm.raw
	for _, flt := range filters {
		switch flt {
		case "FlateDecode", "Fl":
			r, err := zlib.NewReader(bytes.NewReader(out))
			if err != nil {
				return nil, err
			}
			decoded, err := io.ReadAll(r)
			_ = r.Close()
			if err != nil {
				return nil, err
			}
			out = decoded
			if dp, ok := stm.dict["DecodeParms"].(pdfDict); ok {
				pred, _ := pdfInt(dp["Predictor"])
				if pred >= 10 && pred <= 15 {
					cols, _ := pdfInt(dp["Columns"])
					if cols <= 0 {
						cols = 1
					}
					out, err = unfilterPNGPredictor(out, int(cols))
					if err != nil {
						return nil, err
					}
				}
			}
		default:
			return nil, fmt.Errorf("未対応のストリームフィルタ %s", flt)
		}
	}
	return out, nil
}

func unfilterPNGPredictor(data []byte, columns int) ([]byte, error) {
	rowBytes := columns + 1
	if rowBytes <= 1 || len(data)%rowBytes != 0 {
		// Graceful fallback if trailing bytes exist.
		rows := len(data) / rowBytes
		if rows == 0 {
			return data, nil
		}
		data = data[:rows*rowBytes]
	}
	rows := len(data) / rowBytes
	out := make([]byte, rows*columns)
	prev := make([]byte, columns)
	for r := 0; r < rows; r++ {
		filterType := data[r*rowBytes]
		src := data[r*rowBytes+1 : (r+1)*rowBytes]
		dst := out[r*columns : (r+1)*columns]
		for i := 0; i < columns; i++ {
			var left, up, upLeft byte
			if i > 0 {
				left = dst[i-1]
				upLeft = prev[i-1]
			}
			up = prev[i]
			switch filterType {
			case 0:
				dst[i] = src[i]
			case 1:
				dst[i] = src[i] + left
			case 2:
				dst[i] = src[i] + up
			case 3:
				dst[i] = src[i] + byte((int(left)+int(up))/2)
			case 4:
				dst[i] = src[i] + paethPredictor(left, up, upLeft)
			default:
				dst[i] = src[i]
			}
		}
		copy(prev, dst)
	}
	return out, nil
}

func paethPredictor(a, b, c byte) byte {
	pa := int(a)
	pb := int(b)
	pc := int(c)
	p := pa + pb - pc
	da := absInt(p - pa)
	db := absInt(p - pb)
	dc := absInt(p - pc)
	if da <= db && da <= dc {
		return a
	}
	if db <= dc {
		return b
	}
	return c
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func readBigEndianInt(b []byte) int64 {
	var v int64
	for _, x := range b {
		v = (v << 8) | int64(x)
	}
	return v
}

func pdfInt(v pdfObj) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case float64:
		return int64(x), true
	default:
		return 0, false
	}
}

func pdfFloat(v pdfObj) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}

func pdfNameVal(v pdfObj) pdfName {
	if nm, ok := v.(pdfName); ok {
		return nm
	}
	return ""
}
