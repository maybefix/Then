package document

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type LinkPlace struct {
	Kind, Key string
}

type Link struct {
	Target                     string
	Path                       bool
	From, To, FullFrom, FullTo int
	Place                      LinkPlace
}

func linkSpace(r rune) bool {
	return r == '\uFEFF' || r != '\u0085' && unicode.IsSpace(r)
}

func trimLink(s string) string { return strings.TrimFunc(s, linkSpace) }

func IsLinkComment(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(line, " \t　"), "//")
}

// LinksInLine reads the two kinds of Then link. Offsets refer to the original bytes.
func LinksInLine(line string, names bool) []Link {
	var links []Link
	for start := 0; start < len(line); {
		at := strings.Index(line[start:], "[[")
		if at < 0 {
			break
		}
		open := start + at
		from := open + 2
		closeAt := strings.Index(line[from:], "]]")
		start = from
		if closeAt < 0 {
			break
		}
		to := from + closeAt
		inner := line[from:to]
		if strings.Contains(inner, "[[") {
			continue
		}
		start = to + 2
		fullFrom := open
		isPath := open > 0 && line[open-1] == '@'
		if isPath {
			fullFrom--
		} else {
			if !names {
				continue
			}
			if cut := strings.IndexAny(inner, "|#"); cut >= 0 {
				inner, to = inner[:cut], from+cut
			}
		}
		if trimLink(inner) != "" {
			links = append(links, Link{Target: inner, Path: isPath, From: from, To: to, FullFrom: fullFrom, FullTo: start})
		}
	}
	return links
}

func MaterialLink(text string) (Link, bool) {
	left := strings.TrimLeftFunc(text, linkSpace)
	trimmed := strings.TrimRightFunc(left, linkSpace)
	if strings.ContainsAny(trimmed, "\r\n") {
		return Link{}, false
	}
	links := LinksInLine(trimmed, true)
	if len(links) != 1 || links[0].Path || links[0].FullFrom != 0 || links[0].FullTo != len(trimmed) {
		return Link{}, false
	}
	link := links[0]
	start := len(text) - len(left)
	link.From, link.To = link.From+start, link.To+start
	link.FullFrom, link.FullTo = link.FullFrom+start, link.FullTo+start
	return link, true
}

func CanWriteNameLink(name string) bool {
	link, ok := MaterialLink("[[" + name + "]]")
	return ok && link.Target == name
}

var linkPropertyKey = regexp.MustCompile(`^(?:"([^"]+)"|'([^']+)'|([^\s#\-"'][^:]*?))\s*:(?:\s|$)`)

func scanFileLinks(markdown string, note bool) []Link {
	if !strings.Contains(markdown, "[[") {
		return nil
	}
	text := strings.TrimPrefix(markdown, utf8BOM)
	prefix := len(markdown) - len(text)
	_, _, header := parseFrontMatter(text)
	var links []Link
	key, offset := "", 0
	for offset < len(text) {
		line := text[offset:]
		next := len(text)
		if end := strings.IndexAny(line, "\r\n"); end >= 0 {
			next = offset + end + 1
			if line[end] == '\r' && next < len(text) && text[next] == '\n' {
				next++
			}
			line = line[:end]
		}
		place := LinkPlace{Kind: "body"}
		switch {
		case offset < len(header):
			if strings.HasPrefix(line, "---") {
				key = ""
			} else if match := linkPropertyKey.FindStringSubmatch(line); match != nil {
				key = trimLink(match[1] + match[2] + match[3])
			}
			place = LinkPlace{Kind: "property", Key: key}
		case IsLinkComment(line):
			place.Kind = "comment"
		}
		for _, link := range LinksInLine(line, note || place.Kind != "body") {
			link.Place = place
			link.From += offset + prefix
			link.To += offset + prefix
			link.FullFrom += offset + prefix
			link.FullTo += offset + prefix
			links = append(links, link)
		}
		offset = next
	}
	return links
}

type LinkFile struct {
	Path, Relative, Name string
	Note, Text           bool
}

type linkRecord struct {
	note, disk bool
	time       time.Time
	size       int64
	links      []Link
	prepared   string
	mentions   map[string]int
}

func newLinkRecord(markdown string, note bool, names []mentionName) linkRecord {
	record := linkRecord{note: note, links: scanFileLinks(markdown, note)}
	if !note {
		record.prepared = prepareMentionText(markdown)
		record.mentions = countMentions(record.prepared, names)
	}
	return record
}

type LinkNote struct{ Name, Path string }

