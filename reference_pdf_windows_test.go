package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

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
