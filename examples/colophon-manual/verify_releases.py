"""Rebuild the tagged CLIs and check the observations in the example manual."""

import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tarfile
import tempfile

EXAMPLE = Path(__file__).resolve().parent
# Resolve tags to commits before building so moving a tag cannot change the evidence.
RELEASES = (
    ("v0.0.34", "44f874800b39a4bf7d2b3ff738ca9a88cf42cf0f", 4, False),
    ("v0.0.35", "3bd18e869de21c70a2b1cc9aa30a27e8b89233ee", 2, False),
    ("v0.0.36", "b761bc1f92824bc5328c9a9e5f7976508f5d13f8", 2, True),
)


def run(directory, *args, capture=True):
    return subprocess.run(
        args, cwd=directory, check=True, text=True, capture_output=capture,
        env={**os.environ, "SITE_URL": "http://localhost:8080"},
    )


def check(label, actual, expected):
    if actual != expected:
        raise ValueError(f"{label}: expected {expected!r}, got {actual!r}")


def verify(tag, commit, deliveries, highlighter, scratch):
    check(tag, run(EXAMPLE, "git", "rev-parse", tag + "^{}").stdout.strip(), commit)
    source = scratch / "source"
    source.mkdir()
    archive = scratch / "release.tar"
    repo = run(EXAMPLE, "git", "rev-parse", "--show-toplevel").stdout.strip()
    run(repo, "git", "archive", "-o", archive, commit)
    with tarfile.open(archive) as tar:
        tar.extractall(source, filter="data")

    cli = scratch / "colophon"
    run(source, "go", "build", "-buildvcs=false", "-trimpath", "-ldflags",
        f"-X github.com/jmylchreest/colophon/internal/cli.version={tag}",
        "-o", cli, "./cmd/colophon", capture=False)

    sample = scratch / "site"
    sample.mkdir()
    for subdir in ("authors", "content"):
        shutil.copytree(EXAMPLE / subdir, sample / subdir)
    shutil.copy(EXAMPLE / "colophon.yaml", sample)
    check("version", run(sample, cli, "--version").stdout.strip(), tag)
    run(sample, cli, "doctor")
    run(sample, cli, "build")
    public = sample / "public"
    manifest_file, = (public / "_search").glob("manifest*.json")
    manifest = json.loads(manifest_file.read_bytes())
    check("indexed documents", manifest["docCount"], 2)
    check("shards", len(manifest["shards"]), 19)

    results = json.loads(run(sample, cli, "search", "newsreader", "--json").stdout)
    check("search URLs", [result["URL"] for result in results], ["/posts/first-build/"])
    feed = json.loads((public / "feed.json").read_bytes())
    check("feed titles", sorted(item["title"] for item in feed["items"]),
          ["A feed in two languages", "Un canal en dos idiomas"])

    post = (public / "posts/first-build/index.html").read_text()
    check("focusable code", '<pre tabindex="0"><code class="language-sh">' in post, True)
    check("highlighter", "vendor/highlight/highlight.min.js" in post, highlighter)
    plan = run(sample, cli, "syndicate", "--env", "preview", "--dry-run")
    totals = re.findall(r"\bwould_post=(\d+)\b", plan.stdout + plan.stderr)
    check("planned deliveries", totals, [str(deliveries)])
    if tag in {"v0.0.35", "v0.0.36"}:
        check("bundled Go example",
              (EXAMPLE / "manual/publishing/testdata/lang.go").read_bytes(),
              (source / "internal/core/lang.go").read_bytes())

    print(f"{tag}  {commit[:12]}  docs=2  shards=19  feed_items=2  "
          f"would_post={deliveries}  highlighter={highlighter}", flush=True)


if __name__ == "__main__":
    for release in RELEASES:
        with tempfile.TemporaryDirectory() as directory:
            verify(*release, Path(directory))
