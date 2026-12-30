package export

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildSyntheticPDF constructs a minimal valid PDF 1.4 file with custom pages
// and font descriptors for deterministic unit testing of InspectPDF.
type syntheticPageSpec struct {
	widthPt  float64
	heightPt float64
	content  string
	fontRefs []int // object numbers of font dicts
}

func buildSyntheticPDF(pages []syntheticPageSpec, extraObjs map[int]string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := map[int]int{}
	maxObj := 2

	writeObj := func(num int, body string) {
		if num > maxObj {
			maxObj = num
		}
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}

	// Reserve 1 = Catalog, 2 = Pages, 3.. for page + content objects, 100.. for extraObjs.
	var kidRefs []string
	nextNum := 3
	type pageEntry struct {
		pageNum    int
		contentNum int
		spec       syntheticPageSpec
	}
	var entries []pageEntry
	for _, sp := range pages {
		pNum := nextNum
		nextNum++
		cNum := 0
		if sp.content != "" {
			cNum = nextNum
			nextNum++
		}
		kidRefs = append(kidRefs, fmt.Sprintf("%d 0 R", pNum))
		entries = append(entries, pageEntry{pageNum: pNum, contentNum: cNum, spec: sp})
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kidRefs, " "), len(entries)))

	for _, e := range entries {
		var fontEntries []string
		for idx, ref := range e.spec.fontRefs {
			fontEntries = append(fontEntries, fmt.Sprintf("/F%d %d 0 R", idx+1, ref))
		}
		res := ""
		if len(fontEntries) > 0 {
			res = fmt.Sprintf(" /Resources << /Font << %s >> >>", strings.Join(fontEntries, " "))
		}
		cont := ""
		if e.contentNum > 0 {
			cont = fmt.Sprintf(" /Contents %d 0 R", e.contentNum)
		}
		writeObj(e.pageNum, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f]%s%s >>",
			e.spec.widthPt, e.spec.heightPt, res, cont))
		if e.contentNum > 0 {
			writeObj(e.contentNum, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(e.spec.content), e.spec.content))
		}
	}

	// Write extra objects in ascending key order.
	for num := 1; num <= 200; num++ {
		if body, ok := extraObjs[num]; ok {
			writeObj(num, body)
		}
	}

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", maxObj+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= maxObj; i++ {
		if off, ok := offsets[i]; ok {
			fmt.Fprintf(&buf, "%010d 00000 n \n", off)
		} else {
			buf.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", maxObj+1, xrefPos)
	return buf.Bytes()
}

