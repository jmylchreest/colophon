# docs.colophon.blog

## Published versions

The workflow publishes one static site on pushes to main and stable release tags. The root tracks main. Each reachable stable tag with a manual generator (starting at v0.0.37) gets a permanent path such as `/v/0.0.47/`. When main points at the newest release, the selector shows just its tag. Otherwise main appears first.

Each tag supplies its own CLI, guides and reference. Page metadata uses the same release label as the version menu, including `main` for unreleased changes. The current theme renders them with a separate search index per version. Every page gets the same list of versions in HTML, so switching versions works without JavaScript. The build also writes the list to `/versions.json`. The Git-backed example in `site/manual/` keeps its own editions under `/docs/`.

To rebuild everything from a full checkout with tags, run these commands from the repository root on main after generating the current guides.

```sh
tools/docversions/snapshots.sh
go run ./tools/docversions
```

The first command compiles and runs code from the release tags. Run it without deployment credentials. It caches generated Markdown under `site/.editions/` by commit. Deleting that cache forces regeneration. The second command assembles `site/public/`. Both directories are ignored by Git. Pull requests run the build checks. Only the production step passes `--allow-publish` to deploy the assembled tree through Colophon’s Pages publisher.

The docs generator copies the canonical theme showcase and its media into the generated site. The documentation workflow checks the rendered showcase at `/showcase/` and the Groups directory at `/groups/` before deployment.

## Update the guides

Edit the Markdown in `docs/`. From the repository root, build the CLI and generate a fresh copy in a temporary directory before comparing it with the current manual.

```sh
preview=$(mktemp -d)
go build -o "$preview/colophon" ./cmd/colophon
go run ./tools/gendocs -bin "$preview/colophon" -site "$preview"
diff -ru site/content "$preview/content"
```

The generator replaces the target content directory. Leave out `-site` to refresh the ignored files in `site/content` once you’ve checked the changes.

Provider defaults come from the image and speech registries. Each embedded skill supplies `metadata.short-description`. The configuration index uses YAML field names, and the theme guide lists the initial page and listing context keys. Keep the explanations and annotated YAML examples in the guides. If a new frontmatter field lacks an explanation, the build reports its name.

The writing guide supplies the Markdown and illustration for a temporary project. The generator creates a draft with the CLI, builds the published example and checks its article, home page, tag and feed. The site renders the same Markdown below the code sample.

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

## Preview both sites together

Run `colophon serve --addr 127.0.0.1:8474` from the website’s `www/` directory and `colophon serve --addr 127.0.0.1:8479` from the generated manual project in `site/`. Links follow the same local environment in both directions. Both servers discover their addresses automatically, so the ports can change. For hosted preview builds, set `WEBSITE_PREVIEW_URL` to the other project’s deployed preview root. Leave it unset to use public links. Production retains the public URLs.
