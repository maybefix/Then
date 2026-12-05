package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/editor"
)

const ideaPanelTitle = "アイデア"

type ideaPane struct {
	scope, body, quickBody, query, filter string
	reply, replyBody, edit, editBody      string
	reveal                                string
	editBase                              document.Post
	editFocused                           bool
	quick, noteOpen                       bool
	quickFocus, replyFocus                bool
	noteName                              string
	notePosts                             []document.Post
	posts                                 []document.Post
	store                                 document.PostStore
	work                                  document.PostWork
	err                                   error
	noteTargets                           map[document.PostNote][2]string
	boards                                map[string][]ideaBoardPlace
}

var ideaFilters = []string{"受信箱", "すべて", "この作品"}

func (a *application) ideaTreeSection(c *ui.Context, disabled bool) {
	a.updateIdeas(false)
	var inbox int
	for _, post := range a.ideas.posts {
		if !post.Filed && post.Note == nil {
			inbox++
		}
	}
	const title = "投稿"
	ui.Column(c.Key("post tier")).FillWidth().Role(ui.RoleGroup).Label(title).Children(func() {
		ui.Row(c).FillWidth().Height(31).Padding(0, 12).Gap(7).AlignItems(ui.Center).Children(func() {
			panelIcon(c, "idea", 14, panelTheme(c).secondary)
			ui.Text(c, title).FontSize(12).FontWeight(690).Role(ui.RoleHeading)
		})
		ui.ButtonBase(c.Key("idea stream")).Role(ui.RoleTreeItem).Label(ideaPanelTitle).
			FillWidth().Height(28).Shrink(0).Padding(0, 26, 0, 44).Gap(7).AlignItems(ui.Center).Justify(ui.Start).
			Disabled(disabled).Children(func() {
			ui.Text(c, ideaPanelTitle).FontSize(12).Grow(1).Role(ui.RoleNone)
			ui.Text(c, formatCount(inbox)).Label(fmt.Sprintf("受信箱に%d件", inbox)).
				FontSize(10).TextColor(panelTheme(c).faint).SingleLine().Shrink(0)
		}).OnClick(func() { a.openIdeas("") })
	})
}

func (a *application) migrateWorkspaceIdeas(project *document.Project) string {
	roots := []string{project.Path}
	if samePath(project.Path, project.LibraryRoot) {
		works, err := document.LibraryProjectPaths(project.Path)
		if err != nil {
			return "旧 Idea の作品一覧を読み込めませんでした"
		}
		roots = append(roots, works...)
	}
	var failure error
	var migrated bool
	rootChanged := false
	for _, root := range roots {
		changed, err := document.MigrateWorkspaceIdeas(root, a.now())
		if err != nil {
			failure = err
			continue
		}
		if changed && samePath(root, project.Path) {
			rootChanged = true
		}
		migrated = migrated || changed
	}
	if profile := a.state.extra["profileSnippets"]; len(profile) != 0 && project.LibraryRoot != "" {
		changed, err := document.MigrateProfileIdeas(project.LibraryRoot, profile, a.now())
		if err != nil {
			failure = err
		} else if changed {
			delete(a.state.extra, "profileSnippets")
			a.saveState()
			rootChanged = rootChanged || samePath(project.Path, project.LibraryRoot)
			migrated = true
		}
	}
	if rootChanged {
		if updated, err := a.readWorkspace(project.Path); err == nil {
			*project = *updated
		} else {
			failure = err
		}
	}
	if migrated {
		a.ideas.scope = ""
	}
	if failure != nil {
		return "旧 Idea を投稿とノートに移せませんでした • " + failure.Error()
	}
	if migrated {
		return "Idea を投稿とノートに移しました"
	}
	return ""
}

func (a *application) updateIdeas(force bool) {
	scope := ""
	if a.project != nil {
		scope = a.project.Path
	}
	i := &a.ideas
	if scope != i.scope {
		*i = ideaPane{scope: scope, filter: ideaFilters[0]}
		force = true
	}
	if !force || scope == "" {
		return
	}
	store := document.NewPostStore(scope)
	i.store = store
	i.posts, i.work, i.err = store.Load()
	i.boards = nil
	i.noteTargets = map[document.PostNote][2]string{}
	for _, post := range i.posts {
		if post.Note != nil {
			if _, known := i.noteTargets[*post.Note]; !known {
				root, path := store.ResolveNote(*post.Note)
				i.noteTargets[*post.Note] = [2]string{root, path}
			}
		}
	}
}

