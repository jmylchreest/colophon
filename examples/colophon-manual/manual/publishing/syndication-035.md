---
type: documentation
title: "Check syndication targets"
description: "Route each translation to the destination that accepts its language."
docs:
  slug: "publishing/syndication"
  since: "0.0.35"
  order: 20
---

Configure your post languages on the site and a language on each syndication target. The example uses two local command targets whose commands simply return success.

```yaml
lang: en
languages: [en, es]
federation:
  syndication:
    - {id: english, driver: command, lang: en, command: "true"}
    - {id: spanish, driver: command, lang: es, command: "true"}
```

## Inspect planned deliveries

```sh
colophon syndicate --env preview --dry-run
```

With both target IDs in the environment's `syndicate` list, the command reported `would_post=2`. The English target received the candidate `/posts/first-build/` and the Spanish target received `/es/posts/first-build/`. The dry run leaves the ledger untouched.

## Match language tags

A target for `es` accepts a post tagged `es-MX`. The following function implements the comparison introduced in 0.0.35. The source link opens the exact revision used by the example.

```coderef
file: ./testdata/lang.go
sha256: 46273593754a14b64a5b04720ec3dfa610e222376bf90c3f103f1a611f432a33
symbol: LangMatches
source: https://github.com/jmylchreest/colophon/blob/3bd18e869de21c70a2b1cc9aa30a27e8b89233ee/internal/core/lang.go
```
