---
group: sidebar
position: 455
theme:
  hints:
    section: Providers
    label: External command
---

# External command

1. Install and authenticate your deployment tool on the machine running Colophon.
2. For this example, install `rsync`, confirm SSH access and replace the remote directory and public URL. Use a directory dedicated to the site.

In `colophon.yaml`, use these publisher and environment settings.

```yaml
publishers:
  - id: web
    driver: command
    variables:
      command: ["rsync", "-az", "{dir}/", "deploy@example.org:/var/www/notes/"]
    public_url: https://notes.example.org

environments:
  - name: production
    publish: [web]
    allow_publish: false
```

## What Colophon does

Run `colophon publish --env production --allow-publish`. Colophon prepares the files, replaces `{dir}` with their directory and runs the argument list directly. A non-zero exit status fails the publish.

Check the remote home page. The external tool controls authentication, transfers and deletion. This example leaves old remote files in place. See [command arguments](../publishing.md#run-any-cli-the-command-publisher).
