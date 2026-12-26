#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
export CONFIG_FILE=".github/workflows/aur.yml#jobs.preview.with.config"
export GITHUB_REPOSITORY=jmylchreest/colophon
: "${GHA_AUR_DIR:?Set GHA_AUR_DIR to a checkout of jmylchreest/gha-aur}"
mkdir -p dist
out=$(mktemp -d dist/aur-ready.XXXXXXXX)
python "$GHA_AUR_DIR/prepare.py" "colophon colophon-bin" "${1:?expected tag}" "$out"

version=${1#v}
curl -fsSL --retry 3 "https://github.com/jmylchreest/colophon/releases/download/$1/checksums.txt" -o "$out/checksums.txt"
for pair in x86_64:amd64 aarch64:arm64; do
  arch=${pair%:*}
  file=colophon_${version}_linux_${pair#*:}.tar.gz
  expected=$(awk -v name="$file" '$2 == name {print $1}' "$out/checksums.txt")
  actual=$(awk -v field="sha256sums_$arch" '$1 == field {print $3}' "$out/colophon-bin/.SRCINFO")
  [[ $expected =~ ^[a-f0-9]{64}$ && $expected == "$actual" ]] || {
    echo "Release checksum mismatch for $file" >&2
    exit 1
  }
done
echo "Prepared packages in $out"
