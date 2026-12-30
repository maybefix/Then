package export

import (
	"errors"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"thennative/internal/notation"
)

// astLine represents one parsed manuscript line matching Tauri's LineNode.
type astLine struct {
	lineIndex      int
	source         string
	kind           string // "blank" | "paragraph" | "heading" | "list" | "comment" | "code"
	level          int
	marker         string
	jitsuki        bool
	align          string // "" | "start" | "center" | "end"
	codeFence      bool
	footnoteID     string
	footnoteNumber int
	inlineMarkups  []astMarkup
}

type astRubyItem struct {
	text    string
	reading string
}

type astMarkup struct {
	kind           string // "ruby" | "emphasis" | "tcy" | "bold" | "code" | "image" | "layoutAlign" | "aozoraAnnotation"
	fullStart      int    // byte offset within line.source
	fullEnd        int    // byte offset within line.source
	fullText       string
	contentText    string
	rubyText       string
	rubyMode       string // "" | "group" | "mono"
	rubyItems      []astRubyItem
	emStyle        string // "" | "auto" | "goma" | "dot"
	imageSrc       string
	align          string
	footnoteNumber int
}

var (
	reLeadingSpace   = regexp.MustCompile(`^[ \t　]*`)
	reHeadingLine    = regexp.MustCompile(`^(#{1,6})(\s+|$)`)
	reJitsukiLine    = regexp.MustCompile(`^(>>)(\s*)`)
	reUnorderedList  = regexp.MustCompile(`^(\s*)([-*+])(\s+)`)
	reOrderedList    = regexp.MustCompile(`^(\s*)(\d+[.)])(\s+)`)
	reLayoutAlign    = regexp.MustCompile(`\[\(al:(start|center|end)\)\]`)
	reLayoutInvoke   = regexp.MustCompile(`\[([^\[\]\n]*?)\((rb|em|tcy)(?:,([^)]*))?\)\]`)
	reLegacyRuby     = regexp.MustCompile(`｜([^《》｜]+)《([^《》]+)》|([一-龠々〆ヶ]+)《([^《》]+)》`)
	reAozoraNote     = regexp.MustCompile(`［＃[^］]+］`)
	reLegacyEmphasis = regexp.MustCompile(`《《([^《》]+)》》`)
	reImageMarkup    = regexp.MustCompile(`!\[([^\[\]\n]*)\]\(([^()\s]+)(?:\s+"[^"\n]*")?\)`)
	reBoldMarkup     = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reFootnoteRef    = regexp.MustCompile(`\[\^([^\s\[\]]+)\]`)
	reBacktickRun    = regexp.MustCompile("`+")
	reCRNormalize    = regexp.MustCompile(`\r\n?`)
)

func normalizeNewlines(text string) string {
	return reCRNormalize.ReplaceAllString(text, "\n")
}

func leadingSpaceLen(line string) int {
	m := reLeadingSpace.FindStringIndex(line)
	if m == nil {
		return 0
	}
	return m[1]
}

func escapedSlashOffset(line string) int {
	start := leadingSpaceLen(line)
	if strings.HasPrefix(line[start:], `\//`) {
		return start
	}
	return -1
}

func sliceWithoutSlashEscape(source string, from, to int) string {
	if from < 0 {
		from = 0
	}
	if to > len(source) {
		to = len(source)
	}
	if from >= to {
		return ""
	}
	esc := escapedSlashOffset(source)
	if esc < from || esc >= to {
		return source[from:to]
	}
	return source[from:esc] + source[esc+1:to]
}

func findCodeSpans(text string) [][3]int {
	// Returns [start, end, ticks] in byte offsets, matching CommonMark inline code spans.
	runs := reBacktickRun.FindAllStringIndex(text, -1)
	if len(runs) < 2 {
		return nil
	}
	var spans [][3]int
	for i := 0; i < len(runs); i++ {
		openLen := runs[i][1] - runs[i][0]
		matched := -1
		for j := i + 1; j < len(runs); j++ {
			if runs[j][1]-runs[j][0] == openLen {
				matched = j
				break
			}
		}
		if matched < 0 {
			continue
		}
		spans = append(spans, [3]int{runs[i][0], runs[matched][1], openLen})
		i = matched
	}
	return spans
}

func isJSSpace(r rune) bool {
	return r == '\uFEFF' || (r != '\u0085' && unicode.IsSpace(r))
}

func splitMonoRubyBase(baseText, readingText string) []astRubyItem {
	bases := []rune(baseText)
	readings := strings.FieldsFunc(strings.TrimFunc(readingText, isJSSpace), isJSSpace)
	if len(readings) != len(bases) || len(bases) <= 1 {
		return nil
	}
	items := make([]astRubyItem, len(bases))
	for i, r := range bases {
		items[i] = astRubyItem{text: string(r), reading: readings[i]}
	}
	return items
}

type rawCandidate struct {
	start, end int
	markup     astMarkup
	valid      bool
}

