package document

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type PostWork struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PostNote struct {
	Work string `json:"work"`
	Path string `json:"path"`
}

type Post struct {
	Version int       `json:"v"`
	ID      string    `json:"id"`
	At      string    `json:"at"`
	Work    *PostWork `json:"work,omitempty"`
	ReplyTo string    `json:"replyTo,omitempty"`
	Body    string    `json:"body"`
	Edited  string    `json:"edited,omitempty"`
	Filed   bool      `json:"filed,omitempty"`
	Note    *PostNote `json:"note,omitempty"`
	Hash    string    `json:"-"`
	index   int
}

type PostStore struct {
	scope, root, file string
}

var postWrites sync.Mutex
var ErrPostChanged = errors.New("投稿がほかで変更されました")

func NewPostStore(scope string) PostStore {
	root := libraryRootFor(scope)
	if root == "" {
		root = scope
	}
	return PostStore{scope, root, filepath.Join(root, ".then", "posts.jsonl")}
}

func readPosts(path string) ([]string, File, error) {
	raw, file, err := ReadContents(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, File{}, nil
	}
	if err != nil {
		return nil, File{}, err
	}
	if raw == "" {
		return nil, file, nil
	}
	return strings.Split(strings.TrimSuffix(raw, "\n"), "\n"), file, nil
}

func parsePost(line string) Post {
	var post Post
	if json.Unmarshal([]byte(line), &post) != nil || post.Version != 1 {
		return Post{}
	}
	post.Hash = HashText(strings.TrimRight(line, "\r"))
	return post
}

func latestPosts(lines []string) ([]Post, map[string]Post) {
	byID := make(map[string]Post)
	for i, line := range lines {
		if post := parsePost(line); post.ID != "" {
			post.index = i
			byID[post.ID] = post
		}
	}
	posts := make([]Post, 0, len(byID))
	for _, post := range byID {
		posts = append(posts, post)
	}
	slices.SortFunc(posts, func(a, b Post) int { return cmp.Compare(a.index, b.index) })
	return posts, byID
}

func (s PostStore) write(file File, lines []string) error {
	raw := ""
	if len(lines) != 0 {
		raw = strings.Join(lines, "\n") + "\n"
	}
	if file.Path != "" {
		return file.SaveContents(raw)
	}
	if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(s.file), ".posts-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.WriteString(raw)
	if err := errors.Join(err, temp.Close()); err != nil {
		return err
	}
	return os.Link(temp.Name(), s.file)
}

func (s PostStore) Load() ([]Post, PostWork, error) {
	postWrites.Lock()
	defer postWrites.Unlock()
	lines, file, err := readPosts(s.file)
	if err != nil {
		return nil, PostWork{}, err
	}
	if s.root != s.scope {
		own := filepath.Join(s.scope, ".then", "posts.jsonl")
		previous, ownFile, err := readPosts(own)
		if err != nil {
			return nil, PostWork{}, err
		}
		if ownFile.Path != "" {
			_, known := latestPosts(lines)
			posts, _ := latestPosts(previous)
			originalLen := len(lines)
			for _, post := range posts {
				if known[post.ID].ID == "" {
					lines = append(lines, strings.TrimRight(previous[post.index], "\r"))
				}
			}
			if len(lines) != originalLen {
				if err := s.write(file, lines); err != nil {
					return nil, PostWork{}, err
				}
			}
			_, disk, err := readPosts(own)
			if err != nil || disk.Hash() != ownFile.Hash() {
				return nil, PostWork{}, ErrPostChanged
			}
			backup := filepath.Join(filepath.Dir(own), "posts.imported-"+strconv.FormatInt(time.Now().UnixMilli(), 10)+".jsonl")
			if err := os.Rename(own, backup); err != nil {
				return nil, PostWork{}, err
			}
		}
	}
	work, err := readPostWork(s.scope, false)
	posts, _ := latestPosts(lines)
	return posts, work, err
}

