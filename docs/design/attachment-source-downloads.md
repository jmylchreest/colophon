# Attachment source views and download response headers

**Status**

`show_source` is implemented for posts and pages. The build and local preview support `content_type`, `disposition`, and `filename`. Publishers now carry explicit response headers through the routed deployment. The full design below covers both phases.

## Existing behavior

The Markdown attachment accepts a path (or wikilink), label, description and feed flag. The Downloads block emits an HTML download link. The build derives a MIME type from the filename for template and feed metadata. The publisher independently determines the HTTP content type. R2/S3 writes use the shared object client. Cloudflare Pages upload metadata includes content type. For external URLs, the remote host controls response headers. The manual builder expands local `coderef` fences. Blog posts can render fenced source supplied literally.

## Author contract

```yaml
attachments:
  - path: shooting-star.js
    label: Shooting star
    show_source: true
    content_type: text/javascript
    disposition: attachment
    filename: shooting-star.js
```

All four new fields are optional. Existing scalar and mapping forms keep their behavior. The default content type is inferred from the path. An omitted disposition preserves current publisher behavior and the existing download link. Explicit `attachment` requests a download response. Explicit `inline` requests inline display and produces an ordinary link. The filename is an optional suggested basename for a downloaded file. Validate explicit media types, disposition tokens and filenames at build time. Quote and encode international filenames using standard Content-Disposition formatting. Reject separators, control characters and ambiguous conflicting metadata for a shared output path.

`show_source` creates a separate, co-located source-view HTML page and adds **View source** alongside **Download**. Render an escaped `<pre><code>` block at build time so reading source works with JavaScript disabled. Reuse the existing code highlighting classes and copy control. Keep the attachment URL and bytes identical for downloads, checksum verification and feeds. Execution stays an explicit action in the separate demo. Opening or rendering source never executes the attachment. Use a generated location reserved for source views, detect collisions and link both views correctly under a showcase mount or an object-storage route.

Support source views for local, regular, valid UTF-8 text inputs up to the existing manual reference limit of 4 MiB. Reuse source-driver path resolution, including Obsidian references. Report missing, oversized, invalid or binary source-view inputs with the post and attachment path. External links remain usable with existing metadata; reject local rendering or response-header overrides for content the build does not publish.

## Implementation and host behavior

1. Extend `markdown.Attachment` and its scalar/mapping decoding. Extend `resolveAttachments`, `attachmentVars`, `attachmentsHTML` and the download documentation. Use the declared media type consistently in UI metadata, RSS/Atom/JSON feed attachments and the publisher.
2. Resolve payloads through the existing source and asset router. Store delivery metadata by the final routed output path. Include metadata in incremental change detection, so changing headers without changing file contents triggers a metadata update. Carry the source-view and download URLs separately.
3. In the local preview server, set response headers for GET and HEAD. For R2/S3, send Content-Type and Content-Disposition in the signed object upload. For Cloudflare Pages, use upload content type and an exact URL rule in the deployment’s `_headers` for disposition. Merge with operator rules deterministically, account for deployment base paths and reject contradictory rules or provider limits. Verify the actual deployed responses.
4. For command publishers, include the explicit type and disposition in the publisher manifest. For local-directory and Git publishers, emit a deployment sidecar mapping public paths to required headers and a diagnostic explaining the host must apply it. Plain static files cannot carry HTTP response metadata. Preserve the HTML download attribute for same-origin links. Cross-origin object downloads require the object host to return the disposition.
5. Keep runnable ES modules at ordinary JavaScript URLs. Where a component is both a runtime dependency and a download, publish a distinct download copy. This keeps attachment delivery controls independent of the live demo.

## Acceptance

- A scalar ZIP attachment builds exactly as before. A mapping with the new fields produces a working source view and download on the default and Atlas themes, including a prefixed preview URL.
- A fixture containing markup-like JavaScript renders exactly as source text, including quotes, Unicode and closing script tags. Verify keyboard navigation and reading without JavaScript.
- Browser tests open the view and separately save the file with its suggested name, compare SHA-256 with the attachment, then run the live demo. Exercise same-origin files and a routed object origin.
- GET and HEAD expose the declared headers on supported hosts. A header-only edit and removal of an override update the deployed response. Local/Git exports document their required host rules.
- Test invalid metadata, duplicate paths with differing intent, external references, source-view size limits and feed compatibility. Keep generic HTML passthrough and arbitrary JS execution out of this feature.
