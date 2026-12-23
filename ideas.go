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

	s "github.com/egoist/mygo/style"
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

const (
	ideaInbox = "受信箱"
	ideaWork  = "この作品"
	ideaAll   = "すべて"
)

func (a *application) ideaTreeSection(disabled bool) {
	a.updateIdeas(false)
	var inbox int
	for _, post := range a.ideas.posts {
		if !post.Filed && post.Note == nil {
			inbox++
		}
	}
	const title = "投稿"
	ui.Column().Key("post tier").Style(s.Width(s.Fill)).Role(ui.RoleGroup).Label(title).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(31), s.Padding(0, 12), s.Gap(7), s.Align(s.Center)).Children(func() {
			panelIcon("idea", 14, panelTheme().secondary)
			ui.Text(title).Style(s.FontSize(12), s.FontWeight(690)).Role(ui.RoleHeading)
		})
		ui.ButtonBase().Key("idea stream").Role(ui.RoleTreeItem).Label(ideaPanelTitle).
			Style(s.Width(s.Fill), s.Height(28), s.NoShrink(true), s.Padding(0, 26, 0, 44), s.Gap(7), s.Align(s.Center), s.Justify(s.Start)).
			Disabled(disabled).Children(func() {
			ui.Text(ideaPanelTitle).Style(s.FontSize(12), s.Grow(1)).Role(ui.RoleNone)
			ui.Text(formatCount(inbox)).Label(fmt.Sprintf("受信箱に%d件", inbox)).
				Style(s.FontSize(10), s.TextColor(panelTheme().faint), s.SingleLine(true), s.NoShrink(true))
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
		*i = ideaPane{scope: scope, filter: ideaInbox}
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
	a.bumpDock()
	a.bumpPanels()
}

func (a *application) openQuickIdea() {
	if a.project == nil || a.navigationDisabled() || a.activeComposing() {
		return
	}
	a.updateIdeas(true)
	a.ideas.quick, a.ideas.quickFocus = true, true
	a.bumpModals()
}

func (a *application) revealIdea(id string) {
	a.openIdeas(ideaAll)
	a.ideas.query, a.ideas.reveal = "", id
	a.bumpPanels()
}

func (a *application) finishPost(err error) bool {
	a.updateIdeas(true)
	a.refreshOtherCanvasPosts()
	if err != nil {
		a.showToast(err.Error())
		a.bumpStatus()
	}
	a.bumpPanels()
	a.bumpScreen()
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
		if filter == ideaInbox && (post.Filed || post.Note != nil) ||
			filter == ideaWork && !ideaFromWork(post, work) ||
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

func ideaComposer(label string, body *string, height float32, focus, disabled bool, submit func()) {
	bodySig := bindField(body)
	ui.Column().Key("composer-"+label).Style(s.Gap(5), s.Padding(7), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(7), s.Background(s.Palette.Surface)).Children(func() {
		input := ui.TextArea(bodySig)
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 || disabled {
				return false
			}
			*body = k.Text()
			submit()
			bodySig.Set(*body)
			k.SetText(*body)
			return true
		})
		input.Label(label).Style(s.Height(height), s.Width(s.Fill), s.FontSize(13)).Disabled(disabled)
		if focus {
			input.AutoFocus()
		}
		ui.Button(label).Style(s.AlignSelf(s.End), s.Height(26), s.FontSize(12)).
			Disabled(func() bool { return disabled || strings.TrimSpace(bodySig.Get()) == "" }).
			OnClick(func() {
				submit()
				bodySig.Set(*body)
			})
	})
}

