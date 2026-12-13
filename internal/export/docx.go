package export

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	wordNS     = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	relNS      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	wpNS       = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	drawingNS  = "http://schemas.openxmlformats.org/drawingml/2006/main"
	picNS      = "http://schemas.openxmlformats.org/drawingml/2006/picture"
	codeFont   = "MS Gothic"
	coverRelID = "rIdThenCover"
)

var preserveSpaceRe = regexp.MustCompile(`^\s|\s$|\s{2}`)

func jsRound(v float64) int {
	return int(math.Floor(v + 0.5))
}

func wordFontName(font string) string {
	if font == FontNotoSans {
		return "Yu Gothic"
	}
	return "Yu Mincho"
}

func escapeXML(value string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return r.Replace(value)
}

func xmlTextElement(text string) string {
	preserve := ""
	if preserveSpaceRe.MatchString(text) {
		preserve = ` xml:space="preserve"`
	}
	return `<w:t` + preserve + `>` + escapeXML(text) + `</w:t>`
}

func docxRunProperties(font, extra string) string {
	name := wordFontName(font)
	return `<w:rPr><w:rFonts w:ascii="` + name + `" w:hAnsi="` + name + `" w:eastAsia="` + name + `" w:cs="` + name + `"/><w:lang w:val="ja-JP" w:eastAsia="ja-JP"/>` + extra + `</w:rPr>`
}

func docxNormalRun(font, text, extra string) string {
	if text == "" {
		return ""
	}
	return `<w:r>` + docxRunProperties(font, extra) + xmlTextElement(text) + `</w:r>`
}

func docxCodeRun(text string) string {
	return `<w:r><w:rPr><w:rFonts w:ascii="` + codeFont + `" w:hAnsi="` + codeFont + `" w:eastAsia="` + codeFont + `" w:cs="` + codeFont + `"/></w:rPr><w:t xml:space="preserve">` + escapeXML(text) + `</w:t></w:r>`
}

func docxBodyPointSize(doc LinkedDocument) float64 {
	if doc.Layout.Body.FontSizeUnit == "Q" {
		return doc.Layout.Body.FontSize * 0.711319
	}
	return doc.Layout.Body.FontSize
}

func docxBodyHalfPoints(doc LinkedDocument) int {
	return max(12, jsRound(docxBodyPointSize(doc)*2))
}

func docxRubyRun(font string, baseHalfPoints int, in Inline) string {
	rubySize := max(10, jsRound(float64(baseHalfPoints)/2))
	rs := strconv.Itoa(rubySize)
	bs := strconv.Itoa(baseHalfPoints)
	rt := docxNormalRun(font, in.Reading, `<w:sz w:val="`+rs+`"/><w:szCs w:val="`+rs+`"/>`)
	return `<w:ruby><w:rubyPr><w:rubyAlign w:val="center"/><w:hps w:val="` + rs + `"/><w:hpsRaise w:val="` + bs + `"/><w:hpsBaseText w:val="` + bs + `"/><w:lid w:val="ja-JP"/></w:rubyPr><w:rt>` + rt + `</w:rt><w:rubyBase>` + docxNormalRun(font, in.Text, "") + `</w:rubyBase></w:ruby>`
}

func docxInlineXML(font string, baseHalfPoints int, in Inline, writingMode WritingMode) string {
	switch in.Kind {
	case "text":
		return docxNormalRun(font, in.Text, "")
	case "bold":
		return docxNormalRun(font, in.Text, "<w:b/><w:bCs/>")
	case "ruby":
		return docxRubyRun(font, baseHalfPoints, in)
	case "emphasis":
		val := "comma"
		if in.Style == "dot" {
			val = "dot"
		}
		return docxNormalRun(font, in.Text, `<w:em w:val="`+val+`"/>`)
	case "tcy":
		if writingMode == WritingVertical {
			return docxNormalRun(font, in.Text, `<w:eastAsianLayout w:vert="1" w:vertCompress="1"/>`)
		}
		return docxNormalRun(font, in.Text, "")
	case "code":
		return docxCodeRun(in.Text)
	case "break":
		return "<w:r><w:br/></w:r>"
	case "image":
		alt := in.Alt
		if alt == "" {
			alt = "画像"
		}
		return docxNormalRun(font, "［"+alt+"］", "")
	case "footnoteRef":
		return docxNormalRun(font, in.Text, `<w:vertAlign w:val="superscript"/>`)
	default:
		return ""
	}
}

