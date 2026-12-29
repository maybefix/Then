package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The pool has one worker. Keep only the most recently used document open.
type pdfSessionState struct {
	sync.Mutex
	owner *byte
	path  string
	doc   *pdfDocument
	file  *os.File
	timer *time.Timer
}

var pdfSession pdfSessionState

func (p *pdfSessionState) reset() {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	if p.doc != nil {
		p.doc.close()
		if p.file != nil {
			p.file.Close()
		}
		p.doc = nil
		p.file = nil
	}
}

func (p *pdfSessionState) release(id *byte) {
	p.Lock()
	defer p.Unlock()
	if p.owner == id {
		p.reset()
	}
}

func (p *pdfSessionState) page(owner *byte, path string, index int) (*ui.Bitmap, int, error) {
	p.Lock()
	defer p.Unlock()
	if p.doc == nil || p.owner != owner || p.path != path {
		p.reset()
		file, err := os.Open(path)
		if err != nil {
			return nil, 0, err
		}
		info, err := file.Stat()
		if err == nil {
			// PDFium seeks before every block. SectionReader uses ReadAt without a separate file seek.
			var source io.ReadSeeker = io.NewSectionReader(file, 0, info.Size())
			if info.Size() <= 16<<20 {
				data := make([]byte, info.Size())
				_, err = io.ReadFull(file, data)
				file.Close()
				file = nil
				source = bytes.NewReader(data)
			}
			if err == nil {
				p.doc, err = openPDFSource(source, info.Size())
			}
		}
		if err != nil {
			if file != nil {
				file.Close()
			}
			return nil, 0, err
		}
		p.owner, p.path, p.file = owner, path, file
	}
	if p.timer != nil {
		p.timer.Stop()
	}
	defer func() {
		var timer *time.Timer
		timer = time.AfterFunc(20*time.Second, func() {
			p.Lock()
			defer p.Unlock()
			if p.timer == timer {
				p.reset()
			}
		})
		p.timer = timer
	}()
	return p.doc.render(index)
}

type pdfReader struct {
	id                   *byte
	scroll               *ui.ScrollState
	cache                map[int]*ui.Bitmap
	errors               map[int]string
	ratios               map[int]float32
	ratio, width, offset float32
	jump                 bool
	first, last          int
	backward             bool
	lastY                float32
}

func (a *application) jumpPDF(r *treeReference, page int) {
	if r.pdf == nil || r.failed {
		r.pdf = &pdfReader{id: new(byte), scroll: ui.NewScrollState(), cache: map[int]*ui.Bitmap{}, errors: map[int]string{}, ratios: map[int]float32{}}
		r.failed = false
		r.loadError = ""
	}
	r.page = max(0, page)
	r.pdf.jump = true
	delete(r.pdf.errors, r.page)
	if img := r.pdf.cache[r.page]; img != nil {
		r.image = img
		return
	}
	if r.job == nil {
		a.requestPDF(r, r.page)
	}
}

func (a *application) requestPDF(r *treeReference, index int) {
	p, path, job := r.pdf, r.path, new(byte)
	r.job = job
	initial := r.image == nil
	async := a.window != nil
	load := func() {
		img, n, err := pdfSession.page(p.id, path, index)
		if initial && n > 0 && index >= n {
			index = n - 1
			img, n, err = pdfSession.page(p.id, path, index)
		}
		apply := func() {
			if r.job != job || r.pdf != p {
				return
			}
			r.job = nil
			if err != nil {
				p.errors[index] = pdfLoadMessage(err)
				if initial {
					r.failed = true
					r.loadError = p.errors[index]
				}
			} else {
				w, h := ui.ImageSize(img)
				if h/w != p.ratio && !initial {
					p.ratios[index] = h / w
				}
				if initial {
					p.ratio = h / w
					r.page = index
				}
				r.pages = n
				p.cache[index] = img
				if index == r.page {
					r.image = img
				}
			}
			if async || initial {
				a.bumpPanels()
			}
		}
		if async {
			// Page arrival only invalidates the reference panel.
			a.window.Update(apply)
		} else {
			apply()
		}
	}
	if async {
		go load()
	} else {
		load()
	}
}

const pdfGap = 10

func (p *pdfReader) height(i int) float32 {
	ratio := p.ratios[i]
	if ratio == 0 {
		ratio = p.ratio
	}
	return p.width*ratio + pdfGap
}

func (p *pdfReader) top(i int) float32 {
	v := float32(i) * (p.width*p.ratio + pdfGap)
	for j, ratio := range p.ratios {
		if j < i {
			v += (ratio - p.ratio) * p.width
		}
	}
	return v
}

