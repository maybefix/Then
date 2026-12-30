package bridge

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"image"
	"math"
	p "thennative/internal/plugin"
	"time"
)

// One offscreen MyGo scene per registered surface. Only pixels cross the
// process boundary; UI callbacks and MyGo objects stay in the child.
type surface struct {
	modal  string
	render func()
	clock  func() p.ClockChip
	scene  *ui.Tester
	last   time.Time
	w, h   int
	scale  float32
	theme  *ui.Theme
	ctx    *ui.Context
}

func (su *surface) advance(now time.Time) {
	if su.scene == nil {
		return
	}
	if d := now.Sub(su.last); d > 0 {
		su.scene.Advance(min(d, time.Second))
	}
	su.last = now
}

// JSON carries the exported color channels. Rebuild concrete MyGo colors
// so that the private "set" bit is restored on the child side.
func restoreTheme(t *ui.Theme) {
	if t == nil {
		return
	}
	for _, c := range []*s.Color{&t.Background, &t.Surface, &t.SurfaceHover, &t.SurfacePressed, &t.Border, &t.Text, &t.TextMuted, &t.Accent, &t.AccentHover, &t.AccentPressed, &t.AccentText, &t.InactiveAccent, &t.Danger, &t.Warning, &t.Success, &t.Selection, &t.Focus, &t.Scrollbar, &t.BorderStrong, &t.Inverse, &t.InverseText, &t.ScrollbarStyle.Thumb, &t.ScrollbarStyle.Track, &t.ScrollbarStyle.Hover, &t.ScrollbarStyle.Active} {
		if *c != (s.Color{}) {
			*c = s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
		}
	}
}
func (su *surface) handle(m message) message {
	t := su.scene
	if m.Op == "frame" {
		restoreTheme(m.Theme)
		if m.Theme != nil && (su.theme == nil || *su.theme != *m.Theme) {
			su.theme = m.Theme
			if su.ctx != nil {
				su.ctx.SetTheme(su.theme)
			}
		}
		if t == nil {
			su.last = m.Time
			su.w = m.W
			su.h = m.H
			t = ui.NewTester(func() {
				su.ctx = ui.Current()
				su.ctx.SetTheme(su.theme)
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Surface)).Children(su.render)
			}, float32(m.W), float32(m.H))
			su.scene = t
		}
		if m.W != su.w || m.H != su.h {
			t.Resize(float32(m.W), float32(m.H))
			su.w = m.W
			su.h = m.H
		}
		if m.Scale != su.scale {
			su.scale = m.Scale
			t.SetScale(m.Scale)
		}

		t.Frame()
	} else if t == nil {
		return message{}
	}
	switch m.Op {
	case "pointer":
		e := m.Pointer
		pt := ui.Point{X: e.X, Y: e.Y}
		t.HoldModifiers(e.Mods)
		switch e.Kind {
		case ui.PointerPress:
			t.PressButton(pt, e.Button, e.Clicks)
		case ui.PointerRelease, ui.PointerCancel:
			t.ReleaseButton(pt, e.Button)
		case ui.PointerMove:
			t.MoveTo(pt)
		}
	case "scroll":
		e := m.Scroll
		t.Scroll(ui.Point{X: e.X, Y: e.Y}, e.DX, e.DY)
	case "key":
		t.Key(m.Keyboard.Mods, m.Keyboard.Key)
	case "type":
		t.Type(m.Text)
	case "compose":
		t.Compose(m.Text, m.Delta)
	case "focus":
		t.SetFocused(m.Focused)
	}
	state := t.TextInputState()
	caret, active := t.TextCaret()
	result := message{Focused: active, Input: ui.TextInputState{Caret: caret, Text: state.Text, Start: state.Start, End: state.End}}
	if m.Op == "pointer" {
		result.Cursor = uint8(t.Cursor())
	}
	if m.Op == "frame" {
		img := t.Image()
		result.W = img.Rect.Dx()
		result.H = img.Rect.Dy()
		result.pix = img.Pix
	}
	return result
}

