package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strconv"
)

// Return the available half-days. Overlaps use the strongest restriction.
func available(d string, tasks []task) int {
	units := 2
	for _, e := range tasks {
		if e.Event && e.Start <= d && d <= e.End {
			if !e.Half {
				return 0
			}
			units = 1
		}
	}
	return units
}
func capacity(a, b string, rest [7]bool, tasks []task) int {
	if b < a {
		return 0
	}
	// Split at event boundaries so even a long date range costs no per-day scan.
	cuts := []int{0, days(a, b) + 1}
	for _, e := range tasks {
		if e.Event && e.Start <= b && e.End >= a {
			cuts = append(cuts, days(a, max(a, e.Start)), days(a, min(b, e.End))+1)
		}
	}
	slices.Sort(cuts)
	total := 0
	for j, end := range cuts[1:] {
		start := cuts[j]
		if start == end {
			continue
		}
		d := shift(a, start)
		units := available(d, tasks)
		weekday := int(day(d).Weekday())
		for k := 0; k < 7; k++ {
			if !rest[(weekday+k)%7] {
				total += units * ((end - start + 6 - k) / 7)
			}
		}
	}
	return total
}
func (p *planner) editor() {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Justify(s.Center), s.Gap(16), s.Align(s.Start)).Children(func() {
		for _, f := range []func(){p.form, p.calendar} {
			ui.Column().Style(s.Width(390), s.MaxWidth(s.Fill), s.Padding(20), s.Gap(16), s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(12)).Children(f)
		}
	})
}
func (p *planner) calendar() {
	actions(func() {
		link("‹", func() { p.month = date(day(p.month).AddDate(0, -1, 0)); p.bump() })
		ui.Box().Style(s.Grow(1))
		ui.Text(day(p.month).Format("2006年 1月")).Style(s.FontWeight(700), s.FontSize(16))
		ui.Box().Style(s.Grow(1))
		link("›", func() { p.month = date(day(p.month).AddDate(0, 1, 0)); p.bump() })
	})
	ui.Dynamic(func() {
		a, b := p.start.Get(), p.end.Get()
		if p.draft.Mark {
			b = a
		}
		events := slices.Clone(p.data.Tasks)
		if p.index >= 0 {
			events = slices.Delete(events, p.index, p.index+1)
		}
		first := shift(p.month, -int(day(p.month).Weekday()))
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			for row := -1; row < 6; row++ {
				ui.Row().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					for j := 0; j < 7; j++ {
						d := shift(first, row*7+j)
						bg, fg := s.Palette.Surface, s.Palette.Text
						label := strconv.Itoa(day(d).Day())
						if d[:7] != p.month[:7] {
							fg = s.Palette.TextMuted
						}
						if p.data.Rest[j] || available(d, events) < 2 {
							bg = s.Hex("#ed9344").Alpha(.19)
						}
						if d >= a && d <= b {
							bg = s.Palette.Accent.Alpha(.14)
						}
						if d == a || d == b {
							bg = s.Palette.Accent
							fg = s.Palette.AccentText
						}
						cell := ui.Box().Style(s.Grow(1), s.Width(0), s.Height(33), s.Align(s.Center), s.Justify(s.Center), s.Radius(6))
						if row < 0 {
							label = string([]rune("日月火水木金土")[j])
							fg = s.Palette.TextMuted
						} else {
							cell.Style(s.Background(bg), s.Cursor(s.CursorPointer), s.Hover(s.BorderWidth(1), s.BorderColor(s.Palette.Accent))).OnClick(func() {
								if p.pickEnd && d >= p.start.Peek() {
									p.end.Set(d)
									p.pickEnd = false
								} else {
									p.start.Set(d)
									if d > p.end.Peek() || p.draft.Mark {
										p.end.Set(d)
									}
									p.pickEnd = !p.draft.Mark
								}
								p.month = d[:7] + "-01"
								p.bump()
							})
						}
						cell.Children(func() { ui.Text(label).Style(s.FontSize(12), s.TextColor(fg)) })
					}
				})
			}
		})
		if day(a).IsZero() || day(b).IsZero() || b < a {
			note("開始日と終了日を確認してください")
			return
		}
		t := *p.draft
		t.Start = a
		t.End = b
		today := date(p.h.Now())
		if t.Event {
			title(fmt.Sprintf("%d日間 ・ %s", days(a, b)+1, t.summary(today, p.data.Rest)))
			found := false
			after := append(slices.Clone(events), t)
			for _, job := range events {
				if job.Event || job.Done || job.End < a || job.Start > b {
					continue
				}
				found = true
				before := job.summary(today, p.data.Rest, events...)
				next := job.summary(today, p.data.Rest, after...)
				if before != next {
					note(job.Name + "   " + before + " → " + next)
				} else {
					note(job.Name + " と重なります")
				}
			}
			if !found {
				note("重なる工程はありません")
			}
		} else {
			units := capacity(max(today, a), b, p.data.Rest, events)
			t.Goal, _ = strconv.Atoi(p.goal.Get())
			title(fmt.Sprintf("残り %g 日分   %s", float64(units)/2, t.summary(today, p.data.Rest, events...)))
			for _, e := range events {
				if e.Event && e.Start <= b && e.End >= a {
					note(short(e.Start) + "  " + e.Name + " ・ " + e.summary(today, p.data.Rest))
				}
			}
		}
	})
}
