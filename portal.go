package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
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
	importUntouchedDetail   = "元のフォルダは変更していません。作成途中のコピーは片付けました。"
	notLibraryToast         = "選んだフォルダはライブラリではありません"
	portalVersion           = "Then"
	setupFailedRowsTemplate = "%d件を取り込めませんでした。元のフォルダは変更していません。ライブラリを開いたあと、「フォルダを開く」から取り込みをやり直せます。"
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
			a.portal.alert = &workspaceAlert{"前回の作業フォルダを開けませんでした。" + storageErrorMessage(err), a.state.LastWorkspacePath}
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
		return "プロジェクト状態が読み取り専用です。クラウドストレージやフォルダの権限を確認してください。"
	case has("offline", "placeholder", "cloud file", "network", "オフライン", "利用できません"):
		return "プロジェクトの管理データを読み込めません。ファイルの取得が完了しているか確認してから再試行してください。"
	case has("failed to read", "failed to inspect", "読み込めませんでした"):
		return "必要なファイルを読み込めません。空の状態として扱わず、元のデータを上書きしません。ファイルが利用可能になったら再試行してください。"
	case has("failed to parse", "failed to decode", "schema version", "未対応の作品設定"):
		return "プロジェクトの管理データを確認できません。空の状態で上書きせず、保存を止めました。元のファイルとバックアップを確認してください。"
	}
	return "プロジェクトの管理データを読み書きできませんでした。フォルダの状態を確認してください。"
}

// leavePortal shows the editor.
func (a *application) leavePortal() {
	a.portal, a.toast = nil, ""
	if a.active != nil {
		a.active.editor.Focus()
	}
}

// enterProject opens the scope and reuses its in-session tabs or an explicitly requested manuscript.
func (a *application) enterProject(project *document.Project, lastFile string, startup bool) {
	ideaNotice := a.migrateWorkspaceIdeas(project)
	switched := a.project == nil || !samePath(a.project.Path, project.Path)
	if switched {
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
				a.showToast("フォルダを開けませんでした。" + storageErrorMessage(err))
			case project.LibraryRoot != "":
				a.enterProject(project, "", false)
			case enclosing != nil:
				a.enterProject(enclosing, "", false)
			default:
				a.askToImport(project)
			}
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
}

