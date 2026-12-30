package build

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/pion/opus/pkg/oggreader"

	"github.com/jmylchreest/colophon/internal/generate"
)

// Use a non-integral number of frames so incorrect resampling and end padding
// are both audible in the comparison, even for the native 48 kHz path.
func TestEncodeOpusWrapsAndRoundTrips(t *testing.T) {
	for _, rate := range []int{8000, 16000, 22050, 24000, 32000, 44100, 48000, 96000, 192000} {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			const amplitude = 12000
			tone := func(i, rate int) float64 { return amplitude * math.Sin(2*math.Pi*423*float64(i)/float64(rate)) }
			src := make([]int16, rate/4+17)
			for i := range src {
				src[i] = int16(tone(i, rate))
			}
			out, err := encodeOpus(src, rate)
			if err != nil {
				t.Fatal(err)
			}
			_, head, err := oggreader.NewWith(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if head.OutputGain != 0 || head.Channels != 1 || head.ChannelMap != 0 || head.SampleRate != uint32(rate) {
				t.Fatalf("incorrect Opus header: %+v", head)
			}
			decoded := decodeOpus(out)
			want := int(math.Round(float64(len(src)) * 48000 / float64(rate)))
			if len(decoded) != want {
				t.Fatalf("decoded %d samples, want %d", len(decoded), want)
			}
			// Do not search for the best lag. The container must compensate for
			// the codec delay so playback stays in step with transcripts.
			var sum float64
			for i, v := range decoded {
				diff := float64(v) - tone(i, 48000)
				sum += diff * diff
			}
			if rms := math.Sqrt(sum / float64(want)); rms > 1000 {
				t.Errorf("RMS error %.1f against 423 Hz source", rms)
			}
		})
	}
}

func TestOpusRejectsInvalidPCM(t *testing.T) {
	for _, rate := range []int{0, -1, 1, 999999} {
		if _, err := encodeOpus([]int16{123}, rate); err == nil {
			t.Errorf("accepted invalid rate %d", rate)
		}
	}
	if _, err := encodeOpus(nil, 16000); err == nil {
		t.Error("accepted empty audio")
	}
}

func TestOpusFinalFrame(t *testing.T) {
	for _, n := range []int{1, 840, 841, 960, 48000, 48001} {
		encoded, err := encodeOpus(make([]int16, n), 48000)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(decodeOpus(encoded)); got != n {
			t.Errorf("decoded %d samples for %d inputs", got, n)
		}
	}
}

func TestOggPeaksRejectDamagedPages(t *testing.T) {
	pcm := make([]int16, 320)
	pcm[160] = 12000
	b, err := encodeOpus(pcm, 16000)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := peaksFromOgg(b); !ok {
		t.Fatal("valid clip has no peaks")
	}
	for _, n := range []int{0, 10, 27, 28, 47, 50, len(b) - 1} {
		if _, ok := peaksFromOgg(b[:n]); ok {
			t.Errorf("accepted clip truncated at %d", n)
		}
	}
	b[len(b)-1] ^= 1
	if _, ok := peaksFromOgg(b); ok {
		t.Error("accepted corrupt checksum")
	}
}

// A 36 kHz input would otherwise alias to 12 kHz in the output.
func TestResampleAttenuatesAboveNyquist(t *testing.T) {
	pcm := make([]int16, 1920)
	for i := range pcm {
		pcm[i] = int16(12000 * math.Sin(2*math.Pi*36000*float64(i)/96000))
	}
	out := resampleTo48k(pcm, 96000)
	// Ignore the ramp at the first and last half window.
	for _, v := range out[16 : len(out)-16] {
		if v > 10 || v < -10 {
			t.Fatalf("aliased sample %d", v)
		}
	}
}

func TestEncodePCMPicksByOutput(t *testing.T) {
	// 16 kHz, enough samples to derive peaks ( >= waveformBuckets).
	src := make([]int16, 512)
	for i := range src {
		src[i] = int16((i%32 - 16) * 200)
	}
	settings := generate.SpeechSettings{Output: "ogg"}
	out, err := encodePCM(settings, src, 16000)
	if err != nil {
		t.Fatalf("encodePCM ogg: %v", err)
	}
	if string(out[:4]) != "OggS" {
		t.Fatalf("ogg must start with OggS; got %q", out[:4])
	}
	settings.Output = "wav"
	out, err = encodePCM(settings, src, 16000)
	if err != nil {
		t.Fatalf("encodePCM wav: %v", err)
	}
	if string(out[:4]) != "RIFF" {
		t.Fatalf("wav must start with RIFF; got %q", out[:4])
	}
}

