package main

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/plugin"
)

type externalPlugin struct {
	download plugin.Download
	host     plugin.Host
	result   *ui.Signal[string]
	running  bool
}

func (p *externalPlugin) Manifest() plugin.Manifest { return p.download.Bundle.Manifest }
func (p *externalPlugin) Deactivate()               { p.host = nil }
func (p *externalPlugin) Activate(h plugin.Host) error {
	p.host = h
	p.running = false
	p.result = ui.NewSignal("")
	_, err := h.RegisterToolView(plugin.View{ID: "tool", Title: p.Manifest().Name}, p.render)
	return err
}
func (p *externalPlugin) render() {
	ctx := ui.Current()
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(12)).Children(func() {
			storeNote(p.Manifest().Description)
			selection := p.Manifest().HasPermission(plugin.PermDocumentSelection)
			label := "実行"
			if selection {
				label = "選択文で実行"
			}
			storeButton(label, label, true, func() {
				if p.running || p.host == nil {
					return
				}
				var input string
				if selection {
					sel, err := p.host.GetSelection()
					if err != nil || sel == nil || sel.Text == "" {
						p.result.Set("原稿で文章を選択してください。")
						return
					}
					input = sel.Text
				}
				p.running = true
				result := p.result
				result.Set("実行中…")
				go func() {
					text, err := p.download.Run(input)
					if err != nil {
						text = err.Error()
					} else if text == "" {
						text = "結果は空です。"
					}
					ctx.Post(func() {
						if p.host != nil && result == p.result {
							p.running = false
							result.Set(text)
						}
					})
				}()
			})
			ui.Dynamic(func() { ui.Text(p.result.Get()).Style(s.Width(s.Fill), s.FontSize(14), s.LineHeight(1.6)) })
		})
	})
}

type transferState struct {
	client         *http.Client
	url            *ui.Signal[string]
	pending        *plugin.Download
	message        string
	busy, removing bool
}

func (a *application) downloadDir() string {
	return filepath.Join(filepath.Dir(a.statePath), "plugin-bundles")
}
func (a *application) loadDownloads() {
	if a.statePath == "" {
		return
	}
	downloads, err := plugin.Downloads(a.downloadDir())
	if err != nil {
		a.status = err.Error()
	}
	for _, d := range downloads {
		a.registerNativePlugin(&externalPlugin{download: d})
	}
}
func (a *application) entryIndex(id string) int {
	return slices.IndexFunc(a.plugins.entries, func(e nativePluginEntry) bool { return e.manifest.ID == id })
}
func (a *application) installDownload(d plugin.Download) error {
	if a.statePath == "" {
		return fmt.Errorf("アプリの保存先を利用できません")
	}
	id := d.Bundle.Manifest.ID
	i := a.entryIndex(id)
	if i >= 0 {
		old, ok := a.plugins.entries[i].impl.(*externalPlugin)
		if !ok {
			return fmt.Errorf("同梱プラグインは上書きできません")
		}
		if err := d.CheckUpdate(old.download); err != nil {
			return err
		}
	}
	if err := plugin.SaveDownload(a.downloadDir(), d); err != nil {
		return err
	}
	if i >= 0 {
		e := &a.plugins.entries[i]
		a.deactivateNativeEntry(e)
		e.impl = &externalPlugin{download: d}
		e.manifest = d.Bundle.Manifest
	} else {
		a.registerNativePlugin(&externalPlugin{download: d})
		i = a.entryIndex(id)
	}
	e := &a.plugins.entries[i]
	if e.enabled {
		a.activateNativeEntry(e)
	}
	a.bumpAll()
	return nil
}
func (a *application) removeDownload(id string) error {
	i := a.entryIndex(id)
	if i < 0 {
		return fmt.Errorf("未導入です")
	}
	e := &a.plugins.entries[i]
	if _, ok := e.impl.(*externalPlugin); !ok {
		return fmt.Errorf("同梱プラグインは削除できません")
	}
	if err := plugin.RemoveDownload(a.downloadDir(), id); err != nil {
		return err
	}
	pw := a.pluginPanelWindow(pluginPanelID(id, "tool"))
	a.hidePanel(pw, panelClosed)
	a.deactivateNativeEntry(e)
	a.plugins.entries = slices.Delete(a.plugins.entries, i, i+1)
	a.saveDisabledNativePlugins()
	a.bumpAll()
	return nil
}

