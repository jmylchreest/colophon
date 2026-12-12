#!/usr/bin/env bash
# Run without deployment credentials. Each release describes its own CLI and guide set.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
dest="$PWD/site/.editions"
mkdir -p "$dest"
scratch=$(mktemp -d)
cleanup() {
  if [[ -e "$scratch/src/.git" ]]; then
    git worktree remove --force "$scratch/src"
  fi
  rm -rf "$scratch"
}
trap cleanup EXIT
touch "$scratch/editions"
git tag --merged HEAD --list 'v*' --sort=-version:refname > "$scratch/tags"
while IFS= read -r tag; do
  [[ "$tag" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || continue
  sha=$(git rev-parse "refs/tags/$tag^{commit}")
  git cat-file -e "$sha:tools/gendocs/main.go" 2>/dev/null || continue
  if [[ ! -d "$dest/$sha/content" ]]; then
    echo "Generating manual for $tag" >&2
    git worktree add --quiet --detach "$scratch/src" "$sha"
    (
      cd "$scratch/src"
      export COLOPHON_TELEMETRY=off
      go build -o "$scratch/colophon" ./cmd/colophon
      go run ./tools/gendocs -bin "$scratch/colophon" -site "$scratch/generated"
    ) </dev/null
    test -s "$scratch/generated/content/cli/index.md"
    test -s "$scratch/generated/content/start/index.md"
    git worktree remove --force "$scratch/src"
    mv "$scratch/generated" "$dest/$sha"
  fi
  echo "$tag $sha" >> "$scratch/editions"
done < "$scratch/tags"
mv "$scratch/editions" "$dest/editions"
