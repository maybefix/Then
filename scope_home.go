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

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
	"thennative/internal/notation"
)

const scopeHomeEmpty = "開いている文書はありません。"

var workStatuses = []struct{ key, label string }{
	{"planning", "構想中"}, {"writing", "執筆中"}, {"revising", "推敲中"}, {"done", "完了"}, {"paused", "休止"},
}
var workSortLabels = []string{"更新日", "作品名", "字数"}

type recentManuscript struct {
	document.ProjectEntry
	modified time.Time
}

type libraryWork struct {
	path, name string
	info       document.WorkInfo
	chars      int
	modified   time.Time
	progress   [4]int
}

type workDialog struct {
	open               bool
	path, name, status string
	summary, err       string
}

type scopeHomeState struct {
	recent                    []recentManuscript
	works                     []libraryWork
	work                      workDialog
	canvas, table, createOpen bool
	query, filter, order      string
	createName, createErr     string
	boards                    []document.CanvasBoardInfo
	trashedBoards             []document.TrashedBoard
	board                     *document.CanvasBoardInfo
	boardSelected             string
	boardSelection            map[string]bool
	boardUndo, boardRedo      []boardHistory
	boardEdge                 string
	boardFirst                string
	boardFrom                 string
	view                      canvasViewState
	boardEdgeDraft            string
	boardOwner                *application
	boardOutline              bool
	boardOutlineFile          string
	detachedBoard             *detachedCanvas
}

func (a *application) scopeName() string {
	if samePath(a.project.Path, a.project.LibraryRoot) {
		return cmpOr(a.libraryDisplayName, a.project.Name)
	}
	return a.project.Name
}

func projectRecent(project *document.Project, limit int) []recentManuscript {
	var result []recentManuscript
	for _, entry := range project.TextFiles() {
		if info, err := os.Stat(entry.Path); err == nil && info.Mode().IsRegular() {
			result = append(result, recentManuscript{entry, info.ModTime()})
		}
	}
	slices.SortStableFunc(result, func(a, b recentManuscript) int { return b.modified.Compare(a.modified) })
	return result[:min(limit, len(result))]
}

func (a *application) refreshScopeHome() {
	if a.project == nil {
		return
	}
	if !samePath(a.project.Path, a.project.LibraryRoot) {
		a.home.recent = projectRecent(a.project, 5)
		a.bumpScreen()
		return
	}
	paths, err := document.LibraryProjectPaths(a.project.Path)
	if err != nil {
		a.status = err.Error()
		return
	}
	works := make([]libraryWork, 0, len(paths))
	for _, path := range paths {
		info, progress, _ := document.ReadWork(path)
		work := libraryWork{path: path, name: filepath.Base(path), info: info}
		if project, err := document.ReadProject(path); err == nil {
			for _, entry := range project.TextFiles() {
				if stat, err := os.Stat(entry.Path); err == nil && stat.ModTime().After(work.modified) {
					work.modified = stat.ModTime()
				}
				if project.Materials != nil && within(entry.Path, project.Materials.Path) {
					continue
				}
				relative, _ := filepath.Rel(path, entry.Path)
				switch progress[strings.ToLower(filepath.ToSlash(relative))] {
				case "archived":
				case "done":
					work.progress[0]++
				case "revising":
					work.progress[1]++
				case "writing":
					work.progress[2]++
				default:
					work.progress[3]++
				}
				if body, _, err := document.Read(entry.Path); err == nil {
					work.chars += homeCharacterCount(body)
				}
			}
		}
		works = append(works, work)
	}
	a.home.works = works
	a.bumpScreen()
}

func homeCharacterCount(body string) int {
	count := utf8.RuneCountInString(body)
	for _, comment := range notation.CommentRanges(body) {
		count -= utf8.RuneCountInString(body[comment.Start:comment.End])
	}
	return count
}

func homeDate(now, modified time.Time, includeYear bool) string {
	if modified.IsZero() {
		return "—"
	}
	days := int(now.Sub(modified) / (24 * time.Hour))
	switch {
	case days <= 0:
		return "今日"
	case days == 1:
		return "昨日"
	case days < 7:
		return fmt.Sprintf("%d日前", days)
	case includeYear:
		return modified.Local().Format("2006/1/2")
	default:
		return modified.Local().Format("1/2")
	}
}

