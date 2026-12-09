---
type: documentation
title: "Read the JSON Feed"
description: "Request the published feed and inspect the titles, canonical URLs and rendered content."
docs:
  order: 30
---

Enable the JSON format under the site's federation settings and build the site.

```yaml
federation:
  feeds: [rss, atom, json]
```

## Request the published file

`GET /feed.json` reads the current site's feed. Its contents change when the site publishes. In the bilingual example the response includes both translations. Look for `items[].url` to see each translation's canonical address and `items[].content_html` to read its rendered body.

```openapi
spec: ./feed.yaml
sha256: 4a3d4cd1011fa629fbfd6a76aad4e70b95071e8830e8e37d9121b8946d6ce96d
operationId: getFeed
```

You can [open the feed directly](../../../../../feed.json) or inspect `public/feed.json` after a local build.

## Subscribe to a group or tag

On this documentation site, [[group:doc|Documentation articles]] collects the
guides and reference pages. Its RSS feed is at `/groups/doc/rss.xml`.
Open the [Guides tag](/tags/guides/) to choose between subscriptions for
that tag and for the whole site. Each offers RSS, Atom and JSON Feed.

The [authoring guide](/start/content/#groups-and-tag-subscriptions) shows the
frontmatter for adding a post to a group or tag.
