package build

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jmylchreest/colophon/internal/core"
	"github.com/jmylchreest/colophon/internal/generate"
)

type orderedSpeech struct{ calls *[]string }

func (f orderedSpeech) Generate(_ context.Context, req generate.SpeechRequest) (generate.SpeechResult, error) {
	*f.calls = append(*f.calls, "speech "+req.Text)
	return generate.SpeechResult{Bytes: []byte{1, 2}, SampleRate: 16000, Source: "raw"}, nil
}

type orderedImages struct{ calls *[]string }

func (f orderedImages) Generate(_ context.Context, req generate.ImageRequest) (generate.ImageResult, error) {
	*f.calls = append(*f.calls, "image "+req.Prompt)
	return generate.ImageResult{Bytes: pngBytes, MIME: "image/png"}, nil
}

func TestGenerationPrioritisesPublicationAcrossProviders(t *testing.T) {
	dir := t.TempDir()
	ar := newAudioResolver(core.SpeechGen{Provider: "minimax", OutputDir: dir, Concurrency: 1}, "", dir, "/", "", nil, true, true, func(string, string, string) string { return "" }, "en", nil, true, nil)
	gr := newGenResolver(core.ImageGen{Provider: "minimax", OutputDir: dir, Concurrency: 1}, "", dir, "", true, nil)
	var calls []string
	withSpeechGen(ar.resolved(""), orderedSpeech{&calls})
	withImageGen(gr.resolve(""), orderedImages{&calls})
	no := false
	var docs []sourceDoc
	for _, name := range []string{"draft", "published-refresh", "new-refresh", "published-missing", "new-missing"} {
		c := doc(name, name == "draft", nil)
		c.Body = name
		if name != "new-missing" {
			c.Frontmatter.Audio = &no
			c.Frontmatter.Hero = "gen:" + name
			if name == "published-refresh" || name == "new-refresh" {
				j := gr.note(c.Frontmatter.Hero, "")
				mustWrite(t, filepath.Join(dir, j.stem+".png"), "old image")
			}
		}
		docs = append(docs, sourceDoc{doc: c})
	}
	schedule := mediaSchedule{published: map[string]bool{"posts/published-refresh": true, "posts/published-missing": true}, write: func(string, []byte) error { return nil }}
	pages, _, _, err := buildPages(docs, true, time.Now(), "/", "", core.SlidesConfig{}, nil, "en", nil, gr, ar, true, nil, &schedule)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"speech new-missing", "image published-missing", "image draft", "image new-refresh", "image published-refresh"}
	if !slices.Equal(calls, want) {
		t.Fatalf("got %q, want %q", calls, want)
	}
	if len(pages) != len(docs) {
		t.Fatal("lost pages while scheduling media")
	}
}
