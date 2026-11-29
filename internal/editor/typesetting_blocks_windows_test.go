package editor

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thennative/internal/platform"
	"thennative/internal/vertical"
)

const blocksSample = "- 箇条書きの一つ目がとても長く続いて折り返す行です\n" +
	"  - 二段目の項目\n" +
	"1. 番号付き\n" +
	"// コメント行は薄く表示する\n" +
	"本文の`code`と［＃注記］の行。\n" +
	"```\nコード 1\n```\n" +
	"[(al:center)]中央の行\n" +
	">>地付きの行\n" +
	"［＃地付き］注記の地付き\n" +
	"両端揃えの段落はHello worldのような欧文を含んでも行末がそろって折り返されることを確かめます。\n" +
	"末尾"

func TestTypesettingBlocks(t *testing.T) {
	for _, mode := range []struct {
		name       string
		horizontal bool
	}{{"vertical", false}, {"horizontal", true}} {
		t.Run(mode.name, func(t *testing.T) {
			e := New(blocksSample, platform.DefaultFont(), 22)
			e.SetViewOptions(ViewOptions{Horizontal: mode.horizontal})
			view := newTester(e)
			view.Frame()
			snapshot := e.Text()
			e.doc.Caret, e.doc.Anchor = snapshot.Len(), snapshot.Len()
			e.showSourceLine()
			view.Frame()
			snapshot = e.Text()
			find := func(prefix string) vertical.Column {
				t.Helper()
				for col := 0; col < e.layout.Columns(); col++ {
					column := e.layout.Column(snapshot, col)
					var text strings.Builder
					for _, cell := range column.Cells {
						text.WriteString(cell.Text)
					}
					if strings.HasPrefix(text.String(), prefix) {
						return column
					}
				}
				t.Fatalf("no line %q", prefix)
				return vertical.Column{}
			}
			first := find("- 箇条書き")
			if first.Inset <= 0 || !mode.horizontal && !first.Continues {
				t.Fatalf("list line %+v", first)
			}
			nested := find("  - 二段目")
			if nested.Inset <= first.Inset {
				t.Fatalf("nested inset %v <= %v", nested.Inset, first.Inset)
			}
			if find("// コメント").Role != "comment" || find("コード 1").Role != "code" || find("```").Role != "fence" {
				t.Fatal("roles")
			}
			inline := find("本文のcodeと注記の行。")
			var code, note []string
			for _, cell := range inline.Cells {
				if cell.Decoration != nil && cell.Decoration.Code {
					code = append(code, cell.Text)
				}
				if cell.Decoration != nil && cell.Decoration.Note {
					note = append(note, cell.Text)
				}
			}
			if strings.Join(code, "") != "code" || strings.Join(note, "") != "注記" {
				t.Fatalf("code %q note %q", code, note)
			}
			if center := find("中央の行"); center.Inset <= 0 {
				t.Fatalf("center %+v", center)
			}
			end := find("地付きの行")
			if note := find("注記の地付き"); end.Inset <= 0 || end.Inset-note.Inset < .9 {
				t.Fatalf("jitsuki %v %v", end.Inset, note.Inset)
			}
			if justified := find("両端揃え"); justified.Gap < 0 {
				t.Fatalf("justify %+v", justified)
			}
			if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
				file, err := os.Create(filepath.Join(dir, "go-typesetting-blocks-"+mode.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(file, view.Image()); err != nil {
					t.Fatal(err)
				}
				_ = file.Close()
			}
		})
	}
}
