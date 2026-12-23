package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/brand"
	"thennative/internal/document"
)

// The startup portal, library setup and import follow Then 0.7.0 (0f39abe):
// src/components/startup/StartupPortal.tsx, LibrarySetup.tsx and the
// resolveWorkspaceFolder / importProjectIntoLibrary flow in src/App.tsx.

const (
	portalHeaderHeight      = 44
	portalFooterHeight      = 54
	portalNarrowWidth       = 760
	defaultLibraryName      = "わたしの作品集"
	outsideLibraryMessage   = "前回の作品はライブラリに取り込まれていません。一覧から選ぶと取り込めます。"
	importChoiceTitle       = "ライブラリへの取り込みが必要です"
	importDoneTitle         = "取り込みました"
	importFailedTitle       = "取り込めませんでした"
	importUntouchedDetail   = "元のフォルダーは変更していません。作成途中のコピーは片付けました。"
	notLibraryToast         = "選んだフォルダーはライブラリではありません"
	portalVersion           = "Then"
	setupFailedRowsTemplate = "%d件を取り込めませんでした。元のフォルダーは変更していません。ライブラリを開いたあと、「フォルダーを開く」から取り込みをやり直せます。"
)

type workspaceAlert struct{ message, path string }

// startupPortal is shown until a work, a library or a new manuscript is opened.
type startupPortal struct {
	alert *workspaceAlert
}

type setupRow struct {
	path, name string
	selected   bool
	state      string // "", "waiting", "running", "done", "failed"
	warnings   int
	err        string
}

type librarySetup struct {
	name, parent string
	rows         []setupRow
	phase        string // "edit", "running", "finished"
	err          string
	libraryPath  string
}

type importChoice struct {
	open   bool
	source *document.Project
	known  workspaceRecord
}

type importResult struct {
	open, failed bool
	title        string
	message      string
	detail       string
	source       string
	project      string
}

// portalOpen reports whether the portal or setup screen replaces the editor.
func (a *application) portalOpen() bool { return a.portal != nil || a.setup != nil }

// startPortal decides the first screen as Tauri's startup effect does.
func (a *application) startPortal() {
	a.portal = &startupPortal{}
	if a.state.SkipStartupPortal && a.state.LastWorkspacePath != "" {
		switch project, err := a.readWorkspace(a.state.LastWorkspacePath); {
		case err != nil:
			a.portal.alert = &workspaceAlert{"前回の作業フォルダーを開けませんでした。" + storageErrorMessage(err), a.state.LastWorkspacePath}
		case project.LibraryRoot == "":
			a.portal.alert = &workspaceAlert{outsideLibraryMessage, a.state.LastWorkspacePath}
		default:
			a.enterProject(project, a.state.LastFilePath, true)
			return
		}
	}
	a.offerFirstSetup()
}

// offerFirstSetup opens the setup screen over the portal when no library is known.
func (a *application) offerFirstSetup() {
	if a.portal != nil && !a.hasKnownLibrary() && !a.setupDismissed && a.setup == nil {
		a.openSetup(nil)
	}
}

func (a *application) readWorkspace(path string) (*document.Project, error) {
	if a.readProject != nil {
		return a.readProject(path)
	}
	return document.ReadProject(path)
}

// storageErrorMessage is Tauri's portableStorageErrorMessage.
func storageErrorMessage(err error) string {
	message := strings.ToLower(err.Error())
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(message, w) })
	}
	switch {
	case has("access is denied", "permission denied", "read-only", "readonly", "os error 5", "アクセスが拒否", "書き込み禁止", "読み取り専用"):
		return "プロジェクト状態が読み取り専用です。クラウドストレージやフォルダーの権限を確認してください。"
	case has("offline", "placeholder", "cloud file", "network", "オフライン", "利用できません"):
		return "プロジェクトの管理データを読み込めません。ファイルの取得が完了しているか確認してから再試行してください。"
	case has("failed to read", "failed to inspect", "読み込めませんでした"):
		return "必要なファイルを読み込めません。空の状態として扱わず、元のデータを上書きしません。ファイルが利用可能になったら再試行してください。"
	case has("failed to parse", "failed to decode", "schema version", "未対応の作品設定"):
		return "プロジェクトの管理データを確認できません。空の状態で上書きせず、保存を止めました。元のファイルとバックアップを確認してください。"
	}
	return "プロジェクトの管理データを読み書きできませんでした。フォルダーの状態を確認してください。"
}

// leavePortal shows the editor.
func (a *application) leavePortal() {
	a.portal, a.toast = nil, ""
	if a.active != nil {
		a.active.editor.Focus()
	}
	a.bumpAll()
}

// enterProject opens the scope and reuses its in-session tabs or an explicitly requested manuscript.
func (a *application) enterProject(project *document.Project, lastFile string, startup bool) {
	ideaNotice := a.migrateWorkspaceIdeas(project)
	switched := a.project == nil || !samePath(a.project.Path, project.Path)
	if switched {
		a.session.restoring = true
		defer func() {
			a.restoreWorkspaceReferences(project)
			a.session.restoring = false
			a.syncSession()
		}()
		if a.project == nil && a.pristineTab() != nil {
			a.tabs = nil
		}
		if a.active != nil {
			a.active.editor.UnmarkText()
			a.rememberTabPosition(a.active)
		}
		a.active, a.revealTab = nil, nil
		a.quickFindOpen, a.quickFind.focus = false, false
	}
	a.setProject(project) // Records the work in the history (files.go).
	a.projectSearch.invalidateDisk()
	if !a.session.panelsLoaded {
		// Without a saved layout the panel shows the file tree, as before.
		a.panels.showHeadings = false
	}
	restoredTabs, notice := false, ""
	if switched {
		if tab := a.scopeActive[projectSearchPath(project.Path)]; tab != nil {
			a.selectTab(tab)
		} else if tabs := a.visibleTabs(); len(tabs) > 0 {
			a.selectTab(tabs[0])
		} else {
			// Like Tauri's openWorkspace, a work with no tab this run reopens
			// the tabs saved for it (session.go).
			notice, restoredTabs = a.restoreWorkspaceTabs(project)
		}
	}
	a.noteScope(project.Path)
	if a.active == nil {
		a.refreshScopeHome()
	}
	a.leavePortal()
	if ideaNotice != "" {
		a.showToast(ideaNotice)
	}
	if notice != "" {
		a.showToast(notice)
	}
	if !startup {
		// Tauri asks after openWorkspace, not when the last work is restored at startup.
		a.offerStaleImports(project.LibraryRoot)
	}
	// The last manuscript is the fallback when no saved tab could open.
	if restoredTabs || lastFile == "" || !within(lastFile, project.Path) {
		return
	}
	openFiles := func(tab *manuscriptTab) {
		if tab != nil && !a.session.panelsLoaded {
			a.openPanel(&a.panels.outline)
		}
	}
	if startup {
		if text, file, err := document.Read(lastFile); err == nil {
			a.replacePristineTab(text, file)
			openFiles(a.active)
		}
		return
	}
	a.openPath(lastFile, openFiles)
}

