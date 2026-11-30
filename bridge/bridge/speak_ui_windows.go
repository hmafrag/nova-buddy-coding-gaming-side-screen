//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var speakWindow, speakEdit, speakLabel uintptr
var speakRegistered bool

func speakUIProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x0111: // WM_COMMAND
		switch w & 0xffff {
		case 101:
			n, _, _ := call(u, "GetWindowTextLengthW", speakEdit)
			if n > 320 {
				return 0
			}
			buf := make([]uint16, n+1)
			call(u, "GetWindowTextW", speakEdit, uintptr(unsafe.Pointer(&buf[0])), n+1)
			err := submitManualText(syscall.UTF16ToString(buf))
			if err != nil {
				call(u, "SetWindowTextW", speakLabel, ptr(err.Error()))
			} else {
				call(u, "SetWindowTextW", speakLabel, ptr("Queued. Listen to NOVA; see Voice status for progress."))
			}
			return 0
		case 102:
			call(u, "DestroyWindow", h)
			return 0
		}
	case 0x0010:
		call(u, "DestroyWindow", h)
		return 0
	case 0x0002:
		speakWindow = 0
		speakEdit = 0
		speakLabel = 0
		return 0
	}
	r, _, _ := call(u, "DefWindowProcW", h, uintptr(m), w, l)
	return r
}
func showSpeakWindow(owner uintptr) {
	if speakWindow != 0 {
		call(u, "ShowWindow", speakWindow, 5)
		call(u, "SetForegroundWindow", speakWindow)
		return
	}
	inst, _, _ := call(k, "GetModuleHandleW", 0)
	name, _ := syscall.UTF16PtrFromString("NOVASpeakWindow44b")
	if !speakRegistered {
		cursor, _, _ := call(u, "LoadCursorW", 0, 32512)
		wc := WndClass{Proc: syscall.NewCallback(speakUIProc), Instance: inst, Icon: novaIcon(inst, false), Cursor: cursor, Background: 6, ClassName: name}
		r, _, e := call(u, "RegisterClassW", uintptr(unsafe.Pointer(&wc)))
		if r == 0 {
			msg("Voice window: " + e.Error())
			return
		}
		speakRegistered = true
	}
	h, _, e := call(u, "CreateWindowExW", 0, uintptr(unsafe.Pointer(name)), ptr("NOVA - Speak with Heart"), 0x00CA0000, 200, 200, 520, 220, owner, 0, inst, 0)
	if h == 0 {
		msg("Voice window: " + e.Error())
		return
	}
	speakWindow = h
	setNovaWindowIcons(h, inst)
	create := func(class, text string, style uintptr, x, y, width, height, id uintptr) uintptr {
		r, _, _ := call(u, "CreateWindowExW", 0, ptr(class), ptr(text), style, x, y, width, height, h, id, inst, 0)
		return r
	}
	create("STATIC", "Type a short English phrase (max 160 characters / 8 seconds).", 0x50000000, 16, 14, 470, 22, 0)
	speakEdit = create("EDIT", "Hello, boss! I am ready.", 0x50810080, 16, 42, 470, 26, 100)
	call(u, "SendMessageW", speakEdit, 0x00C5, 160, 0)
	create("BUTTON", "Speak", 0x50010000, 16, 82, 110, 30, 101)
	create("BUTTON", "Close", 0x50010000, 136, 82, 100, 30, 102)
	speakLabel = create("STATIC", "Voice is generated locally and played through the NOVA display.", 0x50000000, 16, 122, 470, 48, 103)
	if speakEdit == 0 || speakLabel == 0 {
		call(u, "DestroyWindow", h)
		msg("Cannot create voice controls")
		return
	}
	call(u, "ShowWindow", h, 5)
	call(u, "SetForegroundWindow", h)
	call(u, "SetFocus", speakEdit)
}
