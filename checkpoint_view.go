package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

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
}

func (a *application) closeCheckpointStudio() {
	a.checkpoints.studio = nil
	a.focusManuscript()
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
	side, panel, strong, delBg, delInk, insBg, insInk, accent ui.Color
}

func studioPalette(c *ui.Context) studioColors {
	t := c.Theme()
	if t.Dark {
		// checkpointStudio.css: hues #3b78e7 and #e8761e at 18% over the panel,
		// ink half way to the text color.
		return studioColors{side: ui.Hex("#22292e"), panel: ui.Hex("#1f2529"), strong: ui.Hex("#2b3338"),
			delBg: ui.Hex("#e8761e").Alpha(.18), delInk: ui.Hex("#f2b98d"), insBg: ui.Hex("#3b78e7").Alpha(.18), insInk: ui.Hex("#9bbaf1"), accent: ui.Hex("#e6e9ed")}
	}
	return studioColors{side: ui.Hex("#f7f8fa"), panel: ui.Hex("#ffffff"), strong: ui.Hex("#f0f2f5"),
		delBg: ui.Hex("#e8761e").Alpha(.18), delInk: ui.Hex("#7f4b28"), insBg: ui.Hex("#3b78e7").Alpha(.18), insInk: ui.Hex("#294c8d"), accent: ui.Hex("#172033")}
}

func studioButton(c *ui.Context, label string, primary, disabled bool) ui.Element {
	t, p := c.Theme(), studioPalette(c)
	b := ui.ButtonBase(c).Label(label).Height(36).Padding(0, 14).Radius(8).Gap(6).AlignItems(ui.Center).Disabled(disabled)
	ink := t.Text
	switch {
	case primary:
		b.Background(p.accent)
		ink = t.Background
	case b.Hovered():
		b.Background(t.SurfaceHover).Border(1, t.Border)
	default:
		b.Border(1, t.Border)
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(650).TextColor(ink).SingleLine().Role(ui.RoleNone)
	})
}

func (a *application) checkpointStudioView(c *ui.Context, width float32) {
	s, t, p := a.checkpoints.studio, c.Theme(), studioPalette(c)
	ui.Column(c.Key("checkpoint studio")).Fill().Label("チェックポイント").Background(t.Background).Children(func() {
		ui.Row(c).Shrink(0).Padding(6, 24).Gap(16).AlignItems(ui.Center).BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			back := ui.ButtonBase(c).Label("本文へ戻る").Height(44).Padding(0, 12, 0, 6).Radius(8).Gap(6).AlignItems(ui.Center)
			if back.Hovered() {
				back.Background(t.SurfaceHover)
			}
			back.Children(func() {
				ui.Text(c, "‹").FontSize(18).TextColor(t.TextMuted).Role(ui.RoleNone)
				ui.Text(c, "本文へ戻る").FontSize(14).TextColor(t.TextMuted).Role(ui.RoleNone)
			}).OnClick(a.closeCheckpointStudio)
			ui.Text(c, "チェックポイント").FontSize(17).FontWeight(700).Role(ui.RoleHeading)
		})
		if a.checkpointWork() == "" {
			ui.Column(c).Grow(1).Gap(12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, "チェックポイント").FontSize(20).FontWeight(700)
				ui.Text(c, "プロジェクトを開くと、保存点を確認・復元できます。").FontSize(14).TextColor(t.TextMuted)
				studioButton(c, "本文へ戻る", true, false).OnClick(a.closeCheckpointStudio)
			})
			return
		}
		if width > 820 {
			ui.Row(c).Grow(1).MinHeight(0).Children(func() {
				ui.Column(c.Key("side")).Width(300).Shrink(0).FillHeight().Padding(20, 16, 0).Gap(16).Background(p.side).
					BorderColor(t.Border).BorderWidth(0, 1, 0, 0).Clip().Children(func() { a.studioSide(c, true) })
				ui.Scroll(c.Key(fmt.Sprint("main", s.scroll))).Grow(1).MinWidth(0).FillHeight().Children(func() { a.studioMain(c) })
			})
			return
		}
		ui.Scroll(c.Key(fmt.Sprint("stack", s.scroll))).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c.Key("side")).FillWidth().Padding(20, 16, 20).Gap(16).Background(p.side).
				BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Children(func() { a.studioSide(c, false) })
			a.studioMain(c)
		})
	})
	a.studioDialog(c)
}

