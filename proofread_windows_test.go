//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/proofread"
)

func writeProofreadShot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := filepath.Join(".tmp", "proofread-20261130")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProofreadPanelIssuesRulesAndDictionary(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.RemoveAll(fx.work); err != nil {
		t.Fatal(err)
	}

	sampleBody := strings.Join([]string{
		"# 校正の試料",
		"映画が見れた。まず最初に確認する。",
		"「こんにちは。」彼女は言った…暑いスープを飲み、品質保障を確かめた。",
		"魔道を使う｜橘沙耶《さやか》と｜黒崎怜《くろさきれい》がアルカナとアルカナを調べた。",
	}, "\n")

	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{
  "schemaVersion": 1,
  "qaUnknown": {"keep": true},
  "order": {".": ["01-校正試料.md"]},
  "proofreadTerms": [
    {
      "id": "term-seed-1",
      "surface": "魔導",
      "reading": "まどう",
      "kind": "term",
      "variants": ["魔道"],
      "note": "作中用語",
      "policy": "unify",
      "createdAt": 1000,
      "updatedAt": 1000
    },
    {
      "id": "term-seed-2",
      "surface": "橘沙耶",
      "reading": "たちばなさや",
      "kind": "person",
      "variants": ["橘紗耶"],
      "note": "主人公",
      "policy": "both",
      "createdAt": 1000,
      "updatedAt": 1000
    }
  ]
}`,
		"01-校正試料.md": "---\ntitle: 校正試料\n---\n" + sampleBody,
	})

	fx.first = filepath.Join(fx.work, "01-校正試料.md")
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}

	// Open 校正 panel from panel launcher.
	h.click("パネル一覧")
	h.click("校正を開く")
	h.view.Frame()
	if !h.view.HasText("校正中…") {
		t.Fatal("expected scanning indicator before debounce elapses")
	}

	// Advance past 320ms debounce.
	h.view.Advance(350 * time.Millisecond)
	h.view.Frame()
	if h.view.HasText("校正中…") {
		t.Fatal("scan did not finish after debounce")
	}
	if len(h.app.proofread.result.Issues) < 6 {
		t.Fatalf("expected >= 6 issues, got %d: %+v", len(h.app.proofread.result.Issues), h.app.proofread.result.Issues)
	}
	writeProofreadShot(t, "proofread-issues-light", h.view.Image())

	// Clicking an issue jumps to and selects that exact range in the editor.
	firstIssue := h.app.proofread.result.Issues[0]
	h.click(firstIssue.RuleName + " " + firstIssue.Excerpt.Match)
	h.view.Frame()
	writeProofreadShot(t, "proofread-issues-selected-light", h.view.Image())
	sel := h.app.active.editor.Selection()
	if sel.Range.Start != firstIssue.UTF16From || sel.Range.End != firstIssue.UTF16To {
		t.Fatalf("jump selection = %+v, want [%d,%d)", sel.Range, firstIssue.UTF16From, firstIssue.UTF16To)
	}

	// Replace first replaceable issue (見れた -> 見られた).
	h.click("→ 見られた")
	h.view.Advance(350 * time.Millisecond)
	h.view.Frame()
	if !strings.Contains(h.app.active.editor.Text().String(), "映画が見られた。") {
		t.Fatalf("replacement did not apply: %s", h.app.active.editor.Text().String())
	}
	if h.app.toast != "「見られた」に置き換えました" {
		t.Fatalf("unexpected toast %q", h.app.toast)
	}

	// Ignore an issue and verify .then/project.json persists proofreadIgnored + unknown keys.
	beforeCount := len(h.app.proofread.result.Issues)
	targetIgnore := h.app.proofread.result.Issues[0]
	h.click("無視")
	h.view.Frame()
	if !h.view.HasText("無視した指摘 1件") {
		t.Fatal("ignored toggle missing after ignoring issue")
	}
	projRaw, err := os.ReadFile(filepath.Join(fx.work, ".then", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var projObj map[string]any
	if err := json.Unmarshal(projRaw, &projObj); err != nil {
		t.Fatal(err)
	}
	if projObj["qaUnknown"] == nil {
		t.Fatalf("project.json lost qaUnknown: %s", projRaw)
	}
	ignoredMap, ok := projObj["proofreadIgnored"].(map[string]any)
	if !ok || ignoredMap["01-校正試料.md"] == nil {
		t.Fatalf("proofreadIgnored missing in project.json: %s", projRaw)
	}

	// Scroll down inside the proofread panel to reach "無視した指摘 1件", then restore.
	panelBox := h.panelBox("校正")
	cx, cy := panelBox.X+panelBox.W/2, panelBox.Y+panelBox.H/2
	for i := 0; i < 8; i++ {
		h.view.Scroll(ui.Point{X: cx, Y: cy}, 0, 240)
		h.view.Frame()
		if r, ok := h.view.Find("無視した指摘 1件"); ok && r.Y >= panelBox.Y+60 && r.Y+r.H <= panelBox.Y+panelBox.H {
			break
		}
	}
	h.click("無視した指摘 1件")
	h.view.Scroll(ui.Point{X: cx, Y: cy}, 0, 240)
	h.view.Frame()
	h.click("戻す")
	h.view.Frame()
	if h.view.HasText("無視した指摘") {
		t.Fatal("ignored section remained after restoring")
	}
	if len(h.app.proofread.result.Issues) != beforeCount || targetIgnore.Key == "" {
		t.Fatalf("issues changed unexpectedly after restore")
	}

	// Scroll back to top of proofread panel, then add term from first issue card ("辞書" RoleButton -> "辞書に追加").
	h.view.Scroll(ui.Point{X: cx, Y: cy}, 0, -2000)
	h.view.Frame()
	dictCardBtn, ok := h.view.AccessByRole(ui.RoleButton, "辞書")
	if !ok {
		t.Fatal("issue card 辞書 button missing")
	}
	h.view.ClickAt(ui.Point{X: dictCardBtn.Bounds.X + dictCardBtn.Bounds.W/2, Y: dictCardBtn.Bounds.Y + dictCardBtn.Bounds.H/2})
	h.view.Frame()
	if !h.view.HasText("辞書に追加") {
		t.Fatal("inline add-to-dictionary form did not open")
	}
	h.click("辞書に追加")
	h.view.Advance(350 * time.Millisecond)
	h.view.Frame()
	if !strings.Contains(h.app.proofread.termNotice, "このプロジェクトの辞書に追加しました") {
		t.Fatalf("termNotice = %q", h.app.proofread.termNotice)
	}

	// Switch to ルール tab, expand a source and capture PNG.
	ruleTab, ok := h.view.AccessByRole(ui.RoleTab, "ルール")
	if !ok {
		t.Fatal("ルール tab missing")
	}
	h.view.ClickAt(ui.Point{X: ruleTab.Bounds.X + ruleTab.Bounds.W/2, Y: ruleTab.Bounds.Y + ruleTab.Bounds.H/2})
	h.view.Frame()
	h.click("出典: 国語に関する世論調査")
	h.view.Frame()
	if !h.view.HasText("出典を閉じる") {
		t.Fatal("rule source did not expand")
	}
	writeProofreadShot(t, "proofread-rules-light", h.view.Image())

	// Toggle a rule and verify settings.proofread persists to app-state.json.
	h.click("話し言葉の混入")
	h.view.Frame()
	if !slices.Contains(h.app.proofread.settings.DisabledRules, "colloquial") {
		t.Fatalf("disabledRules = %v", h.app.proofread.settings.DisabledRules)
	}
	reloadedState, err := loadAppState(fx.statePath)
	if err != nil {
		t.Fatal(err)
	}
	rawProof, ok := reloadedState.settings["proofread"]
	if !ok {
		t.Fatal("settings.proofread missing in app-state.json")
	}
	var restored proofread.Settings
	if err := json.Unmarshal(rawProof, &restored); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(restored.DisabledRules, "colloquial") {
		t.Fatalf("reloaded settings.proofread = %+v", restored)
	}

	// Switch to 辞書 tab and collect candidates from manuscript.
	dictTab, ok := h.view.AccessByRole(ui.RoleTab, "辞書")
	if !ok {
		t.Fatal("辞書 tab missing")
	}
	h.view.ClickAt(ui.Point{X: dictTab.Bounds.X + dictTab.Bounds.W/2, Y: dictTab.Bounds.Y + dictTab.Bounds.H/2})
	h.view.Frame()
	h.click("原稿から候補を出す")
	h.view.Frame()
	if !h.view.HasText("黒崎怜") || !h.view.HasText("アルカナ") {
		t.Fatalf("expected candidates 黒崎怜 and アルカナ; got %+v", h.app.proofread.candidates)
	}
	h.view.Scroll(ui.Point{X: cx, Y: cy}, 0, 220)
	h.view.Frame()
	writeProofreadShot(t, "proofread-dict-bulk-light", h.view.Image())

	// Register picked candidate (ruby candidate 黒崎怜 is pre-picked).
	h.click("選んだ1語を登録")
	h.view.Frame()
	if h.app.proofread.dictMode != "list" {
		t.Fatalf("expected list mode after candidate registration, got %q", h.app.proofread.dictMode)
	}
	if !slices.ContainsFunc(h.app.proofread.projectTerms, func(tm proofread.Term) bool { return tm.Surface == "黒崎怜" }) {
		t.Fatalf("黒崎怜 not added to projectTerms: %+v", h.app.proofread.projectTerms)
	}

	// Test export & import dictionary file via mocked dialogs.
	exportPath := filepath.Join(t.TempDir(), "dict.txt")
	h.app.showSaveDialog = func(mygo.SaveDialogOptions) (string, error) { return exportPath, nil }
	h.app.showOpenDialog = func(mygo.OpenDialogOptions) ([]string, error) { return []string{exportPath}, nil }

	h.click("一括入力")
	h.view.Frame()
	h.view.Scroll(ui.Point{X: cx, Y: cy}, 0, 240)
	h.view.Frame()
	h.click("ファイルへ保存")
	h.view.Frame()
	exportedBytes, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(exportedBytes), "黒崎怜\tくろさきれい") {
		t.Fatalf("exported dictionary missing 黒崎怜: %s", exportedBytes)
	}

	// Write a new term to the file and import it.
	if err := os.WriteFile(exportPath, []byte("エルディア\tえるでぃあ\t地名\t守る\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.click("ファイルから読み込む")
	h.view.Frame()
	if !slices.ContainsFunc(h.app.proofread.projectTerms, func(tm proofread.Term) bool { return tm.Surface == "エルディア" }) {
		t.Fatalf("エルディア not imported: %+v", h.app.proofread.projectTerms)
	}

	// Open inline editor in list mode, move term to global, and capture dark mode screenshot.
	h.app.theme = "ダーク"
	h.app.refreshUI()
	h.view.Frame()
	h.view.Scroll(ui.Point{X: cx, Y: cy}, 0, -2000)
	h.view.Frame()
	h.click("魔導")
	h.view.Scroll(ui.Point{X: cx, Y: cy}, 0, 260)
	h.view.Frame()
	if !h.view.HasText("共通へ移す") {
		t.Fatal("inline term editor did not open")
	}
	writeProofreadShot(t, "proofread-dict-list-dark", h.view.Image())

	h.click("共通へ移す")
	h.view.Frame()
	if !slices.ContainsFunc(h.app.proofread.globalTerms, func(tm proofread.Term) bool { return tm.Surface == "魔導" }) {
		t.Fatalf("魔導 not moved to globalTerms: %+v", h.app.proofread.globalTerms)
	}
	reloadedState, err = loadAppState(fx.statePath)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(reloadedState.ProofreadTerms, func(tm proofread.Term) bool { return tm.Surface == "魔導" }) {
		t.Fatalf("global proofreadTerms not saved to app-state.json: %+v", reloadedState.ProofreadTerms)
	}

	// Narrow dark screenshot of issues tab.
	h.app.proofread.view = "issues"
	h.app.proofread.settings.DisabledRules = nil
	h.app.proofread.invalidateProofreadScan()
	narrow := ui.NewTester(h.app.view, 540, 520)
	narrow.SetScale(1.25)
	narrow.Frame()
	narrow.Advance(350 * time.Millisecond)
	narrow.Frame()
	writeProofreadShot(t, "proofread-issues-narrow-dark", narrow.Image())
}

func TestProofreadIgnoredRetargetOnRenameAndDelete(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.RemoveAll(fx.work); err != nil {
		t.Fatal(err)
	}
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{
  "schemaVersion": 1,
  "order": {".": ["01-旧名.md", "02-残り.md"]},
  "proofreadIgnored": {
    "01-旧名.md": ["colloquial:0:見れた"],
    "02-残り.md": ["redundancy:0:まず最初に"]
  }
}`,
		"01-旧名.md": "映画が見れた。\n",
		"02-残り.md": "まず最初に確認する。\n",
	})

	fx.first = filepath.Join(fx.work, "01-旧名.md")
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()

	// Rename 01-旧名.md -> 01-新名.md
	h.app.renameEntry(filepath.Join(fx.work, "01-旧名.md"), "01-旧名.md", false, "01-新名.md")
	if _, oldExists := h.app.proofread.ignored["01-旧名.md"]; oldExists {
		t.Fatalf("old key still in memory ignored: %+v", h.app.proofread.ignored)
	}
	if got := h.app.proofread.ignored["01-新名.md"]; len(got) != 1 || got[0] != "colloquial:0:見れた" {
		t.Fatalf("renamed key missing in memory ignored: %+v", h.app.proofread.ignored)
	}
	diskIgnored, err := document.LoadProjectProofreadIgnored(fx.work)
	if err != nil {
		t.Fatal(err)
	}
	if _, oldExists := diskIgnored["01-旧名.md"]; oldExists || len(diskIgnored["01-新名.md"]) != 1 {
		t.Fatalf("disk proofreadIgnored not retargeted: %+v", diskIgnored)
	}

	// Delete 01-新名.md
	h.app.deleteEntry(filepath.Join(fx.work, "01-新名.md"), "01-新名.md")
	if _, exists := h.app.proofread.ignored["01-新名.md"]; exists {
		t.Fatalf("deleted key still in memory ignored: %+v", h.app.proofread.ignored)
	}
	diskIgnored, err = document.LoadProjectProofreadIgnored(fx.work)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := diskIgnored["01-新名.md"]; exists || len(diskIgnored["02-残り.md"]) != 1 {
		t.Fatalf("disk proofreadIgnored not cleaned on delete: %+v", diskIgnored)
	}
}

