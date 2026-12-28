package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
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
	a.openTreeReference(path)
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
