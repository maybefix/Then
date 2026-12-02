package main

import "github.com/egoist/mygo/ui"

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
		return
	}
	a.focusMode = !a.focusMode
	a.focusManuscript()
}

// leaveFocusMode matches Then 6b8766b's leaveEditorFocusMode.
func (a *application) leaveFocusMode() {
	if !a.focusMode {
		return
	}
	a.focusMode = false
	a.focusManuscript()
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
func (a *application) focusOverlay(c *ui.Context, colors writingPalette) {
	t := c.Theme()
	title := c.TitleBar()
	rightInset := float32(12)
	if !a.nativeFullscreen {
		rightInset += title.Right
	}
	blocked := a.navigationDisabled() || a.tablePalette.open || a.tablePalette.insert ||
		a.notation.open || a.tidy.open || a.prompt.open || a.themePickerOpen

	// Hover-revealed breadcrumbs at the top edge.
	topZone := ui.Box(c.Key("focus hover topbar")).Absolute().Top(0).Left(0).Right(0).ZIndex(22)
	if !blocked && (topZone.Hovered() || topZone.FocusWithin()) {
		topZone.Height(topbarHeight).Children(func() {
			ui.Row(c).Fill().Padding(0, rightInset+42, 0, title.Left+12).Gap(8).
				Background(t.Surface.Alpha(.92)).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).
				AlignItems(ui.Center).Children(func() {
				a.breadcrumbs(c, title.Left+rightInset+42)
			})
		})
	} else {
		topZone.Height(focusHoverStripHeight)
	}

	// Hover-revealed status bar at the bottom edge.
	bottomZone := ui.Box(c.Key("focus hover statusbar")).Absolute().Bottom(0).Left(0).Right(0).ZIndex(18)
	if !blocked && (bottomZone.Hovered() || bottomZone.FocusWithin()) {
		bottomZone.Height(statusbarHeight).Children(func() {
			a.statusbar(c, colors.status.Alpha(.92))
		})
	} else {
		bottomZone.Height(focusHoverStripHeight)
	}

	// Floating exit button (editorFocusExitButton).
	exitBtn := ui.ButtonBase(c.Key("focus exit button")).Absolute().Top(12).Right(rightInset).ZIndex(24).
		Role(ui.RoleButton).Label("通常表示に戻す").Tooltip("通常表示に戻す (Esc)").
		Size(32, 32).Radius(7).Border(1, t.Border).FocusRingOffset(-2).Disabled(a.busy)
	ink := t.TextMuted
	if exitBtn.Hovered() || exitBtn.Focused() || exitBtn.Pressed() {
		exitBtn.Background(t.Surface).Opacity(1)
		ink = t.Text
	} else {
		exitBtn.Background(t.Surface.Alpha(.82)).Opacity(.52)
	}
	exitBtn.Children(func() {
		ui.Icon(c, writingIcons["fullscreenExit"]).Size(17, 17).TextColor(ink)
	})
	if exitBtn.Clicked() {
		a.leaveFocusMode()
	}
}
