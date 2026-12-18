package main

import (
	"encoding/json"
	"slices"
	"strings"

	"thennative/internal/editor"
	"thennative/internal/proofread"
)

// The writing settings are kept in the state file's settings object under
// Then 6b8766b's keys (storedStateModel's EditorSettings), so a restart keeps
// them and a value written by the other version reads the same way.

type manuscriptSettingsState struct {
	LayoutMode         string  `json:"layoutMode"`
	CharactersPerLine  float64 `json:"charactersPerLine"`
	LinesPerPage       float64 `json:"linesPerPage"`
	ShowGrid           bool    `json:"showGrid"`
	ShowPageBoundaries bool    `json:"showPageBoundaries"`
	FontSize           float64 `json:"fontSize"`
}

func (s *appState) settingNumber(key string, fallback, low, high float64) float64 {
	var value float64
	if raw, ok := s.settings[key]; ok && json.Unmarshal(raw, &value) == nil && finite(value) {
		return min(high, max(low, value))
	}
	return fallback
}

func (s *appState) setSetting(key string, value any) {
	if s.settings == nil {
		s.settings = map[string]json.RawMessage{}
	}
	s.settings[key], _ = json.Marshal(value)
}

// cssFamily is Then's toCssFontFamilyValue for one family.
func cssFamily(family string) string { return `"` + family + `"` }

// firstFamily reads the first family of a CSS font-family value.
func firstFamily(value string) string {
	first, _, _ := strings.Cut(value, ",")
	return strings.Trim(strings.TrimSpace(first), `"'`)
}

// loadWritingSettings applies the saved settings at startup.
func (a *application) loadWritingSettings() {
	st, s := &a.state, &a.settings
	st.readGalleryLists(a)
	var theme string
	if raw, ok := st.settings["theme"]; ok && json.Unmarshal(raw, &theme) == nil && theme != "" {
		a.theme = normalizeAppTheme(theme)
	}
	var family string
	if raw, ok := st.settings["uiFontFamily"]; ok && json.Unmarshal(raw, &family) == nil {
		if name := firstFamily(family); slices.Contains(a.fonts, name) {
			a.uiFont = name
		}
	}
	var startFontSource string
	if raw, ok := st.settings["startPageFontSource"]; ok && json.Unmarshal(raw, &startFontSource) == nil {
		a.startPageEditorFont = startFontSource == "editor"
	}
	a.uiFontScale = st.settingNumber("uiFontScale", 1, uiFontScaleMin, uiFontScaleMax)
	a.focusNativeFullscreen = st.settingBool("focusModeUsesNativeFullscreen", a.focusNativeFullscreen)
	if raw, ok := st.settings["editorFontFamily"]; ok && json.Unmarshal(raw, &family) == nil {
		if name := firstFamily(family); slices.Contains(a.fonts, name) {
			s.family = name
		}
	}
	var source string
	_ = json.Unmarshal(st.settings["headingFontSource"], &source)
	s.customHeadingFont = source == "custom"
	if json.Unmarshal(st.settings["headingFontFamily"], &family) == nil {
		if name := firstFamily(family); name != "" {
			s.headingFamily = name
		}
	}
	s.size = st.settingNumber("fontSize", s.size, 12, 24)
	s.lineHeight = st.settingNumber("lineHeight", s.lineHeight, 1.4, 2.4)
	s.verticalWidth = st.settingNumber("editorMeasureVertical", s.verticalWidth, 30, 100)
	s.horizontalWidth = st.settingNumber("editorMeasureHorizontal", s.horizontalWidth, 30, 100)
	s.typewriterPosition = st.settingNumber("typewriterOffset", s.typewriterPosition, 30, 65)
	var displayMode, pageFlow string
	_ = json.Unmarshal(st.settings["editorDisplayMode"], &displayMode)
	_ = json.Unmarshal(st.settings["pageFlowDirection"], &pageFlow)
	s.paperMode = displayMode == "paper"
	s.paged = displayMode == "paged" || s.paperMode
	paper := defaultPaperSettings()
	if json.Unmarshal(st.settings["editorPaper"], &paper) == nil {
		s.paper = paper.normalized()
	}
	s.verticalPageFlow = pageFlow == "vertical"
	s.typewriter = st.settingBool("typewriterScroll", s.typewriter)
	s.smoothTypewriter = st.settingBool("smoothTypewriterScroll", s.smoothTypewriter)
	s.guide = st.settingBool("showTypewriterGuide", s.guide)
	s.numbers = st.settingBool("showLineNumbers", s.numbers)
	s.lineRules = st.settingBool("showLineRules", s.lineRules)
	s.breakMarks = st.settingBool("showLineBreakMarks", s.breakMarks)
	s.highlightLine = st.settingBool("highlightCurrentLine", s.highlightLine)
	s.colorizeQuotes = st.settingBool("colorizeJapaneseQuotes", s.colorizeQuotes)
	s.showComments = st.settingBool("showComments", s.showComments)
	s.sidenoteMode = st.settingBool("sidenoteMode", s.sidenoteMode)
	s.sidenoteWidth = st.settingNumber("sidenoteWidth", s.sidenoteWidth, float64(editor.MinSidenoteWidth), float64(editor.MaxSidenoteWidth))
	s.sidenoteHeight = st.settingNumber("sidenoteHeight", s.sidenoteHeight, float64(editor.MinSidenoteHeight), float64(editor.MaxSidenoteHeight))
	s.adjacentLinks = st.settingBool("showAdjacentManuscriptLinks", s.adjacentLinks)
	s.countWhitespace = st.settingBool("countWhitespace", s.countWhitespace)
	s.countCode = st.settingBool("countCode", s.countCode)
	var canvasMode, canvasFont string
	_ = json.Unmarshal(st.settings["canvasDefaultWritingMode"], &canvasMode)
	_ = json.Unmarshal(st.settings["canvasDefaultFontSource"], &canvasFont)
	s.canvasVertical, s.canvasEditorFont = canvasMode == "vertical-rl", canvasFont == "editor"
	a.showPath = st.settingBool("showStatusFilePath", a.showPath)
	if raw, ok := st.settings["manuscript"]; ok {
		m := manuscriptSettingsState{CharactersPerLine: s.msChars, LinesPerPage: s.msLines, FontSize: s.msSize,
			ShowGrid: s.msGrid, ShowPageBoundaries: s.msBoundaries}
		if json.Unmarshal(raw, &m) == nil {
			s.manuscript = m.LayoutMode == "manuscript"
			clamp := func(v, low, high, fallback float64) float64 {
				if !finite(v) || v == 0 {
					return fallback
				}
				return min(high, max(low, float64(int(v+.5))))
			}
			s.msChars = clamp(m.CharactersPerLine, 5, 80, s.msChars)
			s.msLines = clamp(m.LinesPerPage, 5, 80, s.msLines)
			s.msSize = clamp(m.FontSize, 12, 40, s.msSize)
			s.msGrid, s.msBoundaries = m.ShowGrid, m.ShowPageBoundaries
		}
	}
	a.proofread.settings = proofread.DefaultSettings()
	if raw, ok := st.settings["proofread"]; ok {
		stored := proofread.DefaultSettings()
		if json.Unmarshal(raw, &stored) == nil {
			a.proofread.settings = proofread.NormalizeSettings(stored)
		}
	}
	a.proofread.globalTerms = proofread.NormalizeTerms(st.ProofreadTerms, proofread.TermScopeGlobal)
}