func (a *application) ideaCapture(disabled bool) {
	i := &a.ideas
	_, _, _, captureBg := a.ideaSurfaces()
	bodySig := bindField(&i.body)
	box := ui.Column().Key("idea capture")
	isWide := func() bool { return box.FocusWithin() || bodySig.Get() != "" }
	box.Style(
		s.Width(s.Fill),
		s.Radius(max(0, a.palette.def.radiusControl)),
		s.Background(captureBg),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Dynamic(func() s.Attr {
			if isWide() {
				return s.Of(s.Padding(8, 9, 9), s.Gap(6))
			}
			return s.Padding(6, 9)
		}),
		s.FocusWithin(s.BorderColor(s.Palette.Accent), s.Shadow(s.BoxShadow{Spread: 3, Color: s.Palette.Accent.Alpha(.28)})),
	)
	submit := func() {
		if a.addIdea(i.body, "") {
			i.body = ""
			bodySig.Set("")
		}
	}
	box.Children(func() {
		input := ui.TextAreaBase(bodySig).Placeholder("アイデアを書く…")
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 || disabled {
				return false
			}
			i.body = k.Text()
			submit()
			k.SetText(i.body)
			return true
		})
		input.Key("compose input").Style(
			s.Width(s.Fill),
			s.Height(func() float32 {
				if isWide() {
					return 49
				}
				return 22
			}),
			s.Padding(2, 0, 0, 22), s.FontSize(13), s.LineHeight(1.45),
		).Label("投稿").Disabled(disabled)

		ui.Box().Key("plus").Style(
			s.Position(s.Absolute),
			s.Top(func() float32 {
				if isWide() {
					return 12
				}
				return 10
			}),
			s.Left(10), s.Width(15), s.Height(15),
		).Children(func() {
			panelIcon("plus", 15, s.Palette.TextMuted)
		})
		ui.Show(isWide, func() {
			onAccent := s.Palette.AccentText
			if onAccent == (s.Color{}) {
				onAccent = s.Palette.Background
			}
			panelButton("投稿", 69, 28, false).Key("submit post").
				Disabled(func() bool { return disabled || strings.TrimSpace(bodySig.Get()) == "" }).
				Style(s.AlignSelf(s.End), s.Gap(6), s.Radius(a.palette.def.radiusBtn), s.Background(s.Palette.Accent)).Children(func() {
				panelIcon("plus", 14, onAccent)
				ui.Text("投稿").Style(s.FontSize(12), s.FontWeight(650), s.TextColor(onAccent)).Role(ui.RoleNone)
			}).OnClick(submit)
		})
	})
}

func (a *application) ideaListControls(disabled bool, querySig *ui.Signal[string]) {
	i := &a.ideas
	strongBorder := s.Palette.TextMuted.Alpha(.38)
	radius := a.palette.def.radiusBtn
	open := ui.NewSignal(i.query != "")
	var toggle ui.Element
	closeSearch := func() {
		i.query = ""
		querySig.Set("")
		open.Set(false)
		toggle.Focus()
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Align(s.Center)).Children(func() {
		ui.Row().Key("filters").Label("表示するアイデア").Role(ui.RoleGroup).
			Style(s.Gap(3), s.Grow(1), s.MinWidth(0), s.Wrap(true)).Children(func() {
			ui.Dynamic(func() {
				_ = a.ui.panels.Get()
				count := 0
				for _, post := range i.posts {
					if !post.Filed && post.Note == nil {
						count++
					}
				}
				for _, filter := range []string{ideaInbox, ideaWork, ideaAll} {
					if filter == ideaWork && i.work.Name == "" {
						continue
					}
					detail := ""
					if filter == ideaInbox && count != 0 {
						detail = formatCount(count)
					}
					btnStyle := []s.Attr{
						s.Radius(radius), s.Padding(0, 7), s.Gap(5), s.BorderWidth(1),
						s.BorderColor(s.Palette.Border.Alpha(0)),
						s.TextColor(s.Palette.TextMuted),
					}
					if i.filter == filter {
						btnStyle = append(btnStyle,
							s.Background(s.Palette.Accent.Alpha(.16)),
							s.BorderColor(s.Palette.Accent),
							s.TextColor(s.Palette.Text),
						)
					} else {
						btnStyle = append(btnStyle, s.Hover(s.BorderColor(strongBorder)))
					}
					tuiFrame := a.palette.def.tuiFrame
					if tuiFrame {
						btnStyle = []s.Attr{s.Radius(0), s.Padding(0, 3), s.BorderWidth(0), s.TextColor(s.Palette.TextMuted), s.Hover(s.TextColor(s.Palette.Text))}
						if i.filter == filter {
							btnStyle = append(btnStyle, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
						}
					}
					button := panelButton(filter, 0, 26, disabled).Key("filter-" + filter).Style(btnStyle...)
					button.AccessSelected(i.filter == filter).Children(func() {
						if tuiFrame {
							text := "[" + filter
							if detail != "" {
								text += " " + detail
							}
							ui.Text(text + "]").Style(s.FontSize(12)).Role(ui.RoleNone)
							return
						}
						ui.Text(filter).Style(s.FontSize(12)).Role(ui.RoleNone)
						if detail != "" {
							ui.Text(detail).Style(s.FontSize(12)).Role(ui.RoleNone)
						}
					}).OnClick(func() {
						i.filter = filter
						a.bumpPanels()
					})
				}
			})
		})
		label := func() string {
			if open.Get() {
				return "投稿検索を閉じる"
			}
			return "投稿検索を開く"
		}
		toggle = panelButton("投稿検索を開く", 28, 26, disabled).Key("toggle post search").
			Label(label).Tooltip(label).AccessSelected(open.Get).Style(
			buttonRadius(radius), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Hover(s.BorderColor(strongBorder)),
			s.Dynamic(func() s.Attr {
				if open.Get() {
					return s.Of(s.Background(s.Palette.Accent.Alpha(.16)), s.BorderColor(s.Palette.Accent))
				}
				return s.Of()
			}),
		).Children(func() {
			panelIcon("search", 13, s.Palette.TextMuted)
		}).OnClick(func() {
			if open.Peek() {
				closeSearch()
			} else {
				open.Set(true)
			}
		})
	})
	ui.Show(open.Get, func() {
		search := ui.Row().Key("post search").Style(
			s.Width(s.Fill), s.Height(26), s.NoShrink(true),
			s.Padding(0, 7), s.Gap(5), s.Align(s.Center),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(radius),
			s.FocusWithin(s.BorderColor(strongBorder)),
		)
		search.Children(func() {
			panelIcon("search", 12, s.Palette.TextMuted)
			searchInput := ui.TextInputBase(querySig)
			searchInput.Placeholder("検索")
			searchInput.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape {
					k.SetText("")
					closeSearch()
					return true
				}
				return false
			})
			searchInput.Label("投稿を検索").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.FontSize(12)).Disabled(disabled)
			if !disabled {
				searchInput.AutoFocus()
			}
		})
	})
}

