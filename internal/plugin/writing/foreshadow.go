package writing

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"thennative/internal/plugin"
)

const ForeshadowID = "then.foreshadow"

type link struct{ Kind, Anchor, Quote, Path string }
type thread struct {
	ID, Name, Memo, Status string
	Links                  []link
}

var states = []string{"未配置", "未回収", "一部回収", "回収済", "取り下げ"}

type Foreshadow struct {
	base
	items                           []thread
	draft                           *thread
	selection                       *plugin.Selection
	expanded, kind, filter, confirm string
	name, memo, status              *ui.Signal[string]
}

func NewForeshadow() *Foreshadow { return &Foreshadow{} }
func (*Foreshadow) Manifest() plugin.Manifest {
	return plugin.Manifest{SchemaVersion: 1, ID: ForeshadowID, Name: "伏線管理", Main: "native", Version: "1.0.0", Description: "布石と回収箇所を結び、引用から原稿へ戻れます。", Icon: &plugin.Icon{Paths: []string{"M5 21 V4 L14 3 L20 6 V15 L14 12 L5 13"}}, Permissions: []plugin.Permission{plugin.PermDocumentSelection, plugin.PermDocumentAnchors, plugin.PermDocumentNavigate, plugin.PermStorage, plugin.PermCommands, plugin.PermViews}}
}
func (p *Foreshadow) Activate(h plugin.Host) error {
	p.base = base{h: h, rev: ui.NewSignal(0)}
	h.OnDidChangeWorkspace(func(ws plugin.WorkspaceSnapshot) {
		p.expanded = ""
		p.items = nil
		p.reset()
		p.filter = "すべて"
		p.load(ws, &p.items)
	})
	for _, cmd := range []struct{ id, label, kind string }{{"new", "新しい伏線を登録", "布石"}, {"add", "既存の伏線に追加", "補強"}, {"resolve", "伏線を回収", "回収"}} {
		if _, err := h.RegisterCommand(plugin.Command{ID: cmd.id, Title: cmd.label, Menus: []plugin.MenuLocation{plugin.MenuEditorSelection}}, func() { p.begin(cmd.kind) }); err != nil {
			return err
		}
	}
	_, err := h.RegisterToolView(plugin.View{ID: "threads", Title: "伏線管理"}, p.render)
	return err
}
func (p *Foreshadow) Deactivate() {}
func (p *Foreshadow) reset() {
	p.selection = nil
	p.draft = nil
	p.kind = ""
	p.confirm = ""
	if p.ready {
		p.problem = ""
	}
	p.bump()
}
func (p *Foreshadow) begin(kind string) {
	p.h.OpenView("threads")
	if !p.ready {
		return
	}
	p.reset()
	defer p.bump()
	sel, _ := p.h.GetSelection()
	if sel == nil || sel.DocumentPath == nil || sel.From == sel.To {
		p.problem = "作品内の原稿で文章を選択してください。"
		return
	}
	p.selection = sel
	p.kind = kind
	p.filter = "すべて"
	if kind == "布石" {
		name := []rune(strings.Join(strings.Fields(sel.Text), " "))
		p.edit(thread{Name: string(name[:min(32, len(name))]), Status: "未回収"})
	}
}
func (p *Foreshadow) edit(t thread) {
	p.confirm = ""
	p.draft = &t
	p.name = ui.NewSignal(t.Name)
	p.memo = ui.NewSignal(t.Memo)
	p.status = ui.NewSignal(t.Status)
	p.bump()
}
func (p *Foreshadow) commit(t thread) {
	if p.draft != nil {
		t.Name = strings.TrimSpace(p.name.Peek())
		t.Memo = p.memo.Peek()
		t.Status = p.status.Peek()
	}
	if t.Name == "" {
		p.problem = "伏線の名前を入力してください。"
		p.bump()
		return
	}
	var added string
	if sel := p.selection; sel != nil {
		cur, _ := p.h.GetSelection()
		if cur == nil || cur.DocumentPath == nil || *cur.DocumentPath != *sel.DocumentPath || cur.From != sel.From || cur.To != sel.To || cur.Text != sel.Text {
			p.problem = "選択が変わりました。キャンセルして選び直してください。"
			p.bump()
			return
		}
		a, e := p.h.CreateAnchor(&sel.From, &sel.To)
		if e != nil {
			p.problem = e.Error()
			p.bump()
			return
		}
		added = a.ID
		kind := p.kind
		if kind == "補強" && len(t.Links) == 0 {
			kind = "布石"
		}
		t.Links = append(slices.Clone(t.Links), link{kind, a.ID, sel.Text, *sel.DocumentPath})
		if kind == "回収" {
			t.Status = "回収済"
		} else if t.Status == "未配置" {
			t.Status = "未回収"
		}
	}
	next := slices.Clone(p.items)
	if t.ID == "" {
		t.ID = plugin.RandomToken()
		next = append([]thread{t}, next...)
	} else {
		for i, x := range next {
			if x.ID == t.ID {
				next[i] = t
				break
			}
		}
	}
	if !p.save(next) {
		if added != "" {
			p.h.DeleteAnchor(added)
		}
		return
	}
	p.expanded = t.ID
	p.items = next
	p.reset()
	p.filter = "すべて"
}
func (p *Foreshadow) remove(i int) {
	t := p.items[i]
	if p.confirm != t.ID {
		p.confirm = t.ID
		p.bump()
		return
	}
	next := slices.Delete(slices.Clone(p.items), i, i+1)
	if !p.save(next) {
		return
	}
	p.items = next
	p.reset()
	for _, l := range t.Links {
		if _, err := p.h.DeleteAnchor(l.Anchor); err != nil {
			p.problem = err.Error()
		}
	}
}