func docxParagraphXML(font string, baseHalfPoints int, b Block, writingMode WritingMode, leadingRuns, styleOverride string, breakAfter bool) string {
	if b.Kind == "blank" {
		if leadingRuns != "" {
			return `<w:p>` + leadingRuns + `</w:p>`
		}
		return "<w:p/>"
	}
	pageBreak := ""
	if b.PageBreakBefore {
		pageBreak = "<w:pageBreakBefore/>"
	}
	if b.Kind == "code" {
		var runs strings.Builder
		for _, in := range b.Inlines {
			if in.Kind == "break" {
				runs.WriteString("<w:r><w:br/></w:r>")
			} else {
				runs.WriteString(docxCodeRun(in.Text))
			}
		}
		return `<w:p><w:pPr>` + pageBreak + `<w:jc w:val="start"/><w:widowControl/></w:pPr>` + leadingRuns + runs.String() + `</w:p>`
	}
	style := ""
	keep := ""
	if b.Kind == "heading" {
		lvl := max(1, min(6, b.Level))
		styleID := "Heading" + strconv.Itoa(lvl)
		if styleOverride != "" {
			styleID = styleOverride
		}
		style = `<w:pStyle w:val="` + styleID + `"/>`
		keep = "<w:keepNext/><w:keepLines/>"
		if breakAfter {
			keep = `<w:keepNext w:val="0"/><w:keepLines/>`
		}
	}
	align := `<w:jc w:val="` + b.Align + `"/>`
	var runs strings.Builder
	if b.Kind == "footnoteDef" {
		prefix := "[^" + b.FootnoteID + "]: "
		if b.FootnoteNumber > 0 {
			prefix = strconv.Itoa(b.FootnoteNumber) + ". "
		}
		runs.WriteString(docxNormalRun(font, prefix, ""))
	}
	for _, in := range b.Inlines {
		runs.WriteString(docxInlineXML(font, baseHalfPoints, in, writingMode))
	}
	if b.PageBreakBefore || breakAfter {
		return `<w:p><w:pPr>` + style + keep + pageBreak + `<w:widowControl/>` + align + `</w:pPr>` + leadingRuns + runs.String() + `</w:p>`
	}
	return `<w:p><w:pPr>` + style + align + keep + `<w:widowControl/></w:pPr>` + leadingRuns + runs.String() + `</w:p>`
}

func mmToTwips(mm float64) int {
	return jsRound((mm / 25.4) * 1440)
}

func docxSectionStart(doc LinkedDocument, sectionIndex int) string {
	if sectionIndex == 0 {
		return "nextPage"
	}
	switch doc.Sections[sectionIndex].Source.StartMode {
	case StartContinue:
		return "continuous"
	case StartNewPage:
		return "nextPage"
	case StartOddPage:
		return "oddPage"
	case StartEvenPage:
		return "evenPage"
	default:
		return "nextPage"
	}
}

type docxPartRef struct {
	id      string
	kind    string // "header" | "footer"
	variant string // "default" | "even" | "first"
	target  string
}

type docxPartFile struct {
	path        string
	xml         string
	contentType string
}

type docxSectionParts struct {
	refs  []docxPartRef
	files []docxPartFile
}

func docxPageField(font string) string {
	return `<w:fldSimple w:instr=" PAGE "><w:r>` + docxRunProperties(font, "") + `<w:t>1</w:t></w:r></w:fldSimple>`
}

func docxParagraphWithValue(font, value, align string, isPageField bool) string {
	content := docxNormalRun(font, value, "")
	if isPageField {
		content = docxPageField(font)
	}
	return `<w:p><w:pPr><w:jc w:val="` + align + `"/></w:pPr>` + content + `</w:p>`
}

// Word uses duplex pagination when its document-wide odd/even header switch
// is on, even with mirroring disabled. Use fields in single-sided documents
// with front matter so the body can restart numbering on the next sheet.
func docxUsesParityFields(doc LinkedDocument) bool {
	return !doc.Layout.Page.FacingPages && doc.FrontMatter != nil
}

func docxHasEvenVariant(doc LinkedDocument) bool {
	pos := doc.Layout.Footer.PageNumberPosition
	return doc.Layout.Header.DifferentOddEven || pos == "outer" || pos == "inner"
}

func docxParityField(font, even, odd, cached string) string {
	page := docxFieldBegin + docxFieldInstr(" PAGE ") + docxFieldEnd
	parity := docxFieldBegin + docxFieldInstr(" =MOD(") + page + docxFieldInstr(",2) ") + docxFieldEnd
	return docxFieldBegin + docxFieldInstr(" IF ") + parity +
		docxFieldInstr(` = 0 "`) + even + docxFieldInstr(`" "`) + odd + docxFieldInstr(`" `) +
		docxFieldSeparate + docxNormalRun(font, cached, "") + docxFieldEnd
}

func docxParityFooter(doc LinkedDocument, font, text string, pageNumber bool) string {
	value := docxFieldInstr(docxFieldText(text))
	if pageNumber {
		value = docxFieldBegin + docxFieldInstr(" PAGE ") + docxFieldEnd
		text = "1"
	}
	var left, right string
	if doc.Layout.Footer.PageNumberPosition == "outer" {
		left = docxParityField(font, value, "", "")
		right = docxParityField(font, "", value, text)
	} else {
		left = docxParityField(font, "", value, text)
		right = docxParityField(font, value, "", "")
	}
	width, _ := ResolvePageDimensions(doc.Layout)
	page := doc.Layout.Page
	tab := mmToTwips(width) - mmToTwips(page.MarginInnerMm) - mmToTwips(page.MarginOuterMm)
	return fmt.Sprintf(`<w:p><w:pPr><w:tabs><w:tab w:val="right" w:pos="%d"/></w:tabs><w:jc w:val="left"/></w:pPr>%s<w:r><w:tab/></w:r>%s</w:p>`, tab, left, right)
}

func docxHeaderValue(doc LinkedDocument, sec Section, even bool) string {
	h := doc.Layout.Header
	if !h.Enabled || h.Content == "none" {
		return ""
	}
	if h.DifferentOddEven && even {
		return doc.Title
	}
	switch h.Content {
	case "title":
		return doc.Title
	case "chapter":
		return sec.ChapterTitle
	case "file":
		return sec.Source.DisplayName
	case "custom":
		return h.CustomText
	default:
		return ""
	}
}

func docxFooterValue(doc LinkedDocument) (text string, isPageField bool) {
	f := doc.Layout.Footer
	if !f.Enabled || f.Content == "none" {
		return "", false
	}
	switch f.Content {
	case "page-number":
		return "", f.PageNumber
	case "title":
		return doc.Title, false
	case "custom":
		return f.CustomText, false
	default:
		return "", false
	}
}

