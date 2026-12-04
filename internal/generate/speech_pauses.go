package generate

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// PauseToken encodes a duration independently of provider markup for content hashing.
func PauseToken(ms int) string {
	if ms == 0 {
		return " "
	}
	return fmt.Sprintf(" \x00%d\x00 ", ms)
}

var pausePattern = regexp.MustCompile("\x00([0-9]{1,4})\x00")

func pauseFormat(driver, model string) string {
	switch driver {
	case driverMiniMax:
		switch model {
		case "speech-2.8-hd", "speech-2.8-turbo", "speech-2.6-hd", "speech-2.6-turbo", "speech-02-hd", "speech-02-turbo", "speech-01-hd", "speech-01-turbo":
			return "<#%.2f#>"
		}
	case driverElevenLabs:
		switch model {
		case "eleven_multilingual_v2", "eleven_flash_v2", "eleven_flash_v2_5":
			return "<break time=\"%.2fs\" />"
		}
	}
	return ""
}

// NormalizeSpeechPauses discards unsupported, leading and trailing pauses and
// uses the longest requested pause when two boundaries coincide.
func NormalizeSpeechPauses(text, driver, model string) string {
	if !strings.Contains(text, "\x00") {
		return text
	}
	supported := pauseFormat(driver, model) != ""
	var out []string
	pending := 0
	for _, word := range strings.Fields(text) {
		if match := pausePattern.FindStringSubmatch(word); match != nil && match[0] == word {
			ms, _ := strconv.Atoi(match[1])
			if supported && len(out) > 0 {
				pending = max(pending, ms)
			}
			continue
		}
		if pending > 0 {
			out = append(out, strings.TrimSpace(PauseToken(pending)))
			pending = 0
		}
		out = append(out, word)
	}
	return strings.Join(out, " ")
}

type speechChunk struct {
	text         string
	pauseAfterMS int
}

// Keep native markup inside a request. At a request boundary the drivers
// append the corresponding duration of silence to the returned mono PCM.
func speechChunks(req SpeechRequest, driver string, limit int) []speechChunk {
	text := NormalizeSpeechPauses(req.Text, driver, req.Model)
	format := pauseFormat(driver, req.Model)
	var chunks []speechChunk
	start, pending := 0, 0
	add := func(span string) {
		span = strings.TrimSpace(span)
		if driver == driverElevenLabs {
			span = applySayAliases(span, req.Pronunciation)
		}
		for _, part := range chunkText(span, limit) {
			if part == "" {
				continue
			}
			if pending > 0 && len(chunks) > 0 {
				prev := &chunks[len(chunks)-1]
				join := " " + fmt.Sprintf(format, float64(pending)/1000) + " "
				if len(prev.text)+len(join)+len(part) <= limit {
					prev.text += join + part
					pending = 0
					continue
				}
				prev.pauseAfterMS = pending
			}
			chunks = append(chunks, speechChunk{text: part})
			pending = 0
		}
	}
	for _, m := range pausePattern.FindAllStringSubmatchIndex(text, -1) {
		add(text[start:m[0]])
		pending, _ = strconv.Atoi(text[m[2]:m[3]])
		start = m[1]
	}
	add(text[start:])
	return chunks
}
