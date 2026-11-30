//go:build windows

package main

import (
	"bytes"
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var mirrorWanted atomic.Bool
var mirrorMu sync.Mutex
var mirrorImage []byte
var mirrorAt time.Time
var mirrorMessage = "Waiting for display"

func setMirror(b []byte, text string) {
	mirrorMu.Lock()
	defer mirrorMu.Unlock()
	mirrorImage = b
	mirrorMessage = text
	mirrorAt = time.Time{}
	if len(b) > 0 {
		mirrorAt = time.Now()
	}
}
func getMirror() ([]byte, string, time.Time) {
	mirrorMu.Lock()
	defer mirrorMu.Unlock()
	return mirrorImage, mirrorMessage, mirrorAt
}

// Keep the last verified snapshot across transient errors; the UI labels its age
// and hides it when stale. Never replace it with an unverified frame.
func mirrorRetry(text string) {
	mirrorMu.Lock()
	defer mirrorMu.Unlock()
	mirrorMessage = text
}

type mirrorLink struct {
	next              time.Time
	probed, supported bool
	failures          int
	stream            bool
	previous          []byte
	frames            int
	lastFrame         time.Time
}

// COM is owned exclusively by the existing serial worker. No separate handle.
func (m *mirrorLink) tick(h syscall.Handle) {
	if !mirrorWanted.Load() || time.Now().Before(m.next) || !moodSyncSpeechIdle() || len(events()) > 0 {
		return
	}
	if !m.probed {
		m.probed = true
		m.stream = command(h, "home buddyui mirror stream", "NOVA MIRROR READY V2") == nil
		m.supported = m.stream || command(h, "home buddyui mirror status", "NOVA MIRROR READY V1") == nil
		if !m.supported {
			setMirror(nil, "Screen mirror needs compatible firmware")
			return
		}
		setMirror(nil, "Waiting for first frame")
	}
	if !m.supported {
		return
	}
	// Re-check after the probe: a voice request may have arrived in the meantime.
	if !mirrorWanted.Load() || !moodSyncSpeechIdle() || len(events()) > 0 {
		return
	}
	started := time.Now()
	success := false
	defer func() {
		if success {
			m.failures = 0
		} else if m.failures < 4 {
			m.failures++
		}
		if !success {
			m.previous = nil
		}
		if m.stream {
			m.next = time.Now().Add(mirrorStreamDelay(time.Since(started), m.failures))
		} else {
			m.next = time.Now().Add(mirrorNextDelay(time.Since(started), m.failures))
		}
	}()
	if _, err := drain(h, 120*time.Millisecond); err != nil {
		mirrorRetry("USB read failed; retrying")
		return
	}
	// A request queued during the initial drain also gets priority.
	if !mirrorWanted.Load() || !moodSyncSpeechIdle() || len(events()) > 0 {
		success = true
		return
	}
	req := "home buddyui mirror frame\n"
	if m.stream {
		base := "full"
		if len(m.previous) > 0 && m.frames%30 != 0 {
			base = fmt.Sprintf("%08x", mirrorHash(m.previous))
		}
		req = "home buddyui mirror stream " + base + "\n"
	}
	if err := write(h, req); err != nil {
		mirrorRetry("USB write failed; retrying")
		return
	}
	end := time.Now().Add(3500 * time.Millisecond)
	buf := make([]byte, 4096)
	raw := make([]byte, 0, mirrorLimit)
	for time.Now().Before(end) {
		var n uint32
		if e := syscall.ReadFile(h, buf, &n, nil); e != nil {
			mirrorRetry("USB read failed; retrying")
			return
		}
		if len(raw)+int(n) > mirrorLimit {
			mirrorRetry("Frame too large; retrying")
			return
		}
		raw = append(raw, buf[:n]...)
		if bytes.Contains(raw, []byte("NOVA ERROR:")) {
			mirrorRetry("Display framebuffer unavailable; retrying")
			return
		}
		if i := bytes.Index(raw, []byte(mirrorEnd)); i >= 0 && bytes.Contains(raw[i:], []byte("\n")) {
			var b []byte
			var e error
			if m.stream {
				var pixels []byte
				pixels, e = parseMirrorV2(string(raw), m.previous)
				if e == nil {
					m.previous = pixels
					m.frames++
					b = mirrorBGRA(pixels)
				}
			} else {
				b, e = parseMirror(string(raw))
			}
			if e != nil {
				mirrorRetry("Frame rejected; retrying")
			} else {
				success = true
				now := time.Now()
				protocol := "V1"
				if m.stream {
					protocol = "V2"
				}
				rate := ""
				if !m.lastFrame.IsZero() && now.Sub(m.lastFrame) > 0 {
					rate = fmt.Sprintf(" | %.1f FPS", 1/now.Sub(m.lastFrame).Seconds())
				}
				m.lastFrame = now
				setMirror(b, fmt.Sprintf("%s | USB %d ms | %d B%s", protocol, time.Since(started).Milliseconds(), len(raw), rate))
			}
			return
		}
	}
	mirrorRetry("Frame timed out; retrying")
}

type mirrorBitmapHeader struct {
	Size                   uint32
	Width, Height          int32
	Planes, Bits           uint16
	Compression, ImageSize uint32
	X, Y                   int32
	Used, Important        uint32
}

func ccMirrorDraw(dc uintptr, b []byte, r ccRect) bool {
	if len(b) != mirrorW*mirrorH*4 {
		return false
	}
	hdr := mirrorBitmapHeader{Size: 40, Width: mirrorW, Height: -mirrorH, Planes: 1, Bits: 32, ImageSize: uint32(len(b))}
	call(ccGDI, "SetStretchBltMode", dc, 3)
	result, _, _ := call(ccGDI, "StretchDIBits", dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0, 0, mirrorW, mirrorH, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&hdr)), 0, 0x00CC0020)
	return result != 0 && int32(result) != -1
}