func docxHeaderHiddenOnFirst(doc LinkedDocument, sectionIndex int) bool {
	h := doc.Layout.Header
	if !h.Enabled || h.Content == "none" {
		return false
	}
	return h.HideOnTitlePage || (sectionIndex == 0 && h.HideOnFirstPage)
}

func docxFooterHiddenOnFirst(doc LinkedDocument, sectionIndex int) bool {
	f := doc.Layout.Footer
	if !f.Enabled || f.Content == "none" {
		return false
	}
	return f.HideOnTitlePage || (sectionIndex == 0 && f.HideOnFirstPage)
}

func docxHorizontalAlignment(position string, even bool) string {
	if position == "outer" {
		if even {
			return "left"
		}
		return "right"
	}
	if position == "inner" {
		if even {
			return "right"
		}
		return "left"
	}
	return "center"
}

func buildDocxSectionParts(doc LinkedDocument, sec Section, sectionIndex, firstRelID int) docxSectionParts {
	font := doc.Layout.Body.FontFamily
	var refs []docxPartRef
	var files []docxPartFile
	relIdx := firstRelID

	pos := doc.Layout.Footer.PageNumberPosition
	useParityFields := docxUsesParityFields(doc)
	hasEven := docxHasEvenVariant(doc) && !useParityFields
	normalHeader := docxHeaderValue(doc, sec, false)
	normalFooterText, normalFooterPage := docxFooterValue(doc)
	topPageNum := doc.Layout.Footer.Enabled && doc.Layout.Footer.PageNumber && pos == "top-center"
	showFooterInFooter := pos != "top-center" && (normalFooterText != "" || normalFooterPage)
	hasFirstHeaderDiff := (normalHeader != "" || topPageNum) &&
		(docxHeaderHiddenOnFirst(doc, sectionIndex) || docxFooterHiddenOnFirst(doc, sectionIndex))
	hasFirstFooterDiff := showFooterInFooter && docxFooterHiddenOnFirst(doc, sectionIndex)
	useFirst := hasFirstHeaderDiff || hasFirstFooterDiff

	variants := []string{"default"}
	if hasEven {
		variants = append(variants, "even")
	}
	if useFirst {
		variants = append(variants, "first")
	}

	for _, variant := range variants {
		even := variant == "even"
		first := variant == "first"
		headerText := docxHeaderValue(doc, sec, even)
		evenHeader := docxHeaderValue(doc, sec, true)
		if first && docxHeaderHiddenOnFirst(doc, sectionIndex) {
			headerText, evenHeader = "", ""
		}
		parityHeader := useParityFields && evenHeader != headerText
		pageNumInHeader := topPageNum && !(first && docxFooterHiddenOnFirst(doc, sectionIndex))
		if headerText != "" || parityHeader || pageNumInHeader {
			suffix := ""
			if even {
				suffix = "Even"
			} else if first {
				suffix = "First"
			}
			target := fmt.Sprintf("header%d%s.xml", sectionIndex+1, suffix)
			var paragraphs strings.Builder
			if pageNumInHeader {
				paragraphs.WriteString(docxParagraphWithValue(font, "", "center", true))
			}
			if parityHeader {
				paragraphs.WriteString(`<w:p><w:pPr><w:jc w:val="center"/></w:pPr>` +
					docxParityField(font, docxFieldInstr(docxFieldText(evenHeader)), docxFieldInstr(docxFieldText(headerText)), headerText) + `</w:p>`)
			} else if headerText != "" {
				paragraphs.WriteString(docxParagraphWithValue(font, headerText, "center", false))
			}
			refs = append(refs, docxPartRef{
				id:      fmt.Sprintf("rId%d", relIdx),
				kind:    "header",
				variant: variant,
				target:  target,
			})
			relIdx++
			files = append(files, docxPartFile{
				path:        "word/" + target,
				xml:         `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:hdr xmlns:w="` + wordNS + `">` + paragraphs.String() + `</w:hdr>`,
				contentType: "application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml",
			})
		}

		fText, fPage := normalFooterText, normalFooterPage
		if first && docxFooterHiddenOnFirst(doc, sectionIndex) {
			fText, fPage = "", false
		}
		if pos != "top-center" && (fText != "" || fPage) {
			suffix := ""
			if even {
				suffix = "Even"
			} else if first {
				suffix = "First"
			}
			target := fmt.Sprintf("footer%d%s.xml", sectionIndex+1, suffix)
			align := docxHorizontalAlignment(pos, even)
			paragraph := docxParagraphWithValue(font, fText, align, fPage)
			if useParityFields && (pos == "outer" || pos == "inner") {
				paragraph = docxParityFooter(doc, font, fText, fPage)
			}
			refs = append(refs, docxPartRef{
				id:      fmt.Sprintf("rId%d", relIdx),
				kind:    "footer",
				variant: variant,
				target:  target,
			})
			relIdx++
			files = append(files, docxPartFile{
				path:        "word/" + target,
				xml:         `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:ftr xmlns:w="` + wordNS + `">` + paragraph + `</w:ftr>`,
				contentType: "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml",
			})
		}
	}
	return docxSectionParts{refs: refs, files: files}
}

func docxPageMargins(layout LayoutProfile) string {
	return fmt.Sprintf(
		`<w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="567" w:footer="567" w:gutter="0"/>`,
		mmToTwips(layout.Page.MarginTopMm),
		mmToTwips(layout.Page.MarginInnerMm),
		mmToTwips(layout.Page.MarginBottomMm),
		mmToTwips(layout.Page.MarginOuterMm),
	)
}

