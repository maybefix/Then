// Package export implements Then's manuscript export pipelines:
// submission text (Kakuyomu / Narou / Plain), vertical/horizontal DOCX
// (OOXML via archive/zip), and Vivliostyle CSS Paged Media HTML for PDF.
package export

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
	"thennative/internal/notation"
)

const (
	FontNotoSerif = "Noto Serif CJK JP"
	FontNotoSans  = "Noto Sans CJK JP"
)

type Format string

const (
	FormatPDF  Format = "pdf"
	FormatDOCX Format = "docx"
)

type StartMode string

const (
	StartContinue StartMode = "continue"
	StartNewPage  StartMode = "new-page"
	StartOddPage  StartMode = "odd-page"
	StartEvenPage StartMode = "even-page"
)

type PageSize string

const (
	PageB6     PageSize = "B6"
	PageA5     PageSize = "A5"
	PageA6     PageSize = "A6"
	PageB5     PageSize = "B5"
	PageA4     PageSize = "A4"
	PageCustom PageSize = "custom"
)

type WritingMode string

const (
	WritingVertical   WritingMode = "vertical-rl"
	WritingHorizontal WritingMode = "horizontal-tb"
)

type FootnotePlacement string

const (
	FootnotePage     FootnotePlacement = "page"
	FootnoteSection  FootnotePlacement = "section"
	FootnoteDocument FootnotePlacement = "document"

	LayoutModeLegacy = "legacy"
	LayoutModeGrid   = "grid"
)

type SourceFile struct {
	ID               string    `json:"id"`
	Path             string    `json:"path"`
	Extension        string    `json:"extension"`
	DisplayName      string    `json:"displayName"`
	Title            string    `json:"title,omitempty"`
	Chars            int       `json:"chars"`
	Enabled          bool      `json:"enabled"`
	Order            int       `json:"order"`
	StartMode        StartMode `json:"startMode"`
	MarkupMode       string    `json:"markupMode"`
	FrontMatterIssue string    `json:"frontMatterIssue,omitempty"` // "" | "unclosed" | "invalid"
}

type LoadedSource struct {
	SourceFile
	Content string `json:"content"`
}

type CoverLayout struct {
	Enabled     bool    `json:"enabled"`
	Kind        string  `json:"kind"`  // "text" | "image"
	Align       string  `json:"align"` // "center" | "upper"
	TitleScale  float64 `json:"titleScale"`
	OverlayText bool    `json:"overlayText"`
	TextColor   string  `json:"textColor"` // "light" | "dark"
}

type TocLayout struct {
	Enabled bool   `json:"enabled"`
	Depth   string `json:"depth"` // "file" | "1" | "2"
	Title   string `json:"title"`
}

func (t TocLayout) MarshalJSON() ([]byte, error) {
	var depth any = "file"
	switch t.Depth {
	case "1":
		depth = 1
	case "2":
		depth = 2
	}
	return json.Marshal(struct {
		Enabled bool   `json:"enabled"`
		Depth   any    `json:"depth"`
		Title   string `json:"title"`
	}{Enabled: t.Enabled, Depth: depth, Title: t.Title})
}

