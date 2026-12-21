package document

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ErrTemplateExists is returned by RegisterTemplate when the target template
// file already exists and overwrite is false.
var ErrTemplateExists = errors.New("同名のテンプレートがすでに登録されています")

func templateDir(scope, root, profileDir string) (string, error) {
	switch scope {
	case "workspace":
		if root == "" {
			return "", errors.New("ワークスペースのテンプレートにはプロジェクトが必要です")
		}
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			return "", errors.New("プロジェクトフォルダーがありません: " + root)
		}
		return filepath.Join(root, ".then", "templates"), nil
	case "profile":
		if profileDir == "" {
			return "", errors.New("共通テンプレートの保存先がありません")
		}
		return filepath.Join(profileDir, "templates"), nil
	default:
		return "", errors.New("テンプレートの保存先が不正です")
	}
}

func resolveTemplatePath(root, profileDir, templateID string) (string, error) {
	scope, fileName, ok := strings.Cut(templateID, ":")
	if !ok {
		return "", errors.New("テンプレートIDが不正です")
	}
	normalized, err := TextFileName(fileName)
	if err != nil || normalized != fileName || filepath.Base(fileName) != fileName {
		return "", errors.New("テンプレートIDが不正です")
	}
	dir, err := templateDir(scope, root, profileDir)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, fileName)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("テンプレートが見つかりません")
	}
	return path, nil
}

// RegisterTemplate saves content as a .txt or .md template in the workspace's
// .then/templates or the profile's templates directory (register_text_template).
func RegisterTemplate(root, profileDir, scope, name, extension, content string, overwrite bool) (Template, error) {
	ext := strings.ToLower(strings.TrimPrefix(extension, "."))
	if ext != "md" && ext != "txt" {
		return Template{}, errors.New("テンプレートの拡張子は txt か md を指定してください")
	}
	rawLabel, err := checkEntryName(name, "テンプレート名")
	if err != nil {
		return Template{}, err
	}
	label := rawLabel
	suffix := "." + ext
	if strings.HasSuffix(strings.ToLower(label), suffix) {
		label = strings.TrimSpace(label[:len(label)-len(suffix)])
	}
	if label == "" {
		return Template{}, errors.New("テンプレート名を入力してください")
	}
	dir, err := templateDir(scope, root, profileDir)
	if err != nil {
		return Template{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Template{}, err
	}
	fileName := label + "." + ext
	path := filepath.Join(dir, fileName)
	if _, err := os.Stat(path); err == nil && !overwrite {
		return Template{}, ErrTemplateExists
	}
	temp, err := os.CreateTemp(dir, ".then-template-*.tmp")
	if err != nil {
		return Template{}, err
	}
	tempPath := temp.Name()
	_, err = temp.WriteString(content)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tempPath, path)
	}
	if err != nil {
		_ = os.Remove(tempPath)
		return Template{}, err
	}
	return Template{
		ID:        scope + ":" + fileName,
		Name:      label,
		Scope:     scope,
		Extension: ext,
		Path:      path,
	}, nil
}

// CreateTextFileFromTemplate creates folder/name copied verbatim from the
// selected template (create_text_file_from_template). An existing name gets
// "-2", "-3", ... as in CreateTextFile.
func CreateTextFileFromTemplate(folder, name, root, profileDir, templateID string) (string, error) {
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return "", errors.New("作成先のフォルダーがありません: " + folder)
	}
	templatePath, err := resolveTemplatePath(root, profileDir, templateID)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(templatePath)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errors.New("テンプレートをUTF-8として読み込めません")
	}
	fileName, err := TextFileName(name)
	if err != nil {
		return "", err
	}
	ext := filepath.Ext(fileName)
	stem := strings.TrimSuffix(fileName, ext)
	for i := 1; ; i++ {
		candidate := fileName
		if i > 1 {
			candidate = stem + "-" + strconv.Itoa(i) + ext
		}
		path := filepath.Join(folder, candidate)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path)
			return "", err
		}
		return path, nil
	}
}