// Owned, read-only display window, operated on the existing UI thread.
var mirrorPopup uintptr
var mirrorPopupRegistered bool

func mirrorPopupShow(owner uintptr) {
	if mirrorPopup != 0 {
		call(u, "ShowWindow", mirrorPopup, 5)
		call(u, "SetForegroundWindow", mirrorPopup)
		return
	}
	inst, _, _ := call(k, "GetModuleHandleW", 0)
	name, _ := syscall.UTF16PtrFromString("NOVAScreenMirror")
	if !mirrorPopupRegistered {
		cursor, _, _ := call(u, "LoadCursorW", 0, 32512)
		wc := WndClass{Proc: syscall.NewCallback(mirrorPopupProc), Instance: inst, Icon: novaIcon(inst, false), Cursor: cursor, Background: ccBrushBG, ClassName: name}
		r, _, _ := call(u, "RegisterClassW", uintptr(unsafe.Pointer(&wc)))
		if r == 0 {
			return
		}
		mirrorPopupRegistered = true
	}
	h, _, _ := call(u, "CreateWindowExW", 0, uintptr(unsafe.Pointer(name)), ptr("NOVA | Screen mirror"), 0x00CF0000, 150, 150, 740, 490, owner, 0, inst, 0)
	if h == 0 {
		return
	}
	mirrorPopup = h
	ccDarkTitle(h)
	call(u, "SetTimer", h, 502, 100, 0)
	call(u, "ShowWindow", h, 5)
}
func mirrorPopupProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x000F:
		var p ccPaint
		dc, _, _ := call(u, "BeginPaint", h, uintptr(unsafe.Pointer(&p)))
		if dc == 0 {
			return 0
		}
		defer call(u, "EndPaint", h, uintptr(unsafe.Pointer(&p)))
		var r ccRect
		call(u, "GetClientRect", h, uintptr(unsafe.Pointer(&r)))
		ccFill(dc, r, ccBG)
		b, info, at := getMirror()
		width, height := r.Right-24, r.Bottom-56
		if width > 0 && height > 0 {
			if width*mirrorH > height*mirrorW {
				width = height * mirrorW / mirrorH
			} else {
				height = width * mirrorH / mirrorW
			}
			x := (r.Right - width) / 2
			y := 12 + (r.Bottom-56-height)/2
			if !mirrorFresh(time.Now(), at) || !ccMirrorDraw(dc, b, ccRect{x, y, x + width, y + height}) {
				ccText(dc, "Waiting for verified display screen", ccRect{12, 12, r.Right - 12, r.Bottom - 42}, ccInk, settingsFont, 0x25)
			}
		}
		ccText(dc, info+" | Read-only USB view", ccRect{12, r.Bottom - 35, r.Right - 12, r.Bottom - 8}, ccMuted, ccSmallFont, 0x24)
		return 0
	case 0x0113:
		call(u, "InvalidateRect", h, 0, 0)
		return 0
	case 0x0010:
		call(u, "DestroyWindow", h)
		return 0
	case 0x0002:
		call(u, "KillTimer", h, 502)
		mirrorPopup = 0
		return 0
	}
	r, _, _ := call(u, "DefWindowProcW", h, uintptr(m), w, l)
	return r
}
