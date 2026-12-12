# docs.colophon.blog

Edit the manual in this directory alongside the implementation. The three historical imports under `manual/.releases/` capture the runnable bilingual example for their original software tags. Subsequent release tags use their own committed manual tree. The `dev` edition follows main.

The workflow builds Colophon from the trusted main checkout with full tag history. It runs `tools/gendocs` to generate the existing reference and guide routes from the binary and repository sources, then deploys the configured Cloudflare Pages project. Only the Pages token is required in the `docs-production` Actions environment. Pull requests render the proposed manual without deploy credentials.

The docs generator copies the canonical theme showcase and its media into the generated site. The documentation workflow checks the rendered showcase at `/showcase/` and the Groups directory at `/groups/` before deployment.

## Publishing release notes

Use a full Git checkout with tags. Both workflows read the same local history.
A stable tag such as `v0.0.43` selects the commits since the highest earlier
stable version in its ancestry. Snapshots, module tags and merge commits are
excluded. A squash merge contributes its final subject and body, so put the
reader-facing change in the merge title.

- `feat(reader): Add bookmarks`, `fix: Preserve links` and `perf: Cache files`
  produce features, fixes and performance sections.
- A `!` before the colon or a `BREAKING CHANGE:` or `BREAKING-CHANGE:` line
  in the body takes precedence. Put the migration advice on that line.
- Routine `build`, `chore`, `ci`, `deps`, `docs`, `refactor`, `style` and
  `test` commits are omitted. Other subjects appear under Other changes.
  A release with no remaining entries gets a maintenance summary.

Run `go run ./tools/gendocs -release-notes v0.0.43` after tagging to preview
the Markdown sent to the release host. The existing version action supplies
the tag in CI. The installer action only installs the CLI.

The docs build writes one `type: changelog` file per release under
`site/content/releases/` and builds the combined reference from the same
notes. Both the content tree and the rendered site are ignored by Git.
To retain the published v0.0.29 through v0.0.42 summaries and links, the
generator reads the historical file from the v0.0.42 tag. There is no
changelog file to maintain in the working tree.
