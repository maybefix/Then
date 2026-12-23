package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/properties"
)

// canvasRefPreview caches a read-only preview of a canvas reference card's
// file (text/markdown, image or PDF), matching ReferenceReadOnlyPreview.
type canvasRefPreview struct {
	key     string
	kind    string
	loading bool
	missing bool
	errText string
	text    string
	image   *ui.Bitmap
	pages   int
	job     *byte
}

const canvasRefTextLimit = 256 * 1024

func canvasRefKindLabel(kind string) string {
	switch kind {
	case "text":
		return "TXT"
	case "markdown":
		return "MD"
	case "image":
		return "IMAGE"
	case "pdf":
		return "PDF"
	default:
		return "FILE"
	}
}

func formatCanvasRefSize(size int64) string {
	if size <= 0 {
		return ""
	}
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	if size < 1024*1024 {
		return fmt.Sprintf("%d KB", (size+512)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(size)/1024/1024)
}

func (a *application) canvasRefPreviewFor(board document.CanvasBoardInfo, card document.CanvasCard) *canvasRefPreview {
	v := &a.home.view
	if v.refPreviews == nil {
		v.refPreviews = map[string]*canvasRefPreview{}
	}
	key := board.Root + "\x00" + card.SourcePath + "\x00" + card.Kind
	if entry, ok := v.refPreviews[key]; ok {
		return entry
	}
	entry := &canvasRefPreview{key: key, kind: card.Kind}
	v.refPreviews[key] = entry
	if card.Kind != "text" && card.Kind != "markdown" && card.Kind != "image" && card.Kind != "pdf" {
		return entry
	}
	absPath, err := document.ResolveReferencePath(board.Root, card.SourcePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			entry.missing = true
		} else {
			entry.errText = err.Error()
		}
		return entry
	}
	job := new(byte)
	entry.loading, entry.job = true, job
	load := func() {
		var text string
		var bitmap *ui.Bitmap
		var pages int
		var loadErr error
		switch card.Kind {
		case "text", "markdown":
			var data []byte
			data, loadErr = os.ReadFile(absPath)
			if loadErr == nil {
				if len(data) > canvasRefTextLimit {
					data = data[:canvasRefTextLimit]
				}
				text = document.Normalize(strings.TrimPrefix(string(data), "\uFEFF"))
			}
		case "image":
			var data []byte
			data, loadErr = os.ReadFile(absPath)
			if loadErr == nil {
				bitmap, loadErr = ui.DecodeBitmapScaled(data, 1600)
			}
		case "pdf":
			bitmap, pages, loadErr = readReferencePDF(absPath, 0)
		}
		apply := func() {
			if entry.job != job {
				return
			}
			entry.loading, entry.job = false, nil
			if loadErr != nil {
				if errors.Is(loadErr, os.ErrNotExist) {
					entry.missing = true
				} else {
					entry.errText = "資料を読み込めませんでした"
				}
				return
			}
			entry.text, entry.image, entry.pages = text, bitmap, pages
		}
		if a.window == nil {
			apply()
		} else {
			a.postFileResult(func() {
				apply()
				a.bumpScreen()
			})
		}
	}
	if a.window == nil {
		load()
	} else {
		go load()
	}
	return entry
}

