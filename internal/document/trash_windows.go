package document

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

var procSHFileOperationW = syscall.NewLazyDLL("shell32.dll").NewProc("SHFileOperationW")

// shFileOpStruct is SHFILEOPSTRUCTW.
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom, pTo            *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// sendToSystemTrash moves path to the Recycle Bin, as Tauri's
// send_path_to_system_trash does (FOF_ALLOWUNDO without UI).
func sendToSystemTrash(path string) error {
	const (
		foDelete          = 3
		fofSilent         = 0x0004
		fofNoConfirmation = 0x0010
		fofAllowUndo      = 0x0040
		fofNoErrorUI      = 0x0400
	)
	from, err := syscall.UTF16FromString(path)
	if err != nil {
		return err
	}
	from = append(from, 0) // double NUL terminated
	op := shFileOpStruct{wFunc: foDelete, pFrom: &from[0], fFlags: fofAllowUndo | fofNoConfirmation | fofNoErrorUI | fofSilent}
	code, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if code != 0 || op.fAnyOperationsAborted != 0 {
		return errors.New(fmt.Sprintf("ごみ箱へ移せませんでした (code=%d)", code))
	}
	return nil
}
