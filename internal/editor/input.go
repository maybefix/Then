package editor

import (
	"math"
	"strings"
	"thennative/internal/menuui"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/metrics"
	"thennative/internal/notation"
	"thennative/internal/vertical"
)

func (e *Editor) positionAt(x, y float32) vertical.Position {
	col, row := e.hit(x, y)
	return e.layout.Column(e.Text(), col).Position(row)
}

func (e *Editor) CaretLine() int { return e.Text().LineAt(e.selection().Caret) }

// JumpToLine moves to the start of a source line without editing the buffer.
func (e *Editor) JumpToLine(line int) {
	if e.marked != nil {
		return
	}
	start, _ := e.Text().LineRange(line)
	e.pending = nil
	e.preferredRow = -1
	e.move(vertical.Position{Index: start}, false, true)
	e.revealAfterResize = true
	e.Focus()
}

func (e *Editor) move(to vertical.Position, extend, reveal bool) {
	prevLine := e.CaretLine()
	if !extend {
		e.doc.Anchor = to.Index
	}
	e.doc.Caret, e.upstream = to.Index, to.Upstream
	e.tableColumn = to.TableColumn
	e.syncOpenFootnote()
	if !e.dragging && e.CaretLine() != prevLine {
		e.autoRenumberFootnotes(false)
	}
	if !e.dragging {
		e.showSourceLine()
	}
	if reveal {
		e.reveal()
	}
	e.repaint()
	if e.OnCursorChange != nil {
		e.OnCursorChange()
	}
}

func (e *Editor) handlePointer(ev ui.PointerEvent) {
	if e.paperStrip() && len(e.pages.starts) >= 2 && (ev.Kind == ui.PointerPress || e.dragging) {
		if e.dragging && ev.Kind == ui.PointerMove {
			e.panPaper(0, (min(0, ev.Y)+max(0, ev.Y-e.geometry.Height))*.35)
		}
		e.paperPage(e.paperAt(ev.X, ev.Y))
		e.scroll.offset = e.geometry.Scroll
		e.syncPageSig()
	}
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		e.sidenote.focusRequested = false
		e.claimSelection()
		e.sidenoteUnmarkText()
		e.beginLinkPress(ev)
		e.beginFootnotePress(ev)
		e.beginLinePress(ev)
		e.scroll.follow = caretFollow{}
		e.clearSuggest()
		e.UnmarkText()
		e.pending = nil
		e.dragging, e.dragStart, e.dragUpstream = true, e.doc.Selection, e.upstream
		e.dragTableColumn = e.tableColumn
		// A press starts drag tracking even for a simple click.
		e.cursorMotion.click = ev.Mods&ui.Shift == 0
		e.preferredRow = -1
		e.move(e.positionAt(ev.X, ev.Y), ev.Mods&ui.Shift != 0, false)
	case ui.PointerMove:
		if e.dragging {
			e.updateLinkPress(ev)
			e.updateFootnotePress(ev)
			point := e.geometry.BlockPoint(ev.X, ev.Y)
			e.setScroll(e.scroll.offset + (min(0, point)+max(0, point-e.geometry.BlockExtent()))*.35)
			e.move(e.positionAt(ev.X, ev.Y), true, false)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if (ev.Kind == ui.PointerCancel || ev.Button == 0) && e.dragging {
			canceled := ev.Kind == ui.PointerCancel
			if canceled {
				e.cursorMotion = caretMotion{}
				e.doc.Selection, e.upstream = e.dragStart, e.dragUpstream
				e.tableColumn = e.dragTableColumn
			} else {
				e.move(e.positionAt(ev.X, ev.Y), true, false)
			}
			e.updateLinkPress(ev)
			e.updateFootnotePress(ev)
			e.finishLinePress(ev, canceled)
			e.dragging = false
			before, _ := e.caret()
			block := e.geometry.LineStart(before)
			e.showSourceLine()
			if after, _ := e.caret(); e.scroll.center || block != e.geometry.LineStart(after) {
				e.reveal()
			} else {
				e.setScroll(e.scroll.offset)
			}
			e.finishLinkPress(ev, canceled)
			if e.SelectedLength() == 0 {
				e.finishFootnotePress(ev, canceled)
			}
			e.repaint()
		}
	}
}

func (e *Editor) handleScroll(ev ui.ScrollEvent) bool {
	if e.wheel(ev) {
		e.repaint()
		return true
	}
	return false
}

