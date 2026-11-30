package main

import (
	"fmt"
	"hash/crc32"
)

type wireCommand struct{ text, ack string }

// V1 firmware accepts 24-byte packets (80-character NSH lines); v0.9.6 firmware
// reports its packet size through "home voice queue" (224 bytes, 512-char lines).
const v1Chunk = 24

func makeCommands(n int, data []byte, chunk ...int) ([]wireCommand, error) {
	if n < 1 || n > 128000 || len(data) != (n+1)/2 {
		return nil, fmt.Errorf("invalid clip size")
	}
	size := v1Chunk
	if len(chunk) > 0 && chunk[0] > v1Chunk && chunk[0] <= 224 {
		size = chunk[0]
	}
	result := []wireCommand{{fmt.Sprintf("home voice begin %d %08x", n, crc32.ChecksumIEEE(data)), "NOVA DYN BEGIN"}}
	for i := 0; i < len(data); i += size {
		end := i + size
		if end > len(data) {
			end = len(data)
		}
		result = append(result, wireCommand{fmt.Sprintf("home voice data %d %x", i, data[i:end]), fmt.Sprintf("NOVA DYN DATA %d", end)})
	}
	return append(result, wireCommand{"home voice commit", "NOVA DYN QUEUED"}), nil
}
