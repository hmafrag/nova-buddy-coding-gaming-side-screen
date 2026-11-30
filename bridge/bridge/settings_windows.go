//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	wsChild           = 0x50000000
	wsTab             = 0x00010000
	wmSetFont         = 0x0030
	wmSettingsDevices = 0x8051
	wmSettingsSaved   = 0x8052
)

var settingsWindow uintptr
var settingsRegistered, settingsSaving bool
var settingsFont uintptr
var settingsPage int
var settingsControls map[string]uintptr
var settingsPages [][]uintptr
var settingsTabs []uintptr
var settingsNotice uintptr
var settingsDeviceRows []deviceRow
var settingsDeviceGeneration uint64
var settingsDevicePending bool
var settingsVoice VoiceConfig
var settingsListen listenConfig
var settingsReact ReactionConfig
var settingsPersonality personalityConfig
var settingsStartup bool
var settingsStartupKnown bool
var settingsStatus uintptr
var settingsGames map[string]string
var settingsGamesError error
var settingsGameKeys []string
var settingsDeviceResult = make(chan deviceResult, 8)

type settingsWriteResult struct{ err, startupErr error }

var settingsSaveResult = make(chan settingsWriteResult, 1)
var settingsApplyDone func() string // nil means explicit import-and-restart

type deviceRow struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	API  string `json:"api"`
}
type deviceResult struct {
	generation uint64
	rows       []deviceRow
	err        error
}

