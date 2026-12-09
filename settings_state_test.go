package main

import (
	"encoding/json"
	"testing"
)

func TestWritingSettingsRoundTrip(t *testing.T) {
	a := &application{settings: defaultWritingSettings(), fonts: []string{defaultFontLabel, "BIZ UDMincho", "BIZ UDGothic"}}
	a.theme = "coral-light"
	a.uiFont = "BIZ UDGothic"
	a.startPageEditorFont = true
	a.uiFontScale = 1.15
	a.focusNativeFullscreen = true
	a.settings.family, a.settings.size, a.settings.numbers, a.settings.lineRules = "BIZ UDMincho", 18, true, true
	a.settings.verticalWidth, a.settings.horizontalWidth = 62, 88
	a.settings.showComments, a.settings.adjacentLinks, a.settings.countCode = false, false, false
	a.settings.customHeadingFont, a.settings.headingFamily = true, "BIZ UDMincho"
	a.settings.paged, a.settings.verticalPageFlow = true, true
	a.settings.manuscript, a.settings.msChars, a.settings.msLines, a.settings.msGrid = true, 40, 30, false
	a.showPath = true
	a.state.settings = map[string]json.RawMessage{"proofread": json.RawMessage(`{"keep":true}`)}
	a.storeWritingSettings()
	data, err := json.Marshal(a.state)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	settings := raw["settings"]
	manuscript := settings["manuscript"].(map[string]any)
	if settings["theme"] != "coral-light" || settings["uiFontFamily"] != `"BIZ UDGothic"` ||
		settings["startPageFontSource"] != "editor" || settings["uiFontScale"] != 1.15 ||
		settings["focusModeUsesNativeFullscreen"] != true ||
		settings["editorFontFamily"] != `"BIZ UDMincho"` || settings["fontSize"] != 18.0 || settings["showComments"] != false ||
		settings["editorMeasureVertical"] != 62.0 || settings["editorMeasureHorizontal"] != 88.0 ||
		settings["showAdjacentManuscriptLinks"] != false ||
		settings["showLineRules"] != true ||
		settings["editorDisplayMode"] != "paged" || settings["pageFlowDirection"] != "vertical" ||
		manuscript["layoutMode"] != "manuscript" || manuscript["charactersPerLine"] != 40.0 || settings["proofread"] == nil ||
		settings["headingFontSource"] != "custom" || settings["headingFontFamily"] != `"BIZ UDMincho"` {
		t.Fatalf("stored %v", settings)
	}

	b := &application{settings: defaultWritingSettings(), fonts: a.fonts}
	if err := json.Unmarshal(data, &b.state); err != nil {
		t.Fatal(err)
	}
	b.loadWritingSettings()
	if b.settings != a.settings || !b.showPath || b.theme != "coral-light" || b.uiFont != "BIZ UDGothic" ||
		!b.startPageEditorFont || b.uiFontScale != 1.15 || !b.focusNativeFullscreen || b.colorizeFileTreeNames() {
		t.Fatalf("restored settings=%+v theme=%q uiFont=%q startEditor=%v scale=%v fs=%v treeColor=%v",
			b.settings, b.theme, b.uiFont, b.startPageEditorFont, b.uiFontScale, b.focusNativeFullscreen, b.colorizeFileTreeNames())
	}

	// Then's own values: legacy theme aliases, out-of-range numbers, and unknown fonts fall back.
	c := &application{settings: defaultWritingSettings(), fonts: a.fonts}
	if err := json.Unmarshal([]byte(`{"settings":{"theme":"claude","uiFontFamily":"\"Unknown Font\"","startPageFontSource":"ui","uiFontScale":9.5,"focusModeUsesNativeFullscreen":false,"fontSize":99,"editorFontFamily":"\"Noto Serif JP\", serif","manuscript":{"layoutMode":"normal","charactersPerLine":3},"showOutlineGuides":false,"colorizeFileTreeNames":true,"showDocumentTabs":false,"documentTabsDisplayMode":"hover"}}`), &c.state); err != nil {
		t.Fatal(err)
	}
	c.loadWritingSettings()
	if c.theme != "coral-light" || c.uiFont != "" || c.startPageEditorFont || c.uiFontScale != uiFontScaleMax || c.focusNativeFullscreen {
		t.Fatalf("appearance normalized: theme=%q uiFont=%q startEditor=%v scale=%v fs=%v",
			c.theme, c.uiFont, c.startPageEditorFont, c.uiFontScale, c.focusNativeFullscreen)
	}
	if normalizeAppTheme("notion") != "worker-light" ||
		normalizeAppTheme("skeuo-dark") != "sen-dark" ||
		normalizeAppTheme("sen-light") != "newsroom-light" ||
		normalizeAppTheme("newsroom-dark") != "sen-dark" ||
		normalizeAppTheme("education-light") != "default" ||
		normalizeAppTheme("no-such-theme") != "dark" {
		t.Fatalf("legacy/unknown theme normalization failed")
	}
	if c.settings.size != 24 || c.settings.family != defaultFontLabel || c.settings.manuscript || c.settings.msChars != 5 ||
		c.settings.paged || c.settings.verticalPageFlow || c.settings.customHeadingFont || c.settings.headingFamily != "Noto Sans JP" {
		t.Fatalf("clamped %+v", c.settings)
	}
	if c.showOutlineGuides() || !c.colorizeFileTreeNames() || c.showDocumentTabs() || c.documentTabsDisplayMode() != tabsDisplayHover {
		t.Fatalf("file settings guides=%v treeColor=%v tabs=%v mode=%q", c.showOutlineGuides(), c.colorizeFileTreeNames(), c.showDocumentTabs(), c.documentTabsDisplayMode())
	}
	c.state.setSetting("documentTabsDisplayMode", "invalid")
	if c.documentTabsDisplayMode() != tabsDisplayAlways {
		t.Fatalf("invalid display mode fell back to %q", c.documentTabsDisplayMode())
	}
}