func TestProofreadPanelScrollRetainedWorkBudget(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.RemoveAll(fx.work); err != nil {
		t.Fatal(err)
	}

	var lines []string
	lines = append(lines, "# 校正スクロール性能試料")
	for i := 0; i < 12; i++ {
		lines = append(lines, "映画が見れた。まず最初に確認する。暑いスープを飲み、品質保障を確かめた。")
	}
	writePortalTree(t, fx.work, map[string]string{
		".then/project.json": `{"schemaVersion": 1, "order": {".": ["01-スクロール試料.md"]}}`,
		"01-スクロール試料.md":      strings.Join(lines, "\n") + "\n",
	})

	fx.first = filepath.Join(fx.work, "01-スクロール試料.md")
	h := startSessionWork(t, portalModes[0], fx)
	h.view.Frame()
	if _, ok := h.view.AccessNamed("ファイル・見出しパネルを閉じる"); ok {
		h.click("ファイル・見出しパネルを閉じる")
	}

	h.click("パネル一覧")
	h.click("校正を開く")
	h.view.Frame()
	h.view.Advance(350 * time.Millisecond)
	h.view.Frame()
	h.view.Frame()

	issueCount := len(h.app.proofread.result.Issues)
	if issueCount < 36 {
		t.Fatalf("expected >= 36 issues, got %d", issueCount)
	}

	panelBox := h.panelBox("校正")
	cx, cy := panelBox.X+panelBox.W/2, panelBox.Y+panelBox.H/2
	pt := ui.Point{X: cx, Y: cy}

	before := h.view.Stats()
	start := time.Now()
	for i := 0; i < 8; i++ {
		h.view.MoveTo(ui.Point{X: cx, Y: cy + float32(i%3)*12})
		h.view.Scroll(pt, 0, 120)
		h.view.Frame()
	}
	elapsed := time.Since(start)
	after := h.view.Stats()

	made := after.Made - before.Made
	scrollY := h.app.proofread.bodyScroll.Y()
	t.Logf("proofread scroll (%d issues, 8 steps): Made=%d Measured=%d Arranged=%d Painted=%d Reused=%d scrollY=%.1f elapsed=%v",
		issueCount,
		made,
		after.Measured-before.Measured,
		after.Arranged-before.Arranged,
		after.Painted-before.Painted,
		after.Reused-before.Reused,
		scrollY,
		elapsed,
	)

	if scrollY <= 0 {
		t.Fatalf("expected proofread panel to scroll down, got scrollY=%.1f", scrollY)
	}
	if made != 0 {
		t.Fatalf("scrolling proofread panel rebuilt %d UI nodes (want 0)", made)
	}

	// Verify scroll position is preserved across panel rebuilds (e.g. bumpPanels / selection change).
	h.app.bumpPanels()
	h.view.Frame()
	if got := h.app.proofread.bodyScroll.Y(); got != scrollY {
		t.Fatalf("scrollY after bumpPanels = %.1f, want %.1f", got, scrollY)
	}
	shotDir := filepath.Join(".tmp", "proofread-scroll-20261211")
	if err := os.MkdirAll(shotDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var shotBuf bytes.Buffer
	if err := png.Encode(&shotBuf, h.view.Image()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shotDir, "proofread-scroll.png"), shotBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	if u := h.view.Untracked(); len(u) != 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if se := h.view.StaticEffects(); len(se) != 0 {
		t.Errorf("static effects: %v", se)
	}
	if ow := h.view.OwnedWrites(); len(ow) != 0 {
		t.Errorf("owned signal writes: %v", ow)
	}
}
