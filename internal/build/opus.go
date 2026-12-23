package build

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/pion/opus"
)

// Opus delivery parameters. pion/opus encodes CELT+SILK at 48 kHz. Input is raw mono
// 16-bit PCM, usually at the provider's native rate (16 kHz), which is upsampled to 48 kHz
// first. Audio mode (music/speech-agnostic heuristic) rather than VoIP mode: over VoIP
// speech this fixture collapses ~27 dB, over audio mode it is transparent (~47 dB PSNR).
// 20 ms frames (960 samples @ 48 kHz); 96 kbps is conservative without clipping.
const (
	opusSampleRate   = 48000
	opusFrameSamples = 960 // 20 ms @ 48 kHz mono
	opusChannels     = 1
	opusBitrate      = 96000
	opusPreSkip      = 0 // pion primes no look-ahead; there is nothing to discard at the start
)

// encodeOpus resamples mono 16-bit PCM to 48 kHz, encodes 20 ms packets with pion/opus, and
// muxes them into an Ogg Opus stream. Source must be at one of the provider rates (16 kHz).
func encodeOpus(samples []int16, srcRate int) ([]byte, error) {
	pcm48 := upsampleTo48k(samples, srcRate)
	enc, err := opus.NewEncoder(
		opus.WithSampleRate(opusSampleRate),
		opus.WithChannels(opusChannels),
		opus.WithBitrate(opusBitrate),
		opus.WithApplication(opus.ApplicationAudio),
	)
	if err != nil {
		return nil, fmt.Errorf("opus encoder: %w", err)
	}
	frame := make([]byte, opusFrameSamples*2)
	out := make([]byte, opusFrameSamples*2)
	var packets [][]byte
	for off := 0; off < len(pcm48); off += opusFrameSamples {
		for i := range frame {
			frame[i] = 0
		}
		for i := 0; i < opusFrameSamples && off+i < len(pcm48); i++ {
			binary.LittleEndian.PutUint16(frame[i*2:], uint16(pcm48[off+i]))
		}
		n, err := enc.Encode(frame, out)
		if err != nil {
			return nil, fmt.Errorf("opus encode frame at %d: %w", off, err)
		}
		pkt := make([]byte, n)
		copy(pkt, out[:n])
		packets = append(packets, pkt)
	}
	return muxOggOpus(packets), nil
}

// muxOggOpus wraps Opus packets in an Ogg stream: a BOS page carrying OpusHead, a page
// carrying OpusTags, then audio pages. See RFC 7845 (Ogg Opus) and RFC 3533 (Ogg).
func muxOggOpus(packets [][]byte) []byte {
	const serial = 0xC0107A
	var out []byte
	var seq uint32
	out = append(out, oggPage(serial, seq, 0x02, 0, [][]byte{opusHead()})...) // BOS
	seq++
	out = append(out, oggPage(serial, seq, 0x00, 0, [][]byte{opusTags("colophon")})...)
	seq++
	const perPage = 50
	var granule uint64
	for i := 0; i < len(packets); i += perPage {
		end := i + perPage
		if end > len(packets) {
			end = len(packets)
		}
		chunk := packets[i:end]
		granule += uint64(len(chunk)) * opusFrameSamples
		ht := byte(0x00)
		if end == len(packets) {
			ht = 0x04 // EOS
		}
		out = append(out, oggPage(serial, seq, ht, granule, chunk)...)
		seq++
	}
	return out
}

