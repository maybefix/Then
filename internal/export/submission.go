package export

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
	"thennative/internal/notation"
)

type SubmissionTarget string

const (
	TargetKakuyomu SubmissionTarget = "kakuyomu"
	TargetNarou    SubmissionTarget = "narou"
	TargetPlain    SubmissionTarget = "plain"
)

type SubmissionHeadingMode string

const (
	HeadingKeepText    SubmissionHeadingMode = "keep-text"
	HeadingRemoveFirst SubmissionHeadingMode = "remove-first"
	HeadingRemoveAll   SubmissionHeadingMode = "remove-all"
)

type SubmissionLineEnding string

const (
	LineEndingCRLF SubmissionLineEnding = "crlf"
	LineEndingLF   SubmissionLineEnding = "lf"
)

type NarouEmphasisMode string

const (
	NarouEmphasisRubyDots NarouEmphasisMode = "ruby-dots"
	NarouEmphasisPlain    NarouEmphasisMode = "plain"
)

type SubmissionOptions struct {
	Target            SubmissionTarget      `json:"target"`
	HeadingMode       SubmissionHeadingMode `json:"headingMode"`
	SourceSeparator   string                `json:"sourceSeparator"`
	LineEnding        SubmissionLineEnding  `json:"lineEnding"`
	NarouEmphasisMode NarouEmphasisMode     `json:"narouEmphasisMode"`
}

func DefaultSubmissionOptions() SubmissionOptions {
	return SubmissionOptions{
		Target:            TargetKakuyomu,
		HeadingMode:       HeadingKeepText,
		SourceSeparator:   "\n\n\n",
		LineEnding:        LineEndingCRLF,
		NarouEmphasisMode: NarouEmphasisRubyDots,
	}
}

func NormalizeSubmissionOptions(opts SubmissionOptions) SubmissionOptions {
	def := DefaultSubmissionOptions()
	switch opts.Target {
	case TargetKakuyomu, TargetNarou, TargetPlain:
	default:
		opts.Target = def.Target
	}
	switch opts.HeadingMode {
	case HeadingKeepText, HeadingRemoveFirst, HeadingRemoveAll:
	default:
		opts.HeadingMode = def.HeadingMode
	}
	switch opts.LineEnding {
	case LineEndingCRLF, LineEndingLF:
	default:
		opts.LineEnding = def.LineEnding
	}
	switch opts.NarouEmphasisMode {
	case NarouEmphasisRubyDots, NarouEmphasisPlain:
	default:
		opts.NarouEmphasisMode = def.NarouEmphasisMode
	}
	return opts
}

type SubmissionWarning struct {
	SourceID   string `json:"sourceId"`
	SourceName string `json:"sourceName"`
	Line       int    `json:"line,omitempty"`
	Kind       string `json:"kind"`
	Message    string `json:"message"`
}

type SubmissionResult struct {
	Target      SubmissionTarget    `json:"target"`
	Text        string              `json:"text"`
	Chars       int                 `json:"chars"`
	SourceCount int                 `json:"sourceCount"`
	Warnings    []SubmissionWarning `json:"warnings"`
}

type submissionInline struct {
	isMarkup bool
	text     string
	markup   astMarkup
}

type submissionLine struct {
	sourceLine int
	kind       string
	level      int
	inlines    []submissionInline
}

type submissionSection struct {
	source SourceFile
	lines  []submissionLine
}

func buildSubmissionSection(src LoadedSource) submissionSection {
	astLines := parseDocumentLines(src.Content)
	lines := make([]submissionLine, 0, len(astLines))
	for _, block := range astLines {
		if block.kind == "comment" || block.kind == notation.PageBreakKind {
			continue
		}
		cursor := 0
		var inlines []submissionInline
		if block.kind == "heading" || block.jitsuki {
			cursor = len(block.marker)
		} else if block.kind == notation.FootnoteDefKind {
			cursor = len(block.marker)
			label := "※[^" + block.footnoteID + "] "
			if block.footnoteNumber > 0 {
				label = "※" + strconv.Itoa(block.footnoteNumber) + " "
			}
			inlines = append(inlines, submissionInline{text: label})
		}
		for _, mk := range block.inlineMarkups {
			if mk.fullStart < cursor {
				continue
			}
			if mk.fullStart > cursor {
				inlines = append(inlines, submissionInline{
					text: sliceWithoutSlashEscape(block.source, cursor, mk.fullStart),
				})
			}
			inlines = append(inlines, submissionInline{isMarkup: true, markup: mk})
			cursor = mk.fullEnd
		}
		if cursor < len(block.source) {
			inlines = append(inlines, submissionInline{
				text: sliceWithoutSlashEscape(block.source, cursor, len(block.source)),
			})
		}
		lines = append(lines, submissionLine{
			sourceLine: block.lineIndex + 1,
			kind:       block.kind,
			level:      block.level,
			inlines:    inlines,
		})
	}
	return submissionSection{source: src.SourceFile, lines: lines}
}

func serializeKakuyomuRuby(text, reading string, warn func(kind, msg string)) string {
	if utf8.RuneCountInString(text) > 20 || utf8.RuneCountInString(reading) > 50 {
		warn("ruby-limit", "カクヨムのルビ上限（親文字20文字、ルビ50文字）を超えています")
	}
	return "｜" + text + "《" + reading + "》"
}

func serializeNarouRuby(text, reading string, warn func(kind, msg string)) string {
	if utf8.RuneCountInString(text) > 10 || utf8.RuneCountInString(reading) > 10 {
		warn("ruby-limit", "なろうのルビ上限（親文字10文字、ルビ10文字）を超えています")
	}
	if strings.ContainsAny(text+reading, `&"<>`) {
		warn("literal-notation-conflict", "なろうでルビが表示されない可能性のある記号が含まれています")
	}
	return "｜" + text + "《" + reading + "》"
}

