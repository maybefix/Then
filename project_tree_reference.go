package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
)

type treeReference struct {
	panel       panelWindow
	path        string
	image       *ui.Bitmap
	job         *byte
	failed      bool
	page, pages int
	zoom        float32
}

var referencePDFPool = sync.OnceValues(func() (pdfium.Pool, error) {
	return webassembly.Init(webassembly.Config{
		MaxTotal: 1, MaxIdle: 1, ReuseWorkers: true, FSConfig: wazero.NewFSConfig(),
	})
})

func (a *application) closeTreeReference() {
	a.hidePanel(&a.treeReference.panel, panelClosed)
}

func (a *application) openTreeReference(path string) {
	r := &a.treeReference
	if !samePath(r.path, path) || r.panel.status == panelClosed {
		*r = treeReference{path: path, zoom: 1}
		a.loadTreeReference(0)
	}
	a.openPanel(&r.panel)
}

func (r *treeReference) isPDF() bool {
	return strings.EqualFold(filepath.Ext(r.path), ".pdf")
}

func (a *application) loadTreeReference(page int) {
	r := &a.treeReference
	path, isPDF, job := r.path, r.isPDF(), new(byte)
	r.image, r.job, r.failed = nil, job, false
	load := func() {
		var bitmap *ui.Bitmap
		var pages int
		var err error
		if isPDF {
			bitmap, pages, err = readReferencePDF(path, page)
		} else {
			var data []byte
			if data, err = os.ReadFile(path); err == nil {
				bitmap, err = ui.DecodeBitmapScaled(data, 1600)
			}
		}
		apply := func() {
			if r.job == job {
				r.image, r.page, r.pages = bitmap, page, pages
				r.failed, r.job = err != nil, nil
				a.bumpPanels()
			}
		}
		if a.window == nil {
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
}

func readReferencePDF(path string, page int) (*ui.Bitmap, int, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	pool, err := referencePDFPool()
	if err != nil {
		return nil, 0, err
	}
	engine, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		return nil, 0, err
	}
	defer engine.Close()
	doc, err := engine.OpenDocument(&requests.OpenDocument{FileReader: file, FileReaderSize: info.Size()})
	if err != nil {
		return nil, 0, err
	}
	defer engine.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	count, err := engine.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return nil, 0, err
	}
	if page >= count.PageCount {
		return nil, count.PageCount, fmt.Errorf("PDF page %d exceeds page count %d", page+1, count.PageCount)
	}
	result, err := engine.RenderPageInPixels(&requests.RenderPageInPixels{
		Page:  requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: page}},
		Width: 1600, Height: 1600,
	})
	if err != nil {
		return nil, count.PageCount, err
	}
	defer result.Cleanup()
	return ui.NewBitmap(result.Result.Image), count.PageCount, nil
}

func (a *application) treeReferencePanel(dock dockLayout, width, height float32, disabled bool) {
	r := &a.treeReference
	if r.panel.status != panelOpen {
		return
	}
	title := "資料 " + filepath.Base(r.path)
	frame := ui.Rect{X: 72, Y: 96, W: 360, H: 260}
	if r.isPDF() {
		frame.W, frame.H = 320, 280
	}
	activeFrame := frame
	if dockRect, _, _, _, isDocked := dock.rectFor(&r.panel, width, height); isDocked && !(r.panel.dragging && r.panel.dragTornOff) {
		activeFrame = dockRect
	} else if r.panel.dragging {
		activeFrame = r.panel.draft
	} else if r.panel.frame.W != 0 {
		activeFrame = r.panel.frame
	}
	actual := fitPanel(activeFrame, width, height)
	a.floatingPanel(&r.panel, dock, title, "資料パネルを閉じる", frame, width, height, disabled, func(_ ui.Element, _ float32) {
		if r.isPDF() {
			a.pdfReferenceToolbar(disabled)
		}
		if r.image == nil {
			label := "読み込み中..."
			if r.failed {
				label = "資料を読み込めませんでした"
			}
			ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			return
		}
		if !r.isPDF() {
			ui.Image(r.image).Fit(ui.ScaleDown).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label(filepath.Base(r.path))
			return
		}
		imageWidth, imageHeight := ui.ImageSize(r.image)
		fit := min(max(1, actual.W-18)/imageWidth, max(1, actual.H-80)/imageHeight)
		ui.ScrollView().Key(r.page).Style(s.Grow(1), s.MinHeight(0), s.Padding(5)).ScrollbarAxes(true, true).
			TrackScroll(a.scrollState(fmt.Sprintf("panel:ref:%s:%d", r.path, r.page))).
			Children(func() {
				ui.Image(r.image).Style(s.Width(imageWidth*fit*r.zoom), s.Height(imageHeight*fit*r.zoom), s.NoShrink(true)).
					Label(fmt.Sprintf("PDF の %d ページ目", r.page+1))
			})
	})
}

func (a *application) pdfReferenceToolbar(disabled bool) {
	r := &a.treeReference
	ui.Row().Style(s.Height(30), s.NoShrink(true), s.Gap(5), s.Padding(0, 8), s.Align(s.Center)).Children(func() {
		blocked := disabled || r.job != nil || r.image == nil
		homeButton("前", 23, 11, blocked || r.page <= 0).OnClick(func() { a.loadTreeReference(r.page - 1); a.bumpPanels() })
		pages := "—"
		if r.pages > 0 {
			pages = fmt.Sprintf("%d / %d", r.page+1, r.pages)
		}
		ui.Text(pages).Style(s.FontSize(11), s.SingleLine(true), s.NoShrink(true))
		homeButton("次", 23, 11, blocked || r.page+1 >= r.pages).OnClick(func() { a.loadTreeReference(r.page + 1); a.bumpPanels() })
		ui.Box().Style(s.Grow(1))
		homeButton("−", 23, 11, blocked || r.zoom <= .5).Label("縮小").OnClick(func() { r.zoom = max(.5, r.zoom-.25); a.bumpPanels() })
		homeButton("+", 23, 11, blocked || r.zoom >= 3).Label("拡大").OnClick(func() { r.zoom = min(3, r.zoom+.25); a.bumpPanels() })
	})
}
