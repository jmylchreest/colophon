package main

import "encoding/binary"

// muxOggOpus wraps Opus packets in an Ogg stream: a BOS page carrying OpusHead, a page
// carrying OpusTags, then audio pages (per-page packet batch). See RFC 7845.
func muxOggOpus(packets [][]byte) []byte {
	const serial = 0xC0107A
	var out []byte
	var seq uint32
	out = append(out, oggPage(serial, seq, 0x02, 0, [][]byte{opusHead()})...)
	seq++
	out = append(out, oggPage(serial, seq, 0x00, 0, [][]byte{opusTags("colophon")})...)
	seq++
	const perPage = 50
	const frameSamples = 960
	var granule uint64
	for i := 0; i < len(packets); i += perPage {
		end := i + perPage
		if end > len(packets) { end = len(packets) }
		chunk := packets[i:end]
		granule += uint64(len(chunk)) * frameSamples
		ht := byte(0x00)
		if end == len(packets) { ht = 0x04 }
		out = append(out, oggPage(serial, seq, ht, granule, chunk)...)
		seq++
	}
	return out
}

func opusHead() []byte {
	h := make([]byte, 19)
	copy(h, "OpusHead")
	h[8] = 1
	h[9] = 1
	binary.LittleEndian.PutUint16(h[10:], 0) // preskip = 0 (pion adds none)
	binary.LittleEndian.PutUint32(h[12:], 48000)
	h[18] = 0
	return h
}

func opusTags(vendor string) []byte {
	out := []byte("OpusTags")
	out = binary.LittleEndian.AppendUint32(out, uint32(len(vendor)))
	out = append(out, vendor...)
	out = binary.LittleEndian.AppendUint32(out, 0)
	return out
}

func oggPage(serial, seq uint32, htype byte, granule uint64, packets [][]byte) []byte {
	var segs []byte
	var payload []byte
	for _, p := range packets {
		l := len(p)
		for l >= 255 {
			segs = append(segs, 255)
			l -= 255
		}
		segs = append(segs, byte(l))
		payload = append(payload, p...)
	}
	page := make([]byte, 27+len(segs)+len(payload))
	copy(page[0:], "OggS")
	page[4] = 0
	page[5] = htype
	binary.LittleEndian.PutUint64(page[6:], granule)
	binary.LittleEndian.PutUint32(page[14:], serial)
	binary.LittleEndian.PutUint32(page[18:], seq)
	page[26] = byte(len(segs))
	copy(page[27:], segs)
	copy(page[27+len(segs):], payload)
	binary.LittleEndian.PutUint32(page[22:], oggCRC(page))
	return page
}

var oggCRCTable = func() [256]uint32 {
	var t [256]uint32
	for i := range t {
		r := uint32(i) << 24
		for j := 0; j < 8; j++ {
			if r&0x80000000 != 0 { r = (r << 1) ^ 0x04c11db7 } else { r <<= 1 }
		}
		t[i] = r
	}
	return t
}()

func oggCRC(b []byte) uint32 {
	var crc uint32
	for _, x := range b { crc = (crc << 8) ^ oggCRCTable[byte(crc>>24)^x] }
	return crc
}