func postRandom(bytes int) string {
	value := make([]byte, bytes)
	_, _ = rand.Read(value)
	return hex.EncodeToString(value)
}

func readPostWork(scope string, create bool) (PostWork, error) {
	if isLibraryRoot(scope) {
		return PostWork{}, nil
	}
	work := PostWork{Name: filepath.Base(scope)}
	doc, err := readProjectDoc(scope)
	if err != nil {
		return work, err
	}
	if err := doc.get("workId", &work.ID); err != nil {
		return work, err
	}
	if create && strings.TrimSpace(work.ID) == "" {
		work.ID = "w-" + postRandom(8)
		doc.set("workId", work.ID)
		err = doc.save()
	}
	return work, err
}

func (s PostStore) change(edit func([]string, map[string]Post) ([]string, error)) error {
	postWrites.Lock()
	defer postWrites.Unlock()
	lines, file, err := readPosts(s.file)
	if err != nil {
		return err
	}
	_, posts := latestPosts(lines)
	changed, err := edit(lines, posts)
	if err != nil {
		return err
	}
	return s.write(file, changed)
}

func (s PostStore) Add(body, reply string, now time.Time) error {
	_, err := s.Create(body, reply, now)
	return err
}

func (s PostStore) Create(body, reply string, now time.Time) (Post, error) {
	posts, err := s.createPosts([]string{body}, reply, now)
	if err != nil {
		return Post{}, err
	}
	return posts[0], nil
}

func (s PostStore) CreateMany(bodies []string, now time.Time) ([]Post, error) {
	return s.createPosts(bodies, "", now)
}

func (s PostStore) createPosts(bodies []string, reply string, now time.Time) ([]Post, error) {
	created := make([]Post, 0, len(bodies))
	for _, body := range bodies {
		body = strings.TrimSpace(body)
		if body == "" {
			return nil, errors.New("投稿が空です")
		}
		created = append(created, Post{Version: 1, ID: "p-" + strconv.FormatInt(now.UnixMilli(), 36) + "-" + postRandom(3),
			At: now.Format(time.RFC3339), ReplyTo: reply, Body: body})
	}
	err := s.change(func(lines []string, posts map[string]Post) ([]string, error) {
		if reply != "" && posts[reply].ID == "" {
			return nil, ErrPostChanged
		}
		work, err := readPostWork(s.scope, true)
		if err != nil {
			return nil, err
		}
		for i := range created {
			post := &created[i]
			if work.Name != "" {
				post.Work = &work
			}
			raw, err := json.Marshal(post)
			if err != nil {
				return nil, err
			}
			post.Hash = HashText(string(raw))
			lines = append(lines, string(raw))
		}
		return lines, nil
	})
	return created, err
}

func patchPost(line string, fields map[string]any) (string, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &obj); err != nil {
		return "", err
	}
	for key, field := range fields {
		if field == nil {
			delete(obj, key)
			continue
		}
		value, err := json.Marshal(field)
		if err != nil {
			return "", err
		}
		obj[key] = value
	}
	result, err := json.Marshal(obj)
	return string(result), err
}

func (s PostStore) changePost(id, hash string, fields map[string]any) error {
	return s.change(func(lines []string, posts map[string]Post) ([]string, error) {
		post := posts[id]
		if post.ID == "" || hash != "" && post.Hash != hash {
			return nil, ErrPostChanged
		}
		updated, err := patchPost(lines[post.index], fields)
		lines[post.index] = updated
		return lines, err
	})
}

func (s PostStore) Edit(post Post, body string, now time.Time) error {
	body = strings.TrimSpace(body)
	if body == "" {
		return errors.New("投稿が空です")
	}
	return s.changePost(post.ID, post.Hash, map[string]any{"body": body, "edited": now.Format(time.RFC3339)})
}

func (s PostStore) SetFiled(post Post, filed bool) error {
	fields := map[string]any{"filed": nil}
	if filed {
		fields["filed"] = true
	}
	return s.changePost(post.ID, "", fields)
}