func (a *application) openIdeas(filter string) {
	if a.project == nil || a.navigationDisabled() {
		return
	}
	a.openPanel(&a.panels.ideas)
	if filter != "" {
		a.ideas.filter = filter
	}
}

func (a *application) openQuickIdea() {
	if a.project == nil || a.navigationDisabled() || a.activeComposing() {
		return
	}
	a.updateIdeas(true)
	a.ideas.quick, a.ideas.quickFocus = true, true
}

func (a *application) revealIdea(id string) {
	a.openIdeas(ideaFilters[1])
	a.ideas.query, a.ideas.reveal = "", id
}

func (a *application) finishPost(err error) bool {
	a.updateIdeas(true)
	a.refreshOtherCanvasPosts()
	if err != nil {
		a.showToast(err.Error())
	}
	return err == nil
}

func (a *application) addIdea(body, reply string) bool {
	if strings.TrimSpace(body) == "" || a.ideas.scope == "" {
		return false
	}
	store := a.ideas.store
	return a.finishPost(store.Add(body, reply, time.Now()))
}

type ideaRow struct {
	post    document.Post
	depth   int
	context bool
}

func postNewest(a, b document.Post) int {
	at, errA := time.Parse(time.RFC3339, a.At)
	bt, errB := time.Parse(time.RFC3339, b.At)
	if errA == nil && errB == nil && !at.Equal(bt) {
		return bt.Compare(at)
	}
	return cmp.Compare(b.ID, a.ID)
}

func ideaFromWork(post document.Post, work document.PostWork) bool {
	return post.Work != nil && work.Name != "" &&
		(post.Work.ID != "" && post.Work.ID == work.ID || post.Work.Name == work.Name)
}

func ideaRows(posts []document.Post, work document.PostWork, filter, query string) []ideaRow {
	byID := map[string]document.Post{}
	shown, matched := map[string]bool{}, map[string]bool{}
	query = strings.ToLower(query)
	for _, post := range posts {
		byID[post.ID] = post
	}
	for _, post := range posts {
		if filter == ideaFilters[0] && (post.Filed || post.Note != nil) ||
			filter == ideaFilters[2] && !ideaFromWork(post, work) ||
			strings.TrimSpace(query) != "" && !strings.Contains(strings.ToLower(post.Body), query) {
			continue
		}
		matched[post.ID] = true
		for ancestor := post; ancestor.ID != "" && !shown[ancestor.ID]; ancestor = byID[ancestor.ReplyTo] {
			shown[ancestor.ID] = true
		}
	}
	children := map[string][]document.Post{}
	ordered := slices.Clone(posts)
	slices.SortFunc(ordered, postNewest)
	for j := len(ordered) - 1; j >= 0; j-- {
		post := ordered[j]
		if shown[post.ID] && post.ReplyTo != post.ID && shown[post.ReplyTo] {
			children[post.ReplyTo] = append(children[post.ReplyTo], post)
		}
	}
	seen := map[string]bool{}
	var rows []ideaRow
	var visit func(document.Post, int)
	visit = func(post document.Post, depth int) {
		if seen[post.ID] {
			return
		}
		seen[post.ID] = true
		rows = append(rows, ideaRow{post, depth, !matched[post.ID]})
		for _, child := range children[post.ID] {
			visit(child, depth+1)
		}
	}
	for _, post := range ordered {
		if shown[post.ID] && (!shown[post.ReplyTo] || post.ReplyTo == post.ID) {
			visit(post, 0)
		}
	}
	for _, post := range ordered {
		if shown[post.ID] {
			visit(post, 0)
		}
	}
	return rows
}

func ideaDay(at string, now time.Time) string {
	date, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return ""
	}
	date = date.In(now.Location())
	switch day := date.Format("2006-01-02"); day {
	case now.Format("2006-01-02"):
		return "今日"
	case now.AddDate(0, 0, -1).Format("2006-01-02"):
		return "昨日"
	}
	if date.Year() != now.Year() {
		return date.Format("2006年1月2日")
	}
	return date.Format("1月2日")
}

