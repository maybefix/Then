// Package bridge connects a Then host to a single native plugin process.
// One transaction at a time; callbacks to the parent run on its UI thread.
package bridge

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"github.com/egoist/mygo/ui"
	"io"
	p "thennative/internal/plugin"
	"time"
)

const maxBytes = 32 << 20

type message struct {
	Op               string
	ID               int
	Key, Text, Error string
	Value            json.RawMessage
	Time             time.Time
	Delta            int
	W, H             int
	Scale            float32
	Theme            *ui.Theme `json:",omitempty"`
	Clock, Focused   bool
	Cursor           uint8
	Chip             map[int]p.ClockChip
	Pointer          ui.PointerEvent
	Scroll           ui.ScrollEvent
	Keyboard         ui.KeyEvent
	Input            ui.TextInputState
	Pixels           int
	pix              []byte
}

func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func (m message) err() error {
	if m.Error != "" {
		return errors.New(m.Error)
	}
	return nil
}
func reply(v any, err error) message {
	if err != nil {
		return message{Error: err.Error()}
	}
	return message{Value: raw(v)}
}

type pipe struct {
	r io.Reader
	w io.Writer
}

func (c pipe) send(m message) error {
	m.Pixels = len(m.pix)
	data, e := json.Marshal(m)
	if e != nil {
		return e
	}
	if len(data) > maxBytes || m.Pixels > maxBytes {
		return errors.New("IPC message too large")
	}
	if e = binary.Write(c.w, binary.LittleEndian, uint32(len(data))); e != nil {
		return e
	}
	if _, e = c.w.Write(data); e == nil && m.Pixels > 0 {
		_, e = c.w.Write(m.pix)
	}
	return e
}
func (c pipe) read() (m message, e error) {
	var size uint32
	if e = binary.Read(c.r, binary.LittleEndian, &size); e != nil {
		return
	}
	if size > maxBytes {
		return m, errors.New("invalid IPC frame")
	}
	data := make([]byte, size)
	if _, e = io.ReadFull(c.r, data); e != nil {
		return
	}
	if e = json.Unmarshal(data, &m); e != nil {
		return
	}
	if m.Pixels != 0 {
		if m.W <= 0 || m.H <= 0 || m.W > 8192 || m.H > 8192 || m.Pixels < 0 || m.Pixels > maxBytes || m.Pixels != 4*m.W*m.H {
			return m, errors.New("invalid pixel frame")
		}
		m.pix = make([]byte, m.Pixels)
		_, e = io.ReadFull(c.r, m.pix)
	}
	return
}