func opusHead() []byte {
	h := make([]byte, 21)
	copy(h, "OpusHead")
	h[8] = 1  // version
	h[9] = opusChannels
	binary.LittleEndian.PutUint16(h[10:], opusPreSkip)
	binary.LittleEndian.PutUint32(h[12:], opusSampleRate)  // input sample rate
	binary.LittleEndian.PutUint32(h[16:], opusSampleRate)  // output sample rate
	h[20] = 0 // mapping family 0 (mono)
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
			if r&0x80000000 != 0 {
				r = (r << 1) ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return t
}()

func oggCRC(b []byte) uint32 {
	var crc uint32
	for _, x := range b {
		crc = (crc << 8) ^ oggCRCTable[byte(crc>>24)^x]
	}
	return crc
}

// upsampleTo48k converts mono 16-bit PCM at srcRate to 48 kHz. Only rate we feed is 16 kHz,
// which makes this an exact ×3 upsample — zero-insert then low-pass filter at source Nyquist.
func upsampleTo48k(src []int16, srcRate int) []int16 {
	if srcRate == opusSampleRate || len(src) == 0 {
		return src
	}
	l := opusSampleRate / srcRate
	return upsampleInt(src, l)
}

const tapsPerPhase = 32 // prototype length = tapsPerPhase × L

const resampleHeadroom = 0.944 // ~0.5 dB attenuation to keep filter overshoot from clipping

func upsampleInt(src []int16, l int) []int16 {
	sub := buildSubfilters(l)
	out := make([]int16, len(src)*l)
	half := tapsPerPhase / 2
	for i := range src {
		for p := 0; p < l; p++ {
			var acc float64
			h := sub[p]
			for d := 0; d < tapsPerPhase; d++ {
				si := i - d + half
				if si < 0 || si >= len(src) {
					continue
				}
				acc += h[d] * float64(src[si])
			}
			out[i*l+p] = clampInt16(acc * resampleHeadroom)
		}
	}
	return out
}

func buildSubfilters(l int) [][]float64 {
	m := tapsPerPhase * l
	proto := make([]float64, m)
	fc := 0.5 / float64(l)
	center := float64(m-1) / 2
	var sum float64
	for n := 0; n < m; n++ {
		x := float64(n) - center
		var s float64
		if x == 0 {
			s = 2 * fc
		} else {
			s = math.Sin(2*math.Pi*fc*x) / (math.Pi * x)
		}
		w := 0.42 - 0.5*math.Cos(2*math.Pi*float64(n)/float64(m-1)) + 0.08*math.Cos(4*math.Pi*float64(n)/float64(m-1))
		proto[n] = s * w
		sum += proto[n]
	}
	scale := float64(l) / sum
	sub := make([][]float64, l)
	for p := 0; p < l; p++ {
		sub[p] = make([]float64, tapsPerPhase)
		for d := 0; d < tapsPerPhase; d++ {
			idx := d*l + p
			if idx < m {
				sub[p][d] = proto[idx] * scale
			}
		}
	}
	return sub
}

func clampInt16(v float64) int16 {
	if v > math.MaxInt16 {
		return math.MaxInt16
	}
	if v < math.MinInt16 {
		return math.MinInt16
	}
	return int16(math.Round(v))
}

// decodeOpus parses an Ogg Opus stream and decodes it back to mono 48 kHz int16 samples.
// Used for backfilling peaks on cached Ogg clips (no ffmpeg dependency). Returns nil on failure.
func decodeOpus(data []byte) []int16 {
	dec, err := opus.NewDecoderWithOutput(opusSampleRate, opusChannels)
	if err != nil {
		return nil
	}
	var samples []int16
	off := 0
	for off < len(data) {
		if len(data)-off < 27 || string(data[off:off+4]) != "OggS" {
			return nil
		}
		segCount := int(data[off+26])
		segs := data[off+27 : off+27+segCount]
		payloadStart := off + 27 + segCount
		payloadLen := 0
		for _, n := range segs {
			payloadLen += int(n)
		}
		payload := data[payloadStart : payloadStart+payloadLen]
		if len(payload) >= 8 && string(payload[:8]) == "OpusHead" || len(payload) >= 8 && string(payload[:8]) == "OpusTags" {
			off += 27 + segCount + payloadLen
			continue
		}
		// EOS pages still carry the stream's final packets
		// (a BOS or tag page carries no packets)
		if len(payload) >= 8 && string(payload[:8]) == "OpusHead" || len(payload) >= 8 && string(payload[:8]) == "OpusTags" {
			off += 27 + segCount + payloadLen
			continue
		}
		// split into packets: a segment < 255 ends the current packet
		pos := 0
		packet := make([]byte, 0, 4096)
		for _, n := range segs {
			n := int(n)
			packet = append(packet, data[payloadStart+pos:payloadStart+pos+n]...)
			pos += n
			if n < 255 {
				buf := make([]int16, opusFrameSamples)
				nSamples, err := dec.DecodeToInt16(packet, buf)
				if err == nil {
					samples = append(samples, buf[:nSamples]...)
				}
				packet = packet[:0]
			}
		}
		off += 27 + segCount + payloadLen
	}
	return samples
}


// peaksFromOgg decodes an Ogg Opus stream back to mono 48 kHz samples and derives waveform peaks.
func peaksFromOgg(b []byte) ([]float64, bool) {
	samples := decodeOpus(b)
	if len(samples) == 0 {
		return nil, false
	}
	return peaksFromSamples(samples)
}