func (a *application) canvasReferenceCard(pal canvasColors, board document.CanvasBoardInfo, card document.CanvasCard) {
	preview := a.canvasRefPreviewFor(board, card)
	name := strings.TrimSpace(card.Name)
	if name == "" {
		name = cmpOr(filepath.Base(filepath.FromSlash(card.SourcePath)), "資料")
	}
	ui.Row().Key("header").Style(s.Width(s.Fill), s.Height(18), s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween), s.NoShrink(true)).Children(func() {
		kindInk := pal.accentStrong
		if preview.missing {
			kindInk = pal.textSecondary.Alpha(.6)
		}
		ui.Text(canvasRefKindLabel(card.Kind)).Style(s.FontSize(10), s.FontWeight(700), s.TextColor(kindInk), s.SingleLine(true))
		if card.Imported {
			ui.Text("import").Style(s.FontSize(10), s.FontWeight(700), s.TextColor(pal.textSecondary.Alpha(.72)), s.SingleLine(true))
		}
	})
	titleInk := pal.text
	if preview.missing {
		titleInk = pal.textSecondary.Alpha(.6)
	}
	ui.Text(name).Key("title").Style(s.FontSize(14), s.FontWeight(700), s.LineHeight(1.3), s.TextColor(titleInk), s.SingleLine(true), s.Ellipsis("…"), s.Width(s.Fill), s.MinWidth(0), s.NoShrink(true))
	ui.Box().Key("preview").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Clip), s.Radius(4), s.BorderWidth(1), s.BorderColor(pal.borderSubtle.Alpha(.68)), s.Background(pal.refPreviewBg)).Children(func() {
		switch {
		case preview.missing:
			// K7: leave the preview area blank when the file is missing.
		case card.Kind != "text" && card.Kind != "markdown" && card.Kind != "image" && card.Kind != "pdf":
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("未対応の資料です").Style(s.FontSize(12), s.TextColor(pal.textSecondary))
			})
		case preview.loading:
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("読み込み中…").Style(s.FontSize(12), s.TextColor(pal.textSecondary))
			})
		case preview.errText != "":
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(preview.errText).Style(s.FontSize(12), s.TextColor(pal.textSecondary))
			})
		case card.Kind == "text" || card.Kind == "markdown":
			ui.ScrollView().Key("ref text").Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10)).TrackScroll(a.scrollState("canvas:ref:" + board.Path + ":" + card.ID)).Children(func() {
				ui.Text(preview.text).Style(s.FontSize(12), s.LineHeight(1.6), s.TextColor(pal.text), s.Width(s.Fill), s.MinWidth(0)).Role(ui.RoleNone)
			})
		case preview.image != nil:
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Image(preview.image).Fit(ui.ScaleDown).Style(s.Width(s.Fill), s.Height(s.Fill)).Label(name)
			})
		}
	})
	ui.Row().Key("footer").Style(s.Width(s.Fill), s.Height(16), s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween), s.NoShrink(true)).Children(func() {
		ui.Text(card.SourcePath).Style(s.FontSize(10), s.FontWeight(700), s.TextColor(pal.textSecondary), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
		if size := formatCanvasRefSize(card.Size); size != "" {
			ui.Text(size).Style(s.FontSize(10), s.FontWeight(700), s.TextColor(pal.textSecondary), s.SingleLine(true), s.NoShrink(true))
		}
	})
}

// canvasInsertItem matches CanvasInsertItem in CanvasWindowApp.tsx: references,
// notes, manuscripts, then posts (newest first).
type canvasInsertItem struct {
	kind  string // "reference", "note", "manuscript", "post"
	key   string
	label string
	name  string
	path  string
	match string
	ref   document.CanvasReferenceFile
	post  document.Post
}

func (a *application) canvasInsertItems(detached bool, query string) []canvasInsertItem {
	var items []canvasInsertItem
	if detached && a.project != nil {
		for _, ref := range document.ProjectReferenceFiles(a.project.Path) {
			items = append(items, canvasInsertItem{
				kind:  "reference",
				key:   "r:" + ref.SourcePath,
				label: canvasRefKindLabel(ref.Kind),
				name:  ref.Name,
				path:  ref.SourcePath,
				match: ref.Name + " " + ref.SourcePath,
				ref:   ref,
			})
		}
		var notes, manuscripts []canvasInsertItem
		for _, entry := range a.project.TextFiles() {
			rel, err := filepath.Rel(a.project.Path, entry.Path)
			if err != nil || !filepath.IsLocal(rel) {
				continue
			}
			slash := filepath.ToSlash(rel)
			role := a.project.FileRole(entry.Path)
			label := "原稿"
			if role == "note" {
				label = "ノート"
			}
			title := canvasFileDisplayTitle(slash)
			item := canvasInsertItem{
				kind:  role,
				key:   "f:" + slash,
				label: label,
				name:  title,
				path:  slash,
				match: title + " " + slash,
			}
			if role == "note" {
				notes = append(notes, item)
			} else {
				manuscripts = append(manuscripts, item)
			}
		}
		items = append(items, notes...)
		items = append(items, manuscripts...)
	}
	posts := slices.Clone(a.ideas.posts)
	slices.SortStableFunc(posts, func(left, right document.Post) int {
		lt, _ := time.Parse(time.RFC3339, left.At)
		rt, _ := time.Parse(time.RFC3339, right.At)
		return rt.Compare(lt)
	})
	for _, post := range posts {
		name := canvasPostTitle(post.Body)
		place := canvasPostPlace(post, a.project)
		items = append(items, canvasInsertItem{
			kind:  "post",
			key:   "p:" + post.ID,
			label: "投稿",
			name:  cmpOr(name, "（空の投稿）"),
			path:  place,
			match: post.Body + " " + place,
			post:  post,
		})
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return items
	}
	return slices.DeleteFunc(items, func(item canvasInsertItem) bool {
		return !strings.Contains(strings.ToLower(item.match), q)
	})
}

