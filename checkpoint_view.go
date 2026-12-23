package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"thennative/internal/document"
)

// The checkpoint screen is Then 6b8766b's CheckpointStudio
// (components/checkpoints/CheckpointStudio.tsx and checkpointStudio.css).

const studioMaxRows = 120

type checkpointStudio struct {
	selected string
	compare  string // "current", "prev" or a checkpoint id
	side     bool
	showAuto bool
	query    string
	open     map[string]bool
	all      map[string]bool
	creating bool
	draft    string
	confirm  *studioConfirm
	banner   string
	scroll   int // bumped to scroll the comparison back to the top

	current     []document.ComparisonFile
	unavailable map[string]bool
	version     int
	diffKey     string
	diff        *document.ProjectDiff
	entries     []document.ComparisonEntry
}

type studioConfirm struct {
	scope, rel, name, relocatedFrom string // scope "all", "file" or "order"
}

func msTime(ms int64) time.Time { return time.UnixMilli(ms).Local() }

func stamp(ms int64) string {
	t := msTime(ms)
	return fmt.Sprintf("%d月%d日 %02d:%02d", t.Month(), t.Day(), t.Hour(), t.Minute())
}

func clock(ms int64) string { t := msTime(ms); return fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute()) }

func (a *application) dayLabel(ms int64) string {
	now, t := a.now(), msTime(ms)
	day := func(x time.Time) time.Time { return time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.Local) }
	days := int(day(now).Sub(day(t)).Hours()/24 + .5)
	switch {
	case days == 0:
		return "今日"
	case days == 1:
		return "昨日"
	case t.Year() == now.Year():
		return fmt.Sprintf("%d月%d日", t.Month(), t.Day())
	}
	return fmt.Sprintf("%d年%d月%d日", t.Year(), t.Month(), t.Day())
}

// openCheckpointStudio is openCheckpointStudio(snapshotId).
func (a *application) openCheckpointStudio(id string) {
	a.commitCorkboardEdit()
	a.closeContinuousMode()
	a.corkboard.open = false
	a.closeExportStudio()
	if a.checkpoints.studio == nil {
		a.checkpoints.studio = &checkpointStudio{showAuto: true, compare: "current"}
	}
	s := a.checkpoints.studio
	a.refreshCheckpoints()
	if id != "" {
		s.selected, s.compare = id, "current"
	}
	s.scroll++
	a.loadStudioCurrent()
	a.bumpApp()
}

func (a *application) closeCheckpointStudio() {
	a.checkpoints.studio = nil
	a.focusManuscript()
	a.bumpApp()
}

// loadStudioCurrent reads the work's manuscripts, taking open tabs' text, as
// Tauri does each time the screen opens.
func (a *application) loadStudioCurrent() {
	s := a.checkpoints.studio
	s.current, s.unavailable = nil, map[string]bool{}
	s.version++
	if a.checkpointWork() == "" {
		return
	}
	for _, entry := range a.project.TextFiles() {
		text, ok := a.openBody(entry.Path)
		if !ok {
			body, _, err := document.Read(entry.Path)
			if err != nil {
				s.unavailable[document.ComparePathKey(entry.Path)] = true
				continue
			}
			text = body
		}
		s.current = append(s.current, document.ComparisonFile{Path: entry.Path, Name: entry.Name, Text: text})
	}
}

func treeNodes(entries []document.ProjectEntry) []document.TreeNode {
	out := make([]document.TreeNode, len(entries))
	for i, e := range entries {
		out[i] = document.TreeNode{Path: e.Path, Name: e.Name, Folder: e.Folder, Children: treeNodes(e.Children)}
	}
	return out
}

func storedNodes(root string, entries []document.CheckpointEntry) []document.TreeNode {
	out := make([]document.TreeNode, len(entries))
	for i, e := range entries {
		out[i] = document.TreeNode{Path: document.StoredPathAbs(root, e.Path), Name: e.Name, Folder: e.Kind != "file", Children: storedNodes(root, e.Children)}
	}
	return out
}

func checkpointFiles(root string, cp document.Checkpoint) []document.ComparisonFile {
	out := make([]document.ComparisonFile, len(cp.Files))
	for i, f := range cp.Files {
		out[i] = document.ComparisonFile{Path: document.StoredPathAbs(root, f.Path), Name: f.Name, Text: f.Text}
	}
	return out
}

func isShelter(cp document.Checkpoint) bool { return cp.Reason == document.CheckpointShelter }

// studioTarget resolves the selection and its comparison.
func (a *application) studioTarget() (selected, prev, target *document.Checkpoint, older bool) {
	s, list := a.checkpoints.studio, a.checkpoints.list
	i := slices.IndexFunc(list, func(cp document.Checkpoint) bool { return cp.ID == s.selected })
	if i < 0 && len(list) > 0 {
		i = 0
	}
	if i < 0 {
		return nil, nil, nil, false
	}
	selected = &list[i]
	if i+1 < len(list) {
		prev = &list[i+1]
	}
	switch s.compare {
	case "current":
	case "prev":
		target = prev
	default:
		if j := slices.IndexFunc(list, func(cp document.Checkpoint) bool { return cp.ID == s.compare }); j >= 0 {
			target = &list[j]
		}
	}
	return selected, prev, target, target != nil && target.CreatedAt < selected.CreatedAt
}

func (a *application) studioDiff(selected, target *document.Checkpoint, older bool) *document.ProjectDiff {
	s, root := a.checkpoints.studio, a.checkpointWork()
	key := selected.ID + ":" + selected.StorageHash + "|"
	if target == nil {
		key += "current:" + strconv.Itoa(s.version)
	} else {
		key += target.ID + ":" + target.StorageHash
	}
	if key == s.diffKey && s.diff != nil {
		return s.diff
	}
	var left []document.ComparisonFile
	for _, f := range checkpointFiles(root, *selected) {
		if !s.unavailable[document.ComparePathKey(f.Path)] {
			left = append(left, f)
		}
	}
	s.entries = document.BuildComparisonEntries(left, s.current, len(s.unavailable) == 0)
	var d document.ProjectDiff
	if target == nil {
		d = document.BuildProjectDiff(s.entries, document.TreeNode{Path: root, Name: selected.TreeName, Folder: true, Children: storedNodes(root, selected.Tree)},
			document.TreeNode{Path: root, Name: a.project.Name, Folder: true, Children: treeNodes(a.project.TreeEntries())})
	} else {
		oldCp, newCp := selected, target
		if older {
			oldCp, newCp = target, selected
		}
		d = document.BuildProjectDiff(document.BuildComparisonEntries(checkpointFiles(root, *oldCp), checkpointFiles(root, *newCp), true),
			document.TreeNode{Path: root, Folder: true, Children: storedNodes(root, oldCp.Tree)},
			document.TreeNode{Path: root, Folder: true, Children: storedNodes(root, newCp.Tree)})
	}
	s.diffKey, s.diff, s.open, s.all = key, &d, map[string]bool{}, map[string]bool{}
	return s.diff
}