func isAllSpace(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func serializeNarouEmphasis(text string) string {
	var sb strings.Builder
	gr := uniseg.NewGraphemes(text)
	for gr.Next() {
		part := gr.Str()
		if isAllSpace(part) {
			sb.WriteString(part)
		} else {
			sb.WriteString("｜")
			sb.WriteString(part)
			sb.WriteString("《・》")
		}
	}
	return sb.String()
}

func serializeSubmissionInline(in submissionInline, opts SubmissionOptions, warn func(kind, msg string)) string {
	if !in.isMarkup {
		if opts.Target != TargetPlain && strings.ContainsAny(in.text, "｜《》") {
			warn("literal-notation-conflict", "本文の記号が投稿先でルビ・傍点として解釈される可能性があります")
		}
		return in.text
	}
	mk := in.markup
	if mk.kind == "code" || mk.kind == "image" {
		return mk.fullText
	}
	if mk.kind == "footnoteRef" {
		if mk.footnoteNumber > 0 {
			return "※" + strconv.Itoa(mk.footnoteNumber)
		}
		return mk.fullText
	}
	if mk.kind == "layoutAlign" || (mk.kind == "aozoraAnnotation" && mk.contentText == "地付き") {
		return ""
	}
	if mk.kind == "aozoraAnnotation" {
		warn("unsupported-markup", "未対応の青空文庫注記: "+mk.contentText)
		if opts.Target == TargetPlain {
			return ""
		}
		return mk.fullText
	}
	if len(parseInlines(mk.contentText, 0)) > 0 {
		warn("nested-decoration", "入れ子の装飾を完全には変換できません。内容を確認してください")
	}
	if opts.Target == TargetPlain {
		return mk.contentText
	}
	if mk.kind == "ruby" {
		rubyFn := serializeNarouRuby
		if opts.Target == TargetKakuyomu {
			rubyFn = serializeKakuyomuRuby
		}
		if mk.rubyMode == "mono" && len(mk.rubyItems) > 0 {
			var sb strings.Builder
			for _, item := range mk.rubyItems {
				sb.WriteString(rubyFn(item.text, item.reading, warn))
			}
			return sb.String()
		}
		return rubyFn(mk.contentText, mk.rubyText, warn)
	}
	if mk.kind == "emphasis" {
		if opts.Target == TargetKakuyomu {
			return "《《" + mk.contentText + "》》"
		}
		if opts.NarouEmphasisMode == NarouEmphasisRubyDots {
			return serializeNarouEmphasis(mk.contentText)
		}
	}
	warn("decoration-removed", mk.kind+"の装飾を解除しました")
	return mk.contentText
}

// ExportSubmission matches Tauri's createSubmissionDocument + serializeSubmission.
func ExportSubmission(sources []LoadedSource, options SubmissionOptions) (SubmissionResult, error) {
	opts := NormalizeSubmissionOptions(options)
	var selected []LoadedSource
	for _, s := range sources {
		if s.Enabled {
			selected = append(selected, s)
		}
	}
	sort.SliceStable(selected, func(i, j int) bool {
		return selected[i].Order < selected[j].Order
	})
	if len(selected) == 0 {
		return SubmissionResult{}, errors.New("出力対象の本文ファイルを1つ以上選択してください")
	}

	warnings := make([]SubmissionWarning, 0)
	renderedSections := make([]string, 0, len(selected))
	for _, src := range selected {
		sec := buildSubmissionSection(src)
		firstHeading := true
		var lines []string
		for _, line := range sec.lines {
			if line.kind == "heading" {
				remove := opts.HeadingMode == HeadingRemoveAll || (opts.HeadingMode == HeadingRemoveFirst && firstHeading)
				firstHeading = false
				if remove {
					continue
				}
			}
			warn := func(kind, msg string) {
				warnings = append(warnings, SubmissionWarning{
					SourceID:   sec.source.ID,
					SourceName: sec.source.DisplayName,
					Line:       line.sourceLine,
					Kind:       kind,
					Message:    msg,
				})
			}
			var sb strings.Builder
			for _, in := range line.inlines {
				sb.WriteString(serializeSubmissionInline(in, opts, warn))
			}
			lines = append(lines, sb.String())
		}
		joined := strings.TrimRight(strings.Join(lines, "\n"), "\n")
		renderedSections = append(renderedSections, joined)
	}

	sep := normalizeNewlines(opts.SourceSeparator)
	lf := strings.TrimRight(normalizeNewlines(strings.Join(renderedSections, sep)), "\n") + "\n"
	text := lf
	if opts.LineEnding == LineEndingCRLF {
		text = strings.ReplaceAll(lf, "\n", "\r\n")
	}
	return SubmissionResult{
		Target:      opts.Target,
		Text:        text,
		Chars:       utf8.RuneCountInString(lf),
		SourceCount: len(selected),
		Warnings:    warnings,
	}, nil
}

// SubmissionFileName matches Tauri's submissionFileName.
func SubmissionFileName(title string, sources []LoadedSource, target SubmissionTarget) string {
	var selected []LoadedSource
	for _, s := range sources {
		if s.Enabled {
			selected = append(selected, s)
		}
	}
	base := title
	if len(selected) == 1 {
		base = StripManuscriptExt(selected[0].DisplayName)
	}
	safe := strings.TrimSpace(invalidFileNameRe.ReplaceAllString(base, "_"))
	if safe == "" {
		safe = "本文連結"
	}
	return safe + "_" + string(target) + ".txt"
}
