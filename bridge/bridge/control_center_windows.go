//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var ccGDI = syscall.NewLazyDLL("gdi32.dll")
var ccTheme = syscall.NewLazyDLL("uxtheme.dll")
var ccDWM = syscall.NewLazyDLL("dwmapi.dll")

func ccRGB(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

var ccBG = ccRGB(17, 18, 21)
var ccSidebar = ccRGB(21, 23, 27)
var ccLine = ccRGB(47, 49, 55)
var ccGreen = ccRGB(135, 205, 166)
var ccSurface = ccRGB(27, 29, 34)
var ccField = ccRGB(38, 40, 46)
var ccInk = ccRGB(235, 236, 238)
var ccMuted = ccRGB(150, 155, 164)
var ccAccent = ccRGB(238, 174, 116)
var ccBrushBG, ccBrushField, ccBrushSurface uintptr
var ccTitleFont, ccSmallFont, ccNavFont, ccIconFont, ccValueFont uintptr
var ccBrushSidebar uintptr
var ccSidebarLabels, ccMutedLabels map[uintptr]bool
var ccButtons map[uintptr]bool // value is checkbox type; other buttons are normal actions
var ccChecks map[uintptr]bool
var ccWide bool
var ccPreviewStart time.Time
var ccLastStatus string
var ccStatusAt time.Time

type ccRect struct{ Left, Top, Right, Bottom int32 }
type ccDrawItem struct {
	CtlType, CtlID, ItemID, ItemAction, ItemState uint32
	HwndItem, HDC                                 uintptr
	Rect                                          ccRect
	ItemData                                      uintptr
}
type ccPaint struct {
	DC                 uintptr
	Erase              int32
	Rect               ccRect
	Restore, IncUpdate int32
	Reserved           [32]byte
}

func ccSolid(c uintptr) uintptr { h, _, _ := call(ccGDI, "CreateSolidBrush", c); return h }
func ccFont(size, weight int) uintptr {
	h, _, _ := call(ccGDI, "CreateFontW", uintptr(int64(-size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptr("Segoe UI"))
	return h
}
func ccInit() {
	if ccBrushBG == 0 {
		ccBrushBG = ccSolid(ccBG)
		ccBrushField = ccSolid(ccField)
		ccBrushSurface = ccSolid(ccSurface)
		ccBrushSidebar = ccSolid(ccSidebar)
	}
	if ccTitleFont == 0 {
		ccTitleFont = ccFont(25, 600)
		ccSmallFont = ccFont(12, 400)
		ccNavFont = ccFont(14, 500)
		ccValueFont = ccFont(15, 600)
		ccIconFont, _, _ = call(ccGDI, "CreateFontW", ^uintptr(15), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, ptr("Segoe MDL2 Assets"))
	}
	ccButtons = map[uintptr]bool{}
	ccChecks = map[uintptr]bool{}
	ccCardLabels = map[uintptr]bool{}
	ccSidebarLabels = map[uintptr]bool{}
	ccMutedLabels = map[uintptr]bool{}
	ccPreviewStart = time.Now()
	ccLastStatus = ""
	ccStatusAt = time.Time{}
}
func ccDarkTitle(h uintptr) {
	if e := ccDWM.NewProc("DwmSetWindowAttribute").Find(); e == nil {
		var on int32 = 1
		call(ccDWM, "DwmSetWindowAttribute", h, 20, uintptr(unsafe.Pointer(&on)), 4)
	}
}
func ccUseDark(h uintptr, class string) {
	// Combo boxes keep their system-managed colors for legibility across Windows versions.
	if class == "EDIT" || class == "LISTBOX" {
		if ccTheme.NewProc("SetWindowTheme").Find() == nil {
			call(ccTheme, "SetWindowTheme", h, ptr("DarkMode_Explorer"), 0)
		}
	}
}
func ccFill(dc uintptr, r ccRect, c uintptr) {
	b := ccSolid(c)
	if b != 0 {
		call(u, "FillRect", dc, uintptr(unsafe.Pointer(&r)), b)
		call(ccGDI, "DeleteObject", b)
	}
}
func ccText(dc uintptr, s string, r ccRect, c uintptr, font uintptr, flags uintptr) {
	if font == 0 {
		font = settingsFont
	}
	old, _, _ := call(ccGDI, "SelectObject", dc, font)
	call(ccGDI, "SetBkMode", dc, 1)
	call(ccGDI, "SetTextColor", dc, c)
	// DrawText owns the supplied UTF16 string only for the duration of this call.
	call(u, "DrawTextW", dc, ptr(s), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x800)
	if old != 0 {
		call(ccGDI, "SelectObject", dc, old)
	}
}
func ccShape(dc uintptr, r ccRect, color uintptr, round int) {
	b := ccSolid(color)
	pen, _, _ := call(ccGDI, "GetStockObject", 8)
	ob, _, _ := call(ccGDI, "SelectObject", dc, b)
	op, _, _ := call(ccGDI, "SelectObject", dc, pen)
	call(ccGDI, "RoundRect", dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(round), uintptr(round))
	call(ccGDI, "SelectObject", dc, ob)
	call(ccGDI, "SelectObject", dc, op)
	call(ccGDI, "DeleteObject", b)
}
func ccInvalidate(h uintptr) {
	if h != 0 {
		call(u, "InvalidateRect", h, 0, 0)
	}
}
func ccDrawButton(l uintptr) bool {
	if l == 0 {
		return false
	}
	d := (*ccDrawItem)(unsafe.Pointer(l))
	check, ok := ccButtons[d.HwndItem]
	if !ok {
		return false
	}
	r := d.Rect
	bg := ccSurface
	fg := ccInk
	nav := d.CtlID >= 100 && d.CtlID <= 112 && d.CtlID != 111
	active := nav && (int(d.CtlID)-100 == settingsPage || (settingsPage == 11 && d.CtlID == 100))
	if nav {
		bg = ccSidebar
		fg = ccMuted
	}
	if check {
		bg = ccBG
	}
	if active {
		bg = ccRGB(52, 43, 36)
		fg = ccAccent
	}
	if d.ItemState&1 != 0 {
		bg = ccField
	}
	if d.ItemState&4 != 0 {
		fg = ccMuted
	}
	base := ccBG
	if nav {
		base = ccSidebar
	}
	ccFill(d.HDC, r, base)
	ccShape(d.HDC, r, bg, 9)
	if active {
		ccFill(d.HDC, ccRect{r.Left + 2, r.Top + 7, r.Left + 5, r.Bottom - 7}, ccAccent)
	}
	if check {
		x := r.Left + 3
		y := r.Top + (r.Bottom-r.Top-16)/2
		ccShape(d.HDC, ccRect{x, y, x + 16, y + 16}, ccMuted, 4)
		ccShape(d.HDC, ccRect{x + 1, y + 1, x + 15, y + 15}, ccBG, 3)
		if ccChecks[d.HwndItem] {
			ccShape(d.HDC, ccRect{x + 4, y + 4, x + 12, y + 12}, ccAccent, 2)
		}
		r.Left += 25
	}
	flags := uintptr(0x24 | 0x8000)
	if !check {
		flags |= 1
	}
	font := settingsFont
	if nav {
		flags &^= 1
		glyphs := map[uint32]string{100: "\uE80F", 101: "\uE767", 102: "\uE720", 103: "\uE7F8", 104: "\uE7FC", 105: "\uE713", 106: "\uE734", 107: "\uE8B7", 108: "\uE790", 109: "\uE777", 110: "\uE895", 112: "\uE946"}
		if ccIconFont != 0 {
			ccText(d.HDC, glyphs[d.CtlID], ccRect{r.Left + 12, r.Top, r.Left + 32, r.Bottom}, fg, ccIconFont, 0x25)
		}
		r.Left += 39
		font = ccNavFont
	}
	if d.CtlID == 211 {
		ccShape(d.HDC, d.Rect, ccAccent, 8)
		fg = ccBG
	}
	ccText(d.HDC, uiText(d.HwndItem), r, fg, font, flags)
	if d.ItemState&0x10 != 0 {
		rr := d.Rect
		rr.Left += 3
		rr.Top += 3
		rr.Right -= 3
		rr.Bottom -= 3
		call(u, "DrawFocusRect", d.HDC, uintptr(unsafe.Pointer(&rr)))
	}
	return true
}
func ccColor(dc uintptr, kind uint32) uintptr {
	if kind == 0x0133 || kind == 0x0134 {
		call(ccGDI, "SetTextColor", dc, ccInk)
		call(ccGDI, "SetBkColor", dc, ccField)
		return ccBrushField
	}
	if kind == 0x0138 {
		call(ccGDI, "SetTextColor", dc, ccInk)
		call(ccGDI, "SetBkColor", dc, ccBG)
		return ccBrushBG
	}
	return 0
}
func ccPreviewRect() ccRect { return ccRect{750, 16, 1014, 538} }
func ccRefreshPreview(h uintptr) {
	if ccWide {
		r := ccPreviewRect()
		call(u, "InvalidateRect", h, uintptr(unsafe.Pointer(&r)), 0)
	}
}
func ccPaintWindow(h uintptr) {
	var p ccPaint
	dc, _, _ := call(u, "BeginPaint", h, uintptr(unsafe.Pointer(&p)))
	if dc == 0 {
		return
	}
	defer call(u, "EndPaint", h, uintptr(unsafe.Pointer(&p)))
	// Only clear the background outside the preview; a buffered preview repaint covers its own rectangle.
	if !ccWide || p.Rect.Left < 750 || p.Rect.Right > 1014 || p.Rect.Top < 16 || p.Rect.Bottom > 538 {
		ccFill(dc, p.Rect, ccBG)
		ccFill(dc, ccRect{0, 0, 188, 542}, ccSidebar)
		ccFill(dc, ccRect{188, 0, 189, 542}, ccLine)
		ccFill(dc, ccRect{0, 542, 1020, 543}, ccLine)
		if settingsPage == 0 {
			for _, r := range ccOverviewRects {
				ccShape(dc, r, ccLine, 14)
				ccShape(dc, ccRect{r.Left + 1, r.Top + 1, r.Right - 1, r.Bottom - 1}, ccSurface, 13)
			}
		}
	}
	// Right pane is isolated from native settings controls.
	if !ccWide || p.Rect.Right <= 750 || p.Rect.Bottom <= 16 || p.Rect.Top >= 538 {
		return
	}
	r := ccPreviewRect()
	// Render the preview into a small offscreen bitmap to avoid flicker.
	dest := dc
	mem, _, _ := call(ccGDI, "CreateCompatibleDC", dest)
	if mem != 0 {
		bmp, _, _ := call(ccGDI, "CreateCompatibleBitmap", dest, 264, 522)
		if bmp != 0 {
			old, _, _ := call(ccGDI, "SelectObject", mem, bmp)
			call(ccGDI, "SetViewportOrgEx", mem, uintptr(int64(-int64(r.Left))), uintptr(int64(-int64(r.Top))), 0)
			dc = mem
			defer func() {
				call(ccGDI, "BitBlt", dest, 750, 16, 264, 522, mem, 750, 16, 0x00CC0020)
				call(ccGDI, "SelectObject", mem, old)
				call(ccGDI, "DeleteObject", bmp)
				call(ccGDI, "DeleteDC", mem)
			}()
		} else {
			call(ccGDI, "DeleteDC", mem)
		}
	}
	ccFill(dc, r, ccBG)
	ccShape(dc, r, ccLine, 16)
	ccShape(dc, ccRect{r.Left + 1, r.Top + 1, r.Right - 1, r.Bottom - 1}, ccSurface, 15)
	ccText(dc, "GARMIN SCREEN  /  CLICK TO OPEN", ccRect{769, 32, 998, 56}, ccMuted, ccSmallFont, 0x24)
	_, mood, _ := personality.snapshot(time.Now())
	personality.mu.Lock()
	mode := personality.mode
	personality.mu.Unlock()
	theme := currentVisualConfig().Theme
	if settingsControls["vistheme"] != 0 {
		if i := uiSelected(settingsControls["vistheme"]); i >= 0 && i < len(visualThemes) {
			theme = i
		}
	}
	if theme < 0 || theme >= len(visualThemes) {
		theme = 0
	}
	black := ccRGB(5, 6, 8)
	ccShape(dc, ccRect{767, 66, 998, 220}, black, 12)
	frame, mirrorInfo, frameAt := getMirror()
	now := time.Now()
	if mirrorFresh(now, frameAt) && ccMirrorDraw(dc, frame, ccRect{769, 77, 996, 206}) {
		mirrorInfo += " | received " + now.Sub(frameAt).Round(100*time.Millisecond).String() + " ago"
	} else {
		if len(frame) > 0 {
			mirrorInfo = "Snapshot stale | " + mirrorInfo
		}
		ccText(dc, "Screen preview unavailable", ccRect{777, 106, 988, 132}, ccInk, settingsFont, 0x25)
		ccText(dc, mirrorInfo, ccRect{779, 135, 985, 197}, ccMuted, ccSmallFont, 0x11)
	}
	_, voice, _ := visualSnapshot(now)
	voiceMu.Lock()
	speaking := voiceBusy
	voiceMu.Unlock()
	state := "Idle"
	if mode == "gaming" {
		state = "Gaming"
	} else if mode == "coding" {
		state = "Coding"
	}
	if voice == 1 {
		state = "Listening"
	} else if voice == 2 {
		state = "Thinking"
	}
	if speaking {
		state = "Speaking / voice busy"
	}
	ccText(dc, "Bridge theme: "+visualThemes[theme], ccRect{769, 234, 997, 262}, ccInk, ccValueFont, 0x24|0x8000)
	ccText(dc, "Bridge mood: "+mood, ccRect{769, 270, 997, 290}, ccInk, settingsFont, 0x24|0x8000)
	ccText(dc, "Bridge state: "+state, ccRect{769, 294, 997, 314}, ccMuted, settingsFont, 0x24|0x8000)
	live := strings.HasPrefix(get(), "LIVE ")
	conn := "Display: waiting for connection"
	if live {
		conn = "Display: live metrics"
	}
	ccText(dc, conn, ccRect{769, 324, 997, 345}, func() uintptr {
		if live {
			return ccGreen
		}
		return ccMuted
	}(), settingsFont, 0x24|0x8000)
	device := displayMicName(settingsListen.DeviceName)
	if device == "" {
		device = "Not selected"
	}
	ccText(dc, "Mic device: "+device, ccRect{769, 350, 997, 385}, ccMuted, ccSmallFont, 0x10|0x8000)
	ccText(dc, mirrorInfo+". Local USB frames; updates pause during voice activity.", ccRect{769, 393, 997, 445}, ccMuted, ccSmallFont, 0x10)
	ccFill(dc, ccRect{769, 457, 997, 458}, ccLine)
	ccText(dc, "LOCAL PROCESSING", ccRect{769, 465, 997, 486}, ccGreen, ccSmallFont, 0x24)
	ccText(dc, "Optional signed updates", ccRect{769, 490, 997, 520}, ccMuted, ccSmallFont, 0x24)
}
func ccRecoveryPage() {
	pageTitle(9, "Recovery & backup", "Watchdog, sensor diagnostics and local settings management.")
	uiControl(9, "recstatus", "EDIT", "", wsChild|wsTab|0x00800000|0x00200000|0x0800|0x0004|0x0040, 200, 92, 530, 214, 0)
	btn(9, "Refresh recovery", 200, 319, 165, 225)
	btn(9, "Backup now", 375, 319, 165, 224)
	btn(9, "Reconnect display", 550, 319, 180, 223)
	btn(9, "Open snapshots", 200, 359, 165, 226)
	btn(9, "Open logs", 375, 359, 165, 203)
	btn(9, "Export settings", 550, 359, 180, 227)
	btn(9, "Import settings", 200, 399, 165, 228)
	btn(9, "Use this build at startup", 375, 399, 250, 229)
	label(9, "Exports: saved voice, microphone, reactions, games, personality and visuals. Import backs up and replaces included settings, then restarts. Memory, Codex path and startup are excluded.", 200, 450, 530, 74)
}
func ccRefreshRecovery() {
	if h := settingsControls["recstatus"]; h != 0 {
		s := strings.ReplaceAll(recoveryStatus(), "\n", "\r\n")
		if uiText(h) != s {
			uiSet(h, s)
		}
	}
}
func ccOpenSnapshots() {
	p := filepath.Join(root, "auto-recovery")
	if e := os.MkdirAll(p, 0700); e != nil {
		uiError(e)
		return
	}
	if e := exec.Command("explorer.exe", p).Start(); e != nil {
		uiError(e)
	}
}
func ccPickBundle(save bool) string {
	b := make([]uint16, 4096)
	f := []uint16{'N', 'O', 'V', 'A', ' ', 's', 'e', 't', 't', 'i', 'n', 'g', 's', 0, '*', '.', 'j', 's', 'o', 'n', 0, 0}
	ext, _ := syscall.UTF16PtrFromString("json")
	flags := uint32(0x800 | 0x8 | 0x80000)
	fn := "GetOpenFileNameW"
	if save {
		copy(b, syscall.StringToUTF16("NOVA-settings.json"))
		flags |= 2
		fn = "GetSaveFileNameW"
	} else {
		flags |= 0x1000
	}
	o := openFileName{owner: settingsWindow, filter: &f[0], file: &b[0], maxFile: uint32(len(b)), flags: flags, defExt: ext}
	o.size = uint32(unsafe.Sizeof(o))
	if r, _, _ := call(syscall.NewLazyDLL("comdlg32.dll"), fn, uintptr(unsafe.Pointer(&o))); r != 0 {
		return syscall.UTF16ToString(b)
	}
	return ""
}
func ccExport() {
	path := ccPickBundle(true)
	if path == "" {
		return
	}
	recoveryMu.Lock()
	b, e := exportCenterSettings(root)
	recoveryMu.Unlock()
	if e == nil {
		e = os.WriteFile(path, b, 0600)
	}
	if e != nil {
		uiError(e)
		return
	}
	uiSet(settingsNotice, "Saved configuration exported (memory excluded).")
}
func ccImport() {
	path := ccPickBundle(false)
	if path == "" {
		return
	}
	info, e := os.Stat(path)
	if e != nil || info.Size() > centerBundleLimit || !info.Mode().IsRegular() {
		uiError(fmt.Errorf("Invalid or oversized settings bundle"))
		return
	}
	b, e := os.ReadFile(path)
	if e != nil {
		uiError(e)
		return
	}
	files, e := parseCenterBundle(b)
	if e != nil {
		uiError(e)
		return
	}
	if r, _, _ := call(u, "MessageBoxW", settingsWindow, ptr("Import saved settings and restart? Unsaved edits in this window will be discarded. Memory and startup are unchanged."), ptr("Import NOVA settings"), 0x24); r != 6 {
		return
	}
	h := settingsWindow
	settingsSaving = true
	settingsApplyDone = nil
	call(u, "EnableWindow", h, 0)
	call(u, "EnableWindow", settingsControls["save"], 0)
	uiSet(settingsNotice, "Importing validated settings; backing up previous values...")
	go func() {
		recoveryMu.Lock()
		e := saveSettingsFiles(root, filepath.Join(root, "settings-backup", "import-"+time.Now().Format("20060102-150405.000000000")), files)
		recoveryMu.Unlock()
		settingsSaveResult <- settingsWriteResult{err: e}
		call(u, "PostMessageW", h, wmSettingsSaved, 0, 0)
	}()
}
