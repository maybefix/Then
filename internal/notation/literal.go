package notation

import "strings"

// BlockHint contains only the syntax needed to identify literal regions.
// Keeping it with each cached source line avoids scanning the manuscript
// after an edit that does not add, remove or change a delimiter.
type BlockHint struct {
	fence                         byte
	width                         int
	openFence, closeFence         bool
	openComment, closeComment     bool
	sameLineComment, slashComment bool
}

func Hint(line string) BlockHint {
	var h BlockHint
	body := strings.TrimLeft(line, " ")
	if len(line)-len(body) <= 3 && body != "" && (body[0] == '`' || body[0] == '~') {
		width := 1
		for width < len(body) && body[width] == body[0] {
			width++
		}
		if width >= 3 {
			info := body[width:]
			h.openFence = body[0] != '`' || !strings.ContainsRune(info, '`')
			h.closeFence = strings.Trim(info, " \t") == ""
			if h.openFence || h.closeFence {
				h.fence, h.width = body[0], width
			}
		}
	}
	comment := strings.TrimLeft(line, " \t　")
	h.slashComment = strings.HasPrefix(comment, "//")
	h.openComment = strings.HasPrefix(comment, "<!--")
	h.closeComment = strings.HasSuffix(strings.TrimRight(line, " \t　"), "-->")
	h.sameLineComment = h.openComment && h.closeComment && len(strings.TrimRight(comment, " \t　")) >= len("<!---->")
	return h
}

// SlashComment reports a line starting with // (a comment unless code).
func (h BlockHint) SlashComment() bool { return h.slashComment }

// Fence reports a code fence delimiter.
func (h BlockHint) Fence() bool { return h.openFence || h.closeFence }

// Role is a line's part in Then's block structure.
type Role uint8

const (
	TextRole        Role = iota
	CodeRole             // inside a closed code block, fences included
	CommentRole          // an HTML comment block or a // line
	FenceRole            // the opener or closer of a closed code block
	PageBreakRole        // a standalone page break outside literal blocks
	FootnoteDefRole      // a standalone footnote definition [^id]: content
)

// Roles classifies lines as LiteralLines does, telling code from comments.
func Roles(lines []BlockHint) []Role {
	roles := make([]Role, len(lines))
	for i, role := range classifyLines(lines) {
		switch role {
		case codeLine:
			roles[i] = CodeRole
		case htmlComment, slashComment:
			roles[i] = CommentRole
		}
	}
	return roles
}

func (h BlockHint) Relevant() bool {
	return h.openFence || h.closeFence || h.openComment || h.closeComment
}

// BlockRoles supplies the structural roles used by the export AST, including
// the boundaries of closed code blocks.
func BlockRoles(lines []string) []Role {
	out := make([]Role, len(lines))
	roles := classifyBlocks(sourceHints(lines), func(first, last int) {
		out[first], out[last] = FenceRole, FenceRole
	})
	for i, role := range roles {
		switch role {
		case htmlComment, slashComment:
			out[i] = CommentRole
		case codeLine:
			if out[i] != FenceRole {
				out[i] = CodeRole
			}
		case ordinaryLine:
			if IsPageBreakLine(lines[i]) {
				out[i] = PageBreakRole
			} else if IsFootnoteDefLine(lines[i]) {
				out[i] = FootnoteDefRole
			}
		}
	}
	return out
}

// LiteralLines follows Then's closed-block rule. Unclosed openers are plain
// text. The first closed construct owns all the lines it encloses.
func LiteralLines(lines []BlockHint) []bool {
	literal := make([]bool, len(lines))
	for i, role := range classifyLines(lines) {
		literal[i] = role == codeLine || role == htmlComment
	}
	return literal
}

type lineRole uint8

const (
	ordinaryLine lineRole = iota
	codeLine
	htmlComment
	slashComment
)

func sourceRoles(lines []string) []lineRole {
	return classifyLines(sourceHints(lines))
}

func sourceHints(lines []string) []BlockHint {
	hints := make([]BlockHint, len(lines))
	for i, line := range lines {
		hints[i] = Hint(line)
	}
	return hints
}

// ProseText keeps ordinary lines and the base text of inline decorations.
// Removed material leaves a line break so surrounding text stays separate.
func ProseText(body string, beforeInlines func(string) string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	for i, role := range sourceRoles(lines) {
		if role == ordinaryLine {
			lines[i] = proseInlineText(beforeInlines(lines[i]))
		} else {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n")
}

type ByteRange struct{ Start, End int }

// CommentRanges returns UTF-8 byte offsets of comment lines, excluding their
// line breaks. Slash markers inside closed code fences are ordinary code.
func CommentRanges(text string) []ByteRange {
	lines := strings.Split(text, "\n")
	var ranges []ByteRange
	offset := 0
	for i, role := range sourceRoles(lines) {
		end := offset + len(lines[i])
		if role == htmlComment || role == slashComment {
			ranges = append(ranges, ByteRange{Start: offset, End: end})
		}
		offset = end + 1
	}
	return ranges
}

func classifyLines(lines []BlockHint) []lineRole {
	return classifyBlocks(lines, nil)
}

func classifyBlocks(lines []BlockHint, codeBlock func(first, last int)) []lineRole {
	roles := make([]lineRole, len(lines))
	maxClose := make([][2]int, len(lines)+1)
	lastCommentEnd := -1
	for i := len(lines) - 1; i >= 0; i-- {
		h := lines[i]
		maxClose[i] = maxClose[i+1]
		if h.closeFence {
			kind := fenceIndex(h.fence)
			maxClose[i][kind] = max(maxClose[i][kind], h.width)
		}
		if h.closeComment && lastCommentEnd < 0 {
			lastCommentEnd = i
		}
	}
	for i := 0; i < len(lines); i++ {
		h := lines[i]
		end := -1
		role := htmlComment
		switch {
		case h.slashComment:
			end, role = i, slashComment
		case h.openFence:
			role = codeLine
			if maxClose[i+1][fenceIndex(h.fence)] >= h.width {
				for j := i + 1; j < len(lines); j++ {
					c := lines[j]
					if c.closeFence && c.fence == h.fence && c.width >= h.width {
						end = j
						break
					}
				}
			}
		case h.sameLineComment:
			end = i
		case h.openComment && i < lastCommentEnd:
			for j := i + 1; j <= lastCommentEnd; j++ {
				if lines[j].closeComment {
					end = j
					break
				}
			}
		}
		if end >= i {
			if role == codeLine && codeBlock != nil {
				codeBlock(i, end)
			}
			for j := i; j <= end; j++ {
				roles[j] = role
			}
			i = end
		}
	}
	return roles
}

func fenceIndex(fence byte) int {
	if fence == '~' {
		return 1
	}
	return 0
}
