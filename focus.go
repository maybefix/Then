package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const focusHoverStripHeight = 7

// inWriteMode reports whether the editor writing screen (where focus mode is
// available) is currently shown.
func (a *application) inWriteMode() bool {
	return !a.portalOpen() && a.checkpoints.studio == nil && a.exportStudio == nil && !a.home.canvas && !a.corkboard.open && !a.plugins.screenOpen
}

// toggleFocusMode matches Then 6b8766b's toggleEditorFocusMode.
func (a *application) toggleFocusMode() {
	if !a.inWriteMode() {
		a.focusMode = false
		a.bumpApp()
		return
	}
	a.focusMode = !a.focusMode
	a.focusManuscript()
	a.bumpApp()
}

// leaveFocusMode matches Then 6b8766b's leaveEditorFocusMode.
func (a *application) leaveFocusMode() {
	if !a.focusMode {
		return
	}
	a.focusMode = false
	a.focusManuscript()
	a.bumpApp()
}

// syncNativeFullscreen mirrors Then 6b8766b's App.tsx effect for
// isEditorFocusMode && settings.focusModeUsesNativeFullscreen: when entering
// native fullscreen from a maximized window, unmaximize first and restore
// maximized after leaving fullscreen.
func (a *application) syncNativeFullscreen() {
	want := a.focusMode && a.focusNativeFullscreen
	if want == a.nativeFullscreen {
		return
	}
	a.nativeFullscreen = want
	if a.setNativeFullscreen != nil {
		a.setNativeFullscreen(want)
		return
	}
	if a.window == nil {
		return
	}
	if want {
		if a.window.IsMaximized() {
			a.restoreMaximized = true
			a.window.Unmaximize()
		}
		a.window.SetFullScreen(true)
		return
	}
	a.window.SetFullScreen(false)
	if a.restoreMaximized {
		a.restoreMaximized = false
		a.window.Maximize()
	}
}

func (a *application) exitNativeFullscreenOnClose() {
	if !a.nativeFullscreen {
		return
	}
	a.focusMode = false
	a.syncNativeFullscreen()
}

// focusOverlay renders the focus mode chrome overlays from Then 6b8766b's
// focusProofread.css:
//   - floating top-right exit button ("通常表示に戻す")
//   - top 7 DIP hover strip revealing the breadcrumbs bar
//   - bottom 7 DIP hover strip revealing the status bar
func (a *application) focusOverlay(colors writingPalette) {
	c := ui.Current()
	titleBar := c.TitleBar()
	rightInset := func() float32 {
		r := float32(12)
		if !a.nativeFullscreen {
			r += titleBar.Get().Right
		}
		return r
	}
	blocked := func() bool {
		_ = a.ui.modals.Get()
		_ = a.ui.app.Get()
		return a.navigationDisabled() || a.tablePalette.open || a.tablePalette.insert ||
			a.notation.open || a.tidy.open || a.prompt.open || a.themePickerOpen
	}

	// Hover-revealed breadcrumbs at the top edge.
	topHovered := ui.NewSignal(false)
	var topZone ui.Element
	topOpen := func() bool {
		return !blocked() && (topHovered.Get() || (topZone.Valid() && topZone.FocusWithin()))
	}
	topZone = ui.Box().Key("focus hover topbar").
		OnHover(func(in bool) { topHovered.Set(in) }).
		Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.ZIndex(22),
			s.Dynamic(func() s.Attr {
				if topOpen() {
					return s.Height(topbarHeight)
				}
				return s.Height(focusHoverStripHeight)
			}),
		).
		Ref(&topZone)
	topZone.Children(func() {
		ui.Show(topOpen, func() {
			ui.Dynamic(func() {
				_ = a.ui.topbar.Get()
				title := titleBar.Get()
				ri := rightInset()
				ui.Row().Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Padding(0, ri+42, 0, title.Left+12), s.Gap(8),
					s.Background(s.Palette.Surface.Alpha(.92)),
					s.BorderColor(s.Palette.Border), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0),
				).Children(func() {
					a.breadcrumbs(title.Left+ri+42, false)
				})
			})
		})
	})

	// Hover-revealed status bar at the bottom edge.
	bottomHovered := ui.NewSignal(false)
	var bottomZone ui.Element
	bottomOpen := func() bool {
		return !blocked() && (bottomHovered.Get() || (bottomZone.Valid() && bottomZone.FocusWithin()))
	}
	bottomZone = ui.Box().Key("focus hover statusbar").
		OnHover(func(in bool) { bottomHovered.Set(in) }).
		Style(
			s.Position(s.Absolute), s.Bottom(0), s.Left(0), s.Right(0), s.ZIndex(18),
			s.Dynamic(func() s.Attr {
				if bottomOpen() {
					return s.Height(statusbarHeight)
				}
				return s.Height(focusHoverStripHeight)
			}),
		).
		Ref(&bottomZone)
	bottomZone.Children(func() {
		ui.Show(bottomOpen, func() {
			a.statusbar()
		})
	})

	// Floating exit button (editorFocusExitButton).
	ui.ButtonBase().Key("focus exit button").
		Role(ui.RoleButton).Label("通常表示に戻す").Tooltip("通常表示に戻す (Esc)").
		FocusRingOffset(-2).Disabled(func() bool { _ = a.ui.app.Get(); return a.busy }).
		Style(
			s.Position(s.Absolute), s.Top(12), s.Dynamic(func() s.Attr { return s.Right(rightInset()) }),
			s.ZIndex(24), s.Width(32), s.Height(32), buttonRadius(7),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Background(s.Palette.Surface.Alpha(.82)), s.Opacity(.52), s.TextColor(s.Palette.TextMuted),
			s.Hover(s.Background(s.Palette.Surface), s.Opacity(1), s.TextColor(s.Palette.Text)),
			s.Focused(s.Background(s.Palette.Surface), s.Opacity(1), s.TextColor(s.Palette.Text)),
			s.Pressed(s.Background(s.Palette.Surface), s.Opacity(1), s.TextColor(s.Palette.Text)),
		).
		Children(func() {
			ui.Icon(writingIcons["fullscreenExit"]).Style(s.Width(17), s.Height(17))
		}).
		OnClick(func() {
			a.leaveFocusMode()
		})
}
