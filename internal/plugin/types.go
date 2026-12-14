package plugin

import "encoding/json"

const APIVersion = 1

type Permission string

const (
	PermDocumentRead      Permission = "document:read"
	PermDocumentSelection Permission = "document:selection"
	PermDocumentNavigate  Permission = "document:navigate"
	PermDocumentAnchors   Permission = "document:anchors"
	PermViews             Permission = "views"
	PermStatusBar         Permission = "statusbar"
	PermStorage           Permission = "storage"
	PermCommands          Permission = "commands"
)

var AllPermissions = []Permission{
	PermDocumentRead,
	PermDocumentSelection,
	PermDocumentNavigate,
	PermDocumentAnchors,
	PermViews,
	PermStatusBar,
	PermStorage,
	PermCommands,
}

func PermissionLabel(p Permission) string {
	switch p {
	case PermDocumentRead:
		return "文書の読み取り"
	case PermDocumentSelection:
		return "選択範囲"
	case PermDocumentNavigate:
		return "カーソル移動"
	case PermDocumentAnchors:
		return "永続アンカー"
	case PermViews:
		return "ツールビュー"
	case PermStatusBar:
		return "ステータスバー"
	case PermStorage:
		return "プロジェクト保存"
	case PermCommands:
		return "コマンド"
	default:
		return string(p)
	}
}

type Icon struct {
	Paths []string `json:"paths"`
}

type Manifest struct {
	SchemaVersion int          `json:"schemaVersion"`
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Version       string       `json:"version"`
	Main          string       `json:"main"`
	Description   string       `json:"description,omitempty"`
	Icon          *Icon        `json:"icon,omitempty"`
	Permissions   []Permission `json:"permissions"`
}

type LoadedPlugin struct {
	Manifest Manifest `json:"manifest"`
	Source   string   `json:"source"`
}

type LoadedPluginsResult struct {
	Plugins []LoadedPlugin `json:"plugins"`
	Errors  []string       `json:"errors"`
}

type InstallCandidate struct {
	SourcePath string   `json:"sourcePath"`
	Manifest   Manifest `json:"manifest"`
}

type MenuLocation string

const MenuEditorSelection MenuLocation = "editor.selection"

type Command struct {
	PluginID   string         `json:"pluginId"`
	ID         string         `json:"id"`
	Title      string         `json:"title"`
	Keybinding string         `json:"keybinding,omitempty"`
	Menus      []MenuLocation `json:"menus,omitempty"`
}

type StatusItem struct {
	PluginID  string `json:"pluginId"`
	ID        string `json:"id"`
	Text      string `json:"text"`
	Tooltip   string `json:"tooltip,omitempty"`
	CommandID string `json:"commandId,omitempty"`
}

type ClockChip struct {
	Active, Paused      bool
	Label, Compact, Tip string
	Progress            float32
}

type View struct {
	Clock    func() ClockChip `json:"-"`
	PluginID string           `json:"pluginId"`
	ID       string           `json:"id"`
	Title    string           `json:"title"`
	Icon     *Icon            `json:"icon,omitempty"`
}

type Screen struct {
	PluginID string `json:"pluginId"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Icon     *Icon  `json:"icon,omitempty"`
}

type Modal struct {
	PluginID string `json:"pluginId"`
	ID       string `json:"id"`
	Title    string `json:"title"`
}

type Selection struct {
	DocumentPath *string `json:"documentPath"`
	From         int     `json:"from"`
	To           int     `json:"to"`
	Head         int     `json:"head"`
	Line         int     `json:"line"`
	Text         string  `json:"text"`
}

type Anchor struct {
	ID            string `json:"id"`
	PluginID      string `json:"pluginId"`
	DocumentPath  string `json:"documentPath"`
	From          int    `json:"from"`
	To            int    `json:"to"`
	SelectedText  string `json:"selectedText"`
	ContextBefore string `json:"contextBefore"`
	ContextAfter  string `json:"contextAfter"`
	UpdatedAt     int64  `json:"updatedAt"`
}

type AnchorStore struct {
	Version int      `json:"version"`
	Anchors []Anchor `json:"anchors"`
}

type TextChange struct {
	From         int    `json:"from"`
	To           int    `json:"to"`
	InsertedText string `json:"insertedText"`
}

type DocumentChange struct {
	CharacterDelta int        `json:"-"`
	DocumentPath   *string    `json:"documentPath"`
	Version        int        `json:"version"`
	Changes        TextChange `json:"changes"`
	Text           string     `json:"text,omitempty"`
}

type WorkspaceSnapshot struct {
	Name       *string `json:"name"`
	HasProject bool    `json:"hasProject"`
}

type ThemePayload struct {
	ID     string            `json:"id"`
	Mode   string            `json:"mode"` // "light" or "dark"
	Tokens map[string]string `json:"tokens"`
}

type HostRequest struct {
	PluginID string          `json:"pluginId"`
	Method   string          `json:"method"`
	Args     json.RawMessage `json:"args"`
}