func (e *Editor) handleKey(ev ui.KeyEvent) bool {
	e.claimSelection()
	if e.key(ev) {
		e.repaint()
		return true
	}
	return false
}

// SetTextSelection implements ui.TextInputSelectionSetter.
func (e *Editor) SetTextSelection(r ui.TextInputRange) {
	e.claimSelection()
	e.UnmarkText()
	e.pending = nil
	a, b := document.RuneRange(e.Text(), r)
	e.doc.Anchor = a
	e.move(vertical.Position{Index: b}, true, true)
}

// Command handles Edit menu commands while the editor has focus.
func (e *Editor) Command(name string, run bool) bool {
	if e.sidenote.hadFocus {
		switch name {
		case "selectAll", "paste", "pasteAndMatchStyle", "delete":
			if !run {
				return e.activeSidenoteItem() != nil
			}
		case "copy", "cut":
			a, b := e.sidenote.sel.Range()
			if !run {
				return e.activeSidenoteItem() != nil && a < b
			}
		case "undo":
			if !run {
				return e.doc.CanUndo()
			}
		case "redo":
			if !run {
				return e.doc.CanRedo()
			}
		default:
			return false
		}
		e.claimSelection()
		ok := e.sidenoteCommand(name)
		if ok {
			e.repaint()
		}
		return ok
	}
	switch name {
	case "selectAll", "paste", "pasteAndMatchStyle", "delete":
		if !run {
			return true
		}
	case "copy", "cut":
		a, b := e.doc.Range()
		if !run {
			return a < b
		}
	case "undo":
		if !run {
			return e.doc.CanUndo()
		}
	case "redo":
		if !run {
			return e.doc.CanRedo()
		}
	default:
		return false
	}
	e.claimSelection()
	ok := e.command(name)
	if ok {
		e.repaint()
	}
	return ok
}

