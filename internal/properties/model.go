package properties

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Type is a property's input in the form.
type Type string

const (
	Text     Type = "text"
	List     Type = "list"
	Number   Type = "number"
	Checkbox Type = "checkbox"
	Date     Type = "date"
	DateTime Type = "datetime"
)

// Types is PROPERTY_TYPES in the form's menu order, with their names.
var Types = []struct {
	Type  Type
	Label string
}{{Text, "テキスト"}, {List, "リスト"}, {Number, "数値"}, {Checkbox, "チェックボックス"}, {Date, "日付"}, {DateTime, "日時"}}

// TypeLabel is the name the form shows for t.
func TypeLabel(t Type) string {
	for _, entry := range Types {
		if entry.Type == t {
			return entry.Label
		}
	}
	return string(t)
}

// KnownType reports whether name is one of the six types.
func KnownType(name string) bool {
	for _, entry := range Types {
		if string(entry.Type) == name {
			return true
		}
	}
	return false
}

// Settings is the saved type per property name (library.json propertyTypes).
type Settings map[string]Type

// Kind of a Value.
type Kind uint8

const (
	Null Kind = iota
	Scalar
	Bool
	Items
)

// Value is a typed value: null, a text (also numbers and dates), a boolean
// or a list of texts.
type Value struct {
	Kind Kind
	Text string
	Bool bool
	List []string
}

func TextValue(s string) Value   { return Value{Kind: Scalar, Text: s} }
func BoolValue(b bool) Value     { return Value{Kind: Bool, Bool: b} }
func ListValue(l []string) Value { return Value{Kind: Items, List: l} }
func (v Value) IsNull() bool     { return v.Kind == Null }
func (v Value) empty() bool      { return v.Kind == Null || v.Kind == Scalar && v.Text == "" }
func (v Value) String() string {
	switch v.Kind {
	case Bool:
		return strconv.FormatBool(v.Bool)
	case Items:
		return strings.Join(v.List, ",")
	}
	return v.Text
}

// ReadOnly says why a row is shown read-only.
type ReadOnly string

const (
	Structure    ReadOnly = "structure"
	Comment      ReadOnly = "comment"
	TypeMismatch ReadOnly = "type-mismatch"
)

// Row is one top-level property.
type Row struct {
	Key       string
	Type      Type
	Value     Value
	ReadOnly  ReadOnly
	Raw       string
	StartLine int
	LineCount int
}

// Sheet is readProperties' result; Errors makes the form read-only.
type Sheet struct {
	Rows   []Row
	Errors []Issue
}

