package main

import (
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// editorImage is the loader behind the body's image previews (Then's
// ImageHoverPreview): pictures are read and decoded in the background and
// kept for the session, a few dozen at most.
type editorImage struct {
	bitmap  *ui.Bitmap
	failed  bool
	loading bool
}

const editorImageLimit = 20 << 20

func (a *application) editorImage(path string) (*ui.Bitmap, bool) {
	if a.editorImages == nil || len(a.editorImages) > 48 {
		a.editorImages = make(map[string]*editorImage)
	}
	if entry := a.editorImages[path]; entry != nil {
		return entry.bitmap, entry.failed
	}
	entry := &editorImage{loading: true}
	a.editorImages[path] = entry
	load := func() {
		bitmap, err := readEditorImage(path)
		apply := func() {
			entry.bitmap, entry.failed, entry.loading = bitmap, err != nil, false
		}
		if a.postFileResult == nil {
			apply()
		} else {
			a.postFileResult(apply)
		}
	}
	if a.window == nil {
		load()
	} else {
		go load()
	}
	return entry.bitmap, entry.failed
}

func readEditorImage(path string) (*ui.Bitmap, error) {
	var data []byte
	var err error
	if strings.HasPrefix(strings.ToLower(path), "http://") || strings.HasPrefix(strings.ToLower(path), "https://") {
		client := http.Client{Timeout: 15 * time.Second}
		var response *http.Response
		if response, err = client.Get(path); err != nil {
			return nil, err
		}
		defer response.Body.Close()
		if response.StatusCode/100 != 2 {
			return nil, os.ErrNotExist
		}
		data, err = io.ReadAll(io.LimitReader(response.Body, editorImageLimit))
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	return ui.DecodeBitmapScaled(data, 1600)
}
