package main

import "testing"

func TestParseDeviceSelection(t *testing.T) {
	cases := []struct{ in, port, id string }{
		{"", "", "VID_1209&PID_0002"},
		{"\ufeff  \r\n", "", "VID_1209&PID_0002"},
		{"com7", "COM7", ""},
		{"COM12\r\n", "COM12", ""},
		{"2e8a:000a", "", "VID_2E8A&PID_000A"},
		{"VID_0525&PID_A4A7", "", "VID_0525&PID_A4A7"},
	}
	for _, c := range cases {
		p, id, e := parseDeviceSelection(c.in)
		if e != nil || p != c.port || id != c.id {
			t.Errorf("%q -> %q %q %v", c.in, p, id, e)
		}
	}
	for _, bad := range []string{"COM0", "COM1234", "/dev/ttyACM0", "1209", "VID_1209&PID_0002'; Remove-Item x", "x:y"} {
		if _, _, e := parseDeviceSelection(bad); e == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
