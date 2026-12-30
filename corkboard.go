package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/notation"
	"thennative/internal/properties"
)

// Corkboard (Tauri's Corkboard.tsx / corkboard.css / synopsisWriter.ts, BINDER 1-5 & 3.5 & 3.9):
// lays out the manuscripts directly inside one manuscript folder as index cards,
// in the folder's binder order. Each card shows the file name, its progress mark,
// its front-matter synopsis (edited inline), and its character count. Dragging a
// card reorders the files in the folder's order.

const corkboardDoubleClick = 450 * time.Millisecond

type corkboardState struct {
	headingPath        string
	open               bool
	folder             string
	selected           string
	editing            string
	draft              string
	focusEdit          bool
	editFocused        bool
	editBase           *corkboardDiskSource
	sources            map[string]*corkboardDiskSource
	lastClickPath      string
	lastClickAt        time.Time
	sectionSynopses    sectionSynopsisCache
	selectedSection    *corkSectionEditTarget
	sectionSynEdit     *corkSectionEditTarget
	sectionSynDraft    string
	sectionSynFocus    bool
	sectionTitleEdit   *corkSectionEditTarget
	sectionTitleDraft  string
	sectionTitleFocus  bool
	sectionPreviewBody bool
	sectionEdit        *corkSectionEditor
}

type corkboardDiskSource struct {
	path    string
	modTime time.Time
	size    int64
	body    string
	file    document.File
	kind    properties.SynopsisKind
	text    string
	ok      bool
}

type corkboardCardInfo struct {
	kind properties.SynopsisKind
	text string
	disk *corkboardDiskSource // nil when read from an open tab
}

type corkboardDrag struct {
	folder string
	path   string
}

var corkboardLineBreaks = strings.NewReplacer("\r\n", "", "\n", "")

// manuscriptFolderOf returns path when it is the open project root or a
// manuscript folder inside the project (never a material folder or file).
func (a *application) manuscriptFolderOf(path string) string {
	if a.project == nil || path == "" {
		return ""
	}
	if samePath(path, a.project.Path) {
		return a.project.Path
	}
	var find func([]document.ProjectEntry) string
	find = func(entries []document.ProjectEntry) string {
		for _, entry := range entries {
			if !entry.Folder {
				continue
			}
			if samePath(entry.Path, path) {
				return entry.Path
			}
			if found := find(entry.Children); found != "" {
				return found
			}
		}
		return ""
	}
	return find(a.project.Entries)
}

func (a *application) openCorkboard() {
	if a.project == nil {
		return
	}
	folder := a.manuscriptFolderOf(a.focusedFolder)
	if folder == "" && a.active != nil && a.active.file.Path != "" {
		folder = a.manuscriptFolderOf(filepath.Dir(a.active.file.Path))
	}
	if folder == "" {
		folder = a.project.Path
	}
	a.checkpoints.studio = nil
	a.closeExportStudio()
	a.closeContinuousMode()
	a.home.canvas = false
	a.corkboard.open = true
	if a.corkboard.headingPath != "" && a.active != nil && a.active.file.Path != "" {
		if parent := a.manuscriptFolderOf(filepath.Dir(a.active.file.Path)); parent != "" {
			folder = parent
			a.corkboard.headingPath = a.active.file.Path
		}
	}
	a.closeSectionEdit()
	a.commitSectionSynopsisEdit()
	a.commitSectionTitleEdit()
	a.corkboard.folder = folder
	a.corkboard.selected = ""
	a.corkboard.editing = ""
	a.corkboard.draft = ""
	a.corkboard.focusEdit = false
	a.corkboard.editFocused = false
	a.corkboard.editBase = nil
	a.corkboard.selectedSection = nil
	a.corkboard.lastClickPath = ""
	a.corkboard.lastClickAt = time.Time{}
	a.bumpApp()
}

func (a *application) currentCorkboardFolder() string {
	if a.project == nil {
		return ""
	}
	if folder := a.manuscriptFolderOf(a.corkboard.folder); folder != "" {
		return folder
	}
	return a.project.Path
}

func (a *application) corkboardFolderName(folder string) string {
	if a.project == nil {
		return ""
	}
	if samePath(folder, a.project.Path) {
		return a.scopeName()
	}
	var find func([]document.ProjectEntry) string
	find = func(entries []document.ProjectEntry) string {
		for _, entry := range entries {
			if !entry.Folder {
				continue
			}
			if samePath(entry.Path, folder) {
				return entry.Name
			}
			if found := find(entry.Children); found != "" {
				return found
			}
		}
		return ""
	}
	if name := find(a.project.Entries); name != "" {
		return name
	}
	return filepath.Base(folder)
}

