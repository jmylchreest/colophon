package main

import (
	"os"
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/generate"
	"github.com/jmylchreest/colophon/internal/skills"
)

func TestReferenceSources(t *testing.T) {
	t.Setenv("MINIMAX_API_KEY", "private-test-value")
	for _, src := range []string{"image-generation.md", "text-to-speech.md", "skills.md", "themes.md", "content.md", "writing.md"} {
		t.Run(src, func(t *testing.T) {
			old := docsDir
			docsDir = "../../docs"
			defer func() { docsDir = old }()
			raw, err := os.ReadFile(docsDir + "/" + src)
			if err != nil {
				t.Fatal(err)
			}
			body, err := expandReference(src, string(raw))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(body, "<!-- generated:") || strings.Contains(body, "private-test-value") {
				t.Fatal("unexpanded directive or secret in generated text")
			}
			switch src {
			case "skills.md":
				all, err := skills.Embedded()
				if err != nil {
					t.Fatal(err)
				}
				for _, skill := range all {
					if !strings.Contains(body, "| `"+skill.Name+"` |") {
						t.Error(skill.Name)
					}
				}
			case "image-generation.md", "text-to-speech.md":
				names := generate.Providers()
				if src == "text-to-speech.md" {
					names = generate.SpeechProviders()
				}
				for _, name := range names {
					if !strings.Contains(body, "| `"+name+"` |") {
						t.Error(name)
					}
				}
			case "content.md":
				if err := checkFields(strings.Replace(body, "| `slides` |", "| `missing` |", 1)); err == nil {
					t.Error("missing field passed validation")
				}
			case "themes.md":
				if !strings.Contains(body, "`manual_versions`,") {
					t.Error("missing shared version links")
				}
			}
		})
	}
}
