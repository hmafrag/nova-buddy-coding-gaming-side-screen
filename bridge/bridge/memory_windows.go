//go:build windows

package main

import (
	"fmt"
	"path/filepath"
	"time"
)

var localMemory *memoryStore

func initMemory() { localMemory = openMemory(filepath.Join(root, "memory-v1.json")) }
func memoryWorker() {
	defer wg.Done()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if e := localMemory.flush(); e != nil {
				mu.Lock()
				if logFile != nil {
					fmt.Fprintln(logFile, time.Now().Format(time.RFC3339), "MEMORY", e)
				}
				mu.Unlock()
			}
		}
	}
}
func refreshMemoryUI() {
	s, on, fav := localMemory.status(time.Now())
	uiSet(settingsControls["memstatus"], s)
	uiCheck(settingsControls["memenabled"], on)
	uiSet(settingsControls["memfavorite"], fav)
}
