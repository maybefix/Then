package export

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
)

const (
	vivCoverPage = "thencover"
	vivFrontPage = "thenfront"
	vivMainPage  = "thenmain"
	marginBoxCSS = "font-size: 8pt; color: #555; writing-mode: horizontal-tb; text-orientation: mixed;"
)

var vivMarginBoxNames = []string{
	"top-left", "top-center", "top-right",
	"bottom-left", "bottom-center", "bottom-right",
}

func escapeHTML(value string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return r.Replace(value)
}

func cssString(value string) string {
	escaped := strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `"`, `\"`)
	return `"` + escaped + `"`
}

func fmtNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func vivFontFile(family string) string {
	if family == FontNotoSans {
		return "NotoSansCJKjp-Regular.otf"
	}
	return "NotoSerifCJKjp-Regular.otf"
}

func vivBodyFontSize(body BodyLayout) string {
	if body.FontSizeUnit == "Q" {
		return fmtNum(body.FontSize*0.25) + "mm"
	}
	return fmtNum(body.FontSize) + "pt"
}

func vivBreakBefore(mode StartMode) string {
	switch mode {
	case StartNewPage:
		return "page"
	case StartOddPage:
		return "recto"
	case StartEvenPage:
		return "verso"
	default:
		return "auto"
	}
}

func vivHeaderContent(layout LayoutProfile, title string) (string, bool) {
	h := layout.Header
	if !h.Enabled || h.Content == "none" {
		return "", false
	}
	switch h.Content {
	case "title":
		return cssString(title), true
	case "custom":
		return cssString(h.CustomText), true
	case "chapter":
		return "string(chaptertitle)", true
	case "file":
		return "string(sourcename)", true
	default:
		return "", false
	}
}

func vivFooterContent(layout LayoutProfile, title string) (string, bool) {
	f := layout.Footer
	if !f.Enabled || f.Content == "none" {
		return "", false
	}
	switch f.Content {
	case "page-number":
		if !f.PageNumber {
			return "", false
		}
		return "counter(page)", true
	case "title":
		return cssString(title), true
	case "custom":
		return cssString(f.CustomText), true
	default:
		return "", false
	}
}

func vivFooterBoxes(layout LayoutProfile, content string) string {
	box := func(name string) string {
		return fmt.Sprintf("@%s { content: %s; %s }", name, content, marginBoxCSS)
	}
	switch layout.Footer.PageNumberPosition {
	case "top-center":
		return fmt.Sprintf("@page { @top-center { content: %s; %s } }", content, marginBoxCSS)
	case "bottom-center":
		return fmt.Sprintf("@page { %s }", box("bottom-center"))
	case "outer":
		return fmt.Sprintf("@page :recto { %s }\n@page :verso { %s }", box("bottom-left"), box("bottom-right"))
	case "inner":
		return fmt.Sprintf("@page :recto { %s }\n@page :verso { %s }", box("bottom-right"), box("bottom-left"))
	default:
		return fmt.Sprintf("@page { %s }", box("bottom-center"))
	}
}

func vivEmptyMarginBoxes() string {
	parts := make([]string, len(vivMarginBoxNames))
	for i, name := range vivMarginBoxNames {
		parts[i] = fmt.Sprintf("@%s { content: none; }", name)
	}
	return strings.Join(parts, " ")
}

func exportImageHTML(in Inline, className string) string {
	if !in.HasURL || in.URL == "" {
		alt := in.Alt
		if alt == "" {
			alt = "画像"
		}
		return `<span class="then-image-missing">［` + escapeHTML(alt) + `］</span>`
	}
	return `<img class="` + className + `" src="` + escapeHTML(in.URL) + `" alt="` + escapeHTML(in.Alt) + `">`
}

func exportInlineHTML(in Inline) string {
	return exportInlineHTMLWith(in, nil)
}

func exportInlineHTMLWith(in Inline, fnRef func(Inline) string) string {
	text := escapeHTML(in.Text)
	switch in.Kind {
	case "text":
		return text
	case "bold":
		return `<strong>` + text + `</strong>`
	case "ruby":
		return `<ruby>` + text + `<rp>（</rp><rt>` + escapeHTML(in.Reading) + `</rt><rp>）</rp></ruby>`
	case "emphasis":
		return `<span class="then-emphasis then-emphasis-` + in.Style + `">` + text + `</span>`
	case "tcy":
		return `<span class="then-tcy">` + text + `</span>`
	case "code":
		return `<code class="then-code-inline">` + text + `</code>`
	case "break":
		return "<br>"
	case "image":
		return exportImageHTML(in, "then-image-inline")
	case "footnoteRef":
		if fnRef != nil {
			return fnRef(in)
		}
		return `<sup class="then-footnote-ref">` + text + `</sup>`
	default:
		return ""
	}
}

func exportBlockHTML(b Block) string {
	return exportBlockHTMLWith(b, nil)
}

