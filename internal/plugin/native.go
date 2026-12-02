package plugin

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// MoveCursorTarget specifies where Host.MoveCursor should navigate.
type MoveCursorTarget struct {
	AnchorID     string
	DocumentPath string
	From         *int
	To           *int
	Offset       *int
}

// Host is the permission-enforced Go API provided to each Go-native plugin.
// Every method enforces the plugin's declared Manifest.Permissions, preserving
// Then Plugin API v1 boundaries and data formats without requiring a WebView.
type Host interface {
	// Editor
	GetSelection() (*Selection, error)
	MoveCursor(target MoveCursorTarget) error

	// Persistent anchors (<project>/.then/anchors.json)
	CreateAnchor(from, to *int) (Anchor, error)
	ResolveAnchor(anchorID string) (*Anchor, error)
	RevealAnchor(anchorID string) (*Anchor, error)
	DeleteAnchor(anchorID string) (bool, error)

	// Project-scoped storage (<project>/.then/plugin-data/<plugin-id>/storage.json)
	StorageGet(key string) (any, error)
	StorageSet(key string, value any) error
	StorageDelete(key string) error

	// Commands, keybindings, and editor.selection right-click menu
	RegisterCommand(cmd Command, handler func()) (dispose func(), err error)

	// Native MyGo UI surfaces
	RegisterToolView(view View, render func(c *ui.Context)) (dispose func(), err error)
	RegisterScreen(screen Screen, render func(c *ui.Context)) (dispose func(), err error)
	RegisterModal(modal Modal, render func(c *ui.Context)) (dispose func(), err error)
	OpenView(id string) error
	OpenModal(id string) error
	CloseModal(id string) bool

	// Status bar
	SetStatusItem(item StatusItem) error
	RemoveStatusItem(id string) error

	// Subscriptions
	OnDidChangeWorkspace(fn func(WorkspaceSnapshot)) (dispose func())
	OnDidChangeTextDocument(fn func(DocumentChange)) (dispose func())
	OnDidChangeSelection(fn func(Selection)) (dispose func())

	// Clock (injectable for deterministic tests)
	Now() time.Time
}

// NativePlugin is implemented by Go-native Then plugins (no WebView required).
type NativePlugin interface {
	Manifest() Manifest
	Activate(host Host) error
	Deactivate()
}
