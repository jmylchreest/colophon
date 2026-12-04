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

## Inspect and backfill releases

Run the following from the hosting site checkout. A fresh CI checkout needs the complete history, stable tags, and the configured branch refs. The workflow below obtains them using `fetch-depth: 0`. For an existing full clone, refresh the refs first and fast-forward any local configured branch to its reviewed upstream tip. A local branch with the configured name takes precedence over its remote-tracking ref.

```sh
git fetch --prune --tags origin '+refs/heads/*:refs/remotes/origin/*'
colophon docs plan > manual-plan.json
jq '.editions[] | {kind, version, ref, commit}' manual-plan.json
jq '.editions[] | {version, pages: [.pages[] | {slug, since, body_sha256}]}' manual-plan.json
colophon build
```

The plan records the resolved ref and commit for each edition, where a page revision starts, and the SHA-256 of its Markdown body. You can compare two page hashes to see whether the body changed. A code reference or OpenAPI schema can change separately from that body. Inspect the built page and its published section hashes to check resolved reference content.

Choose tags and branches whose authors you trust to publish on this website. Manual Markdown supports the same raw HTML as a blog post. Protect the release tags to keep published versions reproducible.

A build discovers existing release tags in one pass. Tags from before the configured manual directory existed are skipped. To backfill an application that already shipped docs under `docs/docs/`, point `directory` at that historical path if it contains compatible Markdown. A new `manual/` directory added today first appears in commits that contain it. Where old tags shipped no usable manual, Colophon's explicit-version mode can publish a curated historical collection from a verified source.

## Run on release and branch pushes

Copy `manual/hosting/ci/manual.yml` from this example to `.github/workflows/manual.yml` in the site repository. Set the repository Actions variable `COLOPHON_ENGINE_COMMIT` to the reviewed, full 40-character Colophon commit implementing this feature. Change the trusted site branch, watched branches and working directory to match your project. The workflow below checks out the trusted site branch on each run. A branch or tag push selects when to run. The site configuration and executable come from the trusted checkout and pinned engine.

```coderef
file: ./ci/manual.yml
sha256: 86216cf74651cd8b93c38666862d37a4713102230e88df5a487922d46d87f73f
```

For example, pushing a maintenance fix refreshes its development edition. When your release process creates a stable tag on the approved commit, pushing that tag adds the release edition. To rebuild all historical editions after changing the site theme, run the workflow manually on the trusted branch.

```sh
git push origin maintenance/1.x
git push origin refs/tags/v1.2.3
gh workflow run manual.yml --ref main
```

In a clean-checkout test, the fixture had a tag `v0.9.0` before its first manual, a tag `v1.0.0` with a manual, and two branches with further edits. The workflow reported three editions and `default: 1.0.0`. The maintenance branch existed only as `refs/remotes/origin/maintenance/1.x` in the runner. The built maintenance URL still contained its own instructions.

The concurrency group is shared across branches, tags and manual runs. Each job reads the latest available refs after acquiring that group. A delayed tag event therefore builds a complete current site. If your production job deploys this output, hold the same lock through deployment. Keep deployment credentials in the website's protected environment. In an approved production job with the same engine build step and a configured publisher, run the existing publishing command from the site directory.

```sh
"$RUNNER_TEMP/colophon" publish --env production --allow-publish
```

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
