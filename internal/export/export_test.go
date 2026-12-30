package export

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"thennative/internal/export/vivliostyle"
)

type tauriExpectedFile struct {
	RawChapter1       string                `json:"rawChapter1"`
	RawChapter2       string                `json:"rawChapter2"`
	BaseURL           string                `json:"baseUrl"`
	Sources           []LoadedSource        `json:"sources"`
	SubmissionResults []tauriSubmissionCase `json:"submissionResults"`
	LinkedResults     []tauriLinkedCase     `json:"linkedResults"`
}

type tauriSubmissionCase struct {
	Name    string            `json:"name"`
	Options SubmissionOptions `json:"options"`
	Result  SubmissionResult  `json:"result"`
}

type tauriDocxEntry struct {
	Name   string `json:"name"`
	Data   string `json:"data"`
	Base64 bool   `json:"base64"`
}

type tauriLinkedCase struct {
	Name             string              `json:"name"`
	Layout           json.RawMessage     `json:"layout"`
	FrontMatter      *FrontMatterContent `json:"frontMatter"`
	EstimatedPages   int                 `json:"estimatedPages"`
	BodyPages        int                 `json:"bodyPages"`
	FrontMatterPages int                 `json:"frontMatterPages"`
	VivliostyleHTML  string              `json:"vivliostyleHtml"`
	DocxEntries      []tauriDocxEntry    `json:"docxEntries"`
}

func decodeLayoutFromTauri(t *testing.T, raw json.RawMessage) LayoutProfile {
	t.Helper()
	// Tauri's toc.depth can be "file" or numeric 1/2; normalize to string for Go struct.
	var generic map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatalf("unmarshal layout generic: %v", err)
	}
	if fm, ok := generic["frontMatter"].(map[string]any); ok {
		if toc, ok := fm["toc"].(map[string]any); ok {
			if n, ok := toc["depth"].(float64); ok {
				toc["depth"] = itoa(int(n))
			}
		}
	}
	norm, err := json.Marshal(generic)
	if err != nil {
		t.Fatalf("remarshal layout: %v", err)
	}
	var layout LayoutProfile
	if err := json.Unmarshal(norm, &layout); err != nil {
		t.Fatalf("unmarshal layout: %v", err)
	}
	return layout
}