func parseInlines(text string, baseOffset int) []astMarkup {
	codeSpans := findCodeSpans(text)
	inCode := func(start, end int) bool {
		for _, span := range codeSpans {
			if start < span[1] && span[0] < end {
				return true
			}
		}
		return false
	}

	var raw []rawCandidate
	for _, span := range codeSpans {
		full := text[span[0]:span[1]]
		ticks := span[2]
		raw = append(raw, rawCandidate{
			start: span[0], end: span[1], valid: true,
			markup: astMarkup{
				kind:        "code",
				fullStart:   baseOffset + span[0],
				fullEnd:     baseOffset + span[1],
				fullText:    full,
				contentText: full[ticks : len(full)-ticks],
			},
		})
	}

	for _, m := range reLayoutInvoke.FindAllStringSubmatchIndex(text, -1) {
		if inCode(m[0], m[1]) {
			continue
		}
		full := text[m[0]:m[1]]
		content := strings.TrimRightFunc(text[m[2]:m[3]], isJSSpace)
		method := text[m[4]:m[5]]
		arg := ""
		if m[6] >= 0 {
			arg = strings.TrimFunc(text[m[6]:m[7]], isJSSpace)
		}
		mk := astMarkup{
			fullStart:   baseOffset + m[0],
			fullEnd:     baseOffset + m[1],
			fullText:    full,
			contentText: content,
		}
		valid := true
		switch method {
		case "rb":
			if arg == "" {
				valid = false
			} else {
				mk.kind = "ruby"
				mk.rubyText = arg
				if items := splitMonoRubyBase(content, arg); items != nil {
					mk.rubyMode = "mono"
					mk.rubyItems = items
				} else {
					mk.rubyMode = "group"
				}
			}
		case "em":
			mk.kind = "emphasis"
			switch arg {
			case "goma":
				mk.emStyle = "goma"
			case "dot":
				mk.emStyle = "dot"
			default:
				mk.emStyle = "auto"
			}
		case "tcy":
			mk.kind = "tcy"
		}
		raw = append(raw, rawCandidate{start: m[0], end: m[1], markup: mk, valid: valid})
	}

	for _, m := range reLayoutAlign.FindAllStringSubmatchIndex(text, -1) {
		if inCode(m[0], m[1]) {
			continue
		}
		val := text[m[2]:m[3]]
		raw = append(raw, rawCandidate{
			start: m[0], end: m[1], valid: true,
			markup: astMarkup{
				kind:        "layoutAlign",
				fullStart:   baseOffset + m[0],
				fullEnd:     baseOffset + m[1],
				fullText:    text[m[0]:m[1]],
				contentText: "al:" + val,
				align:       val,
			},
		})
	}

	for _, m := range reLegacyRuby.FindAllStringSubmatchIndex(text, -1) {
		if inCode(m[0], m[1]) {
			continue
		}
		base, reading := "", ""
		if m[2] >= 0 {
			base, reading = text[m[2]:m[3]], text[m[4]:m[5]]
		} else {
			base, reading = text[m[6]:m[7]], text[m[8]:m[9]]
		}
		mk := astMarkup{
			kind:        "ruby",
			fullStart:   baseOffset + m[0],
			fullEnd:     baseOffset + m[1],
			fullText:    text[m[0]:m[1]],
			contentText: base,
			rubyText:    reading,
			rubyMode:    "group",
		}
		if items := splitMonoRubyBase(base, reading); items != nil {
			mk.rubyMode = "mono"
			mk.rubyItems = items
		}
		raw = append(raw, rawCandidate{start: m[0], end: m[1], markup: mk, valid: true})
	}

	for _, m := range reAozoraNote.FindAllStringIndex(text, -1) {
		if inCode(m[0], m[1]) {
			continue
		}
		full := text[m[0]:m[1]]
		cmd := full[len("［＃") : len(full)-len("］")]
		raw = append(raw, rawCandidate{
			start: m[0], end: m[1], valid: true,
			markup: astMarkup{
				kind:        "aozoraAnnotation",
				fullStart:   baseOffset + m[0],
				fullEnd:     baseOffset + m[1],
				fullText:    full,
				contentText: cmd,
			},
		})
	}

	for _, m := range reLegacyEmphasis.FindAllStringSubmatchIndex(text, -1) {
		if inCode(m[0], m[1]) {
			continue
		}
		raw = append(raw, rawCandidate{
			start: m[0], end: m[1], valid: true,
			markup: astMarkup{
				kind:        "emphasis",
				fullStart:   baseOffset + m[0],
				fullEnd:     baseOffset + m[1],
				fullText:    text[m[0]:m[1]],
				contentText: text[m[2]:m[3]],
				emStyle:     "auto",
			},
		})
	}

	for _, m := range reImageMarkup.FindAllStringSubmatchIndex(text, -1) {
		if inCode(m[0], m[1]) {
			continue
		}
		raw = append(raw, rawCandidate{
			start: m[0], end: m[1], valid: true,
			markup: astMarkup{
				kind:        "image",
				fullStart:   baseOffset + m[0],
				fullEnd:     baseOffset + m[1],
				fullText:    text[m[0]:m[1]],
				contentText: text[m[2]:m[3]],
				imageSrc:    text[m[4]:m[5]],
			},
		})
	}

	for _, m := range reBoldMarkup.FindAllStringSubmatchIndex(text, -1) {
		if inCode(m[0], m[1]) {
			continue
		}
		raw = append(raw, rawCandidate{
			start: m[0], end: m[1], valid: true,
			markup: astMarkup{
				kind:        "bold",
				fullStart:   baseOffset + m[0],
				fullEnd:     baseOffset + m[1],
				fullText:    text[m[0]:m[1]],
				contentText: text[m[2]:m[3]],
			},
		})
	}

	for _, m := range reFootnoteRef.FindAllStringSubmatchIndex(text, -1) {
		if inCode(m[0], m[1]) {
			continue
		}
		if baseOffset == 0 && m[0] <= 3 && strings.TrimLeft(text[:m[0]], " ") == "" && m[1] < len(text) && text[m[1]] == ':' {
			continue
		}
		raw = append(raw, rawCandidate{
			start: m[0], end: m[1], valid: true,
			markup: astMarkup{
				kind:        "footnoteRef",
				fullStart:   baseOffset + m[0],
				fullEnd:     baseOffset + m[1],
				fullText:    text[m[0]:m[1]],
				contentText: text[m[2]:m[3]],
			},
		})
	}

	sort.SliceStable(raw, func(i, j int) bool {
		if raw[i].start != raw[j].start {
			return raw[i].start < raw[j].start
		}
		return (raw[i].end - raw[i].start) > (raw[j].end - raw[j].start)
	})

	var out []astMarkup
	currentEnd := -1
	for _, item := range raw {
		if item.start > currentEnd {
			currentEnd = item.end - 1
			if item.valid {
				out = append(out, item.markup)
			}
		}
	}
	return out
}

