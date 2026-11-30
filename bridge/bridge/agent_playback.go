package main

import (
	"context"
	"time"
)

// The device has one dynamic audio slot. Prepare the next clip while the
// previous one plays, but don't upload it until the slot should be free.
func playAgentChunks(ctx context.Context, chunks []string, prepare func(string) (audioClip, error), send func(audioClip) error, now func() time.Time, wait func(time.Duration) error) error {
	if len(chunks) == 0 {
		return nil
	}
	clip, err := prepare(chunks[0])
	if err != nil {
		return err
	}
	for i := range chunks {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = send(clip); err != nil {
			return err
		}
		end := now().Add(time.Duration(clip.samples)*time.Second/16000 + 350*time.Millisecond)
		var next audioClip
		var prepErr error
		if i+1 < len(chunks) {
			next, prepErr = prepare(chunks[i+1])
		}
		if d := end.Sub(now()); d > 0 {
			if err = wait(d); err != nil {
				return err
			}
		}
		if prepErr != nil {
			return prepErr
		}
		clip = next
	}
	return nil
}
