---
type: documentation
title: Publish a manual from Git
description: Build documentation for release tags and development branches from the Markdown shipped with each commit.
docs:
  order: 40
---

This guide is for maintainers of the **website that hosts the manual**. It uses the version of the publishing engine that introduced Git-backed manuals and `colophon docs plan`. The historical Colophon 0.0.34, 0.0.35 and 0.0.36 binaries documented elsewhere in this manual predate those commands. A website can use a newer engine to publish documentation for an older application.

## Choose the published refs

In the site's `colophon.yaml`, configure the directory containing your application's Markdown. In this example the site configuration and the `manual/` directory share a Git repository.

```yaml
sites:
  - id: application
    title: Application guide
    base_url: "{env:SITE_URL:-http://localhost:8080}"
    theme: press
    search: lexical
    documentation:
      directory: manual
      git:
        tag_prefix: v
        branches:
          - {name: dev, ref: main}
          - {name: lts-next, ref: maintenance/1.x}
```

List the branches that exist in your repository. The public name is independent of the Git branch name. Versions come from stable tags such as `v1.2.3`. An application help link can target `/docs/v/1.2.3/` permanently. Unreleased changes on `main` appear under `/docs/branches/dev/`. Search from that page covers the development edition. The manual landing page selects the latest stable release, or the first configured branch when there are no applicable stable tags.

Write ordinary Markdown on the branch where the application change is made. For example, edit `manual/commands/import.md` in the same commit that changes `import`. An H1 can supply the title. Frontmatter is optional. The publisher derives the version boundaries and hashes from the committed files, so there is no `versions` list to advance and no per-page `since` field to edit.

## Select custom release tags

By default Colophon reads stable tags such as `v1.2.3`, removes the literal `v` prefix and sorts versions numerically. Set `tag_prefix: release/v` to do the same for `release/v1.2.3`. For other conventions, replace `tag_prefix` with a nonempty `tags` list under `documentation.git`.

```yaml
documentation:
  directory: manual
  git:
    tags:
      - regex: '^api-v(?P<version>.+)$'
      - glob: 'release/api/**'
    exclude:
      - glob: '**/*-dev.*'
      - regex: 'release/api/archive/.*'
    sort: semver
    latest: "1.2.3"
```

This example publishes `api-v1.2.3` at `/docs/v/1.2.3/` and `release/api/2.0.0-rc.1` at `/docs/v/2.0.0-rc.1/`. The pin keeps the manual landing page and site search on 1.2.3 while readers can choose the candidate. Remove `latest` for automatic selection.

Each selector contains one `glob` or `regex` and matches the entire tag name without `refs/tags/`. Globs use `*` within a segment, `?` for one character, character classes such as `[0-9]` and `**` across path segments. Regular expressions use Go syntax. Exclusions apply to the original tag before the first matching include chooses the label. You can also use `exclude` with the default or a custom literal prefix.

The label defaults to the last path component. For example, `v*` retains the leading `v`. Use a named `(?P<version>...)` capture to extract a different label. Labels must begin and end with an ASCII letter or digit and may contain dots, underscores and hyphens. Two releases or branches cannot share a label, even with different casing. Name imported directories under `.releases/` after the extracted labels. You can retain a directory for an explicitly excluded tag without publishing it. Run `colophon docs plan` to check URLs before changing existing selectors.

| Sort | Release order from oldest to newest |
| --- | --- |
| `natural` | Custom selectors default to text order with numeric runs compared by value, so `nightly-2` precedes `nightly-10`. |
| `semver` | Compare semantic versions with an optional leading `v`. Short versions such as `1.2` are accepted. A prerelease precedes its final release. Invalid version labels fail the build. |
| `date` | Compare the tagged commits’ committer dates. Annotated and lightweight tags use the same rule. |

Natural order breaks ties. The default edition is the last published tag in that order, falling back to the first configured branch. Set `latest` to an exact version or public branch label to override the choice without changing the menu order. A missing or excluded pin fails the build. Quote numeric labels in YAML.

## Inspect and backfill releases