func parseDocumentLines(text string) []astLine {
	normalized := normalizeNewlines(text)
	rawLines := strings.Split(normalized, "\n")
	roles := notation.BlockRoles(rawLines)
	out := make([]astLine, len(rawLines))

	for i, line := range rawLines {
		node := astLine{
			lineIndex: i,
			source:    line,
			kind:      "paragraph",
		}
		role := roles[i]
		if role == notation.CommentRole {
			node.kind = "comment"
		} else if role == notation.FenceRole || role == notation.CodeRole {
			node.kind = "code"
			node.codeFence = role == notation.FenceRole
		} else if role == notation.PageBreakRole {
			node.kind = notation.PageBreakKind
		} else if role == notation.FootnoteDefRole {
			if def, ok := notation.ParseFootnoteDef(line); ok {
				node.kind = notation.FootnoteDefKind
				node.marker = line[:def.PrefixBytes]
				node.footnoteID = def.ID
				node.inlineMarkups = parseInlines(line[def.PrefixBytes:], def.PrefixBytes)
			}
		} else if line == "" {
			node.kind = "blank"
		} else {
			if m := reLayoutAlign.FindStringSubmatch(line); m != nil {
				node.align = m[1]
			}
			if m := reHeadingLine.FindStringSubmatch(line); m != nil {
				node.kind = "heading"
				node.level = len(m[1])
				node.marker = m[0]
				node.inlineMarkups = parseInlines(line[len(m[0]):], len(m[0]))
			} else if m := reJitsukiLine.FindStringSubmatch(line); m != nil {
				node.marker = m[0]
				node.jitsuki = true
				node.align = "end"
				node.inlineMarkups = parseInlines(line[len(m[0]):], len(m[0]))
			} else if m := reUnorderedList.FindStringSubmatch(line); m != nil {
				indent := strings.ReplaceAll(m[1], "\t", "  ")
				node.kind = "list"
				node.level = min(6, len(indent)/2)
				node.inlineMarkups = parseInlines(line, 0)
			} else if m := reOrderedList.FindStringSubmatch(line); m != nil {
				indent := strings.ReplaceAll(m[1], "\t", "  ")
				node.kind = "list"
				node.level = min(6, len(indent)/2)
				node.inlineMarkups = parseInlines(line, 0)
			} else {
				node.inlineMarkups = parseInlines(line, 0)
			}

			if len(node.inlineMarkups) > 0 &&
				node.inlineMarkups[0].kind == "aozoraAnnotation" &&
				node.inlineMarkups[0].contentText == "地付き" &&
				node.inlineMarkups[0].fullStart == 0 {
				node.jitsuki = true
				node.align = "end"
			}
			if node.align == "end" {
				node.jitsuki = true
			}
		}
		out[i] = node
	}
	// Resolve footnote display numbers across the document in reference order.
	hasFootnotes := false
	for _, n := range out {
		if n.kind == notation.FootnoteDefKind {
			hasFootnotes = true
			break
		}
		for _, mk := range n.inlineMarkups {
			if mk.kind == "footnoteRef" {
				hasFootnotes = true
				break
			}
		}
		if hasFootnotes {
			break
		}
	}
	if hasFootnotes {
		fnIdx := notation.ParseFootnotes(normalized)
		for i := range out {
			if out[i].kind == notation.FootnoteDefKind {
				out[i].footnoteNumber = fnIdx.NumberFor(out[i].footnoteID)
			}
			for j := range out[i].inlineMarkups {
				if out[i].inlineMarkups[j].kind == "footnoteRef" {
					out[i].inlineMarkups[j].footnoteNumber = fnIdx.NumberFor(out[i].inlineMarkups[j].contentText)
				}
			}
		}
	}
	return out
}

