package plugin

import (
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

const anchorContextSize = 32

func encodeUTF16(s string) []uint16 {
	if s == "" {
		return nil
	}
	return utf16.Encode([]rune(s))
}

func decodeUTF16(u []uint16) string {
	if len(u) == 0 {
		return ""
	}
	return string(utf16.Decode(u))
}

// RuneOffsetToUTF16 converts a Go rune offset in s to a JS UTF-16 code-unit offset.
func RuneOffsetToUTF16(s string, runeOff int) int {
	if runeOff <= 0 {
		return 0
	}
	u16 := 0
	rIdx := 0
	for _, r := range s {
		if rIdx >= runeOff {
			break
		}
		if r > 0xFFFF {
			u16 += 2
		} else {
			u16++
		}
		rIdx++
	}
	return u16
}

// UTF16OffsetToRune converts a JS UTF-16 code-unit offset in s to a Go rune offset.
func UTF16OffsetToRune(s string, utf16Off int) int {
	if utf16Off <= 0 {
		return 0
	}
	u16 := 0
	rIdx := 0
	for _, r := range s {
		step := 1
		if r > 0xFFFF {
			step = 2
		}
		if u16+step > utf16Off {
			break
		}
		u16 += step
		rIdx++
	}
	return rIdx
}

// UTF16LineNumber returns the 1-based line number of a UTF-16 offset in LF-normalized text.
func UTF16LineNumber(s string, utf16Off int) int {
	if utf16Off <= 0 {
		return 1
	}
	line := 1
	u16 := 0
	for _, r := range s {
		if u16 >= utf16Off {
			break
		}
		if r == '\n' {
			line++
		}
		if r > 0xFFFF {
			u16 += 2
		} else {
			u16++
		}
	}
	return line
}

// ComputeTextChange matches Then's src/plugins/anchors.ts computeTextChange using UTF-16 offsets.
func ComputeTextChange(previous, next string) TextChange {
	prevU := encodeUTF16(previous)
	nextU := encodeUTF16(next)

	from := 0
	sharedLimit := min(len(prevU), len(nextU))
	for from < sharedLimit && prevU[from] == nextU[from] {
		from++
	}

	prevEnd := len(prevU)
	nextEnd := len(nextU)
	for prevEnd > from && nextEnd > from && prevU[prevEnd-1] == nextU[nextEnd-1] {
		prevEnd--
		nextEnd--
	}

	return TextChange{
		From:         from,
		To:           prevEnd,
		InsertedText: decodeUTF16(nextU[from:nextEnd]),
	}
}

func mapAnchorOffset(offset int, change TextChange, insertedLen int, assocBefore bool) int {
	removedLen := change.To - change.From
	delta := insertedLen - removedLen
	if offset < change.From {
		return offset
	}
	if offset > change.To {
		return offset + delta
	}
	if offset == change.From && assocBefore {
		return change.From
	}
	return change.From + insertedLen
}

func withAnchorContext(anchor Anchor, textU []uint16, nowMs int64) Anchor {
	n := len(textU)
	from := max(0, min(n, anchor.From))
	to := max(from, min(n, anchor.To))
	beforeStart := max(0, from-anchorContextSize)
	afterEnd := min(n, to+anchorContextSize)
	anchor.From = from
	anchor.To = to
	anchor.SelectedText = decodeUTF16(textU[from:to])
	anchor.ContextBefore = decodeUTF16(textU[beforeStart:from])
	anchor.ContextAfter = decodeUTF16(textU[to:afterEnd])
	anchor.UpdatedAt = nowMs
	return anchor
}

func CreateAnchor(id, pluginID, documentPath string, from, to int, text string, nowMs int64) Anchor {
	if nowMs == 0 {
		nowMs = time.Now().UnixMilli()
	}
	return withAnchorContext(Anchor{
		ID:           id,
		PluginID:     pluginID,
		DocumentPath: documentPath,
		From:         from,
		To:           to,
	}, encodeUTF16(text), nowMs)
}

func MapAnchorsThroughTextChange(anchors []Anchor, documentPath, previous, next string, nowMs int64) (mapped []Anchor, change TextChange, changed bool) {
	change = ComputeTextChange(previous, next)
	if change.From == change.To && len(change.InsertedText) == 0 {
		out := make([]Anchor, len(anchors))
		copy(out, anchors)
		return out, change, false
	}
	if nowMs == 0 {
		nowMs = time.Now().UnixMilli()
	}
	nextU := encodeUTF16(next)
	insertedLen := len(encodeUTF16(change.InsertedText))
	out := make([]Anchor, len(anchors))
	for i, a := range anchors {
		if a.DocumentPath != documentPath {
			out[i] = a
			continue
		}
		changed = true
		from := mapAnchorOffset(a.From, change, insertedLen, true)
		to := max(from, mapAnchorOffset(a.To, change, insertedLen, false))
		a.From = from
		a.To = to
		out[i] = withAnchorContext(a, nextU, nowMs)
	}
	return out, change, changed
}

func equalU16(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func indexOfU16(haystack, needle []uint16, start int) int {
	if len(needle) == 0 {
		if start <= len(haystack) {
			return start
		}
		return -1
	}
	if start < 0 {
		start = 0
	}
	limit := len(haystack) - len(needle)
	for i := start; i <= limit; i++ {
		if haystack[i] != needle[0] {
			continue
		}
		match := true
		for j := 1; j < len(needle); j++ {
			if haystack[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func anchorContextScore(anchor Anchor, ctxBefore, ctxAfter, textU []uint16, from, to int) float64 {
	var score float64
	beforeStart := max(0, from-len(ctxBefore))
	before := textU[beforeStart:from]
	afterEnd := min(len(textU), to+len(ctxAfter))
	after := textU[to:afterEnd]

	bLim := min(len(before), len(ctxBefore))
	for i := 1; i <= bLim; i++ {
		if before[len(before)-i] != ctxBefore[len(ctxBefore)-i] {
			break
		}
		score += 2
	}
	aLim := min(len(after), len(ctxAfter))
	for i := 0; i < aLim; i++ {
		if after[i] != ctxAfter[i] {
			break
		}
		score += 2
	}
	score -= math.Min(20, math.Abs(float64(from-anchor.From))/100.0)
	return score
}

// ResolveAnchor matches Then's src/plugins/anchors.ts resolveThenPluginAnchor.
func ResolveAnchor(anchor Anchor, text string, nowMs int64) *Anchor {
	if nowMs == 0 {
		nowMs = time.Now().UnixMilli()
	}
	textU := encodeUTF16(text)
	selU := encodeUTF16(anchor.SelectedText)
	ctxBefore := encodeUTF16(anchor.ContextBefore)
	ctxAfter := encodeUTF16(anchor.ContextAfter)

	clampedFrom := max(0, min(len(textU), anchor.From))
	clampedTo := max(clampedFrom, min(len(textU), anchor.To))
	beforeAtStored := textU[max(0, clampedFrom-len(ctxBefore)):clampedFrom]
	afterAtStored := textU[clampedTo:min(len(textU), clampedTo+len(ctxAfter))]
	storedContextMatches := equalU16(beforeAtStored, ctxBefore) && equalU16(afterAtStored, ctxAfter)
	if equalU16(textU[clampedFrom:clampedTo], selU) &&
		(storedContextMatches || (len(ctxBefore) == 0 && len(ctxAfter) == 0)) {
		anchor.From = clampedFrom
		anchor.To = clampedTo
		res := withAnchorContext(anchor, textU, nowMs)
		return &res
	}

	type candidate struct {
		from, to int
		score    float64
	}
	var candidates []candidate
	if len(selU) > 0 {
		from := indexOfU16(textU, selU, 0)
		for from >= 0 {
			to := from + len(selU)
			candidates = append(candidates, candidate{
				from:  from,
				to:    to,
				score: anchorContextScore(anchor, ctxBefore, ctxAfter, textU, from, to),
			})
			from = indexOfU16(textU, selU, from+1)
		}
	} else {
		needle := make([]uint16, 0, len(ctxBefore)+len(ctxAfter))
		needle = append(needle, ctxBefore...)
		needle = append(needle, ctxAfter...)
		if len(needle) > 0 {
			start := indexOfU16(textU, needle, 0)
			for start >= 0 {
				from := start + len(ctxBefore)
				candidates = append(candidates, candidate{
					from:  from,
					to:    from,
					score: anchorContextScore(anchor, ctxBefore, ctxAfter, textU, from, from) + 8,
				})
				start = indexOfU16(textU, needle, start+1)
			}
		}
	}

	if len(candidates) == 0 {
		return nil
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		if a.score > b.score {
			return -1
		}
		if a.score < b.score {
			return 1
		}
		return 0
	})
	best := candidates[0]
	if len(candidates) > 1 && candidates[1].score == best.score {
		return nil
	}
	anchor.From = best.from
	anchor.To = best.to
	res := withAnchorContext(anchor, textU, nowMs)
	return &res
}

// RetargetAnchors updates documentPath for anchors matching oldRelPath (file or directory prefix, case-insensitive).
func RetargetAnchors(anchors []Anchor, oldRelPath, newRelPath string, nowMs int64) ([]Anchor, bool) {
	oldNorm := strings.Trim(collapseSlashes(strings.ReplaceAll(oldRelPath, `\`, "/")), "/")
	newNorm := strings.Trim(collapseSlashes(strings.ReplaceAll(newRelPath, `\`, "/")), "/")
	if oldNorm == "" || newNorm == "" {
		return anchors, false
	}
	if nowMs == 0 {
		nowMs = time.Now().UnixMilli()
	}
	compOld := strings.ToLower(oldNorm)
	out := make([]Anchor, len(anchors))
	changed := false
	for i, a := range anchors {
		normDoc := collapseSlashes(strings.ReplaceAll(a.DocumentPath, `\`, "/"))
		compDoc := strings.ToLower(normDoc)
		if compDoc != compOld && !strings.HasPrefix(compDoc, compOld+"/") {
			out[i] = a
			continue
		}
		changed = true
		a.DocumentPath = newNorm + normDoc[len(oldNorm):]
		a.UpdatedAt = nowMs
		out[i] = a
	}
	return out, changed
}
