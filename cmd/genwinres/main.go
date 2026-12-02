// Command genwinres builds Windows COFF resource objects (.syso) embedding the
// Then multi-size application icon (from icon.ico), PerMonitorV2 manifest, and
// version information so the Go linker embeds them into Windows executables.
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"thennative/internal/release"
)

type icoEntry struct {
	width, height byte
	colorCount    byte
	reserved      byte
	planes        uint16
	bitCount      uint16
	data          []byte
}

func (e icoEntry) dim() int {
	if e.width == 0 {
		return 256
	}
	return int(e.width)
}

func parseICO(raw []byte) ([]icoEntry, error) {
	if len(raw) < 6 {
		return nil, errors.New("genwinres: truncated ICO header")
	}
	le := binary.LittleEndian
	reserved := le.Uint16(raw[0:2])
	typ := le.Uint16(raw[2:4])
	count := int(le.Uint16(raw[4:6]))
	if reserved != 0 || typ != 1 || count == 0 {
		return nil, fmt.Errorf("genwinres: invalid ICO header (reserved=%d type=%d count=%d)", reserved, typ, count)
	}
	if len(raw) < 6+16*count {
		return nil, errors.New("genwinres: truncated ICO directory")
	}
	entries := make([]icoEntry, 0, count)
	for i := range count {
		off := 6 + 16*i
		size := le.Uint32(raw[off+8 : off+12])
		dataOff := le.Uint32(raw[off+12 : off+16])
		if uint64(dataOff)+uint64(size) > uint64(len(raw)) {
			return nil, fmt.Errorf("genwinres: ICO entry %d out of bounds", i)
		}
		data := append([]byte(nil), raw[dataOff:dataOff+size]...)
		entries = append(entries, icoEntry{
			width:      raw[off],
			height:     raw[off+1],
			colorCount: raw[off+2],
			reserved:   raw[off+3],
			planes:     le.Uint16(raw[off+4 : off+6]),
			bitCount:   le.Uint16(raw[off+6 : off+8]),
			data:       data,
		})
	}
	slices.SortStableFunc(entries, func(a, b icoEntry) int {
		return a.dim() - b.dim()
	})
	return entries, nil
}

type winresConfig struct {
	productName      string
	fileDescription  string
	companyName      string
	originalFilename string
	version          string
	identifier       string
}

