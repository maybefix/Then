// Command then-plugin packages a native Go main package without running it.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"thennative/internal/plugin"
)

func build(dir string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var m plugin.Manifest
	if err = json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "then-native-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	path := filepath.Join(tmp, "plugin.exe")
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", path, ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("go build: %w\n%s", err, out)
	}
	exe, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return plugin.PackNative(m, exe)
}
func main() {
	out := flag.String("o", "plugin.thenplugin", "output file")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "then-plugin -o name.thenplugin ./plugin-directory")
		os.Exit(2)
	}
	data, err := build(flag.Arg(0))
	if err == nil {
		err = os.WriteFile(*out, data, 0644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(*out)
}
