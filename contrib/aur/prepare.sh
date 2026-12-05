#!/usr/bin/env bash
# Run as an unprivileged Arch user with base-devel, pacman-contrib and curl.
set -euo pipefail
tag=${1:?expected a stable release tag}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Expected a stable release tag" >&2; exit 1; }
version=${tag#v}
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
base=https://github.com/jmylchreest/colophon/releases/download
curl -fsSL --retry 3 "$base/$tag/checksums.txt" -o "$tmp/checksums.txt"
for package in colophon colophon-bin; do
  (
    cd "$package"
    sed -i "s/^pkgver=.*/pkgver=$version/" PKGBUILD
    export SRCDEST="$tmp"
    updpkgsums
    makepkg --printsrcinfo > .SRCINFO
  )
done
for pair in x86_64:amd64 aarch64:arm64; do
  arch=${pair%:*}
  file=colophon_${version}_linux_${pair#*:}.tar.gz
  expected=$(awk -v name="$file" '$2 == name {print $1}' "$tmp/checksums.txt")
  actual=$(awk -v field="sha256sums_$arch" '$1 == field {print $3}' colophon-bin/.SRCINFO)
  [[ $expected =~ ^[a-f0-9]{64}$ && $expected == "$actual" ]] || {
    echo "Release checksum mismatch for $file" >&2
    exit 1
  }
done