type remoteView struct {
	process *Process
	id      int
	modal   bool
	chip    *ui.Signal[p.ClockChip]

	element ui.Element
	cursor  *ui.Signal[s.CursorShape]
	input   ui.TextInputState
	active  bool
	ctx     *ui.Context
}

func (v *remoteView) invalidate() {
	if v.ctx != nil {
		v.element.Repaint()
	}
}
func (v *remoteView) request(m message) message {
	m.ID = v.id
	r := v.process.invoke(m)
	if m.Op == "pointer" && v.cursor != nil {
		shape := s.CursorShape(r.Cursor)
		switch shape {
		case s.CursorResizeEW, s.CursorMove, s.CursorPointer, s.CursorText:
		default:
			shape = 0
		}
		v.cursor.Set(shape)
	}
	v.input = r.Input
	v.active = r.Focused
	if v.active && m.Op == "pointer" && m.Pointer.Kind == ui.PointerRelease {
		v.element.Focus()
	}
	return r
}
func (v *remoteView) InsertText(text string, _ bool, _, _ int) {
	v.request(message{Op: "type", Text: text})
}
func (v *remoteView) Compose(text string, caret int, _ bool, _, _ int) {
	v.request(message{Op: "compose", Text: text, Delta: caret})
}
func (v *remoteView) EndComposition() {
	if v.active {
		v.request(message{Op: "compose"})
	}
}
func (v *remoteView) TextInputState() ui.TextInputState {
	state := v.input
	r := v.element.Bounds()
	state.Caret.X += r.X
	state.Caret.Y += r.Y
	return state
}
func (v *remoteView) render() {
	v.ctx = ui.Current()
	if v.cursor == nil {
		v.cursor = ui.NewSignal(s.CursorShape(0))
	}
	el := ui.Box().Key(v.id).TextClient(v).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip))
	if v.modal {
		el.Style(s.Height(func() float32 { return min(700, max(180, v.ctx.Size().Get().Height-54)) })).AutoFocus()
	}
	v.element = el
	el.Style(s.Cursor(func() s.CursorShape { return v.cursor.Get() }))
	el.OnPointer(func(ev ui.PointerEvent) { v.request(message{Op: "pointer", Pointer: ev}) })
	el.OnPointerMove(func(x, y float32) {
		v.request(message{Op: "pointer", Pointer: ui.PointerEvent{Kind: ui.PointerMove, X: x, Y: y}})
	})
	el.OnScroll(func(ev ui.ScrollEvent) bool { v.request(message{Op: "scroll", Scroll: ev}); return true })
	el.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key == ui.KeyEscape {
			return false
		}
		v.request(message{Op: "key", Keyboard: ev})
		return true
	})
	el.OnFocus(func(in bool) { v.request(message{Op: "focus", Focused: in}) })
	el.Draw(func(c *ui.Painter, r ui.Rect) {
		if r.W < 1 || r.H < 1 {
			return
		}
		factor := min(c.Scale(), float32(math.Sqrt(float64((maxBytes/4-16384)/(r.W*r.H)))))
		res := v.request(message{Op: "frame", W: int(r.W), H: int(r.H), Scale: factor, Theme: c.Theme()})
		if len(res.pix) == 0 {
			layout := c.ShapeText("プラグインが停止しました。ストアから再読み込みしてください。", s.Of(s.FontSize(13)), r.W)
			c.Text(layout, r.X, r.Y, s.Palette.TextMuted)
			return
		}
		img := &image.RGBA{Pix: res.pix, Stride: 4 * res.W, Rect: image.Rect(0, 0, res.W, res.H)}
		c.ImageRegion(ui.NewBitmap(img), ui.Rect{}, r)
	})
}
func (x *Process) schedule() {
	if x.cancel != nil {
		return
	}
	for _, v := range x.views {
		chip := v.chip.Peek()
		if v.ctx != nil && chip.Active && !chip.Paused {
			x.cancel = v.ctx.After(time.Second, func() { x.cancel = nil; x.invoke(message{Op: "tick"}) })
			return
		}
	}
}
