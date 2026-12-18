package writing

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

type dayTotal struct{ seconds, net, sessions int }

func dayKey(t time.Time) string { return t.Local().Format(time.DateOnly) }
func (d dayTotal) add(r record) dayTotal {
	return dayTotal{d.seconds + r.Seconds, d.net + r.Net, d.sessions + 1}
}
func (p *Session) rebuildDays() {
	p.calendarDate = ""
	p.days = make(map[string]dayTotal)
	for _, r := range p.data.History {
		k := dayKey(r.Start)
		p.days[k] = p.days[k].add(r)
	}
}
func (p *Session) day(t time.Time) dayTotal {
	k := dayKey(t)
	d := p.days[k]
	if r := p.data.Active; r != nil && dayKey(r.Start) == k {
		return d.add(*r)
	}
	return d
}
func (d dayTotal) level(words bool) int {
	value, steps := d.seconds, [4]int{1, 15 * 60, 30 * 60, 60 * 60}
	if words {
		value, steps = d.net, [4]int{1, 500, 1000, 2000}
	}
	for i, v := range steps {
		if value < v {
			return i
		}
	}
	return len(steps)
}
func greens() [5]s.Color {
	if ui.Current().Theme().Dark {
		return [5]s.Color{s.Palette.Text.Alpha(.09), s.Hex("#164933"), s.Hex("#207448"), s.Hex("#35aa62"), s.Hex("#78dc8a")}
	}
	return [5]s.Color{s.Palette.Text.Alpha(.075), s.Hex("#a0e8af"), s.Hex("#59c77b"), s.Hex("#279956"), s.Hex("#126638")}
}
func (p *Session) grass() {
	now := p.h.Now().Local()
	colors := greens()
	metric := "執筆時間"
	if p.data.ByWords {
		metric = "純増文字数"
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
		ui.Text(metric).Style(s.FontSize(13), s.FontWeight(650), s.Grow(1))
		ui.Text("少").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		for _, color := range colors {
			ui.Box().Style(s.Width(9), s.Height(9), s.Radius(2), s.Background(color))
		}
		ui.Text("多").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
	// Each column starts on Sunday. Calendar arithmetic keeps DST boundaries aligned.
	weekday := int(now.Weekday())
	if today := dayKey(now); p.calendarDate != today {
		p.calendarDate = today
		for i := range p.calendar {
			p.calendar[i] = p.days[dayKey(now.AddDate(0, 0, -i))]
		}
	}
	var levels [175]int
	for i, d := range p.calendar {
		levels[i] = d.level(p.data.ByWords)
	}
	if r := p.data.Active; r != nil {
		start := r.Start.Local()
		// Compare calendar dates in UTC so a DST transition cannot shift a cell.
		midnight := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
		i := int(midnight(now).Sub(midnight(start)) / (24 * time.Hour))
		if i >= 0 && i < len(levels) {
			levels[i] = p.calendar[i].add(*r).level(p.data.ByWords)
		}
	}
	grid := ui.Box().Key("activity").Style(s.Width(s.Fill), s.Height(100), s.NoShrink(true))
	size := func(w float32) (int, float32) {
		n := max(1, min(25, int(w/12)))
		if w < 176 {
			n = min(n, 4)
		}
		return n, w / float32(n)
	}
	hovered := ui.NewSignal(-1)
	grid.OnPointerMove(func(x, y float32) {
		r := grid.Bounds()
		n, pitch := size(r.W)
		col, row := int(x/pitch), int((y-16)/12)
		i := (n-1-col)*7 + weekday - row
		if y < 16 || i < 0 || i >= len(levels) {
			i = -1
		}
		hovered.Set(i)
	}).OnHover(func(in bool) {
		if !in {
			hovered.Set(-1)
		}
	})
	grid.Draw(func(c *ui.Painter, r ui.Rect) {
		n, pitch := size(r.W)
		for col := 0; col < n; col++ {
			start := now.AddDate(0, 0, -(n-1-col)*7-weekday)
			if start.Day() <= 7 && col < n-1 {
				label := c.ShapeText(fmt.Sprintf("%d月", start.Month()), s.Of(s.FontSize(10)), 0)
				c.Text(label, r.X+pitch*float32(col), r.Y, s.Palette.TextMuted)
			}
			for row := 0; row < 7; row++ {
				i := (n-1-col)*7 + weekday - row
				if i < 0 {
					continue
				}
				rect := ui.Rect{X: r.X + pitch*float32(col) + 1, Y: r.Y + float32(row*12) + 17, W: max(1, pitch-2), H: 10}
				if i == 0 {
					c.Fill(ui.Rect{X: rect.X - 1, Y: rect.Y - 1, W: rect.W + 2, H: 12}, s.Palette.Accent, 3)
					c.Fill(rect, s.Palette.Background, 2)
				}
				c.Fill(rect, colors[levels[i]], 2)
			}
		}
	})
	ui.Dynamic(func() {
		i := hovered.Get()
		day := now.AddDate(0, 0, -max(0, i))
		name := day.Format("1/2")
		if i <= 0 {
			name = "今日"
		}
		d := p.day(day)
		detail := fmt.Sprintf("%s   %d分   %s字   %d回", name, d.seconds/60, signed(d.net), d.sessions)
		if d.sessions == 0 {
			detail = name + "   記録なし"
		}
		ui.Text(detail).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(s.Fill))
	})
}