func (t *TocLayout) UnmarshalJSON(data []byte) error {
	var raw struct {
		Enabled bool            `json:"enabled"`
		Depth   json.RawMessage `json:"depth"`
		Title   string          `json:"title"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	t.Enabled = raw.Enabled
	t.Title = raw.Title
	t.Depth = "file"
	if len(raw.Depth) > 0 {
		var s string
		if json.Unmarshal(raw.Depth, &s) == nil {
			if s == "1" || s == "2" || s == "file" {
				t.Depth = s
			}
		} else {
			var n int
			if json.Unmarshal(raw.Depth, &n) == nil && (n == 1 || n == 2) {
				t.Depth = strconv.Itoa(n)
			}
		}
	}
	return nil
}

type FrontMatterLayout struct {
	Cover CoverLayout `json:"cover"`
	Toc   TocLayout   `json:"toc"`
}

type CoverImage struct {
	URL        string `json:"url"`
	Path       string `json:"path,omitempty"`
	MIME       string `json:"mime"` // "image/png" | "image/jpeg"
	DataBase64 string `json:"dataBase64"`
	WidthPx    int    `json:"widthPx"`
	HeightPx   int    `json:"heightPx"`
}

type FrontMatterContent struct {
	Subtitle   string      `json:"subtitle,omitempty"`
	Author     string      `json:"author,omitempty"`
	CoverImage *CoverImage `json:"coverImage,omitempty"`
}

type PageLayout struct {
	Size           PageSize `json:"size"`
	WidthMm        float64  `json:"widthMm,omitempty"`
	HeightMm       float64  `json:"heightMm,omitempty"`
	BleedMm        float64  `json:"bleedMm,omitempty"`
	MarginTopMm    float64  `json:"marginTopMm"`
	MarginBottomMm float64  `json:"marginBottomMm"`
	MarginInnerMm  float64  `json:"marginInnerMm"`
	MarginOuterMm  float64  `json:"marginOuterMm"`
	FacingPages    bool     `json:"facingPages"`
}

type BodyLayout struct {
	WritingMode       WritingMode       `json:"writingMode"`
	Columns           int               `json:"columns"` // 1 or 2
	ColumnGapMm       float64           `json:"columnGapMm"`
	FontFamily        string            `json:"fontFamily"` // built-in or system font name
	FontSize          float64           `json:"fontSize"`
	FontSizeUnit      string            `json:"fontSizeUnit"` // "Q" | "pt"
	LineHeight        float64           `json:"lineHeight"`
	LayoutMode        string            `json:"layoutMode,omitempty"`      // "" / "legacy" | "grid"
	CharsPerLine      int               `json:"charsPerLine,omitempty"`    // grid mode: chars per column line
	LinesPerPage      int               `json:"linesPerPage,omitempty"`    // grid mode: lines per column
	LetterSpacingMm   float64           `json:"letterSpacingMm,omitempty"` // legacy mode: extra spacing in mm
	LineFeedMm        float64           `json:"lineFeedMm,omitempty"`      // legacy mode: explicit line feed in mm (0 = use LineHeight ratio)
	FigureCaptions    *bool             `json:"figureCaptions,omitempty"`  // nil means true
	FootnotePlacement FootnotePlacement `json:"footnotePlacement,omitempty"`
}

type HeadingStyle struct {
	FontFamily    string   `json:"fontFamily,omitempty"`    // "" = inherit body font
	SizeEm        float64  `json:"sizeEm,omitempty"`        // 0 = default (h1: 1.4, h2: 1.25)
	Align         string   `json:"align,omitempty"`         // "" | "start" | "center" | "end"
	SpaceBeforeEm *float64 `json:"spaceBeforeEm,omitempty"` // nil = default (0)
	SpaceAfterEm  *float64 `json:"spaceAfterEm,omitempty"`  // nil = default (0.9)
	ChapterPage   bool     `json:"chapterPage,omitempty"`   // chapter (h1): dedicated chapter title page
}

type HeadingStylesLayout struct {
	Chapter    HeadingStyle `json:"chapter,omitempty"`    // 章扉 / 見出し1 (h1)
	Subheading HeadingStyle `json:"subheading,omitempty"` // 小見出し / 見出し2 (h2)
}

type ColophonLayout struct {
	Enabled bool `json:"enabled"`
}

type ColophonContent struct {
	Title     string `json:"title,omitempty"`
	Author    string `json:"author,omitempty"`
	IssueDate string `json:"issueDate,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Printer   string `json:"printer,omitempty"`
	Note      string `json:"note,omitempty"`
}

type ResolvedColophon struct {
	Title     string `json:"title"`
	Author    string `json:"author,omitempty"`
	IssueDate string `json:"issueDate,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Printer   string `json:"printer,omitempty"`
	Note      string `json:"note,omitempty"`
}

func (b BodyLayout) ShowFigureCaptions() bool {
	return b.FigureCaptions == nil || *b.FigureCaptions
}

func (b BodyLayout) EffectiveFootnotePlacement() FootnotePlacement {
	switch b.FootnotePlacement {
	case FootnoteSection, FootnoteDocument:
		return b.FootnotePlacement
	default:
		return FootnotePage
	}
}

type HeaderLayout struct {
	Enabled          bool   `json:"enabled"`
	Content          string `json:"content"` // "none" | "title" | "chapter" | "file" | "custom"
	CustomText       string `json:"customText,omitempty"`
	HideOnTitlePage  bool   `json:"hideOnTitlePage"`
	HideOnFirstPage  bool   `json:"hideOnFirstPage"`
	DifferentOddEven bool   `json:"differentOddEven"`
}

type FooterLayout struct {
	Enabled            bool   `json:"enabled"`
	Content            string `json:"content"` // "none" | "page-number" | "title" | "custom"
	CustomText         string `json:"customText,omitempty"`
	PageNumber         bool   `json:"pageNumber"`
	PageNumberPosition string `json:"pageNumberPosition"` // "bottom-center" | "top-center" | "outer" | "inner"
	StartPageNumber    int    `json:"startPageNumber"`
	HideOnTitlePage    bool   `json:"hideOnTitlePage"`
	HideOnFirstPage    bool   `json:"hideOnFirstPage"`
	DifferentOddEven   bool   `json:"differentOddEven"`
}

type LayoutProfile struct {
	Name        string               `json:"name,omitempty"`
	Page        PageLayout           `json:"page"`
	Body        BodyLayout           `json:"body"`
	Header      HeaderLayout         `json:"header"`
	Footer      FooterLayout         `json:"footer"`
	FrontMatter FrontMatterLayout    `json:"frontMatter"`
	Headings    *HeadingStylesLayout `json:"headings,omitempty"`
	Colophon    ColophonLayout       `json:"colophon,omitempty"`
}

type SavedPreset struct {
	Name   string        `json:"name"`
	Layout LayoutProfile `json:"layout"`
}

type Job struct {
	Format               Format              `json:"format"`
	Title                string              `json:"title"`
	Sources              []SourceFile        `json:"sources"`
	Layout               LayoutProfile       `json:"layout"`
	FrontMatter          *FrontMatterContent `json:"frontMatter,omitempty"`
	Colophon             *ColophonContent    `json:"colophon,omitempty"`
	ImageURLBase         string              `json:"imageUrlBase,omitempty"`
	UnavailableImageURLs []string            `json:"unavailableImageUrls,omitempty"`
}

type Inline struct {
	Kind           string `json:"kind"` // "text" | "bold" | "ruby" | "emphasis" | "tcy" | "code" | "image" | "break" | "footnoteRef"
	Text           string `json:"text"`
	Reading        string `json:"reading,omitempty"`
	Mode           string `json:"mode,omitempty"`  // ruby: "group" | "mono"
	Style          string `json:"style,omitempty"` // emphasis: "auto" | "goma" | "dot"
	Alt            string `json:"alt,omitempty"`
	Src            string `json:"src,omitempty"`
	URL            string `json:"url,omitempty"`
	HasURL         bool   `json:"-"`
	FootnoteID     string `json:"footnoteId,omitempty"`
	FootnoteNumber int    `json:"footnoteNumber,omitempty"`
}

type Block struct {
	Kind            string   `json:"kind"` // "blank" | "paragraph" | "heading" | "list" | "code" | "figure" | "pageBreak" | "footnoteDef"
	Level           int      `json:"level"`
	Align           string   `json:"align"` // "start" | "center" | "end"
	Inlines         []Inline `json:"inlines"`
	AnchorID        string   `json:"anchorId,omitempty"`
	Caption         string   `json:"caption,omitempty"`
	PageBreakBefore bool     `json:"pageBreakBefore,omitempty"`
	FootnoteID      string   `json:"footnoteId,omitempty"`
	FootnoteNumber  int      `json:"footnoteNumber,omitempty"`
}

type Section struct {
	Source          SourceFile `json:"source"`
	Blocks          []Block    `json:"blocks"`
	ChapterTitle    string     `json:"chapterTitle"`
	AnchorID        string     `json:"anchorId,omitempty"`
	breakAtBoundary bool
}

type TocEntry struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Indent int    `json:"indent"`
}

type ResolvedCoverText struct {
	Title      string  `json:"title"`
	Subtitle   string  `json:"subtitle"`
	Author     string  `json:"author"`
	Align      string  `json:"align"`
	TitleScale float64 `json:"titleScale"`
}

type ResolvedCoverOverlay struct {
	ResolvedCoverText
	Color string `json:"color"` // "light" | "dark"
}

type ResolvedCover struct {
	Kind    string                `json:"kind"` // "text" | "image"
	Text    *ResolvedCoverText    `json:"-"`
	Image   *CoverImage           `json:"image,omitempty"`
	Overlay *ResolvedCoverOverlay `json:"overlay,omitempty"`
}

type ResolvedToc struct {
	Title   string     `json:"title"`
	Entries []TocEntry `json:"entries"`
}

type ResolvedFrontMatter struct {
	Cover *ResolvedCover `json:"cover"`
	Toc   *ResolvedToc   `json:"toc"`
}

type LinkedDocument struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Title         string               `json:"title"`
	Layout        LayoutProfile        `json:"layout"`
	Sections      []Section            `json:"sections"`
	FrontMatter   *ResolvedFrontMatter `json:"frontMatter,omitempty"`
	Colophon      *ResolvedColophon    `json:"colophon,omitempty"`
	Author        string               `json:"author,omitempty"`
}

type PageModel struct {
	PageNumber        int     `json:"pageNumber"`
	SourceID          string  `json:"sourceId"`
	SourceName        string  `json:"sourceName"`
	ChapterTitle      string  `json:"chapterTitle"`
	IsBlank           bool    `json:"isBlank"`
	IsSourceFirstPage bool    `json:"isSourceFirstPage"`
	Blocks            []Block `json:"blocks"`
}

var PageDimensions = map[PageSize][2]float64{
	PageB6: {128, 182},
	PageA5: {148, 210},
	PageA6: {105, 148},
	PageB5: {182, 257},
	PageA4: {210, 297},
}

func DefaultFrontMatterLayout() FrontMatterLayout {
	return FrontMatterLayout{
		Cover: CoverLayout{
			Enabled:     false,
			Kind:        "text",
			Align:       "center",
			TitleScale:  2,
			OverlayText: false,
			TextColor:   "light",
		},
		Toc: TocLayout{
			Enabled: false,
			Depth:   "file",
			Title:   "目次",
		},
	}
}

func DefaultLayout() LayoutProfile {
	return LayoutProfile{
		Name: "標準・縦書き文庫",
		Page: PageLayout{
			Size:           PageB6,
			MarginTopMm:    18,
			MarginBottomMm: 16,
			MarginInnerMm:  20,
			MarginOuterMm:  14,
			FacingPages:    true,
		},
		Body: BodyLayout{
			WritingMode:  WritingVertical,
			Columns:      1,
			ColumnGapMm:  8,
			FontFamily:   FontNotoSerif,
			FontSize:     13,
			FontSizeUnit: "Q",
			LineHeight:   1.75,
		},
		Header: HeaderLayout{
			Enabled: true,
			Content: "title",
		},
		Footer: FooterLayout{
			Enabled:            true,
			Content:            "page-number",
			PageNumber:         true,
			PageNumberPosition: "bottom-center",
			StartPageNumber:    1,
		},
		FrontMatter: DefaultFrontMatterLayout(),
	}
}

func WithFrontMatterDefaults(layout LayoutProfile) LayoutProfile {
	def := DefaultFrontMatterLayout()
	fm := layout.FrontMatter
	if fm.Cover.Kind != "text" && fm.Cover.Kind != "image" {
		fm.Cover.Kind = def.Cover.Kind
	}
	if fm.Cover.Align != "center" && fm.Cover.Align != "upper" {
		fm.Cover.Align = def.Cover.Align
	}
	if fm.Cover.TitleScale <= 0 {
		fm.Cover.TitleScale = def.Cover.TitleScale
	}
	if fm.Cover.TextColor != "light" && fm.Cover.TextColor != "dark" {
		fm.Cover.TextColor = def.Cover.TextColor
	}
	if fm.Toc.Depth != "file" && fm.Toc.Depth != "1" && fm.Toc.Depth != "2" {
		fm.Toc.Depth = def.Toc.Depth
	}
	if fm.Toc.Title == "" && !fm.Toc.Enabled {
		fm.Toc.Title = def.Toc.Title
	}
	layout.FrontMatter = fm
	if layout.Page.BleedMm < 0 {
		layout.Page.BleedMm = 0
	}
	if layout.Body.Columns != 2 {
		layout.Body.Columns = 1
	}
	layout.Body.FontFamily = strings.TrimSpace(layout.Body.FontFamily)
	if layout.Body.FontFamily == "" {
		layout.Body.FontFamily = FontNotoSerif
	}
	if layout.Body.FontSizeUnit != "pt" {
		layout.Body.FontSizeUnit = "Q"
	}
	if layout.Body.LayoutMode != LayoutModeGrid {
		layout.Body.LayoutMode = ""
	}
	if layout.Body.CharsPerLine < 0 {
		layout.Body.CharsPerLine = 0
	}
	if layout.Body.LinesPerPage < 0 {
		layout.Body.LinesPerPage = 0
	}
	if layout.Body.LineFeedMm < 0 {
		layout.Body.LineFeedMm = 0
	}
	if layout.Body.WritingMode != WritingHorizontal {
		layout.Body.WritingMode = WritingVertical
	}
	if layout.Headings != nil {
		normalizeHeadingStyle := func(h *HeadingStyle) {
			h.FontFamily = strings.TrimSpace(h.FontFamily)
			if h.SizeEm < 0 {
				h.SizeEm = 0
			}
			switch h.Align {
			case "", "start", "center", "end":
			default:
				h.Align = ""
			}
			if h.SpaceBeforeEm != nil && *h.SpaceBeforeEm < 0 {
				z := 0.0
				h.SpaceBeforeEm = &z
			}
			if h.SpaceAfterEm != nil && *h.SpaceAfterEm < 0 {
				z := 0.0
				h.SpaceAfterEm = &z
			}
		}
		normalizeHeadingStyle(&layout.Headings.Chapter)
		normalizeHeadingStyle(&layout.Headings.Subheading)
		layout.Headings.Subheading.ChapterPage = false
	}
	switch layout.Body.FootnotePlacement {
	case "", FootnotePage, FootnoteSection, FootnoteDocument:
	default:
		layout.Body.FootnotePlacement = ""
	}
	if layout.Footer.StartPageNumber < 1 {
		layout.Footer.StartPageNumber = 1
	}
	switch layout.Footer.PageNumberPosition {
	case "bottom-center", "top-center", "outer", "inner":
	default:
		layout.Footer.PageNumberPosition = "bottom-center"
	}
	return layout
}

func BuiltinPreset(id string) LayoutProfile {
	next := DefaultLayout()
	switch id {
	case "doujin":
		next.Name = "同人誌 B6・1段"
		next.Page.MarginTopMm = 16
		next.Page.MarginBottomMm = 16
		next.Page.MarginInnerMm = 20
		next.Page.MarginOuterMm = 14
		next.Body.FontSize = 12.5
	case "a5-2col":
		next.Name = "A5・2段組"
		next.Page.Size = PageA5
		next.Page.MarginInnerMm = 18
		next.Page.MarginOuterMm = 15
		next.Body.Columns = 2
		next.Body.ColumnGapMm = 8
		next.Body.FontSize = 11.5
	case "a4-horizontal":
		next.Name = "A4・横書き"
		next.Page.Size = PageA4
		next.Page.MarginTopMm = 20
		next.Page.MarginBottomMm = 20
		next.Page.MarginInnerMm = 22
		next.Page.MarginOuterMm = 18
		next.Body.WritingMode = WritingHorizontal
		next.Body.Columns = 1
		next.Body.FontSize = 13
		next.Body.LineHeight = 1.75
	}
	return next
}

func ResolvePageDimensions(layout LayoutProfile) (float64, float64) {
	if layout.Page.Size == PageCustom {
		w := layout.Page.WidthMm
		h := layout.Page.HeightMm
		if w <= 0 {
			w = 128
		}
		if h <= 0 {
			h = 182
		}
		return w, h
	}
	if dims, ok := PageDimensions[layout.Page.Size]; ok {
		return dims[0], dims[1]
	}
	return 128, 182
}

// ResolvePDFPageDimensions returns the physical PDF sheet size including bleed
// on all four edges (trim + 2*bleed). When BleedMm is 0 it matches
// ResolvePageDimensions.
func ResolvePDFPageDimensions(layout LayoutProfile) (float64, float64) {
	w, h := ResolvePageDimensions(layout)
	bleed := layout.Page.BleedMm
	if bleed < 0 {
		bleed = 0
	}
	return w + 2*bleed, h + 2*bleed
}

var (
	frontMatterRe     = regexp.MustCompile(`(?s)^---\r?\n(?:---(?:\r?\n|$)|(.*?)\r?\n---(?:\r?\n|$))`)
	unclosedOpenerRe  = regexp.MustCompile(`^---\r?\n`)
	yamlColonRe       = regexp.MustCompile(`:(?:\s|$)`)
	invalidFileNameRe = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
	webURLRe          = regexp.MustCompile(`(?i)^https?://`)
	otherSchemeRe     = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	windowsAbsoluteRe = regexp.MustCompile(`(?i)^[a-z]:[\\/]`)
	txtMdExtRe        = regexp.MustCompile(`(?i)\.(?:txt|md)$`)
)

func looksLikeFrontMatter(metadata string) bool {
	lines := regexp.MustCompile(`\r?\n`).Split(metadata, -1)
	hasContent := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		hasContent = true
		if yamlColonRe.MatchString(line) {
			return true
		}
	}
	return !hasContent
}