var adv = syscall.NewLazyDLL("advapi32.dll")

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func startupEntry() (string, bool, error) {
	var h uintptr
	r, _, _ := call(adv, "RegOpenKeyExW", 0x80000001, ptr(runKey), 0, 1, uintptr(unsafe.Pointer(&h)))
	if r == 2 {
		return "", false, nil
	}
	if r != 0 {
		return "", false, syscall.Errno(r)
	}
	defer call(adv, "RegCloseKey", h)
	var data [32768]uint16
	size := uint32(len(data) * 2)
	var kind uint32
	r, _, _ = call(adv, "RegQueryValueExW", h, ptr("NOVA Bridge"), 0, uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)))
	if r == 2 {
		return "", false, nil
	}
	if r != 0 {
		return "", false, syscall.Errno(r)
	}
	if kind != 1 && kind != 2 {
		return "", false, fmt.Errorf("unexpected startup value type")
	}
	return syscall.UTF16ToString(data[:size/2]), true, nil
}
func saveStartup(on bool) error {
	if !on {
		_, present, e := startupEntry()
		if e != nil {
			return e
		}
		if !present {
			return nil
		}
		_, e = hidden("reg.exe", "delete", `HKCU\`+runKey, "/v", "NOVA Bridge", "/f")
		return e
	}
	p, e := os.Executable()
	if e != nil {
		return e
	}
	_, e = hidden("reg.exe", "add", `HKCU\`+runKey, "/v", "NOVA Bridge", "/t", "REG_SZ", "/d", `"`+p+`"`, "/f")
	return e
}
func uiText(h uintptr) string {
	n, _, _ := call(u, "GetWindowTextLengthW", h)
	if n > 65536 {
		return ""
	}
	b := make([]uint16, n+1)
	call(u, "GetWindowTextW", h, uintptr(unsafe.Pointer(&b[0])), n+1)
	return syscall.UTF16ToString(b)
}
func uiSet(h uintptr, s string) { call(u, "SetWindowTextW", h, ptr(s)) }
func uiCheck(h uintptr, b bool) {
	if ccButtons[h] {
		ccChecks[h] = b
		ccInvalidate(h)
		return
	}
	var x uintptr
	if b {
		x = 1
	}
	call(u, "SendMessageW", h, 0x00F1, x, 0)
}
func uiChecked(h uintptr) bool {
	if ccButtons[h] {
		return ccChecks[h]
	}
	x, _, _ := call(u, "SendMessageW", h, 0x00F0, 0, 0)
	return x == 1
}
func uiSelect(h uintptr, i int) { call(u, "SendMessageW", h, 0x014e, uintptr(i), 0) }
func uiSelected(h uintptr) int {
	x, _, _ := call(u, "SendMessageW", h, 0x0147, 0, 0)
	return int(int32(x))
}
func uiAdd(h uintptr, s string) { call(u, "SendMessageW", h, 0x0143, 0, ptr(s)) }
func uiControl(page int, key, class, text string, style uintptr, x, y, w, h, id int) uintptr {
	inst, _, _ := call(k, "GetModuleHandleW", 0)
	isCheck := class == "BUTTON" && style&15 == 3 && id == 0
	if class == "BUTTON" {
		style = style&^15 | 11
	}
	v, _, _ := call(u, "CreateWindowExW", 0, ptr(class), ptr(text), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), settingsWindow, uintptr(id), inst, 0)
	if v != 0 {
		if class == "BUTTON" {
			ccButtons[v] = isCheck
		}
		ccUseDark(v, class)
		call(u, "SendMessageW", v, wmSetFont, settingsFont, 1)
		if page >= 0 {
			settingsPages[page] = append(settingsPages[page], v)
		}
		if key != "" {
			settingsControls[key] = v
		}
	}
	return v
}
func label(page int, text string, x, y, w, h int) uintptr {
	return uiControl(page, "", "STATIC", text, wsChild, x, y, w, h, 0)
}
func edit(page int, key, text string, x, y, w, h int) uintptr {
	return uiControl(page, key, "EDIT", text, wsChild|wsTab|0x00800000|0x80, x, y, w, h, 0)
}
func checkbox(page int, key, text string, checked bool, x, y, w int) uintptr {
	v := uiControl(page, key, "BUTTON", text, wsChild|wsTab|3, x, y, w, 25, 0)
	uiCheck(v, checked)
	return v
}
func btn(page int, text string, x, y, w, id int) uintptr {
	return uiControl(page, "", "BUTTON", text, wsChild|wsTab, x, y, w, 30, id)
}
func number(page int, key, title, value string, y int) {
	label(page, title, 200, y, 320, 24)
	edit(page, key, value, 530, y, 115, 25)
}
func combo(page int, key string, x, y, w int) uintptr {
	return uiControl(page, key, "COMBOBOX", "", wsChild|wsTab|0x00200000|3, x, y, w, 250, 0)
}
func pageTitle(page int, title, desc string) {
	h := label(page, title, 200, 16, 530, 31)
	if ccTitleFont != 0 {
		call(u, "SendMessageW", h, wmSetFont, ccTitleFont, 1)
	}
	label(page, desc, 200, 49, 500, 38)
}
func cfgRead(path string, parse func([]byte) error) error {
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		b = []byte("{}")
	} else if e != nil {
		return e
	}
	if len(b) > 65536 {
		return fmt.Errorf("settings too large: %s", path)
	}
	return parse(b)
}
func loadSettingsUI() (string, error) {
	settingsVoice = voiceDefaults()
	settingsListen = listenDefaults()
	settingsReact = defaults()
	if e := cfgRead(voicePath, func(b []byte) error { var e error; settingsVoice, e = parseVoiceConfig(b); return e }); e != nil {
		return "", fmt.Errorf("Voice: %w", e)
	}
	if e := cfgRead(listenPath, func(b []byte) error { var e error; settingsListen, e = parseListenConfig(b); return e }); e != nil {
		return "", fmt.Errorf("Microphone: %w", e)
	}
	if e := cfgRead(reactionConfigPath, func(b []byte) error { var e error; settingsReact, e = parseReactionConfig(b); return e }); e != nil {
		return "", fmt.Errorf("Reactions: %w", e)
	}
	settingsPersonality = personalityDefaults()
	if e := cfgRead(personalityPath, func(b []byte) error { var e error; settingsPersonality, e = parsePersonality(b); return e }); e != nil {
		return "", fmt.Errorf("Personality: %w", e)
	}
	custom := map[string]string{}
	settingsGamesError = cfgRead(filepath.Join(root, "games.json"), func(b []byte) error { var err error; custom, err = parseCustomGames(b); return err })
	if settingsGamesError != nil {
		custom = map[string]string{}
	}
	var rows []string
	for n, v := range custom {
		rows = append(rows, n+" = "+v)
	}
	sort.Strings(rows)
	if _, err := parseGameRows(strings.Join(rows, "\r\n")); err != nil {
		return "", err
	}
	_, present, err := startupEntry()
	settingsStartup = present
	settingsStartupKnown = err == nil
	return strings.Join(rows, "\r\n"), nil
}
func populateDevices(rows []deviceRow) {
	h := settingsControls["device"]
	old := deviceRow{ID: -1, Name: settingsListen.DeviceName, API: settingsListen.DeviceAPI}
	if settingsListen.Device != nil {
		old.ID = *settingsListen.Device
	}
	if i := uiSelected(h); i >= 0 && i < len(settingsDeviceRows) {
		old = settingsDeviceRows[i]
	}
	call(u, "SendMessageW", h, 0x014b, 0, 0)
	settingsDeviceRows = []deviceRow{{ID: -1}}
	uiAdd(h, "Windows default microphone")
	selected := 0
	for _, r := range rows {
		uiAdd(h, fmt.Sprintf("%d  %s  [%s]", r.ID, strings.Join(strings.Fields(r.Name), " "), r.API))
		settingsDeviceRows = append(settingsDeviceRows, r)
		if old.ID >= 0 {
			if old.Name != "" {
				if old.Name == r.Name && old.API == r.API && (selected == 0 || r.ID == old.ID) {
					selected = len(settingsDeviceRows) - 1
				}
			} else if old.ID == r.ID {
				selected = len(settingsDeviceRows) - 1
			}
		}
	}
	if old.ID >= 0 && selected == 0 {
		desc := fmt.Sprintf("%d  (saved device; unavailable)", old.ID)
		if old.Name != "" {
			desc = "Unavailable: " + strings.Join(strings.Fields(old.Name), " ") + " [" + old.API + "]"
		}
		uiAdd(h, desc)
		settingsDeviceRows = append(settingsDeviceRows, old)
		selected = len(settingsDeviceRows) - 1
	}
	uiSelect(h, selected)
}
func refreshDevices() {
	if settingsDevicePending {
		return
	}
	settingsDevicePending = true
	settingsDeviceGeneration++
	g := settingsDeviceGeneration
	h := settingsWindow
	uiSet(settingsControls["deviceinfo"], "Finding input devices...")
	go func() {
		p, _, _, e := listenerFiles()
		var rows []deviceRow
		if e == nil {
			var out string
			out, e = hidden(p, "-c", `import json,sounddevice as s; print(json.dumps([{'id':i,'name':d['name'],'api':s.query_hostapis(d['hostapi'])['name']} for i,d in enumerate(s.query_devices()) if d['max_input_channels']>0], ensure_ascii=True))`)
			if e == nil {
				e = json.Unmarshal([]byte(out), &rows)
			}
		}
		select {
		case settingsDeviceResult <- deviceResult{g, rows, e}:
			call(u, "PostMessageW", h, wmSettingsDevices, 0, 0)
		default:
		}
	}()
}
func statusText() string {
	return strings.ReplaceAll(strings.Join([]string{get(), agentStatus(), codexStatus(), gamingStatus(), voiceStatus(), listenerStatus(), reactionStatus(), personalityStatus(), "Visual suite: " + visualStatus(), recoveryStatus()}, "\n\n"), "\n", "\r\n")
}
func switchSettingsPage(page int) {
	settingsPage = page
	for i, controls := range settingsPages {
		var show uintptr
		if i == page {
			show = 5
		}
		for _, h := range controls {
			call(u, "ShowWindow", h, show)
		}
	}
	for _, h := range settingsTabs {
		ccInvalidate(h)
	}
	if page == 10 {
		ccRefreshUpdate()
	}
	if page == 9 {
		ccRefreshRecovery()
	}
	if page == 0 || page == 11 {
		ccRefreshOverview(true)
	}
	ccInvalidate(settingsWindow)
	if page == 7 {
		refreshMemoryUI()
	}
	if page == 2 && !settingsDevicePending {
		refreshDevices()
	}
}
func showSettings(owner uintptr, page int) {
	if settingsWindow != 0 {
		switchSettingsPage(page)
		call(u, "ShowWindow", settingsWindow, 5)
		call(u, "SetForegroundWindow", settingsWindow)
		return
	}
	rows, e := loadSettingsUI()
	if e != nil {
		msg("Cannot open settings without risking existing values: " + e.Error())
		return
	}
	ccInit()
	inst, _, _ := call(k, "GetModuleHandleW", 0)
	name, _ := syscall.UTF16PtrFromString("NOVAControlCenter")
	if !settingsRegistered {
		cursor, _, _ := call(u, "LoadCursorW", 0, 32512)
		wc := WndClass{Proc: syscall.NewCallback(settingsProc), Instance: inst, Icon: novaIcon(inst, false), Cursor: cursor, Background: ccBrushBG, ClassName: name}
		r, _, e := call(u, "RegisterClassW", uintptr(unsafe.Pointer(&wc)))
		if r == 0 {
			msg(e.Error())
			return
		}
		settingsRegistered = true
	}
	var work ccRect
	call(u, "SystemParametersInfoW", 0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
	ccWide = work.Right-work.Left >= 1050
	width := 780
	if ccWide {
		width = 1040
	}
	x := int(work.Left) + (int(work.Right-work.Left)-width)/2
	if x < 0 {
		x = 0
	}
	y := int(work.Top) + 30
	h, _, e := call(u, "CreateWindowExW", 0, uintptr(unsafe.Pointer(name)), ptr("NOVA  |  Control Center"), 0x02CA0000, uintptr(x), uintptr(y), uintptr(width), 650, owner, 0, inst, 0)
	if h == 0 {
		msg(e.Error())
		return
	}
	settingsWindow = h
	setNovaWindowIcons(h, inst)
	ccDarkTitle(h)
	if settingsFont == 0 {
		settingsFont = ccFont(15, 400)
	}
	if settingsFont == 0 {
		settingsFont, _, _ = call(syscall.NewLazyDLL("gdi32.dll"), "GetStockObject", 17)
	}
	settingsControls = map[string]uintptr{}
	settingsPages = make([][]uintptr, 13)
	settingsTabs = nil
	settingsDeviceRows = nil
	settingsDevicePending = false
	settingsDeviceGeneration++
	brand := label(-1, "NOVA", 16, 9, 170, 30)
	ccSidebarLabels[brand] = true
	call(u, "SendMessageW", brand, wmSetFont, ccTitleFont, 1)
	ccSidebarLabel("CONTROL CENTER", 16, 40, 170, 17, true)
	ccSidebarLabel("v"+productVersion(updateVersion), 16, 58, 170, 18, false)
	for _, group := range ccNavGroups() {
		ccSidebarLabel(group.title, 16, group.y, 168, 18, true)
		for i, item := range group.items {
			v := uiControl(-1, "", "BUTTON", item.name, wsChild|wsTab, 12, group.y+19+i*29, 172, 27, 100+item.page)
			settingsTabs = append(settingsTabs, v)
		}
	}
	about := uiControl(-1, "", "BUTTON", "About NOVA", wsChild|wsTab, 12, 487, 172, 28, 112)
	settingsTabs = append(settingsTabs, about)
	ccSidebarLabel("LOCAL  /  PRIVATE DATA", 16, 522, 170, 18, true)
	ccCreateOverview()
	ccCreateAbout()
	pageTitle(1, "Voice & sound", "Heart stays local. Change volume and automatic speech alerts.")
	checkbox(1, "voiceenabled", "Enable voice", settingsVoice.Enabled, 200, 96, 400)
	number(1, "volume", "Display volume (0-100%)", strconv.Itoa(settingsVoice.Volume), 136)
	label(1, "NOVA language (voice, jokes, replies)", 200, 174, 320, 24)
	v := combo(1, "language", 530, 174, 150)
	uiAdd(v, "English")
	uiAdd(v, "Danish")
	if settingsVoice.Language == "da" {
		uiSelect(v, 1)
	} else {
		uiSelect(v, 0)
	}
	checkbox(1, "speakai", "AI task updates", settingsVoice.SpeakAI, 200, 225, 475)
	checkbox(1, "speakgaming", "Gaming announcements", settingsVoice.SpeakGaming, 200, 260, 475)
	checkbox(1, "speakwarnings", "Temperature and FPS warnings", settingsVoice.SpeakWarnings, 200, 295, 475)
	checkbox(1, "speakwake", "Welcome back after inactivity", settingsVoice.SpeakWake, 200, 330, 475)
	label(1, "Mute/unmute is immediate from the tray. Heart speed remains 0.95.", 200, 385, 510, 45)
	pageTitle(2, "Microphone", "Choose the exact input device. Audio stays on this PC.")
	label(2, "Input device", 200, 96, 500, 22)
	combo(2, "device", 200, 121, 530)
	populateDevices(nil)
	btn(2, "Refresh microphones", 200, 160, 164, 208)
	settingsControls["deviceinfo"] = label(2, "", 200, 200, 530, 45)
	number(2, "confidence", "Recognition confidence (30-100%)", strconv.FormatFloat(settingsListen.Confidence*100, 'f', 0, 64), 258)
	number(2, "conversation", "Conversation timeout (5-120 seconds)", strconv.Itoa(settingsListen.Conversation), 300)
	number(2, "window", "Listen once timeout (3-20 seconds)", strconv.Itoa(settingsListen.Window), 342)
	label(2, "A selected microphone is matched by name and Windows audio API.\r\nIf absent, NOVA will not switch to a different microphone.", 200, 398, 520, 55)
	pageTitle(3, "Display & reactions", "Set thresholds and timing for NOVA's cosmetic responses.")
	checkbox(3, "reactenabled", "Enable automatic reactions", settingsReact.Enabled, 200, 92, 500)
	for i, v := range []struct {
		k, t string
		n    int
	}{{"cpu", "CPU warning (50-120 C)", settingsReact.CPUWarning}, {"gpu", "GPU warning (50-120 C)", settingsReact.GPUWarning}, {"fps", "Low FPS threshold (10-500)", settingsReact.LowFPS}, {"tempsec", "Temperature delay (5-300 s)", settingsReact.TemperatureSeconds}, {"fpssec", "Low FPS delay (5-300 s)", settingsReact.LowFPSSeconds}, {"idle", "Sleep after inactivity (1-120 min)", settingsReact.IdleMinutes}, {"cooldown", "Warning cooldown (30-3600 s)", settingsReact.WarningCooldownSeconds}} {
		number(3, v.k, v.t, strconv.Itoa(v.n), 130+i*48)
	}
	pageTitle(4, "Gaming", "Built-in games remain supported. Add your own games below.")
	settingsGames, _ = parseGameRows(rows)
	if settingsGames == nil {
		settingsGames = map[string]string{}
	}
	label(4, "Custom games", 200, 92, 525, 25)
	uiControl(4, "gamelist", "LISTBOX", "", wsChild|wsTab|0x00800000|0x00200000|1|0x100, 200, 122, 530, 205, 213)
	refreshGameList()
	label(4, "Executable name", 200, 343, 240, 22)
	label(4, "Game display name", 455, 343, 265, 22)
	edit(4, "gameexe", "", 200, 367, 245, 26)
	edit(4, "gamename", "", 455, 367, 275, 26)
	btn(4, "Add / update game", 200, 408, 160, 214)
	btn(4, "Remove selected", 370, 408, 145, 215)
	if settingsGamesError != nil {
		label(4, "Custom game file is unreadable. Other settings can still be saved. The original list is kept unless you explicitly replace it.", 200, 448, 530, 48)
		checkbox(4, "replacegames", "Replace unreadable game list (backup first)", false, 200, 498, 530)
	} else {
		label(4, "Example: hl.exe / Counter-Strike 1.6. Removing a custom entry does not remove a built-in game.", 200, 456, 530, 55)
	}
	pageTitle(5, "System & Codex", "Configure startup and the optional Codex executable location.")
	startup := checkbox(5, "startup", "Start NOVA Bridge with Windows", settingsStartup, 200, 96, 500)
	if !settingsStartupKnown {
		call(u, "EnableWindow", startup, 0)
	}
	label(5, "Codex executable (leave blank for automatic discovery)", 200, 150, 530, 24)
	b, _ := os.ReadFile(filepath.Join(root, "codex-path.txt"))
	edit(5, "codex", strings.Trim(strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff")), `"`), 200, 179, 530, 26)
	btn(5, "Browse...", 200, 215, 100, 209)
	btn(5, "Refresh Codex now", 310, 215, 158, 210)
	label(5, "Preview preserves existing startup. To select this build explicitly, use Recovery & backup.\r\nMicrophone remains off after restart.", 200, 270, 525, 85)
	pageTitle(6, "Personality", "Adjust Nova's speaking style. All five defaults are 100%.")
	for i, v := range []struct {
		k, t string
		n    int
	}{{"ptalk", "Talkativeness (0-100)", settingsPersonality.Talk}, {"phumor", "Extra humor (0-100)", settingsPersonality.Humor}, {"psarcasm", "Extra sarcasm (0-100)", settingsPersonality.Sarcasm}, {"penergy", "Energy (0-100)", settingsPersonality.Energy}, {"pinitiative", "Spontaneous comments (0-100)", settingsPersonality.Initiative}} {
		number(6, v.k, v.t, strconv.Itoa(v.n), 100+i*45)
	}
	label(6, "Mood is simulated from conversations and activity. See Overview for current mood. Existing warnings and factual readings stay unchanged.", 200, 345, 530, 65)
	label(6, "Spontaneous comments active: 0 = off, 100 = at most one per 90 sec. Talkativeness also affects timing. Pauses for conversations, sleep, warnings and mute.", 200, 415, 530, 65)
	btn(6, "Maximum personality", 200, 486, 175, 216)
	pageTitle(7, "Personal memory", "Local statistics and preferences. No microphone transcripts are stored here.")
	checkbox(7, "memenabled", "Enable local memory", true, 200, 95, 400)
	label(7, "Favorite game (optional)", 200, 132, 250, 24)
	edit(7, "memfavorite", "", 440, 132, 280, 24)
	uiControl(7, "memstatus", "EDIT", "", wsChild|wsTab|0x00800000|0x00200000|0x0800|0x0004|0x0040, 200, 175, 530, 265, 0)
	btn(7, "Apply memory", 200, 456, 150, 218)
	btn(7, "Refresh memory", 360, 456, 150, 219)
	btn(7, "Clear memory", 520, 456, 150, 220)
	label(7, "Apply memory saves immediately. Clear erases this store and turns memory off. Other settings and logs are unchanged.", 200, 490, 530, 48)
	createVisualPage()
	ccRecoveryPage()
	ccUpdatesPage()
	settingsNotice = label(-1, "Apply activates changes. Close discards unapplied edits.", 16, 548, 720, 22)
	ccSmallLabel(-1, "Changes are saved locally on this PC.", 16, 580, 445, 20)
	settingsControls["save"] = btn(-1, "Apply", 470, 575, 150, 211)
	btn(-1, "Close", 630, 575, 100, 212)
	switchSettingsPage(page)
	if settingsGamesError != nil {
		uiSet(settingsNotice, "Custom game list unreadable. See Gaming; other settings can still be saved.")
	}
	call(u, "ShowWindow", h, 5)
	call(u, "SetTimer", h, 501, 150, 0)
	call(u, "SetForegroundWindow", h)
}
func refreshGameList() {
	h := settingsControls["gamelist"]
	call(u, "SendMessageW", h, 0x0184, 0, 0)
	settingsGameKeys = nil
	for n := range settingsGames {
		settingsGameKeys = append(settingsGameKeys, n)
	}
	sort.Strings(settingsGameKeys)
	for _, n := range settingsGameKeys {
		call(u, "SendMessageW", h, 0x0180, 0, ptr(n+"   —   "+settingsGames[n]))
	}
}
func selectedGame() string {
	r, _, _ := call(u, "SendMessageW", settingsControls["gamelist"], 0x0188, 0, 0)
	i := int(int32(r))
	if i >= 0 && i < len(settingsGameKeys) {
		return settingsGameKeys[i]
	}
	return ""
}
func clearGameFields() {
	uiSet(settingsControls["gameexe"], "")
	uiSet(settingsControls["gamename"], "")
}
func uiError(e error) { uiSet(settingsNotice, e.Error()) }
func saveSettingsUI() {
	if settingsSaving {
		return
	}
	get := func(key string) string { return strings.TrimSpace(uiText(settingsControls[key])) }
	check := func(key string) bool { return uiChecked(settingsControls[key]) }
	num := func(key string) (int, error) {
		v, e := strconv.Atoi(get(key))
		if e != nil {
			return 0, fmt.Errorf("Enter a whole number for %s", key)
		}
		return v, nil
	}
	v := settingsVoice
	v.Enabled = check("voiceenabled")
	v.SpeakAI = check("speakai")
	v.SpeakGaming = check("speakgaming")
	v.SpeakWarnings = check("speakwarnings")
	v.SpeakWake = check("speakwake")
	if uiSelected(settingsControls["language"]) == 1 {
		v.Language = "da"
	} else {
		v.Language = "en"
	}
	var e error
	v.Volume, e = num("volume")
	if e != nil {
		uiError(e)
		return
	}
	if _, e = parseVoiceConfig(encodeSettings(v)); e != nil {
		switchSettingsPage(1)
		uiError(e)
		return
	}
	l := settingsListen
	idx := uiSelected(settingsControls["device"])
	if idx < 0 || idx >= len(settingsDeviceRows) {
		uiError(fmt.Errorf("Select a microphone"))
		return
	}
	d := settingsDeviceRows[idx]
	if d.ID < 0 {
		l.Device = nil
		l.DeviceName = ""
		l.DeviceAPI = ""
	} else {
		id := d.ID
		l.Device = &id
		l.DeviceName = d.Name
		l.DeviceAPI = d.API
	}
	cf, e := num("confidence")
	if e != nil {
		uiError(e)
		return
	}
	l.Confidence = float64(cf) / 100
	l.Conversation, e = num("conversation")
	if e != nil {
		uiError(e)
		return
	}
	l.Window, e = num("window")
	if e != nil {
		uiError(e)
		return
	}
	if _, e = parseListenConfig(encodeSettings(l)); e != nil {
		switchSettingsPage(2)
		uiError(e)
		return
	}
	r := settingsReact
	r.Enabled = check("reactenabled")
	for _, x := range []struct {
		k string
		p *int
	}{{"cpu", &r.CPUWarning}, {"gpu", &r.GPUWarning}, {"fps", &r.LowFPS}, {"tempsec", &r.TemperatureSeconds}, {"fpssec", &r.LowFPSSeconds}, {"idle", &r.IdleMinutes}, {"cooldown", &r.WarningCooldownSeconds}} {
		*x.p, e = num(x.k)
		if e != nil {
			uiError(e)
			return
		}
	}
	if _, e = parseReactionConfig(encodeSettings(r)); e != nil {
		switchSettingsPage(3)
		uiError(e)
		return
	}
	g := settingsGames
	if (get("gameexe") != "" || get("gamename") != "") && settingsGames[strings.ToLower(get("gameexe"))] != get("gamename") {
		uiError(fmt.Errorf("Click Add / update game or clear the game fields before saving"))
		switchSettingsPage(4)
		return
	}
	c := get("codex")
	if c != "" && !validCodexPath(c) {
		switchSettingsPage(5)
		uiError(fmt.Errorf("Select an existing absolute path to codex.exe, or leave blank"))
		return
	}
	pc := settingsPersonality
	for _, x := range []struct {
		k string
		p *int
	}{{"ptalk", &pc.Talk}, {"phumor", &pc.Humor}, {"psarcasm", &pc.Sarcasm}, {"penergy", &pc.Energy}, {"pinitiative", &pc.Initiative}} {
		*x.p, e = num(x.k)
		if e != nil {
			switchSettingsPage(6)
			uiError(e)
			return
		}
	}
	if _, e = parsePersonality(encodeSettings(pc)); e != nil {
		switchSettingsPage(6)
		uiError(e)
		return
	}
	vc, ve := readVisualPage()
	if ve != nil {
		switchSettingsPage(8)
		uiError(ve)
		return
	}
	files := map[string][]byte{"personality.json": encodeSettings(pc), "voice.json": encodeSettings(v), "microphone.json": encodeSettings(l), "reactions.json": encodeSettings(r), "codex-path.txt": nil}
	if visualLoadErr == nil || check("visreplace") {
		files["visuals.json"] = encodeSettings(vc)
	}
	if c != "" {
		files["codex-path.txt"] = []byte(c + "\n")
	}
	replaceGames := false
	if settingsGamesError != nil {
		replaceGames = check("replacegames")
	}
	if includeGamesFile(settingsGamesError, replaceGames) {
		files["games.json"] = encodeSettings(g)
	} else if len(g) != 0 {
		switchSettingsPage(4)
		uiError(fmt.Errorf("To save new games, select Replace unreadable game list; otherwise remove new entries."))
		return
	}
	// Compare against the last committed settings, not pointer identity.
	micChanged := !sameListenConfig(settingsListen, l)
	_, visualWritten := files["visuals.json"]
	_, gamesWritten := files["games.json"]
	oldCodex, _ := os.ReadFile(filepath.Join(root, "codex-path.txt"))
	codexChanged := strings.TrimSpace(strings.TrimPrefix(string(oldCodex), "\ufeff")) != c
	on := check("startup")
	update := settingsStartupKnown && on != settingsStartup
	h := settingsWindow
	settingsSaving = true
	call(u, "EnableWindow", settingsControls["save"], 0)
	call(u, "EnableWindow", h, 0)
	uiSet(settingsNotice, "Applying settings without restarting NOVA...")
	settingsApplyDone = func() string {
		applyVoiceConfig(v)
		applyPersonalityConfig(pc)
		appliedReactions.Store(&r)
		if visualWritten {
			applyVisualConfig(vc)
			if ctl := settingsControls["visreplace"]; ctl != 0 {
				uiCheck(ctl, false)
				call(u, "EnableWindow", ctl, 0)
			}
		}
		if gamesWritten {
			settingsGamesError = nil
			if ctl := settingsControls["replacegames"]; ctl != 0 {
				uiCheck(ctl, false)
				call(u, "EnableWindow", ctl, 0)
			}
		}
		settingsVoice, settingsListen, settingsReact, settingsPersonality = v, l, r, pc
		if codexChanged {
			select {
			case codexRefresh <- struct{}{}:
			default:
			}
		}
		if micChanged && applyListenerConfig() {
			return "Applied. Selected microphone is reconnecting; NOVA stays open."
		}
		return "Settings applied. NOVA stays running."
	}
	go func() {
		backup := filepath.Join(root, "settings-backup", time.Now().Format("20060102-150405.000000000"))
		recoveryMu.Lock()
		e := saveSettingsFiles(root, backup, files)
		recoveryMu.Unlock()
		var startupErr error
		if e == nil && update {
			startupErr = saveStartup(on)
		}
		settingsSaveResult <- settingsWriteResult{e, startupErr}
		call(u, "PostMessageW", h, wmSettingsSaved, 0, 0)
	}()
}

// Standard native file picker for the optional Codex path.
type openFileName struct {
	size                      uint32
	owner, instance           uintptr
	filter, custom            *uint16
	maxCustom, index          uint32
	file                      *uint16
	maxFile                   uint32
	fileTitle                 *uint16
	maxFileTitle              uint32
	initialDir, title         *uint16
	flags                     uint32
	fileOffset, fileExtension uint16
	defExt                    *uint16
	custData, hook            uintptr
	template                  *uint16
	reserved                  uintptr
	reserved2, flagsEx        uint32
}

func browseCodex() {
	b := make([]uint16, 4096)
	filter := []uint16{'c', 'o', 'd', 'e', 'x', '.', 'e', 'x', 'e', 0, 'c', 'o', 'd', 'e', 'x', '.', 'e', 'x', 'e', 0, 0}
	o := openFileName{owner: settingsWindow, filter: &filter[0], file: &b[0], maxFile: uint32(len(b)), flags: 0x1000 | 0x800 | 0x8}
	o.size = uint32(unsafe.Sizeof(o))
	r, _, _ := call(syscall.NewLazyDLL("comdlg32.dll"), "GetOpenFileNameW", uintptr(unsafe.Pointer(&o)))
	if r != 0 {
		uiSet(settingsControls["codex"], syscall.UTF16ToString(b))
	}
}
func settingsProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x0202:
		x, y := int32(int16(l&0xffff)), int32(int16((l>>16)&0xffff))
		if ccWide && x >= 767 && x < 998 && y >= 66 && y < 220 {
			mirrorPopupShow(h)
			return 0
		}
	case 0x000F:
		ccPaintWindow(h)
		return 0
	case 0x002B:
		if ccDrawButton(l) {
			return 1
		}
	case 0x0133, 0x0134, 0x0138:
		if m == 0x0138 && ccSidebarLabels[l] {
			fg := ccInk
			if ccMutedLabels[l] {
				fg = ccMuted
			}
			call(ccGDI, "SetTextColor", w, fg)
			call(ccGDI, "SetBkColor", w, ccSidebar)
			return ccBrushSidebar
		}
		if m == 0x0138 && ccCardLabels[l] {
			fg := ccInk
			if ccMutedLabels[l] {
				fg = ccMuted
			}
			call(ccGDI, "SetTextColor", w, fg)
			call(ccGDI, "SetBkColor", w, ccSurface)
			return ccBrushSurface
		}
		if m == 0x0138 && (l == settingsStatus || l == settingsControls["memstatus"] || l == settingsControls["recstatus"]) {
			return ccColor(w, 0x0133)
		}
		if m == 0x0134 && l != settingsControls["gamelist"] {
			break
		}
		if v := ccColor(w, m); v != 0 {
			return v
		}
	case 0x0113:
		if w == 501 {
			visible, _, _ := call(u, "IsWindowVisible", h)
			minimized, _, _ := call(u, "IsIconic", h)
			mirrorWanted.Store(ccWide && visible != 0 && minimized == 0)
			ccRefreshPreview(h)
			if settingsPage == 10 {
				ccRefreshUpdate()
			}
			if time.Since(ccStatusAt) >= 2*time.Second {
				ccStatusAt = time.Now()
				ccRefreshOverview(false)
			}
			return 0
		}
	case 0x0010:
		if !settingsSaving {
			call(u, "DestroyWindow", h)
		}
		return 0
	case 0x0002:
		mirrorWanted.Store(false)
		if mirrorPopup != 0 {
			call(u, "DestroyWindow", mirrorPopup)
		}
		call(u, "KillTimer", h, 501)
		ccButtons = nil
		ccChecks = nil
		settingsWindow = 0
		settingsDeviceGeneration++
		settingsDevicePending = false
		return 0
	case wmUpdateReady:
		ccUpdateFinished(h)
		return 0
	case wmSettingsDevices:
		for {
			select {
			case v := <-settingsDeviceResult:
				if v.generation == settingsDeviceGeneration {
					settingsDevicePending = false
					if v.err != nil {
						uiSet(settingsControls["deviceinfo"], "Cannot list microphones: "+v.err.Error())
					} else {
						populateDevices(v.rows)
						uiSet(settingsControls["deviceinfo"], fmt.Sprintf("%d input devices found. Select your microphone above.", len(v.rows)))
					}
				}
			default:
				return 0
			}
		}
	case wmSettingsSaved:
		select {
		case result := <-settingsSaveResult:
			done := settingsApplyDone
			settingsApplyDone = nil
			settingsSaving = false
			call(u, "EnableWindow", h, 1)
			call(u, "EnableWindow", settingsControls["save"], 1)
			if result.err != nil {
				uiError(result.err)
			} else if done != nil {
				notice := done()
				if result.startupErr != nil {
					notice = "Settings applied; startup update failed: " + result.startupErr.Error()
				} else if settingsStartupKnown {
					settingsStartup = uiChecked(settingsControls["startup"])
				}
				uiSet(settingsNotice, notice+"  |  Applied "+time.Now().Format("15:04"))
				ccRefreshOverview(true)
				ccRefreshPreview(h)
			} else {
				restartBridge = true
				call(u, "DestroyWindow", h)
				call(u, "DestroyWindow", hwnd)
			}
		default:
		}
		return 0
	case 0x0111:
		if settingsSaving {
			return 0
		}
		if w&0xffff == 213 && (w>>16&0xffff) == 1 {
			if n := selectedGame(); n != "" {
				uiSet(settingsControls["gameexe"], n)
				uiSet(settingsControls["gamename"], settingsGames[n])
			}
			return 0
		}
		if w>>16&0xffff != 0 {
			return 0
		}
		id := int(w & 0xffff)
		if ccButtons[l] {
			ccChecks[l] = !ccChecks[l]
			ccInvalidate(l)
			return 0
		}
		if (id >= 100 && id < 111) || id == 112 {
			switchSettingsPage(id - 100)
			return 0
		}
		if settingsSaving {
			return 0
		}
		switch id {
		case 230:
			if _, e := ccUpdateSave(); e != nil {
				uiError(e)
			} else {
				uiSet(settingsNotice, "Update source saved.")
			}
		case 231:
			ccUpdateCheck()
		case 232:
			ccUpdateInstall(false)
		case 233:
			ccUpdateInstall(true)
		case 225:
			ccRefreshRecovery()
		case 226:
			ccOpenSnapshots()
		case 227:
			ccExport()
		case 228:
			ccImport()
		case 229:
			if r, _, _ := call(u, "MessageBoxW", h, ptr("Start this version automatically at Windows sign-in?"), ptr("NOVA startup"), 0x24); r == 6 {
				if e := saveStartup(true); e != nil {
					uiError(e)
				} else {
					settingsStartup = true
					settingsStartupKnown = true
					uiCheck(settingsControls["startup"], true)
					uiSet(settingsNotice, "This Control Center build will start with Windows.")
				}
			}
		case 223:
			recoveryReconnect.Store(true)
			uiSet(settingsNotice, "Display reconnect requested; waits for current serial operation.")
		case 224:
			select {
			case recoverySnapshotRequest <- struct{}{}:
			default:
			}
			uiSet(settingsNotice, "Snapshot requested. Refresh status for result.")
		case 221:
			i := uiSelected(settingsControls["vispreset"])
			if i >= 0 && i < 4 {
				fillVisualPage(visualPreset(i))
				uiSet(settingsNotice, "Preset selected. Apply to activate.")
			}
		case 222:
			i := uiSelected(settingsControls["visevent"])
			if i >= 0 && i < len(visualEffects) {
				requestVisualEffect(i + 1)
				uiSet(settingsNotice, "Effect requested on display; waits for idle voice queue.")
			}
		case 218:
			if e := localMemory.configure(uiChecked(settingsControls["memenabled"]), uiText(settingsControls["memfavorite"])); e != nil {
				uiError(e)
			} else {
				refreshMemoryUI()
				uiSet(settingsNotice, "Memory settings saved.")
			}
		case 219:
			refreshMemoryUI()
		case 220:
			if result, _, _ := call(u, "MessageBoxW", h, ptr("Delete local memory statistics and favorite game? This will turn memory off."), ptr("Clear NOVA memory"), 0x24); result == 6 {
				if e := recoveryClearMemory(); e != nil {
					uiError(e)
				} else {
					refreshMemoryUI()
					uiSet(settingsNotice, "Local memory cleared and disabled.")
				}
			}
		case 217:
			requestAutoTest()
			uiSet(settingsNotice, "Autonomous test requested. Refresh status after next sample.")
		case 216:
			for _, key := range []string{"ptalk", "phumor", "psarcasm", "penergy", "pinitiative"} {
				uiSet(settingsControls[key], "100")
			}
		case 234:
			switchSettingsPage(11)
		case 235:
			switchSettingsPage(0)
		case 201:
			ccRefreshOverview(true)
		case 202:
			if e := submitVoice(voiceTest(currentVoiceConfig())); e != nil {
				uiError(e)
			} else {
				uiSet(settingsNotice, "Voice test queued.")
			}
		case 203:
			_ = exec.Command("explorer.exe", root).Start()
		case 204:
			_ = enqueue("codex", "success")
			uiSet(settingsNotice, "Codex test event queued.")
		case 205:
			_ = enqueue("local", "idle")
		case 206:
			if e := submitNovaText(readHardwareVoice()); e != nil {
				uiError(e)
			}
		case 207:
			a, b, _, _ := codexState.read(time.Now())
			if e := submitNovaText(codexSpeechLang(a, b, currentVoiceConfig().Language)); e != nil {
				uiError(e)
			}
		case 208:
			refreshDevices()
		case 209:
			browseCodex()
		case 210:
			select {
			case codexRefresh <- struct{}{}:
			default:
			}
			uiSet(settingsNotice, "Codex refresh requested.")
		case 211:
			saveSettingsUI()
		case 212:
			call(u, "DestroyWindow", h)
		case 214:
			n := strings.TrimSpace(uiText(settingsControls["gameexe"]))
			v := strings.TrimSpace(uiText(settingsControls["gamename"]))
			if n == "" || v == "" {
				uiError(fmt.Errorf("Enter executable and game name"))
				return 0
			}
			m, e := parseGameRows(n + " = " + v)
			if e != nil {
				uiError(e)
				return 0
			}
			for a, b := range m {
				settingsGames[a] = b
			}
			refreshGameList()
			clearGameFields()
			uiSet(settingsNotice, "Game added. Apply to activate.")
		case 215:
			if n := selectedGame(); n != "" {
				delete(settingsGames, n)
				refreshGameList()
				clearGameFields()
				uiSet(settingsNotice, "Custom game removed. Apply to activate.")
			}

		}
		return 0
	}
	r, _, _ := call(u, "DefWindowProcW", h, uintptr(m), w, l)
	return r
}