// pristineTab is the only tab when it is empty, unsaved and never edited.
func (a *application) pristineTab() *manuscriptTab {
	if tab := a.active; tab != nil && len(a.tabs) == 1 && tab.file.Path == "" && !tab.editor.Dirty() && tab.editor.Text().Len() == 0 {
		return tab
	}
	return nil
}

func within(path, folder string) bool {
	rel, err := filepath.Rel(strings.ToLower(folder), strings.ToLower(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// replacePristineTab reuses an empty, unsaved first tab instead of adding one.
func (a *application) replacePristineTab(text string, file document.File) {
	if a.pristineTab() != nil {
		a.tabs, a.active = nil, nil
	}
	a.addTab(text, file)
}

// openWorkspace reads a folder and routes it as Tauri's openWorkspace does.
func (a *application) openWorkspace(path string) {
	if a.busy {
		return
	}
	a.busy = true
	a.bumpAll()
	go func() {
		project, err := a.readWorkspace(path)
		var inspection document.FolderInspection
		var enclosing *document.Project
		if err == nil && project.LibraryRoot == "" {
			inspection, err = document.InspectFolder(path)
			if parent := cmpOr(inspection.ProjectPath, inspection.LibraryPath); err == nil && parent != "" {
				enclosing, err = a.readWorkspace(parent)
			}
		}
		a.postFileResult(func() {
			a.busy = false
			switch {
			case err != nil:
				a.showToast("フォルダーを開けませんでした。" + storageErrorMessage(err))
			case project.LibraryRoot != "":
				a.enterProject(project, "", false)
			case enclosing != nil:
				a.enterProject(enclosing, "", false)
			default:
				a.askToImport(project)
			}
			a.bumpAll()
		})
	}()
}

func cmpOr(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// askToImport offers the three ways in; without a known library it opens setup.
func (a *application) askToImport(project *document.Project) {
	libraries := a.knownLibraries()
	if len(libraries) == 0 {
		a.openSetup([]setupRow{{path: project.Path, name: project.Name}})
		return
	}
	a.choice = importChoice{open: true, source: project, known: libraries[0]}
	a.bumpModals()
}

func (a *application) chooseImport(option string) {
	choice := a.choice
	a.choice.open = false
	a.bumpModals()
	switch option {
	case "known":
		a.runImport(choice.source.Path, choice.known.Path)
	case "setup":
		a.openSetup([]setupRow{{path: choice.source.Path, name: choice.source.Name}})
	case "other":
		a.pickFolder("取り込み先のライブラリのフォルダーを選ぶ", "", func(path string) {
			inspection, err := document.InspectFolder(path)
			if err != nil || inspection.Kind != "library" {
				a.showToast(notLibraryToast)
				return
			}
			a.runImport(choice.source.Path, path)
		})
	}
}

// pickFolder shows a folder dialog off the UI thread and calls done with the choice.
func (a *application) pickFolder(title, defaultPath string, done func(string)) {
	if a.busy {
		return
	}
	a.busy = true
	a.bumpAll()
	go func() {
		paths, err := a.showOpenDialog(mygo.OpenDialogOptions{Parent: a.window, Title: title, DefaultPath: defaultPath, Directory: true})
		a.postFileResult(func() {
			a.busy = false
			if err != nil {
				a.showToast("フォルダーを選べませんでした • " + err.Error())
				a.bumpAll()
				return
			}
			if len(paths) != 0 {
				done(paths[0])
			}
			a.bumpAll()
		})
	}()
}

func (a *application) runImport(source, library string) {
	if a.busy {
		return
	}
	a.busy = true
	a.showToast("作品を取り込んでいます…")
	a.bumpAll()
	go func() {
		report, err := a.importProject(source, library)
		libraryName := document.LibraryName(library)
		a.postFileResult(func() {
			a.busy, a.toast = false, ""
			if err != nil {
				a.importResult = importFailure(err)
				a.bumpAll()
				return
			}
			a.rememberImport(source, report, libraryName)
			a.importResult = importResult{open: true, title: importDoneTitle, source: source, project: report.ProjectPath,
				message: fmt.Sprintf("「%s」をライブラリに取り込みました（%dファイル・チェックポイント%d件）。", report.Name, report.FileCount, report.CheckpointCount),
				detail:  strings.Join(append([]string{"元のフォルダーはそのまま残っています: " + source}, report.Warnings...), "\n")}
			a.bumpAll()
		})
	}()
}

func importFailure(err error) importResult {
	detail := importUntouchedDetail
	var importErr *document.ImportError
	if errors.As(err, &importErr) && importErr.Leftover != "" {
		detail = "元のフォルダーは変更していません。作成途中のコピーを削除できませんでした: " + importErr.Leftover
	}
	return importResult{open: true, failed: true, title: importFailedTitle, message: err.Error(), detail: detail}
}

func (a *application) importProject(source, library string) (document.ImportReport, error) {
	if a.importer != nil {
		return a.importer(source, library)
	}
	return document.ImportProject(source, library)
}

// finishImportResult closes the result; a successful import opens the copy
// whichever button closed it, as in Tauri.
func (a *application) finishImportResult(reveal bool) {
	result := a.importResult
	a.importResult = importResult{}
	a.bumpModals()
	if result.failed || result.project == "" {
		return
	}
	if reveal && a.revealFolder != nil {
		a.revealFolder(result.source)
	}
	a.openWorkspace(result.project)
}

func (a *application) showToast(message string) {
	a.toastMotion = toastMotion{start: a.motionStart()}
	a.toast, a.toastAction = message, nil
	a.bumpModals()
}

// openSetup shows the library setup with the given works plus the history's
// works outside any library.
func (a *application) openSetup(candidates []setupRow) {
	rows := []setupRow{}
	for _, r := range append(candidates, a.outsideRecords()...) {
		if !slices.ContainsFunc(rows, func(x setupRow) bool { return samePath(x.path, r.path) }) {
			r.selected = true
			rows = append(rows, r)
		}
	}
	parent := ""
	if a.defaultLibraryParent != nil {
		parent = a.defaultLibraryParent()
	}
	a.setup = &librarySetup{name: defaultLibraryName, parent: parent, rows: rows, phase: "edit"}
	a.toast = ""
	a.bumpAll()
}

func (a *application) outsideRecords() []setupRow {
	var rows []setupRow
	for _, r := range a.state.RecentWorkspaces {
		if r.Library == nil {
			rows = append(rows, setupRow{path: r.Path, name: r.Name})
		}
	}
	return rows
}

func (a *application) closeSetup() {
	a.setup, a.setupDismissed = nil, true
	if a.portal == nil && a.active != nil {
		a.active.editor.Focus()
	}
	a.bumpAll()
}

func (s *librarySetup) selected() []int {
	var indexes []int
	for i, r := range s.rows {
		if r.selected {
			indexes = append(indexes, i)
		}
	}
	return indexes
}

func (s *librarySetup) preview() string {
	name := strings.TrimSpace(s.name)
	if s.parent == "" || name == "" {
		return ""
	}
	return filepath.Join(s.parent, name)
}

func (a *application) runSetup() {
	s := a.setup
	name := strings.TrimSpace(s.name)
	if name == "" || s.parent == "" {
		s.err = "ライブラリ名と作成する場所を指定してください。"
		a.bumpScreen()
		return
	}
	s.err, s.phase = "", "running"
	selected := s.selected()
	for _, i := range selected {
		s.rows[i].state = "waiting"
	}
	a.busy = true
	a.bumpAll()
	parent := s.parent
	go func() {
		library, err := a.createLibrary(parent, name)
		if err != nil {
			a.postFileResult(func() {
				a.busy = false
				s.err, s.phase = "ライブラリを作成できませんでした: "+err.Error(), "edit"
				for _, i := range selected {
					s.rows[i].state = ""
				}
				a.bumpAll()
			})
			return
		}
		for _, i := range selected {
			done := make(chan struct{})
			a.postFileResult(func() { s.rows[i].state = "running"; a.bumpAll(); close(done) })
			<-done
			report, err := a.importProject(s.rows[i].path, library)
			done = make(chan struct{})
			a.postFileResult(func() {
				if err != nil {
					s.rows[i].state, s.rows[i].err = "failed", importFailure(err).message
					if detail := importFailure(err).detail; detail != importUntouchedDetail {
						s.rows[i].err += "\n" + detail
					}
				} else {
					s.rows[i].state, s.rows[i].warnings = "done", len(report.Warnings)
					a.rememberImport(s.rows[i].path, report, name)
				}
				a.bumpAll()
				close(done)
			})
			<-done
		}
		a.postFileResult(func() {
			a.busy = false
			s.libraryPath, s.phase = library, "finished"
			a.bumpAll()
		})
	}()
}

func (a *application) createLibrary(parent, name string) (string, error) {
	if a.libraryCreator != nil {
		return a.libraryCreator(parent, name)
	}
	return document.CreateLibraryFolder(parent, name)
}

func (a *application) openLibraryFromSetup(path string) {
	a.closeSetup()
	a.openWorkspace(path)
}

func (a *application) openExistingLibraryFromSetup() {
	s := a.setup
	s.err = ""
	a.bumpScreen()
	a.pickFolder("ライブラリのフォルダーを選ぶ", "", func(path string) {
		inspection, err := document.InspectFolder(path)
		if err != nil || inspection.Kind != "library" {
			s.err = "「" + filepath.Base(path) + "」はライブラリではありません。ライブラリのフォルダーを選んでください。"
			return
		}
		a.openLibraryFromSetup(path)
	})
}

func (a *application) addSetupCandidate() {
	s := a.setup
	s.err = ""
	a.bumpScreen()
	a.pickFolder("取り込む作品のフォルダーを選ぶ", "", func(path string) {
		if slices.ContainsFunc(s.rows, func(r setupRow) bool { return samePath(r.path, path) }) {
			return
		}
		inspection, err := document.InspectFolder(path)
		if err != nil {
			s.err = err.Error()
			return
		}
		if inspection.LibraryPath != "" {
			s.err = "「" + inspection.Name + "」は既にライブラリの中にあります。"
			return
		}
		s.rows = append(s.rows, setupRow{path: inspection.Path, name: inspection.Name, selected: true})
	})
}

// Continue from the portal: restore, or route an outside or missing work.
func (a *application) continueFromPortal() {
	path := a.state.LastWorkspacePath
	if path == "" || a.busy {
		return
	}
	a.busy = true
	a.bumpAll()
	go func() {
		project, err := a.readWorkspace(path)
		a.postFileResult(func() {
			a.busy = false
			switch {
			case err != nil:
				a.portal.alert = &workspaceAlert{"前回の作業フォルダーを開けませんでした。" + storageErrorMessage(err), path}
			case project.LibraryRoot == "":
				a.portal.alert = nil
				a.openWorkspace(path)
			default:
				a.enterProject(project, a.state.LastFilePath, false)
			}
			a.bumpAll()
		})
	}()
}

func (a *application) openFromPortal(path string) {
	if a.portal != nil {
		a.portal.alert = nil
		a.bumpScreen()
	}
	if path != "" {
		a.openWorkspace(path)
		return
	}
	a.pickFolder("フォルダーを開く", "", a.openWorkspace)
}

func (a *application) newDocumentFromPortal() {
	if tab := a.active; tab == nil || tab.file.Path != "" || tab.editor.Dirty() || tab.editor.Text().Len() != 0 {
		a.addTab("", document.File{})
	}
	a.leavePortal()
}

func (a *application) clearHistory() {
	a.state.LastWorkspacePath, a.state.LastFilePath, a.state.RecentWorkspaces = "", "", nil
	a.portal.alert = nil
	a.saveState()
	a.bumpScreen()
}

type portalPalette struct {
	page, band, card, cardHover, border, strong, soft, warning style.Color
}

func portalColors() portalPalette {
	c := ui.Current()
	if c.Theme().Dark {
		return portalPalette{style.Hex("#1b2024"), style.Hex("#1f2529"), style.Hex("#22292e"), style.Hex("#2b3237"),
			style.Hex("#394248"), style.Hex("#566168"), style.Hex("#2f383e"), style.Hex("#d8a13a")}
	}
	return portalPalette{style.Hex("#f3f5f8"), style.Hex("#ffffff"), style.Hex("#ffffff"), style.Hex("#edf0f4"),
		style.Hex("#dce1e8"), style.Hex("#bcc5d1"), style.Hex("#e4e9f0"), style.Hex("#d8a13a")}
}

func formatLastOpened(at, now time.Time) string {
	elapsed := now.Sub(at)
	switch {
	case elapsed < time.Minute:
		return "たった今"
	case elapsed < time.Hour:
		return fmt.Sprintf("%d分前", max(1, int(elapsed/time.Minute)))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%d時間前", int(elapsed/time.Hour))
	case elapsed < 48*time.Hour:
		return "昨日"
	}
	return fmt.Sprintf("%d/%d", at.Month(), at.Day())
}

func (a *application) portalView() {
	c := ui.Current()
	p := portalColors()
	sz := c.Size().Get()
	width, height := sz.Width, sz.Height
	narrow := width < portalNarrowWidth
	title := c.TitleBar().Get()
	root := ui.Column().Key("startup portal").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.page)).Label("Then 起動ポータル")
	if font := a.startPageFont(); font != "" {
		root.Style(style.Font(font))
	}
	root.Children(func() {
		ui.Row().Style(style.Height(portalHeaderHeight), style.NoShrink(true), style.Padding(0, title.Right+16, 0, title.Left+16), style.Gap(12), style.Background(p.band), style.BorderColor(p.border), style.Align(style.Center), style.BorderWidth(0, 0, 1, 0)).DragWindow().Children(func() {
			ui.Box().Style(style.Width(24), style.Height(24), style.Align(style.Center), style.Justify(style.Center)).Role(ui.RoleNone).Children(func() { panelIcon("menu", 17, style.Palette.TextMuted) })
			// Then Serif has tall ascent (1100/1000) and "Then" has no descenders;
			// nudge the wordmark down so its ink sits vertically centered in the 44 DIP header bar.
			ui.Text("Then").Style(style.Font(brand.WordmarkFont), style.FontSize(24), style.FontWeight(400), style.Italic(true), style.LineHeight(1), style.Margin(6, 0, 0, 0)).Role(ui.RoleNone)
		})
		if narrow {
			main := ui.ScrollView().Key("portal main").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).TrackScroll(a.scrollState("portal:main"))
			main.Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Padding(30, 24), style.Gap(34)).Children(func() {
					a.portalIntro(p, 0, 0)
					a.portalRecent(p, false)
				})
			})
		} else {
			// Keep the left brand/action column fixed while the right recent list scrolls independently.
			bodyHeight := max(0, height-portalHeaderHeight-portalFooterHeight)
			ui.Column().Key("portal main").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Align(style.Center), style.Overflow(style.Clip)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.MaxWidth(1040), style.Padding(0, 52), style.Gap(48), style.Align(style.Stretch)).Children(func() {
					inner := min(width, 1040) - 104 - 48
					a.portalIntro(p, max(250, inner*.85/2.1), bodyHeight)
					a.portalRecent(p, true)
				})
			})
		}
		a.portalFooter(p, narrow)
	})
}

