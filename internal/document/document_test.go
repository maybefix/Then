package document

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUTF16Range(t *testing.T) {
	text := New("𠮷野😀").Text()
	cases := []struct {
		r    ui.TextInputRange
		a, b int
	}{
		{ui.TextInputRange{Start: 1, End: 1}, 0, 0},
		{ui.TextInputRange{Start: 1, End: 2}, 0, 1},
		{ui.TextInputRange{Start: 3, End: 4}, 2, 3},
		{ui.TextInputRange{Start: 4, End: 2}, 1, 3},
		{ui.TextInputRange{Start: -1, End: 900}, 0, 3},
	}
	for _, c := range cases {
		a, b := RuneRange(text, c.r)
		if a != c.a || b != c.b {
			t.Errorf("range %+v: got [%d,%d), want [%d,%d)", c.r, a, b, c.a, c.b)
		}
	}
	if r := UTF16Range(text, 1, 3); r.Start != 2 || r.End != 5 {
		t.Fatalf("UTF-16 range: %+v", r)
	}
}

func TestSaveOverwriteAndRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "縦書き.txt")
	if err := os.WriteFile(path, []byte("\uFEFF春\r\n𠮷\r夏"), 0600); err != nil {
		t.Fatal(err)
	}
	text, file, err := Read(path)
	if err != nil || text != "春\n𠮷\n夏" {
		t.Fatalf("Read: %q, %v", text, err)
	}
	if _, err := file.Save(path, New(text+"。").Text()); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(path); err != nil || string(raw) != "\uFEFF春\r\n𠮷\r\n夏。" {
		t.Fatalf("Save: %q, %v", raw, err)
	}
	if err := os.WriteFile(path, []byte{0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(path); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
}
