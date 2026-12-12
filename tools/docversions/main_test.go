package main

import (
	"strings"
	"testing"

	"github.com/jmylchreest/colophon/internal/publish/cloudflare"
)

func TestPublicationMenu(t *testing.T) {
	item := func(ref, id string) cloudflare.Publication {
		return cloudflare.Publication{URL: "https://" + id + ".docs.pages.dev", CommitHash: strings.Repeat("a", 40), CommitMessage: marker + ref}
	}
	history := []cloudflare.Publication{
		item("refs/heads/main", "11111111"),
		item("refs/heads/main", "22222222"),
		item("refs/tags/v1.0.0-rc.1", "33333333"),
		item("refs/tags/2.0.0", "44444444"),
		item("refs/tags/v0.1.0", "main"),
		item("refs/tags/v1.2.3", "55555555"),
		{URL: "https://66666666.docs.pages.dev", CommitMessage: marker + "refs/tags/v0.0.44"},
		{URL: "https://77777777.docs.pages.dev", CommitHash: strings.Repeat("b", 40)},
		item("refs/heads/{{bad}}", "88888888"),
	}
	for _, ref := range []string{"refs/heads/main", "refs/tags/v1.2.3"} {
		out, err := render(ref, "docs", history)
		if err != nil {
			t.Fatal(err)
		}
		s := string(out)
		if !strings.Contains(s, "current "+label(ref)) || strings.Count(s, "https://") != 1 || !strings.Contains(s, "More versions") {
			t.Fatalf("%s: %s", ref, s)
		}
		target := "11111111"
		if ref == "refs/heads/main" {
			target = "55555555"
		}
		if !strings.Contains(s, "https://"+target+".docs.pages.dev/") {
			t.Fatal(s)
		}
	}
	for _, h := range [][]cloudflare.Publication{nil, history[:5]} {
		if out, err := render("refs/heads/main", "docs", h); err != nil || len(out) > 0 {
			t.Fatalf("single version produced %q, %v", out, err)
		}
	}
	if _, err := render("refs/tags/v1.0.0-rc.2", "docs", nil); err == nil {
		t.Fatal("prerelease accepted")
	}
}
