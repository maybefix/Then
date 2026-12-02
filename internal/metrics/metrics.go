// Package metrics records actual wall-clock durations and Go heap usage.
package metrics

import (
	"runtime/metrics"
	"time"
)

type Sample struct {
	Edit, Layout, Draw               time.Duration
	Paragraphs, Runes, DrawCells     int
	HeapBytes                        uint64
	HeapOK, EditOK, LayoutOK, DrawOK bool
}

func (m *Sample) Memory() {
	samples := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(samples)
	m.HeapOK = samples[0].Value.Kind() == metrics.KindUint64
	if m.HeapOK {
		m.HeapBytes = samples[0].Value.Uint64()
	}
}