func (e *Editor) key(ev ui.KeyEvent) bool {
	extend := ev.Mods&ui.Shift != 0
	if ev.Mods == ui.Cmd || ev.Mods == ui.Cmd|ui.Shift {
		switch ev.Key {
		case ui.KeyA:
			return e.command("selectAll")
		case ui.KeyC:
			return e.command("copy")
		case ui.KeyX:
			return e.command("cut")
		case ui.KeyV:
			return e.command("paste")
		case ui.KeyZ:
			if extend {
				return e.command("redo")
			}
			return e.command("undo")
		case ui.KeyY:
			return e.command("redo")
		}
	}
	if e.marked != nil {
		if ev.Key == ui.KeyEscape && ev.Mods == 0 {
			e.cancelComposition()
			return true
		}
		return false
	}
	if e.formatKey(ev) {
		return true
	}
	if e.linkKey(ev) {
		return true
	}
	if ev.Mods&^(ui.Shift|ui.Cmd) != 0 {
		return false
	}
	if ev.Mods&ui.Cmd != 0 && (ev.Key == ui.KeyPageUp || ev.Key == ui.KeyPageDown) {
		return false
	}
	e.pending = nil
	inlineBack, inlineForward := ui.KeyUp, ui.KeyDown
	lineBack, lineForward := ui.KeyRight, ui.KeyLeft
	if e.geometry.Horizontal {
		inlineBack, inlineForward = ui.KeyLeft, ui.KeyRight
		lineBack, lineForward = ui.KeyUp, ui.KeyDown
	}
	switch ev.Key {
	case inlineBack, inlineForward:
		e.preferredRow = -1
		index := e.doc.Caret
		direction := 1
		if ev.Key == inlineBack {
			direction = -1
		}
		if a, b := e.doc.Range(); a != b && !extend {
			index = b
			if direction < 0 {
				index = a
			}
		} else {
			nextIdx := e.layout.Boundary(e.Text(), index, direction)
			if !extend && nextIdx == index && e.onBoundaryMove != nil {
				e.onBoundaryMove(direction, -1)
				return true
			}
			index = nextIdx
		}
		e.move(vertical.Position{Index: index}, extend, true)
	case lineBack, lineForward, ui.KeyPageUp, ui.KeyPageDown:
		column, row := e.caret()
		if e.preferredRow < 0 {
			e.preferredRow = row
		}
		delta := 1
		if ev.Key == lineBack || ev.Key == ui.KeyPageUp {
			delta = -delta
		}
		cols := e.layout.Columns()
		if !extend && e.onBoundaryMove != nil {
			if delta < 0 && column <= 0 {
				e.onBoundaryMove(-1, e.preferredRow)
				return true
			}
			if delta > 0 && column >= cols-1 {
				e.onBoundaryMove(1, e.preferredRow)
				return true
			}
		}
		next := column + delta
		if ev.Key == ui.KeyPageUp || ev.Key == ui.KeyPageDown {
			if e.geometry.Paged {
				e.updatePages()
				page := e.pages.pageOf(column)
				if !extend && e.onBoundaryMove != nil {
					if delta < 0 && page <= 0 {
						e.onBoundaryMove(-1, e.preferredRow)
						return true
					}
					if delta > 0 && page >= len(e.pages.starts)-2 {
						e.onBoundaryMove(1, e.preferredRow)
						return true
					}
				}
				target := max(0, min(page+delta, len(e.pages.starts)-2))
				from, _ := e.pageBodyRange(page)
				first, end := e.pageBodyRange(target)
				next = max(first, min(end-1, first+column-from))
				e.move(e.layout.Column(e.Text(), next).Position(e.preferredRow), extend, true)
				return true
			}
			g := e.geometry
			pitch := g.LinePitch(column)
			distance := max(pitch, g.BlockExtent()-pitch)
			target := g.LineStart(column) + distance
			if delta < 0 {
				// At a boundary, use the preceding line when paging backward.
				target = math.Nextafter32(g.LineStart(column+1)-distance, float32(math.Inf(-1)))
			}
			next = g.LineAt(target, cols)
			if next == column {
				next += delta
			}
		}
		next = max(0, min(next, cols-1))
		e.move(e.layout.Column(e.Text(), next).Position(e.preferredRow), extend, true)
	case ui.KeyHome, ui.KeyEnd:
		e.preferredRow = -1
		col, _ := e.caret()
		column := e.layout.Column(e.Text(), col)
		to := column.Position(0)
		if ev.Key == ui.KeyEnd {
			to = column.Position(len(column.Cells))
		}
		if ev.Mods&ui.Cmd != 0 {
			to = vertical.Position{}
			if ev.Key == ui.KeyEnd {
				to.Index = e.Text().Len()
			}
		}
		e.move(to, extend, true)
	case ui.KeyBackspace, ui.KeyDelete:
		backward := ev.Key == ui.KeyBackspace
		if backward && e.doc.Anchor == e.doc.Caret && e.doc.Caret > 0 && e.Text().Slice(e.doc.Caret-1, e.doc.Caret) == "\n" {
			e.cursorMotion.lineStep = -1
		}
		if ev.Mods&ui.Cmd == 0 && (e.joinAcrossFoldedComments(backward) || e.joinAcrossFoldedFootnotes(backward)) {
			return true
		}
		e.delete(backward)
	case ui.KeyEnter:
		if e.doc.Anchor == e.doc.Caret {
			e.cursorMotion.lineStep = 1
		}
		e.ReplaceText(nil, "\n")
	default:
		return false
	}
	return true
}

func (e *Editor) delete(backward bool) {
	a, b := e.doc.Range()
	if a == b {
		text := e.Text()
		if cluster := e.layout.ClusterStart(text, a); cluster < a {
			a, b = cluster, e.layout.Boundary(text, a, 1)
		} else if backward {
			a = e.layout.Boundary(text, a, -1)
		} else {
			b = e.layout.Boundary(text, b, 1)
		}
	}
	r := document.UTF16Range(e.Text(), a, b)
	e.ReplaceText(&r, "")
}

func (e *Editor) command(name string) bool {
	e.UnmarkText()
	e.pending = nil
	e.preferredRow = -1
	e.clearSuggest()
	switch name {
	case "selectAll":
		e.doc.Anchor = 0
		e.move(vertical.Position{Index: e.Text().Len()}, true, true)
	case "copy", "cut":
		a, b := e.doc.Range()
		if a < b {
			if e.ctx != nil {
				e.ctx.Clipboard().SetText(e.Text().Slice(a, b))
			}
			if name == "cut" {
				e.ReplaceText(nil, "")
			}
		}
	case "paste", "pasteAndMatchStyle":
		if e.ctx != nil {
			if text := e.ctx.Clipboard().Text(); text != "" {
				e.ReplaceText(nil, text)
				if strings.Contains(text, "[^") {
					e.autoRenumberFootnotes(true)
				}
			}
		}
	case "delete":
		e.delete(false)
	case "undo", "redo":
		begin := metrics.Now()
		apply := e.doc.Undo
		if name == "redo" {
			apply = e.doc.Redo
		}
		if change, changed := apply(); changed {
			e.tableColumn = 0
			e.sidenote.inUndoRedo = true
			e.changed(begin, change, true)
			e.sidenote.inUndoRedo = false
			e.syncAfterUndoRedo()
		}
	default:
		return false
	}
	return true
}

