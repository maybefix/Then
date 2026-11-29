// Package properties reads and edits a manuscript's front matter as typed
// properties, as Then's properties pane does (src/properties/propertyModel.ts
// and src/utils/frontmatterYaml.ts in 6b8766b). Every edit rewrites only the
// lines of the property it touches; other lines, comments and formatting stay
// byte for byte.
package properties

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Issue is one YAML problem, on a 1-based line of the metadata.
type Issue struct {
	Line    int
	Message string
}

// Analysis is analyzeFrontMatter's result.
type Analysis struct {
	Keys   []string
	Errors []Issue
}

const notAMapping = "プロパティは「名前: 値」の形で書いてください（「:」の後に空白）"

var yamlLine = regexp.MustCompile(`^yaml: line (\d+): (.*)$`)

func splitLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

// parse reads text as one YAML document. The error, if any, is placed on a
// line: yaml.v3 leaves the line out on the first line and at the end.
func parse(text string) (*yaml.Node, []Issue) {
	var node yaml.Node
	err := yaml.Unmarshal([]byte(text), &node)
	if err == nil {
		return &node, nil
	}
	lines := splitLines(text)
	message := strings.TrimPrefix(err.Error(), "yaml: ")
	line := 1
	if m := yamlLine.FindStringSubmatch(err.Error()); m != nil {
		line, _ = strconv.Atoi(m[1])
		message = m[2]
	} else if strings.Contains(message, "end of stream") {
		line = len(lines)
	}
	line = max(1, min(line, len(lines)))
	if strings.Contains(message, "mapping values are not allowed") {
		// The yaml package places it where the value began.
		for line > 1 && leadingSpace(lines[line-1]) != "" {
			line--
			if strings.TrimSpace(lines[line-1]) != "" && len(leadingSpace(lines[line-1])) == 0 {
				break
			}
		}
	}
	return nil, []Issue{{line, messageFor(message, lines[line-1])}}
}

// messageFor is Tauri's messageFor, by yaml.v3's wording of the same mistakes.
func messageFor(message, lineText string) string {
	switch {
	case strings.Contains(message, "cannot start any token") && strings.ContainsRune(leadingSpace(lineText), '\t'):
		return "字下げにタブは使えません"
	case strings.Contains(message, "expected ',' or"), strings.Count(lineText, "[") > strings.Count(lineText, "]"),
		strings.Count(lineText, "{") > strings.Count(lineText, "}"):
		return "字下げか書き方が正しくありません"
	case strings.Contains(message, "did not find expected"), strings.Contains(message, "could not find expected"),
		strings.Contains(message, "end of stream"), strings.Contains(message, "unexpected end"):
		return "引用符や括弧の閉じ、または「:」が足りません"
	case strings.Contains(message, "not allowed in this context"), strings.Contains(message, "did not find"),
		strings.Contains(message, "indentation"):
		return "字下げか書き方が正しくありません"
	}
	return "YAMLとして読めません"
}

func leadingSpace(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}

func firstContentLine(lines []string) int {
	for i, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			return i + 1
		}
	}
	return 1
}

// duplicates reports keys written twice in a mapping, at any depth, as the
// yaml package Tauri uses does (DUPLICATE_KEY).
func duplicates(node *yaml.Node, lines []string, issues *[]Issue) {
	if node == nil {
		return
	}
	if node.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind == yaml.ScalarNode {
				if seen[key.Value] {
					message := "同じ名前のプロパティが重複しています"
					if key.Line >= 1 && key.Line <= len(lines) {
						if name := strings.TrimSpace(strings.SplitN(lines[key.Line-1], ":", 2)[0]); name != "" {
							message = "「" + name + "」が重複しています"
						}
					}
					*issues = append(*issues, Issue{key.Line, message})
				}
				seen[key.Value] = true
			}
		}
	}
	for _, child := range node.Content {
		duplicates(child, lines, issues)
	}
}

// unindented reports what yaml.v3 lets through and the yaml package does
// not: a line of a mapping's value that starts at the first column, as a
// quoted value going on to the next line.
func unindented(lines []string, issues *[]Issue) {
	key := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "" || strings.HasPrefix(trimmed, "#") || leadingSpace(line) != "":
		case topLevelKey.MatchString(line):
			key = i
		case strings.HasPrefix(line, "-") || strings.HasPrefix(line, "?") || line == "---" || line == "...":
		default:
			if key >= 0 {
				value := strings.TrimSpace(lines[key][len(topLevelKey.FindString(lines[key])):])
				if strings.HasPrefix(value, "\"") || strings.HasPrefix(value, "'") {
					*issues = append(*issues, Issue{key + 1, "引用符や括弧の閉じ、または「:」が足りません"})
				}
			}
			*issues = append(*issues, Issue{i + 1, "字下げか書き方が正しくありません"})
			return
		}
	}
}

// Analyze is analyzeFrontMatter: the top-level keys and the problems.
func Analyze(metadata string) Analysis {
	lines := splitLines(metadata)
	node, errors := parse(metadata)
	var analysis Analysis
	if node != nil {
		duplicates(node, lines, &errors)
		if len(node.Content) > 0 && node.Content[0].Kind == yaml.MappingNode {
			unindented(lines, &errors)
		}
	}
	// One message per line.
	seen := map[int]bool{}
	for _, issue := range errors {
		if !seen[issue.Line] {
			seen[issue.Line] = true
			analysis.Errors = append(analysis.Errors, issue)
		}
	}
	var contents *yaml.Node
	if node != nil && len(node.Content) > 0 {
		contents = node.Content[0]
	}
	if contents != nil && contents.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(contents.Content); i += 2 {
			analysis.Keys = append(analysis.Keys, contents.Content[i].Value)
		}
	} else if contents != nil && len(analysis.Errors) == 0 &&
		!(contents.Kind == yaml.ScalarNode && contents.ShortTag() == "!!null") {
		analysis.Errors = append(analysis.Errors, Issue{firstContentLine(lines), notAMapping})
	}
	sort.SliceStable(analysis.Errors, func(i, j int) bool { return analysis.Errors[i].Line < analysis.Errors[j].Line })
	return analysis
}

// Valid reports whether metadata may be written: blank, or a mapping without
// problems.
func Valid(metadata string) bool {
	return strings.TrimSpace(metadata) == "" || len(Analyze(metadata).Errors) == 0
}

var topLevelKey = regexp.MustCompile(`^(?:"[^"]*"|'[^']*'|[^\s#\-?:'"][^:]*?|-[^\s:][^:]*?)\s*:(?:\s|$)`)
var keyEnd = regexp.MustCompile(`\s*:\s*$`)
var quotedKey = regexp.MustCompile(`^(["'])(.*)(["'])$`)

func topLevelKeys(metadata string) []string {
	var keys []string
	for _, line := range splitLines(metadata) {
		m := topLevelKey.FindString(line)
		if m == "" {
			continue
		}
		key := keyEnd.ReplaceAllString(m, "")
		if q := quotedKey.FindStringSubmatch(key); q != nil && q[1] == q[3] {
			key = q[2]
		}
		keys = append(keys, key)
	}
	return keys
}

// Count is countFrontMatterProperties: top-level keys, by their lines.
func Count(metadata string) int { return len(topLevelKeys(metadata)) }