func (a *application) ideaBaseColor() s.Color {
	if a.palette.def.sidebarBg != "" {
		return s.Hex(a.palette.def.sidebarBg)
	}
	return ui.Current().Theme().Background
}

func (a *application) ideaSurfaces() (ground, card, hovered, capture s.Color) {
	c := ui.Current()
	t := c.Theme()
	base := a.ideaBaseColor()
	if t.Dark {
		if a.palette.sidebarGrad != nil {
			ground = s.Hex("#000000").Alpha(.14)
		} else {
			ground = s.Hex("#000000").Alpha(.14).Over(base)
		}
		card = base
		hovered = s.Hex("#ffffff").Alpha(.05).Over(base)
		capture = s.Hex("#000000").Alpha(.16).Over(base)
		return ground, card, hovered, capture
	}
	if a.palette.sidebarGrad != nil {
		ground = s.Hex("#000000").Alpha(.024)
		card = s.Hex("#ffffff").Alpha(.55).Over(base)
		hovered = s.Hex("#ffffff").Alpha(.75).Over(base)
		capture = s.Hex("#000000").Alpha(.028).Over(base)
		return ground, card, hovered, capture
	}
	ground = s.Hex("#000000").Alpha(.022).Over(base)
	card = base
	hovered = s.Hex("#ffffff").Alpha(.45).Over(base)
	capture = s.Hex("#000000").Alpha(.028).Over(base)
	return ground, card, hovered, capture
}