func markupToExportInlines(mk astMarkup) []Inline {
	switch mk.kind {
	case "layoutAlign":
		return nil
	case "code":
		return []Inline{{Kind: "code", Text: mk.contentText}}
	case "aozoraAnnotation":
		if mk.contentText == "地付き" {
			return nil
		}
		return []Inline{{Kind: "text", Text: mk.fullText}}
	case "ruby":
		if mk.rubyMode == "mono" && len(mk.rubyItems) > 0 {
			out := make([]Inline, len(mk.rubyItems))
			for i, item := range mk.rubyItems {
				out[i] = Inline{Kind: "ruby", Text: item.text, Reading: item.reading, Mode: "mono"}
			}
			return out
		}
		return []Inline{{Kind: "ruby", Text: mk.contentText, Reading: mk.rubyText, Mode: "group"}}
	case "emphasis":
		style := mk.emStyle
		if style == "" {
			style = "auto"
		}
		return []Inline{{Kind: "emphasis", Text: mk.contentText, Style: style}}
	case "tcy":
		return []Inline{{Kind: "tcy", Text: mk.contentText}}
	case "image":
		return []Inline{{Kind: "image", Alt: mk.contentText, Src: mk.imageSrc}}
	case "footnoteRef":
		label := "?"
		if mk.footnoteNumber > 0 {
			label = strconv.Itoa(mk.footnoteNumber)
		}
		return []Inline{{Kind: "footnoteRef", Text: label, FootnoteID: mk.contentText, FootnoteNumber: mk.footnoteNumber}}
	default:
		return []Inline{{Kind: "bold", Text: mk.contentText}}
	}
}

func lineToExportBlock(line astLine) Block {
	if line.kind == notation.PageBreakKind {
		return Block{Kind: notation.PageBreakKind}
	}
	cursor := 0
	if line.kind == "heading" || line.jitsuki || line.kind == notation.FootnoteDefKind {
		cursor = len(line.marker)
	}
	var inlines []Inline
	for _, mk := range line.inlineMarkups {
		from := max(cursor, mk.fullStart)
		to := mk.fullEnd
		if from > cursor {
			inlines = append(inlines, Inline{Kind: "text", Text: sliceWithoutSlashEscape(line.source, cursor, from)})
		}
		inlines = append(inlines, markupToExportInlines(mk)...)
		cursor = max(cursor, to)
	}
	if cursor < len(line.source) {
		inlines = append(inlines, Inline{Kind: "text", Text: sliceWithoutSlashEscape(line.source, cursor, len(line.source))})
	}
	var visible []Inline
	for _, in := range inlines {
		if in.Kind != "text" || strings.TrimSpace(in.Text) != "" {
			visible = append(visible, in)
		}
	}
	isFigure := line.kind == "paragraph" && len(visible) == 1 && visible[0].Kind == "image"
	kind := line.kind
	if isFigure {
		kind = "figure"
	}
	align := line.align
	if align == "" {
		if line.jitsuki {
			align = "end"
		} else if isFigure {
			align = "center"
		} else {
			align = "start"
		}
	}
	return Block{
		Kind:           kind,
		Level:          line.level,
		Align:          align,
		Inlines:        inlines,
		FootnoteID:     line.footnoteID,
		FootnoteNumber: line.footnoteNumber,
	}
}

func linesToExportBlocks(lines []astLine) []Block {
	var blocks []Block
	var code *Block
	for _, line := range lines {
		if line.kind == "comment" {
			continue
		}
		if line.kind == "code" {
			if line.codeFence {
				if code != nil && len(code.Inlines) > 0 {
					blocks = append(blocks, *code)
				}
				if code != nil {
					code = nil
				} else {
					code = &Block{Kind: "code", Align: "start"}
				}
				continue
			}
			if code == nil {
				continue
			}
			if len(code.Inlines) > 0 {
				code.Inlines = append(code.Inlines, Inline{Kind: "break"})
			}
			code.Inlines = append(code.Inlines, Inline{Kind: "text", Text: line.source})
			continue
		}
		blocks = append(blocks, lineToExportBlock(line))
	}
	return blocks
}

