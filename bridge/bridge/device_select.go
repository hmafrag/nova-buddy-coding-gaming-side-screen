package main

import (
	"fmt"
	"regexp"
	"strings"
)

// NOVA displays are found by USB ID. The reference firmware enumerates as 1209:0002. Other devices can be selected with
// %LOCALAPPDATA%\NOVA Bridge\device.txt containing either a COM port ("COM7") or a
// USB ID ("2E8A:000A" or "VID_2E8A&PID_000A").
const defaultDeviceID = "VID_1209&PID_0002"

var (
	comOnlyRE = regexp.MustCompile(`(?i)^COM([1-9][0-9]{0,2})$`)
	usbIDRE   = regexp.MustCompile(`(?i)^(?:VID_)?([0-9a-f]{4})(?:&PID_|:)([0-9a-f]{4})$`)
)

// parseDeviceSelection returns a fixed COM port or a PnP InstanceId fragment.
// Empty input selects the reference device.
func parseDeviceSelection(s string) (port, id string, err error) {
	s = strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
	if s == "" {
		return "", defaultDeviceID, nil
	}
	if m := comOnlyRE.FindStringSubmatch(s); m != nil {
		return "COM" + m[1], "", nil
	}
	if m := usbIDRE.FindStringSubmatch(s); m != nil {
		return "", fmt.Sprintf("VID_%s&PID_%s", strings.ToUpper(m[1]), strings.ToUpper(m[2])), nil
	}
	return "", "", fmt.Errorf("device.txt must hold COMn or a USB ID like 1209:0002")
}