func (a *application) chooseImport(option string) {
	choice := a.choice
	a.choice.open = false
	switch option {
	case "known":
		a.runImport(choice.source.Path, choice.known.Path)
	case "setup":
		a.openSetup([]setupRow{{path: choice.source.Path, name: choice.source.Name}})
	case "other":
		a.pickFolder("取り込み先のライブラリのフォルダを選ぶ", "", func(path string) {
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
	go func() {
		paths, err := a.showOpenDialog(mygo.OpenDialogOptions{Parent: a.window, Title: title, DefaultPath: defaultPath, Directory: true})
		a.postFileResult(func() {
			a.busy = false
			if err != nil {
				a.showToast("フォルダを選べませんでした • " + err.Error())
				return
			}
			if len(paths) != 0 {
				done(paths[0])
			}
		})
	}()
}

func (a *application) runImport(source, library string) {
	if a.busy {
		return
	}
	a.busy = true
	a.showToast("作品を取り込んでいます…")
	go func() {
		report, err := a.importProject(source, library)
		libraryName := document.LibraryName(library)
		a.postFileResult(func() {
			a.busy, a.toast = false, ""
			if err != nil {
				a.importResult = importFailure(err)
				return
			}
			a.rememberImport(source, report, libraryName)
			a.importResult = importResult{open: true, title: importDoneTitle, source: source, project: report.ProjectPath,
				message: fmt.Sprintf("「%s」をライブラリに取り込みました（%dファイル・チェックポイント%d件）。", report.Name, report.FileCount, report.CheckpointCount),
				detail:  strings.Join(append([]string{"元のフォルダはそのまま残っています: " + source}, report.Warnings...), "\n")}
		})
	}()
}

func importFailure(err error) importResult {
	detail := importUntouchedDetail
	var importErr *document.ImportError
	if errors.As(err, &importErr) && importErr.Leftover != "" {
		detail = "元のフォルダは変更していません。作成途中のコピーを削除できませんでした: " + importErr.Leftover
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
	if result.failed || result.project == "" {
		return
	}
	if reveal && a.revealFolder != nil {
		a.revealFolder(result.source)
	}
	a.openWorkspace(result.project)
}

func (a *application) showToast(message string) { a.toast, a.toastAction = message, nil }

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
		return
	}
	s.err, s.phase = "", "running"
	selected := s.selected()
	for _, i := range selected {
		s.rows[i].state = "waiting"
	}
	a.busy = true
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
			})
			return
		}
		for _, i := range selected {
			done := make(chan struct{})
			a.postFileResult(func() { s.rows[i].state = "running"; close(done) })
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
				close(done)
			})
			<-done
		}
		a.postFileResult(func() {
			a.busy = false
			s.libraryPath, s.phase = library, "finished"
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
	a.pickFolder("ライブラリのフォルダを選ぶ", "", func(path string) {
		inspection, err := document.InspectFolder(path)
		if err != nil || inspection.Kind != "library" {
			s.err = "「" + filepath.Base(path) + "」はライブラリではありません。ライブラリのフォルダを選んでください。"
			return
		}
		a.openLibraryFromSetup(path)
	})
}

func (a *application) addSetupCandidate() {
	s := a.setup
	s.err = ""
	a.pickFolder("取り込む作品のフォルダを選ぶ", "", func(path string) {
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
	go func() {
		project, err := a.readWorkspace(path)
		a.postFileResult(func() {
			a.busy = false
			switch {
			case err != nil:
				a.portal.alert = &workspaceAlert{"前回の作業フォルダを開けませんでした。" + storageErrorMessage(err), path}
			case project.LibraryRoot == "":
				a.portal.alert = nil
				a.openWorkspace(path)
			default:
				a.enterProject(project, a.state.LastFilePath, false)
			}
		})
	}()
}

func (a *application) openFromPortal(path string) {
	if a.portal != nil {
		a.portal.alert = nil
	}
	if path != "" {
		a.openWorkspace(path)
		return
	}
	a.pickFolder("フォルダを開く", "", a.openWorkspace)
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
}

type portalPalette struct {
	page, band, card, cardHover, border, strong, soft, warning ui.Color
}

func portalColors(c *ui.Context) portalPalette {
	if c.Theme().Dark {
		return portalPalette{ui.Hex("#1b2024"), ui.Hex("#1f2529"), ui.Hex("#22292e"), ui.Hex("#2b3237"),
			ui.Hex("#394248"), ui.Hex("#566168"), ui.Hex("#2f383e"), ui.Hex("#d8a13a")}
	}
	return portalPalette{ui.Hex("#f3f5f8"), ui.Hex("#ffffff"), ui.Hex("#ffffff"), ui.Hex("#edf0f4"),
		ui.Hex("#dce1e8"), ui.Hex("#bcc5d1"), ui.Hex("#e4e9f0"), ui.Hex("#d8a13a")}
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

func (a *application) portalView(c *ui.Context) {
	t, p := c.Theme(), portalColors(c)
	width, height := c.Size()
	narrow := width < portalNarrowWidth
	title := c.TitleBar()
	root := ui.Column(c.Key("startup portal")).Fill().Background(p.page).Label("Then 起動ポータル")
	if font := a.startPageFont(); font != "" {
		root.Font(font)
	}
	root.Children(func() {
		ui.Row(c).Height(portalHeaderHeight).Shrink(0).Padding(0, title.Right+16, 0, title.Left+16).Gap(12).
			Background(p.band).BorderColor(p.border).BorderWidth(0, 0, 1, 0).AlignItems(ui.Center).DragWindow().Children(func() {
			ui.Box(c).Size(24, 24).AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleNone).Children(func() { panelIcon(c, "menu", 17, t.TextMuted) })
			// Then Serif has tall ascent (1100/1000) and "Then" has no descenders;
			// nudge the wordmark down so its ink sits vertically centered in the 44 DIP header bar.
			ui.Text(c, "Then").Font(brand.WordmarkFont).FontSize(24).FontWeight(400).Italic().LineHeight(1).Margin(6, 0, 0, 0).Role(ui.RoleNone)
		})
		if narrow {
			main := ui.Scroll(c.Key("portal main")).Grow(1).MinHeight(0).FillWidth()
			main.Children(func() {
				ui.Column(c).FillWidth().Padding(30, 24).Gap(34).Children(func() {
					a.portalIntro(c, p, 0, 0)
					a.portalRecent(c, p, false)
				})
			})
		} else {
			// Keep the left brand/action column fixed while the right recent list scrolls independently.
			bodyHeight := max(0, height-portalHeaderHeight-portalFooterHeight)
			ui.Column(c.Key("portal main")).Grow(1).MinHeight(0).FillWidth().AlignItems(ui.Center).Clip().Children(func() {
				ui.Row(c).Fill().MaxWidth(1040).Padding(0, 52).Gap(48).AlignItems(ui.Stretch).Children(func() {
					inner := min(width, 1040) - 104 - 48
					a.portalIntro(c, p, max(250, inner*.85/2.1), bodyHeight)
					a.portalRecent(c, p, true)
				})
			})
		}
		a.portalFooter(c, p, narrow)
	})
}

func (a *application) portalIntro(c *ui.Context, p portalPalette, width, bodyHeight float32) {
	t := c.Theme()
	intro := ui.Column(c).Gap(20).Shrink(0)
	if width > 0 {
		topPad := float32(48)
		bottomPad := float32(42)
		if bodyHeight > 0 && bodyHeight < 520 {
			pad := max(float32(16), (bodyHeight-380)/2)
			topPad = min(topPad, pad)
			bottomPad = min(bottomPad, pad)
		}
		intro.Width(width).FillHeight().Padding(topPad, 0, bottomPad).Justify(ui.Center)
	} else {
		intro.FillWidth()
	}
	intro.Children(func() {
		ui.Image(c, brand.LogoSVG()).Size(58, 58).Role(ui.RoleNone)
		ui.Text(c, "執筆するライブラリか作品を選んでください。").FontSize(23).FontWeight(600).LineHeight(1.55).MaxWidth(330).Role(ui.RoleHeading)
		if alert := a.portal.alert; alert != nil {
			ui.Column(c).Gap(4).Padding(10, 12).Background(p.soft).BorderColor(t.Warning).BorderWidth(0, 0, 0, 3).Role(ui.RoleAlert).
				Label(alert.message + "\n" + alert.path).Children(func() {
				ui.Text(c, alert.message).FontSize(12).FontWeight(600)
				ui.Text(c, alert.path).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(alert.path).MinWidth(0)
			})
		}
		ui.Column(c).Gap(8).FillWidth().Children(func() {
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
			primary := portalAction(c, p, "pen", label, a.state.LastWorkspacePath == "" || a.busy, true).MinHeight(64)
			primary.Children(func() {
				ink := ui.Hex("#ffffff")
				if t.Dark {
					ink = ui.Hex("#172033")
				}
				panelIcon(c, "pen", 17, ink)
				ui.Column(c).Gap(2).Children(func() {
					ui.Text(c, "前回の執筆を続ける").FontSize(14).FontWeight(700).TextColor(ink)
					if last != "" {
						ui.Text(c, last).FontSize(12).TextColor(ink.Alpha(.78))
					}
				})
			})
			if primary.Clicked() {
				a.continueFromPortal()
			}
			for _, item := range []struct{ icon, label string }{{"file-plus", "新しい原稿を始める"}, {"folder", "フォルダを開く"}} {
				button := portalAction(c, p, item.icon, item.label, a.busy, false)
				button.Children(func() {
					panelIcon(c, item.icon, 17, t.Text)
					ui.Text(c, item.label).FontSize(14)
				})
				if button.Clicked() {
					if item.icon == "folder" {
						a.openFromPortal("")
					} else {
						a.newDocumentFromPortal()
					}
				}
			}
			migrate := portalAction(c, p, "swap", "Tauri 版から引き継ぐ…", a.busy, false)
			migrate.Children(func() {
				panelIcon(c, "swap", 17, t.TextMuted)
				ui.Text(c, "Tauri 版から引き継ぐ…").FontSize(13).TextColor(t.TextMuted)
			})
			if migrate.Clicked() {
				a.openTauriMigration(false)
			}
		})
	})
}

func portalAction(c *ui.Context, p portalPalette, icon, label string, disabled, primary bool) ui.Element {
	t := c.Theme()
	button := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).FillWidth().MinHeight(42).Padding(9, 12).Gap(10).
		AlignItems(ui.Center).Justify(ui.Start).Radius(6).Border(1, p.border).Background(p.card).Disabled(disabled)
	switch {
	case primary:
		button.Background(t.Accent).Border(1, t.Accent)
	case button.Hovered() && !disabled:
		button.Background(p.cardHover).Border(1, p.strong)
	}
	if disabled {
		button.Opacity(.45)
	}
	return button
}

func (a *application) portalRecent(c *ui.Context, p portalPalette, fill bool) {
	t := c.Theme()
	recent := a.sortedRecent()
	column := ui.Column(c).Gap(16).MinWidth(0).Justify(ui.Start)
	if fill {
		column.Grow(1).FillHeight().MinHeight(0).Padding(48, 0, 0)
	} else {
		column.FillWidth()
	}
	renderItems := func() {
		now := a.now()
		for _, r := range recent {
			kind := "取り込みが必要"
			if r.Library != nil {
				kind = r.Library.Name
				if r.Library.Role == "root" {
					kind = "ライブラリ"
				}
			}
			when := formatLastOpened(time.UnixMilli(r.LastOpenedAt), now)
			last := samePath(r.Path, a.state.LastWorkspacePath)
			label := r.Name
			if last {
				label += " 前回"
			}
			item := ui.ButtonBase(c.Key("recent "+r.Path)).Role(ui.RoleButton).Label(label+" "+kind+" "+r.Path+" "+when).
				FillWidth().Padding(11, 12).Gap(12).AlignItems(ui.Center).Radius(6).Border(1, p.border).Background(p.card).
				Disabled(a.busy).Tooltip(r.Path)
			if item.Hovered() {
				item.Background(p.cardHover).Border(1, p.strong)
			}
			item.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, r.Name).FontSize(15).FontWeight(700).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
						ui.Box(c).Grow(1)
						if last {
							ui.Text(c, "前回").FontSize(10).Padding(2, 6).Radius(999).Background(p.soft).TextColor(t.TextMuted)
						}
						badge := ui.Text(c, kind).FontSize(10).Padding(1, 6).Radius(4).Border(1, p.strong).TextColor(t.TextMuted).Shrink(0)
						if r.Library == nil {
							badge.Border(1, p.warning).TextColor(p.warning)
						}
					})
					ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, r.Path).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).Grow(1)
						ui.Text(c, when).FontSize(11).TextColor(t.TextMuted).Shrink(0)
					})
				})
				panelIcon(c, "arrow", 17, t.Text)
			})
			if item.Clicked() {
				a.openFromPortal(r.Path)
			}
		}
	}
	column.Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.End).Shrink(0).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, "最近のライブラリ・プロジェクト").FontSize(17).FontWeight(600).Role(ui.RoleHeading)
				ui.Text(c, "選択すると、そのまま執筆画面へ移動します").FontSize(12).TextColor(t.TextMuted).Margin(5, 0, 0)
			})
			if len(recent) > 0 {
				clear := ui.ButtonBase(c).Role(ui.RoleButton).Label("履歴を消去").Padding(6, 9).Radius(6).Border(1, p.border).
					Background(p.card).Disabled(a.busy).Children(func() { ui.Text(c, "履歴を消去").FontSize(12).TextColor(t.TextMuted) })
				if clear.Clicked() {
					a.clearHistory()
				}
			}
		})
		if len(recent) == 0 {
			ui.Text(c, "最近開いたライブラリや作品はありません。").FontSize(12).TextColor(t.TextMuted).Padding(18, 0)
			return
		}
		if fill {
			ui.Scroll(c.Key("portal recent scroll")).Grow(1).MinHeight(0).FillWidth().Margin(0, -12, 0, 0).ScrollbarAxes(false, true).Children(func() {
				ui.Column(c).FillWidth().Gap(16).Padding(0, 12, 42, 0).Children(renderItems)
			})
			return
		}
		renderItems()
	})
}