// Fresh checksums let each case exercise stream integrity beyond the page CRC.
func TestRejectIncompleteOggReadings(t *testing.T) {
	const serial = 42
	silence := [][]byte{{0xf8, 0xff, 0xfe}} // One 20 ms Opus silence packet.
	headers := append(oggPage(serial, 0, 2, 0, [][]byte{opusHead(48000)}),
		oggPage(serial, 1, 0, 0, [][]byte{opusTags("test")})...)
	first := oggPage(serial, 2, 0, 960, silence)
	for _, tc := range []struct {
		name  string
		pages [][]byte
	}{
		{"missing page", [][]byte{first, oggPage(serial, 4, 4, 2880, silence)}},
		{"missing page with adjusted end", [][]byte{first, oggPage(serial, 4, 4, 1920, silence)}},
		{"duplicate page", [][]byte{first, first, oggPage(serial, 3, 4, 2880, silence)}},
		{"changed serial", [][]byte{first, oggPage(serial+1, 3, 4, 1920, silence)}},
		{"missing EOS", [][]byte{first}},
		{"invalid packet", [][]byte{oggPage(serial, 2, 4, 960, [][]byte{{0x03}})}},
		{"end past audio", [][]byte{first, oggPage(serial, 3, 4, 1921, silence)}},
		{"missing granule on completed page", [][]byte{oggPage(serial, 2, 4, math.MaxUint64, silence)}},
		{"end before previous page", [][]byte{first, oggPage(serial, 3, 4, 959, silence)}},
		{"short intermediate page", [][]byte{oggPage(serial, 2, 0, 959, silence), oggPage(serial, 3, 4, 1920, silence)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clip := append(bytes.Clone(headers), bytes.Join(tc.pages, nil)...)
			if err := generate.ValidateSpeechAudio("ogg", clip); err == nil {
				t.Error("accepted incomplete recording")
			}
			if pcm := decodeOpus(clip); pcm != nil {
				t.Errorf("decoded %d partial samples", len(pcm))
			}
			settings := generate.SpeechSettings{Source: "ogg", Output: "source"}
			audio, _, err := prepareSpeech(settings, generate.SpeechResult{Source: "ogg", Bytes: clip})
			if err == nil || audio != nil {
				t.Error("published incomplete recording")
			}

			ar, j := speechJob(t, "ogg", "source")
			good := muxOggOpus(silence, 48000, 960)
			const meta = `{"provider":"command","model":"local","source":"ogg"}`
			mustWrite(t, j.cache, string(good))
			mustWrite(t, j.cache+".json", meta)
			bad := &nativeSpeech{result: generate.SpeechResult{Source: "ogg", Bytes: clip}}
			withSpeechGen(j.rs, bad)
			j.force = true
			if got := ar.produce(j, time.Now()); bad.calls != 1 || !bytes.Equal(got.bytes, good) || read(t, j.cache) != string(good) || read(t, j.cache+".json") != meta {
				t.Fatal("invalid refresh displaced the previous recording")
			}
			mustWrite(t, j.cache, string(clip))
			ar.generateAI, j.force = false, false
			if got := ar.produce(j, time.Now()); got.bytes != nil {
				t.Fatal("offline build published a damaged cache entry")
			}
		})
	}
}

func TestSilentOggDelivery(t *testing.T) {
	clip := muxOggOpus([][]byte{{0xf8, 0xff, 0xfe}}, 48000, 960)
	settings := generate.SpeechSettings{Source: "ogg", Output: "source"}
	audio, peaks, err := prepareSpeech(settings, generate.SpeechResult{Source: "ogg", Bytes: clip})
	if err != nil || !bytes.Equal(audio, clip) || len(peaks) != 0 {
		t.Fatalf("silent recording: %d bytes, %d peaks, error %v", len(audio), len(peaks), err)
	}
}

