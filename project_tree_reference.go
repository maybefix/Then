package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"thennative/internal/document"
	"thennative/internal/editor"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/klippa-app/go-pdfium"
	pdferr "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

type treeReference struct {
	panel       panelWindow
	tab         *manuscriptTab
	view        *editor.Editor
	settings    writingSettings
	scale       float64
	path        string
	image       *ui.Bitmap
	job         *byte
	failed      bool
	loadError   string
	page, pages int
	zoom        float32
	pdf         *pdfReader
}

var referencePDF struct {
	sync.Mutex
	pool pdfium.Pool
}

// Cache successful initialization only, so a transient failure can be retried.
func referencePDFPool() (pdfium.Pool, error) {
	referencePDF.Lock()
	defer referencePDF.Unlock()
	if referencePDF.pool != nil {
		return referencePDF.pool, nil
	}
	var runtime wazero.RuntimeConfig
	if dir, err := os.UserCacheDir(); err == nil {
		if cache, err := wazero.NewCompilationCacheWithDir(filepath.Join(dir, "ThenNative", "pdfium")); err == nil {
			runtime = wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).WithCompilationCache(cache)
		}
	}
	config := webassembly.Config{RuntimeConfig: runtime,
		// Windows GUI builds have no console handles for WASI to inspect.
		Stdout: io.Discard, Stderr: io.Discard,
		MaxTotal: 2, MaxIdle: 2, ReuseWorkers: true, FSConfig: wazero.NewFSConfig(),
	}
	pool, err := webassembly.Init(config)
	if err != nil && runtime != nil {
		config.RuntimeConfig = nil
		pool, err = webassembly.Init(config)
	}
	if err == nil {
		referencePDF.pool = pool
	}
	return pool, err
}

func (a *application) referenceForPanel(p *panelWindow) *treeReference {
	for _, r := range a.references {
		if &r.panel == p {
			return r
		}
	}
	return nil
}

func (a *application) releaseReference(p *panelWindow) {
	r := a.referenceForPanel(p)
	if r == nil {
		return
	}
	if r.view != nil {
		r.view.DetachMirror()
	}
	r.job = nil
	if r.pdf != nil {
		go pdfSession.release(r.pdf.id)
		go pdfAhead.release(r.pdf.id)
		r.pdf = nil
	}
	a.references = slices.DeleteFunc(a.references, func(other *treeReference) bool { return other == r })
	a.panels.order = slices.DeleteFunc(a.panels.order, func(other *panelWindow) bool { return other == p })
	if tab := r.tab; tab != nil && tab.panelOnly {
		// Keep an unsaved document accessible even with autosave disabled or a conflict.
		if tab.editor.Dirty() || tab.save.autosaving {
			tab.panelOnly = false
			a.bumpTabs()
		} else {
			for _, sec := range a.continuous.sections {
				if sec.tab == tab {
					sec.owned = true
					tab.panelOnly = false
					a.tabs = slices.DeleteFunc(a.tabs, func(t *manuscriptTab) bool { return t == tab })
					return
				}
			}
			a.dropTab(tab)
		}
	}
}

func (a *application) revealReference(path string) bool {
	if a.navigationDisabled() {
		return true
	}
	for _, r := range a.references {
		if samePath(path, r.path) {
			if r.failed && r.isPDF() {
				a.loadTreeReference(r, r.page)
			}
			a.openPanel(&r.panel)
			return true
		}
	}
	return false
}

func (a *application) openTextPanel(path string) {
	if a.revealReference(path) {
		return
	}
	r, err := a.createTextReference(path)
	if err != nil {
		a.showToast("ファイルを開けませんでした")
		return
	}
	a.openPanel(&r.panel)
}

