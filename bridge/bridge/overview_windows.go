//go:build windows

package main

import (
	"fmt"
	"strings"
	"time"
)

type ccNavItem struct {
	page int
	name string
}
type ccNavGroup struct {
	title string
	y     int
	items []ccNavItem
}

func ccNavGroups() []ccNavGroup {
	return []ccNavGroup{
		{"COMPANION", 83, []ccNavItem{{0, "Overview"}, {1, "Voice & Sound"}, {2, "Microphone"}, {6, "Personality"}, {8, "Visuals"}}},
		{"DEVICE", 256, []ccNavItem{{3, "Display & Reactions"}, {4, "Gaming"}}},
		{"SYSTEM", 339, []ccNavItem{{5, "System & Codex"}, {7, "Memory"}, {10, "Updates"}, {9, "Recovery & Backup"}}},
	}
}

var ccCardLabels map[uintptr]bool
var ccOverviewRects = []ccRect{{200, 90, 459, 218}, {471, 90, 730, 218}, {200, 230, 459, 358}, {471, 230, 730, 358}}

func ccSmallLabel(page int, text string, x, y, w, h int) uintptr {
	v := label(page, text, x, y, w, h)
	call(u, "SendMessageW", v, wmSetFont, ccSmallFont, 1)
	return v
}
func ccSidebarLabel(text string, x, y, w, h int, muted bool) uintptr {
	v := ccSmallLabel(-1, text, x, y, w, h)
	ccSidebarLabels[v] = true
	ccMutedLabels[v] = muted
	return v
}
func ccCreateAbout() {
	pageTitle(12, "About NOVA", "Your independent, local digital companion.")
	h := label(12, "NOVA  /  "+productVersion(updateVersion), 200, 102, 530, 34)
	call(u, "SendMessageW", h, wmSetFont, ccTitleFont, 1)
	rows := [][2]string{{"Windows Bridge", updateVersion}, {"Firmware compatibility", "v" + updateFirmware + " (target; not detected)"}, {"Supported hardware", "Any NOVA display (tested: NuttX reference)"}, {"Platform", "Windows x64"}, {"Distribution", "Open source (Apache-2.0)"}, {"Privacy", "Local settings and memory"}, {"Updates", "Optional, signed release packages"}}
	for i, row := range rows {
		y := 160 + i*42
		ccSmallLabel(12, row[0], 200, y, 195, 22)
		v := label(12, row[1], 402, y, 328, 25)
		call(u, "SendMessageW", v, wmSetFont, ccValueFont, 1)
	}
	label(12, "Independent open-source project. Reference device: NuttX + LVGL (nuvi52-nuttx by sjd1976).", 200, 474, 530, 49)
}
func ccCard(i int, key, title string, rows []string) {
	r := ccOverviewRects[i]
	x, y := int(r.Left)+12, int(r.Top)+10
	t := ccSmallLabel(0, title, x, y, 235, 20)
	ccCardLabels[t] = true
	ccMutedLabels[t] = true
	for j, row := range rows {
		yy := y + 25 + j*20
		l := ccSmallLabel(0, row, x, yy, 89, 20)
		ccCardLabels[l] = true
		ccMutedLabels[l] = true
		v := uiControl(0, fmt.Sprintf("%s%d", key, j), "STATIC", "--", wsChild, x+91, yy, 145, 20, 0)
		call(u, "SendMessageW", v, wmSetFont, ccValueFont, 1)
		ccCardLabels[v] = true
	}
}
func ccCardValues(key string, values ...string) {
	for i, v := range values {
		ccSetIfChanged(settingsControls[fmt.Sprintf("%s%d", key, i)], v)
	}
}