func (a *application) portalFooter(c *ui.Context, p portalPalette, narrow bool) {
	t := c.Theme()
	footer := ui.Column(c).Shrink(0).Padding(0, 16).Background(p.band).BorderColor(p.border).BorderWidth(1, 0, 0, 0).Justify(ui.Center)
	if narrow {
		footer.Padding(10, 16).Gap(12)
	} else {
		footer.Height(portalFooterHeight)
	}
	settingsButton := func() {
		for _, item := range []struct{ icon, label string }{{"settings", "設定"}, {"", "ヘルプ"}} {
			button := ui.ButtonBase(c).Role(ui.RoleButton).Label(item.label).Padding(6, 9).Gap(7).AlignItems(ui.Center).
				Radius(6).Border(1, p.border).Background(p.card).MinHeight(36.8)
			if button.Hovered() {
				button.Background(p.cardHover).Border(1, p.strong)
			}
			button.Children(func() {
				if item.icon != "" {
					panelIcon(c, item.icon, 17, t.Text)
				}
				ui.Text(c, item.label).FontSize(16)
			})
			if button.Clicked() {
				if item.icon != "" {
					a.leavePortal()
					a.openSettings()
				} else {
					a.helpOpen = true
				}
			}
			ui.Box(c).Grow(1)
		}
	}
	skip := func() {
		before := a.state.SkipStartupPortal
		ui.Checkbox(c, &a.state.SkipStartupPortal, "次回から前回のライブラリ・作品を直接開く").FontSize(12)
		if a.state.SkipStartupPortal != before {
			a.saveState()
		}
	}
	footer.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			settingsButton()
			if !narrow {
				skip()
				ui.Box(c).Grow(1)
			}
			ui.Text(c, appDisplayVersion()).FontSize(11).TextColor(t.TextMuted)
		})
		if narrow {
			skip()
		}
	})
}

