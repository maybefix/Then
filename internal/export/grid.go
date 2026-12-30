package export

import (
	"fmt"
	"math"
)

// BodyMetrics holds the computed typesetting dimensions, character/line capacity,
// effective spacing values, and any physical feasibility issues for a LayoutProfile.
type BodyMetrics struct {
	FontSizeMm         float64  `json:"fontSizeMm"`
	TrimWidthMm        float64  `json:"trimWidthMm"`
	TrimHeightMm       float64  `json:"trimHeightMm"`
	PDFWidthMm         float64  `json:"pdfWidthMm"`
	PDFHeightMm        float64  `json:"pdfHeightMm"`
	ContentWidthMm     float64  `json:"contentWidthMm"`
	ContentHeightMm    float64  `json:"contentHeightMm"`
	LineMeasureMm      float64  `json:"lineMeasureMm"`
	BlockMeasureMm     float64  `json:"blockMeasureMm"`
	Columns            int      `json:"columns"`
	IsGridMode         bool     `json:"isGridMode"`
	CharsPerLine       int      `json:"charsPerLine"`
	LinesPerPage       int      `json:"linesPerPage"`
	MaxCharsPerPage    int      `json:"maxCharsPerPage"`
	LetterSpacingMm    float64  `json:"letterSpacingMm"`
	LineFeedMm         float64  `json:"lineFeedMm"`
	EffectiveLineRatio float64  `json:"effectiveLineRatio"`
	AutoAdjusted       string   `json:"autoAdjusted,omitempty"`
	Issues             []string `json:"issues,omitempty"`
	Valid              bool     `json:"valid"`
}

// BodyFontSizeMm returns the body font size converted to millimeters.
func BodyFontSizeMm(body BodyLayout) float64 {
	size := body.FontSize
	if size <= 0 {
		size = 13
	}
	if body.FontSizeUnit == "pt" {
		return size * 25.4 / 72.0
	}
	// Default unit is Q (1Q = 0.25mm).
	return size * 0.25
}

