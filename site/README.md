# docs.colophon.blog

Edit the manual in this directory alongside the implementation. The three historical imports under `manual/.releases/` capture the runnable bilingual example for their original software tags. Subsequent release tags use their own committed manual tree. The `dev` edition follows main.

The workflow builds Colophon from the trusted main checkout with full tag history. It runs `tools/gendocs` to generate the existing reference and guide routes from the binary and repository sources, then deploys the configured Cloudflare Pages project. Only the Pages token is required in the `docs-production` Actions environment. Pull requests render the proposed manual without deploy credentials.

The docs generator copies the canonical theme showcase and its media into the generated site. The documentation workflow checks the rendered showcase at `/showcase/` and the Groups directory at `/groups/` before deployment.

## Publishing release notes

Add a level-two heading such as `## v0.0.42` to `docs/changelog.md` and write
the changes in Markdown before tagging. Keep the full tag history in the checkout.
The generator matches local stable tags to headings, ignoring snapshots and
nested module tags. It produces one `type: changelog` entry per release from
the first documented tag onwards, ordered by version with dates from Git.
The original reference page keeps its existing anchors.

Run `go run ./tools/gendocs -release-notes v0.0.41` to preview the Markdown
sent to the release host. The docs site uses internal guide links and the
release host uses repository links. Both workflows read local files independently.
When an entry is missing after the first documented release, the generator
links to the comparison with the previous stable tag. This keeps the release
discoverable without publishing raw merge messages.
