# Colophon manual and sample publication

This is a runnable site for reviewing the documentation collection alongside an ordinary blog. Its manual covers Colophon 0.0.34, 0.0.35 and 0.0.36. The publishing engine used to render the manual must include the documentation feature in this branch. The older releases are the subjects of the manual.

## Preview this site

Build the current checkout at the repository root, then start the example.

```sh
go build -o ./colophon ./cmd/colophon
cd examples/colophon-manual
../../colophon build
../../colophon serve --addr 127.0.0.1:8080
```

Open the preview index at `http://127.0.0.1:8080/` and select the `colophon / preview` site. Its home page lists the example publication. Open Documentation and choose a release to read its manual. Try the request on **Read the JSON Feed** to fetch the feed produced by that running site.

## Add the manual to colophon.blog

For the main site, copy `manual/` to `www/manual/` in the colophon.blog repository and edit `www/colophon.yaml`. For docs.colophon.blog use its sibling `docs/` project instead. If a custom header hardcodes its links, add a link to `{{ base_path }}docs/` there. Add these fields to the existing site entry, preserving the site's title, URLs, theme, sources, and publishers.

```yaml
documentation:
  directory: manual
  versions: ["0.0.34", "0.0.35", "0.0.36"]
```

Include `json` among the site's `federation.feeds` for the live feed example. Enable `search: lexical` to expose the site's search UI. Build with the documentation-capable binary and inspect `public/docs/v/0.0.36/index.html` before deploying through the website's normal publisher. Applications targeting a fixed release can link directly to `/docs/v/0.0.35/build/`, for example.

The sample posts, authors, targets and publishers serve the walkthrough locally. Installing the `manual/` directory is sufficient to publish its pages on an existing site.

## Publish docs from application tags and branches

This example curates three historical editions from source files. For an application that keeps its manual alongside its code, use the hosting engine's Git mode. Read [Publish a manual from Git](manual/hosting/git-releases.md) for a complete configuration and [copy the GitHub Actions workflow](manual/hosting/ci/manual.yml) into your site's workflow directory. The [deployment guide](manual/hosting/deployment.md) covers GitHub Pages, native publishers and a split Pages/R2 deployment. The [manual authoring guide](../../docs/manual-authoring.md) describes both source layouts.

## Reproduce the historical builds

From a clone with the three release tags, run the verifier with Python 3.12 or newer, Git, a Go toolchain compatible with the tagged releases, and their Go dependencies available. The script checks the full commit behind each tag, builds its CLI, runs the fixed bilingual site through it in a temporary directory, then checks the generated files and command output.

```sh
python3 examples/colophon-manual/verify_releases.py
```

| Tested release | Commit | Indexed posts | Shards | JSON Feed items | Planned deliveries | Press loads the highlighter |
| --- | --- | ---: | ---: | ---: | ---: | --- |
| 0.0.34 | `44f874800b39` | 2 | 19 | 2 | 4 | No |
| 0.0.35 | `3bd18e869de2` | 2 | 19 | 2 | 2 | No |
| 0.0.36 | `b761bc1f9282` | 2 | 19 | 2 | 2 | Yes |

The counts came from builds of this fixture. Each binary ran `build`, `search newsreader --json` and `syndicate --env preview --dry-run`. All three returned the English post at `/posts/first-build/` for the search. The script reads the actual search manifest and feed, and checks the rendered HTML for the highlighter script and focusable code. The dry run uses two local command targets without credentials or remote services.

Each logical manual page has one source until its instructions change. For example, `manual/publishing/syndication-035.md` introduces the language-aware procedure at the same URL as its predecessor. The exact Go source used by its code reference is included in `manual/publishing/testdata/lang.go` and verified against both applicable release trees.