func (a *application) setupView(c *ui.Context) {
	s := a.setup
	t, p := c.Theme(), portalColors(c)
	width, height := c.Size()
	edit := s.phase == "edit"
	ui.Column(c.Key("library setup")).Fill().Background(p.page).Label("ライブラリの準備").Children(func() {
		title := c.TitleBar()
		ui.Box(c).Absolute().Top(0).Left(title.Left).Right(title.Right).Height(36).DragWindow().ZIndex(1)
		ui.Scroll(c.Key("setup scroll")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			// As Tauri's grid, the panel is centred inside padding 48 16 24.
			ui.Column(c).FillWidth().MinHeight(height).Padding(48, 16, 24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Column(c).Width(min(640, width-32)).Gap(22).Children(func() {
					ui.Column(c).Gap(8).Children(func() {
						ui.Text(c, "はじめに").FontSize(12).FontWeight(700).TextColor(t.Accent)
						ui.Text(c, "ライブラリを準備します").FontSize(26).FontWeight(650).Role(ui.RoleHeading)
						ui.Text(c, "作品はライブラリの中で管理します。最初に一度だけ、ライブラリを作る場所を決めてください。 これまでの作品は、ライブラリの中へコピーして取り込みます。").
							FontSize(14).LineHeight(1.8).TextColor(t.TextMuted)
					})
					ui.Column(c).Gap(14).Children(func() {
						ui.Column(c).Gap(6).Children(func() {
							ui.Text(c, "ライブラリ名").FontSize(12).TextColor(t.TextMuted).Role(ui.RoleNone)
							ui.TextInput(c, &s.name).Label("ライブラリ名").Height(34).FontSize(14).Disabled(!edit)
						})
						ui.Column(c).Gap(6).Children(func() {
							ui.Text(c, "作成する場所").FontSize(12).TextColor(t.TextMuted)
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								path := cmpOr(s.parent, "…")
								ui.Text(c, path).FontSize(13).SingleLine().Ellipsis("…").Tooltip(path).Grow(1).MinWidth(0).
									Padding(8, 10).Radius(6).Border(1, p.border).Label("作成する場所 " + path)
								if setupButton(c, p, "変更…", !edit || a.busy, false).Clicked() {
									a.pickFolder("ライブラリを作る場所を選ぶ", s.parent, func(path string) { s.parent = path })
								}
							})
							if preview := s.preview(); preview != "" {
								ui.Text(c, "新しいフォルダ "+preview+" を作ります。").FontSize(12).TextColor(t.TextMuted)
							}
						})
					})
					ui.Column(c).Gap(8).Children(func() {
						ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
							ui.Text(c, "取り込む作品").FontSize(12).FontWeight(600)
							ui.Text(c, "元のフォルダは変更しません").FontSize(12).TextColor(t.TextMuted)
						})
						if len(s.rows) == 0 {
							ui.Text(c, "取り込む作品はありません。空のライブラリから始めることもできます。").FontSize(12).TextColor(t.TextMuted)
						}
						ui.Column(c).Radius(6).Border(1, p.border).Clip().Children(func() {
							for i := range s.rows {
								a.setupRowView(c, p, i, edit)
							}
						})
						if edit && setupButton(c, p, "＋ ほかの作品フォルダを追加…", a.busy, false).AlignSelf(ui.Start).Clicked() {
							a.addSetupCandidate()
						}
					})
					if s.err != "" {
						ui.Text(c, s.err).FontSize(13).LineHeight(1.6).TextColor(t.Danger).Role(ui.RoleAlert)
					}
					failed := slices.IndexFunc(s.rows, func(r setupRow) bool { return r.state == "failed" }) >= 0
					if s.phase == "finished" && failed {
						count := 0
						for _, r := range s.rows {
							if r.state == "failed" {
								count++
							}
						}
						ui.Text(c, fmt.Sprintf(setupFailedRowsTemplate, count)).FontSize(13).LineHeight(1.6).TextColor(t.Danger).Role(ui.RoleAlert)
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Justify(ui.End).Children(func() {
						switch s.phase {
						case "edit":
							link := ui.ButtonBase(c).Role(ui.RoleButton).Label("作成済みのライブラリを開く…").MinHeight(32).Padding(0, 12).
								Radius(6).Disabled(a.busy).Children(func() { ui.Text(c, "作成済みのライブラリを開く…").FontSize(13).TextColor(t.TextMuted) })
							if link.Clicked() {
								a.openExistingLibraryFromSetup()
							}
							migLink := ui.ButtonBase(c).Role(ui.RoleButton).Label("Tauri 版から引き継ぐ…").MinHeight(32).Padding(0, 12).
								Radius(6).Disabled(a.busy).Children(func() { ui.Text(c, "Tauri 版から引き継ぐ…").FontSize(13).TextColor(t.TextMuted) })
							if migLink.Clicked() {
								a.openTauriMigration(false)
							}
							ui.Box(c).Grow(1)
							if setupButton(c, p, "あとで", a.busy, false).Clicked() {
								a.closeSetup()
							}
							label := "ライブラリを作成"
							if n := len(s.selected()); n > 0 {
								label = fmt.Sprintf("作成して%d件を取り込む", n)
							}
							if setupButton(c, p, label, a.busy, true).Clicked() {
								a.runSetup()
							}
						case "running":
							ui.Text(c, "作成しています…").FontSize(13).TextColor(t.TextMuted)
						case "finished":
							if setupButton(c, p, "ライブラリを開く", false, true).Clicked() {
								a.openLibraryFromSetup(s.libraryPath)
							}
						}
					})
				})
			})
		})
	})
}

