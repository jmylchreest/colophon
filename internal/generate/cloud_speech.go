package generate

import (
	"bytes"
	"context"
	"fmt"

	"github.com/jmylchreest/colophon/internal/wav"
)

const cloudPCMRate = 16000

func singleCloudClip(chunks []speechChunk) bool {
	return len(chunks) == 1 && chunks[0].pauseAfterMS == 0
}

// The cloud drivers request mono signed 16-bit PCM even for WAV delivery.
// Only PCM can be joined at chunk boundaries or padded with silence.
func cloudSource(source, output string, chunks []speechChunk) string {
	switch source {
	case "", "wav":
		return "raw"
	case "ogg":
		if output == "ogg" && !singleCloudClip(chunks) {
			return "raw"
		}
	}
	return source
}

func synthCloudSpeech(ctx context.Context, req SpeechRequest, chunks []speechChunk, source string, policy RetryPolicy, synth func(context.Context, SpeechRequest, string) ([]byte, error)) (SpeechResult, error) {
	if len(chunks) == 0 {
		return SpeechResult{}, fmt.Errorf("no speech to synthesise")
	}
	single := singleCloudClip(chunks)
	if source != "raw" && !single {
		return SpeechResult{}, fmt.Errorf("cannot join %s speech across requests, use source: wav and output: ogg under generation.speech", source)
	}

	var audio []byte
	for i, chunk := range chunks {
		b, err := synthChunk(ctx, policy, synth, req, chunk.text)
		if err != nil {
			return SpeechResult{}, err
		}
		// A compatible endpoint can wrap PCM in WAV or return a complete
		// Opus stream. Keep standalone recordings in their original container.
		format := source
		if source == "raw" {
			switch {
			case bytes.HasPrefix(b, []byte("RIFF")):
				format = "wav"
			case single && bytes.HasPrefix(b, []byte("OggS")):
				format = "ogg"
			}
		}
		if err := ValidateSpeechAudio(format, b); err != nil {
			return SpeechResult{}, fmt.Errorf("speech chunk %d: %w", i+1, err)
		}
		if single && format != "raw" {
			return SpeechResult{Bytes: b, MIME: SourceMIME(format), Source: format}, nil
		}
		if format == "wav" {
			pcm, rate, ch, _ := wav.PCM16(b)
			if rate != cloudPCMRate || ch != 1 {
				return SpeechResult{}, fmt.Errorf("speech chunk %d: cannot join %d Hz, %d channel WAV with mono %d Hz PCM", i+1, rate, ch, cloudPCMRate)
			}
			b = pcm
		}
		audio = append(audio, b...)
		audio = append(audio, make([]byte, chunk.pauseAfterMS*cloudPCMRate/1000*2)...)
	}
	return SpeechResult{Bytes: audio, MIME: SourceMIME("raw"), SampleRate: cloudPCMRate, Source: "raw"}, nil
}