func exportBlockHTMLWith(b Block, fnRef func(Inline) string) string {
	if b.Kind == "blank" {
		return `<p class="then-blank" aria-hidden="true">&#x3000;</p>`
	}
	id := ""
	if b.AnchorID != "" {
		id = ` id="` + escapeHTML(b.AnchorID) + `"`
	}
	breakBefore := ""
	if b.PageBreakBefore {
		breakBefore = ` style="break-before: page;"`
	}
	if b.Kind == "figure" {
		for _, in := range b.Inlines {
			if in.Kind == "image" {
				caption := ""
				if b.Caption != "" {
					caption = `<figcaption class="then-figure-caption">` + escapeHTML(b.Caption) + `</figcaption>`
				}
				return `<figure` + id + breakBefore + ` class="then-block then-figure then-align-` + b.Align + `">` + exportImageHTML(in, "then-figure-image") + caption + `</figure>`
			}
		}
	}
	tag := "p"
	if b.Kind == "heading" {
		tag = "h" + strconv.Itoa(max(1, min(6, b.Level)))
	}
	var sb strings.Builder
	if b.Kind == "footnoteDef" {
		numLabel := "[^" + b.FootnoteID + "]"
		if b.FootnoteNumber > 0 {
			numLabel = strconv.Itoa(b.FootnoteNumber)
		}
		sb.WriteString(`<span class="then-footnote-num">` + escapeHTML(numLabel) + `</span> `)
	}
	for _, in := range b.Inlines {
		sb.WriteString(exportInlineHTMLWith(in, fnRef))
	}
	return `<` + tag + id + breakBefore + ` class="then-block then-` + b.Kind + ` then-align-` + b.Align + `">` + sb.String() + `</` + tag + `>`
}

func exportImageCSS(layout LayoutProfile) string {
	widthMm, heightMm := ResolvePageDimensions(layout)
	page := layout.Page
	body := layout.Body
	areaWidth := widthMm - page.MarginInnerMm - page.MarginOuterMm
	areaHeight := heightMm - page.MarginTopMm - page.MarginBottomMm
	if body.Columns > 1 {
		gaps := body.ColumnGapMm * float64(body.Columns-1)
		if body.WritingMode == WritingHorizontal {
			areaWidth = (areaWidth - gaps) / float64(body.Columns)
		} else {
			areaHeight = (areaHeight - gaps) / float64(body.Columns)
		}
	}
	mm := func(v float64) string {
		return fmtNum(math.Max(1, math.Floor(v*10)/10)) + "mm"
	}
	blockArea := areaWidth
	if body.WritingMode == WritingHorizontal {
		blockArea = areaHeight
	}
	return fmt.Sprintf(`.then-figure { display: flex; flex-direction: column; align-items: center; max-block-size: %s; margin: 0 0 0.9em; padding: 0; text-align: center; break-inside: avoid; }
.then-figure.then-align-start { align-items: flex-start; text-align: start; }
.then-figure.then-align-end { align-items: flex-end; text-align: end; }
.then-figure img { display: block; flex: 0 1 auto; min-block-size: 0; min-inline-size: 0; max-width: %s; max-height: %s; object-fit: contain; }
.then-figure-caption { flex: none; margin-block-start: 0.4em; font-size: 0.85em; line-height: 1.5; }
.then-image-inline { block-size: 1em; inline-size: auto; vertical-align: middle; }
.then-image-missing { color: #666; }`, mm(blockArea), mm(areaWidth), mm(areaHeight))
}