type studioColors struct {
	side, panel, strong, delBg, delInk, insBg, insInk, accent style.Color
}

func studioPalette() studioColors {
	c := ui.Current()
	t := c.Theme()
	if t.Dark {
		// checkpointStudio.css: hues #3b78e7 and #e8761e at 18% over the panel,
		// ink half way to the text color.
		return studioColors{side: style.Hex("#22292e"), panel: style.Hex("#1f2529"), strong: style.Hex("#2b3338"),
			delBg: style.Hex("#e8761e").Alpha(.18), delInk: style.Hex("#f2b98d"), insBg: style.Hex("#3b78e7").Alpha(.18), insInk: style.Hex("#9bbaf1"), accent: style.Hex("#e6e9ed")}
	}
	return studioColors{side: style.Hex("#f7f8fa"), panel: style.Hex("#ffffff"), strong: style.Hex("#f0f2f5"),
		delBg: style.Hex("#e8761e").Alpha(.18), delInk: style.Hex("#7f4b28"), insBg: style.Hex("#3b78e7").Alpha(.18), insInk: style.Hex("#294c8d"), accent: style.Hex("#172033")}
}

func studioButton(label string, primary, disabled bool) ui.Element {
	p := studioPalette()
	b := ui.ButtonBase().Label(label).Disabled(disabled).
		Style(style.Height(36), style.Padding(0, 14), buttonRadius(8), style.Gap(6), style.Align(style.Center))
	ink := style.Palette.Text
	if primary {
		b.Style(style.Background(p.accent))
		ink = style.Palette.Background
	} else {
		b.Style(
			style.BorderWidth(1),
			style.BorderColor(style.Palette.Border),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
		)
	}
	return b.Children(func() {
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(650), style.TextColor(ink), style.SingleLine(true)).Role(ui.RoleNone)
	})
}

func (a *application) checkpointStudioView(width float32) {
	s, p := a.checkpoints.studio, studioPalette()
	ui.Column().Key("checkpoint studio").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Palette.Background)).Label("チェックポイント").Children(func() {
		ui.Row().Style(style.NoShrink(true), style.Padding(6, 24), style.Gap(16), style.Align(style.Center), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			back := ui.ButtonBase().Label("本文へ戻る").Style(
				style.Height(44), style.Padding(0, 12, 0, 6), buttonRadius(8), style.Gap(6), style.Align(style.Center),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			)
			back.Children(func() {
				ui.Text("‹").Style(style.FontSize(18), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
				ui.Text("本文へ戻る").Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
			}).OnClick(a.closeCheckpointStudio)
			ui.Text("チェックポイント").Style(style.FontSize(17), style.FontWeight(700)).Role(ui.RoleHeading)
		})
		if a.checkpointWork() == "" {
			ui.Column().Style(style.Grow(1), style.Gap(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Text("チェックポイント").Style(style.FontSize(20), style.FontWeight(700))
				ui.Text("プロジェクトを開くと、保存点を確認・復元できます。").Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
				studioButton("本文へ戻る", true, false).OnClick(a.closeCheckpointStudio)
			})
			return
		}
		if width > 820 {
			ui.Row().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
				ui.Column().Key("side").Style(style.Width(300), style.NoShrink(true), style.Height(style.Fill), style.Gap(16), style.Background(p.side), style.BorderColor(style.Palette.
					Border), style.Overflow(style.Clip), style.BorderWidth(0, 1, 0, 0), style.Padding(20, 16, 0)).
					Children(func() { a.studioSide(true) })
				ui.ScrollView().Key(fmt.Sprint("main", s.scroll)).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).TrackScroll(a.scrollState(fmt.Sprintf("checkpoint:main:%d", s.scroll))).Children(func() { a.studioMain() })
			})
			return
		}
		ui.ScrollView().Key(fmt.Sprint("stack", s.scroll)).Style(style.Grow(1), style.MinHeight(0)).TrackScroll(a.scrollState(fmt.Sprintf("checkpoint:stack:%d", s.scroll))).Children(func() {
			ui.Column().Key("side").Style(style.Width(style.Fill), style.Gap(16), style.Background(p.side), style.BorderColor(style.Palette.
				Border), style.BorderWidth(0, 0, 1, 0), style.Padding(20, 16, 20)).
				Children(func() { a.studioSide(false) })
			a.studioMain()
		})
	})
	a.studioDialog()
}