func mergeSoftBreaks(blocks []Block) []Block {
	var out []Block
	var pending *Block
	flush := func() {
		if pending != nil {
			out = append(out, *pending)
			pending = nil
		}
	}
	for _, b := range blocks {
		if b.Kind == "blank" {
			flush()
			continue
		}
		if b.Kind == "heading" || b.Kind == "code" || b.Kind == "figure" || b.Kind == notation.PageBreakKind || b.Kind == notation.FootnoteDefKind {
			flush()
			out = append(out, b)
			continue
		}
		if pending != nil && pending.Align == b.Align {
			pending.Inlines = append(pending.Inlines, Inline{Kind: "break"})
			pending.Inlines = append(pending.Inlines, b.Inlines...)
		} else {
			flush()
			copied := append([]Inline(nil), b.Inlines...)
			pending = &Block{
				Kind:    "paragraph",
				Level:   b.Level,
				Align:   b.Align,
				Inlines: copied,
			}
		}
	}
	flush()
	return out
}

// applyPageBreaks binds a directive to the next renderable block. Leading and
// trailing directives are resolved at file boundaries, where parity can also
// be specified. A run of directives never creates a block of its own.
func applyPageBreaks(blocks []Block) (body []Block, leading, trailing bool) {
	pending := false
	for _, block := range blocks {
		if block.Kind == notation.PageBreakKind {
			pending = true
			continue
		}
		if pending {
			if len(body) == 0 {
				leading = true
			} else {
				block.PageBreakBefore = true
			}
		}
		body = append(body, block)
		pending = false
	}
	return body, leading, pending
}

func resolveBlockImages(blocks []Block, documentPath string, job Job) []Block {
	unavailable := make(map[string]bool, len(job.UnavailableImageURLs))
	for _, u := range job.UnavailableImageURLs {
		unavailable[u] = true
	}
	captions := job.Layout.Body.ShowFigureCaptions()
	out := make([]Block, len(blocks))
	for i, block := range blocks {
		hasImage := false
		for _, in := range block.Inlines {
			if in.Kind == "image" {
				hasImage = true
				break
			}
		}
		if !hasImage {
			out[i] = block
			continue
		}
		inlines := make([]Inline, len(block.Inlines))
		var firstImg *Inline
		for j, in := range block.Inlines {
			if in.Kind == "image" {
				resolved, ok := ResolveImageURLForExport(in.Src, documentPath, job.ImageURLBase)
				if ok && !unavailable[resolved] {
					in.URL = resolved
					in.HasURL = true
				} else {
					in.URL = ""
					in.HasURL = false
				}
				if firstImg == nil {
					cp := in
					firstImg = &cp
				}
			}
			inlines[j] = in
		}
		block.Inlines = inlines
		if block.Kind == "figure" && captions && firstImg != nil && firstImg.HasURL {
			block.Caption = strings.TrimSpace(firstImg.Alt)
		} else {
			block.Caption = ""
		}
		out[i] = block
	}
	return out
}

// ResolveImageURLForExport matches Tauri's resolveImageUrl (preserving Windows path escaping).
func ResolveImageURLForExport(src, documentPath, schemeBase string) (string, bool) {
	trimmed := strings.TrimSpace(src)
	if webURLRe.MatchString(trimmed) {
		return trimmed, true
	}
	if schemeBase == "" {
		return "", false
	}
	p, ok := ResolveLocalImagePath(trimmed, documentPath)
	if !ok {
		return "", false
	}
	return schemeBase + url.QueryEscape(p), true
}

func blockPlainText(b Block) string {
	var sb strings.Builder
	for _, in := range b.Inlines {
		sb.WriteString(in.Text)
	}
	return strings.TrimSpace(sb.String())
}

func firstHeadingText(blocks []Block, fallback string) string {
	for _, b := range blocks {
		if b.Kind == "heading" {
			if txt := blockPlainText(b); txt != "" {
				return txt
			}
			return fallback
		}
	}
	return fallback
}

func resolveCover(settings CoverLayout, content *FrontMatterContent, title, author string) *ResolvedCover {
	if !settings.Enabled {
		return nil
	}
	scale := settings.TitleScale
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		scale = 2
	}
	subtitle := ""
	if content != nil {
		subtitle = strings.TrimSpace(content.Subtitle)
	}
	text := ResolvedCoverText{
		Title:      title,
		Subtitle:   subtitle,
		Author:     author,
		Align:      settings.Align,
		TitleScale: scale,
	}
	if settings.Kind == "image" && content != nil && content.CoverImage != nil {
		var overlay *ResolvedCoverOverlay
		if settings.OverlayText {
			overlay = &ResolvedCoverOverlay{
				ResolvedCoverText: text,
				Color:             settings.TextColor,
			}
		}
		imgCopy := *content.CoverImage
		return &ResolvedCover{
			Kind:    "image",
			Image:   &imgCopy,
			Overlay: overlay,
		}
	}
	return &ResolvedCover{
		Kind: "text",
		Text: &text,
	}
}