func homeButton(label string, height, size float32, disabled bool) ui.Element {
	button := ui.ButtonBase().Label(label).Style(
		style.Height(height), style.Padding(0, 10), buttonRadius(6), style.MinWidth(0),
		style.Hover(style.Background(style.Palette.SurfaceHover)),
		style.Focused(style.Background(style.Palette.SurfaceHover)),
	).Disabled(disabled)
	return button.Children(func() {
		ui.Text(label).Style(style.FontSize(size), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1)).Role(ui.RoleNone)
	})
}

func (a *application) scopeHome(width, height float32) {
	render := func() {
		if samePath(a.project.Path, a.project.LibraryRoot) {
			a.libraryHome(width)
			return
		}
		a.projectHome(width, height)
	}
	if a.editorTheme != nil {
		ui.Themed(a.editorTheme).Key("scope home theme").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(a.editorTheme.Background)).Children(render)
		return
	}
	render()
}

func (a *application) projectHome(width, height float32) {
	colors := panelTheme()
	disabled := a.navigationDisabled()
	scroll := ui.ScrollView().Key("project home scroll").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).TrackScroll(a.scrollState("scope:project:" + a.project.Path))
	if font := a.startPageFont(); font != "" {
		scroll.Style(style.Font(font))
	}
	scroll.Children(func() {
		ui.Column().Role(ui.RoleGroup).Label("作品ホーム").Style(style.Width(min(560, max(0, width-64))), style.MinHeight(max(360, height)), style.AlignSelf(style.Center), style.Justify(style.Center), style.Padding(12, 0), style.Gap(28)).Children(func() {
			ui.Column().Style(style.Gap(10)).Children(func() {
				ui.Text("PROJECT").Style(style.FontSize(13), style.FontWeight(700), style.TextColor(style.Palette.TextMuted))
				ui.Text(a.project.Name).Style(style.FontSize(32), style.FontWeight(650), style.LineHeight(1.35)).Role(ui.RoleHeading)
				ui.Text(scopeHomeEmpty+"左のツリーから文書を選ぶか、新しく作成してください。").
					Style(style.FontSize(15), style.LineHeight(1.8), style.TextColor(style.Palette.TextMuted), style.MaxWidth(520), style.MinWidth(0))
			})
			ui.Row().Style(style.Gap(10), style.Wrap(true)).Children(func() {
				homeButton("＋ 新規ファイル", 38, 15, disabled).Style(style.Width(139), style.BorderWidth(1), style.BorderColor(colors.border)).OnClick(func() { a.askCreateFile(a.project.Path) })
				homeButton("Canvas を開く", 38, 15, disabled).Style(style.Width(126), style.BorderWidth(1), style.BorderColor(colors.border)).OnClick(a.openCanvas)
				if a.project.LibraryRoot != "" {
					homeButton("作品情報（状態・あらすじ）", 38, 15, disabled).Style(style.Width(225), style.BorderWidth(1), style.BorderColor(colors.border)).
						OnClick(func() { a.editWork(a.project.Path, a.project.Name) })
				}
			})
			if len(a.home.recent) == 0 {
				return
			}
			ui.Column().Role(ui.RoleGroup).Label("最近編集した文書").Style(style.Width(style.Fill), style.Radius(8), style.Overflow(style.Clip), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
				for i, entry := range a.home.recent {
					ent := entry
					row := ui.ButtonBase().Key(ent.Path).Label(ent.Title()).Style(
						style.Height(42.7), style.Width(style.Fill), style.Padding(0, 14), style.Align(style.Center), style.Gap(12),
						style.Hover(style.Background(style.Palette.SurfaceHover)),
						style.Focused(style.Background(style.Palette.SurfaceHover)),
					).Tooltip(ent.Path).Disabled(disabled)
					if i > 0 {
						row.Style(style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0))
					}
					row.Children(func() {
						ui.Text(ent.Title()).Style(style.FontSize(13), style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
						ui.Text(homeDate(a.now(), ent.modified, false)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
					}).OnClick(func() { a.openPath(ent.Path, nil) })
				}
			})
		})
	})
}

func statusLabel(key string) string {
	for _, s := range workStatuses {
		if s.key == key {
			return s.label
		}
	}
	return workStatuses[0].label
}

