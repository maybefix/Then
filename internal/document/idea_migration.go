package document

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

type legacyIdeaFragment struct {
	ID, Body, Text, Title string
	Used                  bool
	CreatedAt, UpdatedAt  *int64
	OriginRef             json.RawMessage
}

type legacyIdeaThread struct {
	ID, Kind, Title string
	Starred         bool
	Fragments       []legacyIdeaFragment
}

type legacyIdeaItem struct{ SourceType, FragmentID, SourcePath string }
type legacyIdeaLayout struct {
	ThreadID string
	Items    []legacyIdeaItem
}

func legacyIdeaLayoutFor(root, mode string) (map[string][]legacyIdeaItem, error) {
	var layout struct {
		IdeaThreadsMode string
		IdeaThreads     []legacyIdeaLayout
		OtherIdea       struct {
			Mode        string
			IdeaThreads []legacyIdeaLayout
		}
	}
	data, err := os.ReadFile(filepath.Join(root, ".then", "reference-layouts", "default.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &layout); err != nil {
		return nil, err
	}
	entries := layout.IdeaThreads
	if layout.IdeaThreadsMode != "" && layout.IdeaThreadsMode != mode {
		entries = nil
		if layout.OtherIdea.Mode == mode {
			entries = layout.OtherIdea.IdeaThreads
		}
	}
	items := make(map[string][]legacyIdeaItem, len(entries))
	for _, entry := range entries {
		items[entry.ThreadID] = entry.Items
	}
	return items, nil
}

func legacyIdeaItems(thread legacyIdeaThread, items []legacyIdeaItem) []legacyIdeaItem {
	result := make([]legacyIdeaItem, 0, len(items)+len(thread.Fragments))
	fragments, references := map[string]bool{}, map[string]bool{}
	for _, item := range items {
		switch item.SourceType {
		case "idea":
			if !fragments[item.FragmentID] {
				fragments[item.FragmentID] = true
				result = append(result, item)
			}
		case "reference":
			item.SourcePath = strings.TrimSpace(strings.ReplaceAll(item.SourcePath, "\\", "/"))
			key := strings.ToLower(item.SourcePath)
			if key != "" && !references[key] {
				references[key] = true
				result = append(result, item)
			}
		}
	}
	for _, fragment := range thread.Fragments {
		if !fragments[fragment.ID] {
			fragments[fragment.ID] = true
			result = append(result, legacyIdeaItem{SourceType: "idea", FragmentID: fragment.ID})
		}
	}
	return result
}

func ideaNoteName(title string) string {
	const forbidden = `/\:*?"<>|`
	replacements := []rune("／＼：＊？＂＜＞｜")
	name := strings.Map(func(r rune) rune {
		if i := strings.IndexRune(forbidden, r); i >= 0 {
			return replacements[i]
		}
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, title)
	name = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(name), "."))
	if rest, ok := strings.CutPrefix(name, "."); ok {
		name = "．" + rest
	}
	if name == "" {
		return "スレッド"
	}
	if !filepath.IsLocal(name + ".md") {
		name = "．" + name
	}
	return name
}

func writeIdeaNote(dir, title, body string) (string, bool, error) {
	for n := 1; ; n++ {
		name := ideaNoteName(title)
		if n > 1 {
			name = fmt.Sprintf("%s-%d", name, n)
		}
		path := filepath.Join(dir, name+".md")
		if prior, err := os.ReadFile(path); err == nil && string(prior) == body {
			return path, false, nil
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", false, err
		}
		_, err = file.WriteString(body)
		err = errors.Join(err, file.Close())
		if err != nil {
			return "", false, errors.Join(err, os.Remove(path))
		}
		return path, true, nil
	}
}

type ideaMigrationRecord struct {
	BackupPath       string              `json:"backupPath"`
	MigratedAt       int64               `json:"migratedAt"`
	Notes            []map[string]string `json:"notes,omitempty"`
	Posts            int                 `json:"posts"`
	Fragments        []map[string]string `json:"fragments,omitempty"`
	Moved            []map[string]string `json:"moved,omitempty"`
	ReferencesFolder string              `json:"referencesFolder,omitempty"`
}

