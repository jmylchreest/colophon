# Arch Linux packages

Install `colophon-bin` for the prebuilt Linux binary or `colophon` to compile the same release from source. Both install `/usr/bin/colophon` and support x86_64 and aarch64.

The Build Release workflow publishes both packages after a stable GitHub release has uploaded its archives and checksums. The AUR job renders the recipes for that tag in an Arch environment, checks both binary archive hashes against GitHub release asset digests, and pushes each package to its own AUR repository. It uses the repository secrets `AUR_SSH_KEY`, `AUR_USERNAME` and `AUR_EMAIL`.

For v0.0.54 and later, retry publication with the existing GitHub release assets. Replace the example tag with the stable release you want to publish.

```sh
gh workflow run aur.yml --ref main -f tag=v0.0.54 -F publish=true
```

Earlier tags already contain a binary PKGBUILD that conflicts with the generated recipe. Retries skip unchanged packages and refuse to replace a newer AUR version. The binary recipe is generated from [the inline config](../../.github/workflows/aur.yml). The source package retains its custom PKGBUILD.
For local checks, install PyYAML and set GHA_AUR_DIR to a checkout of jmylchreest/gha-aur at the version used by the workflow and run `contrib/aur/prepare.sh v0.0.54`. Build the prepared recipes in the printed output directory with makepkg.
