//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
)

// bindChild puts Claude in a kill-on-close job, so it ends when the extension
// terminates this wrapper. Failure is tolerated: Claude still runs normally.
func bindChild(p *os.Process) {
	k := syscall.NewLazyDLL("kernel32.dll")
	job, _, _ := k.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		return
	}
	// JOBOBJECT_EXTENDED_LIMIT_INFORMATION (x64 layout), LimitFlags at offset 16.
	var info [144]byte
	*(*uint32)(unsafe.Pointer(&info[16])) = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	r, _, _ := k.NewProc("SetInformationJobObject").Call(job, 9, uintptr(unsafe.Pointer(&info[0])), uintptr(len(info)))
	if r == 0 {
		return
	}
	h, e := syscall.OpenProcess(0x0100|0x0001, false, uint32(p.Pid)) // PROCESS_SET_QUOTA|PROCESS_TERMINATE
	if e != nil {
		return
	}
	defer syscall.CloseHandle(h)
	k.NewProc("AssignProcessToJobObject").Call(job, uintptr(h))
	// The job handle is intentionally kept open for the wrapper's lifetime.
}