func (a *application) createTextReference(path string) (*treeReference, error) {
	tab := a.openTabForPath(path)
	// Reuse unsaved edits from a continuous section before reading the disk.
	if tab == nil && a.continuous.open {
		for _, sec := range a.continuous.sections {
			if sec.owned && sec.tab != nil && samePath(sec.path, path) {
				tab = sec.tab
				sec.owned = false
				tab.panelOnly = true
				a.insertTabAfter(tab, a.active)
				break
			}
		}
	}
	if tab == nil {
		body, file, err := document.Read(path)
		if err != nil {
			return nil, err
		}
		tab = a.newTab(body, file)
		tab.panelOnly = true
		a.insertTabAfter(tab, a.active)
	}
	r := &treeReference{path: path, tab: tab, view: tab.editor.NewMirror()}
	r.view.OnChange = func() {
		if fn := tab.editor.OnChange; fn != nil {
			fn()
		}
	}
	r.view.OnNotice = a.showToast
	r.view.OnRequest = func() {
		a.takeNotationRequest(tab, r.view)
		a.takeTidyRequest(tab, r.view)
	}
	a.applyTextPanelSettings(r)
	a.references = append(a.references, r)
	return r, nil
}

func (a *application) currentWorkspaceReferences() []persistedReferencePanel {
	if len(a.references) == 0 {
		return nil
	}
	ordered := slices.Clone(a.references)
	slices.SortStableFunc(ordered, func(x, y *treeReference) int {
		return slices.Index(a.panels.order, &x.panel) - slices.Index(a.panels.order, &y.panel)
	})
	var out []persistedReferencePanel
	for _, r := range ordered {
		if r.path == "" || r.panel.status == panelClosed {
			continue
		}
		rec := persistedReferencePanel{
			Path:    r.path,
			Text:    r.tab != nil,
			Status:  panelStatusName(r.panel.status),
			Snap:    r.panel.snap.name(),
			Restore: r.panel.restore && r.panel.status == panelMinimized,
		}
		if f := r.panel.frame; f.W > 0 && f.H > 0 {
			rec.Frame = &panelFrame{float64(f.X), float64(f.Y), float64(f.W), float64(f.H)}
		}
		if r.tab == nil && r.isPDF() {
			rec.Page = max(0, r.page)
			if r.zoom > 0 && r.zoom != 1 {
				rec.Zoom = float64(r.zoom)
			}
		}
		out = append(out, rec)
	}
	return out
}

func (a *application) setWorkspaceReferences(scope string, refs []persistedReferencePanel) {
	if scope == "" {
		return
	}
	key := workspaceTabsKey(scope)
	if len(refs) == 0 {
		delete(a.state.ReferencePanels, key)
		return
	}
	if a.state.ReferencePanels == nil {
		a.state.ReferencePanels = map[string][]persistedReferencePanel{}
	}
	a.state.ReferencePanels[key] = refs
}

func (a *application) saveWorkspaceReferences(scope string) {
	if scope == "" {
		return
	}
	a.setWorkspaceReferences(scope, a.currentWorkspaceReferences())
}

const maxRestoredReferencePanels = 16

// resolveRestoredReferenceSnap returns a safe snap zone for a restored
// reference panel without mutating or evicting already-open panels (e.g. a
// panel docked while working in another library).
func (a *application) resolveRestoredReferenceSnap(panel *panelWindow, want panelSnapZone) panelSnapZone {
	if panel == nil || !want.isSnapped() {
		return snapNone
	}
	others := a.openDockedOnSide(want, panel)
	switch len(others) {
	case 0:
		return want
	case 1:
		other := others[0]
		if want.isTop() && other.snap.isBottom() {
			return want
		}
		if want.isBottom() && other.snap.isTop() {
			return want
		}
		return snapNone
	default:
		return snapNone
	}
}

func (a *application) placeRestoredFloatingReference(r *treeReference, placed []ui.Rect) {
	if r == nil || r.panel.frame.W > 0 || r.panel.snap.isSnapped() || a.ui.ctx == nil {
		return
	}
	w, h, _, _ := a.peekStageSize()
	if w <= 0 || h <= 0 {
		return
	}
	occupied := make([]ui.Rect, 0, len(a.panels.order)+len(placed))
	for _, other := range a.panels.order {
		if other != &r.panel && other.status == panelOpen && other.shown.W > 0 {
			occupied = append(occupied, other.shown)
		}
	}
	occupied = append(occupied, placed...)
	if len(occupied) == 0 {
		return
	}
	def := r.defaultFrame()
	r.panel.frame = nextPanelFrame(w, h, def.W, def.H, occupied)
}

