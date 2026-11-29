package document

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

var ErrFileChanged = errors.New("原稿が外部で変更されたため保存を中止しました。編集中の本文は別名で保存できます")

// ErrFileMissing is returned when the manuscript a tab read is gone (deleted,
// or renamed outside Then). It is also an ErrFileChanged, as before.
var ErrFileMissing error = missingFile{}

type missingFile struct{}

func (missingFile) Error() string {
	return "原稿が見つからないため保存できませんでした"
}
func (missingFile) Is(target error) bool { return target == ErrFileChanged }

// File describes the disk version of a manuscript from its last open or save.
// The zero value is an untitled UTF-8 manuscript.
type File struct {
	Path   string
	format manuscriptFormat
	hash   [sha256.Size]byte
}

func Read(path string) (string, File, error) {
	raw, file, err := ReadContents(path)
	if err != nil {
		return "", File{}, err
	}
	return Normalize(raw[len(file.format.header):]), file, nil
}

// ReadContents reads the exact disk text and the matching save baseline.
func ReadContents(path string) (string, File, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", File{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", File{}, err
	}
	if !utf8.Valid(data) {
		return "", File{}, errors.New("UTF-8として読み込めません")
	}
	raw := string(data)
	_, format := splitManuscript(raw)
	return raw, File{path, format, sha256.Sum256(data)}, nil
}

// SaveContents writes a precise edit to a file's original bytes.
func (f File) SaveContents(contents string) error {
	info, err := os.Lstat(f.Path)
	if errors.Is(err, os.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
		return ErrFileChanged
	}
	if err != nil {
		return err
	}
	_, _, err = f.saveContents(f.Path, contents)
	return err
}

func (f File) Save(path string, text ui.TextSnapshot) (File, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return File{}, err
	}
	_, file, err := f.saveContents(path, f.format.withBody(text.String()))
	return file, err
}

// SaveReplacement uses the search snapshot and only writes over the disk
// version it represents. It returns the normalized body for any open editor.
func (f File) SaveReplacement(search Search, replacement string) (string, File, error) {
	if f.Path == "" || search.pattern == nil {
		return "", File{}, errors.New("置換できる原稿がありません")
	}
	info, err := os.Lstat(f.Path)
	if errors.Is(err, os.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
		return "", File{}, ErrFileChanged
	}
	if err != nil {
		return "", File{}, err
	}
	format := f.format
	var output strings.Builder
	appendText := func(text string) { output.WriteString(text) }
	appendEdit := func(_, text string) { appendText(text) }
	if format.mixedBody != "" {
		breaks, fallback := alignLineEndings(format.mixedBody, search.text)
		appendEdit = func(before, after string) {
			n := strings.Count(before, "\n")
			writeLineEndings(&output, after, breaks[:n], fallback)
			breaks = breaks[n:]
		}
		appendText = func(text string) { appendEdit(text, text) }
		search.replaceFound(replacement, appendText, appendEdit)
		body, file, err := f.saveContents(f.Path, format.withFormattedBody(output.String(), fallback))
		return Normalize(body), file, err
	}
	search.replaceFound(replacement, appendText, appendEdit)
	body, file, err := f.saveContents(f.Path, format.withBody(output.String()))
	return Normalize(body), file, err
}

func (f File) saveContents(path, content string) (string, File, error) {
	body, format := splitManuscript(content)
	if err := f.write(path, content); err != nil {
		return "", File{}, err
	}
	return body, File{path, format, sha256.Sum256([]byte(content))}, nil
}

func (f File) write(path, content string) error {
	target, statErr := os.Stat(path)
	sameTarget := f.Path != "" && f.isSameTarget(path, target)
	temp, err := os.CreateTemp(filepath.Dir(path), ".then-*.tmp")
	if sameTarget && errors.Is(err, os.ErrNotExist) {
		return ErrFileMissing
	}
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	mode := os.FileMode(0600)
	if statErr == nil {
		mode = target.Mode().Perm()
	}
	err = temp.Chmod(mode)
	if err == nil {
		_, err = temp.WriteString(content)
	}
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return err
	}
	if sameTarget {
		current, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return ErrFileMissing
		}
		if err != nil {
			return err
		}
		if sha256.Sum256(current) != f.hash {
			return ErrFileChanged
		}
	}
	return os.Rename(temp.Name(), path)
}

func (f File) isSameTarget(path string, target os.FileInfo) bool {
	if path == f.Path {
		return true
	}
	original, err := os.Stat(f.Path)
	if err == nil && target != nil {
		return os.SameFile(original, target)
	}
	return runtime.GOOS == "windows" && strings.EqualFold(path, f.Path)
}

// MatchesPath reports whether path refers to the same open manuscript.
func (f File) MatchesPath(path string) bool {
	path, err := filepath.Abs(path)
	if err != nil || f.Path == "" {
		return false
	}
	target, _ := os.Stat(path)
	return f.isSameTarget(path, target)
}

// AcceptDisk is f taking other's bytes as the version on disk: the person
// chose to overwrite a file that changed outside Then (Tauri's
// journal_accept_disk). The envelope f read stays.
func (f File) AcceptDisk(other File) File {
	f.hash = other.hash
	return f
}

// Contents is the file text f would write for body.
func (f File) Contents(body string) string { return f.format.withBody(body) }

// PreserveBodyLineEndings maps mixed line endings onto a draft so a targeted
// link edit can save the original line endings through the normal save path.
func (f File) PreserveBodyLineEndings(body string) File {
	raw := f.format.mixedBody
	if raw != "" && Normalize(raw) != body {
		styles, fallback := alignLineEndings(raw, body)
		var output strings.Builder
		writeLineEndings(&output, body, styles, fallback)
		f.format.mixedBody = output.String()
	}
	return f
}

// SplitContents returns the editor body of a whole file text.
func SplitContents(contents string) string {
	body, _ := splitManuscript(contents)
	return Normalize(body)
}

// HashText is the contentHash of a whole file text.
func HashText(contents string) string {
	sum := sha256.Sum256([]byte(contents))
	return hex.EncodeToString(sum[:])
}

// Moved is f after the file was renamed or moved to path without changing
// its contents.
func (f File) Moved(path string) File {
	f.Path = path
	return f
}

// Hash is the SHA-256 of the bytes last read or written, in Then's
// contentHash form (lowercase hex). It is empty for an unsaved document.
func (f File) Hash() string {
	if f.Path == "" || f.hash == ([sha256.Size]byte{}) {
		return ""
	}
	return hex.EncodeToString(f.hash[:])
}

// SaveBody writes body to path in f's format (BOM, front matter, line
// endings), as Tauri's updateMarkdownBody followed by save_text_file. A zero
// f writes a new plain file.
func (f File) SaveBody(path, body string) (File, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return File{}, err
	}
	_, file, err := f.saveContents(path, f.format.withBody(body))
	return file, err
}