// corkboardFiles returns the direct manuscript files of folder in binder order.
// Folders and materials are excluded (BINDER 3.5, 1-4).
func (a *application) corkboardFiles(folder string) []document.ProjectEntry {
	if a.project == nil || folder == "" {
		return nil
	}
	var children []document.ProjectEntry
	if samePath(folder, a.project.Path) {
		children = a.project.Entries
	} else {
		var find func([]document.ProjectEntry) ([]document.ProjectEntry, bool)
		find = func(entries []document.ProjectEntry) ([]document.ProjectEntry, bool) {
			for _, entry := range entries {
				if !entry.Folder {
					continue
				}
				if samePath(entry.Path, folder) {
					return entry.Children, true
				}
				if sub, ok := find(entry.Children); ok {
					return sub, true
				}
			}
			return nil, false
		}
		children, _ = find(a.project.Entries)
	}
	files := make([]document.ProjectEntry, 0, len(children))
	for _, entry := range children {
		if entry.Folder || a.project.FileRole(entry.Path) == "material" {
			continue
		}
		files = append(files, entry)
	}
	return files
}

// handleCorkboardFolderClick implements App.tsx's handleCorkboardFolderClick:
// while the corkboard is shown, clicking another manuscript folder in the binder
// switches the corkboard to it (and expands it if collapsed). Clicking the folder
// already shown, or a material folder, falls through to the normal toggle.
func (a *application) handleCorkboardFolderClick(path string) bool {
	if !a.corkboard.open {
		return false
	}
	folder := a.manuscriptFolderOf(path)
	current := a.currentCorkboardFolder()
	if folder == "" || (a.corkboard.headingPath == "" && current != "" && samePath(folder, current)) {
		return false
	}
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.focusedFolder = folder
	a.corkboard.headingPath = ""
	a.corkboard.folder = folder
	a.corkboard.selected = ""
	a.corkboard.selectedSection = nil
	a.corkboard.lastClickPath = ""
	a.corkboard.lastClickAt = time.Time{}
	if a.collapsedFolders[folder] {
		delete(a.collapsedFolders, folder)
	}
	a.bumpScreen()
	a.bumpPanels()
	return true
}

func (a *application) openFromCorkboard(path string) {
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.corkboard.open = false
	a.bumpApp()
	a.openPath(path, func(tab *manuscriptTab) {
		if tab != nil {
			tab.editor.Focus()
		}
		a.bumpApp()
	})
}

func (a *application) corkboardCardSource(path string) corkboardCardInfo {
	if tab := a.openTabForPath(path); tab != nil {
		metadata, _ := tab.file.Metadata()
		kind, text := properties.Synopsis(metadata)
		return corkboardCardInfo{kind: kind, text: text}
	}
	disk := a.corkboardDiskRead(path, false)
	if !disk.ok {
		return corkboardCardInfo{kind: properties.SynopsisError}
	}
	return corkboardCardInfo{kind: disk.kind, text: disk.text, disk: disk}
}

func (a *application) corkboardDiskRead(path string, force bool) *corkboardDiskSource {
	cb := &a.corkboard
	if cb.sources == nil {
		cb.sources = make(map[string]*corkboardDiskSource)
	}
	key := projectSearchPath(path)
	info, statErr := os.Stat(path)
	if !force && statErr == nil {
		if cached := cb.sources[key]; cached != nil && cached.ok && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) {
			return cached
		}
	}
	body, file, err := document.Read(path)
	if err != nil {
		src := &corkboardDiskSource{path: path, kind: properties.SynopsisError}
		cb.sources[key] = src
		return src
	}
	metadata, _ := file.Metadata()
	kind, text := properties.Synopsis(metadata)
	src := &corkboardDiskSource{
		path: path,
		body: body,
		file: file,
		kind: kind,
		text: text,
		ok:   true,
	}
	if statErr == nil {
		src.modTime = info.ModTime()
		src.size = info.Size()
	} else if st, err := os.Stat(path); err == nil {
		src.modTime = st.ModTime()
		src.size = st.Size()
	}
	cb.sources[key] = src
	return src
}

func (a *application) corkboardCharCountOf(path string, disk *corkboardDiskSource) (int, bool) {
	s := a.settings
	if tab := a.openTabForPath(path); tab != nil {
		return tab.characters(s.countWhitespace, s.countCode), true
	}
	if disk != nil && disk.ok {
		return notation.CountCharacters(disk.body, s.countWhitespace, s.countCode), true
	}
	return 0, false
}

func (a *application) corkboardFileProgress(path string) treeProgress {
	if a.project == nil {
		return treeTodo
	}
	rel, err := filepath.Rel(a.project.Path, path)
	if err != nil {
		return treeTodo
	}
	return treeStatus(a.fileProgress(strings.ToLower(filepath.ToSlash(rel))))
}

func (a *application) startCorkboardEdit(path, initial string, base *corkboardDiskSource) {
	cb := &a.corkboard
	if cb.editing != "" && !samePath(cb.editing, path) {
		a.commitCorkboardEdit()
	}
	cb.selected = path
	cb.editing = path
	cb.draft = initial
	cb.focusEdit = true
	cb.editFocused = false
	cb.editBase = base
	a.bumpScreen()
}

func (a *application) cancelCorkboardEdit() {
	cb := &a.corkboard
	cb.editing = ""
	cb.draft = ""
	cb.focusEdit = false
	cb.editFocused = false
	cb.editBase = nil
	a.bumpScreen()
}

