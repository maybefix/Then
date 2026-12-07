package main

import "github.com/egoist/mygo/ui"

// canvasGlyphs are the fixed Then's CanvasGlyph icons (CanvasWindowApp.tsx, 6b8766b).
var canvasGlyphs = map[string]*ui.SVG{
	"select":      writingIcon("1.8", `<path d="m5 3 7 17 2-7 7-2z"/>`),
	"text":        writingIcon("1.8", `<path d="M5 5h14"/><path d="M12 5v14"/><path d="M8 19h8"/>`),
	"group":       writingIcon("1.8", `<rect x="5" y="5" width="14" height="14" rx="2"/><path d="M8 9h8"/><path d="M8 13h5"/>`),
	"edge":        writingIcon("1.8", `<circle cx="6" cy="12" r="2.5"/><circle cx="18" cy="12" r="2.5"/><path d="M8.5 12h7"/>`),
	"trash":       writingIcon("1.8", `<path d="M4 7h16"/><path d="M9 7V4h6v3"/><path d="m6 7 1 13h10l1-13"/>`),
	"plus":        writingIcon("1.8", `<path d="M12 5v14"/><path d="M5 12h14"/>`),
	"grip":        writingIcon("1.8", `<circle cx="9" cy="7" r="1"/><circle cx="15" cy="7" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="9" cy="17" r="1"/><circle cx="15" cy="17" r="1"/>`),
	"chevronUp":   writingIcon("1.8", `<path d="m7 14 5-5 5 5"/>`),
	"chevronDown": writingIcon("1.8", `<path d="m7 10 5 5 5-5"/>`),
	"target":      writingIcon("1.8", `<circle cx="12" cy="12" r="7"/><circle cx="12" cy="12" r="2"/><path d="M12 3v3"/><path d="M21 12h-3"/><path d="M12 21v-3"/><path d="M3 12h3"/>`),
	"copy":        writingIcon("1.8", `<rect x="8" y="8" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v1"/>`),
	"reset":       writingIcon("1.8", `<path d="M4 4v6h6"/><path d="M20 20v-6h-6"/><path d="M20 10a8 8 0 0 0-13.5-4.5L4 8"/><path d="M4 14a8 8 0 0 0 13.5 4.5L20 16"/>`),
	"manuscript":  writingIcon("1.8", `<path d="M7 3h7l4 4v14H7Z"/><path d="M14 3v4h4"/><path d="M10 11h5"/><path d="M10 14.5h5"/><path d="M10 18h3"/>`),
	"insert":      writingIcon("1.8", `<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z"/><path d="M12 10v7m-3.5-3.5h7"/>`),
	"send":        writingIcon("1.8", `<path d="M5 12h13"/><path d="m12 5 7 7-7 7"/>`),
	"help":        writingIcon("1.8", `<circle cx="12" cy="12" r="9"/><path d="M9.5 9a2.7 2.7 0 0 1 5.1 1.2c0 1.8-2.6 2.2-2.6 4"/><path d="M12 18h.01"/>`),
	"edit":        writingIcon("1.8", `<path d="M4 20h4l10.5-10.5a2.1 2.1 0 0 0-3-3L5 17v3z"/><path d="M13.5 7.5l3 3"/>`),
	"style":       writingIcon("1.8", `<path d="M5 19 10 5h4l5 14"/><path d="M7 14h10"/><path d="M20 5v14"/>`),
	"reference":   writingIcon("1.8", `<path d="M7 3.5h8l3 3V20H7V3.5Z"/><path d="M15 3.5V7h3"/><path d="M9.5 11h5"/><path d="M9.5 14h5"/><path d="M9.5 17h3.5"/>`),
	"fit":         writingIcon("1.8", `<path d="M4 9V4h5"/><path d="M20 9V4h-5"/><path d="M4 15v5h5"/><path d="M20 15v5h-5"/>`),
	"undo":        writingIcon("1.8", `<path d="M9 14 4 9l5-5"/><path d="M4 9h10a6 6 0 0 1 0 12h-3"/>`),
	"redo":        writingIcon("1.8", `<path d="m15 14 5-5-5-5"/><path d="M20 9H10a6 6 0 0 0 0 12h3"/>`),
	"panel":       writingIcon("1.8", `<rect x="3.5" y="5" width="17" height="14" rx="2"/><path d="M14.5 5v14"/><path d="M17 9h1"/><path d="M17 12h1"/>`),
	"window":      writingIcon("1.8", `<rect x="3.5" y="7.5" width="12" height="12" rx="2"/><path d="M11 4h9v9"/><path d="m20 4-8.5 8.5"/>`),
}
