package plugin

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

var validModifiers = map[string]bool{
	"mod":    true,
	"ctrl":   true,
	"cmd":    true,
	"shift":  true,
	"alt":    true,
	"option": true,
}

// IsValidKeybinding matches Then's src/plugins/keybindings.ts isValidThenPluginKeybinding.
func IsValidKeybinding(binding string) bool {
	parts := splitKeybinding(binding)
	if len(parts) < 2 {
		return false
	}
	key := parts[len(parts)-1]
	if key == "" || validModifiers[key] {
		return false
	}
	hasMod := false
	for _, mod := range parts[:len(parts)-1] {
		if !validModifiers[mod] {
			return false
		}
		if mod == "mod" || mod == "ctrl" || mod == "cmd" {
			hasMod = true
		}
	}
	return hasMod
}

// ParseKeybinding converts a valid Then plugin keybinding (e.g. "Mod+Alt+M") into a MyGo ui.Modifiers + ui.Key.
func ParseKeybinding(binding string) (ui.Modifiers, ui.Key, bool) {
	if !IsValidKeybinding(binding) {
		return 0, 0, false
	}
	parts := splitKeybinding(binding)
	var mods ui.Modifiers
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "mod", "ctrl", "cmd":
			mods |= ui.Cmd
		case "shift":
			mods |= ui.Shift
		case "alt", "option":
			mods |= ui.Alt
		}
	}
	key, ok := parseKeyToken(parts[len(parts)-1])
	if !ok {
		return 0, 0, false
	}
	return mods, key, true
}

func splitKeybinding(binding string) []string {
	raw := strings.Split(binding, "+")
	out := make([]string, 0, len(raw))
	for _, part := range raw {
		p := strings.ToLower(strings.TrimSpace(part))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseKeyToken(tok string) (ui.Key, bool) {
	if len(tok) == 1 {
		c := tok[0]
		if c >= 'a' && c <= 'z' {
			return ui.KeyA + ui.Key(c-'a'), true
		}
		if c >= '0' && c <= '9' {
			return ui.Key0 + ui.Key(c-'0'), true
		}
		switch c {
		case '-':
			return ui.KeyMinus, true
		case '=':
			return ui.KeyEqual, true
		case '[':
			return ui.KeyBracketLeft, true
		case ']':
			return ui.KeyBracketRight, true
		case ';':
			return ui.KeySemicolon, true
		case '\'':
			return ui.KeyQuote, true
		case ',':
			return ui.KeyComma, true
		case '.':
			return ui.KeyPeriod, true
		case '/':
			return ui.KeySlash, true
		case '\\':
			return ui.KeyBackslash, true
		case '`':
			return ui.KeyBackquote, true
		}
	}
	switch tok {
	case "enter", "return":
		return ui.KeyEnter, true
	case "escape", "esc":
		return ui.KeyEscape, true
	case "tab":
		return ui.KeyTab, true
	case "space", " ":
		return ui.KeySpace, true
	case "backspace":
		return ui.KeyBackspace, true
	case "delete", "del":
		return ui.KeyDelete, true
	case "arrowup", "up":
		return ui.KeyUp, true
	case "arrowdown", "down":
		return ui.KeyDown, true
	case "arrowleft", "left":
		return ui.KeyLeft, true
	case "arrowright", "right":
		return ui.KeyRight, true
	case "home":
		return ui.KeyHome, true
	case "end":
		return ui.KeyEnd, true
	case "pageup":
		return ui.KeyPageUp, true
	case "pagedown":
		return ui.KeyPageDown, true
	case "f1":
		return ui.KeyF1, true
	case "f2":
		return ui.KeyF2, true
	case "f3":
		return ui.KeyF3, true
	case "f4":
		return ui.KeyF4, true
	case "f5":
		return ui.KeyF5, true
	case "f6":
		return ui.KeyF6, true
	case "f7":
		return ui.KeyF7, true
	case "f8":
		return ui.KeyF8, true
	case "f9":
		return ui.KeyF9, true
	case "f10":
		return ui.KeyF10, true
	case "f11":
		return ui.KeyF11, true
	case "f12":
		return ui.KeyF12, true
	}
	return 0, false
}
