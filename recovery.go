package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"thennative/internal/document"
)

// The recovery area follows Then 6b8766b (src-tauri/src/save_journal and
// editor/saveJournal.ts): each run holds <run>.lock open while it lives,
// each open manuscript with unsaved edits has a folder <run>-<key>, and the
// next start offers what a run that did not close normally left behind. The
// manuscript itself is never written by the scan.
//
// The Go version keeps its own area and its own record format (one JSON file
// per manuscript with the whole text), next to its own app state:
// %LocalAppData%\ThenNative\recovery. Tauri's binary journal (TLR1/TBS3
// segments) is an internal detail of that app, read only by the same app at
// its next start, and Tauri removes or offers any folder whose run lock is
// free; sharing one area would let each app offer, and delete, the other's
// records.

const recoveryFormat = "thennative-recovery"

// recoveryRecord is the file <run>-<key>/recovery.json.
type recoveryRecord struct {
	Format string `json:"format"`
	// Version 1.
	Version int    `json:"version"`
	Path    string `json:"path"`
	FileID  string `json:"fileId,omitempty"`
	// BaseHash is the SHA-256 of the manuscript as Then last read or wrote it.
	BaseHash string `json:"baseHash,omitempty"`
	// PlannedHash is set while an autosave of Content is being written.
	PlannedHash string `json:"plannedHash,omitempty"`
	UpdatedAt   int64  `json:"updatedAt"`
	// Content is the whole file text (envelope included) of the edit.
	Content string `json:"content"`
}

// recoveryItem is Tauri's RecoveryItem.
type recoveryItem struct {
	id, path, content string
	// completed / notStarted / ownPartial: the manuscript is as Then left
	// it. unknown / idMismatch: changed outside Then. missing: not there.
	state string
}

// destination is Tauri's recoveryDestination: a text for a manuscript changed
// outside Then goes into a checkpoint of its work, asked about when the work
// is open. The manuscript is not touched either way.
func (item recoveryItem) destination() string {
	switch {
	case item.path == "" || item.state == "missing":
		return "scratch"
	case item.state == "unknown" || item.state == "idMismatch":
		return "checkpoint"
	}
	return "tab"
}

type recoveryJob struct {
	dir    string
	record *recoveryRecord // nil removes the folder
	done   chan struct{}
}

type recoveryArea struct {
	root, run string
	lock      *os.File
	next      int
	jobs      chan recoveryJob
	mu        sync.Mutex
	pending   map[string]recoveryJob
	order     []string
	idle      *sync.Cond
	busy      int
}

// defaultRecoveryRoot is the local app data folder, where Tauri keeps its
// own area (app_local_data_dir): %LocalAppData% on Windows, Application
// Support on macOS and $XDG_DATA_HOME (~/.local/share) on Linux.
func defaultRecoveryRoot() string {
	if dir := os.Getenv("THEN_NATIVE_STATE_DIR"); dir != "" {
		return filepath.Join(dir, "recovery") // a QA run keeps everything together
	}
	var dir string
	switch runtime.GOOS {
	case "windows":
		dir = os.Getenv("LOCALAPPDATA")
	case "darwin":
		dir, _ = os.UserConfigDir()
	default:
		if dir = os.Getenv("XDG_DATA_HOME"); dir == "" {
			if home, err := os.UserHomeDir(); err == nil {
				dir = filepath.Join(home, ".local", "share")
			}
		}
	}
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "ThenNative", "recovery")
}

// openRecovery starts this run's area. It returns nil when root is empty.
func openRecovery(root string, now time.Time) *recoveryArea {
	if root == "" {
		return nil
	}
	_ = os.MkdirAll(root, 0o700)
	r := &recoveryArea{root: root, run: fmt.Sprintf("%dx%x", os.Getpid(), now.UnixMilli()),
		jobs: make(chan recoveryJob, 1), pending: map[string]recoveryJob{}}
	r.idle = sync.NewCond(&r.mu)
	r.lock, _ = lockFile(r.lockPath(r.run))
	go r.work()
	return r
}

func (r *recoveryArea) lockPath(run string) string { return filepath.Join(r.root, run+".lock") }

// newDir names a folder for one tab of this run.
func (r *recoveryArea) newDir() string {
	r.next++
	return filepath.Join(r.root, fmt.Sprintf("%s-tab%d", r.run, r.next))
}