var (
	datePattern     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	dateTimePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[T ]\d{2}:\d{2}(?::\d{2})?$`)
	decimalPattern  = regexp.MustCompile(`^-?\d+(?:\.\d+)?$`)
	indentedLine    = regexp.MustCompile(`^\s+\S`)
)

func newlineOf(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

type segment struct{ start, end int }

func segments(lines []string) []segment {
	var out []segment
	for i := 0; i < len(lines); {
		if !topLevelKey.MatchString(lines[i]) {
			i++
			continue
		}
		end := i + 1
		for look := end; look < len(lines); look++ {
			if indentedLine.MatchString(lines[look]) {
				end = look + 1
			} else if strings.TrimSpace(lines[look]) != "" {
				break
			}
		}
		out = append(out, segment{i, end})
		i = end
	}
	return out
}

func hasComment(nodes ...*yaml.Node) bool {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.HeadComment != "" || n.LineComment != "" || n.FootComment != "" || hasComment(n.Content...) {
			return true
		}
	}
	return false
}

func tagged(n *yaml.Node) bool { return n.Anchor != "" || n.Style&yaml.TaggedStyle != 0 }

func block(n *yaml.Node) bool { return n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 }

func quoted(n *yaml.Node) bool { return n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 }

// jsNumber is String(n) in JavaScript for a YAML number.
func jsNumber(n *yaml.Node) string {
	if n.ShortTag() == "!!int" {
		text := strings.ReplaceAll(n.Value, "_", "")
		if strings.HasPrefix(text, "0o") || strings.HasPrefix(text, "-0o") {
			text = strings.Replace(text, "0o", "0", 1)
		}
		if i, err := strconv.ParseInt(text, 0, 64); err == nil {
			return strconv.FormatInt(i, 10)
		}
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(n.Value, "_", ""), 64)
	switch {
	case strings.EqualFold(strings.TrimLeft(n.Value, "+-"), ".inf"):
		if strings.HasPrefix(n.Value, "-") {
			return "-Infinity"
		}
		return "Infinity"
	case strings.EqualFold(n.Value, ".nan"):
		return "NaN"
	case err != nil:
		return n.Value
	case f != 0 && (math.Abs(f) >= 1e21 || math.Abs(f) < 1e-6):
		s := strconv.FormatFloat(f, 'e', -1, 64)
		return strings.Replace(strings.Replace(s, "e-0", "e-", 1), "e+0", "e+", 1)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// itemText is String(item.value) for a list item.
func itemText(n *yaml.Node) string {
	if quoted(n) {
		return n.Value
	}
	switch n.ShortTag() {
	case "!!null":
		return ""
	case "!!bool":
		var b bool
		_ = n.Decode(&b)
		return strconv.FormatBool(b)
	case "!!int", "!!float":
		return jsNumber(n)
	}
	return n.Value
}

type reading struct {
	ok    bool
	t     Type
	value Value
}

// readValue is the type a value clearly has on its own (FM-20 ②).
func readValue(n *yaml.Node) reading {
	if n == nil {
		return reading{true, Text, Value{}}
	}
	if n.Kind == yaml.AliasNode || tagged(n) {
		return reading{}
	}
	switch n.Kind {
	case yaml.ScalarNode:
		if block(n) {
			return reading{}
		}
		if !quoted(n) && n.ShortTag() == "!!null" {
			return reading{true, Text, Value{}}
		}
		if quoted(n) {
			if strings.Contains(n.Value, "\n") {
				return reading{}
			}
			return reading{true, Text, TextValue(n.Value)}
		}
		switch n.ShortTag() {
		case "!!bool":
			if n.Value == "true" || n.Value == "false" {
				return reading{true, Checkbox, BoolValue(n.Value == "true")}
			}
			return reading{}
		case "!!int", "!!float":
			if decimalPattern.MatchString(n.Value) {
				return reading{true, Number, TextValue(n.Value)}
			}
			return reading{}
		}
		text := n.Value
		if datePattern.MatchString(text) {
			return reading{true, Date, TextValue(text)}
		}
		if dateTimePattern.MatchString(text) {
			return reading{true, DateTime, TextValue(strings.Replace(text, " ", "T", 1))}
		}
		return reading{true, Text, TextValue(text)}
	case yaml.SequenceNode:
		items := []string{}
		for _, item := range n.Content {
			if item.Kind != yaml.ScalarNode || block(item) || tagged(item) {
				return reading{}
			}
			items = append(items, itemText(item))
		}
		return reading{true, List, ListValue(items)}
	}
	return reading{}
}

func fits(t Type, r reading) bool {
	if !r.ok {
		return false
	}
	if r.value.IsNull() || r.t == t {
		return true
	}
	return t == Text && (r.t == Date || r.t == DateTime || r.t == Number)
}

// Read is readProperties.
func Read(metadata string, settings Settings) Sheet {
	if analysis := Analyze(metadata); len(analysis.Errors) > 0 {
		return Sheet{Errors: analysis.Errors}
	}
	lines, newline := splitLines(metadata), newlineOf(metadata)
	var sheet Sheet
	for _, seg := range segments(lines) {
		raw := strings.Join(lines[seg.start:seg.end], newline)
		var doc yaml.Node
		if yaml.Unmarshal([]byte(raw), &doc) != nil {
			// Read alone, an alias has no anchor: shown as written.
			if keys := topLevelKeys(raw); len(keys) > 0 {
				row := Row{Key: keys[0], Type: Text, ReadOnly: Structure, Raw: raw, StartLine: seg.start, LineCount: seg.end - seg.start}
				if saved, ok := settings[row.Key]; ok {
					row.Type = saved
				}
				sheet.Rows = append(sheet.Rows, row)
			}
			continue
		}
		if len(doc.Content) == 0 {
			continue
		}
		root := doc.Content[0]
		if root.Kind != yaml.MappingNode || len(root.Content) < 2 {
			continue
		}
		keyNode, valueNode := root.Content[0], root.Content[1]
		key := keyNode.Value
		r := readValue(valueNode)
		saved, hasSaved := settings[key]
		row := Row{Key: key, Raw: raw, StartLine: seg.start, LineCount: seg.end - seg.start}
		switch {
		case !r.ok:
			row.Type, row.ReadOnly = Text, Structure
			if hasSaved {
				row.Type = saved
			}
		case hasSaved:
			row.Type = saved
			if !fits(saved, r) {
				row.ReadOnly = TypeMismatch
			}
		default:
			row.Type = r.t
		}
		if row.ReadOnly == "" && hasComment(valueNode, &doc, root, keyNode) {
			row.ReadOnly = Comment
		}
		if r.ok && row.ReadOnly != TypeMismatch {
			row.Value = r.value
			if hasSaved && saved == Text && r.value.Kind == Bool {
				row.Value = TextValue(r.value.String())
			}
		}
		sheet.Rows = append(sheet.Rows, row)
	}
	return sheet
}

// Find is the row named key, if any.
func (s Sheet) Find(key string) (Row, bool) {
	for _, row := range s.Rows {
		if row.Key == key {
			return row, true
		}
	}
	return Row{}, false
}

// ---------------------------------------------------------------- writing

var (
	needsQuotes = regexp.MustCompile("(?i)^(?:$|true$|false$|null$|~$|yes$|no$|on$|off$|-?\\d|\\.\\d|[\\s\\-?:,\\[\\]{}#&*!|>'\"%@`])|:\\s|\\s#|\\s$|:$")
	plainKey    = regexp.MustCompile("^[^\\s#\\-?:'\"\\[\\]{},&*!|>%@`][^:#]*$")
)

