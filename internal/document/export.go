package document

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"thennative/internal/export"
)

const (
	exportCoverStem     = "cover"
	exportMaxCoverBytes = 30 * 1024 * 1024
)

// StoredExportFrontMatter is the project-scoped front matter loaded from
// .then/project.json and .then/export/cover.<ext>.
type StoredExportFrontMatter struct {
	Title      string                    `json:"title"`
	Subtitle   string                    `json:"subtitle"`
	Author     string                    `json:"author"`
	CoverImage *export.CoverImage        `json:"coverImage,omitempty"`
	Layout     *export.FrontMatterLayout `json:"layout,omitempty"`
}

type exportFrontMatterConfig struct {
	Title      string          `json:"title"`
	Subtitle   string          `json:"subtitle"`
	Author     string          `json:"author"`
	CoverImage string          `json:"coverImage,omitempty"`
	Layout     json.RawMessage `json:"layout,omitempty"`
}

func (c exportFrontMatterConfig) isEmpty() bool {
	return c.Title == "" && c.Subtitle == "" && c.Author == "" && c.CoverImage == "" && len(bytes.TrimSpace(c.Layout)) == 0
}

func (d *projectDoc) deleteKey(key string) {
	kept := d.fields[:0]
	for _, f := range d.fields {
		if f.key != key {
			kept = append(kept, f)
		}
	}
	d.fields = kept
}

func exportCoverDir(root string) string {
	return filepath.Join(root, ".then", "export")
}

func exportCoverMIME(name string) (string, bool) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	default:
		return "", false
	}
}

// IsExportCoverFileName reports whether name is a valid cover.<png|jpg|jpeg>.
func IsExportCoverFileName(name string) bool {
	if filepath.Base(name) != name {
		return false
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	_, ok := exportCoverMIME(name)
	return stem == exportCoverStem && ok
}

func readExportCoverFile(path string) (*export.CoverImage, error) {
	name := filepath.Base(path)
	mime, ok := exportCoverMIME(name)
	if !ok {
		return nil, errors.New("表紙画像はPNGかJPEGを選んでください")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("表紙画像を読み込めませんでした: %w", err)
	}
	if info.Size() > exportMaxCoverBytes {
		return nil, errors.New("表紙画像が大きすぎます（30MBまで）")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("表紙画像を読み込めませんでした: %w", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("表紙画像を読み込めませんでした: %w", err)
	}
	return &export.CoverImage{
		Path:       path,
		MIME:       mime,
		DataBase64: base64.StdEncoding.EncodeToString(data),
		WidthPx:    cfg.Width,
		HeightPx:   cfg.Height,
	}, nil
}

func removeExportCoverFiles(root string) error {
	dir := exportCoverDir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("以前の表紙画像を確認できませんでした: %w", err)
	}
	for _, entry := range entries {
		if IsExportCoverFileName(entry.Name()) {
			if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
				return fmt.Errorf("以前の表紙画像を削除できませんでした: %w", err)
			}
		}
	}
	return nil
}

func ensureProjectRootDir(root string) error {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return errors.New("作品フォルダーが見つかりません")
	}
	return nil
}

// LoadExportFrontMatter reads exportFrontMatter from .then/project.json and
// loads the cover image from .then/export/ if present.
func LoadExportFrontMatter(root string) (StoredExportFrontMatter, error) {
	if err := ensureProjectRootDir(root); err != nil {
		return StoredExportFrontMatter{}, err
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return StoredExportFrontMatter{}, err
	}
	var cfg exportFrontMatterConfig
	if err := doc.get("exportFrontMatter", &cfg); err != nil {
		return StoredExportFrontMatter{}, err
	}
	out := StoredExportFrontMatter{
		Title:    cfg.Title,
		Subtitle: cfg.Subtitle,
		Author:   cfg.Author,
	}
	if cfg.CoverImage != "" && IsExportCoverFileName(cfg.CoverImage) {
		p := filepath.Join(exportCoverDir(root), cfg.CoverImage)
		if img, err := readExportCoverFile(p); err == nil {
			out.CoverImage = img
		}
	}
	if len(bytes.TrimSpace(cfg.Layout)) > 0 && string(bytes.TrimSpace(cfg.Layout)) != "null" {
		def := export.DefaultLayout()
		var fm export.FrontMatterLayout
		if json.Unmarshal(cfg.Layout, &fm) == nil {
			def.FrontMatter = fm
			norm := export.WithFrontMatterDefaults(def).FrontMatter
			out.Layout = &norm
		}
	}
	return out, nil
}