// put queues the latest record of dir; older queued records of dir are
// dropped. The returned channel closes once it is on disk.
func (r *recoveryArea) put(dir string, record *recoveryRecord) chan struct{} {
	done := make(chan struct{})
	r.mu.Lock()
	if old, ok := r.pending[dir]; ok {
		close(old.done) // superseded: the newer record carries everything
	} else {
		r.order = append(r.order, dir)
		r.busy++
	}
	r.pending[dir] = recoveryJob{dir, record, done}
	r.mu.Unlock()
	select {
	case r.jobs <- recoveryJob{}:
	default:
	}
	return done
}

func (r *recoveryArea) work() {
	for range r.jobs {
		for {
			r.mu.Lock()
			if len(r.order) == 0 {
				r.mu.Unlock()
				break
			}
			dir := r.order[0]
			r.order = r.order[1:]
			job := r.pending[dir]
			delete(r.pending, dir)
			r.mu.Unlock()
			if job.record == nil {
				_ = os.RemoveAll(job.dir)
			} else {
				_ = writeRecoveryRecord(job.dir, job.record)
			}
			close(job.done)
			r.mu.Lock()
			r.busy--
			r.idle.Broadcast()
			r.mu.Unlock()
		}
	}
}

// flush waits until every queued record is written.
func (r *recoveryArea) flush() {
	r.mu.Lock()
	for r.busy > 0 {
		r.idle.Wait()
	}
	r.mu.Unlock()
}

func writeRecoveryRecord(dir string, record *recoveryRecord) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return writeReplacing(filepath.Join(dir, "recovery.json"), data)
}

// close is a normal close: folders whose edits are on disk were removed by
// the caller; the run lock goes.
func (r *recoveryArea) close() {
	r.flush()
	if r.lock != nil {
		_ = r.lock.Close()
		r.lock = nil
		_ = os.Remove(r.lockPath(r.run))
	}
}

// runAlive reports whether another run still holds its lock. A lock nobody
// holds is left by a crash and is removed.
func (r *recoveryArea) runAlive(run string) bool {
	path := r.lockPath(run)
	if _, err := os.Stat(path); err != nil {
		return false
	}
	file, err := lockFile(path)
	if err != nil {
		return true
	}
	_ = file.Close()
	_ = os.Remove(path)
	return false
}

// scan is Tauri's scan_recovery: what earlier runs that did not close
// normally kept, one item per manuscript. Folders with nothing to offer are
// removed; manuscripts are only read.
func (r *recoveryArea) scan() []recoveryItem {
	entries, err := os.ReadDir(r.root)
	if err != nil {
		return nil
	}
	alive := map[string]bool{}
	isAlive := func(run string) bool {
		if v, ok := alive[run]; ok {
			return v
		}
		alive[run] = r.runAlive(run)
		return alive[run]
	}
	var items []recoveryItem
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() {
			if run, ok := strings.CutSuffix(name, ".lock"); ok && run != r.run {
				isAlive(run)
			}
			continue
		}
		run, _, ok := strings.Cut(name, "-")
		if !ok || run == r.run || isAlive(run) {
			continue
		}
		dir := filepath.Join(r.root, name)
		data, err := os.ReadFile(filepath.Join(dir, "recovery.json"))
		if errors.Is(err, fs.ErrNotExist) {
			_ = os.RemoveAll(dir) // crashed before anything was recorded
			continue
		}
		var record recoveryRecord
		if err != nil || json.Unmarshal(data, &record) != nil || record.Format != recoveryFormat {
			continue // left for a later start
		}
		state := classifyRecovery(record)
		if state == "" {
			_ = os.RemoveAll(dir) // the manuscript already holds the text
			continue
		}
		items = append(items, recoveryItem{id: name, path: record.Path, content: record.Content, state: state})
	}
	return items
}

// classifyRecovery compares the manuscript with the record ("" when it
// already holds the recovered text).
func classifyRecovery(record recoveryRecord) string {
	if record.Path == "" {
		return "missing"
	}
	data, err := os.ReadFile(record.Path)
	if err != nil {
		return "missing"
	}
	current := document.HashText(string(data))
	switch {
	case current == document.HashText(record.Content):
		return ""
	case record.FileID != "" && document.FileID(record.Path) != "" && document.FileID(record.Path) != record.FileID:
		return "idMismatch"
	case current == record.BaseHash:
		return "notStarted"
	case record.PlannedHash != "" && current == record.PlannedHash:
		return "completed"
	}
	return "unknown"
}

// discard is Tauri's discard_recovery.
func (r *recoveryArea) discard(id string) error {
	run, _, ok := strings.Cut(id, "-")
	if !ok || run == r.run || strings.ContainsAny(id, `/\.`) {
		return errors.New("not a recovery folder of an earlier run")
	}
	return os.RemoveAll(filepath.Join(r.root, id))
}