func buildWinResSyso(cfg winresConfig, ico []byte, goarch string) ([]byte, error) {
	arch, ok := map[string]struct{ machine, relocation uint16 }{
		"amd64": {0x8664, 0x0003}, // IMAGE_REL_AMD64_ADDR32NB
		"arm64": {0xAA64, 0x0002}, // IMAGE_REL_ARM64_ADDR32NB
		"386":   {0x014C, 0x0007}, // IMAGE_REL_I386_DIR32NB
	}[goarch]
	if !ok {
		return nil, fmt.Errorf("genwinres: unsupported goarch %q", goarch)
	}
	entries, err := parseICO(ico)
	if err != nil {
		return nil, err
	}

	const (
		rtIcon      = 3
		rtGroupIcon = 14
		rtVersion   = 16
		rtManifest  = 24
		langJAJP    = 0x0411
		langENUS    = 0x0409
	)

	res := map[uint16]map[uint16][]byte{
		rtIcon:      {},
		rtVersion:   {1: buildVersionInfo(cfg, []uint16{langJAJP, langENUS})},
		rtManifest:  {1: []byte(buildManifest(cfg))},
		rtGroupIcon: {},
	}
	var group bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&group, le, [3]uint16{0, 1, uint16(len(entries))})
	for i, e := range entries {
		id := uint16(i + 1)
		res[rtIcon][id] = e.data
		planes := e.planes
		if planes == 0 {
			planes = 1
		}
		bitCount := e.bitCount
		if bitCount == 0 {
			bitCount = 32
		}
		group.Write([]byte{e.width, e.height, e.colorCount, e.reserved})
		_ = binary.Write(&group, le, [2]uint16{planes, bitCount})
		_ = binary.Write(&group, le, uint32(len(e.data)))
		_ = binary.Write(&group, le, id)
	}
	res[rtGroupIcon][1] = group.Bytes()

	types := sortedKeys(res)
	dirSize := func(n int) int { return 16 + 8*n }
	size := dirSize(len(types))
	count := 0
	for _, t := range types {
		size += dirSize(len(res[t])) + len(res[t])*dirSize(1)
		count += len(res[t])
	}
	entriesAt := size
	dataAt := entriesAt + 16*count

	raw := make([]byte, dataAt)
	dir := func(at, n int) {
		le.PutUint16(raw[at+14:], uint16(n))
	}
	var relocs []uint32
	var data bytes.Buffer
	dir(0, len(types))
	next := dirSize(len(types))
	entry := entriesAt
	for i, t := range types {
		le.PutUint32(raw[16+8*i:], uint32(t))
		le.PutUint32(raw[16+8*i+4:], uint32(next)|0x80000000)
		ids := sortedKeys(res[t])
		idDir := next
		dir(idDir, len(ids))
		next += dirSize(len(ids))
		for j, id := range ids {
			le.PutUint32(raw[idDir+16+8*j:], uint32(id))
			le.PutUint32(raw[idDir+16+8*j+4:], uint32(next)|0x80000000)
			dir(next, 1)
			le.PutUint32(raw[next+16:], langENUS)
			le.PutUint32(raw[next+20:], uint32(entry))
			next += dirSize(1)

			for data.Len()%8 != 0 {
				data.WriteByte(0)
			}
			le.PutUint32(raw[entry:], uint32(dataAt+data.Len()))
			le.PutUint32(raw[entry+4:], uint32(len(res[t][id])))
			relocs = append(relocs, uint32(entry))
			entry += 16
			data.Write(res[t][id])
		}
	}
	raw = append(raw, data.Bytes()...)
	for len(raw)%4 != 0 {
		raw = append(raw, 0)
	}

	var out bytes.Buffer
	const headerSize, sectionHeaderSize = 20, 40
	rawAt := headerSize + sectionHeaderSize
	relocAt := rawAt + len(raw)
	symbolsAt := relocAt + 10*len(relocs)
	_ = binary.Write(&out, le, struct {
		Machine, Sections                   uint16
		Time, Symbols, SymbolCount          uint32
		OptionalHeaderSize, Characteristics uint16
	}{arch.machine, 1, 0, uint32(symbolsAt), 1, 0, 0})
	_ = binary.Write(&out, le, struct {
		Name                                        [8]byte
		VirtualSize, VirtualAddress, RawSize, RawAt uint32
		RelocAt, LineNumbersAt                      uint32
		Relocs, LineNumbers                         uint16
		Characteristics                             uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(len(raw)), uint32(rawAt), uint32(relocAt), 0, uint16(len(relocs)), 0, 0x40000040})
	out.Write(raw)
	for _, r := range relocs {
		_ = binary.Write(&out, le, r)
		_ = binary.Write(&out, le, uint32(0))
		_ = binary.Write(&out, le, arch.relocation)
	}
	out.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	_ = binary.Write(&out, le, uint32(0))
	_ = binary.Write(&out, le, uint16(1))
	_ = binary.Write(&out, le, uint16(0))
	out.Write([]byte{3, 0})
	_ = binary.Write(&out, le, uint32(4))
	return out.Bytes(), nil
}