func canvasPostTitle(body string) string {
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			runes := []rune(trimmed)
			if len(runes) > 30 {
				return string(runes[:30]) + "…"
			}
			return trimmed
		}
	}
	return ""
}

func canvasPostPlace(post document.Post, project *document.Project) string {
	var parts []string
	if at, err := time.Parse(time.RFC3339, post.At); err == nil {
		local := at.Local()
		parts = append(parts, fmt.Sprintf("%d/%d/%d %d:%02d", local.Year(), int(local.Month()), local.Day(), local.Hour(), local.Minute()))
	}
	if post.Work != nil && post.Work.Name != "" && (project == nil || !strings.EqualFold(post.Work.Name, project.Name)) {
		parts = append(parts, post.Work.Name)
	}
	return strings.Join(parts, " · ")
}

func canvasFileDisplayTitle(slashPath string) string {
	base := filepath.Base(filepath.FromSlash(slashPath))
	ext := strings.ToLower(filepath.Ext(base))
	if ext == ".md" || ext == ".txt" {
		return base[:len(base)-len(ext)]
	}
	return base
}

// canvasInsertButton renders the topbar "投稿を追加" (embedded) / "資料を追加"
// (detached) button and its searchable popover (canvasReferencePopover).
func (a *application) canvasInsertButton(pal canvasColors, detached, disabled bool) {
	v := &a.home.view
	board := a.home.board
	label := "投稿を追加"
	placeholder := "投稿を検索"
	emptyText := "該当する投稿はありません"
	if detached {
		label, placeholder, emptyText = "資料を追加", "資料を検索", "該当する資料はありません"
	}
	allItems := a.canvasInsertItems(detached, "")
	btnDisabled := disabled || board == nil || len(allItems) == 0
	btnAttrs := []s.Attr{s.Width(34), s.Height(42), s.NoShrink(true), buttonRadius(4)}
	switch {
	case v.refMenu && !btnDisabled:
		btnAttrs = append(btnAttrs,
			s.Background(pal.accent),
			s.Shadow(s.BoxShadow{Spread: 1, Color: pal.accent.Alpha(.68)}),
			s.TextColor(pal.accentText),
		)
	case !btnDisabled:
		btnAttrs = append(btnAttrs,
			s.TextColor(pal.textSecondary),
			s.Hover(s.Background(pal.controlHover), s.TextColor(pal.text)),
			s.Focused(s.Background(pal.controlHover), s.TextColor(pal.text)),
		)
	default:
		btnAttrs = append(btnAttrs, s.TextColor(pal.textSecondary), s.Opacity(float32(.4)))
	}
	button := ui.ButtonBase().Key(label).Label(label).Tooltip(label).Style(btnAttrs...).Disabled(btnDisabled).Expanded(v.refMenu)
	button.Children(func() {
		ui.Icon(canvasGlyphs["insert"]).Style(s.Width(16), s.Height(16))
	})
	button.OnClick(func() {
		v.refMenu = !v.refMenu
		a.bumpScreen()
	})
	if !v.refMenu || board == nil {
		return
	}
	current := *board
	openSig := bindDialogOpen(&v.refMenu, a.bumpScreen)
	ui.PopoverBase(button, openSig, func(pop ui.Element) {
		pop.Key("canvas ref popover").Label(label).Role(ui.RoleDialog).Style(
			s.Width(320), s.Padding(12), s.Gap(8),
			s.Background(pal.inspectorBg), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder),
			buttonRadius(4), s.Shadow(s.BoxShadow{X: 0, Y: 18, Blur: 42, Spread: 0, Color: pal.shadow}),
		)
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(720), s.TextColor(pal.text)).Role(ui.RoleHeading)
		querySig := bindField(&v.refQuery)
		ui.TextInput(querySig).Placeholder(placeholder).Key("ref query").Label(placeholder).Style(s.Width(s.Fill), s.Height(32), s.FontSize(12), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder), s.Radius(4), s.Background(pal.titleBg))
		ui.ScrollView().Key("ref list").Style(s.Width(s.Fill), s.MaxHeight(320)).TrackScroll(a.scrollState("canvas:ref-list")).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Dynamic(func() {
					filtered := a.canvasInsertItems(detached, querySig.Get())
					if len(filtered) == 0 {
						ui.Text(emptyText).Style(s.FontSize(12), s.TextColor(pal.textSecondary), s.Padding(6, 0, 0))
						return
					}
					limit := min(len(filtered), 40)
					for _, item := range filtered[:limit] {
						row := ui.ButtonBase().Key("insert:"+item.key).Label(item.name).Tooltip(item.path).Style(
							s.Width(s.Fill), s.Padding(8), s.Gap(8), s.Align(s.Center), s.Justify(s.Start),
							buttonRadius(4), s.BorderWidth(1), s.BorderColor(s.Transparent),
							s.Hover(s.BorderColor(pal.toolbarBorder), s.Background(pal.controlHover)),
						)
						row.OnClick(func() {
							v.refMenu, v.refQuery, v.tool = false, "", ""
							center := v.world(v.width/2, v.height/2)
							var card document.CanvasCard
							switch item.kind {
							case "reference":
								card = document.CanvasCard{
									Type: "reference", Scope: "project", SourcePath: item.ref.SourcePath,
									Name: item.ref.Name, Kind: item.ref.Kind, Size: item.ref.Size, Imported: item.ref.Imported,
									X: max(0, center.x-190), Y: max(0, center.y-130), Width: 380, Height: 260,
								}
							case "post":
								card = document.CanvasCard{
									Type: "post", Post: item.post.ID,
									X: max(0, center.x-140), Y: max(0, center.y-90), Width: 280, Height: 180,
								}
							default:
								card = document.CanvasCard{
									Type: "file", File: item.path,
									X: max(0, center.x-150), Y: max(0, center.y-120), Width: 300, Height: 240,
								}
							}
							if a.applyBoardCard(current, document.CanvasCard{}, card) && a.home.board != nil {
								created := a.home.board.Cards[len(a.home.board.Cards)-1]
								a.home.boardSelection, a.home.boardEdge = map[string]bool{created.ID: true}, ""
								v.bumpSelection()
							}
							a.bumpScreen()
						})
						row.Children(func() {
							ui.Text(item.label).Style(s.Width(46), s.NoShrink(true), s.FontSize(10), s.FontWeight(800), s.TextColor(pal.accentStrong), s.SingleLine(true)).Role(ui.RoleNone)
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(item.name).Style(s.FontSize(12), s.FontWeight(700), s.TextColor(pal.text), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
								if item.path != "" {
									ui.Text(item.path).Style(s.FontSize(10), s.TextColor(pal.textSecondary), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
								}
							})
						})
					}
				})
			})
		})
	})
}

