package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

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

type corkboardState struct {
	open        bool
	folder      string
	selected    string
	editing     string
	draft       string
	focusEdit   bool
	editFocused bool
	editBase    *corkboardDiskSource
	sources     map[string]*corkboardDiskSource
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
	a.corkboard.folder = folder
	a.corkboard.selected = ""
	a.corkboard.editing = ""
	a.corkboard.draft = ""
	a.corkboard.focusEdit = false
	a.corkboard.editFocused = false
	a.corkboard.editBase = nil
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
	if folder == "" || (current != "" && samePath(folder, current)) {
		return false
	}
	a.commitCorkboardEdit()
	a.focusedFolder = folder
	a.corkboard.folder = folder
	a.corkboard.selected = ""
	if a.collapsedFolders[folder] {
		delete(a.collapsedFolders, folder)
	}
	return true
}

func (a *application) openFromCorkboard(path string) {
	a.commitCorkboardEdit()
	a.corkboard.open = false
	a.openPath(path, func(tab *manuscriptTab) {
		if tab != nil {
			tab.editor.Focus()
		}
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
}

func (a *application) cancelCorkboardEdit() {
	cb := &a.corkboard
	cb.editing = ""
	cb.draft = ""
	cb.focusEdit = false
	cb.editFocused = false
	cb.editBase = nil
}

func (a *application) commitCorkboardEdit() {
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
				},
				secondary: func() {
					a.overwriteCorkboardSynopsis(path, value, currentBody, currentFile)
				},
			}
			return
		}
		a.status = err.Error()
		a.showToast(err.Error())
		a.corkboardDiskRead(path, true)
		return
	}
	a.corkboardDiskRead(path, true)
	a.invalidateTreeData()
}

func (a *application) overwriteCorkboardSynopsis(path, value, currentBody string, currentFile document.File) {
	metadata, _ := currentFile.Metadata()
	nextMeta, err := properties.WriteSynopsis(metadata, value)
	if err != nil {
		a.status = err.Error()
		a.showToast(err.Error())
		a.corkboardDiskRead(path, true)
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
			return
		}
		a.status = err.Error()
		a.showToast(err.Error())
		a.corkboardDiskRead(path, true)
		return
	}
	a.corkboardDiskRead(path, true)
	a.invalidateTreeData()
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

func (a *application) corkboardView(c *ui.Context, width float32) {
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

	t := c.Theme()
	colors := panelTheme(c)
	disabled := a.busy

	// Matches .corkboard (padding: 18px 24px 28px; background: var(--bg-root)).
	ui.Scroll(c.Key("corkboard")).Role(ui.RoleMain).Label("コルクボード").
		Grow(1).MinHeight(0).FillWidth().Background(t.Background).
		ScrollbarAxes(false, true).Children(func() {
		ui.Column(c).FillWidth().Padding(18, 24, 28, 24).Children(func() {
			// .corkboardHeader: align-items: baseline; gap: 12px; margin-bottom: 16px
			ui.Row(c.Key("corkboard header")).FillWidth().Gap(12).Margin(0, 0, 16, 0).
				AlignItems(ui.End).Children(func() {
				ui.Text(c, folderName).FontSize(15).FontWeight(600).TextColor(t.Text).
					MinWidth(0).Shrink(1).SingleLine().Ellipsis("…").Role(ui.RoleHeading)
				summary := fmt.Sprintf("%d ファイル · %s字", len(files), formatCount(totalChars))
				ui.Text(c, summary).FontSize(12).TextColor(t.TextMuted).Shrink(0).SingleLine()
			})

			// .corkboardGrid: repeat(auto-fill, minmax(200px, 1fr)), gap: 16px
			avail := max(200, width-48)
			cols := corkboardGridColumns(avail)
			for rowStart := 0; rowStart < len(files); rowStart += cols {
				rowEnd := min(rowStart+cols, len(files))
				bottomMargin := float32(16)
				if rowEnd >= len(files) {
					bottomMargin = 0
				}
				ui.Row(c.Key(fmt.Sprintf("corkboard-row-%d", rowStart))).FillWidth().Gap(16).
					Margin(0, 0, bottomMargin, 0).AlignItems(ui.Stretch).Children(func() {
					for i := rowStart; i < rowEnd; i++ {
						a.corkboardCardView(c, folder, files[i], infos[i], counts[i], hasCount[i], disabled, colors)
					}
					for pad := rowEnd - rowStart; pad < cols; pad++ {
						ui.Box(c.Key(fmt.Sprintf("corkboard-pad-%d-%d", rowStart, pad))).Grow(1).Basis(0).MinWidth(0)
					}
				})
			}
		})
	})
}