func (a *application) commitCorkboardEdit() {
	a.commitSectionSynopsisEdit()
	a.commitSectionTitleEdit()
	a.flushSectionEdit(true)
	cb := &a.corkboard
	if cb.editing == "" {
		return
	}
	path := cb.editing
	text := corkboardLineBreaks.Replace(cb.draft)
	base := cb.editBase
	cb.editing = ""
	cb.draft = ""
	cb.focusEdit = false
	cb.editFocused = false
	cb.editBase = nil
	a.saveCorkboardSynopsis(path, text, base)
	a.bumpScreen()
}

// saveCorkboardSynopsis implements synopsisWriter.ts (saveSynopsis / overwriteSynopsis)
// and App.tsx's saveSynopsisFromCorkboard.
func (a *application) saveCorkboardSynopsis(path, text string, base *corkboardDiskSource) {
	value := corkboardLineBreaks.Replace(text)
	if tab := a.openTabForPath(path); tab != nil {
		metadata, _ := tab.file.Metadata()
		kind, current := properties.Synopsis(metadata)
		if kind == properties.SynopsisText && current == value {
			return
		}
		if kind == properties.SynopsisNone && value == "" {
			return
		}
		nextMeta, err := properties.WriteSynopsis(metadata, value)
		a.writeMetadata(tab, nextMeta, err)
		return
	}

	source := base
	if source == nil || !source.ok {
		source = a.corkboardDiskRead(path, true)
		if !source.ok {
			a.showToast("ファイルを読み込めませんでした")
			return
		}
	}
	metadata, _ := source.file.Metadata()
	kind, current := properties.Synopsis(metadata)
	if (kind == properties.SynopsisText && current == value) || (kind == properties.SynopsisNone && value == "") {
		return
	}
	nextMeta, err := properties.WriteSynopsis(metadata, value)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		return
	}
	updated := source.file.WithMetadata(source.body, nextMeta)
	if updated.Contents(source.body) == source.file.Contents(source.body) {
		return
	}
	if _, err := updated.SaveBody(path, source.body); err != nil {
		if errors.Is(err, document.ErrFileChanged) && !errors.Is(err, document.ErrFileMissing) {
			currentBody, currentFile, readErr := document.Read(path)
			if readErr != nil {
				a.status = readErr.Error()
				a.showToast(readErr.Error())
				a.corkboardDiskRead(path, true)
				return
			}
			a.prompt = choicePrompt{
				open:         true,
				kind:         "choice",
				title:        "ほかのアプリでファイルが変更されました",
				message:      "「" + filepath.Base(path) + "」",
				detail:       path,
				primaryLabel: "ファイルの内容を読み込む",
				secondLabel:  "この概要で上書きする",
				confirm: func() {
					a.corkboardDiskRead(path, true)
					a.bumpScreen()
				},
				secondary: func() {
					a.overwriteCorkboardSynopsis(path, value, currentBody, currentFile)
					a.bumpScreen()
				},
			}
			a.bumpModals()
			return
		}
		a.status = err.Error()
		a.showToast(err.Error())
		a.corkboardDiskRead(path, true)
		a.bumpStatus()
		a.bumpScreen()
		return
	}
	a.corkboardDiskRead(path, true)
	a.invalidateTreeData()
	a.bumpPanels()
	a.bumpScreen()
}

func (a *application) overwriteCorkboardSynopsis(path, value, currentBody string, currentFile document.File) {
	metadata, _ := currentFile.Metadata()
	nextMeta, err := properties.WriteSynopsis(metadata, value)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		a.corkboardDiskRead(path, true)
		a.bumpStatus()
		return
	}
	updated := currentFile.WithMetadata(currentBody, nextMeta)
	if updated.Contents(currentBody) == currentFile.Contents(currentBody) {
		a.corkboardDiskRead(path, true)
		return
	}
	if _, err := updated.SaveBody(path, currentBody); err != nil {
		if errors.Is(err, document.ErrFileChanged) && !errors.Is(err, document.ErrFileMissing) {
			a.showToast("ほかのアプリでまた変更されたため、概要を書き込みませんでした")
			a.corkboardDiskRead(path, true)
			a.bumpStatus()
			return
		}
		a.status = err.Error()
		a.showToast(err.Error())
		a.corkboardDiskRead(path, true)
		a.bumpStatus()
		return
	}
	a.corkboardDiskRead(path, true)
	a.invalidateTreeData()
	a.bumpPanels()
	a.bumpScreen()
}

func corkboardGridColumns(availWidth float32) int {
	const (
		minCard = 200.0
		gap     = 16.0
	)
	if availWidth <= minCard {
		return 1
	}
	return max(1, int(math.Floor((float64(availWidth)+gap)/(minCard+gap))))
}