func storeNote(text string) {
	ui.Text(text).Style(s.Width(s.Fill), s.FontSize(12), s.LineHeight(1.5), s.TextColor(s.Palette.TextMuted))
}
func (st *pluginStoreState) refresh() { st.revision.Update(func(i int) int { return i + 1 }) }
func (a *application) fetchExternal(t *transferState, old *externalPlugin, client *http.Client) {
	if t.busy {
		return
	}
	source := strings.TrimSpace(t.url.Peek())
	if old != nil {
		source = old.download.Source
	}
	t.pending = nil
	t.busy = true
	t.message = "配布元を確認しています…"
	a.plugins.store.refresh()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var d plugin.Download
		var err error
		if filepath.IsAbs(source) {
			d, err = plugin.ReadLocalBundle(source)
		} else {
			d, err = plugin.FetchBundle(ctx, client, source)
		}
		a.postFileResult(func() {
			st := &a.plugins.store
			if !a.plugins.managerOpen || t != st.transfer {
				return
			}
			t.busy = false
			t.message = ""
			if err == nil && old != nil {
				err = d.CheckUpdate(old.download)
			}
			if err == nil && old == nil && a.entryIndex(d.Bundle.Manifest.ID) >= 0 {
				err = fmt.Errorf("導入済みです。カードの詳細から更新を確認してください。")
			}
			if err != nil {
				t.message = err.Error()
			} else {
				t.pending = &d
			}
			st.refresh()
		})
	}()
}
func (a *application) transferView(old *externalPlugin) {
	st := &a.plugins.store
	t := st.transfer
	if old == nil {
		ui.Text("外部プラグインを追加").Style(s.FontSize(16), s.FontWeight(700))
		storeNote("Then 用の Go プラグイン（.thenplugin）または WebAssembly パッケージ（JSON）を指定します。信頼できる配布元だけを使用してください。")
		if !t.busy && t.pending == nil {
			ui.TextInputBase(t.url).Placeholder("https://…/plugin.thenplugin").Label("配布URL").Style(s.Height(36), s.Padding(0, 10), s.Width(s.Fill), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(6))
		}
	} else if t.pending == nil {
		storeNote("配布元  " + old.download.Source)
	}
	if t.message != "" {
		storeNote(t.message)
	}
	if t.busy {
		return
	}
	if t.removing && old != nil {
		storeNote("この端末から「" + old.Manifest().Name + "」を削除しますか？")
		ui.Row().Style(s.Gap(8)).Children(func() {
			storeButton("削除をキャンセル", "キャンセル", false, func() { t.removing = false; st.refresh() })
			storeButton("削除を確定", "削除する", true, func() {
				if err := a.removeDownload(old.Manifest().ID); err != nil {
					t.message = err.Error()
					st.refresh()
					return
				}
				st.detail.Set("")
			})
		})
		return
	}
	if d := t.pending; d != nil {
		m := d.Bundle.Manifest
		title := m.Name + "   v" + m.Version
		caption := "インストール"
		if old != nil {
			caption = "更新する"
			title = m.Name + "   v" + old.Manifest().Version + " → v" + m.Version
		}
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(650), s.Width(s.Fill))
		storeNote(m.ID + "   ·   " + d.Source)
		storeNote(m.Description)
		var permissions []string
		for _, v := range m.Permissions {
			label := plugin.PermissionLabel(v)
			if old != nil && !old.Manifest().HasPermission(v) {
				label += "（追加）"
			}
			permissions = append(permissions, label)
		}
		storeNote("使用する権限  " + strings.Join(permissions, "、"))
		storeNote("モジュール SHA-256  " + d.Bundle.SHA256)
		storeNote("配布者の署名は検証していません。配布元と権限を確認してください。")
		ui.Row().Style(s.Gap(8)).Children(func() {
			storeButton("キャンセル", "キャンセル", false, func() { t.pending = nil; st.refresh() })
			storeButton(caption, caption, true, func() {
				if err := a.installDownload(*d); err != nil {
					t.message = err.Error()
					st.refresh()
					return
				}
				st.transfer = &transferState{url: ui.NewSignal(""), message: caption + "  完了"}
				st.detail.Set(m.ID)
				st.refresh()
			})
		})
		return
	}
	ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
		label := "ダウンロードして確認"
		if old == nil && a.showOpenDialog != nil {
			storeButton("ファイルを選択", "ファイルを選択", false, func() {
				t.busy = true
				st.refresh()
				go func() {
					paths, err := a.showOpenDialog(mygo.OpenDialogOptions{Parent: a.window, Title: "Go プラグインを選択", Filters: []mygo.FileFilter{{Name: "Then プラグイン", Extensions: []string{"thenplugin"}}}})
					a.postFileResult(func() {
						if st.transfer != t || !a.plugins.managerOpen {
							return
						}
						t.busy = false
						if err != nil {
							t.message = err.Error()
						}
						if err != nil || len(paths) == 0 {
							st.refresh()
							return
						}
						t.url.Set(paths[0])
						a.fetchExternal(t, nil, http.DefaultClient)
					})
				}()
			})
		}
		if old != nil {
			label = "更新を確認"
			storeButton("プラグインを削除", "削除", false, func() { t.removing = true; st.refresh() })
		}
		storeButton(label, label, true, func() {
			client := t.client
			if client == nil {
				client = http.DefaultClient
			}
			a.fetchExternal(t, old, client)
		})
	})
}
