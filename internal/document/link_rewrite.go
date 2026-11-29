package document

import (
	"path"
	"strings"
)

// LinkRewrite resolves targets against the index from before a file operation
// and validates the new spelling against the actual files after it.
type LinkRewrite struct {
	before, after *LinkIndex
	moved         map[string]string
}

func NewLinkRewrite(before, after *LinkIndex, retarget func(string) (string, bool)) LinkRewrite {
	r := LinkRewrite{before: before, after: after, moved: make(map[string]string)}
	for _, old := range before.order {
		if next, ok := retarget(old); ok && next != old {
			r.moved[old] = next
		}
	}
	return r
}

func (r LinkRewrite) target(link Link) (string, bool) {
	found := r.before.candidates(link)
	if len(found) != 1 {
		return "", false
	}
	old := r.before.files[found[0]]
	moved, ok := r.moved[old.Path]
	if !ok {
		return "", false
	}
	next, ok := r.after.File(moved)
	if !ok {
		return "", true
	}
	if link.Path {
		written := "@[[" + next.Relative + "]]"
		parsed := LinksInLine(written, false)
		found := r.after.candidates(Link{Path: true, Target: next.Relative})
		if len(found) == 1 && found[0] == next.Path && !strings.ContainsAny(next.Relative, "\r\n") &&
			len(parsed) == 1 && parsed[0].Target == next.Relative && parsed[0].FullTo == len(written) {
			return next.Relative, true
		}
		return "", true
	}
	relative := next.Relative
	writtenBase := path.Base(linkKey(trimLink(link.Target)))
	if old.Text && !strings.EqualFold(writtenBase, path.Base(old.Relative)) {
		relative = linkStem(relative)
	}
	parts := strings.Split(relative, "/")
	depth := min(strings.Count(linkKey(trimLink(link.Target)), "/")+1, len(parts))
	for n := depth; n <= len(parts); n++ {
		name := strings.Join(parts[len(parts)-n:], "/")
		found := r.after.candidates(Link{Target: name})
		if len(found) == 1 && found[0] == next.Path && CanWriteNameLink(name) {
			return name, true
		}
	}
	// An extension can distinguish two text files with the same stem even
	// when the formerly unambiguous link omitted it.
	if relative != next.Relative && CanWriteNameLink(next.Relative) {
		found := r.after.candidates(Link{Target: next.Relative})
		if len(found) == 1 && found[0] == next.Path {
			return next.Relative, true
		}
	}
	return "", true
}

// Sources returns old source paths. The caller uses the original open/disk
// bookkeeping to read each source at its new path.
func (r LinkRewrite) Sources() []string {
	var result []string
	for _, source := range r.before.order {
		for _, link := range r.before.records[source].links {
			if target, moved := r.target(link); moved && target != link.Target {
				result = append(result, source)
				break
			}
		}
	}
	return result
}

func (r LinkRewrite) Rewrite(source, markdown string) (text string, changed bool, unresolved int) {
	before, ok := r.before.File(source)
	if !ok {
		return markdown, false, 0
	}
	if moved, ok := r.moved[source]; ok {
		source = moved
	}
	after, ok := r.after.File(source)
	if !ok {
		return markdown, false, 0
	}
	var result strings.Builder
	at := 0
	for _, link := range scanFileLinks(markdown, before.Note && after.Note) {
		target, moved := r.target(link)
		if moved && target == "" {
			unresolved++
		} else if moved && target != link.Target {
			result.WriteString(markdown[at:link.From])
			result.WriteString(target)
			at = link.To
		}
	}
	if at == 0 {
		return markdown, false, unresolved
	}
	result.WriteString(markdown[at:])
	return result.String(), true, unresolved
}
