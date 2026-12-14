package plugin

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const NativeMain = "native-ipc"
const magic = "THENIPC1"
const maxExe = 96 << 20

func Target() string { return runtime.GOOS + "/" + runtime.GOARCH }
func PackNative(m Manifest, exe []byte) ([]byte, error) {
	b := Bundle{Manifest: m, SHA256: fmt.Sprintf("%x", sha256.Sum256(exe)), Target: Target(), Module: exe}
	if err := (Download{Source: "https://example.invalid/plugin", Bundle: b}).validate(true); err != nil {
		return nil, err
	}
	b.Module = nil
	data, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	if len(data) > 16384 {
		return nil, errors.New("manifest too large")
	}
	out := binary.LittleEndian.AppendUint32([]byte(magic), uint32(len(data)))
	out = append(out, data...)
	return append(out, exe...), nil
}
func unpack(data []byte) (Bundle, error) {
	var b Bundle
	if len(data) < 12 || !bytes.HasPrefix(data, []byte(magic)) {
		return b, errors.New("ネイティブ IPC 版の .thenplugin を選択してください")
	}
	n := binary.LittleEndian.Uint32(data[8:])
	data = data[12:]
	if n > 16384 || int(n) > len(data) || json.Unmarshal(data[:n], &b) != nil {
		return b, errors.New("ヘッダーが不正です")
	}
	b.Module = data[n:]
	return b, nil
}
func (d Download) Executable(dir string) string {
	return filepath.Join(dir, downloadName(d.Bundle.Manifest.ID)+"-"+d.Bundle.SHA256+".exe")
}
func (d Download) extract(dir string) error {
	path := d.Executable(dir)
	if old, e := os.ReadFile(path); e == nil && bytes.Equal(old, d.Bundle.Module) {
		return os.Chmod(path, 0700)
	}
	if err := writeFileAtomic(path, d.Bundle.Module); err != nil {
		return err
	}
	return os.Chmod(path, 0700)
}
