package writing

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	plugin "thennative/pluginsdk"
)

const SessionID = "then.writing-session"

type record struct {
	Start                       time.Time
	Seconds, Net, Goal, Minutes int
}
type journal struct {
	History []record
	Active  *record
	Display string
	ByWords bool
}
type Session struct {
	base
	data                                                  journal
	calendar                                              [175]dayTotal
	calendarDate                                          string
	days                                                  map[string]dayTotal
	summary, settings, history, customGoal, customMinutes bool
	since                                                 time.Time
	elapsed                                               time.Duration
	goal, minutes, display                                *ui.Signal[string]
	cancel, unsubscribe                                   func()
	schedule                                              func(time.Duration, func()) func()
}

const (
	countMode = "アイコンと文字数"
	timeMode  = "アイコンと経過時間"
	ringMode  = "アイコンのみ"
)

func NewSession() *Session { return &Session{} }
func (*Session) Manifest() plugin.Manifest {
	return plugin.Manifest{SchemaVersion: 1, ID: SessionID, Name: "執筆セッション", Main: "native", Version: "1.0.0", Description: "執筆時間と純増文字数を作品ごとに記録します。", Icon: &plugin.Icon{Paths: []string{"M12 2 A10 10 0 1 1 12 22 A10 10 0 1 1 12 2 M12 6 V12 L16 14"}}, Permissions: []plugin.Permission{plugin.PermDocumentRead, plugin.PermViews, plugin.PermCommands, plugin.PermStorage}}
}
func (p *Session) Activate(h plugin.Host) error {
	p.base = base{h: h, rev: ui.NewSignal(0)}
	p.goal = ui.NewSignal("2000")
	p.minutes = ui.NewSignal("")
	p.display = ui.NewSignal(countMode)
	h.OnDidChangeWorkspace(func(ws plugin.WorkspaceSnapshot) {
		p.stop()
		p.data = journal{}
		p.load(ws, &p.data)
		defer p.bump()
		p.elapsed = 0
		if r := p.data.Active; r != nil {
			p.elapsed = time.Duration(r.Seconds) * time.Second
		}
		if p.data.Display == "" {
			p.data.Display = countMode
		}
		p.display.Set(p.data.Display)
		p.summary, p.settings, p.history = false, false, false
		p.rebuildDays()
		last := record{Goal: 2000}
		if len(p.data.History) > 0 {
			last = p.data.History[0]
		}
		if p.data.Active != nil {
			last = *p.data.Active
		}
		p.goal.Set(strconv.Itoa(last.Goal))
		p.minutes.Set(strconv.Itoa(last.Minutes))
		p.customGoal = !slices.Contains(goals, p.goal.Peek())
		p.customMinutes = !slices.Contains(times, p.minutes.Peek())
	})
	if _, err := h.RegisterCommand(plugin.Command{ID: "open", Title: "執筆セッションを開く"}, func() { h.OpenView("session") }); err != nil {
		return err
	}
	_, err := h.RegisterToolView(plugin.View{ID: "session", Title: "執筆セッション", Clock: p.chip}, p.render)
	return err
}
func (p *Session) Deactivate() { p.BeforeWorkspaceChange() }
func (p *Session) BeforeWorkspaceChange() {
	if !p.since.IsZero() {
		p.pause()
	}
}
func (p *Session) stop() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	if p.unsubscribe != nil {
		p.unsubscribe()
		p.unsubscribe = nil
	}
	p.since = time.Time{}
}
func (p *Session) duration() time.Duration {
	if p.since.IsZero() {
		return p.elapsed
	}
	return p.elapsed + max(0, p.h.Now().Sub(p.since))
}
func (p *Session) pause() {
	p.elapsed = p.duration()
	p.data.Active.Seconds = int(p.elapsed / time.Second)
	p.stop()
	p.save(p.data)
}
func (p *Session) resume() {
	p.since = p.h.Now()
	p.unsubscribe = p.h.OnDidChangeTextDocument(p.change)
	p.tick()
	p.bump()
}
func (p *Session) tick() {
	r := p.data.Active
	seconds := int(p.duration() / time.Second)
	if r.Minutes > 0 && seconds >= r.Minutes*60 {
		p.elapsed = time.Duration(r.Minutes) * time.Minute
		p.since = p.h.Now()
		p.pause()
		return
	}
	if seconds != r.Seconds {
		r.Seconds = seconds
		p.bump()
	}

	if seconds > 0 && seconds%60 == 0 {
		p.save(p.data)
	}
	if p.schedule != nil {
		p.cancel = p.schedule(time.Second, p.tick)
	}
}
func (p *Session) change(ev plugin.DocumentChange) {
	if ev.DocumentPath == nil || p.since.IsZero() {
		return
	}
	r := p.data.Active
	r.Net += ev.CharacterDelta
	p.bump()
}
func (p *Session) start() {
	parse := func(s string) (int, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, nil
		}
		return strconv.Atoi(s)
	}
	goal, e := parse(p.goal.Peek())
	minutes, e2 := parse(p.minutes.Peek())
	if e != nil || e2 != nil || goal < 0 || goal > 99999999 || minutes < 0 || minutes > 1440 {
		p.problem = "目標は0〜99,999,999字、時間は0〜1,440分で指定してください。"
		p.bump()
		return
	}
	p.history = false
	p.data.Display = p.display.Peek()
	p.data.Active = &record{Start: p.h.Now(), Goal: goal, Minutes: minutes}
	p.elapsed = 0
	if !p.save(p.data) {
		p.data.Active = nil
		p.bump()
		return
	}
	p.resume()
}
func (p *Session) finish() {
	if !p.since.IsZero() {
		p.pause()
	}
	next := p.data
	next.History = append([]record{*next.Active}, next.History...)
	next.Active = nil
	if p.save(next) {
		p.data = next
		p.summary = true
		p.rebuildDays()
		p.bump()
	}
}
func clock(sec int) string { return fmt.Sprintf("%02d:%02d", sec/60, sec%60) }
func signed(n int) string {
	sign := "+"
	if n < 0 {
		n = -n
		sign = "−"
	}
	v := strconv.Itoa(n)
	for i := len(v) - 3; i > 0; i -= 3 {
		v = v[:i] + "," + v[i:]
	}
	return sign + v
}
func (p *Session) chip() plugin.ClockChip {
	p.rev.Get()
	r := p.data.Active
	if !p.ready || r == nil {
		return plugin.ClockChip{}
	}
	c := plugin.ClockChip{Active: true, Paused: p.since.IsZero(), Label: signed(r.Net) + "字", Compact: signed(r.Net), Tip: "執筆セッション  " + signed(r.Net) + "字  " + clock(r.Seconds)}
	if r.Goal > 0 {
		c.Progress = float32(max(0, r.Net)) / float32(r.Goal)
	} else if r.Minutes > 0 {
		c.Progress = float32(r.Seconds) / float32(r.Minutes*60)
	}
	switch p.data.Display {
	case timeMode:
		c.Label = clock(r.Seconds)
		c.Compact = c.Label
	case ringMode:
		c.Label = ""
		c.Compact = ""
	}
	return c
}