// jsonString is JSON.stringify for a string.
func jsonString(s string) string {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(s)
	text := strings.TrimSuffix(out.String(), "\n")
	return strings.NewReplacer(` `, " ", ` `, " ").Replace(text)
}

func quoteIfNeeded(text string) string {
	if needsQuotes.MatchString(text) {
		return jsonString(text)
	}
	return text
}

func formatKey(key string) string {
	if plainKey.MatchString(key) && strings.TrimSpace(key) == key {
		return key
	}
	return jsonString(key)
}

// Format is formatProperty: the lines the form writes for one property.
func Format(key string, t Type, v Value, newline string) string {
	name := formatKey(key)
	if v.empty() {
		return name + ":"
	}
	switch t {
	case Checkbox:
		return name + ": " + strconv.FormatBool(v.Kind == Bool && v.Bool)
	case Number, Date, DateTime:
		return name + ": " + v.String()
	case List:
		items := v.List
		if v.Kind != Items {
			items = []string{v.String()}
		}
		if len(items) == 0 {
			return name + ": []"
		}
		lines := []string{name + ":"}
		for _, item := range items {
			lines = append(lines, "  - "+quoteIfNeeded(item))
		}
		return strings.Join(lines, newline)
	}
	return name + ": " + quoteIfNeeded(v.String())
}

var errInvalid = errors.New("YAMLにエラーがあるため、フォームからは書き込めません")