// ParseFrontMatter strips optional UTF-8 BOM and parses YAML front matter
// identically to Tauri's src/utils/frontmatter.ts.
func ParseFrontMatter(raw string) (metadata, body string, hasFrontMatter bool, unclosed bool) {
	source := strings.TrimPrefix(raw, "\uFEFF")
	m := frontMatterRe.FindStringSubmatchIndex(source)
	if m == nil {
		return "", source, false, unclosedOpenerRe.MatchString(source)
	}
	meta := ""
	if m[2] >= 0 && m[3] >= 0 {
		meta = source[m[2]:m[3]]
	}
	if !looksLikeFrontMatter(meta) {
		return "", source, false, false
	}
	return meta, source[m[1]:], true, false
}

func hasInvalidFrontMatterYAML(metadata string) bool {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte(metadata), &node); err != nil {
		return true
	}
	if len(node.Content) == 0 {
		return false
	}
	return node.Content[0].Kind != yaml.MappingNode
}

// CreateLoadedSource matches Tauri's createLoadedExportSource.
func CreateLoadedSource(path, name, rawContent string, index int) LoadedSource {
	meta, body, hasFM, unclosed := ParseFrontMatter(rawContent)
	ext := "txt"
	if dot := strings.LastIndex(name, "."); dot >= 0 && dot+1 < len(name) {
		ext = strings.ToLower(name[dot+1:])
	}
	issue := ""
	if unclosed {
		issue = "unclosed"
	} else if hasFM && strings.TrimSpace(meta) != "" {
		if hasInvalidFrontMatterYAML(meta) {
			issue = "invalid"
		}
	}
	id := path
	if id == "" {
		id = "active-document-" + itoa(index)
	}
	startMode := StartNewPage
	if index == 0 {
		startMode = StartContinue
	}
	chars := 0
	count := func(text string) int {
		n := 0
		for _, r := range text {
			if !unicode.IsSpace(r) {
				n++
				if r > 0xFFFF {
					n++
				}
			}
		}
		return n
	}
	chars = count(body)
	lines := strings.Split(normalizeNewlines(body), "\n")
	notation.PageBreakLines(lines, func(i int) { chars -= count(lines[i]) })
	return LoadedSource{
		SourceFile: SourceFile{
			ID:               id,
			Path:             path,
			Extension:        ext,
			DisplayName:      name,
			Chars:            chars,
			Enabled:          true,
			Order:            index,
			StartMode:        startMode,
			MarkupMode:       "then-markup",
			FrontMatterIssue: issue,
		},
		Content: body,
	}
}