func anchorTocTargets(sections []Section, depth string) ([]Section, []TocEntry) {
	var entries []TocEntry
	out := make([]Section, len(sections))
	maxDepth := 0
	if depth == "1" {
		maxDepth = 1
	} else if depth == "2" {
		maxDepth = 2
	}
	for si, sec := range sections {
		secCopy := sec
		secCopy.AnchorID = "then-toc-s" + strconv.Itoa(si)
		entries = append(entries, TocEntry{ID: secCopy.AnchorID, Label: secCopy.ChapterTitle, Indent: 0})
		if depth == "file" {
			out[si] = secCopy
			continue
		}
		leadIndex := -1
		mergedLevel := -1
		for bi, b := range secCopy.Blocks {
			if b.PageBreakBefore {
				break
			}
			if b.Kind == "heading" {
				leadIndex = bi
				if blockPlainText(b) == secCopy.ChapterTitle {
					mergedLevel = b.Level
				}
				break
			}
		}
		blocks := make([]Block, len(secCopy.Blocks))
		for bi, b := range secCopy.Blocks {
			if b.Kind != "heading" || b.Level > maxDepth || (bi == leadIndex && mergedLevel >= 0) {
				blocks[bi] = b
				continue
			}
			label := blockPlainText(b)
			if label == "" {
				blocks[bi] = b
				continue
			}
			id := "then-toc-s" + strconv.Itoa(si) + "-b" + strconv.Itoa(bi)
			indent := b.Level
			if mergedLevel >= 0 {
				indent = max(1, b.Level-mergedLevel)
			}
			entries = append(entries, TocEntry{ID: id, Label: label, Indent: min(2, indent)})
			b.AnchorID = id
			blocks[bi] = b
		}
		secCopy.Blocks = blocks
		out[si] = secCopy
	}
	return out, entries
}

// CreateLinkedDocument matches Tauri's createLinkedExportDocument.
func CreateLinkedDocument(job Job, loadedSources []LoadedSource) (LinkedDocument, error) {
	byID := make(map[string]LoadedSource, len(loadedSources))
	for _, s := range loadedSources {
		byID[s.ID] = s
	}
	var enabled []SourceFile
	for _, s := range job.Sources {
		if s.Enabled {
			enabled = append(enabled, s)
		}
	}
	sort.SliceStable(enabled, func(i, j int) bool {
		return enabled[i].Order < enabled[j].Order
	})
	if len(enabled) == 0 {
		return LinkedDocument{}, errors.New("出力対象の本文ファイルを1つ以上選択してください")
	}

	layout := WithFrontMatterDefaults(job.Layout)
	job.Layout = layout

	sections := make([]Section, 0, len(enabled))
	pendingBreak := false
	for _, src := range enabled {
		loaded, ok := byID[src.ID]
		if !ok {
			return LinkedDocument{}, errors.New("本文ファイルを読み込めませんでした: " + src.DisplayName)
		}
		lines := parseDocumentLines(loaded.Content)
		rawBlocks := linesToExportBlocks(lines)
		blocks, leading, trailing := applyPageBreaks(mergeSoftBreaks(resolveBlockImages(rawBlocks, src.Path, job)))
		if len(blocks) == 0 && (trailing || pendingBreak) {
			pendingBreak = true
			continue
		}
		breakAtBoundary := len(sections) > 0 && (pendingBreak || leading)
		if breakAtBoundary && src.StartMode == StartContinue {
			src.StartMode = StartNewPage
		}
		pendingBreak = trailing
		fallbackTitle := StripManuscriptExt(src.DisplayName)
		chapterTitle := src.Title
		if chapterTitle == "" {
			chapterTitle = firstHeadingText(blocks, fallbackTitle)
		}
		sections = append(sections, Section{
			Source:          src,
			Blocks:          blocks,
			ChapterTitle:    chapterTitle,
			breakAtBoundary: breakAtBoundary,
		})
	}
	if len(sections) == 0 {
		// An all-directive manuscript still has an empty body sheet.
		src := enabled[0]
		title := src.Title
		if title == "" {
			title = StripManuscriptExt(src.DisplayName)
		}
		sections = append(sections, Section{Source: src, ChapterTitle: title})
	}

	title := strings.TrimSpace(job.Title)
	if title == "" {
		title = "本文連結"
	}
	author := ""
	if job.FrontMatter != nil {
		author = strings.TrimSpace(job.FrontMatter.Author)
	}

	var resolvedToc *ResolvedToc
	if layout.FrontMatter.Toc.Enabled {
		anchored, entries := anchorTocTargets(sections, layout.FrontMatter.Toc.Depth)
		sections = anchored
		tocTitle := strings.TrimSpace(layout.FrontMatter.Toc.Title)
		if tocTitle == "" {
			tocTitle = "目次"
		}
		resolvedToc = &ResolvedToc{Title: tocTitle, Entries: entries}
	}
	cover := resolveCover(layout.FrontMatter.Cover, job.FrontMatter, title, author)
	var fm *ResolvedFrontMatter
	if cover != nil || resolvedToc != nil {
		fm = &ResolvedFrontMatter{Cover: cover, Toc: resolvedToc}
	}

	var colophon *ResolvedColophon
	if layout.Colophon.Enabled {
		col := ResolvedColophon{
			Title:  title,
			Author: author,
		}
		if job.Colophon != nil {
			if t := strings.TrimSpace(job.Colophon.Title); t != "" {
				col.Title = t
			}
			if a := strings.TrimSpace(job.Colophon.Author); a != "" {
				col.Author = a
			}
			col.IssueDate = strings.TrimSpace(job.Colophon.IssueDate)
			col.Publisher = strings.TrimSpace(job.Colophon.Publisher)
			col.Printer = strings.TrimSpace(job.Colophon.Printer)
			col.Note = strings.TrimSpace(job.Colophon.Note)
		}
		colophon = &col
	}

	return LinkedDocument{
		SchemaVersion: 2,
		Title:         title,
		Layout:        layout,
		Sections:      sections,
		FrontMatter:   fm,
		Colophon:      colophon,
		Author:        author,
	}, nil
}