func docxPageSize(layout LayoutProfile) string {
	w, h := ResolvePageDimensions(layout)
	return fmt.Sprintf(`<w:pgSz w:w="%d" w:h="%d"/>`, mmToTwips(w), mmToTwips(h))
}

func docxTextDirection(layout LayoutProfile) string {
	if layout.Body.WritingMode == WritingVertical {
		return `<w:textDirection w:val="tbRl"/>`
	}
	return ""
}

func docxSectionProperties(doc LinkedDocument, sectionIndex int, parts docxSectionParts) string {
	var refs strings.Builder
	hasFirstRef := false
	for _, r := range parts.refs {
		refs.WriteString(`<w:` + r.kind + `Reference w:type="` + r.variant + `" r:id="` + r.id + `"/>`)
		if r.variant == "first" {
			hasFirstRef = true
		}
	}
	secType := docxSectionStart(doc, sectionIndex)
	firstDiff := hasFirstRef || docxHeaderHiddenOnFirst(doc, sectionIndex) || docxFooterHiddenOnFirst(doc, sectionIndex)
	startNum := ""
	if sectionIndex == 0 {
		startNum = fmt.Sprintf(`<w:pgNumType w:start="%d"/>`, max(1, doc.Layout.Footer.StartPageNumber))
	}
	titlePg := ""
	if firstDiff {
		titlePg = "<w:titlePg/>"
	}
	return fmt.Sprintf(
		`<w:sectPr>%s<w:type w:val="%s"/>%s%s%s<w:cols w:num="%d" w:space="%d"/>%s%s</w:sectPr>`,
		refs.String(), secType, docxPageSize(doc.Layout), docxPageMargins(doc.Layout),
		startNum, doc.Layout.Body.Columns, mmToTwips(doc.Layout.Body.ColumnGapMm),
		titlePg, docxTextDirection(doc.Layout),
	)
}

func docxFrontSectionProperties(layout LayoutProfile, vAlign string, bleed bool) string {
	if bleed {
		return `<w:sectPr><w:type w:val="nextPage"/>` + docxPageSize(layout) + `<w:pgMar w:top="0" w:right="0" w:bottom="0" w:left="0" w:header="0" w:footer="0" w:gutter="0"/><w:cols w:space="0"/></w:sectPr>`
	}
	va := ""
	if vAlign != "" {
		va = `<w:vAlign w:val="` + vAlign + `"/>`
	}
	return `<w:sectPr><w:type w:val="nextPage"/>` + docxPageSize(layout) + docxPageMargins(layout) + `<w:cols w:space="0"/>` + va + docxTextDirection(layout) + `</w:sectPr>`
}

func docxFrontRun(font, text string, halfPoints int, bold bool, color string) string {
	name := wordFontName(font)
	weight := ""
	if bold {
		weight = "<w:b/><w:bCs/>"
	}
	fill := ""
	if color != "" {
		fill = `<w:color w:val="` + color + `"/>`
	}
	hp := strconv.Itoa(halfPoints)
	return `<w:r><w:rPr><w:rFonts w:ascii="` + name + `" w:hAnsi="` + name + `" w:eastAsia="` + name + `" w:cs="` + name + `"/>` + weight + fill + `<w:sz w:val="` + hp + `"/><w:szCs w:val="` + hp + `"/><w:lang w:val="ja-JP" w:eastAsia="ja-JP"/></w:rPr>` + xmlTextElement(text) + `</w:r>`
}

const (
	docxFieldBegin    = `<w:r><w:fldChar w:fldCharType="begin"/></w:r>`
	docxFieldSeparate = `<w:r><w:fldChar w:fldCharType="separate"/></w:r>`
	docxFieldEnd      = `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
)

func docxFieldInstr(instr string) string {
	return `<w:r><w:instrText xml:space="preserve">` + escapeXML(instr) + `</w:instrText></w:r>`
}

func docxFieldText(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `"`, `\"`)
}

func docxTocEntryField(entry TocEntry) string {
	return docxFieldBegin + docxFieldInstr(fmt.Sprintf(` TC "%s" \l %d `, docxFieldText(entry.Label), entry.Indent+1)) + docxFieldEnd
}

type docxTocStyleSpec struct {
	headingLevel int
	tocLevel     int
}

func (s docxTocStyleSpec) id() string {
	return fmt.Sprintf("ThenTocH%dL%d", s.headingLevel, s.tocLevel)
}

type docxTocPlan struct {
	styleOverride map[[2]int]string
	tcFields      map[[2]int]string
	styles        []docxTocStyleSpec
	hasTC         bool
}

