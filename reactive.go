package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// appSignals holds domain-scoped reactive signals so each region of Then's UI
// stays retained and updates only when its own domain changes.
//
// In particular, typing, IME composition, caret movement, and scrolling inside
// the manuscript Editor repaint only the editor canvas and update only the
// status bar text binding — zero chrome, tab, tree, panel, or modal nodes are
// rebuilt.
type appSignals struct {
	ready       bool
	ctx         *ui.Context
	app         *ui.Signal[uint64] // screen mode, theme/scale, focusMode, active tab, split
	topbar      *ui.Signal[uint64] // topbar buttons, mode switcher, breadcrumbs
	tabs        *ui.Signal[uint64] // tab strip (list, active tab, dirty state, height)
	dock        *ui.Signal[uint64] // dock layout, panel open/close/minimize/resize/move
	panels      *ui.Signal[uint64] // interior of open panels (tree, outline, search, props, etc.)
	taskbar     *ui.Signal[uint64] // bottom panel toggle bar
	status      *ui.Signal[uint64] // status bar (save state, char count, toast, plugin items)
	adjLinks    *ui.Signal[uint64] // adjacent manuscript link pills (edge visibility only)
	split       *ui.Signal[uint64] // split-pane divider width
	modals      *ui.Signal[uint64] // dialogs, modals, palettes, prompts
	screen      *ui.Signal[uint64] // secondary screens (portal, setup, scopeHome, corkboard, canvas, export, checkpoint)
	wakeCancel  func()
	navDisabled bool
}

func (a *application) ensureSignals() {
	if a.ui.ready {
		return
	}
	a.ui.ready = true
	a.ui.app = ui.NewSignal(uint64(0))
	a.ui.topbar = ui.NewSignal(uint64(0))
	a.ui.tabs = ui.NewSignal(uint64(0))
	a.ui.dock = ui.NewSignal(uint64(0))
	a.ui.panels = ui.NewSignal(uint64(0))
	a.ui.taskbar = ui.NewSignal(uint64(0))
	a.ui.status = ui.NewSignal(uint64(0))
	a.ui.adjLinks = ui.NewSignal(uint64(0))
	a.ui.split = ui.NewSignal(uint64(0))
	a.ui.modals = ui.NewSignal(uint64(0))
	a.ui.screen = ui.NewSignal(uint64(0))
	if a.tabScroll == nil {
		a.tabScroll = ui.NewScrollState()
	}
	if a.treeScroll == nil {
		a.treeScroll = ui.NewScrollState()
	}
}

func bumpSig(sig *ui.Signal[uint64]) {
	if sig != nil {
		sig.Update(func(n uint64) uint64 { return n + 1 })
	}
}

func (a *application) bumpApp() {
	if !a.ui.ready {
		return
	}
	bumpSig(a.ui.app)
	bumpSig(a.ui.topbar)
	bumpSig(a.ui.tabs)
	bumpSig(a.ui.dock)
	bumpSig(a.ui.panels)
	bumpSig(a.ui.taskbar)
	bumpSig(a.ui.status)
	bumpSig(a.ui.adjLinks)
	bumpSig(a.ui.split)
	bumpSig(a.ui.screen)
}

func (a *application) bumpTopbar()   { bumpSig(a.ui.topbar) }
func (a *application) bumpTabs()     { bumpSig(a.ui.tabs) }
func (a *application) bumpDock()     { bumpSig(a.ui.dock); bumpSig(a.ui.taskbar) }
func (a *application) bumpPanels()   { bumpSig(a.ui.panels) }
func (a *application) bumpTaskbar()  { bumpSig(a.ui.taskbar) }
func (a *application) bumpStatus()   { bumpSig(a.ui.status) }
func (a *application) bumpAdjLinks() { bumpSig(a.ui.adjLinks) }
func (a *application) bumpSplit()    { bumpSig(a.ui.split) }
func (a *application) bumpModals() {
	bumpSig(a.ui.modals)
	if a.ui.ready {
		nav := a.navigationDisabled()
		if nav != a.ui.navDisabled {
			a.ui.navDisabled = nav
			a.bumpTopbar()
			a.bumpDock()
			a.bumpPanels()
			a.bumpScreen()
		}
	}
}
func (a *application) bumpScreen() { bumpSig(a.ui.screen) }

// bumpAll notifies every UI domain (used after broad state mutations or async completions).
func (a *application) bumpAll() {
	if !a.ui.ready {
		return
	}
	a.bumpApp()
	a.bumpModals()
}

// refreshUI is an alias for bumpAll for callers and tests that mutate application fields directly.
func (a *application) refreshUI() {
	a.applyAllEditorSettings()
	a.bumpAll()
}

func (a *application) anyTextWatchingPanelOpen() bool {
	return a.panels.outline.status == panelOpen ||
		a.panels.search.status == panelOpen ||
		a.panels.scene.status == panelOpen ||
		a.panels.connections.status == panelOpen ||
		a.panels.properties.status == panelOpen ||
		a.panels.proofread.status == panelOpen
}

