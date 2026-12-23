package main

import (
	"encoding/binary"
	"fmt"
	"os"
)

type Wav struct {
	Rate   int
	Samples []int16
}

func parseWav(path string) (*Wav, error) {
	b, err := os.ReadFile(path)
	if err != nil { return nil, err }
	if string(b[0:4]) != "RIFF" { return nil, fmt.Errorf("not RIFF") }
	off := 12
	var rate int
	var bits int
	for off+8 <= len(b) {
		ckID := string(b[off:off+4])
		sz := binary.LittleEndian.Uint32(b[off+4:off+8])
		body := b[off+8:off+8+int(sz)]
		switch ckID {
		case "fmt ":
			if len(body) < 16 { return nil, fmt.Errorf("fmt too short") }
			rate = int(binary.LittleEndian.Uint32(body[4:8]))
			bits = int(binary.LittleEndian.Uint16(body[14:16]))
		case "data":
			if bits != 16 { return nil, fmt.Errorf("unsupported fmt bits=%d", bits) }
			n := len(body) / 2
			s := make([]int16, n)
			for i := 0; i < n; i++ {
				s[i] = int16(binary.LittleEndian.Uint16(body[i*2:]))
			}
			return &Wav{Rate: rate, Samples: s}, nil
		}
		off += 8 + int(sz)
		if sz%2 == 1 { off++ }
	}
	return nil, fmt.Errorf("no data chunk")
}
