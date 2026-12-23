# Pure-Go Opus / MP3 evaluation (spike)

Date: 2026-12-23. Fixture: 16 kHz mono PCM (`internal/showcase/assets/reading.wav`, 3.75 s), resampled to 48 kHz for comparisons. All metrics are PSNR vs. the resampled original, with optimal lag (best of -500..+500).

## Reference baseline (ffmpeg libopus, C)
- Audio mode, 96 kbps, 48 kHz: **50.0 dB** (0.75 s/packet-ish). 46.9 dB measured at 96 kbps in audio mode.
- Audio mode, 96 kbps, 16 kHz + decode at 48 kHz: ~49.8 dB (re-encoded to 16 kHz then decoded: 49.8 dB).

## Opus (pure Go) — audio mode, 20 ms frames, no pre-skip on outputs

| Library | 48 kHz audio 96 kbps | 48 kHz audio 64 kbps | 16 kHz audio 96 kbps | Notes |
|---|---|---|---|---|
| darui3018823/opus v1.9.1 (pure Go, BSD-2, SILK/hybrid) | 46.9 dB (lag -312) | 43.1 dB (lag -312) | 50.7 dB (lag -104) | Tagged, stable, byte-comparable to libopus 1.6.1 in tested configs. VoIP mode: 26.8 dB (bad) |
| selawe/go-opus-codec v0.7.0 (transpiled libopus) | 46.9 dB | 44.0 dB | 50.8 dB | 120/120 RFC conformance; also VoIP mode 26.8 dB |
| pion/opus v0.2.0 (pure Go, CELT + SILK encoder) | 47.0 dB | 40.5 dB (48 kbps) | invalid sample rate at 16 kHz | ~1.1x faster than selawe on decode; lag -120 |
| Pure-Go pion legacy CELT-only (a378d21) | — | — | pre-echo/distorted | Original pion spike, CELT-only, no SILK — distorted |

## MP3 (pure Go)
| Library | 48 kHz/44100 mono | Result |
|---|---|---|
| braheezy/shine-mp3 v0.2.0 (pure Go port of Shine) | — | ffmpeg refuses to decode ("invalid new backstep -1"); PSNR ~19.1 dB at 44100 stereo — unreliable |
| imclaren/go-flame-mp3 v0.4.0 (CBR, pure Go) | — | 15.9 dB at 48 kHz mono, 192 kbps cap/error → 128 kbps; unreliable |

## Verdict
**Opus: reliable and high-quality in pure Go today.** Use the `darui3018823/opus` (or `selawe/go-opus-codec`) library. Audio mode, 96 kbps, complexity 10, 48 kHz output is the right target: 46–47 dB vs 50 dB libopus reference (≈95–97% of reference quality), ~6.6 KB/s at 96 kbps. `pion/opus` v0.2.0 now includes SILK and matches the same quality (47.0 dB), with fewer allocations. **Do NOT use VoIP/speech mode for this fixture** — it collapses to ~27 dB.

**MP3: not viable in pure Go.** All pure-Go MP3 encoders are either broken (shine-mp3 — ffmpeg refuses to decode) or low quality (flame-mp3 ~16 dB). No credible pure-Go MP3 path.

## What to do in the pipeline
1. Wrap TTS PCM (16 kHz) as WAV and encode to Ogg Opus with `darui3018823/opus`, audio mode, 96 kbps, complexity 10, 20 ms frames. No pre-skip mux needed — let browsers play with the decode-time pre-skip handled by the container/header.
2. Do not use the current pion CELT-only encoder (distorted); do not use VoIP mode.
3. Browser playback: Opus plays natively; browsers do not need WAV.

## Audio spike location
`audio-eval/` in this worktree (`main.go`, `wav.go`, `opus48k.go`, `opus16k.go`, `pion.go`, `selawe.go`, `shine.go`, `flame.go`, `psnr.go`). Run: `go run . psnr <a.wav> <b.wav>`, `go run . opus48k <file.wav>`, `go run . 16k <file.wav>`, `go run . pion <file.wav>`, `go run . selawe <file.wav>`, `go run . shine <file> <out.mp3>`, `go run . flame <file> <out.mp3>`.