// wireEditor connects an Editor's retained callbacks to fine-grained signals
// so typing/IME/scrolling never rebuilds unrelated UI trees.
func (a *application) wireEditor(tab *manuscriptTab) {
	if tab == nil || tab.editor == nil {
		return
	}
	ed := tab.editor
	wasDirty := ed.Dirty()
	lastStart, lastEnd := ed.EdgeVisibility()
	ed.OnChange = func() {
		a.trackEdits()
		a.runAutosaves()
		a.syncPluginHost()
		a.syncSession()
		a.bumpStatus()
		dirty := ed.Dirty()
		if dirty != wasDirty {
			wasDirty = dirty
			a.bumpTabs()
		}
		if a.anyTextWatchingPanelOpen() {
			a.bumpPanels()
		}
		if a.panels.search.status == panelOpen {
			a.search.bump()
		}
		if a.quickFindOpen {
			a.bumpModals()
		}
	}
	ed.OnCursorChange = func() {
		a.syncPluginHost()
		a.bumpStatus()
		if a.panels.outline.status == panelOpen || a.panels.scene.status == panelOpen {
			a.bumpPanels()
		}
		if a.continuous.open && a.currentEditingTab() == tab {
			if heading := a.continuousHeadingLine(tab); heading != a.continuous.activeHeading {
				a.continuous.activeHeading = heading
				a.bumpTopbar()
			}
		}
	}
	ed.OnScrollChange = func() {
		if a.settings.adjacentLinks {
			atStart, atEnd := ed.EdgeVisibility()
			if atStart != lastStart || atEnd != lastEnd {
				lastStart, lastEnd = atStart, atEnd
				a.bumpAdjLinks()
			}
		}
	}
	ed.OnFocusChange = func(focused bool) {
		if focused && !a.busy && a.besideTab() == tab {
			a.selectTab(tab)
			a.bumpApp()
		}
	}
	ed.OnNotice = func(_ string) {
		if notice := ed.TakeNotice(); notice != "" {
			a.showToast(notice)
		}
	}
	ed.OnRequest = func() {
		a.takeNotationRequests()
		a.takeTidyRequests()
		a.bumpModals()
	}
}

func (a *application) applyAllEditorSettings() {
	for _, tab := range a.allTrackedTabs() {
		if tab != nil && tab.editor != nil {
			a.applyTabSettings(tab)
		}
	}
	if beside := a.besideTab(); beside != nil && beside.editor != nil {
		a.applyTabSettings(beside)
	}
	a.applyMirrorSettings(a.active)
	for _, r := range a.references {
		if r.view != nil {
			a.applyTextPanelSettings(r)
		}
	}
	a.applySectionEditorSettings()
}

// scheduleWake runs autosaves/toasts/background timers on the UI thread after d.
func (a *application) scheduleWake(d time.Duration) {
	if a.wake != nil {
		a.wake(d)
		return
	}
	if a.ui.ctx != nil {
		if a.ui.wakeCancel != nil {
			a.ui.wakeCancel()
		}
		a.ui.wakeCancel = a.ui.ctx.After(d, func() {
			a.ui.wakeCancel = nil
			a.onWake()
		})
	}
}

func (a *application) onWake() {
	a.wakeAt = time.Time{}
	a.runAutosaves()
	a.finishOverwriteToast()
	a.syncSession()
	a.bumpStatus()
}

// bindField creates a *ui.Signal[T] initialized from *ptr that writes user
// changes back to *ptr and runs optional onChange callbacks via ui.Watch's
// untracked apply handler (safe for writing signals, zero vet warnings).
func bindField[T comparable](ptr *T, onChange ...func()) *ui.Signal[T] {
	sig := ui.NewSignal(*ptr)
	first := true
	ui.Watch(sig.Get, func(v, _ T) {
		if first {
			first = false
			return
		}
		if *ptr != v {
			*ptr = v
			for _, fn := range onChange {
				if fn != nil {
					fn()
				}
			}
		}
	})
	return sig
}

// bindFieldSynced is bindField that also pulls external writes to *ptr into
// the signal whenever rev changes, keeping retained TextInputs mounted without
// losing focus or caret position.
func bindFieldSynced[T comparable](ptr *T, rev *ui.Signal[uint64], onChange ...func()) *ui.Signal[T] {
	sig := bindField(ptr, onChange...)
	if rev != nil {
		first := true
		ui.Watch(rev.Get, func(_, _ uint64) {
			if first {
				first = false
				return
			}
			if cur := *ptr; sig.Peek() != cur {
				sig.Set(cur)
			}
		})
	}
	return sig
}

// bindDialogOpen binds a boolean dialog open flag to ui.DialogBase so Escape or
// backdrop dismissal clears *open and invokes onClose.
func bindDialogOpen(open *bool, onClose ...func()) *ui.Signal[bool] {
	sig := ui.NewSignal(*open)
	first := true
	ui.Watch(sig.Get, func(v, _ bool) {
		if first {
			first = false
			return
		}
		if *open != v {
			*open = v
			if !v {
				for _, fn := range onClose {
					if fn != nil {
						fn()
					}
				}
			}
		}
	})
	return sig
}

// styleHoverPressed returns Hover and Pressed style attributes applying attrs.
func styleHoverPressed(attrs ...s.Attr) s.Attr {
	return s.Of(s.Hover(attrs...), s.Pressed(attrs...))
}

// scrollState returns a persistent ScrollState for key so ScrollViews inside
// ui.Dynamic regions keep their scroll offset across rebuilds.
func (a *application) scrollState(key string) *ui.ScrollState {
	if a.scrollStates == nil {
		a.scrollStates = make(map[string]*ui.ScrollState)
	}
	st := a.scrollStates[key]
	if st == nil {
		st = ui.NewScrollState()
		a.scrollStates[key] = st
	}
	return st
}

// resetScrollStates drops cached ScrollStates matching prefix (e.g. when a
// modal closes or a view explicitly resets to the top).
func (a *application) resetScrollStates(prefix string) {
	for k := range a.scrollStates {
		if strings.HasPrefix(k, prefix) {
			delete(a.scrollStates, k)
		}
	}
}
