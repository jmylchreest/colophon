package generate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jmylchreest/colophon/internal/wav"
)

func defaultConcurrency(driver string) int {
	// Each local process may load an entire model into memory.
	if driver == driverCommand || driver == driverPiper {
		return 1
	}
	return DefaultConcurrency
}

// Executables are installed on PATH by the operator. Site and post data never
// select an executable or get interpolated into a shell command.
func runLocal(ctx context.Context, name, input string, env []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = strings.NewReader(input + "\n")
	cmd.Env = append(cmd.Environ(), env...)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s: %w", name, ctx.Err())
		}
		if e, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("%s: %w: %s", name, err, truncate(e.Stderr, 400))
		}
		return nil, err
	}
	return out, nil
}

type localSpeech struct {
	piper  bool
	source string
}

func (g localSpeech) Generate(ctx context.Context, r SpeechRequest) (SpeechResult, error) {
	text := applySayAliases(NormalizeSpeechPauses(r.Text, driverCommand, r.Model), r.Pronunciation)
	// Piper and the original command contract supply a WAV, even when the
	// caller wants its raw samples. Never interpret a command's stdout as
	// headerless PCM because the sample rate would be unknown.
	format := g.source
	if format == "" || format == "raw" {
		format = "wav"
	}
	var b []byte
	var err error
	if g.piper {
		b, err = piperWAV(ctx, text, r.Model, r.Voice)
	} else {
		b, err = runLocal(ctx, "colophon-speech", text, []string{"COLOPHON_MODEL=" + r.Model, "COLOPHON_VOICE=" + r.Voice, "COLOPHON_SOURCE=" + format})
	}
	if err != nil {
		return SpeechResult{}, err
	}
	if !g.piper && format == "wav" && bytes.HasPrefix(b, []byte("OggS")) {
		format = "ogg"
	}
	if err := ValidateSpeechAudio(format, b); err != nil {
		return SpeechResult{}, fmt.Errorf("speech generator: %w", err)
	}
	result := SpeechResult{Source: format, MIME: SourceMIME(format), Bytes: b}
	if format == "wav" {
		pcm, rate, ch, _ := wav.PCM16(b)
		result.SampleRate = rate
		if g.source == "raw" {
			if ch != 1 {
				return SpeechResult{}, fmt.Errorf("raw speech requires mono WAV input")
			}
			result.Bytes, result.Source, result.MIME = pcm, "raw", SourceMIME("raw")
		}
	}
	return result, nil
}

func piperWAV(ctx context.Context, text, model, voice string) (audio []byte, err error) {
	name := "piper"
	if _, err := exec.LookPath("piper-tts"); err == nil {
		name = "piper-tts"
	}
	// A seekable file lets Piper finalise the WAV header before we read it.
	dir, err := os.MkdirTemp("", "colophon-piper-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		if cleanupErr := os.RemoveAll(dir); cleanupErr != nil && err == nil {
			err = fmt.Errorf("remove temporary Piper audio: %w", cleanupErr)
		}
	}()
	out := filepath.Join(dir, "reading.wav")
	args := []string{"-m", model, "-f", out}
	if voice != "" {
		if _, err := strconv.ParseUint(voice, 10, 31); err != nil {
			return nil, fmt.Errorf("piper voice must be a numeric speaker ID, got %q", voice)
		}
		args = append(args, "-s", voice)
	}
	if _, err := runLocal(ctx, name, strings.Join(strings.Fields(text), " "), nil, args...); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

type localImage struct{}

func (localImage) Generate(ctx context.Context, r ImageRequest) (ImageResult, error) {
	params, err := json.Marshal(r.Params)
	if err != nil {
		return ImageResult{}, err
	}
	b, err := runLocal(ctx, "colophon-image", withSystem(r.System, r.Prompt), []string{"COLOPHON_MODEL=" + r.Model, "COLOPHON_PARAMS=" + string(params)})
	if err != nil {
		return ImageResult{}, err
	}
	_, format, err := image.Decode(bytes.NewReader(b))
	if err != nil || (format != "png" && format != "jpeg") {
		return ImageResult{}, fmt.Errorf("expected PNG or JPEG from colophon-image")
	}
	return ImageResult{Bytes: b, MIME: "image/" + format}, nil
}