func (a *application) portalIntro(p portalPalette, width, bodyHeight float32) {
	c := ui.Current()
	t := c.Theme()
	intro := ui.Column().Style(style.Gap(20), style.NoShrink(true))
	if width > 0 {
		topPad := float32(48)
		bottomPad := float32(42)
		if bodyHeight > 0 && bodyHeight < 520 {
			pad := max(float32(16), (bodyHeight-380)/2)
			topPad = min(topPad, pad)
			bottomPad = min(bottomPad, pad)
		}
		intro.Style(style.Width(width), style.Height(style.Fill), style.Padding(topPad, 0, bottomPad), style.Justify(style.Center))
	} else {
		intro.Style(style.Width(style.Fill))
	}
	intro.Children(func() {
		ui.Image(brand.LogoSVG()).Style(style.Width(58), style.Height(58)).Role(ui.RoleNone)
		ui.Text("執筆するライブラリか作品を選んでください。").Style(style.FontSize(23), style.FontWeight(600), style.LineHeight(1.55), style.MaxWidth(330)).Role(ui.RoleHeading)
		if alert := a.portal.alert; alert != nil {
			ui.Column().Style(style.Gap(4), style.Padding(10, 12), style.Background(p.soft), style.BorderColor(style.Palette.Warning), style.BorderWidth(0, 0, 0, 3)).Role(ui.RoleAlert).
				Label(alert.message + "\n" + alert.path).Children(func() {
				ui.Text(alert.message).Style(style.FontSize(12), style.FontWeight(600))
				ui.Text(alert.path).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Tooltip(alert.path)
			})
		}
		ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
			last := ""
			for _, r := range a.state.RecentWorkspaces {
				if samePath(r.Path, a.state.LastWorkspacePath) {
					last = r.Name
				}
			}
			label := "前回の執筆を続ける"
			if last != "" {
				label += " " + last
			}
			primary := portalAction(p, "pen", label, a.state.LastWorkspacePath == "" || a.busy, true).Style(style.MinHeight(64))
			primary.Children(func() {
				ink := style.Hex("#ffffff")
				if t.Dark {
					ink = style.Hex("#172033")
				}
				panelIcon("pen", 17, ink)
				ui.Column().Style(style.Gap(2)).Children(func() {
					ui.Text("前回の執筆を続ける").Style(style.FontSize(14), style.FontWeight(700), style.TextColor(ink))
					if last != "" {
						ui.Text(last).Style(style.FontSize(12), style.TextColor(ink.Alpha(.78)))
					}
				})
			})
			primary.OnClick(func() {
				a.continueFromPortal()
			})
			for _, item := range []struct{ icon, label string }{{"file-plus", "新しい原稿を始める"}, {"folder", "フォルダーを開く"}} {
				it := item
				button := portalAction(p, it.icon, it.label, a.busy, false)
				button.Children(func() {
					panelIcon(it.icon, 17, style.Palette.Text)
					ui.Text(it.label).Style(style.FontSize(14))
				})
				button.OnClick(func() {
					if it.icon == "folder" {
						a.openFromPortal("")
					} else {
						a.newDocumentFromPortal()
					}
				})
			}
			migrate := portalAction(p, "swap", "Tauri 版から引き継ぐ…", a.busy, false)
			migrate.Children(func() {
				panelIcon("swap", 17, style.Palette.TextMuted)
				ui.Text("Tauri 版から引き継ぐ…").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
			})
			migrate.OnClick(func() {
				a.openTauriMigration(false)
			})
		})
	})
}

