// Package platform contains desktop-specific presentation defaults.
package platform

import "runtime"

// MonoFont is Then's code face (--code-font-family).
func MonoFont() string {
	switch runtime.GOOS {
	case "windows":
		return "BIZ UDGothic, MS Gothic, Consolas, monospace"
	case "darwin":
		return "Osaka-Mono, Menlo, monospace"
	default:
		return "Noto Sans Mono CJK JP, DejaVu Sans Mono, monospace"
	}
}

func DefaultFont() string {
	switch runtime.GOOS {
	case "windows":
		return "Yu Mincho, MS Mincho, Yu Gothic, serif"
	case "darwin":
		return "Hiragino Mincho ProN, Hiragino Sans, serif"
	default:
		return "Noto Serif CJK JP, Noto Sans CJK JP, IPA Mincho, serif"
	}
}
