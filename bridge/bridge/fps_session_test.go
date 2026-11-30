package main

import "testing"

func TestStaleFPSSession(t *testing.T) {
	for name, want := range map[string]bool{
		"NOVA-FPS-32044": true, "NOVA-FPS-9212": true, "NOVA-FPS": false, "NOVA-FPS-": false,
		"NOVA-FPS-diag": false, "ARCCompanion100": false, "Steam Event Tracing": false, "nova-fps-1": false,
	} {
		if got := staleFPSSession(name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
}