func (a *application) studioSide(scroll bool) {
	s, p := a.checkpoints.studio, studioPalette()
	list := a.checkpoints.list
	selected, _, _, _ := a.studioTarget()
	ui.Row().Style(style.Padding(0, 4), style.Align(style.End)).Children(func() {
		ui.Text("保存点").Style(style.FontSize(15), style.FontWeight(700), style.Grow(1)).Role(ui.RoleHeading)
		ui.Textf("%d件", len(list)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
	ui.Column().Style(style.Padding(12), style.Gap(10), style.Radius(10), style.Background(p.panel), style.BorderWidth(1), style.BorderColor(style.Palette.Border)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(12), style.Height(12), style.Radius(6), style.BorderWidth(2), style.BorderColor(p.accent), style.NoShrink(true))
			ui.Column().Style(style.Gap(2), style.MinWidth(0)).Children(func() {
				ui.Text("現在のプロジェクト").Style(style.FontSize(13), style.FontWeight(700))
				meta := fmt.Sprintf("%dファイル", len(s.current))
				if total, ok := a.projectVisibleLength(); ok {
					meta = fmt.Sprintf("%dファイル · %s字", len(a.project.TextFiles()), formatCount(total))
				}
				ui.Text(meta).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			})
		})
		if s.creating {
			ui.Text("保存点の名前").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			input := ui.TextInput(bindField(&s.draft)).Placeholder("例：第2稿に入る前").OnSubmit(func() {
				a.studioCreate()
			})
			input.Label("保存点の名前").Style(style.Height(32)).AutoFocus()
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				studioButton("やめる", false, false).OnClick(func() { s.creating = false; a.bumpScreen() })
				studioButton("保存する", true, false).OnClick(a.studioCreate)
			})
		} else {
			studioButton("＋ 今の状態を保存点にする", false, false).Style(style.Width(style.Fill)).OnClick(func() {
				s.creating, s.draft = true, ""
				a.bumpScreen()
			})
		}
	})
	querySig := bindField(&s.query)
	ui.TextInput(querySig).Placeholder("名前・メモで絞り込む").Label("名前・メモで絞り込む").Style(style.Height(32))
	auto := 0
	for _, cp := range list {
		if isShelter(cp) {
			auto++
		}
	}
	showAutoSig := bindField(&s.showAuto)
	ui.Checkbox(showAutoSig, fmt.Sprintf("自動退避も表示（%d件）", auto)).Style(style.FontSize(12))
	type group struct {
		label string
		items []document.Checkpoint
	}
	body := func() {
		ui.Dynamic(func() {
			needle := strings.ToLower(strings.TrimSpace(querySig.Get()))
			showAuto := showAutoSig.Get()
			var groups []group
			for _, cp := range list {
				if !showAuto && isShelter(cp) && (selected == nil || cp.ID != selected.ID) {
					continue
				}
				if needle != "" && !strings.Contains(strings.ToLower(cp.Label+"\n"+cp.Memo), needle) {
					continue
				}
				label := a.dayLabel(cp.CreatedAt)
				if n := len(groups); n > 0 && groups[n-1].label == label {
					groups[n-1].items = append(groups[n-1].items, cp)
				} else {
					groups = append(groups, group{label, []document.Checkpoint{cp}})
				}
			}
			for _, g := range groups {
				ui.Text(g.label).Key("day "+g.label).Style(style.FontSize(11), style.FontWeight(700), style.TextColor(style.Palette.TextMuted), style.Padding(8, 4, 2))
				for _, cp := range g.items {
					cp := cp
					on := selected != nil && cp.ID == selected.ID
					b := ui.ButtonBase().Key(cp.ID).Label(cp.Label).AccessSelected(on).Style(style.Width(style.Fill), style.Padding(8, 10), buttonRadius(8), style.Gap(10), style.Align(style.Start), style.Justify(style.Start))
					if on {
						b.Style(style.Background(p.panel), style.BorderWidth(1.5), style.BorderColor(style.Palette.Text))
					} else {
						b.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
					}
					b.Children(func() {
						dot := p.accent
						if isShelter(cp) {
							dot = style.Palette.TextMuted
						}
						ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(dot), style.NoShrink(true), style.Margin(5, 0, 0))
						ui.Column().Style(style.Gap(2), style.MinWidth(0), style.Grow(1)).Children(func() {
							ui.Text(cp.Label).Style(style.FontSize(13), style.FontWeight(650), style.TextColor(style.Palette.Text), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
							meta := fmt.Sprintf("%s · %dファイル", clock(cp.CreatedAt), cp.FileCount)
							if !isShelter(cp) {
								meta += " · " + formatCount(cp.TotalVisibleTextLength) + "字"
							}
							ui.Text(meta).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
							if cp.Memo != "" && !isShelter(cp) {
								ui.Text(cp.Memo).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…")).Role(ui.RoleNone)
							}
						})
					}).OnClick(func() {
						s.selected, s.compare = cp.ID, "current"
						s.scroll++
						a.bumpScreen()
					})
				}
			}
			if len(groups) == 0 {
				text := "保存点はまだありません"
				if len(list) > 0 {
					text = "一致する保存点はありません"
				}
				ui.Text(text).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Padding(8, 4))
			}
		})
	}
	if scroll {
		ui.ScrollView().Key("groups").Style(style.Grow(1), style.MinHeight(0)).Role(ui.RoleNavigation).Label("保存点の一覧").TrackScroll(a.scrollState("checkpoint:groups")).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(2), style.Padding(0, 0, 20)).Children(body)
		})
	} else {
		ui.Column().Key("groups").Style(style.Width(style.Fill), style.Gap(2)).Role(ui.RoleNavigation).Label("保存点の一覧").Children(body)
	}
}

func (a *application) studioCreate() {
	s := a.checkpoints.studio
	label := strings.TrimSpace(s.draft)
	if label == "" {
		label = "名前のない保存点"
	}
	if id := a.createCheckpoint(label, ""); id != "" {
		s.selected, s.compare, s.creating, s.draft, s.banner = id, "current", false, "", ""
		a.loadStudioCurrent()
		a.bumpScreen()
	}
}

func (a *application) studioMain() {
	s := a.checkpoints.studio
	selected, prev, target, older := a.studioTarget()
	ui.Column().Key("main").Style(style.Width(style.Fill), style.MaxWidth(980), style.AlignSelf(style.Center), style.Gap(20), style.Padding(24, 28, 40)).Children(func() {
		if s.banner != "" {
			ui.Row().Style(style.Padding(10, 12, 10, 16), style.Gap(12), style.Radius(10), style.Background(style.Hex("#3b78e7").Alpha(.12)), style.Align(style.Center)).Role(ui.RoleStatus).Children(func() {
				ui.Text(s.banner).Style(style.FontSize(14), style.Grow(1), style.MinWidth(0))
				studioButton("閉じる", false, false).OnClick(func() { s.banner = ""; a.bumpScreen() })
			})
		}
		if selected == nil {
			ui.Text("保存点はまだありません。左の「今の状態を保存点にする」から作れます。").Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted), style.Padding(40, 0))
			return
		}
		cp := *selected
		ui.Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text(cp.Label).Style(style.FontSize(22), style.FontWeight(700)).Role(ui.RoleHeading)
				ui.Textf("%s · %dファイル · %s字", stamp(cp.CreatedAt), cp.FileCount, formatCount(cp.TotalVisibleTextLength)).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				if cp.Memo != "" {
					ui.Text(cp.Memo).Style(style.FontSize(14), style.LineHeight(1.7))
				}
				if isShelter(cp) {
					ui.Text("復元を実行する直前に、自動で作られた保存点です。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				}
			})
			ui.Row().Style(style.Gap(8), style.NoShrink(true)).Children(func() {
				studioButton("↺ この時点に戻す", true, false).Label("この時点に戻す").OnClick(func() {
					s.confirm = &studioConfirm{scope: "all"}
					a.bumpScreen()
				})
				if !isShelter(cp) {
					chromeButton("…", "その他の操作", 36, 36, false).PopoverMenuButton(func(m *ui.Menu) {
						m.Item("名前とメモを編集").OnClick(func() {
							a.askCheckpointDetails(cp)
						})
						m.Item("この保存点を削除").OnClick(func() {
							a.askDeleteCheckpoint(cp)
						})
					})
				}
			})
		})
		// The comparison and how it is shown.
		options := []string{"現在のプロジェクト"}
		values := []string{"current"}
		if prev != nil {
			options, values = append(options, "ひとつ前の保存点（"+stamp(prev.CreatedAt)+"）"), append(values, "prev")
		}
		for _, other := range a.checkpoints.list {
			if other.ID != cp.ID && (prev == nil || other.ID != prev.ID) {
				options, values = append(options, other.Label+"（"+stamp(other.CreatedAt)+"）"), append(values, other.ID)
			}
		}
		effective := s.compare
		if effective == "prev" && prev == nil || slices.Index(values, effective) < 0 {
			effective = "current"
		}
		choice := options[slices.Index(values, effective)]
		choiceSig := ui.NewSignal(choice)
		ui.Row().Style(style.Gap(16), style.Padding(12, 14), style.Radius(12), style.Background(studioPalette().strong), style.Align(style.Center)).Children(func() {
			ui.Text("比較先").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
			ui.Select(choiceSig, options).Label("比較先").Style(style.Height(36), style.MinWidth(0), style.Shrink(1), style.MaxWidth(420)).
				OnChange(func() {
					if idx := slices.Index(options, choiceSig.Peek()); idx >= 0 && values[idx] != effective {
						s.compare = values[idx]
						s.scroll++
						a.bumpScreen()
					}
				})
			ui.Box().Style(style.Grow(1))
			ui.Row().Style(style.NoShrink(true), style.Radius(8), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Overflow(style.Clip)).Role(ui.RoleGroup).Label("差分の表示方法").Children(func() {
				for _, mode := range []struct {
					label string
					side  bool
				}{{"変わった所だけ", false}, {"左右に並べる", true}} {
					mode := mode
					b := ui.ButtonBase().Key(mode.label).Label(mode.label).AccessSelected(s.side == mode.side).Style(style.Height(34), style.Padding(0, 12))
					if s.side == mode.side {
						b.Style(style.Background(style.Palette.SurfaceHover))
					}
					b.Children(func() {
						ui.Text(mode.label).Style(style.FontSize(13), style.TextColor(style.Palette.Text)).Role(ui.RoleNone)
					}).OnClick(func() {
						s.side = mode.side
						a.bumpScreen()
					})
				}
			})
		})
		a.studioComparison(cp, target, older)
	})
}