func findRow(sheet Sheet, key string) (Row, error) {
	if len(sheet.Errors) > 0 {
		return Row{}, errInvalid
	}
	if row, ok := sheet.Find(key); ok {
		return row, nil
	}
	return Row{}, errors.New("プロパティ「" + key + "」がありません")
}

func splice(metadata string, row Row, replacement *string) string {
	lines, newline := splitLines(metadata), newlineOf(metadata)
	var inserted []string
	if replacement != nil {
		inserted = splitLines(*replacement)
	}
	next := append(append(append([]string{}, lines[:row.StartLine]...), inserted...), lines[row.StartLine+row.LineCount:]...)
	return strings.Join(next, newline)
}

// SetValue is setPropertyValue: only that property's lines change.
func SetValue(metadata, key string, t Type, v Value, settings Settings) (string, error) {
	row, err := findRow(Read(metadata, settings), key)
	if err != nil {
		return metadata, err
	}
	if row.ReadOnly != "" {
		return metadata, errors.New("プロパティ「" + key + "」はフォームでは変更できません")
	}
	lines := Format(row.Key, t, v, newlineOf(metadata))
	return splice(metadata, row, &lines), nil
}

// Rename is renameProperty, keeping the value text as written.
func Rename(metadata, key, next string) (string, error) {
	sheet := Read(metadata, nil)
	row, err := findRow(sheet, key)
	if err != nil || next == key {
		return metadata, err
	}
	if strings.TrimSpace(next) == "" {
		return metadata, errors.New("名前を入力してください")
	}
	if _, taken := sheet.Find(next); taken {
		return metadata, errors.New("「" + next + "」はすでにあります")
	}
	lines, newline := splitLines(row.Raw), newlineOf(row.Raw)
	end := len(regexp.MustCompile(`:\s?$`).ReplaceAllString(topLevelKey.FindString(lines[0]), ""))
	lines[0] = formatKey(next) + lines[0][end:]
	joined := strings.Join(lines, newline)
	return splice(metadata, row, &joined), nil
}

// Remove is removeProperty.
func Remove(metadata, key string) (string, error) {
	row, err := findRow(Read(metadata, nil), key)
	if err != nil {
		return metadata, err
	}
	return splice(metadata, row, nil), nil
}

func appendLines(metadata, lines string) string {
	if strings.TrimSpace(metadata) == "" {
		return lines
	}
	if strings.HasSuffix(metadata, "\n") {
		return metadata + lines
	}
	return metadata + newlineOf(metadata) + lines
}

// Add is addProperty: a property at the end, existing lines untouched.
func Add(metadata, key string, t Type, v Value) (string, error) {
	sheet := Read(metadata, nil)
	if len(sheet.Errors) > 0 {
		return metadata, errInvalid
	}
	if strings.TrimSpace(key) == "" {
		return metadata, errors.New("名前を入力してください")
	}
	if _, taken := sheet.Find(key); taken {
		return metadata, errors.New("「" + key + "」はすでにあります")
	}
	return appendLines(metadata, Format(key, t, v, newlineOf(metadata))), nil
}

// EmptyValue is the form's empty value of a type.
func EmptyValue(t Type) Value {
	switch t {
	case List:
		return ListValue([]string{})
	case Checkbox:
		return BoolValue(false)
	}
	return Value{}
}

// Convert is convertValue: the value for a new type, or false when
// something would be lost.
func Convert(row Row, to Type) (Value, bool) {
	v := row.Value
	if v.empty() || v.Kind == Items && len(v.List) == 0 {
		return EmptyValue(to), true
	}
	text, single := v.String(), true
	if v.Kind == Items {
		single = len(v.List) == 1
		if single {
			text = v.List[0]
		}
	}
	switch to {
	case Text:
		return TextValue(text), single
	case List:
		if v.Kind == Items {
			return v, true
		}
		return ListValue([]string{v.String()}), true
	case Number:
		return TextValue(text), single && decimalPattern.MatchString(text)
	case Checkbox:
		return BoolValue(text == "true"), single && (text == "true" || text == "false")
	case Date:
		if single && regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`).MatchString(text) {
			return TextValue(text[:10]), true
		}
	case DateTime:
		if single && regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`).MatchString(text) {
			if len(text) == 10 {
				text += "T00:00"
			}
			return TextValue(text), true
		}
	}
	return Value{}, false
}