func (a *application) corkboardView(width float32) {
	if a.project == nil {
		a.corkboard.open = false
		return
	}
	folder := a.currentCorkboardFolder()
	if folder == "" {
		a.corkboard.open = false
		return
	}
	a.loadTreeData()
	files := a.corkboardFiles(folder)
	if path := a.corkboard.headingPath; path != "" {
		for _, file := range files {
			if samePath(file.Path, path) {
				a.headingBoard(width, file, files)
				return
			}
		}
		a.corkboard.headingPath = ""
	}
	folderName := a.corkboardFolderName(folder)

	infos := make([]corkboardCardInfo, len(files))
	counts := make([]int, len(files))
	hasCount := make([]bool, len(files))
	totalChars := 0
	for i, file := range files {
		infos[i] = a.corkboardCardSource(file.Path)
		if n, ok := a.corkboardCharCountOf(file.Path, infos[i].disk); ok {
			counts[i], hasCount[i] = n, true
			totalChars += n
		}
	}

	colors := panelTheme()
	disabled := a.busy

	var sectionTarget string
	if len(files) > 0 {
		sectionTarget = files[0].Path
		for _, f := range files {
			if samePath(f.Path, a.corkboard.selected) {
				sectionTarget = f.Path
				break
			}
			if a.active != nil && samePath(f.Path, a.active.file.Path) {
				sectionTarget = f.Path
			}
		}
	}

	ui.Column().Key("corkboard-root:"+folder).Role(ui.RoleMain).Label("コルクボード").
		Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
		// Fixed top toolbar
		ui.Row().Key("corkboard header").Style(
			style.Width(style.Fill), style.NoShrink(true),
			style.Padding(10, 24), style.Gap(12), style.Align(style.Center),
			style.Background(style.Palette.Background),
			style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			if sectionTarget != "" {
				a.corkModeButtons(sectionTarget)
			}
			ui.Text(folderName).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(style.Palette.Text), style.MinWidth(0), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleHeading)
			summary := fmt.Sprintf("%d ファイル · %s字", len(files), formatCount(totalChars))
			ui.Text(summary).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.NoShrink(true), style.SingleLine(true))
		})

		// Scrollable card grid
		ui.ScrollView().Key("corkboard").
			Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Background(style.Palette.Background)).
			ScrollbarAxes(false, true).TrackScroll(a.scrollState("corkboard:" + folder)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(18, 24, 28, 24)).Children(func() {
				corkGrid(width, len(files), func(i int) {
					a.corkboardCardView(folder, files[i], infos[i], counts[i], hasCount[i], disabled, colors)
				})
			})
		})
	})
}

func corkGrid(width float32, n int, draw func(int)) {
	avail := max(200, width-48)
	cols := corkboardGridColumns(avail)
	for rowStart := 0; rowStart < n; rowStart += cols {
		rowEnd := min(rowStart+cols, n)
		bottomMargin := float32(16)
		if rowEnd >= n {
			bottomMargin = 0
		}
		ui.Row().Key(fmt.Sprintf("corkboard-row-%d", rowStart)).Style(style.Width(style.Fill), style.Gap(16), style.Margin(0, 0, bottomMargin, 0), style.Align(style.Stretch)).Children(func() {
			for i := rowStart; i < rowEnd; i++ {
				ui.Row().Key(i).Style(style.Grow(1), style.Basis(0), style.MinWidth(0)).Children(func() { draw(i) })
			}
			for pad := rowEnd - rowStart; pad < cols; pad++ {
				ui.Box().Key(fmt.Sprintf("corkboard-pad-%d-%d", rowStart, pad)).Style(style.Grow(1), style.Basis(0), style.MinWidth(0))
			}
		})
	}
}