type studioLabels struct{ oldLabel, newLabel, oldSide, newSide string }

func (a *application) studioComparison(cp document.Checkpoint, target *document.Checkpoint, older bool) {
	s, p := a.checkpoints.studio, studioPalette()
	labels := studioLabels{"この保存点（" + stamp(cp.CreatedAt) + "）", "現在のプロジェクト", "保存点", "現在"}
	if target != nil && older {
		labels = studioLabels{target.Label + "（" + stamp(target.CreatedAt) + "）", "この保存点（" + stamp(cp.CreatedAt) + "）", "比較先", "この保存点"}
	} else if target != nil {
		labels = studioLabels{"この保存点（" + stamp(cp.CreatedAt) + "）", target.Label + "（" + stamp(target.CreatedAt) + "）", "この保存点", "比較先"}
	}
	d := a.studioDiff(&cp, target, older)
	ui.Row().Style(style.Gap(16), style.Align(style.End)).Children(func() {
		summary := d.Summary
		if d.Empty {
			summary = "変更はありません"
		}
		ui.Text(summary).Style(style.FontSize(16), style.FontWeight(700), style.MinWidth(0), style.Shrink(1))
		ui.Text(labels.oldLabel+" → "+labels.newLabel).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.MinWidth(0), style.Shrink(1))
		a.studioStats(d.Plus, d.Minus, "字")
	})
	if target == nil && len(s.unavailable) > 0 {
		ui.Textf("読み込めなかった現在のファイル%d件は比較から外しています。", len(s.unavailable)).Style(style.FontSize(13), style.TextColor(style.Palette.Warning))
	}
	if !d.Empty {
		ui.Row().Style(style.Gap(16)).Children(func() {
			ui.RichText(func() {
				ui.Text("消えた文").Style(style.Strikethrough(true), style.Background(p.delBg), style.TextColor(p.delInk))
				ui.Text(labels.oldSide + "にだけある")
			}).Style(style.FontSize(12))
			ui.RichText(func() {
				ui.Text("加わった文").Style(style.Background(p.insBg), style.TextColor(p.insInk))
				ui.Text(labels.newSide + "にだけある")
			}).Style(style.FontSize(12))
		})
	}
	snapshotIsOld := target == nil || !older
	added := 0
	for _, e := range s.entries {
		if e.Left == nil && e.Right != nil {
			added++
		}
	}
	_ = added
	ui.Column().Style(style.Gap(12), style.Width(style.Fill)).Children(func() {
		for i, f := range d.Files {
			a.studioFileCard(f, i, labels, cp, snapshotIsOld, target == nil)
		}
		if len(d.OrderChanges) > 0 {
			a.studioOrderCard(d.OrderChanges, len(d.Files), labels)
		}
		if !d.Empty && d.UnchangedCount > 0 {
			ui.Textf("✓ 変更のないファイル %d件は省略しています", d.UnchangedCount).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
		}
		if d.Empty {
			ui.Text("比較先と同じ内容です。戻しても何も変わりません。").Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted), style.Padding(24, 0))
		}
		ui.Text("戻すときは、直前の状態を「"+shelterLabel+"」として自動で保存します。").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
	})
}

func (a *application) studioStats(plus, minus int, unit string) {
	p := studioPalette()
	if plus == 0 && minus == 0 {
		return
	}
	ui.Row().Style(style.Gap(8), style.NoShrink(true)).Children(func() {
		if plus > 0 {
			ui.Text("+"+formatCount(plus)+unit).Style(style.FontSize(13), style.FontWeight(650), style.TextColor(p.insInk))
		}
		if minus > 0 {
			ui.Text("−"+formatCount(minus)+unit).Style(style.FontSize(13), style.FontWeight(650), style.TextColor(p.delInk))
		}
	})
}

func (a *application) cardOpen(key string, index int) bool {
	s := a.checkpoints.studio
	if open, ok := s.open[key]; ok {
		return open
	}
	return index == 0
}

var diffKindLabels = map[string]string{"changed": "変更", "added": "追加", "removed": "削除", "relocated": "移動"}