func buildDocxTocPlan(doc LinkedDocument) docxTocPlan {
	plan := docxTocPlan{
		styleOverride: map[[2]int]string{},
		tcFields:      map[[2]int]string{},
	}
	if doc.FrontMatter == nil || doc.FrontMatter.Toc == nil {
		return plan
	}
	tocByID := make(map[string]TocEntry, len(doc.FrontMatter.Toc.Entries))
	for _, e := range doc.FrontMatter.Toc.Entries {
		tocByID[e.ID] = e
	}
	usedStyles := map[docxTocStyleSpec]bool{}
	assignStyle := func(si, bi, headingLevel, indent int) {
		spec := docxTocStyleSpec{
			headingLevel: max(1, min(6, headingLevel)),
			tocLevel:     max(1, min(3, indent+1)),
		}
		plan.styleOverride[[2]int{si, bi}] = spec.id()
		usedStyles[spec] = true
	}

	for si, sec := range doc.Sections {
		if sec.AnchorID != "" {
			if e, ok := tocByID[sec.AnchorID]; ok {
				firstNonBlank := -1
				for bi, b := range sec.Blocks {
					if b.Kind != "blank" {
						firstNonBlank = bi
						break
					}
				}
				if firstNonBlank >= 0 {
					lead := sec.Blocks[firstNonBlank]
					if lead.Kind == "heading" && lead.AnchorID == "" && blockPlainText(lead) == e.Label {
						assignStyle(si, firstNonBlank, lead.Level, e.Indent)
					} else {
						plan.tcFields[[2]int{si, 0}] += docxTocEntryField(e)
						plan.hasTC = true
					}
				} else {
					plan.tcFields[[2]int{si, 0}] += docxTocEntryField(e)
					plan.hasTC = true
				}
			}
		}
		for bi, b := range sec.Blocks {
			if b.AnchorID == "" {
				continue
			}
			e, ok := tocByID[b.AnchorID]
			if !ok {
				continue
			}
			key := [2]int{si, bi}
			if _, taken := plan.styleOverride[key]; !taken && b.Kind == "heading" && blockPlainText(b) == e.Label {
				assignStyle(si, bi, b.Level, e.Indent)
			} else {
				plan.tcFields[key] += docxTocEntryField(e)
				plan.hasTC = true
			}
		}
	}

	for spec := range usedStyles {
		plan.styles = append(plan.styles, spec)
	}
	sort.Slice(plan.styles, func(i, j int) bool {
		if plan.styles[i].tocLevel != plan.styles[j].tocLevel {
			return plan.styles[i].tocLevel < plan.styles[j].tocLevel
		}
		return plan.styles[i].headingLevel < plan.styles[j].headingLevel
	})
	return plan
}

func docxTocFieldInstr(plan docxTocPlan) string {
	var parts []string
	parts = append(parts, "TOC")
	if len(plan.styles) > 0 {
		pairs := make([]string, 0, len(plan.styles)*2)
		for _, spec := range plan.styles {
			pairs = append(pairs, spec.id(), strconv.Itoa(spec.tocLevel))
		}
		parts = append(parts, fmt.Sprintf(`\t "%s"`, strings.Join(pairs, ",")))
	}
	if plan.hasTC || len(plan.styles) == 0 {
		parts = append(parts, `\f \l "1-3"`)
	}
	parts = append(parts, `\h \z`)
	return " " + strings.Join(parts, " ") + " "
}

func docxInlineMeasureMm(layout LayoutProfile) float64 {
	w, h := ResolvePageDimensions(layout)
	if layout.Body.WritingMode == WritingVertical {
		return h - layout.Page.MarginTopMm - layout.Page.MarginBottomMm
	}
	return w - layout.Page.MarginInnerMm - layout.Page.MarginOuterMm
}

func docxCoverTextXML(doc LinkedDocument, cover ResolvedCoverText, color, leadingRuns string) string {
	layout := doc.Layout
	font := layout.Body.FontFamily
	half := docxBodyHalfPoints(doc)
	vertical := layout.Body.WritingMode == WritingVertical
	upper := cover.Align == "upper"
	_, heightMm := ResolvePageDimensions(layout)
	areaHeightMm := heightMm - layout.Page.MarginTopMm - layout.Page.MarginBottomMm

	jc := "center"
	if upper && vertical {
		jc = "start"
	}
	indent := ""
	if upper && vertical {
		indent = fmt.Sprintf(`<w:ind w:left="%d"/>`, mmToTwips(areaHeightMm*0.12))
	}

	type coverLine struct {
		text  string
		size  int
		bold  bool
		after int
	}
	rawLines := []coverLine{
		{cover.Title, jsRound(float64(half) * cover.TitleScale), true, jsRound(float64(half) * cover.TitleScale * 6)},
		{cover.Subtitle, jsRound(float64(half) * 1.25), false, jsRound(float64(half) * 1.25 * 16)},
		{cover.Author, jsRound(float64(half) * 1.15), false, 0},
	}
	var lines []coverLine
	for _, l := range rawLines {
		if l.text != "" {
			lines = append(lines, l)
		}
	}
	vAlign := "center"
	if upper && !vertical {
		vAlign = "top"
	}
	sectPr := docxFrontSectionProperties(layout, vAlign, false)
	var sb strings.Builder
	for i, line := range lines {
		before := 0
		if i == 0 && upper && !vertical {
			before = mmToTwips(areaHeightMm * 0.18)
		}
		tailSect := ""
		if i == len(lines)-1 {
			tailSect = sectPr
		}
		lead := ""
		if i == 0 {
			lead = leadingRuns
		}
		sb.WriteString(fmt.Sprintf(
			`<w:p><w:pPr><w:spacing w:before="%d" w:after="%d"/>%s<w:jc w:val="%s"/>%s</w:pPr>%s%s</w:p>`,
			before, line.after, indent, jc, tailSect, lead, docxFrontRun(font, line.text, line.size, line.bold, color),
		))
	}
	return sb.String()
}

func coverImageFileName(img CoverImage) string {
	if img.MIME == "image/png" {
		return "cover.png"
	}
	return "cover.jpeg"
}