// CollectExportImageURLs returns distinct resolved image URLs referenced by the job.
func CollectExportImageURLs(job Job, loadedSources []LoadedSource) []string {
	probeJob := job
	probeJob.UnavailableImageURLs = nil
	doc, err := CreateLinkedDocument(probeJob, loadedSources)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, sec := range doc.Sections {
		for _, b := range sec.Blocks {
			for _, in := range b.Inlines {
				if in.Kind == "image" && in.HasURL && !seen[in.URL] {
					seen[in.URL] = true
					out = append(out, in.URL)
				}
			}
		}
	}
	return out
}

func pageCapacity(layout LayoutProfile) (pageCap, lineCap int) {
	widthMm, heightMm := ResolvePageDimensions(layout)
	contentWidth := math.Max(20, widthMm-layout.Page.MarginInnerMm-layout.Page.MarginOuterMm)
	contentHeight := math.Max(20, heightMm-layout.Page.MarginTopMm-layout.Page.MarginBottomMm)
	fontMm := layout.Body.FontSize * 0.352778
	if layout.Body.FontSizeUnit == "Q" {
		fontMm = layout.Body.FontSize * 0.25
	}
	lineMeasure := contentHeight
	blockMeasure := contentWidth
	if layout.Body.WritingMode == WritingHorizontal {
		lineMeasure = contentWidth
		blockMeasure = contentHeight
	}
	charsPerLine := max(8, int(math.Floor(lineMeasure/math.Max(1.5, fontMm))))
	lines := max(4, int(math.Floor(blockMeasure/math.Max(2, fontMm*layout.Body.LineHeight))))
	page := max(80, int(math.Floor(float64(charsPerLine*lines*layout.Body.Columns)*0.9)))
	return page, charsPerLine
}

// EstimateFrontMatterPages matches Tauri's estimateFrontMatterPages.
func EstimateFrontMatterPages(doc LinkedDocument) int {
	if doc.FrontMatter == nil {
		return 0
	}
	padToEven := func(p int) int {
		if doc.Layout.Page.FacingPages && p%2 == 1 {
			return p + 1
		}
		return p
	}
	pages := 0
	if doc.FrontMatter.Cover != nil {
		pages += padToEven(1)
	}
	if doc.FrontMatter.Toc != nil {
		pageCap, lineCap := pageCapacity(doc.Layout)
		lines := max(4, int(math.Floor(float64(pageCap)/0.9/float64(lineCap)/float64(doc.Layout.Body.Columns))))
		pages += padToEven(int(math.Ceil(float64(len(doc.FrontMatter.Toc.Entries)+2) / float64(lines))))
	}
	return pages
}

func inlineUTF16Len(in Inline) int {
	if in.Kind == "image" {
		return 1
	}
	n := 0
	for _, r := range in.Text {
		if r > 0xFFFF {
			n += 2
		} else {
			n++
		}
	}
	return n
}

func blockUTF16Len(b Block) int {
	total := 0
	for _, in := range b.Inlines {
		total += inlineUTF16Len(in)
	}
	return total
}

func sliceUTF16(s string, units int) (string, string) {
	if units <= 0 {
		return "", s
	}
	count := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if count+w > units {
			return s[:i], s[i:]
		}
		count += w
		if count == units {
			end := i + utf8.RuneLen(r)
			return s[:end], s[end:]
		}
	}
	return s, ""
}

func splitInline(in Inline, length int) (*Inline, *Inline) {
	if length <= 0 {
		cp := in
		return nil, &cp
	}
	if length >= inlineUTF16Len(in) {
		cp := in
		return &cp, nil
	}
	if in.Kind == "ruby" {
		cp := in
		return nil, &cp
	}
	headText, tailText := sliceUTF16(in.Text, length)
	h := in
	h.Text = headText
	t := in
	t.Text = tailText
	return &h, &t
}

func takeInlines(inlines []Inline, length int) ([]Inline, []Inline) {
	var head, tail []Inline
	rem := length
	for _, in := range inlines {
		if len(tail) > 0 {
			tail = append(tail, in)
			continue
		}
		l := inlineUTF16Len(in)
		if rem >= l {
			head = append(head, in)
			rem -= l
			continue
		}
		h, t := splitInline(in, rem)
		if h != nil {
			head = append(head, *h)
		}
		if t != nil {
			tail = append(tail, *t)
		}
		rem = 0
	}
	return head, tail
}

type workingPage struct {
	PageModel
	used int
}

