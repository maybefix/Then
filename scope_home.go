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

func homeButton(c *ui.Context, label string, height, size float32, disabled bool) ui.Element {
	t := c.Theme()
	button := ui.ButtonBase(c).Label(label).Height(height).Padding(0, 10).Radius(6).MinWidth(0).Disabled(disabled)
	if button.Hovered() || button.Focused() {
		button.Background(t.SurfaceHover)
	}
	return button.Children(func() {
		ui.Text(c, label).FontSize(size).TextColor(t.Text).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Role(ui.RoleNone)
	})
}

func (a *application) scopeHome(c *ui.Context, width, height float32) {
	render := func() {
		if samePath(a.project.Path, a.project.LibraryRoot) {
			a.libraryHome(c, width)
			return
		}
		a.projectHome(c, width, height)
	}
	if a.editorTheme != nil {
		ui.Themed(c.Key("scope home theme"), a.editorTheme).Fill().Background(a.editorTheme.Background).Children(render)
		return
	}
	render()
}

func (a *application) projectHome(c *ui.Context, width, height float32) {
	t, colors := c.Theme(), panelTheme(c)
	disabled := a.navigationDisabled()
	scroll := ui.Scroll(c.Key("project home scroll")).Fill().MinHeight(0)
	if font := a.startPageFont(); font != "" {
		scroll.Font(font)
	}
	scroll.Children(func() {
		ui.Column(c).Role(ui.RoleGroup).Label("作品ホーム").Width(min(560, max(0, width-64))).
			MinHeight(max(360, height)).AlignSelf(ui.Center).Justify(ui.Center).Padding(12, 0).Gap(28).Children(func() {
			ui.Column(c).Gap(10).Children(func() {
				ui.Text(c, "PROJECT").FontSize(13).FontWeight(700).TextColor(t.TextMuted)
				ui.Text(c, a.project.Name).FontSize(32).FontWeight(650).LineHeight(1.35).Role(ui.RoleHeading)
				ui.Text(c, scopeHomeEmpty+"左のツリーから文書を選ぶか、新しく作成してください。").
					FontSize(15).LineHeight(1.8).TextColor(t.TextMuted).MaxWidth(520).MinWidth(0)
			})
			ui.Row(c).Gap(10).Wrap().Children(func() {
				homeButton(c, "＋ 新規ファイル", 38, 15, disabled).Width(139).Border(1, colors.border).OnClick(func() { a.askCreateFile(a.project.Path) })
				homeButton(c, "Canvas を開く", 38, 15, disabled).Width(126).Border(1, colors.border).OnClick(a.openCanvas)
				if a.project.LibraryRoot != "" {
					homeButton(c, "作品情報（状態・あらすじ）", 38, 15, disabled).Width(225).Border(1, colors.border).
						OnClick(func() { a.editWork(a.project.Path, a.project.Name) })
				}
			})
			if len(a.home.recent) == 0 {
				return
			}
			ui.Column(c).Role(ui.RoleGroup).Label("最近編集した文書").FillWidth().Radius(8).Clip().Border(1, t.Border).Children(func() {
				for i, entry := range a.home.recent {
					row := ui.ButtonBase(c.Key(entry.Path)).Label(entry.Title()).Height(42.7).FillWidth().Padding(0, 14).
						Tooltip(entry.Path).AlignItems(ui.Center).Gap(12).Disabled(disabled)
					if i > 0 {
						row.BorderColor(t.Border).BorderWidth(1, 0, 0, 0)
					}
					if row.Hovered() || row.Focused() {
						row.Background(t.SurfaceHover)
					}
					row.Children(func() {
						ui.Text(c, entry.Title()).FontSize(13).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Role(ui.RoleNone)
						ui.Text(c, homeDate(a.now(), entry.modified, false)).FontSize(11).TextColor(t.TextMuted)
					}).OnClick(func() { a.openPath(entry.Path, nil) })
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

func (a *application) libraryHome(c *ui.Context, width float32) {
	h, t := &a.home, c.Theme()
	name := a.scopeName()
	var visible []libraryWork
	counts := map[string]int{}
	total := 0
	query := strings.ToLower(strings.TrimSpace(h.query))
	for _, work := range h.works {
		total += work.chars
		status := cmpOr(work.info.Status, "planning")
		counts[status]++
		if (h.filter == "" || status == h.filter) && strings.Contains(strings.ToLower(work.name+"\n"+work.info.Summary), query) {
			visible = append(visible, work)
		}
	}
	slices.SortStableFunc(visible, func(left, right libraryWork) int {
		switch h.order {
		case "作品名":
			return strings.Compare(left.name, right.name)
		case "字数":
			return cmp.Compare(right.chars, left.chars)
		default:
			return cmp.Compare(max(right.modified.UnixMilli(), right.info.UpdatedAt), max(left.modified.UnixMilli(), left.info.UpdatedAt))
		}
	})
	if h.order == "" {
		h.order = workSortLabels[0]
	}
	disabled := a.navigationDisabled()
	scroll := ui.Scroll(c.Key("library home scroll")).Fill().MinHeight(0)
	if font := a.startPageFont(); font != "" {
		scroll.Font(font)
	}
	scroll.Children(func() {
		ui.Column(c).Role(ui.RoleGroup).Label("ライブラリ「"+name+"」の作品").Width(min(980, max(0, width-48))).
			AlignSelf(ui.Center).Gap(16).Padding(40, 0, 40).Children(func() {
			ui.Row(c).Wrap().Gap(12).AlignItems(ui.End).Justify(ui.SpaceBetween).Children(func() {
				ui.Column(c).Gap(10).Children(func() {
					ui.Text(c, "LIBRARY").FontSize(13).FontWeight(700).TextColor(t.TextMuted)
					ui.Text(c, name).FontSize(26).FontWeight(650).Role(ui.RoleHeading)
					ui.Text(c, fmt.Sprintf("%d作品 · 合計 %s字", len(h.works), formatCount(total))).FontSize(13).TextColor(t.TextMuted)
				})
				ui.Row(c).Gap(6).Children(func() {
					homeButton(c, "再集計", 30, 12, disabled).Border(1, t.Border).OnClick(a.refreshScopeHome)
					homeButton(c, "＋ 新しい作品", 30, 12, disabled).Border(1, t.Border).OnClick(func() {
						h.createOpen, h.createName, h.createErr = true, "", ""
					})
				})
			})
			ui.Row(c).Wrap().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.TextInput(c, &h.query).Label("作品を絞り込み").Placeholder("作品名・あらすじで絞り込み").
					Height(30).Grow(1).MinWidth(175).FontSize(12)
				homeButton(c, "すべて", 30, 12, disabled).Border(1, t.Border).Checked(h.filter == "").OnClick(func() { h.filter = "" })
				for _, status := range workStatuses {
					if count := counts[status.key]; count > 0 {
						homeButton(c.Key(status.key), fmt.Sprintf("%s %d", status.label, count), 30, 12, disabled).
							Border(1, t.Border).Checked(h.filter == status.key).OnClick(func() { h.filter = status.key })
					}
				}
				ui.Text(c, "並び").FontSize(12).TextColor(t.TextMuted)
				ui.Select(c, &h.order, workSortLabels).Label("並び").Width(84).Height(30).FontSize(12)
				homeButton(c, "カード", 30, 12, disabled).Border(1, t.Border).Checked(!h.table).OnClick(func() { h.table = false })
				homeButton(c, "表", 30, 12, disabled).Border(1, t.Border).Checked(h.table).OnClick(func() { h.table = true })
			})
			switch {
			case len(h.works) == 0:
				ui.Text(c, "まだ作品がありません。「＋ 新しい作品」か、「フォルダを開く」から始めてください。").FontSize(13).TextColor(t.TextMuted)
			case len(visible) == 0:
				ui.Text(c, "条件に合う作品はありません。").FontSize(13).TextColor(t.TextMuted)
			case h.table:
				a.libraryTable(c, visible)
			default:
				ui.Row(c).Wrap().Gap(12).Children(func() {
					bodyWidth := min(980, width-48)
					cols := max(1, int((bodyWidth+12)/232))
					for _, work := range visible {
						a.libraryCard(c.Key(work.path), work, (bodyWidth-float32(cols-1)*12)/float32(cols))
					}
				})
			}
		})
	})
}

func (a *application) libraryCard(c *ui.Context, work libraryWork, width float32) {
	t := c.Theme()
	ui.Column(c).Width(width).MinWidth(0).Border(1, t.Border).Radius(8).Background(panelTheme(c).strong).Children(func() {
		row := ui.ButtonBase(c).Label(work.name).Column().FillWidth().Gap(8).Padding(12).MinHeight(124).
			Justify(ui.Start).AlignItems(ui.Start).Disabled(a.navigationDisabled()).OnClick(func() { a.openWorkspace(work.path) })
		if row.Hovered() || row.Focused() {
			row.Background(t.SurfaceHover)
		}
		row.Children(func() {
			ui.Text(c, work.name).FontSize(15).FontWeight(650).SingleLine().Ellipsis("…").MaxWidth(max(0, width-60)).Role(ui.RoleNone)
			ui.Text(c, statusLabel(work.info.Status)).FontSize(11).TextColor(t.Accent)
			ui.Text(c, cmpOr(work.info.Summary, "（あらすじ未設定）")).FontSize(12).SingleLine().Ellipsis("…").TextColor(t.TextMuted)
			workProgress(c, work)
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, formatCount(work.chars)+"字").FontSize(12)
				ui.Text(c, homeDate(a.now(), workUpdated(work), true)).FontSize(12).TextColor(t.TextMuted)
			})
		})
		homeButton(c, "編集", 28, 12, a.navigationDisabled()).Absolute().Top(5).Right(5).
			Tooltip("状態とあらすじを編集").OnClick(func() { a.editWork(work.path, work.name) })
	})
}

func workUpdated(work libraryWork) time.Time {
	if !work.modified.IsZero() || work.info.UpdatedAt == 0 {
		return work.modified
	}
	return time.UnixMilli(work.info.UpdatedAt)
}

func workProgress(c *ui.Context, work libraryWork) {
	colors := []ui.Color{ui.Hex("#689b80"), ui.Hex("#9b7da7"), ui.Hex("#b79245"), ui.Hex("#777777")}
	ui.Row(c).FillWidth().Height(6).Border(1, c.Theme().Border).Radius(3).Clip().Children(func() {
		for i, n := range work.progress {
			if n > 0 {
				ui.Box(c.Key(i)).Grow(float32(n)).FillHeight().Background(colors[i])
			}
		}
	})
}

func (a *application) libraryTable(c *ui.Context, works []libraryWork) {
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		ui.Row(c).Height(28).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "作品名").Grow(1).FontSize(12)
			for i, label := range []string{"状態", "字数", "進捗", "更新", ""} {
				ui.Text(c.Key(i), label).Width(55).FontSize(12)
			}
		})
		for _, work := range works {
			ui.Row(c.Key(work.path)).Height(34).Gap(6).AlignItems(ui.Center).Children(func() {
				homeButton(c, work.name, 32, 12, a.busy).Grow(1).Justify(ui.Start).OnClick(func() { a.openWorkspace(work.path) })
				ui.Text(c, statusLabel(work.info.Status)).Width(55).FontSize(11)
				ui.Text(c, formatCount(work.chars)+"字").Width(55).FontSize(11)
				ui.Box(c).Width(55).Children(func() { workProgress(c, work) })
				ui.Text(c, homeDate(a.now(), workUpdated(work), true)).Width(55).FontSize(11)
				homeButton(c, "編集", 28, 12, a.busy).Width(55).OnClick(func() { a.editWork(work.path, work.name) })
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
}

func (a *application) scopeDialogs(c *ui.Context) {
	h, t := &a.home, c.Theme()
	if h.work.open {
		d := &h.work
		title := "「" + d.name + "」の作品情報"
		ui.Modal(c.Key("work info"), &d.open, func() {
			ui.Column(c).Width(410).Gap(12).Children(func() {
				ui.Text(c, title).FontSize(15).FontWeight(650).Role(ui.RoleHeading)
				ui.Text(c, "状態").FontSize(13)
				labels := make([]string, 0, len(workStatuses))
				for _, status := range workStatuses {
					labels = append(labels, status.label)
				}
				ui.Select(c, &d.status, labels).Label("状態").Height(34)
				ui.Text(c, "あらすじ").FontSize(13)
				ui.TextArea(c, &d.summary).Label("あらすじ").Height(128)
				if d.err != "" {
					ui.Text(c, d.err).FontSize(12).TextColor(t.Danger).Role(ui.RoleAlert)
				}
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					homeButton(c, "キャンセル", 32, 13, false).Border(1, t.Border).OnClick(func() { d.open = false })
					homeButton(c, "保存", 32, 13, false).Border(1, t.Accent).OnClick(func() {
						i := max(0, slices.Index(labels, d.status))
						if err := document.SaveWork(d.path, workStatuses[i].key, d.summary, a.now()); err != nil {
							d.err = "作品情報を保存できませんでした。" + err.Error()
							return
						}
						d.open = false
						a.refreshScopeHome()
						a.showToast("作品情報を保存しました")
					})
				})
			})
		})
	}
	if h.createOpen {
		create := func() {
			path, err := document.CreateLibraryProject(a.project.Path, h.createName)
			if err != nil {
				h.createErr = err.Error()
				return
			}
			h.createOpen = false
			a.openWorkspace(path)
		}
		ui.Modal(c.Key("create work"), &h.createOpen, func() {
			ui.Column(c).Width(410).Gap(12).Children(func() {
				ui.Text(c, "新しい作品").FontSize(15).FontWeight(650).Role(ui.RoleHeading)
				ui.Text(c, "作品名").FontSize(13)
				ui.TextInput(c, &h.createName).Label("作品名").Placeholder("作品のフォルダ名").Height(34).
					OnShortcut(0, ui.KeyEnter, create)
				if h.createErr != "" {
					ui.Text(c, h.createErr).FontSize(12).TextColor(t.Danger).Role(ui.RoleAlert)
				}
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					homeButton(c, "キャンセル", 32, 13, false).Border(1, t.Border).OnClick(func() { h.createOpen = false })
					homeButton(c, "作成", 32, 13, false).Border(1, t.Accent).OnClick(create)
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
}

func (a *application) canvasView(c *ui.Context) {
	a.boardCanvas(c, false)
}
