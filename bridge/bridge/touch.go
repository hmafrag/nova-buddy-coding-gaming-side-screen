package main

import (
	"strconv"
	"strings"
)

// touchStop (v0.9.8): the user tapped NOVA while she spoke; the display already
// stopped the audio, the Bridge drops the rest of that message.
const touchStop = 5

// Only the fixed, newline-terminated response line is accepted. No arbitrary commands.
func touchEvent(raw string) (int, bool) {
	for _, line := range strings.Split(raw, "\n")[:len(strings.Split(raw, "\n"))-1] {
		line = strings.TrimSuffix(line, "\r")
		const prefix = "NOVA TOUCH EVENT "
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		v := strings.TrimPrefix(line, prefix)
		if len(v) != 1 {
			return 0, false
		}
		n, e := strconv.Atoi(v)
		return n, e == nil && n >= 0 && n <= touchStop
	}
	return 0, false
}