func vivFrontMatterCSS(doc LinkedDocument, fm ResolvedFrontMatter) string {
	layout := doc.Layout
	page := layout.Page
	widthMm, heightMm := ResolvePageDimensions(layout)
	isHoriz := layout.Body.WritingMode == WritingHorizontal
	start := max(1, layout.Footer.StartPageNumber)
	none := vivEmptyMarginBoxes()
	areaWidth := math.Max(10, widthMm-page.MarginInnerMm-page.MarginOuterMm)
	areaHeight := math.Max(10, heightMm-page.MarginTopMm-page.MarginBottomMm)

	var coverText *ResolvedCoverText
	if fm.Cover != nil {
		if fm.Cover.Kind == "image" && fm.Cover.Overlay != nil {
			ct := fm.Cover.Overlay.ResolvedCoverText
			coverText = &ct
		} else if fm.Cover.Kind == "text" && fm.Cover.Text != nil {
			coverText = fm.Cover.Text
		}
	}
	textCSS := ""
	if coverText != nil {
		upperRule := fmt.Sprintf("text-align: start; padding-top: %.2fmm;", areaHeight*0.12)
		if isHoriz {
			upperRule = fmt.Sprintf("justify-content: flex-start; padding-top: %.2fmm;", areaHeight*0.18)
		}
		textCSS = fmt.Sprintf(`.then-cover-box { box-sizing: border-box; width: %smm; height: %smm; display: flex; flex-direction: column; justify-content: center; text-align: center; }
.then-cover-upper .then-cover-box { %s }
p.then-cover-title { font-size: %sem; font-weight: 700; line-height: 1.4; margin-block: 0 0.6em; text-align: inherit; }
p.then-cover-subtitle { font-size: 1.25em; margin-block: 0 1.6em; text-align: inherit; }
p.then-cover-author { font-size: 1.15em; margin-block: 0; text-align: inherit; }`,
			fmtNum(areaWidth), fmtNum(areaHeight-1), upperRule, fmtNum(coverText.TitleScale))
	}
	imageCSS := ""
	if fm.Cover != nil && fm.Cover.Kind == "image" {
		imageCSS = fmt.Sprintf(`.then-fm-cover-image { page: %s; }
.then-cover-image { box-sizing: border-box; width: %smm; height: %smm; padding: %smm %smm %smm %smm; background-position: center; background-size: cover; background-repeat: no-repeat; }
.then-cover-light { color: #fff; text-shadow: 0 0 0.3em rgba(0, 0, 0, 0.6); }
.then-cover-dark { color: #111; text-shadow: 0 0 0.3em rgba(255, 255, 255, 0.7); }`,
			vivCoverPage, fmtNum(widthMm), fmtNum(heightMm),
			fmtNum(page.MarginTopMm), fmtNum(page.MarginOuterMm), fmtNum(page.MarginBottomMm), fmtNum(page.MarginInnerMm))
	}
	coverCSS := textCSS + "\n" + imageCSS
	tocBreak := "auto"
	if fm.Cover != nil {
		if page.FacingPages {
			tocBreak = "recto"
		} else {
			tocBreak = "page"
		}
	}
	tocCSS := ""
	if fm.Toc != nil {
		leaderMargin := "0.8em"
		tcy := " text-combine-upright: all;"
		if isHoriz {
			leaderMargin = "0.45em"
			tcy = ""
		}
		tocCSS = fmt.Sprintf(`.then-toc { break-before: %s; }
p.then-toc-title { font-size: 1.3em; font-weight: 700; margin-block: 0 1.2em; }
.then-toc-list { list-style: none; margin: 0; padding: 0; }
.then-toc-entry { margin: 0; padding: 0; }
.then-toc-indent-1 { padding-inline-start: 1em; }
.then-toc-indent-2 { padding-inline-start: 2em; }
.then-toc-link { display: flex; color: inherit; text-decoration: none; }
.then-toc-label { flex: 0 1 auto; }
.then-toc-leader { flex: 1 1 auto; min-inline-size: 2em; margin-inline: 0.3em; margin-block-end: %s; border-block-end: 1px dotted currentColor; }
.then-toc-link::after { content: target-counter(attr(href url), page); flex: none;%s }`,
			tocBreak, leaderMargin, tcy)
	}

	return fmt.Sprintf(`@page %s { margin: 0; counter-increment: page 0; %s }
@page %s { counter-increment: page 0; %s }
@page %s:first, %s:first { counter-increment: page %d; }
@page %s:nth(1 of %s):blank { counter-increment: page 0; %s }
.then-fm { page: %s; }
%s
%s`,
		vivCoverPage, none,
		vivFrontPage, none,
		vivCoverPage, vivFrontPage, start-1,
		vivMainPage, vivMainPage, none,
		vivFrontPage,
		coverCSS,
		tocCSS,
	)
}

func vivCoverTextHTML(text ResolvedCoverText) string {
	var sb strings.Builder
	sb.WriteString(`<p class="then-cover-title">` + escapeHTML(text.Title) + `</p>`)
	if text.Subtitle != "" {
		sb.WriteString(`<p class="then-cover-subtitle">` + escapeHTML(text.Subtitle) + `</p>`)
	}
	if text.Author != "" {
		sb.WriteString(`<p class="then-cover-author">` + escapeHTML(text.Author) + `</p>`)
	}
	return `<div class="then-cover-box">` + sb.String() + `</div>`
}