Run the following from the hosting site checkout. A fresh CI checkout needs the complete history, selected tags, and the configured branch refs. The workflow below obtains them using `fetch-depth: 0`. For an existing full clone, refresh the refs first and fast-forward any local configured branch to its reviewed upstream tip. A local branch with the configured name takes precedence over its remote-tracking ref.

```sh
git fetch --prune --tags origin '+refs/heads/*:refs/remotes/origin/*'
colophon docs plan > manual-plan.json
jq '.editions[] | {kind, version, ref, commit}' manual-plan.json
jq '.editions[] | {version, pages: [.pages[] | {slug, since, body_sha256}]}' manual-plan.json
colophon build
```

The plan records the resolved ref and commit for each edition, where a page revision starts, and the SHA-256 of its Markdown body. You can compare two page hashes to see whether the body changed. A code reference or OpenAPI schema can change separately from that body. Inspect the built page and its published section hashes to check resolved reference content.

Choose tags and branches whose authors you trust to publish on this website. Manual Markdown supports the same raw HTML as a blog post. Protect the release tags to keep published versions reproducible.

A build discovers existing release tags in one pass. Tags from before the configured manual directory existed are skipped. To backfill an application that already shipped docs under `docs/docs/`, point `directory` at that historical path if it contains compatible Markdown. A new `manual/` directory added today first appears in commits that contain it. For releases that used another documentation system, import their snapshots in the same repository using the process below.

## Run on release and branch pushes

CI decides when to run. Colophon selects editions from all matching local refs on every run. For the example above, change the GitHub Actions `on.push.tags` filter to `['api-v*', 'release/api/**']`. For a regular expression that has no equivalent Actions glob, use a broader trigger such as `['**']` and configure the exact match in Colophon. Protect the trigger patterns and keep the trusted checkout below.

Copy `manual/hosting/ci/manual.yml` from this example to `.github/workflows/manual.yml` in the site repository. The setup step pins the installer by commit and selects the Colophon release with its `version` input. Update that input when upgrading the publishing engine. Enable GitHub Actions as the Pages source and allow the triggering protected branches and release tags in the `github-pages` environment. Change the trusted site branch, watched branches and working directory to match your project. The workflow below checks out the trusted site branch on each run. A branch or tag push selects when to run. The site configuration and executable come from the trusted checkout and pinned engine.

```coderef
file: ./ci/manual.yml
sha256: bcebd2d468c763a65db9d8f52f4840e71c597b6045359b5d4b57ce286c45c3f7
```

For example, pushing a maintenance fix refreshes its development edition. When your release process creates a stable tag on the approved commit, pushing that tag adds the release edition. To rebuild all historical editions after changing the site theme, run the workflow manually on the trusted branch.

```sh
git push origin maintenance/1.x
git push origin refs/tags/v1.2.3
gh workflow run manual.yml --ref main
```

In a clean-checkout test, the fixture had a tag `v0.9.0` before its first manual, a tag `v1.0.0` with a manual, and two branches with further edits. The workflow reported three editions and `default: 1.0.0`. The maintenance branch existed only as `refs/remotes/origin/maintenance/1.x` in the runner. The built maintenance URL still contained its own instructions.

The site-wide concurrency group covers checkout through deployment. Each run resolves the available refs after acquiring the group, including when a delayed event triggers the build. The build job uses GitHub's Pages URL and uploads the rendered tree. Only the deploy job gets Pages write access. For Cloudflare or an existing publishing environment, see [Deploy the rendered site](deployment.md).

## Replace Docusaurus inside the application repository

Keep application changes and current documentation in the same commit. For example, a project moving from `docs/docs/` to `doc/` can make a single migration pull request with this layout:

```text
colophon.yaml
doc/
  index.md
  commands/import.md
  .releases/
    1.2.3/
      index.md
      commands/import.md
```

