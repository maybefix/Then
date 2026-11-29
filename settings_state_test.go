package main

import (
	"encoding/json"
	"testing"
)

func TestWritingSettingsRoundTrip(t *testing.T) {
	a := &application{settings: defaultWritingSettings(), fonts: []string{defaultFontLabel, "BIZ UDMincho"}}
	a.settings.family, a.settings.size, a.settings.numbers = "BIZ UDMincho", 18, true
	a.settings.showComments, a.settings.countCode = false, false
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
	if settings["editorFontFamily"] != `"BIZ UDMincho"` || settings["fontSize"] != 18.0 || settings["showComments"] != false ||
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
	if b.settings != a.settings || !b.showPath {
		t.Fatalf("restored %+v, want %+v", b.settings, a.settings)
	}

	// Then's own values: out of range and unknown fonts fall back.
	c := &application{settings: defaultWritingSettings(), fonts: a.fonts}
	if err := json.Unmarshal([]byte(`{"settings":{"fontSize":99,"editorFontFamily":"\"Noto Serif JP\", serif","manuscript":{"layoutMode":"normal","charactersPerLine":3},"showOutlineGuides":false,"showDocumentTabs":false,"documentTabsDisplayMode":"hover"}}`), &c.state); err != nil {
		t.Fatal(err)
	}
	c.loadWritingSettings()
	if c.settings.size != 24 || c.settings.family != defaultFontLabel || c.settings.manuscript || c.settings.msChars != 5 ||
		c.settings.paged || c.settings.verticalPageFlow || c.settings.customHeadingFont || c.settings.headingFamily != "Noto Sans JP" {
		t.Fatalf("clamped %+v", c.settings)
	}
	if c.showOutlineGuides() || c.showDocumentTabs() || c.documentTabsDisplayMode() != tabsDisplayHover {
		t.Fatalf("file settings guides=%v tabs=%v mode=%q", c.showOutlineGuides(), c.showDocumentTabs(), c.documentTabsDisplayMode())
	}
	c.state.setSetting("documentTabsDisplayMode", "invalid")
	if c.documentTabsDisplayMode() != tabsDisplayAlways {
		t.Fatalf("invalid display mode fell back to %q", c.documentTabsDisplayMode())
	}
}