func vivFrontMatterHTML(fm ResolvedFrontMatter) string {
	var parts []string
	if fm.Cover != nil {
		if fm.Cover.Kind == "image" && fm.Cover.Image != nil {
			src := fm.Cover.Image.URL
			if src == "" {
				src = fmt.Sprintf("data:%s;base64,%s", fm.Cover.Image.MIME, fm.Cover.Image.DataBase64)
			}
			src = strings.ReplaceAll(src, `"`, "%22")
			colorClass := ""
			alignClass := ""
			overlayHTML := ""
			if fm.Cover.Overlay != nil {
				colorClass = " then-cover-" + fm.Cover.Overlay.Color
				alignClass = " then-cover-" + fm.Cover.Overlay.Align
				overlayHTML = vivCoverTextHTML(fm.Cover.Overlay.ResolvedCoverText)
			}
			bgStyle := escapeHTML(fmt.Sprintf(`background-image: url("%s");`, src))
			parts = append(parts, fmt.Sprintf(`<section class="then-fm-cover-image%s"><div class="then-cover-image%s" style="%s">%s</div></section>`, alignClass, colorClass, bgStyle, overlayHTML))
		} else if fm.Cover.Kind == "text" && fm.Cover.Text != nil {
			parts = append(parts, fmt.Sprintf(`<section class="then-fm then-fm-cover then-cover-%s">%s</section>`, fm.Cover.Text.Align, vivCoverTextHTML(*fm.Cover.Text)))
		}
	}
	if fm.Toc != nil {
		var entries strings.Builder
		for _, entry := range fm.Toc.Entries {
			entries.WriteString(fmt.Sprintf(
				`<li class="then-toc-entry then-toc-indent-%d"><a class="then-toc-link" href="#%s"><span class="then-toc-label">%s</span><span class="then-toc-leader"></span></a></li>`,
				entry.Indent, escapeHTML(entry.ID), escapeHTML(entry.Label),
			))
		}
		parts = append(parts, fmt.Sprintf(`<nav class="then-fm then-toc"><p class="then-toc-title">%s</p><ol class="then-toc-list">%s</ol></nav>`, escapeHTML(fm.Toc.Title), entries.String()))
	}
	return strings.Join(parts, "\n")
}

func resolveRelativeURL(ref, baseURL string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(r).String()
}

// VivliostyleOptions controls optional runtime adjustments (such as system font
// fallback when bundled Noto CJK OTF files are not shipped alongside the app).
type VivliostyleOptions struct {
	UseSystemFonts bool
}

// A forced page boundary around a column container is handled by the page
// flow. Inside one, Vivliostyle can treat the same boundary as a column break.
func vivSplitColumns(doc LinkedDocument) bool {
	if doc.Layout.Body.Columns <= 1 {
		return false
	}
	for _, sec := range doc.Sections {
		if sec.breakAtBoundary {
			return true
		}
		for _, b := range sec.Blocks {
			if b.PageBreakBefore {
				return true
			}
		}
	}
	return false
}

type vivFootnoteEntry struct {
	id         string
	anchorID   string
	number     int
	label      string
	inlines    []Inline
	hasDef     bool
	referenced bool
}

type vivSectionFootnotes struct {
	title   string
	blocks  []Block
	byID    map[string]*vivFootnoteEntry
	ordered []*vivFootnoteEntry
	orphans []*vivFootnoteEntry
	emitted map[string]bool
}

type vivFootnotePlan struct {
	enabled   bool
	placement FootnotePlacement
	sections  []vivSectionFootnotes
}

func vivHasFootnotes(doc LinkedDocument) bool {
	for _, sec := range doc.Sections {
		for _, b := range sec.Blocks {
			if b.Kind == "footnoteDef" {
				return true
			}
			for _, in := range b.Inlines {
				if in.Kind == "footnoteRef" {
					return true
				}
			}
		}
	}
	return false
}

func buildVivFootnotePlan(doc LinkedDocument) vivFootnotePlan {
	if !vivHasFootnotes(doc) {
		return vivFootnotePlan{}
	}
	placement := doc.Layout.Body.EffectiveFootnotePlacement()
	plan := vivFootnotePlan{
		enabled:   true,
		placement: placement,
		sections:  make([]vivSectionFootnotes, len(doc.Sections)),
	}
	globalNum := 0

	for si, sec := range doc.Sections {
		title := strings.TrimSpace(sec.ChapterTitle)
		if title == "" {
			title = StripManuscriptExt(sec.Source.DisplayName)
		}
		sf := vivSectionFootnotes{
			title:   title,
			byID:    make(map[string]*vivFootnoteEntry),
			emitted: make(map[string]bool),
		}
		// 1. Collect definitions and filter them out of body blocks cleanly.
		var defOrder []string
		body := make([]Block, 0, len(sec.Blocks))
		carryPageBreak := false
		removedSinceLastBody := false
		for _, b := range sec.Blocks {
			if b.Kind == "footnoteDef" {
				if b.PageBreakBefore {
					carryPageBreak = true
				}
				removedSinceLastBody = true
				if _, exists := sf.byID[b.FootnoteID]; !exists {
					sf.byID[b.FootnoteID] = &vivFootnoteEntry{
						id:      b.FootnoteID,
						inlines: b.Inlines,
						hasDef:  true,
					}
					defOrder = append(defOrder, b.FootnoteID)
				}
				continue
			}
			if b.Kind == "blank" && removedSinceLastBody && len(body) > 0 && body[len(body)-1].Kind == "blank" {
				// Collapse duplicate blank lines created by extracting a mid-document footnoteDef.
				continue
			}
			if carryPageBreak && b.Kind != "blank" {
				b.PageBreakBefore = true
				carryPageBreak = false
			}
			if b.Kind != "blank" {
				removedSinceLastBody = false
			}
			body = append(body, b)
		}
		// Strip trailing blank lines left behind exclusively by extracted trailing footnoteDefs.
		if removedSinceLastBody {
			for len(body) > 0 && body[len(body)-1].Kind == "blank" {
				body = body[:len(body)-1]
			}
		}
		sf.blocks = body

		// 2. Discover references in appearance order and assign numbers + anchors.
		localNum := 0
		anchorSeq := 0
		for _, b := range body {
			for _, in := range b.Inlines {
				if in.Kind != "footnoteRef" {
					continue
				}
				entry := sf.byID[in.FootnoteID]
				if entry == nil {
					entry = &vivFootnoteEntry{id: in.FootnoteID}
					sf.byID[in.FootnoteID] = entry
				}
				if !entry.referenced {
					entry.referenced = true
					anchorSeq++
					entry.anchorID = fmt.Sprintf("then-fn-s%d-%d", si+1, anchorSeq)
					if placement == FootnoteDocument {
						globalNum++
						entry.number = globalNum
					} else {
						localNum++
						entry.number = localNum
					}
					entry.label = strconv.Itoa(entry.number)
					sf.ordered = append(sf.ordered, entry)
				}
			}
		}
		for _, id := range defOrder {
			entry := sf.byID[id]
			if entry != nil && !entry.referenced {
				anchorSeq++
				entry.anchorID = fmt.Sprintf("then-fn-s%d-%d", si+1, anchorSeq)
				entry.label = "[^" + entry.id + "]"
				sf.orphans = append(sf.orphans, entry)
			}
		}
		plan.sections[si] = sf
	}
	return plan
}