func (a *application) libraryHome(width float32) {
	h := &a.home
	name := a.scopeName()
	counts := map[string]int{}
	total := 0
	for _, work := range h.works {
		total += work.chars
		status := cmpOr(work.info.Status, "planning")
		counts[status]++
	}
	if h.order == "" {
		h.order = workSortLabels[0]
	}
	querySig := bindField(&h.query)
	filterSig := bindField(&h.filter)
	orderSig := bindField(&h.order)
	tableSig := bindField(&h.table)

	disabled := a.navigationDisabled()
	scroll := ui.ScrollView().Key("library home scroll").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0)).TrackScroll(a.scrollState("scope:library:" + a.project.Path))
	if font := a.startPageFont(); font != "" {
		scroll.Style(style.Font(font))
	}
	scroll.Children(func() {
		ui.Column().Role(ui.RoleGroup).Label("ライブラリ「"+name+"」の作品").Style(style.Width(min(980, max(0, width-48))), style.AlignSelf(style.Center), style.Gap(16), style.Padding(40, 0, 40)).Children(func() {
			ui.Row().Style(style.Wrap(true), style.Gap(12), style.Align(style.End), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Column().Style(style.Gap(10)).Children(func() {
					ui.Text("LIBRARY").Style(style.FontSize(13), style.FontWeight(700), style.TextColor(style.Palette.TextMuted))
					ui.Text(name).Style(style.FontSize(26), style.FontWeight(650)).Role(ui.RoleHeading)
					ui.Textf("%d作品 · 合計 %s字", len(h.works), formatCount(total)).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				})
				ui.Row().Style(style.Gap(6)).Children(func() {
					homeButton("再集計", 30, 12, disabled).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).OnClick(a.refreshScopeHome)
					homeButton("＋ 新しい作品", 30, 12, disabled).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).OnClick(func() {
						h.createOpen, h.createName, h.createErr = true, "", ""
						a.bumpModals()
					})
				})
			})
			ui.Row().Style(style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
				ui.TextInput(querySig).Placeholder("作品名・あらすじで絞り込み").Label("作品を絞り込み").
					Style(style.Height(30), style.Grow(1), style.MinWidth(175), style.FontSize(12))
				homeButton("すべて", 30, 12, disabled).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
					Checked(func() bool { return filterSig.Get() == "" }).
					OnClick(func() { filterSig.Set("") })
				for _, status := range workStatuses {
					st := status
					if count := counts[st.key]; count > 0 {
						homeButton(fmt.Sprintf("%s %d", st.label, count), 30, 12, disabled).Key(st.key).
							Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
							Checked(func() bool { return filterSig.Get() == st.key }).
							OnClick(func() { filterSig.Set(st.key) })
					}
				}
				ui.Text("並び").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Select(orderSig, workSortLabels).Label("並び").Style(style.Width(84), style.Height(30), style.FontSize(12))
				homeButton("カード", 30, 12, disabled).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
					Checked(func() bool { return !tableSig.Get() }).
					OnClick(func() { tableSig.Set(false) })
				homeButton("表", 30, 12, disabled).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).
					Checked(tableSig).
					OnClick(func() { tableSig.Set(true) })
			})
			ui.Dynamic(func() {
				query := strings.ToLower(strings.TrimSpace(querySig.Get()))
				filter := filterSig.Get()
				order := orderSig.Get()
				table := tableSig.Get()
				var visible []libraryWork
				for _, work := range h.works {
					status := cmpOr(work.info.Status, "planning")
					if (filter == "" || status == filter) && strings.Contains(strings.ToLower(work.name+"\n"+work.info.Summary), query) {
						visible = append(visible, work)
					}
				}
				slices.SortStableFunc(visible, func(left, right libraryWork) int {
					switch order {
					case "作品名":
						return strings.Compare(left.name, right.name)
					case "字数":
						return cmp.Compare(right.chars, left.chars)
					default:
						return cmp.Compare(max(right.modified.UnixMilli(), right.info.UpdatedAt), max(left.modified.UnixMilli(), left.info.UpdatedAt))
					}
				})
				switch {
				case len(h.works) == 0:
					ui.Text("まだ作品がありません。「＋ 新しい作品」か、「フォルダーを開く」から始めてください。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				case len(visible) == 0:
					ui.Text("条件に合う作品はありません。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				case table:
					a.libraryTable(visible)
				default:
					ui.Row().Style(style.Wrap(true), style.Gap(12)).Children(func() {
						bodyWidth := min(980, width-48)
						cols := max(1, int((bodyWidth+12)/232))
						for _, work := range visible {
							a.libraryCard(work, (bodyWidth-float32(cols-1)*12)/float32(cols))
						}
					})
				}
			})
		})
	})
}

