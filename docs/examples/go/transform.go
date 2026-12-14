package main

import (
	_ "embed"
	"encoding/json"
	"log"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	sdk "thennative/pluginsdk"
)

//go:embed manifest.json
var metadata []byte

var version string

type uppercase struct {
	host   sdk.Host
	result *ui.Signal[string]
}

func (*uppercase) Manifest() (m sdk.Manifest) {
	if err := json.Unmarshal(metadata, &m); err != nil {
		panic(err)
	}
	if version != "" {
		m.Version = version
	}
	return
}
func (p *uppercase) Activate(h sdk.Host) error {
	p.host = h
	p.result = ui.NewSignal("原稿を選択してください")
	_, err := h.RegisterToolView(sdk.View{ID: "tool", Title: "大文字変換"}, p.render)
	return err
}
func (p *uppercase) Deactivate() {}
func (p *uppercase) render() {
	ui.Column().Style(s.Width(s.Fill), s.Padding(12), s.Gap(14)).Children(func() {
		ui.ButtonBase().Label("選択文を変換").Style(s.Width(s.Fill), s.Height(42), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Accent), s.Radius(10)).OnClick(func() {
			sel, err := p.host.GetSelection()
			if err != nil || sel == nil || sel.Text == "" {
				p.result.Set("先に本文を選択してください")
				return
			}
			p.result.Set(strings.ToUpper(sel.Text))
		}).Children(func() { ui.Text("選択文を変換").Style(s.TextColor(s.Palette.AccentText), s.FontSize(14)) })
		ui.Box().Style(s.Width(s.Fill), s.Height(24)).Draw(func(c *ui.Painter, r ui.Rect) {
			for i := 0; i < 32; i++ {
				h := float32(3 + (i*i+7*i)%21)
				c.Fill(ui.Rect{X: r.X + float32(i)*r.W/32, Y: r.Y + (24-h)/2, W: r.W / 48, H: h}, s.Palette.Accent, 2)
			}
		})
		ui.Dynamic(func() { ui.Text(p.result.Get()).Style(s.Width(s.Fill), s.FontSize(18), s.LineHeight(1.5)) })
	})
}
func main() {
	if err := sdk.Serve(&uppercase{}); err != nil {
		log.Fatal(err)
	}
}
