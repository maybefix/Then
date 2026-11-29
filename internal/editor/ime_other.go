//go:build !windows

package editor

import "github.com/egoist/mygo/ui"

func (e *Editor) imeCaretBounds(_ ui.TextSnapshot, bounds ui.Rect, _, _ int) ui.Rect {
	return bounds
}