func TestInspectPDFSynthetic(t *testing.T) {
	// Font 50: Subset embedded Type0 (AAAAAA+YuMincho-Regular)
	// Font 60: Unembedded Type1 (Helvetica)
	// Font 70: Full embedded TrueType (BIZUDMincho)
	extra := map[int]string{
		50: "<< /Type /Font /Subtype /Type0 /BaseFont /AAAAAA+YuMincho-Regular /DescendantFonts [51 0 R] >>",
		51: "<< /Type /Font /Subtype /CIDFontType2 /BaseFont /AAAAAA+YuMincho-Regular /FontDescriptor 52 0 R >>",
		52: "<< /Type /FontDescriptor /FontName /AAAAAA+YuMincho-Regular /FontFile2 53 0 R >>",
		53: "<< /Length 4 >>\nstream\nFAKE\nendstream",
		60: "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		70: "<< /Type /Font /Subtype /TrueType /BaseFont /BIZUDMincho /FontDescriptor 71 0 R >>",
		71: "<< /Type /FontDescriptor /FontName /BIZUDMincho /FontFile2 72 0 R >>",
		72: "<< /Length 4 >>\nstream\nFAKE\nendstream",
	}
	a6W := 105.0 * 72.0 / 25.4
	a6H := 148.0 * 72.0 / 25.4
	a5W := 148.0 * 72.0 / 25.4
	a5H := 210.0 * 72.0 / 25.4

	pdf := buildSyntheticPDF([]syntheticPageSpec{
		{widthPt: a6W, heightPt: a6H, content: "BT /F1 10 Tf (Hello) Tj ET", fontRefs: []int{50}},
		{widthPt: a6W, heightPt: a6H, content: "1 1 1 rg 0 0 297 420 re f\n"}, // white background only -> blank candidate
		{widthPt: a5W, heightPt: a5H, content: "BT /F1 10 Tf (DiffSize) Tj ET", fontRefs: []int{60, 70}},
	}, extra)

	ins, err := InspectPDF(pdf, 105, 148)
	if err != nil {
		t.Fatalf("InspectPDF failed: %v", err)
	}
	if ins.PageCount != 3 {
		t.Fatalf("PageCount = %d, want 3", ins.PageCount)
	}
	if len(ins.DimensionMismatches) != 1 || ins.DimensionMismatches[0].Page != 3 {
		t.Fatalf("DimensionMismatches = %+v, want page 3 mismatch", ins.DimensionMismatches)
	}
	if len(ins.BlankCandidatePages) != 1 || ins.BlankCandidatePages[0] != 2 {
		t.Fatalf("BlankCandidatePages = %+v, want [2]", ins.BlankCandidatePages)
	}
	if len(ins.UnembeddedFonts) != 1 || ins.UnembeddedFonts[0] != "Helvetica" {
		t.Fatalf("UnembeddedFonts = %+v, want [Helvetica]", ins.UnembeddedFonts)
	}
	var sawSubset, sawFull bool
	for _, f := range ins.Fonts {
		if f.DisplayName == "YuMincho-Regular" && f.Embedded && f.Subset {
			sawSubset = true
		}
		if f.DisplayName == "BIZUDMincho" && f.Embedded && !f.Subset {
			sawFull = true
		}
	}
	if !sawSubset || !sawFull {
		t.Fatalf("expected subset embedded YuMincho-Regular and full embedded BIZUDMincho, got %+v", ins.Fonts)
	}

	// Font substitution check.
	if sub, _ := DetectFontSubstitution("游明朝", ins.Fonts); sub {
		t.Errorf("expected 游明朝 to match YuMincho-Regular without substitution")
	}
	if sub, actual := DetectFontSubstitution("クレー One", ins.Fonts); !sub || len(actual) == 0 {
		t.Errorf("expected クレー One to be flagged as substituted, got sub=%v actual=%v", sub, actual)
	}
}

func TestInspectPDFCorruptedReturnsError(t *testing.T) {
	if _, err := InspectPDF([]byte("%PDF-1.4\n%%EOF\n"), 128, 182); err == nil {
		t.Fatal("expected error for truncated/empty PDF")
	}
	if _, err := InspectPDF([]byte("not a pdf"), 128, 182); err == nil {
		t.Fatal("expected error for non-PDF input")
	}
}

func TestInspectPDFRealChromiumSampleIfPresent(t *testing.T) {
	sample := filepath.Join("..", "..", ".tmp", "export-20261201", "live-vivliostyle.pdf")
	data, err := os.ReadFile(sample)
	if err != nil {
		t.Skip("real sample PDF not present")
	}
	ins, err := InspectPDF(data, 128, 182)
	if err != nil {
		t.Fatalf("InspectPDF(live-vivliostyle.pdf): %v", err)
	}
	if ins.PageCount != 6 {
		t.Fatalf("PageCount = %d, want 6", ins.PageCount)
	}
	if len(ins.DimensionMismatches) != 0 {
		t.Fatalf("unexpected dimension mismatches on B6 PDF: %+v", ins.DimensionMismatches)
	}
	if len(ins.UnembeddedFonts) != 0 {
		t.Fatalf("unexpected unembedded fonts on Chromium PDF: %+v", ins.UnembeddedFonts)
	}
	if len(ins.Fonts) == 0 {
		t.Fatal("expected embedded fonts to be detected")
	}
	for _, f := range ins.Fonts {
		if !f.Embedded || !f.Subset {
			t.Errorf("expected subset-embedded Chromium font, got %+v", f)
		}
	}
}
