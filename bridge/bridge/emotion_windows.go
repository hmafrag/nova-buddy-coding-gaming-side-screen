//go:build windows

package main

import "sync"

var emotionMu sync.Mutex
var emotionInfo = "Not connected"

func setEmotionInfo(s string) { emotionMu.Lock(); defer emotionMu.Unlock(); emotionInfo = s }
func getEmotionInfo() string  { emotionMu.Lock(); defer emotionMu.Unlock(); return emotionInfo }

// nativeRequests is unbuffered; inspect the actual voice worker instead.
func moodSyncSpeechIdle() bool {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	return !voiceBusy && len(voiceJobs) == 0 && len(autoJobs) == 0
}
