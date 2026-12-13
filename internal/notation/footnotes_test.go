package notation

import "testing"

func TestParseFootnotesAutoNumberingAndOrder(t *testing.T) {
	src := "彼は駅前の[喫茶店(rb,きっさてん)][^cafe]に入った。\n" +
		"[^station]: 明治創業の駅。\n" +
		"そのあと駅[^station]へ向かい、再び喫茶店[^cafe]を思い出した。\n" +
		"[^cafe]: 昭和40年に創業した喫茶店。\n" +
		"[^unused]: 使われていない注記。"

	idx := ParseFootnotes(src)
	if !idx.HasFootnotes() {
		t.Fatal("expected footnotes")
	}
	if got := idx.NumberFor("cafe"); got != 1 {
		t.Fatalf("cafe number = %d, want 1", got)
	}
	if got := idx.NumberFor("station"); got != 2 {
		t.Fatalf("station number = %d, want 2", got)
	}
	if got := idx.NumberFor("unused"); got != 0 {
		t.Fatalf("unused number = %d, want 0", got)
	}
	if len(idx.Refs) != 3 {
		t.Fatalf("len(Refs) = %d, want 3", len(idx.Refs))
	}
	if idx.Refs[2].ID != "cafe" || idx.Refs[2].Number != 1 || idx.Refs[2].Occurrence != 1 {
		t.Fatalf("third ref = %+v, want second occurrence of cafe (#1)", idx.Refs[2])
	}
	if len(idx.Ordered) != 3 {
		t.Fatalf("len(Ordered) = %d, want 3", len(idx.Ordered))
	}
	if idx.Ordered[0].ID != "cafe" || idx.Ordered[1].ID != "station" || idx.Ordered[2].ID != "unused" {
		t.Fatalf("Ordered IDs = %q, %q, %q", idx.Ordered[0].ID, idx.Ordered[1].ID, idx.Ordered[2].ID)
	}
	if idx.ByID["cafe"].Def == nil || idx.ByID["cafe"].Def.Content != "昭和40年に創業した喫茶店。" {
		t.Fatalf("cafe def = %+v", idx.ByID["cafe"].Def)
	}
	if idx.ByID["cafe"].Def.Number != 1 {
		t.Fatalf("cafe def number = %d, want 1", idx.ByID["cafe"].Def.Number)
	}
	if got := NextFootnoteID(&idx); got != "1" {
		t.Fatalf("NextFootnoteID = %q, want 1", got)
	}
}

func TestParseFootnotesIgnoresCodeAndComments(t *testing.T) {
	src := "本文`[^code]`と通常[^a]。\n" +
		"// [^comment]\n" +
		"```\n" +
		"[^fenced]\n" +
		"[^fenced]: not a def\n" +
		"```\n" +
		"<!--\n" +
		"[^html]: not a def\n" +
		"-->\n" +
		"[^a]: 実際の定義"

	idx := ParseFootnotes(src)
	if len(idx.Refs) != 1 || idx.Refs[0].ID != "a" || idx.Refs[0].Number != 1 {
		t.Fatalf("Refs = %+v, want only [^a]", idx.Refs)
	}
	if len(idx.Defs) != 1 || idx.Defs[0].ID != "a" {
		t.Fatalf("Defs = %+v, want only [^a]", idx.Defs)
	}
}

func TestDisplayKeepsParseBaselineUnchanged(t *testing.T) {
	line := "彼は[喫茶店(rb,きっさてん)][^1]に入った。"
	parseMarks := Parse(line)
	if len(parseMarks) != 1 || parseMarks[0].Kind != Ruby {
		t.Fatalf("Parse marks = %+v, want only Ruby", parseMarks)
	}
	displayMarks := Display(line)
	if len(displayMarks) != 2 || displayMarks[0].Kind != Ruby || displayMarks[1].Kind != FootnoteRef || displayMarks[1].Content != "1" {
		t.Fatalf("Display marks = %+v, want Ruby + FootnoteRef", displayMarks)
	}
}

func TestRenumberFootnotesAutoAndCutPasteSafety(t *testing.T) {
	// 1. Earlier footnote has [^2], later has [^1], trailing defs out of order -> aligns & sorts.
	src := "前の文[^2]。\n後ろの文[^1]。\n\n[^1]: 後ろの注記。\n[^2]: 前の注記。"
	got, mapping, changed := RenumberFootnotes(src, false)
	want := "前の文[^1]。\n後ろの文[^2]。\n\n[^1]: 前の注記。\n[^2]: 後ろの注記。"
	if !changed || got != want || mapping["2"] != "1" || mapping["1"] != "2" {
		t.Fatalf("renumber got=%q changed=%v mapping=%v, want %q", got, changed, mapping, want)
	}

	// 2. Cut-and-paste safety: orphaned numeric definition pauses auto-renumber.
	cutMidway := "後ろの文[^2]。\n\n[^1]: 移動中の注記A。\n[^2]: 注記B。"
	gotCut, _, changedCut := RenumberFootnotes(cutMidway, false)
	if changedCut || gotCut != cutMidway {
		t.Fatalf("auto renumber must pause when an orphaned numeric def exists: changed=%v got=%q", changedCut, gotCut)
	}

	// 3. Hand-typing safety: undefined numeric reference pauses auto-renumber.
	typingMidway := "新しい文[^2]。\n元の文[^1]。\n\n[^1]: 元の注記。"
	gotTyping, _, changedTyping := RenumberFootnotes(typingMidway, false)
	if changedTyping || gotTyping != typingMidway {
		t.Fatalf("auto renumber must pause when an undefined numeric ref exists: changed=%v got=%q", changedTyping, gotTyping)
	}

	// 4. Named IDs stay untouched; numeric IDs match their display numbers; mid-manuscript def stays in place.
	mixed := "喫茶店[^cafe]に入る。\n[^2]: 本文途中の注記。\n次の文[^3]と最後の文[^2]。\n\n[^cafe]: 喫茶店の注記。\n[^3]: 次の注記。"
	gotMixed, _, changedMixed := RenumberFootnotes(mixed, false)
	wantMixed := "喫茶店[^cafe]に入る。\n[^3]: 本文途中の注記。\n次の文[^2]と最後の文[^3]。\n\n[^cafe]: 喫茶店の注記。\n[^2]: 次の注記。"
	if !changedMixed || gotMixed != wantMixed {
		t.Fatalf("mixed renumber got=%q, want %q", gotMixed, wantMixed)
	}

	// 5. Code spans and code blocks are never rewritten.
	withCode := "前の文[^2]と`[^1]`。\n後ろの文[^1]。\n```\n[^1]\n[^1]: code\n```\n[^1]: 後ろ。\n[^2]: 前。"
	gotCode, _, changedCode := RenumberFootnotes(withCode, false)
	wantCode := "前の文[^1]と`[^1]`。\n後ろの文[^2]。\n```\n[^1]\n[^1]: code\n```\n[^1]: 前。\n[^2]: 後ろ。"
	if !changedCode || gotCode != wantCode {
		t.Fatalf("code-safe renumber got=%q, want %q", gotCode, wantCode)
	}
}