func (s PostStore) Delete(post Post) (func() error, error) {
	var removed string
	var index int
	err := s.change(func(lines []string, posts map[string]Post) ([]string, error) {
		current := posts[post.ID]
		if current.ID == "" || current.Hash != post.Hash {
			return nil, ErrPostChanged
		}
		index = current.index
		removed = lines[index]
		return append(lines[:index], lines[index+1:]...), nil
	})
	return func() error {
		return s.change(func(lines []string, posts map[string]Post) ([]string, error) {
			if posts[post.ID].ID != "" {
				return nil, ErrPostChanged
			}
			at := min(index, len(lines))
			lines = append(lines, "")
			copy(lines[at+1:], lines[at:])
			lines[at] = removed
			return lines, nil
		})
	}, err
}

// DeleteMany removes a batch of untouched posts together and returns a
// matching restoration operation for Canvas redo.
func (s PostStore) DeleteMany(batch []Post) (func() error, error) {
	type lineAt struct {
		index int
		line  string
	}
	var removed []lineAt
	err := s.change(func(lines []string, posts map[string]Post) ([]string, error) {
		ids := make(map[string]bool, len(batch))
		for _, expected := range batch {
			found := posts[expected.ID]
			if found.ID == "" || found.Hash != expected.Hash || ids[found.ID] {
				return nil, ErrPostChanged
			}
			ids[found.ID] = true
			removed = append(removed, lineAt{found.index, lines[found.index]})
		}
		for _, post := range posts {
			if ids[post.ReplyTo] && !ids[post.ID] {
				return nil, ErrPostChanged
			}
		}
		slices.SortFunc(removed, func(a, b lineAt) int { return cmp.Compare(a.index, b.index) })
		for i := len(removed) - 1; i >= 0; i-- {
			index := removed[i].index
			lines = slices.Delete(lines, index, index+1)
		}
		return lines, nil
	})
	if err != nil {
		return nil, err
	}
	return func() error {
		return s.change(func(lines []string, posts map[string]Post) ([]string, error) {
			for _, post := range batch {
				if posts[post.ID].ID != "" {
					return nil, ErrPostChanged
				}
			}
			for _, entry := range removed {
				lines = slices.Insert(lines, min(entry.index, len(lines)), entry.line)
			}
			return lines, nil
		})
	}, nil
}

func (s PostStore) ResolveNote(note PostNote) (string, string) {
	roots := []string{s.scope}
	if isLibraryRoot(s.root) {
		roots, _ = LibraryProjectPaths(s.root)
	}
	for _, root := range roots {
		work, err := readPostWork(root, false)
		if err != nil || work.ID == "" || work.ID != note.Work {
			continue
		}
		relative, err := filepath.Localize(note.Path)
		if err != nil {
			break
		}
		path := filepath.Join(root, relative)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return root, path
		}
	}
	return "", ""
}