func (a *application) studioSide(c *ui.Context, scroll bool) {
	s, t, p := a.checkpoints.studio, c.Theme(), studioPalette(c)
	list := a.checkpoints.list
	selected, _, _, _ := a.studioTarget()
	ui.Row(c).Padding(0, 4).AlignItems(ui.End).Children(func() {
		ui.Text(c, "保存点").FontSize(15).FontWeight(700).Grow(1).Role(ui.RoleHeading)
		ui.Text(c, fmt.Sprintf("%d件", len(list))).FontSize(12).TextColor(t.TextMuted)
	})
	ui.Column(c).Padding(12).Gap(10).Radius(10).Background(p.panel).Border(1, t.Border).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(12, 12).Radius(6).Border(2, p.accent).Shrink(0)
			ui.Column(c).Gap(2).MinWidth(0).Children(func() {
				ui.Text(c, "現在のプロジェクト").FontSize(13).FontWeight(700)
				meta := fmt.Sprintf("%dファイル", len(s.current))
				if total, ok := a.projectVisibleLength(); ok {
					meta = fmt.Sprintf("%dファイル · %s字", len(a.project.TextFiles()), formatCount(total))
				}
				ui.Text(c, meta).FontSize(12).TextColor(t.TextMuted)
			})
		})
		if s.creating {
			ui.Text(c, "保存点の名前").FontSize(12).TextColor(t.TextMuted)
			input := ui.TextInput(c, &s.draft).Label("保存点の名前").Placeholder("例：第2稿に入る前").Height(32).AutoFocus()
			if input.Submitted() {
				a.studioCreate()
			}
			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				studioButton(c, "やめる", false, false).OnClick(func() { s.creating = false })
				studioButton(c, "保存する", true, false).OnClick(a.studioCreate)
			})
		} else {
			studioButton(c, "＋ 今の状態を保存点にする", false, false).FillWidth().OnClick(func() { s.creating, s.draft = true, "" })
		}
	})
	ui.TextInput(c, &s.query).Label("名前・メモで絞り込む").Placeholder("名前・メモで絞り込む").Height(32)
	auto := 0
	for _, cp := range list {
		if isShelter(cp) {
			auto++
		}
	}
	ui.Checkbox(c, &s.showAuto, fmt.Sprintf("自動退避も表示（%d件）", auto)).FontSize(12)
	needle := strings.ToLower(strings.TrimSpace(s.query))
	type group struct {
		label string
		items []document.Checkpoint
	}
	var groups []group
	for _, cp := range list {
		if !s.showAuto && isShelter(cp) && (selected == nil || cp.ID != selected.ID) {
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
	body := func() {
		for _, g := range groups {
			ui.Text(c.Key("day "+g.label), g.label).FontSize(11).FontWeight(700).TextColor(t.TextMuted).Padding(8, 4, 2)
			for _, cp := range g.items {
				on := selected != nil && cp.ID == selected.ID
				b := ui.ButtonBase(c.Key(cp.ID)).Label(cp.Label).Selected(on).FillWidth().Padding(8, 10).Radius(8).Gap(10).AlignItems(ui.Start).Justify(ui.Start)
				if on {
					b.Background(p.panel).Border(1.5, t.Text)
				} else if b.Hovered() {
					b.Background(t.SurfaceHover)
				}
				b.Children(func() {
					dot := p.accent
					if isShelter(cp) {
						dot = t.TextMuted
					}
					ui.Box(c).Size(8, 8).Radius(4).Background(dot).Shrink(0).Margin(5, 0, 0)
					ui.Column(c).Gap(2).MinWidth(0).Grow(1).Children(func() {
						ui.Text(c, cp.Label).FontSize(13).FontWeight(650).TextColor(t.Text).SingleLine().Ellipsis("…").Role(ui.RoleNone)
						meta := fmt.Sprintf("%s · %dファイル", clock(cp.CreatedAt), cp.FileCount)
						if !isShelter(cp) {
							meta += " · " + formatCount(cp.TotalVisibleTextLength) + "字"
						}
						ui.Text(c, meta).FontSize(11).TextColor(t.TextMuted).Role(ui.RoleNone)
						if cp.Memo != "" && !isShelter(cp) {
							ui.Text(c, cp.Memo).FontSize(11).TextColor(t.TextMuted).SingleLine().Ellipsis("…").Role(ui.RoleNone)
						}
					})
				}).OnClick(func() { s.selected, s.compare = cp.ID, "current"; s.scroll++ })
			}
		}
		if len(groups) == 0 {
			text := "保存点はまだありません"
			if len(list) > 0 {
				text = "一致する保存点はありません"
			}
			ui.Text(c, text).FontSize(12).TextColor(t.TextMuted).Padding(8, 4)
		}
	}
	if scroll {
		ui.Scroll(c.Key("groups")).Grow(1).MinHeight(0).Role(ui.RoleNavigation).Label("保存点の一覧").Children(func() {
			ui.Column(c).FillWidth().Gap(2).Padding(0, 0, 20).Children(body)
		})
	} else {
		ui.Column(c.Key("groups")).FillWidth().Gap(2).Role(ui.RoleNavigation).Label("保存点の一覧").Children(body)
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
	}
}

func (a *application) studioMain(c *ui.Context) {
	s, t := a.checkpoints.studio, c.Theme()
	selected, prev, target, older := a.studioTarget()
	ui.Column(c.Key("main")).FillWidth().MaxWidth(980).AlignSelf(ui.Center).Padding(24, 28, 40).Gap(20).Children(func() {
		if s.banner != "" {
			ui.Row(c).Padding(10, 12, 10, 16).Gap(12).Radius(10).Background(ui.Hex("#3b78e7").Alpha(.12)).AlignItems(ui.Center).Role(ui.RoleStatus).Children(func() {
				ui.Text(c, s.banner).FontSize(14).Grow(1).MinWidth(0)
				studioButton(c, "閉じる", false, false).OnClick(func() { s.banner = "" })
			})
		}
		if selected == nil {
			ui.Text(c, "保存点はまだありません。左の「今の状態を保存点にする」から作れます。").FontSize(14).TextColor(t.TextMuted).Padding(40, 0)
			return
		}
		cp := *selected
		ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, cp.Label).FontSize(22).FontWeight(700).Role(ui.RoleHeading)
				ui.Text(c, fmt.Sprintf("%s · %dファイル · %s字", stamp(cp.CreatedAt), cp.FileCount, formatCount(cp.TotalVisibleTextLength))).FontSize(13).TextColor(t.TextMuted)
				if cp.Memo != "" {
					ui.Text(c, cp.Memo).FontSize(14).LineHeight(1.7)
				}
				if isShelter(cp) {
					ui.Text(c, "復元を実行する直前に、自動で作られた保存点です。").FontSize(13).TextColor(t.TextMuted)
				}
			})
			ui.Row(c).Gap(8).Shrink(0).Children(func() {
				studioButton(c, "↺ この時点に戻す", true, false).Label("この時点に戻す").OnClick(func() { s.confirm = &studioConfirm{scope: "all"} })
				if !isShelter(cp) {
					chromeButton(c, "…", "その他の操作", 36, 36, false).PopoverMenuButton(func(m *ui.Menu) {
						if m.Item("名前とメモを編集").Chosen() {
							a.askCheckpointDetails(cp)
						}
						if m.Item("この保存点を削除").Chosen() {
							a.askDeleteCheckpoint(cp)
						}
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
		ui.Row(c).Gap(16).Padding(12, 14).Radius(12).Background(studioPalette(c).strong).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "比較先").FontSize(13).TextColor(t.TextMuted).Shrink(0)
			ui.Select(c, &choice, options).Label("比較先").Height(36).MinWidth(0).Shrink(1).MaxWidth(420)
			ui.Box(c).Grow(1)
			ui.Row(c).Shrink(0).Radius(8).Border(1, t.Border).Clip().Role(ui.RoleGroup).Label("差分の表示方法").Children(func() {
				for _, mode := range []struct {
					label string
					side  bool
				}{{"変わった所だけ", false}, {"左右に並べる", true}} {
					b := ui.ButtonBase(c.Key(mode.label)).Label(mode.label).Selected(s.side == mode.side).Height(34).Padding(0, 12)
					if s.side == mode.side {
						b.Background(t.SurfaceHover)
					}
					b.Children(func() { ui.Text(c, mode.label).FontSize(13).TextColor(t.Text).Role(ui.RoleNone) }).OnClick(func() { s.side = mode.side })
				}
			})
		})
		if next := values[slices.Index(options, choice)]; next != effective {
			s.compare = next
			s.scroll++
		}
		a.studioComparison(c, cp, target, older)
	})
}