func (a *application) libraryCard(work libraryWork, width float32) {
	ui.Column().Key(work.path).Style(style.Width(width), style.MinWidth(0), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(8), style.Background(panelTheme().strong)).Children(func() {
		row := ui.ButtonBase().Label(work.name).Style(
			style.Direction(style.Vertical), style.Width(style.Fill), style.Gap(8), style.Padding(12),
			style.MinHeight(124), style.Justify(style.Start), style.Align(style.Start),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
			style.Focused(style.Background(style.Palette.SurfaceHover)),
		).Disabled(a.navigationDisabled()).OnClick(func() { a.openWorkspace(work.path) })
		row.Children(func() {
			ui.Text(work.name).Style(style.FontSize(15), style.FontWeight(650), style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(max(0, width-60))).Role(ui.RoleNone)
			ui.Text(statusLabel(work.info.Status)).Style(style.FontSize(11), style.TextColor(style.Palette.Accent))
			ui.Text(cmpOr(work.info.Summary, "（あらすじ未設定）")).Style(style.FontSize(12), style.SingleLine(true), style.Ellipsis("…"), style.TextColor(style.Palette.TextMuted))
			workProgress(work)
			ui.Row().Style(style.Width(style.Fill), style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text(formatCount(work.chars) + "字").Style(style.FontSize(12))
				ui.Text(homeDate(a.now(), workUpdated(work), true)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
		})
		homeButton("編集", 28, 12, a.navigationDisabled()).Style(style.Position(style.Absolute), style.Top(5), style.Right(5)).
			Tooltip("状態とあらすじを編集").OnClick(func() { a.editWork(work.path, work.name) })
	})
}

func workUpdated(work libraryWork) time.Time {
	if !work.modified.IsZero() || work.info.UpdatedAt == 0 {
		return work.modified
	}
	return time.UnixMilli(work.info.UpdatedAt)
}

func workProgress(work libraryWork) {
	colors := []style.Color{style.Hex("#689b80"), style.Hex("#9b7da7"), style.Hex("#b79245"), style.Hex("#777777")}
	ui.Row().Style(style.Width(style.Fill), style.Height(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Radius(3), style.Overflow(style.Clip)).Children(func() {
		for i, n := range work.progress {
			if n > 0 {
				ui.Box().Key(i).Style(style.Grow(float32(n)), style.Height(style.Fill), style.Background(colors[i]))
			}
		}
	})
}

func (a *application) libraryTable(works []libraryWork) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(2)).Children(func() {
		ui.Row().Style(style.Height(28), style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text("作品名").Style(style.Grow(1), style.FontSize(12))
			for i, label := range []string{"状態", "字数", "進捗", "更新", ""} {
				ui.Text(label).Key(i).Style(style.Width(55), style.FontSize(12))
			}
		})
		for _, work := range works {
			w := work
			ui.Row().Key(w.path).Style(style.Height(34), style.Gap(6), style.Align(style.Center)).Children(func() {
				homeButton(w.name, 32, 12, a.busy).Style(style.Grow(1), style.Justify(style.Start)).OnClick(func() { a.openWorkspace(w.path) })
				ui.Text(statusLabel(w.info.Status)).Style(style.Width(55), style.FontSize(11))
				ui.Text(formatCount(w.chars)+"字").Style(style.Width(55), style.FontSize(11))
				ui.Box().Style(style.Width(55)).Children(func() { workProgress(w) })
				ui.Text(homeDate(a.now(), workUpdated(w), true)).Style(style.Width(55), style.FontSize(11))
				homeButton("編集", 28, 12, a.busy).Style(style.Width(55)).OnClick(func() { a.editWork(w.path, w.name) })
			})
		}
	})
}

func (a *application) editWork(path, name string) {
	info, _, err := document.ReadWork(path)
	if err != nil {
		a.fileOpFailed("作品情報を読み込めませんでした", err)
		return
	}
	a.home.work = workDialog{open: true, path: path, name: name, status: statusLabel(info.Status), summary: info.Summary}
	a.bumpModals()
}