func (s PostStore) MakeNote(posts []Post, name, body string) (string, func(bool, string) error, error) {
	if len(posts) == 0 || isLibraryRoot(s.scope) {
		return "", nil, errors.New("作品を開いてください")
	}
	name = strings.TrimSpace(name)
	if strings.EqualFold(filepath.Ext(name), ".md") {
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	name, err := checkEntryName(name, "ノート名")
	if err != nil || strings.HasPrefix(name, ".") {
		return "", nil, errors.New("ノート名を確認してください")
	}
	var path string
	var note PostNote
	var createdFolder string
	err = s.change(func(lines []string, current map[string]Post) ([]string, error) {
		for _, expected := range posts {
			if post := current[expected.ID]; post.Hash != expected.Hash || post.Note != nil {
				return nil, ErrPostChanged
			}
		}
		work, err := readPostWork(s.scope, true)
		if err != nil {
			return nil, err
		}
		doc, err := readProjectDoc(s.scope)
		if err != nil {
			return nil, err
		}
		var folder string
		if err := doc.get("materialsFolder", &folder); err != nil {
			return nil, err
		}
		if folder == "" {
			for i := 1; ; i++ {
				folder = "素材"
				if i > 1 {
					folder += "-" + strconv.Itoa(i)
				}
				newDir := filepath.Join(s.scope, folder)
				err = os.Mkdir(newDir, 0o755)
				if errors.Is(err, os.ErrExist) {
					continue
				}
				if err != nil {
					return nil, err
				}
				createdFolder = newDir
				doc.set("materialsFolder", folder)
				if err := doc.save(); err != nil {
					return nil, err
				}
				break
			}
		}
		if !filepath.IsLocal(folder) || filepath.Base(folder) != folder {
			return nil, errors.New("素材フォルダーの指定が無効です")
		}
		dir := filepath.Join(s.scope, folder)
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return nil, errors.New("素材フォルダーを開けませんでした")
		}
		for i := 1; ; i++ {
			filename := name
			if i > 1 {
				filename += "-" + strconv.Itoa(i)
			}
			filename += ".md"
			candidate := filepath.Join(dir, filename)
			f, err := os.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if errors.Is(err, os.ErrExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			path = candidate
			note = PostNote{work.ID, filepath.ToSlash(filepath.Join(folder, filename))}
			_, err = f.WriteString(body)
			if err := errors.Join(err, f.Close()); err != nil {
				return nil, err
			}
			break
		}
		for _, expected := range posts {
			post := current[expected.ID]
			updated, err := patchPost(lines[post.index], map[string]any{"note": note})
			if err != nil {
				return nil, err
			}
			lines[post.index] = updated
		}
		return lines, nil
	})
	if err != nil {
		if path != "" {
			err = errors.Join(err, os.Remove(path))
		}
		if createdFolder != "" && os.Remove(createdFolder) == nil {
			doc, readErr := readProjectDoc(s.scope)
			if readErr == nil {
				var folder string
				if doc.get("materialsFolder", &folder) == nil && folder == filepath.Base(createdFolder) {
					doc.set("materialsFolder", nil)
					readErr = doc.save()
				}
			}
			err = errors.Join(err, readErr)
		}
		return "", nil, err
	}
	return path, func(trash bool, appTrash string) error {
		if err := s.change(func(lines []string, current map[string]Post) ([]string, error) {
			for _, original := range posts {
				post := current[original.ID]
				if post.Note == nil || *post.Note != note {
					continue
				}
				updated, err := patchPost(lines[post.index], map[string]any{"note": nil})
				if err != nil {
					return nil, err
				}
				lines[post.index] = updated
			}
			return lines, nil
		}); err != nil {
			return err
		}
		if raw, _, err := ReadContents(path); trash && err == nil && raw == body {
			_, err = TrashEntry(s.scope, path, appTrash)
			return err
		}
		return nil
	}, nil
}

func (s PostStore) RetargetNotes(from, to string) error {
	if to == "" {
		return nil
	}
	work, err := readPostWork(s.scope, false)
	if err != nil || work.ID == "" {
		return err
	}
	if _, err = os.Stat(s.file); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return s.change(func(lines []string, current map[string]Post) ([]string, error) {
		for _, post := range current {
			if post.Note == nil || post.Note.Work != work.ID {
				continue
			}
			path, err := filepath.Localize(post.Note.Path)
			if err != nil {
				continue
			}
			relative, err := filepath.Rel(from, filepath.Join(s.scope, path))
			if err != nil || !filepath.IsLocal(relative) {
				continue
			}
			destination, err := filepath.Rel(s.scope, filepath.Join(to, relative))
			if err != nil || !filepath.IsLocal(destination) {
				continue
			}
			updated, err := patchPost(lines[post.index], map[string]any{"note": PostNote{work.ID, filepath.ToSlash(destination)}})
			if err != nil {
				return nil, err
			}
			lines[post.index] = updated
		}
		return lines, nil
	})
}
