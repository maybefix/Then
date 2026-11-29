package metrics

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32      = syscall.NewLazyDLL("kernel32.dll")
	counterProc   = kernel32.NewProc("QueryPerformanceCounter")
	frequencyProc = kernel32.NewProc("QueryPerformanceFrequency")
	frequency     = performanceFrequency()
)

func performanceFrequency() int64 {
	var f int64
	ok, _, _ := frequencyProc.Call(uintptr(unsafe.Pointer(&f)))
	if ok == 0 {
		return 0
	}
	return f
}

func counter() (int64, bool) {
	var ticks int64
	ok, _, _ := counterProc.Call(uintptr(unsafe.Pointer(&ticks)))
	return ticks, ok != 0
}

type Instant struct {
	ticks int64
	qpc   bool
	wall  time.Time
}

func Now() Instant {
	if frequency > 0 {
		if ticks, ok := counter(); ok {
			return Instant{ticks: ticks, qpc: true}
		}
	}
	return Instant{wall: time.Now()}
}

func (t Instant) Elapsed() (time.Duration, bool) {
	if !t.qpc {
		return time.Since(t.wall), true
	}
	end, ok := counter()
	delta := end - t.ticks
	if !ok || delta < 0 {
		return 0, false
	}
	return time.Duration(delta/frequency)*time.Second +
		time.Duration(delta%frequency*int64(time.Second)/frequency), true
}