func ExportFileName(title string, ext string) string {
	safe := strings.TrimSpace(invalidFileNameRe.ReplaceAllString(title, "_"))
	if safe == "" {
		safe = "本文連結"
	}
	return safe + "." + ext
}

func StripManuscriptExt(name string) string {
	return txtMdExtRe.ReplaceAllString(name, "")
}

func decodeSrc(src string) string {
	if decoded, err := url.PathUnescape(src); err == nil {
		return decoded
	}
	return src
}

func joinImagePath(directory, relative string) string {
	sep := "/"
	if strings.Contains(directory, `\`) || (len(directory) == 2 && directory[1] == ':') {
		sep = `\`
	}
	raw := directory + "/" + relative
	parts := regexp.MustCompile(`[\\/]+`).Split(raw, -1)
	var out []string
	for _, seg := range parts {
		if seg == "." || seg == "" {
			if len(out) == 0 && seg == "" {
				out = append(out, "")
			}
			continue
		}
		if seg == ".." {
			if len(out) > 1 {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, seg)
	}
	return strings.Join(out, sep)
}

// ResolveLocalImagePath matches Tauri's resolveLocalImagePath.
func ResolveLocalImagePath(src, documentPath string) (string, bool) {
	decoded := decodeSrc(strings.TrimSpace(src))
	if decoded == "" || webURLRe.MatchString(decoded) {
		return "", false
	}
	if windowsAbsoluteRe.MatchString(decoded) {
		return joinImagePath(decoded[:2], decoded[3:]), true
	}
	if otherSchemeRe.MatchString(decoded) {
		return "", false
	}
	if strings.HasPrefix(decoded, "/") || strings.HasPrefix(decoded, `\`) {
		return "", false
	}
	if documentPath == "" {
		return "", false
	}
	cut := max(strings.LastIndex(documentPath, "/"), strings.LastIndex(documentPath, `\`))
	if cut < 0 {
		return "", false
	}
	return joinImagePath(documentPath[:cut], decoded), true
}

// ResolveImageURL matches Tauri's resolveImageUrl.
func ResolveImageURL(src, documentPath, schemeBase string) (string, bool) {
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
	return schemeBase + url.PathEscape(filepath.ToSlash(p)), true
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