func (a *application) scopeDialogs() {
	h := &a.home
	if h.work.open {
		d := &h.work
		title := "「" + d.name + "」の作品情報"
		openSig := bindDialogOpen(&d.open, func() {
			a.bumpModals()
		})
		ui.Dialog(openSig, func(panel ui.Element) {
			panel.Key("work info")
			statusSig := bindField(&d.status)
			summarySig := bindField(&d.summary)
			errSig := bindField(&d.err)
			ui.Column().Style(style.Width(410), style.Gap(12)).Children(func() {
				ui.Text(title).Style(style.FontSize(15), style.FontWeight(650)).Role(ui.RoleHeading)
				ui.Text("状態").Style(style.FontSize(13))
				labels := make([]string, 0, len(workStatuses))
				for _, status := range workStatuses {
					labels = append(labels, status.label)
				}
				ui.Select(statusSig, labels).Label("状態").Style(style.Height(34))
				ui.Text("あらすじ").Style(style.FontSize(13))
				ui.TextArea(summarySig).Label("あらすじ").Style(style.Height(128))
				ui.Show(func() bool { return errSig.Get() != "" }, func() {
					ui.Text(errSig).Style(style.FontSize(12), style.TextColor(style.Palette.Danger)).Role(ui.RoleAlert)
				})
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					homeButton("キャンセル", 32, 13, false).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).OnClick(func() { openSig.Set(false) })
					homeButton("保存", 32, 13, false).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Accent)).OnClick(func() {
						i := max(0, slices.Index(labels, d.status))
						if err := document.SaveWork(d.path, workStatuses[i].key, d.summary, a.now()); err != nil {
							errSig.Set("作品情報を保存できませんでした。" + err.Error())
							return
						}
						d.open = false
						a.refreshScopeHome()
						a.showToast("作品情報を保存しました")
						a.bumpModals()
					})
				})
			})
		})
	}
	if h.createOpen {
		createOpenSig := bindDialogOpen(&h.createOpen, func() {
			a.bumpModals()
		})
		ui.Dialog(createOpenSig, func(panel ui.Element) {
			panel.Key("create work")
			errSig := bindField(&h.createErr)
			nameSig := bindField(&h.createName, func() {
				if errSig.Peek() != "" {
					errSig.Set("")
				}
			})
			create := func() {
				path, err := document.CreateLibraryProject(a.project.Path, h.createName)
				if err != nil {
					errSig.Set(err.Error())
					return
				}
				h.createOpen = false
				a.bumpModals()
				a.openWorkspace(path)
			}
			ui.Column().Style(style.Width(410), style.Gap(12)).Children(func() {
				ui.Text("新しい作品").Style(style.FontSize(15), style.FontWeight(650)).Role(ui.RoleHeading)
				ui.Text("作品名").Style(style.FontSize(13))
				input := ui.TextInput(nameSig).Placeholder("作品のフォルダー名").OnSubmit(create)
				input.Label("作品名").Style(style.Height(34)).AutoFocus()
				ui.Show(func() bool { return errSig.Get() != "" }, func() {
					ui.Text(errSig).Style(style.FontSize(12), style.TextColor(style.Palette.Danger)).Role(ui.RoleAlert)
				})
				ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
					homeButton("キャンセル", 32, 13, false).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Border)).OnClick(func() { createOpenSig.Set(false) })
					homeButton("作成", 32, 13, false).Style(style.BorderWidth(1), style.BorderColor(style.Palette.Accent)).OnClick(create)
				})
			})
		})
	}
}

// openCanvas opens the first board, as the fixed Then's canvas does when it
// opens (summaries[0]); with none, the canvas shows "ボードがありません".
func (a *application) openCanvas() {
	if a.home.detachedBoard != nil && samePath(a.home.detachedBoard.scope, a.project.Path) {
		a.home.detachedBoard.window.Focus()
		return
	}
	a.commitCorkboardEdit()
	a.closeContinuousMode()
	a.corkboard.open = false
	a.home.canvas = true
	a.home.board = nil
	a.home.boards = document.CanvasBoards(a.project.Path)
	if len(a.home.boards) > 0 {
		a.openIdeaBoard(a.home.boards[0], "")
	}
	a.bumpApp()
}

func (a *application) canvasView() {
	a.boardCanvas(false)
}
