package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

type windowStore string

func mainWindowStore(statePath string) windowStore {
	return windowStore(filepath.Join(filepath.Dir(statePath), "window-state.json"))
}

func (p windowStore) LoadWindowStates() (map[string]mygo.WindowState, error) {
	data, err := os.ReadFile(string(p))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal(data, &states); err != nil {
		return nil, err
	}
	// Full screen belongs to the current writing session.
	if state, ok := states["main"]; ok {
		state.FullScreen = false
		states["main"] = state
	}
	return states, nil
}

func (p windowStore) SaveWindowStates(states map[string]mygo.WindowState) error {
	data, err := json.Marshal(states)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(string(p)), 0755); err != nil {
		return err
	}
	return writeReplacing(string(p), data)
}