func ideaComposer(c *ui.Context, label string, body *string, height float32, focus, disabled bool, submit func()) {
	t := c.Theme()
	ui.Column(c).Gap(5).Padding(7).Border(1, t.Border).Radius(7).Background(t.Surface).Children(func() {
		input := ui.TextArea(c, body).Label(label).Height(height).FillWidth().FontSize(13).Disabled(disabled)
		if focus {
			input.Focus()
		}
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 || disabled {
				return false
			}
			*body = k.Text()
			submit()
			k.SetText(*body)
			return true
		})
		ui.Button(c, label).AlignSelf(ui.End).Height(26).FontSize(12).Disabled(disabled || strings.TrimSpace(*body) == "").OnClick(submit)
	})
}

func (a *application) ideaCapture(c *ui.Context, disabled bool) {
	i, t := &a.ideas, c.Theme()
	_, _, _, captureBg := a.ideaSurfaces(c)
	box := ui.Column(c).FillWidth().Radius(max(0, a.palette.def.radiusControl)).
		Background(captureBg).Border(1, t.Border)
	focused := box.FocusWithin()
	wide := focused || i.body != ""
	height, iconY := float32(22), float32(10)
	if wide {
		box.Padding(8, 9, 9).Gap(6)
		height, iconY = 49, 12
	} else {
		box.Padding(6, 9)
	}
	if focused {
		box.BorderColor(t.Accent).Shadow(0, 0, 0, 3, t.Accent.Alpha(.28))
	}
	submit := func() {
		if a.addIdea(i.body, "") {
			i.body = ""
		}
	}
	box.Children(func() {
		ui.TextAreaBase(c.Key("compose input"), &i.body).FillWidth().Height(height).
			Padding(2, 0, 0, 22).FontSize(13).LineHeight(1.6).Label("投稿").Disabled(disabled).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods != 0 || disabled {
					return false
				}
				i.body = k.Text()
				submit()
				k.SetText(i.body)
				return true
			})
		ui.Box(c.Key("plus")).Absolute().Top(iconY).Left(10).Size(15, 15).Children(func() {
			panelIcon(c, "plus", 15, t.TextMuted)
		})
		if wide {
			onAccent := t.AccentText
			if onAccent == (ui.Color{}) {
				onAccent = t.Background
			}
			panelButton(c.Key("send"), "投稿", 69, 28, disabled || strings.TrimSpace(i.body) == "").
				AlignSelf(ui.End).Gap(6).Radius(a.palette.def.radiusBtn).Background(t.Accent).Children(func() {
				panelIcon(c, "plus", 14, onAccent)
				ui.Text(c, "投稿").FontSize(12).FontWeight(650).TextColor(onAccent).Role(ui.RoleNone)
			}).OnClick(submit)
		}
	})
}

func (a *application) ideaFiltersRow(c *ui.Context, disabled bool) {
	i, t := &a.ideas, c.Theme()
	strongBorder := t.TextMuted.Alpha(.38)
	faintInk := t.TextMuted.Alpha(.78)
	radius := a.palette.def.radiusBtn
	count := 0
	for _, post := range i.posts {
		if !post.Filed && post.Note == nil {
			count++
		}
	}
	ui.Row(c).FillWidth().GapX(8).GapY(6).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Row(c.Key("filters")).Gap(6).Shrink(0).Children(func() {
			for n, filter := range ideaFilters {
				if n == 2 && i.work.Name == "" {
					continue
				}
				width, detail := [...]float32{57, 57, 69}[n], ""
				if n == 0 && count != 0 {
					detail = formatCount(count)
					width += 5 + 7*float32(len(detail))
				}
				ink := t.TextMuted
				button := panelButton(c.Key(filter), filter, width, 26, disabled).Radius(radius).Gap(5).Border(1, t.Border)
				if i.filter == filter {
					ink = t.Text
					button.Background(t.Accent.Alpha(.16)).BorderColor(t.Accent)
				} else if button.Hovered() {
					button.BorderColor(strongBorder)
				}
				button.AccessSelected(i.filter == filter).Children(func() {
					ui.Text(c, filter).FontSize(12).TextColor(ink).Role(ui.RoleNone)
					if detail != "" {
						ui.Text(c, detail).FontSize(12).TextColor(ink).Role(ui.RoleNone)
					}
				}).OnClick(func() { i.filter = filter })
			}
		})
		search := ui.Row(c.Key("post search")).Width(96).MinWidth(96).Height(26).Grow(1).Shrink(0).
			Padding(0, 7).Gap(5).AlignItems(ui.Center).Border(1, t.Border).Radius(radius)
		if search.FocusWithin() {
			search.BorderColor(strongBorder)
		}
		search.Children(func() {
			panelIcon(c, "search", 12, faintInk)
			ui.TextInputBase(c, &i.query).Label("投稿を検索").Placeholder("検索").Grow(1).MinWidth(0).FillHeight().
				FontSize(12).Disabled(disabled).OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape && k.Text() != "" {
					i.query = ""
					k.SetText("")
					return true
				}
				return false
			})
		})
	})
}

