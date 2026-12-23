package main

import (
	"fmt"
	"os"
)

func mainBuild() {
	path := os.Args[2]
	outPath := os.Args[3]
	_, err := buildOpusFromWav(path, outPath)
	if err != nil { fmt.Println("err:", err); return }
	st, _ := os.Stat(outPath)
	fmt.Printf("built %s: %d bytes\n", outPath, st.Size())
}