// ComputeBodyMetrics derives per-column characters, lines, max characters per
// page, effective letter-spacing and line-feed, and physical feasibility issues.
// All content-area calculations use the trim (finish) dimensions, independent
// of bleed width.
func ComputeBodyMetrics(layout LayoutProfile) BodyMetrics {
	layout = WithFrontMatterDefaults(layout)
	trimW, trimH := ResolvePageDimensions(layout)
	pdfW, pdfH := ResolvePDFPageDimensions(layout)
	page := layout.Page
	body := layout.Body

	fontMm := BodyFontSizeMm(body)
	cols := body.Columns
	if cols != 2 {
		cols = 1
	}

	contentW := trimW - page.MarginInnerMm - page.MarginOuterMm
	contentH := trimH - page.MarginTopMm - page.MarginBottomMm

	m := BodyMetrics{
		FontSizeMm:      roundMm(fontMm),
		TrimWidthMm:     trimW,
		TrimHeightMm:    trimH,
		PDFWidthMm:      pdfW,
		PDFHeightMm:     pdfH,
		ContentWidthMm:  roundMm(contentW),
		ContentHeightMm: roundMm(contentH),
		Columns:         cols,
		IsGridMode:      body.LayoutMode == LayoutModeGrid,
	}

	if contentW <= 0 {
		m.Issues = append(m.Issues, fmt.Sprintf("ノド・小口余白（%.1fmm）が仕上がり幅（%.1fmm）を超えています", page.MarginInnerMm+page.MarginOuterMm, trimW))
	}
	if contentH <= 0 {
		m.Issues = append(m.Issues, fmt.Sprintf("天・地余白（%.1fmm）が仕上がり高さ（%.1fmm）を超えています", page.MarginTopMm+page.MarginBottomMm, trimH))
	}

	var lineMeasure, blockMeasure float64
	if body.WritingMode == WritingHorizontal {
		if cols > 1 {
			lineMeasure = (contentW - body.ColumnGapMm*float64(cols-1)) / float64(cols)
		} else {
			lineMeasure = contentW
		}
		blockMeasure = contentH
	} else {
		// Vertical writing: columns stack vertically, so subtract column gap before dividing height.
		if cols > 1 {
			lineMeasure = (contentH - body.ColumnGapMm*float64(cols-1)) / float64(cols)
		} else {
			lineMeasure = contentH
		}
		blockMeasure = contentW
	}
	m.LineMeasureMm = roundMm(lineMeasure)
	m.BlockMeasureMm = roundMm(blockMeasure)

	if contentW > 0 && contentH > 0 && lineMeasure <= 0 {
		m.Issues = append(m.Issues, fmt.Sprintf("段間（%.1fmm）と余白が大きすぎて1段の本文領域を確保できません", body.ColumnGapMm))
	}

	if m.IsGridMode {
		m.AutoAdjusted = "字間・行送りを自動調整中"
		n := body.CharsPerLine
		l := body.LinesPerPage
		if n <= 0 {
			m.Issues = append(m.Issues, "1段あたりの字数は1以上を指定してください")
		}
		if l <= 0 {
			m.Issues = append(m.Issues, "1段あたりの行数は1以上を指定してください")
		}
		m.CharsPerLine = max(0, n)
		m.LinesPerPage = max(0, l)
		m.MaxCharsPerPage = m.CharsPerLine * m.LinesPerPage * cols

		if n > 0 && lineMeasure > 0 {
			needed := float64(n) * fontMm
			if needed > lineMeasure+1e-6 {
				maxFit := int(math.Floor((lineMeasure + 1e-6) / fontMm))
				m.Issues = append(m.Issues, fmt.Sprintf("%d字は行長（%.1fmm）に収まりません（最大 %d字）", n, lineMeasure, max(0, maxFit)))
				m.LetterSpacingMm = 0
			} else {
				// Use (lineMeasure - n*fontMm)/n floored to 0.001mm so n fullwidth glyphs
				// (including trailing letter-spacing in CSS layout) always fit within lineMeasure
				// while n+1 glyphs strictly overflow onto the next line.
				raw := (lineMeasure - needed) / float64(n)
				if raw < 0 {
					raw = 0
				}
				m.LetterSpacingMm = math.Floor(raw*1000) / 1000
			}
		}

		if l > 0 && blockMeasure > 0 {
			needed := float64(l) * fontMm
			if needed > blockMeasure+1e-6 {
				maxLines := int(math.Floor((blockMeasure + 1e-6) / fontMm))
				m.Issues = append(m.Issues, fmt.Sprintf("%d行は版面幅（%.1fmm）に収まりません（最大 %d行）", l, blockMeasure, max(0, maxLines)))
				m.LineFeedMm = roundMm(fontMm)
			} else {
				raw := blockMeasure / float64(l)
				m.LineFeedMm = math.Floor(raw*1000) / 1000
			}
		} else {
			m.LineFeedMm = roundMm(fontMm * max(1, body.LineHeight))
		}
		if fontMm > 0 {
			m.EffectiveLineRatio = roundMm(m.LineFeedMm / fontMm)
		}
		m.Valid = len(m.Issues) == 0
		return m
	}

	// Legacy mode: compute reference character/line counts from font size, letter-spacing, and line-height / line-feed.
	m.LetterSpacingMm = body.LetterSpacingMm
	if body.LineFeedMm > 0 {
		m.LineFeedMm = body.LineFeedMm
	} else {
		lh := body.LineHeight
		if lh <= 0 {
			lh = 1.75
		}
		m.LineFeedMm = fontMm * lh
	}
	if fontMm > 0 {
		m.EffectiveLineRatio = roundMm(m.LineFeedMm / fontMm)
	}
	charAdvance := fontMm + m.LetterSpacingMm
	if charAdvance <= 0.1 {
		m.Issues = append(m.Issues, "字間が狭すぎて文字が重なります")
	}
	if m.LineFeedMm < fontMm-1e-6 {
		m.Issues = append(m.Issues, fmt.Sprintf("行送り（%.2fmm）が文字サイズ（%.2fmm）より小さく、行が重なります", m.LineFeedMm, fontMm))
	}
	if lineMeasure > 0 && charAdvance > 0.1 {
		m.CharsPerLine = max(0, int(math.Floor((lineMeasure+1e-6)/charAdvance)))
	}
	if blockMeasure > 0 && m.LineFeedMm > 0.1 {
		m.LinesPerPage = max(0, int(math.Floor((blockMeasure+1e-6)/m.LineFeedMm)))
	}
	m.MaxCharsPerPage = m.CharsPerLine * m.LinesPerPage * cols
	m.LineFeedMm = roundMm(m.LineFeedMm)
	m.Valid = len(m.Issues) == 0
	return m
}

func roundMm(v float64) float64 {
	return math.Round(v*1000) / 1000
}
