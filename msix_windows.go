package main

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var isMSIXPackage = sync.OnceValue(func() bool {
	var length uint32
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentPackageFullName")
	result, _, _ := proc.Call(uintptr(unsafe.Pointer(&length)), 0)
	return result == uintptr(windows.ERROR_INSUFFICIENT_BUFFER)
})
