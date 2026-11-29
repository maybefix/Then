package notation

import "slices"

// MapOffset is Then's mapTextOffsetThroughChange (textOffsetMapping.ts):
// where offset in before goes when the whole text becomes after. Within a
// changed window that keeps its line count, the caret stays on its line
// and moves only with the edits before it there. Offsets count runes.
func MapOffset(before, after string, offset int) int {
	b, a := []rune(before), []rune(after)
	clamped := max(0, min(len(b), offset))
	if slices.Equal(b, a) {
		return clamped
	}
	prefix, suffix := changedWindow(b, a)
	if clamped <= prefix {
		return clamped
	}
	if clamped >= len(b)-suffix {
		return clamped + len(a) - len(b)
	}
	oldMiddle, newMiddle := b[prefix:len(b)-suffix], a[prefix:len(a)-suffix]
	oldLines, newLines := splitRunes(oldMiddle), splitRunes(newMiddle)
	inner := clamped - prefix
	if len(oldLines) != len(newLines) {
		return prefix + min(inner, len(newMiddle))
	}
	oldStart, newStart := 0, 0
	for i, oldLine := range oldLines {
		if inner <= oldStart+len(oldLine) {
			return prefix + newStart + mapWithinLine(oldLine, newLines[i], inner-oldStart)
		}
		oldStart += len(oldLine) + 1
		newStart += len(newLines[i]) + 1
	}
	return prefix + min(inner, len(newMiddle))
}

func splitRunes(r []rune) [][]rune {
	lines := [][]rune{}
	start := 0
	for i, c := range r {
		if c == '\n' {
			lines = append(lines, r[start:i])
			start = i + 1
		}
	}
	return append(lines, r[start:])
}

func changedWindow(b, a []rune) (prefix, suffix int) {
	limit := min(len(b), len(a))
	for prefix < limit && b[prefix] == a[prefix] {
		prefix++
	}
	for suffix < limit-prefix && b[len(b)-1-suffix] == a[len(a)-1-suffix] {
		suffix++
	}
	return prefix, suffix
}

func mapWithinLine(oldLine, newLine []rune, column int) int {
	if slices.Equal(oldLine, newLine) {
		return column
	}
	prefix, suffix := changedWindow(oldLine, newLine)
	if column <= prefix {
		return column
	}
	if column >= len(oldLine)-suffix {
		return column + len(newLine) - len(oldLine)
	}
	return prefix + mapThroughAlignment(oldLine[prefix:len(oldLine)-suffix], newLine[prefix:len(newLine)-suffix], column-prefix)
}

const maxAlignmentCells = 1_000_000

// mapThroughAlignment aligns the two by their longest common subsequence:
// a caret right after a kept rune stays after it, others move before the
// next kept rune.
func mapThroughAlignment(oldText, newText []rune, column int) int {
	rows, cols := len(oldText), len(newText)
	if (rows+1)*(cols+1) > maxAlignmentCells {
		return cols
	}
	width := cols + 1
	lcs := make([]uint32, (rows+1)*width)
	for i := rows - 1; i >= 0; i-- {
		for j := cols - 1; j >= 0; j-- {
			if oldText[i] == newText[j] {
				lcs[i*width+j] = lcs[(i+1)*width+j+1] + 1
			} else {
				lcs[i*width+j] = max(lcs[(i+1)*width+j], lcs[i*width+j+1])
			}
		}
	}
	i, j := 0, 0
	kept := -1
	if column == 0 {
		kept = 0
	}
	for i < rows && j < cols {
		if oldText[i] == newText[j] && lcs[i*width+j] == lcs[(i+1)*width+j+1]+1 {
			if i >= column {
				if kept >= 0 {
					return kept
				}
				return j
			}
			if i == column-1 {
				kept = j + 1
			}
			i++
			j++
		} else if lcs[(i+1)*width+j] >= lcs[i*width+j+1] {
			i++
		} else {
			j++
		}
	}
	if kept >= 0 {
		return kept
	}
	return cols
}

// TextChange is Then's findTextChange: the runes From..To of before that
// Insert replaces to make after, outside the common prefix and suffix.
func TextChange(before, after string) (from, to int, insert string) {
	b, a := []rune(before), []rune(after)
	prefix, suffix := changedWindow(b, a)
	return prefix, len(b) - suffix, string(a[prefix : len(a)-suffix])
}