type studioLabels struct{ oldLabel, newLabel, oldSide, newSide string }

func (a *application) studioComparison(c *ui.Context, cp document.Checkpoint, target *document.Checkpoint, older bool) {
	s, t, p := a.checkpoints.studio, c.Theme(), studioPalette(c)
	labels := studioLabels{"この保存点（" + stamp(cp.CreatedAt) + "）", "現在のプロジェクト", "保存点", "現在"}
	if target != nil && older {
		labels = studioLabels{target.Label + "（" + stamp(target.CreatedAt) + "）", "この保存点（" + stamp(cp.CreatedAt) + "）", "比較先", "この保存点"}
	} else if target != nil {
		labels = studioLabels{"この保存点（" + stamp(cp.CreatedAt) + "）", target.Label + "（" + stamp(target.CreatedAt) + "）", "この保存点", "比較先"}
	}
	d := a.studioDiff(&cp, target, older)
	ui.Row(c).Gap(16).AlignItems(ui.End).Children(func() {
		summary := d.Summary
		if d.Empty {
			summary = "変更はありません"
		}
		ui.Text(c, summary).FontSize(16).FontWeight(700).MinWidth(0).Shrink(1)
		ui.Text(c, labels.oldLabel+" → "+labels.newLabel).FontSize(12).TextColor(t.TextMuted).MinWidth(0).Shrink(1)
		a.studioStats(c, d.Plus, d.Minus, "字")
	})
	if target == nil && len(s.unavailable) > 0 {
		ui.Text(c, fmt.Sprintf("読み込めなかった現在のファイル%d件は比較から外しています。", len(s.unavailable))).FontSize(13).TextColor(t.Warning)
	}
	if !d.Empty {
		ui.Row(c).Gap(16).Children(func() {
			ui.RichText(c, ui.Span{Text: "消えた文", Strikethrough: true, Background: p.delBg, Color: p.delInk}, ui.Span{Text: labels.oldSide + "にだけある"}).FontSize(12)
			ui.RichText(c, ui.Span{Text: "加わった文", Background: p.insBg, Color: p.insInk}, ui.Span{Text: labels.newSide + "にだけある"}).FontSize(12)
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
	ui.Column(c).Gap(12).FillWidth().Children(func() {
		for i, f := range d.Files {
			a.studioFileCard(c.Key(f.Key), f, i, labels, cp, snapshotIsOld, target == nil)
		}
		if len(d.OrderChanges) > 0 {
			a.studioOrderCard(c.Key("order"), d.OrderChanges, len(d.Files), labels)
		}
		if !d.Empty && d.UnchangedCount > 0 {
			ui.Text(c, fmt.Sprintf("✓ 変更のないファイル %d件は省略しています", d.UnchangedCount)).FontSize(13).TextColor(t.TextMuted)
		}
		if d.Empty {
			ui.Text(c, "比較先と同じ内容です。戻しても何も変わりません。").FontSize(14).TextColor(t.TextMuted).Padding(24, 0)
		}
		ui.Text(c, "戻すときは、直前の状態を「"+shelterLabel+"」として自動で保存します。").FontSize(12).TextColor(t.TextMuted)
	})
}

func (a *application) studioStats(c *ui.Context, plus, minus int, unit string) {
	p := studioPalette(c)
	if plus == 0 && minus == 0 {
		return
	}
	ui.Row(c).Gap(8).Shrink(0).Children(func() {
		if plus > 0 {
			ui.Text(c, "+"+formatCount(plus)+unit).FontSize(13).FontWeight(650).TextColor(p.insInk)
		}
		if minus > 0 {
			ui.Text(c, "−"+formatCount(minus)+unit).FontSize(13).FontWeight(650).TextColor(p.delInk)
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

func (a *application) studioFileCard(c *ui.Context, f document.FileDiff, index int, labels studioLabels, cp document.Checkpoint, snapshotIsOld, againstCurrent bool) {
	s, t, p := a.checkpoints.studio, c.Theme(), studioPalette(c)
	open := a.cardOpen(f.Key, index)
	ui.Column(c).FillWidth().Radius(10).Border(1, t.Border).Background(p.panel).Clip().Children(func() {
		ui.Row(c).Padding(6, 12, 6, 6).Gap(10).AlignItems(ui.Center).Children(func() {
			toggle := ui.ButtonBase(c).Label(f.Name).Expanded(open).Grow(1).MinWidth(0).Height(36).Padding(0, 8).Gap(8).Radius(6).AlignItems(ui.Center).Justify(ui.Start)
			if toggle.Hovered() {
				toggle.Background(t.SurfaceHover)
			}
			toggle.Children(func() {
				mark := "›"
				if open {
					mark = "⌄"
				}
				ui.Text(c, mark).FontSize(14).Width(14).TextColor(t.TextMuted).Role(ui.RoleNone)
				ui.Text(c, f.Name).FontSize(14).FontWeight(700).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Role(ui.RoleNone)
				if f.Folder != "" {
					ui.Text(c, f.Folder).FontSize(12).TextColor(t.TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Role(ui.RoleNone)
				}
				badge := f.RelocationLabel
				if badge == "" {
					badge = diffKindLabels[f.Kind]
				}
				bg := p.strong
				if f.Kind == "added" {
					bg = p.insBg
				}
				ui.Text(c, badge).FontSize(11).FontWeight(650).Padding(2, 8).Radius(10).Background(bg).Shrink(0).Role(ui.RoleNone)
			}).OnClick(func() { s.open[f.Key] = !open })
			a.studioStats(c, f.Plus, f.Minus, "")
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
					studioButton(c, "このファイルだけ戻す", false, false).OnClick(func() {
						s.confirm = &studioConfirm{scope: "file", rel: rel, name: file.Name, relocatedFrom: relocated}
					})
				}
			}
		})
		if open {
			a.studioFileBody(c, f, labels)
		}
	})
}

func (a *application) segmentSpans(c *ui.Context, segments []document.Segment, keep byte) []ui.Span {
	p := studioPalette(c)
	var spans []ui.Span
	for _, seg := range segments {
		switch {
		case seg.Kind == 'd' && keep != 'a':
			spans = append(spans, ui.Span{Text: seg.Text, Strikethrough: true, Background: p.delBg, Color: p.delInk})
		case seg.Kind == 'a' && keep != 'd':
			spans = append(spans, ui.Span{Text: seg.Text, Background: p.insBg, Color: p.insInk, Underline: true})
		case seg.Kind == 's':
			spans = append(spans, ui.Span{Text: seg.Text})
		}
	}
	if len(spans) == 0 {
		spans = []ui.Span{{Text: ""}}
	}
	return spans
}

func (a *application) prose(c *ui.Context, spans []ui.Span) ui.Element {
	return ui.RichText(c, spans...).Font(a.settings.family).FontSize(16).LineHeight(2).Grow(1).MinWidth(0)
}

func (a *application) studioFileBody(c *ui.Context, f document.FileDiff, labels studioLabels) {
	s, t, p := a.checkpoints.studio, c.Theme(), studioPalette(c)
	rows := f.Rows
	if !s.all[f.Key] && len(rows) > studioMaxRows {
		rows = rows[:studioMaxRows]
	}
	divider := func(e ui.Element) ui.Element { return e.BorderColor(t.Border).BorderWidth(1, 0, 0, 0) }
	lineNo := func(n int, width float32) {
		ui.Text(c, strconv.Itoa(n)).FontSize(12).TextColor(t.TextMuted).Width(width).Shrink(0).TextAlign(ui.End).Padding(6, 14, 0, 0)
	}
	if f.Kind == "relocated" && f.Old != nil && f.New != nil {
		divider(ui.Column(c).Padding(14, 20).Gap(6)).Children(func() {
			ui.Text(c, labels.oldLabel).FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, f.Old.Path).FontSize(14)
			ui.Text(c, labels.newLabel).FontSize(12).TextColor(t.TextMuted)
			ui.Text(c, f.New.Path).FontSize(14)
		})
	}
	if f.Kind == "added" || f.Kind == "removed" {
		source, note := f.New, fmt.Sprintf("新しく加わったファイルです（+%s字）", formatCount(f.Plus))
		if f.Kind == "removed" {
			source, note = f.Old, fmt.Sprintf("%sにはないファイルです（−%s字）", labels.newSide, formatCount(f.Minus))
		}
		divider(ui.Text(c, note).FontSize(13).TextColor(t.TextMuted).Padding(14, 20))
		if source != nil {
			for _, para := range document.LeadingParagraphs(source.Text, 3) {
				kind := byte('a')
				if f.Kind == "removed" {
					kind = 'd'
				}
				divider(ui.Row(c.Key(para.Line)).Padding(14, 24, 16, 0)).Children(func() {
					lineNo(para.Line, 52)
					a.prose(c, a.segmentSpans(c, []document.Segment{{Kind: kind, Text: para.Text}}, 0))
				})
			}
		}
	}
	if len(rows) > 0 && s.side {
		divider(ui.Row(c).Background(p.strong)).Children(func() {
			ui.Text(c, labels.oldLabel).FontSize(12).FontWeight(700).Grow(1).Basis(0).Padding(8, 18).BorderColor(t.Border).BorderWidth(0, 1, 0, 0)
			ui.Text(c, labels.newLabel).FontSize(12).FontWeight(700).Grow(1).Basis(0).Padding(8, 18)
		})
	}
	for _, row := range rows {
		segments := document.RowSegments(row)
		ui.Column(c.Key(fmt.Sprint(row.OldLine, ":", row.NewLine))).FillWidth().Children(func() {
			if row.GapBefore > 0 {
				divider(ui.Text(c, fmt.Sprintf("⋯ %d段落 変更なし", row.GapBefore)).FontSize(12).TextColor(t.TextMuted).Padding(6, 20).Background(p.strong).FillWidth())
			}
			if !s.side {
				line := row.NewLine
				if !row.HasNew {
					line = row.OldLine
				}
				divider(ui.Row(c).Padding(14, 24, 16, 0)).Children(func() {
					lineNo(line, 52)
					a.prose(c, a.segmentSpans(c, segments, 0))
				})
				return
			}
			divider(ui.Row(c)).Children(func() {
				col := func(has bool, n int, keep byte, missing string, border bool) {
					e := ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(4).Padding(14, 18, 16)
					if border {
						e.BorderColor(t.Border).BorderWidth(0, 1, 0, 0)
					}
					e.Children(func() {
						if has {
							ui.Text(c, strconv.Itoa(n)).FontSize(12).TextColor(t.TextMuted)
							a.prose(c, a.segmentSpans(c, segments, keep))
						} else {
							ui.Text(c, missing).FontSize(13).TextColor(t.TextMuted)
						}
					})
				}
				col(row.HasOld, row.OldLine, 'd', "（この時点ではまだありません）", true)
				col(row.HasNew, row.NewLine, 'a', "（この段落はなくなっています）", false)
			})
		})
	}
	if len(f.Rows) > len(rows) {
		divider(ui.Row(c).Padding(10, 20).Gap(12).AlignItems(ui.Center)).Children(func() {
			ui.Text(c, fmt.Sprintf("ほかに %d 段落の変更があります", len(f.Rows)-len(rows))).FontSize(13).Grow(1)
			studioButton(c, "すべて表示", false, false).OnClick(func() { s.all[f.Key] = true })
		})
	}
	if f.Kind == "changed" && len(f.Rows) == 0 {
		divider(ui.Text(c, "空行だけが変わっています。").FontSize(13).TextColor(t.TextMuted).Padding(14, 20))
	}
}

func (a *application) studioOrderCard(c *ui.Context, changes []document.OrderChange, index int, labels studioLabels) {
	s, t, p := a.checkpoints.studio, c.Theme(), studioPalette(c)
	open := a.cardOpen("order", index)
	ui.Column(c).FillWidth().Radius(10).Border(1, t.Border).Background(p.panel).Clip().Children(func() {
		ui.Row(c).Padding(6, 12, 6, 6).Gap(10).AlignItems(ui.Center).Children(func() {
			toggle := ui.ButtonBase(c).Label("フォルダの並び順").Expanded(open).Grow(1).MinWidth(0).Height(36).Padding(0, 8).Gap(8).Radius(6).AlignItems(ui.Center).Justify(ui.Start)
			toggle.Children(func() {
				mark := "›"
				if open {
					mark = "⌄"
				}
				ui.Text(c, mark).FontSize(14).Width(14).TextColor(t.TextMuted).Role(ui.RoleNone)
				ui.Text(c, "フォルダの並び順").FontSize(14).FontWeight(700).Role(ui.RoleNone)
				ui.Text(c, "並び順").FontSize(11).FontWeight(650).Padding(2, 8).Radius(10).Background(p.strong).Role(ui.RoleNone)
			}).OnClick(func() { s.open["order"] = !open })
			studioButton(c, "並び順だけ戻す", false, false).OnClick(func() { s.confirm = &studioConfirm{scope: "order"} })
		})
		if !open {
			return
		}
		for _, change := range changes {
			ui.Column(c.Key(change.Folder)).Padding(14, 20).Gap(6).BorderColor(t.Border).BorderWidth(1, 0, 0, 0).Children(func() {
				if len(changes) > 1 {
					folder := change.Folder
					if folder == "" {
						folder = "プロジェクト直下"
					}
					ui.Text(c, folder).FontSize(12).FontWeight(700)
				}
				ui.Text(c, labels.oldLabel).FontSize(12).TextColor(t.TextMuted)
				ui.Text(c, strings.Join(change.Before, " → ")).FontSize(14)
				ui.Text(c, labels.newLabel).FontSize(12).TextColor(t.TextMuted)
				ui.Text(c, strings.Join(change.After, " → ")).FontSize(14)
			})
		}
	})
}

// studioDialog is the screen's own question before a restore.
func (a *application) studioDialog(c *ui.Context) {
	s := a.checkpoints.studio
	if s == nil || s.confirm == nil {
		return
	}
	selected, _, _, _ := a.studioTarget()
	if selected == nil {
		s.confirm = nil
		return
	}
	cp, q, t := *selected, *s.confirm, c.Theme()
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
		title, body = "「"+cp.Label+"」の時点に戻す", fmt.Sprintf("%dファイルの本文と、フォルダの並び順を %s の状態に戻します。", cp.FileCount, at)
		if added > 0 {
			body += fmt.Sprintf("保存点のあとで加わった%dファイルはごみ箱へ移します。", added)
		}
	case "order":
		title, body = "フォルダの並び順だけ戻す", "本文には手を触れず、フォルダの並び順だけを "+at+" の状態に戻します。"
	default:
		title, body = "「"+q.name+"」だけ戻す", "このファイルの本文を "+at+" の状態に戻します。ほかのファイルはそのままです。"
	}
	width, _ := c.Size()
	open := true
	run := false
	ui.DialogBase(c.Key("checkpoint confirm"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label(title).Width(460).MaxWidth(max(0, width-32)).Padding(24).Gap(14).Radius(14).Background(studioPalette(c).panel).
			Shadow(0, 24, 60, 0, ui.Hex("#000000").Alpha(.2))
		ui.Text(c, title).FontSize(18).FontWeight(700).Role(ui.RoleHeading)
		ui.Text(c, body).FontSize(14).LineHeight(1.8)
		ui.Text(c, "今の状態は「"+shelterLabel+"」として自動で保存されるので、あとから元に戻せます。").FontSize(13).LineHeight(1.7).
			Padding(10, 12).Radius(8).Background(studioPalette(c).strong).TextColor(t.TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			studioButton(c, "キャンセル", false, false).OnClick(func() { open = false })
			if studioButton(c, "戻す", true, false).AutoFocus().Clicked() {
				run = true
			}
		})
	})
	if !open {
		s.confirm = nil
		return
	}
	if !run {
		return
	}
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
			what = "フォルダの並び順を戻しました。"
		}
		s.banner = what + "直前の状態は「" + shelterLabel + "」として保存してあります。"
		s.selected = cp.ID
		a.loadStudioCurrent()
	}
}

// checkpointDetailsDialog is 「名前とメモを編集」.
func (a *application) checkpointDetailsDialog(c *ui.Context) {
	e := a.checkpoints.edit
	if e == nil {
		return
	}
	t, colors := c.Theme(), portalColors(c)
	width, _ := c.Size()
	open, save := true, false
	ui.DialogBase(c.Key("checkpoint details"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Hex("#000000").Alpha(.32))
		panel.Label("名前とメモを編集").Width(440).MaxWidth(max(0, width-32)).Background(colors.band).Border(1, t.Border).Radius(10).Clip().
			Shadow(0, 12, 32, 0, ui.Hex("#000000").Alpha(.32))
		ui.Text(c, "名前とメモを編集").FontSize(15).FontWeight(650).Padding(10, 14).Background(colors.page).FillWidth().
			BorderColor(t.Border).BorderWidth(0, 0, 1, 0).Role(ui.RoleHeading)
		ui.Column(c).Padding(14).Gap(8).Children(func() {
			ui.Text(c, "名前").FontSize(13)
			if ui.TextInput(c, &e.label).Label("名前").Placeholder("例：第2稿に入る前").Height(32).AutoFocus().Submitted() {
				save = true
			}
			ui.Text(c, "メモ").FontSize(13)
			ui.TextArea(c, &e.memo).Label("メモ").Placeholder("例: 終盤の分岐前。会話のテンポを試す").Height(96)
			ui.Row(c).Gap(8).Justify(ui.End).Padding(6, 0, 0).Children(func() {
				if setupButton(c, colors, "キャンセル", false, false).MinWidth(88).Clicked() {
					open = false
				}
				if setupButton(c, colors, "変更", false, true).MinWidth(88).Clicked() {
					save = true
				}
			})
		})
	})
	switch {
	case save:
		a.saveCheckpointDetails()
	case !open:
		a.checkpoints.edit = nil
	}
}