func (a *application) restoreWorkspaceReferences(project *document.Project) {
	if project == nil || project.Path == "" || len(a.state.ReferencePanels) == 0 {
		return
	}
	saved := a.state.ReferencePanels[workspaceTabsKey(project.Path)]
	if len(saved) == 0 {
		return
	}
	scopeRoot := cmpOr(project.LibraryRoot, project.Path)
	seen := make(map[string]bool, len(a.references)+len(saved))
	for _, existing := range a.references {
		if existing.path != "" {
			seen[workspaceTabsKey(existing.path)] = true
		}
	}
	var placed []ui.Rect
	restoredCount := 0
	for _, rec := range saved {
		if restoredCount >= maxRestoredReferencePanels {
			break
		}
		if rec.Path == "" || !within(rec.Path, scopeRoot) {
			continue
		}
		if rec.Text == isReferenceFileExt(rec.Path) {
			continue
		}
		pathKey := workspaceTabsKey(rec.Path)
		if seen[pathKey] {
			continue
		}
		info, err := os.Stat(rec.Path)
		if err != nil || info.IsDir() {
			continue
		}
		var r *treeReference
		if rec.Text {
			r, err = a.createTextReference(rec.Path)
			if err != nil {
				continue
			}
		} else {
			zoom := float32(1)
			if finite(rec.Zoom) && rec.Zoom > 0 {
				zoom = max(float32(.5), min(float32(3), float32(rec.Zoom)))
			}
			page := max(0, rec.Page)
			r = &treeReference{path: rec.Path, zoom: zoom, page: page}
			a.references = append(a.references, r)
			a.loadTreeReference(r, page)
		}
		seen[pathKey] = true
		if f := rec.Frame; f != nil && finite(f.X, f.Y, f.Width, f.Height) && f.Width > 0 && f.Height > 0 {
			r.panel.frame = ui.Rect{X: float32(f.X), Y: float32(f.Y), W: float32(f.Width), H: float32(f.Height)}
		}
		wantSnap := parsePanelSnapZone(rec.Snap)
		if rec.Status == "minimized" {
			r.panel.snap = wantSnap
			r.panel.status = panelMinimized
			r.panel.restore = rec.Restore
		} else {
			r.panel.snap = a.resolveRestoredReferenceSnap(&r.panel, wantSnap)
			if !r.panel.snap.isSnapped() {
				a.placeRestoredFloatingReference(r, placed)
				frame := r.panel.frame
				if frame.W == 0 {
					frame = r.defaultFrame()
				}
				placed = append(placed, frame)
			}
			r.panel.status = panelOpen
			r.panel.restore = false
		}
		a.panels.raise(&r.panel)
		restoredCount++
	}
	if restoredCount > 0 {
		a.bumpDock()
		a.bumpPanels()
	}
}

func (a *application) openTreeReference(path string) {
	if a.revealReference(path) {
		return
	}
	r := &treeReference{path: path, zoom: 1}
	a.references = append(a.references, r)
	a.loadTreeReference(r, 0)
	a.openPanel(&r.panel)
}

func (r *treeReference) isPDF() bool {
	return strings.EqualFold(filepath.Ext(r.path), ".pdf")
}