// Keep the scroll extent for the entire document, but only render the viewport
// and its neighbors. Unknown page sizes use the initial page aspect ratio.
func (a *application) preparePDF(r *treeReference, frame ui.Rect) {
	p := r.pdf
	if p == nil || r.image == nil {
		return
	}
	y := p.scroll.Y()
	width := max(1, frame.W-24) * r.zoom
	oldTop := p.top(r.page)
	if p.jump || width != p.width || oldTop-p.offset > .5 || oldTop-p.offset < -.5 {
		fraction := (y - p.offset) / p.height(r.page)
		if p.jump {
			fraction = 0
			p.jump = false
		}
		p.width = width
		y = max(0, p.top(r.page)+fraction*p.height(r.page))
		p.scroll.ScrollTo(p.scroll.X(), y)
	}
	if y != p.lastY {
		p.backward = y < p.lastY
		p.lastY = y
	}
	lo, hi := 0, r.pages
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if p.top(mid) <= y+1 {
			lo = mid
		} else {
			hi = mid
		}
	}
	p.first = lo
	r.page = lo
	if p.scroll.MaxY() > 0 && y >= p.scroll.MaxY()-1 && y == p.scroll.Y() {
		r.page = r.pages - 1
	} else if y-p.top(lo) > p.height(lo)*.65 && lo+1 < r.pages {
		r.page++
	}
	p.offset = p.top(r.page)
	p.last = lo + 1
	for p.last < r.pages && p.top(p.last) < y+frame.H {
		p.last++
	}
	// Retain a page behind the reader but spend decoding time in the direction of travel.
	visibleEnd := p.last
	ahead, behind := 2, 1
	if p.backward {
		ahead, behind = 1, 2
	}
	p.first = max(0, p.first-behind)
	p.last = min(r.pages, p.last+ahead)
	for i := range p.cache {
		if i < p.first || i >= p.last {
			delete(p.cache, i)
		}
	}
	request := func(i int) {
		if r.job == nil && i >= p.first && i < p.last && p.cache[i] == nil && p.errors[i] == "" {
			a.requestPDF(r, i)
		}
	}
	request(r.page)
	for i := lo; i < visibleEnd && r.job == nil; i++ {
		request(i)
	}
	if p.backward {
		for i := lo - 1; i >= p.first && r.job == nil; i-- {
			request(i)
		}
	} else {
		for i := visibleEnd; i < p.last && r.job == nil; i++ {
			request(i)
		}
	}
	if img := p.cache[r.page]; img != nil {
		r.image = img
	}
}

// TrackScroll restores the last presented position whenever the page window
// is rebuilt. Apply discrete wheel steps immediately so that restoration
// cannot interrupt MyGo's animated wheel movement.
func (p *pdfReader) wheel(ev ui.ScrollEvent) bool {
	if ev.Precise || ev.DY == 0 || ev.DX != 0 || ev.Mods&(ui.Shift|ui.Ctrl) != 0 {
		return false
	}
	y := p.scroll.Y()
	next := max(0, min(p.scroll.MaxY(), y+ev.DY))
	if next == y {
		return false
	}
	p.scroll.ScrollTo(p.scroll.X(), next)
	return true
}

func (a *application) pdfPages(r *treeReference, frame ui.Rect) {
	p := r.pdf
	ui.ScrollView().Key("pdf").Style(s.Grow(1), s.MinHeight(0), s.Background(s.Palette.Border)).ScrollbarAxes(true, true).TrackScroll(p.scroll).OnScroll(p.wheel).Children(func() {
		ui.Column().Style(s.Width(max(p.width+12, frame.W-12)), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Height(p.top(p.first)+5), s.NoShrink(true))
			for i := p.first; i < p.last; i++ {
				ui.Column().Key(i).Style(s.Width(p.width), s.Height(p.height(i)-pdfGap), s.Margin(0, 0, pdfGap, 0), s.NoShrink(true), s.Background(s.Palette.Surface), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					if img := p.cache[i]; img != nil {
						ui.Image(img).Style(s.Width(p.width), s.Height(p.height(i)-pdfGap)).Label(fmt.Sprintf("PDF の %d ページ目", i+1))
					} else if msg := p.errors[i]; msg != "" {
						ui.Text(msg)
						exportSmallButton("再読み込み", false, func() { a.jumpPDF(r, i); a.bumpPanels() })
					} else {
						ui.Text(fmt.Sprintf("%d ページ目を読み込み中…", i+1))
					}
				})
			}
			ui.Box().Style(s.Height(max(0, p.top(r.pages)-p.top(p.last))), s.NoShrink(true))
		})
	})
}