func ccCreateOverview() {
	pageTitle(0, "Overview", "Live status, performance and activity.")
	ccCard(0, "ovconnection", "CONNECTION", []string{"Display", "Sensor", "Microphone", "Voice"})
	ccCard(1, "ovhardware", "HARDWARE", []string{"CPU", "GPU", "RAM", "FPS"})
	ccCard(2, "ovusage", "CODEX  /  REMAINING", []string{"5-hour", "Weekly", "Updated"})
	ccCard(3, "ovactivity", "ACTIVITY", []string{"Mood", "Mode", "Game", "Channel"})
	ccSmallLabel(0, "QUICK ACTIONS", 200, 373, 530, 19)
	btn(0, "Refresh", 200, 397, 124, 201)
	btn(0, "Test voice", 334, 397, 124, 202)
	btn(0, "Speak hardware", 468, 397, 128, 206)
	btn(0, "Reconnect", 606, 397, 124, 223)
	btn(0, "Advanced tools  >", 200, 450, 180, 234)
	ccSmallLabel(0, "Diagnostics, logs and test events", 390, 455, 340, 22)
	pageTitle(11, "Advanced tools", "Detailed diagnostics and manual tests. All tools remain local.")
	settingsStatus = uiControl(11, "", "EDIT", "", wsChild|wsTab|0x00800000|0x00200000|0x0800|0x0004|0x0040, 200, 92, 530, 286, 0)
	btn(11, "Refresh diagnostics", 200, 388, 170, 201)
	btn(11, "Open logs", 380, 388, 170, 203)
	btn(11, "Backup now", 560, 388, 170, 224)
	btn(11, "Test Codex event", 200, 428, 170, 204)
	btn(11, "Test autonomous", 380, 428, 170, 217)
	btn(11, "Return to idle", 560, 428, 170, 205)
	btn(11, "Speak Codex", 200, 468, 170, 207)
	btn(11, "<  Back to overview", 380, 468, 180, 235)
}
func ccSetIfChanged(h uintptr, s string) {
	if h != 0 && uiText(h) != s {
		uiSet(h, s)
	}
}
func ccRefreshOverview(force bool) {
	if settingsPage == 11 {
		focus, _, _ := call(u, "GetFocus")
		if force || focus != settingsStatus {
			ccSetIfChanged(settingsStatus, statusText())
		}
	}
	if settingsPage != 0 {
		return
	}
	m := parseOverviewMetrics(get())
	conn := "Not connected"
	if m.live {
		conn = "Live  /  " + m.port
	}
	listenMu.Lock()
	lm := listenMode
	listenMu.Unlock()
	mic := "Off"
	switch lm {
	case "wake":
		mic = "Hey Nova enabled"
	case "once":
		mic = "Listen once"
	default:
		if lm != "off" {
			mic = lm
		}
	}
	voiceMu.Lock()
	vs := "Enabled"
	if !voiceCfg.Enabled {
		vs = "Disabled"
	} else if voiceMuted {
		vs = "Muted"
	}
	voiceMu.Unlock()
	ccCardValues("ovconnection", conn, strings.TrimPrefix(m.sensor, "NOVA Sensor: "), mic, vs)
	fps := "--"
	if n := gameFPS(); m.live && n >= 0 {
		fps = fmt.Sprint(n)
	}
	ccCardValues("ovhardware", strings.ReplaceAll(m.cpu, " C", " °C"), strings.ReplaceAll(m.gpu, " C", " °C"), m.ram, fps)
	a, b, _, last := codexState.read(time.Now())
	stamp := "Never"
	if !last.IsZero() {
		stamp = last.Local().Format("02 Jan 15:04")
	}
	ccCardValues("ovusage", quotaText(a), quotaText(b), stamp)
	_, mood, _ := personality.snapshot(time.Now())
	personality.mu.Lock()
	mode := personality.mode
	personality.mu.Unlock()
	gamingMu.Lock()
	game := gamingInfo
	gamingMu.Unlock()
	if strings.HasPrefix(game, "Idle") {
		game = "None"
	}
	channel := "Stable"
	if cfg, e := loadUpdateConfig(); e == nil && cfg.Channel == "beta" {
		channel = "Beta"
	}
	ccCardValues("ovactivity", mood, mode, game, channel)
}
