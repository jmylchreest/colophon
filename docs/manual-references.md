---
group: sidebar
position: 304
theme:
  hints:
    label: Source and API references
    section: Shape your site
---

# Source code and HTTP references in a manual

Use a top-level fenced block to include a file from the manual source directory. The build resolves paths relative to the Markdown file. A page in `guides/` can use `../assets/` to reach a shared file. Keep the inputs in source control alongside the Markdown. Each input must be a regular UTF-8 text file of at most 4 MiB. The build rejects external files, hidden paths and symlinks.

## Show a declaration from source

````markdown
```coderef
file: ../assets/parser.go
symbol: Parse
```
````

The build reads the Go syntax tree and includes the declaration and its documentation comment. Use `Reader.Read` to select a method. A value or type declared in a group includes the enclosing group. Omit `symbol` to show a whole file, such as a shell script or a YAML configuration. Add `source` with an HTTPS file permalink pinned to the upstream commit to link readers to the corresponding line range. Line numbers refer to the file you include, so keep the upstream file intact.

## Publish an API reference

````markdown
```openapi
spec: ../assets/openapi.yaml
operationId: getFeed
```
````

Use an OpenAPI 3.0 or 3.1 document in YAML or JSON. Omit `operationId` to include every HTTP operation under `paths`. Colophon resolves local component pointers such as `#/components/schemas/Feed`, renders the operations in path order, and gives each heading an anchor. The reference shows the method, path, operation ID, parameters, request and response media types, status codes and top-level schema fields. These are static page contents, available to readers and search with JavaScript disabled. Colophon displays descriptions as plain text. Bundle multi-file specifications into a single document before including them. A referenced path item may add non-conflicting fields such as `servers`. For other referenced objects, put constraints in the referenced definition and use `summary` or `description` for a local label. YAML aliases and external `$ref` values produce build errors.

The following example describes a JSON Feed at the root of a site.

```yaml
openapi: 3.1.0
info:
  title: Site feed
  version: '1'
servers:
  - url: /
paths:
  /feed.json:
    get:
      operationId: getFeed
      summary: Read the JSON Feed
      responses:
        '200':
          description: The site's published feed.
          content:
            application/feed+json:
              schema:
                type: object
                properties:
                  items:
                    type: array
                    items: {type: object}
```

### Try a request

With JavaScript enabled, readers can submit anonymous GET and HEAD operations against the site serving the manual. The tester uses the first server declared on the operation, path or document, in that order. An omitted server defaults to `/`. Use a same-origin path such as `/api/` or a path relative to the rendered page. For example, `../../../../../` at `/site/docs/v/1/reference/feed/` resolves to `/site/`. A server using an absolute URL or variables produces a static reference.

The tester accepts scalar path and query parameters with the OpenAPI `simple` and `form` styles respectively. Operations with request bodies, authentication requirements, headers, cookies or more complex parameter encodings have a static reference. Requests omit credentials and referrer information, reject redirects, and time out after ten seconds. The response panel shows the HTTP status and up to 64 KiB of decoded response text. Opening a page or expanding a panel sends no request.

## Preserve a historical reference

Set `sha256` in either fence to the lowercase 64-character SHA-256 of the input file. Compute it from the same bytes you commit, for example with `sha256sum assets/parser.go`. A changed input makes the build fail with the expected and actual digests. Keep using the same pinned file in later versions while it applies. When the API or declaration changes, add the new input under a distinct filename and point the new page revision at it. Earlier revisions continue to render their original inputs. The manual's Markdown body hash covers the fence text, including this pin.