func (a *application) ideaPanel(disabled bool) {
	i := &a.ideas
	type ideaPanelKey struct {
		scope  string
		errMsg string
	}
	panelKey := func() ideaPanelKey {
		_ = a.ui.panels.Get()
		a.updateIdeas(false)
		msg := ""
		if i.err != nil {
			msg = i.err.Error()
		}
		return ideaPanelKey{scope: i.scope, errMsg: msg}
	}
	ui.DynamicOn(panelKey, func(k ideaPanelKey) {
		if k.scope == "" {
			ui.Text("フォルダーを開くと投稿できます").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(12))
			return
		}
		if k.errMsg != "" {
			ui.Text(k.errMsg).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Padding(10))
			ui.Button("再読込").OnClick(func() {
				a.updateIdeas(true)
				a.bumpPanels()
			})
			return
		}
		querySig := bindFieldSynced(&i.query, a.ui.panels)
		ui.Column().Style(s.Padding(10, 14, 12), s.Gap(10), s.NoShrink(true), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			a.ideaListControls(disabled, querySig)
			a.ideaCapture(disabled)
		})
		ground, _, _, _ := a.ideaSurfaces()
		faintInk := s.Palette.TextMuted.Alpha(.78)
		ui.ScrollView().Key("posts").Style(s.Grow(1), s.MinHeight(0), s.Background(ground), s.Padding(4, 12, 18)).
			ScrollbarAxes(false, true).TrackScroll(a.scrollState("panel:ideas")).Children(func() {
			ui.Dynamic(func() {
				_ = a.ui.panels.Get()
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
				now := time.Now()
				q := querySig.Get()
				day := ""
				for _, row := range ideaRows(i.posts, i.work, i.filter, q) {
					if row.depth == 0 {
						if next := ideaDay(row.post.At, now); next != day {
							day = next
							ui.Text(day).Style(s.FontSize(11), s.TextColor(faintInk), s.Padding(14, 2, 0))
						}
					}
					a.ideaPost(row, q, disabled)
				}
			})
		})
	})
}

func (a *application) ideaPost(row ideaRow, query string, disabled bool) {
	i, post := &a.ideas, row.post
	store := i.store
	_, surface, hovered, _ := a.ideaSurfaces()
	strongBorder := s.Palette.TextMuted.Alpha(.38)
	faintInk := s.Palette.TextMuted.Alpha(.78)
	pinnedControls := i.reply == post.ID || i.edit == post.ID
	cardStyle := []s.Attr{
		s.AlignSelf(s.Stretch), s.MinWidth(0), s.Padding(10, 12), s.Gap(7),
		s.Margin(8, 0, 0, float32(min(row.depth, 3))*16),
		s.Radius(a.palette.def.radiusCard), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(surface),
		s.Hover(s.Background(hovered), s.BorderColor(strongBorder)),
		s.FocusWithin(s.Background(hovered), s.BorderColor(strongBorder)),
	}
	if pinnedControls {
		cardStyle = append(cardStyle, s.Background(hovered), s.BorderColor(strongBorder))
	}
	if row.context {
		cardStyle = append(cardStyle, s.Opacity(0.55))
	}
	revealed := post.ID == i.reveal
	if revealed {
		cardStyle = append(cardStyle, s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
		i.reveal = ""
	}
	card := ui.Column().Key("post-" + post.ID).Group().Style(cardStyle...)
	if row.depth > 0 {
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.H > 12 {
				p.Fill(ui.Rect{X: r.X - 9, Y: r.Y + 6, W: 2, H: r.H - 12}, strongBorder, 1)
			}
		})
	}
	if revealed {
		card.ScrollIntoView(ui.ScrollIntoViewOptions{})
	}
	card.Children(func() {
		if i.edit == post.ID {
			a.editIdeaBody(disabled)
		} else {
			ui.ButtonBase().Key("edit inline").Label(post.Body).Tooltip("投稿を編集").Style(s.Width(s.Fill), s.MinWidth(0), s.Justify(s.Start)).Disabled(disabled).Children(func() {
				ideaPostBody(post.Body, query)
			}).OnClick(func() { a.startIdeaEdit(post) })
		}
		ui.Row().Style(s.Width(s.Fill), s.GapX(8), s.GapY(2), s.Wrap(true), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Row().Key("post labels").Style(s.MinWidth(0), s.Height(24), s.Gap(8), s.Align(s.Center)).Children(func() {
				date, err := time.Parse(time.RFC3339, post.At)
				if err == nil {
					handleStyle := []s.Attr{s.FontSize(11), s.TextColor(s.Palette.TextMuted)}
					if !disabled {
						handleStyle = append(handleStyle, s.Cursor(s.CursorGrab))
					}
					handle := ui.Text(date.Local().Format("15:04")).Style(handleStyle...)
					if !disabled {
						handle.Drag(editor.PostTextDrop{ID: post.ID, Body: post.Body})
						a.dragToDetachedCanvas(handle)
					}
				}
				if post.Work != nil && i.filter != ideaWork && !ideaFromWork(post, i.work) {
					workStyle := []s.Attr{s.FontSize(11), s.TextColor(faintInk), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.MaxWidth(96)}
					if !disabled {
						workStyle = append(workStyle, s.Cursor(s.CursorGrab))
					}
					work := ui.Text(post.Work.Name).Style(workStyle...)
					if !disabled {
						work.Drag(editor.PostTextDrop{ID: post.ID, Body: post.Body})
						a.dragToDetachedCanvas(work)
					}
				}
				a.ideaPostTags(post, disabled)
			})
			controlsStyle := []s.Attr{s.Gap(4), s.NoShrink(true), s.Height(24), s.Align(s.Center)}
			if !pinnedControls {
				controlsStyle = append(controlsStyle, s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.FocusWithin(s.Opacity(1)))
			}
			controls := ui.Row().Key("post controls").Style(controlsStyle...)
			controls.Children(func() {
				if post.Note == nil && i.work.Name != "" {
					ideaAction("ノートにする", 80, disabled).Key("make note").OnClick(func() { a.askIdeaNote(post) })
				}
				panelIconButton("idea-reply", "返信", 24, 24, a.palette.def.radiusBtn, disabled, false).Key("reply").OnClick(func() {
					if i.reply == post.ID {
						i.reply = ""
					} else {
						i.reply, i.replyBody = post.ID, ""
						i.replyFocus = true
					}
					a.bumpPanels()
				})
				if post.Note == nil {
					label, icon := "受信箱から外す", "idea-file"
					if post.Filed {
						label, icon = "受信箱に戻す", "idea-return"
					}
					panelIconButton(icon, label, 24, 24, a.palette.def.radiusBtn, disabled, false).Key("file").
						OnClick(func() { a.finishPost(store.SetFiled(post, !post.Filed)) })
				}
				panelIconButton("idea-more", "その他の操作", 24, 24, a.palette.def.radiusBtn, disabled, false).Key("more").
					PopoverMenuButton(func(m *ui.Menu) {
						m.Item("削除").OnClick(func() {
							restore, err := store.Delete(post)
							if a.finishPost(err) {
								a.showToastAction("投稿を削除しました", "元に戻す", func() { a.finishPost(restore()) })
							}
						})
					})
			})
		})
		if i.reply == post.ID {
			focus := i.replyFocus
			i.replyFocus = false
			ideaComposer("返信を投稿", &i.replyBody, 60, focus, disabled, func() {
				if a.addIdea(i.replyBody, post.ID) {
					i.reply, i.replyBody = "", ""
					a.bumpPanels()
				}
			})
		}
	})
}