func (a *application) ideaBaseColor(c *ui.Context) ui.Color {
	if a.palette.def.sidebarBg != "" {
		return ui.Hex(a.palette.def.sidebarBg)
	}
	return c.Theme().Background
}

func (a *application) ideaSurfaces(c *ui.Context) (ground, card, hovered, capture ui.Color) {
	t := c.Theme()
	base := a.ideaBaseColor(c)
	if t.Dark {
		if a.palette.sidebarGrad != nil {
			ground = ui.Hex("#ffffff").Alpha(.02)
		} else {
			ground = ui.Hex("#ffffff").Alpha(.025).Over(base)
		}
		card = ui.Hex("#ffffff").Alpha(.06).Over(base)
		hovered = ui.Hex("#ffffff").Alpha(.095).Over(base)
		capture = ui.Hex("#ffffff").Alpha(.045).Over(base)
		return ground, card, hovered, capture
	}
	if a.palette.sidebarGrad != nil {
		ground = ui.Hex("#000000").Alpha(.02)
	} else {
		ground = base.Alpha(.65).Over(t.Surface)
	}
	card = t.Surface
	hovered = ui.Hex("#ffffff").Alpha(.6).Over(t.Surface)
	capture = ui.Hex("#000000").Alpha(.025).Over(base)
	return ground, card, hovered, capture
}

func (a *application) ideaPanel(c *ui.Context, disabled bool) {
	i := &a.ideas
	a.updateIdeas(false)
	t := c.Theme()
	if i.scope == "" {
		ui.Text(c, "フォルダを開くと投稿できます").FontSize(12).TextColor(t.TextMuted).Padding(12)
		return
	}
	if i.err != nil {
		ui.Text(c, i.err.Error()).FontSize(12).TextColor(t.Danger).Padding(10)
		ui.Button(c, "再読込").OnClick(func() { a.updateIdeas(true) })
		return
	}
	if i.boards == nil {
		i.boards = map[string][]ideaBoardPlace{}
		for _, board := range i.store.PostBoards() {
			seen := map[string]bool{}
			for _, card := range board.Cards {
				if card.Type == "post" && card.Post != "" && !seen[card.Post] {
					i.boards[card.Post] = append(i.boards[card.Post], ideaBoardPlace{board, card.ID})
					seen[card.Post] = true
				}
			}
		}
	}
	ui.Column(c).Padding(10, 14, 12).Gap(10).Shrink(0).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
		a.ideaCapture(c.Key("post"), disabled)
		a.ideaFiltersRow(c, disabled)
	})
	now := time.Now()
	ground, _, _, _ := a.ideaSurfaces(c)
	faintInk := t.TextMuted.Alpha(.78)
	ui.Scroll(c.Key("posts")).Grow(1).MinHeight(0).Padding(4, 12, 18).Background(ground).
		ScrollbarAxes(false, true).Children(func() {
		day := ""
		for _, row := range ideaRows(i.posts, i.work, i.filter, i.query) {
			if row.depth == 0 {
				if next := ideaDay(row.post.At, now); next != day {
					day = next
					ui.Text(c, day).FontSize(11).TextColor(faintInk).Padding(14, 2, 0)
				}
			}
			a.ideaPost(c.Key(row.post.ID), row, disabled)
		}
	})
}