func docxCoverDrawingRun(layout LayoutProfile, img CoverImage) string {
	w, h := ResolvePageDimensions(layout)
	cx := jsRound(w * 36000)
	cy := jsRound(h * 36000)
	imgAspect := float64(img.WidthPx) / float64(max(1, img.HeightPx))
	pageAspect := w / h
	crop := func(visible float64) int {
		return max(0, jsRound(((1-visible)/2)*100000))
	}
	var srcRect string
	if imgAspect > pageAspect {
		c := crop(pageAspect / imgAspect)
		srcRect = fmt.Sprintf(`<a:srcRect l="%d" r="%d"/>`, c, c)
	} else {
		c := crop(imgAspect / pageAspect)
		srcRect = fmt.Sprintf(`<a:srcRect t="%d" b="%d"/>`, c, c)
	}
	name := coverImageFileName(img)
	drawing := fmt.Sprintf(
		`<w:drawing><wp:anchor distT="0" distB="0" distL="0" distR="0" simplePos="0" relativeHeight="1" behindDoc="1" locked="1" layoutInCell="1" allowOverlap="1"><wp:simplePos x="0" y="0"/><wp:positionH relativeFrom="page"><wp:posOffset>0</wp:posOffset></wp:positionH><wp:positionV relativeFrom="page"><wp:posOffset>0</wp:posOffset></wp:positionV><wp:extent cx="%d" cy="%d"/><wp:effectExtent l="0" t="0" r="0" b="0"/><wp:wrapNone/><wp:docPr id="1" name="Cover"/><wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr><a:graphic><a:graphicData uri="%s"><pic:pic><pic:nvPicPr><pic:cNvPr id="1" name="%s"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="%s"/>%s<a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:anchor></w:drawing>`,
		cx, cy, picNS, name, coverRelID, srcRect, cx, cy,
	)
	return `<w:r>` + drawing + `</w:r>`
}

func docxCoverImageXML(doc LinkedDocument, cover ResolvedCover) string {
	drawing := docxCoverDrawingRun(doc.Layout, *cover.Image)
	if cover.Overlay != nil {
		color := "111111"
		if cover.Overlay.Color == "light" {
			color = "FFFFFF"
		}
		return docxCoverTextXML(doc, cover.Overlay.ResolvedCoverText, color, drawing)
	}
	return `<w:p><w:pPr>` + docxFrontSectionProperties(doc.Layout, "", true) + `</w:pPr>` + drawing + `</w:p>`
}

func docxEvenPagePadding() string {
	return docxFieldBegin + docxFieldInstr(" IF ") +
		docxFieldBegin + docxFieldInstr(" =MOD(") +
		docxFieldBegin + docxFieldInstr(" PAGE ") + docxFieldSeparate + `<w:r><w:t>1</w:t></w:r>` + docxFieldEnd +
		docxFieldInstr(",2) ") + docxFieldSeparate + `<w:r><w:t>1</w:t></w:r>` + docxFieldEnd +
		docxFieldInstr(` = 1 "`) + `<w:r><w:br w:type="page"/></w:r>` + docxFieldInstr(`" "" `) +
		docxFieldSeparate + docxFieldEnd
}

func docxTocXML(doc LinkedDocument, toc ResolvedToc, plan docxTocPlan) string {
	layout := doc.Layout
	font := layout.Body.FontFamily
	half := docxBodyHalfPoints(doc)
	title := `<w:p><w:pPr><w:pStyle w:val="ThenTocTitle"/></w:pPr>` + docxFrontRun(font, toc.Title, jsRound(float64(half)*1.3), true, "") + `</w:p>`
	tocInstr := docxTocFieldInstr(plan)
	var entries strings.Builder
	for i, entry := range toc.Entries {
		begin := ""
		if i == 0 {
			begin = `<w:r><w:fldChar w:fldCharType="begin" w:dirty="true"/></w:r>` + docxFieldInstr(tocInstr) + docxFieldSeparate
		}
		end := ""
		if i == len(toc.Entries)-1 {
			end = docxFieldEnd
		}
		entries.WriteString(fmt.Sprintf(
			`<w:p><w:pPr><w:pStyle w:val="TOC%d"/></w:pPr>%s%s%s</w:p>`,
			entry.Indent+1, begin, docxFrontRun(font, entry.Label, half, false, ""), end,
		))
	}
	padding := ""
	if layout.Page.FacingPages {
		padding = docxEvenPagePadding()
	}
	return title + entries.String() + `<w:p><w:pPr>` + docxFrontSectionProperties(layout, "", false) + `</w:pPr>` + padding + `</w:p>`
}

func docxFrontMatterXML(doc LinkedDocument, plan docxTocPlan) string {
	fm := doc.FrontMatter
	if fm == nil {
		return ""
	}
	var parts []string
	if fm.Cover != nil {
		if fm.Cover.Kind == "image" && fm.Cover.Image != nil {
			parts = append(parts, docxCoverImageXML(doc, *fm.Cover))
		} else if fm.Cover.Text != nil {
			parts = append(parts, docxCoverTextXML(doc, *fm.Cover.Text, "", ""))
		}
		if doc.Layout.Page.FacingPages {
			parts = append(parts, `<w:p><w:pPr>`+docxFrontSectionProperties(doc.Layout, "", false)+`</w:pPr></w:p>`)
		}
	}
	if fm.Toc != nil {
		parts = append(parts, docxTocXML(doc, *fm.Toc, plan))
	}
	return strings.Join(parts, "\n")
}

