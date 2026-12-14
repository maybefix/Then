package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"os/exec"
	"reflect"
	p "thennative/internal/plugin"
	"time"
)

type Process struct {
	Spec    p.Manifest
	Path    string
	Args    []string
	host    p.Host
	cmd     *exec.Cmd
	send    chan message
	recv    chan message
	done    chan struct{}
	dispose map[int]func()
	views   map[int]*remoteView
	busy    bool
	pending []message
	failure error
	cancel  func()
}

func (x *Process) Manifest() p.Manifest { return x.Spec }
func (x *Process) Activate(h p.Host) error {
	*x = Process{Spec: x.Spec, Path: x.Path, Args: x.Args, host: h, send: make(chan message), recv: make(chan message), done: make(chan struct{}), dispose: map[int]func(){}, views: map[int]*remoteView{}}
	cmd := exec.Command(x.Path, x.Args...)
	hideConsole(cmd)
	in, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		in.Close()
		return e
	}
	if e = cmd.Start(); e != nil {
		in.Close()
		out.Close()
		return e
	}
	x.cmd = cmd
	c := pipe{out, in}
	send, recv, done := x.send, x.recv, x.done
	go func() {
		defer in.Close()
		for {
			select {
			case <-done:
				return
			case m := <-send:
				if c.send(m) != nil {
					return
				}
			}
		}
	}()
	go func() {
		defer close(recv)
		defer cmd.Wait()
		for {
			m, err := c.read()
			if err != nil {
				return
			}
			select {
			case recv <- m:
			case <-done:
				return
			}
		}
	}()
	r := x.invoke(message{Op: "hello"})
	var manifest p.Manifest
	if r.Error != "" {
		e = r.err()
	} else if json.Unmarshal(r.Value, &manifest) != nil || !reflect.DeepEqual(manifest, x.Spec) {
		e = errors.New("プラグインの登録情報が一致しません")
	} else {
		e = x.invoke(message{Op: "activate"}).err()
	}
	if e != nil {
		x.stop(e)
	}
	return e
}
func (x *Process) stop(err error) {
	if x.cmd == nil {
		return
	}
	x.failure = err
	close(x.done)
	x.cmd.Process.Kill()
	select {
	case <-x.recv:
	case <-time.After(250 * time.Millisecond):
	}
	x.cmd = nil
	if x.cancel != nil {
		x.cancel()
		x.cancel = nil
	}
	for _, v := range x.views {
		v.invalidate()
	}
}
func (x *Process) Deactivate() {
	if x.cmd != nil {
		x.invoke(message{Op: "quit"})
		x.stop(nil)
	}
}
func (x *Process) BeforeWorkspaceChange() { x.invoke(message{Op: "leaving"}) }