func TestOggCroppedStartGranule(t *testing.T) {
	const offset = 48000
	silence := [][]byte{{0xf8, 0xff, 0xfe}}
	clip := bytes.Join([][]byte{
		oggPage(42, 0, 2, 0, [][]byte{opusHead(48000)}),
		oggPage(42, 1, 0, 0, [][]byte{opusTags("test")}),
		oggPage(42, 2, 0, offset+960, silence),
		oggPage(42, 3, 0, offset+1920, silence),
		oggPage(42, 4, 4, offset+2400, silence),
	}, nil)
	if got := len(decodeOpus(clip)); got != 2400-opusPreSkip {
		t.Fatalf("cropped recording has %d samples, want %d", got, 2400-opusPreSkip)
	}
}

func TestOpusSinglePageCroppedStart(t *testing.T) {
	// A short clip cut with FFmpeg's -copyts can retain its original clock
	// even when the first audio page is also the last.
	const offset = 2 * opusSampleRate
	silence := []byte{0xf8, 0xff, 0xfe}
	clip := muxOggOpus([][]byte{silence, silence}, opusSampleRate, offset+2*opusFrameSamples)
	if err := generate.ValidateSpeechAudio("ogg", clip); err != nil {
		t.Fatal(err)
	}
	if got, want := len(decodeOpus(clip)), 2*opusFrameSamples-opusPreSkip; got != want {
		t.Fatalf("cropped recording has %d samples, want %d", got, want)
	}
}

func TestOggOpusHeaderPages(t *testing.T) {
	head, tags, silence := opusHead(48000), opusTags("test"), []byte{0xf8, 0xff, 0xfe}
	bos := oggPage(42, 0, 2, 0, [][]byte{head})
	end := oggPage(42, 2, 4, 960, [][]byte{silence})
	tagPage := func(payload []byte) []byte {
		return oggPage(42, 1, 0, 0, [][]byte{payload})
	}
	for _, tc := range []struct {
		name  string
		pages [][]byte
	}{
		{"combined headers", [][]byte{oggPage(42, 0, 2, 0, [][]byte{head, tags}), oggPage(42, 1, 4, 960, [][]byte{silence})}},
		{"audio on tag page", [][]byte{bos, oggPage(42, 1, 4, 960, [][]byte{tags, silence})}},
		{"bad head granule", [][]byte{oggPage(42, 0, 2, 1, [][]byte{head}), tagPage(tags), end}},
		{"bad tag granule", [][]byte{bos, oggPage(42, 1, 0, 1, [][]byte{tags}), end}},
		{"vendor overflow", [][]byte{bos, tagPage([]byte("OpusTags\xff\xff\xff\xffinvalid!")), end}},
		{"missing count", [][]byte{bos, tagPage(tags[:len(tags)-1]), end}},
		{"missing comment", [][]byte{bos, tagPage([]byte("OpusTags\x00\x00\x00\x00\x01\x00\x00\x00")), end}},
		{"truncated comment", [][]byte{bos, tagPage([]byte("OpusTags\x00\x00\x00\x00\x01\x00\x00\x00\x04\x00\x00\x00ab")), end}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := generate.ValidateSpeechAudio("ogg", bytes.Join(tc.pages, nil)); err == nil {
				t.Fatal("accepted malformed Ogg headers")
			}
		})
	}
	// A comment may cross a page boundary. Split after one full lacing
	// segment and remove the zero-length terminator from the first page.
	tags = opusTags(string(bytes.Repeat([]byte("X"), 320)))
	part := tagPage(tags[:255])
	part = append(part[:28], part[29:]...)
	part[26] = 1
	binary.LittleEndian.PutUint64(part[6:], math.MaxUint64)
	clear(part[22:26])
	binary.LittleEndian.PutUint32(part[22:], oggCRC(part))
	clip := bytes.Join([][]byte{bos, part, oggPage(42, 2, 1, 0, [][]byte{tags[255:]}), oggPage(42, 3, 4, 960, [][]byte{silence})}, nil)
	if err := generate.ValidateSpeechAudio("ogg", clip); err != nil {
		t.Fatalf("rejected a continued tag packet: %v", err)
	}
}