func (a *application) ideaPost(c *ui.Context, row ideaRow, disabled bool) {
	i, post, t := &a.ideas, row.post, c.Theme()
	store := i.store
	_, surface, hovered, _ := a.ideaSurfaces(c)
	strongBorder := t.TextMuted.Alpha(.38)
	faintInk := t.TextMuted.Alpha(.78)
	card := ui.Column(c).AlignSelf(ui.Stretch).MinWidth(0).Padding(10, 12).Gap(7).
		Margin(8, 0, 0, float32(min(row.depth, 3))*16).Radius(a.palette.def.radiusCard).Border(1, t.Border).Background(surface)
	showControls := card.Hovered() || card.FocusWithin() || i.reply == post.ID || i.edit == post.ID
	if showControls {
		card.Background(hovered).BorderColor(strongBorder)
	}
	if row.depth > 0 {
		card.BorderWidth(1, 1, 1, 2).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + 5, W: 2, H: r.H - 10}, strongBorder, 0)
		})
	}
	if row.context {
		card.Opacity(.55)
	}
	if post.ID == i.reveal {
		card.Border(1, t.Accent).ScrollIntoView()
		i.reveal = ""
	}
	card.Children(func() {
		if i.edit == post.ID {
			a.editIdeaBody(c.Key("edit body"), disabled)
		} else {
			ui.ButtonBase(c.Key("edit inline")).Label(post.Body).Tooltip("投稿を編集").FillWidth().MinWidth(0).
				Justify(ui.Start).Disabled(disabled).Children(func() {
				ideaPostBody(c, post.Body, i.query)
			}).OnClick(func() { a.startIdeaEdit(post) })
		}
		ui.Row(c).FillWidth().GapX(8).GapY(2).Wrap().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("post labels")).MinWidth(0).Height(24).Gap(8).AlignItems(ui.Center).Children(func() {
				date, err := time.Parse(time.RFC3339, post.At)
				if err == nil {
					handle := ui.Text(c, date.Local().Format("15:04")).FontSize(11).TextColor(t.TextMuted)
					if !disabled {
						handle.Cursor(ui.CursorGrab).Drag(editor.PostTextDrop{ID: post.ID, Body: post.Body})
						a.dragToDetachedCanvas(handle)
					}
				}
				if post.Work != nil && i.filter != ideaFilters[2] && !ideaFromWork(post, i.work) {
					work := ui.Text(c, post.Work.Name).FontSize(11).TextColor(faintInk).
						SingleLine().Ellipsis("…").MinWidth(0).MaxWidth(96)
					if !disabled {
						work.Cursor(ui.CursorGrab).Drag(editor.PostTextDrop{ID: post.ID, Body: post.Body})
						a.dragToDetachedCanvas(work)
					}
				}
				a.ideaPostTags(c, post, disabled)
			})
			controls := ui.Row(c.Key("post controls")).Gap(4).Shrink(0).Height(24).AlignItems(ui.Center)
			if !showControls && !controls.FocusWithin() {
				controls.Opacity(0)
			}
			controls.Children(func() {
				if post.Note == nil && i.work.Name != "" {
					ideaAction(c.Key("note"), "ノートにする", 80, disabled).OnClick(func() { a.askIdeaNote(post) })
				}
				panelIconButton(c.Key("reply"), "idea-reply", "返信", 24, 24, a.palette.def.radiusBtn, disabled, false).OnClick(func() {
					if i.reply == post.ID {
						i.reply = ""
					} else {
						i.reply, i.replyBody = post.ID, ""
						i.replyFocus = true
					}
				})
				if post.Note == nil {
					label, icon := "受信箱から外す", "idea-file"
					if post.Filed {
						label, icon = "受信箱に戻す", "idea-return"
					}
					panelIconButton(c.Key("file"), icon, label, 24, 24, a.palette.def.radiusBtn, disabled, false).
						OnClick(func() { a.finishPost(store.SetFiled(post, !post.Filed)) })
				}
				panelIconButton(c.Key("more"), "idea-more", "その他の操作", 24, 24, a.palette.def.radiusBtn, disabled, false).
					PopoverMenuButton(func(m *ui.Menu) {
						if m.Item("削除").Chosen() {
							restore, err := store.Delete(post)
							if a.finishPost(err) {
								a.showToastAction("投稿を削除しました", "元に戻す", func() { a.finishPost(restore()) })
							}
						}
					})
			})
		})
		if i.reply == post.ID {
			focus := i.replyFocus
			i.replyFocus = false
			ideaComposer(c.Key("reply composer"), "返信を投稿", &i.replyBody, 60, focus, disabled, func() {
				if a.addIdea(i.replyBody, post.ID) {
					i.reply, i.replyBody = "", ""
				}
			})
		}
	})
}

