package build

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jmylchreest/colophon/internal/core"
)

const maxAttachmentSourceBytes = 4 << 20

type attachmentSource struct {
	owner, ref, downloadPath, viewPath string
	data                               []byte
}

func readAttachmentSource(ctx context.Context, it included, ref, outPath string) (*attachmentSource, error) {
	if !fs.ValidPath(outPath) || outPath == "." {
		return nil, fmt.Errorf("source attachment output must stay within the site")
	}
	resolved, ok := it.src.Resolve(ctx, ref)
	if !ok {
		return nil, fmt.Errorf("cannot resolve source file")
	}
	// Check filesystem sources before opening so a pipe cannot block the build.
	if filepath.IsAbs(resolved) {
		info, err := os.Stat(resolved)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("source must be a regular file")
		}
	}
	rc, err := it.src.Open(ctx, ref)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	if file, ok := rc.(fs.File); ok {
		info, err := file.Stat()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("source must be a regular file")
		}
	}
	data, err := io.ReadAll(io.LimitReader(rc, maxAttachmentSourceBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAttachmentSourceBytes || !utf8.Valid(data) || bytes.ContainsFunc(data, func(r rune) bool {
		return unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' && r != '\f'
	}) {
		return nil, fmt.Errorf("source must contain at most 4 MiB of UTF-8 text")
	}
	// The full output path identifies nested attachments that share a basename.
	key := sha256.Sum256([]byte(outPath))
	viewPath := path.Join(it.slug, "_source", fmt.Sprintf("%x.html", key[:8]))
	return &attachmentSource{owner: it.src.ID(), ref: ref, downloadPath: outPath, viewPath: viewPath, data: data}, nil
}

func indexAttachmentSources(pages []page, assets []assetRef) (map[string]*attachmentSource, error) {
	sources := make(map[string]*attachmentSource)
	var copies map[string]assetRef
	for _, p := range pages {
		for _, a := range p.Attachments {
			s := a.source
			if s == nil {
				continue
			}
			if copies == nil {
				copies = make(map[string]assetRef, len(assets))
				for _, asset := range assets {
					copies[asset.outPath] = asset
				}
			}
			asset, ok := copies[s.downloadPath]
			if !ok || asset.src.ID() != s.owner || asset.srcPath != s.ref {
				return nil, fmt.Errorf("%s: source attachment %q conflicts with another asset at %q", p.SourcePath, s.ref, s.downloadPath)
			}
			if previous := sources[s.downloadPath]; previous != nil && !bytes.Equal(previous.data, s.data) {
				return nil, fmt.Errorf("%s: source attachment %q changed during the build", p.SourcePath, s.ref)
			}
			sources[s.downloadPath] = s
		}
	}
	return sources, nil
}

func emitAttachmentSources(write func(string, []byte) error, pages []page, basePath, baseURL string, router *core.Router, exists func(string) bool) error {
	views := make(map[string]string)
	for _, p := range pages {
		for _, a := range p.Attachments {
			s := a.source
			if s == nil {
				continue
			}
			if previous, ok := views[s.viewPath]; ok && previous == s.downloadPath {
				continue
			}
			if exists(s.viewPath) {
				return fmt.Errorf("%s: attachment source view %q conflicts with another output", p.SourcePath, s.viewPath)
			}
			post, download, themeBase := basePath+p.URL, a.URL, basePath
			if router.AssetURL(s.viewPath) != "" {
				post, download, themeBase = absURL(baseURL, p.URL), a.Abs, strings.TrimRight(baseURL, "/")+"/"
			}
			view := renderAttachmentSource(a, post, download, themeBase, s.data)
			if err := write(s.viewPath, []byte(view)); err != nil {
				return fmt.Errorf("%s: write source view for %q: %w", p.SourcePath, s.ref, err)
			}
			views[s.viewPath] = s.downloadPath
		}
	}
	return nil
}

func renderAttachmentSource(a pageAttachment, post, download, basePath string, data []byte) string {
	title := html.EscapeString("Source for " + a.Label)
	base := html.EscapeString(basePath)
	class := "language-plaintext"
	switch strings.ToLower(path.Ext(a.Name)) {
	case ".js", ".mjs", ".cjs":
		class = "language-javascript"
	case ".html", ".htm", ".xml", ".svg":
		class = "language-xml"
	case ".css", ".go", ".json", ".yaml", ".sql", ".diff":
		class = "language-" + strings.ToLower(strings.TrimPrefix(path.Ext(a.Name), "."))
	case ".sh", ".bash":
		class = "language-bash"
	case ".py":
		class = "language-python"
	case ".ts":
		class = "language-typescript"
	}
	// Encode carriage returns so the HTML parser does not normalize CRLF in the source.
	code := strings.ReplaceAll(html.EscapeString(string(data)), "\r", "&#13;")
	action := "Download"
	if a.inline {
		action = "Open"
	}
	return `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + title + `</title>
<link rel="stylesheet" href="` + base + `style.css">
<style>
  #file-source {
    --source-fg: #181818;
    --source-bg: #fff;
    --source-keyword: #80204a;
    --source-literal: #184276;
    --source-string: #214f29;
    --source-comment: #4c4c4c;
    color: var(--source-fg);
    background: var(--source-bg);
  }
  #file-source code { color: inherit; background: transparent; }
  #file-source :is(.hljs-keyword, .hljs-type, .hljs-built_in, .hljs-tag) { color: var(--source-keyword); }
  #file-source :is(.hljs-number, .hljs-literal, .hljs-title, .hljs-attr) { color: var(--source-literal); }
  #file-source :is(.hljs-string, .hljs-regexp) { color: var(--source-string); }
  #file-source :is(.hljs-comment, .hljs-quote) { color: var(--source-comment); }
  @media (prefers-color-scheme: dark) {
    #file-source {
      --source-fg: #f5f5f5;
      --source-bg: #181818;
      --source-keyword: #ffadc9;
      --source-literal: #a8caff;
      --source-string: #a9dda5;
      --source-comment: #c4c4c4;
    }
  }
</style>
<script defer src="` + base + `vendor/highlight/highlight.min.js" onload="hljs.highlightAll()"></script>
</head><body>
<main class="prose" style="max-inline-size:75rem;margin-inline:auto;padding:1rem;">
<h1>` + title + `</h1>
<p><a href="` + html.EscapeString(post) + `">Back to post</a> · <a href="` + html.EscapeString(download) + `"` + a.downloadAttr() + `>` + action + ` ` + html.EscapeString(a.Name) + `</a></p>
<button type="button" id="copy-source" hidden>Copy source</button>
<span id="copy-status" role="status"></span>
<pre id="file-source" tabindex="0" aria-label="File source" style="overflow:auto;"><code class="` + class + `">` + code + `</code></pre>
</main>
<script>
(() => {
  if (!navigator.clipboard || !navigator.clipboard.writeText) return;
  const source = document.querySelector("pre code").textContent;
  const button = document.getElementById("copy-source");
  const status = document.getElementById("copy-status");
  button.hidden = false;
  button.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(source);
      status.textContent = "Source copied.";
    } catch {
      status.textContent = "Copy failed. Select the source to copy it manually.";
    }
  });
})();
</script>
</body></html>
`
}
