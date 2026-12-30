package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/export"
)

const (
	exportSepBlank = "\n\n\n"
	exportSepStars = "\n\n＊　＊　＊\n\n"
)

type exportCompletedInfo struct {
	path           string
	name           string
	format         export.Format
	pageCount      int
	pageCountIsEst bool
	pageCountErr   string
	inspection     *export.PDFInspection
	fontNotices    []string
}

type exportNumInputs struct {
	widthMm          string
	heightMm         string
	bleedMm          string
	marginTopMm      string
	marginBottomMm   string
	marginInnerMm    string
	marginOuterMm    string
	fontSize         string
	lineHeight       string
	lineFeedMm       string
	letterSpacingMm  string
	charsPerLine     string
	linesPerPage     string
	columnGapMm      string
	startPageNumber  string
	titleScale       string
	chSizeEm         string
	chSpaceBeforeEm  string
	chSpaceAfterEm   string
	subSizeEm        string
	subSpaceBeforeEm string
	subSpaceAfterEm  string
}

type exportStudioState struct {
	sessionID   string
	title       string
	projectPath string

	purpose   string // "print" | "submission"
	mobileTab string // "files" | "preview" | "settings"

	sources     []export.LoadedSource
	sourceError string

	layout         export.LayoutProfile
	nums           exportNumInputs
	presetChoice   string
	presetFormOpen bool
	presetName     string
	openSections   map[string]bool

	// Front matter (work-scoped in .then/project.json and .then/export/cover.*).
	frontTitle       string
	frontSubtitle    string
	frontAuthor      string
	coverImage       *export.CoverImage
	coverBitmap      *ui.Bitmap
	frontLoaded      bool
	frontTextDirty   bool
	frontLayoutDirty bool
	frontSaveAt      time.Time

	// Colophon (work-scoped text in .then/project.json).
	colophonTitle     string
	colophonAuthor    string
	colophonIssueDate string
	colophonPublisher string
	colophonPrinter   string
	colophonNote      string
	colophonDirty     bool

	// Print preview & export progress.
	viewState           string // "no-preview" | "preview-loading" | "preview-ready" | "preview-error" | "pdf-generating" | "pdf-complete"
	previewStale        bool
	previewSpread       bool
	previewDocToken     string
	previewHTML         string
	previewPageCount    int // estimated total pages
	previewActualPages  int // actual laid-out page count from Vivliostyle (0 when unknown or stale)
	previewProgression  string
	previewBlankPages   []int
	blankListOpen       bool
	previewLastJumpPage int
	previewWV           *mygo.WebView
	imageSchemeBase     string
	unavailableImages   []string
	imageListOpen       bool

	failureKind       string
	failureMessage    string
	failureDetail     string
	failureSourcePath string
	showErrorDetail   bool

	busy            bool
	activeFormat    export.Format
	progressPercent int
	progressCurrent int
	progressTotal   int
	progressMessage string
	completed       *exportCompletedInfo

	savedLabel      string
	savedLabelUntil time.Time

	// Submission text mode.
	subOpts         export.SubmissionOptions
	subSepMode      string // "blank" | "stars" | "custom"
	subResult       *export.SubmissionResult
	subError        string
	subWarningsOpen bool
	subNotice       string
	subNoticeErr    bool
	subBusy         bool
}

func (s *exportStudioState) syncNumInputsFromLayout() {
	w, h := export.ResolvePageDimensions(s.layout)
	m := export.ComputeBodyMetrics(s.layout)
	charsVal := s.layout.Body.CharsPerLine
	if charsVal <= 0 {
		charsVal = m.CharsPerLine
	}
	linesVal := s.layout.Body.LinesPerPage
	if linesVal <= 0 {
		linesVal = m.LinesPerPage
	}
	lineFeedStr := ""
	if s.layout.Body.LineFeedMm > 0 {
		lineFeedStr = formatFloatCompact(s.layout.Body.LineFeedMm)
	}
	chSize := 1.4
	chBefore := 0.0
	chAfter := 0.9
	subSize := 1.25
	subBefore := 0.0
	subAfter := 0.9
	if hs := s.layout.Headings; hs != nil {
		if hs.Chapter.SizeEm > 0 {
			chSize = hs.Chapter.SizeEm
		}
		if hs.Chapter.SpaceBeforeEm != nil {
			chBefore = *hs.Chapter.SpaceBeforeEm
		}
		if hs.Chapter.SpaceAfterEm != nil {
			chAfter = *hs.Chapter.SpaceAfterEm
		}
		if hs.Subheading.SizeEm > 0 {
			subSize = hs.Subheading.SizeEm
		}
		if hs.Subheading.SpaceBeforeEm != nil {
			subBefore = *hs.Subheading.SpaceBeforeEm
		}
		if hs.Subheading.SpaceAfterEm != nil {
			subAfter = *hs.Subheading.SpaceAfterEm
		}
	}
	s.nums = exportNumInputs{
		widthMm:          formatFloatCompact(w),
		heightMm:         formatFloatCompact(h),
		bleedMm:          formatFloatCompact(s.layout.Page.BleedMm),
		marginTopMm:      formatFloatCompact(s.layout.Page.MarginTopMm),
		marginBottomMm:   formatFloatCompact(s.layout.Page.MarginBottomMm),
		marginInnerMm:    formatFloatCompact(s.layout.Page.MarginInnerMm),
		marginOuterMm:    formatFloatCompact(s.layout.Page.MarginOuterMm),
		fontSize:         formatFloatCompact(s.layout.Body.FontSize),
		lineHeight:       formatFloatCompact(s.layout.Body.LineHeight),
		lineFeedMm:       lineFeedStr,
		letterSpacingMm:  formatFloatCompact(s.layout.Body.LetterSpacingMm),
		charsPerLine:     strconv.Itoa(max(1, charsVal)),
		linesPerPage:     strconv.Itoa(max(1, linesVal)),
		columnGapMm:      formatFloatCompact(s.layout.Body.ColumnGapMm),
		startPageNumber:  strconv.Itoa(max(1, s.layout.Footer.StartPageNumber)),
		titleScale:       formatFloatCompact(s.layout.FrontMatter.Cover.TitleScale),
		chSizeEm:         formatFloatCompact(chSize),
		chSpaceBeforeEm:  formatFloatCompact(chBefore),
		chSpaceAfterEm:   formatFloatCompact(chAfter),
		subSizeEm:        formatFloatCompact(subSize),
		subSpaceBeforeEm: formatFloatCompact(subBefore),
		subSpaceAfterEm:  formatFloatCompact(subAfter),
	}
}

