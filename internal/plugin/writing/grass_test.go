package writing

import (
	"testing"
	"time"
)

func TestGrass(t *testing.T) {
	now := time.Date(2026, 12, 14, 18, 0, 0, 0, time.Local)
	p := NewSession()
	p.data.History = []record{{Start: now, Seconds: 600, Net: -300}, {Start: now.AddDate(0, 0, -1), Seconds: 3600, Net: 2000}}
	p.rebuildDays()
	if d := p.day(now); d.level(false) != 1 || d.level(true) != 0 {
		t.Fatal(d)
	}
	p.data.Active = &record{Start: now, Seconds: 300, Net: 800}
	if d := p.day(now); d.level(false) != 2 || d.level(true) != 2 || d.sessions != 2 {
		t.Fatal(d)
	}
	if d := p.day(now.AddDate(0, 0, -1)); d.level(false) != 4 || d.level(true) != 4 {
		t.Fatal(d)
	}
	if d := p.day(now.AddDate(0, 0, 1)); d.level(false) != 0 {
		t.Fatal(d)
	}
}