func (e *Editor) contextMenu(m *ui.Menu) {
	e.styleMenu(m)
	a, b := e.doc.Range()
	for _, item := range []struct {
		label, command string
		mods           ui.Modifiers
		key            ui.Key
		disabled       bool
	}{
		{"元に戻す", "undo", ui.Cmd, ui.KeyZ, !e.doc.CanUndo()},
		{"やり直す", "redo", ui.Cmd | ui.Shift, ui.KeyZ, !e.doc.CanRedo()},
		{},
		{"切り取り", "cut", ui.Cmd, ui.KeyX, a == b},
		{"コピー", "copy", ui.Cmd, ui.KeyC, a == b},
		{"貼り付け", "paste", ui.Cmd, ui.KeyV, false},
		{"すべて選択", "selectAll", ui.Cmd, ui.KeyA, false},
	} {
		if item.label == "" {
			m.Separator()
		} else {
			cmd := item.command
			menuui.Item(m, item.label).Shortcut(item.mods, item.key).Disabled(item.disabled).OnClick(func() {
				e.command(cmd)
				e.Focus()
			})
		}
	}
	// Then's context menu groups its notations (EditorContextMenu.tsx).
	m.Separator()
	wrap := e.CanWrapInline()
	m.Submenu("独自記法", func(m *ui.Menu) {
		e.styleMenu(m)
		menuui.Item(m, "ルビ...").Disabled(!wrap).Tooltip("[本文(rb,ルビ)]").OnClick(func() {
			e.RequestRuby()
		})
		menuui.Item(m, "縦中横").Disabled(!wrap).Tooltip("[本文(tcy)]").OnClick(func() {
			e.ToggleTcy()
		})
		menuui.Item(m, "圏点").Disabled(!wrap).Tooltip("[本文(em,goma)]").OnClick(func() {
			e.ToggleEmphasis(true)
		})
		menuui.Item(m, "脚注を挿入").Tooltip("[^1]").OnClick(func() {
			e.InsertFootnote()
			if e.SidenoteFocusActive() {
				e.RequestSidenoteFocus()
			}
		})
		menuui.Item(m, "改ページを挿入").Tooltip(notation.PageBreakMark).OnClick(e.InsertPageBreak)
		menuui.Item(m, "記法をクリア").Tooltip("選択範囲または行の独自記法を外します").OnClick(func() {
			e.ClearNotation()
		})
	})
	if fnID, isDef, ok := e.FootnoteAtCaret(); ok {
		id := fnID
		if isDef {
			menuui.Item(m, "脚注の参照位置へ移動").OnClick(func() { e.JumpToFootnoteReference(id) })
		} else {
			menuui.Item(m, "対応する脚注へ移動").OnClick(func() {
				e.JumpToFootnote(id)
				if e.SidenoteFocusActive() {
					e.RequestSidenoteFocus()
				}
			})
		}
	}
	m.Submenu("行の操作", func(m *ui.Menu) {
		e.styleMenu(m)
		menuui.Item(m, "文章方向...").Tooltip("[(al:start|center|end)]").OnClick(func() {
			e.RequestDirection()
		})
		menuui.Item(m, "原稿を整える...").OnClick(func() {
			e.RequestTidy()
		})
	})
	if e.extraContextMenu != nil {
		e.extraContextMenu(m)
	}
	if a != b && len(e.pluginMenuItems) > 0 {
		m.Submenu("プラグイン", func(m *ui.Menu) {
			e.styleMenu(m)
			for _, item := range e.pluginMenuItems {
				it := item
				menuui.Item(m, it.Label).OnClick(func() {
					if it.Run != nil {
						it.Run()
					}
				})
			}
		})
	}
}

func (e *Editor) styleMenu(m *ui.Menu) {
	if e.menuStyle != nil {
		e.menuStyle(m)
		return
	}
	menuui.Style(m)
}
