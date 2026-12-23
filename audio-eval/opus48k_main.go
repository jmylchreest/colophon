package main

import (
	"fmt"
	"os"

	opus "github.com/darui3018823/opus"
)

func main48k() {
	path := os.Args[2]
	for _, spec := range []struct{ application opus.Application; bitrate int; label string }{
		{opus.ApplicationVOIP, 48000, "voip-48kbps"},
		{opus.ApplicationVOIP, 96000, "voip-96kbps"},
		{opus.ApplicationAudio, 96000, "audio-96kbps"},
		{opus.ApplicationAudio, 64000, "audio-64kbps"},
	} {
		p, total, err := encodeDecodeOpus48k(path, spec.bitrate, spec.application, 10)
		if err != nil { fmt.Println(spec.label, "err:", err); continue }
		fmt.Printf("%s: PSNR=%.1f dB total=%d bytes\n", spec.label, p, total)
	}
}