func formatFloatCompact(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (s *exportStudioState) workTitle() string {
	if t := strings.TrimSpace(s.frontTitle); t != "" {
		return t
	}
	return s.title
}

func (s *exportStudioState) includedStats() (count, chars int) {
	for _, src := range s.sources {
		if src.Enabled {
			count++
			chars += src.Chars
		}
	}
	return count, chars
}

func (s *exportStudioState) reindexSources() {
	for i := range s.sources {
		s.sources[i].Order = i
	}
}

func (a *application) moveExportSourceByID(dragID, targetID string, before bool) {
	s := a.exportStudio
	if s == nil || dragID == "" || targetID == "" || dragID == targetID {
		return
	}
	from := -1
	for i, src := range s.sources {
		if src.ID == dragID {
			from = i
			break
		}
	}
	if from < 0 {
		return
	}
	dragged := s.sources[from]
	rest := make([]export.LoadedSource, 0, len(s.sources)-1)
	rest = append(rest, s.sources[:from]...)
	rest = append(rest, s.sources[from+1:]...)

	insertAt := -1
	for i, src := range rest {
		if src.ID == targetID {
			insertAt = i
			if !before {
				insertAt = i + 1
			}
			break
		}
	}
	if insertAt < 0 {
		return
	}
	next := make([]export.LoadedSource, 0, len(s.sources))
	next = append(next, rest[:insertAt]...)
	next = append(next, dragged)
	next = append(next, rest[insertAt:]...)
	s.sources = next
	s.reindexSources()
	s.markPreviewStale()
	a.recomputeSubmissionPreview()
}

func (s *exportStudioState) markPreviewStale() {
	if s.viewState == "preview-ready" || s.viewState == "preview-loading" {
		s.previewStale = true
		// Invalidate stale layout results so pre-change page counts are never treated as current.
		s.previewActualPages = 0
		s.previewBlankPages = nil
		s.blankListOpen = false
	}
}

func (s *exportStudioState) flashLabel(now time.Time, msg string) {
	s.savedLabel = msg
	s.savedLabelUntil = now.Add(2400 * time.Millisecond)
}

func (s *exportStudioState) currentStatusText(now time.Time) (string, string) {
	if s.savedLabel != "" && (s.savedLabelUntil.IsZero() || now.Before(s.savedLabelUntil)) {
		return s.savedLabel, "ok"
	}
	s.savedLabel = ""
	count, chars := s.includedStats()
	if count > 0 {
		return fmt.Sprintf("%dファイル・%s字", count, formatIntComma(chars)), ""
	}
	return "ファイルを選んでください", ""
}

func formatIntComma(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var out strings.Builder
	if neg {
		out.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			out.WriteByte(',')
		}
		out.WriteString(s[i : i+3])
	}
	return out.String()
}

func (a *application) collectExportSources() (sources []export.LoadedSource, title, projectPath, readErr string) {
	var candidates []struct{ path, name string }
	if a.project != nil {
		projectPath = a.project.Path
		var walk func(entries []document.ProjectEntry)
		walk = func(entries []document.ProjectEntry) {
			for _, e := range entries {
				if e.Folder {
					walk(e.Children)
				} else {
					candidates = append(candidates, struct{ path, name string }{e.Path, e.Name})
				}
			}
		}
		// Only manuscripts (Project.Entries excludes the materials folder), matching Tauri BINDER 3.6.
		walk(a.project.Entries)
	}
	if len(candidates) == 0 && a.active != nil {
		isMaterial := a.project != nil && a.active.file.Path != "" && a.project.FileRole(a.active.file.Path) == "note"
		if !isMaterial {
			name := a.active.name()
			if a.active.file.Path != "" {
				name = filepath.Base(a.active.file.Path)
			}
			candidates = append(candidates, struct{ path, name string }{a.active.file.Path, name})
		}
	}

	var errs []string
	for _, cand := range candidates {
		raw, err := a.readRawForExport(cand.path)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", cand.name, err))
			continue
		}
		sources = append(sources, export.CreateLoadedSource(cand.path, cand.name, raw, len(sources)))
	}
	readErr = strings.Join(errs, "\n")

	if a.project != nil && a.project.Name != "" {
		title = a.project.Name
	} else if a.active != nil {
		title = export.StripManuscriptExt(a.active.name())
	}
	if strings.TrimSpace(title) == "" {
		title = "本文連結"
	}
	return sources, title, projectPath, readErr
}