func (a *application) corkboardCardView(
	folder string,
	file document.ProjectEntry,
	info corkboardCardInfo,
	chars int,
	hasCount bool,
	disabled bool,
	colors panelColors,
) {
	c := ui.Current()
	t := c.Theme()
	cb := &a.corkboard
	name := file.Title()
	selected := cb.selected != "" && samePath(cb.selected, file.Path)
	editing := cb.editing != "" && samePath(cb.editing, file.Path)
	editable := info.kind == properties.SynopsisText || info.kind == properties.SynopsisNone
	synopsisText := ""
	if info.kind == properties.SynopsisText || info.kind == properties.SynopsisReadOnly {
		synopsisText = info.text
	}
	status := a.corkboardFileProgress(file.Path)
	statusInk := progressInk(t.Dark, status)

	borderColor := style.Palette.Border
	if selected || editing {
		borderColor = style.Palette.Accent
	}
	cardRadius, btnRadius, _, _, _, _ := a.corkRadii()
	dragging := ui.NewSignal(false)
	card := ui.Column().Key("card:"+file.Path).Group().Role(ui.RoleGroup).Label(name).Description(file.Path).
		Style(
			style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(176),
			style.Background(style.Palette.Surface),
			style.BorderWidth(1), style.BorderColor(borderColor), style.Radius(cardRadius),
			style.Hover(style.BorderColor(style.Palette.Accent)),
			style.Opacity(func() float32 {
				if dragging.Get() {
					return 0.5
				}
				return 1
			}),
		)

	if !editing && !disabled {
		card.Drag(corkboardDrag{folder: folder, path: file.Path}).OnDragging(dragging.Set)
	}

	corkDrop(card, func(drag corkboardDrag) bool { return samePath(drag.folder, folder) && !samePath(drag.path, file.Path) }, func(drag corkboardDrag, pos string) {
		a.moveEntry(treeDrag{path: drag.path}, treeDrop{target: file.Path, position: pos})
		a.bumpScreen()
		a.bumpPanels()
	})
	handleCardSelectOrOpen := func() {
		now := c.Now()
		if samePath(cb.lastClickPath, file.Path) && !cb.lastClickAt.IsZero() && now.Sub(cb.lastClickAt) <= corkboardDoubleClick {
			cb.lastClickPath = ""
			cb.lastClickAt = time.Time{}
			a.openFromCorkboard(file.Path)
			return
		}
		cb.lastClickPath = file.Path
		cb.lastClickAt = now
		if editing {
			a.commitCorkboardEdit()
		}
		if !samePath(cb.selected, file.Path) {
			cb.selected = file.Path
			a.bumpScreen()
		}
	}

	card.Children(func() {
		// .corkboardCardHead: padding 8 10 7 12, gap 8, border-bottom 1px
		headRow := ui.Row().Key("card head row:"+file.Path).Style(style.Width(style.Fill), style.Padding(8, 10, 7, 12), style.Gap(8), style.Align(style.Center), style.BorderColor(style.Palette.
			Border), style.BorderWidth(0, 0, 1, 0))
		headRow.Children(func() {
			head := ui.ButtonBase().Key("card head:"+file.Path).Role(ui.RoleButton).Label(name).Tooltip(file.Name).
				Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Start)).
				FocusRingOffset(-2).Disabled(disabled)
			head.Children(func() {
				ui.Text(name).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(style.Palette.Text), style.Grow(1), style.Shrink(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
			})
			head.OnClick(handleCardSelectOrOpen)
			head.OnShortcut(0, ui.KeyEnter, func() {
				a.openFromCorkboard(file.Path)
			})
			label := name + " の進捗: " + treeProgressLabels[status]
			ui.ButtonBase().Key("card progress:"+file.Path).Label(label).Tooltip("進捗を変更: "+treeProgressLabels[status]).
				Disabled(disabled || a.project == nil).
				Style(style.NoShrink(true), style.Width(24), style.Height(22), buttonRadius(4),
					style.Align(style.Center), style.Justify(style.Center), style.Hover(style.Background(style.Palette.SurfaceHover))).
				Children(func() {
					panelIcon(treeProgressIcons[status], 14, statusInk)
				}).PopoverMenuButton(func(m *ui.Menu) {
				a.fileProgressMenu(m, file.Path, status)
			}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideBottom, Align: style.End}})
		})

		// .corkboardSynopsis / .corkboardSynopsisInput
		if editing {
			prevDraft := cb.draft
			draftSig := bindFieldSynced(&cb.draft, a.ui.screen)
			var area *ui.TextAreaElement
			area = ui.TextAreaBase(draftSig).
				Lines(3, 4).
				OnTextKey(func(k ui.TextKey) bool {
					if k.Mods != 0 {
						return false
					}
					switch k.Key {
					case ui.KeyEnter:
						a.commitCorkboardEdit()
						return true
					case ui.KeyEscape:
						a.cancelCorkboardEdit()
						return true
					}
					return false
				}).
				OnChange(func() {
					cur := draftSig.Peek()
					if area.Composing() {
						prevDraft = cur
						return
					}
					if strings.Contains(cur, "\n") || strings.Contains(cur, "\r") {
						entered := strings.Contains(cur, "\n") && !strings.Contains(prevDraft, "\n")
						cleaned := corkboardLineBreaks.Replace(cur)
						cb.draft = cleaned
						prevDraft = cleaned
						if cleaned != cur {
							draftSig.Set(cleaned)
						}
						if entered {
							a.commitCorkboardEdit()
						}
						return
					}
					cb.draft = cur
					prevDraft = cur
				})
			area.Key("card synopsis edit:"+file.Path).
				Label("概要").
				Style(
					style.FontSize(12.5), style.LineHeight(1.75), style.Grow(1), style.Width(style.Fill),
					style.Padding(8, 12), style.TextColor(colors.secondary),
					style.Background(style.Palette.Background),
					style.BorderWidth(1), style.BorderColor(style.Palette.Accent),
				).
				Disabled(disabled).
				OnFocusLeave(func() {
					if !area.Composing() && samePath(cb.editing, file.Path) {
						a.commitCorkboardEdit()
					}
				})

			if cb.focusEdit {
				n := len([]rune(cb.draft))
				area.AutoFocus()
				area.SetTextSelection(n, n)
				cb.focusEdit = false
				cb.editFocused = true
			}
		} else if editable {
			syn := ui.ButtonBase().Key("card synopsis:"+file.Path).Role(ui.RoleButton).Label("概要").
				Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Basis(0), style.Overflow(style.Clip), style.Padding(8, 12), style.Align(style.Start), style.Justify(style.Start), style.Cursor(style.CursorText)).FocusRingOffset(-1).Disabled(disabled)
			syn.Children(func() {
				if synopsisText != "" {
					ui.Text(synopsisText).Style(style.MaxLines(4), style.Ellipsis("…"), style.FontSize(12.5), style.LineHeight(1.65), style.TextColor(colors.secondary), style.Width(style.Fill), style.MinWidth(0)).Role(ui.RoleNone)
				}
			})
			syn.OnClick(func() {
				a.startCorkboardEdit(file.Path, synopsisText, info.disk)
			})
			syn.OnShortcut(0, ui.KeyEnter, func() {
				a.startCorkboardEdit(file.Path, synopsisText, info.disk)
			})
		} else {
			ui.Column().Key("card synopsis readonly:"+file.Path).Role(ui.RoleText).Label("概要").
				Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Basis(0), style.Overflow(style.Clip), style.Padding(8, 12)).Children(func() {
				if synopsisText != "" {
					ui.Text(synopsisText).Style(style.MaxLines(4), style.Ellipsis("…"), style.FontSize(12.5), style.LineHeight(1.65), style.TextColor(colors.secondary), style.Width(style.Fill), style.MinWidth(0)).Role(ui.RoleNone)
				}
			})
		}

		// .corkboardCardFoot: min-height 26px, padding 5 12, font-size 10.5px, text-align right
		footLabel := ""
		if hasCount {
			footLabel = formatCount(chars) + "字"
		}
		ui.Row().Style(style.Width(style.Fill), style.Padding(2, 8, 6, 8), style.Align(style.Center)).Children(func() {
			secAttrs := []style.Attr{
				style.Height(24), style.Padding(0, 8), style.Radius(clampButtonRadius(btnRadius, 24)), style.NoShrink(true),
				style.Align(style.Center), style.Gap(4),
				style.Background(style.Transparent),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			}
			if !selected {
				secAttrs = append(secAttrs, style.Opacity(0), style.GroupHover(style.Opacity(1)), style.GroupFocusWithin(style.Opacity(1)), style.FocusWithin(style.Opacity(1)))
			}
			secBtn := ui.ButtonBase().Key("card sections:" + file.Path).Role(ui.RoleButton).Label("セクション").Tooltip(name + " のセクションボードを開く").
				Style(secAttrs...).FocusRingOffset(-1).Disabled(disabled || editing)
			secBtn.Children(func() {
				panelIcon("corkboard", 12, colors.faint)
				ui.Text("セクション").Style(style.FontSize(11), style.FontWeight(500), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Role(ui.RoleNone)
			})
			secBtn.OnClick(func() {
				a.showCorkHeadings(file.Path)
			})
			foot := ui.ButtonBase().Key("card foot:"+file.Path).Role(ui.RoleNone).
				Style(style.Grow(1), style.MinHeight(24), style.Padding(4, 4), style.Align(style.Center), style.Justify(style.End)).
				Disabled(disabled)
			foot.Children(func() {
				if footLabel != "" {
					ui.Text(footLabel).Style(style.FontSize(10.5), style.TextColor(colors.faint), style.SingleLine(true))
				}
			})
			foot.OnClick(handleCardSelectOrOpen)
		})
	})
}

