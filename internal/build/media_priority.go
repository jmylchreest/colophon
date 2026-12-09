package build

import (
	"bytes"
	"fmt"
	"os"

	"github.com/yuin/goldmark/parser"

	"github.com/jmylchreest/colophon/internal/core"
)

type mediaSchedule struct {
	published map[string]bool
	write     func(string, []byte) error
}

func renderPostBody(it included, links linkResolver, basePath, baseURL string, router *core.Router, gr *genResolver) (string, error) {
	var buf bytes.Buffer
	body := preprocessCallouts(resolveWikilinks(rewriteAssetURLs(rewriteGenRefs(it.c.Body, it.c.Frontmatter.ImageProfile, basePath, baseURL, router, gr), it.slug, router), links))
	ctx := parser.NewContext()
	ctx.Set(groupLinksKey, links)
	if err := sharedMarkdown.Convert([]byte(body), &buf, parser.WithContext(ctx)); err != nil {
		return "", fmt.Errorf("%s: %w", it.c.SourcePath, err)
	}
	return buf.String(), nil
}

// Inspect cache identities before spending quota. The planning jobs are discarded:
// a missing inline image can change the final spoken transcript when it is generated.
func mediaGroups(items []included, links linkResolver, basePath, baseURL string, router *core.Router, gr *genResolver, ar *audioResolver, imageGen bool, published map[string]bool) ([][]included, error) {
	defer func() { gr.jobs = map[string]*genJob{}; ar.jobs = map[string]*audioJob{} }()
	var groups [8][]included
	for _, it := range items {
		missing, err := missingGeneratedMedia(it, links, basePath, baseURL, router, gr, ar, imageGen)
		if err != nil {
			return nil, err
		}
		rank := 0
		if !missing {
			rank += 4
		}
		if it.c.Frontmatter.Draft || it.embargoed {
			rank += 2
		}
		if published[it.slug] {
			rank++
		}
		groups[rank] = append(groups[rank], it)
	}
	var batches [][]included
	for _, group := range groups {
		if len(group) > 0 {
			batches = append(batches, group)
		}
	}
	return batches, nil
}

func missingGeneratedMedia(it included, links linkResolver, basePath, baseURL string, router *core.Router, gr *genResolver, ar *audioResolver, imageGen bool) (bool, error) {
	fm := it.c.Frontmatter
	for _, ref := range docRefs(it.c) {
		j := gr.note(ref.Ref, fm.ImageProfile)
		if j == nil {
			continue
		}
		name, n, ok := findCached(j.ri.cacheDir, j.stem)
		if !ok {
			name, n, ok = findCached(j.ri.cacheDir, j.legacyStem)
		}
		if ok && n > 0 && (j.ri.reuseContent || gr.sidecarRenderMatches(j, name)) {
			j.filename = name
		} else if imageGen {
			return true, nil
		}
	}
	if !ar.generateAI || fm.AudioFile != "" || !ar.wantsAudio(fm.Audio) {
		return false, nil
	}
	html, err := renderPostBody(it, links, basePath, baseURL, router, gr)
	if err != nil {
		return false, err
	}
	_, _, _, out, ok := ar.registerTTS(it.slug, StripDeckMarkers(html), it.lang, fm.AudioVoice, fm.Author, resolvePersona(fm), fm.SpeechProfile)
	if !ok {
		return false, nil
	}
	j := ar.jobs[out]
	candidates := append([]string{j.cache, j.legacy, j.untimedCache}, j.priorTimingCaches...)
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && info.Size() > 0 && (j.rs.reuseContent || sidecarRenderMatches(p, j.rs.provider, j.req.Model, j.req.Voice)) {
			return false, nil
		}
	}
	return true, nil
}