func portalAction(p portalPalette, icon, label string, disabled, primary bool) ui.Element {
	button := ui.ButtonBase().Role(ui.RoleButton).Label(label).Style(
		style.Width(style.Fill), style.MinHeight(42), style.Padding(9, 12), style.Gap(10),
		style.Align(style.Center), style.Justify(style.Start), buttonRadius(6),
		style.BorderWidth(1), style.BorderColor(p.border), style.Background(p.card),
	).Disabled(disabled)
	if primary {
		button.Style(style.Background(style.Palette.Accent), style.BorderWidth(1), style.BorderColor(style.Palette.Accent))
	} else if !disabled {
		button.Style(style.Hover(style.Background(p.cardHover), style.BorderColor(p.strong)))
	}
	if disabled {
		button.Style(style.Opacity(float32(.45)))
	}
	return button
}

func (a *application) portalRecent(p portalPalette, fill bool) {
	recent := a.sortedRecent()
	column := ui.Column().Style(style.Gap(16), style.MinWidth(0), style.Justify(style.Start))
	if fill {
		column.Style(style.Grow(1), style.Height(style.Fill), style.MinHeight(0), style.Padding(48, 0, 0))
	} else {
		column.Style(style.Width(style.Fill))
	}
	renderItems := func() {
		now := a.now()
		for _, r := range recent {
			rec := r
			kind := "取り込みが必要"
			if rec.Library != nil {
				kind = rec.Library.Name
				if rec.Library.Role == "root" {
					kind = "ライブラリ"
				}
			}
			when := formatLastOpened(time.UnixMilli(rec.LastOpenedAt), now)
			last := samePath(rec.Path, a.state.LastWorkspacePath)
			label := rec.Name
			if last {
				label += " 前回"
			}
			item := ui.ButtonBase().Key("recent "+rec.Path).Role(ui.RoleButton).Label(label+" "+kind+" "+rec.Path+" "+when).
				Style(
					style.Width(style.Fill), style.Padding(11, 12), style.Gap(12), style.Align(style.Center),
					buttonRadius(6), style.BorderWidth(1), style.BorderColor(p.border), style.Background(p.card),
					style.Hover(style.Background(p.cardHover), style.BorderColor(p.strong)),
				).
				Disabled(a.busy).Tooltip(rec.Path)
			item.Children(func() {
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
					ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
						ui.Text(rec.Name).Style(style.FontSize(15), style.FontWeight(700), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
						ui.Box().Style(style.Grow(1))
						if last {
							ui.Text("前回").Style(style.FontSize(10), style.Padding(2, 6), style.Radius(999), style.Background(p.soft), style.TextColor(style.Palette.TextMuted))
						}
						badge := ui.Text(kind).Style(style.FontSize(10), style.Padding(1, 6), style.Radius(4), style.BorderWidth(1), style.BorderColor(p.strong), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
						if rec.Library == nil {
							badge.Style(style.BorderWidth(1), style.BorderColor(p.warning), style.TextColor(p.warning))
						}
					})
					ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
						ui.Text(rec.Path).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0), style.Grow(1))
						ui.Text(when).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					})
				})
				panelIcon("arrow", 17, style.Palette.Text)
			})
			item.OnClick(func() {
				a.openFromPortal(rec.Path)
			})
		}
	}
	column.Children(func() {
		ui.Row().Style(style.Gap(16), style.Align(style.End), style.NoShrink(true)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text("最近のライブラリ・プロジェクト").Style(style.FontSize(17), style.FontWeight(600)).Role(ui.RoleHeading)
				ui.Text("選択すると、そのまま執筆画面へ移動します").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Margin(5, 0, 0))
			})
			if len(recent) > 0 {
				clear := ui.ButtonBase().Role(ui.RoleButton).Label("履歴を消去").Style(style.Padding(6, 9), buttonRadius(6), style.BorderWidth(1), style.BorderColor(p.border), style.Background(p.card)).Disabled(a.busy).Children(func() { ui.Text("履歴を消去").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted)) })
				clear.OnClick(func() {
					a.clearHistory()
				})
			}
		})
		if len(recent) == 0 {
			ui.Text("最近開いたライブラリや作品はありません。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Padding(18, 0))
			return
		}
		if fill {
			ui.ScrollView().Key("portal recent scroll").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Margin(0, -12, 0, 0)).ScrollbarAxes(false, true).TrackScroll(a.scrollState("portal:recent")).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.Gap(16), style.Padding(0, 12, 42, 0)).Children(renderItems)
			})
			return
		}
		renderItems()
	})
}