// --- the files panel's section (WorkspaceSidebar's renderSnapshotSection) ----

func (a *application) checkpointSection(c *ui.Context, disabled bool) {
	if a.checkpointWork() == "" || !a.state.settingBool("showCheckpointSection", true) {
		return
	}
	t, colors := c.Theme(), panelTheme(c)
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
	padding := []float32{7, 10, 9}
	if collapsed {
		padding = []float32{7, 10}
	}
	ui.Column(c.Key("checkpoint dock")).Shrink(0).MaxHeight(260).Padding(padding...).BorderColor(t.Border).BorderWidth(1, 0, 0, 0).
		Role(ui.RoleGroup).Label("スナップショット").Children(func() {
		headerPad := []float32{0, 1, 5}
		if collapsed {
			headerPad = []float32{0, 1, 0}
		}
		ui.Row(c).MinHeight(28).Padding(headerPad...).Gap(8).AlignItems(ui.Center).Children(func() {
			chevron := "chevronDown"
			if collapsed {
				chevron = "chevronRight"
			}
			toggle := ui.ButtonBase(c).Label("チェックポイント").Expanded(!collapsed).Grow(1).MinWidth(0).Height(24).Gap(6).AlignItems(ui.Center).Justify(ui.Start)
			ink := t.TextMuted
			if toggle.Hovered() {
				ink = t.Text
			}
			toggle.Children(func() {
				ui.Icon(c, writingIcons[chevron]).Size(11, 11).Shrink(0).TextColor(ink)
				ui.Text(c, "チェックポイント").FontSize(12).FontWeight(700).TextColor(ink).SingleLine().Role(ui.RoleNone)
			}).OnClick(func() {
				a.state.setSettingBool("checkpointSectionCollapsed", !collapsed)
				a.saveState()
			})
			plusSize := float32(13)
			if collapsed {
				plusSize = 12
			}
			addBtn := ui.ButtonBase(c).Role(ui.RoleButton).
				Label("今の状態を保存点にする（Ctrl+Shift+S）").Tooltip("今の状態を保存点にする（Ctrl+Shift+S）").
				Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).FocusRingOffset(-2).Disabled(disabled)
			addInk := t.TextMuted
			if disabled {
				addInk = addInk.Alpha(.45)
			} else if addBtn.Hovered() || addBtn.Pressed() {
				addBtn.Background(t.SurfaceHover)
				addInk = t.Text
			}
			addBtn.Children(func() {
				ui.Icon(c, writingIcons["plus"]).Size(plusSize, plusSize).Shrink(0).TextColor(addInk)
			}).OnClick(a.quickCheckpoint)
		})
		if collapsed {
			return
		}
		ui.Scroll(c.Key("checkpoint list")).MinHeight(0).Shrink(1).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Padding(1, 1, 4).Children(func() {
				if len(manual) == 0 && len(shelters) == 0 {
					ui.Text(c, "チェックポイントはまだありません").FontSize(11).TextColor(colors.faint).Padding(4, 6)
					return
				}
				if len(manual) == 0 {
					ui.Text(c, "手動チェックポイントはまだありません").FontSize(11).TextColor(colors.faint).Padding(4, 6)
				}
				for _, cp := range manual {
					a.checkpointItem(c.Key(cp.ID), cp, disabled)
				}
				label := "チェックポイント画面で見る"
				if allManual > len(manual) {
					label = fmt.Sprintf("すべて見る（%d件）", len(list))
				}
				ui.ButtonBase(c).Label(label).Padding(2, 6).Radius(4).Margin(4, 0, 0).AlignSelf(ui.Start).Disabled(disabled).Children(func() {
					ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).Role(ui.RoleNone)
				}).OnClick(func() { a.openCheckpointStudio("") })
				if len(shelters) > 0 {
					s := &a.checkpoints
					chevron := "chevronRight"
					if s.shelterOpen {
						chevron = "chevronDown"
					}
					ui.ButtonBase(c).Label(shelterLabel).Expanded(s.shelterOpen).Height(24).Gap(6).AlignItems(ui.Center).Justify(ui.Start).Children(func() {
						ui.Icon(c, writingIcons[chevron]).Size(11, 11).Shrink(0).TextColor(t.TextMuted)
						ui.Text(c, shelterLabel).FontSize(11).TextColor(t.TextMuted).SingleLine().Role(ui.RoleNone)
						ui.Text(c, fmt.Sprintf("%d件", len(shelters))).FontSize(11).TextColor(colors.faint).SingleLine().Role(ui.RoleNone)
					}).OnClick(func() { s.shelterOpen = !s.shelterOpen })
					if s.shelterOpen {
						for _, cp := range shelters {
							a.checkpointItem(c.Key(cp.ID), cp, disabled)
						}
					}
				}
			})
		})
	})
}

