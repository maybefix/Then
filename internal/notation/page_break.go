package notation

import "strings"

const (
	PageBreakKind = "pageBreak"
	PageBreakMark = "[(pb)]"
)

// IsPageBreakLine recognizes a standalone directive. Callers that parse a
// document must first rule out code fences and comments using the block roles.
func IsPageBreakLine(line string) bool {
	switch strings.TrimSpace(line) {
	case PageBreakMark, "［＃改ページ］":
		return true
	}
	return false
}

// PageBreakLines calls visit for each directive outside literal blocks.
func PageBreakLines(lines []string, visit func(int)) {
	for _, line := range lines {
		if !IsPageBreakLine(line) {
			continue
		}
		for i, role := range sourceRoles(lines) {
			if role == ordinaryLine && IsPageBreakLine(lines[i]) {
				visit(i)
			}
		}
		return
	}
}