// PaginateLinkedDocument estimates physical body pages matching Tauri's paginateLinkedDocument.
func PaginateLinkedDocument(doc LinkedDocument) []PageModel {
	pageCap, lineCap := pageCapacity(doc.Layout)
	var pages []workingPage
	startNum := doc.Layout.Footer.StartPageNumber

	addSourcePage := func(sourceID, sourceName, chapterTitle string, isFirst bool) *workingPage {
		pages = append(pages, workingPage{
			PageModel: PageModel{
				PageNumber:        startNum + len(pages),
				SourceID:          sourceID,
				SourceName:        sourceName,
				ChapterTitle:      chapterTitle,
				IsSourceFirstPage: isFirst,
			},
		})
		return &pages[len(pages)-1]
	}

	for si, sec := range doc.Sections {
		if si > 0 && sec.Source.StartMode != StartContinue {
			requestedParity := -1
			if sec.Source.StartMode == StartOddPage {
				requestedParity = 1
			} else if sec.Source.StartMode == StartEvenPage {
				requestedParity = 0
			}
			nextNum := startNum + len(pages)
			if requestedParity >= 0 && nextNum%2 != requestedParity {
				pages = append(pages, workingPage{
					PageModel: PageModel{PageNumber: nextNum, IsBlank: true},
				})
			}
			addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, true)
		} else if len(pages) == 0 {
			addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, true)
		} else if sec.Source.StartMode == StartContinue {
			cur := &pages[len(pages)-1]
			if cur.IsBlank || cur.used >= pageCap {
				addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, true)
			}
		}

		sourceFirstPage := true
		for _, origBlock := range sec.Blocks {
			if origBlock.PageBreakBefore && len(pages[len(pages)-1].Blocks) > 0 {
				addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, sourceFirstPage)
			}
			block := &origBlock
			blockPasses := 0
			maxPasses := max(64, int(math.Ceil(float64(blockUTF16Len(origBlock))/float64(lineCap)))+8)
			for block != nil {
				var page *workingPage
				if len(pages) == 0 || pages[len(pages)-1].IsBlank {
					page = addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, sourceFirstPage)
				} else {
					page = &pages[len(pages)-1]
				}
				if page.SourceID != sec.Source.ID && page.used == 0 {
					page.SourceID = sec.Source.ID
					page.SourceName = sec.Source.DisplayName
					page.ChapterTitle = sec.ChapterTitle
					page.IsSourceFirstPage = sourceFirstPage
				}
				if block.Kind == "figure" {
					if len(page.Blocks) > 0 {
						page = addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, sourceFirstPage)
					}
					page.Blocks = append(page.Blocks, *block)
					page.used = pageCap
					block = nil
					sourceFirstPage = false
					continue
				}
				rawLen := blockUTF16Len(*block)
				if block.Kind == "blank" {
					rawLen = lineCap
				}
				headingExtra := 0
				if block.Kind == "heading" {
					headingExtra = lineCap
				}
				required := max(1, rawLen+headingExtra)
				remaining := pageCap - page.used
				if block.Kind == "heading" && len(page.Blocks) > 0 && remaining < required+lineCap {
					page = addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, sourceFirstPage)
				}
				available := max(0, pageCap-page.used-headingExtra)
				if required <= pageCap-page.used || rawLen == 0 {
					page.Blocks = append(page.Blocks, *block)
					page.used += required
					block = nil
					sourceFirstPage = false
					continue
				}
				pageIsEmpty := len(page.Blocks) == 0
				blockPasses++
				forcePlace := pageIsEmpty || blockPasses >= maxPasses
				if available < min(lineCap, rawLen) {
					if forcePlace {
						page.Blocks = append(page.Blocks, *block)
						page.used = pageCap
						block = nil
						sourceFirstPage = false
						continue
					}
					addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, sourceFirstPage)
					continue
				}
				head, tail := takeInlines(block.Inlines, available)
				if len(head) == 0 {
					if forcePlace {
						page.Blocks = append(page.Blocks, *block)
						page.used = pageCap
						block = nil
						sourceFirstPage = false
						continue
					}
					addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, sourceFirstPage)
					continue
				}
				headBlock := *block
				headBlock.Inlines = head
				page.Blocks = append(page.Blocks, headBlock)
				page.used = pageCap
				sourceFirstPage = false
				if len(tail) > 0 {
					next := *block
					next.Kind = "paragraph"
					next.PageBreakBefore = false
					next.Inlines = tail
					block = &next
					addSourcePage(sec.Source.ID, sec.Source.DisplayName, sec.ChapterTitle, false)
				} else {
					block = nil
				}
			}
		}
	}

	out := make([]PageModel, len(pages))
	for i, p := range pages {
		out[i] = p.PageModel
	}
	return out
}

// EstimateTotalPages returns estimated body + front-matter (+ colophon) page count.
func EstimateTotalPages(doc LinkedDocument) int {
	total := len(PaginateLinkedDocument(doc)) + EstimateFrontMatterPages(doc)
	if doc.Colophon != nil {
		total++
	}
	return total
}