func (a *application) loadTreeReference(r *treeReference, page int) {
	if r.isPDF() {
		a.jumpPDF(r, page)
		return
	}
	path, job := r.path, new(byte)
	r.image, r.job, r.failed = nil, job, false
	load := func() {
		var bitmap *ui.Bitmap
		data, err := os.ReadFile(path)
		if err == nil {
			bitmap, err = ui.DecodeBitmapScaled(data, 1600)
		}
		apply := func() {
			if r.job == job {
				r.image, r.page, r.pages = bitmap, page, 0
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
	return readPDFSource(file, info.Size(), page)
}

func pdfLoadMessage(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "PDF が見つかりません"
	case errors.Is(err, os.ErrPermission):
		return "PDF を開く権限がありません"
	case errors.Is(err, pdferr.ErrPassword):
		return "パスワードが必要な PDF です"
	case errors.Is(err, pdferr.ErrFormat):
		return "PDF の形式を確認してください"
	default:
		return "PDF を読み込めませんでした\n" + err.Error()
	}
}

func readPDFSource(file io.ReadSeeker, size int64, page int) (*ui.Bitmap, int, error) {
	pdfSession.Lock()
	defer pdfSession.Unlock()
	pdfSession.reset()
	d, err := openPDFSource(file, size)
	if err != nil {
		return nil, 0, err
	}
	defer d.close()
	return d.render(page)
}

type pdfDocument struct {
	render func(int) (*ui.Bitmap, int, error)
	close  func()
}

func openPDFSource(file io.ReadSeeker, size int64) (out *pdfDocument, err error) {
	if size <= 0 {
		return nil, pdferr.ErrFormat
	}
	pool, err := referencePDFPool()
	if err != nil {
		return nil, err
	}
	engine, err := pool.GetInstance(30 * time.Second)
	if err != nil {
		return nil, err
	}
	defer func() {
		if out == nil {
			engine.Close()
		}
	}()
	doc, err := engine.OpenDocument(&requests.OpenDocument{FileReader: file, FileReaderSize: size})
	// Retry without PDFium's random-access callbacks. Bound duplicate Go/WASM memory.
	if err != nil && size <= 64<<20 && !errors.Is(err, pdferr.ErrPassword) {
		if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
			return nil, seekErr
		}
		data := make([]byte, size)
		if _, readErr := io.ReadFull(file, data); readErr != nil {
			return nil, readErr
		}
		doc, err = engine.OpenDocument(&requests.OpenDocument{File: &data})
	}
	if err != nil {
		return nil, err
	}
	closeDoc := func() { engine.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document}) }
	count, err := engine.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		closeDoc()
		return nil, err
	}
	if count.PageCount < 1 {
		closeDoc()
		return nil, pdferr.ErrFormat
	}
	return &pdfDocument{close: func() { closeDoc(); engine.Close() }, render: func(page int) (*ui.Bitmap, int, error) {
		if page >= count.PageCount {
			return nil, count.PageCount, fmt.Errorf("PDF page %d exceeds page count %d", page+1, count.PageCount)
		}
		result, err := engine.RenderPageInPixels(&requests.RenderPageInPixels{
			Page:  requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: page}},
			Width: 1280, Height: 1280,
		})
		if err != nil {
			return nil, count.PageCount, err
		}
		defer result.Cleanup()
		// PDFium reuses the WASM pixel buffer after Cleanup. MyGo retains it.
		img := *result.Result.Image
		img.Pix = slices.Clone(img.Pix)
		return ui.NewBitmap(&img), count.PageCount, nil
	}}, nil
}

func (r *treeReference) defaultFrame() ui.Rect {
	frame := ui.Rect{X: 72, Y: 96, W: 360, H: 260}
	if r.tab != nil {
		frame.H = 360
	}
	if r.isPDF() {
		frame.W, frame.H = 500, 630
	}
	return frame
}

func (a *application) treeReferencePanel(r *treeReference, dock dockLayout, width, height float32, disabled bool) {
	if r.panel.status != panelOpen {
		return
	}
	kind := "資料"
	if r.tab != nil {
		kind = "ノート"
		if a.panelManuscript(r) {
			kind = "原稿"
		}
	}
	title := kind + " " + filepath.Base(r.path)
	frame := r.defaultFrame()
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
		if r.tab != nil {
			a.applyTextPanelSettings(r)
			r.view.SetPanelLabel(kind + "本文 " + filepath.Base(r.path))
			a.configureDocumentLinks(r.tab, r.view)
			r.view.WritingView(disabled)
			return
		}
		if r.isPDF() {
			ui.Dynamic(func() {
				_ = a.ui.panels.Get()
				if r.pdf != nil {
					_ = r.pdf.revision.Get()
				}
				a.referenceImageBody(r, actual, disabled)
			})
			return
		}
		a.referenceImageBody(r, actual, disabled)
	})
}

