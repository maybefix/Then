package properties

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type SearchCondition struct {
	Key, Value string
	HasValue   bool
}

var searchCondition = regexp.MustCompile(`\[\s*([^\s\[\]():,][^\[\]():,]*?)\s*(?::([^\[\]]*))?\]`)

// ParseSearch separates FM-28 conditions from the remaining literal text.
func ParseSearch(query string, regex bool) (string, []SearchCondition) {
	if regex {
		return query, nil
	}
	var conditions []SearchCondition
	var text strings.Builder
	at := 0
	for _, match := range searchCondition.FindAllStringSubmatchIndex(query, -1) {
		key := strings.TrimSpace(query[match[2]:match[3]])
		if key == "" {
			continue
		}
		condition := SearchCondition{Key: key, HasValue: match[4] >= 0}
		if condition.HasValue {
			condition.Value = strings.TrimSpace(query[match[4]:match[5]])
		}
		conditions = append(conditions, condition)
		text.WriteString(query[at:match[0]])
		text.WriteByte(' ')
		at = match[1]
	}
	if len(conditions) == 0 {
		return query, nil
	}
	text.WriteString(query[at:])
	return strings.Join(strings.Fields(text.String()), " "), conditions
}

func SearchQuery(key, value string) string {
	safe := strings.NewReplacer("[", "", "]", "")
	return "[" + safe.Replace(key) + ":" + safe.Replace(value) + "]"
}

// MatchSearch compares the raw YAML values, including values that are
// read-only in the properties form.
func MatchSearch(metadata string, conditions []SearchCondition) (string, bool) {
	doc, issues := parse(metadata)
	if len(issues) != 0 || doc == nil || len(doc.Content) == 0 {
		return "", false
	}
	mapping := doc.Content[0]
	if mapping.Kind != yaml.MappingNode {
		return "", false
	}
	duplicates(mapping, nil, &issues)
	unindented(splitLines(metadata), &issues)
	if len(issues) != 0 {
		return "", false
	}
	var summary []string
	for _, condition := range conditions {
		var key string
		var value *yaml.Node
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			candidate := searchValue(mapping.Content[i])
			if candidate.Kind == yaml.ScalarNode && strings.EqualFold(candidate.Value, condition.Key) {
				key, value = candidate.Value, searchValue(mapping.Content[i+1])
				break
			}
		}
		if value == nil || !matchesSearchValue(value, condition) {
			return "", false
		}
		summary = append(summary, key+": "+searchValueSummary(value, 0))
	}
	return strings.Join(summary, " / "), true
}

func searchValue(node *yaml.Node) *yaml.Node {
	for node.Kind == yaml.AliasNode && node.Alias != nil {
		node = node.Alias
	}
	return node
}

func matchesSearchValue(value *yaml.Node, condition SearchCondition) bool {
	if !condition.HasValue {
		return true
	}
	if condition.Value == "" {
		return value.ShortTag() == "!!null" || value.Kind == yaml.SequenceNode && len(value.Content) == 0 ||
			value.Kind == yaml.ScalarNode && value.Value == ""
	}
	if value.Kind == yaml.SequenceNode {
		return slices.ContainsFunc(value.Content, func(item *yaml.Node) bool {
			return searchScalarMatches(searchValue(item), condition.Value)
		})
	}
	return searchScalarMatches(value, condition.Value)
}

func searchScalarMatches(node *yaml.Node, wanted string) bool {
	if node.Kind != yaml.ScalarNode {
		return false
	}
	switch node.ShortTag() {
	case "!!null":
		return false
	case "!!bool":
		return strings.EqualFold(node.Value, wanted)
	case "!!int", "!!float":
		actual, ok := searchNumber(node.Value)
		if !ok {
			break
		}
		number, ok := searchNumber(wanted)
		return ok && actual == number
	}
	return strings.Contains(strings.ToLower(node.Value), strings.ToLower(wanted))
}

func searchNumber(s string) (float64, bool) {
	if len(s) > 2 && s[0] == '0' && strings.ContainsRune("xXoObB", rune(s[1])) {
		number, err := strconv.ParseUint(s, 0, 64)
		return float64(number), err == nil
	}
	if strings.ContainsAny(s, "_xXpP") {
		return 0, false
	}
	number, err := strconv.ParseFloat(s, 64)
	return number, err == nil && !math.IsNaN(number)
}

func searchValueSummary(node *yaml.Node, depth int) string {
	if depth >= 20 {
		return ""
	}
	switch node.Kind {
	case yaml.MappingNode:
		return "[object Object]"
	case yaml.SequenceNode:
		values := make([]string, 0, len(node.Content))
		for _, item := range node.Content {
			values = append(values, searchValueSummary(searchValue(item), depth+1))
		}
		if depth > 0 {
			return strings.Join(values, ",")
		}
		return strings.Join(values, ", ")
	}
	switch node.ShortTag() {
	case "!!null":
		return ""
	case "!!bool":
		return strings.ToLower(node.Value)
	case "!!int", "!!float":
		if number, ok := searchNumber(node.Value); ok {
			return strconv.FormatFloat(number, 'f', -1, 64)
		}
	}
	return node.Value
}
