package document

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type TextTemplate struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Folder string `json:"folder,omitempty"`
}

type TextTemplates struct {
	Folders     []string       `json:"folders"`
	Entries     []TextTemplate `json:"entries"`
	FolderOrder []string       `json:"folderOrder,omitempty"` // "" is the uncategorized folder.
}

const textTemplatesFile = "text-templates.json"

var textTemplatesWriteMu sync.Mutex

func (t TextTemplates) HasFolder(folder string) bool {
	return folder == "" || slices.Contains(t.Folders, folder)
}

// OrderedFolders includes the uncategorized folder and supplies the original
// order for libraries without a saved preference.
func (t TextTemplates) OrderedFolders() []string {
	folders := append([]string{""}, t.Folders...)
	if len(t.FolderOrder) == 0 {
		return folders
	}
	remaining := make(map[string]bool, len(folders))
	for _, folder := range folders {
		remaining[folder] = true
	}
	order := make([]string, 0, len(folders))
	for _, folder := range t.FolderOrder {
		if remaining[folder] {
			order = append(order, folder)
			delete(remaining, folder)
		}
	}
	for _, folder := range folders {
		if remaining[folder] {
			order = append(order, folder)
		}
	}
	return order
}

func (t TextTemplates) Index(id string) int {
	return slices.IndexFunc(t.Entries, func(entry TextTemplate) bool { return entry.ID == id })
}

func (t TextTemplates) validate() error {
	folders := make(map[string]bool, len(t.Folders))
	for _, name := range t.Folders {
		if name == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, "/\\\r\n") {
			return errors.New("フォルダー名を一行で入力してください。斜線は使えません")
		}
		if folders[name] {
			return errors.New("その名前のフォルダーはすでにあります")
		}
		folders[name] = true
	}
	ids := make(map[string]bool, len(t.Entries))
	for _, entry := range t.Entries {
		if entry.ID == "" || ids[entry.ID] || entry.Folder != "" && !folders[entry.Folder] {
			return errors.New("文章テンプレートの保存先または識別子が無効です")
		}
		if strings.TrimSpace(entry.Title) == "" || strings.ContainsAny(entry.Title, "\r\n") {
			return errors.New("タイトルを一行で入力してください")
		}
		if strings.TrimSpace(entry.Body) == "" {
			return errors.New("文章を入力してください")
		}
		ids[entry.ID] = true
	}
	return nil
}

// ReadTextTemplates reads the collection in the library, including empty folders.
func ReadTextTemplates(root string) (TextTemplates, error) {
	var collection TextTemplates
	if root == "" || !isLibraryRoot(root) {
		return collection, errors.New("文章テンプレートを使うにはライブラリを開いてください")
	}
	data, err := os.ReadFile(filepath.Join(root, ".then", textTemplatesFile))
	if errors.Is(err, os.ErrNotExist) {
		return collection, nil
	}
	if err != nil {
		return collection, err
	}
	if err := json.Unmarshal(data, &collection); err != nil {
		return TextTemplates{}, fmt.Errorf("文章テンプレートのファイルを読み込めません: %w", err)
	}
	if err := collection.validate(); err != nil {
		return TextTemplates{}, err
	}
	return collection, nil
}

// UpdateTextTemplates reads the latest collection and commits a complete update.
func UpdateTextTemplates(root string, edit func(*TextTemplates) error) (TextTemplates, error) {
	textTemplatesWriteMu.Lock()
	defer textTemplatesWriteMu.Unlock()
	collection, err := ReadTextTemplates(root)
	if err != nil {
		return TextTemplates{}, err
	}
	if err := edit(&collection); err != nil {
		return TextTemplates{}, err
	}
	if err := collection.validate(); err != nil {
		return TextTemplates{}, err
	}
	slices.Sort(collection.Folders)
	if len(collection.FolderOrder) > 0 {
		collection.FolderOrder = collection.OrderedFolders()
	}
	slices.SortStableFunc(collection.Entries, func(a, b TextTemplate) int {
		return strings.Compare(a.Title, b.Title)
	})
	data, err := json.MarshalIndent(collection, "", "  ")
	if err != nil {
		return TextTemplates{}, err
	}
	if err := writeFileReplacing(filepath.Join(root, ".then", textTemplatesFile), data); err != nil {
		return TextTemplates{}, err
	}
	return collection, nil
}