func (a *application) referenceImageBody(r *treeReference, actual ui.Rect, disabled bool) {
	if r.isPDF() {
		a.preparePDF(r, actual)
		a.pdfReferenceToolbar(r, disabled)
	}
	if r.image == nil {
		label := "読み込み中..."
		if r.failed {
			label = "資料を読み込めませんでした"
		}
		if r.loadError != "" {
			label = r.loadError
		}
		ui.Column().Style(s.Grow(1), s.Gap(8), s.Padding(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			if r.failed && r.isPDF() {
				exportSmallButton("再読み込み", disabled, func() { a.loadTreeReference(r, r.page); a.bumpPanels() })
			}
		})
		return
	}
	if !r.isPDF() {
		ui.Image(r.image).Fit(ui.ScaleDown).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Label(filepath.Base(r.path))
		return
	}
	a.pdfPages(r, actual)
}

func (a *application) pdfReferenceToolbar(r *treeReference, disabled bool) {
	ui.Row().Style(s.Height(30), s.NoShrink(true), s.Gap(5), s.Padding(0, 8), s.Align(s.Center)).Children(func() {
		blocked := disabled || r.image == nil
		homeButton("前", 23, 11, blocked || r.page <= 0).OnClick(func() { a.loadTreeReference(r, r.page-1); a.bumpPanels() })
		pages := "—"
		if r.pages > 0 {
			pages = fmt.Sprintf("%d / %d", r.page+1, r.pages)
		}
		ui.Text(pages).Style(s.FontSize(11), s.SingleLine(true), s.NoShrink(true))
		homeButton("次", 23, 11, blocked || r.page+1 >= r.pages).OnClick(func() { a.loadTreeReference(r, r.page+1); a.bumpPanels() })
		ui.Box().Style(s.Grow(1))
		homeButton("−", 23, 11, blocked || r.zoom <= .5).Label("縮小").OnClick(func() { r.zoom = max(.5, r.zoom-.25); a.bumpPanels() })
		homeButton(fmt.Sprintf("%.0f%%", r.zoom*100), 23, 11, blocked).Label("幅に合わせる").OnClick(func() { r.zoom = 1; a.bumpPanels() })
		homeButton("+", 23, 11, blocked || r.zoom >= 3).Label("拡大").OnClick(func() { r.zoom = min(3, r.zoom+.25); a.bumpPanels() })
	})
}

func (a *application) panelManuscript(r *treeReference) bool {
	return a.project != nil && !samePath(a.project.Path, a.project.LibraryRoot) && a.project.FileRole(r.path) == "manuscript"
}

func (a *application) applyTextPanelSettings(r *treeReference) {
	settings := a.effectiveTabSettings(r.tab)
	if !a.panelManuscript(r) {
		settings.horizontal = true
	}
	settings.paged, settings.paperMode, settings.manuscript = false, false, false
	settings.typewriter, settings.smoothTypewriter, settings.guide = false, false, false
	settings.horizontalWidth, settings.verticalWidth = 100, 90
	applyEditorSettings(r.view, &r.settings, &r.scale, settings, a.uiScale())
}

// Keep the mounted text input client across file callbacks. Recreating it
// with the rest of the panel layer disconnects the OS input method mid-edit.
func (a *application) textPanelLayer() {
	type item struct {
		ref                          *treeReference
		path, theme                  string
		zone                         panelSnapZone
		pushed, disabled, manuscript bool
	}
	visible := func() []item {
		_ = a.ui.app.Get()
		_ = a.ui.dock.Get()
		if a.active == nil && a.project == nil {
			return nil
		}
		w, h, dock, _ := a.peekStageSize()
		var list []item
		for _, r := range a.references {
			if r.view == nil || r.panel.status != panelOpen {
				continue
			}
			_, zone, _, pushed, _ := dock.rectFor(&r.panel, w, h)
			list = append(list, item{ref: r, path: r.path, theme: a.palette.def.id, zone: zone, pushed: pushed, disabled: a.navigationDisabled(), manuscript: a.panelManuscript(r)})
		}
		return list
	}
	ui.For(visible, func(it item) *treeReference { return it.ref }, func(it item) {
		w, h, dock, _ := a.peekStageSize()
		a.treeReferencePanel(it.ref, dock, w, h, it.disabled)
	})
}
