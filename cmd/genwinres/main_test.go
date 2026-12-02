package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildWinResSyso(t *testing.T) {
	icoPath := filepath.Join("..", "..", "internal", "brand", "assets", "icon.ico")
	ico, err := os.ReadFile(icoPath)
	if err != nil {
		t.Fatalf("read icon.ico: %v", err)
	}
	entries, err := parseICO(ico)
	if err != nil {
		t.Fatalf("parseICO: %v", err)
	}
	wantDims := []int{16, 24, 32, 48, 64, 256}
	if len(entries) != len(wantDims) {
		t.Fatalf("entry count = %d, want %d", len(entries), len(wantDims))
	}
	for i, want := range wantDims {
		if entries[i].dim() != want {
			t.Fatalf("entry[%d] dim = %d, want %d", i, entries[i].dim(), want)
		}
		if !bytes.HasPrefix(entries[i].data, []byte{0x89, 'P', 'N', 'G'}) {
			t.Fatalf("entry[%d] is not PNG", i)
		}
	}

	cfg := winresConfig{
		productName:      "Then",
		fileDescription:  "Then",
		companyName:      "Then",
		originalFilename: "ThenNative.exe",
		version:          "0.7.0",
		identifier:       "local.then.native",
	}
	for _, tc := range []struct {
		arch    string
		machine uint16
	}{
		{"amd64", 0x8664},
		{"arm64", 0xAA64},
	} {
		syso, err := buildWinResSyso(cfg, ico, tc.arch)
		if err != nil {
			t.Fatalf("buildWinResSyso(%s): %v", tc.arch, err)
		}
		le := binary.LittleEndian
		if got := le.Uint16(syso[0:2]); got != tc.machine {
			t.Fatalf("%s machine = 0x%04x, want 0x%04x", tc.arch, got, tc.machine)
		}
		if sec := string(syso[20:25]); sec != ".rsrc" {
			t.Fatalf("%s section = %q, want .rsrc", tc.arch, sec)
		}
		// Ensure all 6 PNG payloads and PerMonitorV2 manifest are embedded.
		for i, e := range entries {
			if !bytes.Contains(syso, e.data) {
				t.Fatalf("%s missing icon entry %d (%dx%d)", tc.arch, i, e.dim(), e.dim())
			}
		}
		if !bytes.Contains(syso, []byte("PerMonitorV2")) {
			t.Fatalf("%s missing PerMonitorV2 manifest", tc.arch)
		}
	}
}
