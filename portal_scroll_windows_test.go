package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestStartupPortalFixedLeftAndScrollableRecentList(t *testing.T) {
	fx := newPortalFixture(t)
	var records []workspaceRecord
	for i := 1; i <= 12; i++ {
		workPath := filepath.Join(fx.library, fmt.Sprintf("作品_%02d", i))
		writePortalTree(t, workPath, map[string]string{
			".then/project.json": `{"schemaVersion":1}`,
			"本文.txt":             fmt.Sprintf("# 作品%02d\n本文。\n", i),
		})
		records = append(records, workspaceRecord{
			Path:         workPath,
			Name:         fmt.Sprintf("作品_%02d", i),
			LastOpenedAt: portalNow.Add(-time.Duration(i) * time.Hour).UnixMilli(),
			Library:      &recordLibrary{Name: "試料ライブラリ", Role: "project"},
		})
	}
	state := appState{
		LastWorkspacePath: records[0].Path,
		RecentWorkspaces:  records,
	}

	h := newPortalHarness(t, portalModes[0], fx, state)
	h.view.Frame()

	saveShot := func(name string) {
		dir := os.Getenv("THEN_PORTAL_SPLIT_SHOTS")
		if dir == "" {
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		encodeErr := png.Encode(f, h.view.Image())
		if closeErr := f.Close(); encodeErr != nil || closeErr != nil {
			t.Fatalf("save %s: %v %v", name, encodeErr, closeErr)
		}
	}

	saveShot("go-portal-many-top.png")

	headingBefore := h.box("執筆するライブラリか作品を選んでください。")
	continueBefore := h.box("前回の執筆を続ける 作品_01")
	migrateBefore := h.box("Tauri 版から引き継ぐ…")
	recentHeadingBefore := h.box("最近のライブラリ・プロジェクト")
	firstCardBefore := h.box("作品_01 前回 試料ライブラリ " + records[0].Path + " 1時間前")
	lastCardBefore := h.box("作品_12 試料ライブラリ " + records[11].Path + " 12時間前")

	// All left-column action buttons must fit cleanly above the footer (height 680 - footer 54 = 626).
	footerTop := float32(portalModes[0].height - portalFooterHeight)
	if migrateBefore.Y+migrateBefore.H > footerTop {
		t.Fatalf("left action button clipped by footer: bottom=%.1f footerTop=%.1f", migrateBefore.Y+migrateBefore.H, footerTop)
	}
	// The 12th item should initially be below the visible viewport.
	if lastCardBefore.Y < footerTop {
		t.Fatalf("expected 12th item to overflow below footerTop %.1f, got Y=%.1f", footerTop, lastCardBefore.Y)
	}

	// Wheel-scroll over the right-hand recent list.
	scrollX := recentHeadingBefore.X + recentHeadingBefore.W/2
	scrollY := firstCardBefore.Y + 80
	for i := 0; i < 16; i++ {
		h.view.Scroll(ui.Point{X: scrollX, Y: scrollY}, 0, 60)
		h.view.Frame()
	}

	saveShot("go-portal-many-scrolled.png")

	headingAfter := h.box("執筆するライブラリか作品を選んでください。")
	continueAfter := h.box("前回の執筆を続ける 作品_01")
	migrateAfter := h.box("Tauri 版から引き継ぐ…")
	recentHeadingAfter := h.box("最近のライブラリ・プロジェクト")
	firstCardAfter := h.box("作品_01 前回 試料ライブラリ " + records[0].Path + " 1時間前")
	lastCardAfter := h.box("作品_12 試料ライブラリ " + records[11].Path + " 12時間前")

	// Left side and right section header must stay completely fixed.
	if headingAfter.Y != headingBefore.Y || continueAfter.Y != continueBefore.Y || migrateAfter.Y != migrateBefore.Y {
		t.Fatalf("left side moved while scrolling right list: heading %.1f->%.1f continue %.1f->%.1f migrate %.1f->%.1f",
			headingBefore.Y, headingAfter.Y, continueBefore.Y, continueAfter.Y, migrateBefore.Y, migrateAfter.Y)
	}
	if recentHeadingAfter.Y != recentHeadingBefore.Y {
		t.Fatalf("recent heading moved while scrolling list: %.1f->%.1f", recentHeadingBefore.Y, recentHeadingAfter.Y)
	}

	// Right list must have scrolled upward so the 12th item is now comfortably visible and clickable.
	if firstCardAfter.Y >= firstCardBefore.Y-100 {
		t.Fatalf("recent list did not scroll: first card Y %.1f -> %.1f", firstCardBefore.Y, firstCardAfter.Y)
	}
	if lastCardAfter.Y+lastCardAfter.H > footerTop {
		t.Fatalf("12th card still below footer after scroll: bottom=%.1f footerTop=%.1f", lastCardAfter.Y+lastCardAfter.H, footerTop)
	}

	// Clicking the scrolled-in 12th workspace opens it.
	h.view.ClickAt(ui.Point{X: lastCardAfter.X + lastCardAfter.W/2, Y: lastCardAfter.Y + lastCardAfter.H/2})
	h.settle()
	if h.app.portalOpen() {
		t.Fatal("clicking 12th workspace did not leave portal")
	}
	if h.app.project == nil || !samePath(h.app.project.Path, records[11].Path) {
		t.Fatalf("opened project = %v, want %s", h.app.project, records[11].Path)
	}

	// Also capture dark theme wide portal with many items if requested.
	if os.Getenv("THEN_PORTAL_SPLIT_SHOTS") != "" {
		darkMode := portalModes[0]
		darkMode.theme = "ダーク"
		hDark := newPortalHarness(t, darkMode, fx, state)
		hDark.view.Frame()
		f, err := os.Create(filepath.Join(os.Getenv("THEN_PORTAL_SPLIT_SHOTS"), "go-portal-many-dark.png"))
		if err != nil {
			t.Fatal(err)
		}
		_ = png.Encode(f, hDark.view.Image())
		_ = f.Close()
	}
}