// SaveExportFrontMatterText updates title/subtitle/author in .then/project.json.
func SaveExportFrontMatterText(root, title, subtitle, author string) error {
	if err := ensureProjectRootDir(root); err != nil {
		return err
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return err
	}
	var cfg exportFrontMatterConfig
	_ = doc.get("exportFrontMatter", &cfg)
	cfg.Title = strings.TrimSpace(title)
	cfg.Subtitle = strings.TrimSpace(subtitle)
	cfg.Author = strings.TrimSpace(author)
	if cfg.isEmpty() {
		doc.deleteKey("exportFrontMatter")
	} else {
		doc.set("exportFrontMatter", cfg)
	}
	return doc.save()
}

// SaveExportFrontMatterLayout updates exportFrontMatter.layout in .then/project.json.
func SaveExportFrontMatterLayout(root string, layout export.FrontMatterLayout) error {
	if err := ensureProjectRootDir(root); err != nil {
		return err
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return err
	}
	var cfg exportFrontMatterConfig
	_ = doc.get("exportFrontMatter", &cfg)
	raw, err := json.Marshal(layout)
	if err != nil {
		return err
	}
	cfg.Layout = raw
	doc.set("exportFrontMatter", cfg)
	return doc.save()
}

// SaveExportCoverImage validates sourcePath, copies it into .then/export/cover.<ext>,
// and updates .then/project.json.
func SaveExportCoverImage(root, sourcePath string) (*export.CoverImage, error) {
	if err := ensureProjectRootDir(root); err != nil {
		return nil, err
	}
	if _, err := readExportCoverFile(sourcePath); err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(sourcePath))
	name := exportCoverStem + ".jpg"
	if ext == ".png" {
		name = exportCoverStem + ".png"
	}
	dir := exportCoverDir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("表紙画像の保存先を作成できませんでした: %w", err)
	}
	if err := removeExportCoverFiles(root); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(sourcePath)
	if err != nil {
		return nil, fmt.Errorf("表紙画像を読み込めませんでした: %w", err)
	}
	dest := filepath.Join(dir, name)
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return nil, fmt.Errorf("表紙画像を保存できませんでした: %w", err)
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return nil, err
	}
	var cfg exportFrontMatterConfig
	_ = doc.get("exportFrontMatter", &cfg)
	cfg.CoverImage = name
	doc.set("exportFrontMatter", cfg)
	if err := doc.save(); err != nil {
		return nil, err
	}
	return readExportCoverFile(dest)
}

// StoredExportColophon is the project-scoped colophon persisted in .then/project.json.
type StoredExportColophon struct {
	Enabled   bool   `json:"enabled,omitempty"`
	Title     string `json:"title,omitempty"`
	Author    string `json:"author,omitempty"`
	IssueDate string `json:"issueDate,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Printer   string `json:"printer,omitempty"`
	Note      string `json:"note,omitempty"`
}

func (c StoredExportColophon) isEmpty() bool {
	return !c.Enabled && c.Title == "" && c.Author == "" && c.IssueDate == "" && c.Publisher == "" && c.Printer == "" && c.Note == ""
}

// LoadExportColophon reads exportColophon from .then/project.json.
func LoadExportColophon(root string) (StoredExportColophon, error) {
	if err := ensureProjectRootDir(root); err != nil {
		return StoredExportColophon{}, err
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return StoredExportColophon{}, err
	}
	var cfg StoredExportColophon
	if err := doc.get("exportColophon", &cfg); err != nil {
		return StoredExportColophon{}, err
	}
	return cfg, nil
}

// SaveExportColophon saves exportColophon into .then/project.json.
func SaveExportColophon(root string, col StoredExportColophon) error {
	if err := ensureProjectRootDir(root); err != nil {
		return err
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return err
	}
	col.Title = strings.TrimSpace(col.Title)
	col.Author = strings.TrimSpace(col.Author)
	col.IssueDate = strings.TrimSpace(col.IssueDate)
	col.Publisher = strings.TrimSpace(col.Publisher)
	col.Printer = strings.TrimSpace(col.Printer)
	col.Note = strings.TrimSpace(col.Note)
	if col.isEmpty() {
		doc.deleteKey("exportColophon")
	} else {
		doc.set("exportColophon", col)
	}
	return doc.save()
}

// ClearExportCoverImage removes .then/export/cover.* and clears coverImage in .then/project.json.
func ClearExportCoverImage(root string) error {
	if err := ensureProjectRootDir(root); err != nil {
		return err
	}
	if err := removeExportCoverFiles(root); err != nil {
		return err
	}
	doc, err := readProjectDoc(root)
	if err != nil {
		return err
	}
	var cfg exportFrontMatterConfig
	_ = doc.get("exportFrontMatter", &cfg)
	cfg.CoverImage = ""
	if cfg.isEmpty() {
		doc.deleteKey("exportFrontMatter")
	} else {
		doc.set("exportFrontMatter", cfg)
	}
	return doc.save()
}
