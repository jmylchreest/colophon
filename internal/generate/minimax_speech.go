package generate

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"strings"
)

// minimaxTextLimit is a conservative per-request character cap; longer text is split into
// chunks whose audio is concatenated (raw PCM samples concatenate cleanly, unlike compressed
// frames).
const minimaxTextLimit = 4000

// MiniMax speech profile defaults (used by speechProfiles in speech.go).
const (
	minimaxBaseURL      = "https://api.minimax.io/v1"
	minimaxAPIPath      = "/t2a_v2"
	minimaxDefaultModel = "speech-2.6-hd"
	minimaxDefaultVoice = "English_Graceful_Lady"
)

type minimaxSpeech struct {
	retry    RetryPolicy
	endpoint string
	apiKey   string
	source   string
	output   string
}

type minimaxSpeechResponse struct {
	Data struct {
		Audio string `json:"audio"`
	} `json:"data"`
	ExtraInfo struct {
		Format     string `json:"audio_format"`
		SampleRate int    `json:"audio_sample_rate"`
		Channels   int    `json:"audio_channel"`
	} `json:"extra_info"`
	BaseResp struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_msg"`
	} `json:"base_resp"`
}

// A value receiver keeps the format selected for this reading local to the request.
func (d minimaxSpeech) Generate(ctx context.Context, req SpeechRequest) (SpeechResult, error) {
	chunks := speechChunks(req, driverMiniMax, minimaxTextLimit)
	d.source = cloudSource(d.source, d.output, chunks)
	return synthCloudSpeech(ctx, req, chunks, d.source, d.retry, d.synth)
}

func (d *minimaxSpeech) synth(ctx context.Context, req SpeechRequest, text string) ([]byte, error) {
	format := "pcm"
	switch d.source {
	case "mp3":
		format = "mp3"
	case "ogg":
		format = "opus"
	}
	audioSetting := map[string]any{"format": format, "sample_rate": cloudPCMRate, "channel": 1}
	body := map[string]any{
		"model":         req.Model,
		"text":          text,
		"voice_setting": map[string]any{"voice_id": req.Voice, "speed": 1.0, "vol": 1.0, "pitch": 0},
		"audio_setting": audioSetting,
	}
	if tone := minimaxTone(req.Pronunciation); len(tone) > 0 {
		body["pronunciation_dict"] = map[string]any{"tone": tone}
	}
	var out minimaxSpeechResponse
	headers := map[string]string{"Authorization": "Bearer " + d.apiKey}
	if err := postJSON(ctx, d.endpoint, headers, body, &out); err != nil {
		return nil, err
	}
	if out.BaseResp.StatusCode != 0 {
		return nil, minimaxStatusError(out.BaseResp.StatusCode, out.BaseResp.StatusMsg)
	}
	if out.Data.Audio == "" {
		return nil, fmt.Errorf("no audio in response")
	}
	raw, err := hex.DecodeString(out.Data.Audio)
	if err != nil {
		return nil, fmt.Errorf("decode audio hex: %w", err)
	}
	// Headerless PCM cannot describe its rate or channels. Honour the
	// reported metadata when present so a mismatch cannot alter playback.
	info := out.ExtraInfo
	received := format
	if format == "pcm" {
		switch {
		case bytes.HasPrefix(raw, []byte("OggS")):
			received = "opus"
		case bytes.HasPrefix(raw, []byte("RIFF")):
			received = "wav"
		}
	}
	if info.Format != "" && info.Format != format && info.Format != received {
		return nil, fmt.Errorf("MiniMax returned %q audio, requested %q", info.Format, format)
	}
	if received == "pcm" {
		if info.SampleRate != 0 && info.SampleRate != cloudPCMRate {
			return nil, fmt.Errorf("MiniMax returned %d Hz PCM, requested %d Hz", info.SampleRate, cloudPCMRate)
		}
		if info.Channels != 0 && info.Channels != 1 {
			return nil, fmt.Errorf("MiniMax returned %d channels, requested mono PCM", info.Channels)
		}
	}
	return raw, nil
}

// chunkText splits text into pieces no longer than max characters, breaking on paragraph
// then sentence then word boundaries so speech doesn't cut mid-word.
func chunkText(text string, max int) []string {
	text = strings.TrimSpace(text)
	if len(text) <= max {
		return []string{text}
	}
	var chunks []string
	for len(text) > max {
		cut := lastBreak(text[:max])
		chunks = append(chunks, strings.TrimSpace(text[:cut]))
		text = strings.TrimSpace(text[cut:])
	}
	if text != "" {
		chunks = append(chunks, text)
	}
	return chunks
}

// lastBreak finds a good split offset within s: the last paragraph break, else sentence
// end, else space, else the whole length.
func lastBreak(s string) int {
	for _, sep := range []string{"\n\n", ". ", "! ", "? ", "\n", " "} {
		if i := strings.LastIndex(s, sep); i > 0 {
			return i + len(sep)
		}
	}
	return len(s)
}