// Host calls made during a plugin transaction are serviced on the UI thread.
// Reentrant notifications (for example after a cursor jump) run after the reply.
func (x *Process) invoke(m message) message {
	if x.cmd == nil {
		return message{Error: "プラグインが停止しました"}
	}
	if x.busy {
		if m.Op == "event" {
			x.pending = append(x.pending, m)
		}
		return message{}
	}
	x.busy = true
	defer func() { x.busy = false }()
	r := x.exchange(m)
	for count := 0; len(x.pending) > 0 && x.cmd != nil; count++ {
		if count >= 64 {
			x.stop(errors.New("通知の再帰上限"))
			break
		}
		next := x.pending[0]
		x.pending = x.pending[1:]
		x.exchange(next)
	}
	return r
}
func (x *Process) exchange(m message) message {
	m.Time = x.host.Now()
	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	fail := func() message {
		err := errors.New("プラグインが終了したか応答がありません。再読み込みしてください")
		x.stop(err)
		return reply(nil, err)
	}
	req := m
	for {
		select {
		case x.send <- req:
		case <-x.recv:
			return fail()
		case <-timeout.C:
			return fail()
		}
		select {
		case <-timeout.C:
			return fail()
		case r, ok := <-x.recv:
			if !ok {
				return fail()
			}
			if r.Op == "done" {
				for id, v := range x.views {
					if chip, ok := r.Chip[id]; ok && chip != v.chip.Peek() {
						v.chip.Set(chip)
					}
					if m.Op != "frame" {
						v.invalidate()
					}
				}
				x.schedule()
				return r
			}
			if m.Op == "hello" {
				return fail()
			}
			req = x.dispatch(r)
		}
	}
}
func (x *Process) dispatch(m message) message {
	h := x.host
	errOnly := func(e error) message { return reply(nil, e) }
	switch m.Op {
	case "selection":
		return reply(h.GetSelection())
	case "move":
		var t p.MoveCursorTarget
		if err := json.Unmarshal(m.Value, &t); err != nil {
			return errOnly(err)
		}
		return errOnly(h.MoveCursor(t))
	case "anchor":
		var a [2]*int
		if err := json.Unmarshal(m.Value, &a); err != nil {
			return errOnly(err)
		}
		return reply(h.CreateAnchor(a[0], a[1]))
	case "resolve":
		return reply(h.ResolveAnchor(m.Key))
	case "reveal":
		return reply(h.RevealAnchor(m.Key))
	case "delete":
		return reply(h.DeleteAnchor(m.Key))
	case "get":
		return reply(h.StorageGet(m.Key))
	case "set":
		var v any
		if e := json.Unmarshal(m.Value, &v); e != nil {
			return errOnly(e)
		}
		return errOnly(h.StorageSet(m.Key, v))
	case "remove":
		return errOnly(h.StorageDelete(m.Key))
	case "open":
		return errOnly(h.OpenView(m.Key))
	case "show":
		return errOnly(h.OpenModal(m.Key))
	case "hide":
		return reply(h.CloseModal(m.Key), nil)
	case "status":
		var it p.StatusItem
		if e := json.Unmarshal(m.Value, &it); e != nil {
			return errOnly(e)
		}
		return errOnly(h.SetStatusItem(it))
	case "clear":
		return errOnly(h.RemoveStatusItem(m.Key))
	case "dispose":
		if d := x.dispose[m.ID]; d != nil {
			d()
			delete(x.dispose, m.ID)
			delete(x.views, m.ID)
		}
		return message{}
	}
	if len(x.dispose) >= 256 || x.dispose[m.ID] != nil {
		return message{Error: "登録数またはIDが不正です"}
	}
	var d func()
	var err error
	notify := func(v any, delta int) { x.invoke(message{Op: "event", ID: m.ID, Value: raw(v), Delta: delta}) }
	switch m.Op {
	case "workspace":
		d = h.OnDidChangeWorkspace(func(v p.WorkspaceSnapshot) { notify(v, 0) })
	case "cursor":
		d = h.OnDidChangeSelection(func(v p.Selection) { notify(v, 0) })
	case "document":
		d = h.OnDidChangeTextDocument(func(v p.DocumentChange) {
			if x.Spec.ID == "then.writing-session" {
				v.Text = ""
				v.Changes = p.TextChange{}
			}
			notify(v, v.CharacterDelta)
		})
	case "command":
		var v p.Command
		json.Unmarshal(m.Value, &v)
		d, err = h.RegisterCommand(v, func() { notify(nil, 0) })
	case "view", "screen", "modal":
		v := &remoteView{process: x, id: m.ID, modal: m.Op == "modal", chip: ui.NewSignal(p.ClockChip{})}
		switch m.Op {
		case "view":
			var spec p.View
			json.Unmarshal(m.Value, &spec)
			if m.Clock {
				spec.Clock = v.chip.Get
			}
			d, err = h.RegisterToolView(spec, v.render)
		case "screen":
			var spec p.Screen
			json.Unmarshal(m.Value, &spec)
			d, err = h.RegisterScreen(spec, v.render)
		case "modal":
			var spec p.Modal
			json.Unmarshal(m.Value, &spec)
			d, err = h.RegisterModal(spec, v.render)
		}
		if err == nil {
			x.views[m.ID] = v
		}
	default:
		err = fmt.Errorf("unknown plugin API %q", m.Op)
	}
	if err == nil {
		x.dispose[m.ID] = d
	}
	return errOnly(err)
}