func (a *application) portalFooter(p portalPalette, narrow bool) {
	footer := ui.Column().Style(style.NoShrink(true), style.Padding(0, 16), style.Background(p.band), style.BorderColor(p.border), style.Justify(style.Center), style.BorderWidth(1, 0, 0, 0))
	if narrow {
		footer.Style(style.Padding(10, 16), style.Gap(12))
	} else {
		footer.Style(style.Height(portalFooterHeight))
	}
	settingsButton := func() {
		for _, item := range []struct{ icon, label string }{{"settings", "設定"}, {"", "ヘルプ"}} {
			it := item
			button := ui.ButtonBase().Role(ui.RoleButton).Label(it.label).Style(
				style.Padding(6, 9), style.Gap(7), style.Align(style.Center), buttonRadius(6),
				style.BorderWidth(1), style.BorderColor(p.border), style.Background(p.card), style.MinHeight(36.8),
				style.Hover(style.Background(p.cardHover), style.BorderColor(p.strong)),
			)
			button.Children(func() {
				if it.icon != "" {
					panelIcon(it.icon, 17, style.Palette.Text)
				}
				ui.Text(it.label).Style(style.FontSize(16))
			})
			button.OnClick(func() {
				if it.icon != "" {
					a.leavePortal()
					a.openSettings()
				} else {
					a.openHelp()
				}
			})
			ui.Box().Style(style.Grow(1))
		}
	}
	skip := func() {
		ui.Checkbox(bindField(&a.state.SkipStartupPortal, a.saveState), "次回から前回のライブラリ・作品を直接開く").Style(style.FontSize(12))
	}
	footer.Children(func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
			settingsButton()
			if !narrow {
				skip()
				ui.Box().Style(style.Grow(1))
			}
			ui.Text(appDisplayVersion()).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})
		if narrow {
			skip()
		}
	})
}

