#!/usr/bin/env bash
# Publish a prepared pair of PKGBUILDs. Retrying skips identical commits.
set -euo pipefail
: "${AUR_EMAIL:?}" "${AUR_USERNAME:?}"
cd "${1:?provide the prepared package directory from prepare.sh}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
read_version() {
  awk '$1 == "pkgver" {v=$3} $1 == "pkgrel" {r=$3} END {print v "-" r}' "$1"
}
for package in colophon colophon-bin; do
  new=$(read_version "$package/.SRCINFO")
  repo="$tmp/$package"
  git clone -q "ssh://aur@aur.archlinux.org/$package.git" "$repo"
  if [[ -f "$repo/.SRCINFO" ]]; then
    old=$(read_version "$repo/.SRCINFO")
    if (( $(vercmp "$new" "$old") < 0 )); then
      echo "AUR already has $package $old, newer than $new" >&2
      exit 1
    fi
  fi
  cp "$package"/{PKGBUILD,.SRCINFO} "$repo/"
  git -C "$repo" add -- PKGBUILD .SRCINFO
  if ! git -C "$repo" diff --cached --quiet; then
    git -C "$repo" -c user.name="$AUR_USERNAME" -c user.email="$AUR_EMAIL" commit -qm "Package $package $new"
    git -C "$repo" push origin HEAD:master
  fi
done