func (a *application) studioFileCard(f document.FileDiff, index int, labels studioLabels, cp document.Checkpoint, snapshotIsOld, againstCurrent bool) {
	s, p := a.checkpoints.studio, studioPalette()
	open := a.cardOpen(f.Key, index)
	ui.Column().Key("file:"+f.Key).Style(style.Width(style.Fill), style.Radius(10), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(p.panel), style.Overflow(style.Clip)).Children(func() {
		ui.Row().Style(style.Padding(6, 12, 6, 6), style.Gap(10), style.Align(style.Center)).Children(func() {
			toggle := ui.ButtonBase().Label(f.Name).Expanded(open).Style(
				style.Grow(1), style.MinWidth(0), style.Height(36), style.Padding(0, 8), style.Gap(8),
				buttonRadius(6), style.Align(style.Center), style.Justify(style.Start),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			)
			toggle.Children(func() {
				chevron := "chevronRight"
				if open {
					chevron = "chevronDown"
				}
				ui.Icon(writingIcons[chevron]).Style(style.Width(13), style.Height(13), style.NoShrink(true), style.TextColor(style.Palette.TextMuted))
				ui.Text(f.Name).Style(style.FontSize(14), style.FontWeight(700), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1)).Role(ui.RoleNone)
				if f.Folder != "" {
					ui.Text(f.Folder).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1)).Role(ui.RoleNone)
				}
				badge := f.RelocationLabel
				if badge == "" {
					badge = diffKindLabels[f.Kind]
				}
				bg := p.strong
				if f.Kind == "added" {
					bg = p.insBg
				}
				ui.Text(badge).Style(style.FontSize(11), style.FontWeight(650), style.Padding(2, 8), style.Radius(10), style.Background(bg), style.NoShrink(true)).Role(ui.RoleNone)
			}).OnClick(func() { s.open[f.Key] = !open; a.bumpScreen() })
			a.studioStats(f.Plus, f.Minus, "")
			// 「このファイルだけ戻す」 restores the checkpoint's side of the pair.
			file := f.Old
			if !snapshotIsOld {
				file = f.New
			}
			if file != nil {
				relocated := ""
				for _, e := range s.entries {
					if e.Left != nil && document.ComparePathKey(e.Left.Path) == document.ComparePathKey(file.Path) && e.Match == "relocated" && e.Right != nil {
						relocated = e.Right.Path
					}
				}
				rel, err := document.RelativeStoredPath(a.checkpointWork(), file.Path)
				if err == nil {
					fileName := file.Name
					studioButton("このファイルだけ戻す", false, false).OnClick(func() {
						s.confirm = &studioConfirm{scope: "file", rel: rel, name: fileName, relocatedFrom: relocated}
						a.bumpScreen()
					})
				}
			}
		})
		if open {
			a.studioFileBody(f, labels)
		}
	})
}

func (a *application) segmentSpans(segments []document.Segment, keep byte) []ui.Span {
	p := studioPalette()
	var spans []ui.Span
	for _, seg := range segments {
		switch {
		case seg.Kind == 'd' && keep != 'a':
			spans = append(spans, ui.Span{Text: seg.Text, Style: style.Of(style.Strikethrough(true), style.Background(p.delBg), style.TextColor(p.delInk))})
		case seg.Kind == 'a' && keep != 'd':
			spans = append(spans, ui.Span{Text: seg.Text, Style: style.Of(style.Background(p.insBg), style.TextColor(p.insInk), style.Underline(true))})
		case seg.Kind == 's':
			spans = append(spans, ui.Span{Text: seg.Text})
		}
	}
	if len(spans) == 0 {
		spans = []ui.Span{{Text: ""}}
	}
	return spans
}

func (a *application) prose(spans []ui.Span) ui.Element {
	return ui.Spans(spans).Style(style.Font(a.settings.family), style.FontSize(16), style.LineHeight(2), style.Grow(1), style.MinWidth(0))
}

func (a *application) studioFileBody(f document.FileDiff, labels studioLabels) {
	s, p := a.checkpoints.studio, studioPalette()
	rows := f.Rows
	if !s.all[f.Key] && len(rows) > studioMaxRows {
		rows = rows[:studioMaxRows]
	}
	divider := func(e ui.Element) ui.Element {
		return e.Style(style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0))
	}
	lineNo := func(n int, width float32) {
		ui.Text(strconv.Itoa(n)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Width(width), style.NoShrink(true), style.TextAlign(style.End), style.Padding(6, 14, 0, 0))
	}
	if f.Kind == "relocated" && f.Old != nil && f.New != nil {
		divider(ui.Column().Style(style.Padding(14, 20), style.Gap(6))).Children(func() {
			ui.Text(labels.oldLabel).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Text(f.Old.Path).Style(style.FontSize(14))
			ui.Text(labels.newLabel).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Text(f.New.Path).Style(style.FontSize(14))
		})
	}
	if f.Kind == "added" || f.Kind == "removed" {
		source, note := f.New, fmt.Sprintf("新しく加わったファイルです（+%s字）", formatCount(f.Plus))
		if f.Kind == "removed" {
			source, note = f.Old, fmt.Sprintf("%sにはないファイルです（−%s字）", labels.newSide, formatCount(f.Minus))
		}
		divider(ui.Text(note).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Padding(14, 20)))
		if source != nil {
			for _, para := range document.LeadingParagraphs(source.Text, 3) {
				kind := byte('a')
				if f.Kind == "removed" {
					kind = 'd'
				}
				divider(ui.Row().Key(para.Line).Style(style.Padding(14, 24, 16, 0))).Children(func() {
					lineNo(para.Line, 52)
					a.prose(a.segmentSpans([]document.Segment{{Kind: kind, Text: para.Text}}, 0))
				})
			}
		}
	}
	if len(rows) > 0 && s.side {
		divider(ui.Row().Style(style.Background(p.strong))).Children(func() {
			ui.Text(labels.oldLabel).Style(style.FontSize(12), style.FontWeight(700), style.Grow(1), style.Basis(0), style.Padding(8, 18), style.BorderColor(style.Palette.Border), style.BorderWidth(0, 1, 0, 0))
			ui.Text(labels.newLabel).Style(style.FontSize(12), style.FontWeight(700), style.Grow(1), style.Basis(0), style.Padding(8, 18))
		})
	}
	for _, row := range rows {
		segments := document.RowSegments(row)
		ui.Column().Key(fmt.Sprint(row.OldLine, ":", row.NewLine)).Style(style.Width(style.Fill)).Children(func() {
			if row.GapBefore > 0 {
				divider(ui.Textf("⋯ %d段落 変更なし", row.GapBefore).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.Padding(6, 20), style.Background(p.strong), style.Width(style.Fill)))
			}
			if !s.side {
				line := row.NewLine
				if !row.HasNew {
					line = row.OldLine
				}
				divider(ui.Row().Style(style.Padding(14, 24, 16, 0))).Children(func() {
					lineNo(line, 52)
					a.prose(a.segmentSpans(segments, 0))
				})
				return
			}
			divider(ui.Row()).Children(func() {
				col := func(has bool, n int, keep byte, missing string, border bool) {
					e := ui.Column().Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Gap(4), style.Padding(14, 18, 16))
					if border {
						e.Style(style.BorderColor(style.Palette.Border), style.BorderWidth(0, 1, 0, 0))
					}
					e.Children(func() {
						if has {
							ui.Text(strconv.Itoa(n)).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							a.prose(a.segmentSpans(segments, keep))
						} else {
							ui.Text(missing).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted))
						}
					})
				}
				col(row.HasOld, row.OldLine, 'd', "（この時点ではまだありません）", true)
				col(row.HasNew, row.NewLine, 'a', "（この段落はなくなっています）", false)
			})
		})
	}
	if len(f.Rows) > len(rows) {
		divider(ui.Row().Style(style.Padding(10, 20), style.Gap(12), style.Align(style.Center))).Children(func() {
			ui.Textf("ほかに %d 段落の変更があります", len(f.Rows)-len(rows)).Style(style.FontSize(13), style.Grow(1))
			studioButton("すべて表示", false, false).OnClick(func() { s.all[f.Key] = true; a.bumpScreen() })
		})
	}
	if f.Kind == "changed" && len(f.Rows) == 0 {
		divider(ui.Text("空行だけが変わっています。").Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.Padding(14, 20)))
	}
}