1. Move the old Docusaurus site aside while converting it. Convert the current pages from `docs/docs/` into `doc/`. Preserve assets, check links and redirects, and port any MDX components. Keep the old site available for comparison until the output is verified.
2. For each historical edition you intend to serve, convert the corresponding `docs/versioned_docs/version-X.Y.Z/` snapshot into `doc/.releases/X.Y.Z/`, with its own Markdown and relative assets. The directory name identifies the software tag after stripping its configured prefix. Use the published snapshot for that release, even if it was written or corrected later. A missing software tag or an empty imported manual fails the build.
3. Configure the site and commit the migration to the application repository. Run the publisher with a full checkout containing the release tags and the selected branch.

```yaml
documentation:
  directory: doc
  git:
    tag_prefix: v
    imports_from: main
    branches:
      - {name: dev, ref: main}
```

The `documentation` block belongs under the site in `colophon.yaml`. Run `colophon docs plan` and then `colophon build`. For the example above, `/docs/v/1.2.3/` renders the committed contents of `doc/.releases/1.2.3/` on `main`. The plan and `docs/manifest.json` record the software tag and commit. The `imported_from` field records the source branch ref, commit and directory of the converted manual.

After cutover, edit current pages directly under `doc/` alongside the code. A new tag such as `v1.3.0` renders that tag's current pages at `/docs/v/1.3.0/`. The `dev` channel follows `main`. Historical snapshots are excluded from ordinary page discovery. Keep the `.releases/` directory in the manual at release time. It marks which tags use the new layout when reusing an old directory name such as `docs/`. Earlier tags without an explicit import are skipped. A committed placeholder such as `.gitkeep` can retain an empty archive directory.

To correct an old manual, edit its imported snapshot on the configured branch and rebuild. Other editions keep their own Markdown and reference assets. Published versions share content-addressed Markdown and search data when their contents match.

## Host the website in a separate repository

Keep the website configuration and publishing workflow on the website's protected branch. Check out the application repository into an isolated subdirectory, such as `site/app/`, with full history and `persist-credentials: false`. Set `documentation.directory: app/manual` in the site's configuration and run the Colophon commands from `site/`. The closest Git repository containing that directory supplies the tags and branches. The site's own release tags can follow a different numbering scheme.

Add this checkout step to the website job before the plan and build step. Replace `your-org/your-app` with the repository holding the manual.

```yaml
- name: Read application documentation
  uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7
  with:
    repository: your-org/your-app
    ref: main
    path: site/app
    fetch-depth: 0
    persist-credentials: false
```

A push in the application repository does not trigger a website repository's `push` workflow. Run the trusted website workflow on a schedule or dispatch it from the application's release and branch workflows. For a cross-repository dispatch, grant its dedicated identity Actions write access on the website repository. Use the website's trusted workflow ref and a fixed application checkout. The application need only signal that refs have changed.

## Map existing Docusaurus releases

histui and tinct both label their current Docusaurus docs `main`, serve them under `next`, and create release snapshots in `versioned_docs`. A Colophon branch named `next` can point at `main`, while release tags supply the historical editions. Audit MDX components and generated pages when porting the source. histui generates effects documentation before building, and tinct synchronises plugin READMEs. Generated material must be available in the committed manual for the release that uses it. [histui documentation configuration](https://github.com/jmylchreest/histui/blob/b1bdfe622dd0b2591cf068c070bd0cf946baf092/docs/docusaurus.config.ts) · [tinct documentation build](https://github.com/jmylchreest/tinct/blob/96ed00385e678f2e1eedeb307f6edd45afeb69f2/docs/package.json)

rosec's Docusaurus version list was empty at the inspected revision. Its release workflow also moved a rolling tag named `snapshot` as `main` advanced. A configured Colophon `dev` branch covers the rolling docs. Stable `vX.Y.Z` tags with a manual can supply release pages independently of that moving tag. [rosec version list](https://github.com/jmylchreest/rosec/blob/25a8fe810ff104ddd965cbb3b08383fb21a04028/docs/versions.json) · [rosec release workflow](https://github.com/jmylchreest/rosec/blob/25a8fe810ff104ddd965cbb3b08383fb21a04028/.github/workflows/release.yml)