func (a *application) setupView() {
	c := ui.Current()
	s := a.setup
	p := portalColors()
	size := c.Size()
	title := c.TitleBar()
	edit := s.phase == "edit"
	nameSig := bindField(&s.name)
	selectedCountSig := ui.NewSignal(len(s.selected()))
	ui.Column().Key("library setup").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.page)).Label("ライブラリの準備").Children(func() {
		ui.Box().Style(
			style.Position(style.Absolute), style.Top(0),
			style.Left(func() float32 { return title.Get().Left }),
			style.Right(func() float32 { return title.Get().Right }),
			style.Height(36), style.ZIndex(1),
		).DragWindow()
		ui.ScrollView().Key("setup scroll").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).TrackScroll(a.scrollState("portal:setup")).Children(func() {
			// As Tauri's grid, the panel is centred inside padding 48 16 24.
			ui.Column().Style(
				style.Width(style.Fill),
				style.MinHeight(func() float32 { return size.Get().Height }),
				style.Align(style.Center), style.Justify(style.Center),
				style.Padding(48, 16, 24),
			).Children(func() {
				ui.Column().Style(
					style.Width(func() float32 { return min(640, max(0, size.Get().Width-32)) }),
					style.Gap(22),
				).Children(func() {
					ui.Column().Style(style.Gap(8)).Children(func() {
						ui.Text("はじめに").Style(style.FontSize(12), style.FontWeight(700), style.TextColor(style.Palette.Accent))
						ui.Text("ライブラリを準備します").Style(style.FontSize(26), style.FontWeight(650)).Role(ui.RoleHeading)
						ui.Text("作品はライブラリの中で管理します。最初に一度だけ、ライブラリを作る場所を決めてください。 これまでの作品は、ライブラリの中へコピーして取り込みます。").
							Style(style.FontSize(14), style.LineHeight(1.8), style.TextColor(style.Palette.TextMuted))
					})
					ui.Column().Style(style.Gap(14)).Children(func() {
						ui.Column().Style(style.Gap(6)).Children(func() {
							ui.Text("ライブラリ名").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
							ui.TextInput(nameSig).Label("ライブラリ名").Style(style.Height(34), style.FontSize(14)).Disabled(!edit)
						})
						ui.Column().Style(style.Gap(6)).Children(func() {
							ui.Text("作成する場所").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
								path := cmpOr(s.parent, "…")
								ui.Text(path).Style(style.FontSize(13), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0), style.Padding(8, 10), style.Radius(6), style.BorderWidth(1), style.BorderColor(p.border)).Tooltip(path).
									Label("作成する場所 " + path)
								setupButton(p, "変更…", !edit || a.busy, false).OnClick(func() {
									a.pickFolder("ライブラリを作る場所を選ぶ", s.parent, func(path string) { s.parent = path })
								})
							})
							ui.Show(func() bool { return s.parent != "" && strings.TrimSpace(nameSig.Get()) != "" }, func() {
								ui.Text(func() string {
									return "新しいフォルダー " + filepath.Join(s.parent, strings.TrimSpace(nameSig.Get())) + " を作ります。"
								}).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							})
						})
					})
					ui.Column().Style(style.Gap(8)).Children(func() {
						ui.Row().Style(style.Gap(10), style.Align(style.End)).Children(func() {
							ui.Text("取り込む作品").Style(style.FontSize(12), style.FontWeight(600))
							ui.Text("元のフォルダーは変更しません").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						})
						if len(s.rows) == 0 {
							ui.Text("取り込む作品はありません。空のライブラリから始めることもできます。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						}
						ui.Column().Style(style.Radius(6), style.BorderWidth(1), style.BorderColor(p.border), style.Overflow(style.Clip)).Children(func() {
							for i := range s.rows {
								a.setupRowView(p, i, edit, selectedCountSig)
							}
						})
						if edit {
							setupButton(p, "＋ ほかの作品フォルダーを追加…", a.busy, false).Style(style.AlignSelf(style.Start)).OnClick(a.addSetupCandidate)
						}
					})
					if s.err != "" {
						ui.Text(s.err).Style(style.FontSize(13), style.LineHeight(1.6), style.TextColor(style.Palette.Danger)).Role(ui.RoleAlert)
					}
					failed := slices.IndexFunc(s.rows, func(r setupRow) bool { return r.state == "failed" }) >= 0
					if s.phase == "finished" && failed {
						count := 0
						for _, r := range s.rows {
							if r.state == "failed" {
								count++
							}
						}
						ui.Textf(setupFailedRowsTemplate, count).Style(style.FontSize(13), style.LineHeight(1.6), style.TextColor(style.Palette.Danger)).Role(ui.RoleAlert)
					}
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Wrap(true), style.Justify(style.End)).Children(func() {
						switch s.phase {
						case "edit":
							link := ui.ButtonBase().Role(ui.RoleButton).Label("作成済みのライブラリを開く…").Style(style.MinHeight(32), style.Padding(0, 12), buttonRadius(6)).Disabled(a.busy).Children(func() {
								ui.Text("作成済みのライブラリを開く…").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
							})
							link.OnClick(func() {
								a.openExistingLibraryFromSetup()
							})
							migLink := ui.ButtonBase().Role(ui.RoleButton).Label("Tauri 版から引き継ぐ…").Style(style.MinHeight(32), style.Padding(0, 12), buttonRadius(6)).Disabled(a.busy).Children(func() {
								ui.Text("Tauri 版から引き継ぐ…").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
							})
							migLink.OnClick(func() {
								a.openTauriMigration(false)
							})
							ui.Box().Style(style.Grow(1))
							setupButton(p, "あとで", a.busy, false).OnClick(func() {
								a.closeSetup()
							})
							ui.Dynamic(func() {
								label := "ライブラリを作成"
								if n := selectedCountSig.Get(); n > 0 {
									label = fmt.Sprintf("作成して%d件を取り込む", n)
								}
								setupButton(p, label, a.busy, true).OnClick(func() {
									a.runSetup()
								})
							})
						case "running":
							ui.Text("作成しています…").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
						case "finished":
							setupButton(p, "ライブラリを開く", false, true).OnClick(func() {
								a.openLibraryFromSetup(s.libraryPath)
							})
						}
					})
				})
			})
		})
	})
}

