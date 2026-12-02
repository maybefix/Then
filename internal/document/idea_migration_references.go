package document

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

func ideaPathKey(value string) string {
	return strings.ToLower(path.Clean(strings.ReplaceAll(value, "\\", "/")))
}

func legacyIdeaImports(dir string) ([]string, error) {
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var files []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() {
			files = append(files, path)
		} else if !entry.IsDir() {
			return fmt.Errorf("旧 Idea の取り込み資料に通常のファイル以外が含まれています: %s", path)
		}
		return nil
	})
	return files, err
}

func backupIdeaFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	input, err := os.Open(from)
	if err != nil {
		return err
	}
	defer input.Close()
	copy, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(copy, input)
	return errors.Join(err, copy.Close())
}

func makeIdeaDirs(dir string, created *[]string) error {
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("旧 Idea の資料の移動先がフォルダーではありません: %s", dir)
		}
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := makeIdeaDirs(filepath.Dir(dir), created); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	*created = append(*created, dir)
	return nil
}

func migrateIdeaReferences(root, folder, imports, backup string, files []string, record *ideaMigrationRecord,
	paths map[string]string, created *[]string, rollback *[]func() error) error {
	destination := filepath.Join(folder, "資料")
	if isLibraryRoot(root) {
		for n := 2; ; n++ {
			if _, err := os.Lstat(destination); errors.Is(err, fs.ErrNotExist) {
				break
			} else if err != nil {
				return err
			}
			destination = filepath.Join(folder, fmt.Sprintf("資料-%d", n))
		}
	}
	relative, _ := filepath.Rel(root, destination)
	record.ReferencesFolder = filepath.ToSlash(relative)
	taken := map[string]bool{}
	for _, from := range files {
		underImports, _ := filepath.Rel(imports, from)
		fromRel, _ := filepath.Rel(root, from)
		if err := backupIdeaFile(from, filepath.Join(backup, strings.TrimPrefix(fromRel, ".then"+string(filepath.Separator)))); err != nil {
			return err
		}
		target := filepath.Join(destination, underImports)
		if err := makeIdeaDirs(filepath.Dir(target), created); err != nil {
			return err
		}
		extension := filepath.Ext(target)
		base := strings.TrimSuffix(target, extension)
		for n := 2; ; n++ {
			_, err := os.Lstat(target)
			if errors.Is(err, fs.ErrNotExist) && !taken[ideaPathKey(target)] {
				break
			}
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			target = fmt.Sprintf("%s-%d%s", base, n, extension)
		}
		taken[ideaPathKey(target)] = true
		toRel, _ := filepath.Rel(root, target)
		fromRel, toRel = filepath.ToSlash(fromRel), filepath.ToSlash(toRel)
		paths[ideaPathKey(fromRel)] = toRel
		record.Moved = append(record.Moved, map[string]string{"from": fromRel, "to": toRel})
	}
	plan, err := json.MarshalIndent(record.Moved, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(backup, "moves.json"), plan, 0o644); err != nil {
		return err
	}
	for _, move := range record.Moved {
		from, to := filepath.Join(root, filepath.FromSlash(move["from"])), filepath.Join(root, filepath.FromSlash(move["to"]))
		// Linking first ensures an independently created destination is preserved.
		if err := os.Link(from, to); err != nil {
			return err
		}
		if err := os.Remove(from); err != nil {
			return errors.Join(err, os.Remove(to))
		}
		*rollback = append(*rollback, func() error {
			if err := os.Link(to, from); err != nil {
				return err
			}
			return os.Remove(to)
		})
	}
	return nil
}

func rewriteIdeaFiles(root, backup string, paths map[string]string, rollback *[]func() error) error {
	if len(paths) == 0 {
		return nil
	}
	for _, area := range []struct{ folder, ext string }{{"reference-layouts", ".json"}, {"boards", ".canvas"}} {
		dir := filepath.Join(root, ".then", area.folder)
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != area.ext {
				continue
			}
			filename := filepath.Join(dir, entry.Name())
			before, file, err := ReadContents(filename)
			if err != nil {
				return err
			}
			var data any
			decoder := json.NewDecoder(strings.NewReader(before))
			decoder.UseNumber()
			if err := decoder.Decode(&data); err != nil {
				if area.folder == "boards" {
					continue
				}
				return err
			}
			if !retargetIdeaReferences(data, paths) {
				continue
			}
			after, err := json.MarshalIndent(data, "", "  ")
			if err != nil {
				return err
			}
			if err := saveIdeaRewrite(file, before, string(after)+"\n", filepath.Join(backup, area.folder, entry.Name()), rollback); err != nil {
				return err
			}
		}
	}
	return nil
}

func retargetIdeaReferences(value any, paths map[string]string) bool {
	changed := false
	switch items := value.(type) {
	case map[string]any:
		if source, ok := items["sourcePath"].(string); ok {
			if next := paths[ideaPathKey(source)]; next != "" {
				items["sourcePath"] = next
				changed = true
			}
		}
		for _, item := range items {
			changed = retargetIdeaReferences(item, paths) || changed
		}
	case []any:
		for _, item := range items {
			changed = retargetIdeaReferences(item, paths) || changed
		}
	}
	return changed
}

func saveIdeaRewrite(file File, before, after, backup string, rollback *[]func() error) error {
	if err := os.MkdirAll(filepath.Dir(backup), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(backup, []byte(before), 0o644); err != nil {
		return err
	}
	if err := file.SaveContents(after); err != nil {
		return err
	}
	*rollback = append(*rollback, func() error {
		current, disk, err := ReadContents(file.Path)
		if err != nil || current != after {
			return errors.Join(err, ErrFileChanged)
		}
		return disk.SaveContents(before)
	})
	return nil
}

func rewriteIdeaLinks(text string, paths map[string]string) string {
	var output strings.Builder
	for {
		start := strings.Index(text, "@[[")
		if start < 0 {
			break
		}
		link, rest, found := strings.Cut(text[start+3:], "]]")
		if !found {
			break
		}
		output.WriteString(text[:start+3])
		if next := paths[ideaPathKey(link)]; next != "" {
			link = next
		}
		output.WriteString(link)
		output.WriteString("]]")
		text = rest
	}
	output.WriteString(text)
	return output.String()
}
