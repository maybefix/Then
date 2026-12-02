package editor

import (
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"thennative/internal/notation"
)

// ImageLoader returns the picture at an absolute path or an http(s) address:
// nil and false while it loads, nil and true when it cannot be read.
type ImageLoader func(path string) (bitmap *ui.Bitmap, failed bool)

// SetImages gives the editor the document's path, against which relative
// image sources resolve, and the loader for previews.
func (e *Editor) SetImages(documentPath string, load ImageLoader) {
	e.images.document, e.images.load = documentPath, load
}

type imageHover struct {
	document string
	load     ImageLoader
	key      string
	since    time.Time
	revision uint64
	hit      imageHit
}

type imageHit struct {
	notation.ImageSpan
	rect ui.Rect // the notation's cells, local to the editor
}

var (
	webImage       = regexp.MustCompile(`(?i)^https?://`)
	otherScheme    = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	windowsAbsPath = regexp.MustCompile(`(?i)^[a-z]:[\\/]`)
)

// resolveImage is Then's resolveLocalImagePath: a Windows absolute path, or a
// path relative to the document's folder. Web addresses, other schemes and
// root-relative paths are not local files.
func resolveImage(src, document string) (path string, web bool) {
	if trimmed := strings.TrimSpace(src); webImage.MatchString(trimmed) {
		return trimmed, true
	}
	src = strings.TrimSpace(src)
	if decoded, err := url.PathUnescape(src); err == nil {
		src = decoded
	}
	switch {
	case src == "":
		return "", false
	case windowsAbsPath.MatchString(src):
		return filepath.Clean(src), false
	case otherScheme.MatchString(src), strings.HasPrefix(src, "/"), strings.HasPrefix(src, `\`), document == "":
		return "", false
	}
	return filepath.Join(filepath.Dir(document), filepath.FromSlash(src)), false
}

// imagesOnLine gives a line's image notations in absolute rune positions.
func (e *Editor) imagesOnLine(text ui.TextSnapshot, start int) []notation.ImageSpan {
	line := text.Slice(start, start+lineLength(text, start))
	spans := notation.Images(line)
	for i := range spans {
		spans[i].From = start + utf8.RuneCountInString(line[:spans[i].From])
		spans[i].To = start + utf8.RuneCountInString(line[:spans[i].To])
	}
	return spans
}

func lineLength(text ui.TextSnapshot, start int) int {
	a, z := text.LineRange(text.LineAt(start))
	return z - a
}

func inImage(spans []notation.ImageSpan, at int) bool {
	for _, span := range spans {
		if at >= span.From && at < span.To {
			return true
		}
	}
	return false
}

// imageAt finds the image notation under a local point and the box around
// all of its cells.
func (e *Editor) imageAt(x, y float32) (imageHit, bool) {
	col, row := e.hit(x, y)
	g := e.geometry
	rect := g.Cell(col, row)
	if g.Horizontal && x < rect.X || !g.Horizontal && y < rect.Y {
		row--
		rect = g.Cell(col, row)
	}
	text := e.Text()
	line := e.layout.Column(text, col)
	if row < 0 || row >= len(line.Cells) || x < rect.X || x >= rect.X+rect.W || y < rect.Y || y >= rect.Y+rect.H {
		return imageHit{}, false
	}
	at := line.LineStart + line.Cells[row].Start
	for _, span := range e.imagesOnLine(text, line.LineStart) {
		if at < span.From || at >= span.To {
			continue
		}
		first, _ := e.layout.LocateStart(text, span.From)
		last, _ := e.layout.LocateStart(text, max(span.From, span.To-1))
		var box ui.Rect
		for c := first; c <= last; c++ {
			column := e.layout.Column(text, c)
			for r, cell := range column.Cells {
				if s := column.LineStart + cell.Start; s >= span.From && s < span.To {
					box = union(box, g.Cell(c, r))
				}
			}
		}
		return imageHit{span, box}, true
	}
	return imageHit{}, false
}

func union(a, b ui.Rect) ui.Rect {
	if a.W == 0 && a.H == 0 {
		return b
	}
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return ui.Rect{X: x, Y: y, W: max(a.X+a.W, b.X+b.W) - x, H: max(a.Y+a.H, b.Y+b.H) - y}
}

// imagePreview is Then's ImageHoverPreview: 250 ms after the pointer rests on
// an image notation, the picture floats beside it with its alt text and
// source. Typing or moving away hides it.
func (e *Editor) imagePreview(c *ui.Context, canvas ui.Element, disabled bool) {
	h := &e.images
	x, y, inside := canvas.PointerPosition()
	var hit imageHit
	found := false
	if inside && canvas.Hovered() && !disabled && e.marked == nil {
		hit, found = e.imageAt(x, y)
	}
	if h.revision != e.Revision() {
		// Typing hides the preview until the pointer rests again.
		h.key, h.revision = "", e.Revision()
	}
	if !found {
		h.key = ""
		return
	}
	key := hit.Src + "|" + string(rune(hit.From))
	if key != h.key {
		h.key, h.since, h.hit = key, c.Now(), hit
	}
	if wait := 250*time.Millisecond - c.Now().Sub(h.since); wait > 0 {
		c.After(wait)
		return
	}
	bounds := canvas.Bounds()
	anchor := h.hit.rect
	anchor.X += bounds.X
	anchor.Y += bounds.Y
	e.drawImagePreview(c, anchor, h.hit.ImageSpan)
}

func (e *Editor) drawImagePreview(c *ui.Context, anchor ui.Rect, span notation.ImageSpan) {
	t := c.Theme()
	width, height := c.Size()
	const gap, maxW, maxH = float32(8), float32(348), float32(280)
	path, _ := resolveImage(span.Src, e.images.document)
	var bitmap *ui.Bitmap
	message := ""
	switch {
	case path == "" && e.images.document == "":
		message = "原稿ファイルを保存すると、相対パスの画像を表示できます"
	case path == "" || e.images.load == nil:
		message = "この画像は表示できません（作品フォルダ内の画像か、http/https の URL を指定してください）"
	default:
		var failed bool
		bitmap, failed = e.images.load(path)
		switch {
		case failed:
			message = "画像を読み込めませんでした"
		case bitmap == nil:
			message = "読み込み中…"
			c.After(100 * time.Millisecond)
		}
	}
	var imageW, imageH float32
	if bitmap != nil {
		w, h := ui.ImageSize(bitmap)
		scale := min(1, maxW/max(1, w), maxH/max(1, h))
		imageW, imageH = w*scale, h*scale
	}
	panelW := min(float32(360), max(imageW+12, 200))
	// Vertical text moves left, so the preview goes to the side with more
	// room; horizontal text puts it below, or above when that is roomier.
	var left, top, bottom float32
	above := false
	if !e.geometry.Horizontal {
		top = max(gap, min(anchor.Y, height-gap-120))
		if anchor.X > width-(anchor.X+anchor.W) {
			left = max(gap, anchor.X-gap-panelW)
		} else {
			left = min(width-panelW-gap, anchor.X+anchor.W+gap)
		}
	} else {
		left = max(gap, min(anchor.X, width-gap-panelW))
		if height-(anchor.Y+anchor.H) >= anchor.Y {
			top = anchor.Y + anchor.H + gap
		} else {
			above, bottom = true, height-anchor.Y+gap
		}
	}
	ui.Overlay(c.Key("image preview"), func() {
		panel := ui.Column(c).Absolute().Left(left).Width(panelW).Gap(6).Padding(6).Label("画像のプレビュー").Role(ui.RoleTooltip).
			Background(t.Surface).Border(1, t.Border).Radius(5).Shadow(0, 16, 34, 0, ui.Hex("#000000").Alpha(.32))
		if above {
			panel.Bottom(bottom)
		} else {
			panel.Top(top)
		}
		panel.Children(func() {
			if bitmap != nil {
				ui.Image(c, bitmap).Size(imageW, imageH).AlignSelf(ui.Center).Label(span.Alt)
			}
			if message != "" {
				ui.Text(c, message).FontSize(11).TextColor(t.TextMuted)
			}
			if strings.TrimSpace(span.Alt) != "" {
				ui.Text(c, span.Alt).FontSize(11).AlignSelf(ui.Center)
			}
			ui.Text(c, span.Src).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0)
		})
	})
}