func (a *application) headingBoard(width float32, file document.ProjectEntry, files []document.ProjectEntry) {
	path := file.Path
	var body string
	ok := true
	if tab := a.openTabForPath(path); tab != nil {
		body = tab.editor.Text().String()
	} else {
		src := a.corkboardDiskRead(path, false)
		body, ok = src.body, src.ok
	}
	headings := notation.Headings(body)
	occs := sectionOccurrences(headings)
	lines, _ := headingLines(body)
	colors := panelTheme()
	_, btnRadius, _, _, _, _ := a.corkRadii()

	ui.Column().Key("sections-root:"+path).Role(ui.RoleMain).Label("セクションボード").
		Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Children(func() {
		// Fixed top toolbar
		ui.Row().Key("sections-header").Style(
			style.Width(style.Fill), style.NoShrink(true),
			style.Padding(10, 24), style.Gap(12), style.Align(style.Center),
			style.Background(style.Palette.Background),
			style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			a.corkModeButtons(path)

			if len(files) > 1 {
				picker := ui.ButtonBase().Key("section-file-picker").Role(ui.RoleButton).Label(file.Title()).Tooltip("原稿を切り替え").
					Style(
						style.Height(28), style.Padding(0, 10), style.Radius(btnRadius), style.MinWidth(0), style.Shrink(1),
						style.Align(style.Center), style.Gap(6),
						style.Background(style.Transparent),
						style.Hover(style.Background(style.Palette.SurfaceHover)),
					).Disabled(a.busy)
				picker.Children(func() {
					ui.Text(file.Title()).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(style.Palette.Text), style.MinWidth(0), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
					panelIcon("chevronDown", 13, colors.faint)
				})
				picker.PopoverMenuButton(func(m *ui.Menu) {
					a.previewMenu(m)
					for _, f := range files {
						m.Item(f.Title()).Radio(samePath(path, f.Path)).OnClick(func() { a.showCorkHeadings(f.Path) })
					}
				})
			} else {
				ui.Text(file.Title()).Style(style.MinWidth(0), style.FontWeight(600), style.FontSize(14), style.TextColor(style.Palette.Text), style.Shrink(1), style.SingleLine(true), style.Ellipsis("…"))
			}

			ui.Text(fmt.Sprintf("%d セクション", len(headings))).Style(style.FontSize(11.5), style.TextColor(style.Palette.TextMuted), style.NoShrink(true), style.SingleLine(true))

			ui.Box().Style(style.Grow(1))

			// Card display toggle: Synopsis (with body fallback) vs Body preview
			a.corkSectionDisplayToggle()

			addBtn := ui.ButtonBase().Key("section-add-btn").Role(ui.RoleButton).Label("セクションを追加").Tooltip("末尾に新しい見出しセクションを追加").
				Style(
					style.Height(28), style.Padding(0, 10), style.Radius(btnRadius), style.NoShrink(true),
					style.Align(style.Center), style.Gap(5),
					style.Background(style.Palette.Surface),
					style.BorderColor(style.Palette.Border), style.BorderWidth(1),
					style.Hover(style.Background(style.Palette.SurfaceHover)),
				).Disabled(a.busy || !ok)
			addBtn.Children(func() {
				panelIcon("plus", 13, colors.secondary)
				ui.Text("追加").Style(style.FontSize(12), style.FontWeight(500), style.TextColor(style.Palette.Text), style.SingleLine(true)).Role(ui.RoleNone)
			})
			addBtn.OnClick(func() {
				level := 1
				if len(headings) > 0 {
					level = headings[len(headings)-1].Level
				}
				a.fileDialog = fileDialog{open: true, kind: "section", path: path, focus: true, sectionLevel: level}
				a.bumpModals()
			})
		})

		// Scrollable section cards area
		ui.ScrollView().Key("sections:"+path).
			Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill), style.Background(style.Palette.Background)).
			ScrollbarAxes(false, true).TrackScroll(a.scrollState("sections:" + path)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(18, 24, 28, 24)).Children(func() {
				if !ok {
					ui.Text("原稿を読み込めませんでした").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					return
				}
				if len(headings) == 0 {
					ui.Text("本文に「# 見出し」のように入力すると、ここにセクションカードが並びます。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
					return
				}
				corkGrid(width, len(headings), func(i int) {
					start, end := sectionBodyBounds(lines, headings, i)
					a.corkSectionCardView(path, headings[i], occs[i], lines, start, end, a.busy, colors)
				})
			})
		})
	})
}