// boardFileViewInfo matches fileCardView in CanvasWindowApp.tsx.
type boardFileViewInfo struct {
	path      string
	role      string // "note" or "manuscript"
	kind      string // "body" or "synopsis"
	missing   bool
	openInTab bool
	editable  bool
	title     string
	text      string
}

func (a *application) openTabForPath(path string) *manuscriptTab {
	for _, tab := range a.canvasOwner().tabs {
		if samePath(tab.file.Path, path) {
			return tab
		}
	}
	return nil
}

func (a *application) boardFileView(board document.CanvasBoardInfo, card document.CanvasCard) boardFileViewInfo {
	fallbackTitle := canvasFileDisplayTitle(card.File)
	if card.Heading != (document.CanvasHeading{}) && card.Heading.Title != "" {
		fallbackTitle = card.Heading.Title
	}
	relative, err := filepath.Localize(card.File)
	if err != nil {
		return boardFileViewInfo{missing: true, title: fallbackTitle}
	}
	path := filepath.Join(board.Root, relative)
	if a.project == nil || !samePath(a.project.Path, board.Root) {
		return boardFileViewInfo{missing: true, title: fallbackTitle}
	}
	role := a.project.FileRole(path)
	if role == "" {
		return boardFileViewInfo{missing: true, title: fallbackTitle}
	}
	openTab := a.openTabForPath(path)
	openInTab := openTab != nil
	if card.Heading != (document.CanvasHeading{}) {
		body, err := a.boardSource(path)
		if err != nil {
			return boardFileViewInfo{missing: true, role: role, title: fallbackTitle}
		}
		heading, section, ok := resolveBoardHeading(body, card.Heading)
		if !ok {
			return boardFileViewInfo{path: path, role: role, title: fallbackTitle, text: "見出しが見つかりません"}
		}
		return boardFileViewInfo{path: path, role: role, openInTab: openInTab, title: heading.Title, text: section}
	}
	if role == "note" {
		body, err := a.boardSource(path)
		if err != nil {
			return boardFileViewInfo{missing: true, role: role, kind: "body", title: fallbackTitle}
		}
		return boardFileViewInfo{
			path:      path,
			role:      "note",
			kind:      "body",
			openInTab: openInTab,
			editable:  !openInTab,
			title:     fallbackTitle,
			text:      body,
		}
	}
	// Manuscript file card: shows and edits its front matter synopsis (概要).
	var metadata string
	if openTab != nil {
		metadata, _ = openTab.file.Metadata()
	} else {
		_, file, err := document.Read(path)
		if err != nil {
			return boardFileViewInfo{missing: true, role: "manuscript", kind: "synopsis", title: fallbackTitle}
		}
		metadata, _ = file.Metadata()
	}
	synKind, synText := properties.Synopsis(metadata)
	shown := ""
	if synKind == properties.SynopsisText || synKind == properties.SynopsisReadOnly {
		shown = synText
	}
	return boardFileViewInfo{
		path:      path,
		role:      "manuscript",
		kind:      "synopsis",
		openInTab: openInTab,
		editable:  synKind == properties.SynopsisText || synKind == properties.SynopsisNone,
		title:     fallbackTitle,
		text:      shown,
	}
}

