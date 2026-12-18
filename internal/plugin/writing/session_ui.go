package writing

import (
	"fmt"
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var goals = []string{"0", "500", "1000", "2000"}
var times = []string{"0", "15", "25", "45", "60"}

func (p *Session) presets(label string, options []string, value *ui.Signal[string], custom *bool) {
	ui.Column().Key(label).Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(650))
		actions(func() {
			for i := 0; i <= len(options); i++ {
				text := "…"
				selected := *custom
				if i < len(options) {
					text = options[i]
					selected = !*custom && value.Peek() == text
					if text == "0" {
						text = "なし"
					}
				}
				ink, bg := s.Palette.Text, s.Palette.Text.Alpha(.055)
				if selected {
					ink, bg = s.Palette.AccentText, s.Palette.Accent
				}
				ui.ButtonBase().Key(i).Role(ui.RoleButton).Label(label+text).Style(s.Height(28), s.MinWidth(30), s.Grow(1), s.Padding(0, 2), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Background(bg), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Hover(s.BorderColor(s.Palette.Accent))).OnClick(func() {
					*custom = i == len(options)
					if !*custom {
						value.Set(options[i])
					}
					p.problem = ""
					p.bump()
				}).Children(func() { ui.Text(text).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(ink)).Role(ui.RoleNone) })
			}
		})
		if *custom {
			field(label, value)
		}
	})
}
func (p *Session) live(r *record) {
	paused := p.since.IsZero()
	done := r.Minutes > 0 && r.Seconds >= r.Minutes*60
	state := "執筆中"
	if paused {
		state = "一時停止中"
	}
	if r.Goal > 0 && r.Net >= r.Goal {
		state = "目標達成"
	}
	if done {
		state = "時間になりました"
	}
	timer := clock(r.Seconds)
	if r.Minutes > 0 {
		timer += fmt.Sprintf(" / %d分", r.Minutes)
	}
	progress := p.chip().Progress
	tip := timer
	if r.Goal > 0 {
		tip = fmt.Sprintf("目標 %d字  ・  %s", r.Goal, timer)
	}
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Column().Tooltip(tip).Style(s.Width(132), s.Height(132), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Draw(func(c *ui.Painter, r ui.Rect) {
			arc := func(f float32, color s.Color) {
				if f <= 0 {
					return
				}
				var pts [101][2]float32
				for i := range pts {
					a := float64(i) * math.Pi / 50 * float64(min(1, f))
					pts[i] = [2]float32{r.X + 66 + 60*float32(math.Sin(a)), r.Y + 66 - 60*float32(math.Cos(a))}
				}
				c.StrokePolyline(pts[:], 6, color)
			}
			arc(1, s.Palette.Text.Alpha(.09))
			arc(progress, s.Palette.Accent)
		}).Children(func() {
			ui.Text(state).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			n := signed(r.Net)
			ui.Text(n+"字").Style(s.FontSize(min(22, float32(160)/float32(len([]rune(n))+1))), s.FontWeight(700))
			ui.Text(timer).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		centerActions(func() {
			if !paused {
				button("一時停止", false, p.pause)
			} else if !done {
				button("再開", true, p.resume)
			}
			button("終了して記録", done, p.finish)
		})
	})
}
func centerActions(f func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.Center), s.Wrap(true)).Children(f)
}
func (p *Session) result() {
	r := p.data.History[0]
	d := p.day(r.Start)
	before := dayTotal{net: d.net - r.Net, seconds: d.seconds - r.Seconds}
	a, b := before.level(p.data.ByWords), d.level(p.data.ByWords)
	message := "執筆を記録しました"
	if b > a {
		message = "草が育ちました"
	}
	colors := greens()
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(12, 0)).Children(func() {
		ui.Text(message).Style(s.FontSize(16), s.FontWeight(700))
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(22), s.Height(22), s.Radius(5), s.Background(colors[a]))
			ui.Text("→").Style(s.TextColor(s.Palette.TextMuted))
			ui.Box().Style(s.Width(22), s.Height(22), s.Radius(5), s.Background(colors[b]))
		})
		ui.Text(signed(r.Net) + "字   ·   " + clock(r.Seconds)).Style(s.FontSize(14))
		centerActions(func() {
			button("記録を取り消す", false, func() {
				next := p.data
				next.History = next.History[1:]
				if p.save(next) {
					p.data = next
					p.rebuildDays()
					p.summary = false
					p.bump()
				}
			})
			button("完了", true, func() { p.summary = false; p.bump() })
		})
	})
}
func (p *Session) preferences() {
	title("パネルバーの表示")
	ui.Select(p.display, []string{countMode, timeMode, ringMode}).Label("パネルバーの表示").Style(s.Width(s.Fill))
	title("草の濃さ")
	actions(func() {
		for _, words := range []bool{false, true} {
			label := "執筆時間"
			if words {
				label = "純増文字数"
			}
			button(label, p.data.ByWords == words, func() { p.data.ByWords = words; p.bump() })
		}
	})
	if p.data.ByWords {
		note("1字、500字、1,000字、2,000字で色が濃くなります。")
	} else {
		note("記録を始めてから15分、30分、60分で色が濃くなります。")
	}
	button("設定を保存", true, func() {
		p.data.Display = p.display.Peek()
		if p.save(p.data) {
			p.settings = false
			p.bump()
		}
	})
}
func (p *Session) render() {
	p.schedule = ui.Current().After
	p.panel(func() {
		if p.settings {
			p.preferences()
			return
		}
		switch {
		case p.data.Active != nil:
			p.live(p.data.Active)
		case p.summary:
			p.result()
		default:
			p.presets("目標文字数", goals, p.goal, &p.customGoal)
			p.presets("タイマー（分）", times, p.minutes, &p.customMinutes)
			ui.ButtonBase().Role(ui.RoleButton).Label("執筆を開始").Style(s.Width(s.Fill), s.Height(38), s.Radius(7), s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center)).OnClick(p.start).Children(func() {
				ui.Text("執筆を開始").Style(s.FontSize(14), s.FontWeight(650), s.TextColor(s.Palette.AccentText)).Role(ui.RoleNone)
			})
		}
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		p.grass()
		actions(func() {
			label := "執筆履歴"
			if p.history {
				label = "履歴を閉じる"
			}
			button(label, false, func() { p.history = !p.history; p.bump() })
			if p.data.Active == nil && !p.summary {
				button("表示設定", false, func() { p.settings = true; p.bump() })
			}
		})
		if p.history {
			if len(p.data.History) == 0 {
				note("まだ記録がありません。")
			}
			for i, r := range p.data.History {
				ui.Text(fmt.Sprintf("%s    %s    %s字", r.Start.Local().Format("2006/01/02 15:04"), clock(r.Seconds), signed(r.Net))).Key("session" + strconv.Itoa(i)).Style(s.FontSize(12))
			}
		}
	})
}