func corkDrop[T any](card ui.Element, valid func(T) bool, drop func(T, string)) {
	var overPos string
	dropPositionAt := func(at ui.Point) string {
		r := card.LayoutBounds()
		x := at.X - r.X
		if r.W > 0 && x < r.W/2 || r.W <= 0 && x < 100 {
			return "before"
		}
		return "after"
	}
	card.OnDragOver(func(drag T, over bool) {
		if !over || !valid(drag) {
			if overPos != "" {
				overPos = ""
				card.Repaint()
			}
		}
	}).OnDragMove(func(drag T, at ui.Point) {
		if valid(drag) {
			next := dropPositionAt(at)
			if next != overPos {
				overPos = next
				card.Repaint()
			}
		}
	}).OnDrop(func(drag T, at ui.Point) {
		overPos = ""
		card.Repaint()
		if valid(drag) {
			drop(drag, dropPositionAt(at))
		}
	})
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		if overPos == "" {
			return
		}
		x := r.X + r.W + 7
		if overPos == "before" {
			x = r.X - 9
		}
		p.Fill(ui.Rect{X: x, Y: r.Y + 6, W: 2, H: max(0, r.H-12)}, style.Palette.Accent, 1)
	})
}

type corkSectionDrag struct{ loc headingLocation }

func (a *application) corkRadii() (card, btn, segOuter, segInner, input, ribbon float32) {
	def := a.palette.def
	if def.squareControls() {
		return 0, 0, 0, 0, 0, 0
	}
	card = min(float32(12), max(0, def.radiusCard))
	btn = clampButtonRadius(def.radiusBtn, 28)
	segOuter = clampButtonRadius(def.radiusControl, 28)
	if segOuter > 10 {
		segOuter = 14
	}
	segInner = max(0, segOuter-2)
	input = min(float32(8), max(0, def.radiusControl))
	ribbon = 2
	return card, btn, segOuter, segInner, input, ribbon
}