// storeWritingSettings writes the settings back into the state's settings
// object; keys of the other version stay as they are.
func (a *application) storeWritingSettings() {
	st, s := &a.state, a.settings
	st.setSetting("themeFavorites", a.themeFavorites)
	st.setSetting("themeRecent", a.themeRecent)
	if isAppThemeID(a.theme) {
		st.setSetting("theme", normalizeAppTheme(a.theme))
	}
	if a.uiFont == defaultFontLabel {
		delete(st.settings, "uiFontFamily")
	} else if a.uiFont != "" {
		st.setSetting("uiFontFamily", cssFamily(a.uiFont))
	}
	startFontSource := "ui"
	if a.startPageEditorFont {
		startFontSource = "editor"
	}
	st.setSetting("startPageFontSource", startFontSource)
	st.setSetting("uiFontScale", a.uiScale())
	st.setSetting("focusModeUsesNativeFullscreen", a.focusNativeFullscreen)
	if s.family != defaultFontLabel {
		st.setSetting("editorFontFamily", cssFamily(s.family))
	}
	headingSource := "body"
	if s.customHeadingFont {
		headingSource = "custom"
	}
	st.setSetting("headingFontSource", headingSource)
	var savedHeadingFamily string
	_ = json.Unmarshal(st.settings["headingFontFamily"], &savedHeadingFamily)
	if s.headingFamily != "" && firstFamily(savedHeadingFamily) != s.headingFamily {
		st.setSetting("headingFontFamily", cssFamily(s.headingFamily))
	}
	displayMode, pageFlow := "continuous", "horizontal-rtl"
	if s.paged {
		displayMode = "paged"
		if s.paperMode {
			displayMode = "paper"
		}
	}
	if s.verticalPageFlow {
		pageFlow = "vertical"
	}
	canvasMode, canvasFont := "horizontal-tb", "ui"
	if s.canvasVertical {
		canvasMode = "vertical-rl"
	}
	if s.canvasEditorFont {
		canvasFont = "editor"
	}
	st.setSetting("canvasDefaultWritingMode", canvasMode)
	st.setSetting("canvasDefaultFontSource", canvasFont)
	st.setSetting("editorPaper", s.paper)
	st.setSetting("editorDisplayMode", displayMode)
	st.setSetting("pageFlowDirection", pageFlow)
	for key, value := range map[string]any{
		"fontSize": s.size, "lineHeight": s.lineHeight,
		"editorMeasureVertical": s.verticalWidth, "editorMeasureHorizontal": s.horizontalWidth,
		"typewriterOffset": s.typewriterPosition, "typewriterScroll": s.typewriter,
		"smoothTypewriterScroll": s.smoothTypewriter,
		"showTypewriterGuide":    s.guide, "showLineNumbers": s.numbers, "showLineRules": s.lineRules, "showLineBreakMarks": s.breakMarks,
		"highlightCurrentLine": s.highlightLine, "colorizeJapaneseQuotes": s.colorizeQuotes,
		"showComments": s.showComments, "sidenoteMode": s.sidenoteMode, "sidenoteWidth": s.sidenoteWidth, "sidenoteHeight": s.sidenoteHeight,
		"showAdjacentManuscriptLinks": s.adjacentLinks, "countWhitespace": s.countWhitespace, "countCode": s.countCode,
		"showStatusFilePath": a.showPath,
	} {
		st.setSetting(key, value)
	}
	mode := "normal"
	if s.manuscript {
		mode = "manuscript"
	}
	st.setSetting("manuscript", manuscriptSettingsState{mode, s.msChars, s.msLines, s.msGrid, s.msBoundaries, s.msSize})
	st.setSetting("proofread", proofread.NormalizeSettings(a.proofread.settings))
	st.ProofreadTerms = proofread.NormalizeTerms(a.proofread.globalTerms, proofread.TermScopeGlobal)
}
