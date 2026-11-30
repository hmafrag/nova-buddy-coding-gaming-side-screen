//go:build windows

package main

import (
	"fmt"
	"strconv"
	"strings"
)

func visCombo(key, title string, values []string, y int) {
	label(8, title, 200, y, 300, 22)
	h := combo(8, key, 505, y, 225)
	for _, v := range values {
		uiAdd(h, v)
	}
	uiSelect(h, 0)
}
func createVisualPage() {
	pageTitle(8, "Visual Experience", "Themes, animation intensity and on-device effects. Apply to activate.")
	visCombo("vistheme", "Theme", visualThemes, 90)
	visCombo("visnight", "Night mode", visualNight, 122)
	visCombo("visblink", "Blink style", visualBlink, 154)
	number(8, "vismotion", "Motion (0-100)", "100", 186)
	number(8, "vislight", "Visual brightness (20-100)", "100", 216)
	number(8, "visidle", "Idle movement (0-100)", "100", 246)
	number(8, "visspeech", "Mouth animation (0-100)", "100", 276)
	number(8, "viseffects", "Ambient effects (0-100)", "100", 306)
	checkbox(8, "vistouch", "Touch visuals", true, 200, 336, 180)
	checkbox(8, "visoverlay", "Overlays", true, 390, 336, 160)
	checkbox(8, "vismusic", "Music detection", true, 555, 336, 175)
	checkbox(8, "visachieve", "Achievements", true, 200, 365, 180)
	checkbox(8, "visholidays", "Holiday effects", true, 390, 365, 160)
	checkbox(8, "visbacklight", "Dim backlight at night", false, 555, 365, 180)
	h := combo(8, "vispreset", 200, 399, 305)
	for _, v := range []string{"Minimal", "Balanced", "Lively", "Maximum visuals"} {
		uiAdd(h, v)
	}
	uiSelect(h, 3)
	btn(8, "Load preset", 515, 398, 140, 221)
	h = combo(8, "visevent", 200, 438, 305)
	for _, v := range visualEffects {
		uiAdd(h, v)
	}
	uiSelect(h, 4)
	btn(8, "Test effect", 515, 437, 140, 222)
	label(8, "Birthday (optional MM-DD)", 200, 475, 315, 24)
	edit(8, "visbirthday", "", 530, 475, 115, 25)
	if visualLoadErr != nil {
		checkbox(8, "visreplace", "Replace unreadable visual settings (backed up)", false, 200, 508, 530)
	} else {
		label(8, "Effects respect speech. Night backlight is optional.", 200, 510, 530, 28)
	}
	fillVisualPage(currentVisualConfig())
}
func fillVisualPage(c visualConfig) {
	for k, v := range map[string]int{"vistheme": c.Theme, "visnight": c.Night, "visblink": c.Blink} {
		uiSelect(settingsControls[k], v)
	}
	for k, v := range map[string]int{"vismotion": c.Motion, "vislight": c.Light, "visidle": c.Idle, "visspeech": c.Speech, "viseffects": c.Effects} {
		uiSet(settingsControls[k], strconv.Itoa(v))
	}
	for k, v := range map[string]bool{"vistouch": c.Touch, "visoverlay": c.Overlay, "vismusic": c.Music, "visachieve": c.Achievements, "visholidays": c.Holidays, "visbacklight": c.Backlight} {
		uiCheck(settingsControls[k], v)
	}
	uiSet(settingsControls["visbirthday"], c.Birthday)
}
func readVisualPage() (visualConfig, error) {
	c := visualDefaults()
	c.Theme = uiSelected(settingsControls["vistheme"])
	c.Night = uiSelected(settingsControls["visnight"])
	c.Blink = uiSelected(settingsControls["visblink"])
	for k, p := range map[string]*int{"vismotion": &c.Motion, "vislight": &c.Light, "visidle": &c.Idle, "visspeech": &c.Speech, "viseffects": &c.Effects} {
		v, e := strconv.Atoi(uiText(settingsControls[k]))
		if e != nil {
			return c, fmt.Errorf("Enter a whole number for %s", k)
		}
		*p = v
	}
	c.Touch = uiChecked(settingsControls["vistouch"])
	c.Overlay = uiChecked(settingsControls["visoverlay"])
	c.Music = uiChecked(settingsControls["vismusic"])
	c.Achievements = uiChecked(settingsControls["visachieve"])
	c.Holidays = uiChecked(settingsControls["visholidays"])
	c.Backlight = uiChecked(settingsControls["visbacklight"])
	c.Birthday = strings.TrimSpace(uiText(settingsControls["visbirthday"]))
	return c, c.validate()
}
