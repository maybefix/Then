package editor

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/platform"
)

// The body of 原稿用紙QA/01_字詰め確認.md.
const manuscriptSample = "# 字詰めの確認\n" +
	"あいうえおかきくけこさしすせそたちつてと\n" +
	"あいうえおかきくけこさしすせそたちつてとな\n" +
	"あいうえおかきくけこさしすせそたちつて。\n" +
	"あいうえおかきくけこさしすせそたちつ「て」\n" +
	"あいうえおかきくけこさしすせそたちつて「と」\n" +
	"「会話文です。とても長い会話文が続きますのでここで折り返します」\n" +
	"\n" +
	"　これは**ABC**です。Hello worldと書く。iPhone 15を買った。\n" +
	"末尾"

func TestManuscriptPaper(t *testing.T) {
	for _, horizontal := range []bool{false, true} {
		e := New(manuscriptSample, platform.DefaultFont(), 21)
		e.SetViewOptions(ViewOptions{Horizontal: horizontal, Manuscript: &Manuscript{Chars: 20, Lines: 5, Grid: true, Boundaries: true}})
		view := ui.NewTester(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { e.View(false) })
		}, 960, 680)
		view.Frame()
		snapshot := e.Text()
		e.doc.Caret, e.doc.Anchor = snapshot.Len(), snapshot.Len()
		e.showSourceLine()
		view.Frame()
		snapshot = e.Text()
		lineText := func(col int) string {
			var b strings.Builder
			for _, cell := range e.layout.Column(snapshot, col).Cells {
				b.WriteString(cell.Text)
			}
			return b.String()
		}
		var lines []string
		for col := 0; col < e.layout.Columns(); col++ {
			lines = append(lines, lineText(col))
		}
		// Twenty characters a line; the heading at body size.
		if lines[0] != "字詰めの確認" || e.geometry.LinePitch(0) != e.geometry.LinePitch(1) {
			t.Fatalf("heading %q pitch %v %v", lines[0], e.geometry.LinePitch(0), e.geometry.LinePitch(1))
		}
		if lines[1] != "あいうえおかきくけこさしすせそたちつてと" {
			t.Fatalf("full line %q", lines[1])
		}
		if lines[2] != "あいうえおかきくけこさしすせそたちつてと" || lines[3] != "な" {
			t.Fatalf("21 characters %q %q", lines[2], lines[3])
		}
		// The full stop hangs past the twentieth cell instead of wrapping.
		if lines[4] != "あいうえおかきくけこさしすせそたちつて。" {
			t.Fatalf("hanging %q", lines[4])
		}
		// 」 hangs too; 「 cannot end a line, so 「と」 goes on together.
		if lines[5] != "あいうえおかきくけこさしすせそたちつ「て」" || lines[6] != "あいうえおかきくけこさしすせそたちつて" || lines[7] != "「と」" {
			t.Fatalf("brackets %q %q %q", lines[5], lines[6], lines[7])
		}
		// A Latin run takes whole cells.
		for col := 0; col < e.layout.Columns(); col++ {
			cells := e.layout.Column(snapshot, col).Cells
			run := float32(0)
			for i, cell := range cells {
				if cell.Width > 0 && !cell.Spacer {
					run += cell.Advance()
				}
				if (i+1 == len(cells) || cells[i+1].Width <= 0) && run > 0 {
					if math.Abs(float64(run)-math.Round(float64(run))) > .001 {
						t.Fatalf("Latin run of %v cells in %q", run, lineText(col))
					}
					run = 0
				}
			}
		}
		if e.Lines() != e.layout.Columns() || e.Lines() < 10 {
			t.Fatalf("lines %d", e.Lines())
		}
		if dir := os.Getenv("THEN_TYPESETTING_SCREENSHOTS"); dir != "" {
			name := "vertical"
			if horizontal {
				name = "horizontal"
			}
			file, err := os.Create(filepath.Join(dir, "go-manuscript-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			_ = png.Encode(file, view.Image())
			_ = file.Close()
		}
	}
}