func (a *application) studioOrderCard(changes []document.OrderChange, index int, labels studioLabels) {
	s, p := a.checkpoints.studio, studioPalette()
	open := a.cardOpen("order", index)
	ui.Column().Key("order").Style(style.Width(style.Fill), style.Radius(10), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(p.panel), style.Overflow(style.Clip)).Children(func() {
		ui.Row().Style(style.Padding(6, 12, 6, 6), style.Gap(10), style.Align(style.Center)).Children(func() {
			toggle := ui.ButtonBase().Label("フォルダーの並び順").Expanded(open).Style(
				style.Grow(1), style.MinWidth(0), style.Height(36), style.Padding(0, 8), style.Gap(8),
				buttonRadius(6), style.Align(style.Center), style.Justify(style.Start),
				style.Hover(style.Background(style.Palette.SurfaceHover)),
			)
			toggle.Children(func() {
				chevron := "chevronRight"
				if open {
					chevron = "chevronDown"
				}
				ui.Icon(writingIcons[chevron]).Style(style.Width(13), style.Height(13), style.NoShrink(true), style.TextColor(style.Palette.TextMuted))
				ui.Text("フォルダーの並び順").Style(style.FontSize(14), style.FontWeight(700)).Role(ui.RoleNone)
				ui.Text("並び順").Style(style.FontSize(11), style.FontWeight(650), style.Padding(2, 8), style.Radius(10), style.Background(p.strong)).Role(ui.RoleNone)
			}).OnClick(func() { s.open["order"] = !open; a.bumpScreen() })
			studioButton("並び順だけ戻す", false, false).OnClick(func() {
				s.confirm = &studioConfirm{scope: "order"}
				a.bumpScreen()
			})
		})
		if !open {
			return
		}
		for _, change := range changes {
			ui.Column().Key(change.Folder).Style(style.Padding(14, 20), style.Gap(6), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
				if len(changes) > 1 {
					folder := change.Folder
					if folder == "" {
						folder = "プロジェクト直下"
					}
					ui.Text(folder).Style(style.FontSize(12), style.FontWeight(700))
				}
				ui.Text(labels.oldLabel).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Text(strings.Join(change.Before, " → ")).Style(style.FontSize(14))
				ui.Text(labels.newLabel).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
				ui.Text(strings.Join(change.After, " → ")).Style(style.FontSize(14))
			})
		}
	})
}

// studioDialog is the screen's own question before a restore.
func (a *application) studioDialog() {
	c := ui.Current()
	s := a.checkpoints.studio
	if s == nil || s.confirm == nil {
		return
	}
	selected, _, _, _ := a.studioTarget()
	if selected == nil {
		s.confirm = nil
		return
	}
	cp, q := *selected, *s.confirm
	at := stamp(cp.CreatedAt)
	title, body := "", ""
	switch q.scope {
	case "all":
		added := 0
		for _, e := range s.entries {
			if e.Left == nil && e.Right != nil {
				added++
			}
		}
		title, body = "「"+cp.Label+"」の時点に戻す", fmt.Sprintf("%dファイルの本文と、フォルダーの並び順を %s の状態に戻します。", cp.FileCount, at)
		if added > 0 {
			body += fmt.Sprintf("保存点のあとで加わった%dファイルはごみ箱へ移します。", added)
		}
	case "order":
		title, body = "フォルダーの並び順だけ戻す", "本文には手を触れず、フォルダーの並び順だけを "+at+" の状態に戻します。"
	default:
		title, body = "「"+q.name+"」だけ戻す", "このファイルの本文を "+at+" の状態に戻します。ほかのファイルはそのままです。"
	}
	width := c.Size().Get().Width
	openSig := ui.NewSignal(true)
	ui.Watch(openSig.Get, func(v, _ bool) {
		if !v && s.confirm != nil {
			s.confirm = nil
			a.bumpScreen()
		}
	})
	runRestore := func() {
		s.confirm = nil
		ok := false
		switch q.scope {
		case "all":
			ok = a.restoreCheckpoint(cp, true)
		case "order":
			ok = a.restoreCheckpointOrder(cp)
		default:
			ok = a.restoreCheckpointFile(cp, q.rel, q.relocatedFrom)
		}
		if ok {
			what := "「" + q.name + "」を戻しました。"
			switch q.scope {
			case "all":
				what = "「" + cp.Label + "」の時点に戻しました。"
			case "order":
				what = "フォルダーの並び順を戻しました。"
			}
			s.banner = what + "直前の状態は「" + shelterLabel + "」として保存してあります。"
			s.selected = cp.ID
			a.loadStudioCurrent()
		}
		a.bumpAll()
	}
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Hex("#000000").Alpha(.32)))
		panel.Key("checkpoint confirm").Label(title).Style(
			style.Width(460), style.MaxWidth(max(0, width-32)),
			style.Padding(24), style.Gap(14), style.Radius(14),
			style.Background(studioPalette().panel),
			style.Shadow(style.BoxShadow{Y: 24, Blur: 60, Color: style.Hex("#000000").Alpha(.2)}),
		)
		ui.Text(title).Style(style.FontSize(18), style.FontWeight(700)).Role(ui.RoleHeading)
		ui.Text(body).Style(style.FontSize(14), style.LineHeight(1.8))
		ui.Text("今の状態は「"+shelterLabel+"」として自動で保存されるので、あとから元に戻せます。").Style(style.FontSize(13), style.LineHeight(1.7), style.Padding(10, 12), style.Radius(8), style.Background(studioPalette().strong), style.TextColor(style.Palette.
			TextMuted))
		ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
			studioButton("キャンセル", false, false).OnClick(func() {
				s.confirm = nil
				a.bumpScreen()
			})
			studioButton("戻す", true, false).AutoFocus().OnClick(runRestore)
		})
	})
}