func sortedKeys[V any](m map[uint16]V) []uint16 {
	keys := make([]uint16, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func windowsVersion(v string) [4]uint16 {
	var out [4]uint16
	v, _, _ = strings.Cut(v, "-")
	for i, part := range strings.SplitN(v, ".", 4) {
		n, _ := strconv.Atoi(part)
		out[i] = uint16(n)
	}
	return out
}

func buildManifest(cfg winresConfig) string {
	v := windowsVersion(cfg.version)
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="%s" version="%d.%d.%d.%d" processorArchitecture="*"/>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
      <activeCodePage xmlns="http://schemas.microsoft.com/SMI/2019/WindowsSettings">UTF-8</activeCodePage>
    </windowsSettings>
  </application>
</assembly>
`, cfg.identifier, v[0], v[1], v[2], v[3])
}

func buildVersionInfo(cfg winresConfig, langs []uint16) []byte {
	v := windowsVersion(cfg.version)
	fixed := make([]byte, 52)
	le := binary.LittleEndian
	le.PutUint32(fixed[0:], 0xFEEF04BD)
	le.PutUint32(fixed[4:], 0x00010000)
	le.PutUint32(fixed[8:], uint32(v[0])<<16|uint32(v[1]))
	le.PutUint32(fixed[12:], uint32(v[2])<<16|uint32(v[3]))
	copy(fixed[16:24], fixed[8:16])
	le.PutUint32(fixed[24:], 0x3F)
	le.PutUint32(fixed[32:], 0x00040004)
	le.PutUint32(fixed[36:], 1)

	var tables []verNode
	var translation []byte
	for _, lang := range langs {
		var table []verNode
		for _, s := range [][2]string{
			{"CompanyName", cfg.companyName},
			{"FileDescription", cfg.fileDescription},
			{"FileVersion", cfg.version},
			{"InternalName", cfg.originalFilename},
			{"OriginalFilename", cfg.originalFilename},
			{"ProductName", cfg.productName},
			{"ProductVersion", cfg.version},
		} {
			if s[1] == "" {
				continue
			}
			text := utf16.Encode([]rune(s[1] + "\x00"))
			value := make([]byte, 2*len(text))
			for i, u := range text {
				le.PutUint16(value[2*i:], u)
			}
			table = append(table, verNode{key: s[0], text: true, value: value, valueLen: len(text)})
		}
		tables = append(tables, verNode{key: fmt.Sprintf("%04x%04x", lang, 1200), text: true, children: table})
		translation = append(translation, byte(lang), byte(lang>>8), 0xB0, 0x04)
	}
	root := verNode{
		key:      "VS_VERSION_INFO",
		value:    fixed,
		valueLen: len(fixed),
		children: []verNode{
			{key: "StringFileInfo", text: true, children: tables},
			{key: "VarFileInfo", text: true, children: []verNode{{key: "Translation", value: translation, valueLen: len(translation)}}},
		},
	}
	return root.encode()
}

type verNode struct {
	key      string
	text     bool
	value    []byte
	valueLen int
	children []verNode
}

func (n verNode) encode() []byte {
	b := make([]byte, 6)
	for _, u := range utf16.Encode([]rune(n.key + "\x00")) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	pad := func() {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
	}
	pad()
	b = append(b, n.value...)
	for _, child := range n.children {
		pad()
		b = append(b, child.encode()...)
	}
	binary.LittleEndian.PutUint16(b[0:], uint16(len(b)))
	binary.LittleEndian.PutUint16(b[2:], uint16(n.valueLen))
	if n.text {
		binary.LittleEndian.PutUint16(b[4:], 1)
	}
	return b
}

func main() {
	icoPath := flag.String("ico", "internal/brand/assets/icon.ico", "path to Windows .ico file")
	outAMD64 := flag.String("out-amd64", "rsrc_windows_amd64.syso", "output .syso path for windows/amd64")
	outARM64 := flag.String("out-arm64", "rsrc_windows_arm64.syso", "output .syso path for windows/arm64 (optional)")
	version := flag.String("version", release.Version(), "product and file version")
	flag.Parse()

	ico, err := os.ReadFile(*icoPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read ico: %v\n", err)
		os.Exit(1)
	}
	cfg := winresConfig{
		productName:      "Then",
		fileDescription:  "Then",
		companyName:      "Then",
		originalFilename: "ThenNative.exe",
		version:          *version,
		identifier:       "local.then.native",
	}
	for _, target := range []struct {
		arch string
		path string
	}{
		{"amd64", *outAMD64},
		{"arm64", *outARM64},
	} {
		if target.path == "" {
			continue
		}
		syso, err := buildWinResSyso(cfg, ico, target.arch)
		if err != nil {
			fmt.Fprintf(os.Stderr, "build %s: %v\n", target.arch, err)
			os.Exit(1)
		}
		if err := os.WriteFile(target.path, syso, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "write %s: %v\n", target.path, err)
			os.Exit(1)
		}
	}
}
