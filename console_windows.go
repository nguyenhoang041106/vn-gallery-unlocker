package main

import (
	"syscall"
	"unsafe"
)

// leaveConsole closes the black window that Windows opens for a double
// click. When the program was started from a command line it stays.
func leaveConsole() {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	var ids [4]uint32
	if n, _, _ := kernel.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids))); n == 1 {
		kernel.NewProc("FreeConsole").Call()
	}
}
