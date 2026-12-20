//go:build windows

package main

import (
	"syscall"
)

var (
	kernel32DLL                  = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentProcess        = kernel32DLL.NewProc("GetCurrentProcess")
	procSetProcessWorkingSetSize = kernel32DLL.NewProc("SetProcessWorkingSetSize")
)

// trimProcessWorkingSet asks Windows to trim unused pages from the process
// working set when the launcher is hidden or minimized (e.g. while a game runs).
func trimProcessWorkingSet() {
	h, _, _ := procGetCurrentProcess.Call()
	if h == 0 {
		return
	}
	negOne := ^uintptr(0)
	_, _, _ = procSetProcessWorkingSetSize.Call(h, negOne, negOne)
}
