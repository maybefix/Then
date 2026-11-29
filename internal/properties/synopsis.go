package properties

import (
	"errors"
	"regexp"
	"strings"
)

// SynopsisKind is the state of a manuscript's synopsis (corkboard/synopsis.ts).
type SynopsisKind uint8

const (
	SynopsisNone SynopsisKind = iota
	SynopsisText
	SynopsisReadOnly
	SynopsisError
)

// Synopsis is readSynopsisFromMetadata.
func Synopsis(metadata string) (SynopsisKind, string) {
	sheet := Read(metadata, nil)
	if len(sheet.Errors) > 0 {
		return SynopsisError, ""
	}
	row, ok := sheet.Find(SynopsisKey)
	if !ok {
		return SynopsisNone, ""
	}
	if row.ReadOnly == "" && row.Value.Kind != Items && row.Value.Kind != Bool {
		return SynopsisText, row.Value.Text
	}
	return SynopsisReadOnly, rawSynopsisText(row.Raw)
}

var synopsisLead = regexp.MustCompile(`^[^:]*:\s*[|>]?[-+]?\s*`)

func rawSynopsisText(raw string) string {
	var parts []string
	for _, line := range splitLines(synopsisLead.ReplaceAllString(raw, "")) {
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " ")
}

// WriteSynopsis is writeSynopsis on the front matter text: text becomes the
// synopsis, line breaks dropped. Without a synopsis key an empty text leaves
// the metadata as it is; with one, an empty text keeps an empty "synopsis:".
func WriteSynopsis(metadata, text string) (string, error) {
	value := strings.NewReplacer("\r\n", "", "\n", "").Replace(text)
	kind, current := Synopsis(metadata)
	switch kind {
	case SynopsisError:
		return metadata, errors.New("YAMLにエラーがあるため、概要を書き込めません")
	case SynopsisReadOnly:
		return metadata, errors.New("この概要はプロパティ欄のYAMLで編集してください")
	case SynopsisNone:
		if value == "" {
			return metadata, nil
		}
		return Add(metadata, SynopsisKey, Text, TextValue(value))
	}
	if current == value {
		return metadata, nil
	}
	v := TextValue(value)
	if value == "" {
		v = Value{}
	}
	return SetValue(metadata, SynopsisKey, Text, v, nil)
}

// History is PropertiesHistory (FM-22): per document, the front matter texts
// to go back to, apart from the body's undo.
type History[K comparable] struct {
	order []K
	byKey map[K]*history
}

type history struct{ undo, redo []string }

const historyLimit, documentLimit = 100, 50

func (h *History[K]) of(key K) *history {
	if h.byKey == nil {
		h.byKey = map[K]*history{}
	}
	if entry := h.byKey[key]; entry != nil {
		return entry
	}
	entry := &history{}
	h.byKey[key] = entry
	h.order = append(h.order, key)
	for len(h.order) > documentLimit {
		delete(h.byKey, h.order[0])
		h.order = h.order[1:]
	}
	return entry
}

// Record notes that the metadata changed from previous by an edit.
func (h *History[K]) Record(key K, previous string) {
	entry := h.of(key)
	if n := len(entry.undo); n == 0 || entry.undo[n-1] != previous {
		entry.undo = append(entry.undo, previous)
	}
	if len(entry.undo) > historyLimit {
		entry.undo = entry.undo[1:]
	}
	entry.redo = nil
}

func pop(list *[]string, current string) (string, bool) {
	for len(*list) > 0 {
		last := (*list)[len(*list)-1]
		*list = (*list)[:len(*list)-1]
		if last != current {
			return last, true
		}
	}
	return "", false
}

// Undo is the text to go back to.
func (h *History[K]) Undo(key K, current string) (string, bool) {
	entry := h.of(key)
	target, ok := pop(&entry.undo, current)
	if ok {
		entry.redo = append(entry.redo, current)
	}
	return target, ok
}

// Redo is the text to go forward to.
func (h *History[K]) Redo(key K, current string) (string, bool) {
	entry := h.of(key)
	target, ok := pop(&entry.redo, current)
	if ok {
		entry.undo = append(entry.undo, current)
	}
	return target, ok
}

// Forget drops a document's history (its tab closed).
func (h *History[K]) Forget(key K) {
	delete(h.byKey, key)
	for i, k := range h.order {
		if k == key {
			h.order = append(h.order[:i], h.order[i+1:]...)
			break
		}
	}
}
