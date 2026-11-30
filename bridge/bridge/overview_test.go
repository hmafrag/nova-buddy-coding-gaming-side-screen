package main

import "testing"

func TestOverviewMetricsLive(t *testing.T) {
	m := parseOverviewMetrics("LIVE COM15 | CPU 8% / 30 C | GPU 1% / 52 C (NOVA Sensor) | RAM 44% | extended metrics | NOVA Sensor: local")
	if !m.live || m.port != "COM15" || m.cpu != "8% / 30 C" || m.gpu != "1% / 52 C" || m.ram != "44%" || m.sensor != "NOVA Sensor: local" {
		t.Fatal(m)
	}
}
func TestOverviewMetricsDisconnected(t *testing.T) {
	for _, s := range []string{"Waiting for display", "LIVE COM15", "COM15: error"} {
		m := parseOverviewMetrics(s)
		if m.live || m.cpu != "--" || m.gpu != "--" || m.ram != "--" {
			t.Fatal(m)
		}
	}
}
