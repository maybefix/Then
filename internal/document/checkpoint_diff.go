package document

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"

	"thennative/internal/notation"
)

// The checkpoint screen's comparison, ported from Then 6b8766b's
// components/checkpoints/checkpointComparison.ts and checkpointDiff.ts.

type ComparisonFile struct{ Path, Name, Text string }

type ComparisonEntry struct {
	Key, Path, Name string
	Left, Right     *ComparisonFile
	Match           string // "path", "relocated", "left-only", "right-only"
}

var pathRuns = regexp.MustCompile(`[\\/]+`)

// ComparePathKey is pathKey: one "\" between parts, lower case.
func ComparePathKey(path string) string { return strings.ToLower(pathRuns.ReplaceAllString(path, `\`)) }

func lastPart(path string) string {
	if i := strings.LastIndexAny(path, `\/`); i >= 0 {
		return path[i+1:]
	}
	return path
}

var extension = regexp.MustCompile(`\.[^.]+$`)

func fileStem(path string) []uint16 {
	return utf16.Encode([]rune(strings.ToLower(extension.ReplaceAllString(lastPart(path), ""))))
}

// jsTrimSpace is String.prototype.trim.
func jsTrimSpace(s string) string { return strings.TrimFunc(s, notation.IsJSSpace) }

func comparisonText(text string) []uint16 {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var b strings.Builder
	space := false
	for _, r := range text {
		if notation.IsJSSpace(r) || r == '　' {
			if !space {
				b.WriteByte(' ')
			}
			space = true
			continue
		}
		space = false
		b.WriteRune(r)
	}
	return utf16.Encode([]rune(jsTrimSpace(b.String())))
}

type gramSet struct {
	keys   []uint64
	counts map[uint64]int
}

func gramKey(units []uint16) uint64 {
	var k uint64 = uint64(len(units))
	for _, u := range units {
		k = k<<16 | uint64(u)
	}
	return k
}

func grams(text []uint16, size int) gramSet {
	g := gramSet{counts: map[uint64]int{}}
	for i := 0; i <= len(text)-size; i++ {
		k := gramKey(text[i : i+size])
		if g.counts[k] == 0 {
			g.keys = append(g.keys, k)
		}
		g.counts[k]++
	}
	return g
}

func dice(left, right gramSet, leftLength, rightLength, size int) float64 {
	if leftLength < size || rightLength < size {
		return 0
	}
	overlap := 0
	for _, k := range left.keys {
		overlap += min(left.counts[k], right.counts[k])
	}
	return 2 * float64(overlap) / float64(leftLength+rightLength-2*size+2)
}

type profile struct {
	file  *ComparisonFile
	text  []uint16
	key   string
	grams gramSet
	stem  []uint16
}

func newProfile(file *ComparisonFile) *profile {
	text := comparisonText(file.Text)
	return &profile{file: file, text: text, key: string(utf16.Decode(text)), grams: grams(text, 3), stem: fileStem(file.Path)}
}

func isCandidateGram(k uint64) bool {
	var hash int32
	for shift := 32; shift >= 0; shift -= 16 {
		hash = hash*31 + int32(uint16(k>>shift))
	}
	return hash&7 == 0
}

func candidateScore(left, right *profile) (float64, bool) {
	lengthRatio := float64(min(len(left.text), len(right.text))) / float64(max(len(left.text), len(right.text)))
	if lengthRatio < 0.8 {
		return 0, false
	}
	content := dice(left.grams, right.grams, len(left.text), len(right.text), 3)
	if content < 0.9 {
		return 0, false
	}
	name := 1.0
	if !slices.Equal(left.stem, right.stem) {
		name = dice(grams(left.stem, 2), grams(right.stem, 2), len(left.stem), len(right.stem), 2)
	}
	if name < 0.55 && content < 0.97 {
		return 0, false
	}
	return content*0.82 + name*0.12 + lengthRatio*0.06, true
}

// BuildComparisonEntries pairs files by path, then by unambiguous content
// (moved or renamed files). Uncertain pairs stay unmatched, because a
// relocation can delete its current path during restore.
func BuildComparisonEntries(leftFiles, rightFiles []ComparisonFile, detectRelocations bool) []ComparisonEntry {
	rightByPath := map[string]*ComparisonFile{}
	for i := range rightFiles {
		rightByPath[ComparePathKey(rightFiles[i].Path)] = &rightFiles[i]
	}
	exact := map[string]bool{}
	var unmatchedLeft []*ComparisonFile
	for i := range leftFiles {
		key := ComparePathKey(leftFiles[i].Path)
		if rightByPath[key] != nil {
			exact[key] = true
		} else {
			unmatchedLeft = append(unmatchedLeft, &leftFiles[i])
		}
	}
	var unmatchedRight []*ComparisonFile
	for i := range rightFiles {
		if !exact[ComparePathKey(rightFiles[i].Path)] {
			unmatchedRight = append(unmatchedRight, &rightFiles[i])
		}
	}
	relocation := map[string]*ComparisonFile{}
	relocatedRight := map[string]bool{}
	if detectRelocations {
		var leftProfiles, rightProfiles []*profile
		leftByText, rightByText := map[string][]*profile{}, map[string][]*profile{}
		for _, f := range unmatchedLeft {
			p := newProfile(f)
			leftProfiles = append(leftProfiles, p)
			leftByText[p.key] = append(leftByText[p.key], p)
		}
		for _, f := range unmatchedRight {
			p := newProfile(f)
			rightProfiles = append(rightProfiles, p)
			rightByText[p.key] = append(rightByText[p.key], p)
		}
		for text, lefts := range leftByText {
			rights := rightByText[text]
			if len(utf16.Encode([]rune(text))) < 16 || len(lefts) != 1 || len(rights) != 1 {
				continue
			}
			relocation[ComparePathKey(lefts[0].file.Path)] = rights[0].file
			relocatedRight[ComparePathKey(rights[0].file.Path)] = true
		}
		var remaining []*profile
		for _, p := range rightProfiles {
			if !relocatedRight[ComparePathKey(p.file.Path)] {
				remaining = append(remaining, p)
			}
		}
		frequency := map[uint64]int{}
		for _, p := range remaining {
			for _, k := range p.grams.keys {
				if isCandidateGram(k) {
					frequency[k]++
				}
			}
		}
		rare := map[uint64][]*profile{}
		for _, p := range remaining {
			for _, k := range p.grams.keys {
				if isCandidateGram(k) && frequency[k] <= 8 {
					rare[k] = append(rare[k], p)
				}
			}
		}
		type candidate struct {
			left, right *profile
			score       float64
		}
		byLeft, byRight := map[*profile][]*candidate{}, map[*profile][]*candidate{}
		var lefts []*profile
		for _, left := range leftProfiles {
			if relocation[ComparePathKey(left.file.Path)] != nil || len(left.text) < 24 {
				continue
			}
			shared := map[*profile]int{}
			var order []*profile
			for _, k := range left.grams.keys {
				for _, right := range rare[k] {
					if shared[right] == 0 {
						order = append(order, right)
					}
					shared[right]++
				}
			}
			var plausible []*profile
			for _, right := range order {
				if shared[right] >= 6 {
					plausible = append(plausible, right)
				}
			}
			// A large group of similar files is ambiguous.
			if len(plausible) > 8 {
				continue
			}
			for _, right := range plausible {
				if len(right.text) < 24 || slices.Equal(left.text, right.text) {
					continue
				}
				if score, ok := candidateScore(left, right); ok {
					c := &candidate{left, right, score}
					if byLeft[left] == nil {
						lefts = append(lefts, left)
					}
					byLeft[left] = append(byLeft[left], c)
					byRight[right] = append(byRight[right], c)
				}
			}
		}
		for _, list := range byLeft {
			sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
		}
		for _, list := range byRight {
			sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
		}
		for _, left := range lefts {
			matches := byLeft[left]
			best := matches[0]
			rights := byRight[best.right]
			if rights[0] != best || len(matches) > 1 && best.score-matches[1].score < 0.04 ||
				len(rights) > 1 && best.score-rights[1].score < 0.04 {
				continue
			}
			relocation[ComparePathKey(left.file.Path)] = best.right.file
			relocatedRight[ComparePathKey(best.right.file.Path)] = true
		}
	}
	var entries []ComparisonEntry
	for i := range leftFiles {
		left := &leftFiles[i]
		key := ComparePathKey(left.Path)
		if right := rightByPath[key]; right != nil {
			entries = append(entries, ComparisonEntry{"path:" + key, left.Path, left.Name, left, right, "path"})
		} else if right := relocation[key]; right != nil {
			entries = append(entries, ComparisonEntry{"relocated:" + key + ":" + ComparePathKey(right.Path), left.Path, left.Name, left, right, "relocated"})
		} else {
			entries = append(entries, ComparisonEntry{"left:" + key, left.Path, left.Name, left, nil, "left-only"})
		}
	}
	for _, right := range unmatchedRight {
		key := ComparePathKey(right.Path)
		if !relocatedRight[key] {
			entries = append(entries, ComparisonEntry{"right:" + key, right.Path, right.Name, nil, right, "right-only"})
		}
	}
	return entries
}

// --- sequences --------------------------------------------------------------

type editOp struct {
	kind               byte // 's' same, 'r' removed, 'a' added
	oldIndex, newIndex int
}

const unsetDiagonal = math.MinInt

func myersDiff[T comparable](before, after []T, maxEditDistance int) []editOp {
	limit := min(len(before)+len(after), maxEditDistance)
	offset := limit + 2
	vectors := make([]int, 2*offset+1)
	for i := range vectors {
		vectors[i] = unsetDiagonal
	}
	vectors[1+offset] = 0
	get := func(v []int, d int) int {
		if i := d + offset; i >= 0 && i < len(v) {
			return v[i]
		}
		return unsetDiagonal
	}
	orZero := func(v int) int {
		if v == unsetDiagonal {
			return 0
		}
		return v
	}
	var trace [][]int
	for distance := 0; distance <= limit; distance++ {
		trace = append(trace, slices.Clone(vectors))
		for diagonal := -distance; diagonal <= distance; diagonal += 2 {
			down := diagonal == -distance || diagonal != distance && get(vectors, diagonal-1) < get(vectors, diagonal+1)
			x := orZero(get(vectors, diagonal-1)) + 1
			if down {
				x = orZero(get(vectors, diagonal+1))
			}
			y := x - diagonal
			for x < len(before) && y >= 0 && y < len(after) && before[x] == after[y] {
				x, y = x+1, y+1
			}
			vectors[diagonal+offset] = x
			if x < len(before) || y < len(after) {
				continue
			}
			var ops []editOp
			cx, cy := len(before), len(after)
			for step := len(trace) - 1; step > 0; step-- {
				previous := trace[step]
				current := cx - cy
				fromDown := current == -step || current != step && get(previous, current-1) < get(previous, current+1)
				previousDiagonal := current - 1
				if fromDown {
					previousDiagonal = current + 1
				}
				px := orZero(get(previous, previousDiagonal))
				py := px - previousDiagonal
				for cx > px && cy > py {
					cx, cy = cx-1, cy-1
					ops = append(ops, editOp{'s', cx, cy})
				}
				if cx == px {
					cy--
					ops = append(ops, editOp{'a', cx, cy})
				} else {
					cx--
					ops = append(ops, editOp{'r', cx, cy})
				}
			}
			for cx > 0 && cy > 0 {
				cx, cy = cx-1, cy-1
				ops = append(ops, editOp{'s', cx, cy})
			}
			for cx > 0 {
				cx--
				ops = append(ops, editOp{'r', cx, cy})
			}
			for cy > 0 {
				cy--
				ops = append(ops, editOp{'a', cx, cy})
			}
			slices.Reverse(ops)
			if ops == nil {
				ops = []editOp{}
			}
			return ops
		}
	}
	return nil
}

func diffSequences[T comparable](before, after []T, maxEditDistance int) []editOp {
	start := 0
	for start < len(before) && start < len(after) && before[start] == after[start] {
		start++
	}
	endBefore, endAfter := len(before), len(after)
	for endBefore > start && endAfter > start && before[endBefore-1] == after[endAfter-1] {
		endBefore, endAfter = endBefore-1, endAfter-1
	}
	var ops []editOp
	for i := 0; i < start; i++ {
		ops = append(ops, editOp{'s', i, i})
	}
	middleBefore, middleAfter := before[start:endBefore], after[start:endAfter]
	middle := myersDiff(middleBefore, middleAfter, maxEditDistance)
	if middle == nil {
		for i := range middleBefore {
			middle = append(middle, editOp{'r', i, 0})
		}
		for i := range middleAfter {
			middle = append(middle, editOp{'a', len(middleBefore), i})
		}
	}
	for _, op := range middle {
		ops = append(ops, editOp{op.kind, op.oldIndex + start, op.newIndex + start})
	}
	for i := 0; i < len(before)-endBefore; i++ {
		ops = append(ops, editOp{'s', endBefore + i, endAfter + i})
	}
	return ops
}

// SplitParagraphs is splitParagraphs.
func SplitParagraphs(text string) []string {
	return strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
}

func isBlankParagraph(text string, present bool) bool {
	return !present || notation.VisibleLength(text) == 0
}

func pairDelta(before, after string) (plus, minus int) {
	left, right := []rune(before), []rune(after)
	start := 0
	for start < len(left) && start < len(right) && left[start] == right[start] {
		start++
	}
	endLeft, endRight := len(left), len(right)
	for endLeft > start && endRight > start && left[endLeft-1] == right[endRight-1] {
		endLeft, endRight = endLeft-1, endRight-1
	}
	return notation.VisibleLength(string(right[start:endRight])), notation.VisibleLength(string(left[start:endLeft]))
}

// ParagraphRow is one changed paragraph pair. A line of 0 means the side
// has no paragraph there.
type ParagraphRow struct {
	OldLine, NewLine int
	OldText, NewText string
	HasOld, HasNew   bool
	GapBefore        int
}

func diffParagraphs(oldText, newText string) (rows []ParagraphRow, plus, minus int) {
	before, after := SplitParagraphs(oldText), SplitParagraphs(newText)
	ops := diffSequences(before, after, 1000)
	gap := 0
	var removed, added []int
	flush := func() {
		for i := 0; i < max(len(removed), len(added)); i++ {
			var row ParagraphRow
			if i < len(removed) {
				row.OldLine, row.OldText, row.HasOld = removed[i]+1, before[removed[i]], true
			}
			if i < len(added) {
				row.NewLine, row.NewText, row.HasNew = added[i]+1, after[added[i]], true
			}
			// Rows that only add or remove blank lines are not shown.
			if isBlankParagraph(row.OldText, row.HasOld) && isBlankParagraph(row.NewText, row.HasNew) {
				continue
			}
			switch {
			case row.HasOld && row.HasNew:
				p, m := pairDelta(row.OldText, row.NewText)
				plus, minus = plus+p, minus+m
			case row.HasOld:
				minus += notation.VisibleLength(row.OldText)
			default:
				plus += notation.VisibleLength(row.NewText)
			}
			row.GapBefore, gap = gap, 0
			rows = append(rows, row)
		}
		removed, added = nil, nil
	}
	for _, op := range ops {
		switch op.kind {
		case 's':
			flush()
			if !isBlankParagraph(before[op.oldIndex], true) {
				gap++
			}
		case 'r':
			removed = append(removed, op.oldIndex)
		default:
			added = append(added, op.newIndex)
		}
	}
	flush()
	return rows, plus, minus
}

// Segment kinds: 's' shared, 'd' only in the old text, 'a' only in the new.
type Segment struct {
	Kind byte
	Text string
}

// DiffChars compares a paragraph pair by character. Shared runs of two
// characters or fewer between changes join the change.
func DiffChars(oldText, newText string) []Segment {
	before, after := []rune(oldText), []rune(newText)
	var runs []Segment
	for _, op := range diffSequences(before, after, 400) {
		kind := map[byte]byte{'s': 's', 'r': 'd', 'a': 'a'}[op.kind]
		var char rune
		if op.kind == 'a' {
			char = after[op.newIndex]
		} else {
			char = before[op.oldIndex]
		}
		if n := len(runs); n > 0 && runs[n-1].Kind == kind {
			runs[n-1].Text += string(char)
		} else {
			runs = append(runs, Segment{kind, string(char)})
		}
	}
	var segments []Segment
	deleted, inserted := "", ""
	flushChange := func() {
		if deleted != "" {
			segments = append(segments, Segment{'d', deleted})
		}
		if inserted != "" {
			segments = append(segments, Segment{'a', inserted})
		}
		deleted, inserted = "", ""
	}
	for i, run := range runs {
		switch run.Kind {
		case 'd':
			deleted += run.Text
		case 'a':
			inserted += run.Text
		default:
			between := i > 0 && i < len(runs)-1 && len([]rune(run.Text)) <= 2
			if between && (deleted != "" || inserted != "") {
				deleted += run.Text
				inserted += run.Text
				continue
			}
			flushChange()
			segments = append(segments, run)
		}
	}
	flushChange()
	return segments
}

// RowSegments is the character diff a row shows.
func RowSegments(row ParagraphRow) []Segment {
	switch {
	case row.HasOld && row.HasNew:
		return DiffChars(row.OldText, row.NewText)
	case row.HasOld:
		return []Segment{{'d', row.OldText}}
	}
	return []Segment{{'a', row.NewText}}
}

// TreeNode is a folder tree with absolute paths.
type TreeNode struct {
	Path, Name string
	Folder     bool
	Children   []TreeNode
}

type FileDiff struct {
	Key, Name, Folder string
	Kind              string // "changed", "added", "removed", "relocated"
	RelocationLabel   string
	Old, New          *ComparisonFile
	Plus, Minus       int
	Rows              []ParagraphRow
}

type OrderChange struct {
	Folder        string
	Before, After []string
}

type ProjectDiff struct {
	Files          []FileDiff
	UnchangedCount int
	OrderChanges   []OrderChange
	Plus, Minus    int
	Summary        string
	Empty          bool
}

func splitPathParts(path string) []string {
	var parts []string
	for _, part := range pathRuns.Split(path, -1) {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func relativeParts(root, path string) []string {
	parts := splitPathParts(path)
	if !strings.HasPrefix(ComparePathKey(path), ComparePathKey(root)) {
		if len(parts) == 0 {
			return nil
		}
		return parts[len(parts)-1:]
	}
	return parts[min(len(parts), len(splitPathParts(root))):]
}

func parentPath(path string) string {
	if i := strings.LastIndexAny(path, `\/`); i >= 0 && i < len(path)-1 {
		return path[:i]
	}
	return path
}

func relocationLabel(left, right *ComparisonFile) string {
	renamed := strings.ToLower(lastPart(left.Path)) != strings.ToLower(lastPart(right.Path))
	moved := ComparePathKey(parentPath(left.Path)) != ComparePathKey(parentPath(right.Path))
	switch {
	case renamed && moved:
		return "名前変更・移動"
	case renamed:
		return "名前変更"
	}
	return "移動"
}

// CompareTreeOrder compares each folder's order over the entries both trees
// have.
func CompareTreeOrder(oldTree, newTree TreeNode) []OrderChange {
	type order struct {
		label string
		names []string
	}
	collect := func(tree TreeNode) (map[string]order, []string) {
		orders, keys := map[string]order{}, []string{}
		var visit func(TreeNode)
		visit = func(node TreeNode) {
			parts := relativeParts(tree.Path, node.Path)
			key := strings.ToLower(strings.Join(parts, `\`))
			if _, ok := orders[key]; !ok {
				keys = append(keys, key)
			}
			names := make([]string, len(node.Children))
			for i, child := range node.Children {
				names[i] = child.Name
			}
			orders[key] = order{strings.Join(parts, " / "), names}
			for _, child := range node.Children {
				if child.Folder {
					visit(child)
				}
			}
		}
		visit(tree)
		return orders, keys
	}
	before, keys := collect(oldTree)
	after, _ := collect(newTree)
	var changes []OrderChange
	for _, key := range keys {
		oldOrder := before[key]
		newOrder, ok := after[key]
		if !ok {
			continue
		}
		in := func(names []string) map[string]bool {
			set := map[string]bool{}
			for _, name := range names {
				set[strings.ToLower(name)] = true
			}
			return set
		}
		newNames, oldNames := in(newOrder.names), in(oldOrder.names)
		var left, right []string
		for _, name := range oldOrder.names {
			if newNames[strings.ToLower(name)] {
				left = append(left, name)
			}
		}
		for _, name := range newOrder.names {
			if oldNames[strings.ToLower(name)] {
				right = append(right, name)
			}
		}
		if len(left) < 2 {
			continue
		}
		for i, name := range left {
			if i >= len(right) || strings.ToLower(name) != strings.ToLower(right[i]) {
				changes = append(changes, OrderChange{newOrder.label, left, right})
				break
			}
		}
	}
	return changes
}

func summarizeDiff(files []FileDiff, orderChanged bool) string {
	count := func(kind string) int {
		n := 0
		for _, f := range files {
			if f.Kind == kind {
				n++
			}
		}
		return n
	}
	changed, added, removed, relocated := count("changed"), count("added"), count("removed"), count("relocated")
	var nouns []string
	if changed > 0 {
		nouns = append(nouns, fmt.Sprintf("%dファイルの本文", changed))
	}
	if relocated > 0 {
		nouns = append(nouns, fmt.Sprintf("%dファイルの名前や場所", relocated))
	}
	if orderChanged {
		nouns = append(nouns, "フォルダーの並び順")
	}
	var clauses [][2]string
	if added > 0 {
		clauses = append(clauses, [2]string{fmt.Sprintf("%dファイルが加わり", added), fmt.Sprintf("%dファイルが加わっています", added)})
	}
	if removed > 0 {
		clauses = append(clauses, [2]string{fmt.Sprintf("%dファイルがなくなり", removed), fmt.Sprintf("%dファイルがなくなっています", removed)})
	}
	if len(nouns) > 0 {
		var b strings.Builder
		for _, c := range clauses {
			b.WriteString(c[0] + "、")
		}
		return b.String() + strings.Join(nouns, "と、") + "が変わっています"
	}
	if len(clauses) > 0 {
		var b strings.Builder
		for i, c := range clauses {
			if i == len(clauses)-1 {
				b.WriteString(c[1])
			} else {
				b.WriteString(c[0] + "、")
			}
		}
		return b.String()
	}
	return "変更はありません"
}

func sameText(left, right string) bool {
	n := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n") }
	return n(left) == n(right)
}

// BuildProjectDiff compares entries built from older to newer files.
func BuildProjectDiff(entries []ComparisonEntry, oldTree, newTree TreeNode) ProjectDiff {
	var d ProjectDiff
	for _, entry := range entries {
		left, right := entry.Left, entry.Right
		reference, root := right, newTree.Path
		if reference == nil {
			reference, root = left, oldTree.Path
		}
		if reference == nil {
			continue
		}
		parts := relativeParts(root, reference.Path)
		folder := ""
		if len(parts) > 1 {
			folder = strings.Join(parts[:len(parts)-1], " / ")
		}
		f := FileDiff{Key: entry.Key, Name: reference.Name, Folder: folder, Old: left, New: right}
		switch {
		case left != nil && right != nil:
			changed, relocated := !sameText(left.Text, right.Text), entry.Match == "relocated"
			if !changed && !relocated {
				d.UnchangedCount++
				continue
			}
			f.Kind = "changed"
			if relocated {
				f.Kind, f.RelocationLabel = "relocated", relocationLabel(left, right)
			}
			if changed {
				f.Rows, f.Plus, f.Minus = diffParagraphs(left.Text, right.Text)
			}
		case right != nil:
			f.Kind, f.Plus = "added", notation.VisibleLength(right.Text)
		default:
			f.Kind, f.Minus = "removed", notation.VisibleLength(left.Text)
		}
		d.Files = append(d.Files, f)
	}
	d.OrderChanges = CompareTreeOrder(oldTree, newTree)
	for _, f := range d.Files {
		d.Plus += f.Plus
		d.Minus += f.Minus
	}
	d.Summary = summarizeDiff(d.Files, len(d.OrderChanges) > 0)
	d.Empty = len(d.Files) == 0 && len(d.OrderChanges) == 0
	return d
}

// LeadingParagraph is one of the first non-blank paragraphs of a file.
type LeadingParagraph struct {
	Line int
	Text string
}

func LeadingParagraphs(text string, count int) []LeadingParagraph {
	var out []LeadingParagraph
	for i, paragraph := range SplitParagraphs(text) {
		if notation.VisibleLength(paragraph) == 0 {
			continue
		}
		out = append(out, LeadingParagraph{i + 1, paragraph})
		if len(out) >= count {
			break
		}
	}
	return out
}
