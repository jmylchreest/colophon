package main

import (
	"fmt"
	"os"

	shine "github.com/braheezy/shine-mp3/pkg/mp3"
)

func encodeShine(path string, outPath string) (int, error) {
	w, err := parseWav(path)
	if err != nil { return 0, err }
	enc := shine.NewEncoder(w.Rate, 2)
	fmt.Println("shine sample rate:", w.Rate, "samples:", len(w.Samples))
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil { return 0, err }
	defer f.Close()
	err = enc.Write(f, w.Samples)
	if err != nil { return 0, err }
	st, _ := os.Stat(outPath)
	return int(st.Size()), nil
}

func mainShine() {
	path := os.Args[2]
	outPath := os.Args[3]
	size, err := encodeShine(path, outPath)
	if err != nil { fmt.Println("err:", err); return }
	fmt.Printf("shine mp3: %d bytes\n", size)
}
