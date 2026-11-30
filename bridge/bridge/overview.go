package main

import "strings"

type overviewMetrics struct {
	port, cpu, gpu, ram, sensor string
	live                        bool
}

// Parse only the acknowledged serial status; never show previous values as live.
func parseOverviewMetrics(s string) overviewMetrics {
	m := overviewMetrics{port: "Waiting", cpu: "--", gpu: "--", ram: "--", sensor: "--"}
	parts := strings.Split(s, " | ")
	if len(parts) < 6 || !strings.HasPrefix(parts[0], "LIVE ") {
		return m
	}
	m.live = true
	m.port = strings.TrimPrefix(parts[0], "LIVE ")
	m.cpu = strings.TrimPrefix(parts[1], "CPU ")
	m.gpu = strings.TrimPrefix(parts[2], "GPU ")
	m.ram = strings.TrimPrefix(parts[3], "RAM ")
	if i := strings.Index(m.gpu, " ("); i >= 0 {
		m.gpu = m.gpu[:i]
	}
	m.sensor = parts[5]
	return m
}