func vivRenderInlineList(inlines []Inline) string {
	var sb strings.Builder
	for _, in := range inlines {
		sb.WriteString(exportInlineHTML(in))
	}
	return sb.String()
}

func vivEndnotesListHTML(entries []*vivFootnoteEntry) string {
	var sb strings.Builder
	sb.WriteString(`<ol class="then-endnotes-list">`)
	for _, entry := range entries {
		if !entry.hasDef {
			continue
		}
		sb.WriteString(`<li class="then-endnote-item" id="` + escapeHTML(entry.anchorID) + `">` +
			`<span class="then-endnote-num">` + escapeHTML(entry.label) + `</span>` +
			`<span class="then-endnote-body">` + vivRenderInlineList(entry.inlines) + `</span>` +
			`</li>`)
	}
	sb.WriteString(`</ol>`)
	return sb.String()
}

func vivSectionEndnotesHTML(sf *vivSectionFootnotes, orphansOnly bool) string {
	var entries []*vivFootnoteEntry
	if !orphansOnly {
		for _, e := range sf.ordered {
			if e.hasDef {
				entries = append(entries, e)
			}
		}
	}
	entries = append(entries, sf.orphans...)
	if len(entries) == 0 {
		return ""
	}
	return `<aside class="then-endnotes" aria-label="脚注">` + vivEndnotesListHTML(entries) + `</aside>`
}

func vivDocumentEndnotesHTML(plan vivFootnotePlan) string {
	if !plan.enabled || plan.placement != FootnoteDocument {
		return ""
	}
	type group struct {
		title   string
		entries []*vivFootnoteEntry
	}
	var groups []group
	for i := range plan.sections {
		sf := &plan.sections[i]
		var entries []*vivFootnoteEntry
		for _, e := range sf.ordered {
			if e.hasDef {
				entries = append(entries, e)
			}
		}
		entries = append(entries, sf.orphans...)
		if len(entries) > 0 {
			groups = append(groups, group{title: sf.title, entries: entries})
		}
	}
	if len(groups) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(`<section class="then-viv-section then-doc-endnotes" style="break-before: page;" aria-label="注">`)
	sb.WriteString(`<h2 class="then-endnotes-title">注</h2>`)
	multi := len(groups) > 1
	for _, g := range groups {
		if multi && g.title != "" {
			sb.WriteString(`<h3 class="then-endnotes-group-title">` + escapeHTML(g.title) + `</h3>`)
		}
		sb.WriteString(vivEndnotesListHTML(g.entries))
	}
	sb.WriteString(`</section>`)
	return sb.String()
}