// Set is a group of properties that can be added (FM-27).
type Set struct {
	ID, Name, Metadata string
	Types              Settings
}

// ArticleSet is ARTICLE_PROPERTY_SET (FM-25).
var ArticleSet = Set{
	ID: "builtin:article", Name: "記事",
	Metadata: strings.Join([]string{"slug:", "date:", "publish: false", "tags: []", "description:"}, "\n"),
	Types:    Settings{"slug": Text, "date": Date, "publish": Checkbox, "tags": List, "description": Text},
}

// Added is a property AddMissing added and the type to remember ("" for none).
type Added struct {
	Key  string
	Type Type
}

// AddMissing is addMissingProperties: the set's properties the manuscript
// lacks, at the end, as the set writes them.
func AddMissing(metadata string, set Set, settings Settings) (string, []Added, error) {
	target := Read(metadata, settings)
	if len(target.Errors) > 0 {
		return metadata, nil, errInvalid
	}
	merged := Settings{}
	for k, v := range set.Types {
		merged[k] = v
	}
	for k, v := range settings {
		merged[k] = v
	}
	source := Read(set.Metadata, merged)
	if len(source.Errors) > 0 {
		return metadata, nil, errors.New("「" + set.Name + "」のプロパティにエラーがあります")
	}
	newline := newlineOf(metadata)
	var lines []string
	var added []Added
	for _, row := range source.Rows {
		if _, ok := target.Find(row.Key); ok {
			continue
		}
		lines = append(lines, strings.Join(splitLines(row.Raw), newline))
		entry := Added{Key: row.Key}
		if row.ReadOnly == "" {
			if t, ok := set.Types[row.Key]; ok {
				entry.Type = t
			} else if !row.Value.IsNull() {
				entry.Type = row.Type
			}
		}
		added = append(added, entry)
	}
	if len(lines) == 0 {
		return metadata, nil, nil
	}
	return appendLines(metadata, strings.Join(lines, newline)), added, nil
}

// MissingCount is how many of the set's properties AddMissing would add, or
// -1 when the set's front matter is not valid YAML.
func MissingCount(metadata string, set Set, settings Settings) int {
	_, added, err := AddMissing(metadata, set, settings)
	if err != nil {
		if errors.Is(err, errInvalid) {
			return 0
		}
		return -1
	}
	return len(added)
}

// RawValueText is rawValueText: a read-only row's value as written.
func RawValueText(row Row) string {
	lines := splitLines(row.Raw)
	first := regexp.MustCompile(`^[^:]*:\s?`).ReplaceAllString(lines[0], "")
	var out []string
	if first != "" {
		out = append(out, first)
	}
	return strings.Join(append(out, lines[1:]...), "\n")
}

// Labels is PROPERTY_LABELS: keys the app reads, shown by another name.
var Labels = map[string]struct {
	Label string
	Type  Type
}{"synopsis": {"概要", Text}, "materials": {"素材", List}, "sourceCards": {"元のカード", List}}

// LabelOf is propertyLabel ("" when the key is shown as written).
func LabelOf(key string) string { return Labels[key].Label }

// KeyOfLabel is keyOfLabel.
func KeyOfLabel(label string) string {
	for key, entry := range Labels {
		if entry.Label == label {
			return key
		}
	}
	return ""
}

// SynopsisKey is the key of a manuscript's synopsis.
const SynopsisKey = "synopsis"