func (a *application) ideaPostTags(post document.Post, disabled bool) {
	i := &a.ideas
	tag := func(key, icon, name string, disabled bool) ui.Element {
		return ui.ButtonBase().Key(key).Label(name).Tooltip(name).Style(s.Height(22), s.MinWidth(0), s.MaxWidth(140), s.Padding(0, 3), s.Gap(3)).
			Disabled(disabled).Children(func() {
			panelIcon(icon, 12, panelTheme().secondary)
			ui.Text(name).Style(s.FontSize(11), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Role(ui.RoleNone)
		})
	}
	if post.Note != nil {
		target := i.noteTargets[*post.Note]
		name := filepath.Base(filepath.FromSlash(post.Note.Path))
		name = strings.TrimSuffix(name, filepath.Ext(name))
		if target[0] != "" && !samePath(target[0], i.scope) {
			name = filepath.Base(target[0]) + " / " + name
		}
		tag("open note", "file", name, disabled || target[1] == "").
			Tooltip("ノートを開く").OnClick(func() { a.openIdeaNote(target[0], target[1]) })
	}
	if places := i.boards[post.ID]; len(places) != 0 {
		first := places[0]
		label := first.board.Name
		if len(places) == 1 {
			tag("board", "canvas", label, disabled).Tooltip("ボードを開く").
				OnClick(func() { a.openIdeaBoard(first.board, first.card) })
		} else {
			tag("board", "canvas", fmt.Sprintf("%s ほか%d", label, len(places)-1), disabled).
				PopoverMenuButton(func(m *ui.Menu) {
					for _, place := range places {
						p := place
						m.Item(filepath.Base(p.board.Root) + " / " + p.board.Name).OnClick(func() {
							a.openIdeaBoard(p.board, p.card)
						})
					}
				})
		}
	}
}

func (a *application) startIdeaEdit(post document.Post) {
	i := &a.ideas
	i.edit, i.editBody, i.editBase, i.editFocused = post.ID, post.Body, post, false
	a.bumpPanels()
}

func (a *application) editIdeaBody(disabled bool) {
	i := &a.ideas
	save := func() {
		text := strings.TrimSpace(i.editBody)
		i.edit, i.editFocused = "", false
		if text != "" && text != i.editBase.Body && !a.finishPost(i.store.Edit(i.editBase, text, time.Now())) {
			i.body = strings.TrimSpace(i.body + "\n" + text)
		}
		a.bumpPanels()
	}
	editSig := bindField(&i.editBody)
	input := ui.TextAreaBase(editSig)
	input.Lines(3, 10)
	input.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeyEscape && k.Mods == 0 {
			i.edit, i.editFocused = "", false
			a.bumpPanels()
			return true
		}
		if k.Key == ui.KeyEnter && k.Mods == ui.Cmd {
			i.editBody = k.Text()
			save()
			return true
		}
		return false
	})
	input.Key("edit body").Label("投稿を編集").Style(
		s.FontSize(13.5), s.LineHeight(1.75), s.Padding(4, 6), s.Width(s.Fill),
		s.Background(s.Palette.Accent.Alpha(.14)), s.Radius(4),
	).Disabled(disabled).
		OnFocusLeave(func() {
			if i.edit != "" && !disabled {
				save()
			}
		})
	input.AutoFocus()
	end := len([]rune(i.editBody))
	input.SetTextSelection(end, end)
}

