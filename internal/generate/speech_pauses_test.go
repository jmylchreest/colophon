package generate

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSpeechPauses(t *testing.T) {
	req := SpeechRequest{Text: PauseToken(700) + "First." + PauseToken(350) + PauseToken(500) + "Second." + PauseToken(350)}
	for _, tc := range []struct{ driver, model, want string }{
		{driverMiniMax, "speech-2.8-hd", "First. <#0.50#> Second."},
		{driverElevenLabs, "eleven_multilingual_v2", `First. <break time="0.50s" /> Second.`},
		{driverElevenLabs, "eleven_v3", "First. Second."},
		{driverMiniMax, "future", "First. Second."},
	} {
		req.Model = tc.model
		got := speechChunks(req, tc.driver, 100)
		if len(got) != 1 || got[0].text != tc.want || got[0].pauseAfterMS != 0 {
			t.Errorf("%s: %+v", tc.model, got)
		}
	}
	req.Model = "speech-2.8-hd"
	got := speechChunks(req, driverMiniMax, 12)
	if len(got) != 2 || got[0] != (speechChunk{"First.", 500}) || got[1] != (speechChunk{"Second.", 0}) {
		t.Fatal(got)
	}
}

func TestMiniMaxPauseAcrossRequests(t *testing.T) {
	var firstCalls, lastCalls atomic.Int32
	first := strings.Repeat("a", minimaxTextLimit)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Text string }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		if request.Text == first {
			firstCalls.Add(1)
		} else if request.Text == "last" && lastCalls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if request.Text != first && request.Text != "last" {
			t.Errorf("unexpected text %q", request.Text)
		}
		_, _ = io.WriteString(w, `{"data":{"audio":"0102"}}`)
	}))
	defer server.Close()
	driver := minimaxSpeech{endpoint: server.URL, retry: RetryPolicy{MaxAttempts: 2}}
	got, err := driver.Generate(context.Background(), SpeechRequest{Model: "speech-2.8-hd", Text: first + PauseToken(350) + "last"})
	if err != nil {
		t.Fatal(err)
	}
	if firstCalls.Load() != 1 || lastCalls.Load() != 2 {
		t.Fatalf("chunk requests: first=%d last=%d", firstCalls.Load(), lastCalls.Load())
	}
	want := append([]byte{1, 2}, make([]byte, 11200)...)
	want = append(want, 1, 2)
	if !bytes.Equal(got.Bytes, want) {
		t.Errorf("expected 350 ms of silence between two samples, got %d bytes", len(got.Bytes))
	}
}
