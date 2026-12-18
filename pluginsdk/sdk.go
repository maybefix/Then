// Package pluginsdk is the shared Then native plugin API. Run Serve on the
// main goroutine. Stdout is reserved for IPC; write diagnostics to stderr.
package pluginsdk

import (
	"thennative/internal/plugin"
	"thennative/internal/plugin/bridge"
)

type Plugin = plugin.NativePlugin
type Host = plugin.Host
type Manifest = plugin.Manifest
type Permission = plugin.Permission
type Command = plugin.Command
type View = plugin.View
type Screen = plugin.Screen
type Modal = plugin.Modal
type Selection = plugin.Selection
type Anchor = plugin.Anchor
type MoveCursorTarget = plugin.MoveCursorTarget
type ClockChip = plugin.ClockChip
type StatusItem = plugin.StatusItem
type Icon = plugin.Icon
type MenuLocation = plugin.MenuLocation
type WorkspaceSnapshot = plugin.WorkspaceSnapshot
type DocumentChange = plugin.DocumentChange
type TextChange = plugin.TextChange

const (
	PermCommands          = plugin.PermCommands
	PermViews             = plugin.PermViews
	PermDocumentRead      = plugin.PermDocumentRead
	PermDocumentSelection = plugin.PermDocumentSelection
	PermDocumentNavigate  = plugin.PermDocumentNavigate
	PermDocumentAnchors   = plugin.PermDocumentAnchors
	PermStorage           = plugin.PermStorage
	PermStatusBar         = plugin.PermStatusBar
	MenuEditorSelection   = plugin.MenuEditorSelection
	APIVersion            = plugin.APIVersion
)

func RandomToken() string  { return plugin.RandomToken() }
func Serve(p Plugin) error { return bridge.Serve(p) }