func (a *application) beginCanvasFileEdit(board document.CanvasBoardInfo, card document.CanvasCard) {
	v := &a.home.view
	view := a.boardFileView(board, card)
	if view.missing || !view.editable {
		return
	}
	var baseFile document.File
	if tab := a.openTabForPath(view.path); tab != nil {
		baseFile = tab.file
	} else {
		_, file, err := document.Read(view.path)
		if err != nil {
			v.status = err.Error()
			return
		}
		baseFile = file
	}
	v.editing, v.draft, v.focusEdit, v.editHeld = card.ID, view.text, true, false
	v.editFile, v.editFileKind, v.editFilePath = baseFile, view.kind, view.path
}

// finishCanvasFileEdit writes the edited note body or manuscript synopsis back
// to the file (or open manuscript tab), matching writeCanvasFile.
func (a *application) finishCanvasFileEdit() {
	v := &a.home.view
	path, kind, base, text := v.editFilePath, v.editFileKind, v.editFile, v.draft
	v.editFile, v.editFileKind, v.editFilePath = document.File{}, "", ""
	if path == "" || kind == "" {
		return
	}
	owner := a.canvasOwner()
	if kind == "synopsis" {
		if tab := a.openTabForPath(path); tab != nil {
			metadata, _ := tab.file.Metadata()
			_, current := properties.Synopsis(metadata)
			if text == current {
				return
			}
			nextMeta, err := properties.WriteSynopsis(metadata, text)
			owner.writeMetadata(tab, nextMeta, err)
			if err != nil {
				v.status = err.Error()
				return
			}
			v.status = "保存済み"
			return
		}
		body, file, err := document.Read(path)
		if err != nil {
			v.status = err.Error()
			return
		}
		if base.Path != "" && file.Hash() != base.Hash() {
			v.status = document.ErrFileChanged.Error()
			return
		}
		metadata, _ := file.Metadata()
		_, current := properties.Synopsis(metadata)
		if text == current {
			return
		}
		nextMeta, err := properties.WriteSynopsis(metadata, text)
		if err != nil {
			v.status = err.Error()
			return
		}
		updated := file.WithMetadata(body, nextMeta)
		if _, err := updated.SaveBody(path, body); err != nil {
			v.status = err.Error()
			return
		}
		owner.invalidateTreeData()
		v.status = "保存済み"
		return
	}
	// Note body: never overwrite a note currently open in a tab.
	if a.openTabForPath(path) != nil {
		return
	}
	currentBody, _, err := document.Read(path)
	if err != nil {
		v.status = err.Error()
		return
	}
	if document.Normalize(text) == currentBody {
		return
	}
	if _, err := base.SaveBody(path, document.Normalize(text)); err != nil {
		v.status = err.Error()
		return
	}
	owner.invalidateTreeData()
	v.status = "保存済み"
}