func ideaPostBody(body, query string) {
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
			spans = append(spans, ui.Span{Text: body[start:a]}, ui.Span{Text: body[a:b], Style: s.Background(s.Palette.Accent.Alpha(.28))})
			start = b
		}
		if len(spans) != 0 {
			spans = append(spans, ui.Span{Text: body[start:]})
			ui.Spans(spans).Style(s.FontSize(13.5), s.LineHeight(1.75), s.Width(s.Fill), s.MinWidth(0)).Role(ui.RoleNone)
			return
		}
	}
	ui.Text(body).Style(s.FontSize(13.5), s.LineHeight(1.75), s.Width(s.Fill), s.MinWidth(0)).Role(ui.RoleNone)
}

func ideaAction(label string, width float32, disabled bool) ui.Element {
	return panelButton(label, width, 24, disabled).Style(buttonRadius(4)).Children(func() {
		ui.Text(label).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.FontSize(10)).Role(ui.RoleNone)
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
	a.bumpModals()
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

func (a *application) ideasDialogs() {
	c := ui.Current()
	i := &a.ideas
	if i.quick {
		quickOpen := bindDialogOpen(&i.quick, func() {
			a.focusManuscript()
			a.bumpModals()
		})
		ui.Dialog(quickOpen, func(panel ui.Element) {
			panel.Key("quick idea")
			ui.Column().Style(s.Width(func() float32 { return min(450, max(0, c.Size().Get().Width-55)) })).Children(func() {
				focus := i.quickFocus
				i.quickFocus = false
				ideaComposer("投稿", &i.quickBody, 150, focus, false, func() {
					if a.addIdea(i.quickBody, "") {
						i.quick, i.quickBody = false, ""
						a.focusManuscript()
						a.bumpModals()
					}
				})
			})
		})
	}
	if i.noteOpen {
		noteOpen := bindDialogOpen(&i.noteOpen, a.bumpModals)
		ui.Dialog(noteOpen, func(panel ui.Element) {
			panel.Key("idea to note")
			nameSig := bindField(&i.noteName)
			ui.Column().Style(s.Width(func() float32 { return min(400, max(0, c.Size().Get().Width-55)) }), s.Gap(10)).Children(func() {
				ui.Text("ノートにする").Style(s.FontWeight(650))
				ui.Textf("%d件の投稿を素材フォルダーのノートにまとめます", len(i.notePosts)).Style(s.FontSize(12))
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
							a.bumpAll()
						})
						a.bumpAll()
					}
				}
				nameInput := ui.TextInput(nameSig)
				nameInput.OnSubmit(submit)
				nameInput.Label("ノート名").AutoFocus()
				ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(6)).Children(func() {
					ui.Button("キャンセル").OnClick(func() {
						i.noteOpen = false
						a.bumpModals()
					})
					ui.Button("ノートを作成").Disabled(func() bool { return strings.TrimSpace(nameSig.Get()) == "" }).OnClick(submit)
				})
			})
		})
	}
}
