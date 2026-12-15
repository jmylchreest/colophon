---
group: sidebar
position: 451
theme:
  hints:
    section: Providers
    label: Local directory
---

# Local directory

Choose an empty directory outside your source tree. No account or credentials are needed. Paths are relative to the project root.

In `colophon.yaml`, use these publisher and environment settings.

```yaml
publishers:
  - id: web
    driver: local
    variables:
      path: ./dist
    delete_orphaned: false

environments:
  - name: production
    publish: [web]
    allow_publish: false
```

## What Colophon does

Run `colophon publish --env production --allow-publish`. Colophon creates the directory and copies changed files. Open `dist/index.html` or serve the folder from your web server.

This example leaves old files in place. Remove `delete_orphaned: false` only when the folder is dedicated to this site and you want obsolete files removed.
