package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Then's showWorkspacePaths (プロジェクト切替にパスを表示): on by default, the
// project switcher and the palette show where each work is; off, only
// names and kinds.
func TestShowWorkspacePaths(t *testing.T) {
	t.Setenv("THEN_NATIVE_NO_SYSTEM_TRASH", "1")
	mode := portalModes[0]
	fx := newSessionFixture(t)
	h := startSessionWork(t, mode, fx)
	other := workspaceRecord{Path: `C:\works\別の作品`, Name: "別の作品", LastOpenedAt: 1}
	h.app.state.RecentWorkspaces = append(h.app.state.RecentWorkspaces, other)
	h.view.Frame()

	h.click("プロジェクトを切り替え")
	h.find("プロジェクトを検索")
	if !h.view.HasText(fx.work) || !h.view.HasText(other.Path) {
		t.Fatal("the switcher does not show the paths")
	}
	saveSettingsPNG(t, h.view, "go-workspace-switcher-paths.png")
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()

	h.click("設定")
	h.click("ファイルと起動")
	saveSettingsPNG(t, h.view, "go-file-settings.png")
	h.click("プロジェクト切替にパスを表示")
	if h.app.showWorkspacePaths() || h.app.state.settingBool("showWorkspacePaths", true) {
		t.Fatal("the setting did not turn off")
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()
	// Saved under Then's key with the other settings.
	if settings, _ := rawState(t, fx.statePath)["settings"].(map[string]any); settings["showWorkspacePaths"] != false {
		t.Fatalf("stored settings %v", settings)
	}

	h.click("プロジェクトを切り替え")
	h.find("プロジェクトを検索")
	if h.view.HasText(fx.work) || h.view.HasText(other.Path) || !h.view.HasText("別の作品") {
		t.Fatal("the switcher still shows the paths")
	}
	h.view.Key(0, ui.KeyEscape)
	h.view.Frame()

	h.view.Key(ui.Cmd, ui.KeyP)
	h.view.Type("別の作品")
	h.view.Frame()
	if h.view.HasText(other.Path) || !h.view.HasText("プロジェクトを開く: 別の作品") {
		t.Fatal("the palette still shows the path")
	}
}
