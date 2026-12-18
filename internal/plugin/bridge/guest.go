package bridge

import (
	"encoding/json"
	"fmt"
	"os"
	p "thennative/internal/plugin"
	"time"
)

type guest struct {
	pipe
	now       time.Time
	next      int
	callbacks map[int]func(message)
	surfaces  map[int]*surface
}

func Serve(impl p.NativePlugin) error {
	g := &guest{pipe: pipe{os.Stdin, os.Stdout}, callbacks: map[int]func(message){}, surfaces: map[int]*surface{}}
	for {
		m, e := g.read()
		if e != nil {
			return e
		}
		g.now = m.Time
		var r message
		switch m.Op {
		case "hello":
			r.Value = raw(impl.Manifest())
		case "activate":
			if e = impl.Activate(g); e != nil {
				r.Error = e.Error()
			}
		case "quit":
			impl.Deactivate()
			return g.send(message{Op: "done"})
		case "leaving":
			if h, ok := impl.(interface{ BeforeWorkspaceChange() }); ok {
				h.BeforeWorkspaceChange()
			}
		case "event":
			if f := g.callbacks[m.ID]; f != nil {
				f(m)
			}
		case "tick":
			for _, s := range g.surfaces {
				s.advance(g.now)
			}
		case "frame", "pointer", "key", "type", "compose", "scroll", "focus":
			if s := g.surfaces[m.ID]; s != nil {
				r = s.handle(m)
			}
		default:
			return fmt.Errorf("unknown message %s", m.Op)
		}
		for id, s := range g.surfaces {
			if s.clock != nil {
				if r.Chip == nil {
					r.Chip = map[int]p.ClockChip{}
				}
				r.Chip[id] = s.clock()
			}
		}
		r.Op = "done"
		if e = g.send(r); e != nil {
			return e
		}
	}
}
func (g *guest) call(m message, out any) error {
	if e := g.send(m); e != nil {
		return e
	}
	r, e := g.read()
	if e != nil {
		return e
	}
	if e = r.err(); e != nil {
		return e
	}
	if out != nil {
		return json.Unmarshal(r.Value, out)
	}
	return nil
}
func (g *guest) Now() time.Time { return g.now }
func (g *guest) GetSelection() (v *p.Selection, e error) {
	e = g.call(message{Op: "selection"}, &v)
	return
}
func (g *guest) MoveCursor(t p.MoveCursorTarget) error {
	return g.call(message{Op: "move", Value: raw(t)}, nil)
}
func (g *guest) CreateAnchor(a, b *int) (v p.Anchor, e error) {
	e = g.call(message{Op: "anchor", Value: raw([2]*int{a, b})}, &v)
	return
}
func (g *guest) ResolveAnchor(k string) (v *p.Anchor, e error) {
	e = g.call(message{Op: "resolve", Key: k}, &v)
	return
}
func (g *guest) RevealAnchor(k string) (v *p.Anchor, e error) {
	e = g.call(message{Op: "reveal", Key: k}, &v)
	return
}
func (g *guest) DeleteAnchor(k string) (v bool, e error) {
	e = g.call(message{Op: "delete", Key: k}, &v)
	return
}
func (g *guest) StorageGet(k string) (v any, e error) {
	e = g.call(message{Op: "get", Key: k}, &v)
	return
}
func (g *guest) StorageSet(k string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return g.call(message{Op: "set", Key: k, Value: b}, nil)
}
func (g *guest) StorageDelete(k string) error { return g.call(message{Op: "remove", Key: k}, nil) }
func (g *guest) OpenView(k string) error      { return g.call(message{Op: "open", Key: k}, nil) }
func (g *guest) OpenModal(k string) error {
	if err := g.call(message{Op: "show", Key: k}, nil); err != nil {
		return err
	}
	for _, s := range g.surfaces {
		if s.modal == k {
			s.scene = nil
			s.scale = 0
			s.ctx = nil
			s.theme = nil
		}
	}
	return nil
}
func (g *guest) CloseModal(k string) (v bool) { g.call(message{Op: "hide", Key: k}, &v); return }
func (g *guest) SetStatusItem(v p.StatusItem) error {
	return g.call(message{Op: "status", Value: raw(v)}, nil)
}
func (g *guest) RemoveStatusItem(k string) error { return g.call(message{Op: "clear", Key: k}, nil) }
func (g *guest) register(op string, v any, fn func(message), s *surface) (func(), error) {
	g.next++
	id := g.next
	if e := g.call(message{Op: op, ID: id, Value: raw(v), Clock: s != nil && s.clock != nil}, nil); e != nil {
		return func() {}, e
	}
	if s != nil {
		g.surfaces[id] = s
	} else {
		g.callbacks[id] = fn
	}
	return func() { delete(g.callbacks, id); delete(g.surfaces, id); g.call(message{Op: "dispose", ID: id}, nil) }, nil
}
func (g *guest) RegisterCommand(v p.Command, f func()) (func(), error) {
	return g.register("command", v, func(message) { f() }, nil)
}
func (g *guest) RegisterToolView(v p.View, f func()) (func(), error) {
	return g.register("view", v, nil, &surface{render: f, clock: v.Clock})
}
func (g *guest) RegisterScreen(v p.Screen, f func()) (func(), error) {
	return g.register("screen", v, nil, &surface{render: f})
}
func (g *guest) RegisterModal(v p.Modal, f func()) (func(), error) {
	return g.register("modal", v, nil, &surface{render: f, modal: v.ID})
}
func (g *guest) OnDidChangeWorkspace(f func(p.WorkspaceSnapshot)) func() {
	d, _ := g.register("workspace", nil, func(m message) { var v p.WorkspaceSnapshot; json.Unmarshal(m.Value, &v); f(v) }, nil)
	return d
}
func (g *guest) OnDidChangeSelection(f func(p.Selection)) func() {
	d, _ := g.register("cursor", nil, func(m message) { var v p.Selection; json.Unmarshal(m.Value, &v); f(v) }, nil)
	return d
}
func (g *guest) OnDidChangeTextDocument(f func(p.DocumentChange)) func() {
	d, _ := g.register("document", nil, func(m message) { var v p.DocumentChange; json.Unmarshal(m.Value, &v); v.CharacterDelta = m.Delta; f(v) }, nil)
	return d
}