func (a *application) ideaPostTags(c *ui.Context, post document.Post, disabled bool) {
	i := &a.ideas
	tag := func(c *ui.Context, icon, name string, disabled bool) ui.Element {
		return ui.ButtonBase(c).Label(name).Tooltip(name).Height(22).MinWidth(0).MaxWidth(140).Padding(0, 3).Gap(3).
			Disabled(disabled).Children(func() {
			panelIcon(c, icon, 12, panelTheme(c).secondary)
			ui.Text(c, name).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Role(ui.RoleNone)
		})
	}
	if post.Note != nil {
		target := i.noteTargets[*post.Note]
		name := filepath.Base(filepath.FromSlash(post.Note.Path))
		name = strings.TrimSuffix(name, filepath.Ext(name))
		if target[0] != "" && !samePath(target[0], i.scope) {
			name = filepath.Base(target[0]) + " / " + name
		}
		tag(c.Key("open note"), "file", name, disabled || target[1] == "").
			Tooltip("ノートを開く").OnClick(func() { a.openIdeaNote(target[0], target[1]) })
	}
	if places := i.boards[post.ID]; len(places) != 0 {
		first := places[0]
		label := first.board.Name
		if len(places) == 1 {
			tag(c.Key("board"), "canvas", label, disabled).Tooltip("ボードを開く").
				OnClick(func() { a.openIdeaBoard(first.board, first.card) })
		} else {
			tag(c.Key("board"), "canvas", fmt.Sprintf("%s ほか%d", label, len(places)-1), disabled).
				PopoverMenuButton(func(m *ui.Menu) {
					for _, place := range places {
						if m.Item(filepath.Base(place.board.Root) + " / " + place.board.Name).Chosen() {
							a.openIdeaBoard(place.board, place.card)
						}
					}
				})
		}
	}
}

func (a *application) startIdeaEdit(post document.Post) {
	i := &a.ideas
	i.edit, i.editBody, i.editBase, i.editFocused = post.ID, post.Body, post, false
}

func (a *application) editIdeaBody(c *ui.Context, disabled bool) {
	i := &a.ideas
	save := func() {
		text := strings.TrimSpace(i.editBody)
		i.edit, i.editFocused = "", false
		if text != "" && text != i.editBase.Body && !a.finishPost(i.store.Edit(i.editBase, text, time.Now())) {
			i.body = strings.TrimSpace(i.body + "\n" + text)
		}
	}
	input := ui.TextAreaBase(c, &i.editBody).Label("投稿を編集").FontSize(13.5).LineHeight(1.75).
		Lines(3, 10).Padding(4, 6).FillWidth().Disabled(disabled).Background(c.Theme().Accent.Alpha(.14)).Radius(4)
	if !i.editFocused {
		input.Focus().SetTextSelection(len([]rune(i.editBody)), len([]rune(i.editBody)))
	}
	if input.Focused() {
		i.editFocused = true
	} else if i.editFocused && !disabled {
		save()
	}
	input.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeyEscape && k.Mods == 0 {
			i.edit, i.editFocused = "", false
			return true
		}
		if k.Key == ui.KeyEnter && k.Mods == ui.Cmd {
			i.editBody = k.Text()
			save()
			return true
		}
		return false
	})
}

func ideaPostBody(c *ui.Context, body, query string) {
	haystack, needle := strings.ToLower(body), strings.ToLower(query)
	if strings.TrimSpace(needle) != "" && len(haystack) == len(body) {
		var spans []ui.Span
		start := 0
		for {
			offset := strings.Index(haystack[start:], needle)
			if offset < 0 {
				break
			}
			a, b := start+offset, start+offset+len(needle)
			if !utf8.RuneStart(body[a]) || b != len(body) && !utf8.RuneStart(body[b]) ||
				strings.ToLower(body[a:b]) != needle {
				break
			}
			spans = append(spans, ui.Span{Text: body[start:a]}, ui.Span{Text: body[a:b], Background: c.Theme().Accent.Alpha(.28)})
			start = b
		}
		if len(spans) != 0 {
			spans = append(spans, ui.Span{Text: body[start:]})
			ui.RichText(c, spans...).FontSize(13.5).LineHeight(1.75).FillWidth().MinWidth(0).Role(ui.RoleNone)
			return
		}
	}
	ui.Text(c, body).FontSize(13.5).LineHeight(1.75).FillWidth().MinWidth(0).Role(ui.RoleNone)
}

func ideaAction(c *ui.Context, label string, width float32, disabled bool) ui.Element {
	return panelButton(c, label, width, 24, disabled).Radius(4).Children(func() {
		ui.Text(c, label).SingleLine().Ellipsis("…").MinWidth(0).FontSize(10).Role(ui.RoleNone)
	})
}