func (a *application) corkSegmentControl(items []struct {
	label, tooltip string
	active         bool
	onClick        func()
}, disabled bool) {
	_, _, segOuter, segInner, _, _ := a.corkRadii()
	ui.Row().Style(
		style.NoShrink(true), style.Padding(2), style.Gap(2), style.Radius(segOuter),
		style.Background(style.Palette.SurfaceHover),
		style.BorderColor(style.Palette.Border), style.BorderWidth(1),
	).Children(func() {
		for _, it := range items {
			item := it
			attrs := []style.Attr{
				style.Height(24), style.Padding(0, 10), style.Radius(segInner),
				style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true),
			}
			textColor := style.Palette.TextMuted
			weight := 500
			if item.active {
				attrs = append(attrs,
					style.Background(style.Palette.Surface),
					style.BorderColor(style.Palette.Border), style.BorderWidth(1),
				)
				textColor = style.Palette.Text
				weight = 600
			} else {
				attrs = append(attrs, style.Background(style.Transparent), style.Hover(style.Background(style.Palette.Surface)))
			}
			btn := ui.ButtonBase().Role(ui.RoleButton).Label(item.label).Tooltip(item.tooltip).
				Style(attrs...).FocusRingOffset(-1).Disabled(disabled)
			btn.Children(func() {
				ui.Text(item.label).Style(style.FontSize(11.5), style.FontWeight(weight), style.TextColor(textColor), style.SingleLine(true)).Role(ui.RoleNone)
			})
			btn.OnClick(func() {
				if !item.active && item.onClick != nil {
					item.onClick()
				}
			})
		}
	})
}

func (a *application) corkModeButtons(path string) {
	sections := a.corkboard.headingPath != ""
	a.corkSegmentControl([]struct {
		label, tooltip string
		active         bool
		onClick        func()
	}{
		{
			label: "ファイル", tooltip: "フォルダー内の原稿をカードで表示",
			active: !sections,
			onClick: func() {
				a.commitCorkboardEdit()
				a.closeSectionEdit()
				a.corkboard.headingPath = ""
				a.bumpApp()
			},
		},
		{
			label: "セクション", tooltip: filepath.Base(path) + " の見出しをカードで表示",
			active: sections,
			onClick: func() {
				a.showCorkHeadings(path)
			},
		},
	}, a.busy)
}

func (a *application) corkSectionDisplayToggle() {
	bodyMode := a.corkboard.sectionPreviewBody
	a.corkSegmentControl([]struct {
		label, tooltip string
		active         bool
		onClick        func()
	}{
		{
			label: "概要", tooltip: "概要を優先表示（未入力のカードは本文冒頭を自動表示）",
			active: !bodyMode,
			onClick: func() {
				a.corkboard.sectionPreviewBody = false
				a.bumpScreen()
			},
		},
		{
			label: "本文", tooltip: "すべてのカードで本文の冒頭を表示",
			active: bodyMode,
			onClick: func() {
				a.commitSectionSynopsisEdit()
				a.commitSectionTitleEdit()
				a.corkboard.sectionPreviewBody = true
				a.bumpScreen()
			},
		},
	}, a.busy)
}

func (a *application) sectionBoardTarget() (folder, path string) {
	if a.project == nil {
		return "", ""
	}
	if a.active != nil && a.active.file.Path != "" {
		if f := a.manuscriptFolderOf(filepath.Dir(a.active.file.Path)); f != "" {
			for _, entry := range a.corkboardFiles(f) {
				if samePath(entry.Path, a.active.file.Path) {
					return f, entry.Path
				}
			}
		}
	}
	folder = a.manuscriptFolderOf(a.focusedFolder)
	if folder == "" {
		folder = a.project.Path
	}
	files := a.corkboardFiles(folder)
	if len(files) > 0 {
		for _, entry := range files {
			if samePath(entry.Path, a.corkboard.selected) {
				return folder, entry.Path
			}
		}
		return folder, files[0].Path
	}
	return "", ""
}

func (a *application) switchToSectionBoardMode() {
	if a.project == nil {
		return
	}
	folder, path := a.sectionBoardTarget()
	if path == "" {
		a.switchToCorkboardMode()
		return
	}
	a.switchToCorkboardMode()
	a.corkboard.folder = folder
	a.showCorkHeadings(path)
}

func (a *application) showCorkHeadings(path string) {
	a.commitCorkboardEdit()
	a.closeSectionEdit()
	a.corkboard.selected = path
	a.corkboard.headingPath = path
	a.corkboard.selectedSection = nil
	a.corkboard.lastClickPath = ""
	a.bumpApp()
}

func (a *application) addCorkSection(path, title string, level int) {
	appendSection := func(tab *manuscriptTab) {
		if tab == nil {
			a.showToast("原稿を開けませんでした")
			return
		}
		if tab.editor.Composing() {
			a.showToast("日本語の変換を確定してから追加してください")
			return
		}
		a.corkboard.open = true
		a.showCorkHeadings(path)
		body := tab.editor.Text().String()
		if body != "" && !strings.HasSuffix(body, "\n") {
			body += "\n"
		}
		next := body + strings.Repeat("#", level) + " " + title + "\n"
		headings := notation.Headings(next)
		if len(headings) == 0 || headings[len(headings)-1].Line != strings.Count(body, "\n") {
			a.showToast("原稿末尾のコメントやコードブロックを閉じてください")
			return
		}
		tab.editor.ReplaceSearchBody(next)
		a.updateTreeTab(tab)
		a.noteRecovery(tab)
		a.scrollState("sections:"+path).ScrollTo(0, math.MaxFloat32)
		a.bumpScreen()
	}
	if tab := a.openTabForPath(path); tab != nil {
		appendSection(tab)
		return
	}
	a.openPath(path, appendSection)
}