func (a *application) setupRowView(c *ui.Context, p portalPalette, i int, edit bool) {
	t := c.Theme()
	row := &a.setup.rows[i]
	status := map[string]string{"waiting": "待機中", "running": "コピーして検証中…", "done": "完了", "failed": "失敗"}[row.state]
	if row.state == "done" && row.warnings > 0 {
		status = fmt.Sprintf("完了（注意 %d件）", row.warnings)
	}
	line := ui.Column(c.Key("setup row "+row.path)).Padding(8, 10).Gap(4)
	if i > 0 {
		line.BorderColor(p.border).BorderWidth(1, 0, 0, 0)
	}
	line.Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			// The whole label toggles the row, as Tauri's <label> does.
			ui.CheckboxBase(c, &row.selected).Label(row.name + " " + row.path).Disabled(!edit || a.busy).
				Gap(10).AlignItems(ui.Center).Justify(ui.Start).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				checked := row.selected
				ui.Box(c).Size(13, 13).Shrink(0).Radius(3).Border(1, p.strong).Draw(func(painter *ui.Painter, r ui.Rect) {
					if !checked {
						return
					}
					painter.Fill(r, t.Accent, 3)
					var mark ui.Path
					mark.MoveTo(r.X+3, r.Y+6.5).LineTo(r.X+5.5, r.Y+9).LineTo(r.X+10, r.Y+3.5)
					painter.StrokePath(&mark, 1.6, p.page)
				})
				ui.Text(c, cmpOr(row.name, filepath.Base(row.path))).FontSize(13).Shrink(0)
				ui.Text(c, row.path).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Tooltip(row.path).Shrink(1).MinWidth(0)
			})
			if status != "" {
				ink := t.TextMuted
				switch row.state {
				case "running":
					ink = t.Accent
				case "done":
					ink = t.Success
				case "failed":
					ink = t.Danger
				}
				ui.Text(c, status).FontSize(12).TextColor(ink).Shrink(0)
			}
		})
		if row.state == "failed" {
			ui.Text(c, row.err).FontSize(12).TextColor(t.Danger).Role(ui.RoleAlert)
		}
	})
}

