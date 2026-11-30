package main

// Embedded resource ID 101. LR_SHARED keeps handles valid for the tray and windows.
func novaIcon(inst uintptr, small bool) uintptr {
	var cx, cy uintptr = 11, 12 // SM_CXICON / SM_CYICON
	if small {
		cx, cy = 49, 50
	} // SM_CXSMICON / SM_CYSMICON
	w, _, _ := call(u, "GetSystemMetrics", cx)
	h, _, _ := call(u, "GetSystemMetrics", cy)
	ic, _, _ := call(u, "LoadImageW", inst, 101, 1, w, h, 0x8000)
	if ic == 0 {
		ic, _, _ = call(u, "LoadIconW", 0, 32512)
	}
	return ic
}
func setNovaWindowIcons(h, inst uintptr) {
	call(u, "SendMessageW", h, 0x0080, 0, novaIcon(inst, true))
	call(u, "SendMessageW", h, 0x0080, 1, novaIcon(inst, false))
}
