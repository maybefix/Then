package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"thennative/internal/export"
	"thennative/internal/export/vivliostyle"
)

const (
	exportProtocolScheme = "thenexport"
	exportProtocolOrigin = "thenexport://app"
)

type exportPDFDone struct {
	err error
}

type exportPreviewReport struct {
	TotalPages  int
	Progression string // "rtl" | "ltr"
	BlankPages  []int
}

type exportProtocolServer struct {
	mu           sync.RWMutex
	docs         map[string]string
	doneCh       map[string]chan exportPDFDone
	previewCb    map[string]func(exportPreviewReport)
	allowedRoots map[string]string // session token -> allowed project root (or "" if single file)
	allowedFiles map[string]map[string]bool
	covers       map[string]*export.CoverImage
	seq          atomic.Uint64
	viewerFS     fs.FS
	fontDir      string
	registerOnce sync.Once
}

var exportProtocol = &exportProtocolServer{
	docs:         map[string]string{},
	doneCh:       map[string]chan exportPDFDone{},
	previewCb:    map[string]func(exportPreviewReport){},
	allowedRoots: map[string]string{},
	allowedFiles: map[string]map[string]bool{},
	covers:       map[string]*export.CoverImage{},
}

func registerExportProtocol() {
	exportProtocol.registerOnce.Do(func() {
		exportProtocol.viewerFS = vivliostyle.ViewerFS()
		exportProtocol.fontDir = detectExportFontDir()
		_ = mygo.Protocol.Handle(exportProtocolScheme, exportProtocol.handler())
	})
}

// detectExportFontDir looks for optional bundled Noto CJK OTF fonts next to
// the executable. When absent, BuildVivliostyleHTML falls back cleanly to
// high-quality system Japanese serif/sans fonts without emitting failing @font-face rules.
func detectExportFontDir() string {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "fonts"))
	}
	candidates = append(candidates, "fonts")
	for _, dir := range candidates {
		serif := filepath.Join(dir, "NotoSerifCJKjp-Regular.otf")
		sans := filepath.Join(dir, "NotoSansCJKjp-Regular.otf")
		if info1, err1 := os.Stat(serif); err1 == nil && !info1.IsDir() {
			if info2, err2 := os.Stat(sans); err2 == nil && !info2.IsDir() {
				return dir
			}
		}
	}
	return ""
}

func (s *exportProtocolServer) hasBundledFonts() bool {
	return s.fontDir != ""
}

func (s *exportProtocolServer) nextToken(prefix string) string {
	return prefix + strconv.FormatUint(s.seq.Add(1), 10)
}

func (s *exportProtocolServer) putDoc(prefix, html string) string {
	tok := s.nextToken(prefix)
	s.mu.Lock()
	s.docs[tok] = html
	s.mu.Unlock()
	return tok
}

func (s *exportProtocolServer) removeDoc(tok string) {
	if tok == "" {
		return
	}
	s.mu.Lock()
	delete(s.docs, tok)
	s.mu.Unlock()
}

func (s *exportProtocolServer) setCover(key string, img *export.CoverImage) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if img == nil {
		delete(s.covers, key)
		return ""
	}
	cp := *img
	s.covers[key] = &cp
	v := s.seq.Add(1)
	return fmt.Sprintf("/cover/%s?v=%d", url.PathEscape(key), v)
}

func (s *exportProtocolServer) setAllowedImages(session string, root string, paths []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allowedRoots[session] = root
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		if clean := cleanComparePath(p); clean != "" {
			set[clean] = true
		}
	}
	s.allowedFiles[session] = set
}

func cleanComparePath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	return strings.ToLower(abs)
}

func (s *exportProtocolServer) registerWaiter(tok string) chan exportPDFDone {
	ch := make(chan exportPDFDone, 1)
	s.mu.Lock()
	s.doneCh[tok] = ch
	s.mu.Unlock()
	return ch
}

func (s *exportProtocolServer) clearWaiter(tok string) {
	s.mu.Lock()
	delete(s.doneCh, tok)
	s.mu.Unlock()
}

