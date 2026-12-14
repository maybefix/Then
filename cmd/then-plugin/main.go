// Command then-plugin builds a Go Transform function into a portable Then extension.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"thennative/internal/plugin"
)

const wrapper = `package main
import ("io";"os")
func main(){
 input,err:=io.ReadAll(os.Stdin)
 if err!=nil{os.Exit(1)}
 if _,err=io.WriteString(os.Stdout,Transform(string(input)));err!=nil{os.Exit(1)}
}
`

func build(src string, m plugin.Manifest) ([]byte, error) {
	code, err := os.ReadFile(src)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "then-plugin-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for name, content := range map[string][]byte{"main.go": []byte(wrapper), "transform.go": code} {
		if err = os.WriteFile(filepath.Join(dir, name), content, 0600); err != nil {
			return nil, err
		}
	}
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", "plugin.wasm", "main.go", "transform.go")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0", "GOWORK=off", "GO111MODULE=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("go build: %w\n%s", err, out)
	}
	wasm, err := os.ReadFile(filepath.Join(dir, "plugin.wasm"))
	if err != nil {
		return nil, err
	}
	return plugin.PackGo(m, wasm)
}
func main() {
	m := plugin.Manifest{SchemaVersion: 1, Permissions: []plugin.Permission{plugin.PermViews}}
	flag.StringVar(&m.ID, "id", "", "plugin ID (example.uppercase)")
	flag.StringVar(&m.Name, "name", "", "display name")
	flag.StringVar(&m.Description, "description", "", "description")
	flag.StringVar(&m.Version, "version", "1.0.0", "major.minor.patch")
	selection := flag.Bool("selection", false, "pass selected text to Transform")
	output := flag.String("o", "plugin.thenplugin", "output file")
	flag.Parse()
	if flag.NArg() != 1 || m.ID == "" || m.Name == "" {
		flag.Usage()
		os.Exit(2)
	}
	if *selection {
		m.Permissions = append(m.Permissions, plugin.PermDocumentSelection)
	}
	data, err := build(flag.Arg(0), m)
	if err == nil {
		err = os.WriteFile(*output, data, 0644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(*output)
}