func vivFootnoteCSS(layout LayoutProfile, plan vivFootnotePlan) string {
	if !plan.enabled {
		return ""
	}
	isHoriz := layout.Body.WritingMode == WritingHorizontal
	if isHoriz {
		return `
@page {
  @footnote {
    margin-block-start: 0.9em;
    padding-block-start: 0.45em;
  }
  @footnote ::before {
    border-block-start: 0.5pt solid #666;
    margin-block-end: 0.65em;
    margin-inline-start: 0;
    margin-inline-end: 65%;
  }
}
.then-viv-section { counter-reset: footnote; }
.then-footnote {
  float: footnote;
  footnote-display: block;
  footnote-policy: line;
  font-size: 0.78em;
  line-height: 1.5;
  font-weight: 400;
  font-style: normal;
  padding-inline-start: 1.5em;
  text-indent: -1.5em;
  text-align: start;
  margin-block: 0 0.28em;
}
.then-footnote::footnote-call {
  content: counter(footnote);
  font-size: 0.68em;
  line-height: 0;
  vertical-align: super;
  padding-inline-start: 0.08em;
}
.then-footnote::footnote-marker {
  content: counter(footnote) ". ";
  font-size: 0.9em;
  color: #333;
  padding-inline-end: 0.2em;
}
sup.then-footnote-ref {
  font-size: 0.68em;
  line-height: 0;
  vertical-align: super;
  padding-inline-start: 0.08em;
}
.then-footnote-link { color: inherit; text-decoration: none; }
.then-endnotes {
  border-block-start: 0.5pt solid #777;
  margin-block-start: 1.5em;
  padding-block-start: 0.65em;
  font-size: 0.8em;
  line-height: 1.5;
}
.then-doc-endnotes { font-size: 0.84em; line-height: 1.55; }
.then-endnotes-title { font-size: 1.25em; font-weight: 700; margin-block: 0 1em; }
.then-endnotes-group-title { font-size: 1.05em; font-weight: 700; margin-block: 1em 0.5em; break-after: avoid-page; }
.then-endnotes-list { list-style: none; margin: 0; padding: 0; }
.then-endnote-item { display: flex; align-items: baseline; gap: 0.45em; margin-block: 0 0.35em; break-inside: avoid; }
.then-endnote-num { flex: none; min-inline-size: 1.4em; text-align: end; color: #333; }
.then-endnote-body { flex: 1 1 auto; min-inline-size: 0; }`
	}
	return `
@page {
  @footnote {
    margin-block-start: 0.9em;
    padding-block-start: 0.45em;
  }
  @footnote ::before {
    border-block-start: 0.5pt solid #666;
    margin-block-end: 0.65em;
    margin-inline-start: 0;
    margin-inline-end: 65%;
  }
}
.then-viv-section { counter-reset: footnote; }
.then-footnote {
  float: footnote;
  footnote-display: block;
  footnote-policy: line;
  font-size: 0.78em;
  line-height: 1.5;
  font-weight: 400;
  font-style: normal;
  padding-inline-start: 1.35em;
  text-indent: -1.35em;
  text-align: start;
  margin-block: 0 0.28em;
}
.then-footnote::footnote-call {
  content: counter(footnote);
  font-size: 0.65em;
  line-height: 0;
  text-combine-upright: all;
  vertical-align: super;
  padding-inline-start: 0.1em;
}
.then-footnote::footnote-marker {
  content: counter(footnote);
  text-combine-upright: all;
  font-size: 0.9em;
  color: #333;
  padding-inline-end: 0.35em;
}
sup.then-footnote-ref {
  font-size: 0.65em;
  line-height: 0;
  text-combine-upright: all;
  vertical-align: super;
  padding-inline-start: 0.1em;
}
.then-footnote-link { color: inherit; text-decoration: none; }
.then-endnotes {
  border-block-start: 0.5pt solid #777;
  margin-block-start: 1.5em;
  padding-block-start: 0.65em;
  font-size: 0.8em;
  line-height: 1.5;
}
.then-doc-endnotes { font-size: 0.84em; line-height: 1.55; }
.then-endnotes-title { font-size: 1.25em; font-weight: 700; margin-block: 0 1em; }
.then-endnotes-group-title { font-size: 1.05em; font-weight: 700; margin-block: 1em 0.5em; break-after: avoid-page; }
.then-endnotes-list { list-style: none; margin: 0; padding: 0; }
.then-endnote-item { display: flex; align-items: baseline; gap: 0.4em; margin-block: 0 0.35em; break-inside: avoid; }
.then-endnote-num { flex: none; min-inline-size: 1.2em; text-align: center; text-combine-upright: all; color: #333; }
.then-endnote-body { flex: 1 1 auto; min-inline-size: 0; }`
}