func TestExportMatchesTauri6b8766b(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tauri_export_expected.json"))
	if err != nil {
		t.Fatalf("read expected fixture: %v", err)
	}
	var expected tauriExpectedFile
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	// 1. Source loading (BOM + frontmatter + unclosed detection + char count).
	src1 := CreateLoadedSource(`C:\work\01-港.md`, "01-港.md", expected.RawChapter1, 0)
	src2 := CreateLoadedSource(`C:\work\02-出航.txt`, "02-出航.txt", expected.RawChapter2, 1)
	gotSources := []LoadedSource{src1, src2}
	for i, want := range expected.Sources {
		got := gotSources[i]
		if got.ID != want.ID || got.Extension != want.Extension || got.Chars != want.Chars ||
			got.StartMode != want.StartMode || got.FrontMatterIssue != want.FrontMatterIssue ||
			got.Content != want.Content {
			t.Errorf("source[%d] mismatch:\n got=%+v\nwant=%+v", i, got, want)
		}
	}

	// 2. Submission text export (all 5 profiles/options).
	for _, tc := range expected.SubmissionResults {
		t.Run("submission/"+tc.Name, func(t *testing.T) {
			got, err := ExportSubmission(gotSources, tc.Options)
			if err != nil {
				t.Fatalf("ExportSubmission error: %v", err)
			}
			if got.Text != tc.Result.Text {
				t.Errorf("text mismatch:\n--- GOT ---\n%q\n--- WANT ---\n%q", got.Text, tc.Result.Text)
			}
			if got.Chars != tc.Result.Chars {
				t.Errorf("chars = %d, want %d", got.Chars, tc.Result.Chars)
			}
			if got.SourceCount != tc.Result.SourceCount {
				t.Errorf("sourceCount = %d, want %d", got.SourceCount, tc.Result.SourceCount)
			}
			if len(got.Warnings) != len(tc.Result.Warnings) {
				t.Fatalf("warnings len = %d, want %d\ngot=%+v\nwant=%+v", len(got.Warnings), len(tc.Result.Warnings), got.Warnings, tc.Result.Warnings)
			}
			for i, w := range tc.Result.Warnings {
				if got.Warnings[i] != w {
					t.Errorf("warning[%d] = %+v, want %+v", i, got.Warnings[i], w)
				}
			}
		})
	}

	// 3. LinkedExportDocument, Vivliostyle HTML, pagination estimate, and DOCX XML entries.
	coreTimeRe := regexp.MustCompile(`<dcterms:(created|modified)[^>]*>[^<]*</dcterms:(created|modified)>`)
	for _, tc := range expected.LinkedResults {
		t.Run("linked/"+tc.Name, func(t *testing.T) {
			layout := decodeLayoutFromTauri(t, tc.Layout)
			job := Job{
				Format:               FormatPDF,
				Title:                "海辺の物語",
				Sources:              []SourceFile{src1.SourceFile, src2.SourceFile},
				Layout:               layout,
				FrontMatter:          tc.FrontMatter,
				ImageURLBase:         "thenexport://app/image?path=",
				UnavailableImageURLs: []string{"https://example.com/icon.png"},
			}
			doc, err := CreateLinkedDocument(job, gotSources)
			if err != nil {
				t.Fatalf("CreateLinkedDocument: %v", err)
			}
			if got := EstimateFrontMatterPages(doc); got != tc.FrontMatterPages {
				t.Errorf("frontMatterPages = %d, want %d", got, tc.FrontMatterPages)
			}
			if got := len(PaginateLinkedDocument(doc)); got != tc.BodyPages {
				t.Errorf("bodyPages = %d, want %d", got, tc.BodyPages)
			}
			if got := EstimateTotalPages(doc); got != tc.EstimatedPages {
				t.Errorf("estimatedPages = %d, want %d", got, tc.EstimatedPages)
			}

			gotHTML := BuildVivliostyleHTML(doc, expected.BaseURL)
			wantHTML := tc.VivliostyleHTML
			// Tauri 6b8766b used :recto/:verso with fixed left/right margins and outer page numbers,
			// which inverted inner/outer margins in vertical RTL books and outer page numbers in horizontal LTR books.
			// Go fixes both using physical :left/:right selectors and clears running headers/footers on :blank pages.
			wantSideMargin := "@page :left { margin-left: 14mm; margin-right: 20mm; }\n@page :right { margin-left: 20mm; margin-right: 14mm; }\n@page :blank { " + vivEmptyMarginBoxes() + " }"
			if !layout.Page.FacingPages {
				if layout.Body.WritingMode == WritingHorizontal {
					wantSideMargin = "@page { margin-left: 20mm; margin-right: 14mm; }\n@page :blank { " + vivEmptyMarginBoxes() + " }"
				} else {
					wantSideMargin = "@page { margin-left: 14mm; margin-right: 20mm; }\n@page :blank { " + vivEmptyMarginBoxes() + " }"
				}
			}
			wantHTML = strings.Replace(
				wantHTML,
				"@page :recto { margin-left: 20mm; margin-right: 14mm; }\n@page :verso { margin-left: 14mm; margin-right: 20mm; }",
				wantSideMargin,
				1,
			)
			wantHTML = strings.Replace(
				wantHTML,
				"@page :recto { @bottom-left { content: counter(page); font-size: 8pt; color: #555; writing-mode: horizontal-tb; text-orientation: mixed; } }\n@page :verso { @bottom-right { content: counter(page); font-size: 8pt; color: #555; writing-mode: horizontal-tb; text-orientation: mixed; } }",
				"@page :left { @bottom-left { content: counter(page); font-size: 8pt; color: #555; writing-mode: horizontal-tb; text-orientation: mixed; } }\n@page :right { @bottom-right { content: counter(page); font-size: 8pt; color: #555; writing-mode: horizontal-tb; text-orientation: mixed; } }",
				1,
			)
			// Go sets body paragraphs to text-align: justify (両端揃え) for clean Japanese book line ends.
			wantHTML = strings.Replace(
				wantHTML,
				"p, h1, h2, h3, h4, h5, h6 { margin-block: 0 0.9em; margin-inline: 0; padding: 0; text-align: start; }\np.then-blank",
				"p, h1, h2, h3, h4, h5, h6 { margin-block: 0 0.9em; margin-inline: 0; padding: 0; text-align: start; }\np { text-align: justify; }\np.then-blank",
				1,
			)
			if gotHTML != wantHTML {
				t.Errorf("Vivliostyle HTML mismatch (len got=%d want=%d):\n%s", len(gotHTML), len(wantHTML), firstDiff(gotHTML, wantHTML))
			}

			docxBytes, err := GenerateDocx(doc)
			if err != nil {
				t.Fatalf("GenerateDocx: %v", err)
			}
			zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
			if err != nil {
				t.Fatalf("open generated docx zip: %v", err)
			}
			gotZip := map[string][]byte{}
			for _, f := range zr.File {
				rc, err := f.Open()
				if err != nil {
					t.Fatalf("open zip entry %s: %v", f.Name, err)
				}
				b, err := io.ReadAll(rc)
				_ = rc.Close()
				if err != nil {
					t.Fatalf("read zip entry %s: %v", f.Name, err)
				}
				gotZip[f.Name] = b
			}
			if len(gotZip) != len(tc.DocxEntries) {
				t.Fatalf("docx entry count = %d, want %d", len(gotZip), len(tc.DocxEntries))
			}
			for _, want := range tc.DocxEntries {
				gotRaw, ok := gotZip[want.Name]
				if !ok {
					t.Errorf("missing docx entry %s", want.Name)
					continue
				}
				if want.Base64 {
					wantBytes, err := base64.StdEncoding.DecodeString(want.Data)
					if err != nil {
						t.Fatalf("decode expected base64 %s: %v", want.Name, err)
					}
					if !bytes.Equal(gotRaw, wantBytes) {
						t.Errorf("binary mismatch for %s (got %d bytes, want %d bytes)", want.Name, len(gotRaw), len(wantBytes))
					}
					continue
				}
				gotStr := string(gotRaw)
				wantStr := want.Data
				if want.Name == "docProps/core.xml" {
					gotStr = coreTimeRe.ReplaceAllString(gotStr, "<dcterms:$1>FIXED</dcterms:$1>")
				}
				if want.Name == "word/settings.xml" && !layout.Page.FacingPages {
					// Tauri always mirrors margins, which can add a blank page in Word.
					wantStr = strings.Replace(wantStr, "<w:mirrorMargins/>", "", 1)
				}
				if want.Name == "word/document.xml" {
					// Tauri 6b8766b emits vanished TC fields on every heading, which both breaks
					// Word TOC updates and shows `{ TC ... }` inline when formatting marks are on.
					// Go maps heading TOC targets via style-mapped TOC \t ("ThenTocH1L1,1") and
					// falls back to non-vanished TC fields only for sections without a leading heading.
					wantStr = strings.ReplaceAll(wantStr, "<w:rPr><w:vanish/></w:rPr>", "")
					wantStr = strings.ReplaceAll(
						wantStr,
						` TOC \f \l &quot;1-3&quot; \h \z `,
						` TOC \t &quot;ThenTocH1L1,1&quot; \f \l &quot;1-3&quot; \h \z `,
					)
					wantStr = strings.ReplaceAll(
						wantStr,
						`<w:pStyle w:val="Heading1"/><w:jc w:val="start"/><w:keepNext/><w:keepLines/><w:widowControl/></w:pPr><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> TC &quot;第一章　夜明けの港&quot; \l 1 </w:instrText></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`,
						`<w:pStyle w:val="ThenTocH1L1"/><w:jc w:val="start"/><w:keepNext/><w:keepLines/><w:widowControl/></w:pPr>`,
					)
				}
				if want.Name == "word/styles.xml" && strings.Contains(wantStr, `w:styleId="ThenTocTitle"`) {
					wantStr = strings.Replace(
						wantStr,
						`<w:style w:type="paragraph" w:styleId="ThenTocTitle">`,
						`<w:style w:type="paragraph" w:styleId="ThenTocH1L1"><w:name w:val="ThenTocH1L1"/><w:basedOn w:val="Heading1"/><w:next w:val="Normal"/><w:semiHidden/><w:unhideWhenUsed/></w:style><w:style w:type="paragraph" w:styleId="ThenTocTitle">`,
						1,
					)
				}
				if gotStr != wantStr {
					t.Errorf("docx entry %s mismatch:\n%s", want.Name, firstDiff(gotStr, wantStr))
				}
			}
		})
	}
}

func TestEmbeddedVivliostyleViewer(t *testing.T) {
	fsys := vivliostyle.ViewerFS()
	for _, name := range []string{"index.html", "js/vivliostyle-viewer.js", "css/vivliostyle-viewer.css"} {
		info, err := fs.Stat(fsys, name)
		if err != nil {
			t.Fatalf("missing embedded asset %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Errorf("empty embedded asset %s", name)
		}
	}
}

func firstDiff(got, want string) string {
	n := min(len(got), len(want))
	i := 0
	for i < n && got[i] == want[i] {
		i++
	}
	start := max(0, i-80)
	endGot := min(len(got), i+120)
	endWant := min(len(want), i+120)
	return "diff at byte " + itoa(i) + ":\n GOT: " + got[start:endGot] + "\nWANT: " + want[start:endWant]
}