func docxDocumentXML(doc LinkedDocument, parts []docxSectionParts, plan docxTocPlan) string {
	font := doc.Layout.Body.FontFamily
	half := docxBodyHalfPoints(doc)
	secXMLs := make([]string, len(doc.Sections))
	for si, sec := range doc.Sections {
		blocks := sec.Blocks
		if len(blocks) == 0 && plan.tcFields[[2]int{si, 0}] != "" {
			blocks = []Block{{Kind: "blank", Align: "start"}}
		}
		paras := make([]string, len(blocks))
		for bi, b := range blocks {
			key := [2]int{si, bi}
			breakAfter := false
			if bi+1 < len(blocks) {
				breakAfter = blocks[bi+1].PageBreakBefore
			} else if si+1 < len(doc.Sections) {
				breakAfter = doc.Sections[si+1].breakAtBoundary
			}
			paras[bi] = docxParagraphXML(font, half, b, doc.Layout.Body.WritingMode, plan.tcFields[key], plan.styleOverride[key], breakAfter)
		}
		sectionEnd := ""
		if si < len(doc.Sections)-1 {
			sectPr := docxSectionProperties(doc, si, parts[si])
			if doc.Sections[si+1].breakAtBoundary && len(paras) > 0 && strings.Contains(paras[len(paras)-1], "</w:pPr>") {
				last := len(paras) - 1
				paras[last] = strings.Replace(paras[last], "</w:pPr>", sectPr+"</w:pPr>", 1)
			} else {
				sectionEnd = `<w:p><w:pPr>` + sectPr + `</w:pPr></w:p>`
			}
		}
		joined := strings.Join(paras, "\n")
		secXMLs[si] = joined + sectionEnd
	}
	finalIdx := len(doc.Sections) - 1
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<w:document xmlns:w="` + wordNS + `" xmlns:r="` + relNS + `" xmlns:wp="` + wpNS + `" xmlns:a="` + drawingNS + `" xmlns:pic="` + picNS + `"><w:body>` +
		docxFrontMatterXML(doc, plan) + strings.Join(secXMLs, "\n") + docxSectionProperties(doc, finalIdx, parts[finalIdx]) +
		`</w:body></w:document>`
}

func docxTocStylesXML(doc LinkedDocument, font string, halfPoints int, plan docxTocPlan) string {
	tabPos := mmToTwips(docxInlineMeasureMm(doc.Layout))
	charTwips := halfPoints * 10
	var levels strings.Builder
	for level := 1; level <= 3; level++ {
		levels.WriteString(fmt.Sprintf(
			`<w:style w:type="paragraph" w:styleId="TOC%d"><w:name w:val="toc %d"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:uiPriority w:val="39"/><w:unhideWhenUsed/><w:pPr><w:tabs><w:tab w:val="right" w:leader="dot" w:pos="%d"/></w:tabs><w:spacing w:after="0"/><w:ind w:left="%d"/></w:pPr></w:style>`,
			level, level, tabPos, charTwips*(level-1),
		))
	}
	var mapped strings.Builder
	for _, spec := range plan.styles {
		id := spec.id()
		mapped.WriteString(fmt.Sprintf(
			`<w:style w:type="paragraph" w:styleId="%s"><w:name w:val="%s"/><w:basedOn w:val="Heading%d"/><w:next w:val="Normal"/><w:semiHidden/><w:unhideWhenUsed/></w:style>`,
			id, id, spec.headingLevel,
		))
	}
	titleSize := jsRound(float64(halfPoints) * 1.3)
	return levels.String() + mapped.String() + fmt.Sprintf(
		`<w:style w:type="paragraph" w:styleId="ThenTocTitle"><w:name w:val="Then TOC Title"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:pPr><w:spacing w:after="%d"/></w:pPr><w:rPr><w:rFonts w:ascii="%s" w:hAnsi="%s" w:eastAsia="%s"/><w:b/><w:bCs/><w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr></w:style>`,
		titleSize*10, font, font, font, titleSize, titleSize,
	)
}

func docxStylesXML(doc LinkedDocument, plan docxTocPlan) string {
	font := wordFontName(doc.Layout.Body.FontFamily)
	ptSize := docxBodyPointSize(doc)
	halfPoints := docxBodyHalfPoints(doc)
	lineTwips := jsRound(ptSize * doc.Layout.Body.LineHeight * 20)
	scales := []float64{1.6, 1.4, 1.25, 1.15, 1.08, 1}
	var headings strings.Builder
	for i, s := range scales {
		sz := jsRound(float64(halfPoints) * s)
		headings.WriteString(fmt.Sprintf(
			`<w:style w:type="paragraph" w:styleId="Heading%d"><w:name w:val="heading %d"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:keepLines/><w:spacing w:before="240" w:after="120"/></w:pPr><w:rPr><w:rFonts w:ascii="%s" w:hAnsi="%s" w:eastAsia="%s"/><w:b/><w:sz w:val="%d"/><w:szCs w:val="%d"/><w:lang w:val="ja-JP" w:eastAsia="ja-JP"/></w:rPr></w:style>`,
			i+1, i+1, font, font, font, sz, sz,
		))
	}
	toc := ""
	if doc.FrontMatter != nil && doc.FrontMatter.Toc != nil {
		toc = docxTocStylesXML(doc, font, halfPoints, plan)
	}
	return fmt.Sprintf(
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:styles xmlns:w="%s"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="%s" w:hAnsi="%s" w:eastAsia="%s" w:cs="%s"/><w:sz w:val="%d"/><w:szCs w:val="%d"/><w:lang w:val="ja-JP" w:eastAsia="ja-JP"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:line="%d" w:lineRule="atLeast"/><w:widowControl/></w:pPr></w:pPrDefault></w:docDefaults><w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>%s%s</w:styles>`,
		wordNS, font, font, font, font, halfPoints, halfPoints, lineTwips, headings.String(), toc,
	)
}