func vivSectionsHTML(doc LinkedDocument, sideBreak, groupColumns string, fnPlan vivFootnotePlan) string {
	var sections, groups []string
	groupBreak := "auto"
	flushGroup := func() {
		if len(sections) > 0 {
			groups = append(groups, fmt.Sprintf(`<div style="break-before: %s; %s">%s</div>`,
				groupBreak, groupColumns, strings.Join(sections, "\n")))
			sections = sections[:0]
		}
	}
	for i, sec := range doc.Sections {
		brk := vivBreakBefore(sec.Source.StartMode)
		if i == 0 {
			brk = "auto"
			if doc.FrontMatter != nil {
				brk = sideBreak
			}
		}
		if groupColumns != "" && brk != "auto" {
			flushGroup()
			groupBreak, brk = brk, "auto"
		}
		srcName := StripManuscriptExt(sec.Source.DisplayName)
		marker := fmt.Sprintf(`<span class="then-viv-srcmark" style="string-set: sourcename %s;"></span>`, cssString(srcName))
		id := ""
		if sec.AnchorID != "" {
			id = ` id="` + escapeHTML(sec.AnchorID) + `"`
		}
		srcBlocks := sec.Blocks
		var fnRef func(Inline) string
		var sf *vivSectionFootnotes
		if fnPlan.enabled {
			sf = &fnPlan.sections[i]
			srcBlocks = sf.blocks
			fnRef = func(in Inline) string {
				entry := sf.byID[in.FootnoteID]
				label := in.Text
				if entry != nil && entry.label != "" {
					label = entry.label
				}
				if fnPlan.placement == FootnotePage {
					if entry != nil && entry.hasDef && !sf.emitted[entry.id] {
						sf.emitted[entry.id] = true
						return `&#x2060;<span class="then-footnote" data-fn-num="` + escapeHTML(label) + `">` + vivRenderInlineList(entry.inlines) + `</span>`
					}
					return `&#x2060;<sup class="then-footnote-ref">` + escapeHTML(label) + `</sup>`
				}
				if entry != nil && entry.hasDef && entry.anchorID != "" {
					return `&#x2060;<sup class="then-footnote-ref"><a class="then-footnote-link" href="#` + escapeHTML(entry.anchorID) + `">` + escapeHTML(label) + `</a></sup>`
				}
				return `&#x2060;<sup class="then-footnote-ref">` + escapeHTML(label) + `</sup>`
			}
		}
		blocks := make([]string, 0, len(srcBlocks)+1)
		appendSection := func() {
			sections = append(sections, fmt.Sprintf(`<section%s class="then-viv-section" style="break-before: %s;">%s%s</section>`,
				id, brk, marker, strings.Join(blocks, "\n")))
		}
		for _, b := range srcBlocks {
			if groupColumns != "" && b.PageBreakBefore {
				appendSection()
				flushGroup()
				groupBreak, brk, id, marker = "page", "auto", "", ""
				blocks = blocks[:0]
				b.PageBreakBefore = false
			}
			blocks = append(blocks, exportBlockHTMLWith(b, fnRef))
		}
		if sf != nil {
			switch fnPlan.placement {
			case FootnotePage:
				if tail := vivSectionEndnotesHTML(sf, true); tail != "" {
					blocks = append(blocks, tail)
				}
			case FootnoteSection:
				if tail := vivSectionEndnotesHTML(sf, false); tail != "" {
					blocks = append(blocks, tail)
				}
			}
		}
		appendSection()
	}
	if docEnd := vivDocumentEndnotesHTML(fnPlan); docEnd != "" {
		if groupColumns != "" {
			flushGroup()
			groupBreak = "page"
		}
		sections = append(sections, docEnd)
	}
	if groupColumns != "" {
		flushGroup()
		return strings.Join(groups, "\n")
	}
	return strings.Join(sections, "\n")
}