// MigrateWorkspaceIdeas converts the Idea data stored in a workspace once.
// The project marker is the last write. Posts have stable IDs so a retry
// can reuse them if an earlier run reached the JSONL write.
func MigrateWorkspaceIdeas(root string, now time.Time) (changed bool, err error) {
	return migrateIdeas(root, nil, now)
}

// MigrateProfileIdeas handles a profile already present in Then Native's app state.
func MigrateProfileIdeas(root string, raw json.RawMessage, now time.Time) (bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return false, nil
	}
	return migrateIdeas(root, raw, now)
}

func migrateIdeas(root string, profile json.RawMessage, now time.Time) (changed bool, err error) {
	postWrites.Lock()
	defer postWrites.Unlock()
	doc, err := readProjectDoc(root)
	if err != nil {
		return false, err
	}
	mode, markerKey := "workspace", "ideaMigration"
	if profile != nil {
		mode, markerKey = "profile", "nativeProfileIdeaMigration"
	}
	var marker json.RawMessage
	if err := doc.get(markerKey, &marker); err != nil || profile == nil && len(marker) != 0 && string(marker) != "null" {
		return false, err
	}
	if profile != nil {
		var previous struct{ SourceHash string }
		_ = json.Unmarshal(marker, &previous)
		if previous.SourceHash == HashText(string(profile)) {
			return true, nil
		}
	}
	var threads []legacyIdeaThread
	if profile != nil {
		err = json.Unmarshal(profile, &threads)
	} else {
		err = doc.get("ideaThreads", &threads)
	}
	if err != nil {
		return false, err
	}
	if len(threads) == 0 && profile == nil {
		var snippets []legacyIdeaFragment
		if err := doc.get("snippets", &snippets); err != nil {
			return false, err
		}
		for i := range snippets {
			f := &snippets[i]
			f.Body = f.Text
			if strings.TrimSpace(f.Body) == "" {
				f.Body = f.Title
			}
		}
		if len(snippets) != 0 {
			threads = []legacyIdeaThread{{ID: "idea-inbox", Kind: "inbox", Fragments: snippets}}
		}
	}
	imports := filepath.Join(root, ".then", "references", "imports")
	var imported []string
	if profile == nil {
		imported, err = legacyIdeaImports(imports)
		if err != nil {
			return false, err
		}
	}
	if len(threads) == 0 && len(imported) == 0 {
		return false, nil
	}
	threads = mergeLegacyInboxes(threads)
	layout, err := legacyIdeaLayoutFor(root, mode)
	if err != nil {
		return false, err
	}
	store := NewPostStore(root)
	key := "library"
	var work *PostWork
	if profile != nil {
		key = "profile"
	} else if !isLibraryRoot(root) {
		work = &PostWork{Name: filepath.Base(root)}
		if err := doc.get("workId", &work.ID); err != nil {
			return false, err
		}
		if work.ID == "" && hasInboxPost(threads) {
			work.ID = "w-" + HashText(strings.ToLower(filepath.Clean(root)))[:16]
			doc.set("workId", work.ID)
		}
		key = work.ID
	}
	backups := filepath.Join(root, ".then", "backups")
	if err := os.MkdirAll(backups, 0o755); err != nil {
		return false, err
	}
	backup, err := os.MkdirTemp(backups, "idea-")
	if err != nil {
		return false, err
	}
	if err = os.WriteFile(filepath.Join(backup, "project.json"), doc.data, 0o644); err != nil {
		return false, err
	}
	if profile != nil {
		if err := os.WriteFile(filepath.Join(backup, "profile.json"), profile, 0o644); err != nil {
			return false, err
		}
	}
	backupRel, _ := filepath.Rel(root, backup)
	record := ideaMigrationRecord{BackupPath: filepath.ToSlash(backupRel), MigratedAt: now.UnixMilli()}
	var created []string
	var rollback []func() error
	defer func() {
		if !changed {
			for i := len(rollback) - 1; i >= 0; i-- {
				err = errors.Join(err, rollback[i]())
			}
			for i := len(created) - 1; i >= 0; i-- {
				err = errors.Join(err, os.Remove(created[i]))
			}
		}
	}()
	var dir string
	noteDir := func() (string, error) {
		if dir != "" {
			return dir, nil
		}
		var folder string
		if err := doc.get("materialsFolder", &folder); err != nil {
			return "", err
		}
		dir, err = ideaNoteDir(root, folder)
		if err == nil && work != nil && filepath.Base(dir) != folder {
			created = append(created, dir)
			doc.set("materialsFolder", filepath.Base(dir))
		}
		return dir, err
	}
	pathMap := map[string]string{}
	if len(imported) != 0 {
		folder, err := noteDir()
		if err != nil {
			return false, err
		}
		if err := migrateIdeaReferences(root, folder, imports, backup, imported, &record, pathMap, &created, &rollback); err != nil {
			return false, err
		}
	}
	if profile == nil {
		if err := rewriteIdeaFiles(root, backup, pathMap, &rollback); err != nil {
			return false, err
		}
		var plot struct{ NotePath string }
		if err := doc.get("plotMigration", &plot); err != nil {
			return false, err
		}
		if local, err := filepath.Localize(plot.NotePath); len(pathMap) != 0 && err == nil {
			before, file, err := ReadContents(filepath.Join(root, local))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
			if after := rewriteIdeaLinks(before, pathMap); after != before {
				if err := saveIdeaRewrite(file, before, after, filepath.Join(backup, "plot-note", filepath.Base(local)), &rollback); err != nil {
					return false, err
				}
			}
		}
	}
	var lines []string
	originalPostCount := 0
	var postFile File
	var posted map[string]Post
	used := map[string]bool{}
	var stars map[string]int64
	if err := doc.get("noteStars", &stars); err != nil {
		return false, err
	}
	for _, thread := range threads {
		if thread.Kind == "inbox" {
			thread.ID = "idea-inbox"
		}
		fragments := make(map[string]legacyIdeaFragment, len(thread.Fragments))
		for i, f := range thread.Fragments {
			if f.ID == "" {
				f.ID = fmt.Sprintf("%s:%d", thread.ID, i+1)
				thread.Fragments[i].ID = f.ID
			}
			fragments[f.ID] = f
		}
		items := legacyIdeaItems(thread, layout[thread.ID])
		var paragraphs, ids []string
		for _, item := range items {
			if item.SourceType == "reference" {
				if thread.Kind != "inbox" {
					path := item.SourcePath
					if next := pathMap[ideaPathKey(path)]; next != "" {
						path = next
					}
					paragraphs = append(paragraphs, "@[["+path+"]]")
				}
				continue
			}
			f, ok := fragments[item.FragmentID]
			if !ok {
				continue
			}
			if thread.Kind != "inbox" {
				ids = append(ids, f.ID)
				if strings.TrimSpace(f.Body) != "" {
					paragraphs = append(paragraphs, f.Body)
				}
				continue
			}
			if strings.TrimSpace(f.Body) == "" {
				continue
			}
			if posted == nil {
				lines, postFile, err = readPosts(store.file)
				if err != nil {
					return false, err
				}
				_, posted = latestPosts(lines)
				originalPostCount = len(lines)
			}
			id := f.ID
			for n := 2; used[id]; n++ {
				id = fmt.Sprintf("%s#%d", f.ID, n)
			}
			used[id] = true
			postID := "p-idea-" + HashText(key + "|" + id)[:16]
			record.Posts++
			record.Fragments = append(record.Fragments, map[string]string{"id": id, "post": postID})
			if posted[postID].ID != "" {
				continue
			}
			at := now
			if f.CreatedAt != nil {
				at = time.UnixMilli(*f.CreatedAt).In(now.Location())
			}
			post := Post{Version: 1, ID: postID, At: at.Format(time.RFC3339), Body: f.Body, Work: work, Filed: f.Used}
			if f.UpdatedAt != nil {
				edited := time.UnixMilli(*f.UpdatedAt).In(now.Location())
				if edited.After(at) && edited.Format(time.RFC3339) != post.At {
					post.Edited = edited.Format(time.RFC3339)
				}
			}
			raw, err := json.Marshal(post)
			if err != nil {
				return false, err
			}
			line := string(raw)
			if len(f.OriginRef) != 0 && string(f.OriginRef) != "null" {
				line, err = patchPost(line, map[string]any{"origin": f.OriginRef})
				if err != nil {
					return false, err
				}
			}
			lines = append(lines, line)
		}
		if thread.Kind == "inbox" {
			continue
		}
		dir, err := noteDir()
		if err != nil {
			return false, err
		}
		title := strings.TrimSpace(thread.Title)
		if title == "" {
			title = "スレッド"
		}
		body := "# " + title + "\n"
		if len(paragraphs) != 0 {
			body += "\n" + strings.Join(paragraphs, "\n\n") + "\n"
		}
		path, wrote, err := writeIdeaNote(dir, title, body)
		if wrote {
			rollback = append(rollback, func() error {
				data, err := os.ReadFile(path)
				if err != nil || string(data) != body {
					return errors.Join(err, ErrFileChanged)
				}
				return os.Remove(path)
			})
		}
		if err != nil {
			return false, err
		}
		relative, _ := filepath.Rel(root, path)
		note := filepath.ToSlash(relative)
		threadID := thread.ID
		if threadID == "idea-sample-scene" || threadID == "idea-sample-foreshadow" {
			threadID += ":rescued"
		}
		record.Notes = append(record.Notes, map[string]string{"threadId": threadID, "path": note})
		for _, id := range ids {
			record.Fragments = append(record.Fragments, map[string]string{"id": id, "note": note})
		}
		if thread.Starred {
			if stars == nil {
				stars = map[string]int64{}
			}
			if _, exists := stars[note]; !exists {
				stars[note] = now.UnixMilli()
			}
		}
	}
	if len(lines) != originalPostCount {
		if err := store.write(postFile, lines); err != nil {
			return false, err
		}
		rollback = append(rollback, func() error {
			current, file, err := readPosts(store.file)
			if err != nil || !slices.Equal(current, lines) {
				return errors.Join(err, ErrPostChanged)
			}
			if postFile.Path == "" {
				return os.Remove(store.file)
			}
			return store.write(file, lines[:originalPostCount])
		})
	}
	latest, err := readProjectDoc(root)
	if err != nil || !bytes.Equal(latest.data, doc.data) {
		return false, errors.Join(err, errors.New("旧 Idea の設定がほかで変更されました"))
	}
	if stars != nil {
		doc.set("noteStars", stars)
	}
	if profile == nil {
		doc.set("ideaThreads", []legacyIdeaThread{})
		doc.set("snippets", []legacyIdeaFragment{})
		doc.set(markerKey, record)
	} else {
		doc.set(markerKey, map[string]any{"sourceHash": HashText(string(profile)), "record": record})
	}
	if err := doc.save(); err != nil {
		return false, err
	}
	return true, nil
}