// checkpointDetailsDialog is 「名前とメモを編集」.
func (a *application) checkpointDetailsDialog() {
	c := ui.Current()
	e := a.checkpoints.edit
	if e == nil {
		return
	}
	colors := portalColors()
	width := c.Size().Get().Width
	openSig := ui.NewSignal(true)
	ui.Watch(openSig.Get, func(v, _ bool) {
		if !v && a.checkpoints.edit == e {
			a.checkpoints.edit = nil
			a.bumpModals()
		}
	})
	ui.DialogBase(openSig, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.Hex("#000000").Alpha(.32)))
		panel.Key("checkpoint details").Label("名前とメモを編集").Style(
			style.Width(440), style.MaxWidth(max(0, width-32)),
			style.Background(colors.band), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
			style.Radius(10), style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{Y: 12, Blur: 32, Color: style.Hex("#000000").Alpha(.32)}),
		)
		ui.Text("名前とメモを編集").Style(style.FontSize(15), style.FontWeight(650), style.Padding(10, 14), style.Background(colors.page), style.Width(style.Fill), style.BorderColor(style.Palette.
			Border), style.BorderWidth(0, 0, 1, 0)).Role(ui.RoleHeading)
		ui.Column().Style(style.Padding(14), style.Gap(8)).Children(func() {
			ui.Text("名前").Style(style.FontSize(13))
			ui.TextInput(bindField(&e.label)).Placeholder("例：第2稿に入る前").OnSubmit(func() {
				a.saveCheckpointDetails()
			}).Label("名前").Style(style.Height(32)).AutoFocus()

			ui.Text("メモ").Style(style.FontSize(13))
			ui.TextArea(bindField(&e.memo)).Placeholder("例: 終盤の分岐前。会話のテンポを試す").Label("メモ").Style(style.Height(96))
			ui.Row().Style(style.Gap(8), style.Justify(style.End), style.Padding(6, 0, 0)).Children(func() {
				setupButton(colors, "キャンセル", false, false).Style(style.MinWidth(88)).OnClick(func() {
					a.checkpoints.edit = nil
					a.bumpModals()
				})
				setupButton(colors, "変更", false, true).Style(style.MinWidth(88)).OnClick(func() {
					a.saveCheckpointDetails()
				})
			})
		})
	})
}

// --- the files panel's section (WorkspaceSidebar's renderSnapshotSection) ----

func (a *application) checkpointSection(disabled bool) {
	if a.checkpointWork() == "" || !a.state.settingBool("showCheckpointSection", true) {
		return
	}
	colors := panelTheme()
	collapsed := a.state.settingBool("checkpointSectionCollapsed", false)
	list := a.checkpoints.list
	var manual, shelters []document.Checkpoint
	for _, cp := range list {
		if isShelter(cp) {
			if len(shelters) < 3 {
				shelters = append(shelters, cp)
			}
		} else {
			manual = append(manual, cp)
		}
	}
	allManual := len(manual)
	manual = manual[:min(5, len(manual))]
	padBottom := float32(9)
	if collapsed {
		padBottom = 7
	}
	ui.Column().Key("checkpoint dock").Style(style.NoShrink(true), style.MaxHeight(260), style.BorderColor(style.Palette.Border), style.BorderWidth(1, 0, 0, 0), style.Padding(7, 10, padBottom)).
		Role(ui.RoleGroup).Label("スナップショット").Children(func() {
		headerPadBottom := float32(5)
		if collapsed {
			headerPadBottom = 0
		}
		ui.Row().Style(style.MinHeight(28), style.Gap(8), style.Align(style.Center), style.Padding(0, 1, headerPadBottom)).Children(func() {
			chevron := "chevronDown"
			if collapsed {
				chevron = "chevronRight"
			}
			toggleHovered := ui.NewSignal(false)
			toggle := ui.ButtonBase().Label("チェックポイント").Expanded(!collapsed).
				Style(style.Grow(1), style.MinWidth(0), style.Height(24), style.Gap(6), style.Align(style.Center), style.Justify(style.Start)).
				OnHover(toggleHovered.Set)
			ink := func() style.Color {
				if toggleHovered.Get() {
					return style.Palette.Text
				}
				return style.Palette.TextMuted
			}
			toggle.Children(func() {
				ui.Icon(writingIcons[chevron]).Style(style.Width(11), style.Height(11), style.NoShrink(true), style.TextColor(ink))
				ui.Text("チェックポイント").Style(style.FontSize(12), style.FontWeight(700), style.TextColor(ink), style.SingleLine(true)).Role(ui.RoleNone)
			}).OnClick(func() {
				a.state.setSettingBool("checkpointSectionCollapsed", !collapsed)
				a.saveState()
				a.bumpPanels()
			})
			plusSize := float32(13)
			if collapsed {
				plusSize = 12
			}
			addHovered := ui.NewSignal(false)
			addBtn := ui.ButtonBase().Role(ui.RoleButton).
				Label("今の状態を保存点にする（Ctrl+Shift+S）").Tooltip("今の状態を保存点にする（Ctrl+Shift+S）").
				Style(style.Width(22), style.Height(22), buttonRadius(5), style.Align(style.Center), style.Justify(style.Center)).
				FocusRingOffset(-2).Disabled(disabled)
			if !disabled {
				addBtn.Style(styleHoverPressed(style.Background(style.Palette.SurfaceHover))).OnHover(addHovered.Set)
			}
			addInk := func() style.Color {
				if disabled {
					return style.Palette.TextMuted.Alpha(.45)
				}
				if addHovered.Get() {
					return style.Palette.Text
				}
				return style.Palette.TextMuted
			}
			addBtn.Children(func() {
				ui.Icon(writingIcons["plus"]).Style(style.Width(plusSize), style.Height(plusSize), style.NoShrink(true), style.TextColor(addInk))
			}).OnClick(a.quickCheckpoint)
		})
		if collapsed {
			return
		}
		ui.ScrollView().Key("checkpoint list").Style(style.MinHeight(0), style.Shrink(1)).TrackScroll(a.scrollState("panel:checkpoints")).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(2), style.Padding(1, 1, 4)).Children(func() {
				if len(manual) == 0 && len(shelters) == 0 {
					ui.Text("チェックポイントはまだありません").Style(style.FontSize(11), style.TextColor(colors.faint), style.Padding(4, 6))
					return
				}
				if len(manual) == 0 {
					ui.Text("手動チェックポイントはまだありません").Style(style.FontSize(11), style.TextColor(colors.faint), style.Padding(4, 6))
				}
				for _, cp := range manual {
					a.checkpointItem(cp, disabled)
				}
				label := "チェックポイント画面で見る"
				if allManual > len(manual) {
					label = fmt.Sprintf("すべて見る（%d件）", len(list))
				}
				ui.ButtonBase().Label(label).Style(style.Padding(2, 6), buttonRadius(4), style.AlignSelf(style.Start), style.Margin(4, 0, 0)).Disabled(disabled).Children(func() {
					ui.Text(label).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Role(ui.RoleNone)
				}).OnClick(func() { a.openCheckpointStudio("") })
				if len(shelters) > 0 {
					s := &a.checkpoints
					chevron := "chevronRight"
					if s.shelterOpen {
						chevron = "chevronDown"
					}
					ui.ButtonBase().Label(shelterLabel).Expanded(s.shelterOpen).Style(style.Height(24), style.Gap(6), style.Align(style.Center), style.Justify(style.Start)).Children(func() {
						ui.Icon(writingIcons[chevron]).Style(style.Width(11), style.Height(11), style.NoShrink(true), style.TextColor(style.Palette.TextMuted))
						ui.Text(shelterLabel).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true)).Role(ui.RoleNone)
						ui.Textf("%d件", len(shelters)).Style(style.FontSize(11), style.TextColor(colors.faint), style.SingleLine(true)).Role(ui.RoleNone)
					}).OnClick(func() { s.shelterOpen = !s.shelterOpen; a.bumpPanels() })
					if s.shelterOpen {
						for _, cp := range shelters {
							a.checkpointItem(cp, disabled)
						}
					}
				}
			})
		})
	})
}

