package export

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func readDocxEntry(t *testing.T, docxBytes []byte, entryName string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		t.Fatalf("open docx zip: %v", err)
	}
	for _, f := range zr.File {
		if f.Name != entryName {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", entryName, err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", entryName, err)
		}
		return string(b)
	}
	t.Fatalf("missing docx entry %s", entryName)
	return ""
}

func TestDocxMirrorsMarginsOnlyForFacingPages(t *testing.T) {
	src := CreateLoadedSource("chapter.md", "chapter.md", "# 第一章\n本文", 0)
	for _, facing := range []bool{false, true} {
		layout := DefaultLayout()
		layout.Page.FacingPages = facing
		layout.FrontMatter.Toc.Enabled = true
		layout.Header.DifferentOddEven = true
		layout.Header.Content = "chapter"
		layout.Footer.PageNumberPosition = "outer"
		doc, err := CreateLinkedDocument(Job{Layout: layout, Sources: []SourceFile{src.SourceFile}}, []LoadedSource{src})
		if err != nil {
			t.Fatal(err)
		}
		data, err := GenerateDocx(doc)
		if err != nil {
			t.Fatal(err)
		}
		settings := readDocxEntry(t, data, "word/settings.xml")
		if mirrored := strings.Contains(settings, "<w:mirrorMargins/>"); mirrored != facing {
			t.Errorf("facing pages = %t, mirrored margins = %t", facing, mirrored)
		}
		if native := strings.Contains(settings, "<w:evenAndOddHeaders/>"); native != facing {
			t.Errorf("facing pages = %t, native odd/even headers = %t", facing, native)
		}
		header := readDocxEntry(t, data, "word/header1.xml")
		footer := readDocxEntry(t, data, "word/footer1.xml")
		if headerUsesField, footerUsesField := strings.Contains(header, "MOD("), strings.Contains(footer, "MOD("); headerUsesField == facing || footerUsesField == facing {
			t.Errorf("facing pages = %t, conditional header = %t, conditional footer = %t", facing, headerUsesField, footerUsesField)
		}
	}
}