func (s *exportProtocolServer) setPreviewCallback(tok string, fn func(exportPreviewReport)) {
	if tok == "" {
		return
	}
	s.mu.Lock()
	if fn == nil {
		delete(s.previewCb, tok)
	} else {
		s.previewCb[tok] = fn
	}
	s.mu.Unlock()
}

func (s *exportProtocolServer) notifyPreviewReport(tok string, report exportPreviewReport) {
	s.mu.RLock()
	fn := s.previewCb[tok]
	s.mu.RUnlock()
	if fn != nil {
		fn(report)
	}
}

func (s *exportProtocolServer) resolveWaiter(tok string, err error) {
	s.mu.Lock()
	ch := s.doneCh[tok]
	delete(s.doneCh, tok)
	s.mu.Unlock()
	if ch != nil {
		select {
		case ch <- exportPDFDone{err: err}:
		default:
		}
	}
}

func (s *exportProtocolServer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/vendor/vivliostyle-viewer/"):
			rel := strings.TrimPrefix(p, "/vendor/vivliostyle-viewer/")
			if rel == "" {
				rel = "index.html"
			}
			s.serveEmbeddedViewer(w, rel)
		case strings.HasPrefix(p, "/fonts/"):
			name := filepath.Base(strings.TrimPrefix(p, "/fonts/"))
			if s.fontDir == "" || (name != "NotoSerifCJKjp-Regular.otf" && name != "NotoSansCJKjp-Regular.otf") {
				http.NotFound(w, r)
				return
			}
			data, err := os.ReadFile(filepath.Join(s.fontDir, name))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "font/otf")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			_, _ = w.Write(data)
		case strings.HasPrefix(p, "/doc/"):
			tok := strings.TrimSuffix(strings.TrimPrefix(p, "/doc/"), ".html")
			s.mu.RLock()
			html, ok := s.docs[tok]
			s.mu.RUnlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(w, html)
		case strings.HasPrefix(p, "/cover/"):
			key, _ := url.PathUnescape(strings.TrimPrefix(p, "/cover/"))
			s.mu.RLock()
			img := s.covers[key]
			s.mu.RUnlock()
			if img == nil {
				http.NotFound(w, r)
				return
			}
			var data []byte
			var err error
			if img.Path != "" {
				data, err = os.ReadFile(img.Path)
			}
			if err != nil || len(data) == 0 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", img.MIME)
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(data)
		case p == "/image":
			s.serveAllowedImage(w, r)
		case p == "/preview-report":
			tok := r.URL.Query().Get("token")
			pages, _ := strconv.Atoi(r.URL.Query().Get("pages"))
			prog := r.URL.Query().Get("progression")
			var blanks []int
			if raw := strings.TrimSpace(r.URL.Query().Get("blanks")); raw != "" {
				for _, part := range strings.Split(raw, ",") {
					if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n > 0 {
						blanks = append(blanks, n)
					}
				}
			}
			s.notifyPreviewReport(tok, exportPreviewReport{
				TotalPages:  pages,
				Progression: prog,
				BlankPages:  blanks,
			})
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "ok")
		case p == "/done":
			tok := r.URL.Query().Get("token")
			okVal := r.URL.Query().Get("ok")
			errMsg := r.URL.Query().Get("err")
			if okVal == "1" {
				s.resolveWaiter(tok, nil)
			} else {
				if errMsg == "" {
					errMsg = "Vivliostyleの組版に失敗しました"
				}
				s.resolveWaiter(tok, errors.New(errMsg))
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = io.WriteString(w, "ok")
		default:
			http.NotFound(w, r)
		}
	})
}

