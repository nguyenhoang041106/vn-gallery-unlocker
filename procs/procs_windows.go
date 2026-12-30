package procs

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var fullName = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW")

// In names the programs started from a folder.
func In(folder string) ([]string, error) {
	list, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(list)
	var out []string
	inside := within(folder)
	e := syscall.ProcessEntry32{}
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(list, &e); err == nil; err = syscall.Process32Next(list, &e) {
		if int(e.ProcessID) == os.Getpid() {
			continue // this tool itself, put into the game folder
		}
		const limitedInformation = 0x1000
		h, err := syscall.OpenProcess(limitedInformation, false, e.ProcessID)
		if err != nil {
			continue // a program of Windows itself or of another user
		}
		buf := make([]uint16, 4096)
		n := uint32(len(buf))
		ok, _, _ := fullName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
		syscall.CloseHandle(h)
		if ok != 0 {
			if exe := syscall.UTF16ToString(buf[:n]); inside(exe) {
				out = append(out, filepath.Base(exe))
			}
		}
	}
	return out, nil
}
