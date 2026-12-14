package plugin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

const GoMain = "go.wasm"
const goMagic = "THEN-GO1"
const goModuleLimit = 6 << 20
const maxText = 64 << 10

type goHeader struct {
	Manifest Manifest
	SHA256   string
}

// PackGo wraps a Go wasip1 executable for the store. Source code is never built on the recipient's machine.
func PackGo(m Manifest, wasm []byte) ([]byte, error) {
	m.Main = GoMain
	h := goHeader{m, fmt.Sprintf("%x", sha256.Sum256(wasm))}
	d := Download{Source: "https://example.invalid/plugin", Bundle: Bundle{Manifest: m, Module: wasm, SHA256: h.SHA256}}
	if err := d.validate(true); err != nil {
		return nil, err
	}
	data, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	out := binary.LittleEndian.AppendUint32([]byte(goMagic), uint32(len(data)))
	out = append(out, data...)
	return append(out, wasm...), nil
}
func unpack(data []byte) (Bundle, error) {
	var b Bundle
	if !bytes.HasPrefix(data, []byte(goMagic)) {
		if len(data) > 512<<10 || json.Unmarshal(data, &b) != nil || b.Manifest.Main != "main.wasm" {
			return b, errors.New("Then用パッケージを読み取れません")
		}
		return b, nil
	}
	data = data[len(goMagic):]
	if len(data) < 4 {
		return b, errors.New("ヘッダーがありません")
	}
	n := binary.LittleEndian.Uint32(data)
	data = data[4:]
	var h goHeader
	if n > 16384 || int(n) > len(data) || json.Unmarshal(data[:n], &h) != nil || h.Manifest.Main != GoMain {
		return b, errors.New("Goプラグインのヘッダーが不正です")
	}
	return Bundle{Manifest: h.Manifest, Module: data[n:], SHA256: h.SHA256}, nil
}

type boundedOutput struct {
	b        bytes.Buffer
	exceeded bool
}

func (w *boundedOutput) Write(data []byte) (int, error) {
	if len(data) > maxText-w.b.Len() {
		w.exceeded = true
		return 0, errors.New("output limit")
	}
	return w.b.Write(data)
}
func (d Download) executeGo(input string, run bool) (string, error) {
	if !d.Bundle.Manifest.HasPermission(PermDocumentSelection) {
		input = ""
	}
	if len(input) > maxText {
		return "", errors.New("選択範囲が長すぎます")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().WithMemoryLimitPages(512).WithCloseOnContextDone(true))
	defer rt.Close(context.Background())
	module, err := rt.CompileModule(ctx, d.Bundle.Module)
	if err != nil {
		return "", fmt.Errorf("Goプラグインの検証に失敗しました: %w", err)
	}
	start := module.ExportedFunctions()["_start"]
	if start == nil || len(start.ParamTypes()) != 0 || len(start.ResultTypes()) != 0 || len(module.ImportedMemories()) != 0 {
		return "", errors.New("Go wasip1 のエントリーがありません")
	}
	for _, fn := range module.ImportedFunctions() {
		name, _, _ := fn.Import()
		if name != wasi_snapshot_preview1.ModuleName {
			return "", errors.New("未対応のホスト関数です")
		}
	}
	if !run {
		return "", nil
	}
	if _, err = wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		return "", err
	}
	var out boundedOutput
	// No host directory, environment, arguments or sockets are supplied.
	cfg := wazero.NewModuleConfig().WithStdin(strings.NewReader(input)).WithStdout(&out)
	_, err = rt.InstantiateModule(ctx, module, cfg)
	if out.exceeded || !utf8.Valid(out.b.Bytes()) {
		return "", errors.New("出力はUTF-8で64 KiBまでです")
	}
	var exit *sys.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 0) {
		return "", errors.New("Goプラグインが失敗したか、制限時間を超えました")
	}
	return out.b.String(), nil
}
