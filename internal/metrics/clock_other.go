//go:build !windows

package metrics

import "time"

type Instant struct{ wall time.Time }

func Now() Instant { return Instant{wall: time.Now()} }

func (t Instant) Elapsed() (time.Duration, bool) { return time.Since(t.wall), true }