// dropBoardTreeFiles turns files dragged from the project tree (or detached
// outline) into file cards (notes/manuscripts) or reference cards (image/PDF),
// matching fileDropRef in CanvasWindowApp.tsx.
func (a *application) dropBoardTreeFiles(board document.CanvasBoardInfo, drag treeDrag, x, y float32) {
	if drag.folder && len(drag.paths) == 0 {
		return
	}
	paths := drag.paths
	if len(paths) == 0 && drag.path != "" {
		paths = []string{drag.path}
	}
	var changes []document.CanvasCardChange
	for _, absPath := range paths {
		if info, err := os.Stat(absPath); err != nil || info.IsDir() {
			continue
		}
		rel, err := filepath.Rel(board.Root, absPath)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		slash := filepath.ToSlash(rel)
		px, py := x+float32(len(changes))*36, y+float32(len(changes))*36
		kind := document.ReferenceKindForPath(absPath)
		if kind == "image" || kind == "pdf" {
			refInfo, err := document.ReferenceFileInfo(board.Root, absPath)
			if err != nil {
				continue
			}
			changes = append(changes, document.CanvasCardChange{After: document.CanvasCard{
				Type: "reference", Scope: "project", SourcePath: refInfo.SourcePath,
				Name: refInfo.Name, Kind: refInfo.Kind, Size: refInfo.Size, Imported: refInfo.Imported,
				X: max(0, px-190), Y: max(0, py-130), Width: 380, Height: 260,
			}})
		} else if a.project != nil && a.project.FileRole(absPath) != "" {
			changes = append(changes, document.CanvasCardChange{After: document.CanvasCard{
				Type: "file", File: slash,
				X: max(0, px-150), Y: max(0, py-120), Width: 300, Height: 240,
			}})
		}
	}
	if len(changes) != 0 && a.applyBoardChanges(board, changes, nil, nil) && a.home.board != nil {
		a.home.boardSelection, a.home.boardEdge = map[string]bool{}, ""
		for _, card := range a.home.board.Cards[len(board.Cards):] {
			a.home.boardSelection[card.ID] = true
		}
		a.home.view.bumpSelection()
	}
}

// openBoardTransfer prepares the "移動・コピー" modal for item.
func (a *application) openBoardTransfer(item document.CanvasBoardInfo) {
	v := &a.home.view
	v.boardMenu = false
	dests := document.LibraryTransferDestinations(a.project.Path)
	if len(dests) == 0 {
		a.bumpScreen()
		return
	}
	latest, err := document.ReadCanvasBoard(item.Root, item.Path)
	if err != nil {
		v.status = err.Error()
		a.bumpScreen()
		return
	}
	v.modal = "transfer"
	v.modalBoard = latest
	v.transferDests = dests
	v.transferDest = dests[0].Path
	v.transferMode = "copy"
	v.transferRefs = "copy"
	v.transferRefCount = len(document.BoardReferencePaths(latest))
	a.bumpScreen()
}