func (s *exportProtocolServer) serveEmbeddedViewer(w http.ResponseWriter, rel string) {
	if s.viewerFS == nil {
		s.viewerFS = vivliostyle.ViewerFS()
	}
	clean := strings.TrimPrefix(filepath.ToSlash(filepath.Clean("/"+rel)), "/")
	data, err := fs.ReadFile(s.viewerFS, clean)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	ct := mime.TypeByExtension(filepath.Ext(clean))
	if ct == "" {
		switch strings.ToLower(filepath.Ext(clean)) {
		case ".js", ".mjs":
			ct = "text/javascript; charset=utf-8"
		case ".css":
			ct = "text/css; charset=utf-8"
		case ".html":
			ct = "text/html; charset=utf-8"
		case ".svg":
			ct = "image/svg+xml"
		case ".woff2":
			ct = "font/woff2"
		case ".png":
			ct = "image/png"
		default:
			ct = "application/octet-stream"
		}
	}
	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(data)
}

func (s *exportProtocolServer) serveAllowedImage(w http.ResponseWriter, r *http.Request) {
	session := r.URL.Query().Get("s")
	rawPath := r.URL.Query().Get("path")
	if session == "" || rawPath == "" {
		http.NotFound(w, r)
		return
	}
	s.mu.RLock()
	allowed := s.allowedFiles[session]
	root := s.allowedRoots[session]
	s.mu.RUnlock()

	clean := cleanComparePath(rawPath)
	if !allowed[clean] {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if root != "" {
		absRoot := cleanComparePath(root)
		if clean != absRoot && !strings.HasPrefix(clean, absRoot+string(filepath.Separator)) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}
	data, err := os.ReadFile(rawPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := mime.TypeByExtension(filepath.Ext(rawPath))
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

// vivliostylePDFWaitScript monitors Vivliostyle Viewer inside the hidden PDF
// export window and notifies Go via thenexport://app/done once layout completes.
const vivliostylePDFWaitScript = `(function(){
  try {
    if (String(location.pathname).indexOf('vivliostyle-viewer/index.html') < 0) return;
    var q = new URLSearchParams(location.search);
    var token = q.get('pdfToken');
    if (!token) return;
    var sent = false;
    function notify(ok, err) {
      if (sent) return;
      sent = true;
      var u = '/done?token=' + encodeURIComponent(token) + '&ok=' + (ok ? '1' : '0');
      if (err) u += '&err=' + encodeURIComponent(String(err));
      fetch(u).catch(function(){});
    }
    var STALL_MS = 60000;
    var lastPages = -1;
    var lastProgress = Date.now();
    var iv = setInterval(function(){
      try {
        var b = document.body;
        var st = b ? b.getAttribute('data-vivliostyle-viewer-status') : null;
        if (st === 'complete') {
          clearInterval(iv);
          var ready = (document.fonts && document.fonts.ready) ? document.fonts.ready : Promise.resolve();
          ready.then(function(){
            requestAnimationFrame(function(){
              requestAnimationFrame(function(){ notify(true, ''); });
            });
          }).catch(function(){ notify(true, ''); });
          return;
        }
        var pages = document.querySelectorAll('[data-vivliostyle-page-container]').length;
        if (pages !== lastPages) {
          lastPages = pages;
          lastProgress = Date.now();
        } else if (Date.now() - lastProgress > STALL_MS) {
          clearInterval(iv);
          notify(false, 'viewer stalled (no new page for 60s) status=' + st + ' pages=' + pages);
        }
      } catch (e) {
        clearInterval(iv);
        notify(false, 'poll ' + e);
      }
    }, 150);
  } catch (e) {
    // ignore outside export viewer
  }
})();`

// vivliostylePreviewScript monitors Vivliostyle Viewer inside the preview
// WebView and reports the laid-out page count, page progression, and blank page
// candidates back to Go via thenexport://app/preview-report.
const vivliostylePreviewScript = `(function(){
  try {
    if (String(location.pathname).indexOf('vivliostyle-viewer/index.html') < 0) return;
    var q = new URLSearchParams(location.search);
    var token = q.get('previewToken');
    if (!token) return;
    var reported = '';
    function inspectPageBlank(container) {
      try {
        var iframe = container.querySelector('iframe');
        var root = (iframe && iframe.contentDocument && iframe.contentDocument.body) ? iframe.contentDocument.body : container;
        if (root.querySelector('img, svg, canvas, video')) return false;
        var clone = root.cloneNode(true);
        // Strip running header/footer margin boxes if present inside container.
        var marginBoxes = clone.querySelectorAll('[data-vivliostyle-margin-box], .vivliostyle-margin-box');
        for (var i = 0; i < marginBoxes.length; i++) marginBoxes[i].remove();
        var text = (clone.textContent || '').replace(/[\s\u3000\u200B\uFEFF]+/g, '');
        return text.length === 0;
      } catch (e) {
        return false;
      }
    }
    function sendReport() {
      var containers = document.querySelectorAll('[data-vivliostyle-page-container]');
      var total = containers.length;
      if (total <= 0) {
        var tp = document.getElementById('vivliostyle-total-pages');
        if (tp) total = parseInt(String(tp.textContent || '').replace(/[^0-9]/g, ''), 10) || 0;
      }
      var vp = document.getElementById('vivliostyle-viewer-viewport');
      var prog = vp ? (vp.getAttribute('data-vivliostyle-page-progression') || '') : '';
      var blanks = [];
      for (var i = 0; i < containers.length; i++) {
        if (inspectPageBlank(containers[i])) blanks.push(i + 1);
      }
      var sig = total + '|' + prog + '|' + blanks.join(',');
      if (sig === reported || total <= 0) return;
      reported = sig;
      var u = '/preview-report?token=' + encodeURIComponent(token)
        + '&pages=' + encodeURIComponent(String(total))
        + '&progression=' + encodeURIComponent(prog)
        + '&blanks=' + encodeURIComponent(blanks.join(','));
      fetch(u).catch(function(){});
    }
    var iv = setInterval(function(){
      try {
        var b = document.body;
        var st = b ? b.getAttribute('data-vivliostyle-viewer-status') : null;
        if (st === 'complete') {
          clearInterval(iv);
          var ready = (document.fonts && document.fonts.ready) ? document.fonts.ready : Promise.resolve();
          ready.then(function(){
            requestAnimationFrame(function(){
              requestAnimationFrame(sendReport);
            });
          }).catch(sendReport);
        }
      } catch (e) {
        clearInterval(iv);
      }
    }, 180);
  } catch (e) {
    // ignore outside preview viewer
  }
})();`

func exportViewerPreviewURL(docToken string, seq uint64, spread bool) string {
	docPath := fmt.Sprintf("/doc/%s.html", docToken)
	spreadVal := "true"
	if !spread {
		spreadVal = "false"
	}
	return fmt.Sprintf(
		"%s/vendor/vivliostyle-viewer/index.html?v=%d&previewToken=%s#src=%s&bookMode=true&spread=%s&renderAllPages=true",
		exportProtocolOrigin, seq, url.QueryEscape(docToken), docPath, spreadVal,
	)
}

func exportViewerPDFURL(docToken string) string {
	docPath := fmt.Sprintf("/doc/%s.html", docToken)
	return fmt.Sprintf(
		"%s/vendor/vivliostyle-viewer/index.html?pdfToken=%s#src=%s&renderAllPages=true&bookMode=true&spread=false",
		exportProtocolOrigin, url.QueryEscape(docToken), docPath,
	)
}

func navigateExportPreviewPage(wv *mygo.WebView, pageNum int) {
	if wv == nil || wv.Page() == nil || pageNum < 1 {
		return
	}
	js := fmt.Sprintf(`(function(){
  try {
    var target = %d;
    var slider = document.getElementById('vivliostyle-page-slider');
    if (slider) {
      slider.value = String(target);
      slider.dispatchEvent(new Event('input', {bubbles: true}));
      slider.dispatchEvent(new Event('mouseup', {bubbles: true}));
    }
    var input = document.getElementById('vivliostyle-page-number');
    if (input) {
      input.value = String(target);
      input.dispatchEvent(new Event('change', {bubbles: true}));
    }
  } catch (e) {}
})();`, pageNum)
	_, _ = wv.Page().Eval(js)
}

// exportPDFWithVivliostyle renders flowing CSS Paged Media HTML using the
// embedded Vivliostyle Viewer in a hidden MyGo window and prints it to PDF
// via Page.PrintToPDF.
func exportPDFWithVivliostyle(ctx context.Context, html string, widthMm, heightMm float64) ([]byte, error) {
	if math.IsNaN(widthMm) || math.IsInf(widthMm, 0) || math.IsNaN(heightMm) || math.IsInf(heightMm, 0) ||
		widthMm < 20 || widthMm > 2000 || heightMm < 20 || heightMm > 2000 {
		return nil, errors.New("PDF用紙サイズが不正です")
	}
	registerExportProtocol()

	tok := exportProtocol.putDoc("pdf-", html)
	defer exportProtocol.removeDoc(tok)
	doneCh := exportProtocol.registerWaiter(tok)
	defer exportProtocol.clearWaiter(tok)

	viewerURL := exportViewerPDFURL(tok)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  "Vivliostyle",
		Width:  900,
		Height: 1200,
		Hidden: true,
		URL:    viewerURL,
		Page: mygo.PageOptions{
			PreloadScript:        vivliostylePDFWaitScript,
			BackgroundThrottling: mygo.ThrottlingOff,
		},
	})
	if win == nil || win.Page() == nil {
		return nil, errors.New("Vivliostyleビューアを開けませんでした")
	}
	defer win.Close()

	timer := time.NewTimer(30 * time.Minute)
	defer timer.Stop()

	select {
	case res := <-doneCh:
		if res.err != nil {
			return nil, res.err
		}
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, errors.New("Vivliostyle組版がタイムアウトしました")
	}

	pdfBytes, err := win.Page().PrintToPDF(mygo.PDFOptions{
		PageSize:   mygo.PageSize{Width: widthMm / 25.4, Height: heightMm / 25.4},
		Margins:    &mygo.Margins{},
		Background: true,
	})
	if err != nil {
		return nil, fmt.Errorf("PDF出力に失敗しました: %w", err)
	}
	if len(pdfBytes) == 0 {
		return nil, errors.New("PDFファイルが生成されませんでした")
	}
	return pdfBytes, nil
}

// prepareExportImages inspects local image references across sources, registers
// readable paths in the export protocol whitelist, and returns the URLs that
// cannot be read (so they fall back to alt text and show a warning banner).
func prepareExportImages(session, projectRoot string, sources []export.LoadedSource) (schemeBase string, unavailable []string) {
	schemeBase = fmt.Sprintf("/image?s=%s&path=", url.QueryEscape(session))
	var allowed []string
	seenURL := map[string]bool{}

	probeJob := export.Job{
		Format:       export.FormatPDF,
		Title:        "probe",
		Layout:       export.DefaultLayout(),
		ImageURLBase: schemeBase,
	}
	for _, s := range sources {
		probeJob.Sources = append(probeJob.Sources, s.SourceFile)
	}
	urls := export.CollectExportImageURLs(probeJob, sources)
	for _, u := range urls {
		if seenURL[u] {
			continue
		}
		seenURL[u] = true
		if !strings.HasPrefix(u, schemeBase) {
			// http/https image: keep enabled.
			continue
		}
		rawEscaped := strings.TrimPrefix(u, schemeBase)
		localPath, err := url.QueryUnescape(rawEscaped)
		if err != nil || localPath == "" {
			unavailable = append(unavailable, u)
			continue
		}
		if projectRoot != "" {
			absRoot := cleanComparePath(projectRoot)
			absFile := cleanComparePath(localPath)
			if absFile != absRoot && !strings.HasPrefix(absFile, absRoot+string(filepath.Separator)) {
				unavailable = append(unavailable, u)
				continue
			}
		}
		info, err := os.Stat(localPath)
		if err != nil || info.IsDir() {
			unavailable = append(unavailable, u)
			continue
		}
		allowed = append(allowed, localPath)
	}
	exportProtocol.setAllowedImages(session, projectRoot, allowed)
	return schemeBase, unavailable
}
