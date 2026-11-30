package main

import "testing"

func TestPremiumMicDisplay(t *testing.T) {
	for _, c := range []struct{ in, out string }{{"", "Not selected"}, {"Galaxy Buds4 Pro", "Galaxy Buds4 Pro"}, {`Headset (@System32\drivers\bthhfenum.sys,#2;%1 Hands-Free AG Audio)`, "Headset"}, {`@System32\drivers\name.sys`, "Selected microphone"}, {"Headset\r\n  USB", "Headset USB"}} {
		if got := displayMicName(c.in); got != c.out {
			t.Errorf("%q: %q != %q", c.in, got, c.out)
		}
	}
}
func TestPremiumProductVersion(t *testing.T) {
	if productVersion("0.7.3-beta.1") != "0.7.3 Beta" || productVersion("1.0.0") != "1.0.0" {
		t.Fatal("wrong version display")
	}
}
