package plugin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

const maxBundle = goModuleLimit + 16396

type Bundle struct {
	Manifest Manifest `json:"manifest"`
	Module   []byte   `json:"wasm"`
	SHA256   string   `json:"sha256"`
}
type Download struct {
	Source string
	Bundle Bundle
}

var remoteID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)+$`)
var remoteVersion = regexp.MustCompile(`^(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})\.(0|[1-9][0-9]{0,7})$`)

func versionNumbers(v string) []int {
	var n []int
	for _, s := range strings.Split(v, ".") {
		i, _ := strconv.Atoi(s)
		n = append(n, i)
	}
	return n
}
func (d Download) CheckUpdate(old Download) error {
	if d.Source != old.Source || d.Bundle.Manifest.ID != old.Bundle.Manifest.ID {
		return errors.New("配布元またはIDが一致しません")
	}
	if slices.Compare(versionNumbers(d.Bundle.Manifest.Version), versionNumbers(old.Bundle.Manifest.Version)) <= 0 {
		return errors.New("新しいバージョンはありません")
	}
	return nil
}
func validSource(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && len(raw) <= 2048 && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && u.RawQuery == ""
}
func localSource(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(path, `\\`) && !strings.HasPrefix(path, "//") && strings.EqualFold(filepath.Ext(path), ".thenplugin")
}
func ReadLocalBundle(path string) (Download, error) {
	if !localSource(path) {
		return Download{}, errors.New(".thenplugin ファイルを選択してください")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Download{}, errors.New("配布ファイルを開けません")
	}
	f, err := os.Open(path)
	if err != nil {
		return Download{}, err
	}
	defer f.Close()
	return readBundle(path, f)
}
func FetchBundle(ctx context.Context, client *http.Client, source string) (Download, error) {
	var d Download
	if !validSource(source) {
		return d, errors.New("クエリや認証情報を含まない HTTPS URL を入力してください")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return d, err
	}
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := c.Do(req)
	if err != nil {
		return d, fmt.Errorf("取得失敗: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return d, fmt.Errorf("配布元の応答: HTTP %d（直接ダウンロードできるURLが必要です）", res.StatusCode)
	}
	return readBundle(source, res.Body)
}
func readBundle(source string, reader io.Reader) (Download, error) {
	var d Download
	data, err := io.ReadAll(io.LimitReader(reader, maxBundle+1))
	if err != nil {
		return d, err
	}
	if len(data) > maxBundle {
		return d, errors.New("パッケージの容量が上限を超えています")
	}
	d.Source = source
	d.Bundle, err = unpack(data)
	if err != nil {
		return d, err
	}
	return d, d.validate(true)
}
func (d Download) validate(compile bool) error {
	m := d.Bundle.Manifest
	if (!validSource(d.Source) && !localSource(d.Source)) || !remoteID.MatchString(m.ID) || strings.HasPrefix(m.ID, "then.") || m.ID == "example.todo-board" || !remoteVersion.MatchString(m.Version) || (m.Main != "main.wasm" && m.Main != GoMain) || m.Icon != nil || len(m.Name) > 96 || len(m.Description) > 900 || strings.ContainsAny(m.Name, "\r\n\t") {
		return errors.New("配布元・ID・バージョン・形式を確認してください")
	}
	if err := ValidateManifest(m); err != nil {
		return err
	}
	if !m.HasPermission(PermViews) || len(m.Permissions) > 2 {
		return errors.New("パネル権限が必要です")
	}
	for _, v := range m.Permissions {
		if v != PermViews && v != PermDocumentSelection {
			return errors.New("未対応の権限です")
		}
	}
	code := d.Bundle.Module
	limit := 256 << 10
	if m.Main == GoMain {
		limit = goModuleLimit
	}
	if len(code) < 8 || len(code) > limit || fmt.Sprintf("%x", sha256.Sum256(code)) != d.Bundle.SHA256 {
		return errors.New("モジュールのサイズまたはSHA-256が一致しません")
	}
	if m.Main == GoMain {
		if compile {
			_, err := d.executeGo("", false)
			return err
		}
		return nil
	}
	// No imports, tables, start functions or element segments in this ABI.
	r := bytes.NewReader(code[8:])
	for r.Len() > 0 {
		id, _ := r.ReadByte()
		size, err := binary.ReadUvarint(r)
		if err != nil || size > uint64(r.Len()) || id == 2 || id == 4 || id == 8 || id == 9 {
			return errors.New("未対応のWebAssemblyセクションです")
		}
		r.Seek(int64(size), io.SeekCurrent)
	}
	if compile {
		_, err := d.execute("", false)
		return err
	}
	return nil
}
func (d Download) Run(input string) (string, error) {
	if d.Bundle.Manifest.Main == GoMain {
		return d.executeGo(input, true)
	}
	return d.execute(input, true)
}
func (d Download) execute(input string, run bool) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().WithMemoryLimitPages(64).WithCloseOnContextDone(true))
	defer rt.Close(context.Background())
	mod, err := rt.InstantiateWithConfig(ctx, d.Bundle.Module, wazero.NewModuleConfig().WithStartFunctions())
	if err != nil {
		return "", fmt.Errorf("モジュールを読み込めません: %w", err)
	}
	mem := mod.ExportedMemory("memory")
	f := mod.ExportedFunction("run")
	sig := []api.ValueType{api.ValueTypeI32}
	if mem == nil || mem.Size() == 0 || f == nil || !slices.Equal(f.Definition().ParamTypes(), sig) || !slices.Equal(f.Definition().ResultTypes(), sig) {
		return "", errors.New("memory または run の形式が違います")
	}
	if !run {
		return "", nil
	}
	if !d.Bundle.Manifest.HasPermission(PermDocumentSelection) {
		input = ""
	}
	if len(input) > 65536 || !mem.WriteString(0, input) {
		return "", errors.New("選択範囲が長すぎます")
	}
	result, err := f.Call(ctx, uint64(len(input)))
	if err != nil {
		return "", errors.New("実行に失敗したか、制限時間を超えました")
	}
	if result[0] > 65536 {
		return "", errors.New("出力が長すぎます")
	}
	out, ok := mem.Read(0, uint32(result[0]))
	if !ok || !utf8.Valid(out) {
		return "", errors.New("出力がUTF-8ではありません")
	}
	return string(out), nil
}

// One atomic record per installation binds updates to their original HTTPS URL.
func downloadName(id string) string { return fmt.Sprintf("%x.json", sha256.Sum256([]byte(id))) }
func SaveDownload(dir string, d Download) error {
	if err := d.validate(false); err != nil {
		return err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, downloadName(d.Bundle.Manifest.ID)), data)
}
func RemoveDownload(dir, id string) error { return os.Remove(filepath.Join(dir, downloadName(id))) }
func Downloads(dir string) ([]Download, error) {
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []Download
	var problem error
	for _, file := range files {
		if !file.Type().IsRegular() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		info, e := file.Info()
		if e != nil || info.Size() > maxBundle*2 {
			problem = errors.New("読み込めないプラグインがあります")
			continue
		}
		data, e := os.ReadFile(filepath.Join(dir, file.Name()))
		var d Download
		if e != nil || json.Unmarshal(data, &d) != nil || file.Name() != downloadName(d.Bundle.Manifest.ID) || d.validate(false) != nil {
			problem = errors.New("壊れたプラグインをスキップしました")
			continue
		}
		result = append(result, d)
	}
	return result, problem
}