func (a *application) askIdeaNote(head document.Post) {
	i := &a.ideas
	picked := map[string]bool{head.ID: true}
	for changed := true; changed; {
		changed = false
		for _, post := range i.posts {
			if post.Note == nil && picked[post.ReplyTo] && !picked[post.ID] {
				picked[post.ID], changed = true, true
			}
		}
	}
	i.notePosts = nil
	for _, post := range i.posts {
		if picked[post.ID] {
			i.notePosts = append(i.notePosts, post)
		}
	}
	slices.SortFunc(i.notePosts, func(a, b document.Post) int { return postNewest(b, a) })
	first, _, _ := strings.Cut(strings.TrimSpace(head.Body), "\n")
	first = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) {
			return -1
		}
		return r
	}, first)
	name := []rune(strings.TrimSpace(strings.TrimLeft(first, "#>-*+・ .")))
	i.noteName = string(name[:min(len(name), 20)])
	i.noteOpen = true
}

func (a *application) openIdeaNote(root, path string) {
	if a.project == nil || path == "" || a.navigationDisabled() {
		return
	}
	if samePath(a.project.Path, root) {
		a.openPath(path, nil)
		return
	}
	if project, err := a.readWorkspace(root); err == nil {
		a.enterProject(project, "", false)
		a.openPath(path, nil)
	} else {
		a.showToast(err.Error())
	}
}

func (a *application) ideasDialogs(c *ui.Context) {
	i := &a.ideas
	width, _ := c.Size()
	wasQuick := i.quick
	ui.Modal(c.Key("quick idea"), &i.quick, func() {
		ui.Column(c).Width(min(450, max(0, width-55))).Children(func() {
			focus := i.quickFocus
			i.quickFocus = false
			ideaComposer(c, "投稿", &i.quickBody, 150, focus, false, func() {
				if a.addIdea(i.quickBody, "") {
					i.quick, i.quickBody = false, ""
				}
			})
		})
	})
	if wasQuick && !i.quick {
		a.focusManuscript()
	}
	ui.Modal(c.Key("idea to note"), &i.noteOpen, func() {
		ui.Column(c).Width(min(400, max(0, width-55))).Gap(10).Children(func() {
			ui.Text(c, "ノートにする").FontWeight(650)
			ui.Text(c, fmt.Sprintf("%d件の投稿を素材フォルダのノートにまとめます", len(i.notePosts))).FontSize(12)
			submit := func() {
				if strings.TrimSpace(i.noteName) == "" {
					return
				}
				store := i.store
				var paragraphs []string
				for _, post := range i.notePosts {
					paragraphs = append(paragraphs, strings.TrimSpace(post.Body))
				}
				name := strings.TrimSpace(i.noteName)
				if strings.EqualFold(filepath.Ext(name), ".md") {
					name = strings.TrimSuffix(name, filepath.Ext(name))
				}
				path, undo, err := store.MakeNote(i.notePosts, i.noteName, "# "+name+"\n\n"+strings.Join(paragraphs, "\n\n")+"\n")
				if a.finishPost(err) {
					i.noteOpen = false
					a.refreshProject()
					a.invalidateTreeData()
					a.links.refresh = true
					trash := a.appTrash()
					a.showToastAction("ノート「"+filepath.Base(path)+"」を作りました", "元に戻す", func() {
						canTrash := true
						for _, tab := range a.tabs {
							if samePath(tab.file.Path, path) && (tab.editor.Dirty() || tab.save.autosaving || a.saving == tab || tab.editor.Composing()) {
								canTrash = false
							}
						}
						if a.finishPost(undo(canTrash, trash)) {
							if _, err := os.Stat(path); os.IsNotExist(err) {
								for _, tab := range slices.Clone(a.tabs) {
									if samePath(tab.file.Path, path) {
										a.removeTab(tab)
									}
								}
							}
						}
						a.refreshProject()
						a.invalidateTreeData()
						a.links.refresh = true
					})
				}
			}
			ui.TextInput(c, &i.noteName).Label("ノート名").AutoFocus().OnShortcut(0, ui.KeyEnter, submit)
			ui.Row(c).AlignItems(ui.Center).Justify(ui.End).Gap(6).Children(func() {
				ui.Button(c, "キャンセル").OnClick(func() { i.noteOpen = false })
				ui.Button(c, "ノートを作成").Disabled(strings.TrimSpace(i.noteName) == "").OnClick(submit)
			})
		})
	})
}
