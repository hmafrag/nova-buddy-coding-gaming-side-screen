//go:build windows

package main

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// EnumWindows is synchronous; the callback is allocated once, not once per poll.
var editorWindowMu sync.Mutex
var editorWindowFound atomic.Bool
var editorWindowCallback = syscall.NewCallback(func(hwnd, data uintptr) uintptr {
	visible, _, _ := call(u, "IsWindowVisible", hwnd)
	if visible == 0 {
		return 1
	}
	var pid uint32
	call(u, "GetWindowThreadProcessId", hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 1
	}
	proc, _, _ := call(k, "OpenProcess", 0x1000, 0, uintptr(pid))
	if proc == 0 {
		return 1
	}
	defer syscall.CloseHandle(syscall.Handle(proc))
	var buf [32768]uint16
	n := uint32(len(buf))
	ok, _, _ := call(k, "QueryFullProcessImageNameW", proc, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if ok != 0 && n <= uint32(len(buf)) && isVSCodeExecutable(filepath.Base(syscall.UTF16ToString(buf[:n]))) {
		editorWindowFound.Store(true)
		return 0
	}
	return 1
})

func editorWindowOpen() bool {
	editorWindowMu.Lock()
	defer editorWindowMu.Unlock()
	editorWindowFound.Store(false)
	call(u, "EnumWindows", editorWindowCallback, 0)
	return editorWindowFound.Load()
}
