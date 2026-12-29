package generate

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
)

// elevenLabsTextLimit caps per-request characters; longer text is chunked and the raw PCM
// concatenated (PCM samples join cleanly). eleven_multilingual_v2 accepts more, but a
// conservative cap keeps requests responsive and within model limits.
const elevenLabsTextLimit = 4000

// ElevenLabs speech profile defaults (used by speechProfiles in speech.go).
const (
	elevenLabsBaseURL      = "https://api.elevenlabs.io/v1"
	elevenLabsAPIPath      = "/text-to-speech"
	elevenLabsDefaultModel = "eleven_multilingual_v2"
	elevenLabsDefaultVoice = "JBFqnCBsd6RMkjVDRZzb" // "George", a British-English premade voice
)

// elevenLabsSpeech drives the ElevenLabs text-to-speech API. Unlike MiniMax it returns the
// audio as the raw response body (not JSON), and the voice id is part of the URL path. The
// MiniMax-style pronunciation dictionary does not apply here — ElevenLabs uses a separate
// mechanism (phoneme tags / uploaded pronunciation dictionaries) — so req.Pronunciation is
// ignored by this driver.
type elevenLabsSpeech struct {
	retry    RetryPolicy
	endpoint string // https://api.elevenlabs.io/v1/text-to-speech
	apiKey   string
	locator  *elevenLabsLocator // IPA pronunciation dictionary version, when synced
	source   string
	output   string
}

// A value receiver keeps the format selected for this reading local to the request.
func (d elevenLabsSpeech) Generate(ctx context.Context, req SpeechRequest) (SpeechResult, error) {
	chunks := speechChunks(req, driverElevenLabs, elevenLabsTextLimit)
	d.source = cloudSource(d.source, d.output, chunks)
	return synthCloudSpeech(ctx, req, chunks, d.source, d.retry, d.synth)
}

func (d *elevenLabsSpeech) synth(ctx context.Context, req SpeechRequest, text string) ([]byte, error) {
	format := "pcm_16000"
	switch d.source {
	case "mp3":
		format = "mp3_44100_128"
	case "ogg":
		format = "opus_48000_128"
	}
	u := d.endpoint + "/" + url.PathEscape(req.Voice) + "?output_format=" + format
	body := map[string]any{"text": text, "model_id": req.Model}
	if d.locator != nil {
		body["pronunciation_dictionary_locators"] = []elevenLabsLocator{*d.locator}
	}
	headers := map[string]string{"xi-api-key": d.apiKey, "Accept": "audio/*"}
	data, contentType, err := postRaw(ctx, u, headers, body)
	if err != nil {
		return nil, err
	}
	// A success status can still carry a proxy error page or an unexpected
	// codec. Only assume raw samples when the response type permits them.
	mediaType, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	if d.source == "raw" && !bytes.HasPrefix(data, []byte("OggS")) && !bytes.HasPrefix(data, []byte("RIFF")) {
		switch strings.TrimSpace(mediaType) {
		case "", "application/octet-stream", "audio/l16", "audio/pcm", "audio/x-pcm", "audio/raw":
		default:
			return nil, fmt.Errorf("expected PCM from ElevenLabs, received %s", mediaType)
		}
	}
	return data, nil
}