func (a *application) readRawForExport(path string) (string, error) {
	if path == "" {
		if a.active == nil {
			return "", fmt.Errorf("原稿がありません")
		}
		return a.active.file.Contents(a.active.editor.Text().String()), nil
	}
	for _, tab := range a.tabs {
		if samePath(tab.file.Path, path) {
			return tab.file.Contents(tab.editor.Text().String()), nil
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (a *application) openExportStudio() {
	if a.busy {
		return
	}
	a.commitCorkboardEdit()
	a.closeContinuousMode()
	a.corkboard.open = false
	a.home.canvas = false
	a.closePluginScreen()
	a.checkpoints.studio = nil
	a.closeExportStudio()

	sources, title, projectPath, readErr := a.collectExportSources()
	if len(sources) == 0 {
		if readErr != "" {
			a.status = readErr
		} else {
			a.status = "出力できる本文ファイルがありません"
		}
		return
	}

	layout := export.DefaultLayout()
	if a.state.ExportLastLayout != nil {
		layout = export.WithFrontMatterDefaults(*a.state.ExportLastLayout)
	}
	if a.state.ExportLastFrontMatter != nil {
		layout.FrontMatter = *a.state.ExportLastFrontMatter
		layout = export.WithFrontMatterDefaults(layout)
	}

	subOpts := export.DefaultSubmissionOptions()
	if a.state.ExportSubmissionOptions != nil {
		subOpts = export.NormalizeSubmissionOptions(*a.state.ExportSubmissionOptions)
	}
	sepMode := "custom"
	switch subOpts.SourceSeparator {
	case exportSepBlank:
		sepMode = "blank"
	case exportSepStars:
		sepMode = "stars"
	}

	s := &exportStudioState{
		sessionID:     exportProtocol.nextToken("exp-"),
		title:         title,
		projectPath:   projectPath,
		purpose:       "print",
		mobileTab:     "files",
		sources:       sources,
		sourceError:   readErr,
		layout:        layout,
		openSections:  map[string]bool{"page": true},
		viewState:     "no-preview",
		previewSpread: true,
		subOpts:       subOpts,
		subSepMode:    sepMode,
	}
	if readErr != "" {
		s.viewState = "preview-error"
		s.failureKind = "source-read"
		s.failureMessage = "本文ファイルを読み込めませんでした"
		s.failureDetail = readErr
	}

	if projectPath != "" {
		if stored, err := document.LoadExportFrontMatter(projectPath); err == nil {
			s.frontTitle = stored.Title
			s.frontSubtitle = stored.Subtitle
			s.frontAuthor = stored.Author
			if stored.CoverImage != nil {
				img := *stored.CoverImage
				img.URL = exportProtocol.setCover(s.sessionID, &img)
				s.coverImage = &img
				s.coverBitmap = decodeExportCoverBitmap(&img)
			}
			if stored.Layout != nil {
				s.layout.FrontMatter = *stored.Layout
				s.layout = export.WithFrontMatterDefaults(s.layout)
			}
		}
		if col, err := document.LoadExportColophon(projectPath); err == nil {
			s.colophonTitle = col.Title
			s.colophonAuthor = col.Author
			s.colophonIssueDate = col.IssueDate
			s.colophonPublisher = col.Publisher
			s.colophonPrinter = col.Printer
			s.colophonNote = col.Note
			s.layout.Colophon.Enabled = col.Enabled
		}
		s.frontLoaded = true
	}

	s.syncNumInputsFromLayout()
	a.exportStudio = s
	a.recomputeSubmissionPreview()
	a.bumpApp()
}

func (a *application) closeExportStudio() {
	s := a.exportStudio
	if s == nil {
		return
	}
	a.flushExportFrontMatter(s)
	if s.previewWV != nil {
		s.previewWV.Destroy()
		s.previewWV = nil
	}
	exportProtocol.setPreviewCallback(s.previewDocToken, nil)
	exportProtocol.removeDoc(s.previewDocToken)
	exportProtocol.setCover(s.sessionID, nil)
	exportProtocol.setAllowedImages(s.sessionID, "", nil)
	a.exportStudio = nil
	a.bumpApp()
}

func (a *application) flushExportFrontMatter(s *exportStudioState) {
	if s == nil || s.projectPath == "" || !s.frontLoaded {
		return
	}
	if s.frontTextDirty {
		s.frontTextDirty = false
		if err := document.SaveExportFrontMatterText(s.projectPath, s.frontTitle, s.frontSubtitle, s.frontAuthor); err != nil {
			s.flashLabel(a.now(), "表紙の情報を保存できませんでした")
		}
	}
	if s.frontLayoutDirty {
		s.frontLayoutDirty = false
		if err := document.SaveExportFrontMatterLayout(s.projectPath, s.layout.FrontMatter); err != nil {
			s.flashLabel(a.now(), "表紙・目次の設定を保存できませんでした")
		}
	}
	if s.colophonDirty {
		s.colophonDirty = false
		if err := document.SaveExportColophon(s.projectPath, document.StoredExportColophon{
			Enabled:   s.layout.Colophon.Enabled,
			Title:     s.colophonTitle,
			Author:    s.colophonAuthor,
			IssueDate: s.colophonIssueDate,
			Publisher: s.colophonPublisher,
			Printer:   s.colophonPrinter,
			Note:      s.colophonNote,
		}); err != nil {
			s.flashLabel(a.now(), "奥付の情報を保存できませんでした")
		}
	}
}

func (a *application) tickExportFrontMatterSave() {
	s := a.exportStudio
	if s == nil || (!s.frontTextDirty && !s.frontLayoutDirty && !s.colophonDirty) {
		return
	}
	if !s.frontSaveAt.IsZero() && !a.now().Before(s.frontSaveAt) {
		a.flushExportFrontMatter(s)
	}
}

func (a *application) scheduleColophonSave() {
	s := a.exportStudio
	if s == nil || s.projectPath == "" || !s.frontLoaded {
		return
	}
	s.colophonDirty = true
	s.frontSaveAt = a.now().Add(500 * time.Millisecond)
	if a.wake != nil {
		a.wake(520 * time.Millisecond)
	}
}

func (a *application) scheduleFrontMatterSave(textDirty, layoutDirty bool) {
	s := a.exportStudio
	if s == nil {
		return
	}
	if layoutDirty {
		fm := s.layout.FrontMatter
		a.state.ExportLastFrontMatter = &fm
		a.saveState()
	}
	if s.projectPath == "" || !s.frontLoaded {
		return
	}
	if textDirty {
		s.frontTextDirty = true
	}
	if layoutDirty {
		s.frontLayoutDirty = true
	}
	s.frontSaveAt = a.now().Add(500 * time.Millisecond)
	if a.wake != nil {
		a.wake(520 * time.Millisecond)
	}
}

func (a *application) buildCurrentExportJob(format export.Format) (export.Job, []string) {
	s := a.exportStudio
	schemeBase, unavailable := prepareExportImages(s.sessionID, s.projectPath, s.sources)
	s.imageSchemeBase = schemeBase
	s.unavailableImages = unavailable

	var coverCopy *export.CoverImage
	if s.coverImage != nil {
		cp := *s.coverImage
		if cp.URL == "" {
			cp.URL = exportProtocol.setCover(s.sessionID, &cp)
		}
		coverCopy = &cp
	}

	srcs := make([]export.SourceFile, len(s.sources))
	for i, src := range s.sources {
		srcs[i] = src.SourceFile
	}

	var colophonContent *export.ColophonContent
	if s.layout.Colophon.Enabled {
		colophonContent = &export.ColophonContent{
			Title:     s.colophonTitle,
			Author:    s.colophonAuthor,
			IssueDate: s.colophonIssueDate,
			Publisher: s.colophonPublisher,
			Printer:   s.colophonPrinter,
			Note:      s.colophonNote,
		}
	}

	job := export.Job{
		Format:  format,
		Title:   s.workTitle(),
		Sources: srcs,
		Layout:  s.layout,
		FrontMatter: &export.FrontMatterContent{
			Subtitle:   s.frontSubtitle,
			Author:     s.frontAuthor,
			CoverImage: coverCopy,
		},
		Colophon:             colophonContent,
		ImageURLBase:         schemeBase,
		UnavailableImageURLs: unavailable,
	}
	return job, unavailable
}

func (a *application) exportSystemFonts() []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range a.fonts {
		name := strings.TrimSpace(f)
		if name == "" || name == defaultFontLabel || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// resolveExportFontAvailability checks whether a custom (non-builtin) font is
// installed on this device. Builtin Noto CJK names are handled by bundled OTFs
// or the Japanese serif/sans stack and are always considered available here.
func (a *application) resolveExportFontAvailability(family string) (available bool, fallback string) {
	fam := strings.TrimSpace(family)
	if fam == "" || fam == export.FontNotoSerif || fam == export.FontNotoSans {
		return true, ""
	}
	sysFonts := a.exportSystemFonts()
	for _, installed := range sysFonts {
		if strings.EqualFold(installed, fam) {
			return true, ""
		}
	}
	// Choose a sensible Japanese fallback installed on this device.
	for _, pref := range []string{"Yu Mincho", "游明朝", "BIZ UDPMincho", "Hiragino Mincho ProN", "MS PMincho"} {
		for _, installed := range sysFonts {
			if strings.EqualFold(installed, pref) {
				return false, installed
			}
		}
	}
	return false, "明朝系システム書体"
}

func (a *application) exportMissingFontNotices(layout export.LayoutProfile) (notices []string, fallback string) {
	if ok, fb := a.resolveExportFontAvailability(layout.Body.FontFamily); !ok {
		fallback = fb
		notices = append(notices, fmt.Sprintf("本文書体「%s」が見つかりません（「%s」で代替）", layout.Body.FontFamily, fb))
	}
	if hs := layout.Headings; hs != nil {
		if hs.Chapter.FontFamily != "" {
			if ok, fb := a.resolveExportFontAvailability(hs.Chapter.FontFamily); !ok {
				if fallback == "" {
					fallback = fb
				}
				notices = append(notices, fmt.Sprintf("章扉書体「%s」が見つかりません（「%s」で代替）", hs.Chapter.FontFamily, fb))
			}
		}
		if hs.Subheading.FontFamily != "" {
			if ok, fb := a.resolveExportFontAvailability(hs.Subheading.FontFamily); !ok {
				if fallback == "" {
					fallback = fb
				}
				notices = append(notices, fmt.Sprintf("小見出し書体「%s」が見つかりません（「%s」で代替）", hs.Subheading.FontFamily, fb))
			}
		}
	}
	return notices, fallback
}

func (a *application) applyExportPreviewReport(sessionID, docToken string, report exportPreviewReport) {
	a.postExportUpdate(func() {
		s := a.exportStudio
		if s == nil || s.sessionID != sessionID || s.previewDocToken != docToken || s.previewStale {
			return
		}
		if report.TotalPages > 0 {
			s.previewActualPages = report.TotalPages
		}
		if report.Progression == "rtl" || report.Progression == "ltr" {
			s.previewProgression = report.Progression
		}
		s.previewBlankPages = append([]int(nil), report.BlankPages...)
	})
}

func (a *application) setExportPreviewSpread(spread bool) {
	s := a.exportStudio
	if s == nil || s.previewSpread == spread {
		return
	}
	s.previewSpread = spread
	if s.previewWV != nil && s.previewDocToken != "" && s.viewState == "preview-ready" {
		viewerURL := exportViewerPreviewURL(s.previewDocToken, exportProtocol.seq.Add(1), s.previewSpread)
		s.previewWV.Page().LoadURL(viewerURL)
	}
}

func (a *application) jumpExportPreviewPage(pageNum int) {
	s := a.exportStudio
	if s == nil || pageNum < 1 {
		return
	}
	s.previewLastJumpPage = pageNum
	navigateExportPreviewPage(s.previewWV, pageNum)
}

func (a *application) refreshExportPreview() {
	s := a.exportStudio
	if s == nil {
		return
	}
	count, _ := s.includedStats()
	if count == 0 {
		return
	}
	s.failureKind, s.failureMessage, s.failureDetail, s.failureSourcePath = "", "", "", ""
	s.previewStale = false
	s.previewActualPages = 0
	s.previewBlankPages = nil
	s.blankListOpen = false
	s.viewState = "preview-loading"

	job, unavailable := a.buildCurrentExportJob(export.FormatPDF)
	doc, err := export.CreateLinkedDocument(job, s.sources)
	if err != nil {
		s.failureKind = "typeset"
		s.failureMessage = "組版処理に失敗しました"
		s.failureDetail = err.Error()
		s.viewState = "preview-error"
		return
	}
	registerExportProtocol()
	_, fallbackFont := a.exportMissingFontNotices(doc.Layout)
	html := export.BuildVivliostyleHTML(doc, "/", export.VivliostyleOptions{
		UseSystemFonts:     !exportProtocol.hasBundledFonts(),
		FallbackFontFamily: fallbackFont,
	})

	exportProtocol.setPreviewCallback(s.previewDocToken, nil)
	exportProtocol.removeDoc(s.previewDocToken)
	tok := exportProtocol.putDoc("prev-", html)
	s.previewDocToken = tok
	s.previewHTML = html
	s.previewPageCount = export.EstimateTotalPages(doc)
	if doc.Layout.Body.WritingMode == export.WritingHorizontal {
		s.previewProgression = "ltr"
	} else {
		s.previewProgression = "rtl"
	}
	s.unavailableImages = unavailable
	s.viewState = "preview-ready"
	s.mobileTab = "preview"

	sessionID := s.sessionID
	exportProtocol.setPreviewCallback(tok, func(rep exportPreviewReport) {
		a.applyExportPreviewReport(sessionID, tok, rep)
	})

	if a.window != nil {
		if s.previewWV == nil {
			if wv, err := a.window.NewWebView(mygo.WebViewOptions{
				BackgroundColor: "#ffffff",
				Page: mygo.PageOptions{
					PreloadScript: vivliostylePreviewScript,
				},
			}); err == nil {
				s.previewWV = wv
			}
		}
		if s.previewWV != nil {
			viewerURL := exportViewerPreviewURL(tok, exportProtocol.seq.Add(1), s.previewSpread)
			s.previewWV.Page().LoadURL(viewerURL)
		}
	}
}

func (a *application) applyExportPresetChoice(choice string) {
	s := a.exportStudio
	if s == nil || choice == "" {
		return
	}
	keepFM := s.layout.FrontMatter
	keepCol := s.layout.Colophon
	switch {
	case strings.HasPrefix(choice, "builtin:"):
		next := export.BuiltinPreset(strings.TrimPrefix(choice, "builtin:"))
		next.FrontMatter = keepFM
		next.Colophon = keepCol
		s.layout = next
	case choice == "last":
		if a.state.ExportLastLayout == nil {
			return
		}
		next := export.WithFrontMatterDefaults(*a.state.ExportLastLayout)
		next.FrontMatter = keepFM
		next.Colophon = keepCol
		s.layout = next
	case strings.HasPrefix(choice, "saved:"):
		name := strings.TrimPrefix(choice, "saved:")
		found := false
		for _, p := range a.state.ExportPresets {
			if p.Name == name {
				next := export.WithFrontMatterDefaults(p.Layout)
				next.FrontMatter = keepFM
				next.Colophon = keepCol
				s.layout = next
				found = true
				break
			}
		}
		if !found {
			return
		}
	default:
		return
	}
	s.presetChoice = choice
	s.syncNumInputsFromLayout()
	s.markPreviewStale()
}

func (a *application) saveExportPreset() {
	s := a.exportStudio
	if s == nil {
		return
	}
	name := strings.TrimSpace(s.presetName)
	if name == "" {
		return
	}
	snap := s.layout
	snap.Name = name
	overwrite := false
	kept := make([]export.SavedPreset, 0, len(a.state.ExportPresets)+1)
	for _, p := range a.state.ExportPresets {
		if p.Name == name {
			overwrite = true
			continue
		}
		kept = append(kept, p)
	}
	kept = append(kept, export.SavedPreset{Name: name, Layout: snap})
	a.state.ExportPresets = kept
	a.saveState()

	s.layout = snap
	s.presetChoice = "saved:" + name
	s.presetName = ""
	s.presetFormOpen = false
	if overwrite {
		s.flashLabel(a.now(), "「"+name+"」を上書き保存しました")
	} else {
		s.flashLabel(a.now(), "「"+name+"」として保存しました")
	}
}

func (a *application) deleteExportPreset() {
	s := a.exportStudio
	if s == nil || !strings.HasPrefix(s.presetChoice, "saved:") {
		return
	}
	name := strings.TrimPrefix(s.presetChoice, "saved:")
	kept := make([]export.SavedPreset, 0, len(a.state.ExportPresets))
	for _, p := range a.state.ExportPresets {
		if p.Name != name {
			kept = append(kept, p)
		}
	}
	a.state.ExportPresets = kept
	a.saveState()
	s.presetChoice = ""
	s.flashLabel(a.now(), "「"+name+"」を削除しました")
}

func (a *application) chooseExportCoverImage() {
	s := a.exportStudio
	if s == nil || s.projectPath == "" || a.showOpenDialog == nil {
		return
	}
	projectPath := s.projectPath
	sessionID := s.sessionID
	go func() {
		paths, err := a.showOpenDialog(mygo.OpenDialogOptions{
			Parent: a.window,
			Title:  "表紙画像を選ぶ",
			Filters: []mygo.FileFilter{
				{Name: "表紙画像 (PNG / JPEG)", Extensions: []string{"png", "jpg", "jpeg"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		saved, saveErr := document.SaveExportCoverImage(projectPath, paths[0])
		a.postExportUpdate(func() {
			if a.exportStudio == nil || a.exportStudio.sessionID != sessionID {
				return
			}
			if saveErr != nil {
				a.exportStudio.flashLabel(a.now(), saveErr.Error())
				return
			}
			img := *saved
			img.URL = exportProtocol.setCover(sessionID, &img)
			a.exportStudio.coverImage = &img
			a.exportStudio.coverBitmap = decodeExportCoverBitmap(&img)
			a.exportStudio.markPreviewStale()
		})
	}()
}

func decodeExportCoverBitmap(img *export.CoverImage) *ui.Bitmap {
	if img == nil || img.DataBase64 == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(img.DataBase64)
	if err != nil {
		return nil
	}
	bmp, err := ui.DecodeBitmapScaled(raw, 320)
	if err != nil {
		return nil
	}
	return bmp
}

func (a *application) clearExportCoverImage() {
	s := a.exportStudio
	if s == nil || s.projectPath == "" {
		return
	}
	if err := document.ClearExportCoverImage(s.projectPath); err != nil {
		s.flashLabel(a.now(), err.Error())
		a.bumpScreen()
		return
	}
	exportProtocol.setCover(s.sessionID, nil)
	s.coverImage = nil
	s.coverBitmap = nil
	s.markPreviewStale()
	a.bumpScreen()
}

func (a *application) postExportUpdate(fn func()) {
	wrapped := func() {
		fn()
		a.bumpScreen()
	}
	if a.postFileResult != nil {
		a.postFileResult(wrapped)
		return
	}
	wrapped()
}

func (a *application) runPrintExport(format export.Format) {
	s := a.exportStudio
	if s == nil || s.busy {
		return
	}
	count, _ := s.includedStats()
	if count == 0 || a.showSaveDialog == nil {
		return
	}
	a.flushExportFrontMatter(s)

	s.activeFormat = format
	s.failureKind, s.failureMessage, s.failureDetail, s.failureSourcePath = "", "", "", ""
	s.completed = nil
	s.busy = true
	s.progressPercent = 10
	s.progressCurrent = 0
	s.progressTotal = 0
	s.progressMessage = "本文ファイルを連結しています"
	s.viewState = "pdf-generating"

	job, _ := a.buildCurrentExportJob(format)
	sourcesCopy := append([]export.LoadedSource(nil), s.sources...)
	sessionID := s.sessionID
	ext := string(format)
	desc := "PDF文書"
	if format == export.FormatDOCX {
		desc = "Word文書"
	}
	defaultName := export.ExportFileName(job.Title, ext)
	defaultPath := defaultName
	if s.projectPath != "" {
		defaultPath = filepath.Join(s.projectPath, defaultName)
	}
	pdfRunner := a.exportPDFRunner
	if pdfRunner == nil {
		pdfRunner = exportPDFWithVivliostyle
	}

	go func() {
		doc, err := export.CreateLinkedDocument(job, sourcesCopy)
		if err != nil {
			a.finishExportError(sessionID, format, err)
			return
		}
		estPageCount := export.EstimateTotalPages(doc)

		savePath, err := a.showSaveDialog(mygo.SaveDialogOptions{
			Parent:      a.window,
			Title:       strings.ToUpper(ext) + "をエクスポート",
			DefaultPath: defaultPath,
			Filters:     []mygo.FileFilter{{Name: desc, Extensions: []string{ext}}},
		})
		if err != nil || savePath == "" {
			a.finishExportCancelled(sessionID)
			return
		}

		var outBytes []byte
		var completedInfo *exportCompletedInfo
		if format == export.FormatPDF {
			a.postExportUpdate(func() {
				if a.exportStudio != nil && a.exportStudio.sessionID == sessionID {
					a.exportStudio.progressPercent = 45
					a.exportStudio.progressCurrent = estPageCount
					a.exportStudio.progressTotal = estPageCount
					a.exportStudio.progressMessage = "Vivliostyleで組版しています"
				}
			})
			registerExportProtocol()
			fontNotices, fallbackFont := a.exportMissingFontNotices(doc.Layout)
			html := export.BuildVivliostyleHTML(doc, "/", export.VivliostyleOptions{
				UseSystemFonts:     !exportProtocol.hasBundledFonts(),
				FallbackFontFamily: fallbackFont,
			})
			pdfW, pdfH := export.ResolvePDFPageDimensions(doc.Layout)
			outBytes, err = pdfRunner(context.Background(), html, pdfW, pdfH)
			if err != nil {
				a.finishExportError(sessionID, format, err)
				return
			}
			a.postExportUpdate(func() {
				if a.exportStudio != nil && a.exportStudio.sessionID == sessionID {
					a.exportStudio.progressPercent = 92
					a.exportStudio.progressMessage = "PDFファイルを保存・検査しています"
				}
			})

			if err := os.WriteFile(savePath, outBytes, 0o644); err != nil {
				a.finishExportError(sessionID, format, fmt.Errorf("ファイルを保存できませんでした: %w", err))
				return
			}

			ins, insErr := export.InspectPDF(outBytes, pdfW, pdfH)
			comp := &exportCompletedInfo{
				path:        savePath,
				name:        filepath.Base(savePath),
				format:      format,
				fontNotices: fontNotices,
			}
			if insErr != nil {
				comp.pageCountErr = insErr.Error()
			} else {
				comp.pageCount = ins.PageCount
				insCopy := ins
				comp.inspection = &insCopy
				// Check whether the requested body font was substituted in the generated PDF.
				if doc.Layout.Body.FontFamily != "" {
					if sub, actual := export.DetectFontSubstitution(doc.Layout.Body.FontFamily, ins.Fonts); sub && len(actual) > 0 {
						msg := fmt.Sprintf("PDF内では「%s」に代替されました", strings.Join(actual, "・"))
						comp.fontNotices = append(comp.fontNotices, msg)
					}
				}
			}
			completedInfo = comp
		} else {
			a.postExportUpdate(func() {
				if a.exportStudio != nil && a.exportStudio.sessionID == sessionID {
					a.exportStudio.progressPercent = 76
					a.exportStudio.progressTotal = estPageCount
					a.exportStudio.progressMessage = "保存データを準備しています"
				}
			})
			outBytes, err = export.GenerateDocx(doc)
			if err != nil {
				a.finishExportError(sessionID, format, err)
				return
			}
			if err := os.WriteFile(savePath, outBytes, 0o644); err != nil {
				a.finishExportError(sessionID, format, fmt.Errorf("ファイルを保存できませんでした: %w", err))
				return
			}
			completedInfo = &exportCompletedInfo{
				path:           savePath,
				name:           filepath.Base(savePath),
				format:         format,
				pageCount:      estPageCount,
				pageCountIsEst: true,
			}
		}

		savedLayout := doc.Layout
		a.postExportUpdate(func() {
			if a.exportStudio == nil || a.exportStudio.sessionID != sessionID {
				return
			}
			cur := a.exportStudio
			cur.busy = false
			cur.progressPercent = 100
			if completedInfo.pageCount > 0 {
				cur.progressCurrent = completedInfo.pageCount
				cur.progressTotal = completedInfo.pageCount
			} else {
				cur.progressCurrent = estPageCount
				cur.progressTotal = estPageCount
			}
			cur.progressMessage = strings.ToUpper(ext) + "をエクスポートしました"
			cur.completed = completedInfo
			cur.viewState = "pdf-complete"
			a.state.ExportLastLayout = &savedLayout
			a.saveState()
		})
	}()
}

func (a *application) finishExportCancelled(sessionID string) {
	a.postExportUpdate(func() {
		if a.exportStudio == nil || a.exportStudio.sessionID != sessionID {
			return
		}
		cur := a.exportStudio
		cur.busy = false
		if cur.previewDocToken != "" {
			cur.viewState = "preview-ready"
		} else {
			cur.viewState = "no-preview"
		}
		cur.flashLabel(a.now(), "保存先の選択をキャンセルしました")
	})
}

func (a *application) finishExportError(sessionID string, format export.Format, err error) {
	a.postExportUpdate(func() {
		if a.exportStudio == nil || a.exportStudio.sessionID != sessionID {
			return
		}
		cur := a.exportStudio
		cur.busy = false
		kind := "pdf-generate"
		if format == export.FormatDOCX {
			kind = "docx-generate"
		}
		cur.failureKind = kind
		cur.failureMessage = strings.ToUpper(string(format)) + "をエクスポートできませんでした"
		cur.failureDetail = err.Error()
		cur.viewState = "preview-error"
	})
}

func (a *application) openExportSourceFile(path string) {
	if path == "" {
		return
	}
	a.closeExportStudio()
	for _, tab := range a.tabs {
		if samePath(tab.file.Path, path) {
			a.selectTab(tab)
			return
		}
	}
	a.readTab(path, a.otherOpenFiles(nil), nil)
}

func (a *application) recomputeSubmissionPreview() {
	s := a.exportStudio
	if s == nil {
		return
	}
	res, err := export.ExportSubmission(s.sources, s.subOpts)
	if err != nil {
		s.subResult = nil
		s.subError = err.Error()
		return
	}
	s.subResult = &res
	s.subError = ""
}

func (a *application) updateSubmissionOptions(mutate func(o *export.SubmissionOptions)) {
	s := a.exportStudio
	if s == nil {
		return
	}
	mutate(&s.subOpts)
	s.subOpts = export.NormalizeSubmissionOptions(s.subOpts)
	cp := s.subOpts
	a.state.ExportSubmissionOptions = &cp
	a.saveState()
	s.subNotice = ""
	s.subNoticeErr = false
	a.recomputeSubmissionPreview()
}

func submissionTargetLabel(t export.SubmissionTarget) string {
	switch t {
	case export.TargetKakuyomu:
		return "カクヨム"
	case export.TargetNarou:
		return "小説家になろう"
	default:
		return "プレーンテキスト"
	}
}

func (s *exportStudioState) submissionWarningCount() int {
	n := 0
	if s.subResult != nil {
		n += len(s.subResult.Warnings)
	}
	if s.sourceError != "" {
		for _, line := range strings.Split(s.sourceError, "\n") {
			if strings.TrimSpace(line) != "" {
				n++
			}
		}
	}
	return n
}

func (a *application) copySubmissionToClipboard() {
	s := a.exportStudio
	if s == nil || s.subResult == nil || s.subBusy {
		return
	}
	writeClip := a.writeClipboard
	if writeClip == nil {
		writeClip = func(text string) error {
			return mygo.Clipboard.Write(transfer.TextData(text))
		}
	}
	warnCount := s.submissionWarningCount()
	warnSuffix := "警告なし"
	if warnCount > 0 {
		warnSuffix = fmt.Sprintf("%d件の警告があります", warnCount)
	}
	if err := writeClip(s.subResult.Text); err != nil {
		s.subNotice = "コピーに失敗しました: " + err.Error()
		s.subNoticeErr = true
		return
	}
	s.subNotice = fmt.Sprintf("%s形式をコピーしました（%s字、%s）",
		submissionTargetLabel(s.subResult.Target), formatIntComma(s.subResult.Chars), warnSuffix)
	s.subNoticeErr = false
}

func (a *application) saveSubmissionToFile() {
	s := a.exportStudio
	if s == nil || s.subResult == nil || s.subBusy || a.showSaveDialog == nil {
		return
	}
	s.subBusy = true
	s.subNotice = ""
	s.subNoticeErr = false
	text := s.subResult.Text
	chars := s.subResult.Chars
	warnCount := s.submissionWarningCount()
	fileName := export.SubmissionFileName(s.title, s.sources, s.subResult.Target)
	defaultPath := fileName
	if s.projectPath != "" {
		defaultPath = filepath.Join(s.projectPath, fileName)
	}
	sessionID := s.sessionID

	go func() {
		savePath, err := a.showSaveDialog(mygo.SaveDialogOptions{
			Parent:      a.window,
			Title:       "テキストファイルに保存",
			DefaultPath: defaultPath,
			Filters:     []mygo.FileFilter{{Name: "テキストファイル", Extensions: []string{"txt"}}},
		})
		var writeErr error
		if err == nil && savePath != "" {
			writeErr = os.WriteFile(savePath, []byte(text), 0o644)
		}
		a.postExportUpdate(func() {
			if a.exportStudio == nil || a.exportStudio.sessionID != sessionID {
				return
			}
			cur := a.exportStudio
			cur.subBusy = false
			if err != nil {
				cur.subNotice = "保存に失敗しました: " + err.Error()
				cur.subNoticeErr = true
				return
			}
			if savePath == "" {
				cur.subNotice = "保存をキャンセルしました"
				cur.subNoticeErr = false
				return
			}
			if writeErr != nil {
				cur.subNotice = "保存に失敗しました: " + writeErr.Error()
				cur.subNoticeErr = true
				return
			}
			warnSuffix := "警告なし"
			if warnCount > 0 {
				warnSuffix = fmt.Sprintf("%d件の警告があります", warnCount)
			}
			cur.subNotice = fmt.Sprintf("%sを保存しました（%s字、%s）",
				filepath.Base(savePath), formatIntComma(chars), warnSuffix)
			cur.subNoticeErr = false
		})
	}()
}
