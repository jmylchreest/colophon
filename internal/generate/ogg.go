package generate

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"

	"github.com/pion/opus"
	"github.com/pion/opus/pkg/oggreader"
)

// ReadOggOpus verifies a complete recording and optionally visits the decoded
// mono PCM. The visitor must copy samples it keeps and discard them on failure.
// The returned range trims encoder delay and final padding at 48 kHz.
func ReadOggOpus(b []byte, visit func([]int16)) (preSkip uint16, end uint64, ok bool) {
	if !continuousOgg(b) {
		return 0, 0, false
	}
	in := bytes.NewReader(b)
	r, h, err := oggreader.NewWith(in)
	if err != nil || h.Version != 1 || h.Channels < 1 || h.Channels > 2 || h.ChannelMap != 0 {
		return 0, 0, false
	}
	tags, _, err := r.ParseNextPacket()
	if err != nil || len(tags) < 16 || string(tags[:8]) != "OpusTags" {
		return 0, 0, false
	}
	const rate = 48000
	dec, err := opus.NewDecoderWithOutput(rate, 1)
	if err != nil {
		return 0, 0, false
	}
	buf := make([]int16, rate*120/1000) // Longest legal Opus packet.
	var decoded, pageStart, offset uint64
	for {
		remaining := in.Len()
		packet, page, err := r.ParseNextPacket()
		// Pion queues packets by page. Reading another page or reaching EOF
		// gives us the full duration of the preceding one. RFC 7845 §4.5
		// permits a cropped start even on a single audio page.
		pageDone := in.Len() != remaining || err == io.EOF
		if pageDone && pageStart == 0 && end > decoded {
			offset = end - decoded
		}
		if err == io.EOF {
			if remaining != 0 || end < offset {
				return 0, 0, false
			}
			end -= offset
			return h.PreSkip, end, end > uint64(h.PreSkip) && end >= pageStart && end <= decoded
		}
		if err != nil || len(packet) == 0 || page.GranulePosition > math.MaxInt64 {
			return 0, 0, false
		}
		// Only the final page can trim decoded samples.
		if pageDone && decoded != 0 {
			if end < offset || end-offset != decoded {
				return 0, 0, false
			}
			pageStart = decoded
		}
		n, err := dec.DecodeToInt16(packet, buf)
		if err != nil || n == 0 {
			return 0, 0, false
		}
		decoded += uint64(n)
		end = page.GranulePosition
		if visit != nil {
			visit(buf[:n])
		}
	}
}

// Pion checks page CRCs but tolerates gaps in live streams. A cached reading
// must contain every page of a single logical stream, including continuations.
func continuousOgg(b []byte) bool {
	const (
		continued = 1
		bos       = 2
		eos       = 4
	)
	var serial uint32
	want := byte(bos)
	for seq := uint32(0); len(b) >= 27; seq++ {
		if string(b[:4]) != "OggS" || b[4] != 0 || b[5]&^eos != want {
			return false
		}
		if seq == 0 {
			serial = binary.LittleEndian.Uint32(b[14:])
		}
		if binary.LittleEndian.Uint32(b[14:]) != serial || binary.LittleEndian.Uint32(b[18:]) != seq {
			return false
		}
		size := 27 + int(b[26])
		if size > len(b) || b[26] == 0 {
			return false
		}
		segments := b[27:size]
		for _, n := range segments {
			size += int(n)
		}
		want = 0
		if segments[len(segments)-1] == 255 {
			want = continued
		}
		if b[5]&eos != 0 {
			return size == len(b) && want == 0
		}
		if size > len(b) {
			return false
		}
		b = b[size:]
	}
	return false
}
