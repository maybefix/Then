package document

import (
	"regexp"
	"strings"
)

// Tauri's FRONT_MATTER (src/utils/frontmatter.ts): an empty block is tried
// first, so a "---" rule right after it stays in the body.
var tauriFrontMatter = regexp.MustCompile(`(?s)^---\r?\n(?:---(?:\r?\n|$)|(.*?)\r?\n---(?:\r?\n|$))`)
var closingDelimiter = regexp.MustCompile(`---(\r?\n)?$`)

func bodyStartsWithDelimiter(body string) bool {
	return body == "---" || strings.HasPrefix(body, "---\n") || strings.HasPrefix(body, "---\r")
}

func newlineOf(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

// parseFrontMatter is Tauri's parseFrontMatter on text without its BOM: the
// metadata, whether there is a block, and the text before the body.
func parseFrontMatter(source string) (metadata string, has bool, header string) {
	m := tauriFrontMatter.FindStringSubmatch(source)
	if m == nil || !looksLikeFrontMatter(m[1]) {
		return "", false, ""
	}
	return m[1], true, m[0]
}

// ReplaceFrontMatter is Tauri's replaceFrontMatter: the front matter becomes
// metadata, written as given, and the BOM, the body and the file's line
// endings stay as they were. Blank metadata removes the block, unless the
// body starts with a "---" rule.
func ReplaceFrontMatter(markdown, metadata string) string {
	source, bom := strings.CutPrefix(markdown, utf8BOM)
	current, has, header := parseFrontMatter(source)
	if metadata == current {
		return markdown
	}
	prefix := ""
	if bom {
		prefix = utf8BOM
	}
	body := source[len(header):]
	reference := header
	if reference == "" {
		reference = body
	}
	newline := newlineOf(reference)
	if strings.TrimSpace(metadata) == "" {
		if bodyStartsWithDelimiter(body) {
			return prefix + "---" + newline + "---" + newline + body
		}
		return prefix + body
	}
	closingEnd := newline
	if has {
		closingEnd = ""
		if m := closingDelimiter.FindStringSubmatch(header); m != nil {
			closingEnd = m[1]
		}
	}
	lines := strings.ReplaceAll(strings.ReplaceAll(metadata, "\r\n", "\n"), "\n", newline)
	return prefix + "---" + newline + lines + newline + "---" + closingEnd + body
}

// Metadata is the file's front matter text (between the "---" lines, line
// endings as written) and whether the file has a front matter block.
func (f File) Metadata() (string, bool) {
	if !f.format.hasFrontMatter {
		return "", false
	}
	metadata, _, _ := parseFrontMatter(strings.TrimPrefix(f.format.header, utf8BOM))
	return metadata, true
}

// WithMetadata is f with metadata as its front matter, for the editor text
// body. Only the header changes: the disk version f read and the body's line
// endings stay, so the next save writes the new front matter in front of the
// body as before.
func (f File) WithMetadata(body, metadata string) File {
	next := ReplaceFrontMatter(f.Contents(body), metadata)
	return f.WithHeaderOfText(next)
}

// WithHeaderOfText is f with the BOM and front matter of a whole file text,
// as kept in a recovery record.
func (f File) WithHeaderOfText(contents string) File {
	_, format := splitManuscript(contents)
	f.format.header, f.format.hasFrontMatter = format.header, format.hasFrontMatter
	return f
}

// WithHeaderOf is f with other's BOM and front matter: the header a tab has
// now, kept over the one an earlier save wrote.
func (f File) WithHeaderOf(other File) File {
	f.format.header, f.format.hasFrontMatter = other.format.header, other.format.hasFrontMatter
	return f
}

// SameHeader reports whether f and other write the same BOM and front matter.
func (f File) SameHeader(other File) bool {
	return f.format.header == other.format.header && f.format.hasFrontMatter == other.format.hasFrontMatter
}

// FrontMatterLines is the number of lines the front matter of text takes,
// its BOM and delimiters included (Then's frontMatterLineCount), 0 without
// one.
func FrontMatterLines(text string) int {
	source, bom := strings.CutPrefix(text, utf8BOM)
	_, has, header := parseFrontMatter(source)
	if !has {
		return 0
	}
	if bom {
		header = utf8BOM + header
	}
	lines := strings.Count(header, "\n") + 1
	if strings.HasSuffix(header, "\n") {
		lines--
	}
	return lines
}