func (a *application) setupRowView(p portalPalette, i int, edit bool, selectedCountSig *ui.Signal[int]) {
	row := &a.setup.rows[i]
	status := map[string]string{"waiting": "待機中", "running": "コピーして検証中…", "done": "完了", "failed": "失敗"}[row.state]
	if row.state == "done" && row.warnings > 0 {
		status = fmt.Sprintf("完了（注意 %d件）", row.warnings)
	}
	line := ui.Column().Key("setup row "+row.path).Style(style.Padding(8, 10), style.Gap(4))
	if i > 0 {
		line.Style(style.BorderColor(p.border), style.BorderWidth(1, 0, 0, 0))
	}
	selSig := bindField(&row.selected, func() {
		if a.setup != nil {
			selectedCountSig.Set(len(a.setup.selected()))
		}
	})
	line.Children(func() {
		ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
			// The whole label toggles the row, as Tauri's <label> does.
			ui.CheckboxBase(selSig).Label(row.name+" "+row.path).Disabled(!edit || a.busy).
				Style(style.Gap(10), style.Align(style.Center), style.Justify(style.Start), style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
				cbBox := ui.Box().Style(style.Width(13), style.Height(13), style.NoShrink(true), style.Radius(3), style.BorderWidth(1), style.BorderColor(p.strong))
				cbBox.Draw(func(painter *ui.Painter, r ui.Rect) {
					if !selSig.Peek() {
						return
					}
					painter.Fill(r, style.Palette.Accent, 3)
					var mark ui.Path
					mark.MoveTo(r.X+3, r.Y+6.5).LineTo(r.X+5.5, r.Y+9).LineTo(r.X+10, r.Y+3.5)
					painter.StrokePath(&mark, 1.6, p.page)
				})
				ui.Effect(func() {
					_ = selSig.Get()
					cbBox.Repaint()
				})
				ui.Text(cmpOr(row.name, filepath.Base(row.path))).Style(style.FontSize(13), style.NoShrink(true))
				ui.Text(row.path).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Tooltip(row.path)
			})
			if status != "" {
				ink := style.Palette.TextMuted
				switch row.state {
				case "running":
					ink = style.Palette.Accent
				case "done":
					ink = style.Palette.Success
				case "failed":
					ink = style.Palette.Danger
				}
				ui.Text(status).Style(style.FontSize(12), style.TextColor(ink), style.NoShrink(true))
			}
		})
		if row.state == "failed" {
			ui.Text(row.err).Style(style.FontSize(12), style.TextColor(style.Palette.Danger)).Role(ui.RoleAlert)
		}
	})
}

func setupButton(p portalPalette, label string, disabled, primary bool) ui.Element {
	button := ui.ButtonBase().Role(ui.RoleButton).Label(label).Style(
		style.MinHeight(32), style.Padding(0, 12), buttonRadius(6),
		style.BorderWidth(1), style.BorderColor(p.strong), style.Align(style.Center),
	).Disabled(disabled)
	ink := style.Palette.Text
	if primary {
		button.Style(style.Background(style.Palette.Accent), style.BorderWidth(1), style.BorderColor(style.Palette.Accent))
		ink = p.page
	} else if !disabled {
		button.Style(style.Hover(style.Background(p.cardHover)))
	}
	if disabled {
		button.Style(style.Opacity(float32(.5)))
	}
	return button.Children(func() {
		text := ui.Text(label).Style(style.FontSize(13), style.TextColor(ink)).Role(ui.RoleNone)
		if primary {
			text.Style(style.FontWeight(600))
		}
	})
}

