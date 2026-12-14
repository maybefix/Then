package main

import (
	"os"
	"path/filepath"
	"testing"
	"thennative/internal/plugin"
)

func TestBuild(t *testing.T) {
	data, err := build("../../docs/examples/go")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "demo.thenplugin")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	d, err := plugin.ReadLocalBundle(path)
	if err != nil || d.Bundle.Manifest.ID != "demo.go-uppercase" {
		t.Fatal(err)
	}
}
