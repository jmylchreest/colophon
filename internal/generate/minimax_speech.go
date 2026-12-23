package generate

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
)

// minimaxTextLimit is a conservative per-request character cap; longer text is split into
// chunks whose audio is concatenated (raw PCM samples concatenate cleanly, unlike compressed
// frames).
const minimaxTextLimit = 4000

// minimaxPCMRate is the sample rate we request. 16 kHz mono is wideband voice quality and
// keeps the raw PCM small; the caller wraps it as WAV.
const minimaxPCMRate = 16000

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
}

type minimaxSpeechResponse struct {
	Data struct {
		Audio string `json:"audio"`
	} `json:"data"`
	BaseResp struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_msg"`
	} `json:"base_resp"`
}

func (d *minimaxSpeech) Generate(ctx context.Context, req SpeechRequest) (SpeechResult, error) {
	var audio []byte
	for _, chunk := range speechChunks(req, driverMiniMax, minimaxTextLimit) {
		b, err := synthChunk(ctx, d.retry, d.synth, req, chunk.text)
		if err != nil {
			return SpeechResult{}, err
		}
		audio = append(audio, b...)
		if d.source != "mp3" {
			// PCM concatenation is sample-based; MP3 framing does not join cleanly.
			audio = append(audio, make([]byte, chunk.pauseAfterMS*minimaxPCMRate/1000*2)...)
		}
	}
	if len(audio) == 0 {
		return SpeechResult{}, fmt.Errorf("no audio returned")
	}
	// The provider emits raw PCM for wav/raw source, and MP3 for mp3 source. Tag the result
	// with the actual emission; the pipeline wraps/transcodes the PCM, passes MP3 unchanged.
	if d.source == "mp3" {
		return SpeechResult{Bytes: audio, MIME: SourceMIME("mp3"), SampleRate: minimaxPCMRate, Source: "mp3"}, nil
	}
	return SpeechResult{Bytes: audio, MIME: SourceMIME("raw"), SampleRate: minimaxPCMRate, Source: "raw"}, nil
}

func (d *minimaxSpeech) synth(ctx context.Context, req SpeechRequest, text string) ([]byte, error) {
	format := "pcm"
	if d.source == "mp3" {
		format = "mp3"
	}
	audioSetting := map[string]any{"format": format, "sample_rate": minimaxPCMRate, "channel": 1}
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
