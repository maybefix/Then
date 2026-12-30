package editor

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/vertical"
)

type sharedDoc struct {
	owner *Editor
	peers []*Editor
}

// NewMirror creates a companion editor sharing the same underlying Document
// (text buffer, undo/redo history, and dirty state) while maintaining an
// independent scroll position and caret/selection for same-file split editing.
func (e *Editor) NewMirror() *Editor {
	if e.shared == nil {
		e.shared = &sharedDoc{owner: e, peers: []*Editor{e}}
		e.syncedText = e.doc.Text()
	}
	sel := e.selection()
	m := &Editor{
		menuStyle:       e.menuStyle,
		doc:             e.doc,
		geometry:        vertical.Geometry{Size: e.geometry.Size},
		preferredOffset: -1,
		passive:         true,
		shared:          e.shared,
		syncedText:      e.doc.Text(),
		peerSel:         sel,
		peerUpstream:    e.upstream,
		peerTableCol:    e.tableColumn,
	}
	m.geometry.Layout = &m.layout
	if e.glyphs.font.Family != "" {
		m.SetFonts(e.glyphs.font.Family, e.boldGlyphs.font.Family, e.glyphs.font.Size)
	}
	// Like New, build the initial line index before SetViewOptions can
	// locate the caret to preserve its position when folding notes or comments.
	m.resize(e.geometry.Width, e.geometry.Height)
	if v, ok := e.ViewportState(); ok {
		m.RestoreViewport(v)
	}
	e.shared.peers = append(e.shared.peers, m)
	return m
}

// DetachMirror unlinks e from any shared same-file split peers. If only one
// peer remains, that peer becomes a standalone editor owning doc.Selection.
func (e *Editor) DetachMirror() {
	shared := e.shared
	if shared == nil {
		return
	}
	shared.peers = slices.DeleteFunc(shared.peers, func(p *Editor) bool { return p == e })
	if shared.owner == e {
		e.UnmarkText()
		e.sidenoteUnmarkText()
		if len(shared.peers) > 0 {
			shared.peers[0].claimSelection()
		} else {
			shared.owner = nil
		}
	}
	e.shared = nil
	if len(shared.peers) == 1 {
		last := shared.peers[0]
		last.claimSelection()
		last.shared = nil
	}
}

// ActivateShared transfers active selection ownership of a shared document to e.
func (e *Editor) ActivateShared() {
	e.claimSelection()
}

func (e *Editor) selection() document.Selection {
	if e.shared != nil && e.shared.owner != e {
		return e.peerSel
	}
	return e.doc.Selection
}

func (e *Editor) selectionRange() (int, int) {
	return e.selection().Range()
}

func (e *Editor) claimSelection() {
	if e.shared == nil || e.shared.owner == e {
		return
	}
	if prev := e.shared.owner; prev != nil {
		prev.UnmarkText()
		prev.sidenoteUnmarkText()
		prev.peerSel = prev.doc.Selection
		prev.peerUpstream = prev.upstream
		prev.peerTableCol = prev.tableColumn
		prev.syncedText = prev.doc.Text()
	}
	e.syncShared()
	n := e.doc.Text().Len()
	e.peerSel.Anchor = max(0, min(e.peerSel.Anchor, n))
	e.peerSel.Caret = max(0, min(e.peerSel.Caret, n))
	e.doc.Selection = e.peerSel
	e.upstream = e.peerUpstream
	e.tableColumn = e.peerTableCol
	e.shared.owner = e
	e.showSourceLine()
}

func (e *Editor) syncShared() {
	if e.shared == nil {
		return
	}
	current := e.doc.Text()
	if e.syncedText == current {
		return
	}
	if e.shared.owner != e {
		e.peerSel.Anchor = mapSpliceOffset(e.syncedText, current, e.peerSel.Anchor)
		e.peerSel.Caret = mapSpliceOffset(e.syncedText, current, e.peerSel.Caret)
		e.peerTableCol = 0
	}
	e.syncedText = current
	e.layout.Reset(current)
	e.showSourceLine()
	e.syncSidenoteSignals()
	if e.geometry.Width > 0 {
		if e.geometry.Paged {
			e.sizePage()
			if e.pages.current >= len(e.pages.starts) {
				e.pages.current = max(0, len(e.pages.starts)-1)
			}
		} else {
			e.setScroll(e.scroll.offset)
		}
	}
}

func mapSpliceOffset(old, current ui.TextSnapshot, offset int) int {
	newLen := current.Len()
	if old.Len() == 0 {
		return max(0, min(offset, newLen))
	}
	oldRunes := []rune(old.String())
	newRunes := []rune(current.String())
	oldLen := len(oldRunes)
	offset = max(0, min(offset, oldLen))
	prefix := 0
	for prefix < oldLen && prefix < newLen && oldRunes[prefix] == newRunes[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < oldLen-prefix && suffix < newLen-prefix && oldRunes[oldLen-1-suffix] == newRunes[newLen-1-suffix] {
		suffix++
	}
	oldEnd := oldLen - suffix
	newEnd := newLen - suffix
	switch {
	case offset <= prefix:
		return offset
	case offset >= oldEnd:
		return max(0, min(offset+(newLen-oldLen), newLen))
	default:
		return max(0, min(min(newEnd, max(prefix, offset)), newLen))
	}
}

// SetPanelLabel identifies an independently focused panel view. Outside the
// editing field, show the formatted version of every line.
func (e *Editor) SetPanelLabel(label string) {
	if e.panelLabel != label {
		e.panelLabel = label
		e.showSourceLine()
	}
}

// A tab rebuild must not take selection or IME ownership from a document panel.
func (e *Editor) panelOwner() *Editor {
	if e.shared != nil && e.shared.owner != nil && e.shared.owner.panelLabel != "" {
		return e.shared.owner
	}
	return nil
}