// BuildVivliostyleHTML builds the CSS Paged Media HTML document matching Tauri's
// buildLinkedVivliostyleHtml byte-for-byte when UseSystemFonts is false.
func BuildVivliostyleHTML(doc LinkedDocument, baseURL string, opts ...VivliostyleOptions) string {
	var opt VivliostyleOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	layout := doc.Layout
	widthMm, heightMm := ResolvePageDimensions(layout)
	body := layout.Body
	page := layout.Page
	fontURL := resolveRelativeURL("/fonts/"+vivFontFile(body.FontFamily), baseURL)
	codeFontURL := resolveRelativeURL("/fonts/NotoSansCJKjp-Regular.otf", baseURL)

	isHoriz := body.WritingMode == WritingHorizontal
	emphasisPos := "over right"
	tcyStyle := "all"
	if isHoriz {
		emphasisPos = "over"
		tcyStyle = "none"
	}

	headerBox := ""
	if h, ok := vivHeaderContent(layout, doc.Title); ok {
		headerBox = fmt.Sprintf("@page { @top-center { content: %s; %s } }", h, marginBoxCSS)
	}
	footerBox := ""
	if f, ok := vivFooterContent(layout, doc.Title); ok {
		footerBox = vivFooterBoxes(layout, f)
	}
	startOffset := max(0, layout.Footer.StartPageNumber-1)
	sideBreak := "page"
	if page.FacingPages {
		sideBreak = "recto"
	}

	columnsCSS := ""
	if body.Columns > 1 {
		columnsCSS = fmt.Sprintf("column-count: %d; column-gap: %smm; column-fill: auto;", body.Columns, fmtNum(body.ColumnGapMm))
	}
	groupColumns := ""
	if vivSplitColumns(doc) {
		groupColumns, columnsCSS = columnsCSS, ""
	}
	fnPlan := buildVivFootnotePlan(doc)
	sectionsHTML := vivSectionsHTML(doc, sideBreak, groupColumns, fnPlan)
	docHTML := sectionsHTML
	if doc.FrontMatter != nil {
		docHTML = vivFrontMatterHTML(*doc.FrontMatter) + `<div class="then-main">` + sectionsHTML + `</div>`
	}

	frontCSS := ""
	if doc.FrontMatter != nil {
		frontCSS = vivFrontMatterCSS(doc, *doc.FrontMatter)
	}
	bodyTail := ""
	mainRule := ""
	if doc.FrontMatter == nil {
		bodyTail = fmt.Sprintf("%s\n  counter-reset: page %d;", columnsCSS, startOffset)
	} else {
		mainRule = fmt.Sprintf(".then-main { page: %s; %s }", vivMainPage, columnsCSS)
	}

	bodyFontFace := fmt.Sprintf(`@font-face {
  font-family: "%s";
  src: url("%s") format("opentype");
  font-style: normal; font-weight: 400; font-display: block;
}`, body.FontFamily, fontURL)
	rootFontStack := fmt.Sprintf(`"%s", serif`, body.FontFamily)
	codeFontFace := fmt.Sprintf(`@font-face {
  font-family: "Then Code";
  src: url("%s") format("opentype");
  font-style: normal; font-weight: 400; font-display: block;
}`, codeFontURL)

	if opt.UseSystemFonts {
		bodyFontFace = ""
		codeFontFace = ""
		if body.FontFamily == FontNotoSans {
			rootFontStack = `"Noto Sans CJK JP", "Yu Gothic", "YuGothic", "BIZ UDPGothic", "Hiragino Sans", "Meiryo", sans-serif`
		} else {
			rootFontStack = `"Noto Serif CJK JP", "Yu Mincho", "YuMincho", "BIZ UDPMincho", "Hiragino Mincho ProN", "MS PMincho", serif`
		}
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<base href="%s">
<title>%s</title>
<style>
%s
@page {
  size: %smm %smm;
  margin-top: %smm;
  margin-bottom: %smm;
}
@page :recto { margin-left: %smm; margin-right: %smm; }
@page :verso { margin-left: %smm; margin-right: %smm; }
%s
%s
%s
:root {
  font-family: %s;
  font-size: %s;
  line-height: %s;
  writing-mode: %s;
  text-orientation: mixed;
  orphans: 2; widows: 2;
}
html, body { margin: 0; padding: 0; }
body {
  color: #000; background: #fff;
  line-break: strict; word-break: normal; overflow-wrap: break-word;
  %s
}
%s
.then-viv-section { break-after: auto; }
.then-viv-srcmark { display: inline; font-size: 0; line-height: 0; }
p, h1, h2, h3, h4, h5, h6 { margin-block: 0 0.9em; margin-inline: 0; padding: 0; text-align: start; }
p.then-blank { margin-block-end: 0.9em; }
h1, h2, h3, h4, h5, h6 { break-after: avoid-page; font-weight: 700; string-set: chaptertitle content(text); }
h1 { font-size: 1.4em; }
h2 { font-size: 1.25em; }
h3 { font-size: 1.15em; }
.then-align-center { text-align: center; }
.then-align-end { text-align: end; }
ruby { ruby-align: center; ruby-position: over; }
rt { font-size: 0.5em; }
.then-emphasis { text-emphasis-position: %s; }
.then-emphasis-auto, .then-emphasis-goma { text-emphasis-style: sesame; }
.then-emphasis-dot { text-emphasis-style: dot; }
.then-tcy { text-combine-upright: %s; }
%s
.then-code, .then-code-inline { font-family: "Then Code", monospace; font-size: 0.92em; }
.then-code { white-space: pre-wrap; text-align: start; }
strong { font-weight: 700; }
%s
</style>
</head>
<body><main class="then-viv-document">%s</main></body>
</html>`,
		escapeHTML(baseURL),
		escapeHTML(doc.Title),
		bodyFontFace,
		fmtNum(widthMm), fmtNum(heightMm),
		fmtNum(page.MarginTopMm), fmtNum(page.MarginBottomMm),
		fmtNum(page.MarginInnerMm), fmtNum(page.MarginOuterMm),
		fmtNum(page.MarginOuterMm), fmtNum(page.MarginInnerMm),
		headerBox,
		footerBox,
		frontCSS,
		rootFontStack,
		vivBodyFontSize(body),
		fmtNum(body.LineHeight),
		string(body.WritingMode),
		bodyTail,
		mainRule,
		emphasisPos,
		tcyStyle,
		codeFontFace,
		exportImageCSS(layout)+vivFootnoteCSS(layout, fnPlan),
		docHTML,
	)
}
