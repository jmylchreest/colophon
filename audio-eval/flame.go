package main

import (
	"fmt"
	"os"

	mp3 "github.com/imclaren/go-flame-mp3"
)

func encodeFlame(path string, outPath string, kbps int) (int, error) {
	w, err := parseWav(path)
	if err != nil { return 0, err }
	cfg, err := mp3.NewConfig(w.Rate, mp3.Mono, kbps)
	if err != nil { return 0, err }
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil { return 0, err }
	defer f.Close()
	enc, err := mp3.NewEncoder(f, cfg)
	if err != nil { return 0, err }
	if w.Rate != 48000 && w.Rate != 44100 && w.Rate != 16000 { fmt.Println("untested sample rate:", w.Rate) }
	if err := enc.Write16(w.Samples); err != nil { return 0, err }
	if err := enc.Close(); err != nil { return 0, err }
	st, _ := os.Stat(outPath)
	return int(st.Size()), nil
}

func mainFlame() {
	path := os.Args[2]
	outPath := os.Args[3]
	size, err := encodeFlame(path, outPath, 128)
	if err != nil { fmt.Println("err:", err); return }
	fmt.Printf("flame mp3: %d bytes\n", size)
}