func setupButton(c *ui.Context, p portalPalette, label string, disabled, primary bool) ui.Element {
	t := c.Theme()
	button := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).MinHeight(32).Padding(0, 12).Radius(6).
		Border(1, p.strong).AlignItems(ui.Center).Disabled(disabled)
	ink := t.Text
	if primary {
		button.Background(t.Accent).Border(1, t.Accent)
		ink = p.page
	} else if button.Hovered() && !disabled {
		button.Background(p.cardHover)
	}
	if disabled {
		button.Opacity(.5)
	}
	return button.Children(func() {
		text := ui.Text(c, label).FontSize(13).TextColor(ink).Role(ui.RoleNone)
		if primary {
			text.FontWeight(600)
		}
	})
}

// libraryDialogs draws the import choice, its result, help and the toast over
// both the portal and the editor.
func (a *application) libraryDialogs(c *ui.Context) {
	t, p := c.Theme(), portalColors(c)
	width, height := c.Size()
	dialog := func(key, title string, open *bool, onClose func(), body func()) {
		ui.DialogBase(c.Key(key), open, func(backdrop, panel ui.Element) {
			backdrop.Background(ui.Hex("#000000").Alpha(.32))
			panel.Label(title).Width(440).MaxWidth(max(0, width-32)).MaxHeight(max(0, height-32)).
				Background(p.band).Border(1, t.Border).Radius(10).Clip().Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.32))
			ui.Row(c).Padding(10, 14, 10, 14).AlignItems(ui.Center).Background(p.page).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
				ui.Text(c, title).Grow(1).FontSize(15).FontWeight(650).Role(ui.RoleHeading)
				panelButton(c, title+"を閉じる", 28, 28, false).Radius(6).OnClick(onClose).
					Children(func() { panelIcon(c, "close", 14, t.TextMuted) })
			})
			ui.Scroll(c).MinHeight(0).Shrink(1).Children(func() {
				ui.Column(c).Padding(14).Gap(10).Children(body)
			})
		})
	}
	if a.choice.open {
		choice := a.choice
		dialog("import choice", importChoiceTitle, &a.choice.open, func() { a.choice.open = false }, func() {
			ui.Text(c, "「"+choice.source.Name+"」はライブラリに入っていません。作品はライブラリの中で開きます。").FontSize(14).LineHeight(1.6)
			ui.Text(c, "取り込みでは元のフォルダには書き込まず、ライブラリ内へコピーしてから検証します。").FontSize(12).LineHeight(1.6).TextColor(t.TextMuted)
			for _, option := range []struct{ id, label, description string }{
				{"known", "「" + choice.known.Name + "」に取り込む", choice.known.Path},
				{"other", "別のライブラリに取り込む…", "ライブラリのフォルダを選びます。"},
				{"setup", "新しいライブラリを作って取り込む…", "ライブラリの準備画面を開きます。"},
			} {
				button := ui.ButtonBase(c).Role(ui.RoleButton).Label(option.label).Description(option.description).FillWidth().
					Padding(10, 12).Radius(6).Border(1, p.strong).Background(p.card).Justify(ui.Start)
				if button.Hovered() {
					button.Background(p.cardHover)
				}
				button.Children(func() {
					ui.Column(c).Gap(4).Grow(1).MinWidth(0).Children(func() {
						ui.Text(c, option.label).FontSize(14).FontWeight(600).Role(ui.RoleNone)
						ui.Text(c, option.description).FontSize(12).TextColor(t.TextMuted).Role(ui.RoleNone)
					})
				})
				if button.Clicked() {
					a.chooseImport(option.id)
				}
			}
			ui.Row(c).Justify(ui.End).Children(func() {
				if setupButton(c, p, "キャンセル", false, false).AutoFocus().Clicked() {
					a.choice.open = false
				}
			})
		})
	}
	if r := &a.importResult; r.open {
		dialog("import result", r.title, &r.open, func() { a.finishImportResult(false) }, func() {
			ui.Text(c, r.message).FontSize(14).LineHeight(1.6).Role(ui.RoleAlert)
			ui.Text(c, r.detail).FontSize(12).LineHeight(1.6).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if r.failed {
					if setupButton(c, p, "キャンセル", false, false).Clicked() {
						a.finishImportResult(false)
					}
					if setupButton(c, p, "閉じる", false, true).AutoFocus().Clicked() {
						a.finishImportResult(false)
					}
					return
				}
				if setupButton(c, p, "元のフォルダを表示", false, false).Clicked() {
					a.finishImportResult(true)
				}
				if setupButton(c, p, "作品を開く", false, true).AutoFocus().Clicked() {
					a.finishImportResult(false)
				}
			})
		})
		if !r.open && (r.project != "" || r.failed) {
			// Closed with Escape or the backdrop.
			a.importResult.open = true
			a.finishImportResult(false)
		}
	}
	if a.toast != "" {
		ui.Row(c.Key("toast")).Absolute().Bottom(42).Left(0).Right(0).Justify(ui.Center).PassThrough().Children(func() {
			ui.Row(c).Gap(8).Padding(8, 8, 8, 14).Radius(8).Background(p.band).Border(1, t.Border).AlignItems(ui.Center).
				Shadow(0, 4, 14, 0, ui.Hex("#000000").Alpha(.18)).Role(ui.RoleStatus).Label(a.toast).Children(func() {
				ui.Text(c, a.toast).FontSize(13)
				if action := a.toastAction; action != nil {
					ui.ButtonBase(c).Label(action.label).Height(24).Padding(0, 8).Radius(4).Border(1, t.Border).Children(func() {
						ui.Text(c, action.label).FontSize(12).FontWeight(650).Role(ui.RoleNone)
					}).OnClick(func() {
						a.toast, a.toastAction = "", nil
						action.run()
					})
				}
				panelButton(c, "通知を閉じる", 22, 22, false).Radius(4).OnClick(func() { a.toast, a.toastAction = "", nil }).
					Children(func() { panelIcon(c, "close", 12, t.TextMuted) })
			})
		})
	}
}