// LinkIndex is a per-work snapshot. It can reuse unchanged disk records from
// the previous snapshot and is immutable once returned to the UI.
type LinkIndex struct {
	root      string
	files     map[string]LinkFile
	order     []string
	paths     map[string]string
	names     map[string][]string
	records   map[string]linkRecord
	noteNames []LinkNote
	mentions  []mentionName
}

var linkSlashes = regexp.MustCompile(`[\\/]+`)

func linkKey(path string) string {
	return strings.ToLower(strings.TrimRight(linkSlashes.ReplaceAllString(path, "/"), "/"))
}

func linkStem(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".txt", ".md":
		return name[:len(name)-len(path.Ext(name))]
	}
	return name
}

// ReadLinkIndex follows the work's directory boundary and checks timestamps
// and sizes before reading files. Open text is used only on a tree/focus refresh.
func ReadLinkIndex(root string, previous *LinkIndex, open map[string]string) (*LinkIndex, error) {
	config, err := readProjectConfig(root)
	if err != nil {
		return nil, err
	}
	index := &LinkIndex{
		root: root, files: make(map[string]LinkFile), paths: make(map[string]string),
		names: make(map[string][]string), records: make(map[string]linkRecord),
	}
	library := isLibraryRoot(root)
	textFiles := make(map[string]fs.DirEntry)
	var names []string
	err = filepath.WalkDir(root, func(filename string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if filename == root {
				return walkErr
			}
			return nil
		}
		if filename == root {
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".then" || entry.Name() == ".brew" || library && isProjectRoot(filename) {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(filename))
		if len(ext) == len(entry.Name()) {
			return nil
		}
		text := false
		switch ext {
		case ".txt", ".md":
			text = true
		case ".png", ".jpg", ".jpeg", ".webp", ".pdf":
		default:
			return nil
		}
		relative, err := filepath.Rel(root, filename)
		if err != nil {
			return nil
		}
		relative = filepath.ToSlash(relative)
		first, subfolder, _ := strings.Cut(relative, "/")
		note := text && subfolder != "" && strings.EqualFold(first, config.MaterialsFolder)
		index.files[filename] = LinkFile{filename, relative, linkStem(entry.Name()), note, text}
		index.order = append(index.order, filename)
		if text {
			textFiles[filename] = entry
		}
		if note {
			names = append(names, index.files[filename].Name)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(index.order)
	index.mentions = mentionNames(names)
	sameNames := previous != nil && slices.Equal(index.mentions, previous.mentions)
	for _, key := range index.order {
		relative := linkKey(index.files[key].Relative)
		index.paths[relative] = key
		index.addNameSuffixes(relative, key)
		if stem := linkStem(relative); stem != relative {
			index.addNameSuffixes(stem, key)
		}
		if entry := textFiles[key]; entry != nil {
			index.readLinks(key, index.files[key].Note, entry, previous, sameNames, open)
		}
	}
	for _, key := range index.order {
		if file := index.files[key]; file.Note {
			if name := index.ShortestName(file.Path); name != "" {
				index.noteNames = append(index.noteNames, LinkNote{name, file.Path})
			}
		}
	}
	order := collate.New(language.Japanese)
	slices.SortStableFunc(index.noteNames, func(a, b LinkNote) int { return order.CompareString(a.Name, b.Name) })
	return index, nil
}

func (i *LinkIndex) readLinks(filename string, note bool, entry fs.DirEntry, previous *LinkIndex, sameNames bool, open map[string]string) {
	if text, ok := open[filename]; ok {
		i.records[filename] = newLinkRecord(text, note, i.mentions)
		return
	}
	info, err := entry.Info()
	if err != nil {
		return
	}
	if previous != nil && previous.root == i.root {
		if old := previous.records[filename]; old.disk && old.note == note && old.time.Equal(info.ModTime()) && old.size == info.Size() {
			if !note && !sameNames {
				old.mentions = countMentions(old.prepared, i.mentions)
			}
			i.records[filename] = old
			return
		}
	}
	if raw, err := os.ReadFile(filename); err == nil && utf8.Valid(raw) {
		record := newLinkRecord(string(raw), note, i.mentions)
		record.disk, record.time, record.size = true, info.ModTime(), info.Size()
		i.records[filename] = record
	}
}

func (i *LinkIndex) addNameSuffixes(name, key string) {
	for {
		matches := i.names[name]
		if len(matches) == 0 || matches[len(matches)-1] != key {
			i.names[name] = append(matches, key)
		}
		_, next, more := strings.Cut(name, "/")
		if !more {
			return
		}
		name = next
	}
}

func (i *LinkIndex) File(filename string) (LinkFile, bool) {
	if i == nil {
		return LinkFile{}, false
	}
	if file, ok := i.files[filename]; ok {
		return file, true
	}
	relative, err := filepath.Rel(i.root, filename)
	if err != nil {
		return LinkFile{}, false
	}
	file, ok := i.files[i.paths[linkKey(filepath.ToSlash(relative))]]
	return file, ok
}

func (i *LinkIndex) candidates(link Link) []string {
	if i == nil {
		return nil
	}
	target := linkKey(trimLink(link.Target))
	if link.Path {
		if key, ok := i.paths[strings.TrimPrefix(target, "./")]; ok {
			return []string{key}
		}
		return nil
	}
	return i.names[target]
}

func (i *LinkIndex) Candidates(link Link) []LinkFile {
	var files []LinkFile
	for _, key := range i.candidates(link) {
		files = append(files, i.files[key])
	}
	return files
}

func (i *LinkIndex) CandidateCount(link Link) int { return len(i.candidates(link)) }

func (i *LinkIndex) ShortestName(filename string) string {
	file, ok := i.File(filename)
	if !ok {
		return ""
	}
	parts := strings.Split(linkStem(file.Relative), "/")
	for start := len(parts) - 1; start >= 0; start-- {
		name := strings.Join(parts[start:], "/")
		if found := i.candidates(Link{Target: name}); len(found) == 1 && found[0] == file.Path {
			return name
		}
	}
	return ""
}

func (i *LinkIndex) NoteNames() []LinkNote {
	if i == nil {
		return nil
	}
	return i.noteNames
}

func FilterLinkNotes(notes []LinkNote, query string) []LinkNote {
	query = strings.ToLower(trimLink(query))
	if query == "" {
		return notes
	}
	var found []LinkNote
	for _, note := range notes {
		name := strings.ToLower(note.Name)
		if strings.HasPrefix(name, query) || strings.HasPrefix(path.Base(name), query) {
			found = append(found, note)
		}
	}
	return found
}

type LinkPlaceCount struct {
	Place LinkPlace
	Count int
}

type Backlink struct {
	File              LinkFile
	Places            []LinkPlaceCount
	Undecided         []string
	UndecidedMentions int
	MentionName       string
}

func (b *Backlink) addPlace(place LinkPlace, count int) {
	at := slices.IndexFunc(b.Places, func(item LinkPlaceCount) bool { return item.Place == place })
	if at < 0 {
		b.Places = append(b.Places, LinkPlaceCount{place, count})
	} else {
		b.Places[at].Count += count
	}
}

// Backlinks builds the rows for Connections. For a note, a manuscript's
// plain mentions share its row with explicit links.
func (i *LinkIndex) Backlinks(filename string) []Backlink {
	targetFile, ok := i.File(filename)
	if !ok {
		return nil
	}
	target := targetFile.Path
	var mentionDestinations []string
	if targetFile.Note && canMention(targetFile.Name) {
		candidates := i.candidates(Link{Target: targetFile.Name})
		if slices.Contains(candidates, target) {
			mentionDestinations = candidates
		}
	}
	nameKey := mentionKey(targetFile.Name)
	var result []Backlink
	for _, key := range i.order {
		if key == target {
			continue
		}
		from := Backlink{File: i.files[key]}
		record := i.records[key]
		for _, link := range record.links {
			candidates := i.candidates(link)
			if !slices.Contains(candidates, target) {
				continue
			}
			if len(candidates) > 1 {
				if !slices.Contains(from.Undecided, link.Target) {
					from.Undecided = append(from.Undecided, link.Target)
				}
				continue
			}
			from.addPlace(link.Place, 1)
		}
		if count := record.mentions[nameKey]; count > 0 && len(mentionDestinations) > 0 {
			if len(mentionDestinations) == 1 {
				from.addPlace(LinkPlace{Kind: "body"}, count)
			} else {
				from.UndecidedMentions, from.MentionName = count, targetFile.Name
			}
		}
		if len(from.Places) > 0 || len(from.Undecided) > 0 || from.UndecidedMentions > 0 {
			result = append(result, from)
		}
	}
	order := collate.New(language.Japanese, collate.Numeric)
	slices.SortStableFunc(result, func(a, b Backlink) int {
		if (len(a.Places) == 0) != (len(b.Places) == 0) {
			if len(a.Places) == 0 {
				return 1
			}
			return -1
		}
		return order.CompareString(a.File.Relative, b.File.Relative)
	})
	return result
}