func TestDocxTocStyleMappedAndFallback(t *testing.T) {
	src1 := CreateLoadedSource(`C:\work\01-log.md`, "01-log.md", `# 縦書きエディタ「Then」を公開します
　縦書きエディタを作りました。いろんなこだわりが詰まっています。

## きっかけ
　Windows環境において縦書きができるフリーのテキストエディタは少ないです。

### 基本的な思想
　基本機能はシンプルにしつつ、執筆を支援する機能を色々とつけました。

### Then という名前
　ただの洒落です。

## エディタとしての考え方
　本文から生成したＡＳＴを利用しています。

## 追記
　コードのリファクタリングを進めています。
`, 0)
	src2 := CreateLoadedSource(`C:\work\02-nohead.md`, "02-nohead.md", `タイトルなし冒頭文。

# 第二部の中見出し
　特殊文字を含む本文。

## 入れ子レベル3確認
　階層テスト。
`, 1)
	src2.Title = "第二部"

	cases := []struct {
		name           string
		layout         LayoutProfile
		depth          string
		multi          bool
		wantTocInstr   string
		wantStyles     []string
		wantNoTC       bool
		wantFallbackTC []string
	}{
		{
			name:         "horizontal-depth2-headings-only",
			layout:       BuiltinPreset("a4-horizontal"),
			depth:        "2",
			multi:        false,
			wantTocInstr: ` TOC \t &quot;ThenTocH1L1,1,ThenTocH2L2,2&quot; \h \z `,
			wantStyles:   []string{`w:styleId="ThenTocH1L1"`, `w:styleId="ThenTocH2L2"`},
			wantNoTC:     true,
		},
		{
			name:         "vertical-depth2-headings-only",
			layout:       DefaultLayout(),
			depth:        "2",
			multi:        false,
			wantTocInstr: ` TOC \t &quot;ThenTocH1L1,1,ThenTocH2L2,2&quot; \h \z `,
			wantStyles:   []string{`w:styleId="ThenTocH1L1"`, `w:styleId="ThenTocH2L2"`},
			wantNoTC:     true,
		},
		{
			name:         "horizontal-depth2-hybrid-with-noheading-file",
			layout:       BuiltinPreset("a4-horizontal"),
			depth:        "2",
			multi:        true,
			wantTocInstr: ` TOC \t &quot;ThenTocH1L1,1,ThenTocH1L2,2,ThenTocH2L2,2,ThenTocH2L3,3&quot; \f \l &quot;1-3&quot; \h \z `,
			wantStyles:   []string{`w:styleId="ThenTocH1L1"`, `w:styleId="ThenTocH1L2"`, `w:styleId="ThenTocH2L2"`, `w:styleId="ThenTocH2L3"`},
			wantNoTC:     false,
			wantFallbackTC: []string{
				` TC &quot;第二部&quot; \l 1 `,
			},
		},
		{
			name:         "vertical-depth-file-hybrid",
			layout:       DefaultLayout(),
			depth:        "file",
			multi:        true,
			wantTocInstr: ` TOC \t &quot;ThenTocH1L1,1&quot; \f \l &quot;1-3&quot; \h \z `,
			wantStyles:   []string{`w:styleId="ThenTocH1L1"`},
			wantNoTC:     false,
			wantFallbackTC: []string{
				` TC &quot;第二部&quot; \l 1 `,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			layout := tc.layout
			layout.FrontMatter.Cover.Enabled = true
			layout.FrontMatter.Toc.Enabled = true
			layout.FrontMatter.Toc.Depth = tc.depth
			layout.FrontMatter.Toc.Title = "目次"

			sources := []LoadedSource{src1}
			sourceFiles := []SourceFile{src1.SourceFile}
			if tc.multi {
				sources = append(sources, src2)
				sourceFiles = append(sourceFiles, src2.SourceFile)
			}

			job := Job{
				Format:  FormatDOCX,
				Title:   "Then開発ログ",
				Sources: sourceFiles,
				Layout:  layout,
			}
			doc, err := CreateLinkedDocument(job, sources)
			if err != nil {
				t.Fatalf("CreateLinkedDocument: %v", err)
			}
			docxBytes, err := GenerateDocx(doc)
			if err != nil {
				t.Fatalf("GenerateDocx: %v", err)
			}

			docXML := readDocxEntry(t, docxBytes, "word/document.xml")
			stylesXML := readDocxEntry(t, docxBytes, "word/styles.xml")

			if strings.Contains(docXML, "<w:vanish/>") {
				t.Fatalf("word/document.xml must not contain <w:vanish/> on TC fields")
			}
			if !strings.Contains(docXML, tc.wantTocInstr) {
				t.Errorf("missing expected TOC instr %q in word/document.xml", tc.wantTocInstr)
			}
			for _, st := range tc.wantStyles {
				if !strings.Contains(stylesXML, st) {
					t.Errorf("missing expected style %q in word/styles.xml", st)
				}
			}
			if tc.wantNoTC && strings.Contains(docXML, " TC &quot;") {
				t.Errorf("expected no TC fields in heading-only document, but found TC field in word/document.xml")
			}
			for _, wantTC := range tc.wantFallbackTC {
				if !strings.Contains(docXML, wantTC) {
					t.Errorf("missing expected fallback TC %q in word/document.xml", wantTC)
				}
			}
			// Non-TOC Heading3 must remain plain Heading3 without TC fields.
			if !strings.Contains(docXML, `<w:pStyle w:val="Heading3"/>`) {
				t.Errorf("expected non-TOC Heading3 to remain Heading3")
			}
			settingsXML := readDocxEntry(t, docxBytes, "word/settings.xml")
			if !strings.Contains(settingsXML, `<w:updateFields w:val="true"/>`) {
				t.Errorf("missing updateFields in word/settings.xml")
			}
		})
	}
}
