package build

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/pion/opus"

	"github.com/jmylchreest/colophon/internal/generate"
)

const (
	opusSampleRate   = 48000
	opusFrameSamples = 960 // 20 ms at 48 kHz
	opusChannels     = 1
	opusBitrate      = 96000
	// Pion's CELT encoder overlaps consecutive frames by 2.5 ms.
	opusPreSkip = 120
)

// encodeOpus converts mono signed 16-bit PCM to an Ogg Opus stream.
func encodeOpus(samples []int16, srcRate int) ([]byte, error) {
	if len(samples) == 0 {
		return nil, fmt.Errorf("opus: empty PCM input")
	}
	// Bound the expansion before allocating from a provider-supplied WAV rate.
	if srcRate < 8000 || srcRate > 192000 {
		return nil, fmt.Errorf("opus: unsupported PCM sample rate %d Hz", srcRate)
	}
	pcm48 := resampleTo48k(samples, srcRate)
	enc, err := opus.NewEncoder(
		opus.WithSampleRate(opusSampleRate),
		opus.WithChannels(opusChannels),
		opus.WithBitrate(opusBitrate),
		opus.WithApplication(opus.ApplicationAudio),
		opus.WithVBR(false),
	)
	if err != nil {
		return nil, fmt.Errorf("opus encoder: %w", err)
	}
	frame := make([]byte, opusFrameSamples*2)
	out := make([]byte, opusFrameSamples*2)
	// Flush the encoder delay, even when the input ends on a frame boundary.
	// The EOS granule trims any final silence used to fill out a whole packet.
	end := len(pcm48) + opusPreSkip
	packets := make([][]byte, 0, (end+opusFrameSamples-1)/opusFrameSamples)
	for off := 0; off < end; off += opusFrameSamples {
		clear(frame)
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
	return muxOggOpus(packets, srcRate, uint64(end)), nil
}

// The identification and comment headers each occupy a page before the audio
// packets, as specified in RFC 7845.
func muxOggOpus(packets [][]byte, rate int, endGranule uint64) []byte {
	const serial = 0xC0107A
	var out []byte
	var seq uint32
	out = append(out, oggPage(serial, seq, 0x02, 0, [][]byte{opusHead(rate)})...) // BOS
	seq++
	out = append(out, oggPage(serial, seq, 0x00, 0, [][]byte{opusTags("colophon")})...)
	seq++
	// Each 20 ms CBR packet at 96 kbps fits one Ogg segment.
	const perPage = 50
	var granule uint64
	for i := 0; i < len(packets); i += perPage {
		end := min(i+perPage, len(packets))
		chunk := packets[i:end]
		granule += uint64(len(chunk)) * opusFrameSamples
		ht := byte(0x00)
		if end == len(packets) {
			ht = 0x04 // EOS
			granule = endGranule
		}
		out = append(out, oggPage(serial, seq, ht, granule, chunk)...)
		seq++
	}
	return out
}

func opusHead(rate int) []byte {
	// RFC 7845 §5.1. The last three bytes are zero gain and mapping family 0.
	h := make([]byte, 19)
	copy(h, "OpusHead")
	h[8] = 1
	h[9] = opusChannels
	binary.LittleEndian.PutUint16(h[10:], opusPreSkip)
	binary.LittleEndian.PutUint32(h[12:], uint32(rate))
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

// resampleTo48k uses the exact source clock for each output sample. Rounding
// the ratio to an integer changes both pitch and duration for common Piper rates.
func resampleTo48k(src []int16, srcRate int) []int16 {
	if srcRate == opusSampleRate {
		return src
	}
	n := (int64(len(src))*opusSampleRate + int64(srcRate)/2) / int64(srcRate)
	dst := make([]int16, max(1, n))
	// A 960-phase table covers common rates exactly (including 22.05 and
	// 44.1 kHz). Calculate only the phases the source rate actually needs.
	const phases = 960
	const step = opusSampleRate / phases
	var table [phases][]float64
	cutoff := min(1.0, opusSampleRate/float64(srcRate))
	for i := range dst {
		pos := (int64(i)*int64(srcRate) + step/2) / step
		base, phase := int(pos/phases), pos%phases
		if table[phase] == nil {
			table[phase] = resampleFilter(float64(phase)/phases, cutoff)
		}
		var sample float64
		for j, weight := range table[phase] {
			idx := base + j - tapsPerPhase/2 + 1
			if idx >= 0 && idx < len(src) {
				sample += float64(src[idx]) * weight
			}
		}
		dst[i] = clampInt16(sample * resampleHeadroom)
	}
	return dst
}

const tapsPerPhase = 32
const resampleHeadroom = 0.944 // Leave 0.5 dB for filter overshoot.

// Windowed sinc interpolation with a Blackman window. When downsampling,
// the cutoff follows the output Nyquist frequency to avoid aliasing.
func resampleFilter(phase, cutoff float64) []float64 {
	h := make([]float64, tapsPerPhase)
	var sum float64
	for i := range h {
		x := float64(i-tapsPerPhase/2+1) - phase
		sinc := cutoff
		if x != 0 {
			sinc = math.Sin(math.Pi*x*cutoff) / (math.Pi * x)
		}
		angle := 2 * math.Pi * x / tapsPerPhase
		h[i] = sinc * (0.42 + 0.5*math.Cos(angle) + 0.08*math.Cos(2*angle))
		sum += h[i]
	}
	for i := range h {
		h[i] /= sum
	}
	return h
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

// decodeOpus trims the encoder delay and final padding before deriving peaks.
// A corrupt cached clip must never produce a partial waveform.
func decodeOpus(data []byte) []int16 {
	dec, err := opus.NewDecoderWithOutput(opusSampleRate, opusChannels)
	if err != nil {
		return nil
	}
	var samples []int16
	buf := make([]int16, opusSampleRate*120/1000) // longest legal Opus packet
	skip, end, ok := generate.ReadOggOpus(data, func(packet []byte) error {
		n, err := dec.DecodeToInt16(packet, buf)
		if err != nil {
			return err
		}
		samples = append(samples, buf[:n]...)
		return nil
	})
	if !ok || end <= uint64(skip) || end > uint64(len(samples)) {
		return nil
	}
	return samples[skip:end]
}

func peaksFromOgg(b []byte) ([]float64, bool) {
	return peaksFromSamples(decodeOpus(b))
}
