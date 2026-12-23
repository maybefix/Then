package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

func TestTabToastHeadingMotion(t *testing.T) {
	fx := newSessionFixture(t)
	if err := os.WriteFile(fx.first, []byte("# 朝の港\n## 灯台\n### 光\n## 桟橋\n# 夕方\n"), 0644); err != nil {
		t.Fatal(err)
	}
	h := startSessionWithTabs(t, portalModes[0], fx, tabsDisplayToggle)
	a, v := h.app, h.view
	h.settle()
	v.SetPreferences(ui.Preferences{})
	v.Frame()
	advance := func() { v.Advance(210 * time.Millisecond); v.Frame() }
	shot := func(name string) {
		v.Frame()
		v.Advance(18 * time.Millisecond)
		v.Frame()
		savePanelDockPNG(t, v, os.Getenv("THEN_DETAIL_MOTION_DIR"), name+".png")
	}
	click := func(label string) {
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	before := h.box("縦書き本文")
	click("タブを表示")
	shot("tabs")
	if time.Time(a.titleMotion).IsZero() || h.box("縦書き本文").Y != before.Y {
		t.Fatal("title toggle moved editor or skipped animation")
	}
	advance()
	tab := a.addTab("", document.File{})
	shot("new")
	mid, ok := v.AccessByRole(ui.RoleTab, tab.name())
	advance()
	end, _ := v.AccessByRole(ui.RoleTab, tab.name())
	if !ok || mid.Bounds.W <= 0 || mid.Bounds.W >= end.Bounds.W {
		t.Fatalf("tab width %v -> %v", mid.Bounds, end.Bounds)
	}
	a.closeTab(tab)
	shot("close")
	if a.tabMotion == nil || len(a.visibleTabs()) != 1 {
		t.Fatal("closing tab retained")
	}
	advance()
	if a.tabMotion != nil {
		t.Fatal("closing label retained")
	}
	click("パンくずを表示")
	shot("crumbs")
	advance()
	a.showToast("原稿を保存しました")
	shot("toast")
	advance()
	click("通知を閉じる")
	shot("dismiss")
	advance()
	if a.toast != "" {
		t.Fatal("toast retained")
	}
	a.showToast("最初")
	a.dismissToast()
	a.showToast("次")
	advance()
	if a.toast != "次" {
		t.Fatal("replacement dismissed")
	}
	a.dismissToast()
	advance()
	a.openPanel(&a.panels.outline)
	h.settle()
	advance()
	fold := func(label, name string) {
		click(label + "を折りたたむ")
		if a.headingMotion == nil {
			t.Fatal("missing collapse", label)
		}
		shot(name + "-close")
		advance()
		click(label + "を展開")
		shot(name + "-open")
		advance()
		if a.headingMotion != nil {
			t.Fatal("stale heading animation")
		}
	}
	fold(filepath.Base(fx.first)+"の見出し", "file")
	fold("朝の港", "tree")
	switchFilePanel(t, v, fileTreeTitle, documentOutlineTitle)
	fold("朝の港", "outline")
}