func (a *application) checkpointItem(c *ui.Context, cp document.Checkpoint, disabled bool) {
	t, colors := c.Theme(), panelTheme(c)
	tooltip := cp.Label
	if cp.Memo != "" {
		tooltip += "\n" + cp.Memo
	}
	ui.Row(c).FillWidth().Gap(4).Padding(1, 0, 1, 6).Radius(5).AlignItems(ui.Center).Children(func() {
		body := ui.ButtonBase(c).Label(cp.Label).Tooltip(tooltip + "\nクリックで変更を見る").Grow(1).MinWidth(0).Height(22).Gap(6).AlignItems(ui.Center).Justify(ui.Start).Disabled(disabled)
		ink := t.TextMuted
		if body.Hovered() {
			ink = t.Text
		}
		body.Children(func() {
			ui.Text(c, cp.Label).FontSize(12).FontWeight(700).TextColor(ink).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Role(ui.RoleNone)
			if isShelter(cp) {
				ui.Text(c, "退避").FontSize(10).Padding(0, 4).Radius(3).Background(colors.strong).TextColor(t.TextMuted).Shrink(0).Role(ui.RoleNone)
			}
			ui.Box(c).Grow(1)
			ui.Text(c, a.checkpointAge(cp.CreatedAt)).FontSize(10).TextColor(colors.faint).SingleLine().Shrink(0).Role(ui.RoleNone)
		}).OnClick(func() { a.openCheckpointStudio(cp.ID) })
		chromeButton(c, "･･･", cp.Label+"のメニュー", 22, 20, disabled).PopoverMenuButton(func(m *ui.Menu) {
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
			if m.Item("変更を見る").Chosen() {
				a.openCheckpointStudio(cp.ID)
			}
			if cp.Reason == document.CheckpointManual && m.Item("名前とメモを編集").Chosen() {
				a.askCheckpointDetails(cp)
			}
			if m.Item("この時点に戻す").Chosen() {
				a.askRestoreCheckpoint(cp)
			}
			if cp.Reason == document.CheckpointManual && m.Item("削除").Chosen() {
				a.askDeleteCheckpoint(cp)
			}
		})
	})
}

// checkpointStatus is the status bar's CheckpointStatus.
func (a *application) checkpointStatus(c *ui.Context) {
	if !a.showCheckpointStatus() {
		return
	}
	t := c.Theme()
	label, tooltip, latest := a.checkpointStatusLabel()
	b := ui.ButtonBase(c.Key("checkpoint status")).Label(label).Tooltip(tooltip).Height(20).Padding(0, 6).Radius(4).Shrink(0)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).SingleLine().Role(ui.RoleNone)
	}).OnClick(func() {
		if latest == nil {
			a.quickCheckpoint()
		} else {
			a.openCheckpointStudio(latest.ID)
		}
	})
}
