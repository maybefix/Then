package main

import (
	"slices"
	"testing"
)

func TestSearchSettingsRows(t *testing.T) {
	sections := (&application{}).settingsSections(nil)
	for _, tt := range []struct {
		query    string
		sections []string
		count    int
		hidden   []string // rows that must be left out
		shown    []string // rows that must stay
	}{
		{"行番号", []string{"support.visual"}, 1, []string{"改行記号を表示", "側注モード"}, []string{"行番号を表示"}},
		{"執筆サポート 行番号", []string{"support.visual"}, 1, []string{"改行記号を表示"}, []string{"行番号を表示"}},
		// A dependent row brings the row that enables it.
		{"中央線", []string{"support.typewriter"}, 1, []string{"固定位置"}, []string{"タイプライタースクロール", "タイプライター中央線を表示"}},
		{"本文方向", []string{"display.mode"}, 1, []string{settingsRowDisplayMode, settingsRowDisplayDetail}, []string{"本文方向"}},
		{"プラグイン", []string{"tools.plugins"}, 1, nil, nil},
		{"存在しない項目xyz", nil, 0, nil, nil},
	} {
		found, hidden, count := searchSettings(sections, splitSearchTokens(tt.query))
		var ids []string
		for _, sec := range found {
			ids = append(ids, sec.id)
		}
		if !slices.Equal(ids, tt.sections) || count != tt.count {
			t.Errorf("%q: sections %v count %d, want %v %d", tt.query, ids, count, tt.sections, tt.count)
		}
		for _, label := range tt.hidden {
			if !hidden[label] {
				t.Errorf("%q: %q stays", tt.query, label)
			}
		}
		for _, label := range tt.shown {
			if hidden[label] {
				t.Errorf("%q: %q is hidden", tt.query, label)
			}
		}
	}
}

// Every section stays reachable, and no two rows share a label: rows are
// hidden by label.
func TestSettingsRowsMatchSections(t *testing.T) {
	ids, labels := map[string]bool{}, map[string]bool{}
	for _, sec := range (&application{}).settingsSections(nil) {
		ids[sec.id] = true
	}
	for id, rows := range settingsRows {
		if !ids[id] {
			t.Errorf("rows for unknown section %q", id)
		}
		for _, row := range rows {
			if labels[row.label] {
				t.Errorf("duplicate row %q", row.label)
			}
			labels[row.label] = true
		}
	}
}