// libraryDialogs draws the import choice, its result, help and the toast over
// both the portal and the editor.
func (a *application) libraryDialogs() {
	c := ui.Current()
	p := portalColors()
	size := c.Size()
	dialog := func(key, title string, open *bool, onClose func(), body func()) {
		openSig := bindDialogOpen(open, onClose)
		ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
			backdrop.Style(style.Background(style.Hex("#000000").Alpha(.32)))
			panel.Key(key).Label(title).Style(
				style.Width(440),
				style.MaxWidth(func() float32 { return max(0, size.Get().Width-32) }),
				style.MaxHeight(func() float32 { return max(0, size.Get().Height-32) }),
				style.Background(p.band),
				style.BorderWidth(1), style.BorderColor(style.Palette.Border),
				style.Radius(10), style.Overflow(style.Clip),
				style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Color: style.Hex("#000000").Alpha(.32)}),
			)
			ui.Row().Style(style.Padding(10, 14, 10, 14), style.Align(style.Center), style.Background(p.page), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(title).Style(style.Grow(1), style.FontSize(15), style.FontWeight(650)).Role(ui.RoleHeading)
				panelButton(title+"を閉じる", 28, 28, false).Style(buttonRadius(6)).OnClick(func() { openSig.Set(false) }).
					Children(func() { panelIcon("close", 14, style.Palette.TextMuted) })
			})
			ui.ScrollView().Style(style.MinHeight(0), style.Shrink(1)).TrackScroll(a.scrollState("portal:dialog:" + key)).Children(func() {
				ui.Column().Style(style.Padding(14), style.Gap(10)).Children(body)
			})
		})
	}
	if a.choice.open {
		choice := a.choice
		dialog("import choice", importChoiceTitle, &a.choice.open, func() {
			a.choice.open = false
			a.bumpModals()
		}, func() {
			ui.Text("「"+choice.source.Name+"」はライブラリに入っていません。作品はライブラリの中で開きます。").Style(style.FontSize(14), style.LineHeight(1.6))
			ui.Text("取り込みでは元のフォルダーには書き込まず、ライブラリ内へコピーしてから検証します。").Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(style.Palette.TextMuted))
			for _, option := range []struct{ id, label, description string }{
				{"known", "「" + choice.known.Name + "」に取り込む", choice.known.Path},
				{"other", "別のライブラリに取り込む…", "ライブラリのフォルダーを選びます。"},
				{"setup", "新しいライブラリを作って取り込む…", "ライブラリの準備画面を開きます。"},
			} {
				opt := option
				button := ui.ButtonBase().Role(ui.RoleButton).Label(opt.label).Description(opt.description).Style(
					style.Width(style.Fill), style.Padding(10, 12), buttonRadius(6),
					style.BorderWidth(1), style.BorderColor(p.strong), style.Background(p.card), style.Justify(style.Start),
					style.Hover(style.Background(p.cardHover)),
				)
				button.Children(func() {
					ui.Column().Style(style.Gap(4), style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(opt.label).Style(style.FontSize(14), style.FontWeight(600)).Role(ui.RoleNone)
						ui.Text(opt.description).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
					})
				})
				button.OnClick(func() {
					a.chooseImport(opt.id)
				})
			}
			ui.Row().Style(style.Justify(style.End)).Children(func() {
				setupButton(p, "キャンセル", false, false).AutoFocus().OnClick(func() {
					a.choice.open = false
					a.bumpModals()
				})
			})
		})
	}
	if r := &a.importResult; r.open {
		dialog("import result", r.title, &r.open, func() { a.finishImportResult(false) }, func() {
			ui.Text(r.message).Style(style.FontSize(14), style.LineHeight(1.6)).Role(ui.RoleAlert)
			ui.Text(r.detail).Style(style.FontSize(12), style.LineHeight(1.6), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				if r.failed {
					setupButton(p, "キャンセル", false, false).OnClick(func() {
						a.finishImportResult(false)
					})
					setupButton(p, "閉じる", false, true).AutoFocus().OnClick(func() {
						a.finishImportResult(false)
					})
					return
				}
				setupButton(p, "元のフォルダーを表示", false, false).OnClick(func() {
					a.finishImportResult(true)
				})
				setupButton(p, "作品を開く", false, true).AutoFocus().OnClick(func() {
					a.finishImportResult(false)
				})
			})
		})
	}
	if a.toast != "" {
		toast := ui.Row().Key("toast")
		a.animateToast(toast)
		toast.Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Justify(style.Center)).PassThrough(true).Children(func() {
			ui.Row().Style(style.Gap(8), style.Padding(8, 8, 8, 14), style.Radius(8), style.Background(p.band), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Center), style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: style.Hex("#000000").Alpha(.18)})).Role(ui.RoleStatus).Label(a.toast).Children(func() {
				ui.Text(a.toast).Style(style.FontSize(13))
				if action := a.toastAction; action != nil {
					ui.ButtonBase().Label(action.label).Disabled(a.toastMotion.leaving).Style(style.Height(24), style.Padding(0, 8), buttonRadius(4), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
						ui.Text(action.label).Style(style.FontSize(12), style.FontWeight(650)).Role(ui.RoleNone)
					}).OnClick(func() {
						if a.toastMotion.leaving {
							return
						}
						a.dismissToast()
						action.run()
					})
				}
				panelButton("通知を閉じる", 22, 22, a.toastMotion.leaving).Tooltip("").Style(buttonRadius(4)).OnClick(func() {
					a.dismissToast()
				}).
					Children(func() { panelIcon("close", 12, style.Palette.TextMuted) })
			})
		})
	}
}