func (a *application) corkboardCardView(
	c *ui.Context,
	folder string,
	file document.ProjectEntry,
	info corkboardCardInfo,
	chars int,
	hasCount bool,
	disabled bool,
	colors panelColors,
) {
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
	if status == treeTodo || status == treeArchived {
		statusInk = colors.faint
	}

	borderColor := t.Border
	if selected || editing {
		borderColor = t.Accent
	}
	card := ui.Column(c.Key("card:"+file.Path)).Role(ui.RoleGroup).Label(name).Description(file.Path).
		Grow(1).Basis(0).MinWidth(0).MinHeight(176).
		Background(t.Surface).Border(1, borderColor).Radius(6)

	if !editing && !disabled {
		card.Drag(corkboardDrag{folder: folder, path: file.Path})
	}
	if card.Dragging() {
		card.Opacity(.5)
	}

	dropPosition := func() string {
		x, _, _ := card.PointerPosition()
		if w := card.LayoutBounds().W; w > 0 && x < w/2 || w <= 0 && x < 100 {
			return "before"
		}
		return "after"
	}
	if drag, ok := ui.DragOver[corkboardDrag](card); ok && samePath(drag.folder, folder) && !samePath(drag.path, file.Path) {
		pos := dropPosition()
		accent := t.Accent
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			x := r.X + r.W + 7
			if pos == "before" {
				x = r.X - 9
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + 6, W: 2, H: max(0, r.H-12)}, accent, 1)
		})
	}
	if drag, ok := ui.Drop[corkboardDrag](card); ok && samePath(drag.folder, folder) && !samePath(drag.path, file.Path) {
		a.moveEntry(treeDrag{path: drag.path, folder: false}, treeDrop{target: file.Path, position: dropPosition()})
	}

	card.Children(func() {
		// .corkboardCardHead: padding 8 10 7 12, gap 8, border-bottom 1px
		headRow := ui.Row(c.Key("card head row:"+file.Path)).FillWidth().
			Padding(8, 10, 7, 12).Gap(8).AlignItems(ui.Center).
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0)
		headRow.Children(func() {
			head := ui.ButtonBase(c.Key("card head:" + file.Path)).Role(ui.RoleButton).Label(name).Tooltip(file.Name).
				Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Center).Justify(ui.Start).
				FocusRingOffset(-2).Disabled(disabled)
			head.Children(func() {
				ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(t.Text).
					Grow(1).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").Role(ui.RoleNone)
			})
			if head.Clicked() {
				if editing {
					a.commitCorkboardEdit()
				}
				cb.selected = file.Path
			}
			if head.DoubleClicked() {
				a.openFromCorkboard(file.Path)
			}
			head.OnShortcut(0, ui.KeyEnter, func() {
				a.openFromCorkboard(file.Path)
			})
			statusLabel := treeProgressLabels[status]
			ui.Text(c, treeProgressMarkers[status]).FontSize(11.5).FontWeight(500).
				LineHeight(1).TextColor(statusInk).Shrink(0).SingleLine().
				Role(ui.RoleText).Label(statusLabel).Tooltip(statusLabel)
		})

		// .corkboardSynopsis / .corkboardSynopsisInput
		if editing {
			before := cb.draft
			area := ui.TextAreaBase(c.Key("card synopsis edit:"+file.Path), &cb.draft).
				Label("概要").FontSize(12.5).LineHeight(1.75).Lines(3, 10).
				Grow(1).FillWidth().Padding(8, 12).
				TextColor(colors.secondary).Background(t.Background).Border(1, t.Accent).
				Disabled(disabled).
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
				})
			if cb.focusEdit {
				n := len([]rune(cb.draft))
				area.Focus().SetTextSelection(n, n)
				cb.focusEdit = false
				cb.editFocused = true
			}
			focused := area.Focused()
			blurred := cb.editFocused && !focused
			cb.editFocused = focused
			if !area.Composing() {
				if strings.Contains(cb.draft, "\n") || strings.Contains(cb.draft, "\r") {
					entered := strings.Contains(cb.draft, "\n") && !strings.Contains(before, "\n")
					cb.draft = corkboardLineBreaks.Replace(cb.draft)
					if entered {
						a.commitCorkboardEdit()
					}
				} else if blurred {
					a.commitCorkboardEdit()
				}
			}
		} else if editable {
			syn := ui.ButtonBase(c.Key("card synopsis:"+file.Path)).Role(ui.RoleButton).Label("概要").
				Grow(1).FillWidth().MinHeight(77).MaxHeight(170).Clip().
				Padding(8, 12).AlignItems(ui.Start).Justify(ui.Start).
				Cursor(ui.CursorText).FocusRingOffset(-1).Disabled(disabled)
			syn.Children(func() {
				if synopsisText != "" {
					ui.Text(c, synopsisText).FontSize(12.5).LineHeight(1.75).
						TextColor(colors.secondary).FillWidth().MinWidth(0).Role(ui.RoleNone)
				}
			})
			if syn.Clicked() {
				a.startCorkboardEdit(file.Path, synopsisText, info.disk)
			}
			syn.OnShortcut(0, ui.KeyEnter, func() {
				a.startCorkboardEdit(file.Path, synopsisText, info.disk)
			})
		} else {
			ui.Column(c.Key("card synopsis readonly:"+file.Path)).Role(ui.RoleText).Label("概要").
				Grow(1).FillWidth().MinHeight(77).MaxHeight(170).Clip().Padding(8, 12).Children(func() {
				if synopsisText != "" {
					ui.Text(c, synopsisText).FontSize(12.5).LineHeight(1.75).
						TextColor(colors.secondary).FillWidth().MinWidth(0).Role(ui.RoleNone)
				}
			})
		}

		// .corkboardCardFoot: min-height 26px, padding 5 12, font-size 10.5px, text-align right
		footLabel := ""
		if hasCount {
			footLabel = formatCount(chars) + "字"
		}
		foot := ui.ButtonBase(c.Key("card foot:"+file.Path)).Role(ui.RoleNone).
			FillWidth().MinHeight(26).Padding(5, 12).AlignItems(ui.Center).Justify(ui.End).
			Disabled(disabled)
		foot.Children(func() {
			if footLabel != "" {
				ui.Text(c, footLabel).FontSize(10.5).TextColor(colors.faint).SingleLine()
			}
		})
		if foot.Clicked() {
			if editing {
				a.commitCorkboardEdit()
			}
			cb.selected = file.Path
		}
		if foot.DoubleClicked() {
			a.openFromCorkboard(file.Path)
		}
	})
}