func docxSettingsXML(doc LinkedDocument) string {
	mirrorMargins := ""
	if doc.Layout.Page.FacingPages {
		mirrorMargins = "<w:mirrorMargins/>"
	}
	evenOdd := ""
	if docxHasEvenVariant(doc) && !docxUsesParityFields(doc) {
		evenOdd = "<w:evenAndOddHeaders/>"
	}
	updateFields := ""
	if doc.FrontMatter != nil && doc.FrontMatter.Toc != nil {
		updateFields = `<w:updateFields w:val="true"/>`
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:settings xmlns:w="` + wordNS + `"><w:zoom w:percent="100"/><w:defaultTabStop w:val="720"/>` + mirrorMargins + evenOdd + `<w:characterSpacingControl w:val="doNotCompress"/>` + updateFields + `<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat></w:settings>`
}

func docxCoverImage(doc LinkedDocument) *CoverImage {
	if doc.FrontMatter != nil && doc.FrontMatter.Cover != nil && doc.FrontMatter.Cover.Kind == "image" {
		return doc.FrontMatter.Cover.Image
	}
	return nil
}

func docxDocumentRelationships(doc LinkedDocument, parts []docxSectionParts) string {
	rels := []string{
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`,
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings" Target="settings.xml"/>`,
		`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/fontTable" Target="fontTable.xml"/>`,
	}
	for _, p := range parts {
		for _, ref := range p.refs {
			rels = append(rels, fmt.Sprintf(`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/%s" Target="%s"/>`, ref.id, ref.kind, ref.target))
		}
	}
	if img := docxCoverImage(doc); img != nil {
		rels = append(rels, fmt.Sprintf(`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/%s"/>`, coverRelID, coverImageFileName(*img)))
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + strings.Join(rels, "") + `</Relationships>`
}

func docxContentTypes(doc LinkedDocument, parts []docxSectionParts) string {
	var dyn strings.Builder
	for _, p := range parts {
		for _, f := range p.files {
			dyn.WriteString(fmt.Sprintf(`<Override PartName="/%s" ContentType="%s"/>`, f.path, f.contentType))
		}
	}
	if img := docxCoverImage(doc); img != nil {
		dyn.WriteString(fmt.Sprintf(`<Override PartName="/word/media/%s" ContentType="%s"/>`, coverImageFileName(*img), img.MIME))
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/><Override PartName="/word/settings.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"/><Override PartName="/word/fontTable.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.fontTable+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/><Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>` + dyn.String() + `</Types>`
}

// GenerateDocx builds a valid OOXML (.docx) archive matching Tauri's generateVerticalDocx.
func GenerateDocx(doc LinkedDocument) ([]byte, error) {
	font := doc.Layout.Body.FontFamily
	wordFont := wordFontName(font)
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	nextRelID := 4
	sectionParts := make([]docxSectionParts, len(doc.Sections))
	for i, sec := range doc.Sections {
		parts := buildDocxSectionParts(doc, sec, i, nextRelID)
		nextRelID += len(parts.refs)
		sectionParts[i] = parts
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeFile := func(name string, data []byte) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	if err := writeFile("[Content_Types].xml", []byte(docxContentTypes(doc, sectionParts))); err != nil {
		return nil, err
	}
	pkgRels := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/><Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/></Relationships>`
	if err := writeFile("_rels/.rels", []byte(pkgRels)); err != nil {
		return nil, err
	}
	tocPlan := buildDocxTocPlan(doc)
	if err := writeFile("word/document.xml", []byte(docxDocumentXML(doc, sectionParts, tocPlan))); err != nil {
		return nil, err
	}
	if err := writeFile("word/styles.xml", []byte(docxStylesXML(doc, tocPlan))); err != nil {
		return nil, err
	}
	if err := writeFile("word/settings.xml", []byte(docxSettingsXML(doc))); err != nil {
		return nil, err
	}
	if err := writeFile("word/_rels/document.xml.rels", []byte(docxDocumentRelationships(doc, sectionParts))); err != nil {
		return nil, err
	}
	if img := docxCoverImage(doc); img != nil {
		raw, err := base64.StdEncoding.DecodeString(img.DataBase64)
		if err != nil {
			return nil, fmt.Errorf("decode cover image: %w", err)
		}
		if err := writeFile("word/media/"+coverImageFileName(*img), raw); err != nil {
			return nil, err
		}
	}
	for _, p := range sectionParts {
		for _, f := range p.files {
			if err := writeFile(f.path, []byte(f.xml)); err != nil {
				return nil, err
			}
		}
	}
	familyVal := "swiss"
	if strings.Contains(font, "Serif") {
		familyVal = "roman"
	}
	fontTable := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:fonts xmlns:w="` + wordNS + `"><w:font w:name="` + wordFont + `"><w:family w:val="` + familyVal + `"/><w:charset w:val="80"/></w:font></w:fonts>`
	if err := writeFile("word/fontTable.xml", []byte(fontTable)); err != nil {
		return nil, err
	}
	creator := doc.Author
	if creator == "" {
		creator = "Then"
	}
	coreXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:title>` + escapeXML(doc.Title) + `</dc:title><dc:creator>` + escapeXML(creator) + `</dc:creator><cp:lastModifiedBy>Then</cp:lastModifiedBy><dcterms:created xsi:type="dcterms:W3CDTF">` + now + `</dcterms:created><dcterms:modified xsi:type="dcterms:W3CDTF">` + now + `</dcterms:modified></cp:coreProperties>`
	if err := writeFile("docProps/core.xml", []byte(coreXML)); err != nil {
		return nil, err
	}
	appXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"><Application>Then</Application><AppVersion>0.3.0</AppVersion></Properties>`
	if err := writeFile("docProps/app.xml", []byte(appXML)); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
