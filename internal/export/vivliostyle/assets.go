// Package vivliostyle embeds the bundled Vivliostyle Viewer assets (without
// source maps) so PDF preview and export run offline with no external browser.
package vivliostyle

import (
	"embed"
	"io/fs"
)

//go:embed all:viewer
var viewerEmbed embed.FS

// ViewerFS returns the embedded Vivliostyle Viewer rooted at its index.html.
func ViewerFS() fs.FS {
	sub, err := fs.Sub(viewerEmbed, "viewer")
	if err != nil {
		panic(err)
	}
	return sub
}