func (a *application) submitBoardTransfer() {
	v := &a.home.view
	source := v.modalBoard
	destIndex := slices.IndexFunc(v.transferDests, func(d document.TransferDestination) bool { return samePath(d.Path, v.transferDest) })
	if destIndex < 0 {
		return
	}
	dest := v.transferDests[destIndex]
	if a.home.board != nil {
		a.finishCanvasEdit(*a.home.board)
	}
	latest, err := document.ReadCanvasBoard(source.Root, source.Path)
	if err != nil {
		v.status = "送れませんでした: " + err.Error()
		a.bumpScreen()
		return
	}
	shown := map[string]document.TransferredFileText{}
	for _, rel := range document.BoardFilePaths(latest) {
		view := a.boardFileView(latest, document.CanvasCard{Type: "file", File: rel})
		if view.missing {
			continue
		}
		shown[document.NormalizedReferenceKey(rel)] = document.TransferredFileText{
			Title: canvasFileDisplayTitle(rel),
			Text:  view.text,
		}
	}
	copyRefs := v.transferRefs == "copy"
	if _, err := document.TransferCanvasBoard(latest, dest.Path, copyRefs, shown); err != nil {
		v.status = "送れませんでした: " + err.Error()
		a.bumpScreen()
		return
	}
	move := v.transferMode == "move"
	v.modal = ""
	if move {
		a.trashBoard(source)
		v.status = fmt.Sprintf("「%s」を%sへ移動しました（元のボードはゴミ箱にあります）", source.Name, dest.Label)
	} else {
		v.status = fmt.Sprintf("「%s」を%sへコピーしました", source.Name, dest.Label)
	}
	a.bumpScreen()
}

func (a *application) canvasTransferModal(pal canvasColors,
	button func(string, bool, bool, bool) ui.Element, header func(string, string), footer func(func())) {
	v := &a.home.view
	header(fmt.Sprintf("「%s」を移動・コピー", v.modalBoard.Name), "")
	selectField := func(label, current string, menu func(*ui.Menu)) {
		ui.Column().Key("transfer:"+label).Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(pal.textSecondary))
			ui.ButtonBase().Key("select:"+label).Label(label).Tooltip(current).Style(s.Width(s.Fill), s.Height(36), s.Padding(0, 10), s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(pal.toolbarBorder), buttonRadius(4), s.Background(pal.titleBg)).
				PopoverMenuButton(menu).Children(func() {
				ui.Text(current).Style(s.FontSize(13), s.TextColor(pal.text), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0)).Role(ui.RoleNone)
				ui.Icon(canvasGlyphs["chevronDown"]).Style(s.Width(14), s.Height(14), s.TextColor(pal.textSecondary))
			})
		})
	}
	destLabel := ""
	for _, d := range v.transferDests {
		if samePath(d.Path, v.transferDest) {
			destLabel = d.Label
			break
		}
	}
	selectField("送り先", destLabel, func(m *ui.Menu) {
		for _, d := range v.transferDests {
			m.Item(d.Label).Radio(samePath(d.Path, v.transferDest)).OnClick(func() {
				v.transferDest = d.Path
				a.bumpScreen()
			})
		}
	})
	modeLabel := "コピー（元に残す）"
	if v.transferMode == "move" {
		modeLabel = "移動（元のボードはゴミ箱へ）"
	}
	selectField("方法", modeLabel, func(m *ui.Menu) {
		m.Item("コピー（元に残す）").Radio(v.transferMode == "copy").OnClick(func() {
			v.transferMode = "copy"
			a.bumpScreen()
		})
		m.Item("移動（元のボードはゴミ箱へ）").Radio(v.transferMode == "move").OnClick(func() {
			v.transferMode = "move"
			a.bumpScreen()
		})
	})
	if v.transferRefCount > 0 {
		refLabel := "送り先へ資料もコピーする"
		if v.transferRefs == "drop" {
			refLabel = "資料のカードを外す"
		}
		selectField(fmt.Sprintf("ボード上の資料（%d件）", v.transferRefCount), refLabel, func(m *ui.Menu) {
			m.Item("送り先へ資料もコピーする").Radio(v.transferRefs == "copy").OnClick(func() {
				v.transferRefs = "copy"
				a.bumpScreen()
			})
			m.Item("資料のカードを外す").Radio(v.transferRefs == "drop").OnClick(func() {
				v.transferRefs = "drop"
				a.bumpScreen()
			})
		})
	}
	footer(func() {
		button("キャンセル", false, false, false).OnClick(func() { v.modal = ""; a.bumpScreen() })
		button("実行", true, false, false).OnClick(a.submitBoardTransfer)
	})
}