func (a *application) checkpointItem(cp document.Checkpoint, disabled bool) {
	colors := panelTheme()
	tooltip := cp.Label
	if cp.Memo != "" {
		tooltip += "\n" + cp.Memo
	}
	ui.Row().Key("cp:"+cp.ID).Style(style.Width(style.Fill), style.Gap(4), style.Padding(1, 0, 1, 6), style.Radius(5), style.Align(style.Center)).Children(func() {
		bodyHovered := ui.NewSignal(false)
		body := ui.ButtonBase().Label(cp.Label).Tooltip(tooltip+"\nクリックで変更を見る").
			Style(style.Grow(1), style.MinWidth(0), style.Height(22), style.Gap(6), style.Align(style.Center), style.Justify(style.Start)).
			Disabled(disabled).OnHover(bodyHovered.Set)
		ink := func() style.Color {
			if bodyHovered.Get() {
				return style.Palette.Text
			}
			return style.Palette.TextMuted
		}
		body.Children(func() {
			ui.Text(cp.Label).Style(style.FontSize(12), style.FontWeight(700), style.TextColor(ink), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1)).Role(ui.RoleNone)
			if isShelter(cp) {
				ui.Text("退避").Style(style.FontSize(10), style.Padding(0, 4), style.Radius(3), style.Background(colors.strong), style.TextColor(style.Palette.TextMuted), style.NoShrink(true)).Role(ui.RoleNone)
			}
			ui.Box().Style(style.Grow(1))
			ui.Text(a.checkpointAge(cp.CreatedAt)).Style(style.FontSize(10), style.TextColor(colors.faint), style.SingleLine(true), style.NoShrink(true)).Role(ui.RoleNone)
		}).OnClick(func() { a.openCheckpointStudio(cp.ID) })
		chromeButton("･･･", cp.Label+"のメニュー", 22, 20, disabled).PopoverMenuButton(func(m *ui.Menu) {
			t := msTime(cp.CreatedAt)
			m.Item(fmt.Sprintf("作成日時　%04d-%02d-%02d %02d:%02d", t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute())).Disabled(true)
			// Tauri counts the spaces as the countWhitespace setting says.
			length := cp.TotalVisibleTextLength
			if a.settings.countWhitespace {
				length = cp.TotalTextLength
			}
			m.Item(fmt.Sprintf("規模　%d 原稿 / %s字", cp.FileCount, formatCount(length))).Disabled(true)
			memo := cp.Memo
			if memo == "" {
				memo = "なし"
			}
			m.Item("メモ　" + memo).Disabled(true)
			m.Separator()
			m.Item("変更を見る").OnClick(func() {
				a.openCheckpointStudio(cp.ID)
			})
			if cp.Reason == document.CheckpointManual {
				m.Item("名前とメモを編集").OnClick(func() {
					a.askCheckpointDetails(cp)
				})
			}
			m.Item("この時点に戻す").OnClick(func() {
				a.askRestoreCheckpoint(cp)
			})
			if cp.Reason == document.CheckpointManual {
				m.Item("削除").OnClick(func() {
					a.askDeleteCheckpoint(cp)
				})
			}
		})
	})
}

// checkpointStatus is the status bar's CheckpointStatus.
func (a *application) checkpointStatus(joined bool) {
	if !a.showCheckpointStatus() {
		return
	}

	b := ui.ButtonBase().Key("checkpoint status").
		Label(func() string {
			_ = a.ui.status.Get()
			label, _, _ := a.checkpointStatusLabel()
			return label
		}).
		Tooltip(func() string {
			_ = a.ui.status.Get()
			_, tooltip, _ := a.checkpointStatusLabel()
			return tooltip
		}).
		Style(
			style.Height(20), style.Padding(0, 5), style.Gap(4), style.Align(style.Center), style.Radius(4), style.NoShrink(true),
			style.Hover(style.Background(style.Palette.SurfaceHover)),
		)
	if joined {
		b.Style(style.NoShrink(false), style.Shrink(1), style.MinWidth(0), style.Overflow(style.Clip))
	}
	b.Children(func() {
		if !joined {
			panelIcon("checkpoint", 13, style.Palette.TextMuted)
		}
		ui.Text(func() string {
			_ = a.ui.status.Get()
			label, _, _ := a.checkpointStatusLabel()
			return label
		}).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0)).Role(ui.RoleNone)
	}).OnClick(func() {
		_, _, latest := a.checkpointStatusLabel()
		if latest == nil {
			a.quickCheckpoint()
		} else {
			a.openCheckpointStudio(latest.ID)
		}
	})
}
