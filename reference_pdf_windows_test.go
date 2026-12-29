package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A regular go test inherits stdout, masking WASI startup failures in Then.exe.
func TestPDFWithoutConsole(t *testing.T) {
	if os.Getenv("THEN_PDF_NO_CONSOLE") == "1" {
		path := os.Getenv("THEN_CHECK_PDF")
		if path == "" {
			path = filepath.Join(t.TempDir(), "資料.pdf")
			if err := os.WriteFile(path, []byte(writingTreeMultiPagePDF(2)), 0600); err != nil {
				t.Fatal(err)
			}
		}
		bitmap, n, err := readReferencePDF(path, 0)
		if err != nil || bitmap == nil || n < 1 {
			t.Fatalf("no console: %v", err)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPDFWithoutConsole$")
	cmd.Env = append(os.Environ(), "THEN_PDF_NO_CONSOLE=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{NoInheritHandles: true, HideWindow: true}
	if err := cmd.Run(); err != nil {
		t.Fatal("PDF reader without standard handles:", err)
	}
}

type interruptedPDF struct {
	*bytes.Reader
	interrupted bool
}

func (r *interruptedPDF) Read(p []byte) (int, error) {
	if !r.interrupted {
		r.interrupted = true
		return 0, io.ErrUnexpectedEOF
	}
	return r.Reader.Read(p)
}

func TestReferencePDFRetry(t *testing.T) {
	data := []byte(writingTreeMultiPagePDF(2))
	r := &interruptedPDF{Reader: bytes.NewReader(data)}
	img, n, err := readPDFSource(r, int64(len(data)), 1)
	if err != nil || img == nil || n != 2 || !r.interrupted {
		t.Fatalf("retry: %d pages, %v", n, err)
	}
	if _, _, err := readPDFSource(bytes.NewReader([]byte("bad")), 3, 0); err == nil {
		t.Fatal("invalid PDF accepted")
	}
}

func TestReferencePDFReopen(t *testing.T) {
	h := startSessionWork(t, portalModes[0], newSessionFixture(t))
	path := filepath.Join(t.TempDir(), "資料.pdf")
	a := h.app
	a.openTreeReference(path)
	r := a.references[len(a.references)-1]
	if !r.failed || r.loadError == "" {
		t.Fatal("missing file should report an error")
	}
	if err := os.WriteFile(path, []byte(writingTreeMultiPagePDF(2)), 0600); err != nil {
		t.Fatal(err)
	}
	a.openTreeReference(path)
	if r.failed || r.image == nil || r.pages != 2 {
		t.Fatal("reopening failed", r.loadError)
	}
}

func TestReferencePDFLocal(t *testing.T) {
	path := os.Getenv("THEN_CHECK_PDF")
	if path == "" {
		t.Skip("no local PDF selected")
	}
	h := startSessionWork(t, portalModes[0], newSessionFixture(t))
	a := h.app
	start := time.Now()
	a.openTreeReference(path)
	t.Log("first bitmap", time.Since(start))
	h.view.Frame()
	h.view.Frame()
	writeCorkboardShot(t, "pdf30-guide-fixed", h.view.Image())
	r := a.references[len(a.references)-1]
	if r.failed || r.image == nil {
		t.Fatal(r.loadError)
	}
	t.Logf("%d pages", r.pages)
	for page := 1; page < r.pages; page++ {
		a.loadTreeReference(r, page)
		if r.failed || r.image == nil || r.page != page {
			t.Fatalf("page %d: %s", page+1, r.loadError)
		}
	}
}

func TestPDFContinuousScroll(t *testing.T) {
	fx := newSessionFixture(t)
	fx.first = fx.second
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()
	ed := h.app.active.editor
	ed.SetScrollUnit(.5)
	h.view.Frame()
	before := ed.ScrollUnit()
	if before <= 0 || before >= 1 {
		t.Fatal("need scrollable manuscript", before)
	}
	path := filepath.Join(t.TempDir(), "連続.pdf")
	if err := os.WriteFile(path, []byte(writingTreeMultiPagePDF(20)), 0600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	h.app.openTreeReference(path)
	t.Log("first bitmap", time.Since(start))
	r := h.app.references[len(h.app.references)-1]
	h.view.Frame()
	h.view.Frame()
	box := h.find("PDF の 1 ページ目")
	next := r.pdf.cache[1]
	if next == nil {
		t.Fatal("no prefetch")
	}
	if !r.pdf.wheel(ui.ScrollEvent{DY: -99, Precise: true}) || !r.pdf.wheel(ui.ScrollEvent{DY: 99, Mods: ui.Shift}) {
		t.Fatal("wheel escaped panel at boundary")
	}
	point := ui.Point{X: box.X + 90, Y: box.Y + 60}
	h.view.Scroll(point, 0, -100)
	h.view.Scroll(ui.Point{X: point.X, Y: box.Y - 20}, 0, 90)
	h.view.Frame()
	if ed.ScrollUnit() != before || r.pdf.scroll.Y() != 0 {
		t.Fatal("header or top edge scrolled", ed.ScrollUnit())
	}
	if !r.pdf.wheel(ui.ScrollEvent{DY: 90}) {
		t.Fatal("wheel not handled")
	}
	h.view.Frame()
	h.view.Frame()
	if r.pdf.scroll.Y() != 90 {
		t.Fatal("lost wheel step", r.pdf.scroll.Y())
	}
	for range 3 {
		h.view.Scroll(ui.Point{X: box.X + 90, Y: box.Y + 60}, 0, 90)
		h.view.Frame()
	}
	h.view.Frame()
	if r.page != 1 || r.image != next {
		t.Fatalf("page=%d scroll=%v box=%v", r.page, r.pdf.scroll.Y(), box)
	}
	// The blue rectangle starts at 10% of the page. A recycled PDFium buffer
	// can displace pixels after rendering adjacent pages.
	second := h.find("PDF の 2 ページ目")
	shot := h.view.Image()
	red, _, blue, _ := shot.At(int(second.X+second.W*.14), int(second.Y+second.H*.5)).RGBA()
	if blue <= red {
		t.Fatal("prefetch damaged page pixels", red, blue)
	}
	writeCorkboardShot(t, "scan29-wheel", shot)
	h.click("次")
	h.view.Frame()
	if r.page != 2 {
		t.Fatal(r.page)
	}
	h.click("拡大")
	h.view.Frame()
	if r.page != 2 || r.zoom != 1.25 {
		t.Fatal(r.page, r.zoom)
	}
	for range 4 {
		h.view.Frame()
	}
	for range 8 {
		if r.page == 19 {
			break
		}
		h.view.Scroll(ui.Point{X: box.X + 90, Y: box.Y + 60}, 0, 4000)
		h.view.Frame()
	}
	for range 3 {
		h.view.Frame()
	}
	h.view.Scroll(point, 0, 300)
	h.view.Scroll(point, 90, 0)
	h.view.Frame()
	if ed.ScrollUnit() != before {
		t.Fatal("PDF moved manuscript", before, ed.ScrollUnit())
	}
	if r.pdf.cache[19] == nil {
		t.Fatal("missing last page", r.page)
	}
	if w, _ := r.pdf.cache[19].Size(); w != 1280 {
		t.Fatal("PDF lost resolution", w)
	}
	writeCorkboardShot(t, "pdf-shield29", h.view.Image())
	if r.page != 19 || r.pdf.cache[19] == nil || len(r.pdf.cache) > 6 {
		t.Fatal("last page/cache", r.page, len(r.pdf.cache), r.pdf.scroll.Y(), r.pdf.scroll.MaxY())
	}
}