func hasInboxPost(threads []legacyIdeaThread) bool {
	for _, thread := range threads {
		if thread.Kind == "inbox" {
			for _, f := range thread.Fragments {
				if strings.TrimSpace(f.Body) != "" {
					return true
				}
			}
		}
	}
	return false
}

func mergeLegacyInboxes(threads []legacyIdeaThread) []legacyIdeaThread {
	inbox := legacyIdeaThread{ID: "idea-inbox", Kind: "inbox"}
	merged := []legacyIdeaThread{inbox}
	for _, thread := range threads {
		if thread.Kind == "inbox" {
			merged[0].Fragments = append(merged[0].Fragments, thread.Fragments...)
		} else {
			merged = append(merged, thread)
		}
	}
	return merged
}

func ideaNoteDir(root, folder string) (string, error) {
	if isLibraryRoot(root) {
		return root, nil
	}
	if filepath.IsLocal(folder) && filepath.Base(folder) == folder && !strings.HasPrefix(folder, ".") {
		dir := filepath.Join(root, folder)
		if info, err := os.Lstat(dir); err == nil && info.IsDir() {
			return dir, nil
		}
	}
	for i := 1; ; i++ {
		name := "素材"
		if i > 1 {
			name += fmt.Sprintf("-%d", i)
		}
		dir := filepath.Join(root, name)
		err := os.Mkdir(dir, 0o755)
		if !errors.Is(err, fs.ErrExist) {
			return dir, err
		}
	}
}
